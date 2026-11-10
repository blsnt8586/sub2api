//go:build unit

package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const productionImageTextReply = `{"error":{"code":"upstream_text_reply","type":"invalid_request_error","message":"抱歉，目前无法在此对话中直接生成图片。建议调整画面风格。"}}`

func TestOpenAIImagesTextReplyRequiresExplicitErrorAndPreservesPolicy(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{
		{productionImageTextReply, true},
		{`{"error":{"code":"upstream_text_reply","message":"Blocked by our content policy"}}`, false},
		{`{"error":{"code":"upstream_text_reply","message":"触发内容审核"}}`, false},
		{`{"error":{"code":"invalid_size","message":"upstream_text_reply"}}`, false},
		{`{"request":{"error":{"code":"upstream_text_reply"}}}`, false},
		{`{"error":{"message":"{\"code\":\"upstream_text_reply\"}"}}`, false},
		{`upstream_text_reply`, false},
		{`{"error":{"code":"upstream_text_reply"}`, false},
	} {
		require.Equal(t, tc.want, isOpenAIImagesTextReply([]byte(tc.body)), tc.body)
	}
}

func TestForwardImagesTextReplyFailsOverWithoutCoolingAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, accountType := range []string{AccountTypeAPIKey, AccountTypeOAuth} {
		for _, stream := range []bool{false, true} {
			t.Run(accountType+map[bool]string{false: "/json", true: "/stream"}[stream], func(t *testing.T) {
				repo := &openAIImagesBalanceRepo{}
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 400,
					Header: http.Header{"Content-Type": {"application/json"}, "X-Request-Id": {"image-text-reply"}},
					Body:   io.NopCloser(strings.NewReader(productionImageTextReply))}}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, accountRepo: repo, httpUpstream: upstream}
				account := &Account{ID: 339, Platform: PlatformOpenAI, Type: accountType, Status: StatusActive, Schedulable: true,
					Credentials: map[string]any{"api_key": "fixture-key", "access_token": "fixture-token", "base_url": "https://image.example", "pool_mode": true, "pool_mode_retry_status_codes": []any{float64(400)}}}
				body := []byte(`{"model":"gpt-image-1","prompt":"draw a city"}`)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(body))
				parsed := &OpenAIImagesRequest{Model: "gpt-image-1", Prompt: "draw a city", Endpoint: openAIImagesGenerationsEndpoint, ContentType: "application/json", N: 1, Stream: stream}
				_, err := svc.ForwardImages(context.Background(), c, account, body, parsed, "")
				var failover *UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.Equal(t, http.StatusBadGateway, failover.StatusCode)
				require.True(t, failover.ShouldRetryNextAccount())
				require.False(t, failover.RetryableOnSameAccount, "text instead of an image must switch rather than repeat a configured 400")
				require.Equal(t, "image-text-reply", failover.ResponseHeaders.Get("X-Request-Id"))
				require.False(t, c.Writer.Written())
				require.Empty(t, rec.Body.String())
				require.Empty(t, repo.scope, "one text-only response is not a persistent image capability loss")
				require.Equal(t, StatusActive, account.Status)
				require.True(t, account.Schedulable)
				raw, ok := c.Get(OpsUpstreamErrorsKey)
				require.True(t, ok)
				events := raw.([]*OpsUpstreamErrorEvent)
				require.Len(t, events, 1)
				require.Equal(t, 400, events[0].UpstreamStatusCode)
				require.Equal(t, "failover", events[0].Kind)
			})
		}
	}
}
