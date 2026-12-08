package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
)

// An asynchronous create can have been accepted even if its response was lost.
// A key's Idempotency-Key does not establish deduplication across other accounts.
// Only a provable pre-send dial failure may switch a managed create to another key.
func protectProviderTaskSubmission(ctx context.Context, account *Account, create bool, transportErr, forwardErr error) error {
	if !create || !UsesProviderAccountFailover(ctx, account) {
		return forwardErr
	}
	var op *net.OpError
	if errors.As(transportErr, &op) && op.Op == "dial" {
		return forwardErr
	}
	var failover *UpstreamFailoverError
	if !errors.As(forwardErr, &failover) {
		return forwardErr
	}
	return &openAICommittedStreamError{
		cause:  fmt.Errorf("upstream task submission outcome is unknown (status %d)", failover.StatusCode),
		status: http.StatusBadGateway, eligible: providerHealthFailure(forwardErr), avoidSession: providerHealthSessionAvoidance(forwardErr),
	}
}
