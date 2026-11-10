package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
)

const (
	probeManagedAccountStatusExtraKey = Sub2APIProbeManagedAccountStatusExtraKey
	answerProbeHistoryWindow          = time.Hour
	answerProbeHistoryLimit           = 256
	maxAnswerProbeResponseBytes       = 8 * 1024
	// probeRuntimeRecoverableAccountErrorExtraKey is written by request-time
	// error handling, never by admin status edits. A healthy provider probe may
	// clear this kind of transient upstream failure after the account recovers.
	probeRuntimeRecoverableAccountErrorExtraKey = Sub2APIRuntimeRecoverableAccountErrorExtraKey
	probeGroupsExhaustedExtraKey                = Sub2APIProbeGroupsExhaustedExtraKey
	probeGroupsExhaustedMessageKey              = Sub2APIProbeGroupsExhaustedMessageExtraKey
)

// Sub2APIProviderProbeTargetInput changes one independently scheduled business
// route. A nil field leaves its stored setting unchanged.
type Sub2APIProviderProbeTargetInput struct {
	Enabled                      *bool   `json:"enabled"`
	IntervalSeconds              *int    `json:"interval_seconds"`
	AdaptiveIntervalEnabled      *bool   `json:"adaptive_interval_enabled"`
	HealthyIntervalSeconds       *int    `json:"healthy_interval_seconds"`
	HealthyIntervalThreshold     *int    `json:"healthy_interval_threshold"`
	StableHealthyIntervalSeconds *int    `json:"stable_healthy_interval_seconds"`
	StableHealthyThreshold       *int    `json:"stable_healthy_threshold"`
	TestModel                    *string `json:"test_model"`
	AnswerProbeEnabled           *bool   `json:"answer_probe_enabled"`
	AnswerProbePrompt            *string `json:"answer_probe_prompt"`
	AnswerProbeIntervalSeconds   *int    `json:"answer_probe_interval_seconds"`
	AllowMediaProbe              *bool   `json:"allow_media_probe"`
	TimeoutSeconds               *int    `json:"timeout_seconds"`
	DegradedLatencyMS            *int    `json:"degraded_latency_ms"`
	DegradedOptimizeThreshold    *int    `json:"degraded_optimize_threshold"`
	CostOptimizeEnabled          *bool   `json:"cost_optimize_enabled"`
	CostOptimizeIntervalSeconds  *int    `json:"cost_optimize_interval_seconds"`
	CostOptimizeHealthyThreshold *int    `json:"cost_optimize_healthy_threshold"`
	FailureThreshold             *int    `json:"failure_threshold"`
	RecoveryThreshold            *int    `json:"recovery_threshold"`
}

type Sub2APIProviderProbeTargetCreateInput struct {
	ProviderID                   int64
	AccountID                    int64
	ProviderAPIKeyID             *int64
	RemoteGroupID                *int64
	RemoteGroupName              *string
	Platform                     string
	Enabled                      bool
	IntervalSeconds              int
	AdaptiveIntervalEnabled      bool
	HealthyIntervalSeconds       int
	HealthyIntervalThreshold     int
	StableHealthyIntervalSeconds int
	StableHealthyThreshold       int
	AnswerProbeEnabled           bool
	AnswerProbePrompt            *string
	AnswerProbeIntervalSeconds   int
	AllowMediaProbe              bool
	TimeoutSeconds               int
	DegradedLatencyMS            int
	DegradedOptimizeThreshold    int
	CostOptimizeEnabled          bool
	CostOptimizeIntervalSeconds  int
	CostOptimizeHealthyThreshold int
	FailureThreshold             int
	RecoveryThreshold            int
}

type Sub2APIProviderProbeTargetRunInput struct {
	TargetID            int64
	ProviderID          int64
	AccountID           int64
	ProviderAPIKeyID    *int64
	RemoteGroupID       *int64
	RemoteGroupName     *string
	Platform            string
	ModelID             *string
	Status              string
	LatencyMS           *int
	TrafficRequestCount int
	TrafficSuccessRate  *float64
	TrafficP95LatencyMS *int
	ErrorCategory       *string
	ErrorMessage        *string
	ResponseText        *string
	AnswerProbe         bool
	StartedAt           time.Time
	FinishedAt          time.Time
}

type Sub2APIProviderProbeTargetTrafficStats struct {
	RequestCount          int
	FailureCount          int
	SuccessRate           float64
	P95LatencyMS          int
	AverageDurationMS     float64
	CacheHitRate          float64
	CacheHitRateAvailable bool
}

// Sub2APIProviderProbeTargetHealth is the public, route-level health model.
// Status is "disabled" when the target is off or a media probe is not allowed.
type Sub2APIProviderProbeTargetHealth struct {
	HybridHealth                 *ProviderAccountHealthState    `json:"hybrid_health,omitempty"`
	MonitoringSource             string                         `json:"monitoring_source,omitempty"`
	LastRequestAt                *time.Time                     `json:"last_request_at,omitempty"`
	PassiveCooldownUntil         *time.Time                     `json:"passive_cooldown_until,omitempty"`
	PassiveReason                string                         `json:"passive_reason,omitempty"`
	ID                           int64                          `json:"id"`
	ProviderID                   int64                          `json:"provider_id"`
	AccountID                    int64                          `json:"account_id"`
	AccountName                  string                         `json:"account_name"`
	AccountStatus                string                         `json:"account_status,omitempty"`
	ProviderAPIKeyID             *int64                         `json:"provider_api_key_id,omitempty"`
	RemoteGroupID                *int64                         `json:"remote_group_id,omitempty"`
	RemoteGroupName              *string                        `json:"remote_group_name,omitempty"`
	RemoteGroupMultiplier        *float64                       `json:"remote_group_multiplier,omitempty"`
	Sub2APIOptimizeEnabled       bool                           `json:"sub2api_optimize_enabled"`
	Sub2APIMinMultiplier         *float64                       `json:"sub2api_min_multiplier,omitempty"`
	Sub2APIMaxMultiplier         *float64                       `json:"sub2api_max_multiplier,omitempty"`
	Sub2APIOptimizeGroupID       *int64                         `json:"sub2api_optimize_group_id,omitempty"`
	Sub2APIOptimizeGroupIDs      []int64                        `json:"sub2api_optimize_group_ids,omitempty"`
	Platform                     string                         `json:"platform"`
	Enabled                      bool                           `json:"enabled"`
	IntervalSeconds              int                            `json:"interval_seconds"`
	AdaptiveIntervalEnabled      bool                           `json:"adaptive_interval_enabled"`
	HealthyIntervalSeconds       int                            `json:"healthy_interval_seconds"`
	HealthyIntervalThreshold     int                            `json:"healthy_interval_threshold"`
	StableHealthyIntervalSeconds int                            `json:"stable_healthy_interval_seconds"`
	StableHealthyThreshold       int                            `json:"stable_healthy_threshold"`
	ConsecutiveHealthy           int                            `json:"consecutive_healthy"`
	CurrentIntervalSeconds       int                            `json:"current_interval_seconds"`
	TestModel                    *string                        `json:"test_model,omitempty"`
	AnswerProbeEnabled           bool                           `json:"answer_probe_enabled"`
	AnswerProbePrompt            *string                        `json:"answer_probe_prompt,omitempty"`
	AnswerProbeIntervalSeconds   int                            `json:"answer_probe_interval_seconds"`
	AnswerText                   string                         `json:"answer_text,omitempty"`
	AnswerAt                     *time.Time                     `json:"answer_at,omitempty"`
	AnswerHistory                []Sub2APIProviderAnswer        `json:"answer_history,omitempty"`
	AllowMediaProbe              bool                           `json:"allow_media_probe"`
	TimeoutSeconds               int                            `json:"timeout_seconds"`
	DegradedLatencyMS            int                            `json:"degraded_latency_ms"`
	DegradedOptimizeThreshold    int                            `json:"degraded_optimize_threshold"`
	CostOptimizeEnabled          bool                           `json:"cost_optimize_enabled"`
	CostOptimizeIntervalSeconds  int                            `json:"cost_optimize_interval_seconds"`
	CostOptimizeHealthyThreshold int                            `json:"cost_optimize_healthy_threshold"`
	LastCostOptimizeAt           *time.Time                     `json:"last_cost_optimize_at,omitempty"`
	FailureThreshold             int                            `json:"failure_threshold"`
	RecoveryThreshold            int                            `json:"recovery_threshold"`
	Status                       string                         `json:"status"`
	LatencyMS                    *int                           `json:"latency_ms,omitempty"`
	TrafficRequestCount          int                            `json:"traffic_request_count"`
	TrafficFailureCount          int                            `json:"traffic_failure_count"`
	TrafficSuccessRate           *float64                       `json:"traffic_success_rate,omitempty"`
	TrafficP95LatencyMS          *int                           `json:"traffic_p95_latency_ms,omitempty"`
	AverageDurationMS            *float64                       `json:"average_duration_ms,omitempty"`
	CacheHitRate                 *float64                       `json:"cache_hit_rate,omitempty"`
	CacheProtection              *ProviderCacheProtectionStatus `json:"cache_protection,omitempty"`
	CacheHitRateAvailable        bool                           `json:"cache_hit_rate_available"`
	PassiveHealthStatus          string                         `json:"passive_health_status"`
	ErrorCategory                *string                        `json:"error_category,omitempty"`
	ErrorMessage                 *string                        `json:"error_message,omitempty"`
	LastCheckedAt                *time.Time                     `json:"last_checked_at,omitempty"`
	LastRunAt                    *time.Time                     `json:"last_run_at,omitempty"`
	RouteChangedAt               *time.Time                     `json:"route_changed_at,omitempty"`
	ConsecutiveFailures          int                            `json:"consecutive_failures"`
	Buckets                      []Sub2APIProviderHealthBucket  `json:"buckets"`
}

type Sub2APIProviderAnswer struct {
	At        time.Time `json:"at"`
	Model     string    `json:"model,omitempty"`
	Text      string    `json:"text,omitempty"`
	Error     string    `json:"error,omitempty"`
	LatencyMS *int      `json:"latency_ms,omitempty"`
}

// ListTargets returns each independently configurable route. sync=true refreshes
// remote API key/group bindings before returning so manual reassignment upstream
// cannot be silently displayed as the previous route.
func (s *Sub2APIProviderProbeService) ListTargets(ctx context.Context, providerID int64, syncRemote bool) ([]*Sub2APIProviderProbeTargetHealth, error) {
	provider, err := s.providerRepo.GetByID(ctx, providerID)
	if err != nil {
		return nil, ErrProviderNotFound
	}
	targets, err := s.ensureTargets(ctx, providerID)
	if err != nil {
		return nil, err
	}
	if syncRemote && len(targets) > 0 {
		if release, acquired := s.operationGate.TryAcquire(ctx, providerID, sub2APIProviderProbeOperationTTL); acquired {
			if refreshed, refreshErr := s.refreshTargetBindings(ctx, provider, targets); refreshErr == nil {
				targets = refreshed
			}
			release()
		}
	}
	return s.targetHealths(ctx, targets, time.Now().UTC())
}

func (s *Sub2APIProviderProbeService) UpdateTarget(ctx context.Context, providerID, targetID int64, input *Sub2APIProviderProbeTargetInput) (*Sub2APIProviderProbeTargetHealth, error) {
	if err := validateProbeTargetInput(input); err != nil {
		return nil, err
	}
	target, err := s.probeRepo.GetTarget(ctx, providerID, targetID)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, infraerrors.NotFound("SUB2API_PROVIDER_PROBE_TARGET_NOT_FOUND", "probe target not found")
		}
		return nil, err
	}
	if err := validateEffectiveProbeTarget(target, input); err != nil {
		return nil, err
	}
	target, err = s.probeRepo.UpdateTarget(ctx, providerID, targetID, input)
	if err != nil {
		return nil, err
	}
	healths, err := s.targetHealths(ctx, []*ent.Sub2APIProviderProbeTarget{target}, time.Now().UTC())
	if err != nil || len(healths) == 0 {
		return nil, err
	}
	return healths[0], nil
}

// RunTargetNow probes one route without changing the Provider control-plane
// cadence. When account-status control is enabled, the manual probe uses the
// same account-management projection as the scheduled probe; it never starts
// group optimization or changes a remote group.
func (s *Sub2APIProviderProbeService) RunTargetNow(ctx context.Context, providerID, targetID int64) (*Sub2APIProviderProbeTargetHealth, error) {
	key := fmt.Sprintf("sub2api:provider-probe:%d", providerID)
	lockCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	release, acquired := tryAcquireSingletonLeaderLock(lockCtx, s.lockCache, s.db, key, s.instanceID, 30*time.Minute)
	cancel()
	if !acquired {
		return nil, fmt.Errorf("provider probe already running")
	}
	defer release()
	operationRelease, operationAcquired := s.operationGate.TryAcquire(ctx, providerID, sub2APIProviderProbeOperationTTL)
	if !operationAcquired {
		return nil, infraerrors.BadRequest("PROVIDER_OPERATION_RUNNING", "该上游正在执行分组优化或账号探测，请稍后再试")
	}
	defer operationRelease()

	provider, err := s.providerRepo.GetByID(ctx, providerID)
	if err != nil {
		return nil, ErrProviderNotFound
	}
	target, err := s.probeRepo.GetTarget(ctx, providerID, targetID)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, infraerrors.NotFound("SUB2API_PROVIDER_PROBE_TARGET_NOT_FOUND", "probe target not found")
		}
		return nil, err
	}
	if refreshed, refreshErr := s.refreshTargetBindings(ctx, provider, []*ent.Sub2APIProviderProbeTarget{target}); refreshErr == nil && len(refreshed) == 1 {
		target = refreshed[0]
	}
	// A manual route probe is a health check. Answer challenges are scheduled
	// separately and must never affect account status projection.
	run, adminStateGeneration, err := s.runTarget(ctx, target)
	if err != nil {
		return nil, err
	}
	if run != nil {
		cfg, cfgErr := s.ensureConfig(ctx, providerID)
		if cfgErr != nil {
			return nil, cfgErr
		}
		if cfg.AccountStatusSyncEnabled {
			history, historyErr := s.probeRepo.ListRecentTargetRuns(ctx, []int64{target.ID}, time.Now().UTC().Add(-upstreamLogRetentionPeriod), maxProbeAutoOptimizeHistory)
			if historyErr != nil {
				history = []*ent.Sub2APIProviderProbeTargetRun{run}
			}
			if err := s.projectAccountStatusFromProbe(ctx, cfg, target, run, history, adminStateGeneration, false); err != nil {
				return nil, err
			}
		}
	}
	// runTarget atomically advances last_run_at and the healthy streak. Reload
	// the target so the manual-run response immediately reports the effective
	// adaptive cadence instead of the pre-run values.
	if refreshed, refreshErr := s.probeRepo.GetTarget(ctx, providerID, targetID); refreshErr == nil {
		target = refreshed
	}
	healths, err := s.targetHealths(ctx, []*ent.Sub2APIProviderProbeTarget{target}, time.Now().UTC())
	if err != nil || len(healths) == 0 {
		return nil, err
	}
	return healths[0], nil
}

func (s *Sub2APIProviderProbeService) TargetHistory(ctx context.Context, providerID, targetID int64, since time.Time, limit int) ([]*Sub2APIProviderProbeTargetHealth, error) {
	target, err := s.probeRepo.GetTarget(ctx, providerID, targetID)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, infraerrors.NotFound("SUB2API_PROVIDER_PROBE_TARGET_NOT_FOUND", "probe target not found")
		}
		return nil, err
	}
	if limit < 1 || limit > 2000 {
		limit = 100
	}
	state, stateErr := s.AccountHealthPolicy(ctx, providerID, target.AccountID)
	if stateErr != nil {
		return nil, stateErr
	}
	if state.Phase == "recovering" {
		if state.ObserveSince.After(since) {
			since = state.ObserveSince
		}
		runs, err := s.probeRepo.ListRecentTargetRuns(ctx, []int64{targetID}, since, limit)
		if err != nil {
			return nil, err
		}
		out := make([]*Sub2APIProviderProbeTargetHealth, 0, len(runs))
		for _, run := range runs {
			h := targetHealthFromRun(run, state.Policy.TimeoutMS)
			h.MonitoringSource = "recovery_probes"
			out = append(out, h)
		}
		return out, nil
	}
	return s.passiveTargetHistory(ctx, target, since, limit)
}

func (s *Sub2APIProviderProbeService) ensureTargets(ctx context.Context, providerID int64) ([]*ent.Sub2APIProviderProbeTarget, error) {
	cfg, err := s.ensureConfig(ctx, providerID)
	if err != nil {
		return nil, err
	}
	accounts, err := s.accountRepo.ListByProviderID(ctx, providerID)
	if err != nil {
		return nil, fmt.Errorf("list linked accounts for probe targets: %w", err)
	}
	targets, err := s.probeRepo.ListTargets(ctx, providerID)
	if err != nil {
		return nil, err
	}
	validAccountIDs := make(map[int64]struct{}, len(accounts))
	for _, account := range accounts {
		validAccountIDs[account.ID] = struct{}{}
	}
	staleTargetIDs := staleProbeTargetIDs(targets, validAccountIDs)
	if len(staleTargetIDs) > 0 {
		// Accounts use soft deletion, so the database FK cascade on probe targets
		// does not run. Remove orphaned targets explicitly; their probe runs are
		// physically removed by the target FK cascade as well.
		if _, deleteErr := s.probeRepo.DeleteTargetsByIDs(ctx, providerID, staleTargetIDs); deleteErr != nil {
			return nil, fmt.Errorf("delete stale probe targets: %w", deleteErr)
		}
		targets, err = s.probeRepo.ListTargets(ctx, providerID)
		if err != nil {
			return nil, err
		}
	}
	existing := make(map[int64]struct{}, len(targets))
	for _, target := range targets {
		existing[target.AccountID] = struct{}{}
	}
	for _, account := range accounts {
		if _, exists := existing[account.ID]; exists {
			continue
		}
		// New targets are opt-in so creating a Provider/account binding cannot
		// trigger billable model probes. Existing operator settings are preserved.
		// The legacy Provider data-plane switch and selected-account list describe
		// the retired shared probe and must not disable newly linked accounts.
		input := defaultProbeTargetCreateInput(providerID, cfg, account)
		if _, createErr := s.probeRepo.CreateTarget(ctx, input); createErr != nil {
			if !ent.IsConstraintError(createErr) {
				return nil, fmt.Errorf("create probe target for account %d: %w", account.ID, createErr)
			}
			// A concurrent overview/list request may have inserted the same
			// provider-account target. Only suppress that verified duplicate;
			// check/range/FK constraint failures must remain visible.
			refreshed, listErr := s.probeRepo.ListTargets(ctx, providerID)
			if listErr != nil {
				return nil, fmt.Errorf("verify probe target for account %d after constraint error: %w", account.ID, listErr)
			}
			if !hasProbeTargetForAccount(refreshed, account.ID) {
				return nil, fmt.Errorf("create probe target for account %d: %w", account.ID, createErr)
			}
		}
	}
	return s.probeRepo.ListTargets(ctx, providerID)
}

func staleProbeTargetIDs(targets []*ent.Sub2APIProviderProbeTarget, validAccountIDs map[int64]struct{}) []int64 {
	stale := make([]int64, 0)
	for _, target := range targets {
		if target == nil {
			continue
		}
		if _, ok := validAccountIDs[target.AccountID]; !ok {
			stale = append(stale, target.ID)
		}
	}
	return stale
}

func defaultProbeTargetCreateInput(providerID int64, cfg *ent.Sub2APIProviderProbeConfig, account Account) *Sub2APIProviderProbeTargetCreateInput {
	interval := defaultProbeTargetIntervalSeconds
	adaptive := true
	healthyInterval := 2 * 60
	stableInterval := 5 * 60
	if cfg.AllowMediaProbe {
		interval = minMediaProbeIntervalSeconds
		healthyInterval = minMediaProbeIntervalSeconds
		stableInterval = minMediaProbeIntervalSeconds
		adaptive = false
	}
	return &Sub2APIProviderProbeTargetCreateInput{
		ProviderID:                   providerID,
		AccountID:                    account.ID,
		ProviderAPIKeyID:             account.ProviderAPIKeyID,
		RemoteGroupID:                account.RemoteGroupID,
		RemoteGroupName:              account.RemoteGroupName,
		Platform:                     strings.TrimSpace(account.Platform),
		Enabled:                      false,
		AnswerProbeIntervalSeconds:   300,
		IntervalSeconds:              interval,
		AdaptiveIntervalEnabled:      adaptive,
		HealthyIntervalSeconds:       healthyInterval,
		HealthyIntervalThreshold:     2,
		StableHealthyIntervalSeconds: stableInterval,
		StableHealthyThreshold:       6,
		AllowMediaProbe:              cfg.AllowMediaProbe,
		TimeoutSeconds:               defaultProbeTimeoutSeconds,
		DegradedLatencyMS:            defaultProbeDegradedLatencyMS,
		DegradedOptimizeThreshold:    3,
		CostOptimizeEnabled:          true,
		CostOptimizeIntervalSeconds:  6 * 60 * 60,
		CostOptimizeHealthyThreshold: 6,
		// Account target failures are intentionally single-sample. These fields
		// remain populated for API/schema compatibility, but target hysteresis is
		// no longer applied; provider-level control probing keeps its own
		// thresholds.
		FailureThreshold:  1,
		RecoveryThreshold: 1,
	}
}

func hasProbeTargetForAccount(targets []*ent.Sub2APIProviderProbeTarget, accountID int64) bool {
	for _, target := range targets {
		if target != nil && target.AccountID == accountID {
			return true
		}
	}
	return false
}

func (s *Sub2APIProviderProbeService) refreshTargetBindings(ctx context.Context, provider *ent.Sub2APIProvider, targets []*ent.Sub2APIProviderProbeTarget) ([]*ent.Sub2APIProviderProbeTarget, error) {
	if provider == nil || len(targets) == 0 {
		return targets, nil
	}
	client, err := newAuthedSub2APIProviderClient(ctx, provider, s.providerRepo, s.tokenCache, s.encryptor)
	if err != nil {
		return nil, err
	}
	keysPath := "/api/v1/keys"
	if provider.APIPathKeys != nil && *provider.APIPathKeys != "" {
		keysPath = *provider.APIPathKeys
	}
	keys, err := client.GetAPIKeys(ctx, keysPath)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]sub2api.APIKey, len(keys))
	for _, key := range keys {
		byID[key.ID] = key
	}
	updated := make([]*ent.Sub2APIProviderProbeTarget, 0, len(targets))
	for _, target := range targets {
		if target.ProviderAPIKeyID == nil {
			updated = append(updated, target)
			continue
		}
		key, ok := byID[*target.ProviderAPIKeyID]
		if !ok {
			// Keep the local account/Key route so the probe can continue to
			// report the missing upstream resource, but clear the stale remote
			// group shown in the pane. Otherwise a deleted upstream group can
			// remain displayed indefinitely and look like a valid route.
			refreshed, updateErr := s.probeRepo.UpdateTargetBinding(ctx, target.ID, target.ProviderAPIKeyID, nil, nil, target.Platform)
			if updateErr != nil {
				return nil, updateErr
			}
			updated = append(updated, refreshed)
			continue
		}
		groupID := key.GroupID
		var groupName *string
		if key.Group != nil {
			groupID = key.Group.ID
			name := key.Group.Name
			groupName = &name
		}
		var remoteGroupID *int64
		if groupID > 0 {
			remoteGroupID = &groupID
		}
		refreshed, err := s.probeRepo.UpdateTargetBinding(ctx, target.ID, target.ProviderAPIKeyID, remoteGroupID, groupName, target.Platform)
		if err != nil {
			return nil, err
		}
		updated = append(updated, refreshed)
	}
	return updated, nil
}

// SyncProbeTargetBindings applies optimizer-owned account bindings to the
// corresponding monitoring targets immediately. This keeps the route name,
// group ID, traffic window, and next probe aligned without waiting for a UI
// refresh that performs a remote sync.
func (s *Sub2APIProviderProbeService) SyncProbeTargetBindings(ctx context.Context, providerID int64, accountIDs []int64) error {
	if len(accountIDs) == 0 {
		return nil
	}
	accounts, err := s.accountRepo.ListByProviderID(ctx, providerID)
	if err != nil {
		return fmt.Errorf("list accounts for probe binding sync: %w", err)
	}
	wanted := make(map[int64]struct{}, len(accountIDs))
	for _, accountID := range accountIDs {
		wanted[accountID] = struct{}{}
	}
	accountsByID := make(map[int64]Account, len(accountIDs))
	for _, account := range accounts {
		if _, ok := wanted[account.ID]; ok {
			accountsByID[account.ID] = account
		}
	}
	targets, err := s.probeRepo.ListTargets(ctx, providerID)
	if err != nil {
		return fmt.Errorf("list targets for optimized binding sync: %w", err)
	}
	for _, target := range targets {
		account, ok := accountsByID[target.AccountID]
		if !ok {
			continue
		}
		if _, err := s.probeRepo.UpdateTargetBinding(
			ctx,
			target.ID,
			account.ProviderAPIKeyID,
			account.RemoteGroupID,
			account.RemoteGroupName,
			account.Platform,
		); err != nil {
			return fmt.Errorf("sync optimized probe target %d: %w", target.ID, err)
		}
	}
	return nil
}

func (s *Sub2APIProviderProbeService) MarkProbeTargetsCostOptimize(ctx context.Context, targetIDs []int64, at time.Time) error {
	if len(targetIDs) == 0 {
		return nil
	}
	return s.probeRepo.MarkTargetsCostOptimize(ctx, targetIDs, at)
}

func (s *Sub2APIProviderProbeService) runTarget(ctx context.Context, target *ent.Sub2APIProviderProbeTarget) (*ent.Sub2APIProviderProbeTargetRun, string, error) {
	return s.runTargetWithAnswerProbe(ctx, target, false)
}

func (s *Sub2APIProviderProbeService) runTargetWithAnswerProbe(ctx context.Context, target *ent.Sub2APIProviderProbeTarget, answerProbe bool) (*ent.Sub2APIProviderProbeTargetRun, string, error) {
	if target == nil {
		return nil, "", fmt.Errorf("probe target is required")
	}
	useAnswerProbe := answerProbe && target.AnswerProbeEnabled && target.AnswerProbePrompt != nil && strings.TrimSpace(*target.AnswerProbePrompt) != ""
	started := time.Now()
	account, err := s.accountRepo.GetByID(ctx, target.AccountID)
	if err != nil {
		run, writeErr := s.writeTargetFailure(ctx, target, started, "unhealthy", fmt.Errorf("load account %d: %w", target.AccountID, err), useAnswerProbe)
		return run, "", writeErr
	}
	adminStateGeneration := sub2APIAdminAccountStateGeneration(account)
	if account.ProviderID == nil || *account.ProviderID != target.ProviderID {
		run, writeErr := s.writeTargetFailure(ctx, target, started, "unhealthy", fmt.Errorf("account is no longer linked to provider"), useAnswerProbe)
		return run, adminStateGeneration, writeErr
	}
	modelID := ""
	if configuredModel := configuredAccountTestModel(account); configuredModel != nil {
		modelID = *configuredModel
	}
	if (account.IsCanvas() || isProviderProbeMediaModel(modelID)) && !target.AllowMediaProbe {
		if useAnswerProbe {
			run, writeErr := s.writeTargetFailure(ctx, target, started, "unhealthy", fmt.Errorf("answer probe is disabled for this media account"), true)
			return run, adminStateGeneration, writeErr
		}
		now := time.Now()
		if err := s.probeRepo.MarkTargetRun(ctx, target.ID, now, ""); err != nil {
			return nil, adminStateGeneration, err
		}
		return nil, adminStateGeneration, nil
	}

	probeCtx, cancel := context.WithTimeout(ctx, time.Duration(target.TimeoutSeconds)*time.Second)
	var res *ScheduledTestResult
	var testErr error
	if useAnswerProbe {
		answerRunner, ok := s.accountTest.(Sub2APIAnswerProbeRunner)
		if !ok {
			cancel()
			run, writeErr := s.writeTargetFailure(ctx, target, started, "unhealthy", fmt.Errorf("answer probe is not supported by the account test runner"), true)
			return run, adminStateGeneration, writeErr
		}
		res, testErr = answerRunner.RunAnswerProbeBackground(probeCtx, target.AccountID, modelID, *target.AnswerProbePrompt)
	} else {
		res, testErr = s.accountTest.RunProbeTestBackground(probeCtx, target.AccountID, modelID)
	}
	cancel()
	finished := time.Now()
	status := "healthy"
	var category, message *string
	if testErr != nil || res == nil || res.Status != "success" {
		status = "unhealthy"
		probeErr := testErr
		if probeErr == nil && res != nil && res.ErrorMessage != "" {
			probeErr = fmt.Errorf("%s", res.ErrorMessage)
		}
		if probeErr == nil {
			probeErr = fmt.Errorf("account probe failed")
		}
		cat := classifyProbeError(probeErr)
		msg := trimProbeError(probeErr)
		category, message = &cat, &msg
	}
	var latency *int
	if res != nil {
		value := int(res.LatencyMs)
		latency = &value
		if !res.FinishedAt.IsZero() {
			finished = res.FinishedAt
		}
	}
	status = targetProbeStatus(status, latency, target.DegradedLatencyMs)
	input := &Sub2APIProviderProbeTargetRunInput{
		TargetID:         target.ID,
		ProviderID:       target.ProviderID,
		AccountID:        target.AccountID,
		ProviderAPIKeyID: target.ProviderAPIKeyID,
		RemoteGroupID:    target.RemoteGroupID,
		RemoteGroupName:  target.RemoteGroupName,
		Platform:         target.Platform,
		Status:           status,
		LatencyMS:        latency,
		ErrorCategory:    category,
		ErrorMessage:     message,
		StartedAt:        started,
		FinishedAt:       finished,
	}
	if modelID != "" {
		input.ModelID = &modelID
	}
	if useAnswerProbe && res != nil && strings.TrimSpace(res.ResponseText) != "" {
		responseText := res.ResponseText
		if len(responseText) > maxAnswerProbeResponseBytes {
			cutoff := maxAnswerProbeResponseBytes
			for cutoff > 0 && !utf8.RuneStart(responseText[cutoff]) {
				cutoff--
			}
			responseText = responseText[:cutoff]
		}
		input.ResponseText = &responseText
	}
	input.AnswerProbe = useAnswerProbe
	run, err := s.probeRepo.CreateTargetRun(ctx, input)
	if err != nil {
		return nil, adminStateGeneration, err
	}
	if !useAnswerProbe {
		if err := s.probeRepo.MarkTargetRun(ctx, target.ID, finished, status); err != nil {
			return nil, adminStateGeneration, err
		}
	}
	return run, adminStateGeneration, nil
}

func latestProbeErrorMessage(run *ent.Sub2APIProviderProbeTargetRun) string {
	if run != nil && run.ErrorMessage != nil && strings.TrimSpace(*run.ErrorMessage) != "" {
		return strings.TrimSpace(*run.ErrorMessage)
	}
	return "账号探针请求失败，当前分组不可用"
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func consecutiveTargetProbeStatus(runs []*ent.Sub2APIProviderProbeTargetRun, status string) int {
	count := 0
	for _, run := range runs {
		if run == nil {
			continue
		}
		if string(run.Status) != status {
			break
		}
		count++
	}
	return count
}

// consecutiveTargetProbeRecoveryStatus counts consecutive responsive probe
// results. Both healthy (green) and degraded (yellow) prove that the route
// responded; only unhealthy (red) or an unknown state breaks recovery.
func consecutiveTargetProbeRecoveryStatus(runs []*ent.Sub2APIProviderProbeTargetRun) int {
	count := 0
	for _, run := range runs {
		if run == nil {
			continue
		}
		switch string(run.Status) {
		case "healthy", "degraded":
			count++
		default:
			return count
		}
	}
	return count
}

// projectAccountStatusFromProbe is the only path where a Provider probe
// writes the real Account row shown in Account Management. Once the configured
// streak is reached, probe status synchronization is the
// final safety boundary: request-time pool/custom-code policies cannot leave a
// repeatedly failing account schedulable.
func (s *Sub2APIProviderProbeService) projectAccountStatusFromProbe(
	ctx context.Context,
	cfg *ent.Sub2APIProviderProbeConfig,
	target *ent.Sub2APIProviderProbeTarget,
	run *ent.Sub2APIProviderProbeTargetRun,
	history []*ent.Sub2APIProviderProbeTargetRun,
	expectedAdminGeneration string,
	deferFailureToOptimizer bool,
) error {
	if cfg == nil || target == nil || run == nil {
		return nil
	}
	if len(history) == 0 || history[0].ID != run.ID {
		history = append([]*ent.Sub2APIProviderProbeTargetRun{run}, history...)
	}
	failureThreshold := cfg.AccountStatusFailureThreshold
	if failureThreshold < 1 {
		failureThreshold = defaultProbeFailureThreshold
	}
	recoveryThreshold := cfg.AccountStatusRecoveryThreshold
	if recoveryThreshold < 1 {
		recoveryThreshold = defaultProbeRecoveryThreshold
	}
	status := string(run.Status)
	if status == "unhealthy" {
		if consecutiveTargetProbeStatus(history, "unhealthy") < failureThreshold {
			return nil
		}
		message := latestProbeErrorMessage(run)
		account, err := s.accountRepo.GetByID(ctx, target.AccountID)
		if err != nil {
			return err
		}
		// Manual error/disable and manual pause remain authoritative.
		if account.Status != StatusActive || !account.Schedulable {
			if managed, present := probeManagedAccountStatus(account); !present || !managed {
				if recoverable, runtimePresent := probeRuntimeRecoverableAccountError(account); !runtimePresent || !recoverable {
					return nil
				}
			}
		}
		category := ""
		if run.ErrorCategory != nil {
			category = *run.ErrorCategory
		}
		if deferFailureToOptimizer && s.autoOptimizeTrigger != nil && account.Sub2APIOptimizeEnabled && optimizeAccountConfigError(account) == "" && probeErrorAllowsAutoOptimize(category) {
			// The optimizer gets the first chance to move the remote key. Its
			// completion path quarantines a still-unavailable account; only a fully
			// tested candidate set receives the stronger exhausted marker.
			return nil
		}
		return s.markProbeManagedAccountError(ctx, target.AccountID, message, expectedAdminGeneration)
	}
	// A degraded probe proves that the route responds, although it violates the
	// configured latency quality bar. Yellow and green results both count toward
	// recovery; red or unknown results break the consecutive recovery streak.
	if status != "healthy" && status != "degraded" {
		return nil
	}
	if consecutiveTargetProbeRecoveryStatus(history) < recoveryThreshold {
		return nil
	}
	return s.clearProbeManagedAccountError(ctx, target.AccountID, expectedAdminGeneration)
}

func (s *Sub2APIProviderProbeService) markProbeManagedAccountError(ctx context.Context, accountID int64, message, expectedAdminGeneration string) error {
	return markProbeManagedAccountError(ctx, s.accountRepo, accountID, message, expectedAdminGeneration)
}

func markProbeManagedAccountError(ctx context.Context, repo Sub2APIAccountRepository, accountID int64, message string, expectedAdminGeneration ...string) error {
	generation := ""
	if len(expectedAdminGeneration) > 0 {
		generation = expectedAdminGeneration[0]
	}
	if atomicRepo, ok := repo.(ProbeManagedAccountStateRepository); ok {
		_, err := atomicRepo.SetProbeManagedError(ctx, accountID, message, false, generation)
		return err
	}
	account, err := repo.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("load account before probe quarantine: %w", err)
	}
	if sub2APIAdminAccountStateGeneration(account) != generation {
		return nil
	}
	// Never take over an account that was already disabled or errored by an
	// administrator/another state machine. An active, schedulable account can
	// receive the marker directly; a blocked account is claimable only when a
	// request-time recoverable marker proves the probe may own its recovery.
	if account.Status != StatusActive || !account.Schedulable {
		// A request-time 403/insufficient-balance path may already have moved
		// the account to error or temporary unschedulable before this probe ran.
		// Claim that recoverable state for the probe without overriding a manual
		// error/disable that carries no runtime marker.
		if recoverable, present := probeRuntimeRecoverableAccountError(account); present && recoverable {
			if err := repo.UpdateExtra(ctx, accountID, map[string]any{
				probeManagedAccountStatusExtraKey: true,
				probeGroupsExhaustedExtraKey:      false,
				probeGroupsExhaustedMessageKey:    "",
			}); err != nil {
				return fmt.Errorf("claim runtime account error for probe recovery: %w", err)
			}
		}
		return nil
	}
	if err := repo.UpdateExtra(ctx, accountID, map[string]any{
		probeManagedAccountStatusExtraKey: true,
		probeGroupsExhaustedExtraKey:      false,
		probeGroupsExhaustedMessageKey:    "",
	}); err != nil {
		return fmt.Errorf("mark probe-managed account error: %w", err)
	}
	if err := repo.SetError(ctx, accountID, message); err != nil {
		return fmt.Errorf("set probe account error: %w", err)
	}
	return nil
}

func markProbeManagedAccountExhaustedError(ctx context.Context, repo Sub2APIAccountRepository, accountID int64, message, expectedAdminGeneration string) error {
	if atomicRepo, ok := repo.(ProbeManagedAccountStateRepository); ok {
		_, err := atomicRepo.SetProbeManagedError(ctx, accountID, message, true, expectedAdminGeneration)
		return err
	}
	if err := markProbeManagedAccountError(ctx, repo, accountID, message, expectedAdminGeneration); err != nil {
		return err
	}
	return markProbeGroupsExhausted(ctx, repo, accountID, message, expectedAdminGeneration)
}

// markProbeGroupsExhausted records the display marker only while the account
// still belongs to the probe-owned state machine. An administrator may take
// ownership back while candidate groups are being tested.
func markProbeGroupsExhausted(ctx context.Context, repo Sub2APIAccountRepository, accountID int64, message string, expectedAdminGeneration ...string) error {
	account, err := repo.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("load account before marking probe groups exhausted: %w", err)
	}
	if len(expectedAdminGeneration) > 0 && sub2APIAdminAccountStateGeneration(account) != expectedAdminGeneration[0] {
		return nil
	}
	managed, managedPresent := probeManagedAccountStatus(account)
	if !managedPresent || !managed {
		return nil
	}
	return repo.UpdateExtra(ctx, accountID, map[string]any{
		probeGroupsExhaustedExtraKey:      true,
		probeGroupsExhaustedMessageKey:    message,
		probeManagedAccountStatusExtraKey: true,
	})
}

func (s *Sub2APIProviderProbeService) clearProbeManagedAccountError(ctx context.Context, accountID int64, expectedAdminGeneration string) error {
	recovered, err := clearProbeManagedAccountError(ctx, s.accountRepo, accountID, expectedAdminGeneration)
	if err != nil {
		return err
	}
	if recovered && s.rateLimitService != nil {
		s.rateLimitService.ResetOpenAI403Counter(ctx, accountID)
	}
	return nil
}

func clearProbeManagedAccountError(ctx context.Context, repo Sub2APIAccountRepository, accountID int64, expectedAdminGeneration ...string) (bool, error) {
	generation := ""
	if len(expectedAdminGeneration) > 0 {
		generation = expectedAdminGeneration[0]
	}
	if atomicRepo, ok := repo.(ProbeManagedAccountStateRepository); ok {
		return atomicRepo.RecoverProbeManagedAccount(ctx, accountID, generation)
	}
	account, err := repo.GetByID(ctx, accountID)
	if err != nil {
		return false, fmt.Errorf("load account for probe-state recovery: %w", err)
	}
	managed, managedPresent := probeManagedAccountStatus(account)
	runtimeRecoverable, runtimePresent := probeRuntimeRecoverableAccountError(account)
	shouldRecover := (managedPresent && managed) || (runtimePresent && runtimeRecoverable)
	if !shouldRecover || sub2APIAdminAccountStateGeneration(account) != generation {
		return false, nil
	}
	if shouldRecover {
		if account.Status == StatusError {
			if err := repo.ClearError(ctx, accountID); err != nil {
				return false, fmt.Errorf("clear probe-managed account error: %w", err)
			}
		}
	}
	if err := repo.UpdateExtra(ctx, accountID, map[string]any{
		probeManagedAccountStatusExtraKey:           false,
		probeRuntimeRecoverableAccountErrorExtraKey: false,
		probeGroupsExhaustedExtraKey:                false,
		probeGroupsExhaustedMessageKey:              "",
	}); err != nil {
		return false, err
	}
	return true, nil
}

func probeManagedAccountStatus(account *Account) (bool, bool) {
	if account == nil || account.Extra == nil {
		return false, false
	}
	value, present := account.Extra[probeManagedAccountStatusExtraKey]
	managed, valid := value.(bool)
	return managed, present && valid
}

func probeRuntimeRecoverableAccountError(account *Account) (bool, bool) {
	if account == nil || account.Extra == nil {
		return false, false
	}
	value, present := account.Extra[probeRuntimeRecoverableAccountErrorExtraKey]
	recoverable, valid := value.(bool)
	return recoverable, present && valid
}

func probeGroupsExhausted(account *Account) bool {
	if account == nil || account.Extra == nil {
		return false
	}
	exhausted, _ := account.Extra[probeGroupsExhaustedExtraKey].(bool)
	return exhausted
}

func (s *Sub2APIProviderProbeService) runTargetIfProviderAvailable(ctx context.Context, target *ent.Sub2APIProviderProbeTarget) (*ent.Sub2APIProviderProbeTargetRun, string, bool, error) {
	return s.runTargetIfProviderAvailableWithAnswerProbe(ctx, target, false)
}

func (s *Sub2APIProviderProbeService) runAnswerProbeIfProviderAvailable(ctx context.Context, target *ent.Sub2APIProviderProbeTarget) (*ent.Sub2APIProviderProbeTargetRun, string, bool, error) {
	return s.runTargetIfProviderAvailableWithAnswerProbe(ctx, target, true)
}

func (s *Sub2APIProviderProbeService) runTargetIfProviderAvailableWithAnswerProbe(ctx context.Context, target *ent.Sub2APIProviderProbeTarget, answerProbe bool) (*ent.Sub2APIProviderProbeTargetRun, string, bool, error) {
	if target == nil {
		return nil, "", true, fmt.Errorf("probe target is required")
	}
	release, acquired := s.operationGate.TryAcquire(ctx, target.ProviderID, sub2APIProviderProbeOperationTTL)
	if !acquired {
		return nil, "", false, nil
	}
	defer release()
	run, generation, err := s.runTargetWithAnswerProbe(ctx, target, answerProbe)
	return run, generation, true, err
}

func (s *Sub2APIProviderProbeService) runScheduledAnswerProbes(ctx context.Context, providerID int64) error {
	targets, err := s.ensureTargets(ctx, providerID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	var probeErr error
	for _, target := range targets {
		if target == nil || !target.AnswerProbeEnabled || target.AnswerProbePrompt == nil || strings.TrimSpace(*target.AnswerProbePrompt) == "" {
			continue
		}
		recentRuns, historyErr := s.probeRepo.ListRecentAnswerProbeRuns(ctx, target.ID, now.Add(-24*time.Hour), 1)
		if historyErr != nil {
			probeErr = errors.Join(probeErr, fmt.Errorf("load last answer probe for target %d: %w", target.ID, historyErr))
			continue
		}
		var lastAnswerAt *time.Time
		if len(recentRuns) > 0 {
			lastAnswerAt = &recentRuns[0].FinishedAt
		}
		if !shouldRunScheduledAnswerProbe(target, lastAnswerAt, now) {
			continue
		}
		_, _, acquired, runErr := s.runAnswerProbeIfProviderAvailable(ctx, target)
		if acquired && runErr != nil {
			probeErr = errors.Join(probeErr, fmt.Errorf("answer probe target %d: %w", target.ID, runErr))
		}
	}
	return probeErr
}

func (s *Sub2APIProviderProbeService) writeTargetFailure(ctx context.Context, target *ent.Sub2APIProviderProbeTarget, started time.Time, status string, err error, answerProbe bool) (*ent.Sub2APIProviderProbeTargetRun, error) {
	if status == "" {
		status = "unhealthy"
	}
	category := classifyProbeError(err)
	message := trimProbeError(err)
	finished := time.Now()
	input := &Sub2APIProviderProbeTargetRunInput{
		TargetID: target.ID, ProviderID: target.ProviderID, AccountID: target.AccountID,
		ProviderAPIKeyID: target.ProviderAPIKeyID, RemoteGroupID: target.RemoteGroupID, RemoteGroupName: target.RemoteGroupName,
		Platform: target.Platform, Status: status, ErrorCategory: &category, ErrorMessage: &message,
		StartedAt: started, FinishedAt: finished, AnswerProbe: answerProbe,
	}
	run, writeErr := s.probeRepo.CreateTargetRun(ctx, input)
	if writeErr != nil {
		return nil, writeErr
	}
	if !answerProbe {
		if markErr := s.probeRepo.MarkTargetRun(ctx, target.ID, finished, status); markErr != nil {
			return nil, markErr
		}
	}
	return run, nil
}

func (s *Sub2APIProviderProbeService) targetHealths(ctx context.Context, targets []*ent.Sub2APIProviderProbeTarget, now time.Time) ([]*Sub2APIProviderProbeTargetHealth, error) {
	if len(targets) == 0 {
		return []*Sub2APIProviderProbeTargetHealth{}, nil
	}
	accountIDs := make([]int64, 0, len(targets))
	for _, target := range targets {
		accountIDs = append(accountIDs, target.AccountID)
	}
	accounts, err := s.accountRepo.GetByIDs(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	accountsByID := make(map[int64]*Account, len(accounts))
	for _, account := range accounts {
		if account != nil {
			accountsByID[account.ID] = account
		}
	}
	states, err := s.accountHealthStates(ctx, targets[0].ProviderID)
	if err != nil {
		return nil, err
	}
	requests, err := s.passiveRequestEvents(ctx, targets[0].ProviderID, now.Add(-24*time.Hour), now, 10000)
	if err != nil {
		return nil, err
	}
	timeline, err := s.passiveMinuteBuckets(ctx, targets[0].ProviderID, now)
	if err != nil {
		return nil, err
	}
	cacheStatuses := map[int64]*ProviderCacheProtectionStatus{}
	for _, target := range targets {
		if states[target.AccountID].Policy.CacheProtection.Enabled {
			if cached, e := s.providerCacheStatuses(ctx, target.ProviderID); e == nil {
				cacheStatuses = cached
			}
			break
		}
	}
	out := make([]*Sub2APIProviderProbeTargetHealth, 0, len(targets))
	for _, target := range targets {
		var answerRuns []*ent.Sub2APIProviderProbeTargetRun
		if target.AnswerProbeEnabled {
			answerRuns, err = s.probeRepo.ListRecentAnswerProbeRuns(ctx, target.ID, now.Add(-answerProbeHistoryWindow), answerProbeHistoryLimit)
			if err != nil {
				return nil, err
			}
		}
		health := targetHealthFromTarget(target, accountsByID[target.AccountID], answerRuns, now)
		state, ok := states[target.AccountID]
		if !ok {
			state = ProviderAccountHealthState{AccountID: target.AccountID, ProviderID: target.ProviderID, Phase: "observing", Policy: DefaultProviderAccountHealthPolicy()}
		}
		observation, _ := hybridObserve(state, requests[target.AccountID], now)
		events := requests[target.AccountID]
		if len(events) > targetHealthTimelineResultLimit {
			events = events[:targetHealthTimelineResultLimit]
		}
		applyPassiveRequestHealth(health, &observation, events, hybridPolicyAsPassive(state.Policy), now)
		health.Buckets = timeline[target.AccountID]
		health.HybridHealth = &state
		if state.Policy.CacheProtection.Enabled {
			if cached := cacheStatuses[target.AccountID]; cached != nil && cached.Generation == providerCacheGeneration(accountsByID[target.AccountID], state.Policy.CacheProtection) {
				health.CacheProtection = cached
			}
		}

		if state.Phase == "recovering" {
			health.Status = "unhealthy"
			health.MonitoringSource = "recovery_probes"
			health.TestModel = configuredAccountTestModel(accountsByID[target.AccountID])
			health.LatencyMS = state.LastProbeLatencyMS
			health.LastCheckedAt = state.LastProbeAt
			since := now.UTC().Truncate(time.Minute).Add(-time.Hour)
			if state.ObserveSince.After(since) {
				since = state.ObserveSince
			}
			// Recovery can run every 30 seconds; retain the full hour, not just
			// the latest 60 results. Explicit answer tests are not health samples.
			runs, err := s.probeRepo.ListRecentTargetRuns(ctx, []int64{target.ID}, since, 10000)
			if err != nil {
				return nil, err
			}
			recoveryRuns := make([]*ent.Sub2APIProviderProbeTargetRun, 0, len(runs))
			for _, run := range runs {
				if run != nil && !run.AnswerProbe {
					recoveryRuns = append(recoveryRuns, run)
				}
			}
			health.Buckets = buildTargetProbeSamplesWithLimit(recoveryRuns, state.Policy.TimeoutMS, len(recoveryRuns))
		}
		trafficSince := now.Add(-time.Hour)
		if target.RouteChangedAt != nil && target.RouteChangedAt.After(trafficSince) {
			trafficSince = *target.RouteChangedAt
		}
		if traffic, trafficErr := s.probeRepo.TargetTrafficStats(ctx, target.AccountID, trafficSince); trafficErr == nil && traffic != nil {
			if traffic.RequestCount > 0 && traffic.AverageDurationMS > 0 {
				averageDuration := traffic.AverageDurationMS
				health.AverageDurationMS = &averageDuration
			}
			health.CacheHitRateAvailable = traffic.CacheHitRateAvailable
			if traffic.CacheHitRateAvailable {
				cacheHitRate := traffic.CacheHitRate
				health.CacheHitRate = &cacheHitRate
			}
		}

		out = append(out, health)
	}
	return out, nil
}

func targetHealthFromTarget(target *ent.Sub2APIProviderProbeTarget, account *Account, runs []*ent.Sub2APIProviderProbeTargetRun, _ time.Time) *Sub2APIProviderProbeTargetHealth {
	health := &Sub2APIProviderProbeTargetHealth{
		ID: target.ID, ProviderID: target.ProviderID, AccountID: target.AccountID, ProviderAPIKeyID: target.ProviderAPIKeyID,
		RemoteGroupID: target.RemoteGroupID, RemoteGroupName: target.RemoteGroupName, Platform: target.Platform,
		Enabled: target.Enabled, IntervalSeconds: target.IntervalSeconds,
		AdaptiveIntervalEnabled: target.AdaptiveIntervalEnabled,
		HealthyIntervalSeconds:  target.HealthyIntervalSeconds, HealthyIntervalThreshold: target.HealthyIntervalThreshold,
		StableHealthyIntervalSeconds: target.StableHealthyIntervalSeconds, StableHealthyThreshold: target.StableHealthyThreshold,
		ConsecutiveHealthy: target.ConsecutiveHealthy, CurrentIntervalSeconds: effectiveProbeTargetIntervalSeconds(target),
		AnswerProbeEnabled: target.AnswerProbeEnabled, AnswerProbePrompt: target.AnswerProbePrompt,
		AnswerProbeIntervalSeconds: target.AnswerProbeIntervalSeconds,
		AllowMediaProbe:            target.AllowMediaProbe, TimeoutSeconds: target.TimeoutSeconds, DegradedLatencyMS: target.DegradedLatencyMs,
		DegradedOptimizeThreshold: target.DegradedOptimizeThreshold, CostOptimizeEnabled: target.CostOptimizeEnabled,
		CostOptimizeIntervalSeconds: target.CostOptimizeIntervalSeconds, CostOptimizeHealthyThreshold: target.CostOptimizeHealthyThreshold,
		LastCostOptimizeAt: target.LastCostOptimizeAt,
		FailureThreshold:   target.FailureThreshold, RecoveryThreshold: target.RecoveryThreshold, LastRunAt: target.LastRunAt,
		RouteChangedAt: target.RouteChangedAt, Status: "unknown",
	}
	if account != nil {
		health.AccountStatus = account.Status
		health.AccountName = account.Name
		health.RemoteGroupMultiplier = account.RemoteGroupMultiplier
		health.Sub2APIOptimizeEnabled = account.Sub2APIOptimizeEnabled
		health.Sub2APIMinMultiplier = account.Sub2APIMinMultiplier
		health.Sub2APIMaxMultiplier = account.Sub2APIMaxMultiplier
		health.Sub2APIOptimizeGroupID = account.Sub2APIOptimizeGroupID
		health.Sub2APIOptimizeGroupIDs = normalizeSub2APIOptimizeGroupIDs(account.Sub2APIOptimizeGroupIDs)
		if health.Platform == "" {
			health.Platform = account.Platform
		}
	}
	health.TestModel = configuredAccountTestModel(account)
	health.Buckets = buildTargetProbeSamples(runs, target.DegradedLatencyMs)
	health.AnswerHistory = buildProviderAnswerHistory(runs)
	if latest := firstTargetProbeRun(runs); latest != nil {
		health.AnswerText = derefString(latest.ResponseText)
		health.AnswerAt = &latest.FinishedAt
	}
	if !target.Enabled {
		health.Status = "disabled"
		return health
	}
	if health.TestModel != nil && isProviderProbeMediaModel(*health.TestModel) && !target.AllowMediaProbe {
		health.Status = "disabled"
		return health
	}
	if account != nil && account.IsCanvas() && !target.AllowMediaProbe {
		health.Status = "disabled"
		return health
	}
	latest := firstTargetProbeRun(runs)
	if latest == nil {
		return health
	}
	health.Status = targetProbeStatusFromRun(latest, target.DegradedLatencyMs)
	health.LatencyMS = latest.LatencyMs
	health.TrafficRequestCount = latest.TrafficRequestCount
	health.TrafficSuccessRate = latest.TrafficSuccessRate
	health.TrafficP95LatencyMS = latest.TrafficP95LatencyMs
	health.ErrorCategory = latest.ErrorCategory
	health.ErrorMessage = latest.ErrorMessage
	health.LastCheckedAt = &latest.FinishedAt
	for _, run := range runs {
		if run == nil {
			continue
		}
		if string(run.Status) != "unhealthy" {
			break
		}
		health.ConsecutiveFailures++
	}
	return health
}

func targetHealthFromRun(run *ent.Sub2APIProviderProbeTargetRun, degradedLatencyMS int) *Sub2APIProviderProbeTargetHealth {
	if run == nil {
		return &Sub2APIProviderProbeTargetHealth{Status: "unknown"}
	}
	return &Sub2APIProviderProbeTargetHealth{
		ID: run.TargetID, ProviderID: run.ProviderID, AccountID: run.AccountID, ProviderAPIKeyID: run.ProviderAPIKeyID,
		RemoteGroupID: run.RemoteGroupID, RemoteGroupName: run.RemoteGroupName, Platform: run.Platform,
		TestModel: run.ModelID, Status: targetProbeStatusFromRun(run, degradedLatencyMS), LatencyMS: run.LatencyMs,
		TrafficRequestCount: run.TrafficRequestCount, TrafficSuccessRate: run.TrafficSuccessRate,
		TrafficP95LatencyMS: run.TrafficP95LatencyMs, ErrorCategory: run.ErrorCategory, ErrorMessage: run.ErrorMessage,
		AnswerText: derefString(run.ResponseText), AnswerAt: &run.FinishedAt,
		AnswerHistory: buildProviderAnswerHistory([]*ent.Sub2APIProviderProbeTargetRun{run}),
		LastCheckedAt: &run.FinishedAt,
	}
}

func buildProviderAnswerHistory(runs []*ent.Sub2APIProviderProbeTargetRun) []Sub2APIProviderAnswer {
	answers := make([]Sub2APIProviderAnswer, 0, min(len(runs), 100))
	for _, run := range runs {
		if run == nil || (run.ResponseText == nil && run.ErrorMessage == nil) {
			continue
		}
		answer := Sub2APIProviderAnswer{At: run.FinishedAt, LatencyMS: run.LatencyMs}
		if run.ModelID != nil {
			answer.Model = *run.ModelID
		}
		if run.ResponseText != nil {
			answer.Text = *run.ResponseText
		}
		if run.ErrorMessage != nil {
			answer.Error = *run.ErrorMessage
		}
		answers = append(answers, answer)
		if len(answers) >= 100 {
			break
		}
	}
	return answers
}

func firstTargetProbeRun(runs []*ent.Sub2APIProviderProbeTargetRun) *ent.Sub2APIProviderProbeTargetRun {
	for _, run := range runs {
		if run != nil {
			return run
		}
	}
	return nil
}

// buildTargetProbeSamples converts newest-first repository rows into the
// oldest-to-newest event sequence rendered by the account timeline. Every
// returned point is backed by exactly one persisted probe run.
func buildTargetProbeSamples(runs []*ent.Sub2APIProviderProbeTargetRun, degradedLatencyMS int) []Sub2APIProviderHealthBucket {
	return buildTargetProbeSamplesWithLimit(runs, degradedLatencyMS, targetHealthTimelineResultLimit)
}

func buildTargetProbeSamplesWithLimit(runs []*ent.Sub2APIProviderProbeTargetRun, degradedLatencyMS, limit int) []Sub2APIProviderHealthBucket {
	newestFirst := make([]*ent.Sub2APIProviderProbeTargetRun, 0, min(len(runs), limit))
	for _, run := range runs {
		if run == nil {
			continue
		}
		newestFirst = append(newestFirst, run)
		if len(newestFirst) == limit {
			break
		}
	}

	samples := make([]Sub2APIProviderHealthBucket, 0, len(newestFirst))
	for index := len(newestFirst) - 1; index >= 0; index-- {
		run := newestFirst[index]
		status := targetProbeStatusFromRun(run, degradedLatencyMS)
		sample := Sub2APIProviderHealthBucket{
			StartedAt:          run.StartedAt,
			EndedAt:            run.FinishedAt,
			Status:             status,
			SampleCount:        1,
			MaxHealthLatencyMS: run.LatencyMs,
			LastError:          run.ErrorMessage,
		}
		switch status {
		case "healthy":
			sample.HealthySamples = 1
		case "degraded":
			sample.DegradedSamples = 1
		case "unhealthy":
			sample.UnhealthySamples = 1
		}
		samples = append(samples, sample)
	}
	return samples
}

// configuredAccountTestModel is the single source of truth for account probes.
// Sub2APIProviderProbeTarget.TestModel is retained only for database backward
// compatibility; legacy values must never override current account settings.
func configuredAccountTestModel(account *Account) *string {
	if account != nil && account.Sub2APITestModel != nil {
		if model := strings.TrimSpace(*account.Sub2APITestModel); model != "" {
			return &model
		}
	}
	return nil
}

// targetProbeStatus derives display status from the current probe result and
// threshold. Real user traffic is stored as diagnostic evidence, but never
// changes the account-probe verdict. An account probe answers one question:
// "did this account's configured test request succeed within its threshold?"
func targetProbeStatus(status string, latencyMS *int, degradedLatencyMS int) string {
	if status == "unhealthy" {
		return status
	}
	if latencyMS != nil {
		if degradedLatencyMS > 0 && *latencyMS > degradedLatencyMS {
			return "degraded"
		}
		if status == "healthy" || status == "degraded" {
			return "healthy"
		}
	}
	return status
}

func targetProbeStatusFromRun(run *ent.Sub2APIProviderProbeTargetRun, degradedLatencyMS int) string {
	if run == nil {
		return "unknown"
	}
	return targetProbeStatus(string(run.Status), run.LatencyMs, degradedLatencyMS)
}

func validateProbeTargetInput(input *Sub2APIProviderProbeTargetInput) error {
	if input == nil {
		return invalidProviderProbeConfig("probe target config is required")
	}
	if input.TestModel != nil {
		return invalidProviderProbeConfig("test_model is managed by the linked account configuration")
	}
	if input.AnswerProbeEnabled != nil && *input.AnswerProbeEnabled && input.AnswerProbePrompt == nil {
		return invalidProviderProbeConfig("answer_probe_prompt is required when answer probe is enabled")
	}
	if input.AnswerProbePrompt != nil && len(strings.TrimSpace(*input.AnswerProbePrompt)) > 12000 {
		return invalidProviderProbeConfig("answer_probe_prompt must be at most 12000 characters")
	}
	if input.AnswerProbeIntervalSeconds != nil && (*input.AnswerProbeIntervalSeconds < 30 || *input.AnswerProbeIntervalSeconds > 86400) {
		return invalidProviderProbeConfig("answer_probe_interval_seconds must be between 30 and 86400")
	}
	if input.AnswerProbeEnabled != nil && *input.AnswerProbeEnabled && input.AnswerProbePrompt != nil && strings.TrimSpace(*input.AnswerProbePrompt) == "" {
		return invalidProviderProbeConfig("answer_probe_prompt is required when answer probe is enabled")
	}
	if input.IntervalSeconds != nil && (*input.IntervalSeconds < 30 || *input.IntervalSeconds > 86400) {
		return invalidProviderProbeConfig("interval_seconds must be between 30 and 86400")
	}
	if input.HealthyIntervalSeconds != nil && (*input.HealthyIntervalSeconds < 30 || *input.HealthyIntervalSeconds > 86400) {
		return invalidProviderProbeConfig("healthy_interval_seconds must be between 30 and 86400")
	}
	if input.StableHealthyIntervalSeconds != nil && (*input.StableHealthyIntervalSeconds < 30 || *input.StableHealthyIntervalSeconds > 86400) {
		return invalidProviderProbeConfig("stable_healthy_interval_seconds must be between 30 and 86400")
	}
	if input.HealthyIntervalThreshold != nil && (*input.HealthyIntervalThreshold < 1 || *input.HealthyIntervalThreshold > 100) {
		return invalidProviderProbeConfig("healthy_interval_threshold must be between 1 and 100")
	}
	if input.StableHealthyThreshold != nil && (*input.StableHealthyThreshold < 1 || *input.StableHealthyThreshold > 100) {
		return invalidProviderProbeConfig("stable_healthy_threshold must be between 1 and 100")
	}
	if input.TimeoutSeconds != nil && (*input.TimeoutSeconds < 3 || *input.TimeoutSeconds > 120) {
		return invalidProviderProbeConfig("timeout_seconds must be between 3 and 120")
	}
	if input.DegradedLatencyMS != nil && (*input.DegradedLatencyMS < 100 || *input.DegradedLatencyMS > 120000) {
		return invalidProviderProbeConfig("degraded_latency_ms must be between 100 and 120000")
	}
	if input.DegradedOptimizeThreshold != nil && (*input.DegradedOptimizeThreshold < 1 || *input.DegradedOptimizeThreshold > 20) {
		return invalidProviderProbeConfig("degraded_optimize_threshold must be between 1 and 20")
	}
	if input.CostOptimizeIntervalSeconds != nil && (*input.CostOptimizeIntervalSeconds < 1800 || *input.CostOptimizeIntervalSeconds > 86400) {
		return invalidProviderProbeConfig("cost_optimize_interval_seconds must be between 1800 and 86400")
	}
	if input.CostOptimizeHealthyThreshold != nil && (*input.CostOptimizeHealthyThreshold < 1 || *input.CostOptimizeHealthyThreshold > 20) {
		return invalidProviderProbeConfig("cost_optimize_healthy_threshold must be between 1 and 20")
	}
	if input.FailureThreshold != nil && (*input.FailureThreshold < 1 || *input.FailureThreshold > 20) {
		return invalidProviderProbeConfig("failure_threshold must be between 1 and 20")
	}
	if input.RecoveryThreshold != nil && (*input.RecoveryThreshold < 1 || *input.RecoveryThreshold > 20) {
		return invalidProviderProbeConfig("recovery_threshold must be between 1 and 20")
	}
	return nil
}

func validateEffectiveProbeTarget(target *ent.Sub2APIProviderProbeTarget, input *Sub2APIProviderProbeTargetInput) error {
	allowMedia := target.AllowMediaProbe
	if input.AllowMediaProbe != nil {
		allowMedia = *input.AllowMediaProbe
	}
	interval := target.IntervalSeconds
	if input.IntervalSeconds != nil {
		interval = *input.IntervalSeconds
	}
	adaptive := target.AdaptiveIntervalEnabled
	if input.AdaptiveIntervalEnabled != nil {
		adaptive = *input.AdaptiveIntervalEnabled
	}
	healthyInterval := target.HealthyIntervalSeconds
	if input.HealthyIntervalSeconds != nil {
		healthyInterval = *input.HealthyIntervalSeconds
	}
	stableInterval := target.StableHealthyIntervalSeconds
	if input.StableHealthyIntervalSeconds != nil {
		stableInterval = *input.StableHealthyIntervalSeconds
	}
	healthyThreshold := target.HealthyIntervalThreshold
	if input.HealthyIntervalThreshold != nil {
		healthyThreshold = *input.HealthyIntervalThreshold
	}
	stableThreshold := target.StableHealthyThreshold
	if input.StableHealthyThreshold != nil {
		stableThreshold = *input.StableHealthyThreshold
	}
	if adaptive && healthyInterval < interval {
		return invalidProviderProbeConfig("healthy_interval_seconds must be greater than or equal to interval_seconds")
	}
	if adaptive && stableInterval < healthyInterval {
		return invalidProviderProbeConfig("stable_healthy_interval_seconds must be greater than or equal to healthy_interval_seconds")
	}
	if adaptive && stableThreshold <= healthyThreshold {
		return invalidProviderProbeConfig("stable_healthy_threshold must be greater than healthy_interval_threshold")
	}
	if allowMedia && interval < minMediaProbeIntervalSeconds {
		return invalidProviderProbeConfig(fmt.Sprintf("interval_seconds must be at least %d when media probes are allowed", minMediaProbeIntervalSeconds))
	}
	if allowMedia && adaptive && (healthyInterval < minMediaProbeIntervalSeconds || stableInterval < minMediaProbeIntervalSeconds) {
		return invalidProviderProbeConfig(fmt.Sprintf("adaptive probe intervals must be at least %d when media probes are allowed", minMediaProbeIntervalSeconds))
	}
	return nil
}
