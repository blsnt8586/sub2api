//go:build unit

package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type anthropicFailoverRegressionUpstream struct {
	service.HTTPUpstream
	mode string
	ids  []int64
}

func (u *anthropicFailoverRegressionUpstream) DoWithTLS(_ *http.Request, _ string, id int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	u.ids = append(u.ids, id)
	status := http.StatusOK
	body := compatStreamUsagePartialStream + compatStreamUsageCompletion
	if id == 9501 {
		const sseError = "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"upstream_error\",\"message\":\"Upstream access forbidden, please contact administrator\"}}\n\n"
		switch u.mode {
		case "server_503":
			status = http.StatusServiceUnavailable
			body = `{"error":{"type":"upstream_error","message":"unavailable"}}`
		case "partial_model_rejection":
			body = "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"first-account-text\"}}\n\nevent: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"not_found_error\",\"message\":\"model: test\"}}\n\n"
		case "capacity":
			status = http.StatusTooManyRequests
			body = `{"type":"error","error":{"code":"gateway_concurrency_limit","message":"Concurrency limit exceeded for account, please retry later","type":"rate_limit_error"}}`
		case "empty":
			body = ""
		case "partial":
			body = compatStreamUsagePartialStream + "event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":3}}\n\n"
		case "sse_error":
			body = sseError
		case "partial_sse_error":
			body = compatStreamUsagePartialStream + "event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":3}}\n\n" + sseError
		}
	}
	return &http.Response{StatusCode: status, Header: http.Header{
		"Content-Type": {"text/event-stream"}, "X-Request-Id": {"anthropic-failover-regression"},
	}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestAnthropicMessagesFailoverAndPartialBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, passthrough := range []bool{false, true} {
		for _, mode := range []string{"server_503", "partial_model_rejection", "capacity", "empty", "partial", "sse_error", "partial_sse_error"} {
			name := "native/" + mode
			if passthrough {
				name = "passthrough/" + mode
			}
			t.Run(name, func(t *testing.T) {
				cfg := &config.Config{}
				groupID := int64(9500)
				group := &service.Group{ID: groupID, Hydrated: true, Platform: service.PlatformAnthropic, Status: service.StatusActive, RateMultiplier: 1}
				var accounts []*service.Account
				for i := 0; i < 2; i++ {
					id := int64(9501 + i)
					accounts = append(accounts, &service.Account{
						ID: id, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey,
						Status: service.StatusActive, Schedulable: true, Concurrency: 1, Priority: i,
						Credentials: map[string]any{
							"api_key": "test-key", "pool_mode": true, "pool_mode_retry_count": 3,
							"custom_error_codes_enabled": mode != "server_503", "custom_error_codes": []any{401, 403, 500, 502, 503},
						},
						Extra:         map[string]any{"anthropic_passthrough": passthrough},
						AccountGroups: []service.AccountGroup{{AccountID: id, GroupID: groupID}},
					})
					if mode == "server_503" || mode == "partial_model_rejection" || mode == "sse_error" || mode == "partial_sse_error" {
						providerID := int64(18)
						accounts[i].ProviderID = &providerID
					}
				}
				upstream := &anthropicFailoverRegressionUpstream{mode: mode}
				usageRepo := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 2)}
				billingRepo := &compatStreamUsageBillingRepo{}
				snapshot := service.NewSchedulerSnapshotService(&fakeSchedulerCache{accounts: accounts}, nil, nil, nil, nil)
				billingCache := service.NewBillingCacheService(newHandlerInflightCache(100), nil, nil, nil, nil, nil, cfg, nil)
				t.Cleanup(billingCache.Stop)
				rate := service.NewRateLimitService(nil, nil, cfg, nil, nil)
				gateway := service.NewGatewayService(
					nil, &fakeGroupRepo{group: group}, usageRepo, billingRepo, nil, nil, nil, nil, cfg,
					snapshot, nil, service.NewBillingService(cfg, nil), rate, nil, nil, upstream,
					&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
				)
				h := &GatewayHandler{
					gatewayService: gateway, billingCacheService: billingCache, cfg: cfg, maxAccountSwitches: 1,
					concurrencyHelper: NewConcurrencyHelper(service.NewConcurrencyService(&fakeConcurrencyCache{}), SSEPingFormatClaude, 0),
				}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"claude-sonnet-4.5","stream":true,"max_tokens":32,"messages":[{"role":"user","content":"hello"}]}`))
				c.Request.Header.Set("Content-Type", "application/json")
				key := &service.APIKey{ID: 9503, UserID: 9504, GroupID: &groupID, Group: group, User: &service.User{ID: 9504, Balance: 100}}
				c.Set(string(middleware.ContextKeyAPIKey), key)
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 9504})

				h.Messages(c)

				wantIDs := []int64{9501, 9502}
				wantOutput := 7
				if mode == "partial" || mode == "partial_sse_error" {
					wantIDs, wantOutput = []int64{9501}, 3
				}
				require.Equal(t, wantIDs, upstream.ids, "capacity must switch once; partial output must never be replayed")
				require.Contains(t, rec.Body.String(), "partial")
				require.Equal(t, 1, strings.Count(rec.Body.String(), "event: message_start"))
				if mode == "partial_model_rejection" {
					require.Contains(t, rec.Body.String(), "first-account-text")
					require.NotContains(t, rec.Body.String(), "not_found_error")
					require.NotContains(t, rec.Body.String(), "event: error")
				}
				if mode == "sse_error" {
					require.NotContains(t, rec.Body.String(), "event: error", "an intermediate failure must stay inside the gateway")
					require.NotContains(t, rec.Body.String(), "Upstream access forbidden")
				}
				billingRepo.mu.Lock()
				defer billingRepo.mu.Unlock()
				require.Len(t, billingRepo.commands, 1, "only the accepted request's usage is settled")
				require.Equal(t, 12, billingRepo.commands[0].InputTokens)
				require.Equal(t, wantOutput, billingRepo.commands[0].OutputTokens)
				require.Len(t, usageRepo.created, 1)
			})
		}
	}
}
