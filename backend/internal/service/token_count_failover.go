package service

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Counting has no generation to replay. Keep recoverable failures private until
// the handler has visited its remaining eligible accounts. Unsupported counting
// endpoints retain their existing local-estimate/404 fallback at the caller.
func tokenCountHTTPFailover(c *gin.Context, account *Account, req *http.Request, status int, headers http.Header, body []byte) *UpstreamFailoverError {
	if c.Writer.Written() || isOpenAIContextWindowError(extractUpstreamErrorMessage(body), body) {
		return nil
	}
	if failure := upstreamModelUnavailableFailover(c, account, status, headers, body); failure != nil {
		return failure
	}
	if status != http.StatusUnauthorized && status != http.StatusPaymentRequired && status != http.StatusForbidden &&
		status != http.StatusRequestTimeout && status != http.StatusTooManyRequests && status < 500 {
		return nil
	}
	message := sanitizeUpstreamErrorMessage(strings.TrimSpace(extractUpstreamErrorMessage(body)))
	setOpsUpstreamError(c, status, message, "")
	event := tokenCountErrorEvent(account, req)
	event.UpstreamStatusCode, event.UpstreamRequestID = status, headers.Get("x-request-id")
	event.Kind, event.Message = "token_count_failover", message
	appendOpsUpstreamError(c, event)
	return &UpstreamFailoverError{StatusCode: status, ResponseHeaders: headers.Clone(), ResponseBody: append([]byte(nil), body...)}
}

func tokenCountTransportFailure(ctx context.Context, c *gin.Context, account *Account, req *http.Request, cause error) error {
	if ctx.Err() != nil || c.Writer.Written() {
		return cause
	}
	message := sanitizeUpstreamErrorMessage(cause.Error())
	setOpsUpstreamError(c, 0, message, "")
	event := tokenCountErrorEvent(account, req)
	event.Kind, event.Message = "token_count_transport_error", message
	appendOpsUpstreamError(c, event)
	return &UpstreamFailoverError{StatusCode: http.StatusBadGateway, ResponseBody: gatewayTransportFailoverBody}
}

func tokenCountErrorEvent(account *Account, req *http.Request) OpsUpstreamErrorEvent {
	event := OpsUpstreamErrorEvent{
		ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
		Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
		Passthrough: account.IsAnthropicAPIKeyPassthroughEnabled(),
	}
	if req != nil && req.URL != nil {
		endpoint := *req.URL
		endpoint.User = nil
		event.UpstreamURL = safeUpstreamURL(endpoint.String())
	}
	return event
}
