//go:build unit

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestAuditPostgresOldBindingCompletionsMustNotQuarantineNewBinding(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PASSIVE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PASSIVE_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key,provider_id bigint,provider_api_key_id bigint,remote_group_id bigint,
 error_message text DEFAULT '',status text DEFAULT 'active',schedulable boolean DEFAULT true,extra jsonb DEFAULT '{}'::jsonb,deleted_at timestamptz,
 temp_unschedulable_until timestamptz,temp_unschedulable_reason text DEFAULT '',updated_at timestamptz DEFAULT NOW());
 CREATE TEMP TABLE scheduler_outbox(event_type text,account_id bigint);
 CREATE TEMP TABLE provider_account_hybrid_health(account_id bigint primary key,provider_id bigint,policy jsonb,revision bigint default 1,
 phase text default 'observing',observe_since timestamptz default NOW()-interval '1 hour',quarantine_token text default '',admin_generation text default '',reason text default '',
 recovery_successes int default 0,last_probe_at timestamptz,last_probe_status text default '',last_probe_latency_ms int,next_probe_at timestamptz,updated_at timestamptz default NOW());
 INSERT INTO accounts(id,provider_id,provider_api_key_id,remote_group_id,extra) VALUES(1,18,42,7,'{"sub2api_admin_account_state_generation":"admin-old","sub2api_provider_account_binding_generation":"binding-old"}');`)
	require.NoError(t, err)
	raw, _ := json.Marshal(service.DefaultProviderAccountHealthPolicy())
	_, err = db.ExecContext(ctx, `INSERT INTO provider_account_hybrid_health(account_id,provider_id,policy) VALUES(1,18,$1::jsonb)`, string(raw))
	require.NoError(t, err)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	health := service.NewProviderRequestHealthService(db, &gatewayCache{rdb: rdb})
	provider, key, group := int64(18), int64(42), int64(7)
	oldAccount := &service.Account{ID: 1, ProviderID: &provider, ProviderAPIKeyID: &key, RemoteGroupID: &group, Extra: map[string]any{service.Sub2APIAdminAccountStateGenerationExtraKey: "admin-old", service.Sub2APIProviderAccountBindingGenerationExtraKey: "binding-old"}}
	attemptStart := time.Now().Add(-time.Second)
	// Prime the policy cache before the binding edit. Quarantine must check the
	// durable binding under lock even when all three completions use cached policy.
	prime, _ := gin.CreateTestContext(httptest.NewRecorder())
	latency := 1
	health.Observe(service.WithProviderRequestHealth(context.WithValue(ctx, ctxkey.UserID, int64(99))), prime, oldAccount, 27, "prime", attemptStart, true, true, &latency, nil)
	// In-flight requests retain the old Account snapshot. Administrator rebinds
	// the remote key/group before their Forward calls complete.
	_, err = db.ExecContext(ctx, `UPDATE accounts SET provider_api_key_id=43,remote_group_id=8,extra='{"sub2api_admin_account_state_generation":"admin-old","sub2api_provider_account_binding_generation":"binding-new"}' WHERE id=1`)
	require.NoError(t, err)
	for user := int64(1); user <= 3; user++ {
		userCtx := service.WithProviderRequestHealth(context.WithValue(ctx, ctxkey.UserID, user))
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		health.Observe(userCtx, c, oldAccount, 27, "old-session", attemptStart, false, true, nil, &service.UpstreamFailoverError{StatusCode: 502})
	}
	var status, phase, reason string
	var actualKey, actualGroup int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT a.status,a.provider_api_key_id,a.remote_group_id,h.phase,h.reason FROM accounts a JOIN provider_account_hybrid_health h ON h.account_id=a.id WHERE a.id=1`).Scan(&status, &actualKey, &actualGroup, &phase, &reason))
	t.Logf("new_binding=%d/%d actual_status=%s phase=%s reason=%s", actualKey, actualGroup, status, phase, reason)
	require.Equal(t, "active", status, "three old-binding failures must not quarantine the newly bound upstream account")
}

func TestAuditPostgresBindingEpochPreservesAdministratorOwnership(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PASSIVE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PASSIVE_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE accounts (
 id bigint PRIMARY KEY,provider_id bigint,provider_api_key_id bigint,remote_group_id bigint,
 remote_group_name text,remote_group_multiplier numeric,remote_group_synced_at timestamptz,
 proxy_id bigint,proxy_fallback_origin_id bigint,sub2api_optimize_enabled boolean,sub2api_optimize_group_id bigint,
 credentials jsonb DEFAULT '{}'::jsonb,rate_multiplier numeric DEFAULT 1,
 status text DEFAULT 'disabled',schedulable boolean DEFAULT false,extra jsonb DEFAULT '{}'::jsonb,
 updated_at timestamptz DEFAULT NOW(),deleted_at timestamptz);
 CREATE TEMP TABLE sub2api_providers(id bigint PRIMARY KEY,proxy_id bigint,deleted_at timestamptz);
 CREATE TEMP TABLE scheduler_outbox(event_type text,account_id bigint,group_id bigint,payload jsonb,dedup_key text);
 CREATE UNIQUE INDEX ON scheduler_outbox(dedup_key) WHERE dedup_key IS NOT NULL;
 INSERT INTO sub2api_providers(id) VALUES(18);
 INSERT INTO accounts(id,provider_id,provider_api_key_id,remote_group_id,extra)
 VALUES(1,18,42,7,'{"sub2api_admin_account_state_generation":"manual-stop","sub2api_provider_account_binding_generation":"binding-old"}');`)
	require.NoError(t, err)
	repo := &sub2APIAccountRepository{sql: db}
	read := func() string {
		t.Helper()
		var generation, admin, status string
		var schedulable bool
		require.NoError(t, db.QueryRowContext(ctx, `SELECT extra->>'sub2api_provider_account_binding_generation',extra->>'sub2api_admin_account_state_generation',status,schedulable FROM accounts WHERE id=1`).Scan(&generation, &admin, &status, &schedulable))
		require.Equal(t, "manual-stop", admin)
		require.Equal(t, "disabled", status)
		require.False(t, schedulable)
		return generation
	}
	require.NoError(t, repo.UpdateRemoteGroupIdentity(ctx, 1, 7))
	require.Equal(t, "binding-old", read(), "refreshing unchanged identity must retain health evidence")
	require.NoError(t, repo.UpdateRemoteGroupIdentity(ctx, 1, 8))
	groupEpoch := read()
	require.NotEqual(t, "binding-old", groupEpoch)
	require.NoError(t, repo.ClearProviderLink(ctx, 1, 18))
	detachedEpoch := read()
	require.NotEqual(t, groupEpoch, detachedEpoch)
	require.NoError(t, repo.UpdateProviderLink(ctx, 1, 18, 42))
	require.NoError(t, repo.UpdateRemoteGroupIdentity(ctx, 1, 7))
	reboundEpoch := read()
	require.NotEqual(t, "binding-old", reboundEpoch, "reattaching the same IDs must not accept old in-flight evidence")
	require.NotEqual(t, detachedEpoch, reboundEpoch)
	providerID, keyID, groupID := int64(18), int64(42), int64(8)
	a := &service.Account{ID: 1, ProviderID: &providerID, ProviderAPIKeyID: &keyID, Credentials: map[string]any{}}
	require.NoError(t, db.QueryRowContext(ctx, `SELECT updated_at FROM accounts WHERE id=1`).Scan(&a.UpdatedAt))
	changed, err := repo.SyncProviderAccountBinding(ctx, a, &keyID, &groupID, nil, nil, nil)
	require.NoError(t, err)
	require.True(t, changed)
	require.NotEqual(t, reboundEpoch, read(), "background binding refresh has its own epoch and preserves manual stop")
}
