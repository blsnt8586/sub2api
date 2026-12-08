package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// upstreamStreamReadError represents an upstream interruption after the request
// committed output or observed usage. It must be observed, settled, and never replayed.
type upstreamStreamReadError struct{ cause error }

func (e *upstreamStreamReadError) Error() string {
	return fmt.Sprintf("stream read error: %v", e.cause)
}
func (e *upstreamStreamReadError) Unwrap() error { return e.cause }

func geminiStreamReadFailure(c *gin.Context, usage *ClaudeUsage, semanticOutputObserved bool, cause error) error {
	if c.Request != nil && c.Request.Context().Err() != nil {
		return fmt.Errorf("stream read error: %w", c.Request.Context().Err())
	}
	var committed *upstreamStreamReadError
	if errors.As(cause, &committed) {
		return committed
	}
	if !c.Writer.Written() && !usage.hasObservedTokens() && !semanticOutputObserved {
		var failover *UpstreamFailoverError
		if errors.As(cause, &failover) && failover.Reason == UpstreamModelUnavailableReason {
			return failover
		}
		if UsesProviderAccountFailover(c.Request.Context(), nil) {
			return &UpstreamFailoverError{StatusCode: http.StatusBadGateway}
		}
		return fmt.Errorf("upstream stream read error: %w", cause)
	}
	return &upstreamStreamReadError{cause: cause}
}

func geminiCanceledWithoutUsage(err error, usage *ClaudeUsage) bool {
	return errors.Is(err, context.Canceled) && !usage.hasObservedTokens()
}
