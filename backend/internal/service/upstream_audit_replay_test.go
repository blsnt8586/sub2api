//go:build unit

package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type upstreamAuditReplay struct {
	Policy ProviderAccountHealthPolicy `json:"policy"`
	Errors []struct {
		Name          string
		Status        int
		Message       string
		Body          json.RawMessage
		BodyAvailable bool `json:"body_available"`
	} `json:"errors"`
	Timings []struct {
		TTFT     int `json:"ttft_ms"`
		Duration int `json:"duration_ms"`
	} `json:"timings"`
}

func loadUpstreamAuditReplay(t *testing.T) upstreamAuditReplay {
	t.Helper()
	raw, err := os.ReadFile("testdata/upstream_audit_20261125.json")
	require.NoError(t, err)
	var replay upstreamAuditReplay
	replay.Policy = DefaultProviderAccountHealthPolicy()
	require.NoError(t, json.Unmarshal(raw, &replay))
	return replay
}

func TestUpstreamAuditReplayModelAndRouteScope(t *testing.T) {
	r := loadUpstreamAuditReplay(t)
	for _, index := range []int{0, 1, 4} {
		sample := r.Errors[index]
		t.Run(sample.Name, func(t *testing.T) {
			repo := &modelNotFoundAccountRepoStub{}
			svc := &OpenAIGatewayService{accountRepo: repo, rateLimitService: &RateLimitService{accountRepo: repo}}
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}
			require.True(t, svc.shouldFailoverOpenAIUpstreamResponse(account, sample.Status, sample.Message, sample.Body))
			require.True(t, shouldFailoverOpenAIPassthroughResponse(account, sample.Status, sample.Body))
			svc.handleOpenAIAccountUpstreamError(context.Background(), account, sample.Status, nil, sample.Body, "requested-model")
			failover := newOpenAIUpstreamFailoverError(sample.Status, nil, sample.Body, sample.Message, true)
			require.False(t, failover.RetryableOnSameAccount)
			require.False(t, providerHealthFailure(failover), "model/route errors must not stop every model on the account")
			require.Zero(t, repo.tempCalls)
			if sample.Status == 404 {
				require.Empty(t, repo.modelRateLimitCalls)
				require.Equal(t, OpenAIUpstreamRouteNotFoundReason, failover.Reason)
				require.Equal(t, 1, failover.MaxAccountSwitches)
				require.Equal(t, http.StatusBadGateway, failover.ClientStatusCode)
			} else {
				require.Len(t, repo.modelRateLimitCalls, 1)
				require.Equal(t, "requested-model", repo.modelRateLimitCalls[0].scope)
				require.Equal(t, GatewayFailureScopeModel, failover.Scope)
			}
		})
	}
}

func TestUpstreamAuditReplayTransientCustomPolicy(t *testing.T) {
	replay := loadUpstreamAuditReplay(t)
	for _, mode := range []string{"", "hard_stop", "health_threshold"} {
		t.Run(mode, func(t *testing.T) {
			repo := &errorPolicyRepoStub{}
			healthCache := &providerHealthCacheSimulation{}
			health := &ProviderRequestHealthService{db: &sql.DB{}, cache: healthCache, policies: cache.New(time.Minute, time.Minute)}
			health.policies.SetDefault("1", providerRuntimePolicy{Policy: replay.Policy, Generation: "g1", Since: time.Now().Add(-time.Hour)})
			providerID := int64(1)
			account := &Account{ID: 1, ProviderID: &providerID, Platform: PlatformGrok, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []int{502, 503}, "custom_error_policy": mode}}
			rate := &RateLimitService{accountRepo: repo, providerHealth: health}
			svc := &OpenAIGatewayService{rateLimitService: rate}
			for _, index := range []int{2, 3} {
				sample := replay.Errors[index]
				ctx := WithOpsCustomAccountErrorTracking(WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(1))))
				// This production record retained a message but no raw body.
				// Construct only a minimal envelope and keep that distinction explicit.
				body, _ := json.Marshal(map[string]any{"error": map[string]string{"message": sample.Message}})
				require.Equal(t, ErrorPolicyNone, rate.CheckErrorPolicy(ctx, account, sample.Status, body))
				svc.handleGrokAccountUpstreamError(ctx, account, sample.Status, nil, body)
				_, _, marked := GetOpsCustomAccountError(ctx)
				require.False(t, marked, "stale policy values must not restore first-error global shutdown")
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				health.Observe(ctx, c, account, 1, "test-session", time.Now(), false, true, nil, &UpstreamFailoverError{StatusCode: sample.Status})
			}
			require.Zero(t, repo.setErrCalls)
			require.Equal(t, 1, healthCache.failures, "two failures from one caller count as one affected user")
		})
	}
}

func TestUpstreamAuditReplayCompletedLatencyOnlyAffectsLaterSelection(t *testing.T) {
	replay := loadUpstreamAuditReplay(t)
	for _, sample := range replay.Timings {
		recorder := &providerHealthRecordingCache{}
		health := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
		policy := replay.Policy
		policy.AccountFailureThreshold = 100 // Inspect evidence without entering SQL quarantine.
		health.policies.SetDefault("1", providerRuntimePolicy{Policy: policy, Generation: "g1", Since: time.Now().Add(-time.Hour)})
		ctx, cancel := context.WithCancel(context.WithValue(context.Background(), ctxkey.UserID, int64(1)))
		defer cancel()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		providerID := int64(1)
		health.Observe(ctx, c, &Account{ID: 1, ProviderID: &providerID}, 1, "replay", time.Now().Add(-time.Duration(sample.Duration)*time.Millisecond), true, true, &sample.TTFT, nil)
		require.NoError(t, ctx.Err(), "health observation cannot cancel a completed paid call")
		require.Len(t, recorder.events, 1)
		require.Equal(t, sample.TTFT > policy.TimeoutMS, recorder.events[0].TimedOut)
		if sample.TTFT > policy.TimeoutMS {
			require.True(t, recorder.events[0].AvoidSession)
		}
	}
}

func TestUpstreamAuditReplayGeminiAndAntigravityRespectUserIsolation(t *testing.T) {
	for _, platform := range []string{PlatformGemini, PlatformAntigravity} {
		t.Run(platform, func(t *testing.T) {
			replay := loadUpstreamAuditReplay(t)
			repo := &errorPolicyRepoStub{}
			healthCache := &providerHealthCacheSimulation{}
			health := &ProviderRequestHealthService{db: &sql.DB{}, cache: healthCache, policies: cache.New(time.Minute, time.Minute)}
			health.policies.SetDefault("1", providerRuntimePolicy{Policy: replay.Policy, Generation: "g1", Since: time.Now().Add(-time.Hour)})
			providerID := int64(18)
			account := &Account{ID: 1, ProviderID: &providerID, Platform: platform, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []int{502, 503}}}
			rate := &RateLimitService{accountRepo: repo, providerHealth: health}
			for _, status := range []int{502, 503} {
				ctx := WithOpsCustomAccountErrorTracking(WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(1))))
				if platform == PlatformGemini {
					(&GeminiMessagesCompatService{rateLimitService: rate}).handleGeminiUpstreamError(ctx, account, status, nil, nil)
				} else {
					(&AntigravityGatewayService{rateLimitService: rate}).handleUpstreamError(ctx, "test", account, status, nil, nil, "model", 27, "session", true)
				}
				_, _, marked := GetOpsCustomAccountError(ctx)
				require.False(t, marked, "a monitored 5xx must not publish a global hard-stop marker")
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				health.Observe(ctx, c, account, 27, "session", time.Now(), false, true, nil, &UpstreamFailoverError{StatusCode: status})
			}
			require.Zero(t, repo.setErrCalls)
			require.Equal(t, 1, healthCache.failures)
		})
	}
}

func TestUpstreamAuditReplayFailedStreamRemainsFailedAfterDisconnect(t *testing.T) {
	sample := loadUpstreamAuditReplay(t).Errors[5]
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	err := newOpenAICommittedStreamFailure(sample.Body, sample.Message)
	require.True(t, providerHealthSessionAvoidance(err), "the next request must avoid the overloaded route")
	require.False(t, providerHealthFailure(err), "a request-scoped overload is not whole-account failure evidence")
	recordOpsOpenAIForwardOutcome(c, &OpenAIForwardResult{
		UpstreamTerminalEvent: gjson.GetBytes(sample.Body, "type").String(), ClientDisconnect: true,
	}, err)
	outcome, tracked := GetOpsForwardOutcome(c)
	require.True(t, tracked)
	require.Equal(t, OpsForwardFailed, outcome, "an HTTP-200 stream with this terminal event cannot be logged as recovered")
	var replay *UpstreamFailoverError
	require.NotErrorAs(t, err, &replay, "committed output cannot enter current-request replay")
}
