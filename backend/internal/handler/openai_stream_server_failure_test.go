//go:build unit

package handler

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type streamServerFailureUpstream struct {
	service.HTTPUpstream
	payload, prefix string
	allFail         bool
	hits            []int64
	models          []string
}

func (u *streamServerFailureUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.hits = append(u.hits, accountID)
	u.models = append(u.models, gjson.GetBytes(body, "model").String())
	data := "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_server_failure_backup\",\"model\":\"gpt-6.1-sol\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"
	if accountID == 522 || u.allFail {
		data = "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_failed_attempt\"}}\n\n" + u.prefix + "event: error\ndata: " + u.payload + "\n\n"
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func streamServerFailureRouter(t *testing.T, upstream *streamServerFailureUpstream, passthrough bool, maxSwitches, sameAccountRetries int, accountIDs ...int64) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	groupID := int64(27)
	accounts := make([]service.Account, 0, len(accountIDs))
	for i, id := range accountIDs {
		accounts = append(accounts, service.Account{ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
			Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: i, GroupIDs: []int64{groupID},
			Credentials: map[string]any{"api_key": "fixture-key", "base_url": "https://upstream.example", "model_mapping": map[string]any{"gpt-6.1-sol": "gpt-6.1-sol"},
				"pool_mode": true, "pool_mode_retry_count": sameAccountRetries, "pool_mode_retry_status_codes": []any{float64(502)}},
			Extra: map[string]any{"openai_passthrough": passthrough}})
	}
	repo := &grokCredentialHandlerRepo{accounts: accounts}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Gateway.MaxAccountSwitches = maxSwitches
	billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billingCache.Stop)
	gateway := service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil,
		service.NewBillingService(cfg, nil), nil, billingCache, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	concurrency := &concurrencyCacheMock{
		acquireUserSlotFn:    func(context.Context, int64, int, string) (bool, error) { return true, nil },
		acquireAccountSlotFn: func(context.Context, int64, int, string) (bool, error) { return true, nil },
	}
	h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(concurrency), billingCache, &service.APIKeyService{}, nil, nil, nil, nil, cfg)
	apiKey := &service.APIKey{ID: 77, GroupID: &groupID, User: &service.User{ID: 63, Status: service.StatusActive},
		Group: &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive}}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), apiKey)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 63, Concurrency: 1})
		c.Next()
	})
	router.POST("/v1/responses", h.Responses)
	return router
}

func requestStreamServerFailure(router *gin.Engine, stream bool) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	body := fmt.Sprintf(`{"model":"gpt-6.1-sol","input":"hello","stream":%t}`, stream)
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	return rec
}

func TestOpenAIResponsesStreamServerFailureSwitchesAccount(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			for _, allFail := range []bool{false, true} {
				for _, payload := range []string{
					`{"type":"error","error":{"type":"server_error","code":"basispoints_upstream_error","status":502,"message":"Excel BPS upstream failure: basispoints_upstream_error; request was not replayed"},"status":502,"sequence_number":8}`,
					`{"type":"error","code":"stream_timeout","message":"Upstream response stream timed out","sequence_number":0}`,
				} {
					name := fmt.Sprintf("passthrough=%t/stream=%t/allFail=%t/%s", passthrough, stream, allFail, gjson.Get(payload, "code").String())
					t.Run(name, func(t *testing.T) {
						upstream := &streamServerFailureUpstream{payload: payload, allFail: allFail}
						router := streamServerFailureRouter(t, upstream, passthrough, 3, 0, 522, 457)
						rec := requestStreamServerFailure(router, stream)
						require.Equal(t, []int64{522, 457}, upstream.hits, rec.Body.String())
						require.Equal(t, []string{"gpt-6.1-sol", "gpt-6.1-sol"}, upstream.models)
						if allFail {
							require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
						} else {
							require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
							require.Contains(t, rec.Body.String(), "resp_server_failure_backup")
							require.NotContains(t, rec.Body.String(), "resp_failed_attempt")
							require.NotContains(t, rec.Body.String(), "basispoints_upstream_error")
							require.NotContains(t, rec.Body.String(), "stream_timeout")
						}
					})
				}
			}
		}
	}
}

func TestOpenAIResponsesStreamServerFailureDoesNotReplayOutput(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, prefix := range []string{
			"data: {\"type\":\"response.output_text.delta\",\"delta\":\"already delivered\"}\n\n",
			"data: {\"type\":\"response.function_call_arguments.delta\",\"delta\":\"{}\"}\n\n",
		} {
			t.Run(fmt.Sprintf("passthrough=%t/%s", passthrough, prefix), func(t *testing.T) {
				upstream := &streamServerFailureUpstream{payload: `{"type":"error","code":"stream_timeout","message":"Upstream response stream timed out"}`, prefix: prefix}
				router := streamServerFailureRouter(t, upstream, passthrough, 3, 0, 522, 457)
				rec := requestStreamServerFailure(router, true)
				require.Equal(t, []int64{522}, upstream.hits, "committed output must never be replayed on a backup")
				require.Contains(t, rec.Body.String(), strings.TrimSpace(prefix))
				require.NotContains(t, rec.Body.String(), "resp_server_failure_backup")
			})
		}
	}
}

func TestOpenAIResponsesStreamServerFailureRetryAndSwitchBudgets(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprintf("passthrough=%t", passthrough), func(t *testing.T) {
			upstream := &streamServerFailureUpstream{payload: `{"type":"error","code":"stream_timeout","message":"Upstream response stream timed out"}`, allFail: true}
			// A third account exists, but one allowed switch must stop at account 457.
			router := streamServerFailureRouter(t, upstream, passthrough, 1, 1, 522, 457, 479)
			rec := requestStreamServerFailure(router, true)
			require.Equal(t, []int64{522, 522, 457, 457}, upstream.hits, rec.Body.String())
			require.Equal(t, http.StatusBadGateway, rec.Code)
		})
	}
}
