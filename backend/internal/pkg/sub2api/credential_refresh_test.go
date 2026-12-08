package sub2api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCredentialRefreshRetainsSafeCodeAndRetryAfter(t *testing.T) {
	for _, status := range []int{401, 429, 503} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"code":"REFRESH_TOKEN_INVALID","message":"refresh-secret","data":{"access_token":"access-secret"}}`))
		}))
		client := NewClient(srv.URL, "", "")
		client.RefreshToken = "refresh-secret"
		err := client.Refresh(context.Background())
		var refresh *CredentialRefreshError
		require.ErrorAs(t, err, &refresh)
		require.Equal(t, "REFRESH_TOKEN_INVALID", refresh.Code)
		require.Equal(t, time.Hour, refresh.RetryAfter)
		require.NotContains(t, err.Error(), "refresh-secret")
		require.NotContains(t, err.Error(), "access-secret")
		srv.Close()
	}
	require.Empty(t, safeCredentialRefreshCode([]byte(`{"code":"SECRET_REFRESH"}`)))
	require.Equal(t, 24*time.Hour, refreshRetryAfter(http.Header{"Retry-After": {"999999999999"}}, time.Now()))
}
