//go:build unit

package service

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpsOpenAIForwardOutcomeSemanticFailureWinsDisconnect(t *testing.T) {
	for _, tc := range []struct {
		result *OpenAIForwardResult
		err    error
		want   OpsForwardOutcome
	}{
		{&OpenAIForwardResult{UpstreamTerminalEvent: "response.failed", ClientDisconnect: true}, errors.New("write failed"), OpsForwardFailed},
		{&OpenAIForwardResult{UpstreamTerminalEvent: "response.incomplete"}, nil, OpsForwardFailed},
		{&OpenAIForwardResult{UpstreamTerminalEvent: "response.completed"}, nil, OpsForwardCompleted},
		{&OpenAIForwardResult{ClientDisconnect: true}, context.Canceled, OpsForwardCancelled},
		{nil, nil, OpsForwardUnknown},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		recordOpsOpenAIForwardOutcome(c, tc.result, tc.err)
		outcome, ok := GetOpsForwardOutcome(c)
		require.True(t, ok)
		require.Equal(t, tc.want, outcome)
	}
}

func TestAccountSchedulingConcurrencyUsesHealthProbationWithoutChangingConfig(t *testing.T) {
	for _, n := range []int{0, 1, 100} {
		a := &Account{Concurrency: n, Extra: map[string]any{"sub2api_health_probation": map[string]any{"token": "recovery-generation"}}}
		require.Equal(t, 1, a.SchedulingConcurrency())
		require.Equal(t, n, a.Concurrency)
		delete(a.Extra, "sub2api_health_probation")
		require.Equal(t, n, a.SchedulingConcurrency())
	}
}
