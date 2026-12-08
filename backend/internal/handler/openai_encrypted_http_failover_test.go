//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

func TestOpenAIResponsesInvalidEncryptedContentRetryBudgetCoversQueue(t *testing.T) {
	for _, alreadyExpired := range []bool{false, true} {
		t.Run(map[bool]string{false: "wait_is_bounded", true: "expired_acquired_slot_released"}[alreadyExpired], func(t *testing.T) {
			c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
			deadline := time.Now().Add(30 * time.Millisecond)
			if alreadyExpired {
				deadline = time.Now().Add(-time.Second)
			}
			c.Set("openai_encrypted_content_retry_deadline", deadline)
			cache := &concurrencyCacheMock{acquireAccountSlotFn: func(context.Context, int64, int, string) (bool, error) { return false, nil }}
			h := &OpenAIGatewayHandler{concurrencyHelper: NewConcurrencyHelper(service.NewConcurrencyService(cache), "", 0)}
			released := false
			selection := &service.AccountSelectionResult{Account: &service.Account{ID: 1}, Acquired: alreadyExpired, ReleaseFunc: func() { released = true },
				WaitPlan: &service.AccountWaitPlan{MaxConcurrency: 1, MaxWaiting: 2, Timeout: time.Minute}}
			started := false
			begin := time.Now()
			release, result := h.acquireResponsesAccountSlot(c, nil, "", selection, false, &started, zap.NewNop())
			require.Equal(t, openAISlotAcquireRetryExpired, result)
			require.Nil(t, release)
			require.Equal(t, alreadyExpired, released)
			require.Less(t, time.Since(begin), time.Second)
			require.Empty(t, rec.Body.String(), "the caller returns the original encrypted-context error")
			require.NoError(t, c.Request.Context().Err(), "queue timeout must not cancel the context used for a paid upstream call")
		})
	}
}

const encryptedHTTPTestError = `{"error":{"code":"invalid_encrypted_content","type":"invalid_request_error","message":"Private provider diagnostic"}}`
const wrappedEncryptedHTTPTestError = `{"error":{"code":"upstream_status","type":"api_error","message":"upstream status 400: {\n  \"error\": {\"code\":\"invalid_encrypted_content\",\"type\":\"invalid_request_error\",\"message\":\"Private provider diagnostic\"}\n}"}}`

func TestOpenAIResponsesInvalidEncryptedContentHTTPFailover(t *testing.T) {
	for _, tc := range []struct {
		name              string
		firstError        string
		secondError       string
		firstPassthrough  bool
		secondPassthrough bool
		continuation      bool
		nonStreaming      bool
		wantCalls         []int64
		wantCode          string
	}{
		{name: "production_wrapper", firstError: wrappedEncryptedHTTPTestError, wantCalls: []int64{1, 2}},
		{name: "production_wrapper_non_streaming", firstError: wrappedEncryptedHTTPTestError, nonStreaming: true, wantCalls: []int64{1, 2}},
		{name: "passthrough_to_normal_preserves_encrypted_input", firstError: wrappedEncryptedHTTPTestError, firstPassthrough: true, wantCalls: []int64{1, 2}},
		{name: "direct_code_passthrough", firstError: encryptedHTTPTestError, firstPassthrough: true, secondPassthrough: true, wantCalls: []int64{1, 2}},
		{name: "both_reject", firstError: wrappedEncryptedHTTPTestError, secondError: wrappedEncryptedHTTPTestError, wantCalls: []int64{1, 2}, wantCode: "invalid_encrypted_content"},
		{name: "alternate_rejects_in_stream", firstError: wrappedEncryptedHTTPTestError, secondError: "stream", wantCalls: []int64{1, 2}, wantCode: "invalid_encrypted_content"},
		{name: "bound_continuation", firstError: wrappedEncryptedHTTPTestError, continuation: true, wantCalls: []int64{1}, wantCode: "invalid_encrypted_content"},
		{name: "lookalike_in_message", firstError: `{"error":{"code":"bad_request","message":"upstream status 400: {\"error\":{\"code\":\"invalid_encrypted_content\"}}"}}`, wantCalls: []int64{1}, wantCode: "ordinary_error"},
		{name: "wrapper_without_structured_error", firstError: `{"error":{"code":"upstream_status","message":"upstream status 400: invalid_encrypted_content"}}`, wantCalls: []int64{1}, wantCode: "ordinary_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &encryptedHTTPFailoverUpstream{firstError: tc.firstError, secondError: tc.secondError}
			accounts := make([]service.Account, 3)
			for i := range accounts {
				accounts[i] = service.Account{
					ID: int64(i + 1), Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
					Status: service.StatusActive, Schedulable: true, Priority: i,
					Credentials: map[string]any{
						"api_key": "test-key", "base_url": "https://relay.example.com",
						"pool_mode": true, "pool_mode_retry_count": 10, "pool_mode_retry_status_codes": []any{400},
					},
					Extra: map[string]any{"openai_passthrough": i == 0 && tc.firstPassthrough || i == 1 && tc.secondPassthrough},
				}
			}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream, accounts...)
			if tc.continuation {
				first, rec := newOpenAIResponsesFailoverTestContext(t, nil)
				savedError := upstream.firstError
				upstream.firstError = ""
				h.Responses(first)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				require.Contains(t, rec.Body.String(), "resp_encrypted_ok")
				upstream.firstError = savedError
				upstream.calls = nil
				upstream.bodies = nil
			}
			c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
			request := `{"model":"gpt-5.1","stream":true,"input":[{"type":"reasoning","id":"rs_history","summary":[{"type":"summary_text","text":"prior summary"}],"encrypted_content":"opaque-fixture"},{"role":"user","content":"continue our task"}]}`
			if tc.continuation {
				request = strings.TrimSuffix(request, "}") + `,"previous_response_id":"resp_encrypted_ok"}`
			}
			if tc.nonStreaming {
				request = strings.Replace(request, `"stream":true`, `"stream":false`, 1)
			}
			c.Request.Body = io.NopCloser(strings.NewReader(request))
			h.Responses(c)

			require.Equal(t, tc.wantCalls, upstream.calls, rec.Body.String())
			for _, body := range upstream.bodies {
				require.Equal(t, "opaque-fixture", gjson.GetBytes(body, "input.0.encrypted_content").Str, string(body))
				require.Contains(t, string(body), "continue our task")
			}
			require.NotContains(t, rec.Body.String(), "Private provider diagnostic")
			switch tc.wantCode {
			case "":
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				require.Contains(t, rec.Body.String(), "resp_encrypted_ok")
				require.NotContains(t, rec.Body.String(), "invalid_encrypted_content")
			case "ordinary_error":
				require.GreaterOrEqual(t, rec.Code, http.StatusBadRequest)
				require.NotEqual(t, "invalid_encrypted_content", gjson.Get(rec.Body.String(), "error.code").Str)
			default:
				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
				require.Equal(t, tc.wantCode, gjson.Get(rec.Body.String(), "error.code").Str)
			}
		})
	}
}

type encryptedHTTPFailoverUpstream struct {
	service.HTTPUpstream
	firstError  string
	secondError string
	calls       []int64
	bodies      [][]byte
}

func (u *encryptedHTTPFailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.calls = append(u.calls, accountID)
	u.bodies = append(u.bodies, body)
	var responseError string
	switch accountID {
	case 1:
		responseError = u.firstError
	case 2:
		responseError = u.secondError
	}
	const completion = `{"id":"resp_encrypted_ok","model":"gpt-5.1","status":"completed","output":[],"usage":{"input_tokens":0,"output_tokens":0}}`
	if responseError == "stream" {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
			Body: io.NopCloser(strings.NewReader(`data: {"type":"response.failed","response":{"error":{"type":"invalid_request_error","code":"invalid_encrypted_content","message":"Encrypted state rejected"}}}` + "\n\n"))}, nil
	}
	if responseError != "" {
		return &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(responseError))}, nil
	}
	if gjson.GetBytes(body, "stream").Bool() {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
			Body: io.NopCloser(strings.NewReader(`data: {"type":"response.completed","response":` + completion + "}\n\n"))}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(completion))}, nil
}
