package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

const openAIToolContextDiagnosticsKey = "openai_tool_context_diagnostics"

// Counts only: never retain IDs, tool names, arguments, results, or model text.
type openAIToolContextSummary struct {
	Calls              int  `json:"calls"`
	Outputs            int  `json:"outputs"`
	Matched            int  `json:"matched"`
	CallsWithoutOutput int  `json:"calls_without_output"`
	OutputsWithoutCall int  `json:"outputs_without_call"`
	MissingCallIDs     int  `json:"missing_call_ids"`
	PreviousResponse   bool `json:"previous_response"`
}

type openAIToolContextDiagnostics struct {
	Incoming, Outgoing openAIToolContextSummary
	OutgoingObserved   bool
	Logged             bool
}

func summarizeOpenAIToolContext(body []byte) openAIToolContextSummary {
	summary := openAIToolContextSummary{PreviousResponse: strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String()) != ""}
	calls, outputs := map[string]struct{}{}, map[string]struct{}{}
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return summary
	}
	input.ForEach(func(_, item gjson.Result) bool {
		kind := strings.TrimSpace(item.Get("type").String())
		call := false
		switch kind {
		case "function_call", "custom_tool_call", "tool_search_call", "mcp_tool_call", "computer_call":
			summary.Calls++
			call = true
		case "function_call_output", "custom_tool_call_output", "tool_search_output", "tool_search_call_output", "mcp_tool_call_output", "computer_call_output":
			summary.Outputs++
		default:
			return true
		}
		id := strings.TrimSpace(item.Get("call_id").String())
		if id == "" && call {
			id = strings.TrimSpace(item.Get("id").String())
		}
		if id == "" {
			summary.MissingCallIDs++
		} else if call {
			calls[id] = struct{}{}
		} else {
			outputs[id] = struct{}{}
		}
		return true
	})
	for id := range calls {
		if _, ok := outputs[id]; ok {
			summary.Matched++
		} else {
			summary.CallsWithoutOutput++
		}
	}
	for id := range outputs {
		if _, ok := calls[id]; !ok {
			summary.OutputsWithoutCall++
		}
	}
	return summary
}

func beginOpenAIToolContextDiagnostics(c *gin.Context, body []byte) {
	if c != nil {
		c.Set(openAIToolContextDiagnosticsKey, &openAIToolContextDiagnostics{Incoming: summarizeOpenAIToolContext(body)})
	}
}

func getOpenAIToolContextDiagnostics(c *gin.Context) *openAIToolContextDiagnostics {
	if c == nil {
		return nil
	}
	value, _ := c.Get(openAIToolContextDiagnosticsKey)
	state, _ := value.(*openAIToolContextDiagnostics)
	return state
}

func observeOpenAIOutgoingToolContext(c *gin.Context, body []byte) {
	if state := getOpenAIToolContextDiagnostics(c); state != nil {
		state.Outgoing = summarizeOpenAIToolContext(body)
		state.OutgoingObserved = true
		state.Logged = false
	}
}

func logOpenAIMissingToolOutput(c *gin.Context, account *Account, message string) {
	// Do not log the message: it contains upstream IDs and may echo tool data.
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(message)), "no tool output found for ") {
		return
	}
	state := getOpenAIToolContextDiagnostics(c)
	if state == nil || state.Logged || c.Request == nil {
		return
	}
	state.Logged = true
	fields := []zap.Field{
		zap.Any("incoming", state.Incoming), zap.Any("outgoing", state.Outgoing),
		zap.Bool("outgoing_observed", state.OutgoingObserved),
		zap.Bool("paired_results_lost", state.OutgoingObserved && state.Outgoing.Matched < state.Incoming.Matched),
	}
	if account != nil {
		fields = append(fields, zap.Int64("account_id", account.ID))
	}
	logger.FromContext(c.Request.Context()).Warn("openai.tool_context_missing_output", fields...)
}
