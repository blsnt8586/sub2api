//go:build unit

package handler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Exercise the real handler, scheduler, forwarding adapter, and FailoverState.
// Only their repositories, concurrency cache, and HTTP transport are in memory.
type allChannelModelRotationConcurrency struct {
	fakeConcurrencyCache
	mu       sync.Mutex
	acquired []int64
	held     map[int64]int
}

func (m *allChannelModelRotationConcurrency) AcquireAccountSlot(_ context.Context, id int64, _ int, _ string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acquired = append(m.acquired, id)
	m.held[id]++
	return true, nil
}

func (m *allChannelModelRotationConcurrency) ReleaseAccountSlot(_ context.Context, id int64, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held[id]--
	return nil
}

type allChannelModelRotationUpstream struct {
	t         *testing.T
	c         *gin.Context
	rec       *httptest.ResponseRecorder
	platform  string
	model     string
	status    int
	allReject bool
	partial   bool
	ids       []int64
}

func (u *allChannelModelRotationUpstream) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, id, concurrency)
}

func (u *allChannelModelRotationUpstream) Do(req *http.Request, _ string, id int64, _ int) (*http.Response, error) {
	u.t.Helper()
	require.Less(u.t, len(u.ids), 5, "rotation must stop after each eligible account is tried once")
	require.NotContains(u.t, u.ids, id, "a rejected account must never be retried")
	require.False(u.t, u.c.Writer.Written(), "intermediate rejections must not commit a downstream response")
	require.Empty(u.t, u.rec.Body.String(), "intermediate rejections must stay inside the handler")
	u.ids = append(u.ids, id)
	require.Equal(u.t, http.MethodPost, req.Method)
	body, err := io.ReadAll(req.Body)
	require.NoError(u.t, err)
	if u.platform == service.PlatformGemini {
		action := "generateContent"
		if u.partial {
			action = "streamGenerateContent"
		}
		require.Equal(u.t, "/v1beta/models/"+u.model+":"+action, req.URL.Path, "the admitted model must be forwarded unchanged")
		require.Equal(u.t, "hello", gjson.GetBytes(body, "contents.0.parts.0.text").String())
	} else {
		require.Equal(u.t, "/v1/messages", req.URL.Path)
		require.Equal(u.t, u.model, gjson.GetBytes(body, "model").String(), "the admitted model must reach the HTTP transport")
		require.Equal(u.t, "hello", gjson.GetBytes(body, "messages.0.content").String())
	}

	status, contentType := http.StatusOK, "application/json"
	responseBody := `{"id":"msg_rotation","type":"message","role":"assistant","content":[{"type":"text","text":"rotation-success"}],"stop_reason":"end_turn","usage":{"input_tokens":8,"output_tokens":3}}`
	if u.platform == service.PlatformGemini {
		responseBody = `{"candidates":[{"content":{"role":"model","parts":[{"text":"rotation-success"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":3,"totalTokenCount":11}}`
	}
	if u.partial {
		contentType = "text/event-stream"
		if u.platform == service.PlatformGemini {
			responseBody = "data: " + `{"candidates":[{"content":{"role":"model","parts":[{"text":"rotation-partial"}]}}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":9}}` + "\n\n" +
				"data: " + u.rejectionBody(id) + "\n\n"
		} else {
			responseBody = compatStreamUsagePartialStream + "event: error\ndata: " + u.rejectionBody(id) + "\n\n"
		}
	} else if u.allReject || id != 6105 {
		status, responseBody = u.status, u.rejectionBody(id)
	}
	return &http.Response{
		StatusCode: status,
		Header: http.Header{
			"Content-Type": {contentType},
			"X-Request-Id": {fmt.Sprintf("rotation-request-%d", id)},
		},
		Body: io.NopCloser(strings.NewReader(responseBody)),
	}, nil
}

func (u *allChannelModelRotationUpstream) rejectionBody(id int64) string {
	return fmt.Sprintf(`{"type":"error","error":{"type":"invalid_request_error","code":"model_not_supported","message":"The requested model is not supported on account rotation-rejection-%d."}}`, id)
}

type allChannelModelRotationFixture struct {
	h           *GatewayHandler
	c           *gin.Context
	rec         *httptest.ResponseRecorder
	upstream    *allChannelModelRotationUpstream
	concurrency *allChannelModelRotationConcurrency
	usage       *openAIWSUsageHandlerUsageLogRepoStub
}

type modelRotationFixtureSetup func(*config.Config, service.AccountRepository, []*service.Account, *allChannelModelRotationUpstream) (*service.RateLimitService, service.HTTPUpstream)

func newAllChannelModelRotationFixture(t *testing.T, platform string, status int, allReject, partial bool, setup ...modelRotationFixtureSetup) *allChannelModelRotationFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	groupID := int64(6100)
	group := &service.Group{ID: groupID, Hydrated: true, Platform: platform, Status: service.StatusActive, RateMultiplier: 1}
	accounts := make([]*service.Account, 0, 5)
	byID := make(map[int64]*service.Account, 5)
	for i := 0; i < 5; i++ {
		id := int64(6101 + i)
		account := &service.Account{
			ID: id, Platform: platform, Type: service.AccountTypeAPIKey,
			Status: service.StatusActive, Schedulable: true, Concurrency: 1, Priority: i,
			Credentials: map[string]any{
				"api_key": "rotation-test-key", "base_url": "https://rotation.invalid",
				// Admit the requested public model while exercising upstream rejection.
				"model_mapping": map[string]any{"claude-sonnet-4.5": "claude-sonnet-4.5", "gemini-2.5-pro": "gemini-2.5-pro"},
				"pool_mode":     true, "pool_mode_retry_count": 3,
				"custom_error_codes_enabled": true, "custom_error_codes": []any{400, 404, 503},
			},
			AccountGroups: []service.AccountGroup{{AccountID: id, GroupID: groupID}},
		}
		accounts = append(accounts, account)
		byID[id] = account
	}
	f := &allChannelModelRotationFixture{
		rec:         httptest.NewRecorder(),
		concurrency: &allChannelModelRotationConcurrency{held: make(map[int64]int)},
		usage:       &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 5)},
	}
	f.c, _ = gin.CreateTestContext(f.rec)
	model := "claude-sonnet-4.5"
	path := "/v1/messages"
	requestBody := fmt.Sprintf(`{"model":%q,"stream":%t,"max_tokens":32,"messages":[{"role":"user","content":"hello"}]}`, model, partial)
	if platform == service.PlatformGemini {
		model = "gemini-2.5-pro"
		action := "generateContent"
		if partial {
			action = "streamGenerateContent"
		}
		path = "/v1beta/models/" + model + ":" + action
		requestBody = `{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"generationConfig":{"maxOutputTokens":32}}`
		f.c.Params = gin.Params{{Key: "modelAction", Value: "/" + model + ":" + action}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	ctx = context.WithValue(ctx, ctxkey.Group, group)
	f.c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(requestBody)).WithContext(ctx)
	f.c.Request.Header.Set("Content-Type", "application/json")
	key := &service.APIKey{ID: 6200, UserID: 6201, GroupID: &groupID, Group: group, User: &service.User{ID: 6201, Concurrency: 10, Balance: 100}}
	f.c.Set(string(middleware.ContextKeyAPIKey), key)
	f.c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID, Concurrency: 10})
	f.upstream = &allChannelModelRotationUpstream{
		t: t, c: f.c, rec: f.rec, platform: platform, model: model,
		status: status, allReject: allReject, partial: partial,
	}
	accountRepo := &cachedBillingAccountRepo{accounts: byID}
	groupRepo := &fakeGroupRepo{group: group}
	snapshot := service.NewSchedulerSnapshotService(&fakeSchedulerCache{accounts: accounts}, nil, nil, nil, nil)
	concurrency := service.NewConcurrencyService(f.concurrency)
	rateLimit := service.NewRateLimitService(accountRepo, nil, cfg, nil, nil)
	var upstream service.HTTPUpstream = f.upstream
	if len(setup) > 0 {
		rateLimit, upstream = setup[0](cfg, accountRepo, accounts, f.upstream)
	}
	billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billingCache.Stop)
	gateway := service.NewGatewayService(
		accountRepo, groupRepo, f.usage, nil, nil, nil, nil, nil, cfg,
		snapshot, concurrency, service.NewBillingService(cfg, nil), rateLimit, nil, nil, upstream,
		&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	f.h = &GatewayHandler{
		gatewayService: gateway, cfg: cfg, billingCacheService: billingCache,
		geminiCompatService: service.NewGeminiMessagesCompatService(accountRepo, groupRepo, nil, snapshot, nil, rateLimit, upstream, nil, cfg),
		concurrencyHelper:   NewConcurrencyHelper(concurrency, SSEPingFormatClaude, 0),
		maxAccountSwitches:  1, maxAccountSwitchesGemini: 1,
	}
	return f
}

func (f *allChannelModelRotationFixture) serve() {
	if f.upstream.platform == service.PlatformGemini {
		f.h.GeminiV1BetaModels(f.c)
	} else {
		f.h.Messages(f.c)
	}
}

func (f *allChannelModelRotationFixture) requireAttempts(t *testing.T, want []int64) {
	t.Helper()
	require.Equal(t, want, f.upstream.ids, "real handler rotation must visit each account exactly once, despite MaxSwitches=1")
	f.concurrency.mu.Lock()
	defer f.concurrency.mu.Unlock()
	require.Equal(t, want, f.concurrency.acquired)
	for id, held := range f.concurrency.held {
		require.Zero(t, held, "account %d must release its concurrency slot", id)
	}
}

func TestAllChannelModelRotationE2E_LastAccountSucceedsOrAllReject(t *testing.T) {
	for _, platform := range []string{service.PlatformAnthropic, service.PlatformGemini} {
		for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable} {
			for _, allReject := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/status=%d/all_reject=%t", platform, status, allReject), func(t *testing.T) {
					f := newAllChannelModelRotationFixture(t, platform, status, allReject, false)
					f.serve()

					f.requireAttempts(t, []int64{6101, 6102, 6103, 6104, 6105})
					body := f.rec.Body.String()
					require.True(t, gjson.Valid(body), "only one final JSON response may reach the client: %s", body)
					for _, id := range []int64{6101, 6102, 6103, 6104} {
						require.NotContains(t, body, fmt.Sprintf("rotation-rejection-%d", id))
					}
					if allReject {
						require.Equal(t, http.StatusNotFound, f.rec.Code, body)
						require.Contains(t, gjson.Get(body, "error.message").String(), "rotation-rejection-6105")
						require.NotContains(t, body, "rotation-success")
						if platform == service.PlatformGemini {
							require.Equal(t, int64(404), gjson.Get(body, "error.code").Int())
							require.Equal(t, "NOT_FOUND", gjson.Get(body, "error.status").String())
						} else {
							require.Equal(t, "model_not_found", gjson.Get(body, "error.type").String())
							require.Equal(t, "model_not_found", gjson.Get(body, "error.code").String())
						}
						require.Empty(t, f.usage.created, "rejected attempts must not create successful usage records")
					} else {
						require.Equal(t, http.StatusOK, f.rec.Code, body)
						require.False(t, gjson.Get(body, "error").Exists(), body)
						textPath := "content.0.text"
						if platform == service.PlatformGemini {
							textPath = "candidates.0.content.parts.0.text"
						}
						require.Equal(t, "rotation-success", gjson.Get(body, textPath).String())
						require.Len(t, f.usage.created, 1, "only the successful fifth account may record usage")
						usage := <-f.usage.created
						require.Equal(t, int64(6105), usage.AccountID)
						require.Equal(t, 3, usage.OutputTokens)
					}
				})
			}
		}
	}
}

func TestAllChannelModelRotationE2E_NoReplayAfterSemanticOutput(t *testing.T) {
	for _, platform := range []string{service.PlatformAnthropic, service.PlatformGemini} {
		t.Run(platform, func(t *testing.T) {
			f := newAllChannelModelRotationFixture(t, platform, http.StatusNotFound, false, true)
			f.serve()

			f.requireAttempts(t, []int64{6101})
			require.Equal(t, http.StatusOK, f.rec.Code, f.rec.Body.String())
			require.Contains(t, f.rec.Header().Get("Content-Type"), "text/event-stream")
			text := "partial"
			if platform == service.PlatformGemini {
				text = "rotation-partial"
			}
			require.Equal(t, 1, strings.Count(f.rec.Body.String(), `"text":"`+text+`"`), "semantic output must be delivered once")
			require.NotContains(t, f.rec.Body.String(), "rotation-success", "a later model rejection must not replay paid work on another account")
		})
	}
}
