package service

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Opt in only at a group text-generation entry point that owns reselection.
// Pure service callers, media jobs, bound caches and continuation IDs stay out.
const groupTextReplayKey = "gateway.group_text_model_rejection_replay"

func EnableGroupTextReplay(c *gin.Context) { c.Set(groupTextReplayKey, true) }
func groupTextReplayEnabled(c *gin.Context) bool {
	return c != nil && c.Request != nil && c.Request.Context().Err() == nil && c.GetBool(groupTextReplayKey)
}
func (e *UpstreamFailoverError) AllowsModelReplayAfterWrite() bool {
	return e != nil && e.ReplayAfterModelRejection && e.Reason == UpstreamModelUnavailableReason
}

func upstreamServerFailure(status int) bool { return status >= 500 && status <= 599 }

func anthropicTextFrame(data string) bool {
	switch gjson.Get(data, "type").String() {
	case "ping", "content_block_stop":
		return true
	case "message_start":
		return len(gjson.Get(data, "message.content").Array()) == 0
	case "content_block_start":
		switch gjson.Get(data, "content_block.type").String() {
		case "text", "thinking", "redacted_thinking":
			return true
		}
	case "content_block_delta":
		switch gjson.Get(data, "delta.type").String() {
		case "text_delta", "thinking_delta", "signature_delta":
			return true
		}
	}
	return false
}

func anthropicTextModelRetry(c *gin.Context, allowed bool, raw string, usage *ClaudeUsage) *UpstreamFailoverError {
	if !allowed || !groupTextReplayEnabled(c) || usage.hasObservedTokens() || gjson.Get(raw, "usage").Exists() || gjson.Get(raw, "message.usage").Exists() || !IsUpstreamModelUnavailableError(&Account{Platform: PlatformAnthropic}, http.StatusBadRequest, []byte(raw)) {
		return nil
	}
	f := NewUpstreamModelUnavailableFailoverError(http.StatusBadRequest, nil, []byte(raw))
	f.ReplayAfterModelRejection = true
	return f
}

// Only Gemini text/thought parts may be replayed, never functionCall,
// executableCode, inlineData, a finish reason, or an unrecognised part.
func geminiNonTextOutput(body []byte) bool {
	for _, cand := range gjson.GetBytes(body, "candidates").Array() {
		if cand.Get("finishReason").String() != "" {
			return true
		}
		for _, p := range cand.Get("content.parts").Array() {
			if !p.IsObject() || p.Get("text").Type != gjson.String {
				return true
			}
			safe := true
			p.ForEach(func(k, v gjson.Result) bool {
				switch k.Str {
				case "text", "thought", "thoughtSignature":
				default:
					safe = false
				}
				return safe
			})
			if !safe {
				return true
			}
		}
	}
	return false
}

func MovableResponsesText(c *gin.Context, body []byte) bool {
	return strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String()) == "" && !gjson.GetBytes(body, "conversation").Exists() && !IsOpenAIResponsesCompactPath(c)
}

func rawChatTextFrame(payload string) bool {
	choices := gjson.Get(payload, "choices")
	if !choices.IsArray() {
		return false
	}
	for _, ch := range choices.Array() {
		if ch.Get("finish_reason").String() != "" {
			return false
		}
		delta := ch.Get("delta")
		if !delta.IsObject() {
			return false
		}
		safe := true
		delta.ForEach(func(k, v gjson.Result) bool {
			switch k.Str {
			case "role", "content", "reasoning", "reasoning_content":
				safe = v.Type == gjson.String || v.Type == gjson.Null
			default:
				safe = false
			}
			return safe
		})
		if !safe {
			return false
		}
	}
	return true
}
