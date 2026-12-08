//go:build unit

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The upstream_error envelope matches server-45 #37649/#37654. All preceding
// content and usage are synthetic; no production conversations are replayed.
func TestAnthropicSSEUserAvoidanceAcrossProtocols(t *testing.T) {
	const start = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_test\",\"role\":\"assistant\",\"model\":\"claude-sonnet-4-5\",\"usage\":{\"input_tokens\":12}}}\n\n"
	const partial = start + "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"synthetic partial\"}}\n\n" +
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":3}}\n\n"
	const semanticOnly = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_test\",\"role\":\"assistant\",\"model\":\"claude-sonnet-4-5\",\"usage\":{\"input_tokens\":0}}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"synthetic partial\"}}\n\n"
	paths := []struct {
		name, endpoint string
		stream         bool
		passthrough    bool
	}{
		{"native", "messages", true, false},
		{"passthrough", "messages", true, true},
		{"cc_stream", "chat/completions", true, false},
		{"responses_stream", "responses", true, false},
		{"cc_buffered", "chat/completions", false, false},
		{"responses_buffered", "responses", false, false},
	}
	for _, path := range paths {
		for _, stage := range []struct {
			name, prefix string
			inputTokens  int
			outputTokens int
		}{
			{"before_work", "", 0, 0}, {"observed_usage", start, 12, 0},
			{"after_output", partial, 12, 3}, {"semantic_only", semanticOnly, 0, 0},
		} {
			for _, kind := range []struct {
				typ              string
				avoid, unhealthy bool
			}{
				{"upstream_error", true, false},
				{"api_error", true, true},
				{"permission_error", false, false},
				{"invalid_request_error", false, false},
			} {
				t.Run(path.name+"/"+stage.name+"/"+kind.typ, func(t *testing.T) {
					svc, state, account := newAnthropicFailureHealthTestService(t)
					account.Extra["anthropic_passthrough"] = path.passthrough
					// Text alone must never promote permission/request errors to
					// account failures or user avoidance.
					raw, err := json.Marshal(map[string]any{"type": "error", "error": map[string]string{
						"type": kind.typ, "message": "Upstream access forbidden, please contact administrator",
					}})
					require.NoError(t, err)
					upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{
						StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
						Body: io.NopCloser(strings.NewReader(stage.prefix + "event: error\ndata: " + string(raw) + "\n\n")),
					}}}
					svc.httpUpstream = upstream
					ctx := anthropicHealthTestContext(1)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+path.endpoint, nil).WithContext(ctx)
					body := []byte(fmt.Sprintf(`{"model":"claude-sonnet-4-5","stream":%t,"messages":[{"role":"user","content":"hello"}],"input":"hello"}`, path.stream))
					started := time.Now()
					var result *ForwardResult
					switch path.endpoint {
					case "chat/completions":
						result, err = svc.ForwardAsChatCompletions(ctx, c, account, body, nil)
					case "responses":
						result, err = svc.ForwardAsResponses(ctx, c, account, body, nil)
					default:
						parsed, parseErr := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
						require.NoError(t, parseErr)
						result, err = svc.Forward(ctx, c, account, parsed)
					}
					require.Error(t, err)
					require.Equal(t, 1, upstream.callCount)
					var failover *UpstreamFailoverError
					if stage.prefix == "" {
						require.ErrorAs(t, err, &failover, "an uncommitted error should reach internal account failover")
						require.True(t, failover.ShouldRetryNextAccount())
						require.False(t, failover.RetryableOnSameAccount)
						require.False(t, c.Writer.Written(), "do not publish an intermediate error")
					} else {
						require.False(t, errors.As(err, &failover), "observed paid work must never be replayed")
						if stage.inputTokens > 0 {
							require.NotNil(t, result)
							require.Equal(t, stage.inputTokens, result.Usage.InputTokens)
							require.Equal(t, stage.outputTokens, result.Usage.OutputTokens)
						}
					}
					require.Equal(t, kind.unhealthy, providerHealthFailure(err))
					require.Equal(t, kind.avoid, providerHealthSessionAvoidance(err))
					svc.ObserveProviderRequestHealth(ctx, c, account, nil, "original-session", started, result, err)
					if kind.avoid {
						require.Len(t, state.events, 1)
						require.True(t, state.events[0].AvoidSession)
						require.Equal(t, kind.unhealthy, state.events[0].Failed)
						for _, session := range []string{"original-session", "new-session", ""} {
							requireAnthropicHealthSelection(t, svc, 1, session, 202)
						}
					} else {
						require.Empty(t, state.events)
						requireAnthropicHealthSelection(t, svc, 1, "original-session", 201)
					}
					requireAnthropicHealthSelection(t, svc, 2, "original-session", 201)
				})
			}
		}
	}
}

func TestAnthropicUpstreamErrorAvoidanceRequiresTypedEnvelope(t *testing.T) {
	for _, raw := range []string{
		`{"type":"error","error":{"type":"permission_error","message":"upstream_error"}}`,
		`{"type":"error","error":{"type":"invalid_request_error","message":"Upstream access forbidden"}}`,
		`{"type":"message_delta","error":{"type":"upstream_error"}}`,
		`{"type":"error","message":"{\"error\":{\"type\":\"upstream_error\"}}"}`,
		`{"type":"error","error":{"type":"upstream_error"}`,
		``,
	} {
		t.Run(raw, func(t *testing.T) {
			uncommitted := newAnthropicStreamEventFailover(raw, http.StatusBadGateway)
			committed := newAnthropicStreamEventError(raw, http.StatusForbidden)
			for _, err := range []error{uncommitted, committed} {
				require.False(t, providerHealthFailure(err))
				require.False(t, providerHealthSessionAvoidance(err))
			}
		})
	}
}

func TestAnthropicGenericUpstreamErrorDoesNotAccumulateGlobalFailures(t *testing.T) {
	svc, state, account := newAnthropicFailureHealthTestService(t)
	const raw = `{"type":"error","error":{"type":"upstream_error","message":"Upstream access forbidden, please contact administrator"}}`
	for user := int64(1); user <= 4; user++ {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx := anthropicHealthTestContext(user)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
		svc.ObserveProviderRequestHealth(ctx, c, account, nil, "session", time.Now(), nil, newAnthropicStreamEventFailover(raw, http.StatusBadGateway))
		requireAnthropicHealthSelection(t, svc, user, "another-session", 202)
	}
	require.Len(t, state.events, 4)
	for _, event := range state.events {
		require.True(t, event.AvoidSession)
		require.False(t, event.Failed)
		require.False(t, event.Degraded)
	}
	requireAnthropicHealthSelection(t, svc, 5, "session", 201)
}
