//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// The upstream reset retry must not reopen the same managed account's attempt.
// Before work begins the handler owns rotation; observed usage forbids replay.
func TestUpstreamSyncManagedConnectionResetUsesProviderFailover(t *testing.T) {
	for _, phase := range []string{"headers", "empty_stream", "observed_usage"} {
		t.Run(phase, func(t *testing.T) {
			upstream := &openAIResetRetryUpstream{}
			if phase == "headers" {
				upstream.errors = []error{syscall.ECONNRESET}
			} else {
				preamble := ""
				if phase == "observed_usage" {
					preamble = "data: {\"type\":\"response.in_progress\",\"response\":{\"usage\":{\"input_tokens\":12,\"output_tokens\":1}}}\n\n"
				}
				upstream.responses = []*http.Response{openAIResetRetryStreamResponse("managed-reset", &openAIStreamReadThenErrorCloser{
					reader: strings.NewReader(preamble), err: io.ErrUnexpectedEOF,
				})}
			}
			ctx := WithProviderRequestHealth(context.Background())
			c, rec, body, svc := newOpenAIResetRetryForward(t, upstream, ctx)
			account := newOpenAIResetRetryAccount()
			providerID := int64(18)
			account.ProviderID = &providerID
			result, err := svc.Forward(ctx, c, account, body)
			require.Error(t, err)
			require.Len(t, upstream.requests, 1, "managed attempts rotate through the handler instead of retrying the same account")
			var failover *UpstreamFailoverError
			if phase == "observed_usage" {
				require.False(t, errors.As(err, &failover), "paid usage must prevent replay")
				require.NotNil(t, result)
				require.Equal(t, 12, result.Usage.InputTokens)
				require.Equal(t, 1, result.Usage.OutputTokens)
			} else {
				require.ErrorAs(t, err, &failover)
				require.Equal(t, http.StatusBadGateway, failover.StatusCode)
				require.Empty(t, rec.Body.String(), "internal failures must remain private before output")
			}
		})
	}
}

func TestUpstreamSyncGeminiVertexReadErrorRetainsFailoverBoundary(t *testing.T) {
	body := []byte(`{"model":"gemini-3-flash-preview","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	for _, observedUsage := range []bool{false, true} {
		name, prefix := "before_output", ""
		if observedUsage {
			name, prefix = "after_usage", geminiAbortUsageChunk
		}
		t.Run(name, func(t *testing.T) {
			svc, c, rec := newGeminiAbortingStreamService(t, "/v1/messages", body, prefix, false)
			ctx := WithProviderRequestHealth(c.Request.Context())
			c.Request = c.Request.WithContext(ctx)
			account := geminiVertexAPIKeyTestAccount("")
			providerID := int64(18)
			account.ProviderID = &providerID
			result, err := svc.Forward(ctx, c, account, body)
			require.Error(t, err)
			var failover *UpstreamFailoverError
			if observedUsage {
				require.ErrorIs(t, err, io.ErrUnexpectedEOF)
				require.False(t, errors.As(err, &failover), "paid output must prevent replay")
				require.NotNil(t, result)
				require.Equal(t, 10, result.Usage.InputTokens)
				require.Equal(t, 2, result.Usage.OutputTokens)
				require.True(t, providerHealthFailure(err), "interrupted work must still reach account health")
			} else {
				require.ErrorAs(t, err, &failover)
				require.True(t, failover.ShouldRetryNextAccount())
				require.Empty(t, rec.Body.String(), "internal recovery must not expose the failed attempt")
				require.False(t, c.Writer.Written())
			}
		})
	}
}
