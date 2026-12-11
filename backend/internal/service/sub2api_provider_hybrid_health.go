package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/google/uuid"
)

// A separate per-account policy replaces provider-wide passive enforcement.
// Healthy accounts generate no model tests. Only a latched quarantine permits
// automatic recovery tests; an elapsed timer never admits user traffic.
type ProviderAccountHealthPolicy struct {
	CacheProtection       ProviderCacheProtectionPolicy `json:"cache_protection"`
	TimelineBucketMinutes int                           `json:"timeline_bucket_minutes"`
	Enabled               bool                          `json:"enabled"`
	WindowSeconds         int                           `json:"window_seconds"`
	MinimumSamples        int                           `json:"minimum_samples"`
	DegradedLatencyMS     int                           `json:"degraded_latency_ms"`
	// TimeoutMS marks slow first responses for subsequent user/account routing.
	// FirstOutputTimeoutMS independently limits a still-uncommitted text attempt.
	TimeoutMS            int `json:"timeout_ms"`
	FirstOutputTimeoutMS int `json:"first_output_timeout_ms"`
	// FailureThreshold is retained for persisted-policy compatibility. Any
	// attributable failure now avoids the account for that user immediately.
	FailureThreshold         int `json:"failure_threshold"`
	AccountFailureThreshold  int `json:"account_failure_threshold"`
	DegradedThreshold        int `json:"degraded_threshold"`
	AccountDegradedThreshold int `json:"account_degraded_threshold"`
	RecoveryDelaySeconds     int `json:"recovery_delay_seconds"`
	ProbeIntervalSeconds     int `json:"probe_interval_seconds"`
	ProbeTimeoutSeconds      int `json:"probe_timeout_seconds"`
	RecoverySuccesses        int `json:"recovery_successes"`
}

func DefaultProviderAccountHealthPolicy() ProviderAccountHealthPolicy {
	return ProviderAccountHealthPolicy{CacheProtection: DefaultProviderCacheProtectionPolicy(), TimelineBucketMinutes: 1, Enabled: true, WindowSeconds: 300, MinimumSamples: 3, DegradedLatencyMS: 25000, TimeoutMS: 30000, FirstOutputTimeoutMS: 45000, FailureThreshold: 1, AccountFailureThreshold: 3, DegradedThreshold: 2, AccountDegradedThreshold: 5, RecoveryDelaySeconds: 300, ProbeIntervalSeconds: 60, ProbeTimeoutSeconds: 60, RecoverySuccesses: 2}
}
func (p ProviderAccountHealthPolicy) Validate() error {
	if p.FirstOutputTimeoutMS < 100 || p.FirstOutputTimeoutMS > 600000 {
		return invalidProviderProbeConfig("first-output hard timeout must be between 100 and 600000 ms")
	}
	if err := p.CacheProtection.Validate(); err != nil {
		return err
	}
	if p.TimelineBucketMinutes < 1 || p.TimelineBucketMinutes > 60 || 60%p.TimelineBucketMinutes != 0 {
		return invalidProviderProbeConfig("timeline bucket minutes must divide 60")
	}
	if p.DegradedThreshold < 0 || p.DegradedThreshold > 100 || p.AccountDegradedThreshold < 0 || p.AccountDegradedThreshold > 10000 {
		return invalidProviderProbeConfig("invalid degraded request thresholds")
	}
	if p.WindowSeconds < 60 || p.WindowSeconds > 86400 || p.MinimumSamples < 1 || p.MinimumSamples > 10000 || p.DegradedLatencyMS < 100 || p.TimeoutMS < p.DegradedLatencyMS || p.TimeoutMS > 600000 || p.FailureThreshold < 1 || p.FailureThreshold > 100 || p.AccountFailureThreshold < 1 || p.AccountFailureThreshold > 10000 || p.RecoveryDelaySeconds < 30 || p.RecoveryDelaySeconds > 86400 || p.ProbeIntervalSeconds < 30 || p.ProbeIntervalSeconds > 86400 || p.ProbeTimeoutSeconds < 3 || p.ProbeTimeoutSeconds > 120 || p.RecoverySuccesses < 1 || p.RecoverySuccesses > 20 {
		return invalidProviderProbeConfig("invalid account hybrid health policy")
	}
	return nil
}

func (p ProviderAccountHealthPolicy) recoveryLatencyLimitMS() int {
	// When slow requests can isolate an account, a merely non-timeout probe
	// must not immediately send users back to the same degraded service.
	if p.DegradedThreshold > 0 || p.AccountDegradedThreshold > 0 {
		return p.DegradedLatencyMS
	}
	return p.TimeoutMS
}

type ProviderAccountHealthState struct {
	AccountID          int64                       `json:"account_id"`
	ProviderID         int64                       `json:"provider_id"`
	Policy             ProviderAccountHealthPolicy `json:"policy"`
	Revision           int64                       `json:"revision"`
	Phase              string                      `json:"phase"`
	HealthProbation    bool                        `json:"health_probation"`
	ObserveSince       time.Time                   `json:"observe_since"`
	Token              string                      `json:"-"`
	AdminGeneration    string                      `json:"-"`
	Reason             string                      `json:"reason"`
	RecoverySuccesses  int                         `json:"recovery_successes"`
	LastProbeAt        *time.Time                  `json:"last_probe_at,omitempty"`
	LastProbeStatus    string                      `json:"last_probe_status"`
	LastProbeLatencyMS *int                        `json:"last_probe_latency_ms,omitempty"`
	ProbeFailures      int                         `json:"probe_failures"`
	ProbeFailureClass  string                      `json:"probe_failure_class"`
	NextProbeAt        *time.Time                  `json:"next_probe_at,omitempty"`
}

const hybridStateColumns = `account_id,provider_id,policy,revision,phase,observe_since,quarantine_token,admin_generation,reason,recovery_successes,last_probe_at,last_probe_status,last_probe_latency_ms,next_probe_at,probe_failures,probe_failure_class,
EXISTS(SELECT 1 FROM accounts health_account WHERE health_account.id=provider_account_hybrid_health.account_id AND COALESCE(health_account.extra->'sub2api_health_probation'->>'token','')<>'')`

type hybridScanner interface{ Scan(...any) error }

func scanHybridState(row hybridScanner) (ProviderAccountHealthState, error) {
	var h ProviderAccountHealthState
	var raw []byte
	err := row.Scan(&h.AccountID, &h.ProviderID, &raw, &h.Revision, &h.Phase, &h.ObserveSince, &h.Token, &h.AdminGeneration, &h.Reason, &h.RecoverySuccesses, &h.LastProbeAt, &h.LastProbeStatus, &h.LastProbeLatencyMS, &h.NextProbeAt, &h.ProbeFailures, &h.ProbeFailureClass, &h.HealthProbation)
	if err == nil {
		h.Policy = DefaultProviderAccountHealthPolicy()
		err = json.Unmarshal(raw, &h.Policy)
	}
	return h, err
}
func (s *Sub2APIProviderProbeService) accountHealthStates(ctx context.Context, providerID int64) (map[int64]ProviderAccountHealthState, error) {
	out := map[int64]ProviderAccountHealthState{}
	if s.db == nil {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+hybridStateColumns+` FROM provider_account_hybrid_health WHERE provider_id=$1`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		h, e := scanHybridState(rows)
		if e != nil {
			return nil, e
		}
		out[h.AccountID] = h
	}
	return out, rows.Err()
}
func (s *Sub2APIProviderProbeService) AccountHealthPolicy(ctx context.Context, providerID, accountID int64) (*ProviderAccountHealthState, error) {
	a, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if a.ProviderID == nil || *a.ProviderID != providerID {
		return nil, invalidProviderProbeConfig("account is not linked to provider")
	}
	states, err := s.accountHealthStates(ctx, providerID)
	if err != nil {
		return nil, err
	}
	h, ok := states[accountID]
	if !ok {
		h = ProviderAccountHealthState{AccountID: accountID, ProviderID: providerID, Policy: DefaultProviderAccountHealthPolicy(), Phase: "observing"}
	}
	return &h, nil
}

// Lock account before state in every mutation. This serializes administrator
// edits, rebinding, policy saves and stale in-flight recovery results.
const hybridAccountGenerationSQL = `COALESCE(extra->>'sub2api_admin_account_state_generation','') || '|' || COALESCE(extra->>'sub2api_provider_account_binding_generation','') || '|' || COALESCE(provider_api_key_id,0)::text || '|' || COALESCE(remote_group_id,0)::text`

func hybridLockAccount(ctx context.Context, tx *sql.Tx, providerID, accountID int64) (generation, reason, status string, schedulable bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT `+hybridAccountGenerationSQL+`,CASE WHEN temp_unschedulable_until>NOW() THEN COALESCE(temp_unschedulable_reason,'') ELSE '' END,
 CASE WHEN status='error' AND (extra @> '{"sub2api_runtime_recoverable_account_error":true}' OR extra @> '{"sub2api_probe_managed_account_status":true}') THEN 'active' ELSE status END,
 (schedulable OR (status='error' AND (extra @> '{"sub2api_runtime_recoverable_account_error":true}' OR extra @> '{"sub2api_probe_managed_account_status":true}'))) FROM accounts WHERE id=$1 AND provider_id=$2 AND deleted_at IS NULL FOR UPDATE`, accountID, providerID).Scan(&generation, &reason, &status, &schedulable)
	return
}
func (s *Sub2APIProviderProbeService) SaveAccountHealthPolicy(ctx context.Context, providerID, accountID int64, p ProviderAccountHealthPolicy) (*ProviderAccountHealthState, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if s.db == nil {
		return nil, fmt.Errorf("health database unavailable")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	_, _, _, _, err = hybridLockAccount(ctx, tx, providerID, accountID)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(p)
	// Saving a changed policy invalidates in-flight results. Keep quarantine when
	// enabled; disabling monitoring only clears a block this state still owns.
	old, err := scanHybridState(tx.QueryRowContext(ctx, `SELECT `+hybridStateColumns+` FROM provider_account_hybrid_health WHERE account_id=$1 FOR UPDATE`, accountID))
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil {
		previous := old.Policy
		previous.TimelineBucketMinutes = p.TimelineBucketMinutes
		previous.CacheProtection = p.CacheProtection
		if previous == p {
			_, err = tx.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET policy=$2::jsonb,updated_at=NOW() WHERE account_id=$1`, accountID, string(raw))
			if err != nil {
				return nil, err
			}
			if err = tx.Commit(); err != nil {
				return nil, err
			}
			if (p.CacheProtection.Enabled || old.Policy.CacheProtection.Enabled) && previous.CacheProtection != old.Policy.CacheProtection {
				s.refreshSavedProviderCachePolicy(ctx, accountID, p.CacheProtection)
			}
			return s.AccountHealthPolicy(ctx, providerID, accountID)
		}
	}
	if !p.Enabled && old.Token != "" {
		if err = hybridClearOwnedBlock(ctx, tx, accountID, old.Token); err != nil {
			return nil, err
		}
	}
	var probationToken string
	if !p.Enabled {
		probationToken, err = clearHealthProbationInTransaction(ctx, tx, accountID)
		if err != nil {
			return nil, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO provider_account_hybrid_health(account_id,provider_id,policy) VALUES($1,$2,$3::jsonb)
 ON CONFLICT(account_id) DO UPDATE SET provider_id=EXCLUDED.provider_id,policy=EXCLUDED.policy,revision=provider_account_hybrid_health.revision+1,
 phase=CASE WHEN $4 THEN provider_account_hybrid_health.phase ELSE 'observing' END,
 observe_since=CASE WHEN provider_account_hybrid_health.policy=EXCLUDED.policy THEN provider_account_hybrid_health.observe_since ELSE NOW() END,
 quarantine_token=CASE WHEN $4 THEN provider_account_hybrid_health.quarantine_token ELSE '' END,
 recovery_successes=0,probe_failures=0,probe_failure_class='',next_probe_at=CASE WHEN $4 AND provider_account_hybrid_health.phase='recovering' THEN NOW()+($5 * INTERVAL '1 second') ELSE NULL END,updated_at=NOW()`, accountID, providerID, string(raw), p.Enabled, p.RecoveryDelaySeconds)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if !p.Enabled && old.Token != "" {
		s.invalidateHybridTempCache(ctx, accountID)
		if c := s.healthProbationCache(); c != nil {
			_ = c.ClearProviderHealthProbation(ctx, accountID, old.Token)
		}
	}
	if probationToken != "" {
		if c := s.healthProbationCache(); c != nil {
			_ = c.ClearProviderHealthProbation(ctx, accountID, probationToken)
		}
	}
	if s.rateLimitService != nil && s.rateLimitService.providerHealth != nil {
		s.rateLimitService.providerHealth.policies.Delete(fmt.Sprint(accountID))
	}
	// Apply cache-policy changes immediately, independently from health recovery.
	if p.CacheProtection.Enabled || old.Policy.CacheProtection.Enabled {
		s.refreshSavedProviderCachePolicy(ctx, accountID, p.CacheProtection)
	}
	return s.AccountHealthPolicy(ctx, providerID, accountID)
}
func hybridClearOwnedBlock(ctx context.Context, tx *sql.Tx, accountID int64, token string) error {
	_, err := tx.ExecContext(ctx, `WITH changed AS (UPDATE accounts SET temp_unschedulable_until=NULL,temp_unschedulable_reason='',
 error_message=CASE WHEN status='error' AND (extra @> '{"sub2api_runtime_recoverable_account_error":true}' OR extra @> '{"sub2api_probe_managed_account_status":true}') THEN '' ELSE error_message END,
 status=CASE WHEN status='error' AND (extra @> '{"sub2api_runtime_recoverable_account_error":true}' OR extra @> '{"sub2api_probe_managed_account_status":true}') THEN 'active' ELSE status END,
 schedulable=CASE WHEN status='error' AND (extra @> '{"sub2api_runtime_recoverable_account_error":true}' OR extra @> '{"sub2api_probe_managed_account_status":true}') THEN true ELSE schedulable END,
 extra=COALESCE(extra,'{}'::jsonb)||'{"sub2api_runtime_recoverable_account_error":false,"sub2api_probe_managed_account_status":false}'::jsonb,updated_at=NOW() WHERE id=$1 AND temp_unschedulable_reason=$2 RETURNING id) INSERT INTO scheduler_outbox(event_type,account_id) SELECT $3,id FROM changed`, accountID, "hybrid health: "+token, SchedulerOutboxEventAccountChanged)
	return err
}
func (s *Sub2APIProviderProbeService) initializeAccountHealth(ctx context.Context, providerID int64) error {
	raw, _ := json.Marshal(DefaultProviderAccountHealthPolicy())
	_, err := s.db.ExecContext(ctx, `INSERT INTO provider_account_hybrid_health(account_id,provider_id,policy)
 SELECT id,provider_id,$2::jsonb FROM accounts WHERE provider_id=$1 AND deleted_at IS NULL
 ON CONFLICT(account_id) DO UPDATE SET provider_id=EXCLUDED.provider_id,revision=provider_account_hybrid_health.revision+1,
 observe_since=NOW(),admin_generation='',recovery_successes=0,probe_failures=0,probe_failure_class='',next_probe_at=NOW()
 WHERE provider_account_hybrid_health.provider_id<>EXCLUDED.provider_id`, providerID, string(raw))
	return err
}
func hybridPolicyAsPassive(p ProviderAccountHealthPolicy) ProviderPassivePolicy {
	return ProviderPassivePolicy{WindowSeconds: p.WindowSeconds, MinimumSamples: p.MinimumSamples, DegradedLatencyMS: p.DegradedLatencyMS, BlockLatencyMS: p.TimeoutMS, FailureThreshold: p.FailureThreshold, DegradedErrorRate: 101, BlockErrorRate: 101}
}
func hybridObserve(h ProviderAccountHealthState, events []providerPassiveRequest, now time.Time) (ProviderPassiveObservation, string) {
	o := ProviderPassiveObservation{AccountID: h.AccountID}
	var latencies []int
	// passiveRequestEvents is returned newest-first for the admin timeline. Health
	// decisions must be evaluated oldest-to-newest so a successful request really
	// resets a prior timeout/failure streak.
	ordered := append([]providerPassiveRequest(nil), events...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].At.Equal(ordered[j].At) {
			return ordered[i].RequestID < ordered[j].RequestID
		}
		return ordered[i].At.Before(ordered[j].At)
	})
	trigger := ""
	badUsers := map[int64]struct{}{}
	degradedUsers := map[int64]struct{}{}
	since := now.Add(-time.Duration(h.Policy.WindowSeconds) * time.Second)
	if h.ObserveSince.After(since) {
		since = h.ObserveSince
	}
	for _, e := range ordered {
		if e.At.Before(since) || !e.At.Before(now) {
			continue
		}
		o.Requests++
		if e.Failure {
			o.Failures++
			t := e.At
			o.LastFailureAt = &t
		}
		if !e.Failure && e.Latency != nil {
			latencies = append(latencies, *e.Latency)
		}
		isTimeout := !e.Failure && e.Latency != nil && *e.Latency > h.Policy.TimeoutMS
		isBad := e.Failure || isTimeout
		isDegraded := !isBad && e.Latency != nil && *e.Latency > h.Policy.DegradedLatencyMS
		// Unknown callers still contribute to display metrics, but cannot prove
		// that several independent users are affected by an account problem.
		if e.UserID > 0 && (isBad || isDegraded) {
			if isBad {
				badUsers[e.UserID] = struct{}{}
			} else {
				degradedUsers[e.UserID] = struct{}{}
			}
		}
	}
	if len(badUsers) >= h.Policy.AccountFailureThreshold {
		trigger = fmt.Sprintf("%d distinct users with failed or timed-out requests within %d seconds", len(badUsers), h.Policy.WindowSeconds)
	} else if h.Policy.AccountDegradedThreshold > 0 && len(degradedUsers) >= h.Policy.AccountDegradedThreshold {
		trigger = providerDegradedPauseReason(len(degradedUsers), h.Policy)
	}
	if len(ordered) > 0 {
		for i := len(ordered) - 1; i >= 0; i-- {
			e := ordered[i]
			if e.At.Before(since) || !e.At.Before(now) {
				continue
			}
			t := e.At
			o.LastRequestAt = &t
			break
		}
	}
	if len(latencies) > 0 {
		sort.Ints(latencies)
		index := int(math.Ceil(.95*float64(len(latencies)))) - 1
		o.P95 = latencies[index]
		o.LatencySamples = len(latencies)
	}
	o.Status = "unknown"
	if o.Requests >= h.Policy.MinimumSamples {
		o.Status = "healthy"
		if o.P95 > h.Policy.DegradedLatencyMS {
			o.Status = "degraded"
		}
	}
	if trigger != "" {
		// Historical logs have no session identity and can miss recovered
		// failover attempts. They describe latency/availability, never isolate.
		o.Status = "degraded"
	}
	return o, trigger
}
func (s *Sub2APIProviderProbeService) enterHybridRecovery(ctx context.Context, h ProviderAccountHealthState, reason string, now time.Time) error {
	return s.enterHybridRecoveryWithGeneration(ctx, h, "", reason, now)
}

func (s *Sub2APIProviderProbeService) enterHybridRecoveryWithGeneration(ctx context.Context, h ProviderAccountHealthState, expectedGeneration, reason string, now time.Time) error {
	return s.enterHybridRecoveryState(ctx, h, expectedGeneration, reason, now, false)
}

// enterHybridRecoveryWithProviderFence is used by request-health recovery.
// It fences the persisted quarantine against both the administrator ownership
// epoch and the independently-versioned Provider/key/group binding.
func (s *Sub2APIProviderProbeService) enterHybridRecoveryWithProviderFence(ctx context.Context, h ProviderAccountHealthState, expectedGeneration, expectedBinding, reason string, now time.Time) error {
	return s.enterHybridRecoveryStateWithProviderFence(ctx, h, expectedGeneration, expectedBinding, reason, now, false)
}

// adoptErroredAccount rechecks ownership under the Account lock. A scan result
// may be stale after an administrator clears/disables/rebinds an account.
func (s *Sub2APIProviderProbeService) enterHybridRecoveryState(ctx context.Context, h ProviderAccountHealthState, expectedGeneration, reason string, now time.Time, adoptErroredAccount bool) error {
	return s.enterHybridRecoveryStateWithProviderFence(ctx, h, expectedGeneration, "", reason, now, adoptErroredAccount)
}

func (s *Sub2APIProviderProbeService) enterHybridRecoveryStateWithProviderFence(ctx context.Context, h ProviderAccountHealthState, expectedGeneration, expectedBinding, reason string, now time.Time, adoptErroredAccount bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	generation, block, status, sched, err := hybridLockAccount(ctx, tx, h.ProviderID, h.AccountID)
	if err != nil {
		return err
	}
	// Never take ownership of another cooldown, even a shorter native breaker.
	if status != StatusActive || !sched || block != "" {
		return nil
	}
	if adoptErroredAccount {
		var owned bool
		var message string
		if err = tx.QueryRowContext(ctx, `SELECT status='error' AND (extra @> '{"sub2api_runtime_recoverable_account_error":true}' OR extra @> '{"sub2api_probe_managed_account_status":true}'),COALESCE(error_message,'') FROM accounts WHERE id=$1`, h.AccountID).Scan(&owned, &message); err != nil {
			return err
		}
		if !owned {
			return nil
		}
		reason = "runtime account error"
		if message = strings.TrimSpace(message); message != "" {
			reason += ": " + message
		}
	}
	current, err := scanHybridState(tx.QueryRowContext(ctx, `SELECT `+hybridStateColumns+` FROM provider_account_hybrid_health WHERE account_id=$1 FOR UPDATE`, h.AccountID))
	if err != nil {
		return err
	}
	if expectedGeneration != "" {
		var actualGeneration string
		generationSQL := `h.revision::text || ':' || h.observe_since::text || ':' || COALESCE(a.extra->>'sub2api_admin_account_state_generation','') || ':' || COALESCE(a.provider_api_key_id,0)::text || ':' || COALESCE(a.remote_group_id,0)::text`
		if expectedBinding != "" {
			generationSQL = providerHealthGenerationSQL
		}
		if err = tx.QueryRowContext(ctx, `SELECT `+generationSQL+` FROM provider_account_hybrid_health h JOIN accounts a ON a.id=h.account_id WHERE h.account_id=$1`, h.AccountID).Scan(&actualGeneration); err != nil {
			return err
		}
		if actualGeneration != expectedGeneration {
			return nil
		}
	}
	if expectedBinding != "" {
		var actualBinding string
		if err = tx.QueryRowContext(ctx, `SELECT `+providerHealthBindingSQL+` FROM accounts a WHERE a.id=$1 AND a.provider_id=$2 AND a.deleted_at IS NULL`, h.AccountID, h.ProviderID).Scan(&actualBinding); err != nil {
			return err
		}
		if actualBinding != expectedBinding {
			return nil
		}
	}
	if current.Revision != h.Revision || current.Phase != "observing" || !current.Policy.Enabled {
		return nil
	}
	probation, err := readProviderHealthProbation(ctx, tx, h.AccountID)
	if err != nil {
		return err
	}
	if !probation.Since.IsZero() && now.Sub(probation.Since) <= time.Duration(current.Policy.WindowSeconds)*time.Second {
		probation.Relapses = min(probation.Relapses+1, 5)
	} else {
		probation.Relapses = 0
	}
	probation.FailureReason = reason
	probationRaw, _ := json.Marshal(probation)
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET extra=jsonb_set(COALESCE(extra,'{}'::jsonb),'{sub2api_health_probation}',$2::jsonb) WHERE id=$1`, h.AccountID, string(probationRaw)); err != nil {
		return err
	}
	token := uuid.NewString()
	// Far-future latch: only successful recovery or an explicit policy disable
	// may release this ownership token. A timer expiry cannot return traffic.
	_, err = tx.ExecContext(ctx, `WITH changed AS (UPDATE accounts SET status='error',schedulable=false,extra=COALESCE(extra,'{}'::jsonb)||'{"sub2api_probe_managed_account_status":true}'::jsonb,temp_unschedulable_until='9999-01-01T00:00:00Z',temp_unschedulable_reason=$2,updated_at=NOW() WHERE id=$1 RETURNING id)
 INSERT INTO scheduler_outbox(event_type,account_id) SELECT $3,id FROM changed`, h.AccountID, "hybrid health: "+token, SchedulerOutboxEventAccountChanged)
	if err != nil {
		return err
	}
	nextProbeAt := now.Add(healthProbationCooldown(current.Policy, probation.Relapses))
	if adoptErroredAccount {
		nextProbeAt = now
	}
	_, err = tx.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET phase='recovering',observe_since=$5,quarantine_token=$2,admin_generation=$3,reason=$4,recovery_successes=0,probe_failures=0,probe_failure_class='',last_probe_at=NULL,last_probe_status='',last_probe_latency_ms=NULL,next_probe_at=$6,updated_at=NOW() WHERE account_id=$1`, h.AccountID, token, generation, reason, now, nextProbeAt)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Sub2APIProviderProbeService) finishHybridRecoveryProbe(ctx context.Context, h ProviderAccountHealthState, healthy bool, latency *int, reason string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	generation, block, status, sched, err := hybridLockAccount(ctx, tx, h.ProviderID, h.AccountID)
	if err != nil {
		return err
	}
	current, err := scanHybridState(tx.QueryRowContext(ctx, `SELECT `+hybridStateColumns+` FROM provider_account_hybrid_health WHERE account_id=$1 FOR UPDATE`, h.AccountID))
	if err != nil {
		return err
	}
	if !hybridSameTime(current.LastProbeAt, h.LastProbeAt) {
		return nil
	}
	if current.Revision != h.Revision || current.Token != h.Token || current.Phase != "recovering" || !current.Policy.Enabled || generation != h.AdminGeneration || block != "hybrid health: "+h.Token || status != StatusActive || !sched {
		return nil
	}
	streak := 0
	probeStatus := "unhealthy"
	phase := "recovering"
	token := h.Token
	if healthy && (latency == nil || *latency > current.Policy.recoveryLatencyLimitMS()) {
		healthy = false
		reason = "recovery probe has not returned below the configured latency threshold"
	}
	if healthy {
		streak = current.RecoverySuccesses + 1
		probeStatus = "healthy"
	}
	if streak >= current.Policy.RecoverySuccesses {
		if err = s.startHealthProbation(ctx, tx, current, generation, now); err != nil {
			return err
		}
		if err = hybridClearOwnedBlock(ctx, tx, h.AccountID, h.Token); err != nil {
			return err
		}
		phase = "observing"
		token = ""
	}
	failures, failureClass, delay := nextHybridProbeBackoff(current, healthy, reason)
	_, err = tx.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET phase=$2,quarantine_token=$3,recovery_successes=$4,last_probe_at=$5,last_probe_status=$6,last_probe_latency_ms=$7,reason=$8,next_probe_at=$9,probe_failures=$10,probe_failure_class=$11,
 observe_since=CASE WHEN $2='observing' THEN $5 ELSE observe_since END,updated_at=NOW() WHERE account_id=$1`, h.AccountID, phase, token, streak, now, probeStatus, latency, reason, now.Add(delay), failures, failureClass)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if phase == "observing" {
		s.invalidateHybridTempCache(ctx, h.AccountID)
	}
	return nil
}
func (s *Sub2APIProviderProbeService) runHybridRecoveryProbe(ctx context.Context, h ProviderAccountHealthState, target *ent.Sub2APIProviderProbeTarget) error {
	states, err := s.accountHealthStates(ctx, h.ProviderID)
	if err != nil {
		return err
	}
	current, ok := states[h.AccountID]
	if !ok || current.Phase != "recovering" || !current.Policy.Enabled || current.Token != h.Token || current.Revision != h.Revision {
		return nil
	}
	h = current
	a, err := s.accountRepo.GetByID(ctx, h.AccountID)
	if err != nil {
		return err
	}
	if a.ProviderID == nil || *a.ProviderID != h.ProviderID {
		return nil
	}
	if (!probeOwnsAbnormalAccountStatus(a) && (a.Status != StatusActive || !a.Schedulable)) || a.TempUnschedulableReason != "hybrid health: "+h.Token {
		return s.abandonHybridRecovery(ctx, h)
	}
	if hybridAccountGeneration(a) != h.AdminGeneration {
		return s.refreshHybridRecoveryIdentity(ctx, h)
	} // changed binding must pass a new recovery streak
	now := time.Now().UTC()
	if h.NextProbeAt != nil && now.Before(*h.NextProbeAt) {
		return nil
	}
	// Reuse tested challenge-response handling, timeout/cancellation, credentials
	// and the provider operation gate. Never run legacy account status projection.
	copyTarget := *target
	copyTarget.TimeoutSeconds = h.Policy.ProbeTimeoutSeconds
	copyTarget.DegradedLatencyMs = h.Policy.recoveryLatencyLimitMS()
	if configuredAccountTestModel(a) == nil || (a.IsCanvas() || isProviderProbeMediaModel(*configuredAccountTestModel(a))) && !copyTarget.AllowMediaProbe {
		return s.finishHybridRecoveryProbe(ctx, h, false, nil, "configure a text test model or explicitly allow media recovery probes", now)
	}
	// Recovery is an account-health signal. Keep it separate from the optional
	// answer challenge so a recovery success cannot create answer history or
	// alter the answer probe cadence.
	run, _, acquired, err := s.runTargetIfProviderAvailableWithAnswerProbe(ctx, &copyTarget, false)
	if !acquired {
		return nil
	}
	if err != nil {
		return s.finishHybridRecoveryProbe(ctx, h, false, nil, trimProbeError(err), time.Now().UTC())
	}
	if run == nil {
		return nil
	}
	healthy := string(run.Status) == "healthy" && run.LatencyMs != nil && *run.LatencyMs <= h.Policy.recoveryLatencyLimitMS()
	message := ""
	if run.ErrorMessage != nil {
		message = *run.ErrorMessage
	}
	if !healthy && message == "" {
		message = "recovery probe has not returned below the configured latency threshold"
	}
	return s.finishHybridRecoveryProbe(ctx, h, healthy, run.LatencyMs, message, time.Now().UTC())
}
func (s *Sub2APIProviderProbeService) runHybridAccountHealth(ctx context.Context, providerID int64) error {
	if s.db == nil {
		return nil
	}
	if err := s.initializeAccountHealth(ctx, providerID); err != nil {
		return err
	}
	states, err := s.accountHealthStates(ctx, providerID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	targets, err := s.ensureTargets(ctx, providerID)
	if err != nil {
		return err
	}
	runtimeErrors, err := s.listRuntimeRecoverableAccountErrors(ctx, providerID)
	if err != nil {
		return err
	}
	for _, target := range targets {
		h, ok := states[target.AccountID]
		if !ok {
			continue
		}
		if err = s.reconcileHealthProbation(ctx, h, now); err != nil {
			return err
		}
		if !h.Policy.Enabled {
			continue
		}
		if h.Phase == "observing" {
			if _, marked := runtimeErrors[h.AccountID]; marked {
				if err = s.enterHybridRecoveryState(ctx, h, "", "", now, true); err != nil {
					return err
				}
				continue
			}
			// Runtime evidence includes every upstream attempt, including errors
			// hidden by successful failover. SQL request totals remain metrics only.
			if s.rateLimitService == nil || s.rateLimitService.providerHealth == nil {
				continue
			}
			runtime := s.rateLimitService.providerHealth
			p, enabled := runtime.policy(ctx, h.AccountID)
			if !enabled || !p.Since.Equal(h.ObserveSince) {
				continue
			}
			readCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
			reason, e := runtime.accountPauseReason(readCtx, h.AccountID, p, now)
			cancel()
			if e != nil {
				return e
			}
			if reason != "" {
				if err = s.enterHybridRecoveryWithProviderFence(ctx, h, p.Generation, p.Binding, reason, now); err != nil {
					return err
				}
			}
			continue
		}
		if h.NextProbeAt == nil {
			_, err = s.db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET next_probe_at=NOW()+($4 * INTERVAL '1 second'),updated_at=NOW() WHERE account_id=$1 AND phase='recovering' AND quarantine_token=$2 AND revision=$3 AND next_probe_at IS NULL`, h.AccountID, h.Token, h.Revision, h.Policy.RecoveryDelaySeconds)
			if err != nil {
				return err
			}
			continue
		}
		if !now.Before(*h.NextProbeAt) {
			s.scheduleHybridRecoveryProbe(h, target)
		}
	}
	return nil
}

func (s *Sub2APIProviderProbeService) listRuntimeRecoverableAccountErrors(ctx context.Context, providerID int64) (map[int64]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM accounts WHERE provider_id=$1 AND deleted_at IS NULL AND status=$2 AND (extra @> '{"sub2api_runtime_recoverable_account_error":true}'::jsonb OR extra @> '{"sub2api_probe_managed_account_status":true}'::jsonb)`, providerID, StatusError)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	accounts := make(map[int64]struct{})
	for rows.Next() {
		var accountID int64
		if err := rows.Scan(&accountID); err != nil {
			return nil, err
		}
		accounts[accountID] = struct{}{}
	}
	return accounts, rows.Err()
}

func hybridAccountGeneration(a *Account) string {
	keyID, groupID := int64(0), int64(0)
	if a.ProviderAPIKeyID != nil {
		keyID = *a.ProviderAPIKeyID
	}
	if a.RemoteGroupID != nil {
		groupID = *a.RemoteGroupID
	}
	return fmt.Sprintf("%s|%s|%d|%d", sub2APIAdminAccountStateGeneration(a), sub2APIProviderAccountBindingGeneration(a), keyID, groupID)
}

func (s *Sub2APIProviderProbeService) refreshHybridRecoveryIdentity(ctx context.Context, h ProviderAccountHealthState) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	generation, block, status, sched, err := hybridLockAccount(ctx, tx, h.ProviderID, h.AccountID)
	if err != nil {
		return err
	}
	if status != StatusActive || !sched || block != "hybrid health: "+h.Token {
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET admin_generation=$2,revision=revision+1,recovery_successes=0,probe_failures=0,probe_failure_class='',next_probe_at=NOW()+($5 * INTERVAL '1 second'),observe_since=NOW(),updated_at=NOW() WHERE account_id=$1 AND revision=$3 AND quarantine_token=$4 AND phase='recovering'`, h.AccountID, generation, h.Revision, h.Token, h.Policy.RecoveryDelaySeconds)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Sub2APIProviderProbeService) scheduleHybridRecoveryProbe(h ProviderAccountHealthState, target *ent.Sub2APIProviderProbeTarget) {
	// Acquire before spawning so every scheduler tick cannot build a backlog.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	release, acquired := tryAcquireSingletonLeaderLock(ctx, s.lockCache, s.db, fmt.Sprintf("sub2api:hybrid-recovery:%d", h.AccountID), s.instanceID, time.Duration(h.Policy.ProbeTimeoutSeconds+30)*time.Second)
	cancel()
	if !acquired {
		return
	}
	copyTarget := *target
	go func() {
		defer release()
		workCtx, cancel := context.WithTimeout(context.Background(), time.Duration(h.Policy.ProbeTimeoutSeconds+10)*time.Second)
		defer cancel()
		if err := s.runHybridRecoveryProbe(workCtx, h, &copyTarget); err != nil {
			logger.LegacyPrintf("service.sub2api_provider_probe", "account recovery probe: %v", err)
		}
	}()
}

func (s *Sub2APIProviderProbeService) invalidateHybridTempCache(ctx context.Context, accountID int64) {
	if s.rateLimitService != nil && s.rateLimitService.providerHealth != nil {
		s.rateLimitService.providerHealth.policies.Delete(fmt.Sprint(accountID))
	}
	if s.rateLimitService != nil && s.rateLimitService.tempUnschedCache != nil {
		if err := s.rateLimitService.tempUnschedCache.DeleteTempUnsched(ctx, accountID); err != nil {
			logger.LegacyPrintf("service.sub2api_provider_probe", "invalidate recovered account cooldown cache: %v", err)
		}
	}
}

func hybridSameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// Manual pause/reset wins. Drop stale recovery state without clearing a
// foreign cooldown or changing the administrator's status/schedulable choice.
func (s *Sub2APIProviderProbeService) abandonHybridRecovery(ctx context.Context, h ProviderAccountHealthState) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, block, status, sched, err := hybridLockAccount(ctx, tx, h.ProviderID, h.AccountID)
	if err != nil {
		return err
	}
	current, err := scanHybridState(tx.QueryRowContext(ctx, `SELECT `+hybridStateColumns+` FROM provider_account_hybrid_health WHERE account_id=$1 FOR UPDATE`, h.AccountID))
	if err != nil {
		return err
	}
	if current.Revision != h.Revision || current.Token != h.Token || current.Phase != "recovering" {
		return nil
	}
	if status == StatusActive && sched && block == "hybrid health: "+h.Token {
		return nil
	}
	if block == "hybrid health: "+h.Token {
		if err = hybridClearOwnedBlock(ctx, tx, h.AccountID, h.Token); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET phase='observing',observe_since=NOW(),quarantine_token='',recovery_successes=0,probe_failures=0,probe_failure_class='',next_probe_at=NULL,reason='',revision=revision+1,updated_at=NOW() WHERE account_id=$1`, h.AccountID)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if c := s.healthProbationCache(); c != nil {
		return c.ClearProviderHealthProbation(ctx, h.AccountID, h.Token)
	}
	return nil
}

// Policy persistence has already committed. Reconciliation is best effort;
// transient contention must not falsely report a failed save. The background
// runner retries using the persisted policy on its next tick.
func (s *Sub2APIProviderProbeService) refreshSavedProviderCachePolicy(ctx context.Context, id int64, p ProviderCacheProtectionPolicy) {
	if s.accountRepo == nil {
		return
	}
	account, err := s.accountRepo.GetByID(ctx, id)
	if err == nil {
		err = s.evaluateProviderCacheProtection(ctx, account, p, time.Now().UTC())
	}
	if err != nil {
		logger.LegacyPrintf("service.sub2api_provider_probe", "saved cache policy pending reconciliation: account=%d error=%v", id, err)
	}
}
