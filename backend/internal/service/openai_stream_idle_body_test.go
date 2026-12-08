package service

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIResponsesPassthroughIdleTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, prefix string
	}{
		{"before_output", ""},
		{"after_output", "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pr, pw := io.Pipe()
			t.Cleanup(func() { _ = pw.Close() })
			if tc.prefix != "" {
				go func() { _, _ = io.WriteString(pw, tc.prefix) }()
			}
			body := &openAIStreamIdleBody{ReadCloser: pr, timeout: 30 * time.Millisecond, abort: func() { _ = pr.Close() }}
			t.Cleanup(func() { _ = body.Close() })
			resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
			_, err := (&OpenAIGatewayService{}).handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "gpt-5.1", "gpt-5.1")
			require.Error(t, err)
			var failover *UpstreamFailoverError
			if tc.prefix == "" {
				require.ErrorAs(t, err, &failover)
				require.True(t, failover.ShouldRetryNextAccount())
				require.Empty(t, w.Body.String())
				return
			}
			require.False(t, errors.As(err, &failover))
			require.True(t, providerHealthSessionAvoidance(err))
			require.Contains(t, w.Body.String(), `"delta":"partial"`)
			require.Contains(t, w.Body.String(), `"code":"stream_timeout"`)
			require.True(t, IsResponseCommitted(c))
		})
	}
}
