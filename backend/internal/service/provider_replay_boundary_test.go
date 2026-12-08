//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestProviderWSAdmissionMigrationRequiresCompleteCurrentTurn(t *testing.T) {
	history := []json.RawMessage{json.RawMessage(`{"role":"user","content":"first"}`), json.RawMessage(`{"type":"function_call","name":"test","call_id":"call_1","arguments":"{}"}`)}
	for _, tc := range []struct {
		name, payload, model string
		complete             bool
		err                  error
		want                 bool
	}{
		{"independent_root", `{"type":"response.create","model":"gpt-5.1","input":"next"}`, "gpt-5.1", false, NewProviderAccountTurnAdmissionError("slow account"), true},
		{"complete_owned_continuation", `{"type":"response.create","model":"gpt-5.1","previous_response_id":"resp_last","input":[{"type":"function_call_output","call_id":"call_1","output":"ok"}]}`, "gpt-5.1", true, NewProviderAccountTurnAdmissionError("slow account"), true},
		{"missing_history", `{"type":"response.create","model":"gpt-5.1","previous_response_id":"resp_last","input":"next"}`, "gpt-5.1", false, NewProviderAccountTurnAdmissionError("paused account"), false},
		{"foreign_continuation", `{"type":"response.create","model":"gpt-5.1","previous_response_id":"resp_foreign","input":"next"}`, "gpt-5.1", true, NewProviderAccountTurnAdmissionError("paused account"), false},
		{"missing_tool_call", `{"type":"response.create","model":"gpt-5.1","input":[{"type":"function_call_output","call_id":"missing","output":"ok"}]}`, "gpt-5.1", true, NewProviderAccountTurnAdmissionError("paused account"), false},
		{"billing_rejection", `{"type":"response.create","model":"gpt-5.1","input":"next"}`, "gpt-5.1", true, errors.New("billing denied"), false},
		{"changed_model", `{"type":"response.create","model":"other","input":"next"}`, "other", true, NewProviderAccountTurnAdmissionError("paused account"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := providerWSAdmissionRetry(tc.err, []byte(tc.payload), history, true, tc.complete, "resp_last", tc.model, "gpt-5.1")
			retry, wrapped := OpenAIWSCurrentTurnRetryPayload(err)
			require.Equal(t, tc.want, wrapped)
			if !tc.want {
				require.Same(t, tc.err, err)
				return
			}
			var failover *UpstreamFailoverError
			require.ErrorAs(t, err, &failover)
			require.False(t, failover.ShouldReportAccountScheduleFailure())
			require.False(t, providerHealthFailure(err))
			require.NotEmpty(t, retry)
			require.False(t, gjson.GetBytes(retry, "previous_response_id").Exists())
		})
	}
}

func TestProviderWSBridgeSecondTurnMigrationRetainsToolHistory(t *testing.T) {
	const first = `{"type":"response.create","model":"gpt-5.1","input":[{"role":"user","content":"first turn"}]}`
	const second = `{"type":"response.create","model":"gpt-5.1","previous_response_id":"resp_first","input":[{"type":"function_call_output","call_id":"call_1","output":"completed tool result"},{"role":"user","content":"second turn"}]}`
	const response = "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_first\",\"model\":\"gpt-5.1\",\"output\":[{\"type\":\"function_call\",\"name\":\"test\",\"call_id\":\"call_1\",\"arguments\":\"{}\"}],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"
	upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(response))}}}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.APIKeyEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	cfg.Gateway.OpenAIWS.HTTPBridgeThresholdBytes = 1
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, cache: &stubGatewayCache{}, openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector()}
	defer svc.CloseOpenAIWSPool()
	provider := int64(18)
	account := &Account{ID: 19, ProviderID: &provider, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "test-key"}, Extra: map[string]any{"responses_websockets_v2_enabled": true}}
	proxyErrors := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := coderws.Accept(w, r, nil)
		if err != nil {
			proxyErrors <- err
			return
		}
		defer conn.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		_, payload, err := conn.Read(ctx)
		if err != nil {
			proxyErrors <- err
			return
		}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = r.WithContext(WithProviderRequestHealth(ctx))
		proxyErrors <- svc.ProxyResponsesWebSocketFromClient(c.Request.Context(), c, conn, account, "test-key", payload, &OpenAIWSIngressHooks{
			InitialRequestModel: "gpt-5.1",
			BeforeTurn: func(turn int) error {
				if turn == 2 {
					return NewProviderAccountTurnAdmissionError("account is avoided for this user")
				}
				return nil
			},
		})
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	require.NoError(t, err)
	defer client.CloseNow()
	require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(first)))
	for {
		_, event, err := client.Read(ctx)
		require.NoError(t, err)
		if gjson.GetBytes(event, "type").String() == "response.completed" {
			break
		}
	}
	require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(second)))
	select {
	case proxyErr := <-proxyErrors:
		retry, ok := OpenAIWSCurrentTurnRetryPayload(proxyErr)
		require.True(t, ok, "second turn must carry an internal migration payload: %v", proxyErr)
		require.False(t, gjson.GetBytes(retry, "previous_response_id").Exists())
		require.Contains(t, string(retry), "second turn")
		require.Contains(t, string(retry), "completed tool result")
		coverage := AnalyzeToolCallOutputContextCoverageBytes(retry)
		require.True(t, coverage.HasFunctionCallOutput)
		require.True(t, coverage.ContextCoversAllCallIDs)
		require.Equal(t, 1, upstream.callCount, "admission failure must not send the second turn to its old account")
	case <-ctx.Done():
		t.Fatal("timed out waiting for second-turn migration")
	}
}

func TestProviderGeminiBufferedSemanticWorkNeverReplays(t *testing.T) {
	for _, tc := range []struct {
		name, chunk string
		replay      bool
	}{
		{"no_work_observed", "", true},
		{"text_without_usage", `data: {"candidates":[{"content":{"parts":[{"text":"partial"}]}}]}` + "\n\n", false},
		{"tool_without_usage", `data: {"candidates":[{"content":{"parts":[{"functionCall":{"name":"act","args":{}}}]}}]}` + "\n\n", false},
		{"usage_without_text", `data: {"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":1}}` + "\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &geminiAbortingStreamBody{data: bytes.NewReader([]byte(tc.chunk)), abortErr: io.ErrUnexpectedEOF}
			collected, usage, err := collectGeminiSSE(nil, body, false)
			require.ErrorIs(t, err, io.ErrUnexpectedEOF)
			ctx := WithProviderRequestHealth(context.Background())
			provider := int64(18)
			UsesProviderAccountFailover(ctx, &Account{ProviderID: &provider})
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
			err = geminiStreamReadFailure(c, usage, len(extractGeminiParts(collected)) > 0, err)
			var failover *UpstreamFailoverError
			require.Equal(t, tc.replay, errors.As(err, &failover))
			require.False(t, c.Writer.Written(), "buffered work has not been written to the client")
		})
	}
}

func TestProviderFailedTerminalUsagePreventsReplay(t *testing.T) {
	const failure = "data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_partial\",\"error\":{\"code\":\"upstream_error\",\"message\":\"The service is temporarily unavailable. Please retry later.\"},\"usage\":{\"input_tokens\":12,\"output_tokens\":3}}}\n\n"
	for _, passthrough := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "passthrough"}[passthrough], func(t *testing.T) {
			provider := int64(18)
			account := &Account{ID: 9, ProviderID: &provider, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key", "base_url": "https://relay.example.com"}, Extra: map[string]any{"openai_passthrough": passthrough}}
			upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(failure))}}}
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}, httpUpstream: upstream, toolCorrector: NewCodexToolCorrector()}
			ctx := WithProviderRequestHealth(context.Background())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
			result, err := svc.Forward(ctx, c, account, []byte(`{"model":"gpt-5.1","stream":true,"input":"hello"}`))
			require.Error(t, err)
			var failover *UpstreamFailoverError
			require.False(t, errors.As(err, &failover), "positive upstream usage is committed work")
			require.NotNil(t, result)
			require.Equal(t, 12, result.Usage.InputTokens)
			require.Equal(t, 3, result.Usage.OutputTokens)
			require.Equal(t, 1, upstream.callCount)
		})
	}
}

func TestProviderStreamFailureAttributionDoesNotPolluteAccountHealth(t *testing.T) {
	for _, tc := range []struct {
		code, scope string
		want        bool
	}{
		{"upstream_error", "", true}, {"stream_timeout", "", true}, {"invalid_encrypted_content", "", false}, {"thinking_signature_invalid", "", false},
		{"model_not_found", "", false}, {"model_capacity_exhausted", "", false}, {"server_is_overloaded", "", false}, {"gateway_queue_full", "", false},
		{"upstream_error", "request", false}, {"upstream_error", "provider", false}, {"upstream_error", "model", false},
	} {
		t.Run(tc.code+tc.scope, func(t *testing.T) {
			payload, _ := json.Marshal(map[string]any{"type": "response.failed", "response": map[string]any{"error": map[string]any{"code": tc.code, "scope": tc.scope}}})
			require.Equal(t, tc.want, providerHealthFailure(newOpenAICommittedStreamFailure(payload, "upstream failed")))
			require.Equal(t, tc.want, providerHealthFailure(&UpstreamFailoverError{StatusCode: 502, ResponseBody: payload}))
		})
	}
}

func TestProviderCompatSemanticOutputWithoutUsageNeverReplays(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx := WithProviderRequestHealth(context.Background())
	provider := int64(18)
	UsesProviderAccountFailover(ctx, &Account{ProviderID: &provider})
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
	failure := &anthropicCompatStreamFailure{err: errAnthropicStreamMissingTerminal, errType: "stream_incomplete", message: "incomplete"}
	writes := 0
	_, err := finishAnthropicCompatStreamFailure(c, c.Writer.Size(), true, failure, &ForwardResult{}, func() { writes++ })
	var failover *UpstreamFailoverError
	require.False(t, errors.As(err, &failover))
	require.Equal(t, 1, writes)
}

func TestProviderObservedImageAndSearchUsagePreventsReplay(t *testing.T) {
	provider := int64(18)
	account := &Account{ProviderID: &provider}
	for _, result := range []*OpenAIForwardResult{{ImageCount: 1}, {SearchCount: 1}, {Usage: OpenAIUsage{InputTokens: 12}}} {
		ctx := WithProviderRequestHealth(context.Background())
		original := &UpstreamFailoverError{StatusCode: 502}
		err := protectProviderOpenAIUsage(ctx, account, &result.Usage, result.ImageCount, result.SearchCount, original)
		var failover *UpstreamFailoverError
		require.False(t, errors.As(err, &failover), "observed billable work cannot enter account failover")
		require.True(t, ProviderOpenAIHasObservedUsage(ctx, account, result))
	}
}
