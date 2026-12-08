//go:build unit

package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type allChannelModelForwardPath struct {
	name, channel, protocol string
	passthrough             bool
}

func allChannelModelForwardPaths() []allChannelModelForwardPath {
	return []allChannelModelForwardPath{
		{name: "claude/Forward", channel: "claude", protocol: "messages"},
		{name: "claude/APIKey_passthrough", channel: "claude", protocol: "messages", passthrough: true},
		{name: "claude/ForwardAsResponses", channel: "claude", protocol: "responses"},
		{name: "claude/ForwardAsChatCompletions", channel: "claude", protocol: "chat/completions"},
		{name: "gemini/Forward", channel: "gemini", protocol: "messages"},
		{name: "gemini/ForwardNative", channel: "gemini", protocol: "native"},
		{name: "antigravity/Forward", channel: "antigravity", protocol: "messages"},
		{name: "antigravity/ForwardGemini", channel: "antigravity", protocol: "native"},
		{name: "antigravity/ForwardAsResponses", channel: "antigravity", protocol: "responses"},
		{name: "antigravity/ForwardAsChatCompletions", channel: "antigravity", protocol: "chat/completions"},
		{name: "antigravity/ForwardUpstream", channel: "antigravity_upstream", protocol: "messages"},
		{name: "bedrock/Forward", channel: "bedrock", protocol: "messages"},
	}
}

type allChannelModelForwardFixture struct {
	path     allChannelModelForwardPath
	model    string
	account  *Account
	repo     *errorPolicyRepoStub
	upstream *queuedHTTPUpstreamStub
	request  *http.Request
	context  *gin.Context
	recorder *httptest.ResponseRecorder
	forward  func() (*ForwardResult, error)
}

func newAllChannelModelForwardFixture(t *testing.T, path allChannelModelForwardPath, status int, errorBody string, stream ...bool) *allChannelModelForwardFixture {
	t.Helper()
	clientStream := len(stream) > 0 && stream[0]
	resetGatewayForwardingSettingsCacheForTest(t)
	f := &allChannelModelForwardFixture{path: path, model: "claude-forward-unmapped-test", repo: &errorPolicyRepoStub{}}
	if path.channel == "gemini" || path.protocol == "native" {
		f.model = "gemini-forward-unmapped-test"
	}

	// Reuse the existing protocol fixtures and in-memory transport. No service
	// constructed below has a real HTTP client or needs external credentials.
	response := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"id":"msg_forward","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":8,"output_tokens":3}}`)),
	}
	switch path.channel {
	case "claude":
		f.account = newAnthropicAPIKeyAccountForTest()
		f.account.Extra["anthropic_passthrough"] = path.passthrough
		if path.protocol != "messages" {
			response.Header.Set("Content-Type", "text/event-stream")
			response.Body = io.NopCloser(strings.NewReader(namespaceToolAnthropicStream()))
		}
	case "gemini":
		f.account = geminiSignalTestAccount()
		response.Body = io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":3,"totalTokenCount":11}}`))
	case "antigravity":
		f.account = newAntigravityCompatAccount(AccountTypeOAuth)
		response = antigravityCompatSuccessResponse()
	case "antigravity_upstream":
		f.account = newAntigravityCompatAccount(AccountTypeUpstream)
		f.account.Credentials["api_key"] = "test-upstream-key"
		f.account.Credentials["base_url"] = "https://upstream.invalid"
	case "bedrock":
		f.account = newBedrockErrorTestAccount()
	default:
		t.Fatalf("unknown channel: %s", path.channel)
	}
	// A nonempty mapping without this model reproduces an account mapping miss.
	f.account.Credentials["model_mapping"] = map[string]any{"unrelated-model": "unrelated-upstream-model"}
	response.Header.Set("X-Request-Id", "model-forward-request")
	response.Header.Set("X-Amzn-Requestid", "model-forward-request")
	if status >= http.StatusBadRequest {
		response.StatusCode = status
		response.Header.Set("Content-Type", "application/json")
		response.Body = io.NopCloser(strings.NewReader(errorBody))
	}
	f.upstream = &queuedHTTPUpstreamStub{
		responses: []*http.Response{response},
		onCall:    func(req *http.Request, _ *queuedHTTPUpstreamStub) { f.request = req },
	}

	body := []byte(fmt.Sprintf(`{"model":%q,"max_tokens":32,"stream":false,"messages":[{"role":"user","content":"hello"}]}`, f.model))
	endpoint := "/v1/" + path.protocol
	switch path.protocol {
	case "responses":
		body = []byte(fmt.Sprintf(`{"model":%q,"stream":false,"input":"hello"}`, f.model))
	case "native":
		body = geminiSignalTestRequest()
		endpoint = "/v1beta/models/" + f.model + ":generateContent"
	}
	if clientStream {
		body = []byte(strings.Replace(string(body), `"stream":false`, `"stream":true`, 1))
	}
	f.recorder = httptest.NewRecorder()
	f.context, _ = gin.CreateTestContext(f.recorder)
	f.context.Request = httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	ctx := context.Background()
	cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}
	rateLimit := NewRateLimitService(f.repo, nil, cfg, nil, nil)

	switch path.channel {
	case "claude", "bedrock":
		svc := &GatewayService{
			cfg: cfg, httpUpstream: f.upstream, accountRepo: f.repo, rateLimitService: rateLimit,
			tlsFPProfileService: &TLSFingerprintProfileService{}, responseHeaderFilter: compileResponseHeaderFilter(cfg),
			settingService: NewSettingService(&gatewayTTLSettingRepo{}, cfg),
		}
		switch path.protocol {
		case "responses":
			f.forward = func() (*ForwardResult, error) { return svc.ForwardAsResponses(ctx, f.context, f.account, body, nil) }
		case "chat/completions":
			f.forward = func() (*ForwardResult, error) {
				return svc.ForwardAsChatCompletions(ctx, f.context, f.account, body, nil)
			}
		default:
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
			require.NoError(t, err)
			f.forward = func() (*ForwardResult, error) { return svc.Forward(ctx, f.context, f.account, parsed) }
		}
	case "gemini":
		svc := &GeminiMessagesCompatService{cfg: cfg, httpUpstream: f.upstream, accountRepo: f.repo, rateLimitService: rateLimit}
		if path.protocol == "native" {
			f.forward = func() (*ForwardResult, error) {
				return svc.ForwardNative(ctx, f.context, f.account, f.model, "generateContent", clientStream, body)
			}
		} else {
			f.forward = func() (*ForwardResult, error) { return svc.Forward(ctx, f.context, f.account, body) }
		}
	case "antigravity", "antigravity_upstream":
		svc := newAntigravityCompatService(cfg.Gateway, f.upstream)
		svc.accountRepo = f.repo
		svc.rateLimitService = rateLimit
		switch {
		case path.channel == "antigravity_upstream":
			f.forward = func() (*ForwardResult, error) { return svc.ForwardUpstream(ctx, f.context, f.account, body) }
		case path.protocol == "responses":
			f.forward = func() (*ForwardResult, error) { return svc.ForwardAsResponses(ctx, f.context, f.account, body, nil) }
		case path.protocol == "chat/completions":
			f.forward = func() (*ForwardResult, error) {
				return svc.ForwardAsChatCompletions(ctx, f.context, f.account, body, nil)
			}
		case path.protocol == "native":
			f.forward = func() (*ForwardResult, error) {
				return svc.ForwardGemini(ctx, f.context, f.account, f.model, "generateContent", clientStream, body, false)
			}
		default:
			f.forward = func() (*ForwardResult, error) { return svc.Forward(ctx, f.context, f.account, body, false) }
		}
	}
	return f
}

func (f *allChannelModelForwardFixture) requireForwardedModel(t *testing.T, model string) {
	t.Helper()
	require.Equal(t, 1, f.upstream.callCount, "model rejection must bypass same-account retries")
	require.Len(t, f.upstream.requestBodies, 1)
	require.NotNil(t, f.request, "a mapping miss must reach the HTTP transport")
	require.Equal(t, http.MethodPost, f.request.Method)
	switch f.path.channel {
	case "gemini":
		require.Equal(t, "/v1beta/models/"+model+":generateContent", f.request.URL.Path)
		if f.path.protocol == "native" {
			require.JSONEq(t, string(geminiSignalTestRequest()), string(f.upstream.requestBodies[0]))
		} else {
			require.Equal(t, "hello", gjson.GetBytes(f.upstream.requestBodies[0], "contents.0.parts.0.text").String())
		}
	case "bedrock":
		require.Equal(t, "/model/"+model+"/invoke", f.request.URL.Path)
	default:
		require.Equal(t, model, gjson.GetBytes(f.upstream.requestBodies[0], "model").String(), "inspect the model actually sent upstream")
		if f.path.channel == "antigravity" {
			require.Equal(t, "/v1internal:streamGenerateContent", f.request.URL.Path)
		} else {
			require.Equal(t, "/v1/messages", f.request.URL.Path)
		}
	}
}

func (f *allChannelModelForwardFixture) requireNoAccountPenalty(t *testing.T) {
	t.Helper()
	require.Zero(t, f.repo.tempCalls, "model availability must not quarantine the whole account")
	require.Zero(t, f.repo.setErrCalls, "model availability must not disable the whole account")
	require.Empty(t, f.repo.modelRateLimitCalls, "the forwarding adapter must return routing evidence without persisting a cooldown")
}

func TestAllChannelModelForward_MappingMissReachesUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range allChannelModelForwardPaths() {
		t.Run(path.name, func(t *testing.T) {
			f := newAllChannelModelForwardFixture(t, path, http.StatusOK, "")
			result, err := f.forward()
			require.NoError(t, err)
			require.NotNil(t, result)
			f.requireForwardedModel(t, f.model)
			require.Equal(t, f.model, result.Model)
			require.Positive(t, result.Usage.InputTokens)
			require.Positive(t, result.Usage.OutputTokens)
			require.Equal(t, http.StatusOK, f.recorder.Code)
			require.NotEmpty(t, f.recorder.Body.String())
			f.requireNoAccountPenalty(t)
		})
	}
}

func TestAllChannelModelForward_ModelRejectionDoesNotWriteDownstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range allChannelModelForwardPaths() {
		for _, rejection := range []struct {
			name   string
			status int
			body   string
		}{
			{"400_code", http.StatusBadRequest, `{"error":{"code":"model_not_found","message":"No such deployment"}}`},
			{"400_message", http.StatusBadRequest, `{"error":{"type":"invalid_request_error","message":"The requested model is not supported"}}`},
			{"404", http.StatusNotFound, `{"error":{"type":"not_found_error","message":"Model not found: requested-model"}}`},
			{"404_requested_model", http.StatusNotFound, `{"error":{"type":"not_found_error","message":"The requested model was not found"}}`},
			{"503", http.StatusServiceUnavailable, `{"error":{"code":"model_not_found","message":"Model is unavailable on this account"}}`},
			{"503_message", http.StatusServiceUnavailable, `{"error":{"message":"The requested model is not available on this account"}}`},
		} {
			t.Run(path.name+"/"+rejection.name, func(t *testing.T) {
				f := newAllChannelModelForwardFixture(t, path, rejection.status, rejection.body)
				// If model classification happens too late, these matching account
				// policies would disable or quarantine an otherwise healthy account.
				f.account.Credentials["custom_error_codes_enabled"] = true
				f.account.Credentials["custom_error_codes"] = []any{float64(rejection.status)}
				f.account.Credentials["temp_unschedulable_enabled"] = true
				f.account.Credentials["temp_unschedulable_rules"] = []any{bedrockErrorRule(rejection.status, gjson.Get(rejection.body, "error.message").String(), 30, TempUnschedScopeAccount)}

				result, err := f.forward()
				require.Nil(t, result)
				var failover *UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				f.requireForwardedModel(t, f.model)
				require.Equal(t, rejection.status, failover.StatusCode)
				require.Equal(t, GatewayFailureScopeModel, failover.Scope)
				require.Equal(t, UpstreamModelUnavailableReason, failover.Reason)
				require.True(t, failover.ShouldRetryNextAccount())
				require.False(t, failover.RetryableOnSameAccount)
				require.JSONEq(t, rejection.body, string(failover.ResponseBody))
				require.Equal(t, "model-forward-request", failover.ResponseHeaders.Get("x-request-id"))
				require.False(t, f.context.Writer.Written(), "the handler must be able to try another account")
				require.Zero(t, f.recorder.Body.Len(), "never publish an intermediate model error")
				require.False(t, providerHealthFailure(err), "even a model-specific 503 is not an account outage")
				f.requireNoAccountPenalty(t)

				events := upstreamErrorEventsFromContext(t, f.context)
				require.Len(t, events, 1)
				require.Equal(t, "model_unavailable_failover", events[0].Kind)
				require.Equal(t, string(GatewayFailureScopeModel), events[0].Scope)
				require.Equal(t, string(UpstreamModelUnavailableReason), events[0].Reason)
				require.Equal(t, f.account.ID, events[0].AccountID)
				require.Equal(t, f.account.Platform, events[0].Platform)
				require.Equal(t, rejection.status, events[0].UpstreamStatusCode)
				require.Equal(t, "model-forward-request", events[0].UpstreamRequestID)
			})
		}
	}
}

func TestAllChannelModelForward_Ordinary400RemainsDownstreamError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// A request echo mentioning a model rejection must not override the actual
	// provider error message. This also proves inspected bodies remain readable.
	const body = `{"error":{"type":"invalid_request_error","message":"Invalid value for temperature"},"request":{"model":"model-not-found","note":"unknown model"}}`
	for _, path := range allChannelModelForwardPaths() {
		t.Run(path.name, func(t *testing.T) {
			f := newAllChannelModelForwardFixture(t, path, http.StatusBadRequest, body)
			_, err := f.forward()
			var failover *UpstreamFailoverError
			require.False(t, errors.As(err, &failover), "ordinary request errors must not rotate accounts")
			f.requireForwardedModel(t, f.model)
			require.True(t, f.context.Writer.Written())
			require.Equal(t, http.StatusBadRequest, f.recorder.Code)
			require.NotEmpty(t, gjson.GetBytes(f.recorder.Body.Bytes(), "error.message").String())
			switch {
			case path.channel == "antigravity_upstream":
				require.NoError(t, err, "this adapter reports a forwarded ordinary error through the HTTP response")
				require.JSONEq(t, body, f.recorder.Body.String())
			case path.channel == "antigravity":
				require.Error(t, err, "Antigravity sanitizes ordinary client errors")
			default:
				require.ErrorContains(t, err, "Invalid value for temperature", "inspection must preserve the error body for normal handling")
			}
			f.requireNoAccountPenalty(t)
			for _, event := range upstreamErrorEventsFromContext(t, f.context) {
				require.NotEqual(t, "model_unavailable_failover", event.Kind)
			}
		})
	}
}
