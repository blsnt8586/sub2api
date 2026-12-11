package service

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// UpstreamModelUnavailableReason means one upstream account explicitly rejected
// the requested model. It is request-local routing evidence: try another
// eligible account, but do not report or quarantine the account as unhealthy.
const UpstreamModelUnavailableReason GatewayFailureReason = "upstream_model_unavailable"

// Normalize only actual terminal events, never arbitrary response/request
// objects with an echoed error nested somewhere inside.
func openAIStreamModelUnavailableBody(payload []byte) ([]byte, bool) {
	if !gjson.ValidBytes(payload) {
		return nil, false
	}
	errorObject := gjson.GetBytes(payload, "error")
	if gjson.GetBytes(payload, "type").String() == "response.failed" {
		errorObject = gjson.GetBytes(payload, "response.error")
	}
	if !errorObject.IsObject() {
		return nil, false
	}
	body := []byte(`{"error":` + errorObject.Raw + `}`)
	return body, IsOpenAICompatibleModelNotFound(http.StatusBadRequest, body)
}

// IsUpstreamModelUnavailableError recognizes only an explicit model rejection.
// Bare 404s, endpoint-not-found responses, and errors that merely echo a model
// name must not cause account rotation.
func IsUpstreamModelUnavailableError(account *Account, statusCode int, body []byte) bool {
	if account == nil || len(body) == 0 ||
		!(statusCode == http.StatusBadRequest || statusCode == http.StatusNotFound || (statusCode >= 500 && statusCode <= 599)) {
		return false
	}
	if account.IsOpenAICompatible() {
		return IsOpenAICompatibleModelNotFound(statusCode, body)
	}
	if !gjson.ValidBytes(body) {
		return isExplicitModelUnavailableMessage(string(body))
	}
	if account.Platform == PlatformAntigravity && statusCode == http.StatusNotFound &&
		strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "error.message").String()), "Requested entity was not found.") {
		// Antigravity's model endpoint uses this generic Google 404 envelope for
		// an unknown model ID; the adapter constructs the endpoint itself.
		return true
	}

	code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "error.code").String()))
	if code == "" {
		code = strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "error.type").String()))
	}
	if code == "model_not_found" || code == "model_not_supported" {
		return true
	}
	// Non-model machine codes win over prose. Native generic request/not-found
	// envelopes still require a precise model rejection in their message.
	if code != "" && code != strconv.Itoa(statusCode) && code != "invalid_request_error" &&
		code != "not_found_error" && code != "validationexception" {
		return false
	}
	if gjson.ValidBytes(body) {
		for _, path := range []string{"error.message", "message", "detail"} {
			message := gjson.GetBytes(body, path)
			if message.Type == gjson.String {
				if code == "not_found_error" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(message.Str)), "model:") {
					return true // Native Anthropic: {type:not_found_error,message:model: ID}.
				}
				return isExplicitModelUnavailableMessage(message.Str)
			}
		}
		return false
	}
	return isExplicitModelUnavailableMessage(string(body))
}

var namedModelUnavailablePattern = regexp.MustCompile(`(?i)\b(?:the\s+)?model\s+[\x60'"]?[a-z0-9][a-z0-9_.:/-]*[\x60'"]?\s+(?:does not exist|is not found|was not found|is not supported|is not available|is unavailable)\b|\bmodels/[a-z0-9_.:/-]+\s+(?:is not found|is not supported)\b`)

func isExplicitModelUnavailableMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	if message == "" || !strings.Contains(message, "model") || strings.ContainsAny(message, "<>{}") ||
		strings.Contains(message, "endpoint") || strings.Contains(message, "request url") || strings.Contains(message, "cache") {
		return false
	}
	if namedModelUnavailablePattern.MatchString(message) {
		return true
	}
	for _, phrase := range []string{
		"model not found",
		"model was not found",
		"unknown model",
		"no such model",
		"model does not exist",
		"model is unavailable",
		"model unavailable",
		"model is not available",
		"model is not supported",
		"model unsupported",
		"unsupported model",
		"unsupported model:",
		"model identifier is invalid",
		"invalid model identifier",
	} {
		if strings.Contains(message, phrase) {
			return true
		}
	}
	return false
}

func upstreamModelUnavailableFailover(c *gin.Context, account *Account, statusCode int, headers http.Header, body []byte) *UpstreamFailoverError {
	if !IsUpstreamModelUnavailableError(account, statusCode, body) {
		return nil
	}
	message := sanitizeUpstreamErrorMessage(strings.TrimSpace(extractUpstreamErrorMessage(body)))
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
		ProxyID:            opsUpstreamProxyID(account),
		ProxyName:          opsUpstreamProxyName(account),
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: statusCode,
		UpstreamRequestID:  firstNonEmpty(headers.Get("x-request-id"), headers.Get("x-goog-request-id"), headers.Get("x-amzn-requestid")),
		Kind:               "model_unavailable_failover",
		Scope:              string(GatewayFailureScopeModel),
		Reason:             string(UpstreamModelUnavailableReason),
		Message:            message,
	})
	return NewUpstreamModelUnavailableFailoverError(statusCode, headers, body)
}

// Gemini can transport a structured model rejection inside an HTTP-200 stream.
// Do not emit that frame as successful content or replay already observed work.
func geminiModelUnavailableStreamFailure(c *gin.Context, body []byte, usage *ClaudeUsage, semanticOutputObserved bool, textOnly bool) error {
	if !gjson.ValidBytes(body) {
		return nil
	}
	status := http.StatusBadRequest
	if code := gjson.GetBytes(body, "error.code"); code.Type == gjson.Number {
		if value := int(code.Int()); value == http.StatusNotFound || (value >= 500 && value <= 599) {
			status = value
		}
	}
	if !gjson.GetBytes(body, "error").IsObject() {
		return nil
	}
	mergeObservedGeminiModelUsage(usage, extractGeminiUsage(body))
	semanticOutputObserved = semanticOutputObserved || geminiModelFrameHasParts(body)
	if !IsUpstreamModelUnavailableError(&Account{Platform: PlatformGemini}, status, body) {
		if upstreamServerFailure(status) && !usage.hasObservedTokens() && !semanticOutputObserved && groupTextReplayEnabled(c) && !c.Writer.Written() {
			return &UpstreamFailoverError{StatusCode: status, ResponseBody: append([]byte(nil), body...)}
		}
		return nil
	}
	if textOnly && groupTextReplayEnabled(c) && !usage.hasObservedTokens() {
		f := NewUpstreamModelUnavailableFailoverError(status, nil, body)
		f.ReplayAfterModelRejection = true
		return f
	}
	if usage.hasObservedTokens() || semanticOutputObserved || (c != nil && c.Writer.Written()) {
		return &upstreamStreamReadError{cause: fmt.Errorf("upstream model became unavailable after observed output")}
	}
	if c != nil && c.Request != nil && c.Request.Context().Err() != nil {
		return c.Request.Context().Err()
	}
	return NewUpstreamModelUnavailableFailoverError(status, nil, body)
}

// geminiModelStreamGuard observes original Gemini frames independently of
// downstream adapters, including buffered paths that have not emitted bytes.
// A usage-less frame cannot erase the latest observed positive usage snapshot.
type geminiModelStreamGuard struct {
	usage                  ClaudeUsage
	semanticOutputObserved bool
	nonTextOutput          bool
	pendingData            []string
}

// observeLine buffers complete SSE data events before inspecting or processing
// them. This handles multiline data fields and prevents incomplete JSON
// prefixes from being mistaken for a model rejection.
func (g *geminiModelStreamGuard) observeLine(c *gin.Context, line string) (string, bool, error) {
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "data:") {
		g.pendingData = append(g.pendingData, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		return "", false, nil
	}
	if strings.TrimSpace(line) != "" {
		// Comments, event names and SSE metadata are not content and remain
		// immediately pass-through compatible. Only data fields are assembled.
		return line, true, nil
	}
	return g.finishEvent(c)
}

func (g *geminiModelStreamGuard) finishEvent(c *gin.Context) (string, bool, error) {
	if len(g.pendingData) == 0 {
		return "", true, nil
	}
	payload := strings.Join(g.pendingData, "\n")
	g.pendingData = nil
	body := []byte(payload)
	if !gjson.ValidBytes(body) {
		return "data: " + payload, true, nil
	}
	if response := gjson.GetBytes(body, "response"); response.IsObject() {
		body = []byte(response.Raw)
	}
	mergeObservedGeminiModelUsage(&g.usage, extractGeminiUsage(body))
	g.semanticOutputObserved = g.semanticOutputObserved || geminiModelFrameHasParts(body)
	if groupTextReplayEnabled(c) && !g.nonTextOutput {
		g.nonTextOutput = geminiNonTextOutput(body)
	}
	return "data: " + payload, true, geminiModelUnavailableStreamFailure(c, body, &g.usage, g.semanticOutputObserved, !g.nonTextOutput)
}

func geminiModelFrameHasParts(body []byte) bool {
	for _, candidate := range gjson.GetBytes(body, "candidates").Array() {
		if len(candidate.Get("content.parts").Array()) > 0 {
			return true
		}
	}
	return false
}

func mergeObservedGeminiModelUsage(dst, src *ClaudeUsage) {
	if dst == nil || src == nil || !src.hasObservedTokens() {
		return
	}
	// Gemini counters describe a snapshot: when cached input increases,
	// uncached input may decrease. Retain that latest positive snapshot
	// rather than maximizing buckets independently and double charging.
	*dst = *src
}

// NewUpstreamModelUnavailableFailoverError creates the request-local failover
// signal used by non-OpenAI channel adapters.
func NewUpstreamModelUnavailableFailoverError(statusCode int, headers http.Header, body []byte) *UpstreamFailoverError {
	var clonedHeaders http.Header
	if headers != nil {
		clonedHeaders = headers.Clone()
	}
	return &UpstreamFailoverError{
		StatusCode:        statusCode,
		ResponseBody:      append([]byte(nil), body...),
		ResponseHeaders:   clonedHeaders,
		Scope:             GatewayFailureScopeModel,
		Reason:            UpstreamModelUnavailableReason,
		NextAccountAction: NextAccountRetry,
	}
}

var upstreamModelNotFoundKeywords = []string{"model not found", "unknown model", "not found"}

func isUpstreamModelNotFoundError(statusCode int, body []byte) bool {
	if statusCode != http.StatusNotFound {
		return false
	}
	normalized := normalizeModelNotFoundBody(body)
	if normalized == "" || !strings.Contains(normalized, "model") {
		return false
	}
	return containsModelNotFoundKeyword(normalized)
}

func isModelNotFoundError(statusCode int, body []byte) bool {
	return isUpstreamModelNotFoundError(statusCode, body) || statusCode == http.StatusNotFound
}

// openAICodexPlanGatedModelPhrase matches the deterministic Codex 400 returned
// when a ChatGPT OAuth account's plan cannot serve the requested model, e.g.
// {"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT account."}
// The phrase is compared against the normalized body (lowercased, "_"/"-"
// folded to spaces), so it also matches the same message embedded in
// error.message-style payloads.
const openAICodexPlanGatedModelPhrase = "model is not supported when using codex"

// isOpenAICodexPlanGatedModelError reports whether the upstream response is the
// deterministic Codex rejection of a plan-gated model on a ChatGPT account.
// Unlike transient failures, retrying the same account cannot succeed until the
// account's plan changes, so callers should treat it like model-not-found and
// cool the (account, model) pair down instead of re-selecting the account.
func isOpenAICodexPlanGatedModelError(statusCode int, body []byte) bool {
	if statusCode != http.StatusBadRequest {
		return false
	}
	normalized := normalizeModelNotFoundBody(body)
	if normalized == "" {
		return false
	}
	return strings.Contains(normalized, openAICodexPlanGatedModelPhrase)
}

func containsModelNotFoundKeyword(normalizedBody string) bool {
	if normalizedBody == "" {
		return false
	}
	for _, keyword := range upstreamModelNotFoundKeywords {
		if strings.Contains(normalizedBody, keyword) {
			return true
		}
	}
	return false
}

func normalizeModelNotFoundBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	normalized := strings.ToLower(string(body))
	normalized = strings.NewReplacer("_", " ", "-", " ", "\n", " ", "\r", " ", "\t", " ").Replace(normalized)
	return strings.Join(strings.Fields(normalized), " ")
}
