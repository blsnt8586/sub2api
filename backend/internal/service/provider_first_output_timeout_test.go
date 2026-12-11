//go:build unit

package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

func firstOutputTestHealth(account *Account, timeout time.Duration) *RateLimitService {
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: &providerHealthRecordingCache{}, policies: cache.New(time.Minute, time.Minute)}
	policy := DefaultProviderAccountHealthPolicy()
	policy.FirstOutputTimeoutMS = int(timeout.Milliseconds())
	health.policies.SetDefault(strconv.FormatInt(account.ID, 10), providerRuntimePolicy{Policy: policy, Generation: "g1", Since: time.Now().Add(-time.Minute), Binding: providerHealthAccountBinding(account)})
	return &RateLimitService{providerHealth: health}
}

func TestProviderFirstOutputSoftAndHardLimitsAreIndependent(t *testing.T) {
	provider := int64(3)
	account := &Account{ID: 1, ProviderID: &provider}
	for _, soft := range []int{30000, 45000, 90000} {
		t.Run(strconv.Itoa(soft), func(t *testing.T) {
			// Persisted policies omit the newly added limit. Loading starts from
			// defaults, preserving their soft threshold and enabling a 45s cap.
			policy := DefaultProviderAccountHealthPolicy()
			require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(`{"timeout_ms":%d}`, soft)), &policy))
			require.NoError(t, policy.Validate())
			require.Equal(t, soft, policy.TimeoutMS)
			require.Equal(t, 45000, policy.FirstOutputTimeoutMS)
			rate := firstOutputTestHealth(account, time.Minute)
			rate.providerHealth.policies.SetDefault("1", providerRuntimePolicy{Policy: policy})
			require.Equal(t, 45*time.Second, rate.providerFirstOutputTimeout(context.Background(), account))
		})
	}
	policy := DefaultProviderAccountHealthPolicy()
	require.Equal(t, 30000, policy.TimeoutMS)
	require.Equal(t, 45000, policy.FirstOutputTimeoutMS)
}

type firstOutputTestUpstream struct {
	httpUpstreamRecorder
	send func(*http.Request) (*http.Response, error)
}

func (u *firstOutputTestUpstream) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.send(r)
}
func (u *firstOutputTestUpstream) DoWithTLS(r *http.Request, p string, id int64, n int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(r, p, id, n)
}

type firstOutputCloseBody struct {
	io.ReadCloser
	closed atomic.Int32
}

func (b *firstOutputCloseBody) Close() error { b.closed.Add(1); return b.ReadCloser.Close() }

func TestProviderFirstOutputDeadlineInterruptsHeadersAndPreamble(t *testing.T) {
	for _, tls := range []bool{false, true} {
		for _, phase := range []string{"headers", "empty_body", "comments", "metadata", "partial_event"} {
			t.Run(fmt.Sprintf("tls=%t/%s", tls, phase), func(t *testing.T) {
				provider := int64(3)
				account := &Account{ID: 1, ProviderID: &provider, Platform: PlatformOpenAI}
				rate := firstOutputTestHealth(account, 60*time.Millisecond)
				clientCtx, clientCancel := context.WithCancel(WithProviderRequestHealth(context.Background()))
				defer clientCancel()
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(clientCtx)
				req := httptest.NewRequest(http.MethodPost, "https://relay.test/v1/responses", strings.NewReader(`{"model":"test","stream":true}`))
				// NewRequest, unlike httptest.NewRequest, provides GetBody for replay.
				req, _ = http.NewRequestWithContext(context.WithoutCancel(clientCtx), req.Method, req.URL.String(), strings.NewReader(`{"model":"test","stream":true}`))
				var closed *firstOutputCloseBody
				workerDone := make(chan struct{})
				upstream := &firstOutputTestUpstream{send: func(r *http.Request) (*http.Response, error) {
					if phase == "headers" {
						defer close(workerDone)
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					reader, writer := io.Pipe()
					closed = &firstOutputCloseBody{ReadCloser: reader}
					go func() {
						defer close(workerDone)
						defer writer.Close()
						tick := time.NewTicker(5 * time.Millisecond)
						defer tick.Stop()
						payload := ": ping\n\n"
						if phase == "metadata" {
							payload = "data: {\"type\":\"response.output_item.added\",\"item\":{\"type\":\"message\",\"content\":[]}}\n\n"
						}
						if phase == "partial_event" {
							_, _ = io.WriteString(writer, "data: {\"type\":\"response.created\"}")
							payload = ""
						}
						for {
							select {
							case <-r.Context().Done():
								return
							case <-tick.C:
								if phase != "empty_body" && payload != "" {
									if _, err := io.WriteString(writer, payload); err != nil {
										return
									}
								}
							}
						}
					}()
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: closed}, nil
				}}
				guarded := withProviderFirstOutputTimeout(upstream, rate, c, account)
				started := time.Now()
				var resp *http.Response
				var err error
				if tls {
					resp, err = guarded.DoWithTLS(req, "", account.ID, 1, nil)
				} else {
					resp, err = guarded.Do(req, "", account.ID, 1)
				}
				require.Nil(t, resp)
				var timeout *providerFirstOutputTimeoutError
				require.ErrorAs(t, err, &timeout)
				var failover *UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.Equal(t, http.StatusGatewayTimeout, failover.StatusCode)
				require.False(t, failover.RetryableOnSameAccount)
				require.True(t, providerFirstOutputRetry(clientCtx))
				require.True(t, isProviderTimeoutError(err))
				require.Less(t, time.Since(started), time.Second)
				require.NoError(t, clientCtx.Err(), "the client context must survive account timeout")
				require.False(t, c.Writer.Written())
				select {
				case <-workerDone:
				case <-time.After(time.Second):
					t.Fatal("upstream did not stop")
				}
				if closed != nil {
					require.EqualValues(t, 1, closed.closed.Load())
				}
			})
		}
	}
}

func TestProviderFirstOutputProgressProtectsLongGeneration(t *testing.T) {
	for _, event := range []string{
		`{"type":"response.output_text.delta","delta":"hello"}`,
		`{"type":"response.output_item.added","item":{"type":"web_search_call","status":"in_progress"}}`,
		`{"type":"response.created","response":{"usage":{"input_tokens":8}}}`,
		`{"type":"message_start","message":{"usage":{"input_tokens":8}}}`,
		`{"type":"content_block_start","content_block":{"type":"tool_use","id":"tool_1","name":"search","input":{}}}`,
		`{"choices":[{"delta":{"content":"hello"}}]}`,
		`{"choices":[],"usage":{"prompt_tokens":8}}`,
		`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"search","args":{}}}]}}]}`,
		`{"response":{"usageMetadata":{"promptTokenCount":8}}}`,
	} {
		t.Run(event, func(t *testing.T) {
			provider := int64(3)
			account := &Account{ID: 1, ProviderID: &provider}
			rate := firstOutputTestHealth(account, 40*time.Millisecond)
			req, _ := http.NewRequest(http.MethodPost, "https://relay.test/v1/responses", strings.NewReader(`{"stream":true}`))
			var upstreamCtx context.Context
			prefix := "data: " + event + "\n\n"
			resp, err := providerFirstOutputRoundTrip(req, rate, nil, account, func(r *http.Request) (*http.Response, error) {
				upstreamCtx = r.Context()
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(prefix + "data: [DONE]\n\n"))}, nil
			})
			require.NoError(t, err)
			time.Sleep(70 * time.Millisecond)
			require.NoError(t, upstreamCtx.Err(), "progress must remove the deadline for the remainder of generation")
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, prefix+"data: [DONE]\n\n", string(body), "prefetch must preserve every byte, including read-ahead")
			require.NoError(t, resp.Body.Close())
			require.ErrorIs(t, upstreamCtx.Err(), context.Canceled)
		})
	}
}

func TestProviderFirstOutputClientCancelDoesNotFailover(t *testing.T) {
	provider := int64(3)
	account := &Account{ID: 1, ProviderID: &provider}
	rate := firstOutputTestHealth(account, time.Second)
	client, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(client)
	req, _ := http.NewRequestWithContext(context.WithoutCancel(client), http.MethodPost, "https://relay.test/v1/responses", strings.NewReader(`{"stream":true}`))
	_, err := providerFirstOutputRoundTrip(req, rate, c, account, func(r *http.Request) (*http.Response, error) {
		cancel()
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	require.ErrorIs(t, err, context.Canceled)
	var failover *UpstreamFailoverError
	require.False(t, errors.As(err, &failover))
	require.False(t, c.Writer.Written())
}

func TestProviderFirstOutputErrorsPreservedByTransportAdapters(t *testing.T) {
	err := &providerFirstOutputTimeoutError{&UpstreamFailoverError{StatusCode: 504}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	account := &Account{ID: 1}
	for _, got := range []error{
		(&OpenAIGatewayService{}).handleOpenAIUpstreamTransportError(context.Background(), c, account, err, false),
		(&GatewayService{}).handleUpstreamTransportError(context.Background(), c, account, err, OpsUpstreamErrorEvent{}),
		(&GeminiMessagesCompatService{}).handleUpstreamTransportError(context.Background(), c, account, err),
		(&AntigravityGatewayService{}).handleAntigravityCompatTransportError(c, err),
	} {
		require.Same(t, err, got)
		require.False(t, c.Writer.Written())
	}
}

func TestProviderFirstOutputProtocolBoundaries(t *testing.T) {
	for _, payload := range []string{
		`{"type":"response.created","response":{"status":"queued"}}`,
		`{"type":"response.output_item.added","item":{"type":"reasoning","summary":[]}}`,
		`{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`,
		`{"type":"message_start","message":{"usage":{"input_tokens":0}}}`,
		`{"type":"content_block_start","content_block":{"type":"text","text":""}}`,
		`{"choices":[{"delta":{"role":"assistant","content":"","tool_calls":[]}}]}`,
		`{"candidates":[{"content":{"parts":[{"text":""}]}}]}`,
		`{"response":{"usageMetadata":{"promptTokenCount":0}}}`,
	} {
		t.Run(payload, func(t *testing.T) {
			typ := ""
			require.False(t, providerFirstOutputEventCommits([]byte("data: "+payload+"\r\n\r\n"), &typ))
		})
	}
	for _, raw := range []string{
		"event: response.output_text.delta\r\ndata: {\"delta\":\r\ndata: \"hello\"}\r\n\r\n",
		"data: {\"type\":\"error\",\"error\":{\"message\":\"failed\"}}\n\n",
		"data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\"}}\n\n",
		"data: [DONE]\n\n",
		"data: {\"unknown_provider_work\":true}\n\n",
	} {
		typ := ""
		require.True(t, providerFirstOutputEventCommits([]byte(raw), &typ), raw)
	}
}

func TestProviderFirstOutputBindingDisabledAndMediaBoundaries(t *testing.T) {
	provider := int64(3)
	account := &Account{ID: 1, ProviderID: &provider}
	rate := firstOutputTestHealth(account, time.Second)
	require.Equal(t, time.Second, rate.providerFirstOutputTimeout(context.Background(), account))
	account.ProviderAPIKeyID = &provider
	require.Zero(t, rate.providerFirstOutputTimeout(context.Background(), account), "stale binding must not supply a deadline")
	account.ProviderAPIKeyID = nil
	p, _ := rate.providerHealth.policies.Get("1")
	policy := p.(providerRuntimePolicy)
	policy.Policy.Enabled = false
	rate.providerHealth.policies.SetDefault("1", policy)
	require.Zero(t, rate.providerFirstOutputTimeout(context.Background(), account))
	for _, tc := range []struct{ path, body string }{
		{"/v1/responses", `{"stream":false}`},
		{"/v1/responses", `{"stream":true,"tools":[{"type":"image_generation"}]}`},
		{"/v1/responses", `{"stream":true,"model":"gpt-image-2"}`},
		{"/v1internal:streamGenerateContent", `{"generationConfig":{"responseModalities":["IMAGE"]}}`},
		{"/v1/images/generations", `{"stream":true}`},
		{"/v1/videos", `{"stream":true}`},
		{"/v1/embeddings", `{"stream":true}`},
	} {
		req, _ := http.NewRequest(http.MethodPost, "https://relay.test"+tc.path, strings.NewReader(tc.body))
		require.False(t, providerFirstOutputStreamRequest(req), tc.path+tc.body)
	}
}

func TestProviderFirstOutputStagingLimitNeverBecomesReplay(t *testing.T) {
	guard := &providerFirstOutputGuard{}
	_, _, err := prefetchProviderFirstOutput(strings.NewReader(strings.Repeat(": ping\n\n", 150000)), guard)
	var unsafe *providerFirstOutputUnsafeError
	require.ErrorAs(t, err, &unsafe)
	var failover *UpstreamFailoverError
	require.False(t, errors.As(err, &failover))
}

func TestProviderFirstOutputObservedWorkWinsDeadlineRace(t *testing.T) {
	for _, raw := range []string{
		"data: {\"type\":\"response.created\",\"response\":{\"usage\":{\"input_tokens\":8}}}\n\n",
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n",
	} {
		guard := &providerFirstOutputGuard{state: 2}
		prefix, _, err := prefetchProviderFirstOutput(strings.NewReader(raw), guard)
		require.NoError(t, err)
		require.Equal(t, raw, string(prefix))
		require.Equal(t, 1, guard.state, "observed paid work prevents replay even when cancellation races its event")
	}
}

func TestProviderFirstOutputBedrockFramesPreserveOriginalBytes(t *testing.T) {
	metadata := bedrockChunkFrame(`{"type":"message_start","message":{"usage":{"input_tokens":0}}}`)
	output := bedrockChunkFrame(`{"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}`)
	tail := bedrockChunkFrame(`{"type":"message_stop"}`)
	wire := append(append(metadata, output...), tail...)
	guard := &providerFirstOutputGuard{}
	prefix, reader, err := prefetchProviderFirstOutputBedrock(bytes.NewReader(wire), guard)
	require.NoError(t, err)
	got, err := io.ReadAll(io.MultiReader(bytes.NewReader(prefix), reader))
	require.NoError(t, err)
	require.Equal(t, wire, got)
	require.Equal(t, 1, guard.state)
}

func TestProviderFirstOutputJSONHeadersDoNotSatisfyDeadline(t *testing.T) {
	provider := int64(3)
	account := &Account{ID: 1, ProviderID: &provider}
	rate := firstOutputTestHealth(account, 30*time.Millisecond)
	req, _ := http.NewRequest(http.MethodPost, "https://relay.test/v1/responses", strings.NewReader(`{"stream":true}`))
	reader, writer := io.Pipe()
	defer writer.Close()
	_, err := providerFirstOutputRoundTrip(req, rate, nil, account, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: reader}, nil
	})
	var timeout *providerFirstOutputTimeoutError
	require.ErrorAs(t, err, &timeout)
}

func TestProviderFirstOutputLargeConversationUsesExistingBody(t *testing.T) {
	body := `{"input":[{"content":[{"type":"input_image","image_url":"data:image/png;base64,` + strings.Repeat("A", 17<<20) + `"}]}],"stream":true}`
	for _, reader := range []io.Reader{strings.NewReader(body), bytes.NewReader([]byte(body))} {
		req, _ := http.NewRequest(http.MethodPost, "https://relay.test/v1/responses", reader)
		require.True(t, providerFirstOutputStreamRequest(req), "large conversations still receive the account deadline")
	}
}

func TestProviderFirstOutputAccountPolicyOverridesEffortAndLegacyTimer(t *testing.T) {
	provider := int64(3)
	account := &Account{ID: 1, ProviderID: &provider}
	rate := firstOutputTestHealth(account, 60*time.Second)
	svc := &OpenAIGatewayService{rateLimitService: rate, cfg: &config.Config{Gateway: config.GatewayConfig{
		OpenAIFirstOutputTimeoutSeconds:           10,
		OpenAIHighEffortFirstOutputTimeoutSeconds: 180,
	}}}
	for _, effort := range []string{"low", "high", "xhigh", "max"} {
		require.Equal(t, 60*time.Second, svc.openAIAccountFirstOutputTimeout(context.Background(), account, effort), "WebSocket must use the hard limit rather than the 30-second soft threshold")
		require.Zero(t, svc.openAIHTTPFirstOutputTimeout(context.Background(), account, effort), "managed HTTP must not arm a second legacy timer after prefetch")
	}
	account.ProviderID = nil
	require.Equal(t, 180*time.Second, svc.openAIHTTPFirstOutputTimeout(context.Background(), account, "high"))
}

type firstOutputCancelOnRead struct {
	io.Reader
	cancel context.CancelFunc
}

func (b *firstOutputCancelOnRead) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if n > 0 {
		b.cancel()
	}
	return n, err
}

func TestProviderFirstOutputCancellationRacePreservesObservedUsage(t *testing.T) {
	provider := int64(3)
	account := &Account{ID: 1, ProviderID: &provider}
	rate := firstOutputTestHealth(account, time.Second)
	client, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(client)
	req, _ := http.NewRequestWithContext(context.WithoutCancel(client), http.MethodPost, "https://relay.test/v1/responses", strings.NewReader(`{"stream":true}`))
	wire := "data: {\"type\":\"response.created\",\"response\":{\"usage\":{\"input_tokens\":8}}}\n\n"
	resp, err := providerFirstOutputRoundTrip(req, rate, c, account, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(&firstOutputCancelOnRead{Reader: strings.NewReader(wire), cancel: cancel})}, nil
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, wire, string(raw), "the original adapter must be able to settle observed usage")
}
