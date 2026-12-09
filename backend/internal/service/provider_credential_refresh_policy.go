package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
)

// Separate optional port: model-account eligibility and billing are untouched.
type ProviderCredentialRefreshStateRepository interface {
	ProviderCredentialRefreshState(context.Context, int64) (*ProviderCredentialRefreshState, error)
	SaveProviderCredentialRefreshState(context.Context, *ent.Sub2APIProvider, ProviderCredentialRefreshState) (bool, error)
}

type providerRefreshedTokenPairRepository interface {
	PersistRefreshedTokenPair(context.Context, *ent.Sub2APIProvider, string, string, time.Time, time.Time) (bool, error)
}

func persistProviderRefreshedTokenPair(ctx context.Context, repo Sub2APIProviderRepository, p *ent.Sub2APIProvider, access, refresh string, expiresAt time.Time) error {
	if store, ok := repo.(providerRefreshedTokenPairRepository); ok {
		saved, err := store.PersistRefreshedTokenPair(ctx, p, access, refresh, expiresAt, time.Now())
		if err != nil {
			return err
		}
		if !saved {
			return errors.New("provider management credentials changed; refreshed credentials were discarded")
		}
		return nil
	}
	return repo.PersistTokenPair(ctx, p.ID, access, refresh, expiresAt, time.Now())
}

type ProviderCredentialRefreshState struct {
	Version          string
	RequiresReimport bool
	Failures         int
	RetryAt          time.Time
	Code             string
}

func ProviderCredentialVersion(p *ent.Sub2APIProvider) string {
	v, _ := json.Marshal([]any{p.ProviderType, p.BaseURL, p.Email, p.AuthMode, p.AccessTokenEncrypted, p.RefreshTokenEncrypted})
	h := sha256.Sum256(v)
	return hex.EncodeToString(h[:])
}

type providerCredentialDeferredError struct {
	Reimport bool
	RetryAt  time.Time
}

func (e *providerCredentialDeferredError) Error() string {
	if e.Reimport {
		return "provider management session requires credential re-import"
	}
	return "provider management credential refresh is in backoff"
}

func providerCredentialRefreshAllowed(ctx context.Context, repo Sub2APIProviderRepository, p *ent.Sub2APIProvider, now time.Time) (*ProviderCredentialRefreshState, error) {
	store, ok := repo.(ProviderCredentialRefreshStateRepository)
	if !ok {
		return nil, nil
	}
	state, err := store.ProviderCredentialRefreshState(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("read provider credential refresh state: %w", err)
	}
	if state == nil || state.Version != ProviderCredentialVersion(p) {
		return nil, nil
	}
	if state.RequiresReimport || now.Before(state.RetryAt) {
		return state, &providerCredentialDeferredError{Reimport: state.RequiresReimport, RetryAt: state.RetryAt}
	}
	return state, nil
}

func nextProviderCredentialRefreshState(p *ent.Sub2APIProvider, previous *ProviderCredentialRefreshState, err error, now time.Time) ProviderCredentialRefreshState {
	state := ProviderCredentialRefreshState{Version: ProviderCredentialVersion(p), Failures: 1}
	if previous != nil && previous.Version == state.Version {
		state.Failures = min(previous.Failures+1, 32)
	}
	status, code, retryAfter := 0, "", time.Duration(0)
	var newAPI *sub2api.NewAPIRefreshError
	var refresh *sub2api.CredentialRefreshError
	switch {
	case errors.As(err, &newAPI):
		status, code, retryAfter = newAPI.StatusCode, newAPI.Code, newAPI.RetryAfter
	case errors.As(err, &refresh):
		status, code, retryAfter = refresh.StatusCode, refresh.Code, refresh.RetryAfter
	}
	// Never persist arbitrary upstream code/message, even if an auth endpoint
	// echoed user input. These codes are the explicit terminal protocol signals.
	switch code {
	case "REFRESH_TOKEN_INVALID", "REFRESH_TOKEN_EXPIRED", "REFRESH_TOKEN_REUSED", "REFRESH_TOKEN_REVOKED", "AUTH_SESSION_REVOKED", "AUTH_SESSION_EXPIRED", "AUTH_REFRESH_TOKEN_INVALID", "invalid_grant":
		state.Code, state.RequiresReimport = code, true
	}
	if status == http.StatusUnauthorized {
		state.RequiresReimport = true
	}
	if state.RequiresReimport {
		return state
	}
	delay := min(providerCredentialRefreshRetry*time.Duration(1<<min(state.Failures-1, 7)), 6*time.Hour)
	h := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", state.Version, state.Failures)))
	jitter := time.Duration(binary.BigEndian.Uint16(h[:2])) * (delay / 5) / 65535
	delay = min(delay+jitter, 6*time.Hour)
	if retryAfter = min(retryAfter, 24*time.Hour); retryAfter > delay {
		delay = retryAfter
	}
	state.RetryAt = now.Add(delay)
	return state
}

func configureProviderCredentialRefreshPolicy(client *sub2api.Client, repo Sub2APIProviderRepository, p *ent.Sub2APIProvider) {
	store, ok := repo.(ProviderCredentialRefreshStateRepository)
	if !ok {
		return
	}
	client.ConfigureCredentialRefreshPolicy(func(ctx context.Context) error {
		current, err := repo.GetByID(ctx, p.ID)
		if err != nil {
			return err
		}
		if ProviderCredentialVersion(current) != ProviderCredentialVersion(p) {
			return errors.New("provider management credentials changed; reload the client")
		}
		_, err = providerCredentialRefreshAllowed(ctx, repo, p, time.Now())
		return err
	}, func(ctx context.Context, err error) {
		if err == nil || ctx.Err() != nil {
			return
		}
		previous, loadErr := store.ProviderCredentialRefreshState(ctx, p.ID)
		if loadErr != nil {
			return
		}
		state := nextProviderCredentialRefreshState(p, previous, err, time.Now())
		_, _ = store.SaveProviderCredentialRefreshState(ctx, p, state)
	})
}
