package service

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Only an explicit image-endpoint error is evidence that no image was produced.
// Do not classify prose, quoted JSON, prompt echoes, or content-policy refusals.
func isOpenAIImagesTextReply(body []byte) bool {
	if !gjson.ValidBytes(body) {
		return false
	}
	err := gjson.GetBytes(body, "error")
	return err.IsObject() && strings.EqualFold(strings.TrimSpace(err.Get("code").String()), "upstream_text_reply") &&
		!isOpenAIImagesContentPolicyRefusal(err.Get("message").String())
}

func openAIImagesTextReplyFailover(c *gin.Context, account *Account, resp *http.Response, body []byte, upstreamURL string) *UpstreamFailoverError {
	if account == nil || resp == nil || resp.StatusCode < 400 || resp.StatusCode > 599 || !isOpenAIImagesTextReply(body) {
		return nil
	}
	const message = "Upstream returned text instead of generating an image"
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
		ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
		Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
		UpstreamStatusCode: resp.StatusCode, UpstreamRequestID: resp.Header.Get("x-request-id"),
		UpstreamURL: safeUpstreamURL(upstreamURL), Kind: "failover", Message: message,
	})
	// No same-account retry or persistent account/model cooldown: this turn did
	// not produce an image, but that does not establish a lasting capability loss.
	return &UpstreamFailoverError{
		StatusCode: http.StatusBadGateway, ResponseHeaders: resp.Header.Clone(),
		ResponseBody: []byte(`{"error":{"type":"upstream_error","code":"upstream_text_reply","message":"Upstream returned text instead of generating an image"}}`),
		Scope:        GatewayFailureScopeAccount, Reason: "openai_images_text_reply", NextAccountAction: NextAccountRetry,
	}
}
