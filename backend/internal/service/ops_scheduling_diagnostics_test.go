//go:build unit

package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newOpsDiagnosticsTestContext() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	BeginOpsRequestDiagnostics(c)
	return c
}

func TestOpsSchedulingDiagnosticsBoundsConcurrentAndNoSecrets(t *testing.T) {
	c := newOpsDiagnosticsTestContext()
	ctx := c.Request.Context()
	tr := ctx.Value(opsSchedulingContextKey{}).(*opsSchedulingTrace)
	ttft := 6000
	RecordOpsFirstOutput(ctx, tr.started.Add(90*time.Second), &ttft)
	RecordOpsFirstOutput(ctx, tr.started.Add(95*time.Second), &ttft)
	RecordOpsSchedulingPool(ctx, 5)
	RecordOpsSchedulingPool(ctx, 3)
	expires := time.Now().Add(time.Minute)
	RecordOpsSchedulingDecision(ctx, 1, "user_health_avoidance", &expires)
	RecordOpsSchedulingDecision(ctx, 1, "user_health_avoidance", &expires)
	RecordOpsSchedulingDecision(ctx, 2, "request_excluded", nil)
	RecordOpsSchedulingDecision(ctx, 3, "Authorization: secret", nil)
	c.Set("ops_account_id", int64(4))
	SetOpsForwardOutcome(c, OpsForwardCompleted)
	entry := &OpsInsertErrorLogInput{StatusCode: 200, UpstreamErrors: []*OpsUpstreamErrorEvent{{AccountID: 1}, {AccountID: 2, Stage: string(GatewayFailureStageAccountAuth)}}}
	CaptureOpsRequestDiagnostics(c, entry)
	require.NotNil(t, entry.DurationMs)
	require.EqualValues(t, 96000, *entry.SchedulingDiagnostics.GatewayFirstOutputMs)
	require.Equal(t, 5, entry.SchedulingDiagnostics.CandidatePoolSize)
	require.Len(t, entry.SchedulingDiagnostics.Candidates, 2)
	require.True(t, entry.SchedulingDiagnostics.Candidates[0].FailedAttemptRecorded)
	require.NotNil(t, entry.SchedulingDiagnostics.Candidates[0].RemainingTTLSeconds)
	require.LessOrEqual(t, *entry.SchedulingDiagnostics.Candidates[0].RemainingTTLSeconds, int64(60))
	require.Equal(t, expires, *entry.SchedulingDiagnostics.Candidates[0].ExpiresAt)
	require.Equal(t, int64(4), entry.SchedulingDiagnostics.FinalAccountID)
	require.Equal(t, 1, entry.SchedulingDiagnostics.FailedUpstreamAttempts)
	frozen := *MarshalOpsSchedulingSnapshot(entry.SchedulingDiagnostics)
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			RecordOpsSchedulingDecision(ctx, id, "excluded", nil)
		}(int64(100 + i))
	}
	wg.Wait()
	require.Equal(t, frozen, *MarshalOpsSchedulingSnapshot(entry.SchedulingDiagnostics), "a later scheduling decision must not mutate a queued error")
	CaptureOpsRequestDiagnostics(c, entry)
	require.Len(t, entry.SchedulingDiagnostics.Candidates, opsSchedulingCandidateLimit)
	require.True(t, entry.SchedulingDiagnostics.Truncated)
	require.Less(t, len(*MarshalOpsSchedulingSnapshot(entry.SchedulingDiagnostics)), 32*1024)
	RecordOpsSchedulingDecision(context.Background(), 1, "excluded", nil)
}

func TestOpsSchedulingDiagnosticsWSTurnSnapshot(t *testing.T) {
	c := newOpsDiagnosticsTestContext()
	SetOpenAIClientTransport(c, OpenAIClientTransportWS)
	forwardCtx := c.Request.Context()
	BeginOpsStreamTurn(c, 1)
	RecordOpsSchedulingPool(c.Request.Context(), 5)
	RecordOpsSchedulingDecision(c.Request.Context(), 21, "user_health_avoidance", nil)
	c.Set("ops_account_id", int64(22))
	c.Set(OpsUpstreamErrorsKey, []*OpsUpstreamErrorEvent{{AccountID: 22}})
	MarkOpsStreamFailure(c, "upstream_error", "upstream_stream_read_error", "failed", 502)
	first, ok := GetOpsStreamError(c)
	require.True(t, ok)
	require.NotNil(t, first.DurationMs)
	require.Equal(t, 1, first.SchedulingDiagnostics.FailedUpstreamAttempts)
	require.Equal(t, OpsForwardFailed, first.SchedulingDiagnostics.Outcome)
	require.Zero(t, first.SchedulingDiagnostics.FinalAccountID)
	frozen := *MarshalOpsSchedulingSnapshot(first.SchedulingDiagnostics)
	BeginOpsStreamTurn(c, 2)
	RecordOpsSchedulingDecision(forwardCtx, 31, "quota", nil)
	MarkOpsStreamFailure(c, "upstream_error", "upstream_error", "second", 502)
	require.Equal(t, frozen, *MarshalOpsSchedulingSnapshot(first.SchedulingDiagnostics))
	latest, ok := GetOpsStreamError(c)
	require.True(t, ok)
	require.Equal(t, 2, latest.Turn)
	require.Len(t, latest.SchedulingDiagnostics.Candidates, 1)
	require.Equal(t, int64(31), latest.SchedulingDiagnostics.Candidates[0].AccountID)
}

func TestOpsProviderErrorIdentifiersActualEnvelopeOnly(t *testing.T) {
	for _, tc := range []struct{ raw, code, kind string }{
		{`{"type":"error","code":"upstream_stream_read_error"}`, "upstream_stream_read_error", ""},
		{`{"response":{"error":{"code":"forbidden","type":"upstream_error"}}}`, "forbidden", "upstream_error"},
		{`{"error":{"code":"INSUFFICIENT_BALANCE","type":"permission_error"}}`, "INSUFFICIENT_BALANCE", "permission_error"},
		{"event: error\ndata: {\"type\":\"error\",\"code\":\"stream_timeout\"}\n\n", "stream_timeout", ""},
		{`{"error":{"message":"{\"code\":\"forbidden\"}"},"request":{"error":{"code":"secret"}}}`, "", ""},
		{`{"type":"error","code":"sk-secret-credential","message":"private"}`, "", ""},
		{`{"type":"error","code":"Bearer-credential"}`, "", ""},
		{`{"type":"error","code":"https://private.example"}`, "", ""},
		{fmt.Sprintf(`{"type":"error","code":"%s"}`, strings.Repeat("x", 65)), "", ""},
		{`[{"error":{"code":"forbidden"}}]`, "", ""},
	} {
		code, kind := opsProviderErrorIdentifiers(tc.raw)
		require.Equal(t, tc.code, code, tc.raw)
		require.Equal(t, tc.kind, kind, tc.raw)
	}
	entry := &OpsInsertErrorLogInput{ErrorOwner: "gateway", ErrorBody: `{"error":{"code":"local_error"}}`}
	captureOpsProviderErrorIdentifiers(entry)
	require.Empty(t, entry.ProviderErrorCode)
	entry.UpstreamErrors = []*OpsUpstreamErrorEvent{{Detail: `{"error":{"code":"old_account_error"}}`}, {Stage: string(GatewayFailureStageAccountAuth)}}
	captureOpsProviderErrorIdentifiers(entry)
	require.Empty(t, entry.ProviderErrorCode, "auth failures cannot inherit an earlier inference code")
	entry.UpstreamErrors[1] = &OpsUpstreamErrorEvent{Detail: `{"error":{"code":"final_account_error"}}`}
	require.NoError(t, SanitizeOpsUpstreamErrorsForQueue(entry))
	require.Equal(t, "final_account_error", entry.ProviderErrorCode)
	require.Empty(t, entry.UpstreamErrors)
	captureOpsProviderErrorIdentifiers(entry)
	require.Equal(t, "final_account_error", entry.ProviderErrorCode, "the async worker must retain the last sanitized attempt's structured code")
}
