//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
	"github.com/gin-gonic/gin"
)

func TestUpstreamAuditRegressionTransportEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct{ name, payload string }{
		{"actual_flat_stream_read_error", `{"code":"upstream_stream_read_error","message":"Upstream response stream was interrupted","param":null,"sequence_number":0,"type":"error"}`},
		{"nested_stream_read_error", `{"type":"error","error":{"code":"upstream_stream_read_error","message":"Upstream response stream was interrupted"}}`},
		{"nested_http2_error", `{"type":"error","error":{"code":"upstream_http2_stream_error","message":"Upstream HTTP/2 stream failed"}}`},
		{"nested_truncated_error", `{"type":"error","error":{"code":"upstream_stream_truncated","message":"Upstream response stream ended before completion"}}`},
		{"control_typed_server_error", `{"type":"error","error":{"type":"server_error","message":"internal error"}}`},
	}
	for _, tc := range cases {
		for _, passthrough := range []bool{false, true} {
			for _, output := range []bool{false, true} {
				t.Run(tc.name+"/passthrough="+strconv.FormatBool(passthrough)+"/output="+strconv.FormatBool(output), func(t *testing.T) {
					w := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(w)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}}
					provider := int64(27)
					a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, ProviderID: &provider}
					prefix := "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_test\"}}\n\n"
					if output {
						prefix = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"synthetic-test-output\"}\n\n"
					}
					resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(prefix + "data: " + tc.payload + "\n\n"))}
					defer resp.Body.Close()
					var err error
					if passthrough {
						_, err = svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, a, time.Now(), "audit-model", "audit-model")
					} else {
						_, err = svc.handleStreamingResponse(c.Request.Context(), resp, c, a, time.Now(), "audit-model", "audit-model")
					}
					var f *UpstreamFailoverError
					retry := errors.As(err, &f)
					t.Logf("classified_retry=%t actual_retry=%t user_avoid=%t health_failure=%t written=%t err=%T", openAIStreamErrorEventShouldFailover([]byte(tc.payload), extractOpenAISSEErrorMessage([]byte(tc.payload))), retry, providerHealthSessionAvoidance(err), providerHealthFailure(err), c.Writer.Written(), err)
					if retry != !output {
						t.Errorf("transport failure before output should be retryable; output=%t actual_retry=%t", output, retry)
					}
					if output && !providerHealthSessionAvoidance(err) {
						t.Error("committed transport failure should avoid the account for the next user request")
					}
					if retry && c.Writer.Written() {
						t.Error("retryable error must not leak downstream")
					}
				})
			}
		}
	}
}

func TestUpstreamAuditRegressionFreshShortLivedCredentialNotDue(t *testing.T) {
	now := time.Now()
	refreshed := now.Add(-15 * time.Second)
	expires := refreshed.Add(14 * time.Minute)
	access, refresh := "synthetic-access", "synthetic-refresh"
	p := &ent.Sub2APIProvider{ID: 32, ProviderType: "newapi", AuthMode: "browser_session", AccessTokenEncrypted: &access, RefreshTokenEncrypted: &refresh, AccessTokenExpiresAt: &expires, LastTokenRefreshAt: &refreshed}
	due := providerCredentialRefreshDue(p, now)
	t.Logf("since_rotation=%s valid_for=%s due=%t", now.Sub(refreshed), expires.Sub(now), due)
	if due {
		t.Error("fresh short-lived credential should not be rotated again on the next 15-second scan")
	}
}

func TestUpstreamAuditRegressionShortCredentialRunnerDoesNotImmediatelyRefreshAgain(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/user/auth/refresh" {
			serveNewAPIRefreshProfile(w, r)
			return
		}
		calls++
		if calls > 1 {
			w.Header().Set("Retry-After", "900")
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"success":false}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"access_token": "synthetic-fresh-access", "access_expires_at": time.Now().Add(15 * time.Minute).Unix(), "user": map[string]any{"id": 42}}})
	}))
	defer server.Close()
	provider := newAPIRefreshTestProvider(server.URL)
	expired := time.Now().Add(-time.Minute)
	provider.AccessTokenExpiresAt = &expired
	repo := &durableCredentialTestRepo{providerAuthTestRepo: &providerAuthTestRepo{provider: provider}}
	runner := NewSub2APIProviderProbeRunner(&Sub2APIProviderProbeService{providerRepo: repo, tokenCache: sub2api.NewTokenCache(), encryptor: providerAuthTestEncryptor{}}, nil, nil)
	runner.refreshProviderCredentials(context.Background(), provider.ID, time.Now())
	if calls != 1 || repo.persistCalls != 1 {
		t.Fatalf("initial refresh did not succeed: calls=%d persisted=%d", calls, repo.persistCalls)
	}
	runner.refreshProviderCredentials(context.Background(), provider.ID, time.Now().Add(15*time.Second))
	t.Logf("refresh_calls_after_two_scans=%d successful_rotations=%d backoff_saved=%t", calls, repo.persistCalls, repo.state != nil)
	if calls != 1 {
		t.Error("fresh access token must not immediately cause another refresh and 429")
	}
}

func TestProviderCredentialRefreshAdaptiveDeadline(t *testing.T) {
	now := time.Now()
	for _, life := range []time.Duration{time.Second, 30 * time.Second, 14 * time.Minute, time.Hour, 24 * time.Hour} {
		refreshed := now.Add(-life / 2)
		expires := refreshed.Add(life)
		secret := "synthetic-refresh"
		p := &ent.Sub2APIProvider{ProviderType: "newapi", AuthMode: "browser_session", RefreshTokenEncrypted: &secret, AccessTokenExpiresAt: &expires, LastTokenRefreshAt: &refreshed}
		if providerCredentialRefreshDue(p, now) {
			t.Errorf("fresh valid lifetime %s due too soon", life)
		}
		if !providerCredentialRefreshDue(p, expires) {
			t.Errorf("expired lifetime %s must be due", life)
		}
		lead := life / 5
		if lead > 15*time.Minute {
			lead = 15 * time.Minute
		}
		if !providerCredentialRefreshDue(p, expires.Add(-lead)) {
			t.Errorf("lifetime %s must refresh at adaptive deadline", life)
		}
	}
	// Imports have no success timestamp; keep their initial claim deadline.
	expires := now.Add(10 * time.Minute)
	secret := "synthetic-refresh"
	p := &ent.Sub2APIProvider{ProviderType: "newapi", AuthMode: "browser_session", RefreshTokenEncrypted: &secret, AccessTokenExpiresAt: &expires}
	if !providerCredentialRefreshDue(p, now) {
		t.Error("imported short-lived credential should be claimed")
	}
	p.AuthMode = "api_key"
	if providerCredentialRefreshDue(p, now) {
		t.Error("API keys must not enter token refresh")
	}
}

func TestUpstreamAuditRegressionTransportWSBridge(t *testing.T) {
	for _, code := range []string{OpenAIUpstreamStreamReadErrorCode, OpenAIUpstreamHTTP2StreamErrorCode, OpenAIUpstreamStreamTruncatedCode} {
		for _, prefix := range []struct {
			name, data string
			retry      bool
		}{
			{"metadata", `{"type":"response.created","response":{"id":"resp_synthetic"}}`, true},
			{"text", `{"type":"response.output_text.delta","delta":"synthetic"}`, false},
			{"tool", `{"type":"response.function_call_arguments.delta","delta":"{}"}`, false},
			{"observed_usage", `{"type":"response.in_progress","response":{"usage":{"input_tokens":12,"output_tokens":1}}}`, false},
		} {
			t.Run(code+"/"+prefix.name, func(t *testing.T) {
				body := "data: " + prefix.data + "\n\ndata: {\"type\":\"error\",\"code\":\"" + code + "\",\"message\":\"upstream interrupted\"}\n\n"
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
				provider := int64(18)
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, ProviderID: &provider}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
				payload := []byte(`{"type":"response.create","model":"test-model","input":"synthetic"}`)
				writes := 0
				result, err := svc.proxyOpenAIWSHTTPBridgeTurn(context.Background(), c, account, "synthetic-token", payload, len(payload), "test-model", "", "", "", "", 1, nil, func([]byte) error { writes++; return nil })
				var failover *UpstreamFailoverError
				if errors.As(err, &failover) != prefix.retry {
					t.Errorf("retry=%t want=%t err=%v", errors.As(err, &failover), prefix.retry, err)
				}
				if prefix.retry && writes != 0 {
					t.Error("safe internal retry leaked an error to the user")
				}
				if prefix.name == "observed_usage" && (result == nil || result.Usage.InputTokens != 12) {
					t.Error("observed paid usage must be retained")
				}
			})
		}
	}
}

func TestUpstreamAuditRegressionTransportWSClassification(t *testing.T) {
	for _, code := range []string{OpenAIUpstreamStreamReadErrorCode, OpenAIUpstreamHTTP2StreamErrorCode, OpenAIUpstreamStreamTruncatedCode} {
		for _, raw := range []string{`{"type":"error","code":"` + code + `","message":"interrupted"}`, `{"type":"error","error":{"code":"` + code + `","message":"interrupted"}}`} {
			reason, retry := classifyOpenAIWSErrorEvent([]byte(raw))
			if !retry || reason != "upstream_error_event" {
				t.Errorf("transport WS failure not recognized: %s", raw)
			}
			if openAIWSPayloadTransientStatus([]byte(raw)) != 502 {
				t.Errorf("transport error missing next-request health signal: %s", raw)
			}
		}
		for _, raw := range []string{`{"type":"error","code":"` + code + `","status":400}`, `{"type":"error","error":{"code":"` + code + `","type":"content_policy_violation"}}`} {
			if _, retry := classifyOpenAIWSErrorEvent([]byte(raw)); retry {
				t.Errorf("explicit request/policy failure replayed: %s", raw)
			}
		}
	}
}

type staleScheduledCredentialSnapshotRepo struct {
	*providerAuthTestRepo
	stale *ent.Sub2APIProvider
	reads int
}

func (r *staleScheduledCredentialSnapshotRepo) GetByID(ctx context.Context, id int64) (*ent.Sub2APIProvider, error) {
	r.reads++
	if r.reads == 1 {
		return r.stale, nil
	}
	return r.providerAuthTestRepo.GetByID(ctx, id)
}
func TestUpstreamAuditRegressionRefreshRechecksAfterOperationGate(t *testing.T) {
	now := time.Now()
	provider := newAPIRefreshTestProvider("http://127.0.0.1:1")
	refreshed, expires := now.Add(-time.Second), now.Add(time.Hour)
	provider.LastTokenRefreshAt = &refreshed
	provider.AccessTokenExpiresAt = &expires
	stale := *provider
	expired := now.Add(-time.Minute)
	stale.AccessTokenExpiresAt = &expired
	repo := &staleScheduledCredentialSnapshotRepo{providerAuthTestRepo: &providerAuthTestRepo{provider: provider}, stale: &stale}
	runner := NewSub2APIProviderProbeRunner(&Sub2APIProviderProbeService{providerRepo: repo}, nil, nil)
	runner.refreshProviderCredentials(context.Background(), provider.ID, now)
	if repo.reads < 2 {
		t.Error("scheduler failed to re-read credentials under the operation gate")
	}
	if repo.persistCalls != 0 || repo.authError != nil {
		t.Error("a completed rotation must not be refreshed or turned into a new auth error")
	}
}
