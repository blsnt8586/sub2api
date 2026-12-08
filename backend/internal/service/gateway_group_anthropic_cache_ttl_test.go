package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewayGroupAnthropicCacheTTLPassthroughStream(t *testing.T) {
	const model = "claude-sonnet-4-6"
	for _, ttl := range []string{"", "5m", "1h"} {
		name := ttl
		if name == "" {
			name = "follow request"
		}
		t.Run(name, func(t *testing.T) {
			// A mock Anthropic-compatible upstream deliberately reports 5m even
			// when asked for 1h: the gateway must not re-label that usage.
			const upstreamSSE = "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10,\"cache_creation_input_tokens\":100,\"cache_creation\":{\"ephemeral_5m_input_tokens\":100}}}}\n\ndata: {\"type\":\"message_stop\"}\n\n"
			upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(upstreamSSE)),
			}}
			cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}
			svc := &GatewayService{cfg: cfg, httpUpstream: upstream, rateLimitService: &RateLimitService{}}
			account := newAnthropicAPIKeyAccountForTest()
			group := &Group{ID: 42, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true, AnthropicCacheTTL: ttl}
			ctx := context.WithValue(context.Background(), ctxkey.Group, group)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
			body := []byte(`{"model":"` + model + `","stream":true,"cache_control":{"type":"ephemeral"},"system":[{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":[{"type":"text","text":"y","cache_control":{"type":"ephemeral"}},{"type":"text","text":"z"}]}],"tools":[{"name":"tool","cache_control":{"type":"ephemeral","ttl":"5m"}}]}`)
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
			require.NoError(t, err)
			result, err := svc.Forward(ctx, c, account, parsed)
			require.NoError(t, err)
			require.True(t, result.Stream)
			require.Equal(t, 100, result.Usage.CacheCreation5mTokens)
			require.Zero(t, result.Usage.CacheCreation1hTokens)
			require.Contains(t, rec.Body.String(), `"ephemeral_5m_input_tokens":100`)
			if ttl == "" {
				require.Equal(t, body, upstream.lastBody)
			} else {
				for _, path := range []string{"cache_control", "system.0.cache_control", "messages.0.content.0.cache_control", "tools.0.cache_control"} {
					require.Equal(t, ttl, gjson.GetBytes(upstream.lastBody, path+".ttl").String(), path)
				}
			}
			require.False(t, gjson.GetBytes(upstream.lastBody, "messages.0.content.1.cache_control").Exists())
		})
	}
}

func TestGatewayGroupAnthropicCacheTTLStandardAndCountTokens(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxkey.Group, &Group{
		ID: 2, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true, AnthropicCacheTTL: "5m",
	})
	svc := &GatewayService{cfg: &config.Config{}}
	// Simulate an earlier global 1h injection. The outgoing group policy wins.
	body := injectAnthropicCacheControlTTL1h([]byte(`{"model":"claude-sonnet-4-6","system":[{"type":"text","text":"x","cache_control":{"type":"ephemeral"}}]}`))
	for _, accountType := range []string{AccountTypeAPIKey, AccountTypeOAuth, AccountTypeSetupToken} {
		t.Run(accountType, func(t *testing.T) {
			account := &Account{Platform: PlatformAnthropic, Type: accountType}
			tokenType := "oauth"
			if accountType == AccountTypeAPIKey {
				tokenType = "apikey"
			}
			req, wire, err := svc.buildUpstreamRequest(ctx, nil, account, body, "mock-token", tokenType, "claude-sonnet-4-6", false, false)
			require.NoError(t, err)
			defer req.Body.Close()
			raw, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.Equal(t, wire, raw)
			require.Equal(t, "5m", gjson.GetBytes(raw, "system.0.cache_control.ttl").String())
		})
	}
	count, err := svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(ctx, nil, &Account{Platform: PlatformAnthropic, Type: AccountTypeAPIKey}, body, "mock-token")
	require.NoError(t, err)
	defer count.Body.Close()
	raw, err := io.ReadAll(count.Body)
	require.NoError(t, err)
	require.Equal(t, "1h", gjson.GetBytes(raw, "system.0.cache_control.ttl").String())

	require.Equal(t, body, applyGroupAnthropicCacheTTL(ctx, &Account{Platform: PlatformAnthropic, Type: AccountTypeBedrock}, body))
	require.Equal(t, body, applyGroupAnthropicCacheTTL(ctx, &Account{Platform: PlatformAnthropic, Type: AccountTypeServiceAccount}, body))
	require.Equal(t, body, applyGroupAnthropicCacheTTL(ctx, &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, body))
}

func TestGatewayGroupAnthropicCacheTTLSnapshot(t *testing.T) {
	group := &Group{ID: 42, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true, AnthropicCacheTTL: "1h"}
	key := &APIKey{GroupID: &group.ID, Group: group, User: &User{ID: 2}}
	svc := &APIKeyService{}
	snapshot := svc.snapshotFromAPIKey(context.Background(), key)
	require.Equal(t, "1h", snapshot.Group.AnthropicCacheTTL)
	materialized, used, err := svc.applyAuthCacheEntry("key", &APIKeyAuthCacheEntry{Snapshot: snapshot})
	require.NoError(t, err)
	require.True(t, used)
	require.Equal(t, "1h", materialized.Group.AnthropicCacheTTL)
}

func TestGatewayGroupAnthropicCacheTTLCompactionPrecedence(t *testing.T) {
	// Upstream defaults Claude Code compaction requests to 5m. An explicit
	// group policy still controls the final outgoing request in both paths.
	body := injectAnthropicCacheControlTTL1h(compactionTestBody(t, compactionTestJSONString(t, testCompactPrompt), "1h"))
	requireCompactionTestTTLs(t, body, "5m")
	svc := &GatewayService{cfg: &config.Config{}}
	for _, ttl := range []string{"", "5m", "1h"} {
		ctx := context.WithValue(context.Background(), ctxkey.Group, &Group{
			ID: 42, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true, AnthropicCacheTTL: ttl,
		})
		want := ttl
		if want == "" {
			want = "5m"
		}
		for _, accountType := range []string{AccountTypeAPIKey, AccountTypeOAuth, AccountTypeSetupToken} {
			t.Run(ttl+"/"+accountType, func(t *testing.T) {
				account := &Account{Platform: PlatformAnthropic, Type: accountType}
				tokenType := "oauth"
				if accountType == AccountTypeAPIKey {
					tokenType = "apikey"
				}
				req, wire, err := svc.buildUpstreamRequest(ctx, nil, account, body, "mock-token", tokenType, "claude-sonnet-4-6", true, false)
				require.NoError(t, err)
				defer req.Body.Close()
				raw, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				require.Equal(t, wire, raw)
				requireCompactionTestTTLs(t, raw, want)
			})
		}
		t.Run(ttl+"/passthrough", func(t *testing.T) {
			account := &Account{Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
			req, wire, err := svc.buildUpstreamRequestAnthropicAPIKeyPassthrough(ctx, nil, account, body, "mock-token")
			require.NoError(t, err)
			defer req.Body.Close()
			raw, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.Equal(t, wire, raw)
			requireCompactionTestTTLs(t, raw, want)
		})
	}
}
