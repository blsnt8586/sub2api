package service

import (
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Retain the replay decision without logging output, tool arguments, or raw
// transport errors. Committed read failures also need an upstream Ops event;
// otherwise they appear as un-attributed internal gateway errors.
func (s *OpenAIGatewayService) recordOpenAIStreamReadBoundary(c *gin.Context, account *Account, path, requestID string, semanticOutput, visibleOutput, canFailover bool, cause error) {
	if c == nil || c.Request == nil {
		return
	}
	code, message := classifyOpenAIUpstreamStreamReadError(cause)
	written := -1
	if c.Writer != nil {
		written = c.Writer.Size()
	}
	fields := []zap.Field{
		zap.String("stream_path", path), zap.String("upstream_request_id", requestID),
		zap.String("error_code", code), zap.Int("written_bytes", written),
		zap.Int("queue_heartbeat_bytes", GatewayStreamHeartbeatBytes(c)),
		zap.Bool("semantic_output_seen", semanticOutput), zap.Bool("visible_output_seen", visibleOutput),
		zap.Bool("can_failover", canFailover),
	}
	if account != nil {
		fields = append(fields, zap.Int64("account_id", account.ID))
	}
	logger.FromContext(c.Request.Context()).Warn("openai.stream_read_failure", fields...)
	if !canFailover {
		payload := []byte(fmt.Sprintf(`{"type":"error","code":%q,"message":%q}`, code, message))
		s.recordOpenAIStreamUpstreamError(c, account, path == "passthrough_sse", requestID, "stream_read_error", payload, message)
	}
}
