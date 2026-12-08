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

type modelNotFound404HandlerUpstream struct {
	service.HTTPUpstream
	allMissing        bool
	failFirstAttempts int
	hits              []int64
	models            []string
	errorStatus       int
	errorBody         string
}

func (u *modelNotFound404HandlerUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.hits = append(u.hits, accountID)
	u.models = append(u.models, gjson.GetBytes(body, "model").String())
	if accountID == 524 || u.allMissing || (u.failFirstAttempts > 0 && len(u.hits) <= u.failFirstAttempts) {
		if u.errorStatus != 0 {
			return &http.Response{StatusCode: u.errorStatus, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(u.errorBody))}, nil
		}
		return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"error":{"code":"model_not_found","type":"model_not_found","message":"Model \"gpt-6.1-terra\" is not supported by any configured account in this group"}}`))}, nil
	}
	if gjson.GetBytes(body, "stream").Bool() {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
			Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_model404_backup\",\"model\":\"gpt-6.1-terra\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"))}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"id":"resp_model404_backup","model":"gpt-6.1-terra","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`))}, nil
}

func TestOpenAIResponsesModelRejectionTriesRemainingGroupAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, allMissing := range []bool{false, true} {
		t.Run(fmt.Sprintf("all_missing=%t", allMissing), func(t *testing.T) {
			groupID := int64(19)
			accounts := make([]service.Account, 0, 5)
			for i, id := range []int64{524, 520, 519, 518, 517} {
				accounts = append(accounts, service.Account{
					ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
					Status: service.StatusActive, Schedulable: true, Concurrency: 10,
					Priority: i, GroupIDs: []int64{groupID},
					// A non-matching mapping used to pre-filter every one of these
					// accounts locally, before the upstream had a chance to decide.
					Credentials: map[string]any{
						"api_key": "test-key", "base_url": "https://upstream.example",
						"model_mapping": map[string]any{"gpt-6.1-terra": "gpt-6.1-terra"},
					},
				})
			}
			// A high-priority image-only account shares this group, but must
			// never receive the dialogue request, including during failover.
			accounts = append(accounts, service.Account{
				ID: 339, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Concurrency: 10,
				Priority: -1, GroupIDs: []int64{groupID},
				Credentials: map[string]any{
					"api_key": "test-image-key", "base_url": "https://upstream.example",
					"model_mapping": map[string]any{"gpt-image-2": "gpt-image-2"},
				},
			})
			repo := &grokCredentialHandlerRepo{accounts: accounts}
			upstream := &modelNotFound404HandlerUpstream{
				allMissing: allMissing, failFirstAttempts: 4,
				errorStatus: http.StatusBadRequest,
				errorBody:   `{"error":{"code":"model_not_supported","message":"The requested model is not supported"}}`,
			}
			cfg := &config.Config{RunMode: config.RunModeSimple}
			cfg.Gateway.MaxAccountSwitches = 3
			billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billingCache.Stop)
			gateway := service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil,
				service.NewBillingService(cfg, nil), nil, billingCache, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			concurrency := &concurrencyCacheMock{
				acquireUserSlotFn:    func(context.Context, int64, int, string) (bool, error) { return true, nil },
				acquireAccountSlotFn: func(context.Context, int64, int, string) (bool, error) { return true, nil },
			}
			h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(concurrency), billingCache, &service.APIKeyService{}, nil, nil, nil, nil, cfg)
			apiKey := &service.APIKey{ID: 168, GroupID: &groupID, User: &service.User{ID: 62, Status: service.StatusActive},
				Group: &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive}}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyAPIKey), apiKey)
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 62, Concurrency: 1})
				c.Next()
			})
			router.POST("/v1/responses", h.Responses)
			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(`{"model":"gpt-6.1-terra","input":"hello","stream":false}`))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(recorder, req)

			require.Len(t, upstream.hits, 5, "model rejection must traverse the whole eligible group despite MaxAccountSwitches=3")
			seenAccounts := make(map[int64]struct{}, len(upstream.hits))
			for _, id := range upstream.hits {
				seenAccounts[id] = struct{}{}
			}
			require.Len(t, seenAccounts, 5, "each account may be attempted only once")
			require.NotContains(t, seenAccounts, int64(339), "an image-only account must not receive a dialogue request")
			require.Equal(t, []string{"gpt-6.1-terra", "gpt-6.1-terra", "gpt-6.1-terra", "gpt-6.1-terra", "gpt-6.1-terra"}, upstream.models)
			if allMissing {
				require.NotEqual(t, http.StatusOK, recorder.Code, recorder.Body.String())
			} else {
				require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
				require.Contains(t, recorder.Body.String(), "resp_model404_backup")
			}
		})
	}
}

func TestOpenAIResponsesProductionModelRouteEnvelopes(t *testing.T) {
	for _, tc := range []struct {
		name        string
		status      int
		body        string
		finalStatus int
		code        string
	}{
		{"ambiguous_route", 404, `{"error":{"code":"not_found","type":"not_found_error","message":"The requested model or endpoint is unavailable."}}`, 502, "upstream_route_not_found"},
		{"wrapped_model", 503, `{"error":{"code":"model_not_found","type":"not_found_error","message":"The requested model is unavailable. Please select a supported model."}}`, 404, "model_not_found"},
	} {
		for _, passthrough := range []bool{false, true} {
			for _, allMissing := range []bool{false, true} {
				t.Run(tc.name+fmt.Sprintf("/passthrough=%t/allMissing=%t", passthrough, allMissing), func(t *testing.T) {
					u := &modelNotFound404HandlerUpstream{allMissing: allMissing, errorStatus: tc.status, errorBody: tc.body}
					accounts := []service.Account{}
					for i, id := range []int64{524, 520} {
						accounts = append(accounts, service.Account{ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Priority: i,
							Credentials: map[string]any{"api_key": "test-key", "base_url": "https://upstream.example"}, Extra: map[string]any{"openai_passthrough": passthrough}})
					}
					h := newOpenAIResponsesFailoverTestHandler(t, u, accounts...)
					c, rec := newOpenAIResponsesFailoverTestContext(t, context.Background())
					c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-6.1-terra","stream":false,"input":"test"}`))
					h.Responses(c)
					require.Equal(t, []int64{524, 520}, u.hits)
					if allMissing {
						require.Equal(t, tc.finalStatus, rec.Code, rec.Body.String())
						require.Equal(t, tc.code, gjson.Get(rec.Body.String(), "error.code").String())
					} else {
						require.Equal(t, 200, rec.Code, rec.Body.String())
						require.Contains(t, rec.Body.String(), "resp_model404_backup")
					}
				})
			}
		}
	}
}

func TestOpenAIResponsesModelNotFound404SwitchesAccountWithoutChangingModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, passthrough := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			for _, allMissing := range []bool{false, true} {
				name := "normal"
				if passthrough {
					name = "passthrough"
				}
				if stream {
					name += "/stream"
				}
				if allMissing {
					name += "/all-missing"
				}
				t.Run(name, func(t *testing.T) {
					groupID := int64(19)
					accounts := []service.Account{}
					for i, id := range []int64{524, 520} {
						accounts = append(accounts, service.Account{ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
							Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: i, GroupIDs: []int64{groupID},
							Credentials: map[string]any{"api_key": "test-key", "base_url": "https://upstream.example", "model_mapping": map[string]any{"gpt-6.1-terra": "gpt-6.1-terra"},
								"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(401), float64(403), float64(429), float64(500), float64(502), float64(503), float64(529)}},
							Extra: map[string]any{"openai_passthrough": passthrough}})
					}
					repo := &grokCredentialHandlerRepo{accounts: accounts}
					upstream := &modelNotFound404HandlerUpstream{allMissing: allMissing}
					cfg := &config.Config{RunMode: config.RunModeSimple}
					cfg.Gateway.MaxAccountSwitches = 3
					billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
					t.Cleanup(billingCache.Stop)
					gateway := service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil,
						service.NewBillingService(cfg, nil), nil, billingCache, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
					concurrency := &concurrencyCacheMock{
						acquireUserSlotFn:    func(context.Context, int64, int, string) (bool, error) { return true, nil },
						acquireAccountSlotFn: func(context.Context, int64, int, string) (bool, error) { return true, nil },
					}
					h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(concurrency), billingCache, &service.APIKeyService{}, nil, nil, nil, nil, cfg)
					apiKey := &service.APIKey{ID: 168, GroupID: &groupID, User: &service.User{ID: 62, Status: service.StatusActive},
						Group: &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive}}
					router := gin.New()
					router.Use(func(c *gin.Context) {
						c.Set(string(middleware.ContextKeyAPIKey), apiKey)
						c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 62, Concurrency: 1})
						c.Next()
					})
					router.POST("/v1/responses", h.Responses)
					body := `{"model":"gpt-6.1-terra","input":"hello","stream":false}`
					if stream {
						body = strings.Replace(body, "false", "true", 1)
					}
					recorder := httptest.NewRecorder()
					req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(body))
					req.Header.Set("Content-Type", "application/json")
					router.ServeHTTP(recorder, req)
					require.Equal(t, []int64{524, 520}, upstream.hits, recorder.Body.String())
					require.Equal(t, []string{"gpt-6.1-terra", "gpt-6.1-terra"}, upstream.models)
					require.Empty(t, repo.errorIDs(), "missing one model must not disable either account")
					if allMissing {
						require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
						require.Equal(t, "model_not_found", gjson.Get(recorder.Body.String(), "error.code").String())
					} else {
						require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
						require.Contains(t, recorder.Body.String(), "resp_model404_backup")
						require.NotContains(t, recorder.Body.String(), "model_not_found", "the first account's error must not leak before backup output")
					}
				})
			}
		}
	}
}
