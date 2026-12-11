package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// The hard first-output limit is independent of the soft latency threshold used
// for subsequent routing. High effort cannot extend it, and stale bindings must
// never impose a previous owner's deadline.
func (s *RateLimitService) providerFirstOutputTimeout(ctx context.Context, a *Account) time.Duration {
	if s == nil || s.providerHealth == nil || a == nil || a.ProviderID == nil {
		return 0
	}
	p, enabled := s.providerHealth.policy(ctx, a.ID)
	if !enabled || p.Policy.FirstOutputTimeoutMS <= 0 || (p.Binding != "" && p.Binding != providerHealthAccountBinding(a)) {
		return 0
	}
	return time.Duration(p.Policy.FirstOutputTimeoutMS) * time.Millisecond
}

type providerFirstOutputTimeoutError struct{ *UpstreamFailoverError }

func (*providerFirstOutputTimeoutError) Timeout() bool   { return true }
func (e *providerFirstOutputTimeoutError) Unwrap() error { return e.UpstreamFailoverError }

// Resource/protocol ambiguity is not evidence that repeating paid work is safe.
type providerFirstOutputUnsafeError struct{ cause error }

func (e *providerFirstOutputUnsafeError) Error() string { return e.cause.Error() }

func preserveProviderFirstOutputError(err error) bool {
	var timeout *providerFirstOutputTimeoutError
	var unsafe *providerFirstOutputUnsafeError
	return errors.As(err, &timeout) || errors.As(err, &unsafe)
}

type providerFirstOutputHTTPUpstream struct {
	HTTPUpstream
	rateLimit *RateLimitService
	c         *gin.Context
	account   *Account
}

func withProviderFirstOutputTimeout(upstream HTTPUpstream, rateLimit *RateLimitService, c *gin.Context, account *Account) HTTPUpstream {
	return &providerFirstOutputHTTPUpstream{HTTPUpstream: upstream, rateLimit: rateLimit, c: c, account: account}
}

func (u *providerFirstOutputHTTPUpstream) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	return providerFirstOutputRoundTrip(req, u.rateLimit, u.c, u.account, func(r *http.Request) (*http.Response, error) {
		return u.HTTPUpstream.Do(r, proxy, id, concurrency)
	})
}

func (u *providerFirstOutputHTTPUpstream) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	return providerFirstOutputRoundTrip(req, u.rateLimit, u.c, u.account, func(r *http.Request) (*http.Response, error) {
		return u.HTTPUpstream.DoWithTLS(r, proxy, id, concurrency, profile)
	})
}

// Only text generation streams opt in. Queries, probes, embeddings and media
// submissions retain their existing cancellation and task-affinity contracts.
func providerFirstOutputStreamRequest(req *http.Request) bool {
	if req == nil || req.Method != http.MethodPost || req.URL == nil {
		return false
	}
	path := strings.TrimSuffix(req.URL.Path, "/")
	gemini := strings.HasSuffix(path, ":streamGenerateContent")
	vertex := strings.HasSuffix(path, ":streamRawPredict")
	bedrock := strings.HasSuffix(path, "/invoke-with-response-stream")
	if !gemini && !vertex && !bedrock && !strings.HasSuffix(path, "/responses") && !strings.HasSuffix(path, "/chat/completions") && !strings.HasSuffix(path, "/messages") {
		return false
	}
	if req.GetBody == nil {
		return false
	}
	body, err := req.GetBody()
	if err != nil {
		return false
	}
	defer body.Close()
	// bytes.Reader / strings.Reader expose the existing body to WriteTo without
	// allocating another copy of a large conversation. Custom readers use a
	// bounded fallback; the original request body is never consumed here.
	inspector := &providerFirstOutputRequestInspector{path: path}
	if writer, ok := body.(io.WriterTo); ok {
		_, err := writer.WriteTo(inspector)
		return err == nil && inspector.writes == 1 && inspector.stream
	}
	const requestLimit = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(body, requestLimit+1))
	if err != nil || len(raw) > requestLimit {
		return false
	}
	_, _ = inspector.Write(raw)
	return inspector.stream
}

type providerFirstOutputRequestInspector struct {
	path   string
	writes int
	stream bool
}

func (w *providerFirstOutputRequestInspector) Write(raw []byte) (int, error) {
	w.writes++
	if gjson.ValidBytes(raw) {
		w.stream = providerFirstOutputStreamFields(w.path, func(path string) gjson.Result { return gjson.GetBytes(raw, path) })
	}
	return len(raw), nil
}

func (w *providerFirstOutputRequestInspector) WriteString(raw string) (int, error) {
	w.writes++
	if gjson.Valid(raw) {
		w.stream = providerFirstOutputStreamFields(w.path, func(path string) gjson.Result { return gjson.Get(raw, path) })
	}
	return len(raw), nil
}

func providerFirstOutputStreamFields(path string, get func(string) gjson.Result) bool {
	for _, tool := range get("tools").Array() {
		if strings.Contains(tool.Get("type").String(), "image_generation") {
			return false
		}
	}
	for _, key := range []string{"generationConfig.responseModalities", "request.generationConfig.responseModalities"} {
		for _, modality := range get(key).Array() {
			if strings.EqualFold(modality.String(), "IMAGE") {
				return false
			}
		}
	}
	model := get("model").String()
	gemini := strings.HasSuffix(path, ":streamGenerateContent")
	if gemini {
		if _, name, ok := strings.Cut(path, "/models/"); ok {
			model = strings.TrimSuffix(name, ":streamGenerateContent")
		}
	}
	if isOpenAIImageGenerationModel(model) || isGeminiCompatibleImageModel(model) {
		return false
	}
	return gemini || strings.HasSuffix(path, ":streamRawPredict") || strings.HasSuffix(path, "/invoke-with-response-stream") || get("stream").Bool()
}

// State transitions serialize the first complete progress event against the
// deadline. The timer only touches the outgoing context/body, never Gin state.
type providerFirstOutputGuard struct {
	mu         sync.Mutex
	state      int // 0 waiting, 1 handed off, 2 timeout, 3 client cancelled
	observed   bool
	body       io.ReadCloser
	cancel     context.CancelFunc
	timer      *time.Timer
	stopClient func() bool
}

func (g *providerFirstOutputGuard) abort(state int) {
	g.mu.Lock()
	if g.state != 0 {
		g.mu.Unlock()
		return
	}
	g.state = state
	body := g.body
	g.mu.Unlock()
	g.cancel()
	if body != nil {
		_ = body.Close()
	}
}

// Observed work wins a deadline race: even a just-closed body must deliver its
// buffered usage/content to the existing partial settlement path, never replay it.
func (g *providerFirstOutputGuard) commit() {
	g.mu.Lock()
	g.state = 1
	g.observed = true
	g.mu.Unlock()
}

func (g *providerFirstOutputGuard) hasObservedWork() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.observed
}

func (g *providerFirstOutputGuard) finish() int {
	g.mu.Lock()
	if g.state == 0 {
		g.state = 1
	}
	state := g.state
	g.mu.Unlock()
	g.timer.Stop()
	g.stopClient()
	return state
}

type providerFirstOutputBody struct {
	io.Reader
	body   io.ReadCloser
	cancel context.CancelFunc
	once   sync.Once
	err    error
}

func (b *providerFirstOutputBody) Close() error {
	b.once.Do(func() { b.cancel(); b.err = b.body.Close() })
	return b.err
}

func providerFirstOutputRoundTrip(req *http.Request, rateLimit *RateLimitService, c *gin.Context, account *Account, send func(*http.Request) (*http.Response, error)) (*http.Response, error) {
	timeout := rateLimit.providerFirstOutputTimeout(req.Context(), account)
	if timeout <= 0 || !providerFirstOutputStreamRequest(req) {
		return send(req)
	}
	clientCtx := req.Context()
	if c != nil && c.Request != nil {
		clientCtx = c.Request.Context()
	}
	if err := clientCtx.Err(); err != nil {
		return nil, err
	}
	started := time.Now()
	ctx, cancel := context.WithCancel(req.Context())
	g := &providerFirstOutputGuard{cancel: cancel}
	g.timer = time.AfterFunc(timeout, func() { g.abort(2) })
	g.stopClient = context.AfterFunc(clientCtx, func() { g.abort(3) })
	resp, err := send(req.WithContext(ctx))
	if resp != nil && resp.Body != nil {
		// Share one close operation between timeout, cancellation and the caller.
		body := &providerFirstOutputBody{Reader: resp.Body, body: resp.Body, cancel: cancel}
		resp.Body = body
		g.mu.Lock()
		g.body = body
		aborted := g.state >= 2
		g.mu.Unlock()
		if aborted {
			_ = body.Close()
		}
	}
	if err == nil && resp != nil && resp.Body != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		var prefix []byte
		var reader io.Reader
		contentType := strings.ToLower(resp.Header.Get("Content-Type"))
		if strings.Contains(contentType, "text/event-stream") {
			prefix, reader, err = prefetchProviderFirstOutput(resp.Body, g)
		} else if strings.Contains(contentType, "application/vnd.amazon.eventstream") {
			prefix, reader, err = prefetchProviderFirstOutputBedrock(resp.Body, g)
		} else {
			prefix, reader, err = prefetchProviderFirstOutputJSON(resp.Body, g)
		}
		if err == nil {
			resp.Body = &providerFirstOutputBody{Reader: io.MultiReader(bytes.NewReader(prefix), reader), body: resp.Body, cancel: cancel}
		}
	}
	state := g.finish()
	if clientCtx.Err() != nil || state == 3 {
		if g.hasObservedWork() && err == nil && resp != nil && resp.Body != nil {
			// Cancellation racing a completed usage/content event still hands its
			// buffered bytes to the existing drain/partial-settlement path.
			return resp, nil
		}
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		cancel()
		return nil, clientCtx.Err()
	}
	if state == 2 && !preserveProviderFirstOutputError(err) {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		cancel()
		var pluginErr *PluginTransportError
		if errors.As(err, &pluginErr) && pluginErr.RequestSent {
			return nil, err
		}
		markProviderFirstOutputRetry(clientCtx)
		var headers http.Header
		if resp != nil {
			headers = resp.Header.Clone()
		}
		appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
			ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
			Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
			UpstreamStatusCode: http.StatusGatewayTimeout, Kind: "first_output_timeout",
			Message: "Upstream produced no output before the account deadline",
			Detail:  fmt.Sprintf("elapsed_ms=%d timeout_ms=%d", time.Since(started).Milliseconds(), timeout.Milliseconds()),
		})
		return nil, &providerFirstOutputTimeoutError{&UpstreamFailoverError{
			StatusCode: http.StatusGatewayTimeout, ResponseHeaders: headers,
			ResponseBody: []byte(`{"error":{"type":"first_output_timeout","message":"Upstream produced no output before the deadline"}}`),
		}}
	}
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		cancel()
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		cancel()
	}
	return resp, nil
}

type providerFirstOutputPrefix struct{ bytes.Buffer }

func (p *providerFirstOutputPrefix) Write(b []byte) (int, error) {
	if p.Len()+len(b) > 1<<20 {
		return 0, &providerFirstOutputUnsafeError{errors.New("upstream first-output EventStream exceeds staging limit")}
	}
	return p.Buffer.Write(b)
}

func prefetchProviderFirstOutputBedrock(body io.Reader, guard *providerFirstOutputGuard) ([]byte, io.Reader, error) {
	var prefix providerFirstOutputPrefix
	decoder := newBedrockEventStreamDecoder(io.TeeReader(body, &prefix))
	for {
		payload, err := decoder.Decode()
		if err != nil {
			if preserveProviderFirstOutputError(err) {
				guard.commit()
				return nil, body, err
			}
			// The original decoder sees the exact frame/error bytes again. Read-ahead
			// is included in the tee prefix, so no binary bytes are lost or doubled.
			return prefix.Bytes(), body, nil
		}
		data := extractBedrockChunkData(payload)
		typ := ""
		if data == nil || providerFirstOutputEventCommits(append([]byte("data: "), transformBedrockInvocationMetrics(data)...), &typ) {
			guard.commit()
			return prefix.Bytes(), body, nil
		}
	}
}

// Some relays aggregate a streaming request into JSON. Headers alone still
// cannot satisfy its deadline. Ambiguous partial JSON is never blindly replayed.
func prefetchProviderFirstOutputJSON(body io.Reader, guard *providerFirstOutputGuard) ([]byte, io.Reader, error) {
	const limit = 1 << 20
	var prefix bytes.Buffer
	buf := make([]byte, 32<<10)
	for {
		n, err := body.Read(buf)
		if prefix.Len()+n > limit {
			guard.commit()
			return nil, body, &providerFirstOutputUnsafeError{errors.New("upstream first-output JSON exceeds staging limit")}
		}
		prefix.Write(buf[:n])
		if gjson.ValidBytes(prefix.Bytes()) {
			guard.commit()
			return prefix.Bytes(), body, nil
		}
		if err != nil {
			if len(bytes.TrimSpace(prefix.Bytes())) > 0 {
				guard.commit()
				return nil, body, &providerFirstOutputUnsafeError{fmt.Errorf("upstream returned incomplete first-output JSON: %w", err)}
			}
			return prefix.Bytes(), body, nil
		}
	}
}

// Read complete SSE events before exposing headers or preamble to a protocol
// adapter. Read-ahead stays in reader. A bounded ambiguous preamble fails closed
// without replaying work whose safety cannot be established.
func prefetchProviderFirstOutput(body io.Reader, guard *providerFirstOutputGuard) ([]byte, *bufio.Reader, error) {
	const limit = 1 << 20
	reader := bufio.NewReaderSize(body, 32<<10)
	var prefix, event bytes.Buffer
	eventType := ""
	for {
		line, err := reader.ReadSlice('\n')
		if prefix.Len()+len(line) > limit {
			guard.commit()
			return nil, reader, &providerFirstOutputUnsafeError{fmt.Errorf("upstream first-output preamble exceeds %d bytes", limit)}
		}
		prefix.Write(line)
		if errors.Is(err, bufio.ErrBufferFull) {
			event.Write(line)
			continue
		}
		event.Write(line)
		if len(bytes.TrimSpace(line)) == 0 || err != nil {
			if providerFirstOutputEventCommits(event.Bytes(), &eventType) {
				guard.commit()
				return prefix.Bytes(), reader, nil
			}
			if err != nil {
				// EOF and read failures remain visible to existing stream parsers;
				// an actual deadline is classified by the guard after this returns.
				return prefix.Bytes(), reader, nil
			}
			event.Reset()
			eventType = ""
		}
	}
}

func providerFirstOutputEventCommits(raw []byte, eventType *string) bool {
	var data []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "event:") {
			*eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if len(data) == 0 {
		return false
	}
	payload := strings.TrimSpace(strings.Join(data, "\n"))
	if payload == "" {
		return false
	}
	if payload == "[DONE]" || !gjson.Valid(payload) {
		return true
	}
	root := gjson.Parse(payload)
	if wrapped := root.Get("response"); wrapped.IsObject() && root.Get("type").String() == "" {
		root = wrapped
	}
	if providerFirstOutputHasUsage(root) {
		return true
	}
	typ := root.Get("type").String()
	if typ == "" {
		typ = *eventType
	}
	switch {
	case typ == "response.failed":
		// Terminal errors belong to the adapter now, not after EOF or timeout.
		return true
	case strings.HasPrefix(typ, "response."):
		return openAIStreamDataStartsClientOutput(payload, typ)
	case root.Get("choices").Exists():
		for _, choice := range root.Get("choices").Array() {
			if choice.Get("finish_reason").String() != "" {
				return true
			}
			for key, value := range choice.Get("delta").Map() {
				if key != "role" && providerFirstOutputValueHasWork(value) {
					return true
				}
			}
		}
		return false
	case root.Get("candidates").Exists():
		for _, candidate := range root.Get("candidates").Array() {
			if candidate.Get("finishReason").String() != "" {
				return true
			}
			for _, part := range candidate.Get("content.parts").Array() {
				for key, value := range part.Map() {
					if key != "thought" && providerFirstOutputValueHasWork(value) {
						return true
					}
				}
			}
		}
		return false
	case root.Get("usageMetadata").Exists(), root.Get("responseId").Exists(), root.Get("modelVersion").Exists():
		return root.Get("error").Exists() || root.Get("promptFeedback.blockReason").String() != ""
	case typ == "ping", typ == "keepalive", typ == "message_start":
		return false
	case typ == "content_block_start":
		block := root.Get("content_block")
		switch block.Get("type").String() {
		case "text":
			return strings.TrimSpace(block.Get("text").String()) != ""
		case "thinking":
			return strings.TrimSpace(block.Get("thinking").String()) != "" || block.Get("signature").String() != ""
		default:
			return true // tool invocation and opaque server work
		}
	case typ == "content_block_delta":
		for key, value := range root.Get("delta").Map() {
			if key != "type" && strings.TrimSpace(value.String()) != "" {
				return true
			}
		}
		return false
	default:
		return true // terminal/error/unknown events go to the protocol adapter
	}
}

func providerFirstOutputValueHasWork(value gjson.Result) bool {
	if value.IsArray() || value.IsObject() {
		found := false
		value.ForEach(func(key, child gjson.Result) bool {
			if key.String() != "type" && key.String() != "index" && providerFirstOutputValueHasWork(child) {
				found = true
			}
			return !found
		})
		return found
	}
	return value.Type != gjson.Null && strings.TrimSpace(value.String()) != ""
}

func providerFirstOutputHasUsage(root gjson.Result) bool {
	for _, path := range []string{"usage", "response.usage", "message.usage", "usageMetadata"} {
		usage := root.Get(path)
		for _, key := range []string{"input_tokens", "output_tokens", "total_tokens", "prompt_tokens", "completion_tokens", "cache_read_input_tokens", "cache_creation_input_tokens", "promptTokenCount", "candidatesTokenCount", "totalTokenCount", "cachedContentTokenCount", "thoughtsTokenCount"} {
			if usage.Get(key).Float() > 0 {
				return true
			}
		}
	}
	return false
}
