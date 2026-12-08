package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupStreamPolicyJSON(t *testing.T) {
	for _, tt := range []struct {
		name string
		body string
		want bool
	}{
		{"explicit true", `{"stream":true}`, true},
		{"explicit false", `{"stream":false}`, false},
		{"omitted", `{"input":"hello"}`, false},
		{"invalid type", `{"stream":"true"}`, false},
		{"duplicate conflict", `{"stream":true,"stream":false}`, false},
		{"case conflict", `{"stream":true,"Stream":false}`, false},
		{"escaped key conflict", `{"stream":true,"\u0073tream":false}`, false},
		{"ignore nested field", `{"stream":true,"extra":{"stream":false}}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, hasExplicitStreamingRequest([]byte(tt.body)))
		})
	}
}

func TestGroupStreamPolicyAllowsUnrestrictedAndStreamingRequests(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	unexpectedError := func(*gin.Context, int, string, string) { t.Fatal("request must be allowed") }
	require.False(t, rejectGroupNonStreamingJSON(c, &service.APIKey{}, []byte(`{}`), unexpectedError))
	require.False(t, rejectGroupNonStreamingJSON(c, &service.APIKey{Group: &service.Group{}}, []byte(`{"stream":false}`), unexpectedError))
	require.False(t, rejectGroupNonStreamingJSON(c, &service.APIKey{Group: &service.Group{RequireStream: true}}, []byte(`{"stream":true}`), unexpectedError))
}

// With dependencies intentionally left unconfigured, reaching routing instead of
// rejecting locally would fail the test rather than producing the expected 400.
func TestGroupStreamPolicyRejectsBeforeScheduling(t *testing.T) {
	gw := &GatewayHandler{}
	oai := &OpenAIGatewayHandler{
		gatewayService: &service.OpenAIGatewayService{}, billingCacheService: &service.BillingCacheService{},
		apiKeyService: &service.APIKeyService{}, concurrencyHelper: &ConcurrencyHelper{concurrencyService: &service.ConcurrencyService{}},
	}
	for _, tt := range []struct {
		name, path, platform, model, message string
		call                                 gin.HandlerFunc
	}{
		{"anthropic messages", "/v1/messages", service.PlatformAnthropic, "claude-sonnet", groupRequiresStreamMessage, gw.Messages},
		{"anthropic chat compatibility", "/v1/chat/completions", service.PlatformAnthropic, "claude-sonnet", groupRequiresStreamMessage, gw.ChatCompletions},
		{"anthropic responses compatibility", "/v1/responses", service.PlatformAnthropic, "claude-sonnet", groupRequiresStreamMessage, gw.Responses},
		{"openai messages compatibility", "/v1/messages", service.PlatformOpenAI, "claude-sonnet", groupRequiresStreamMessage, oai.Messages},
		{"openai chat", "/v1/chat/completions", service.PlatformOpenAI, "gpt-test", groupRequiresStreamMessage, oai.ChatCompletions},
		{"openai responses", "/v1/responses", service.PlatformOpenAI, "gpt-test", groupRequiresStreamMessage, oai.Responses},
		{"gemini generation", "/v1beta/models/gemini-test:generateContent", service.PlatformGemini, "gemini-test", "Use streamGenerateContent.", gw.GeminiV1BetaModels},
	} {
		for _, bodySuffix := range []string{`}`, `,"stream":false}`} {
			name := "omitted"
			if bodySuffix != "}" {
				name = "false"
			}
			t.Run(tt.name+"/"+name, func(t *testing.T) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				body := `{"model":"` + tt.model + `"` + bodySuffix
				c.Request = httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(body))
				c.Request.Header.Set("Content-Type", "application/json")
				c.Params = gin.Params{{Key: "modelAction", Value: "/gemini-test:generateContent"}}
				group := &service.Group{ID: 1, Platform: tt.platform, RequireStream: true, AllowMessagesDispatch: true}
				c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 1, GroupID: &group.ID, Group: group})
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})

				tt.call(c)

				require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), tt.message)
				_, selected := c.Get(opsAccountIDKey)
				require.False(t, selected)
			})
		}
	}
}
