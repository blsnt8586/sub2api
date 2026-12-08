package service

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func validateGroupAnthropicCacheTTL(ttl string) error {
	switch ttl {
	case "", cacheTTLTarget5m, cacheTTLTarget1h:
		return nil
	default:
		return infraerrors.BadRequest("INVALID_ANTHROPIC_CACHE_TTL", "anthropic_cache_ttl must be empty, 5m, or 1h")
	}
}

func groupAnthropicCacheTTLForPlatform(platform, ttl string) string {
	if platform == PlatformAnthropic && (ttl == cacheTTLTarget5m || ttl == cacheTTLTarget1h) {
		return ttl
	}
	return ""
}

// applyGroupAnthropicCacheTTL adjusts only outgoing Messages bodies for API Key,
// OAuth and Setup Token accounts. Backend-specific protocols and usage accounting
// retain their existing behavior. Applying at egress also covers internal retries.
func applyGroupAnthropicCacheTTL(ctx context.Context, account *Account, body []byte) []byte {
	if account == nil || account.Platform != PlatformAnthropic ||
		(account.Type != AccountTypeAPIKey && !account.IsAnthropicOAuthOrSetupToken()) {
		return body
	}
	group, _ := ctx.Value(ctxkey.Group).(*Group)
	if !IsGroupContextValid(group) {
		return body
	}
	return forceEphemeralCacheControlTTL(body, groupAnthropicCacheTTLForPlatform(group.Platform, group.AnthropicCacheTTL))
}
