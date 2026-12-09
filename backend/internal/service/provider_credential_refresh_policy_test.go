//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
	"github.com/stretchr/testify/require"
)

type durableCredentialTestRepo struct {
	*providerAuthTestRepo
	state  *ProviderCredentialRefreshState
	writes int
}

func (r *durableCredentialTestRepo) ProviderCredentialRefreshState(context.Context, int64) (*ProviderCredentialRefreshState, error) {
	return r.state, nil
}
func (r *durableCredentialTestRepo) SaveProviderCredentialRefreshState(_ context.Context, p *ent.Sub2APIProvider, state ProviderCredentialRefreshState) (bool, error) {
	if ProviderCredentialVersion(p) != ProviderCredentialVersion(r.provider) {
		return false, nil
	}
	r.state = &state
	r.writes++
	return true, nil
}

func TestProviderCredentialRefreshPersistentRevocationAndReimport(t *testing.T) {
	for _, tc := range []struct{ name, providerType, mode, body string }{
		{"invalid_refresh", domain.ProviderTypeSub2API, domain.Sub2APIProviderAuthModeTokenPair, `{"code":401,"reason":"REFRESH_TOKEN_INVALID","message":"secret-refresh"}`},
		{"revoked_session", domain.ProviderTypeNewAPI, domain.Sub2APIProviderAuthModeBrowserSession, `{"code":"AUTH_SESSION_REVOKED","message":"secret-refresh"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/user/auth/refresh" && r.URL.Path != "/api/v1/auth/refresh" {
					serveNewAPIRefreshProfile(w, r)
					return
				}
				calls++
				w.WriteHeader(401)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			expires := time.Now().Add(-time.Hour)
			access, refresh := "encrypted:old-access", "encrypted:secret-refresh"
			email := "admin@example.test"
			if tc.providerType == domain.ProviderTypeNewAPI {
				email = "42"
			}
			p := &ent.Sub2APIProvider{ID: 1, BaseURL: srv.URL, ProviderType: tc.providerType, Email: email, AuthMode: tc.mode, AccessTokenEncrypted: &access, RefreshTokenEncrypted: &refresh, AccessTokenExpiresAt: &expires}
			repo := &durableCredentialTestRepo{providerAuthTestRepo: &providerAuthTestRepo{provider: p}}
			runner := NewSub2APIProviderProbeRunner(&Sub2APIProviderProbeService{providerRepo: repo, tokenCache: sub2api.NewTokenCache(), encryptor: providerAuthTestEncryptor{}}, nil, nil)
			runner.refreshProviderCredentials(context.Background(), 1, time.Now())
			require.Equal(t, 1, calls)
			require.NotNil(t, repo.state)
			require.True(t, repo.state.RequiresReimport)
			if tc.providerType == domain.ProviderTypeSub2API {
				require.Equal(t, "REFRESH_TOKEN_INVALID", repo.state.Code)
			}
			// A fresh runner represents a process restart and has no retry map.
			runner = NewSub2APIProviderProbeRunner(runner.service, nil, nil)
			runner.refreshProviderCredentials(context.Background(), 1, time.Now().Add(24*time.Hour))
			_, err := newAuthedSub2APIProviderClient(context.Background(), p, repo, sub2api.NewTokenCache(), providerAuthTestEncryptor{})
			require.ErrorContains(t, err, "re-import")
			require.Equal(t, 1, calls, "scheduled and control paths must share durable suppression")
			require.Equal(t, 1, repo.writes, "do not repeat failure notifications for an unchanged revoked session")
			newRefresh := "encrypted:new-session"
			p.RefreshTokenEncrypted = &newRefresh
			_, err = providerCredentialRefreshAllowed(context.Background(), repo, p, time.Now())
			require.NoError(t, err, "credential version change must immediately bypass old backoff")
		})
	}
}

func TestProviderCredentialRefreshBackoffAndRetryAfter(t *testing.T) {
	p := &ent.Sub2APIProvider{ID: 1, BaseURL: "https://example.test", AuthMode: "token_pair"}
	now := time.Now()
	var previous *ProviderCredentialRefreshState
	for i := 0; i < 12; i++ {
		state := nextProviderCredentialRefreshState(p, previous, &sub2api.NewAPIRefreshError{StatusCode: 429, RetryAfter: time.Hour}, now)
		require.False(t, state.RequiresReimport)
		require.GreaterOrEqual(t, state.RetryAt.Sub(now), time.Hour)
		require.LessOrEqual(t, state.RetryAt.Sub(now), 6*time.Hour)
		if previous != nil {
			require.GreaterOrEqual(t, state.RetryAt.Sub(now), previous.RetryAt.Sub(now))
		}
		previous = &state
	}
	state := nextProviderCredentialRefreshState(p, nil, errors.New("network unavailable secret-response"), now)
	require.Empty(t, state.Code)
	require.False(t, state.RequiresReimport)
	require.GreaterOrEqual(t, state.RetryAt.Sub(now), 5*time.Minute)
	state = nextProviderCredentialRefreshState(p, nil, &sub2api.NewAPIRefreshError{StatusCode: 503, Code: "SECRET_RESPONSE"}, now)
	require.Empty(t, state.Code)
}

func TestProviderCredentialRefreshDoesNotHidePasswordLoginFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"invalid password"}`))
	}))
	defer srv.Close()
	p := &ent.Sub2APIProvider{ID: 1, ProviderType: domain.ProviderTypeSub2API, AuthMode: domain.Sub2APIProviderAuthModePassword, BaseURL: srv.URL, Email: "admin@example.test", PasswordEncrypted: "test-password"}
	repo := &durableCredentialTestRepo{providerAuthTestRepo: &providerAuthTestRepo{provider: p}}
	_, err := newAuthedSub2APIProviderClient(context.Background(), p, repo, nil, providerAuthTestEncryptor{})
	require.Error(t, err)
	require.NotNil(t, repo.authError, "durable refresh handling must preserve ordinary login error reporting")
}

type fencedCredentialTestRepo struct{ *providerAuthTestRepo }

func (*fencedCredentialTestRepo) PersistRefreshedTokenPair(context.Context, *ent.Sub2APIProvider, string, string, time.Time, time.Time) (bool, error) {
	return false, nil
}

func TestProviderCredentialRefreshDiscardsStaleSuccessfulRotation(t *testing.T) {
	p := &ent.Sub2APIProvider{ID: 1}
	repo := &fencedCredentialTestRepo{&providerAuthTestRepo{provider: p}}
	err := persistProviderRefreshedTokenPair(context.Background(), repo, p, "late-access", "late-refresh", time.Now().Add(time.Hour))
	require.ErrorContains(t, err, "discarded")
	require.Zero(t, repo.persistCalls)
}
