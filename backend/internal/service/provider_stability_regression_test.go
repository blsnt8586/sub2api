//go:build unit

package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

func TestAuditAnthropicSSEErrorRetainsUsageAndHealth(t *testing.T) {
	const partial = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_audit\",\"role\":\"assistant\",\"model\":\"claude-sonnet-4-5\",\"usage\":{\"input_tokens\":12}}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"partial\"}}\n\n" +
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":3}}\n\n"
	const failure = "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n"
	for _, path := range []string{"native", "chat/completions", "responses"} {
		t.Run(path, func(t *testing.T) {
			svc, state, a := newAnthropicFailureHealthTestService(t)
			a.Extra["anthropic_passthrough"] = false
			svc.httpUpstream = &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(partial + failure))}}}
			ctx := anthropicHealthTestContext(1)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+path, nil).WithContext(ctx)
			started := time.Now()
			var result *ForwardResult
			var err error
			switch path {
			case "chat/completions":
				result, err = svc.ForwardAsChatCompletions(ctx, c, a, []byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`), nil)
			case "responses":
				result, err = svc.ForwardAsResponses(ctx, c, a, []byte(`{"model":"claude-sonnet-4-5","stream":true,"input":"hi"}`), nil)
			default:
				parsed, parseErr := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`)), PlatformAnthropic)
				require.NoError(t, parseErr)
				result, err = svc.Forward(ctx, c, a, parsed)
			}
			svc.ObserveProviderRequestHealth(ctx, c, a, nil, "sticky", started, result, err)
			t.Logf("output_committed=%v partial_result=%v error=%v health_events=%d", c.Writer.Written(), result != nil, err, len(state.events))
			assert := require.New(t)
			assert.Error(err)
			assert.True(c.Writer.Written())
			assert.NotNil(result, "observed input=12/output=3 must remain available for one settlement")
			assert.Len(state.events, 1, "an upstream overload after output must release this user for the next request")
		})
	}
}

func TestAuditAnthropicTypedCancellationDoesNotReplay(t *testing.T) {
	svc, state, a := newAnthropicFailureHealthTestService(t)
	a.Extra["anthropic_passthrough"] = false
	svc.httpUpstream = &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: &streamReadCloser{err: context.DeadlineExceeded}}}}
	ctx := anthropicHealthTestContext(1)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
	parsed, err := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`)), PlatformAnthropic)
	require.NoError(t, err)
	result, err := svc.Forward(ctx, c, a, parsed)
	svc.ObserveProviderRequestHealth(ctx, c, a, nil, "sticky", time.Now(), result, err)
	var failover *UpstreamFailoverError
	t.Logf("request_context=%v error=%v replayable=%v health_events=%d", ctx.Err(), err, errors.As(err, &failover), len(state.events))
	require.NoError(t, ctx.Err())
	require.False(t, errors.As(err, &failover), "typed cancellation must not replay a potentially cancelled request")
	require.Empty(t, state.events, "client cancellation must not count as account failure")
}

func TestAuditSelectionWithoutTrackingStillHonorsUserAvoidance(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	groupID, providerID := int64(38110), int64(18)
	accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
	primary := &accounts[0]
	primary.ProviderID = &providerID
	svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
	state := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Minute, time.Minute)}
	health.policies.SetDefault(strconv.FormatInt(primary.ID, 10), providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
	svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
	svc.rateLimitService.providerHealth = health
	plain := context.WithValue(context.Background(), ctxkey.UserID, int64(6))
	tracked := WithProviderRequestHealth(plain)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	health.Observe(tracked, c, primary, groupID, "session", time.Now(), false, true, nil, &UpstreamFailoverError{StatusCode: 502})
	require.Contains(t, health.Exclusions(tracked, groupID, "session", nil), primary.ID)
	require.NoError(t, svc.setStickySessionAccountID(plain, &groupID, "session", primary.ID, time.Hour))
	selected, _, err := svc.SelectAccountWithScheduler(plain, &groupID, "", "session", "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
	require.NoError(t, err)
	defer releaseLegacySchedulerDecisionSelection(selected)
	t.Logf("blocked_account=%d actual_selected=%d", primary.ID, selected.Account.ID)
	require.NotEqual(t, primary.ID, selected.Account.ID, "an authenticated endpoint without tracking must not bypass user avoidance")
}

func TestAuditWSFailedTerminalRecordsUserHealth(t *testing.T) {
	svc, state, a := newAnthropicFailureHealthTestService(t)
	a.Platform = PlatformOpenAI
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	latency := 100
	gateway := &OpenAIGatewayService{rateLimitService: svc.rateLimitService}
	gateway.ObserveProviderRequestHealth(anthropicHealthTestContext(1), c, a, nil, "ws-session", time.Now(), &OpenAIForwardResult{Stream: true, FirstTokenMs: &latency, UpstreamTerminalEvent: "response.failed"}, nil)
	t.Logf("response.failed with nil callback error: recorded_events=%d", len(state.events))
	require.Len(t, state.events, 1, "WS OnTurnComplete calls AfterTurn(result,nil) for failed terminal events; they must not vanish")
}

func TestAuditOldBindingCompletionMustNotUseNewGeneration(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	policy, _ := json.Marshal(DefaultProviderAccountHealthPolicy())
	started := time.Now().Add(-time.Second)
	mock.ExpectQuery("SELECT h.policy").WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"policy", "generation", "since", "probation", "binding"}).AddRow(policy, "1:old-observe:admin-new:binding-new:43:8", started.Add(-time.Hour), "", "18|binding-new|43|8"))
	state := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: db, cache: state, policies: cache.New(time.Minute, time.Minute)}
	provider, key, group := int64(18), int64(42), int64(7)
	account := &Account{ID: 9, ProviderID: &provider, ProviderAPIKeyID: &key, RemoteGroupID: &group, Extra: map[string]any{Sub2APIAdminAccountStateGenerationExtraKey: "admin-old", Sub2APIProviderAccountBindingGenerationExtraKey: "binding-old"}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	health.Observe(anthropicHealthTestContext(1), c, account, 27, "old-request", started, false, true, nil, &UpstreamFailoverError{StatusCode: 502})
	require.NoError(t, mock.ExpectationsWereMet())
	t.Logf("attempt_binding=admin-old/42/7 recorded_events=%+v", state.events)
	require.Empty(t, state.events, "old credential/group completion must not be stamped with the new binding generation")
}

func TestAuditManaged503MustSkipServiceSameAccountRetries(t *testing.T) {
	svc, _, a := newAnthropicFailureHealthTestService(t)
	a.Extra["anthropic_passthrough"] = false
	a.Credentials["custom_error_codes_enabled"] = true
	a.Credentials["custom_error_codes"] = []any{401}
	upstream := &queuedHTTPUpstreamStub{}
	for i := 0; i < 5; i++ {
		upstream.responses = append(upstream.responses, &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"type":"api_error","message":"upstream unavailable"}}`))})
	}
	svc.httpUpstream = upstream
	ctx := anthropicHealthTestContext(1)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
	parsed, err := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`)), PlatformAnthropic)
	require.NoError(t, err)
	started := time.Now()
	_, err = svc.Forward(ctx, c, a, parsed)
	t.Logf("upstream_attempts=%d elapsed=%s error=%v", upstream.callCount, time.Since(started), err)
	require.Equal(t, 1, upstream.callCount, "managed user isolation must precede service retry budget as well as handler retries")
}

func TestAuditManualDisableMustOverrideProbeErrorOwnership(t *testing.T) {
	const id = int64(158)
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{id: {ID: id, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusError, Schedulable: false, Extra: map[string]any{Sub2APIProbeManagedAccountStatusExtraKey: true, Sub2APIAdminAccountStateGenerationExtraKey: "probe-generation"}}}}
	updated, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), id, &UpdateAccountInput{Status: "inactive"})
	require.NoError(t, err)
	t.Logf("requested=inactive returned_status=%s still_probe_owned=%v", updated.Status, probeOwnsAbnormalAccountStatus(updated))
	require.Equal(t, "inactive", updated.Status, "explicit administrator pause must not be silently ignored")
}

func TestAuditGeminiReadFailurePreservesPartialUsageAndHealth(t *testing.T) {
	body := []byte(`{"model":"gemini-3-flash-preview","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	svc, c, rec := newGeminiAbortingStreamService(t, "/v1/messages", body, geminiAbortUsageChunk, false)
	result, err := svc.Forward(context.Background(), c, geminiVertexAPIKeyTestAccount(""), body)
	t.Logf("output_bytes=%d error=%v partial_result=%v health_failure=%v", rec.Body.Len(), err, result != nil, providerHealthFailure(err))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NotNil(t, result, "already observed prompt=10/output=2 must be available to billing after upstream read failure")
	require.True(t, providerHealthFailure(err), "typed upstream stream interruption must reach per-user health")
}
