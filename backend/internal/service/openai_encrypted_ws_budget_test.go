//go:build unit

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestOpenAIEncryptedContentManagedWSBudgetAndContinuation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		continuation bool
		expired      bool
	}{
		{name: "one_alternate_before_output"},
		{name: "expired_budget", expired: true},
		{name: "bound_continuation", continuation: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				var request map[string]any
				if err = conn.ReadJSON(&request); err != nil {
					t.Error(err)
					return
				}
				attempts.Add(1)
				_ = conn.WriteJSON(map[string]any{"type": "error", "error": map[string]string{
					"code": "invalid_encrypted_content", "type": "invalid_request_error", "message": "Encrypted content could not be verified",
				}})
			}))
			defer srv.Close()
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			cfg.Gateway.OpenAIWS.Enabled = true
			cfg.Gateway.OpenAIWS.APIKeyEnabled = true
			cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			svc := &OpenAIGatewayService{cfg: cfg, accountRepo: &modelNotFoundAccountRepoStub{},
				openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector()}
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1,
				Credentials: map[string]any{"api_key": "test-key", "base_url": srv.URL},
				Extra:       map[string]any{"responses_websockets_v2_enabled": true}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			if tc.expired {
				c.Set("openai_encrypted_content_retry_deadline", time.Now().Add(-time.Second))
			}
			body := `{"model":"gpt-5.3-codex","stream":false,"input":[{"type":"input_text","text":"continue"}]}`
			if tc.continuation {
				body = `{"model":"gpt-5.3-codex","stream":false,"previous_response_id":"resp_bound","input":[{"type":"input_text","text":"continue"}]}`
			}
			_, err := svc.Forward(context.Background(), c, account, []byte(body))
			require.Error(t, err)
			require.Equal(t, int32(1), attempts.Load())
			var failover *UpstreamFailoverError
			if tc.continuation {
				require.NotErrorAs(t, err, &failover)
				require.Equal(t, http.StatusBadRequest, rec.Code)
			} else {
				require.ErrorAs(t, err, &failover)
				require.Equal(t, 1, failover.MaxAccountSwitches)
				require.Equal(t, !tc.expired, failover.ShouldRetryNextAccount())
				require.False(t, c.Writer.Written())
			}
		})
	}
}
