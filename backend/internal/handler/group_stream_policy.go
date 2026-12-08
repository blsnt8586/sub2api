package handler

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const groupRequiresStreamMessage = "This group only accepts streaming requests. Set stream to true."

func rejectGroupNonStreamingJSON(c *gin.Context, apiKey *service.APIKey, body []byte, writeError func(*gin.Context, int, string, string)) bool {
	if apiKey.Group == nil || !apiKey.Group.RequireStream {
		return false
	}
	if hasExplicitStreamingRequest(body) {
		return false
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalPolicyDenied)
	writeError(c, http.StatusBadRequest, "invalid_request_error", groupRequiresStreamMessage)
	return true
}

// An exact, boolean stream:true is required. Forwarding paths that use encoding/json
// may read a later duplicate or a case variant, so all such fields must agree.
func hasExplicitStreamingRequest(body []byte) bool {
	if gjson.GetBytes(body, "stream").Type != gjson.True {
		return false
	}
	valid := true
	gjson.ParseBytes(body).ForEach(func(key, value gjson.Result) bool {
		if strings.EqualFold(key.String(), "stream") && value.Type != gjson.True {
			valid = false
			return false
		}
		return true
	})
	return valid
}
