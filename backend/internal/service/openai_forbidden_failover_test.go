//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

const forbiddenUpstreamError = `{"type":"response.failed","response":{"id":"resp_failed","error":{"code":"upstream_error","message":"Upstream access forbidden, please contact administrator"},"status":"failed"}}`

func TestOpenAIForbiddenUpstreamErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		retry         bool
	}{
		{"typed forbidden", forbiddenUpstreamError, true},
		{"bare typed forbidden", `{"type":"error","error":{"type":"upstream_error","message":"Upstream access forbidden, please contact administrator"}}`, true},
		{"message only", `{"type":"response.failed","response":{"error":{"message":"Upstream access forbidden"}}}`, false},
		{"request type wins", `{"type":"response.failed","response":{"error":{"type":"invalid_request_error","code":"upstream_error","message":"Upstream access forbidden"}}}`, false},
		{"explicit status wins", `{"type":"response.failed","response":{"error":{"status":403,"code":"upstream_error","message":"Upstream access forbidden"}}}`, false},
		{"policy wins", `{"type":"response.failed","response":{"error":{"type":"upstream_error","code":"content_policy_violation","message":"Upstream access forbidden"}}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := []byte(tc.payload)
			message := extractOpenAISSEErrorMessage(payload)
			require.Equal(t, tc.retry, openAIStreamFailedEventShouldFailover(payload, message))
			if strings.Contains(tc.payload, `"type":"error"`) {
				require.Equal(t, tc.retry, openAIStreamErrorEventShouldFailover(payload, message))
			}
			require.Equal(t, tc.retry, providerHealthSessionAvoidance(newOpenAICommittedStreamFailure(payload, message)))
		})
	}
}

func TestOpenAIForbiddenUpstreamReplayBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, passthrough := range []bool{false, true} {
		for _, prefix := range []struct {
			name, body string
			wantReplay bool
		}{
			{"metadata", `data: {"type":"response.created","response":{"id":"resp_started"}}` + "\n\n", true},
			{"text", `data: {"type":"response.output_text.delta","delta":"already-delivered"}` + "\n\n", false},
			{"tool", `data: {"type":"response.function_call_arguments.delta","delta":"{}"}` + "\n\n", false},
		} {
			t.Run(prefix.name+"/passthrough="+strconv.FormatBool(passthrough), func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}}
				provider := int64(27)
				account := &Account{ID: 527, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, ProviderID: &provider}
				resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(prefix.body + "data: " + forbiddenUpstreamError + "\n\n"))}
				defer resp.Body.Close()
				var err error
				if passthrough {
					_, err = svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "gpt-6-astra", "gpt-6-astra")
				} else {
					_, err = svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "gpt-6-astra", "gpt-6-astra")
				}
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.Equal(t, prefix.wantReplay, errors.As(err, &failover))
				if prefix.wantReplay {
					require.False(t, c.Writer.Written())
					require.Empty(t, rec.Body.String())
					require.True(t, failover.ShouldRetryNextAccount())
				} else {
					require.True(t, providerHealthSessionAvoidance(err))
					require.Contains(t, rec.Body.String(), "response.failed")
				}
			})
		}
	}
}

func TestOpenAIPartialFailureMovesNextRequestBeforeErrorFlush(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, code := range []string{"forbidden", "unavailable"} {
			t.Run(code+"/passthrough="+strconv.FormatBool(passthrough), func(t *testing.T) {
				resetOpenAIAdvancedSchedulerSettingCacheForTest()
				t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
				groupID, providerID := int64(38112), int64(18)
				accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
				primary := &accounts[0]
				primary.ProviderID = &providerID
				primary.Credentials = map[string]any{"api_key": "test-key"}
				primary.Extra["openai_passthrough"] = passthrough
				svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
				state := &providerHealthRecordingCache{}
				health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Minute, time.Minute)}
				health.policies.SetDefault(strconv.FormatInt(primary.ID, 10), providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Minute)})
				svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
				svc.rateLimitService.providerHealth = health
				terminal := forbiddenUpstreamError
				if code == "unavailable" {
					terminal = `{"type":"response.failed","response":{"error":{"type":"upstream_error","code":"upstream_error","message":"The service is temporarily unavailable. Please retry later."}}}`
				}
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(`data: {"type":"response.output_text.delta","delta":"already-delivered"}` + "\n\ndata: " + terminal + "\n\n"))}}
				svc.httpUpstream = upstream
				newRequest := func(user int64) context.Context {
					return WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, user))
				}
				ctx := newRequest(6)
				const session = "same-failed-session"
				require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, primary.ID, time.Hour))
				selectAccount := func(user int64, want int64) {
					t.Helper()
					selection, _, err := svc.SelectAccountWithScheduler(newRequest(user), &groupID, "", session, "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
					require.NoError(t, err)
					require.NotNil(t, selection)
					releaseLegacySchedulerDecisionSelection(selection)
					require.Equal(t, want, selection.Account.ID)
				}
				selectAccount(6, primary.ID)
				failureFlushed := false
				w := &providerRetryFlushRecorder{ResponseRecorder: httptest.NewRecorder(), onFlush: func(response string) {
					if !failureFlushed && strings.Contains(response, `"type":"response.failed"`) {
						failureFlushed = true
						selectAccount(6, accounts[1].ID)
					}
				}}
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
				c.Request.Header.Set("User-Agent", "codex_cli_rs/0.166.0")
				SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
				_, err := svc.ForwardResponsesWithProviderHealth(ctx, c, primary, []byte(`{"model":"gpt-5.1","input":"continue","stream":true}`), &groupID, session, time.Now())
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.False(t, errors.As(err, &failover), "paid/semantic work must never replay")
				require.True(t, failureFlushed)
				require.Contains(t, w.Body.String(), "already-delivered")
				require.Len(t, state.events, 1)
				require.True(t, state.events[0].AvoidSession)
				// Selection refreshes the shared session binding. Reset it to the
				// failed account so these assertions prove user-scoped exclusion,
				// rather than merely following the alternate's refreshed binding.
				require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, primary.ID, time.Hour))
				selectAccount(6, accounts[1].ID)
				require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, primary.ID, time.Hour))
				selectAccount(7, primary.ID)
			})
		}
	}
}
