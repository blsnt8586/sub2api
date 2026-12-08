package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	opsPendingSessionKey     = "ops_pending_error_session"
	opsSnapshotMaxBody       = 32 << 20
	opsSnapshotMaxContext    = 16 << 20
	opsSnapshotPendingBudget = 64 << 20
)

// Use the handler's decoded input buffer only until Ops has classified the
// final outcome. Only the sanitized diagnostic copy enters the async queue.
type pendingOpsSession struct {
	mu              sync.Mutex
	body            []byte
	bodyBytes       int
	captured        bool
	reserved        int64
	omitted         string
	wsSnapshotBytes int
	wsReserved      int64
}

var opsSnapshotPendingBytes atomic.Int64

func (p *pendingOpsSession) releaseBody() {
	p.body = nil
	if p.reserved > 0 {
		opsSnapshotPendingBytes.Add(-p.reserved)
		p.reserved = 0
	}
}

func (p *pendingOpsSession) releaseSnapshots() {
	if p.wsReserved > 0 {
		opsSnapshotPendingBytes.Add(-p.wsReserved)
		p.wsReserved = 0
	}
}

func attachOpsSessionBody(c *gin.Context, body []byte) {
	if v, ok := c.Get(opsPendingSessionKey); ok {
		p := v.(*pendingOpsSession)
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.captured {
			return // Keep the original, not a later routing/model rewrite.
		}
		p.captured = true
		p.bodyBytes = len(body)
		p.body = nil
		if len(body) > opsSnapshotMaxBody {
			p.omitted = "body_size_limit"
			return
		}
		// Charge the retained allocation, not just the visible JSON length:
		// a tiny body may sit in a large preallocated/preread buffer.
		retained := int64(cap(body))
		for {
			used := opsSnapshotPendingBytes.Load()
			if retained > opsSnapshotPendingBudget-used {
				p.omitted = "capture_busy"
				return
			}
			if opsSnapshotPendingBytes.CompareAndSwap(used, used+retained) {
				p.body, p.reserved = body, retained
				return
			}
		}
	}
}

func beginOpsSessionCapture(c *gin.Context, ops *service.OpsService) {
	if c.Request == nil || !ops.SessionCaptureEnabled(c.Request.Context()) {
		return
	}
	c.Set(opsPendingSessionKey, &pendingOpsSession{})
	ctx := pkghttputil.WithRequestBodyObserver(c.Request.Context(), func(body []byte) {
		attachOpsSessionBody(c, body)
	})
	ctx = service.WithOpsErrorSessionCapture(ctx, func(at time.Time, status int, code string) string {
		key := getOpsAPIKey(c)
		if key == nil || key.User == nil {
			return ""
		}
		entry := &service.OpsInsertErrorLogInput{UserID: &key.User.ID, StatusCode: status, ErrorType: code, RequestPath: c.Request.URL.Path, CreatedAt: at}
		captureOpsErrorSession(c, entry, code)
		value, _ := c.Get(opsPendingSessionKey)
		p := value.(*pendingOpsSession)
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.wsSnapshotBytes+len(entry.SessionSnapshot) > opsSnapshotMaxContext {
			return opsSessionQueueFallback(entry)
		}
		// WS errors wait for connection close before the middleware queues
		// them. Bound their retained sanitized content across ALL connections,
		// not only per connection, using the shared pending-memory budget.
		size := int64(len(entry.SessionSnapshot))
		for {
			used := opsSnapshotPendingBytes.Load()
			if size > opsSnapshotPendingBudget-used {
				return opsSessionQueueFallback(entry)
			}
			if opsSnapshotPendingBytes.CompareAndSwap(used, used+size) {
				p.wsSnapshotBytes += int(size)
				p.wsReserved += size
				return entry.SessionSnapshot
			}
		}
	})
	c.Request = c.Request.WithContext(ctx)
}

func resetOpsSessionBody(c *gin.Context, body []byte) {
	if value, ok := c.Get(opsPendingSessionKey); ok {
		p := value.(*pendingOpsSession)
		p.mu.Lock()
		p.releaseBody()
		p.bodyBytes, p.captured, p.omitted = 0, false, ""
		p.mu.Unlock()
		attachOpsSessionBody(c, body)
	}
}

func hasOpsSessionCapture(c *gin.Context) bool {
	_, pending := c.Get(opsPendingSessionKey)
	key := getOpsAPIKey(c)
	return pending && key != nil && key.User != nil && key.User.ID > 0
}

type opsSessionSnapshot struct {
	Session        string          `json:"session_fingerprint,omitempty"`
	ExpiresAt      time.Time       `json:"expires_at"`
	Code           string          `json:"error_code"`
	Method         string          `json:"method,omitempty"`
	RequestPath    string          `json:"request_path,omitempty"`
	Status         int             `json:"status_code,omitempty"`
	InputField     string          `json:"input_field,omitempty"`
	BodyBytes      int             `json:"body_bytes"`
	Previous       string          `json:"previous_response_fingerprint,omitempty"`
	ItemCount      int             `json:"input_items"`
	EncryptedCount int             `json:"encrypted_items"`
	LastEncrypted  string          `json:"last_encrypted_fingerprint,omitempty"`
	Context        json.RawMessage `json:"request_context,omitempty"`
	Omitted        string          `json:"omitted_reason,omitempty"`
}

var opsSnapshotBuilders = make(chan struct{}, 2)

func captureOpsErrorSession(c *gin.Context, entry *service.OpsInsertErrorLogInput, code string) {
	v, ok := c.Get(opsPendingSessionKey)
	// Only error-recording paths call this function. The wire status may still
	// be 200 for a failed SSE/WS turn or an upstream policy rejection.
	if !ok || entry.UserID == nil || *entry.UserID <= 0 {
		return
	}
	p := v.(*pendingOpsSession)
	p.mu.Lock()
	defer p.mu.Unlock()
	if code == "" {
		code = entry.ErrorType
	}
	snapshot := opsSessionSnapshot{ExpiresAt: entry.CreatedAt.Add(service.OpsSessionSnapshotTTL), Code: code, BodyBytes: p.bodyBytes, Session: fingerprintSessionValue(service.ExtractClientSessionID(c)), Method: c.Request.Method, RequestPath: entry.RequestPath, Status: entry.StatusCode}
	switch {
	case !p.captured:
		// Do not start another blocking body read after failure/cancellation.
		if c.Request.ContentLength > 0 {
			snapshot.BodyBytes = int(c.Request.ContentLength)
			snapshot.Omitted = "body_not_read"
		} else if c.Request.Body != nil && c.Request.Body != http.NoBody {
			snapshot.Omitted = "body_not_read"
		} else {
			snapshot.Omitted = "no_body"
		}
	case p.bodyBytes == 0:
		snapshot.Omitted = "no_body"
	case p.body == nil:
		snapshot.Omitted = p.omitted
	default:
		select {
		case opsSnapshotBuilders <- struct{}{}:
			defer func() { <-opsSnapshotBuilders }()
			snapshot.extract(p.body)
		default:
			snapshot.Omitted = "capture_busy"
		}
	}
	if payload, err := json.Marshal(snapshot); err == nil {
		entry.SessionSnapshot = string(payload)
	}
}

// Keep the size and classification from the leading metadata without decoding
// or retaining the large request_context when the async queue is under pressure.
func opsSessionQueueFallback(entry *service.OpsInsertErrorLogInput) string {
	raw := entry.SessionSnapshot
	payload, _ := json.Marshal(opsSessionSnapshot{
		ExpiresAt:   entry.CreatedAt.Add(service.OpsSessionSnapshotTTL),
		Code:        gjson.Get(raw, "error_code").Str,
		Method:      gjson.Get(raw, "method").Str,
		RequestPath: gjson.Get(raw, "request_path").Str,
		Status:      int(gjson.Get(raw, "status_code").Int()),
		InputField:  gjson.Get(raw, "input_field").Str,
		BodyBytes:   int(gjson.Get(raw, "body_bytes").Int()),
		Omitted:     "queue_pressure",
	})
	return string(payload)
}

// Fingerprint the wire value. Neither ciphertext nor opaque continuation/call IDs leave the request.
func opsSessionFingerprint(v gjson.Result) string {
	if v.Type != gjson.String || v.Str == "" {
		return ""
	}
	return fingerprintSessionValue(v.Str)
}

func fingerprintSessionValue(value string) string {
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:10])
}

// Preserve the entire input in wire order, including unknown item types, plus
// the other fields that define the model context. Never capture HTTP headers.
func (s *opsSessionSnapshot) extract(body []byte) {
	body = bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf})
	if !json.Valid(body) {
		s.Omitted = "invalid_context"
		return
	}
	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		s.Omitted = "invalid_context"
		return
	}
	s.Previous = opsSessionFingerprint(root.Get("previous_response_id"))
	input := gjson.Result{}
	for _, field := range []string{"input", "messages", "contents", "requests", "prompt"} {
		if candidate := root.Get(field); candidate.Exists() {
			s.InputField, input = field, candidate
			break
		}
	}
	count := func(item gjson.Result) {
		s.ItemCount++
		if fp := opsSessionFingerprint(item.Get("encrypted_content")); fp != "" {
			s.EncryptedCount++
			s.LastEncrypted = fp
		}
	}
	if input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool { count(item); return true })
	} else if input.Exists() {
		count(input)
	}
	var w sessionContextWriter
	w.WriteByte('{')
	root.ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "model", "input", "messages", "contents", "requests", "prompt", "system", "systemInstruction", "system_instruction",
			"instructions", "tools", "tool_choice", "toolConfig", "tool_config", "generationConfig", "generation_config", "safetySettings", "safety_settings", "cachedContent", "cached_content",
			"previous_response_id", "conversation", "reasoning", "text", "truncation", "stream", "stream_options", "temperature", "top_p", "top_k", "max_tokens", "max_output_tokens", "max_completion_tokens", "thinking", "stop", "stop_sequences", "response_format", "parallel_tool_calls", "service_tier", "modalities", "audio":
			if w.Len() > 1 {
				w.WriteByte(',')
			}
			w.quoted(key.Str)
			w.WriteByte(':')
			w.value(key.Str, value, 0)
		}
		return w.omitted == ""
	})
	w.WriteByte('}')
	if w.Len() > opsSnapshotMaxContext {
		w.omitted = "context_size_limit"
	}
	if w.omitted != "" {
		s.Omitted = w.omitted
		return
	}
	s.Context = w.Bytes()
}

// Walk one JSON value at a time rather than allocating a Go object for every
// element of a potentially multi-MiB request. No partial context is returned.
type sessionContextWriter struct {
	bytes.Buffer
	omitted string
}

func (w *sessionContextWriter) quoted(value string) {
	if len(value) > opsSnapshotMaxContext-w.Len() {
		w.omitted = "context_size_limit"
		return
	}
	encoded, _ := json.Marshal(value)
	if len(encoded) > opsSnapshotMaxContext-w.Len() {
		w.omitted = "context_size_limit"
		return
	}
	w.Write(encoded)
}

func (w *sessionContextWriter) value(key string, v gjson.Result, depth int) {
	if w.omitted != "" {
		return
	}
	if w.Len() >= opsSnapshotMaxContext {
		w.omitted = "context_size_limit"
		return
	}
	if depth > 96 {
		w.omitted = "context_depth_limit"
		return
	}
	switch strings.ToLower(key) {
	case "encrypted_content", "call_id", "previous_response_id", "id", "conversation_id", "file_id", "cachedcontent", "cached_content":
		if fp := opsSessionFingerprint(v); fp != "" {
			w.quoted("sha256:" + fp)
			return
		}
	case "conversation":
		if v.Type == gjson.String {
			w.quoted("sha256:" + opsSessionFingerprint(v))
			return
		}
	case "file_data", "image_url", "file_url", "fileuri", "file_uri", "image_base64", "audio_data", "server_url", "b64_json", "headers", "authorization", "auth", "authentication":
		w.quoted("[omitted]")
		return
	}
	if service.IsOpsSessionCredentialField(key) {
		w.quoted("[redacted]")
		return
	}
	switch {
	case v.IsArray(), v.IsObject():
		object := v.IsObject()
		if object {
			w.WriteByte('{')
		} else {
			w.WriteByte('[')
		}
		first := true
		v.ForEach(func(k, child gjson.Result) bool {
			if !first {
				w.WriteByte(',')
			}
			first = false
			if object {
				w.quoted(k.Str)
				w.WriteByte(':')
			}
			if k.Str == "data" && child.Type == gjson.String && (key == "input_audio" || key == "source" || key == "inlineData" || key == "inline_data" || key == "audio") {
				w.quoted("[omitted]")
			} else {
				w.value(k.Str, child, depth+1)
			}
			return w.omitted == ""
		})
		if object {
			w.WriteByte('}')
		} else {
			w.WriteByte(']')
		}
	case v.Type == gjson.String:
		text := v.Str
		// Tool arguments and outputs often contain another serialized object.
		if key == "arguments" || key == "output" {
			trimmed := strings.TrimSpace(text)
			if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && gjson.Valid(trimmed) {
				var inner sessionContextWriter
				inner.value("", gjson.Parse(trimmed), depth+1)
				if inner.omitted != "" {
					w.omitted = inner.omitted
					return
				}
				w.quoted(inner.String())
				return
			}
		}
		w.quoted(redactOpsSessionText(text))
	default:
		w.WriteString(v.Raw)
	}
	if w.Len() > opsSnapshotMaxContext {
		w.omitted = "context_size_limit"
	}
}

// Keep normal multiline content intact. Lines containing credential syntax
// are withheld as a unit (including values with spaces or quotes).
var sensitiveSessionLine = regexp.MustCompile(`(?i)authorization\s*[:=]|(?:set-)?cookie\s*[:=]|bearer\s+|\b(?:sk|rk|ghp|github_pat|xox[baprs])[-_]|(?:api[-_ ]?key|access[-_ ]?token|refresh[-_ ]?token|password|secret)["']?\s*[:=]|://[^/\s]+:[^/\s]+@|data:[^,\s]*;base64,`)
var privateKeyBlock = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`)

func redactOpsSessionText(text string) string {
	if strings.Contains(text, "-----BEGIN ") {
		text = privateKeyBlock.ReplaceAllString(text, "[redacted]")
	}
	if sensitiveSessionLine.MatchString(text) {
		var cleaned strings.Builder
		for line := range strings.SplitAfterSeq(text, "\n") {
			if sensitiveSessionLine.MatchString(line) {
				cleaned.WriteString("[redacted]")
				if strings.HasSuffix(line, "\n") {
					cleaned.WriteByte('\n')
				}
			} else {
				cleaned.WriteString(line)
			}
		}
		text = cleaned.String()
	}
	return securityaudit.RedactPromptText(text)
}
