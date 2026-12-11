package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAITextModelRejectionAfterWrite(t *testing.T) {
	const text = `{"type":"response.output_text.delta","delta":"first account"}`
	const tool = `{"type":"response.output_item.added","item":{"type":"function_call","arguments":"{}"}}`
	const reject = `{"type":"error","error":{"code":"model_not_found","subreason":"model_not_in_accessible_catalog","message":"The requested model is not supported."},"status":400}`
	const failed = `{"type":"response.failed","response":{"error":{"code":"model_not_supported","message":"Unsupported model"}}}`
	const billed = `{"type":"response.failed","response":{"usage":{"input_tokens":10},"error":{"code":"model_not_supported","message":"Unsupported model"}}}`
	for _, tc := range []struct {
		name            string
		optIn           bool
		first, terminal string
		retry           bool
	}{
		{"incident", true, text, reject, true},
		{"failed", true, text, failed, true},
		{"unbound_opt_in_required", false, text, reject, false},
		{"tool", true, tool, reject, false},
		{"observed_usage", true, text, billed, false},
		{"generic_error", true, text, `{"type":"error","error":{"code":"invalid_request_error","message":"invalid field"}}`, false},
	} {
		for _, path := range []string{"native", "passthrough"} {
			t.Run(tc.name+"/"+path, func(t *testing.T) {
				svc := newKeepaliveForwardService(0)
				c, rec := newKeepaliveForwardContext()
				ctx := context.Background()
				if tc.optIn {
					EnableGroupTextReplay(c)
				}
				forward := func(id int64, frames ...string) error {
					var stream strings.Builder
					for _, f := range frames {
						if strings.HasPrefix(f, `{"type":"response.failed"`) {
							_, _ = stream.WriteString("event: response.failed\n")
						}
						_, _ = stream.WriteString("data: " + f + "\n\n")
					}
					resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(stream.String()))}
					if path == "passthrough" {
						_, err := svc.handleStreamingResponsePassthrough(ctx, resp, c, &Account{ID: id, Platform: PlatformOpenAI}, time.Now(), "model", "model")
						return err
					}
					_, err := svc.handleStreamingResponse(ctx, resp, c, &Account{ID: id, Platform: PlatformOpenAI}, time.Now(), "model", "model")
					return err
				}
				err := forward(532, tc.first, tc.terminal)
				require.Error(t, err)
				var f *UpstreamFailoverError
				require.Equal(t, tc.retry, errors.As(err, &f))
				if !tc.retry {
					return
				}
				require.True(t, f.ReplayAfterModelRejection)
				require.Equal(t, OpenAIModelUnavailableReason, f.Reason)
				require.True(t, f.ShouldRetryNextAccount())
				require.False(t, f.RetryableOnSameAccount)
				require.False(t, f.ShouldReportAccountScheduleFailure())
				require.Contains(t, rec.Body.String(), "first account")
				require.NotContains(t, rec.Body.String(), "model_not_")
				require.NotContains(t, rec.Body.String(), "event: response.failed")
				require.NoError(t, forward(458, `{"type":"response.output_text.delta","delta":"second account"}`, `{"type":"response.completed","response":{"id":"resp_two","usage":{"output_tokens":2}}}`))
				require.Contains(t, rec.Body.String(), "second account")
				require.Contains(t, rec.Body.String(), "response.completed")
			})
		}
	}
}
