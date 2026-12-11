package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const opsSchedulingCandidateLimit = 128

type OpsSchedulingCandidate struct {
	AccountID             int64      `json:"account_id"`
	Reason                string     `json:"reason"`
	ExpiresAt             *time.Time `json:"expires_at,omitempty"`
	RemainingTTLSeconds   *int64     `json:"remaining_ttl_seconds,omitempty"`
	FailedAttemptRecorded bool       `json:"failed_attempt_recorded"`
}

// CandidatePoolSize is the largest schedulable pool returned by the scheduler
// during this request, not the number of all accounts bound to a group. Failed
// upstream events are not a count of every attempt, including successful ones.
type OpsSchedulingSnapshot struct {
	GatewayFirstOutputMs   *int64                   `json:"gateway_first_output_ms,omitempty"`
	DownstreamWriteFailure string                   `json:"downstream_write_failure,omitempty"`
	ApplicationHTTPStatus  int                      `json:"application_http_status,omitempty"`
	DownstreamBytesWritten *int64                   `json:"downstream_bytes_written,omitempty"`
	CandidatePoolSize      int                      `json:"candidate_pool_size"`
	Candidates             []OpsSchedulingCandidate `json:"candidates"`
	Truncated              bool                     `json:"truncated,omitempty"`
	FailedUpstreamAttempts int                      `json:"failed_upstream_attempts"`
	LastAccountID          int64                    `json:"last_account_id,omitempty"`
	FinalAccountID         int64                    `json:"final_account_id,omitempty"`
	Outcome                OpsForwardOutcome        `json:"outcome"`
}

type opsSchedulingContextKey struct{}
type opsSchedulingTrace struct {
	mu          sync.Mutex
	started     time.Time
	pool        int
	items       []OpsSchedulingCandidate
	indices     map[string]int
	cut         bool
	firstOutput *int64
}

func BeginOpsRequestDiagnostics(c *gin.Context) {
	if c != nil && c.Request != nil {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), opsSchedulingContextKey{}, &opsSchedulingTrace{started: time.Now()}))
	}
}

func beginOpsTurnDiagnostics(c *gin.Context) {
	if c == nil || c.Request == nil {
		return
	}
	trace, _ := c.Request.Context().Value(opsSchedulingContextKey{}).(*opsSchedulingTrace)
	if trace == nil {
		BeginOpsRequestDiagnostics(c)
		return
	}
	// Retain the object already shared by the ingress forwarding context.
	// Snapshots own copied slices, so resetting a later turn cannot alter an
	// earlier error that is waiting to be persisted.
	trace.mu.Lock()
	trace.firstOutput = nil
	trace.started, trace.pool, trace.items, trace.indices, trace.cut = time.Now(), 0, nil, nil, false
	trace.mu.Unlock()
}

func opsAccountDecisionExpiry(ctx context.Context, account *Account, model, reason string) *time.Time {
	if account == nil {
		return nil
	}
	switch reason {
	case "model_rate_limited":
		if remaining := account.GetModelRateLimitRemainingTimeWithContext(ctx, model); remaining > 0 {
			expires := time.Now().Add(remaining)
			return &expires
		}
	case "not_schedulable":
		for _, deadline := range []*time.Time{account.TempUnschedulableUntil, account.RateLimitResetAt, account.OverloadUntil} {
			if deadline != nil && deadline.After(time.Now()) {
				return deadline
			}
		}
	}
	return nil
}

func RecordOpsSchedulingPool(ctx context.Context, count int) {
	if trace, _ := ctx.Value(opsSchedulingContextKey{}).(*opsSchedulingTrace); trace != nil {
		trace.mu.Lock()
		if count > trace.pool {
			trace.pool = count
		}
		trace.mu.Unlock()
	}
}

// Record only decisions the scheduler already made. No extra DB/Redis reads,
// account names, provider messages, session identifiers or request content.
func RecordOpsSchedulingDecision(ctx context.Context, accountID int64, reason string, expiresAt *time.Time) {
	trace, _ := ctx.Value(opsSchedulingContextKey{}).(*opsSchedulingTrace)
	if trace == nil || accountID <= 0 || safeOpsErrorIdentifier(reason) == "" {
		return
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	key := strconv.FormatInt(accountID, 10) + ":" + reason
	if i, ok := trace.indices[key]; ok {
		trace.items[i].ExpiresAt = expiresAt
		return
	}
	if len(trace.items) >= opsSchedulingCandidateLimit {
		trace.cut = true
		return
	}
	if trace.indices == nil {
		trace.indices = make(map[string]int)
	}
	trace.indices[key] = len(trace.items)
	trace.items = append(trace.items, OpsSchedulingCandidate{AccountID: accountID, Reason: reason, ExpiresAt: expiresAt})
}

// Measure from gateway ingress rather than from the successful alternate's start.
// This observes upstream output, not when the user's device displayed it.
func RecordOpsFirstOutput(ctx context.Context, attemptStart time.Time, ttft *int) {
	if ttft == nil || *ttft < 0 {
		return
	}
	trace, _ := ctx.Value(opsSchedulingContextKey{}).(*opsSchedulingTrace)
	if trace == nil {
		return
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	if trace.firstOutput != nil || attemptStart.Before(trace.started) {
		return
	}
	ms := attemptStart.Sub(trace.started).Milliseconds() + int64(*ttft)
	trace.firstOutput = &ms
}

func CaptureOpsRequestDiagnostics(c *gin.Context, entry *OpsInsertErrorLogInput) {
	if c == nil || c.Request == nil || entry == nil {
		return
	}
	trace, _ := c.Request.Context().Value(opsSchedulingContextKey{}).(*opsSchedulingTrace)
	if trace == nil {
		return
	}
	trace.mu.Lock()
	elapsed := min(time.Since(trace.started).Milliseconds(), int64(2147483647))
	entry.DurationMs = &elapsed
	snapshot := &OpsSchedulingSnapshot{GatewayFirstOutputMs: trace.firstOutput, CandidatePoolSize: trace.pool, Candidates: append([]OpsSchedulingCandidate{}, trace.items...), Truncated: trace.cut, Outcome: OpsForwardUnknown}
	trace.mu.Unlock()
	if outcome, ok := GetOpsForwardOutcome(c); ok {
		snapshot.Outcome = outcome
	} else if entry.StatusCode >= 400 {
		snapshot.Outcome = OpsForwardFailed
	}
	if id, ok := c.Get("ops_account_id"); ok {
		snapshot.LastAccountID, _ = id.(int64)
	}
	if snapshot.LastAccountID == 0 {
		snapshot.LastAccountID, _ = c.Request.Context().Value(ctxkey.AccountID).(int64)
	}
	if snapshot.Outcome == OpsForwardCompleted {
		snapshot.FinalAccountID = snapshot.LastAccountID
	}
	for _, event := range entry.UpstreamErrors {
		if event != nil && event.Stage != string(GatewayFailureStageAccountAuth) {
			snapshot.FailedUpstreamAttempts++
		}
	}
	stampOpsSchedulingAttemptEvidence(snapshot, entry.UpstreamErrors)
	entry.SchedulingDiagnostics = snapshot
}

func stampOpsSchedulingAttemptEvidence(snapshot *OpsSchedulingSnapshot, events []*OpsUpstreamErrorEvent) {
	if snapshot == nil {
		return
	}
	failed := make(map[int64]bool, len(events))
	for _, event := range events {
		if event != nil && event.AccountID > 0 {
			failed[event.AccountID] = true
		}
	}
	for i := range snapshot.Candidates {
		candidate := &snapshot.Candidates[i]
		candidate.FailedAttemptRecorded = failed[candidate.AccountID]
		if candidate.ExpiresAt != nil {
			seconds := int64(candidate.ExpiresAt.Sub(time.Now()).Seconds())
			if seconds < 0 {
				seconds = 0
			}
			candidate.RemainingTTLSeconds = &seconds
		}
	}
}

func MarshalOpsSchedulingSnapshot(snapshot *OpsSchedulingSnapshot) *string {
	if snapshot == nil {
		return nil
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return nil
	}
	s := string(data)
	return &s
}

// Read only a structured error envelope. Never mine quoted messages, request
// echoes or free text for something that looks like an upstream error code.
func opsProviderErrorIdentifiers(raw string) (string, string) {
	if len(raw) > opsMaxStoredErrorBodyBytes {
		raw = raw[:opsMaxStoredErrorBodyBytes]
	}
	parse := func(raw string) (string, string) {
		if !gjson.Valid(raw) {
			return "", ""
		}
		root := gjson.Parse(raw)
		err := root.Get("response.error")
		if !err.IsObject() {
			err = root.Get("error")
		}
		if !err.IsObject() {
			if root.Get("type").String() != "error" {
				return "", ""
			}
			err = root
		}
		code, kind := safeOpsErrorIdentifier(err.Get("code").String()), safeOpsErrorIdentifier(err.Get("type").String())
		if kind == "error" {
			kind = ""
		}
		return code, kind
	}
	if code, kind := parse(raw); code != "" || kind != "" {
		return code, kind
	}
	var code, kind string
	for _, line := range strings.Split(raw, "\n") {
		if data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:"); ok {
			if c, k := parse(strings.TrimSpace(data)); c != "" || k != "" {
				code, kind = c, k
			}
		}
	}
	return code, kind
}

func safeOpsErrorIdentifier(value string) string {
	if len(value) == 0 || len(value) > 64 {
		return ""
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "sk-") || strings.HasPrefix(lower, "eyj") || strings.Contains(lower, "bearer") {
		return ""
	}
	for _, ch := range value {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_' || ch == '-' || ch == '.') {
			return ""
		}
	}
	return value
}

func captureOpsProviderErrorIdentifiers(entry *OpsInsertErrorLogInput) {
	entry.ProviderErrorCode, entry.ProviderErrorType = "", ""
	events := entry.UpstreamErrors
	if len(events) == 0 && entry.UpstreamErrorsJSON != nil && len(*entry.UpstreamErrorsJSON) <= opsUpstreamErrorsQueueMaxBytes {
		// Queue sanitization deliberately releases raw events. Read only the
		// last sanitized event instead of losing its code on the worker's
		// second validation pass or trusting a caller-supplied scalar code.
		if root := gjson.Parse(*entry.UpstreamErrorsJSON); root.IsArray() {
			items := root.Array()
			for i := len(items) - 1; i >= 0; i-- {
				if items[i].IsObject() {
					var event OpsUpstreamErrorEvent
					if json.Unmarshal([]byte(items[i].Raw), &event) == nil {
						events = []*OpsUpstreamErrorEvent{&event}
					}
					break
				}
			}
		}
	}
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if event == nil {
			continue
		}
		if event.Stage == string(GatewayFailureStageAccountAuth) {
			return
		}
		for _, raw := range []string{event.UpstreamResponseBody, event.Detail} {
			if code, kind := opsProviderErrorIdentifiers(raw); code != "" || kind != "" {
				entry.ProviderErrorCode, entry.ProviderErrorType = code, kind
				return
			}
		}
		return // Earlier account failures cannot supply the final failure's code.
	}
	if entry.ErrorOwner != "provider" || entry.UpstreamStatusCode == nil || *entry.UpstreamStatusCode <= 0 {
		return
	}
	if entry.UpstreamErrorDetail != nil {
		entry.ProviderErrorCode, entry.ProviderErrorType = opsProviderErrorIdentifiers(*entry.UpstreamErrorDetail)
	}
	if entry.ProviderErrorCode == "" && entry.ProviderErrorType == "" {
		entry.ProviderErrorCode, entry.ProviderErrorType = opsProviderErrorIdentifiers(entry.ErrorBody)
	}
}

func opsKnownExpiry(expires time.Time) *time.Time {
	if expires.IsZero() {
		return nil
	}
	return &expires
}
