//go:build unit

package service

import (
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
)

func TestTokenCountRecoverableErrorsStayInternal(t *testing.T) {
	for _, path := range []string{"anthropic", "anthropic_passthrough", "openai_bridge", "openai_native"} {
		for _, status := range []int{401, 402, 403, 408, 429, 500, 502, 503, 504, 529} {
			t.Run(fmt.Sprintf("%s/%d", path, status), func(t *testing.T) {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)
				upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: status, Header: http.Header{"Retry-After": {"12"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"type":"upstream_error","message":"The service is busy. Please retry later."}}`))}}}
				err := forwardTokenCountTestPath(t, path, c, upstream)
				var failure *UpstreamFailoverError
				require.ErrorAs(t, err, &failure)
				require.Equal(t, status, failure.StatusCode)
				require.Equal(t, "12", failure.ResponseHeaders.Get("Retry-After"))
				require.False(t, c.Writer.Written(), "intermediate errors must not commit a response")
				require.Equal(t, 1, upstream.callCount)
				events, _ := c.Get(OpsUpstreamErrorsKey)
				require.Len(t, events, 1)
				event := events.([]*OpsUpstreamErrorEvent)[0]
				require.NotEmpty(t, event.UpstreamURL, "rotation must retain the endpoint used by the failed attempt")
				require.NotContains(t, event.UpstreamURL, "?", "diagnostic URLs must omit query credentials")
				require.Equal(t, path == "anthropic_passthrough", event.Passthrough)
			})
		}
	}
}

func forwardTokenCountTestPath(t *testing.T, path string, c *gin.Context, upstream *queuedHTTPUpstreamStub) error {
	t.Helper()
	cfg := &config.Config{}
	account := newAnthropicAPIKeyAccountForTest()
	body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"synthetic input"}]}`)
	if strings.HasPrefix(path, "anthropic") {
		account.Extra["anthropic_passthrough"] = path == "anthropic_passthrough"
		svc := &GatewayService{
			cfg: cfg, httpUpstream: upstream, tlsFPProfileService: &TLSFingerprintProfileService{},
			settingService: NewSettingService(&gatewayTTLSettingRepo{data: map[string]string{}}, cfg),
		}
		parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
		require.NoError(t, err)
		return svc.ForwardCountTokens(c.Request.Context(), c, account, parsed)
	}
	account.Platform = PlatformOpenAI
	account.Credentials["base_url"] = "https://api.openai.com"
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
	if path == "openai_bridge" {
		return svc.ForwardCountTokensAsAnthropic(c.Request.Context(), c, account, body, "gpt-5.4")
	}
	return svc.ForwardResponsesInputTokens(c.Request.Context(), c, account, []byte(`{"model":"gpt-5.4","input":"synthetic input"}`))
}

func TestTokenCountRequestErrorsAndUnsupportedFallbackRemainTerminal(t *testing.T) {
	for _, path := range []string{"anthropic", "anthropic_passthrough", "openai_bridge", "openai_native"} {
		for _, tc := range []struct {
			name     string
			status   int
			body     string
			fallback bool
		}{
			{"invalid", 400, `{"error":{"type":"invalid_request_error","message":"messages must be an array"}}`, false},
			{"context", 500, `{"error":{"code":"context_length_exceeded","message":"Your input exceeds the context window of this model."}}`, false},
			{"unsupported", 404, `{"error":{"type":"not_found_error","message":"Not found: /v1/messages/count_tokens and /v1/responses/input_tokens"}}`, true},
		} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)
				upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: tc.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}}}
				err := forwardTokenCountTestPath(t, path, c, upstream)
				var failure *UpstreamFailoverError
				require.False(t, errors.As(err, &failure))
				require.True(t, c.Writer.Written())
				if tc.fallback {
					require.NoError(t, err)
				} else {
					require.Error(t, err)
				}
				require.Equal(t, 1, upstream.callCount)
			})
		}
	}
}

func TestTokenCountTransportAndCancellation(t *testing.T) {
	for _, path := range []string{"anthropic", "anthropic_passthrough", "openai_bridge", "openai_native"} {
		for _, canceled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/canceled=%v", path, canceled), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil).WithContext(ctx)
				cause := error(io.ErrUnexpectedEOF)
				if canceled {
					cancel()
					cause = context.Canceled
				}
				upstream := &queuedHTTPUpstreamStub{errors: []error{cause}}
				err := forwardTokenCountTestPath(t, path, c, upstream)
				var failure *UpstreamFailoverError
				require.Equal(t, !canceled, errors.As(err, &failure))
				require.False(t, c.Writer.Written())
				if canceled {
					require.ErrorIs(t, err, context.Canceled)
					_, ok := c.Get(OpsUpstreamErrorsKey)
					require.False(t, ok)
				}
			})
		}
	}
}

func TestTokenCountFailureHealthMovesOnlyAffectedUserAcrossSessions(t *testing.T) {
	for _, path := range []string{"anthropic", "openai"} {
		t.Run(path, func(t *testing.T) {
			svc, state, primary := newAnthropicFailureHealthTestService(t)
			ctx := anthropicHealthTestContext(1)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil).WithContext(ctx)
			err := tokenCountHTTPFailover(c, primary, nil, http.StatusServiceUnavailable, nil, []byte(`{"error":{"type":"upstream_error","message":"The service is busy. Please retry later."}}`))
			svc.ObserveProviderRequestHealth(ctx, c, primary, nil, "failed-count-session", time.Now(), nil, err)
			require.Len(t, state.events, 1)
			require.True(t, state.events[0].Failed)
			if path == "anthropic" {
				for _, user := range []int64{1, 2} {
					chosen, selectErr := svc.SelectAccountForModelWithExclusions(anthropicHealthTestContext(user), nil, fmt.Sprintf("user-%d-count-session", user), "claude-sonnet-4-5", nil)
					require.NoError(t, selectErr)
					want := int64(201)
					if user == 1 {
						want = 202
					}
					require.Equal(t, want, chosen.ID)
				}
				return
			}
			groupID := int64(38100)
			accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
			accounts[0].ID, accounts[1].ID = 201, 202
			accounts[0].ProviderID = primary.ProviderID
			openAI := newLegacySchedulerDecisionTestService(accounts, false, schedulerTestConcurrencyCache{})
			openAI.rateLimitService = svc.rateLimitService
			for _, user := range []int64{1, 2} {
				chosen, selectErr := openAI.SelectAccountForTokenCountWithExclusions(anthropicHealthTestContext(user), &groupID, fmt.Sprintf("user-%d-count-session", user), "gpt-5.4", OpenAIEndpointCapabilityChatCompletions, PlatformOpenAI, nil)
				require.NoError(t, selectErr)
				want := int64(201)
				if user == 1 {
					want = 202
				}
				require.Equal(t, want, chosen.ID)
			}
		})
	}
}

func TestTokenCountDiagnosticsStripURLCredentials(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://synthetic-user:synthetic-password@count.invalid/v1/messages/count_tokens?key=synthetic-key#synthetic-fragment", nil)
	event := tokenCountErrorEvent(newAnthropicAPIKeyAccountForTest(), req)
	require.Equal(t, "https://count.invalid/v1/messages/count_tokens", event.UpstreamURL)
	require.NotNil(t, req.URL.User, "sanitizing diagnostics must not mutate the outgoing request")
	require.NotEmpty(t, req.URL.RawQuery)
}
