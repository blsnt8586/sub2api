package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestOpenAIToolContextDiagnosticsCountsWithoutRetainingContent(t *testing.T) {
	body := []byte(`{"previous_response_id":"secret-response-id","input":[
 {"type":"custom_tool_call","call_id":"secret-call-a","name":"private-tool","input":"private-arguments"},
 {"type":"custom_tool_call_output","call_id":"secret-call-a","output":"private-result"},
 {"type":"function_call","call_id":"secret-call-b"},
 {"type":"function_call_output","call_id":"secret-call-c","output":"orphan"},
 {"type":"function_call_output","name":"standalone","output":"private-data"},
 {"role":"user","content":"private-prompt"}]}`)
	before := append([]byte(nil), body...)
	summary := summarizeOpenAIToolContext(body)
	require.Equal(t, openAIToolContextSummary{Calls: 2, Outputs: 3, Matched: 1, CallsWithoutOutput: 1, OutputsWithoutCall: 1, MissingCallIDs: 1, PreviousResponse: true}, summary)
	encoded, err := json.Marshal(summary)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "private")
	require.NotContains(t, string(encoded), "secret")
	require.Equal(t, before, body, "diagnostics must never edit the request")
}

func TestOpenAIToolContextDiagnosticsMissingOutputReaderHooks(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			core, logs := observer.New(zap.WarnLevel)
			ctx := logger.IntoContext(context.Background(), zap.New(core))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil).WithContext(ctx)
			body := []byte(`{"input":[{"type":"custom_tool_call","call_id":"secret-call"}]}`)
			beginOpenAIToolContextDiagnostics(c, body)
			observeOpenAIOutgoingToolContext(c, body)
			data := `{"type":"response.failed","response":{"error":{"type":"invalid_request_error","message":"No tool output found for custom tool call secret-call."}}}`
			sse := []byte("data: " + data + "\n\n")
			resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(sse)))}
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			account := &Account{ID: 522, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
			var err error
			if stream {
				if passthrough {
					_, err = svc.handleStreamingResponsePassthrough(ctx, resp, c, account, time.Now(), "model", "model")
				} else {
					_, err = svc.handleStreamingResponse(ctx, resp, c, account, time.Now(), "model", "model")
				}
			} else if passthrough {
				_, err = svc.handlePassthroughSSEToJSON(resp, c, account, sse, "model", "model")
			} else {
				_, err = svc.handleSSEToJSON(resp, c, account, sse, "model", "model")
			}
			require.Error(t, err)
			require.Len(t, logs.FilterMessage("openai.tool_context_missing_output").All(), 1)
			require.Equal(t, body, []byte(`{"input":[{"type":"custom_tool_call","call_id":"secret-call"}]}`))
		}
	}
}

func TestOpenAIToolContextDiagnosticsReportsPairLossAndDeduplicates(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil).WithContext(logger.IntoContext(context.Background(), zap.New(core)))
	incoming := []byte(`{"input":[{"type":"custom_tool_call","call_id":"private-call","input":"private-command"},{"type":"custom_tool_call_output","call_id":"private-call","output":"private-result"}]}`)
	outgoing := []byte(`{"input":[{"type":"function_call","call_id":"private-call"}]}`)
	beginOpenAIToolContextDiagnostics(c, incoming)
	observeOpenAIOutgoingToolContext(c, outgoing)
	message := "No tool output found for custom tool call private-call."
	logOpenAIMissingToolOutput(c, &Account{ID: 522}, message)
	logOpenAIMissingToolOutput(c, &Account{ID: 522}, message)
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	require.Equal(t, "openai.tool_context_missing_output", entry.Message)
	require.Equal(t, true, entry.ContextMap()["paired_results_lost"])
	encoded, err := json.Marshal(entry.ContextMap())
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "private")

	// A preserved pair may be represented by a different tool protocol upstream.
	observeOpenAIOutgoingToolContext(c, []byte(`{"input":[{"type":"function_call","call_id":"new-id"},{"type":"function_call_output","call_id":"new-id","output":"private-result"}]}`))
	logOpenAIMissingToolOutput(c, &Account{ID: 522}, message)
	require.Equal(t, 2, logs.Len())
	require.Equal(t, false, logs.All()[1].ContextMap()["paired_results_lost"])
	// Each account attempt starts afresh, even if the previous one was logged.
	beginOpenAIToolContextDiagnostics(c, []byte(`{"input":"hello"}`))
	state := getOpenAIToolContextDiagnostics(c)
	require.False(t, state.OutgoingObserved)
	require.False(t, state.Logged)
}

func TestOpenAIToolContextDiagnosticsObserveActualOutgoingBodies(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		body := []byte(`{"input":[{"type":"custom_tool_call","call_id":"c"},{"type":"custom_tool_call_output","call_id":"c","output":"private"}]}`)
		beginOpenAIToolContextDiagnostics(c, body)
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		svc := &OpenAIGatewayService{}
		var err error
		if passthrough {
			_, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), c, account, body, "fixture-key")
		} else {
			_, err = svc.buildUpstreamRequest(context.Background(), c, account, body, "fixture-key", true, "", false)
		}
		require.NoError(t, err)
		state := getOpenAIToolContextDiagnostics(c)
		require.True(t, state.OutgoingObserved)
		require.Equal(t, state.Incoming, state.Outgoing)
	}
}
