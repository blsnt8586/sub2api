//go:build unit

package service

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGroupTextUpstreamServerFailures(t *testing.T) {
	o := &OpenAIGatewayService{}
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	for _, code := range []int{500, 502, 503, 504} {
		require.True(t, (&GatewayService{}).shouldFailoverUpstreamError(code))
		require.True(t, (&GeminiMessagesCompatService{}).shouldFailoverGeminiUpstreamError(code))
		require.True(t, (&AntigravityGatewayService{}).shouldFailoverUpstreamError(code))
		require.True(t, o.shouldFailoverGrokUpstreamError(code, nil))
		require.True(t, o.shouldFailoverOpenAIUpstreamResponse(a, code, "", nil))
		require.True(t, shouldFailoverOpenAIPassthroughResponse(a, code, nil))
	}
	require.False(t, shouldFailoverOpenAIPassthroughResponse(a, 503, []byte(`{"error":{"code":"cyber_policy"}}`)))
}
func TestGroupTextGeminiRejectionAfterOutput(t *testing.T) {
	const text = `{"candidates":[{"content":{"parts":[{"text":"partial"}]}}]}`
	const tool = `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"write"}}]}}]}`
	const reject = `{"error":{"code":404,"status":"NOT_FOUND","message":"Model test is not supported"}}`
	const unavailable = `{"error":{"code":503,"status":"UNAVAILABLE","message":"temporarily unavailable"}}`
	for _, tc := range []struct {
		name, first, last string
		want              bool
	}{{"text", text, reject, true}, {"tool", tool, reject, false}, {"usage", `{"usageMetadata":{"promptTokenCount":3}}`, reject, false}, {"503_after_text", text, unavailable, false}, {"503_before_output", "", unavailable, true}} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := newOpenAIUpstreamErrorTestContext(t)
			EnableGroupTextReplay(c)
			s := &GeminiMessagesCompatService{}
			data := ""
			if tc.first != "" {
				data = "data: " + tc.first + "\n\n"
			}
			data += "event: error\ndata: " + tc.last + "\n\n"
			resp := &http.Response{Body: io.NopCloser(strings.NewReader(data)), StatusCode: 200, Header: make(http.Header)}
			_, err := s.handleNativeStreamingResponse(c, resp, time.Now(), false, &Account{Platform: PlatformGemini}, "")
			var f *UpstreamFailoverError
			if tc.want {
				require.ErrorAs(t, err, &f)
				require.True(t, f.ShouldRetryNextAccount())
				require.NotContains(t, rec.Body.String(), tc.last)
				require.NotContains(t, rec.Body.String(), "event: error")
				if tc.first == text {
					require.Contains(t, rec.Body.String(), "partial")
					require.True(t, f.AllowsModelReplayAfterWrite())
				}
			} else {
				require.NotErrorAs(t, err, &f)
			}
		})
	}
}
func TestGroupTextAnthropicNativeRejection(t *testing.T) {
	const first = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"partial"}}`
	const rejected = `{"type":"error","error":{"type":"not_found_error","message":"model: test"}}`
	c, rec := newOpenAIUpstreamErrorTestContext(t)
	EnableGroupTextReplay(c)
	s := &GatewayService{cfg: newKeepaliveForwardService(0).cfg}
	resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("event: content_block_delta\ndata: " + first + "\n\nevent: error\ndata: " + rejected + "\n\n"))}
	_, err := s.handleStreamingResponse(c.Request.Context(), resp, c, &Account{ID: 1, Platform: PlatformAnthropic}, time.Now(), "a", "a", false)
	var f *UpstreamFailoverError
	require.ErrorAs(t, err, &f)
	require.True(t, f.AllowsModelReplayAfterWrite())
	require.Contains(t, rec.Body.String(), "partial")
	require.NotContains(t, rec.Body.String(), "not_found_error")
	require.False(t, anthropicTextFrame(`{"type":"content_block_start","content_block":{"type":"tool_use"}}`))
}
func TestGroupRawChatStreamModelRejection(t *testing.T) {
	c, rec := newOpenAIUpstreamErrorTestContext(t)
	EnableGroupTextReplay(c)
	s := newKeepaliveForwardService(0)
	resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\nevent: error\ndata: {\"error\":{\"code\":\"model_not_found\",\"message\":\"model not found\"}}\n\n"))}
	_, err := s.streamRawChatCompletions(c, resp, &Account{ID: 1, Platform: PlatformDeepseek}, "m", "m", "m", nil, nil, time.Now(), 0, true)
	var f *UpstreamFailoverError
	require.ErrorAs(t, err, &f)
	require.True(t, f.AllowsModelReplayAfterWrite())
	require.NotContains(t, rec.Body.String(), "event: error")
	require.NotContains(t, rec.Body.String(), "model_not_found")
	require.False(t, rawChatTextFrame(`{"choices":[{"delta":{"tool_calls":[{}]}}]}`))
}

func TestGroupTextBedrockModelExceptionAfterText(t *testing.T) {
	c, rec := newOpenAIUpstreamErrorTestContext(t)
	EnableGroupTextReplay(c)
	frames := append(bedrockChunkFrame(`{"type":"content_block_delta","delta":{"type":"text_delta","text":"partial"}}`), buildBedrockEventStreamFrame(map[string]string{":message-type": "exception", ":exception-type": "validationException"}, []byte(`{"message":"Model test is not supported"}`))...)
	resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(frames))}
	svc := &GatewayService{cfg: newKeepaliveForwardService(0).cfg}
	_, err := svc.handleBedrockStreamingResponse(c.Request.Context(), resp, c, &Account{Platform: PlatformAnthropic, Type: AccountTypeBedrock}, time.Now(), "test")
	var f *UpstreamFailoverError
	require.ErrorAs(t, err, &f)
	require.True(t, f.AllowsModelReplayAfterWrite())
	require.Contains(t, rec.Body.String(), "partial")
	require.NotContains(t, rec.Body.String(), "not supported")
}
