package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
)

func protectProviderOpenAIUsage(ctx context.Context, account *Account, usage *OpenAIUsage, imageCount, searchCount int, err error) error {
	if !UsesProviderAccountFailover(ctx, account) || (!openAIUsageHasTokens(usage) && imageCount <= 0 && searchCount <= 0) {
		return err
	}
	var failover *UpstreamFailoverError
	if !errors.As(err, &failover) {
		return err
	}
	return &openAICommittedStreamError{
		cause:  fmt.Errorf("upstream response failed after observed usage (status %d)", failover.StatusCode),
		status: failover.StatusCode, eligible: providerHealthFailure(err), avoidSession: providerHealthSessionAvoidance(err),
	}
}

const openAIStreamRetryErrorSource = `{"error":{"code":"stream_timeout"}}`

// openAICommittedStreamError retains account-health attribution after output
// has been sent. It deliberately does not unwrap to UpstreamFailoverError:
// cooling an unhealthy account must never replay already committed output.
type openAICommittedStreamError struct {
	cause        error
	status       int
	body         []byte
	eligible     bool
	avoidSession bool
}

func (e *openAICommittedStreamError) Error() string { return e.cause.Error() }
func (e *openAICommittedStreamError) Unwrap() error { return e.cause }

func newOpenAICommittedStreamFailure(payload []byte, message string) error {
	status := openAIStreamFailureStatus(payload, message)
	retryable := openAIStreamFailedEventShouldFailover(payload, message)
	return &openAICommittedStreamError{
		cause:  fmt.Errorf("upstream response failed: %s", message),
		status: status,
		body:   append([]byte(nil), payload...),
		eligible: status >= http.StatusInternalServerError &&
			retryable &&
			providerFailurePayloadIsAccountScoped(payload) && !isOpenAIUpstreamCapacityShedEvent(payload),
		// Overload is a reason to try another route for this session, even
		// when it is not evidence that the account has failed globally.
		avoidSession: retryable && (status >= http.StatusInternalServerError || status == http.StatusTooManyRequests),
	}
}

// Transport wrappers often report 502 for a deterministic request/model error.
// Inspect structured metadata before counting it against account-wide health.
func providerFailurePayloadIsAccountScoped(payload []byte) bool {
	for _, path := range []string{"response.error.scope", "error.scope", "scope"} {
		switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, path).String())) {
		case "request", "model", "provider":
			return false
		}
	}
	for _, path := range []string{"response.error.code", "error.code", "code"} {
		switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, path).String())) {
		case "invalid_encrypted_content", "thinking_signature_invalid", "context_length_exceeded",
			"model_not_found", "model_not_supported", "unsupported_model", "model_capacity_exhausted",
			"server_is_overloaded", "slow_down", "gateway_queue_full", "gateway_concurrency_limit":
			return false
		}
	}
	return true
}

func newOpenAICommittedStreamReadError(cause error) error {
	return newOpenAICommittedStreamInterruption(fmt.Errorf("stream read error: %w", cause))
}

func newOpenAICommittedStreamInterruption(cause error) error {
	return &openAICommittedStreamError{
		cause:        cause,
		status:       http.StatusBadGateway,
		body:         []byte("Upstream stream read failed"),
		eligible:     true,
		avoidSession: true,
	}
}
