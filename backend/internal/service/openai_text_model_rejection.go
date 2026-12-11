package service

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Once a tool, image, unknown output item or terminal is seen, a second attempt
// could repeat work, not just text. Never enable the exception again that turn.
func openAITextReplayEvent(event string, data []byte) bool {
	if openAIStreamEventIsMetadata(event) || event == "ping" || event == "pong" {
		return true
	}
	switch event {
	case "response.output_item.added", "response.output_item.done":
		typ := gjson.GetBytes(data, "item.type").String()
		return typ == "message" || typ == "reasoning"
	case "response.content_part.added", "response.content_part.done":
		return gjson.GetBytes(data, "part.type").String() == "output_text"
	default:
		return strings.HasPrefix(event, "response.output_text.") || strings.HasPrefix(event, "response.reasoning_text.") || strings.HasPrefix(event, "response.reasoning_summary_")
	}
}

// A machine-readable model rejection is the exception, not an arbitrary stream
// failure. If the terminal reports usage or an action, retain normal accounting.
func (s *OpenAIGatewayService) textModelRejectionRetry(c *gin.Context, account *Account, passthrough bool, requestID string, data []byte, message, model string, headers http.Header) *UpstreamFailoverError {
	code := openAIStreamFailedEventErrorCode(data)
	if code != "model_not_found" && code != "model_not_supported" {
		return nil
	}
	if _, ok := openAIStreamModelUnavailableBody(data); !ok {
		return nil
	}
	for _, item := range gjson.GetBytes(data, "response.output").Array() {
		typ := item.Get("type").String()
		if typ != "message" && typ != "reasoning" {
			return nil
		}
	}
	f := s.newOpenAIStreamFailoverErrorWithModel(c, account, passthrough, requestID, data, message, model, headers)
	f.ReplayAfterModelRejection = true
	return f
}
