//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

type tokenCountRotationUpstream struct {
	t        *testing.T
	c        *gin.Context
	rec      *httptest.ResponseRecorder
	ids      []int64
	scenario string
	cancel   context.CancelFunc
}

func (u *tokenCountRotationUpstream) DoWithTLS(r *http.Request, p string, id int64, n int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(r, p, id, n)
}

func (u *tokenCountRotationUpstream) Do(r *http.Request, _ string, id int64, _ int) (*http.Response, error) {
	u.t.Helper()
	require.Less(u.t, len(u.ids), 5, "the candidate pool must terminate")
	require.NotContains(u.t, u.ids, id, "failed accounts must remain excluded")
	require.False(u.t, u.c.Writer.Written(), "a failed attempt must not commit an intermediate error")
	require.Empty(u.t, u.rec.Body.String())
	u.ids = append(u.ids, id)
	body, err := io.ReadAll(r.Body)
	require.NoError(u.t, err)
	require.Equal(u.t, fmt.Sprintf("count-account-%d", id), gjson.GetBytes(body, "model").String(), "each account must map the original model independently")
	status, response := http.StatusOK, `{"input_tokens":42}`
	switch u.scenario {
	case "invalid_request":
		status, response = 400, `{"error":{"type":"invalid_request_error","message":"messages must be an array"}}`
	case "unsupported":
		status, response = 404, `{"error":{"type":"not_found_error","message":"Not found: /v1/messages/count_tokens and /v1/responses/input_tokens"}}`
	case "cancel":
		u.cancel()
		return nil, context.Canceled
	case "transport":
		if id != 6105 {
			return nil, io.ErrUnexpectedEOF
		}
	case "model_missing":
		if id != 6105 {
			status, response = 400, `{"error":{"type":"invalid_request_error","message":"model not found: count-account"}}`
		}
	default:
		if u.scenario == "all_busy" || id != 6105 {
			status, response = 503, `{"error":{"type":"upstream_error","message":"The service is busy. Please retry later."}}`
		}
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
}

func TestTokenCountRotationRealHandlers(t *testing.T) {
	for _, path := range []string{"anthropic", "anthropic_passthrough", "openai_bridge", "openai_native"} {
		for _, scenario := range []string{"last_success", "all_busy", "transport", "model_missing", "invalid_request", "unsupported", "cancel"} {
			t.Run(path+"/"+scenario, func(t *testing.T) {
				gin.SetMode(gin.TestMode)
				cfg := &config.Config{RunMode: config.RunModeSimple}
				cfg.Gateway.MaxAccountSwitches = 1 // Managed pools must still visit every candidate.
				groupID, providerID := int64(6100), int64(7)
				platform, model, endpoint := service.PlatformAnthropic, "claude-sonnet-4.5", "/v1/messages/count_tokens"
				if strings.HasPrefix(path, "openai") {
					platform, model = service.PlatformOpenAI, "gpt-5.4"
				}
				requestBody := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"hello"}]}`, model)
				if path == "openai_native" {
					endpoint, requestBody = "/v1/responses/input_tokens", `{"model":"gpt-5.4","input":"hello"}`
				}
				group := &service.Group{ID: groupID, Hydrated: true, Platform: platform, Status: service.StatusActive, AllowMessagesDispatch: true}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				ctx = context.WithValue(ctx, ctxkey.Group, group)
				ctx = context.WithValue(ctx, ctxkey.UserID, int64(6201))
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(requestBody)).WithContext(ctx)
				key := &service.APIKey{ID: 6200, UserID: 6201, GroupID: &groupID, Group: group, User: &service.User{ID: 6201, Balance: 100}}
				c.Set(string(middleware.ContextKeyAPIKey), key)
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID, Concurrency: 10})
				upstream := &tokenCountRotationUpstream{t: t, c: c, rec: rec, scenario: scenario, cancel: cancel}
				accounts, byID := make([]*service.Account, 0, 5), make(map[int64]*service.Account)
				openAIAccounts := make([]service.Account, 0, 5)
				for i := 0; i < 5; i++ {
					id := int64(6101 + i)
					account := &service.Account{
						ID: id, Platform: platform, ProviderID: &providerID, Type: service.AccountTypeAPIKey,
						Status: service.StatusActive, Schedulable: true, Priority: i, Concurrency: 1,
						GroupIDs: []int64{groupID}, AccountGroups: []service.AccountGroup{{AccountID: id, GroupID: groupID}},
						Credentials: map[string]any{"api_key": "synthetic-key", "base_url": "https://api.openai.com",
							"model_mapping": map[string]any{model: fmt.Sprintf("count-account-%d", id)}},
						Extra: map[string]any{"anthropic_passthrough": path == "anthropic_passthrough"},
					}
					accounts, byID[id] = append(accounts, account), account
					openAIAccounts = append(openAIAccounts, *account)
				}
				concurrencyCache := &allChannelModelRotationConcurrency{held: make(map[int64]int)}
				concurrency := service.NewConcurrencyService(concurrencyCache)
				usage := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 5)}
				billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
				t.Cleanup(billingCache.Stop)
				if platform == service.PlatformAnthropic {
					repo := &cachedBillingAccountRepo{accounts: byID}
					snapshot := service.NewSchedulerSnapshotService(&fakeSchedulerCache{accounts: accounts}, nil, nil, nil, nil)
					gateway := service.NewGatewayService(
						repo, &fakeGroupRepo{group: group}, usage, nil, nil, nil, nil, nil, cfg,
						snapshot, concurrency, service.NewBillingService(cfg, nil), nil, nil, nil, upstream,
						&service.DeferredService{}, nil, nil, nil, nil, service.NewSettingService(&ingressRejectSettingRepo{}, cfg), nil, nil, nil, nil, nil, nil,
					)
					h := &GatewayHandler{gatewayService: gateway, cfg: cfg, billingCacheService: billingCache, maxAccountSwitches: 1}
					h.CountTokens(c)
				} else {
					repo := &grokCredentialHandlerRepo{accounts: openAIAccounts, missingOnGet: map[int64]bool{}}
					gateway := service.NewOpenAIGatewayService(
						repo, usage, nil, nil, nil, nil, nil, cfg, nil, nil,
						service.NewBillingService(cfg, nil), nil, billingCache, upstream,
						&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil,
					)
					h := NewOpenAIGatewayHandler(gateway, concurrency, billingCache, &service.APIKeyService{}, nil, nil, nil, nil, cfg)
					if path == "openai_native" {
						h.ResponsesInputTokens(c)
					} else {
						h.CountTokens(c)
					}
				}
				switch scenario {
				case "cancel":
					require.Equal(t, []int64{6101}, upstream.ids)
					require.False(t, c.Writer.Written())
				case "invalid_request", "unsupported":
					require.Equal(t, []int64{6101}, upstream.ids)
					require.True(t, c.Writer.Written())
					if scenario == "invalid_request" {
						require.Equal(t, http.StatusBadRequest, rec.Code)
					}
				default:
					require.Equal(t, []int64{6101, 6102, 6103, 6104, 6105}, upstream.ids)
					require.True(t, c.Writer.Written())
					if scenario == "all_busy" {
						require.GreaterOrEqual(t, rec.Code, 400)
						require.True(t, json.Valid(rec.Body.Bytes()), "the final body must contain exactly one JSON value")
					} else {
						require.Equal(t, http.StatusOK, rec.Code)
						require.Equal(t, int64(42), gjson.Get(rec.Body.String(), "input_tokens").Int())
						require.NotContains(t, rec.Body.String(), "busy")
					}
				}
				require.Empty(t, concurrencyCache.acquired, "token counting must not occupy generation slots")
				require.Empty(t, usage.created, "token counting must not record generation billing")
			})
		}
	}
}

func TestTokenCountUnwrittenLocalErrorReturnsFinalFailure(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)
	final, observations := 0, 0
	runTokenCountFailover(c, 1, func(map[int64]struct{}) (*service.Account, error) {
		return &service.Account{ID: 1}, nil
	}, func(*service.Account) error {
		return errors.New("synthetic local preprocessing error")
	}, nil, func(*service.Account) { observations++ }, func(error) { t.Fatal("unexpected selection failure") }, func(failure *service.UpstreamFailoverError) {
		final++
		require.Nil(t, failure)
		c.JSON(http.StatusBadGateway, gin.H{"error": "upstream error"})
	})
	require.Equal(t, 1, final)
	require.Equal(t, 1, observations, "failed account session registration must be released once")
	require.Equal(t, http.StatusBadGateway, c.Writer.Status())
}

func TestTokenCountCancellationDuringHealthObservation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil).WithContext(ctx)
	attempts, releases := 0, 0
	runTokenCountFailover(c, 1, func(map[int64]struct{}) (*service.Account, error) {
		attempts++
		return &service.Account{ID: 1}, nil
	}, func(*service.Account) error {
		return &service.UpstreamFailoverError{StatusCode: http.StatusServiceUnavailable}
	}, func(*service.Account, time.Time, error) { cancel() }, func(*service.Account) { releases++ },
		func(error) { t.Fatal("cancelled requests must not report pool exhaustion") },
		func(*service.UpstreamFailoverError) {
			t.Fatal("cancelled requests must not write a final upstream error")
		})
	require.Equal(t, 1, attempts)
	require.Equal(t, 1, releases)
	require.Equal(t, statusClientClosedRequest, c.Writer.Status())
	require.False(t, c.Writer.Written())
}
