//go:build unit

package handler

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type imageTextReplyUpstream struct {
	service.HTTPUpstream
	allFail, policy bool
	hits            []int64
	prompts         []string
}

func (u *imageTextReplyUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	bodyBytes, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.prompts = append(u.prompts, gjson.GetBytes(bodyBytes, "prompt").String())
	u.hits = append(u.hits, accountID)
	status, body := 200, `{"created":1,"data":[{"b64_json":"aW1hZ2U="}]}`
	if accountID == 339 || u.allFail {
		status, body = 400, `{"error":{"code":"upstream_text_reply","type":"invalid_request_error","message":"抱歉，目前无法在此对话中直接生成图片。"}}`
		if u.policy {
			body = `{"error":{"code":"upstream_text_reply","message":"Blocked by content policy"}}`
		}
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body))}, nil
}

func TestOpenAIImagesTextReplySwitchesWithoutRewritingPrompt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, scenario := range []string{"backup-success", "exhausted", "policy"} {
		t.Run(scenario, func(t *testing.T) {
			accounts := []service.Account{}
			for i, id := range []int64{339, 375, 377} {
				accounts = append(accounts, service.Account{ID: id, Name: "image-account", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
					Status: service.StatusActive, Schedulable: true, Priority: i,
					Credentials: map[string]any{"api_key": "fixture-key", "base_url": "https://image.example", "pool_mode": true,
						"pool_mode_retry_count": 3, "pool_mode_retry_status_codes": []any{float64(400)}, "custom_error_codes_enabled": true, "custom_error_codes": []any{float64(500)}}})
			}
			upstream := &imageTextReplyUpstream{allFail: scenario == "exhausted", policy: scenario == "policy"}
			cfg := &config.Config{RunMode: config.RunModeSimple}
			cfg.Gateway.MaxAccountSwitches = 1
			repo := openAIImagesFailoverAccountRepo{accounts: accounts}
			billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			gateway := service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil,
				service.NewBillingService(cfg, nil), nil, billing, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(nil), billing,
				service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg), nil, nil, nil, nil, cfg)
			body := []byte(`{"model":"gpt-image-1","prompt":"draw a city"}`)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 42, User: &service.User{ID: 1}})
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
			h.Images(c)
			if scenario == "policy" {
				require.Equal(t, []int64{339}, upstream.hits, "a policy refusal must not be retried on another account")
			} else {
				require.Equal(t, []int64{339, 375}, upstream.hits, "no same-account retry and no third account beyond the switch budget")
				require.Equal(t, []string{"draw a city", "draw a city"}, upstream.prompts)
				if scenario == "exhausted" {
					require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
				} else {
					require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
					require.Contains(t, rec.Body.String(), "aW1hZ2U=")
					require.NotContains(t, rec.Body.String(), "upstream_text_reply")
				}
			}
		})
	}
}
