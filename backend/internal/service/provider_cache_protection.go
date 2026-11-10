package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

// Cache efficiency is an opt-in cost policy, independent from error recovery.
// It consumes original upstream usage, never synthetic cache billing tokens.
type ProviderCacheProtectionPolicy struct {
	Enabled             bool    `json:"enabled"`
	ThresholdPercent    float64 `json:"threshold_percent"`
	RecoveryPercent     float64 `json:"recovery_percent"`
	WindowSeconds       int     `json:"window_seconds"`
	MaxIdleSeconds      int     `json:"max_idle_seconds"`
	MinimumRequests     int     `json:"minimum_requests"`
	MinimumInputTokens  int64   `json:"minimum_input_tokens"`
	MinimumSessions     int     `json:"minimum_sessions"`
	ConfirmationBatches int     `json:"confirmation_batches"`
	CooldownSeconds     int     `json:"cooldown_seconds"`
}

func DefaultProviderCacheProtectionPolicy() ProviderCacheProtectionPolicy {
	return ProviderCacheProtectionPolicy{ThresholdPercent: 70, RecoveryPercent: 80, WindowSeconds: 1800, MaxIdleSeconds: 240, MinimumRequests: 10, MinimumInputTokens: 500000, MinimumSessions: 2, ConfirmationBatches: 2, CooldownSeconds: 600}
}
func (p ProviderCacheProtectionPolicy) normalized() ProviderCacheProtectionPolicy {
	// Older clients may omit the nested policy entirely.
	if p == (ProviderCacheProtectionPolicy{}) {
		return DefaultProviderCacheProtectionPolicy()
	}
	// Existing saved policies/clients may omit this newer eligibility limit.
	if p.MaxIdleSeconds == 0 {
		p.MaxIdleSeconds = DefaultProviderCacheProtectionPolicy().MaxIdleSeconds
	}
	return p
}
func (p ProviderCacheProtectionPolicy) Validate() error {
	p = p.normalized()
	if !p.Enabled {
		return nil // Disabling must remain possible while editing invalid limits.
	}
	if math.IsNaN(p.ThresholdPercent) || math.IsInf(p.ThresholdPercent, 0) || math.IsNaN(p.RecoveryPercent) || math.IsInf(p.RecoveryPercent, 0) || p.ThresholdPercent <= 0 || p.ThresholdPercent > 100 || p.RecoveryPercent < p.ThresholdPercent || p.RecoveryPercent > 100 || p.WindowSeconds < 60 || p.WindowSeconds > 86400 || p.MaxIdleSeconds < 30 || p.MaxIdleSeconds > 86400 || p.MinimumRequests < 2 || p.MinimumRequests > 10000 || p.MinimumInputTokens < 2048 || p.MinimumInputTokens > 1000000000 || p.MinimumSessions < 1 || p.MinimumSessions > 100 || p.ConfirmationBatches < 2 || p.ConfirmationBatches > 10 || p.CooldownSeconds < 60 || p.CooldownSeconds > 86400 {
		return invalidProviderProbeConfig("invalid cache protection policy")
	}
	return nil
}

// ProviderRawCacheUsage is transient metadata carried alongside UsageLog. It
// never changes prices, billed tokens, balances or the existing usage schema.
type ProviderRawCacheUsage struct {
	ProviderID      int64
	Binding         string
	InputTokens     int64
	CacheReadTokens int64
}

func ProviderCacheBinding(a *Account) string {
	if a == nil || a.ProviderID == nil {
		return ""
	}
	return fmt.Sprintf("%d:%d:%d:%v", *a.ProviderID, optionalCacheID(a.ProviderAPIKeyID), optionalCacheID(a.RemoteGroupID), a.Extra["sub2api_admin_account_state_generation"])
}
func optionalCacheID(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}
func rawProviderCacheUsage(a *Account, total, read int, known, media bool) *ProviderRawCacheUsage {
	if a == nil || a.ProviderID == nil || media || !known || total < 2048 || read < 0 || read > total {
		return nil
	}
	return &ProviderRawCacheUsage{ProviderID: *a.ProviderID, Binding: ProviderCacheBinding(a), InputTokens: int64(total), CacheReadTokens: int64(read)}
}

// Optional narrow port: existing UsageLogRepository implementations keep their
// contract. Writes run in the existing async usage worker, after billing.
type ProviderRawCacheUsageRecorder interface {
	RecordProviderRawCacheUsage(context.Context, *UsageLog) error
}

func ProviderCacheSessionHash(userID, groupID int64, session string) string {
	if strings.TrimSpace(session) == "" {
		return ""
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s", userID, groupID, session)))
	return hex.EncodeToString(h[:])
}
func providerCacheGeneration(a *Account, p ProviderCacheProtectionPolicy) string {
	raw, _ := json.Marshal(p.normalized())
	h := sha256.Sum256([]byte(ProviderCacheBinding(a) + ":" + string(raw)))
	return hex.EncodeToString(h[:])
}

type ProviderCacheProtectionStatus struct {
	Phase         string     `json:"phase"`
	HitRate       *float64   `json:"hit_rate,omitempty"`
	SampleCount   int        `json:"sample_count"`
	InputTokens   int64      `json:"input_tokens"`
	SessionCount  int        `json:"session_count"`
	LowBatches    int        `json:"low_batches"`
	CooldownUntil *time.Time `json:"cooldown_until,omitempty"`
	LastBatchAt   *time.Time `json:"last_batch_at,omitempty"`
	ObserveSince  time.Time  `json:"observe_since"`
	LastSampleID  int64      `json:"-"`
	Generation    string     `json:"-"`
	BlockReason   string     `json:"-"`
}
type providerCacheSample struct {
	ID             int64
	At             time.Time
	StartedAt      time.Time
	Session, Model string
	RequestedModel string
	Input, Read    int64
}

// Decide from disjoint batches of NEW samples. Warmup (the first observed turn
// per session and actual model, including after a long idle gap) is not evidence
// against an account. Overlapping requests cannot establish a warm cache. Each model
// must have independently low, sufficiently large samples before the account
// can cool down. A small low-cache model cannot punish healthy high-volume ones.
func advanceProviderCacheProtection(st ProviderCacheProtectionStatus, p ProviderCacheProtectionPolicy, samples []providerCacheSample, now time.Time) ProviderCacheProtectionStatus {
	p = p.normalized()
	window := time.Duration(p.WindowSeconds) * time.Second
	if st.Phase == "cooling" {
		if st.CooldownUntil != nil && !now.Before(*st.CooldownUntil) {
			st.Phase = "probation"
			st.ObserveSince = now
			st.LowBatches = 0
			st.LastSampleID = 0
			st.LastBatchAt = nil
			st.HitRate = nil
			st.SampleCount = 0
			st.InputTokens = 0
			st.SessionCount = 0
			st.CooldownUntil = nil
		}
		return st
	}
	if st.LastBatchAt != nil && now.Sub(*st.LastBatchAt) > window {
		st.LowBatches = 0
		if st.Phase == "suspect" {
			st.Phase = "observing"
		}
	}
	type totals struct {
		n           int
		input, read int64
		sessions    map[string]bool
	}
	byModel := map[string]*totals{}
	previous := map[string]providerCacheSample{}
	maxIdle := time.Duration(p.MaxIdleSeconds) * time.Second
	sessions := map[string]bool{}
	st.SampleCount = 0
	st.InputTokens = 0
	st.SessionCount = 0
	st.HitRate = nil
	var read, lastID int64
	since := now.Add(-window)
	if st.ObserveSince.After(since) {
		since = st.ObserveSince
	}
	for _, e := range samples {
		if e.StartedAt.Before(since) || e.At.After(now) || e.At.Before(e.StartedAt) || e.Session == "" || e.Input < 2048 || e.Read < 0 || e.Read > e.Input {
			continue
		}
		key := e.Session + "\x00" + e.Model
		prev, seen := previous[key]
		// Compare start times as well as completion times: a long response or
		// overlapping requests must not turn an expired/cold prefix into evidence.
		warmup := !seen || e.StartedAt.Before(prev.At) || e.StartedAt.Sub(prev.StartedAt) > maxIdle || e.At.Sub(prev.At) > maxIdle
		previous[key] = e
		// Consumed samples still anchor the next batch's session continuity.
		if warmup || e.ID <= st.LastSampleID {
			continue
		}
		st.SampleCount++
		st.InputTokens += e.Input
		read += e.Read
		sessions[e.Session] = true
		if e.ID > lastID {
			lastID = e.ID
		}
		t := byModel[e.Model]
		if t == nil {
			t = &totals{sessions: map[string]bool{}}
			byModel[e.Model] = t
		}
		t.n++
		t.input += e.Input
		t.read += e.Read
		t.sessions[e.Session] = true
	}
	st.SessionCount = len(sessions)
	if st.InputTokens > 0 {
		v := float64(read) / float64(st.InputTokens)
		st.HitRate = &v
	}
	if st.SampleCount < p.MinimumRequests || st.InputTokens < p.MinimumInputTokens || st.SessionCount < p.MinimumSessions {
		return st
	}
	// Every materially represented model must independently qualify. Stay in
	// observation when mixed/unknown evidence cannot support an account pause.
	allLow := len(byModel) > 0
	for _, t := range byModel {
		if t.n < p.MinimumRequests || t.input < p.MinimumInputTokens || len(t.sessions) < p.MinimumSessions || float64(t.read)*100/float64(t.input) >= p.ThresholdPercent {
			allLow = false
		}
	}
	st.LastSampleID = lastID
	at := now
	st.LastBatchAt = &at
	if allLow {
		st.LowBatches++
		if st.LowBatches >= p.ConfirmationBatches {
			st.Phase = "cooling"
			until := now.Add(time.Duration(p.CooldownSeconds) * time.Second)
			st.CooldownUntil = &until
		} else if st.Phase != "probation" {
			st.Phase = "suspect"
		}
	} else {
		st.LowBatches = 0
		if st.Phase != "probation" || (st.HitRate != nil && *st.HitRate*100 >= p.RecoveryPercent) {
			st.Phase = "observing"
		}
	}
	return st
}

const providerCacheStatusColumns = `generation,phase,observe_since,last_sample_id,last_batch_at,low_batches,cooldown_until,block_reason,hit_rate,sample_count,input_tokens,session_count`

func scanProviderCacheStatus(row interface{ Scan(...any) error }) (ProviderCacheProtectionStatus, error) {
	var s ProviderCacheProtectionStatus
	err := row.Scan(&s.Generation, &s.Phase, &s.ObserveSince, &s.LastSampleID, &s.LastBatchAt, &s.LowBatches, &s.CooldownUntil, &s.BlockReason, &s.HitRate, &s.SampleCount, &s.InputTokens, &s.SessionCount)
	return s, err
}
func (s *Sub2APIProviderProbeService) providerCacheStatuses(ctx context.Context, providerID int64) (map[int64]*ProviderCacheProtectionStatus, error) {
	out := map[int64]*ProviderCacheProtectionStatus{}
	if s.db == nil {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT account_id,`+providerCacheStatusColumns+` FROM provider_cache_protection_states WHERE provider_id=$1`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var st ProviderCacheProtectionStatus
		if err = rows.Scan(&id, &st.Generation, &st.Phase, &st.ObserveSince, &st.LastSampleID, &st.LastBatchAt, &st.LowBatches, &st.CooldownUntil, &st.BlockReason, &st.HitRate, &st.SampleCount, &st.InputTokens, &st.SessionCount); err != nil {
			return nil, err
		}
		out[id] = &st
	}
	return out, rows.Err()
}

func (s *Sub2APIProviderProbeService) runProviderCacheProtection(ctx context.Context, providerID int64) error {
	if s.db == nil {
		return nil
	}
	states, err := s.accountHealthStates(ctx, providerID)
	if err != nil {
		return err
	}
	cachedStates, err := s.providerCacheStatuses(ctx, providerID)
	if err != nil {
		return err
	}
	accounts, err := s.accountRepo.ListByProviderID(ctx, providerID)
	if err != nil {
		return err
	}
	for _, a := range accounts {
		h, ok := states[a.ID]
		if !ok || (!h.Policy.CacheProtection.Enabled && cachedStates[a.ID] == nil) {
			continue
		}
		if err = s.evaluateProviderCacheProtection(ctx, &a, h.Policy.CacheProtection, time.Now().UTC()); err != nil {
			return err
		}
	}
	return nil
}
func clearProviderCacheBlock(ctx context.Context, tx *sql.Tx, id int64, st ProviderCacheProtectionStatus) error {
	if st.BlockReason == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `WITH changed AS (UPDATE accounts SET temp_unschedulable_until=NULL,temp_unschedulable_reason='',updated_at=NOW() WHERE id=$1 AND temp_unschedulable_reason=$2 AND temp_unschedulable_until IS NOT DISTINCT FROM $3 RETURNING id) INSERT INTO scheduler_outbox(event_type,account_id) SELECT $4,id FROM changed`, id, st.BlockReason, st.CooldownUntil, SchedulerOutboxEventAccountChanged)
	return err
}
func (s *Sub2APIProviderProbeService) evaluateProviderCacheProtection(ctx context.Context, a *Account, p ProviderCacheProtectionPolicy, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	p = p.normalized()
	if err := p.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize cost cooldown decisions across providers/replicas so two peers
	// cannot simultaneously pause each other as their final backup.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(807314273)`); err != nil {
		return err
	}
	// Account-before-policy-before-cache-state matches existing health lock order.
	var providerID, keyID, groupID int64
	var generation string
	var active, sched bool
	var block string
	var blockedUntil *time.Time
	err = tx.QueryRowContext(ctx, `SELECT provider_id,COALESCE(extra->>'sub2api_admin_account_state_generation',''),COALESCE(provider_api_key_id,0),COALESCE(remote_group_id,0),status='active',schedulable,COALESCE(temp_unschedulable_reason,''),temp_unschedulable_until FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, a.ID).Scan(&providerID, &generation, &keyID, &groupID, &active, &sched, &block, &blockedUntil)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if a.ProviderID == nil || providerID != *a.ProviderID || keyID != optionalCacheID(a.ProviderAPIKeyID) || groupID != optionalCacheID(a.RemoteGroupID) || generation != fmt.Sprint(a.Extra["sub2api_admin_account_state_generation"]) && !(generation == "" && a.Extra["sub2api_admin_account_state_generation"] == nil) {
		return nil
	}
	var raw []byte
	if err = tx.QueryRowContext(ctx, `SELECT policy FROM provider_account_hybrid_health WHERE account_id=$1 FOR UPDATE`, a.ID).Scan(&raw); err != nil {
		return err
	}
	current := DefaultProviderAccountHealthPolicy()
	if err = json.Unmarshal(raw, &current); err != nil {
		return err
	}
	if current.CacheProtection.normalized() != p {
		return nil
	}
	st, err := scanProviderCacheStatus(tx.QueryRowContext(ctx, `SELECT `+providerCacheStatusColumns+` FROM provider_cache_protection_states WHERE account_id=$1 FOR UPDATE`, a.ID))
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	exists := err == nil
	gen := providerCacheGeneration(a, p)
	if exists && st.Phase == "cooling" && (block != st.BlockReason || !hybridSameTime(blockedUntil, st.CooldownUntil)) {
		// An administrator or another mechanism replaced/cleared our block.
		// Discard stale ownership; never reapply it or clear the replacement.
		st = ProviderCacheProtectionStatus{Phase: "observing", Generation: gen, ObserveSince: now}
	}
	if !p.Enabled || !exists || st.Generation != gen || !active || !sched {
		if exists {
			if err = clearProviderCacheBlock(ctx, tx, a.ID, st); err != nil {
				return err
			}
			if block == st.BlockReason && hybridSameTime(blockedUntil, st.CooldownUntil) {
				block = ""
				blockedUntil = nil
			}
		}
		st = ProviderCacheProtectionStatus{Phase: "observing", Generation: gen, ObserveSince: now}
		if !p.Enabled || !active || !sched {
			_, err = tx.ExecContext(ctx, `DELETE FROM provider_cache_protection_states WHERE account_id=$1`, a.ID)
			if err != nil {
				return err
			}
			if err = tx.Commit(); err == nil {
				s.invalidateProviderCacheProtection(ctx, a.ID)
			}
			return err
		}
	}
	// Never steal a health/auth/admin cooldown or evaluate its traffic as ours.
	if blockedUntil != nil && blockedUntil.After(now) && block != st.BlockReason {
		return nil
	}
	old := st
	samples := []providerCacheSample{}
	if st.Phase != "cooling" {
		since := now.Add(-time.Duration(p.WindowSeconds) * time.Second)
		if st.ObserveSince.After(since) {
			since = st.ObserveSince
		}
		rows, e := tx.QueryContext(ctx, `SELECT id,created_at,started_at,session_hash,model,input_tokens,cache_read_tokens,requested_model FROM provider_cache_usage_samples WHERE account_id=$1 AND binding=$2 AND created_at>=$3 AND created_at<=$4 ORDER BY started_at,id LIMIT 50000`, a.ID, ProviderCacheBinding(a), since, now)
		if e != nil {
			return e
		}
		for rows.Next() {
			var sample providerCacheSample
			if e = rows.Scan(&sample.ID, &sample.At, &sample.StartedAt, &sample.Session, &sample.Model, &sample.Input, &sample.Read, &sample.RequestedModel); e != nil {
				rows.Close()
				return e
			}
			samples = append(samples, sample)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(samples) >= 50000 {
			return nil
		} // Never act on a truncated window.
	}
	st = advanceProviderCacheProtection(st, p, samples, now)
	if st.Phase == "cooling" && old.Phase != "cooling" {
		// Keep at least one other schedulable account in every local group served
		// by this account. The transaction advisory lock serializes peers.
		backup, backupErr := providerCacheHasModelBackups(ctx, tx, a, samples, now)
		if backupErr != nil {
			return backupErr
		}
		if !backup {
			st.Phase = "suspect"
			st.CooldownUntil = nil
			st.LowBatches = p.ConfirmationBatches - 1
		} else {
			st.BlockReason = "cache protection: " + gen + ":" + fmt.Sprint(now.UnixNano())
			_, err = tx.ExecContext(ctx, `WITH changed AS (UPDATE accounts SET temp_unschedulable_until=$2,temp_unschedulable_reason=$3,updated_at=NOW() WHERE id=$1 RETURNING id) INSERT INTO scheduler_outbox(event_type,account_id) SELECT $4,id FROM changed`, a.ID, st.CooldownUntil, st.BlockReason, SchedulerOutboxEventAccountChanged)
			if err != nil {
				return err
			}
		}
	}
	if old.Phase == "cooling" && st.Phase != "cooling" {
		if err = clearProviderCacheBlock(ctx, tx, a.ID, old); err != nil {
			return err
		}
		st.BlockReason = ""
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO provider_cache_protection_states(account_id,provider_id,generation,phase,observe_since,last_sample_id,last_batch_at,low_batches,cooldown_until,block_reason,hit_rate,sample_count,input_tokens,session_count) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) ON CONFLICT(account_id) DO UPDATE SET provider_id=EXCLUDED.provider_id,generation=EXCLUDED.generation,phase=EXCLUDED.phase,observe_since=EXCLUDED.observe_since,last_sample_id=EXCLUDED.last_sample_id,last_batch_at=EXCLUDED.last_batch_at,low_batches=EXCLUDED.low_batches,cooldown_until=EXCLUDED.cooldown_until,block_reason=EXCLUDED.block_reason,hit_rate=EXCLUDED.hit_rate,sample_count=EXCLUDED.sample_count,input_tokens=EXCLUDED.input_tokens,session_count=EXCLUDED.session_count,updated_at=NOW()`, a.ID, providerID, st.Generation, st.Phase, st.ObserveSince, st.LastSampleID, st.LastBatchAt, st.LowBatches, st.CooldownUntil, st.BlockReason, st.HitRate, st.SampleCount, st.InputTokens, st.SessionCount)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err == nil {
		s.invalidateProviderCacheProtection(ctx, a.ID)
	}
	return err
}

func (s *Sub2APIProviderProbeService) invalidateProviderCacheProtection(ctx context.Context, id int64) {
	s.invalidateHybridTempCache(ctx, id)
	if s.rateLimitService != nil && s.rateLimitService.providerHealth != nil {
		s.rateLimitService.providerHealth.policies.Delete("cache-probation-accounts")
	}
}

// Check each local group and each observed client model, not merely another
// account on the same protocol. This runs only when cooldown would be entered.
func providerCacheHasModelBackups(ctx context.Context, tx *sql.Tx, a *Account, samples []providerCacheSample, now time.Time) (bool, error) {
	models := map[string]bool{}
	for _, sample := range samples {
		model := sample.RequestedModel
		if model == "" {
			model = sample.Model
		}
		if model != "" {
			models[model] = true
		}
	}
	if len(models) == 0 {
		return false, nil
	}
	groups := map[int64]map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT group_id FROM account_groups WHERE account_id=$1`, a.ID)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return false, err
		}
		groups[id] = map[string]bool{}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return false, err
	}
	if len(groups) == 0 {
		return false, nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT g.group_id,b.id,b.type,b.credentials,b.extra FROM account_groups g JOIN accounts b ON b.id=g.account_id
 WHERE g.group_id IN(SELECT group_id FROM account_groups WHERE account_id=$1) AND b.id<>$1 AND b.platform=$2 AND b.deleted_at IS NULL AND b.status='active' AND b.schedulable AND NOT EXISTS(SELECT 1 FROM provider_cache_protection_states pc WHERE pc.account_id=b.id AND pc.phase='probation') AND (b.temp_unschedulable_until IS NULL OR b.temp_unschedulable_until<=$3) AND (b.rate_limit_reset_at IS NULL OR b.rate_limit_reset_at<=$3) AND (b.overload_until IS NULL OR b.overload_until<=$3) AND (b.auto_pause_on_expired IS NOT TRUE OR b.expires_at IS NULL OR b.expires_at>$3)`, a.ID, a.Platform, now)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var groupID int64
		var credentials, extra []byte
		candidate := Account{Platform: a.Platform, Status: StatusActive, Schedulable: true}
		if err = rows.Scan(&groupID, &candidate.ID, &candidate.Type, &credentials, &extra); err != nil {
			return false, err
		}
		if len(credentials) > 0 {
			if err = json.Unmarshal(credentials, &candidate.Credentials); err != nil {
				return false, err
			}
		}
		if len(extra) > 0 {
			if err = json.Unmarshal(extra, &candidate.Extra); err != nil {
				return false, err
			}
		}
		if candidate.SupportsAccountQuota() && candidate.IsQuotaExceeded() {
			continue
		}
		for model := range models {
			if candidate.IsModelSupported(model) {
				groups[groupID][model] = true
			}
		}
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	for _, supported := range groups {
		for model := range models {
			if !supported[model] {
				return false, nil
			}
		}
	}
	return true, nil
}

func (s *Sub2APIProviderProbeService) clearExpiredProviderCacheSamples(ctx context.Context, cutoff time.Time) error {
	for {
		result, err := s.db.ExecContext(ctx, `DELETE FROM provider_cache_usage_samples WHERE id IN (SELECT id FROM provider_cache_usage_samples WHERE created_at<$1 LIMIT 1000)`, cutoff)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n < 1000 {
			return nil
		}
	}
}
