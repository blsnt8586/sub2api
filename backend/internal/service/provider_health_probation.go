package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Health probation has its own ownership token and Redis namespace. It never
// consumes the independent cache-cost protection session budget.
type providerHealthProbationCache interface {
	SetProviderHealthProbation(context.Context, int64, string) error
	ClearProviderHealthProbation(context.Context, int64, string) error
}

type providerHealthProbation struct {
	Token         string    `json:"token"`
	Generation    string    `json:"generation"`
	Since         time.Time `json:"since"`
	Relapses      int       `json:"relapses"`
	FailureReason string    `json:"failure_reason,omitempty"`
	Successes     []string  `json:"successes,omitempty"`
	ReleasedToken string    `json:"released_token,omitempty"`
}

func readProviderHealthProbation(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (providerHealthProbation, error) {
	var raw []byte
	err := q.QueryRowContext(ctx, `SELECT COALESCE(extra->'sub2api_health_probation','{}'::jsonb) FROM accounts WHERE id=$1`, id).Scan(&raw)
	var state providerHealthProbation
	if err == nil {
		err = json.Unmarshal(raw, &state)
	}
	return state, err
}

// ResetAccountHealthForManualRecovery clears provider-owned recovery state after an
// administrator explicitly recovers an account. Manual recovery starts a new
// normal observation generation and must not leave the account in probation.
func (s *ProviderRequestHealthService) ResetAccountHealthForManualRecovery(ctx context.Context, accountID int64) error {
	if s == nil || s.db == nil || accountID <= 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var providerID sql.NullInt64
	var probationToken string
	if err = tx.QueryRowContext(ctx, `SELECT provider_id,COALESCE(extra->'sub2api_health_probation'->>'token','') FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, accountID).Scan(&providerID, &probationToken); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if !providerID.Valid {
		return nil
	}

	var quarantineToken string
	if err = tx.QueryRowContext(ctx, `SELECT quarantine_token FROM provider_account_hybrid_health WHERE account_id=$1 AND provider_id=$2 FOR UPDATE`, accountID, providerID.Int64).Scan(&quarantineToken); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	ownedBlock := ""
	if quarantineToken != "" {
		ownedBlock = "hybrid health: " + quarantineToken
	}

	_, err = tx.ExecContext(ctx, `
WITH changed AS (
 UPDATE accounts
 SET extra=COALESCE(extra,'{}'::jsonb)-'sub2api_health_probation',
     temp_unschedulable_until=CASE WHEN $2<>'' AND temp_unschedulable_reason=$2 THEN NULL ELSE temp_unschedulable_until END,
     temp_unschedulable_reason=CASE WHEN $2<>'' AND temp_unschedulable_reason=$2 THEN '' ELSE temp_unschedulable_reason END,
     schedulable=CASE WHEN status='active' AND $2<>'' AND temp_unschedulable_reason=$2 THEN TRUE ELSE schedulable END,
     updated_at=NOW()
 WHERE id=$1
 RETURNING id
)
INSERT INTO scheduler_outbox(event_type,account_id)
SELECT $3,id FROM changed`, accountID, ownedBlock, SchedulerOutboxEventAccountChanged)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
UPDATE provider_account_hybrid_health
SET phase='observing',
    observe_since=NOW(),
    quarantine_token='',
    admin_generation='',
    reason='',
    recovery_successes=0,
    last_probe_at=NULL,
    last_probe_status='',
    last_probe_latency_ms=NULL,
    next_probe_at=NULL,
    probe_failures=0,
    probe_failure_class='',
    revision=revision+1,
    updated_at=NOW()
WHERE account_id=$1 AND provider_id=$2`, accountID, providerID.Int64)
	if err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return err
	}

	if c, ok := s.cache.(providerHealthProbationCache); ok && probationToken != "" {
		if err = c.ClearProviderHealthProbation(ctx, accountID, probationToken); err != nil {
			return err
		}
	}
	if s.policies != nil {
		s.policies.Delete(fmt.Sprint(accountID))
		// The cache-protection admission list is shared across accounts and can
		// otherwise retain this account until the short policy-cache TTL expires.
		s.policies.Delete("cache-probation-accounts")
	}
	return nil
}

func (s *Sub2APIProviderProbeService) healthProbationCache() providerHealthProbationCache {
	if s.rateLimitService == nil || s.rateLimitService.providerHealth == nil {
		return nil
	}
	c, _ := s.rateLimitService.providerHealth.cache.(providerHealthProbationCache)
	return c
}

func (s *Sub2APIProviderProbeService) startHealthProbation(ctx context.Context, tx *sql.Tx, h ProviderAccountHealthState, generation string, now time.Time) error {
	state, err := readProviderHealthProbation(ctx, tx, h.AccountID)
	if err != nil {
		return err
	}
	state.Token, state.Generation, state.Since = h.Token, generation, now
	state.Successes = nil
	// Publish the limiter before releasing quarantine. Failure leaves the
	// account quarantined and the probe result may be retried safely.
	if c := s.healthProbationCache(); c != nil {
		if err = c.SetProviderHealthProbation(ctx, h.AccountID, state.Token); err != nil {
			return err
		}
	}
	raw, _ := json.Marshal(state)
	_, err = tx.ExecContext(ctx, `UPDATE accounts SET extra=jsonb_set(COALESCE(extra,'{}'::jsonb),'{sub2api_health_probation}',$2::jsonb) WHERE id=$1`, h.AccountID, string(raw))
	return err
}

func healthProbationCooldown(p ProviderAccountHealthPolicy, relapses int) time.Duration {
	base := time.Duration(p.RecoveryDelaySeconds) * time.Second
	cap := 6 * time.Hour
	if base > cap {
		cap = base
	}
	return min(base*time.Duration(1<<min(max(relapses, 0), 5)), cap)
}

// Reconcile distributed admission using only terminal successes recorded by the
// forwarder. Probes and asynchronous usage records do not count as real traffic.
func (s *Sub2APIProviderProbeService) reconcileHealthProbation(ctx context.Context, h ProviderAccountHealthState, now time.Time) error {
	if h.Phase == "recovering" && h.Token != "" {
		if err := s.clearUncommittedHealthProbation(ctx, h); err != nil {
			return err
		}
	}
	state, err := readProviderHealthProbation(ctx, s.db, h.AccountID)
	if err != nil {
		return err
	}
	if state.Token == "" && state.ReleasedToken != "" {
		if c := s.healthProbationCache(); c != nil {
			return c.ClearProviderHealthProbation(ctx, h.AccountID, state.ReleasedToken)
		}
		return nil
	}
	if state.Token == "" {
		return err
	}
	var generation, status string
	var sched bool
	err = s.db.QueryRowContext(ctx, `SELECT `+hybridAccountGenerationSQL+`,status,schedulable FROM accounts WHERE id=$1 AND provider_id=$2 AND deleted_at IS NULL`, h.AccountID, h.ProviderID).Scan(&generation, &status, &sched)
	if err != nil {
		return err
	}
	abandoned := generation != state.Generation || !h.Policy.Enabled || status != StatusActive || !sched
	if !abandoned && h.Phase != "observing" {
		return nil
	}
	if !abandoned {
		if runtime := s.rateLimitService; runtime != nil && runtime.providerHealth != nil {
			p, enabled := runtime.providerHealth.policy(ctx, h.AccountID)
			if !enabled || !p.Since.Equal(h.ObserveSince) {
				return nil
			}
			p.ProbationToken = state.Token
			reason, e := runtime.providerHealth.accountPauseReason(ctx, h.AccountID, p, now)
			if e != nil {
				return e
			}
			if reason != "" {
				return s.enterHybridRecoveryWithProviderFence(ctx, h, p.Generation, p.Binding, reason, now)
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	currentGeneration, _, currentStatus, currentSched, err := hybridLockAccount(ctx, tx, h.ProviderID, h.AccountID)
	if err != nil {
		return err
	}
	current, err := scanHybridState(tx.QueryRowContext(ctx, `SELECT `+hybridStateColumns+` FROM provider_account_hybrid_health WHERE account_id=$1 FOR UPDATE`, h.AccountID))
	if err != nil {
		return err
	}
	abandoned = currentGeneration != state.Generation || !current.Policy.Enabled || currentStatus != StatusActive || !currentSched
	if current.Revision != h.Revision || (!abandoned && current.Phase != "observing") {
		return nil
	}
	currentState, err := readProviderHealthProbation(ctx, tx, h.AccountID)
	if err != nil || currentState.Token != state.Token {
		return err
	}
	if !abandoned {
		// Hold the account lock while rehydrating Redis so a stale runner cannot
		// restore an old limiter after an administrator has disabled monitoring.
		if c := s.healthProbationCache(); c != nil {
			if err = c.SetProviderHealthProbation(ctx, h.AccountID, state.Token); err != nil {
				return err
			}
		}
		if len(currentState.Successes) < max(3, current.Policy.RecoverySuccesses) {
			return nil
		}
	}
	// Keep relapse evidence for one observation window; discard it after a
	// sustained healthy interval instead of permanently increasing cooldowns.
	currentState.Token = ""
	currentState.ReleasedToken = state.Token
	if now.Sub(state.Since) > time.Duration(h.Policy.WindowSeconds)*time.Second {
		currentState.Relapses = 0
	}
	raw, _ := json.Marshal(currentState)
	_, err = tx.ExecContext(ctx, `WITH changed AS (UPDATE accounts SET extra=jsonb_set(COALESCE(extra,'{}'::jsonb),'{sub2api_health_probation}',$2::jsonb),updated_at=NOW() WHERE id=$1 RETURNING id)
 INSERT INTO scheduler_outbox(event_type,account_id) SELECT $3,id FROM changed`, h.AccountID, string(raw), SchedulerOutboxEventAccountChanged)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if c := s.healthProbationCache(); c != nil {
		if err = c.ClearProviderHealthProbation(ctx, h.AccountID, state.Token); err != nil {
			return fmt.Errorf("clear health probation: %w", err)
		}
	}
	if s.rateLimitService != nil && s.rateLimitService.providerHealth != nil {
		s.rateLimitService.providerHealth.policies.Delete(fmt.Sprint(h.AccountID))
	}
	return nil
}

func (s *Sub2APIProviderProbeService) clearUncommittedHealthProbation(ctx context.Context, h ProviderAccountHealthState) error {
	c := s.healthProbationCache()
	if c == nil {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, _, _, _, err = hybridLockAccount(ctx, tx, h.ProviderID, h.AccountID); err != nil {
		return err
	}
	var phase, token string
	if err = tx.QueryRowContext(ctx, `SELECT phase,quarantine_token FROM provider_account_hybrid_health WHERE account_id=$1 FOR UPDATE`, h.AccountID).Scan(&phase, &token); err != nil {
		return err
	}
	state, err := readProviderHealthProbation(ctx, tx, h.AccountID)
	if err != nil {
		return err
	}
	// Serialize with successful recovery commits. Only an uncommitted token
	// whose quarantine still owns the account may be removed.
	if phase == "recovering" && token == h.Token && state.Token != token {
		return c.ClearProviderHealthProbation(ctx, h.AccountID, token)
	}
	return nil
}

func clearHealthProbationInTransaction(ctx context.Context, tx *sql.Tx, accountID int64) (string, error) {
	state, err := readProviderHealthProbation(ctx, tx, accountID)
	if err != nil || state.Token == "" {
		return state.ReleasedToken, err
	}
	token := state.Token
	state.Token, state.ReleasedToken = "", token
	raw, _ := json.Marshal(state)
	_, err = tx.ExecContext(ctx, `WITH changed AS (UPDATE accounts SET extra=jsonb_set(COALESCE(extra,'{}'::jsonb),'{sub2api_health_probation}',$2::jsonb),updated_at=NOW() WHERE id=$1 RETURNING id)
 INSERT INTO scheduler_outbox(event_type,account_id) SELECT $3,id FROM changed`, accountID, string(raw), SchedulerOutboxEventAccountChanged)
	return token, err
}

// Only a terminal success observed synchronously by the forwarder counts.
// Partial usage records and probes cannot graduate health probation. Retain at
// most the required successes, using server-generated request nonces for dedup.
func (s *ProviderRequestHealthService) recordProbationSuccess(ctx context.Context, accountID int64, p providerRuntimePolicy, requestID string) error {
	if s.db == nil || p.ProbationToken == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE accounts a SET extra=jsonb_set(a.extra,'{sub2api_health_probation,successes}',
 COALESCE(a.extra->'sub2api_health_probation'->'successes','[]'::jsonb) || jsonb_build_array($3::text)),updated_at=NOW()
 WHERE a.id=$1 AND a.status='active' AND a.schedulable AND a.deleted_at IS NULL
 AND a.extra->'sub2api_health_probation'->>'token'=$2
 AND NOT COALESCE(a.extra->'sub2api_health_probation'->'successes','[]'::jsonb) @> jsonb_build_array($3::text)
 AND jsonb_array_length(COALESCE(a.extra->'sub2api_health_probation'->'successes','[]'::jsonb))<$4
 AND EXISTS(SELECT 1 FROM provider_account_hybrid_health h WHERE h.account_id=a.id AND h.provider_id=a.provider_id
 AND h.phase='observing' AND h.policy @> '{"enabled":true}'::jsonb
 AND `+providerHealthGenerationSQL+`=$5)`,
		accountID, p.ProbationToken, requestID, max(3, p.Policy.RecoverySuccesses), p.Generation)
	return err
}
