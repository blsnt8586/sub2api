//go:build unit

package service

import (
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

// Replay the shape of server45 #38584 with synthetic content and credentials.
func TestAnthropicRemoteStreamFailureRecoversOrMovesNextRequest(t *testing.T) {
	const partial = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_synthetic\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-sonnet-4-5\",\"usage\":{\"input_tokens\":12}}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"partial\"}}\n\n"
	for _, kind := range []string{"stream_read_error", "stream_timeout", "stream_incomplete"} {
		for _, path := range []string{"native", "passthrough", "chat/completions", "responses"} {
			for _, committed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/committed=%v", kind, path, committed), func(t *testing.T) {
					svc, state, a := newAnthropicFailureHealthTestService(t)
					a.Extra["anthropic_passthrough"] = path == "passthrough"
					prefix := ""
					if committed {
						prefix = partial
					}
					raw := fmt.Sprintf(`{"error":{"message":"upstream stream disconnected: unexpected EOF","type":%q},"type":"error"}`, kind)
					svc.httpUpstream = &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(prefix + "event: error\ndata: " + raw + "\n\n"))}}}
					ctx := anthropicHealthTestContext(1)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
					body := []byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"synthetic input"}]}`)
					var result *ForwardResult
					var err error
					started := time.Now()
					switch path {
					case "chat/completions":
						result, err = svc.ForwardAsChatCompletions(ctx, c, a, body, nil)
					case "responses":
						result, err = svc.ForwardAsResponses(ctx, c, a, []byte(`{"model":"claude-sonnet-4-5","stream":true,"input":"synthetic input"}`), nil)
					default:
						parsed, parseErr := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
						require.NoError(t, parseErr)
						result, err = svc.Forward(ctx, c, a, parsed)
					}
					require.Error(t, err)
					var failure *UpstreamFailoverError
					require.Equal(t, !committed, errors.As(err, &failure))
					if committed {
						require.NotNil(t, result)
						require.Equal(t, 12, result.Usage.InputTokens)
					} else {
						require.Equal(t, 502, failure.StatusCode)
						require.False(t, c.Writer.Written())
					}
					require.True(t, providerHealthFailure(err))
					require.True(t, providerHealthSessionAvoidance(err))
					svc.ObserveProviderRequestHealth(ctx, c, a, nil, "old-session", started, result, err)
					require.Len(t, state.events, 1)
					require.True(t, state.events[0].Failed)
					requireAnthropicHealthSelection(t, svc, 1, "new-session", 202)
					requireAnthropicHealthSelection(t, svc, 2, "new-session", 201)
					// Token-count's legacy selector must honor the same hard user exclusion.
					chosen, selectErr := svc.SelectAccountForModel(anthropicHealthTestContext(1), nil, "count-session", "claude-sonnet-4-5")
					require.NoError(t, selectErr)
					require.Equal(t, int64(202), chosen.ID)
				})
			}
		}
	}
}

func TestAnthropicRemoteFailureClassificationDoesNotTrustErrorProse(t *testing.T) {
	for _, kind := range []string{"permission_error", "invalid_request_error", "authentication_error", "custom_error"} {
		t.Run(kind, func(t *testing.T) {
			raw := fmt.Sprintf(`{"type":"error","error":{"type":%q,"message":"stream_read_error unexpected EOF please retry"}}`, kind)
			err := newAnthropicStreamEventError(raw, anthropicCompatStreamEventStatus(raw, true))
			require.False(t, providerHealthFailure(err))
			require.False(t, providerHealthSessionAvoidance(err))
		})
	}
	raw := `{"type":"error","error":{"type":"stream_read_error","code":"context_length_exceeded","scope":"request"}}`
	require.False(t, providerHealthFailure(newAnthropicStreamEventError(raw, 502)), "request scope must never count towards account-wide quarantine")
}
