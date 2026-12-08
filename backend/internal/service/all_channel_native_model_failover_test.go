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
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type nativeModelFailoverFixture struct {
	model        string
	account      *Account
	context      *gin.Context
	recorder     *httptest.ResponseRecorder
	upstream     *queuedHTTPUpstreamStub
	request      *http.Request
	geminiRepo   *errorPolicyRepoStub
	grokRepo     *grokQuotaAccountRepo
	grokService  *OpenAIGatewayService
	geminiResult *ForwardResult
	grokResult   *OpenAIForwardResult
	forward      func() error
}

func newNativeModelFailoverFixture(t *testing.T, path string, status int, responseBody string, stream ...bool) *nativeModelFailoverFixture {
	t.Helper()
	resetGatewayForwardingSettingsCacheForTest(t)
	f := &nativeModelFailoverFixture{model: "grok-native-unmapped-test"}
	endpoint := "/v1/responses"
	if path == "gemini_cc" {
		f.model = "gemini-native-unmapped-test"
		endpoint = "/v1/chat/completions"
		f.account = geminiSignalTestAccount()
	} else if path == "grok_responses_oauth" {
		f.account = healthyGrokOAuthGatewayTestAccount(94711, "test-access-token")
	} else {
		f.account = &Account{ID: 94712, Platform: PlatformGrok, Type: AccountTypeAPIKey, Credentials: map[string]any{
			"api_key": "test-key", "base_url": "https://api.x.ai/v1",
		}}
	}
	f.account.Credentials["model_mapping"] = map[string]any{"unrelated-model": "unrelated-upstream-model"}
	body := []byte(fmt.Sprintf(`{"model":%q,"input":"hello","stream":false}`, f.model))
	if path == "gemini_cc" {
		body = []byte(fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"hello"}],"stream":false}`, f.model))
	}
	if len(stream) > 0 && stream[0] {
		body = []byte(strings.Replace(string(body), `"stream":false`, `"stream":true`, 1))
	}
	f.recorder = httptest.NewRecorder()
	f.context, _ = gin.CreateTestContext(f.recorder)
	f.context.Request = httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	f.upstream = &queuedHTTPUpstreamStub{
		responses: []*http.Response{{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}, "X-Request-Id": {"native-model-request"}},
			Body:       io.NopCloser(strings.NewReader(responseBody)),
		}},
		onCall: func(req *http.Request, _ *queuedHTTPUpstreamStub) { f.request = req },
	}
	cfg := &config.Config{Gateway: config.GatewayConfig{MaxSameAccountRetriesGemini: 2, MaxLineSize: defaultMaxLineSize}}
	if path == "gemini_cc" {
		f.geminiRepo = &errorPolicyRepoStub{}
		svc := &GeminiMessagesCompatService{
			cfg: cfg, httpUpstream: f.upstream, accountRepo: f.geminiRepo,
			rateLimitService: NewRateLimitService(f.geminiRepo, nil, cfg, nil, nil),
		}
		f.forward = func() (err error) {
			f.geminiResult, err = svc.ForwardAsChatCompletions(context.Background(), f.context, f.account, body)
			return err
		}
	} else {
		f.grokRepo = &grokQuotaAccountRepo{}
		f.grokService = &OpenAIGatewayService{
			cfg: cfg, httpUpstream: f.upstream, accountRepo: f.grokRepo,
			grokTokenProvider: NewGrokTokenProvider(f.grokRepo, nil),
			rateLimitService:  NewRateLimitService(f.grokRepo, nil, cfg, nil, nil),
		}
		f.forward = func() (err error) {
			f.grokResult, err = f.grokService.forwardGrokResponses(context.Background(), f.context, f.account, body, f.model, false, time.Now())
			return err
		}
	}
	return f
}

func (f *nativeModelFailoverFixture) requireForwardedModel(t *testing.T) {
	t.Helper()
	require.Equal(t, 1, f.upstream.callCount, "explicit model rejections must bypass same-account retries")
	require.Len(t, f.upstream.requestBodies, 1)
	require.NotNil(t, f.request, "a mapping miss must reach the upstream")
	if f.account.Platform == PlatformGemini {
		require.Equal(t, "/v1beta/models/"+f.model+":generateContent", f.request.URL.Path)
	} else {
		require.True(t, strings.HasSuffix(f.request.URL.Path, "/responses"))
		require.Equal(t, f.model, gjson.GetBytes(f.upstream.requestBodies[0], "model").String())
	}
}

func (f *nativeModelFailoverFixture) requireNoAccountPenalty(t *testing.T) {
	t.Helper()
	if f.geminiRepo != nil {
		require.Zero(t, f.geminiRepo.tempCalls)
		require.Zero(t, f.geminiRepo.setErrCalls)
		require.Empty(t, f.geminiRepo.modelRateLimitCalls)
	} else {
		require.Zero(t, f.grokRepo.tempUnschedCalls)
		require.Zero(t, f.grokRepo.rateLimitedCalls)
		require.Zero(t, f.grokRepo.updateCalls)
		require.False(t, f.grokService.isOpenAIAccountRuntimeBlocked(f.account))
	}
}

func TestAllChannelNativeModelFailover_ExplicitRejections(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{"gemini_cc", "grok_responses_apikey", "grok_responses_oauth"} {
		for _, rejection := range []struct {
			name, body string
			status     int
		}{
			{"400", `{"error":{"code":"model_not_found","message":"Unknown model"}}`, http.StatusBadRequest},
			{"404", `{"error":{"code":"model_not_found","message":"Unknown model"}}`, http.StatusNotFound},
			{"503", `{"error":{"code":"model_not_supported","message":"Model is not supported"}}`, http.StatusServiceUnavailable},
		} {
			t.Run(path+"/"+rejection.name, func(t *testing.T) {
				f := newNativeModelFailoverFixture(t, path, rejection.status, rejection.body)
				// A model rejection must precede even explicitly configured account
				// policies; it describes this request's route rather than account health.
				f.account.Credentials["custom_error_codes_enabled"] = true
				f.account.Credentials["custom_error_codes"] = []any{float64(rejection.status)}
				var failover *UpstreamFailoverError
				require.ErrorAs(t, f.forward(), &failover)
				require.Equal(t, UpstreamModelUnavailableReason, failover.Reason)
				require.Equal(t, GatewayFailureScopeModel, failover.Scope)
				require.Equal(t, NextAccountRetry, failover.NextAccountAction)
				require.Equal(t, rejection.status, failover.StatusCode)
				require.Equal(t, rejection.body, string(failover.ResponseBody))
				require.Equal(t, "native-model-request", failover.ResponseHeaders.Get("X-Request-Id"))
				require.False(t, failover.RetryableOnSameAccount)
				require.False(t, failover.ShouldReportAccountScheduleFailure())
				require.False(t, providerHealthFailure(failover))
				require.False(t, f.context.Writer.Written())
				require.Empty(t, f.recorder.Body.String())
				f.requireForwardedModel(t)
				f.requireNoAccountPenalty(t)
				events := upstreamErrorEventsFromContext(t, f.context)
				require.Len(t, events, 1)
				require.Equal(t, "model_unavailable_failover", events[0].Kind)
				require.Equal(t, string(GatewayFailureScopeModel), events[0].Scope)
				require.Equal(t, string(UpstreamModelUnavailableReason), events[0].Reason)
			})
		}
	}
}

func TestAllChannelNativeModelFailover_GrokFlatErrors(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable} {
		for _, body := range []string{
			`{"code":"model_not_found","error":"Unknown model"}`,
			`{"code":"model_not_supported","message":"Model is not supported"}`,
		} {
			t.Run(fmt.Sprintf("%d/%s", status, body), func(t *testing.T) {
				f := newNativeModelFailoverFixture(t, "grok_responses_oauth", status, body)
				var failover *UpstreamFailoverError
				require.ErrorAs(t, f.forward(), &failover)
				require.Equal(t, UpstreamModelUnavailableReason, failover.Reason)
				require.Equal(t, GatewayFailureScopeModel, failover.Scope)
				require.Equal(t, body, string(failover.ResponseBody))
				require.False(t, failover.RetryableOnSameAccount)
				require.False(t, f.context.Writer.Written())
				require.True(t, f.grokService.shouldFailoverGrokUpstreamError(status, []byte(body)))
				f.grokService.handleGrokAccountUpstreamError(context.Background(), f.account, status, nil, []byte(body))
				f.requireForwardedModel(t)
				f.requireNoAccountPenalty(t)
			})
		}
	}
}

func TestAllChannelNativeModelFailover_Generic400(t *testing.T) {
	for _, path := range []string{"gemini_cc", "grok_responses_apikey", "grok_responses_oauth"} {
		t.Run(path, func(t *testing.T) {
			const body = `{"error":{"type":"invalid_request_error","message":"Invalid value for temperature"},"request":{"model":"unknown model"}}`
			f := newNativeModelFailoverFixture(t, path, http.StatusBadRequest, body)
			var failover *UpstreamFailoverError
			require.False(t, errors.As(f.forward(), &failover))
			require.True(t, f.context.Writer.Written())
			require.Equal(t, http.StatusBadRequest, f.recorder.Code)
			require.Contains(t, f.recorder.Body.String(), "Invalid value for temperature")
			f.requireForwardedModel(t)
			f.requireNoAccountPenalty(t)
		})
	}
	for _, body := range []string{
		`{"code":"invalid_argument","error":"Invalid temperature","request":{"message":"Unknown model"}}`,
		`{"code":"invalid_argument","error":"Unknown model"}`,
		`{"code":"model_not_found","error":{"code":"invalid_argument","message":"Invalid temperature"}}`,
	} {
		svc := &OpenAIGatewayService{}
		require.False(t, svc.shouldFailoverGrokUpstreamError(http.StatusBadRequest, []byte(body)))
		require.Nil(t, grokModelUnavailableFailover(nil, &Account{Platform: PlatformGrok}, http.StatusBadRequest, nil, []byte(body)))
	}
}

func TestAllChannelNativeModelFailover_MappingMissSucceeds(t *testing.T) {
	for _, path := range []string{"gemini_cc", "grok_responses_apikey", "grok_responses_oauth"} {
		t.Run(path, func(t *testing.T) {
			body := `{"id":"resp_native_model","model":"grok-native-unmapped-test","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":8,"output_tokens":3}}`
			if path == "gemini_cc" {
				body = `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":3,"totalTokenCount":11}}`
			}
			f := newNativeModelFailoverFixture(t, path, http.StatusOK, body)
			require.NoError(t, f.forward())
			f.requireForwardedModel(t)
			if path == "gemini_cc" {
				require.NotNil(t, f.geminiResult)
				require.Equal(t, f.model, f.geminiResult.Model)
				require.Equal(t, 8, f.geminiResult.Usage.InputTokens)
				require.Equal(t, 3, f.geminiResult.Usage.OutputTokens)
			} else {
				require.NotNil(t, f.grokResult)
				require.Equal(t, f.model, f.grokResult.Model)
				require.Equal(t, 8, f.grokResult.Usage.InputTokens)
				require.Equal(t, 3, f.grokResult.Usage.OutputTokens)
			}
			require.Equal(t, http.StatusOK, f.recorder.Code)
			require.Contains(t, f.recorder.Body.String(), "ok")
		})
	}
}
