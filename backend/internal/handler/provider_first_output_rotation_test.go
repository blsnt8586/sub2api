//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type firstOutputRotationCache struct {
	service.GatewayCache
	mu     sync.Mutex
	events []service.ProviderRequestHealthEvent
}

func (c *firstOutputRotationCache) ObserveProviderRequestHealth(_ context.Context, e service.ProviderRequestHealthEvent) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, e)
	return nil
}
func (*firstOutputRotationCache) ProviderSessionAvoidances(context.Context, string, time.Time) ([]service.ProviderSessionAvoidance, error) {
	return nil, nil
}
func (*firstOutputRotationCache) ResolveProviderUserRotations(context.Context, string, []service.ProviderSessionAvoidance) error {
	return nil
}
func (*firstOutputRotationCache) ProviderRecentFailures(context.Context, int64, string, time.Time, int) (int, error) {
	return 0, nil
}
func (*firstOutputRotationCache) ProviderRecentDegradations(context.Context, int64, string, time.Time, int) (int, error) {
	return 0, nil
}

type firstOutputRotationUpstream struct {
	base    *allChannelModelRotationUpstream
	allSlow bool
	stopped []int64
}

func (u *firstOutputRotationUpstream) DoWithTLS(r *http.Request, p string, id int64, n int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(r, p, id, n)
}
func (u *firstOutputRotationUpstream) Do(r *http.Request, _ string, id int64, _ int) (*http.Response, error) {
	u.base.t.Helper()
	require.False(u.base.t, u.base.c.Writer.Written(), "the next account must start before any failed-attempt output reaches the client")
	require.NotContains(u.base.t, u.base.ids, id, "deadline must select a different account")
	u.base.ids = append(u.base.ids, id)
	if u.allSlow || id != 6105 {
		// The soft 100 ms threshold must not cancel a paid request. The hard
		// 200 ms limit must end it before natural completion after five seconds.
		select {
		case <-r.Context().Done():
			u.base.t.Fatal("soft threshold cancelled the current request")
		case <-time.After(150 * time.Millisecond):
		}
		select {
		case <-r.Context().Done():
			u.stopped = append(u.stopped, id)
			return nil, r.Context().Err()
		case <-time.After(5 * time.Second):
			u.base.t.Fatal("waited for natural completion instead of switching")
		}
	}
	body := compatStreamUsagePartialStream + "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	if u.base.platform == service.PlatformGemini {
		body = "data: " + `{"candidates":[{"content":{"role":"model","parts":[{"text":"rotation-success"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":3}}` + "\n\n"
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestProviderFirstOutputRotationE2E(t *testing.T) {
	for _, platform := range []string{service.PlatformAnthropic, service.PlatformGemini} {
		for _, allSlow := range []bool{false, true} {
			t.Run(platform+map[bool]string{false: "/backup_success", true: "/exhausted"}[allSlow], func(t *testing.T) {
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				defer db.Close()
				health := &firstOutputRotationCache{}
				var upstream *firstOutputRotationUpstream
				f := newAllChannelModelRotationFixture(t, platform, 503, false, true, func(cfg *config.Config, repo service.AccountRepository, accounts []*service.Account, base *allChannelModelRotationUpstream) (*service.RateLimitService, service.HTTPUpstream) {
					provider := int64(7)
					policy := service.DefaultProviderAccountHealthPolicy()
					policy.TimeoutMS = 100
					policy.FirstOutputTimeoutMS = 200
					policy.DegradedLatencyMS = 100
					raw, err := json.Marshal(policy)
					require.NoError(t, err)
					for _, account := range accounts {
						account.ProviderID = &provider
						mock.ExpectQuery("SELECT[[:space:]]+h.policy").WithArgs(account.ID).WillReturnRows(sqlmock.NewRows([]string{"policy", "generation", "since", "probation", "binding"}).AddRow(raw, "g1", time.Now().Add(-time.Hour), "", ""))
					}
					upstream = &firstOutputRotationUpstream{base: base, allSlow: allSlow}
					rate := service.ProvideRateLimitService(db, health, repo, nil, cfg, nil, nil, nil, nil, nil, nil, nil)
					return rate, upstream
				})
				f.c.Request = f.c.Request.WithContext(context.WithValue(f.c.Request.Context(), ctxkey.UserID, int64(6201)))
				started := time.Now()
				f.serve()
				require.Less(t, time.Since(started), 2*time.Second, "all attempts must finish before the first account's natural completion")
				f.requireAttempts(t, []int64{6101, 6102, 6103, 6104, 6105})
				wantStopped := []int64{6101, 6102, 6103, 6104}
				if allSlow {
					wantStopped = append(wantStopped, 6105)
				}
				require.Equal(t, wantStopped, upstream.stopped)
				if allSlow {
					require.GreaterOrEqual(t, f.rec.Code, 400)
				} else {
					require.Equal(t, http.StatusOK, f.rec.Code)
					require.NotContains(t, f.rec.Body.String(), "first_output_timeout")
					require.NotContains(t, f.rec.Body.String(), "504")
					require.NotEmpty(t, f.rec.Body.String())
				}
				require.NoError(t, mock.ExpectationsWereMet())
				health.mu.Lock()
				defer health.mu.Unlock()
				for _, e := range health.events {
					if e.AccountID != 6105 || allSlow {
						require.True(t, e.Failed)
						require.True(t, e.TimedOut)
					}
				}
				require.GreaterOrEqual(t, len(health.events), len(wantStopped))
			})
		}
	}
}
