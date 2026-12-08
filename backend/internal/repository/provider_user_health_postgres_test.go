//go:build unit

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// Exercise the production Lua, policy reader, user exclusions and durable
// quarantine together. All SQL writes are confined to connection-local tables.
func TestProviderUserHealthPostgresDistinctUsersIsolationAndQuarantine(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PASSIVE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PASSIVE_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key,provider_id bigint,provider_api_key_id bigint,remote_group_id bigint,
 error_message text DEFAULT '',status text DEFAULT 'active',schedulable boolean DEFAULT true,extra jsonb DEFAULT '{}'::jsonb,deleted_at timestamptz,
 temp_unschedulable_until timestamptz,temp_unschedulable_reason text DEFAULT '',updated_at timestamptz DEFAULT NOW());
 CREATE TEMP TABLE scheduler_outbox(event_type text,account_id bigint);
 CREATE TEMP TABLE provider_account_hybrid_health(account_id bigint primary key,provider_id bigint,policy jsonb,revision bigint default 1,
 phase text default 'observing',observe_since timestamptz default NOW()-interval '1 minute',quarantine_token text default '',admin_generation text default '',reason text default '',
 recovery_successes int default 0,last_probe_at timestamptz,last_probe_status text default '',last_probe_latency_ms int,next_probe_at timestamptz,updated_at timestamptz default NOW());
 INSERT INTO accounts(id,provider_id) VALUES(1,18),(2,18);`)
	require.NoError(t, err)
	policy, err := json.Marshal(service.DefaultProviderAccountHealthPolicy())
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO provider_account_hybrid_health(account_id,provider_id,policy) VALUES(1,18,$1::jsonb),(2,18,$1::jsonb)`, string(policy))
	require.NoError(t, err)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	health := service.NewProviderRequestHealthService(db, &gatewayCache{rdb: rdb})
	providerID := int64(18)
	account := &service.Account{
		ID: 1, ProviderID: &providerID, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "test-key"}, Extra: map[string]any{"anthropic_passthrough": true},
	}
	userContext := func(user int64) context.Context {
		return service.WithProviderRequestHealth(context.WithValue(ctx, ctxkey.UserID, user))
	}
	fail := func(user int64, nonce string) {
		requestCtx := userContext(user)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("provider_health_request_nonce", nonce)
		failure := &service.UpstreamFailoverError{StatusCode: 502, RetryableOnSameAccount: true}
		health.Observe(requestCtx, c, account, 27, "session-"+nonce, time.Now(), false, true, nil, failure)
		require.False(t, failure.RetryableOnSameAccount, "a user-isolated account cannot enter same-account retry cooldown")
	}
	// Feed the actual Forward error into health observation. A plain fmt error
	// for missing message_stop used to disappear before reaching user isolation.
	cfg := &config.Config{}
	gateway := service.NewGatewayService(
		nil, nil, nil, nil, nil, nil, nil, nil, cfg,
		nil, nil, nil, service.NewRateLimitService(nil, nil, cfg, nil, nil), nil, nil, &providerHealthAnthropicUpstream{},
		&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	parsed, err := service.ParseGatewayRequest(service.NewRequestBodyRef([]byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hello"}]}`)), service.PlatformAnthropic)
	require.NoError(t, err)
	forwardContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	forwardContext.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	partial, streamErr := gateway.Forward(ctx, forwardContext, account, parsed)
	require.ErrorContains(t, streamErr, "missing terminal event")
	require.NotNil(t, partial)
	require.Equal(t, 11, partial.Usage.InputTokens)
	streamFail := func(user int64, nonce string) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("provider_health_request_nonce", nonce)
		health.Observe(userContext(user), c, account, 27, "session-"+nonce, time.Now(), false, true, partial.FirstTokenMs, streamErr)
	}
	assertActive := func() {
		var status, phase string
		var schedulable bool
		require.NoError(t, db.QueryRowContext(ctx, `SELECT a.status,a.schedulable,h.phase FROM accounts a JOIN provider_account_hybrid_health h ON h.account_id=a.id WHERE a.id=1`).Scan(&status, &schedulable, &phase))
		require.Equal(t, "active", status)
		require.True(t, schedulable)
		require.Equal(t, "observing", phase)
	}
	streamFail(101, "first-truncated-stream")
	require.Contains(t, health.Exclusions(userContext(101), 27, "fresh-conversation", nil), int64(1))
	for i := 0; i < 10; i++ {
		fail(101, fmt.Sprintf("repeat-%d", i))
	}
	fail(101, "repeat-0") // A duplicate observation is also one user.
	assertActive()
	for _, group := range []int64{27, 28} {
		for _, session := range []string{"new-conversation", ""} {
			excluded := health.Exclusions(userContext(101), group, session, nil)
			require.Contains(t, excluded, int64(1))
			require.NotContains(t, excluded, int64(2), "the same user's alternative account stays available")
		}
	}
	require.Empty(t, health.Exclusions(userContext(102), 27, "session-repeat-0", nil), "other users may still use the account")
	// A successful response by another caller cannot clear the first user's block.
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	latency := 100
	health.Observe(userContext(102), c, account, 27, "success", time.Now(), true, true, &latency, nil)
	require.Contains(t, health.Exclusions(userContext(101), 27, "new-conversation", nil), int64(1))
	streamFail(102, "second-user")
	assertActive()
	streamFail(103, "third-user")
	var status, phase, reason string
	var schedulable bool
	var nextProbe time.Time
	require.NoError(t, db.QueryRowContext(ctx, `SELECT a.status,a.schedulable,h.phase,h.reason,h.next_probe_at FROM accounts a JOIN provider_account_hybrid_health h ON h.account_id=a.id WHERE a.id=1`).Scan(&status, &schedulable, &phase, &reason, &nextProbe))
	require.Equal(t, "error", status)
	require.False(t, schedulable)
	require.Equal(t, "recovering", phase)
	require.Contains(t, reason, "3 distinct users")
	require.WithinDuration(t, time.Now().Add(5*time.Minute), nextProbe, 2*time.Second)
	var alternativeStatus string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=2`).Scan(&alternativeStatus))
	require.Equal(t, "active", alternativeStatus)
}

type providerHealthAnthropicUpstream struct{ service.HTTPUpstream }

func (*providerHealthAnthropicUpstream) DoWithTLS(*http.Request, string, int64, int, *tlsfingerprint.Profile) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":11}}}\n\n"))}, nil
}
