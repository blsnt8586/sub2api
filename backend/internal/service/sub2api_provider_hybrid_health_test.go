//go:build unit

package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/sub2apiproviderprobetargetrun"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	cache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

func TestHybridObserveUsesAccountThresholdsAndFreshEvidence(t *testing.T) {
	now := time.Now().UTC()
	p := DefaultProviderAccountHealthPolicy()
	require.Equal(t, 25000, p.DegradedLatencyMS)
	require.Equal(t, 1, p.FailureThreshold)
	require.Equal(t, 3, p.AccountFailureThreshold)
	require.Equal(t, 2, p.DegradedThreshold)
	require.Equal(t, 5, p.AccountDegradedThreshold)
	require.Equal(t, 300, p.WindowSeconds)
	require.Equal(t, 300, p.RecoveryDelaySeconds)
	h := ProviderAccountHealthState{Policy: p, ObserveSince: now.Add(-10 * time.Minute)}
	failure := func(user int64, seconds int) providerPassiveRequest {
		return providerPassiveRequest{UserID: user, RequestID: fmt.Sprintf("u%d-r%d", user, seconds), At: now.Add(-time.Duration(seconds) * time.Second), Failure: true}
	}
	slow := 60001
	fast := 100
	cases := []struct {
		name      string
		events    []providerPassiveRequest
		threshold int
		trip      bool
	}{
		{"no traffic", nil, 3, false},
		{"one failure waits with default", []providerPassiveRequest{failure(1, 1)}, 3, false},
		{"two failures for one user do not quarantine account", []providerPassiveRequest{failure(1, 1), failure(1, 2)}, 3, false},
		{"three failures for one user only isolate that user", []providerPassiveRequest{failure(1, 1), failure(1, 2), failure(1, 3)}, 3, false},
		{"three failures for different users quarantine account", []providerPassiveRequest{failure(1, 1), failure(2, 2), failure(3, 3)}, 3, true},
		{"custom threshold waits", []providerPassiveRequest{failure(1, 1), failure(1, 2), failure(1, 3)}, 4, false},
		{"success does not erase account failures", []providerPassiveRequest{failure(2, 4), failure(3, 3), {UserID: 1, RequestID: "ok", At: now.Add(-2 * time.Second), Latency: &fast}, failure(1, 1)}, 3, true},
		{"single timeout does not quarantine", []providerPassiveRequest{{UserID: 1, RequestID: "slow", At: now.Add(-time.Second), Latency: &slow}}, 3, false},
		{"three timeouts quarantine", []providerPassiveRequest{{UserID: 1, RequestID: "slow-1", At: now.Add(-3 * time.Second), Latency: &slow}, {UserID: 2, RequestID: "slow-2", At: now.Add(-2 * time.Second), Latency: &slow}, {UserID: 3, RequestID: "slow-3", At: now.Add(-time.Second), Latency: &slow}}, 3, true},
		{"old failures ignored", []providerPassiveRequest{failure(1, 301), failure(1, 302), failure(1, 303)}, 3, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h.Policy.AccountFailureThreshold = tc.threshold
			_, reason := hybridObserve(h, tc.events, now)
			require.Equal(t, tc.trip, reason != "")
		})
	}
	h.ObserveSince = now
	_, reason := hybridObserve(h, []providerPassiveRequest{failure(1, 1), failure(1, 2), failure(1, 3)}, now)
	require.Empty(t, reason, "successful recovery must not relatch old failures")
	other := h
	other.ObserveSince = now.Add(-time.Hour)
	other.Policy.AccountFailureThreshold = 1
	_, reason = hybridObserve(other, []providerPassiveRequest{failure(1, 1)}, now)
	require.NotEmpty(t, reason, "each account uses its own settings")
}

func TestHybridPolicyValidation(t *testing.T) {
	p := DefaultProviderAccountHealthPolicy()
	require.NoError(t, p.Validate())
	for _, limit := range []int{0, -1, 99, 600001} {
		invalid := p
		invalid.FirstOutputTimeoutMS = limit
		require.Error(t, invalid.Validate())
	}
	require.Equal(t, 1, p.TimelineBucketMinutes)
	for _, minutes := range []int{0, 7, 61} {
		invalid := p
		invalid.TimelineBucketMinutes = minutes
		require.Error(t, invalid.Validate())
	}
	p.TimeoutMS = 100
	require.Error(t, p.Validate())
	p = DefaultProviderAccountHealthPolicy()
	p.RecoverySuccesses = 0
	require.Error(t, p.Validate())
	p = DefaultProviderAccountHealthPolicy()
	p.ProbeIntervalSeconds = 1
	require.Error(t, p.Validate())
	p = DefaultProviderAccountHealthPolicy()
	p.RecoveryDelaySeconds = 0
	require.Error(t, p.Validate())
}

func TestHybridDegradedPolicyDefaultsAndRecoveryThreshold(t *testing.T) {
	p := DefaultProviderAccountHealthPolicy()
	// Older JSON adds the new controls without replacing a custom latency setting.
	require.NoError(t, json.Unmarshal([]byte(`{"degraded_latency_ms":35000,"timeout_ms":45000,"account_failure_threshold":7}`), &p))
	require.Equal(t, 2, p.DegradedThreshold)
	require.Equal(t, 5, p.AccountDegradedThreshold)
	require.Equal(t, 7, p.AccountFailureThreshold)
	require.Equal(t, 35000, p.recoveryLatencyLimitMS())
	for _, change := range []func(*ProviderAccountHealthPolicy){
		func(p *ProviderAccountHealthPolicy) { p.DegradedThreshold = -1 },
		func(p *ProviderAccountHealthPolicy) { p.DegradedThreshold = 101 },
		func(p *ProviderAccountHealthPolicy) { p.AccountDegradedThreshold = -1 },
		func(p *ProviderAccountHealthPolicy) { p.AccountDegradedThreshold = 10001 },
	} {
		invalid := p
		change(&invalid)
		require.Error(t, invalid.Validate())
	}
	p.DegradedThreshold, p.AccountDegradedThreshold = 0, 0
	require.NoError(t, p.Validate())
	require.Equal(t, p.TimeoutMS, p.recoveryLatencyLimitMS(), "disabling both slow rules preserves timeout recovery")
}

func TestHybridObserveDegradationDoesNotFabricateFailures(t *testing.T) {
	now := time.Now()
	p := DefaultProviderAccountHealthPolicy()
	h := ProviderAccountHealthState{Policy: p, ObserveSince: now.Add(-time.Hour)}
	slow := 28000
	events := make([]providerPassiveRequest, 0, 5)
	for i := 0; i < 5; i++ {
		events = append(events, providerPassiveRequest{UserID: int64(i + 1), RequestID: fmt.Sprint(i), At: now.Add(-time.Duration(i+1) * time.Second), Latency: &slow})
	}
	o, reason := hybridObserve(h, events[:4], now)
	require.Empty(t, reason)
	require.Equal(t, "degraded", o.Status)
	o, reason = hybridObserve(h, events, now)
	require.Contains(t, reason, "5 distinct users with degraded requests")
	require.Zero(t, o.Failures, "successful slow responses stay successful in usage metrics")
	_, reason = hybridObserve(h, append(events[:4], events[0]), now)
	require.Empty(t, reason, "duplicate evidence must not count twice")
	h.Policy.AccountDegradedThreshold = 0
	_, reason = hybridObserve(h, events, now)
	require.Empty(t, reason)
	h.Policy = p
	h.ObserveSince = now
	_, reason = hybridObserve(h, events, now)
	require.Empty(t, reason, "old slow responses cannot relatch a recovered account")
}

type hybridTestAccountRepo struct {
	Sub2APIAccountRepository
	db *sql.DB
}

type providerHealthCacheSimulation struct {
	seen          map[string]struct{}
	failedUsers   map[int64]struct{}
	degradedUsers map[int64]struct{}
	failures      int
	degraded      int
}

func (c *providerHealthCacheSimulation) ObserveProviderRequestHealth(_ context.Context, e ProviderRequestHealthEvent) error {
	if c.seen == nil {
		c.seen = map[string]struct{}{}
	}
	if _, ok := c.seen[e.RequestID]; ok {
		return nil
	}
	c.seen[e.RequestID] = struct{}{}
	if c.failedUsers == nil {
		c.failedUsers, c.degradedUsers = map[int64]struct{}{}, map[int64]struct{}{}
	}
	if e.Failed {
		c.failedUsers[e.UserID] = struct{}{}
		c.failures = len(c.failedUsers)
	} else if e.Degraded {
		c.degradedUsers[e.UserID] = struct{}{}
		c.degraded = len(c.degradedUsers)
	}
	return nil
}
func (*providerHealthCacheSimulation) ProviderSessionAvoidances(context.Context, string, time.Time) ([]ProviderSessionAvoidance, error) {
	return nil, nil
}
func (*providerHealthCacheSimulation) ResolveProviderUserRotations(context.Context, string, []ProviderSessionAvoidance) error {
	return nil
}
func (c *providerHealthCacheSimulation) ProviderRecentFailures(context.Context, int64, string, time.Time, int) (int, error) {
	return c.failures, nil
}
func (c *providerHealthCacheSimulation) ProviderRecentDegradations(context.Context, int64, string, time.Time, int) (int, error) {
	return c.degraded, nil
}

func (r hybridTestAccountRepo) GetByID(ctx context.Context, id int64) (*Account, error) {
	a := &Account{ID: id, Sub2APITestModel: providerProbeStringPtr("test-model")}
	var providerID int64
	var raw []byte
	err := r.db.QueryRowContext(ctx, `SELECT provider_id,status,schedulable,extra,COALESCE(temp_unschedulable_reason,''),provider_api_key_id,remote_group_id FROM accounts WHERE id=$1`, id).Scan(&providerID, &a.Status, &a.Schedulable, &raw, &a.TempUnschedulableReason, &a.ProviderAPIKeyID, &a.RemoteGroupID)
	if err == nil {
		err = json.Unmarshal(raw, &a.Extra)
	}
	a.ProviderID = &providerID
	return a, err
}

func TestHybridHealthPostgresQuarantineRecoveryAndOwnership(t *testing.T) {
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
	s := &Sub2APIProviderProbeService{db: db, accountRepo: hybridTestAccountRepo{db: db}}
	require.NoError(t, s.initializeAccountHealth(ctx, 18))
	states := func() map[int64]ProviderAccountHealthState {
		v, e := s.accountHealthStates(ctx, 18)
		require.NoError(t, e)
		return v
	}
	block := func(id int64) string {
		var b string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COALESCE(temp_unschedulable_reason,'') FROM accounts WHERE id=$1`, id).Scan(&b))
		return b
	}
	now := time.Now().UTC()
	latency := 100
	require.NoError(t, s.enterHybridRecovery(ctx, states()[1], "3 failures", now))
	h := states()[1]
	require.Equal(t, "recovering", h.Phase)
	require.Equal(t, "observing", states()[2].Phase)
	require.Equal(t, "hybrid health: "+h.Token, block(1))
	require.WithinDuration(t, now.Add(5*time.Minute), *h.NextProbeAt, time.Second)
	var status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=1`).Scan(&status))
	require.Equal(t, "error", status)
	var blocked bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT temp_unschedulable_until>NOW()+interval '1 year' FROM accounts WHERE id=1`).Scan(&blocked))
	require.True(t, blocked, "time passing must not automatically admit user traffic")
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, h, true, &latency, "", now.Add(time.Minute)))
	require.Equal(t, 1, states()[1].RecoverySuccesses)
	require.NotEmpty(t, block(1))
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, h, true, &latency, "duplicate completion", now.Add(time.Minute)))
	require.Equal(t, 1, states()[1].RecoverySuccesses, "a duplicate completion must not count twice")
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, states()[1], false, &latency, "probe failed", now.Add(2*time.Minute)))
	require.Zero(t, states()[1].RecoverySuccesses)
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, states()[1], true, &latency, "", now.Add(3*time.Minute)))
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, states()[1], true, &latency, "", now.Add(4*time.Minute)))
	require.Equal(t, "observing", states()[1].Phase)
	require.Empty(t, block(1))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=1`).Scan(&status))
	require.Equal(t, "active", status)
	// Recovery tests use only a quarantined account and stop immediately after
	// the configured consecutive successes. No external model requests occur.
	probe := &hybridProbeRunnerStub{}
	s.accountTest = probe
	s.probeRepo = &hybridProbeRepoStub{}
	_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET observe_since=NOW()-interval '1 hour' WHERE account_id=2`)
	require.NoError(t, err)
	answerPrompt := "configured answer challenge"
	target := &ent.Sub2APIProviderProbeTarget{
		ID: 2, ProviderID: 18, AccountID: 2,
		AnswerProbeEnabled: true, AnswerProbePrompt: &answerPrompt,
	}
	require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[2], target))
	require.Zero(t, probe.calls)
	require.NoError(t, s.enterHybridRecovery(ctx, states()[2], "test incident", now))
	require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[2], target))
	require.Zero(t, probe.calls, "quarantined account must wait before active probing")
	_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET next_probe_at=NOW()-interval '1 second' WHERE account_id=2`)
	require.NoError(t, err)
	require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[2], target))
	require.Equal(t, 1, probe.calls)
	require.Zero(t, probe.answerCalls, "recovery must use a health probe, not the configured answer challenge")
	require.Equal(t, 1, states()[2].RecoverySuccesses)
	require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[2], target))
	require.Equal(t, 1, probe.calls, "honor next probe time")
	_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET next_probe_at=NOW()-interval '1 second' WHERE account_id=2`)
	require.NoError(t, err)
	probe.fail = true
	require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[2], target))
	require.Equal(t, 2, probe.calls)
	require.Zero(t, states()[2].RecoverySuccesses)
	probe.fail = false
	for i := 0; i < 2; i++ {
		_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET next_probe_at=NOW()-interval '1 second' WHERE account_id=2`)
		require.NoError(t, err)
		require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[2], target))
	}
	require.Equal(t, "observing", states()[2].Phase)
	require.Empty(t, block(2))
	require.Equal(t, 4, probe.calls)
	require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[2], target))
	require.Equal(t, 4, probe.calls, "healthy account never actively probes")
	// Changing display cadence must preserve the recovery streak and due time.
	displayBefore := states()[1]
	displayPolicy := displayBefore.Policy
	displayPolicy.TimelineBucketMinutes = 5
	_, err = s.SaveAccountHealthPolicy(ctx, 18, 1, displayPolicy)
	require.NoError(t, err)
	displayAfter := states()[1]
	require.Equal(t, 5, displayAfter.Policy.TimelineBucketMinutes)
	require.Equal(t, displayBefore.Revision, displayAfter.Revision)
	require.Equal(t, displayBefore.ObserveSince, displayAfter.ObserveSince)
	require.Equal(t, displayBefore.NextProbeAt, displayAfter.NextProbeAt)
	require.Equal(t, displayBefore.RecoverySuccesses, displayAfter.RecoverySuccesses)
	// Stale result cannot undo a later incident.
	require.NoError(t, s.enterHybridRecovery(ctx, states()[1], "next incident", now.Add(5*time.Minute)))
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, h, true, &latency, "", now.Add(6*time.Minute)))
	require.Equal(t, "recovering", states()[1].Phase)
	// Policy update invalidates in-flight responses.
	old := states()[1]
	p := old.Policy
	p.RecoverySuccesses = 3
	_, err = s.SaveAccountHealthPolicy(ctx, 18, 1, p)
	require.NoError(t, err)
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, old, true, &latency, "", now.Add(7*time.Minute)))
	require.Zero(t, states()[1].RecoverySuccesses)
	// Manual disable/status wins even over an otherwise successful probe.
	current := states()[1]
	_, err = db.ExecContext(ctx, `UPDATE accounts SET status='disabled',schedulable=false,extra='{"sub2api_admin_account_state_generation":"manual"}' WHERE id=1`)
	require.NoError(t, err)
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, current, true, &latency, "", now.Add(8*time.Minute)))
	require.Zero(t, states()[1].RecoverySuccesses)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=1`).Scan(&status))
	require.Equal(t, "disabled", status)
	// A changed group cannot be released using the old group's result.
	_, err = db.ExecContext(ctx, `UPDATE accounts SET remote_group_id=99 WHERE id=1`)
	require.NoError(t, err)
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, current, true, &latency, "", now.Add(9*time.Minute)))
	require.Equal(t, "recovering", states()[1].Phase)
	// Explicit policy disable releases only this health monitor's own latch.
	p.Enabled = false
	_, err = s.SaveAccountHealthPolicy(ctx, 18, 1, p)
	require.NoError(t, err)
	require.Empty(t, block(1))
	require.Equal(t, "observing", states()[1].Phase)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=1`).Scan(&status))
	require.Equal(t, "disabled", status)
	// A foreign block is never adopted or cleared.
	_, err = db.ExecContext(ctx, `UPDATE accounts SET temp_unschedulable_reason='admin pause',temp_unschedulable_until=NOW()+interval '1 hour' WHERE id=2`)
	require.NoError(t, err)
	require.NoError(t, s.enterHybridRecovery(ctx, states()[2], "failure", now))
	require.Equal(t, "observing", states()[2].Phase)
	p2 := states()[2].Policy
	p2.Enabled = false
	_, err = s.SaveAccountHealthPolicy(ctx, 18, 2, p2)
	require.NoError(t, err)
	require.Equal(t, "admin pause", block(2))
	providerID := int64(18)
	account3 := &Account{ID: 3, ProviderID: &providerID}
	healthCache := &providerHealthCacheSimulation{}
	runtime := &ProviderRequestHealthService{db: db, cache: healthCache, policies: cache.New(time.Minute, time.Minute)}
	makeFailure := func(userID int64, requestID string) {
		requestCtx := context.WithValue(ctx, ctxkey.UserID, userID)
		ginCtx, _ := gin.CreateTestContext(nil)
		ginCtx.Request = httptest.NewRequest("POST", "/v1/messages", nil).WithContext(requestCtx)
		ginCtx.Set("provider_health_request_nonce", requestID)
		started := time.Now().UTC()
		runtime.Observe(requestCtx, ginCtx, account3, 5, "same-session", started, false, true, nil, &UpstreamFailoverError{StatusCode: 502})
	}
	makeFailure(700, "failure-1")
	makeFailure(700, "failure-1") // duplicate observation of one logical request
	require.Equal(t, "observing", states()[3].Phase)
	for i := 0; i < 10; i++ {
		makeFailure(700, fmt.Sprintf("repeat-%d", i))
	}
	require.Equal(t, "observing", states()[3].Phase)
	require.Equal(t, 1, healthCache.failures)
	makeFailure(701, "failure-2")
	require.Equal(t, "observing", states()[3].Phase)
	makeFailure(702, "failure-3")
	require.Equal(t, "recovering", states()[3].Phase)
	require.NotEmpty(t, block(3))
	require.Equal(t, 3, healthCache.failures)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=3`).Scan(&status))
	require.Equal(t, "error", status)
	require.True(t, states()[3].NextProbeAt.After(time.Now().Add(4*time.Minute)))
	// Successful-but-slow requests alone can pause an account, independently
	// from the existing error path. No HTTP output or billing is rewritten.
	slowCache := &providerHealthCacheSimulation{}
	slowRuntime := &ProviderRequestHealthService{db: db, cache: slowCache, policies: cache.New(time.Minute, time.Minute)}
	makeSlow := func(userID int64, requestID string) {
		requestCtx := context.WithValue(ctx, ctxkey.UserID, userID)
		writer := httptest.NewRecorder()
		ginCtx, _ := gin.CreateTestContext(writer)
		ginCtx.Set("provider_health_request_nonce", requestID)
		latency := 32000
		slowRuntime.Observe(requestCtx, ginCtx, &Account{ID: 4, ProviderID: &providerID}, 5, "slow-session", time.Now(), true, true, &latency, nil)
		require.Empty(t, writer.Body.String())
	}
	for i := 0; i < 4; i++ {
		makeSlow(int64(700+i), fmt.Sprintf("slow-%d", i))
	}
	makeSlow(700, "slow-0")
	require.Equal(t, "observing", states()[4].Phase)
	makeSlow(704, "slow-4")
	require.Equal(t, "recovering", states()[4].Phase)
	require.Contains(t, states()[4].Reason, "5 distinct users with degraded requests")
	require.Zero(t, slowCache.failures)
	require.Equal(t, 5, slowCache.degraded)
	require.WithinDuration(t, time.Now().Add(5*time.Minute), *states()[4].NextProbeAt, 2*time.Second)
	// A successful 35-second probe is still degraded and must not recover traffic.
	stillSlow := 35000
	require.NoError(t, s.finishHybridRecoveryProbe(ctx, states()[4], true, &stillSlow, "", time.Now()))
	require.Zero(t, states()[4].RecoverySuccesses)
	require.Equal(t, "unhealthy", states()[4].LastProbeStatus)
	require.NotEmpty(t, block(4))
	probe.latency = 35000
	_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET next_probe_at=NOW()-interval '1 second' WHERE account_id=4`)
	require.NoError(t, err)
	require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[4], &ent.Sub2APIProviderProbeTarget{ID: 4, ProviderID: 18, AccountID: 4}))
	require.Zero(t, states()[4].RecoverySuccesses)
	probe.latency = 50
	for i := 0; i < 2; i++ {
		_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET next_probe_at=NOW()-interval '1 second' WHERE account_id=4`)
		require.NoError(t, err)
		require.NoError(t, s.runHybridRecoveryProbe(ctx, states()[4], &ent.Sub2APIProviderProbeTarget{ID: 4, ProviderID: 18, AccountID: 4}))
	}
	require.Equal(t, "observing", states()[4].Phase)
	require.Empty(t, block(4))

	// A single native/custom-code error stops traffic before the request counter
	// can reach its threshold. Exercise the real scanner with no Redis evidence.
	_, err = db.ExecContext(ctx, `INSERT INTO accounts(id,provider_id,status,schedulable,error_message,extra) VALUES
 (373,99,'error',false,'Custom error code 502: Upstream access forbidden','{"sub2api_runtime_recoverable_account_error":true}'),
 (374,99,'error',false,'manual error','{}'),
 (376,99,'disabled',false,'manual pause','{"sub2api_runtime_recoverable_account_error":true}'),
 (377,99,'active',true,'','{"sub2api_runtime_recoverable_account_error":true}'),
 (378,99,'error',false,'legacy probe error','{"sub2api_probe_managed_account_status":true}'),
 (379,99,'error',false,'monitor disabled','{"sub2api_runtime_recoverable_account_error":true}'),
 (380,99,'error',false,'cleared during scan','{"sub2api_runtime_recoverable_account_error":true}');`)
	require.NoError(t, err)
	var targets []*ent.Sub2APIProviderProbeTarget
	for _, id := range []int64{373, 374, 376, 377, 378, 379, 380} {
		targets = append(targets, &ent.Sub2APIProviderProbeTarget{ID: id, AccountID: id, ProviderID: 99})
	}
	recoveryProbe := &hybridProbeRunnerStub{}
	recovery := &Sub2APIProviderProbeService{db: db, accountRepo: hybridTestAccountRepo{db: db}, probeRepo: &hybridProbeRepoStub{targets: targets}, accountTest: recoveryProbe}
	require.NoError(t, recovery.initializeAccountHealth(ctx, 99))
	readRecovery := func() map[int64]ProviderAccountHealthState {
		v, e := recovery.accountHealthStates(ctx, 99)
		require.NoError(t, e)
		return v
	}
	_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET policy=jsonb_set(policy,'{enabled}','false') WHERE account_id=379`)
	require.NoError(t, err)
	// Stale scans cannot re-quarantine a cleared account, even if its marker
	// has not yet been removed by the clearing path.
	stale := readRecovery()[380]
	_, err = db.ExecContext(ctx, `UPDATE accounts SET status='active',schedulable=true WHERE id=380`)
	require.NoError(t, err)
	require.NoError(t, recovery.enterHybridRecoveryState(ctx, stale, "", "", time.Now(), true))
	require.Equal(t, "observing", readRecovery()[380].Phase)
	beforeScan := time.Now()
	require.NoError(t, recovery.runHybridAccountHealth(ctx, 99))
	for _, id := range []int64{373, 378} {
		state := readRecovery()[id]
		require.Equal(t, "recovering", state.Phase)
		require.NotNil(t, state.NextProbeAt)
		require.False(t, state.NextProbeAt.Before(beforeScan))
		require.False(t, state.NextProbeAt.After(time.Now()), "already stopped accounts must not wait another five minutes")
	}
	for _, id := range []int64{374, 376, 377, 379, 380} {
		require.Equal(t, "observing", readRecovery()[id].Phase)
	}
	grokTarget := targets[0]
	require.False(t, grokTarget.Enabled, "legacy probe switch must not gate recovery")
	recoveryProbe.fail = true
	require.NoError(t, recovery.runHybridRecoveryProbe(ctx, readRecovery()[373], grokTarget))
	require.Equal(t, 1, recoveryProbe.calls)
	require.Zero(t, readRecovery()[373].RecoverySuccesses)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=373`).Scan(&status))
	require.Equal(t, "error", status)
	require.NoError(t, recovery.runHybridRecoveryProbe(ctx, readRecovery()[373], grokTarget))
	require.Equal(t, 1, recoveryProbe.calls, "failed probes must respect retry interval")
	recoveryProbe.fail = false
	for i := 0; i < 2; i++ {
		_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET next_probe_at=NOW()-interval '1 second' WHERE account_id=373`)
		require.NoError(t, err)
		require.NoError(t, recovery.runHybridRecoveryProbe(ctx, readRecovery()[373], grokTarget))
		if i == 0 {
			require.Equal(t, "recovering", readRecovery()[373].Phase)
		}
	}
	var message string
	var schedulable bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status,schedulable,error_message FROM accounts WHERE id=373`).Scan(&status, &schedulable, &message))
	require.Equal(t, "active", status)
	require.True(t, schedulable)
	require.Empty(t, message)
	require.Equal(t, "observing", readRecovery()[373].Phase)
	require.NoError(t, recovery.runHybridRecoveryProbe(ctx, readRecovery()[373], grokTarget))
	require.Equal(t, 3, recoveryProbe.calls, "stop recovery probes after successful recovery")
	// Restart/read retains independent account settings.
	restarted := &Sub2APIProviderProbeService{db: db}
	persisted, err := restarted.accountHealthStates(ctx, 18)
	require.NoError(t, err)
	require.Equal(t, 3, persisted[1].Policy.RecoverySuccesses)
	require.False(t, persisted[2].Policy.Enabled)
	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduler_outbox`).Scan(&count))
	require.GreaterOrEqual(t, count, 4)
}

func TestProviderRecoveryPostgresRebindInvalidatesPendingProbe(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PASSIVE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PASSIVE_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint PRIMARY KEY,provider_id bigint,provider_api_key_id bigint,remote_group_id bigint,
 error_message text DEFAULT '',status text DEFAULT 'active',schedulable boolean DEFAULT true,extra jsonb DEFAULT '{}'::jsonb,deleted_at timestamptz,
 temp_unschedulable_until timestamptz,temp_unschedulable_reason text DEFAULT '',updated_at timestamptz DEFAULT NOW());
 CREATE TEMP TABLE scheduler_outbox(event_type text,account_id bigint);
 CREATE TEMP TABLE provider_account_hybrid_health(account_id bigint PRIMARY KEY,provider_id bigint,policy jsonb,revision bigint DEFAULT 1,
 phase text DEFAULT 'observing',observe_since timestamptz DEFAULT NOW(),quarantine_token text DEFAULT '',admin_generation text DEFAULT '',reason text DEFAULT '',
 recovery_successes int DEFAULT 0,last_probe_at timestamptz,last_probe_status text DEFAULT '',last_probe_latency_ms int,next_probe_at timestamptz,probe_failures int NOT NULL DEFAULT 0,probe_failure_class text NOT NULL DEFAULT '',updated_at timestamptz DEFAULT NOW());
 INSERT INTO accounts(id,provider_id,provider_api_key_id,remote_group_id,extra) VALUES(1,18,42,7,'{"sub2api_provider_account_binding_generation":"old"}');`)
	require.NoError(t, err)
	svc := &Sub2APIProviderProbeService{db: db}
	require.NoError(t, svc.initializeAccountHealth(ctx, 18))
	read := func() ProviderAccountHealthState {
		t.Helper()
		states, err := svc.accountHealthStates(ctx, 18)
		require.NoError(t, err)
		return states[1]
	}
	now, latency := time.Now().UTC(), 100
	require.NoError(t, svc.enterHybridRecovery(ctx, read(), "incident", now))
	pending := read()
	require.Equal(t, "recovering", pending.Phase)
	// A detach/rebind can return to exactly the same provider/key/group IDs.
	_, err = db.ExecContext(ctx, `UPDATE accounts SET extra=jsonb_set(extra,'{sub2api_provider_account_binding_generation}','"new"') WHERE id=1`)
	require.NoError(t, err)
	require.NoError(t, svc.finishHybridRecoveryProbe(ctx, pending, true, &latency, "", now.Add(time.Minute)))
	require.Zero(t, read().RecoverySuccesses, "old-binding probe success must not advance new-binding recovery")
	require.NoError(t, svc.refreshHybridRecoveryIdentity(ctx, read()))
	current := read()
	require.Greater(t, current.Revision, pending.Revision)
	require.NotEqual(t, pending.AdminGeneration, current.AdminGeneration)
	require.Zero(t, current.RecoverySuccesses)
	for i := 1; i <= current.Policy.RecoverySuccesses; i++ {
		require.NoError(t, svc.finishHybridRecoveryProbe(ctx, read(), true, &latency, "", now.Add(time.Duration(i+1)*time.Minute)))
	}
	require.Equal(t, "observing", read().Phase)
	var status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=1`).Scan(&status))
	require.Equal(t, StatusActive, status)
}

type hybridProbeRunnerStub struct {
	calls       int
	answerCalls int
	fail        bool
	latency     int
}

func (r *hybridProbeRunnerStub) RunProbeTestBackground(_ context.Context, _ int64, model string) (*ScheduledTestResult, error) {
	r.calls++
	status := "success"
	if r.fail {
		status = "failed"
	}
	latency := r.latency
	if latency == 0 {
		latency = 50
	}
	return &ScheduledTestResult{Status: status, LatencyMs: int64(latency), FinishedAt: time.Now().UTC()}, nil
}

func (r *hybridProbeRunnerStub) RunAnswerProbeBackground(_ context.Context, _ int64, model, _ string) (*ScheduledTestResult, error) {
	r.answerCalls++
	return &ScheduledTestResult{Status: "success", LatencyMs: 50, ResponseText: "challenge answer", FinishedAt: time.Now().UTC()}, nil
}

type hybridProbeRepoStub struct {
	Sub2APIProviderProbeRepository
	targets []*ent.Sub2APIProviderProbeTarget
}

func (r *hybridProbeRepoStub) GetConfig(context.Context, int64) (*ent.Sub2APIProviderProbeConfig, error) {
	return &ent.Sub2APIProviderProbeConfig{}, nil
}
func (r *hybridProbeRepoStub) ListTargets(context.Context, int64) ([]*ent.Sub2APIProviderProbeTarget, error) {
	return r.targets, nil
}

func (r hybridTestAccountRepo) ListByProviderID(ctx context.Context, providerID int64) ([]Account, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM accounts WHERE provider_id=$1 AND deleted_at IS NULL`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID); err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	return accounts, rows.Err()
}

func (r *hybridProbeRepoStub) CreateTargetRun(_ context.Context, i *Sub2APIProviderProbeTargetRunInput) (*ent.Sub2APIProviderProbeTargetRun, error) {
	return &ent.Sub2APIProviderProbeTargetRun{TargetID: i.TargetID, AccountID: i.AccountID, Status: sub2apiproviderprobetargetrun.Status(i.Status), LatencyMs: i.LatencyMS, FinishedAt: i.FinishedAt}, nil
}
func (r *hybridProbeRepoStub) MarkTargetRun(context.Context, int64, time.Time, string) error {
	return nil
}
