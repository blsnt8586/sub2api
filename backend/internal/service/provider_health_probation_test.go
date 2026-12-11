//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

type probationTestCache struct {
	providerHealthCacheSimulation
	tokens   map[int64]string
	setError error
}

func (c *probationTestCache) SetProviderHealthProbation(_ context.Context, id int64, token string) error {
	if c.setError != nil {
		return c.setError
	}
	if c.tokens == nil {
		c.tokens = map[int64]string{}
	}
	c.tokens[id] = token
	return nil
}
func (c *probationTestCache) ClearProviderHealthProbation(_ context.Context, id int64, token string) error {
	if c.tokens[id] == token {
		delete(c.tokens, id)
	}
	return nil
}

func TestProviderHealthProbationPostgresAdmissionRelapseAndManualFence(t *testing.T) {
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
 phase text default 'observing',observe_since timestamptz default NOW(),quarantine_token text default '',admin_generation text default '',reason text default '',
 recovery_successes int default 0,last_probe_at timestamptz,last_probe_status text default '',last_probe_latency_ms int,next_probe_at timestamptz,probe_failures int NOT NULL DEFAULT 0,probe_failure_class text NOT NULL DEFAULT '',updated_at timestamptz default NOW());
 CREATE TEMP TABLE usage_logs(id bigserial,account_id bigint,api_key_id bigint,request_id text,created_at timestamptz,stream boolean,first_token_ms int,duration_ms int);
 INSERT INTO accounts(id,provider_id) VALUES(1,18);`)
	require.NoError(t, err)
	cacheStore := &probationTestCache{}
	runtime := &ProviderRequestHealthService{db: db, cache: cacheStore, policies: cache.New(time.Minute, time.Minute)}
	svc := &Sub2APIProviderProbeService{db: db, accountRepo: hybridTestAccountRepo{db: db}, rateLimitService: &RateLimitService{providerHealth: runtime}}
	require.NoError(t, svc.initializeAccountHealth(ctx, 18))
	state := func() ProviderAccountHealthState {
		m, e := svc.accountHealthStates(ctx, 18)
		require.NoError(t, e)
		return m[1]
	}
	now := time.Now().UTC()
	fast := 100
	require.NoError(t, svc.enterHybridRecoveryWithGeneration(ctx, state(), "", "real traffic failed", now))
	// A published limiter from a rolled-back recovery transaction must not
	// remain forever when the durable state still says quarantined.
	cacheStore.tokens = map[int64]string{1: state().Token}
	require.NoError(t, svc.reconcileHealthProbation(ctx, state(), now))
	require.Empty(t, cacheStore.tokens)
	cacheStore.setError = errors.New("redis unavailable")
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(time.Second)))
	require.Error(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(2*time.Second)))
	require.Equal(t, "recovering", state().Phase, "a failed limiter publication must leave quarantine intact")
	cacheStore.setError = nil
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(3*time.Second)))
	h := state()
	require.Equal(t, "observing", h.Phase)
	require.True(t, h.HealthProbation)
	require.NotEmpty(t, cacheStore.tokens[1])
	// Empty traffic and a single lightweight success cannot reopen full concurrency.
	require.NoError(t, svc.reconcileHealthProbation(ctx, h, now.Add(4*time.Second)))
	require.NotEmpty(t, cacheStore.tokens[1])
	_, err = db.ExecContext(ctx, `INSERT INTO usage_logs(account_id,api_key_id,request_id,created_at,stream,first_token_ms) VALUES(1,1,'client:one',$1,true,100)`, now.Add(4*time.Second))
	require.NoError(t, err)
	require.NoError(t, svc.reconcileHealthProbation(ctx, h, now.Add(5*time.Second)))
	require.True(t, state().HealthProbation)
	p, enabled := runtime.policy(ctx, 1)
	require.True(t, enabled)
	require.NoError(t, runtime.recordProbationSuccess(ctx, 1, p, "one-completed"))
	require.NoError(t, runtime.recordProbationSuccess(ctx, 1, p, "one-completed"))
	meta, err := readProviderHealthProbation(ctx, db, 1)
	require.NoError(t, err)
	require.Len(t, meta.Successes, 1, "one completed logical request is counted only once")
	// One attributable real failure during probation relatches immediately.
	cacheStore.failures = 1
	require.NoError(t, svc.reconcileHealthProbation(ctx, h, now.Add(6*time.Second)))
	require.Equal(t, "recovering", state().Phase)
	meta, err = readProviderHealthProbation(ctx, db, 1)
	require.NoError(t, err)
	require.Equal(t, 1, meta.Relapses)
	require.NotEmpty(t, meta.FailureReason)
	require.WithinDuration(t, now.Add(6*time.Second).Add(2*time.Duration(h.Policy.RecoveryDelaySeconds)*time.Second), *state().NextProbeAt, time.Second)
	// Reset the in-memory evidence for the fresh observation generation.
	cacheStore.failures = 0
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(7*time.Second)))
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(8*time.Second)))
	h = state()
	require.True(t, h.HealthProbation)
	_, err = db.ExecContext(ctx, `INSERT INTO usage_logs(account_id,api_key_id,request_id,created_at,stream,first_token_ms) VALUES
 (1,1,'client:two',$1,true,100),(1,1,'client:three',$1,true,100),(1,1,'client:four',$1,true,100)`, now.Add(9*time.Second))
	require.NoError(t, err)
	require.NoError(t, svc.reconcileHealthProbation(ctx, h, now.Add(10*time.Second)))
	require.True(t, state().HealthProbation, "partial usage records cannot graduate health probation")
	p, enabled = runtime.policy(ctx, 1)
	require.True(t, enabled)
	for _, request := range []string{"completed-two", "completed-three", "completed-four"} {
		require.NoError(t, runtime.recordProbationSuccess(ctx, 1, p, request))
	}
	require.NoError(t, svc.reconcileHealthProbation(ctx, h, now.Add(10*time.Second)))
	require.False(t, state().HealthProbation)
	require.Empty(t, cacheStore.tokens)

	// An explicit administrator recovery clears provider quarantine and the
	// one-request probation limiter instead of returning to probation.
	require.NoError(t, svc.enterHybridRecoveryWithGeneration(ctx, state(), "", "manual recovery fixture", now.Add(11*time.Second)))
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(12*time.Second)))
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(13*time.Second)))
	require.True(t, state().HealthProbation)
	require.NotEmpty(t, cacheStore.tokens[1])
	require.NoError(t, runtime.ResetAccountHealthForManualRecovery(ctx, 1))
	require.Equal(t, "observing", state().Phase)
	require.False(t, state().HealthProbation)
	require.Empty(t, state().Token)
	require.Empty(t, state().Reason)
	require.Empty(t, cacheStore.tokens)
	var schedulable bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT schedulable FROM accounts WHERE id=1`).Scan(&schedulable))
	require.True(t, schedulable)

	// Explicitly disabling health monitoring during probation releases both the
	// durable limiter and Redis immediately, without waiting for another tick.
	require.NoError(t, svc.enterHybridRecoveryWithGeneration(ctx, state(), "", "new failure", now.Add(11*time.Second)))
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(12*time.Second)))
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, state(), true, &fast, "", now.Add(13*time.Second)))
	staleProbation := state()
	require.True(t, staleProbation.HealthProbation)
	policy := staleProbation.Policy
	policy.Enabled = false
	disabled, err := svc.SaveAccountHealthPolicy(ctx, 18, 1, policy)
	require.NoError(t, err)
	require.False(t, disabled.HealthProbation)
	require.Empty(t, cacheStore.tokens)
	require.NoError(t, svc.reconcileHealthProbation(ctx, staleProbation, now.Add(14*time.Second)))
	require.Empty(t, cacheStore.tokens, "a stale runner cannot republish a disabled limiter")
	policy.Enabled = true
	_, err = svc.SaveAccountHealthPolicy(ctx, 18, 1, policy)
	require.NoError(t, err)
	// A stale probe result cannot re-enable an account disabled by its administrator.
	require.NoError(t, svc.enterHybridRecoveryWithGeneration(ctx, state(), "", "relapse", now.Add(11*time.Second)))
	stale := state()
	_, err = db.ExecContext(ctx, `UPDATE accounts SET status='disabled',schedulable=false,extra=extra || '{"sub2api_admin_account_state_generation":"manual-new"}'::jsonb WHERE id=1`)
	require.NoError(t, err)
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, stale, true, &fast, "", now.Add(12*time.Second)))
	var status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=1`).Scan(&status))
	require.Equal(t, "disabled", status)
}
