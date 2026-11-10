package service

import (
	"context"
	"errors"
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

func TestOpenAIStreamReadDiagnosticsPreserveReplayBoundaryAndAttribution(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, output := range []string{"metadata", "text", "tool"} {
			t.Run(output+map[bool]string{false: "/native", true: "/passthrough"}[passthrough], func(t *testing.T) {
				core, logs := observer.New(zap.WarnLevel)
				ctx := logger.IntoContext(context.Background(), zap.New(core))
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
				data := `{"type":"response.created","response":{"id":"resp"}}`
				if output == "text" {
					data = `{"type":"response.output_text.delta","delta":"private-text"}`
				} else if output == "tool" {
					data = `{"type":"response.function_call_arguments.delta","delta":"private-arguments"}`
				}
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"X-Request-Id": {"upstream-read-id"}}, Body: &openAIStreamReadThenErrorCloser{
					reader: strings.NewReader("data: " + data + "\n\n"), err: io.ErrUnexpectedEOF}}
				defer resp.Body.Close()
				svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}}
				account := &Account{ID: 513, Platform: PlatformGrok, Type: AccountTypeAPIKey}
				var err error
				if passthrough {
					_, err = svc.handleStreamingResponsePassthrough(ctx, resp, c, account, time.Now(), "model", "model")
				} else {
					_, err = svc.handleStreamingResponse(ctx, resp, c, account, time.Now(), "model", "model")
				}
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.Equal(t, output == "metadata", errors.As(err, &failover))
				entries := logs.FilterMessage("openai.stream_read_failure").All()
				require.Len(t, entries, 1)
				fields := entries[0].ContextMap()
				require.Equal(t, output == "metadata", fields["can_failover"])
				require.Equal(t, output != "metadata", fields["semantic_output_seen"])
				require.Equal(t, output != "metadata", fields["visible_output_seen"])
				require.NotContains(t, entries[0].Message, "private")
				raw, ok := c.Get(OpsUpstreamErrorsKey)
				require.True(t, ok)
				events := raw.([]*OpsUpstreamErrorEvent)
				require.Len(t, events, 1, "record exactly one upstream event before or after output")
				require.Equal(t, int64(513), events[0].AccountID)
				require.Equal(t, "upstream-read-id", events[0].UpstreamRequestID)
				if output == "metadata" {
					require.Equal(t, "failover", events[0].Kind)
					require.Empty(t, rec.Body.String())
				} else {
					require.Equal(t, "stream_read_error", events[0].Kind)
					require.Contains(t, rec.Body.String(), data)
				}
			})
		}
	}
}
