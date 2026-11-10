package sub2api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewAPIRefreshPreservesStatusWithoutLeakingSecrets(t *testing.T) {
	for _, status := range []int{401, 403, 409, 429, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"success":false,"code":"AUTH_SESSION_EXPIRED","message":"access-secret cookie-secret","data":{"access_token":"access-secret"}}`))
			}))
			defer server.Close()
			c := NewClient(server.URL, "42", "")
			require.NoError(t, c.ConfigureNewAPIBrowserSession("access-secret", "cookie-secret", nil))
			err := c.RefreshProviderCredentials(context.Background())
			var refreshErr *NewAPIRefreshError
			require.ErrorAs(t, err, &refreshErr)
			require.Equal(t, status, refreshErr.StatusCode)
			require.Equal(t, "AUTH_SESSION_EXPIRED", refreshErr.Code)
			require.Equal(t, status == 401, IsUnauthorized(err))
			require.NotContains(t, err.Error(), "access-secret")
			require.NotContains(t, err.Error(), "cookie-secret")
			require.Equal(t, 1, calls, "permanent failures must not be retried")
		})
	}
}

func TestNewAPIRefreshDiscardsUntrustedErrorCodes(t *testing.T) {
	for _, body := range []string{
		`<html>cookie-secret</html>`,
		`{"code":"cookie-secret"}`,
		`{"code":"COOKIE_SECRET"}`,
		`{"code":401}`,
		`{"code":"` + strings.Repeat("X", 65) + `"}`,
	} {
		t.Run(body[:min(30, len(body))], func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()
			c := NewClient(server.URL, "42", "")
			require.NoError(t, c.ConfigureNewAPIBrowserSession("access", "COOKIE_SECRET", nil))
			var refreshErr *NewAPIRefreshError
			require.ErrorAs(t, c.RefreshProviderCredentials(context.Background()), &refreshErr)
			require.Equal(t, http.StatusForbidden, refreshErr.StatusCode)
			require.Empty(t, refreshErr.Code)
		})
	}
}

func TestNewAPIRefreshRetriesSessionConflicts(t *testing.T) {
	for _, code := range []string{"AUTH_REFRESH_RACE", "AUTH_SESSION_MISMATCH"} {
		t.Run(code, func(t *testing.T) {
			calls, persisted := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				require.Equal(t, "application/json", r.Header.Get("Content-Type"))
				if calls == 1 {
					w.WriteHeader(http.StatusConflict)
					_, _ = fmt.Fprintf(w, `{"success":false,"code":%q}`, code)
					return
				}
				http.SetCookie(w, &http.Cookie{Name: "new_api_refresh", Value: "rotated", Path: "/api/user/auth"})
				newAPIReply(w, map[string]any{"access_token": "fresh", "user": map[string]any{"id": 42}})
			}))
			defer server.Close()
			c := NewClient(server.URL, "42", "")
			require.NoError(t, c.ConfigureNewAPIBrowserSession("old", "cookie", func(_ context.Context, access, cookie string, _ time.Time) error {
				persisted++
				require.Equal(t, "fresh", access)
				require.Equal(t, "rotated", cookie)
				return nil
			}))
			require.NoError(t, c.RefreshProviderCredentials(context.Background()))
			require.Equal(t, 2, calls)
			require.Equal(t, 1, persisted)
		})
	}
}

func TestNewAPIRefreshConflictRetriesAreBoundedAndCancellable(t *testing.T) {
	for _, cancelDuringBackoff := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelDuringBackoff), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"success":false,"code":"AUTH_REFRESH_RACE"}`))
				if cancelDuringBackoff {
					cancel()
				}
			}))
			defer server.Close()
			c := NewClient(server.URL, "42", "")
			require.NoError(t, c.ConfigureNewAPIBrowserSession("old", "cookie", nil))
			err := c.RefreshProviderCredentials(ctx)
			require.Error(t, err)
			if cancelDuringBackoff {
				require.ErrorIs(t, err, context.Canceled)
				require.Equal(t, 1, calls)
			} else {
				require.Equal(t, 3, calls)
			}
		})
	}
}

func TestNewAPIRefreshDoesNotSendDuplicateJarCookies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, 1, strings.Count(r.Header.Get("Cookie"), "new_api_refresh="))
		require.Equal(t, "current", r.CookiesNamed("new_api_refresh")[0].Value)
		newAPIReply(w, map[string]any{"access_token": "fresh", "user": map[string]any{"id": 42}})
	}))
	defer server.Close()
	c := NewClient(server.URL, "42", "")
	require.NoError(t, c.ConfigureNewAPIBrowserSession("old", "current", nil))
	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	c.HTTPClient.Jar.SetCookies(u, []*http.Cookie{{Name: "new_api_refresh", Value: "stale", Path: "/"}})
	require.NoError(t, c.RefreshProviderCredentials(context.Background()))
}

func TestNewAPIRefreshSharesRotatedSessionBetweenClients(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		newAPIReply(w, map[string]any{"access_token": "fresh", "user": map[string]any{"id": 42}})
	}))
	defer server.Close()
	cache := NewTokenCache()
	clients := []*Client{NewClient(server.URL, "42", ""), NewClient(server.URL, "42", "")}
	for _, c := range clients {
		require.NoError(t, c.ConfigureNewAPIBrowserSession("old", "cookie", nil))
		c.providerID, c.tokenCache = 9, cache
		require.NoError(t, c.RefreshProviderCredentials(context.Background()))
		require.Equal(t, "fresh", c.newAPI.session.Token)
	}
	require.Equal(t, 1, calls)
}

func TestNewAPIRefreshWaiterAdoptsSingleflightResult(t *testing.T) {
	for _, userID := range []int64{42, 43} {
		t.Run(fmt.Sprint(userID), func(t *testing.T) {
			cache := NewTokenCache()
			ready, release := make(chan struct{}), make(chan struct{})
			result := cache.authGroup.DoChan("newapi-refresh:9", func() (any, error) {
				close(ready)
				<-release
				return newAPISession{Token: "rotated", RefreshCookie: "rotated-cookie", UserID: userID, ExpiresAt: time.Now().Add(time.Hour)}, nil
			})
			<-ready
			c := NewClient("https://upstream.invalid", "42", "")
			require.NoError(t, c.ConfigureNewAPIBrowserSession("old", "cookie", nil))
			c.providerID, c.tokenCache = 9, cache
			timer := time.AfterFunc(20*time.Millisecond, func() { close(release) })
			defer timer.Stop()
			err := c.RefreshProviderCredentials(context.Background())
			require.NoError(t, (<-result).Err)
			if userID == 42 {
				require.NoError(t, err)
				require.Equal(t, "rotated", c.newAPI.session.Token)
				require.Equal(t, "rotated-cookie", c.newAPI.session.RefreshCookie)
			} else {
				require.ErrorContains(t, err, "does not match")
				require.Equal(t, "old", c.newAPI.session.Token)
			}
		})
	}
}

func TestNewAPIRefreshRejectsAnotherUserAndPersistenceFailure(t *testing.T) {
	for _, userID := range []int{42, 43} {
		t.Run(fmt.Sprint(userID), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				newAPIReply(w, map[string]any{"access_token": "fresh", "user": map[string]any{"id": userID}})
			}))
			defer server.Close()
			c := NewClient(server.URL, "42", "")
			persisted := 0
			require.NoError(t, c.ConfigureNewAPIBrowserSession("old", "cookie", func(context.Context, string, string, time.Time) error {
				persisted++
				return errors.New("database unavailable")
			}))
			require.Error(t, c.RefreshProviderCredentials(context.Background()))
			require.Equal(t, "old", c.newAPI.session.Token, "unpersisted credentials must not become active")
			if userID == 43 {
				require.Zero(t, persisted)
			} else {
				require.Equal(t, 1, persisted)
			}
		})
	}
}
