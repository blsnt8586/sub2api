package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/patrickmn/go-cache"
	"golang.org/x/sync/singleflight"
)

type providerRequestHealthTrackedKey struct{}

// Retry local selection, not forwarding: keep request failures, probation and
// session restrictions in place. A successful first pass never runs twice.
func selectWithRotationFallback[T any](ctx context.Context, normal, relaxed map[int64]struct{}, sticky func() (int64, error), pick func(map[int64]struct{}) (T, error), accountID func(T) int64) (T, error) {
	result, err := pick(normal)
	if len(normal) == len(relaxed) || ctx.Err() != nil || !errors.Is(err, ErrNoAvailableAccounts) {
		return result, err
	}
	for _, ids := range rotationFallbackPasses(normal, relaxed, sticky) {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		result, err = pick(ids)
		if err == nil {
			if id := accountID(result); id > 0 {
				if _, marked := normal[id]; marked {
					recordRotationFallback(ctx, id)
				}
			}
			break
		}
		if !errors.Is(err, ErrNoAvailableAccounts) {
			break
		}
	}
	return result, err
}

// Try another marked account before returning to the marked sticky owner.
func rotationFallbackPasses(normal, relaxed map[int64]struct{}, sticky func() (int64, error)) []map[int64]struct{} {
	if len(normal)-len(relaxed) > 1 {
		id, _ := sticky()
		_, marked := normal[id]
		_, hard := relaxed[id]
		if id > 0 && marked && !hard {
			return []map[int64]struct{}{unionRotationExclusions(relaxed, map[int64]struct{}{id: {}}), relaxed}
		}
	}
	return []map[int64]struct{}{relaxed}
}

func recordRotationFallback(ctx context.Context, id int64) {
	if id <= 0 {
		return
	}
	RecordOpsSchedulingDecision(ctx, id, "user_rotation_fallback_selected", nil)
	if tracking := providerHealthTracking(ctx); tracking != nil {
		if item, ok := tracking.rotations.Load(id); ok {
			version := item.(ProviderSessionAvoidance)
			tracking.fallbackRotation.Store(&version)
		}
	}
}

func selectedAccountID(a *Account) int64 {
	if a == nil {
		return 0
	}
	return a.ID
}
func selectionAccountID(r *AccountSelectionResult) int64 {
	if r == nil {
		return 0
	}
	return selectedAccountID(r.Account)
}

type providerRequestHealthTracking struct {
	providerFailover atomic.Bool
	firstOutputRetry atomic.Bool
	fallbackRotation atomic.Pointer[ProviderSessionAvoidance] // exact version admitted as last resort
	// Pool-mode retries belong to the current request. An avoidance it writes
	// applies to subsequent requests; this request uses its own failover set.
	poolFailures sync.Map // providerPoolFailure -> attempt start
	rotations    sync.Map // account ID -> persistent rotation snapshot read by this request
	routingKeys  sync.Map // providerRotationRoutingScope -> resolved key for a sessionless request
}

type providerPoolFailure struct {
	accountID int64
	session   string
}

const (
	unmanagedOpenAIPoolGeneration   = "openai-pool-session-v1"
	unmanagedOpenAIPoolAvoidSeconds = 30
)

func WithProviderRequestHealth(ctx context.Context) context.Context {
	if providerHealthTracking(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, providerRequestHealthTrackedKey{}, &providerRequestHealthTracking{})
}

func providerHealthTracking(ctx context.Context) *providerRequestHealthTracking {
	if ctx == nil {
		return nil
	}
	tracking, _ := ctx.Value(providerRequestHealthTrackedKey{}).(*providerRequestHealthTracking)
	return tracking
}
func NewProviderHealthRequestID() string { return uuid.NewString() }

// ProviderRequestHealthCache is deliberately separate from GatewayCache so the
// existing scheduler/cache contract and all third-party implementations survive.
// Atomic implementations must fence stale concurrent completions and deduplicate
// retries of one logical request. Nothing in this port changes billing or output.
type ProviderRequestHealthCache interface {
	ObserveProviderRequestHealth(context.Context, ProviderRequestHealthEvent) error
	ProviderSessionAvoidances(context.Context, string, time.Time) ([]ProviderSessionAvoidance, error)
	ResolveProviderUserRotations(context.Context, string, []ProviderSessionAvoidance) error
	// Account totals count distinct affected users in the rolling window.
	ProviderRecentFailures(context.Context, int64, string, time.Time, int) (int, error)
	ProviderRecentDegradations(context.Context, int64, string, time.Time, int) (int, error)
}

type ProviderRequestHealthEvent struct {
	AccountID, UserID              int64
	Generation, Session, RequestID string
	StartedAt, CompletedAt         time.Time
	Failed                         bool
	AvoidSession                   bool
	TimedOut                       bool // Preserves timeout completion time in account-wide failure windows.
	Degraded                       bool
	// AvoidSeconds is only used by unmanaged, short-lived pool retry avoidance.
	AvoidSeconds int
	Policy       ProviderAccountHealthPolicy
}
type ProviderSessionAvoidance struct {
	AccountID  int64
	Generation string
	ExpiresAt  time.Time `json:"-"`
	Token      string    `json:"-"` // Nonempty for persistent pending rotations; compare before resolving.
}
type providerRuntimePolicy struct {
	Policy         ProviderAccountHealthPolicy
	Generation     string
	Binding        string
	Since          time.Time
	ProbationToken string
}

// Account binding and administrator ownership have independent epochs. Both
// fence runtime evidence, including a detach/rebind back to the same IDs.
const providerHealthGenerationSQL = `h.revision::text || ':' || h.observe_since::text || ':' || COALESCE(a.extra->>'sub2api_admin_account_state_generation','') || ':' || COALESCE(a.extra->>'sub2api_provider_account_binding_generation','') || ':' || COALESCE(a.provider_api_key_id,0)::text || ':' || COALESCE(a.remote_group_id,0)::text`
const providerHealthBindingSQL = `a.provider_id::text || '|' || COALESCE(a.extra->>'sub2api_provider_account_binding_generation','') || '|' || COALESCE(a.provider_api_key_id,0)::text || '|' || COALESCE(a.remote_group_id,0)::text`

// Policy reads are bounded, coalesced, and cached briefly. No database query per
// candidate or token, no unbounded background goroutine, no external model tests.
type ProviderRequestHealthService struct {
	db        *sql.DB
	cache     ProviderRequestHealthCache
	policies  *cache.Cache
	sf        singleflight.Group
	qualityMu sync.Mutex
}

func NewProviderRequestHealthService(db *sql.DB, gatewayCache GatewayCache) *ProviderRequestHealthService {
	c, _ := gatewayCache.(ProviderRequestHealthCache)
	return &ProviderRequestHealthService{db: db, cache: c, policies: cache.New(5*time.Second, time.Minute)}
}

func (s *ProviderRequestHealthService) policy(ctx context.Context, accountID int64) (providerRuntimePolicy, bool) {
	if s == nil || s.db == nil || s.cache == nil || accountID <= 0 {
		return providerRuntimePolicy{}, false
	}
	key := fmt.Sprint(accountID)
	if v, ok := s.policies.Get(key); ok {
		p := v.(providerRuntimePolicy)
		return p, p.Policy.Enabled
	}
	v, err, _ := s.sf.Do(key, func() (any, error) {
		if v, ok := s.policies.Get(key); ok {
			return v, nil
		}
		readCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		defer cancel()
		var p providerRuntimePolicy
		var raw []byte
		err := s.db.QueryRowContext(readCtx, `SELECT
			h.policy,
			`+providerHealthGenerationSQL+`,
			h.observe_since,
			COALESCE(a.extra->'sub2api_health_probation'->>'token',''),
			`+providerHealthBindingSQL+`
			FROM provider_account_hybrid_health h
			JOIN accounts a ON a.id=h.account_id AND a.provider_id=h.provider_id
			WHERE h.account_id=$1 AND a.deleted_at IS NULL`, accountID).Scan(&raw, &p.Generation, &p.Since, &p.ProbationToken, &p.Binding)
		if errors.Is(err, sql.ErrNoRows) {
			s.policies.SetDefault(key, p)
			return p, nil
		}
		if err != nil {
			return nil, err
		}
		p.Policy = DefaultProviderAccountHealthPolicy()
		if err = json.Unmarshal(raw, &p.Policy); err != nil {
			return nil, err
		}
		if err = p.Policy.Validate(); err != nil {
			return nil, err
		}
		s.policies.SetDefault(key, p)
		return p, nil
	})
	if err != nil {
		return providerRuntimePolicy{}, false
	}
	p := v.(providerRuntimePolicy)
	return p, p.Policy.Enabled
}

func providerSessionKey(userID, groupID int64, session string) string {
	// Even clients using the same session string cannot affect other users.
	// Empty client sessions use a per-user scope, never a shared anonymous scope.
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s", userID, groupID, session)))
	return fmt.Sprintf("%d:%s", userID, hex.EncodeToString(hash[:]))
}

func (s *ProviderRequestHealthService) Exclusions(ctx context.Context, groupID int64, session string, existing map[int64]struct{}) map[int64]struct{} {
	all, _, _ := s.selectionExclusions(ctx, groupID, session, existing, false)
	return all
}

// Managed health avoidance follows the user across sessions, keys and groups.
// Keep session-scoped pool retries and cache probation in their own lanes.
func providerUserHealthKey(userID int64) string {
	return fmt.Sprintf("user:%d", userID)
}

// selectionExclusions returns the normal set, exclusions that must not be
// relaxed (caller exclusions, health probation and non-rotation user avoidance),
// and pending user rotations. Pending rotations are preferred exclusions, but
// may be relaxed as a last resort so stale/stacked rotations cannot deadlock a
// user's entire eligible account pool.
func (s *ProviderRequestHealthService) selectionExclusions(ctx context.Context, groupID int64, session string, existing map[int64]struct{}, openAI bool) (all, hard, rotations map[int64]struct{}) {
	for id := range existing {
		RecordOpsSchedulingDecision(ctx, id, "request_excluded", nil)
	}
	userID, _ := ctx.Value(ctxkey.UserID).(int64)
	tracking := providerHealthTracking(ctx)
	if s == nil || s.cache == nil || userID <= 0 {
		return existing, existing, nil
	}
	readCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	hard = s.cacheProbationExclusions(readCtx, userID, groupID, session, existing)
	userItems, err := s.cache.ProviderSessionAvoidances(readCtx, providerUserHealthKey(userID), time.Now())
	if err == nil {
		copied := false
		var stale []ProviderSessionAvoidance
		for _, item := range userItems {
			if p, enabled := s.policy(readCtx, item.AccountID); !enabled || p.Generation != item.Generation {
				// Only discard positively identified stale generations. A policy
				// lookup failure must not consume a pending switch.
				if item.Token != "" && p.Generation != "" {
					stale = append(stale, item)
				}
				continue
			}
			if tracking != nil && item.Token != "" {
				tracking.rotations.Store(item.AccountID, item)
			}
			reason := "user_health_avoidance"
			if item.Token != "" {
				reason = "user_account_rotation_pending"
			}
			RecordOpsSchedulingDecision(ctx, item.AccountID, reason, opsKnownExpiry(item.ExpiresAt))
			if item.Token != "" {
				if rotations == nil {
					rotations = make(map[int64]struct{})
				}
				rotations[item.AccountID] = struct{}{}
			} else {
				if !copied {
					ids := make(map[int64]struct{}, len(hard)+len(userItems))
					maps.Copy(ids, hard)
					hard, copied = ids, true
				}
				hard[item.AccountID] = struct{}{}
			}
		}
		if len(stale) > 0 {
			_ = s.cache.ResolveProviderUserRotations(readCtx, providerUserHealthKey(userID), stale)
		}
	}
	// Non-OpenAI callers may relax rotations only, not session avoidance.
	// Native OpenAI has a separate, pre-existing session fallback pass.
	all = hard
	key := providerSessionKey(userID, groupID, session)
	items, _ := s.cache.ProviderSessionAvoidances(readCtx, key, time.Now())
	for _, item := range items {
		if _, ok := all[item.AccountID]; ok {
			continue
		}
		if item.Generation == unmanagedOpenAIPoolGeneration {
			if tracking == nil || !openAI || session == "" {
				continue
			}
			if _, own := tracking.poolFailures.Load(providerPoolFailure{item.AccountID, key}); own {
				continue
			}
		} else if p, enabled := s.policy(readCtx, item.AccountID); !enabled || p.Generation != item.Generation {
			continue
		}
		if len(all) == len(hard) {
			all = make(map[int64]struct{}, len(hard)+len(items))
			maps.Copy(all, hard)
		}
		RecordOpsSchedulingDecision(ctx, item.AccountID, "session_avoidance", opsKnownExpiry(item.ExpiresAt))
		all[item.AccountID] = struct{}{}
	}
	if !openAI {
		hard = all
	}
	all = unionRotationExclusions(all, rotations)
	return all, hard, rotations
}

func unionRotationExclusions(base, rotations map[int64]struct{}) map[int64]struct{} {
	if len(rotations) == 0 {
		return base
	}
	out := make(map[int64]struct{}, len(base)+len(rotations))
	maps.Copy(out, base)
	maps.Copy(out, rotations)
	return out
}

func providerSelectionSets(rate *RateLimitService, ctx context.Context, groupID *int64, session string, existing map[int64]struct{}) (map[int64]struct{}, map[int64]struct{}) {
	if rate == nil || rate.providerHealth == nil {
		return existing, existing
	}
	all, relaxed, _ := rate.providerHealth.selectionExclusions(ctx, derefGroupID(groupID), session, existing, false)
	return all, relaxed
}

func providerHealthFailure(err error) bool {
	if err == nil {
		return false
	}
	var f *UpstreamFailoverError
	if errors.As(err, &f) {
		return !f.IsCredentialFailure() && !f.RequestScopedTransient && f.Reason != anthropicUpstreamUserAvoidanceReason && f.Scope != GatewayFailureScopeRequest && f.Scope != GatewayFailureScopeProvider && f.Scope != GatewayFailureScopeModel && f.StatusCode >= 500 && providerFailurePayloadIsAccountScoped(f.ResponseBody)
	}
	var committed *openAICommittedStreamError
	if errors.As(err, &committed) {
		return committed.eligible && committed.status >= 500
	}
	var anthropic *anthropicStreamError
	if errors.As(err, &anthropic) {
		return anthropic.isProviderHealthFailure()
	}
	var interrupted *upstreamStreamReadError
	if errors.As(err, &interrupted) {
		return true
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var ne net.Error
	return errors.As(err, &ne) // Only typed upstream failures; never match arbitrary user error text.
}

func providerHealthSessionAvoidance(err error) bool {
	if providerHealthFailure(err) {
		return true
	}
	var failover *UpstreamFailoverError
	if errors.As(err, &failover) && (failover.Reason == anthropicAccountConcurrencyReason || failover.Reason == anthropicUpstreamUserAvoidanceReason) {
		return true
	}
	var anthropic *anthropicStreamError
	if errors.As(err, &anthropic) {
		return anthropic.avoidSession && !anthropic.clientDisconnect && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
	}
	var committed *openAICommittedStreamError
	return errors.As(err, &committed) && committed.avoidSession
}

func (s *ProviderRequestHealthService) Observe(ctx context.Context, c *gin.Context, a *Account, groupID int64, session string, started time.Time, completed bool, stream bool, latency *int, err error) {
	if s == nil || s.cache == nil || c == nil || a == nil || errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	observeCtx := ctx
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		observeCtx = context.WithoutCancel(ctx)
	}
	userID, _ := ctx.Value(ctxkey.UserID).(int64)
	if userID <= 0 {
		return
	}
	if a.ProviderID == nil {
		s.observeUnmanagedOpenAIPoolFailure(ctx, a, userID, groupID, session, started, err)
		return
	}
	p, enabled := s.policy(observeCtx, a.ID)
	if !enabled || started.Before(p.Since) || (p.Binding != "" && p.Binding != providerHealthAccountBinding(a)) {
		return
	}
	failed := providerHealthFailure(err)
	if failed {
		var failover *UpstreamFailoverError
		if errors.As(err, &failover) {
			// Isolation also applies to the current request's next attempt. A
			// same-account retry would bypass the user block and could install an
			// unrelated global cooldown when that retry budget is exhausted.
			failover.RetryableOnSameAccount = false
		}
	}
	avoidSession := providerHealthSessionAvoidance(err)
	timedOut := failed && latency == nil && (errors.Is(err, context.DeadlineExceeded) || isProviderTimeoutError(err))
	if err != nil && !failed && !avoidSession {
		return
	}
	if !failed && !completed && !avoidSession {
		return
	}
	if !failed && !avoidSession && latency == nil && stream {
		return
	} // No TTFT is unknown, never a zero-ms success.
	if err == nil && latency != nil && *latency > p.Policy.TimeoutMS {
		failed = true
		timedOut = true
		avoidSession = true // Preserve this response; move the next request off its sticky account.
	}
	// Sample only attributable failures and completed text streams with known TTFT.
	if stream && ((err == nil && completed && latency != nil && *latency > 0) || (err != nil && failed)) {
		s.recordRetryQuality(a, latency, err != nil)
	}
	degraded := err == nil && !failed && latency != nil && *latency > p.Policy.DegradedLatencyMS
	// The account policy counts the first-response boundary. A completed
	// response with a timely first token is not a failure because generation
	// continued for longer afterward.
	requestID, _ := c.Get("provider_health_request_nonce")
	if requestID == nil {
		requestID = uuid.NewString()
		c.Set("provider_health_request_nonce", requestID)
	}
	writeCtx, cancel := context.WithTimeout(observeCtx, 150*time.Millisecond)
	defer cancel()
	if e := s.cache.ObserveProviderRequestHealth(writeCtx, ProviderRequestHealthEvent{AccountID: a.ID, UserID: userID, Generation: p.Generation, Session: providerUserHealthKey(userID), RequestID: requestID.(string), StartedAt: started, CompletedAt: time.Now(), Failed: failed, AvoidSession: avoidSession, TimedOut: timedOut, Degraded: degraded, Policy: p.Policy}); e != nil {
		logger.LegacyPrintf("service.provider_health", "request health evidence unavailable: account=%d err=%v", a.ID, e)
		return
	}
	if p.ProbationToken != "" && completed && err == nil && !failed && !degraded {
		if e := s.recordProbationSuccess(writeCtx, a.ID, p, requestID.(string)); e != nil {
			logger.LegacyPrintf("service.provider_health", "probation success pending: account=%d err=%v", a.ID, e)
		}
	}
	if failed || degraded {
		readCtx, readCancel := context.WithTimeout(observeCtx, 150*time.Millisecond)
		reason, e := s.accountPauseReason(readCtx, a.ID, p, time.Now())
		readCancel()
		if e != nil {
			logger.LegacyPrintf("service.provider_health", "recent account health evidence unavailable: account=%d err=%v", a.ID, e)
			return
		}
		if reason != "" {
			quarantineCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			if e := s.quarantineAccount(quarantineCtx, a, p, reason); e != nil {
				logger.LegacyPrintf("service.provider_health", "account quarantine failed: account=%d err=%v", a.ID, e)
			}
		}
	}
}

func providerHealthAccountBinding(a *Account) string {
	if a == nil || a.ProviderID == nil {
		return ""
	}
	keyID, groupID := int64(0), int64(0)
	if a.ProviderAPIKeyID != nil {
		keyID = *a.ProviderAPIKeyID
	}
	if a.RemoteGroupID != nil {
		groupID = *a.RemoteGroupID
	}
	return fmt.Sprintf("%d|%s|%d|%d", *a.ProviderID, sub2APIProviderAccountBindingGeneration(a), keyID, groupID)
}

func (s *ProviderRequestHealthService) observeUnmanagedOpenAIPoolFailure(ctx context.Context, a *Account, userID, groupID int64, session string, started time.Time, err error) {
	tracking := providerHealthTracking(ctx)
	if tracking == nil || ctx.Err() != nil || session == "" || !isOpenAIAPIKeyHealthBreakerAccount(a) || !providerHealthSessionAvoidance(err) {
		return
	}
	key := providerSessionKey(userID, groupID, session)
	failure := providerPoolFailure{a.ID, key}
	if previous, loaded := tracking.poolFailures.Swap(failure, started); loaded && previous == started {
		return // A later attempt can renew the session avoidance.
	}
	writeCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	if err := s.cache.ObserveProviderRequestHealth(writeCtx, ProviderRequestHealthEvent{
		AccountID: a.ID, UserID: userID, Generation: unmanagedOpenAIPoolGeneration, Session: key,
		StartedAt: started, CompletedAt: time.Now(), AvoidSession: true,
		AvoidSeconds: unmanagedOpenAIPoolAvoidSeconds,
	}); err != nil {
		tracking.poolFailures.CompareAndDelete(failure, started)
		logger.LegacyPrintf("service.provider_health", "pool session avoidance unavailable: account=%d err=%v", a.ID, err)
	}
}

func isProviderTimeoutError(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err, &timeout) && timeout.Timeout()
}

func providerDegradedPauseReason(count int, p ProviderAccountHealthPolicy) string {
	return fmt.Sprintf("%d distinct users with degraded requests (first response > %d ms) within %d seconds", count, p.DegradedLatencyMS, p.WindowSeconds)
}

func (s *ProviderRequestHealthService) accountPauseReason(ctx context.Context, accountID int64, p providerRuntimePolicy, now time.Time) (string, error) {
	failures, err := s.cache.ProviderRecentFailures(ctx, accountID, p.Generation, now, p.Policy.WindowSeconds)
	if err != nil {
		return "", err
	}
	if failures >= p.Policy.AccountFailureThreshold || (p.ProbationToken != "" && failures > 0) {
		return fmt.Sprintf("%d distinct users with failed or timed-out requests within %d seconds", failures, p.Policy.WindowSeconds), nil
	}
	if p.Policy.AccountDegradedThreshold > 0 {
		degraded, err := s.cache.ProviderRecentDegradations(ctx, accountID, p.Generation, now, p.Policy.WindowSeconds)
		if err != nil {
			return "", err
		}
		if degraded >= p.Policy.AccountDegradedThreshold || (p.ProbationToken != "" && degraded > 0) {
			return providerDegradedPauseReason(degraded, p.Policy), nil
		}
	}
	return "", nil
}

func (s *ProviderRequestHealthService) quarantineAccount(ctx context.Context, a *Account, p providerRuntimePolicy, reason string) error {
	if a.ProviderID == nil {
		return nil
	}
	h, err := scanHybridState(s.db.QueryRowContext(ctx, `SELECT `+hybridStateColumns+` FROM provider_account_hybrid_health WHERE account_id=$1`, a.ID))
	if err != nil {
		return err
	}
	return (&Sub2APIProviderProbeService{db: s.db, rateLimitService: &RateLimitService{providerHealth: s}}).enterHybridRecoveryWithProviderFence(ctx, h, p.Generation, p.Binding, reason, time.Now().UTC())
}

func (s *RateLimitService) providerHealthManaged(ctx context.Context, a *Account) bool {
	if s == nil || s.providerHealth == nil || a == nil || a.ProviderID == nil {
		return false
	}
	_, enabled := s.providerHealth.policy(ctx, a.ID)
	return enabled
}

func (s *RateLimitService) usesProviderUserHealth(ctx context.Context, a *Account, status int) bool {
	return status >= 500 && status <= 599 && s.providerHealthManaged(ctx, a)
}

type openAIResponsesRetryObservationKey struct{}

type openAIResponsesRetryObservation struct {
	record   func(*OpenAIForwardResult, error)
	started  time.Time
	recorded bool
}

// ForwardResponsesWithProviderHealth publishes routing evidence before the client
// receives a terminal result and can send its next request. Managed stream
// deadlines may reselect before output; observed work is never replayed.
func (s *OpenAIGatewayService) ForwardResponsesWithProviderHealth(ctx context.Context, c *gin.Context, a *Account, body []byte, groupID *int64, session string, started time.Time) (*OpenAIForwardResult, error) {
	record := func(result *OpenAIForwardResult, err error) {
		s.ObserveProviderRequestHealth(ctx, c, a, groupID, session, started, result, err)
	}
	observation := &openAIResponsesRetryObservation{record: record, started: started}
	if a.Platform == PlatformOpenAI && s.rateLimitService != nil && s.rateLimitService.providerHealth != nil {
		ctx = context.WithValue(ctx, openAIResponsesRetryObservationKey{}, observation)
		// Aggregated SSE-to-JSON responses use the HTTP request context.
		if c.Request != nil {
			request := c.Request
			c.Request = request.WithContext(ctx)
			defer func() { c.Request = request }()
		}
	}
	result, err := s.Forward(ctx, c, a, body)
	if !observation.recorded {
		record(result, err)
	}
	return result, err
}

func recordOpenAIResponsesSuccessBeforeFlush(ctx context.Context, stream bool, firstTokenMs *int) {
	observation, _ := ctx.Value(openAIResponsesRetryObservationKey{}).(*openAIResponsesRetryObservation)
	if observation == nil || observation.recorded {
		return
	}
	observation.recorded = true
	observation.record(&OpenAIForwardResult{
		Stream: stream, FirstTokenMs: firstTokenMs, Duration: time.Since(observation.started),
		UpstreamTerminalEvent: "response.completed",
	}, nil)
}

func recordOpenAIResponsesRetryBeforeFlush(ctx context.Context, firstTokenMs *int, err error) {
	observation, _ := ctx.Value(openAIResponsesRetryObservationKey{}).(*openAIResponsesRetryObservation)
	if observation == nil || observation.recorded || !providerHealthSessionAvoidance(err) {
		return
	}
	observation.recorded = true
	observation.record(&OpenAIForwardResult{Stream: true, FirstTokenMs: firstTokenMs}, err)
}

func recordOpenAIResponsesFailureBeforeFlush(ctx context.Context, firstTokenMs *int, payload []byte, message string) {
	if ctx.Value(openAIResponsesRetryObservationKey{}) != nil {
		recordOpenAIResponsesRetryBeforeFlush(ctx, firstTokenMs, newOpenAICommittedStreamFailure(payload, message))
	}
}

// Adapter hooks keep the shared protocol implementations and billing untouched.
func (s *OpenAIGatewayService) ObserveProviderRequestHealth(ctx context.Context, c *gin.Context, a *Account, groupID *int64, session string, started time.Time, r *OpenAIForwardResult, err error) {
	UsesProviderAccountFailover(ctx, a)
	if s == nil || s.rateLimitService == nil || (r != nil && r.ClientDisconnect) {
		return
	}
	session = s.providerUserRoutingSession(ctx, groupID, session)
	h := s.rateLimitService.providerHealth
	if err == nil && r != nil && (r.UpstreamTerminalEvent == "response.failed" || r.UpstreamTerminalEvent == "error") {
		err = newOpenAICommittedStreamFailure(r.UpstreamFailurePayload, extractOpenAISSEErrorMessage(r.UpstreamFailurePayload))
	}
	var latency *int
	stream := true
	if r != nil {
		stream = r.Stream
		latency = r.FirstTokenMs
		if !stream {
			n := int(r.Duration.Milliseconds())
			latency = &n
		}
	}
	completed := r != nil && !r.ClientDisconnect && (r.UpstreamTerminalEvent == "" || r.UpstreamTerminalEvent == "response.completed")
	h.Observe(ctx, c, a, derefGroupID(groupID), session, started, completed, stream, latency, err)
	if completed && err == nil && a != nil {
		h.completeUserRotation(ctx, session, a.ID, func(writeCtx context.Context, ids []int64) (bool, error) {
			return s.bindProviderUserRotation(writeCtx, groupID, session, a.ID, ids)
		})
	}
}
func (s *GatewayService) ObserveProviderRequestHealth(ctx context.Context, c *gin.Context, a *Account, groupID *int64, session string, started time.Time, r *ForwardResult, err error) {
	UsesProviderAccountFailover(ctx, a)
	if s == nil || s.rateLimitService == nil {
		return
	}
	session = s.providerUserRoutingSession(ctx, groupID, session)
	h := s.rateLimitService.providerHealth
	var latency *int
	stream := true
	if r != nil {
		stream = r.Stream
		latency = r.FirstTokenMs
		if !stream {
			n := int(r.Duration.Milliseconds())
			latency = &n
		}
	}
	h.Observe(ctx, c, a, derefGroupID(groupID), session, started, r != nil && !r.ClientDisconnect, stream, latency, err)
	if r != nil && !r.ClientDisconnect && err == nil && a != nil {
		h.completeUserRotation(ctx, session, a.ID, func(writeCtx context.Context, ids []int64) (bool, error) {
			return bindProviderRotationSticky(writeCtx, s.cache, derefGroupID(groupID), session, a.ID, ids, stickySessionTTL)
		})
	}
}

// The native timeout handler remains authoritative for unmonitored accounts.
func (s *RateLimitService) HandleFirstOutputTimeout(ctx context.Context, a *Account, model string) bool {
	if s.providerHealthManaged(ctx, a) {
		return false
	}
	return s.HandleStreamTimeout(ctx, a, model)
}
