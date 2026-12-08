//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type stabilityReviewUpstream struct {
	service.HTTPUpstream
	ids       []int64
	healthyID int64
}

func (u *stabilityReviewUpstream) Do(_ *http.Request, _ string, id int64, _ int) (*http.Response, error) {
	u.ids = append(u.ids, id)
	if id != u.healthyID {
		return &http.Response{StatusCode: http.StatusBadGateway, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"type":"server_error","message":"internal simulated failure"}}`))}, nil
	}
	body := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"stable final answer\"}\n\n" + "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_stability\",\"model\":\"gpt-5.1\",\"output\":[],\"usage\":{\"input_tokens\":0,\"output_tokens\":0}}}\n\n"
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func (u *stabilityReviewUpstream) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, id, concurrency)
}

func stabilityReviewAccounts(n int) []service.Account {
	accounts := make([]service.Account, n)
	providerID := int64(18)
	for i := range accounts {
		accounts[i] = service.Account{ID: int64(i + 1), ProviderID: &providerID, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Priority: i, Credentials: map[string]any{"api_key": "test-key", "base_url": "https://relay.example.com", "pool_mode": true, "pool_mode_retry_count": 0}}
	}
	return accounts
}

func TestStabilityReviewInternalSwitchOutcome(t *testing.T) {
	for _, tc := range []struct {
		name      string
		healthyID int64
		status    int
	}{
		{"third_account_recovers", 3, http.StatusOK},
		{"all_three_accounts_fail", 0, http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := &stabilityReviewUpstream{healthyID: tc.healthyID}
			h := newOpenAIResponsesFailoverTestHandler(t, u, stabilityReviewAccounts(3)...)
			c, rec := newOpenAIResponsesFailoverTestContext(t, context.Background())
			c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"hello"}`))
			h.Responses(c)
			t.Logf("attempts=%v status=%d body=%s", u.ids, rec.Code, rec.Body.String())
			require.Equal(t, []int64{1, 2, 3}, u.ids)
			require.Equal(t, tc.status, rec.Code)
			if tc.status == http.StatusOK {
				require.Contains(t, rec.Body.String(), "stable final answer")
				require.NotContains(t, rec.Body.String(), "internal simulated failure")
				require.NotContains(t, rec.Body.String(), "response.failed")
			}
		})
	}
}

func TestStabilityReviewMustReachRemainingEligibleAccount(t *testing.T) {
	u := &stabilityReviewUpstream{healthyID: 12}
	h := newOpenAIResponsesFailoverTestHandler(t, u, stabilityReviewAccounts(12)...)
	h.maxAccountSwitches = 10
	c, rec := newOpenAIResponsesFailoverTestContext(t, context.Background())
	c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"hello"}`))
	h.Responses(c)
	t.Logf("eligible_accounts=12 healthy_account=12 attempts=%v status=%d", u.ids, rec.Code)
	require.Equal(t, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, u.ids, "remaining eligible account must be tried before exposing an upstream error")
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestStabilityReviewEncryptedErrorMustReachThirdAccount(t *testing.T) {
	u := &boundedFailoverUpstream{mode: "third_recovers"}
	h := newOpenAIResponsesFailoverTestHandler(t, u, stabilityReviewAccounts(3)...)
	h.maxAccountSwitches = 10
	c, rec := newOpenAIResponsesFailoverTestContext(t, context.Background())
	c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"continue"}`))
	h.Responses(c)
	t.Logf("eligible_accounts=3 healthy_account=3 attempts=%v status=%d", u.ids, rec.Code)
	require.Equal(t, []int64{1, 2, 3}, u.ids, "a one-alternate cap is not proof that all eligible accounts failed")
	require.Equal(t, http.StatusOK, rec.Code)
}
