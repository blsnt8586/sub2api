//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func allChannelModelSSEMultiline(raw string, wrapped bool) string {
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, []byte(raw), "", "  "); err != nil {
		return allChannelModelSSE(raw, wrapped)
	}
	if wrapped {
		raw = `{"response":` + formatted.String() + `}`
	} else {
		raw = formatted.String()
	}
	var frame strings.Builder
	for _, line := range strings.Split(raw, "\n") {
		frame.WriteString("data: ")
		frame.WriteString(line)
		frame.WriteByte('\n')
	}
	frame.WriteByte('\n')
	return frame.String()
}

func allChannelModelSSE(raw string, wrapped bool) string {
	if wrapped {
		raw = `{"response":` + raw + `}`
	}
	return "data: " + raw + "\n\n"
}

func TestAllChannelModelStream_AntigravityInitialModelRejection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range allChannelModelForwardPaths() {
		if !strings.HasPrefix(path.channel, "antigravity") {
			continue
		}
		for _, stream := range []bool{false, true} {
			if path.channel == "antigravity_upstream" && !stream {
				continue // This path returns JSON, not an upstream SSE collector.
			}
			for _, body := range []string{
				`{"error":{"code":"model_not_found","message":"Unknown model"}}`,
				`{"error":{"code":404,"status":"NOT_FOUND","message":"models/gemini-missing is not found for API version v1beta"}}`,
				`{"error":{"code":503,"status":"UNAVAILABLE","message":"Model is not supported"}}`,
			} {
				t.Run(fmt.Sprintf("%s/stream=%v/%s", path.name, stream, body), func(t *testing.T) {
					f := newAllChannelModelForwardFixture(t, path, http.StatusOK, "", stream)
					payload := allChannelModelSSEMultiline(body, path.channel == "antigravity")
					if path.channel == "antigravity_upstream" {
						payload = "event: error\n" + payload
					}
					f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
					f.upstream.responses[0].Body = io.NopCloser(strings.NewReader(payload))
					result, err := f.forward()
					var failure *UpstreamFailoverError
					require.ErrorAs(t, err, &failure)
					require.Equal(t, UpstreamModelUnavailableReason, failure.Reason)
					require.Equal(t, GatewayFailureScopeModel, failure.Scope)
					require.False(t, failure.RetryableOnSameAccount)
					require.False(t, failure.ShouldReportAccountScheduleFailure())
					require.Nil(t, result, "failover must not submit partial billing")
					require.False(t, f.context.Writer.Written())
					require.Empty(t, f.recorder.Body.String())
					require.Equal(t, 1, f.upstream.callCount)
					f.requireNoAccountPenalty(t)
				})
			}
		}
	}
}

func TestAllChannelModelStream_AntigravityNeverReplaysObservedWork(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range allChannelModelForwardPaths() {
		if !strings.HasPrefix(path.channel, "antigravity") {
			continue
		}
		for _, stream := range []bool{false, true} {
			if path.channel == "antigravity_upstream" && !stream {
				continue
			}
			for _, work := range []struct {
				name, body string
				usage      ClaudeUsage
			}{
				{"usage", `{"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":3}}`, ClaudeUsage{InputTokens: 8, OutputTokens: 3}},
				{"cache", `{"usageMetadata":{"cachedContentTokenCount":4}}`, ClaudeUsage{CacheReadInputTokens: 4}},
				{"image_usage", `{"usageMetadata":{"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":5}]}}`, ClaudeUsage{ImageOutputTokens: 5}},
				{"text", `{"candidates":[{"content":{"role":"model","parts":[{"text":"already generated"}]}}]}`, ClaudeUsage{}},
				{"tool", `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"lookup","args":{"key":"value"}}}]}}]}`, ClaudeUsage{}},
			} {
				for _, sameFrame := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/stream=%v/%s/same_frame=%v", path.name, stream, work.name, sameFrame), func(t *testing.T) {
						f := newAllChannelModelForwardFixture(t, path, http.StatusOK, "", stream)
						errorBody := `{"error":{"code":"model_not_found","message":"Unknown model"}}`
						workBody := work.body
						if path.channel == "antigravity_upstream" {
							if work.name == "usage" {
								workBody = `{"type":"message_delta","usage":{"input_tokens":8,"output_tokens":3}}`
							}
							if work.name == "cache" {
								workBody = `{"type":"message_delta","usage":{"cache_read_input_tokens":4}}`
							}
							if work.name == "image_usage" {
								return
							} // Native Anthropic has no Gemini image token metadata.
							if work.name == "text" {
								workBody = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"already generated"}}`
							}
							if work.name == "tool" {
								workBody = `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"tool_1","name":"lookup","input":{}}}`
							}
							if sameFrame && (work.name == "text" || work.name == "tool") {
								return
							}
						}
						payload := allChannelModelSSE(workBody, path.channel == "antigravity") + allChannelModelSSE(errorBody, path.channel == "antigravity")
						if sameFrame {
							errorBody = strings.TrimSuffix(errorBody, "}") + "," + strings.TrimPrefix(workBody, "{")
							payload = allChannelModelSSE(errorBody, path.channel == "antigravity")
						}
						f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
						f.upstream.responses[0].Body = io.NopCloser(strings.NewReader(payload))
						result, err := f.forward()
						require.Error(t, err)
						var failure *UpstreamFailoverError
						require.False(t, errors.As(err, &failure), "observed work must never change account")
						require.NotNil(t, result, "partial billing evidence must survive the adapter")
						require.Equal(t, work.usage.InputTokens, result.Usage.InputTokens)
						require.Equal(t, work.usage.OutputTokens, result.Usage.OutputTokens)
						require.Equal(t, work.usage.CacheReadInputTokens, result.Usage.CacheReadInputTokens)
						require.Equal(t, work.usage.ImageOutputTokens, result.Usage.ImageOutputTokens)
						require.NotContains(t, f.recorder.Body.String(), "event: response.completed")
						require.Equal(t, 1, f.upstream.callCount)
						f.requireNoAccountPenalty(t)
					})
				}
			}
		}
	}
}

func TestAllChannelModelStream_GeminiChatCompletions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, prefix := range []struct {
		name, body    string
		input, output int
	}{
		{"none", "", 0, 0},
		{"usage", `{"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":3}}`, 8, 3},
		{"text", `{"candidates":[{"content":{"role":"model","parts":[{"text":"already generated"}]}}]}`, 0, 0},
		{"tool", `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"lookup","args":{}}}]}}]}`, 0, 0},
	} {
		for _, code := range []string{`"model_not_found"`, "404", "503"} {
			t.Run(prefix.name+"/"+code, func(t *testing.T) {
				payload := allChannelModelSSE(fmt.Sprintf(`{"error":{"code":%s,"message":"Model is not supported"}}`, code), false)
				if prefix.body != "" {
					payload = allChannelModelSSE(prefix.body, false) + payload
				}
				f := newNativeModelFailoverFixture(t, "gemini_cc", http.StatusOK, payload, true)
				f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
				err := f.forward()
				var failure *UpstreamFailoverError
				if prefix.body == "" {
					require.ErrorAs(t, err, &failure)
					require.Equal(t, UpstreamModelUnavailableReason, failure.Reason)
					require.Nil(t, f.geminiResult)
					require.False(t, f.context.Writer.Written())
					require.Empty(t, f.recorder.Body.String())
				} else {
					require.Error(t, err)
					require.False(t, errors.As(err, &failure))
					require.NotNil(t, f.geminiResult)
					require.Equal(t, prefix.input, f.geminiResult.Usage.InputTokens)
					require.Equal(t, prefix.output, f.geminiResult.Usage.OutputTokens)
					require.NotContains(t, f.recorder.Body.String(), "[DONE]")
				}
				require.Equal(t, 1, f.upstream.callCount)
				f.requireNoAccountPenalty(t)
			})
		}
	}
}

func TestAllChannelModelStream_GeminiCollectorKeepsModelReason(t *testing.T) {
	for _, managed := range []bool{false, true} {
		t.Run(fmt.Sprint(managed), func(t *testing.T) {
			f := newNativeModelFailoverFixture(t, "gemini_cc", http.StatusOK, "")
			ctx := WithProviderRequestHealth(context.Background())
			if managed {
				providerID := int64(1)
				require.True(t, UsesProviderAccountFailover(ctx, &Account{ProviderID: &providerID}))
			}
			f.context.Request = f.context.Request.WithContext(ctx)
			failure := NewUpstreamModelUnavailableFailoverError(http.StatusNotFound, nil, []byte(`{"error":{"code":"model_not_found"}}`))
			var actual *UpstreamFailoverError
			require.ErrorAs(t, geminiStreamReadFailure(f.context, &ClaudeUsage{}, false, failure), &actual)
			require.Same(t, failure, actual)
			committed := &upstreamStreamReadError{cause: errors.New("semantic output was observed in the error frame")}
			require.Same(t, committed, geminiStreamReadFailure(f.context, &ClaudeUsage{}, false, committed))
		})
	}
}

func TestAllChannelModelStream_MultilineJSONSuccessIsNotDropped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const geminiResponse = `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":3,"totalTokenCount":11}}`

	t.Run("Gemini Chat Completions", func(t *testing.T) {
		f := newNativeModelFailoverFixture(t, "gemini_cc", http.StatusOK, "", true)
		f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
		f.upstream.responses[0].Body = io.NopCloser(strings.NewReader(allChannelModelSSEMultiline(geminiResponse, false) + allChannelModelSSE(`[DONE]`, false)))
		err := f.forward()
		require.NoError(t, err)
		require.NotNil(t, f.geminiResult)
		require.Equal(t, 8, f.geminiResult.Usage.InputTokens)
		require.Equal(t, 3, f.geminiResult.Usage.OutputTokens)
		require.Contains(t, f.recorder.Body.String(), "ok")
	})

	t.Run("Antigravity Gemini native", func(t *testing.T) {
		path := allChannelModelForwardPath{name: "antigravity/ForwardGemini", channel: "antigravity", protocol: "native"}
		f := newAllChannelModelForwardFixture(t, path, http.StatusOK, "", true)
		f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
		f.upstream.responses[0].Body = io.NopCloser(strings.NewReader(allChannelModelSSEMultiline(geminiResponse, true)))
		result, err := f.forward()
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, 8, result.Usage.InputTokens)
		require.Equal(t, 3, result.Usage.OutputTokens)
		require.Contains(t, f.recorder.Body.String(), "ok")
	})
}

func TestAllChannelModelStream_MultilineOrdinaryErrorDoesNotRotate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const ordinaryError = `{"error":{"code":"INVALID_ARGUMENT","message":"Invalid tool schema; request mentioned an unknown model"}}`
	f := newNativeModelFailoverFixture(t, "gemini_cc", http.StatusOK, "", true)
	f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
	f.upstream.responses[0].Body = io.NopCloser(strings.NewReader(allChannelModelSSEMultiline(ordinaryError, false)))
	err := f.forward()
	var failure *UpstreamFailoverError
	require.False(t, errors.As(err, &failure))
	require.Equal(t, 1, f.upstream.callCount)
	f.requireNoAccountPenalty(t)
}

func TestAllChannelModelStream_AntigravityPassthroughErrorEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	path := allChannelModelForwardPath{name: "antigravity/ForwardUpstream", channel: "antigravity_upstream", protocol: "messages"}

	t.Run("multiline model error rotates before downstream commit", func(t *testing.T) {
		const modelError = `{"error":{"code":"model_not_found","message":"Unknown model"}}`
		f := newAllChannelModelForwardFixture(t, path, http.StatusOK, "", true)
		f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
		frame := "event: error\n" + allChannelModelSSEMultiline(modelError, false)
		f.upstream.responses[0].Body = io.NopCloser(strings.NewReader(frame))
		result, err := f.forward()
		var failure *UpstreamFailoverError
		require.ErrorAs(t, err, &failure)
		require.Equal(t, UpstreamModelUnavailableReason, failure.Reason)
		require.Nil(t, result)
		require.False(t, f.context.Writer.Written())
		require.Empty(t, f.recorder.Body.String())
		require.Equal(t, 1, f.upstream.callCount)
		f.requireNoAccountPenalty(t)
	})

	t.Run("ordinary error frame is preserved", func(t *testing.T) {
		const ordinaryError = `{"error":{"type":"invalid_request_error","message":"Invalid tool schema"}}`
		f := newAllChannelModelForwardFixture(t, path, http.StatusOK, "", true)
		f.upstream.responses[0].Header.Set("Content-Type", "text/event-stream")
		frame := "event: error\n" + allChannelModelSSEMultiline(ordinaryError, false)
		f.upstream.responses[0].Body = io.NopCloser(strings.NewReader(frame))
		_, err := f.forward()
		var failure *UpstreamFailoverError
		require.False(t, errors.As(err, &failure))
		require.Equal(t, 1, f.upstream.callCount)
		require.Equal(t, frame, f.recorder.Body.String(), "non-model SSE errors must remain byte-for-byte framed")
		f.requireNoAccountPenalty(t)
	})
}
