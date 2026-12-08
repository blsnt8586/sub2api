//go:build unit

package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type allChannelModelFailoverUnscheduler struct {
	calls int
}

func (s *allChannelModelFailoverUnscheduler) TempUnscheduleRetryableError(context.Context, int64, *service.UpstreamFailoverError) {
	s.calls++
}

func TestAllChannelModelFailover_StateVisitsBeyondMaxSwitchesWithoutReplay(t *testing.T) {
	for _, platform := range []string{service.PlatformAnthropic, service.PlatformGemini, service.PlatformAntigravity, service.PlatformOpenAI} {
		for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable} {
			t.Run(fmt.Sprintf("%s/%d", platform, status), func(t *testing.T) {
				state := NewFailoverState(1, true)
				unscheduler := &allChannelModelFailoverUnscheduler{}
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				for id := int64(5101); id <= 5105; id++ {
					failure := service.NewUpstreamModelUnavailableFailoverError(status, nil, []byte(`{"error":{"code":"model_not_supported"}}`))
					// A conflicting transient hint must never reopen a model-rejected account.
					failure.RetryableOnSameAccount = true
					failure.SameAccountRetryDelay = time.Nanosecond
					failure.SameAccountRetryDeadline = time.Now().Add(time.Minute)
					require.Equal(t, FailoverContinue, state.HandleFailoverError(ctx, unscheduler, id, platform, 100, failure))
					require.Contains(t, state.FailedAccountIDs, id)
					require.Equal(t, int(id-5100), state.SwitchCount)
					require.Same(t, failure, state.LastFailoverErr)
				}
				require.Len(t, state.FailedAccountIDs, 5)
				require.Empty(t, state.SameAccountRetryCount)
				require.Zero(t, unscheduler.calls)
				require.True(t, state.ForceCacheBilling)
				require.Equal(t, FailoverExhausted, state.HandleSelectionExhausted(ctx))
				require.Len(t, state.FailedAccountIDs, 5, "exhaustion must not revive model-rejected candidates")
			})
		}
	}
}

func TestAllChannelModelFailover_StateOrdinaryErrorsKeepSwitchBudget(t *testing.T) {
	state := NewFailoverState(1, false)
	unscheduler := &allChannelModelFailoverUnscheduler{}
	for i, want := range []FailoverAction{FailoverContinue, FailoverExhausted} {
		failure := &service.UpstreamFailoverError{StatusCode: http.StatusBadGateway}
		require.Equal(t, want, state.HandleFailoverError(context.Background(), unscheduler, int64(5201+i), service.PlatformAnthropic, 0, failure))
	}
	require.Equal(t, 1, state.SwitchCount)
	require.Len(t, state.FailedAccountIDs, 2)
}

func TestAllChannelModelFailover_StateCancellationDoesNotMutateOrRetry(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		t.Run(fmt.Sprintf("deadline=%t", deadline), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if deadline {
				var expiredCancel context.CancelFunc
				ctx, expiredCancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				defer expiredCancel()
			}
			state := NewFailoverState(0, true)
			unscheduler := &allChannelModelFailoverUnscheduler{}
			failure := service.NewUpstreamModelUnavailableFailoverError(503, nil, []byte(`{"error":{"code":"model_not_found"}}`))
			require.Equal(t, FailoverCanceled, state.HandleFailoverError(ctx, unscheduler, 5301, service.PlatformAntigravity, 3, failure))
			require.Equal(t, FailoverCanceled, state.HandleSelectionExhausted(ctx))
			require.Empty(t, state.FailedAccountIDs)
			require.Empty(t, state.SameAccountRetryCount)
			require.Nil(t, state.LastFailoverErr)
			require.Zero(t, state.SwitchCount)
			require.False(t, state.ForceCacheBilling)
			require.Zero(t, unscheduler.calls)
		})
	}
}

func TestAllChannelModelFailover_Legacy503ResetPreservesModelExclusions(t *testing.T) {
	state := NewFailoverState(10, false)
	unscheduler := &allChannelModelFailoverUnscheduler{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	modelFailure := service.NewUpstreamModelUnavailableFailoverError(404, nil, []byte(`{"error":{"code":"model_not_supported"}}`))
	require.Equal(t, FailoverContinue, state.HandleFailoverError(ctx, unscheduler, 5401, service.PlatformAnthropic, 0, modelFailure))
	require.Equal(t, FailoverContinue, state.RecordProfitVeto(5402))
	legacyFailure := &service.UpstreamFailoverError{StatusCode: http.StatusServiceUnavailable}
	require.Equal(t, FailoverContinue, state.HandleFailoverError(ctx, unscheduler, 5403, service.PlatformAnthropic, 0, legacyFailure))
	require.Equal(t, FailoverContinue, state.HandleSelectionExhausted(ctx))
	require.Contains(t, state.FailedAccountIDs, int64(5401), "a later legacy 503 must not revive an earlier model rejection")
	require.Contains(t, state.FailedAccountIDs, int64(5402), "profit veto remains binding")
	require.NotContains(t, state.FailedAccountIDs, int64(5403), "ordinary legacy 503 retains its backoff reset")
	require.Empty(t, state.SameAccountRetryCount)
	require.Zero(t, unscheduler.calls)
}

func TestAllChannelModelFailover_GatewayExhaustionReturnsModelNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, platform := range []string{service.PlatformAnthropic, service.PlatformGemini, service.PlatformAntigravity, service.PlatformOpenAI} {
		for _, status := range []int{400, 404, 503} {
			for _, withMessage := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%d/message=%t", platform, status, withMessage), func(t *testing.T) {
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
					body := []byte(`{"error":{"code":"model_not_supported"}}`)
					wantMessage := "The requested model is unavailable on all eligible upstream accounts"
					if withMessage {
						body = []byte(`{"error":{"code":"model_not_supported","message":"The requested model cannot be served."}}`)
						wantMessage = "The requested model cannot be served."
					}
					failure := service.NewUpstreamModelUnavailableFailoverError(status, nil, body)
					(&GatewayHandler{}).handleFailoverExhausted(c, failure, platform, false)
					require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
					require.Equal(t, "model_not_found", gjson.Get(rec.Body.String(), "error.type").String())
					require.Equal(t, "model_not_found", gjson.Get(rec.Body.String(), "error.code").String())
					require.Equal(t, wantMessage, gjson.Get(rec.Body.String(), "error.message").String())
					require.Equal(t, status, c.GetInt(service.OpsUpstreamStatusCodeKey), "ops retains the actual upstream status")
				})
			}
		}
	}
}

func TestAllChannelModelFailover_GatewayStreamingExhaustionIsTerminalModelError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, endpoint := range []string{"/v1/messages", "/v1/responses"} {
		t.Run(endpoint, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, endpoint, nil)
			c.Writer.Header().Set("Content-Type", "text/event-stream")
			_, err := c.Writer.Write([]byte(": keepalive\n\n"))
			require.NoError(t, err)
			c.Writer.Flush()
			failure := service.NewUpstreamModelUnavailableFailoverError(503, nil, []byte(`{"error":{"code":"model_not_supported","message":"The requested model cannot be served."}}`))
			(&GatewayHandler{}).handleFailoverExhausted(c, failure, service.PlatformAnthropic, true)
			require.Equal(t, http.StatusOK, rec.Code, "committed SSE retains its HTTP status")
			require.True(t, strings.HasPrefix(rec.Body.String(), ": keepalive\n\n"))
			require.Contains(t, rec.Body.String(), `"code":"model_not_found"`)
			require.Contains(t, rec.Body.String(), "The requested model cannot be served.")
			require.NotContains(t, rec.Body.String(), `"code":"service_unavailable"`)
			if endpoint == "/v1/responses" {
				require.Contains(t, rec.Body.String(), "response.failed")
			} else {
				require.Contains(t, rec.Body.String(), `"type":"error"`)
			}
		})
	}
}

func TestAllChannelModelFailover_GeminiNativeExhaustionReturnsGoogleNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, status := range []int{400, 404, 503} {
		for _, withMessage := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/message=%t", status, withMessage), func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/gemini-regression:generateContent", nil)
				body := []byte(`{"error":{"code":"model_not_found"}}`)
				wantMessage := "The requested model is unavailable on all eligible upstream accounts"
				if withMessage {
					body = []byte(`{"error":{"code":404,"message":"models/gemini-regression is not found for API version v1beta."}}`)
					wantMessage = "models/gemini-regression is not found for API version v1beta."
				}
				failure := service.NewUpstreamModelUnavailableFailoverError(status, nil, body)
				(&GatewayHandler{}).handleGeminiFailoverExhausted(c, failure)
				require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
				require.Equal(t, int64(http.StatusNotFound), gjson.Get(rec.Body.String(), "error.code").Int())
				require.Equal(t, "NOT_FOUND", gjson.Get(rec.Body.String(), "error.status").String())
				require.Equal(t, wantMessage, gjson.Get(rec.Body.String(), "error.message").String())
				require.Equal(t, "model_not_found", c.GetString(service.OpsLocalErrorTypeKey))
				require.Equal(t, "model_not_found", c.GetString(service.OpsLocalErrorCodeKey))
				require.Equal(t, status, c.GetInt(service.OpsUpstreamStatusCodeKey))
			})
		}
	}
}
