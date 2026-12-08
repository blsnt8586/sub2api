//go:build unit

package service

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

// The body checks cancellation between events, as an upstream still generating
// a billed response would. Delaying headers and body exercise both wait stages.
type providerLatencyUpstream struct {
	httpUpstreamRecorder
	ids         []int64
	beforeReply func(context.Context) error
}

func (u *providerLatencyUpstream) Do(req *http.Request, proxyURL string, accountID int64, concurrency int) (*http.Response, error) {
	u.ids = append(u.ids, accountID)
	if u.beforeReply != nil {
		if err := u.beforeReply(req.Context()); err != nil {
			return nil, err
		}
	}
	return u.httpUpstreamRecorder.Do(req, proxyURL, accountID, concurrency)
}

type providerLatencyBody struct {
	reader  *strings.Reader
	ctx     context.Context
	delay   time.Duration
	started bool
	readAll bool
}

func (b *providerLatencyBody) Read(p []byte) (int, error) {
	if !b.started {
		b.started = true
		if err := waitProviderLatency(b.ctx, b.delay); err != nil {
			return 0, err
		}
	}
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := b.reader.Read(p)
	b.readAll = b.reader.Len() == 0
	return n, err
}

func (*providerLatencyBody) Close() error { return nil }

func waitProviderLatency(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Check before the terminal bytes are written, not just after Forward returns:
// a client may send its next request as soon as those bytes arrive.
type providerLatencyResponseRecorder struct {
	*httptest.ResponseRecorder
	beforeWrite func([]byte)
}

func (r *providerLatencyResponseRecorder) Write(p []byte) (int, error) {
	r.beforeWrite(p)
	return r.ResponseRecorder.Write(p)
}

func TestOpenAIProviderSoftLatencyFinishesCurrentRequestAndMovesNextRequest(t *testing.T) {
	sessionCases := []string{"slow-success-session", ""}
	const responseJSON = `{"id":"resp_paid_once","object":"response","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"paid result"}]}],"usage":{"input_tokens":12,"output_tokens":7}}`
	const responseSSE = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"paid result\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":" + responseJSON + "}\n\n"
	for _, session := range sessionCases {
		for _, advanced := range []bool{false, true} {
			for _, passthrough := range []bool{false, true} {
				for _, mode := range []string{"unary_json", "unary_sse", "stream_headers", "stream_body"} {
					t.Run(fmt.Sprintf("session=%s/advanced=%t/passthrough=%t/%s", session, advanced, passthrough, mode), func(t *testing.T) {
						resetOpenAIAdvancedSchedulerSettingCacheForTest()
						t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
						groupID, providerID := int64(38110), int64(18)
						accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
						for i := range accounts {
							accounts[i].Credentials = map[string]any{"api_key": "test-key", "base_url": "https://relay.example.com"}
							accounts[i].Extra["openai_passthrough"] = passthrough
						}
						primary, backup := &accounts[0], &accounts[1]
						primary.ProviderID = &providerID
						svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
						state := &providerHealthRecordingCache{}
						health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Minute, time.Minute)}
						policy := DefaultProviderAccountHealthPolicy()
						policy.TimeoutMS, policy.DegradedLatencyMS = 100, 100
						policy.FirstOutputTimeoutMS = 500
						health.policies.SetDefault(strconv.FormatInt(primary.ID, 10), providerRuntimePolicy{
							Policy: policy, Generation: "g1", Since: time.Now().Add(-time.Minute),
						})
						svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(advanced))
						svc.rateLimitService.providerHealth = health
						svc.cfg.Gateway.OpenAIFirstOutputTimeoutSeconds = 0
						newRequest := func(userID int64) context.Context {
							return WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, userID))
						}
						ctx := newRequest(6)
						selectAccount := func(ctx context.Context, session string, want int64) *Account {
							t.Helper()
							var excluded map[int64]struct{}
							if session == "" && want == primary.ID {
								// With no sticky session, weighted scheduling may choose
								// either eligible account. Prove primary eligibility by
								// removing the unrelated alternate from this assertion.
								excluded = map[int64]struct{}{backup.ID: {}}
							}
							selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", session, "gpt-5.1", excluded, OpenAIUpstreamTransportAny, false)
							require.NoError(t, err)
							require.NotNil(t, selection)
							releaseLegacySchedulerDecisionSelection(selection)
							require.Equal(t, want, selection.Account.ID)
							return selection.Account
						}
						require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, primary.ID, time.Hour))
						selectAccount(ctx, session, primary.ID)
						stream := strings.HasPrefix(mode, "stream_")
						payload, contentType := responseJSON, "application/json"
						if stream || mode == "unary_sse" {
							payload, contentType = responseSSE, "text/event-stream"
						}
						body := &providerLatencyBody{reader: strings.NewReader(payload)}
						upstream := &providerLatencyUpstream{}
						upstream.beforeReply = func(upstreamCtx context.Context) error {
							body.ctx = upstreamCtx
							if mode == "stream_headers" {
								return waitProviderLatency(upstreamCtx, 160*time.Millisecond)
							}
							body.delay = 160 * time.Millisecond
							return nil
						}
						upstream.resp = &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: body}
						svc.httpUpstream = upstream
						checkedBeforeTerminal := false
						w := &providerLatencyResponseRecorder{ResponseRecorder: httptest.NewRecorder(), beforeWrite: func(p []byte) {
							if checkedBeforeTerminal || !strings.Contains(string(p), "resp_paid_once") {
								return
							}
							checkedBeforeTerminal = true
							require.Len(t, state.events, 1, "routing evidence must precede terminal output")
							require.True(t, state.events[0].TimedOut)
							selectAccount(newRequest(6), session, backup.ID)
						}}
						c, _ := gin.CreateTestContext(w)
						c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
						SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
						requestBody := []byte(fmt.Sprintf(`{"model":"gpt-5.1","input":"hello","stream":%t}`, stream))
						result, err := svc.ForwardResponsesWithProviderHealth(ctx, c, primary, requestBody, &groupID, session, time.Now())
						require.NoError(t, err)
						require.NotNil(t, result)
						require.Equal(t, 12, result.Usage.InputTokens)
						require.Equal(t, 7, result.Usage.OutputTokens)
						require.True(t, body.readAll, "the original upstream response must be consumed")
						require.True(t, checkedBeforeTerminal, "body=%s", w.Body.String())
						require.Contains(t, w.Body.String(), "paid result")
						require.NotContains(t, w.Body.String(), "response.failed")
						require.Len(t, state.events, 1, "pre-flush and wrapper observations must count once")
						require.Equal(t, []int64{primary.ID}, upstream.ids, "latency must not replay the paid request")

						// A fresh client request actually forwards through the alternate account.
						nextCtx := newRequest(6)
						nextAccount := selectAccount(nextCtx, session, backup.ID)
						upstream.beforeReply = nil
						upstream.resp = &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(responseJSON))}
						next, _ := gin.CreateTestContext(httptest.NewRecorder())
						next.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(nextCtx)
						SetOpenAIClientTransport(next, OpenAIClientTransportHTTP)
						_, err = svc.ForwardResponsesWithProviderHealth(nextCtx, next, nextAccount, []byte(`{"model":"gpt-5.1","input":"next","stream":false}`), &groupID, session, time.Now())
						require.NoError(t, err)
						require.Equal(t, []int64{primary.ID, backup.ID}, upstream.ids)
						selectAccount(newRequest(6), session, backup.ID)
						require.Empty(t, state.avoidBySession[providerUserHealthKey(6)], "successful sticky handover consumes the pending switch")
						require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, "another-session", primary.ID, time.Hour))
						selectAccount(newRequest(6), "another-session", primary.ID)
						// Sticky storage is shared by session hash, but health avoidance is user-scoped.
						require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, primary.ID, time.Hour))
						selectAccount(newRequest(7), session, primary.ID)
					})
				}
			}
		}
	}
}

func TestOpenAIProviderFirstOutputSelectsBackupBeforeCurrentRequestCompletes(t *testing.T) {
	const completed = `{"id":"resp_backup","object":"response","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"backup result"}]}],"usage":{"input_tokens":12,"output_tokens":7}}`
	const response = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"backup result\"}\n\n" + "data: {\"type\":\"response.completed\",\"response\":" + completed + "}\n\n"
	for _, advanced := range []bool{false, true} {
		for _, passthrough := range []bool{false, true} {
			for _, phase := range []string{"headers", "body"} {
				t.Run(fmt.Sprintf("advanced=%t/passthrough=%t/%s", advanced, passthrough, phase), func(t *testing.T) {
					resetOpenAIAdvancedSchedulerSettingCacheForTest()
					t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
					groupID, providerID := int64(38110), int64(18)
					accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
					for i := range accounts {
						accounts[i].Credentials = map[string]any{"api_key": "test-key", "base_url": "https://relay.example.com"}
						accounts[i].Extra["openai_passthrough"] = passthrough
					}
					primary, backup := &accounts[0], &accounts[1]
					primary.ProviderID = &providerID
					svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
					rate := firstOutputTestHealth(primary, 100*time.Millisecond)
					svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(advanced))
					svc.rateLimitService.providerHealth = rate.providerHealth
					svc.cfg.Gateway.OpenAIFirstOutputTimeoutSeconds = 0
					ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(6)))
					w := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(w)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
					SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
					body := &providerLatencyBody{reader: strings.NewReader(response)}
					upstream := &providerLatencyUpstream{}
					upstream.beforeReply = func(upstreamCtx context.Context) error {
						body.ctx = upstreamCtx
						if phase == "headers" {
							return waitProviderLatency(upstreamCtx, time.Second)
						}
						body.delay = time.Second
						return nil
					}
					upstream.resp = &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: body}
					svc.httpUpstream = upstream
					request := []byte(`{"model":"gpt-5.1","input":"hello","stream":true}`)
					started := time.Now()
					result, err := svc.ForwardResponsesWithProviderHealth(ctx, c, primary, request, &groupID, "session", started)
					require.Nil(t, result)
					var timeout *providerFirstOutputTimeoutError
					require.ErrorAs(t, err, &timeout)
					require.Less(t, time.Since(started), 700*time.Millisecond)
					require.NoError(t, ctx.Err())
					require.False(t, c.Writer.Written())
					require.False(t, body.readAll)
					state := rate.providerHealth.cache.(*providerHealthRecordingCache)
					require.Len(t, state.events, 1)
					require.True(t, state.events[0].TimedOut)
					selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", "session", "gpt-5.1", map[int64]struct{}{primary.ID: {}}, OpenAIUpstreamTransportAny, false)
					require.NoError(t, err)
					require.Equal(t, backup.ID, selection.Account.ID)
					releaseLegacySchedulerDecisionSelection(selection)
					upstream.beforeReply = nil
					upstream.resp = &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(response))}
					result, err = svc.ForwardResponsesWithProviderHealth(ctx, c, selection.Account, request, &groupID, "session", time.Now())
					require.NoError(t, err)
					require.Equal(t, 12, result.Usage.InputTokens)
					require.Equal(t, 7, result.Usage.OutputTokens)
					require.Equal(t, []int64{primary.ID, backup.ID}, upstream.ids)
					require.Contains(t, w.Body.String(), "backup result")
					require.NotContains(t, w.Body.String(), "first_output_timeout")
				})
			}
		}
	}
}
