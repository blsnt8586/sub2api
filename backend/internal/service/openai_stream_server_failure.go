package service

import (
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
)

// isOpenAIStreamServerFailure recognizes positive server/timeout signals inside
// HTTP-200 SSE errors. A generic semantic fallback to 502 is not evidence: it
// also covers unknown client errors. Only inspect the actual error envelope,
// never request echoes or JSON quoted in its message.
func isOpenAIStreamServerFailure(payload []byte) bool {
	if !gjson.ValidBytes(payload) {
		return false
	}
	root := gjson.ParseBytes(payload)
	if !root.IsObject() {
		return false
	}
	err := root.Get("response.error")
	if !err.IsObject() {
		err = root.Get("error")
	}
	if !err.IsObject() {
		if root.Get("type").String() != "error" {
			return false
		}
		err = root
	}
	code := strings.ToLower(strings.TrimSpace(err.Get("code").String()))
	errType := strings.ToLower(strings.TrimSpace(err.Get("type").String()))
	// Explicit request/policy failures must not become retryable merely because
	// an intermediary also attached a server status or generic server code.
	for _, marker := range []string{"invalid_request", "invalid_argument", "validation", "context_length", "context_window", "policy", "safety", "content_filter"} {
		if strings.Contains(code, marker) || strings.Contains(errType, marker) {
			return false
		}
	}
	status := openAIStreamDeclaredStatus(payload)
	if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		return false
	}
	if status >= http.StatusInternalServerError && status <= 599 {
		return true
	}
	for _, signal := range []string{code, errType} {
		switch signal {
		case "server_error", "internal_error", "internal_server_error", "upstream_error",
			"service_unavailable", "service_unavailable_error", "upstream_timeout",
			"stream_timeout", "gateway_timeout", "timeout_error",
			OpenAIUpstreamStreamReadErrorCode, OpenAIUpstreamHTTP2StreamErrorCode, OpenAIUpstreamStreamTruncatedCode:
			return true
		}
	}
	return false
}

func isOpenAIGatewayQueueCapacityError(payload []byte) bool {
	switch openAIStreamFailedEventErrorCode(payload) {
	case "gateway_queue_full", "gateway_concurrency_limit":
		return true
	default:
		return false
	}
}
