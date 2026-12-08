package handler

import (
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Use the same request-local failover state as generation, without same-account
// retries, generation slots, billing, or the legacy selection-backoff reset.
func runTokenCountFailover(
	c *gin.Context,
	maxSwitches int,
	selectAccount func(map[int64]struct{}) (*service.Account, error),
	forward func(*service.Account) error,
	observeFailure func(*service.Account, time.Time, error),
	release func(*service.Account),
	selectionFailed func(error),
	exhausted func(*service.UpstreamFailoverError),
) {
	if maxSwitches <= 0 {
		maxSwitches = 10
	}
	fs := NewFailoverState(maxSwitches, false)
	for {
		if failoverClientGone(c) {
			service.SetOpsForwardOutcome(c, service.OpsForwardCancelled)
			return
		}
		account, err := selectAccount(fs.FailedAccountIDs)
		if failoverClientGone(c) {
			if account != nil && release != nil {
				release(account)
			}
			service.SetOpsForwardOutcome(c, service.OpsForwardCancelled)
			return
		}
		if err != nil || account == nil {
			service.SetOpsForwardOutcome(c, service.OpsForwardFailed)
			if fs.LastFailoverErr != nil {
				exhausted(fs.LastFailoverErr)
			} else {
				selectionFailed(err)
			}
			return
		}
		// A scheduler returning an excluded account must not create an unbounded
		// loop or send the same request to that account again.
		if _, seen := fs.FailedAccountIDs[account.ID]; seen {
			if release != nil {
				release(account)
			}
			service.SetOpsForwardOutcome(c, service.OpsForwardFailed)
			exhausted(fs.LastFailoverErr)
			return
		}
		setOpsSelectedAccount(c, account.ID, account.Platform)
		service.UsesProviderAccountFailover(c.Request.Context(), account)
		started := time.Now()
		err = forward(account)
		if err == nil {
			outcome := service.OpsForwardCompleted
			if c.Writer.Status() >= 400 {
				outcome = service.OpsForwardFailed // Explicit unsupported-endpoint fallback.
			}
			service.SetOpsForwardOutcome(c, outcome)
			return
		}
		if release != nil {
			release(account)
		}
		if failoverClientGone(c) {
			service.SetOpsForwardOutcome(c, service.OpsForwardCancelled)
			return
		}
		if observeFailure != nil {
			observeFailure(account, started, err)
		}
		service.SetOpsForwardOutcome(c, service.OpsForwardFailed)
		var failure *service.UpstreamFailoverError
		if c.Writer.Written() {
			return
		}
		if !errors.As(err, &failure) {
			// Local preprocessing errors may not have written a response. Do not
			// leave those requests looking like an empty successful HTTP 200.
			exhausted(nil)
			return
		}
		// Never invoke the global same-account retry penalty for a count query.
		failure.RetryableOnSameAccount = false
		switch fs.HandleFailoverError(c.Request.Context(), nil, account.ID, account.Platform, 0, failure) {
		case FailoverCanceled:
			failoverClientGone(c)
			service.SetOpsForwardOutcome(c, service.OpsForwardCancelled)
			return
		case FailoverExhausted:
			exhausted(failure)
			return
		}
	}
}
