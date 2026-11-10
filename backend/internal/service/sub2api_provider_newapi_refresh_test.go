//go:build unit

package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
	"github.com/stretchr/testify/require"
)

func newAPIRefreshTestProvider(baseURL string) *ent.Sub2APIProvider {
	access, cookie := "encrypted:old", "encrypted:cookie"
	return &ent.Sub2APIProvider{
		ID: 32, BaseURL: baseURL, Email: "42", ProviderType: domain.ProviderTypeNewAPI,
		AuthMode:             domain.Sub2APIProviderAuthModeBrowserSession,
		AccessTokenEncrypted: &access, RefreshTokenEncrypted: &cookie,
	}
}

func TestNewAPIImportedCredentialFailureRecordsStatus(t *testing.T) {
	for _, tt := range []struct {
		status int
		reason string
	}{
		{401, "PROVIDER_CREDENTIAL_REFRESH_REJECTED"},
		{403, "PROVIDER_CREDENTIAL_REFRESH_FORBIDDEN"},
		{409, "PROVIDER_CREDENTIAL_REFRESH_CONFLICT"},
		{429, "PROVIDER_CREDENTIAL_REFRESH_RATE_LIMITED"},
		{503, "PROVIDER_CREDENTIAL_REFRESH_FAILED"},
	} {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/user/auth/refresh" {
					w.WriteHeader(tt.status)
					_, _ = w.Write([]byte(`{"success":false,"code":"AUTH_SESSION_EXPIRED","message":"cookie"}`))
					return
				}
				serveNewAPIRefreshProfile(w, r)
			}))
			defer server.Close()
			provider := newAPIRefreshTestProvider(server.URL)
			repo := &providerAuthTestRepo{provider: provider}
			svc := &Sub2APIProviderService{repo: repo, tokenCache: sub2api.NewTokenCache(), encryptor: providerAuthTestEncryptor{}}
			_, err := svc.claimImportedProviderCredentials(context.Background(), provider)
			require.Error(t, err)
			appErr := infraerrors.FromError(err)
			require.Equal(t, tt.reason, appErr.Reason)
			require.Equal(t, fmt.Sprint(tt.status), appErr.Metadata["upstream_status"])
			require.Equal(t, "AUTH_SESSION_EXPIRED", appErr.Metadata["upstream_code"])
			require.NotNil(t, repo.authError)
			require.Contains(t, *repo.authError, fmt.Sprint(tt.status))
			require.Zero(t, repo.persistCalls)
			// A later successful bearer-only profile check must not erase a
			// refresh failure and falsely advertise automatic renewal as ready.
			_, err = svc.newAuthedClient(context.Background(), provider)
			require.NoError(t, err)
			require.NotNil(t, repo.authError)
		})
	}
}

func serveNewAPIRefreshProfile(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/status" {
		_, _ = w.Write([]byte(`{"success":true,"data":{"quota_per_unit":500000}}`))
		return
	}
	if r.URL.Path == "/api/user/self" {
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":42,"quota":1000000,"used_quota":0}}`))
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func TestNewAPIImportedExpiredTokenOnlyRotatesOnce(t *testing.T) {
	refreshCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/user/auth/refresh" {
			serveNewAPIRefreshProfile(w, r)
			return
		}
		refreshCalls++
		if refreshCalls > 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{
			"access_token": "fresh", "access_expires_at": time.Now().Add(time.Hour).Unix(), "user": map[string]any{"id": 42},
		}})
	}))
	defer server.Close()
	provider := newAPIRefreshTestProvider(server.URL)
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, time.Now().Add(-time.Hour).Unix())))
	access := "encrypted:header." + payload + ".signature"
	provider.AccessTokenEncrypted = &access
	repo := &providerAuthTestRepo{provider: provider}
	svc := &Sub2APIProviderService{repo: repo, tokenCache: sub2api.NewTokenCache(), encryptor: providerAuthTestEncryptor{}}
	refreshed, err := svc.claimImportedProviderCredentials(context.Background(), provider)
	require.NoError(t, err)
	require.NotNil(t, refreshed.LastTokenRefreshAt)
	require.Equal(t, 1, refreshCalls)
	require.Equal(t, 1, repo.persistCalls)
	require.Nil(t, repo.authError)
}

func TestNewAPIScheduledRefreshChecksOverdueCookieEvenWithValidBearer(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			refreshCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/user/auth/refresh" {
					serveNewAPIRefreshProfile(w, r)
					return
				}
				refreshCalls++
				if status != http.StatusOK {
					w.WriteHeader(status)
					return
				}
				_, _ = w.Write([]byte(`{"success":true,"data":{"access_token":"fresh","user":{"id":42}}}`))
			}))
			defer server.Close()
			provider := newAPIRefreshTestProvider(server.URL)
			claimAt := time.Now().Add(-time.Minute)
			provider.Status, provider.AccessTokenExpiresAt = StatusActive, &claimAt
			previousError := "previous refresh failure"
			provider.LastAuthError = &previousError
			repo := &providerAuthTestRepo{provider: provider, authError: &previousError}
			runner := NewSub2APIProviderProbeRunner(&Sub2APIProviderProbeService{
				providerRepo: repo, tokenCache: sub2api.NewTokenCache(), encryptor: providerAuthTestEncryptor{},
			}, nil, nil)
			runner.refreshProviderCredentials(context.Background(), provider.ID, time.Now())
			require.Equal(t, 1, refreshCalls)
			if status == http.StatusOK {
				require.Equal(t, 1, repo.persistCalls)
				require.Nil(t, repo.authError)
				require.NotNil(t, provider.LastTokenRefreshAt)
			} else {
				require.Zero(t, repo.persistCalls)
				require.NotNil(t, repo.authError)
				require.Contains(t, *repo.authError, "HTTP 403")
			}
		})
	}
}
