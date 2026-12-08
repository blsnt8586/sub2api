package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const anthropicAccountConcurrencyReason GatewayFailureReason = "anthropic_account_concurrency_limit"
const anthropicUpstreamUserAvoidanceReason GatewayFailureReason = "anthropic_upstream_user_avoidance"

var errAnthropicStreamMissingTerminal = errors.New("stream usage incomplete: missing terminal event")

// Inspect capacity responses before either retry loop or account-wide rate-limit
// side effects. Ordinary 429 responses retain their existing retry policy.
func (s *GatewayService) anthropicAccountConcurrencyFailover(c *gin.Context, account *Account, resp *http.Response, passthrough bool) *UpstreamFailoverError {
	if resp == nil || resp.StatusCode != http.StatusTooManyRequests || resp.Body == nil {
		return nil
	}
	body, err := s.readUpstreamErrorBody(resp)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil || !gjson.ValidBytes(body) || gjson.GetBytes(body, "error.code").String() != "gateway_concurrency_limit" {
		return nil
	}
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
		ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
		Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
		UpstreamStatusCode: resp.StatusCode, UpstreamRequestID: resp.Header.Get("x-request-id"),
		Passthrough: passthrough, Kind: "failover", Message: extractUpstreamErrorMessage(body),
	})
	return &UpstreamFailoverError{
		StatusCode: resp.StatusCode, ResponseBody: body, ResponseHeaders: resp.Header,
		Scope: GatewayFailureScopeAccount, Reason: anthropicAccountConcurrencyReason,
	}
}

// A committed stream failure must preserve partial billing evidence and must not
// enter the handler's replay loop. Managed health still observes this typed error.
type anthropicStreamError struct {
	cause            error
	clientDisconnect bool
	status           int
	healthFailure    bool
	avoidSession     bool
}

func (e *anthropicStreamError) Error() string { return e.cause.Error() }
func (e *anthropicStreamError) Unwrap() error { return e.cause }

// A gateway's generic upstream_error does not prove an account-wide outage.
// Move this user to another account without counting permission or request
// rejections as global failures. Only the typed envelope is evidence, not text.
func anthropicStreamEventNeedsUserAvoidance(raw string) bool {
	return gjson.Valid(raw) && gjson.Get(raw, "type").String() == "error" &&
		gjson.Get(raw, "error.type").String() == "upstream_error"
}

func newAnthropicStreamEventFailover(raw string, status int) *UpstreamFailoverError {
	if IsUpstreamModelUnavailableError(&Account{Platform: PlatformAnthropic}, http.StatusBadRequest, []byte(raw)) {
		return NewUpstreamModelUnavailableFailoverError(http.StatusBadRequest, nil, []byte(raw))
	}
	if !anthropicCompatStreamEventIsTransient(raw) {
		status = http.StatusForbidden
	}
	failure := &UpstreamFailoverError{StatusCode: status, ResponseBody: []byte(raw)}
	if anthropicStreamEventNeedsUserAvoidance(raw) {
		failure.Scope = GatewayFailureScopeAccount
		failure.Reason = anthropicUpstreamUserAvoidanceReason
	}
	return failure
}

func newAnthropicStreamEventError(raw string, status int) *anthropicStreamError {
	return &anthropicStreamError{
		cause:  fmt.Errorf("upstream stream failed: %s", sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage([]byte(raw)))),
		status: status, healthFailure: anthropicCompatStreamEventIsTransient(raw) && providerFailurePayloadIsAccountScoped([]byte(raw)),
		avoidSession: anthropicStreamEventNeedsUserAvoidance(raw),
	}
}

func anthropicStreamFailure(ctx context.Context, c *gin.Context, result *streamingResult, cause error) (*streamingResult, error) {
	requestCanceled := c != nil && c.Request != nil && c.Request.Context().Err() != nil
	if result.clientDisconnect || requestCanceled || ctx.Err() != nil || errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		result.clientDisconnect = true
		return result, &anthropicStreamError{cause: cause, clientDisconnect: true}
	}
	if !c.Writer.Written() && !result.usage.hasObservedTokens() {
		message := "upstream stream disconnected: " + sanitizeStreamError(cause)
		if errors.Is(cause, errAnthropicStreamMissingTerminal) || errors.Is(cause, errAnthropicNativeStreamIdle) {
			message = cause.Error() // These two internal sentinels contain no upstream data.
		}
		body, _ := json.Marshal(map[string]any{
			"type":  "error",
			"error": map[string]string{"type": "upstream_disconnected", "message": message},
		})
		return nil, &UpstreamFailoverError{StatusCode: http.StatusBadGateway, ResponseBody: body}
	}
	return result, &anthropicStreamError{cause: cause}
}

func (s *GatewayService) finishAnthropicSSEError(ctx context.Context, c *gin.Context, account *Account, resp *http.Response, raw, model string, outputStarted bool, result *ForwardResult) (*ForwardResult, error) {
	failure := s.sseStreamErrorEventFailover(ctx, c, account, resp, raw, model, outputStarted)
	if (UsesProviderAccountFailover(ctx, account) || failure.Reason == UpstreamModelUnavailableReason) && (outputStarted || (result != nil && result.Usage.hasObservedTokens())) {
		// This is committed work, not an error the handler may replay. Keep the
		// measured usage and semantic status without wrapping a failover error.
		return result, newAnthropicStreamEventError(raw, failure.StatusCode)
	}
	return nil, failure
}

func (e *anthropicStreamError) isProviderHealthFailure() bool {
	if e == nil || e.clientDisconnect || errors.Is(e.cause, context.Canceled) || errors.Is(e.cause, context.DeadlineExceeded) {
		return false
	}
	return e.healthFailure || e.status == 0
}

func anthropicStreamReadFailure(ctx context.Context, c *gin.Context, result *streamingResult, cause error) (*streamingResult, error) {
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return anthropicStreamFailure(ctx, c, result, fmt.Errorf("stream usage incomplete: %w", cause))
	}
	message := "stream read error"
	if !c.Writer.Written() {
		message = "upstream stream disconnected"
	}
	partial, err := anthropicStreamFailure(ctx, c, result, fmt.Errorf("%s: %w", message, cause))
	var failover *UpstreamFailoverError
	if errors.As(err, &failover) {
		// Preserve the native transient transport retry policy for unmanaged
		// accounts. Managed health disables this before the handler retries.
		failover.RetryableOnSameAccount = true
	}
	return partial, err
}
