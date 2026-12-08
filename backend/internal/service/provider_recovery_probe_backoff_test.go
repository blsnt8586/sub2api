//go:build unit

package service

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRecoveryProbeBackoffClassesAndBounds(t *testing.T) {
	h := ProviderAccountHealthState{Policy: DefaultProviderAccountHealthPolicy()}
	delays := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	for _, delay := range delays {
		failures, class, next := nextHybridProbeBackoff(h, false, "HTTP 403 INSUFFICIENT_BALANCE request_id=changing")
		require.Equal(t, delay, next)
		require.Equal(t, "balance", class)
		h.ProbeFailures, h.ProbeFailureClass = failures, class
	}
	n, class, delay := nextHybridProbeBackoff(h, false, "deadline exceeded")
	require.Equal(t, 1, n)
	require.Equal(t, "timeout", class)
	require.Equal(t, time.Minute, delay)
	n, class, delay = nextHybridProbeBackoff(h, true, "")
	require.Zero(t, n)
	require.Empty(t, class)
	require.Equal(t, time.Minute, delay)
	h.Policy.ProbeIntervalSeconds = 3600
	_, _, delay = nextHybridProbeBackoff(h, false, "insufficient_balance")
	require.Equal(t, time.Hour, delay)
	for _, reason := range []string{"insufficient_quota", "revoked API key", "forbidden", "rate_limit", "configure a text test model", "latency threshold", "unknown"} {
		require.NotEmpty(t, hybridProbeFailureClass(reason))
	}
}

func TestRecoveryProbeBackoffPostgresPersistenceAndFences(t *testing.T) {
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
 CREATE TEMP TABLE usage_logs(id bigserial,account_id bigint,api_key_id bigint,request_id text,created_at timestamptz,stream boolean,first_token_ms int,duration_ms int);
 CREATE TEMP TABLE provider_account_hybrid_health(account_id bigint primary key,provider_id bigint,policy jsonb,revision bigint default 1,
 phase text default 'observing',observe_since timestamptz default NOW(),quarantine_token text default '',admin_generation text default '',reason text default '',
 recovery_successes int default 0,last_probe_at timestamptz,last_probe_status text default '',last_probe_latency_ms int,next_probe_at timestamptz,probe_failures int NOT NULL DEFAULT 0,probe_failure_class text NOT NULL DEFAULT '',updated_at timestamptz default NOW());
 INSERT INTO accounts(id,provider_id) VALUES(1,18),(2,18),(3,18),(4,18);`)
	require.NoError(t, err)
	svc := &Sub2APIProviderProbeService{db: db, accountRepo: hybridTestAccountRepo{db: db}}
	require.NoError(t, svc.initializeAccountHealth(ctx, 18))
	read := func() ProviderAccountHealthState {
		m, e := svc.accountHealthStates(ctx, 18)
		require.NoError(t, e)
		return m[1]
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, svc.enterHybridRecovery(ctx, read(), "failed distinct users", now))
	failed := read()
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, failed, false, nil, "HTTP 403 INSUFFICIENT_BALANCE", now.Add(time.Minute)))
	require.Equal(t, 1, read().ProbeFailures)
	require.WithinDuration(t, now.Add(2*time.Minute), *read().NextProbeAt, time.Millisecond)
	// A duplicate completion must not increment failure counts or move the timer.
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, failed, false, nil, "HTTP 403 INSUFFICIENT_BALANCE", now.Add(2*time.Minute)))
	require.Equal(t, 1, read().ProbeFailures)
	// New service instance reads the durable streak, rather than restarting at 60s.
	svc = &Sub2APIProviderProbeService{db: db, accountRepo: hybridTestAccountRepo{db: db}}
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, read(), false, nil, "INSUFFICIENT_BALANCE changed details", now.Add(3*time.Minute)))
	require.Equal(t, 2, read().ProbeFailures)
	require.WithinDuration(t, now.Add(5*time.Minute), *read().NextProbeAt, time.Millisecond)
	stale := read()
	// Changing a policy invalidates the old result and resets its backoff.
	policy := stale.Policy
	policy.TimeoutMS++
	_, err = svc.SaveAccountHealthPolicy(ctx, 18, 1, policy)
	require.NoError(t, err)
	require.Zero(t, read().ProbeFailures)
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, stale, false, nil, "INSUFFICIENT_BALANCE", now.Add(4*time.Minute)))
	require.Zero(t, read().ProbeFailures)
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, read(), false, nil, "INSUFFICIENT_BALANCE", now.Add(5*time.Minute)))
	require.Equal(t, 1, read().ProbeFailures)
	fast := 100
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, read(), true, &fast, "", now.Add(6*time.Minute)))
	require.Zero(t, read().ProbeFailures)
	require.Empty(t, read().ProbeFailureClass)
	require.Equal(t, "recovering", read().Phase, "one success cannot admit real traffic")
	// A changed binding also resets failures and cannot accept a stale completion.
	failed = read()
	_, err = db.ExecContext(ctx, `UPDATE accounts SET extra=extra||'{"sub2api_provider_account_binding_generation":"changed"}'::jsonb WHERE id=1`)
	require.NoError(t, err)
	require.NoError(t, svc.refreshHybridRecoveryIdentity(ctx, failed))
	require.Zero(t, read().ProbeFailures)
	require.Zero(t, read().RecoverySuccesses)
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, failed, true, &fast, "", now.Add(7*time.Minute)))
	require.Equal(t, "recovering", read().Phase)
}
