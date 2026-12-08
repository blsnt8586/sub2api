package service

import "github.com/gin-gonic/gin"

// The final forwarding attempt owns the logical outcome. HTTP 200 may have
// committed before a terminal SSE failure or client cancellation was observed.
type OpsForwardOutcome string

const (
	OpsForwardUnknown    OpsForwardOutcome = "unknown"
	OpsForwardCompleted  OpsForwardOutcome = "completed"
	OpsForwardFailed     OpsForwardOutcome = "failed"
	OpsForwardCancelled  OpsForwardOutcome = "cancelled"
	opsForwardOutcomeKey                   = "ops_forward_outcome"
)

func SetOpsForwardOutcome(c *gin.Context, outcome OpsForwardOutcome) {
	if c != nil {
		c.Set(opsForwardOutcomeKey, outcome)
	}
}

func GetOpsForwardOutcome(c *gin.Context) (OpsForwardOutcome, bool) {
	if c == nil {
		return OpsForwardUnknown, false
	}
	v, ok := c.Get(opsForwardOutcomeKey)
	outcome, valid := v.(OpsForwardOutcome)
	return outcome, ok && valid
}

func recordOpsOpenAIForwardOutcome(c *gin.Context, result *OpenAIForwardResult, err error) {
	outcome := OpsForwardUnknown
	if result != nil {
		switch result.UpstreamTerminalEvent {
		case "response.failed", "response.incomplete", "error":
			SetOpsForwardOutcome(c, OpsForwardFailed)
			return
		}
	}
	switch {
	case result != nil && result.ClientDisconnect, c != nil && c.Request != nil && c.Request.Context().Err() != nil:
		outcome = OpsForwardCancelled
	case err != nil:
		outcome = OpsForwardFailed
	case result != nil:
		outcome = OpsForwardCompleted
	}
	SetOpsForwardOutcome(c, outcome)
}
