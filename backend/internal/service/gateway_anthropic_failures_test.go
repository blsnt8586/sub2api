//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

const anthropicConcurrencyTestBody = `{"type":"error","error":{"code":"gateway_concurrency_limit","message":"Concurrency limit exceeded for account, please retry later","type":"rate_limit_error"}}`

func TestAnthropicAccountConcurrencySkipsBothRetryBudgets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{"native", "passthrough", "oauth", "budget_retry", "chat/completions", "responses"} {
		t.Run(path, func(t *testing.T) {
			upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{
				StatusCode: 429, Header: http.Header{"X-Request-Id": {"concurrency-full"}},
				Body: io.NopCloser(strings.NewReader(anthropicConcurrencyTestBody)),
			}}}
			svc := &GatewayService{
				cfg: &config.Config{}, httpUpstream: upstream,
				tlsFPProfileService: &TLSFingerprintProfileService{}, rateLimitService: &RateLimitService{},
			}
			a := newAnthropicAPIKeyAccountForTest()
			a.Extra["anthropic_passthrough"] = path == "passthrough"
			a.Credentials["pool_mode"] = true
			a.Credentials["pool_mode_retry_count"] = 3
			a.Credentials["custom_error_codes_enabled"] = true
			a.Credentials["custom_error_codes"] = []any{401, 403, 500, 502, 503}
			if path == "oauth" {
				a.Type = AccountTypeOAuth
				a.Credentials["access_token"] = "test-token"
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			body := []byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hello"}]}`)
			wantCalls := 1
			if path == "budget_retry" {
				svc.settingService = NewSettingService(&providerHealthBreakerSettingsRepo{}, svc.cfg)
				body = []byte(`{"model":"claude-sonnet-4-5","stream":true,"thinking":{"type":"enabled","budget_tokens":500},"max_tokens":512,"messages":[{"role":"user","content":"hello"}]}`)
				upstream.responses = append([]*http.Response{{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"thinking budget_tokens must be greater than or equal to 1024"}}`))}}, upstream.responses...)
				wantCalls = 2
			}
			var result *ForwardResult
			var err error
			switch path {
			case "chat/completions":
				result, err = svc.ForwardAsChatCompletions(context.Background(), c, a, body, nil)
			case "responses":
				result, err = svc.ForwardAsResponses(context.Background(), c, a, []byte(`{"model":"claude-sonnet-4-5","stream":true,"input":"hello"}`), nil)
			default:
				parsed, parseErr := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
				require.NoError(t, parseErr)
				result, err = svc.Forward(context.Background(), c, a, parsed)
			}
			var failover *UpstreamFailoverError
			require.ErrorAs(t, err, &failover)
			require.Equal(t, 429, failover.StatusCode)
			require.Equal(t, anthropicAccountConcurrencyReason, failover.Reason)
			require.JSONEq(t, anthropicConcurrencyTestBody, string(failover.ResponseBody))
			require.False(t, failover.RetryableOnSameAccount)
			require.Equal(t, wantCalls, upstream.callCount, "must bypass service retries even when custom errors exclude 429")
			require.False(t, c.Writer.Written())
			require.Nil(t, result)
			require.False(t, providerHealthFailure(err), "capacity is not account failure evidence")
			require.True(t, providerHealthSessionAvoidance(err))
		})
	}
}

func newAnthropicFailureHealthTestService(t *testing.T) (*GatewayService, *providerHealthRecordingCache, *Account) {
	t.Helper()
	providerID := int64(18)
	a := newAnthropicAPIKeyAccountForTest()
	a.ProviderID = &providerID
	a.Priority = 1
	backup := newAnthropicAPIKeyAccountForTest()
	backup.ID = a.ID + 1
	backup.Priority = 2
	repo := &mockAccountRepoForPlatform{accounts: []Account{*a, *backup}, accountsByID: map[int64]*Account{a.ID: a, backup.ID: backup}}
	state := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Minute, time.Minute)}
	health.policies.SetDefault("201", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
	svc := &GatewayService{
		cfg: &config.Config{}, accountRepo: repo, cache: &mockGatewayCacheForPlatform{},
		rateLimitService: &RateLimitService{providerHealth: health}, tlsFPProfileService: &TLSFingerprintProfileService{},
	}
	return svc, state, a
}

func anthropicHealthTestContext(user int64) context.Context {
	return WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, user))
}

func requireAnthropicHealthSelection(t *testing.T, svc *GatewayService, user int64, session string, want int64) {
	t.Helper()
	ctx := anthropicHealthTestContext(user)
	require.NoError(t, svc.cache.SetSessionAccountID(ctx, 0, session, 201, time.Hour))
	selection, err := svc.SelectAccountWithLoadAwareness(ctx, nil, session, "claude-sonnet-4-5", nil, "", user)
	require.NoError(t, err)
	require.NotNil(t, selection)
	require.Equal(t, want, selection.Account.ID)
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

func TestAnthropicConcurrencyAvoidsUserWithoutCountingGlobalFailure(t *testing.T) {
	svc, state, a := newAnthropicFailureHealthTestService(t)
	for user := int64(1); user <= 4; user++ {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		failure := svc.anthropicAccountConcurrencyFailover(c, a, &http.Response{
			StatusCode: 429, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(anthropicConcurrencyTestBody)),
		}, true)
		require.NotNil(t, failure)
		svc.ObserveProviderRequestHealth(anthropicHealthTestContext(user), c, a, nil, "sticky", time.Now(), nil, failure)
	}
	require.Len(t, state.events, 4)
	for _, event := range state.events {
		require.True(t, event.AvoidSession)
		require.False(t, event.Failed)
		require.False(t, event.Degraded)
	}
	for _, session := range []string{"sticky", "new-session", ""} {
		requireAnthropicHealthSelection(t, svc, 1, session, 202)
	}
	requireAnthropicHealthSelection(t, svc, 5, "sticky", 201)
}

func TestAnthropicStreamFailurePreservesUsageAndMovesNextRequest(t *testing.T) {
	const partial = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":11,\"cache_read_input_tokens\":7}}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"partial\"}}\n\n" +
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":5}}\n\n"
	for _, passthrough := range []bool{false, true} {
		for _, outcome := range []string{"missing_terminal", "read_error", "client_canceled", "complete"} {
			t.Run(fmt.Sprintf("passthrough=%v/%s", passthrough, outcome), func(t *testing.T) {
				svc, state, a := newAnthropicFailureHealthTestService(t)
				a.Extra["anthropic_passthrough"] = passthrough
				var body io.ReadCloser = io.NopCloser(strings.NewReader(partial))
				switch outcome {
				case "read_error":
					body = &streamReadCloser{payload: []byte(partial), err: io.ErrUnexpectedEOF}
				case "client_canceled":
					body = &streamReadCloser{payload: []byte(partial), err: context.Canceled}
				case "complete":
					body = io.NopCloser(strings.NewReader(partial + "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
				}
				upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: body}}}
				svc.httpUpstream = upstream
				ctx := anthropicHealthTestContext(1)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
				parsed, err := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hello"}]}`)), PlatformAnthropic)
				require.NoError(t, err)
				started := time.Now()
				result, forwardErr := svc.Forward(ctx, c, a, parsed)
				require.Equal(t, 1, upstream.callCount)
				require.Contains(t, rec.Body.String(), "partial")
				require.NotNil(t, result)
				require.Equal(t, 11, result.Usage.InputTokens)
				require.Equal(t, 7, result.Usage.CacheReadInputTokens)
				require.Equal(t, 5, result.Usage.OutputTokens)
				var failover *UpstreamFailoverError
				require.False(t, errors.As(forwardErr, &failover), "committed output cannot enter the replay branch")
				svc.ObserveProviderRequestHealth(ctx, c, a, nil, "sticky", started, result, forwardErr)
				switch outcome {
				case "missing_terminal", "read_error":
					require.Error(t, forwardErr)
					require.Len(t, state.events, 1)
					require.True(t, state.events[0].Failed)
					for _, session := range []string{"sticky", "new-session", ""} {
						requireAnthropicHealthSelection(t, svc, 1, session, 202)
					}
				case "client_canceled":
					require.ErrorIs(t, forwardErr, context.Canceled)
					require.True(t, result.ClientDisconnect)
					require.Empty(t, state.events)
					requireAnthropicHealthSelection(t, svc, 1, "sticky", 201)
				case "complete":
					require.NoError(t, forwardErr)
					require.Len(t, state.events, 1)
					require.False(t, state.events[0].Failed)
					requireAnthropicHealthSelection(t, svc, 1, "sticky", 201)
				}
				requireAnthropicHealthSelection(t, svc, 2, "sticky", 201)
			})
		}
	}
}

func TestAnthropicStreamEmptyBeforeOutputFailsOver(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, readErr := range []error{nil, io.ErrUnexpectedEOF} {
			t.Run(fmt.Sprintf("passthrough=%v/error=%v", passthrough, readErr), func(t *testing.T) {
				svc := &GatewayService{cfg: &config.Config{}, rateLimitService: &RateLimitService{}}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
				resp := &http.Response{Header: http.Header{}, Body: &streamReadCloser{err: readErr}}
				var result *streamingResult
				var err error
				if passthrough {
					result, err = svc.handleStreamingResponseAnthropicAPIKeyPassthrough(context.Background(), resp, c, &Account{ID: 1}, time.Now(), "claude-sonnet-4-5")
				} else {
					result, err = svc.handleStreamingResponse(context.Background(), resp, c, &Account{ID: 1}, time.Now(), "claude-sonnet-4-5", "claude-sonnet-4-5", false)
				}
				var failover *UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.Equal(t, 502, failover.StatusCode)
				require.Equal(t, readErr != nil, failover.RetryableOnSameAccount)
				require.Nil(t, result)
				require.False(t, c.Writer.Written(), "empty passthrough must not commit HTTP 200 just to flush EOF")
			})
		}
	}
}

func TestAnthropicClientDisconnectDoesNotPoisonHealth(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	result, err := anthropicStreamFailure(context.Background(), c, &streamingResult{usage: &ClaudeUsage{InputTokens: 11}, clientDisconnect: true}, &net.OpError{Op: "read", Net: "tcp", Err: io.ErrUnexpectedEOF})
	require.True(t, result.clientDisconnect)
	require.False(t, providerHealthFailure(err), "a wrapped network error after client disconnect is not account failure")
	require.False(t, providerHealthSessionAvoidance(err))
}

func TestAnthropicConcurrencyClassificationRequiresExplicitCode(t *testing.T) {
	svc := &GatewayService{}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	a := newAnthropicAPIKeyAccountForTest()
	for _, body := range []string{
		`{"error":{"code":"rate_limit_exceeded","message":"Concurrency limit exceeded for account"}}`,
		`{"error":{"code":"gateway_queue_full","message":"Too many pending requests"}}`,
		`{"error":{"message":"gateway_concurrency_limit"}}`,
		`{"error":{"code":"gateway_concurrency_limit"}`, "",
	} {
		resp := &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(body))}
		require.Nil(t, svc.anthropicAccountConcurrencyFailover(c, a, resp, false))
		preserved, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, body, string(preserved))
	}
}

func TestManagedAnthropicTimeoutDoesNotRunAccountWidePenalty(t *testing.T) {
	svc, state, a := newAnthropicFailureHealthTestService(t)
	// This stub panics if the legacy settings path runs. Managed health owns the
	// timeout and must wait for distinct-user evidence before stopping an account.
	svc.rateLimitService.settingService = NewSettingService(&antigravitySettingRepoStub{}, svc.cfg)
	require.False(t, svc.rateLimitService.HandleStreamTimeout(anthropicHealthTestContext(1), a, "claude-sonnet-4-5"))
	require.Empty(t, state.events, "the forwarding handler records the final outcome once")
}

func TestAnthropicCompatibilityStreamFailureMovesNextRequest(t *testing.T) {
	for _, endpoint := range []string{"chat/completions", "responses"} {
		t.Run(endpoint, func(t *testing.T) {
			svc, state, a := newAnthropicFailureHealthTestService(t)
			svc.httpUpstream = &queuedHTTPUpstreamStub{responses: []*http.Response{{
				StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(anthropicStreamTruncatedBeforeMessageDelta())),
			}}}
			ctx := anthropicHealthTestContext(1)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, nil).WithContext(ctx)
			var result *ForwardResult
			var err error
			started := time.Now()
			if endpoint == "chat/completions" {
				result, err = svc.ForwardAsChatCompletions(ctx, c, a, []byte(`{"model":"claude-sonnet-4-5","stream":true,"messages":[{"role":"user","content":"hello"}]}`), nil)
			} else {
				result, err = svc.ForwardAsResponses(ctx, c, a, []byte(`{"model":"claude-sonnet-4-5","stream":true,"input":"hello"}`), nil)
			}
			require.ErrorContains(t, err, "missing terminal event")
			require.NotNil(t, result)
			require.Equal(t, 20, result.Usage.InputTokens)
			var failover *UpstreamFailoverError
			require.False(t, errors.As(err, &failover))
			svc.ObserveProviderRequestHealth(ctx, c, a, nil, "sticky", started, result, err)
			require.Len(t, state.events, 1)
			require.True(t, state.events[0].Failed)
			requireAnthropicHealthSelection(t, svc, 1, "sticky", 202)
			requireAnthropicHealthSelection(t, svc, 2, "sticky", 201)
		})
	}
}

func TestAnthropicCompatibilityStreamHealthClassification(t *testing.T) {
	for _, tc := range []struct {
		name        string
		readErr     error
		wantFailure bool
	}{
		{"missing_terminal", io.EOF, true},
		{"read_error", io.ErrUnexpectedEOF, true},
		{"idle", errAnthropicNativeStreamIdle, true},
		{"canceled", context.Canceled, false},
		{"typed_deadline_cancellation", context.DeadlineExceeded, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := &anthropicCompatStream{sawMessageStart: true, readErr: tc.readErr, pump: &anthropicNativeLinePump{interval: time.Second}}
			failure := stream.failure()
			require.NotNil(t, failure)
			require.Equal(t, tc.wantFailure, providerHealthFailure(failure.err))
			if tc.readErr != io.EOF {
				require.ErrorIs(t, failure.err, tc.readErr)
			}
		})
	}
}
