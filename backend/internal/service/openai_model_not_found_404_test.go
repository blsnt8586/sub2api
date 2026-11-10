//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

const openAIProductionModelNotFound404Body = `{"error":{"code":"model_not_found","message":"Model \"gpt-6.1-terra\" is not supported by any configured account in this group","type":"model_not_found"}}`

func TestOpenAIModelNotFound404FailoverClassification(t *testing.T) {
	svc := &OpenAIGatewayService{accountRepo: &modelNotFoundManagedAccountRepo{}}
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"production structured error", openAIProductionModelNotFound404Body, true},
		{"type without code", `{"error":{"type":"model_not_found","message":"No such deployment"}}`, true},
		{"endpoint missing", `{"error":{"message":"Unknown request URL"}}`, false},
		{"HTML 404", `<html>404 page not found</html>`, false},
		{"echoed request content", `{"error":{"code":"route_not_found","message":"Unknown URL"},"request":{"error":{"code":"model_not_found"}}}`, false},
		{"conflicting error code", `{"error":{"code":"route_not_found","type":"model_not_found","message":"Model not found"}}`, false},
		{"ambiguous text", `{"error":{"message":"unknown model in request URL"}}`, false},
		{"quoted JSON inside message", `{"error":{"message":"{\"error\":{\"code\":\"model_not_found\"}}"}}`, false},
		{"incomplete JSON", `{"error":{"code":"model_not_found"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.body)
			require.Equal(t, tc.want, svc.shouldFailoverOpenAIUpstreamResponse(account, http.StatusNotFound, "", body))
			require.Equal(t, tc.want, shouldFailoverOpenAIPassthroughResponse(account, http.StatusNotFound, body))
		})
	}
	for _, platform := range []string{PlatformAnthropic, PlatformGemini} {
		require.False(t, svc.shouldFailoverOpenAIUpstreamResponse(&Account{Platform: platform, Type: AccountTypeAPIKey}, http.StatusNotFound, "", []byte(openAIProductionModelNotFound404Body)))
	}
	require.False(t, (&OpenAIGatewayService{}).shouldFailoverOpenAIUpstreamResponse(account, http.StatusNotFound, "", []byte(openAIProductionModelNotFound404Body)), "direct callers without a scheduler retain terminal behavior")
	repo := &modelNotFoundAccountRepoStub{}
	account.Credentials = map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(500)}}
	require.False(t, (&RateLimitService{accountRepo: repo}).HandleUpstreamModelNotFound(context.Background(), account, "gpt-6.1-terra", http.StatusNotFound, []byte(`{"error":{"message":"Unknown request URL"}}`)))
	require.Empty(t, repo.modelRateLimitCalls, "an ordinary 404 excluded by policy must not create a model cooldown")
}

func TestOpenAIModelNotFound404BypassesErrorCodeListAndOnlyCoolsModel(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "passthrough"}[passthrough], func(t *testing.T) {
			repo := &modelNotFoundAccountRepoStub{}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, accountRepo: repo, rateLimitService: &RateLimitService{accountRepo: repo}}
			account := &Account{ID: 524, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
				Credentials: map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(401), float64(403), float64(429), float64(500), float64(502), float64(503), float64(529)}}}
			require.False(t, account.ShouldHandleErrorCode(http.StatusNotFound), "match production configuration")
			c, rec := newOpenAIUpstreamErrorTestContext(t)
			body := []byte(openAIProductionModelNotFound404Body)
			resp := newOpenAIUpstreamErrorResponse(http.StatusNotFound, string(body))
			var failoverErr *UpstreamFailoverError
			if passthrough {
				err := svc.handleFailoverErrorResponsePassthrough(context.Background(), resp, c, account, []byte(`{"model":"gpt-6.1-terra"}`), body)
				require.ErrorAs(t, err, &failoverErr)
			} else {
				failoverErr = svc.failoverOpenAIUpstreamHTTPError(context.Background(), c, account, resp, body, "model not found", "gpt-6.1-terra")
			}
			require.NotNil(t, failoverErr)
			require.True(t, failoverErr.ShouldRetryNextAccount())
			require.False(t, failoverErr.RetryableOnSameAccount)
			require.Equal(t, http.StatusNotFound, failoverErr.StatusCode)
			require.Empty(t, rec.Body.String(), "no downstream output before switching accounts")
			require.False(t, IsResponseCommitted(c))
			require.Zero(t, repo.tempCalls)
			require.Len(t, repo.modelRateLimitCalls, 1)
			require.Equal(t, "gpt-6.1-terra", repo.modelRateLimitCalls[0].scope)
			require.False(t, svc.isOpenAIAccountRuntimeBlocked(account))
			require.Equal(t, StatusActive, account.Status)
			require.True(t, account.Schedulable)
		})
	}
}

func TestOpenAIModelNotFound404NeverRetriesSameAccount(t *testing.T) {
	err := newOpenAIUpstreamFailoverError(http.StatusNotFound, nil, []byte(openAIProductionModelNotFound404Body), "model not found", true)
	require.True(t, err.ShouldRetryNextAccount())
	require.False(t, err.RetryableOnSameAccount, "pool-mode retry settings must not repeat a deterministic model failure")
}
