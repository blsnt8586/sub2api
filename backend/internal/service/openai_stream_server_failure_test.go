package service

import (
	"errors"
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

// Sanitized envelopes from server 45 errors #35479 and #35480.
const productionBPSStreamError = `{"error":{"code":"basispoints_upstream_error","message":"Excel BPS upstream failure: basispoints_upstream_error; request was not replayed","status":502,"type":"server_error"},"sequence_number":8,"status":502,"type":"error"}`
const productionTimeoutStreamError = `{"code":"stream_timeout","message":"Upstream response stream timed out","param":null,"sequence_number":0,"type":"error"}`

func TestOpenAIStreamServerFailureClassification(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		want          bool
	}{
		{"production BPS", productionBPSStreamError, true},
		{"production flat timeout", productionTimeoutStreamError, true},
		{"server type", `{"type":"error","error":{"type":"server_error","message":"Failure"}}`, true},
		{"server code", `{"type":"error","error":{"code":"internal_server_error","message":"Failure"}}`, true},
		{"nested status code", `{"type":"error","response":{"error":{"status_code":504,"message":"Failure"}}}`, true},
		{"nested status alias", `{"type":"error","error":{"status":503,"message":"Failure"}}`, true},
		{"root status", `{"type":"error","status_code":500,"error":{"message":"Failure"}}`, true},
		{"unknown error", `{"type":"error","error":{"message":"upstream rejected request"}}`, false},
		{"request echo", `{"type":"error","error":{"message":"upstream rejected request"},"request":{"error":{"type":"server_error","status":502}}}`, false},
		{"quoted signal", `{"type":"error","error":{"message":"{\"code\":\"stream_timeout\"}"}}`, false},
		{"invalid request with server code", `{"type":"error","error":{"type":"invalid_request_error","code":"server_error","status":502,"message":"Bad parameter"}}`, false},
		{"policy with server type", `{"type":"error","error":{"type":"server_error","code":"content_policy_violation","status":502,"message":"Blocked"}}`, false},
		{"transport with explicit client status", `{"type":"error","code":"upstream_stream_read_error","status":400}`, false},
		{"transport with policy", `{"type":"error","error":{"code":"upstream_http2_stream_error","type":"content_policy_violation"}}`, false},
		{"transport request echo", `{"type":"error","error":{"message":"failure"},"request":{"code":"upstream_stream_truncated"}}`, false},
		{"explicit client status", `{"type":"error","error":{"type":"server_error","status":422,"message":"Bad input"}}`, false},
		{"context window", `{"type":"error","error":{"code":"context_length_exceeded","status":502,"message":"Context full"}}`, false},
		{"malformed", `{"type":"error","code":"stream_timeout"`, false},
		{"array", `[{"type":"error","code":"stream_timeout"}]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := []byte(tc.payload)
			require.Equal(t, tc.want, isOpenAIStreamServerFailure(payload))
			require.Equal(t, tc.want, openAIStreamErrorEventShouldFailover(payload, extractOpenAISSEErrorMessage(payload)))
		})
	}
}

func TestOpenAIStreamServerFailureReplayBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, passthrough := range []bool{false, true} {
		for _, payload := range []string{productionBPSStreamError, productionTimeoutStreamError, `{"type":"error","code":"upstream_stream_read_error"}`, `{"type":"error","error":{"code":"upstream_http2_stream_error"}}`, `{"type":"error","error":{"code":"upstream_stream_truncated"}}`} {
			for _, prefix := range []struct{ name, data string }{
				{"metadata", `{"type":"response.created","response":{"id":"resp_before_failure"}}`},
				{"text", `{"type":"response.output_text.delta","delta":"already delivered"}`},
				{"tool", `{"type":"response.function_call_arguments.delta","delta":"{}"}`},
			} {
				name := prefix.name + map[bool]string{false: "/native/", true: "/passthrough/"}[passthrough]
				if payload == productionBPSStreamError {
					name += "BPS"
				} else {
					name += "timeout"
				}
				t.Run(name, func(t *testing.T) {
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					stream := "data: " + prefix.data + "\n\nevent: error\ndata: " + payload + "\n\n"
					resp := &http.Response{StatusCode: 200, Header: http.Header{"X-Request-Id": {"upstream-server-failure"}}, Body: io.NopCloser(strings.NewReader(stream))}
					defer resp.Body.Close()
					svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}}
					account := &Account{ID: 522, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
					var err error
					if passthrough {
						_, err = svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "gpt-6.1-sol", "gpt-6.1-sol")
					} else {
						_, err = svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "gpt-6.1-sol", "gpt-6.1-sol")
					}
					require.Error(t, err)
					var failoverErr *UpstreamFailoverError
					if prefix.name == "metadata" {
						require.ErrorAs(t, err, &failoverErr)
						require.True(t, failoverErr.ShouldRetryNextAccount())
						require.Empty(t, rec.Body.String(), "metadata and the failed account's error must remain buffered")
						require.False(t, c.Writer.Written())
					} else {
						require.False(t, errors.As(err, &failoverErr), "never replay delivered text or tool arguments")
						require.Contains(t, rec.Body.String(), prefix.data)
					}
					// Both failed-over and committed failures retain upstream attribution.
					raw, ok := c.Get(OpsUpstreamErrorsKey)
					require.True(t, ok)
					events := raw.([]*OpsUpstreamErrorEvent)
					require.Len(t, events, 1)
					require.Equal(t, int64(522), events[0].AccountID)
					require.Equal(t, "upstream-server-failure", events[0].UpstreamRequestID)
					require.Equal(t, http.StatusBadGateway, events[0].UpstreamStatusCode)
				})
			}
		}
	}
}

func TestOpenAIStreamServerFailureNonStreamingSSEToJSON(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, payload := range []string{productionBPSStreamError, productionTimeoutStreamError, `{"type":"error","code":"upstream_stream_read_error"}`, `{"type":"error","error":{"code":"upstream_http2_stream_error"}}`, `{"type":"error","error":{"code":"upstream_stream_truncated"}}`} {
			c, rec := newNonStreamingFailoverContext(t)
			svc := newNonStreamingFailoverService()
			body := sseTerminalBody("error", payload)
			var err error
			if passthrough {
				_, err = svc.handlePassthroughSSEToJSON(newNonStreamingSSEResponse(), c, newNonStreamingFailoverAccount(), body, "model", "model")
			} else {
				_, err = svc.handleSSEToJSON(newNonStreamingSSEResponse(), c, newNonStreamingFailoverAccount(), body, "model", "model")
			}
			var failoverErr *UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.True(t, failoverErr.ShouldRetryNextAccount())
			require.False(t, c.Writer.Written())
			require.Empty(t, rec.Body.String())
		}
	}
}
