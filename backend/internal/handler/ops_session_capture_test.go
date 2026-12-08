package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const opsSnapshotSample = `{"instructions":"hidden-system","previous_response_id":"hidden-response","input":[{"role":"system","content":"hidden-system"},{"role":"user","content":[{"type":"input_image","image_url":"hidden-image"},{"type":"input_text","text":"Contact me at case@example.org"}]},{"type":"function_call","call_id":"hidden-call","arguments":"hidden-args"},{"type":"function_call_output","call_id":"hidden-call","output":"hidden-output"},{"type":"reasoning","encrypted_content":"hidden-ciphertext"},{"role":"assistant","content":"Authorization: Bearer hidden-token"}]}`

func TestOpsSessionCaptureErrorPaths(t *testing.T) {
	for _, tc := range []struct {
		name, code                     string
		status                         int
		enabled, wantLog, wantSnapshot bool
	}{
		{"SSE-terminal", "encrypted_context_invalid", 200, true, true, true},
		{"http-400", "invalid_encrypted_content", 400, true, true, true},
		{"other-error", "invalid_request", 400, true, true, true},
		{"ordinary-upstream", "upstream_error", 502, true, true, true},
		{"ordinary-SSE", "upstream_error", 200, true, true, true},
		{"client-cancel", "", 499, true, true, true},
		{"success", "", 200, true, false, false},
		{"disabled", "encrypted_context_invalid", 200, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupOpsErrorLogTestQueue(t, 1)
			ops := service.NewOpsService(nil, &ingressRejectSettingRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			cfg := ops.OpsAdvancedSettingsSnapshot()
			cfg.CaptureErrorSessions = tc.enabled
			_, err := ops.UpdateOpsAdvancedSettings(context.Background(), &cfg)
			require.NoError(t, err)
			t.Cleanup(func() { ops.SetMonitoringEnabled(false) })
			router := gin.New()
			router.Use(OpsErrorLoggerMiddleware(ops))
			router.POST("/v1/responses", func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{User: &service.User{ID: 26}})
				attachOpsSessionBody(c, []byte(opsSnapshotSample))
				errBody := `{"error":{"code":"` + tc.code + `","type":"invalid_request_error","message":"failed"}}`
				switch {
				case tc.status >= 400:
					c.Data(tc.status, "application/json", []byte(errBody))
				case tc.code != "":
					c.Data(200, "text/event-stream", []byte("event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":"+errBody+"}\n\n"))
				default:
					c.Data(200, "application/json", []byte(`{"ok":true}`))
				}
			})
			r := httptest.NewRequest("POST", "/v1/responses", nil)
			r = r.WithContext(context.WithValue(r.Context(), ctxkey.RequestID, "ops-session-rid"))
			r.Header.Set("session_id", "hidden-session")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			require.Equal(t, tc.status, w.Code)
			if !tc.wantLog {
				require.Empty(t, opsErrorLogQueue)
				return
			}
			require.Len(t, opsErrorLogQueue, 1)
			entry := (<-opsErrorLogQueue).entry
			raw := []byte(entry.SessionSnapshot)
			if !tc.wantSnapshot {
				require.Empty(t, raw)
				return
			}
			var snap opsSessionSnapshot
			require.NoError(t, json.Unmarshal(raw, &snap))
			require.Equal(t, entry.CreatedAt.Add(service.OpsSessionSnapshotTTL).UnixMicro(), snap.ExpiresAt.UnixMicro())
			require.Equal(t, 6, snap.ItemCount)
			require.Equal(t, 1, snap.EncryptedCount)
			require.NotEmpty(t, snap.Session)
			require.NotEmpty(t, snap.LastEncrypted)
			require.NotEmpty(t, snap.Previous)
			ctx := gjson.ParseBytes(snap.Context)
			require.Equal(t, ctx.Get("input.2.call_id").Str, ctx.Get("input.3.call_id").Str)
			require.NotEmpty(t, ctx.Get("input.2.call_id").Str)
			require.Contains(t, ctx.Get("input.1.content.1.text").Str, "Contact me")
			require.Equal(t, "hidden-system", ctx.Get("instructions").Str)
			require.Equal(t, "hidden-output", ctx.Get("input.3.output").Str)
			require.Equal(t, "hidden-args", ctx.Get("input.2.arguments").Str)
			for _, secret := range []string{"hidden-ciphertext", "hidden-response", "hidden-call", "hidden-session", "hidden-image", "hidden-token", "example.org"} {
				require.NotContains(t, string(raw), secret)
			}
			require.NotContains(t, entry.ErrorBody, "Contact me")
		})
	}
}

func TestOpsSessionSnapshotBounds(t *testing.T) {
	var snapshot opsSessionSnapshot
	text := strings.Repeat("full line ", 1000) + "last character"
	snapshot.extract([]byte(`{"input":[{"role":"developer","content":"` + text + `"},` + strings.Repeat(`{"role":"user","content":"hello"},`, 8192) + `{"role":"user","content":"final"}]}`))
	require.Empty(t, snapshot.Omitted)
	require.Equal(t, 8194, snapshot.ItemCount)
	root := gjson.ParseBytes(snapshot.Context)
	require.Equal(t, text, root.Get("input.0.content").Str)
	require.Equal(t, "final", root.Get("input.8193.content").Str)
	require.Equal(t, int64(8194), root.Get("input.#").Int())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	pending := &pendingOpsSession{}
	c.Set(opsPendingSessionKey, pending)
	attachOpsSessionBody(c, make([]byte, opsSnapshotMaxBody+1))
	require.Nil(t, pending.body)
	require.Equal(t, opsSnapshotMaxBody+1, pending.bodyBytes)
	var oversized opsSessionSnapshot
	oversized.extract([]byte(`{"input":"` + strings.Repeat("<", opsSnapshotMaxContext/6+1) + `"}`))
	require.Equal(t, "context_size_limit", oversized.Omitted)
	require.Empty(t, oversized.Context)
}

func TestOpsSessionSnapshotToolContext(t *testing.T) {
	var snap opsSessionSnapshot
	snap.extract([]byte(`{"instructions":"check","metadata":{"unrelated":"DO-NOT-STORE"},"tools":[{"type":"function","name":"lookup","headers":{"X-Secret":"DO-NOT-STORE"}}],"input":[{"type":"function_call","arguments":"{\"search\":\"term\",\"password\":\"DO-NOT-STORE\"}"},{"type":"function_call_output","output":"{\"data\":[\"result\"],\"cookie\":\"DO-NOT-STORE\"}"},{"role":"user","content":"first line\nAuthorization: Bearer DO-NOT-STORE\nlast line"}]}`))
	require.Empty(t, snap.Omitted)
	root := gjson.ParseBytes(snap.Context)
	require.NotContains(t, string(snap.Context), "DO-NOT-STORE")
	require.Equal(t, "lookup", root.Get("tools.0.name").Str)
	require.JSONEq(t, `{"search":"term","password":"[redacted]"}`, root.Get("input.0.arguments").Str)
	require.JSONEq(t, `{"data":["result"],"cookie":"[redacted]"}`, root.Get("input.1.output").Str)
	require.Equal(t, "first line\n[redacted]\nlast line", root.Get("input.2.content").Str)
}

func TestOpsSessionSnapshotQueuePressurePreservesError(t *testing.T) {
	setupOpsErrorLogTestQueue(t, 1)
	opsErrorLogQueueBytes.Store(opsErrorLogMaxQueueBytes - 2048)
	entry := &service.OpsInsertErrorLogInput{CreatedAt: time.Now(), RequestID: "failed-request", SessionSnapshot: `{"error_code":"invalid_encrypted_content","body_bytes":8192,"request_context":{"input":"` + strings.Repeat("x", 8192) + `"}}`}
	enqueueOpsErrorLog(&service.OpsService{}, entry)
	require.Len(t, opsErrorLogQueue, 1)
	saved := (<-opsErrorLogQueue).entry
	require.Equal(t, "failed-request", saved.RequestID)
	require.Equal(t, "queue_pressure", gjson.Get(saved.SessionSnapshot, "omitted_reason").Str)
	require.EqualValues(t, 8192, gjson.Get(saved.SessionSnapshot, "body_bytes").Int())
	require.Equal(t, "invalid_encrypted_content", gjson.Get(saved.SessionSnapshot, "error_code").Str)
}

func TestOpsSessionCaptureAllProtocolsAndFailures(t *testing.T) {
	for _, tc := range []struct {
		name, path, body, field string
		status                  int
	}{
		{"responses", "/v1/responses", `{"model":"test","input":[{"role":"user","content":"original-input"}]}`, "input", 502},
		{"chat", "/v1/chat/completions", `{"model":"test","messages":[{"role":"user","content":"original-input"}]}`, "messages", 403},
		{"claude", "/v1/messages", `{"system":"original-system","messages":[{"role":"user","content":"original-input"}]}`, "messages", 500},
		{"gemini", "/v1beta/models/test:generateContent", `{"systemInstruction":{"parts":[{"text":"original-system"}]},"contents":[{"role":"user","parts":[{"text":"original-input"}]}]}`, "contents", 429},
		{"count-tokens", "/v1/messages/count_tokens", `{"messages":[{"role":"user","content":"original-input"}]}`, "messages", 404},
		{"canceled", "/v1/responses", `{"input":"original-input"}`, "input", 499},
		{"invalid-json", "/v1/messages", `{"messages":`, "", 400},
		{"no-body", "/v1/responses", ``, "", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupOpsErrorLogTestQueue(t, 1)
			before := opsSnapshotPendingBytes.Load()
			ops := service.NewOpsService(nil, &ingressRejectSettingRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			router := gin.New()
			router.Use(OpsErrorLoggerMiddleware(ops))
			router.POST(tc.path, func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{User: &service.User{ID: 26}})
				original, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
				require.NoError(t, err)
				c.Request.Body = pkghttputil.NewPrereadBody([]byte(`{"model":"rewritten","input":"DO-NOT-CAPTURE-REWRITE"}`))
				_, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
				require.NoError(t, err)
				require.Equal(t, tc.body, string(original))
				if tc.status == 499 {
					ctx, cancel := context.WithCancel(c.Request.Context())
					cancel()
					c.Request = c.Request.WithContext(ctx)
				}
				c.JSON(tc.status, gin.H{"error": gin.H{"type": "upstream_error", "message": "failed"}})
			})
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			router.ServeHTTP(httptest.NewRecorder(), req)
			require.Equal(t, before, opsSnapshotPendingBytes.Load(), "all retained body capacity must be released")
			require.Len(t, opsErrorLogQueue, 1)
			entry := (<-opsErrorLogQueue).entry
			require.NotEmpty(t, entry.SessionSnapshot)
			var snap opsSessionSnapshot
			require.NoError(t, json.Unmarshal([]byte(entry.SessionSnapshot), &snap))
			require.Equal(t, tc.status, snap.Status)
			require.Equal(t, tc.path, snap.RequestPath)
			require.NotContains(t, entry.SessionSnapshot, "DO-NOT-CAPTURE-REWRITE")
			switch tc.name {
			case "invalid-json":
				require.Equal(t, "invalid_context", snap.Omitted)
			case "no-body":
				require.Equal(t, "no_body", snap.Omitted)
			default:
				require.Empty(t, snap.Omitted)
				require.Equal(t, tc.field, snap.InputField)
				require.Contains(t, string(snap.Context), "original-input")
			}
		})
	}
}

func TestOpsSessionSnapshotGeminiAttachmentRedaction(t *testing.T) {
	var snap opsSessionSnapshot
	snap.extract([]byte(`{"contents":[{"parts":[{"text":"keep-text"},{"inlineData":{"mimeType":"image/png","data":"SECRET-MEDIA"}},{"fileData":{"fileUri":"SECRET-URL"}},{"functionCall":{"name":"read","args":{"password":"SECRET-PASSWORD"}}},{"functionResponse":{"name":"read","response":{"output":"keep-result"}}}]}],"cachedContent":"SECRET-CACHE-ID"}`))
	require.Empty(t, snap.Omitted)
	require.Equal(t, "contents", snap.InputField)
	require.NotContains(t, string(snap.Context), "SECRET-")
	require.Contains(t, string(snap.Context), "keep-text")
	require.Contains(t, string(snap.Context), "keep-result")
}

func TestOpsSessionCaptureNeverReadsFailedOrUnauthenticatedBody(t *testing.T) {
	for _, authenticated := range []bool{false, true} {
		t.Run(map[bool]string{false: "unauthenticated", true: "authenticated"}[authenticated], func(t *testing.T) {
			setupOpsErrorLogTestQueue(t, 1)
			ops := service.NewOpsService(nil, &ingressRejectSettingRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			router := gin.New()
			router.Use(OpsErrorLoggerMiddleware(ops))
			router.POST("/v1/messages", func(c *gin.Context) {
				if authenticated {
					c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{User: &service.User{ID: 26}})
				}
				c.JSON(502, gin.H{"error": gin.H{"type": "upstream_error", "message": "failed before body read"}})
			})
			req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			req.Body = opsNeverReadBody{}
			req.ContentLength = 100
			router.ServeHTTP(httptest.NewRecorder(), req)
			require.Len(t, opsErrorLogQueue, 1)
			entry := (<-opsErrorLogQueue).entry
			if authenticated {
				require.Equal(t, "body_not_read", gjson.Get(entry.SessionSnapshot, "omitted_reason").Str)
			} else {
				require.Empty(t, entry.SessionSnapshot)
			}
		})
	}
}

type opsNeverReadBody struct{}

func (opsNeverReadBody) Read([]byte) (int, error) {
	panic("diagnostics must not read request body after failure")
}
func (opsNeverReadBody) Close() error { return nil }

func TestOpsSessionCaptureWSTurnsKeepTheirOwnContext(t *testing.T) {
	setupOpsErrorLogTestQueue(t, 2)
	ops := service.NewOpsService(nil, &ingressRejectSettingRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(OpsErrorLoggerMiddleware(ops))
	router.GET("/v1/responses", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{User: &service.User{ID: 26}})
		service.SetOpenAIClientTransport(c, service.OpenAIClientTransportWS)
		for turn := 1; turn <= 2; turn++ {
			service.BeginOpsStreamTurn(c, turn)
			input := "first-turn"
			if turn == 2 {
				input = "second-turn"
			}
			resetOpsSessionBody(c, []byte(`{"input":"`+input+`"}`))
			service.MarkOpsStreamFailure(c, "upstream_error", "upstream_error", "failed", 502)
		}
		resetOpsSessionBody(c, []byte(`{"input":"later-success-DO-NOT-CAPTURE"}`))
		c.Status(200)
	})
	before := opsSnapshotPendingBytes.Load()
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/responses", nil))
	require.Equal(t, before, opsSnapshotPendingBytes.Load())
	require.Len(t, opsErrorLogQueue, 2)
	for _, expected := range []string{"first-turn", "second-turn"} {
		entry := (<-opsErrorLogQueue).entry
		require.Equal(t, expected, gjson.Get(entry.SessionSnapshot, "request_context.input").Str)
		require.NotContains(t, entry.SessionSnapshot, "DO-NOT-CAPTURE")
		expires, err := time.Parse(time.RFC3339Nano, gjson.Get(entry.SessionSnapshot, "expires_at").Str)
		require.NoError(t, err)
		require.True(t, expires.Equal(entry.CreatedAt.Add(service.OpsSessionSnapshotTTL)), "WS retention starts at the failed turn, not connection close")
	}
}

func TestOpsSessionCapturePendingBudget(t *testing.T) {
	before := opsSnapshotPendingBytes.Load()
	opsSnapshotPendingBytes.Store(opsSnapshotPendingBudget)
	defer opsSnapshotPendingBytes.Store(before)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	p := &pendingOpsSession{}
	c.Set(opsPendingSessionKey, p)
	attachOpsSessionBody(c, []byte(`{"input":"not-retained"}`))
	require.Nil(t, p.body)
	require.Equal(t, "capture_busy", p.omitted)
	require.Zero(t, p.reserved)
	userID := int64(26)
	entry := &service.OpsInsertErrorLogInput{UserID: &userID, StatusCode: 502, CreatedAt: time.Now()}
	captureOpsErrorSession(c, entry, "upstream_error")
	require.Equal(t, "capture_busy", gjson.Get(entry.SessionSnapshot, "omitted_reason").Str)
}

func TestOpsSessionCaptureWSSnapshotsSharePendingBudget(t *testing.T) {
	setupOpsErrorLogTestQueue(t, 1)
	ops := service.NewOpsService(nil, &ingressRejectSettingRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(OpsErrorLoggerMiddleware(ops))
	router.GET("/v1/responses", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{User: &service.User{ID: 26}})
		service.SetOpenAIClientTransport(c, service.OpenAIClientTransportWS)
		service.BeginOpsStreamTurn(c, 1)
		resetOpsSessionBody(c, []byte(`{"input":"must-not-be-retained-under-pressure"}`))
		occupied := opsSnapshotPendingBudget - opsSnapshotPendingBytes.Load()
		opsSnapshotPendingBytes.Add(occupied)
		defer opsSnapshotPendingBytes.Add(-occupied)
		service.MarkOpsStreamFailure(c, "upstream_error", "upstream_error", "failed", 502)
		c.Status(200)
	})
	before := opsSnapshotPendingBytes.Load()
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/responses", nil))
	require.Equal(t, before, opsSnapshotPendingBytes.Load())
	require.Len(t, opsErrorLogQueue, 1)
	entry := (<-opsErrorLogQueue).entry
	require.Equal(t, "queue_pressure", gjson.Get(entry.SessionSnapshot, "omitted_reason").Str)
	require.NotContains(t, entry.SessionSnapshot, "must-not-be-retained")
}

func TestOpsSessionCaptureChargesRetainedCapacity(t *testing.T) {
	before := opsSnapshotPendingBytes.Load()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	p := &pendingOpsSession{}
	c.Set(opsPendingSessionKey, p)
	buffer := make([]byte, 4096)
	copy(buffer, `{"input":"small"}`)
	attachOpsSessionBody(c, buffer[:len(`{"input":"small"}`)])
	require.EqualValues(t, cap(buffer), p.reserved)
	require.Equal(t, before+int64(cap(buffer)), opsSnapshotPendingBytes.Load())
	p.releaseBody()
	require.Equal(t, before, opsSnapshotPendingBytes.Load())
}

func TestOpsSessionCaptureIncludesFilteredFinalFailures(t *testing.T) {
	for _, wireStatus := range []int{200, 502} {
		for _, enabled := range []bool{false, true} {
			t.Run(fmt.Sprintf("status=%d/capture=%t", wireStatus, enabled), func(t *testing.T) {
				setupOpsErrorLogTestQueue(t, 1)
				ops := service.NewOpsService(nil, &ingressRejectSettingRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				cfg := ops.OpsAdvancedSettingsSnapshot()
				cfg.CaptureErrorSessions = enabled
				_, err := ops.UpdateOpsAdvancedSettings(context.Background(), &cfg)
				require.NoError(t, err)
				router := gin.New()
				router.Use(OpsErrorLoggerMiddleware(ops))
				router.POST("/v1/responses", func(c *gin.Context) {
					c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{User: &service.User{ID: 26}})
					_, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
					require.NoError(t, err)
					c.Set(service.OpsSkipPassthroughKey, true)
					if wireStatus == 200 {
						service.MarkOpsStreamFailure(c, "upstream_error", "upstream_error", "filtered-failure", 502)
						c.Status(200)
					} else {
						c.JSON(wireStatus, gin.H{"error": gin.H{"type": "upstream_error", "message": "filtered-failure"}})
					}
				})
				router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"input":"original-context"}`)))
				if !enabled {
					require.Empty(t, opsErrorLogQueue)
					return
				}
				require.Len(t, opsErrorLogQueue, 1)
				entry := (<-opsErrorLogQueue).entry
				require.Equal(t, "original-context", gjson.Get(entry.SessionSnapshot, "request_context.input").Str)
			})
		}
	}
}

func TestOpsSessionCaptureIncludesDedicatedHTTP200PolicyFailure(t *testing.T) {
	setupOpsErrorLogTestQueue(t, 1)
	ops := service.NewOpsService(nil, &ingressRejectSettingRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(OpsErrorLoggerMiddleware(ops))
	router.POST("/v1/responses", func(c *gin.Context) {
		key := &service.APIKey{ID: 27, User: &service.User{ID: 26}}
		c.Set(string(middleware.ContextKeyAPIKey), key)
		_, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		require.NoError(t, err)
		service.MarkOpsCyberPolicy(c, service.CyberPolicyMark{Code: "cyber_policy", Message: "blocked", UpstreamStatus: 200})
		h := &OpenAIGatewayHandler{opsService: ops}
		h.recordCyberPolicyIfMarked(c, key, nil, nil, "test", true, nil, service.ChannelUsageFields{}, "")
		c.Status(200)
	})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"input":"policy-original-context"}`)))
	select {
	case job := <-opsErrorLogQueue:
		require.Equal(t, "policy-original-context", gjson.Get(job.entry.SessionSnapshot, "request_context.input").Str)
		require.Equal(t, "cyber_policy", gjson.Get(job.entry.SessionSnapshot, "error_code").Str)
	case <-time.After(3 * time.Second):
		t.Fatal("dedicated error record was not queued")
	}
	require.Empty(t, opsErrorLogQueue, "dedicated policy failure must not be double-recorded")
}

type opsSnapshotBlockingRepo struct {
	service.OpsRepository
	entered chan struct{}
	release chan struct{}
}

func (r opsSnapshotBlockingRepo) InsertErrorLog(context.Context, *service.OpsInsertErrorLogInput) (int64, error) {
	close(r.entered)
	<-r.release
	return 1, nil
}

func TestOpsSessionSnapshotBatchKeepsByteReservationUntilPersisted(t *testing.T) {
	setupOpsErrorLogTestQueue(t, 1)
	repo := opsSnapshotBlockingRepo{entered: make(chan struct{}), release: make(chan struct{})}
	ops := service.NewOpsService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	enqueueOpsErrorLog(ops, &service.OpsInsertErrorLogInput{StatusCode: 502, SessionSnapshot: `{"request_context":{"input":"test"}}`, CreatedAt: time.Now()})
	job := <-opsErrorLogQueue
	done := make(chan struct{})
	go func() { defer close(done); flushOpsErrorLogBatch([]opsErrorLogJob{job}) }()
	defer func() {
		close(repo.release)
		<-done
		require.Zero(t, opsErrorLogQueueBytes.Load(), "persisted batches must release their byte reservation")
	}()
	select {
	case <-repo.entered:
		require.Equal(t, job.queuedBytes, opsErrorLogQueueBytes.Load(), "in-flight batches must stay charged")
	case <-time.After(3 * time.Second):
		t.Fatal("batch did not reach persistence")
	}
}

var _ io.ReadCloser = opsNeverReadBody{}
