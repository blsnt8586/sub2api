//go:build unit

package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAllChannelModelConsistency_CatalogExcludesUnmappedUpstreamEntries(t *testing.T) {
	for _, codex := range []bool{false, true} {
		t.Run(fmt.Sprint(codex), func(t *testing.T) {
			account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
				"model_mapping": map[string]any{"public-a": "upstream-a", "absent-alias": "missing-upstream"},
			}}
			body := `{"object":"list","data":[{"id":"upstream-a","context_window":100},{"id":"unmapped-b","custom":"retained"}]}`
			field, idField := "data", "id"
			if codex {
				body = strings.NewReplacer(`"data"`, `"models"`, `"id"`, `"slug"`).Replace(body)
				field, idField = "models", "slug"
			}
			projected, err := projectAccountModelsBody([]byte(body), account, nil, codex)
			require.NoError(t, err)
			ids := []string{}
			for _, entry := range gjson.GetBytes(projected, field).Array() {
				ids = append(ids, entry.Get(idField).String())
				if entry.Get(idField).String() == "public-a" {
					require.EqualValues(t, 100, entry.Get("context_window").Int())
				}
			}
			require.ElementsMatch(t, []string{"public-a"}, ids)
		})
	}
}

func TestAllChannelModelConsistency_RetirementIgnoresAPIKeyMappingMiss(t *testing.T) {
	accounts := []Account{
		{Platform: PlatformOpenAI, Type: AccountTypeOAuth},
		{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"another": "gpt-other"}}},
	}
	require.True(t, openAIModelRetiredForAccounts(accounts, "gpt-5.5"))
	accounts[1].Credentials = map[string]any{"model_mapping": map[string]any{"gpt-5.5": "gpt-5.5"}}
	require.False(t, openAIModelRetiredForAccounts(accounts, "gpt-5.5"))
	require.True(t, openAIModelRetiredForAccounts(accounts[:1], "gpt-5.5"))
}

func TestAllChannelModelConsistency_DiagnosisRespectsCompositeOwnership(t *testing.T) {
	account := Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"model_mapping": map[string]any{"another": "gpt-test"},
	}}
	svc := &OpenAIGatewayService{accountRepo: &compositeOwnershipAccountRepo{accounts: []Account{account}}}
	ctx := context.Background()
	groupID := int64(6201)
	require.False(t, svc.DiagnoseModelAvailabilityForPlatform(ctx, &groupID, "gpt-test", PlatformOpenAI).HasModelSupport)
	ctx = WithCompositeRouteDecision(ctx, CompositeRouteDecision{
		Matched: true, Source: CompositeRouteSourceAccount, PublicModel: "public-owned", TargetPlatform: PlatformOpenAI, UpstreamModel: "gpt-test",
	})
	diag := svc.DiagnoseModelAvailabilityForPlatform(ctx, &groupID, "gpt-test", PlatformOpenAI)
	require.True(t, diag.HasAccountsInPool)
	require.False(t, diag.HasModelSupport, "ordinary mapping fallback must not steal account-owned composite aliases")
}

func TestAllChannelModelConsistency_ImageSizeDiagnosisExcludesMappingMiss(t *testing.T) {
	groupID := int64(6202)
	account := newOpenAIImageSizeTestAccount(1, 0, "1K")
	account.Credentials = map[string]any{"model_mapping": map[string]any{"other": "gpt-other"}}
	svc := &OpenAIGatewayService{accountRepo: &compositeOwnershipAccountRepo{accounts: []Account{account}}}
	tier, unsupported := svc.OpenAIImageSizeTierUnsupported(context.Background(), &groupID, "gpt-image-2", "3840x2160", "", OpenAIImagesCapabilityNative)
	require.False(t, unsupported, "an unlisted model is not an image-size rejection")
	require.Equal(t, "4K", tier)
	account.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-image-2": "gpt-image-2"}}
	svc.accountRepo = &compositeOwnershipAccountRepo{accounts: []Account{account}}
	_, unsupported = svc.OpenAIImageSizeTierUnsupported(context.Background(), &groupID, "gpt-image-2", "3840x2160", "", OpenAIImagesCapabilityNative)
	require.True(t, unsupported)
	account.Extra = nil
	svc.accountRepo = &compositeOwnershipAccountRepo{accounts: []Account{account}}
	_, unsupported = svc.OpenAIImageSizeTierUnsupported(context.Background(), &groupID, "gpt-image-2", "3840x2160", "", OpenAIImagesCapabilityNative)
	require.False(t, unsupported)
}

func TestAllChannelModelConsistency_BatchInitialSelectionExcludesMappingMiss(t *testing.T) {
	svc, _, _, _, _ := newTestBatchImagePublicService(true)
	repo := svc.AccountRepo.(*publicBatchImageAccountRepo)
	for i := range repo.accounts {
		repo.accounts[i].Credentials = map[string]any{"model_mapping": map[string]any{"other": "gemini-other"}}
	}
	provider, account, err := svc.selectProviderAndAccount(context.Background(), testBatchImageOwner(), BatchImageProviderGeminiAPI, "gemini-unmapped-image")
	require.ErrorIs(t, err, ErrBatchImageNoAccountAvailable)
	require.Nil(t, provider)
	require.Nil(t, account)
	repo.accounts[0].Credentials = map[string]any{"model_mapping": map[string]any{"gemini-unmapped-image": "gemini-upstream-image"}}
	provider, account, err = svc.selectProviderAndAccount(context.Background(), testBatchImageOwner(), BatchImageProviderGeminiAPI, "gemini-unmapped-image")
	require.NoError(t, err)
	require.NotNil(t, provider)
	require.NotNil(t, account)
	require.Equal(t, repo.accounts[0].ID, account.ID)
}

func TestAllChannelModelConsistency_AnthropicCompatStreamReplayBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const rejection = "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"invalid_request_error\",\"code\":\"model_not_supported\",\"message\":\"The requested model cannot be served.\"}}\n\n"
	for _, protocol := range []string{"responses", "chat/completions"} {
		for _, stream := range []bool{false, true} {
			for _, prefix := range []string{"none", "usage", "tool"} {
				t.Run(fmt.Sprintf("%s/stream=%t/%s", protocol, stream, prefix), func(t *testing.T) {
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+protocol, nil)
					body := rejection
					if prefix != "none" {
						usage := "{}"
						if prefix == "usage" {
							usage = `{"input_tokens":10}`
						}
						start := fmt.Sprintf("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_test\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-test\",\"content\":[],\"usage\":%s}}\n\n", usage)
						if prefix == "tool" {
							start += "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"tool_test\",\"name\":\"lookup\",\"input\":{}}}\n\n"
						}
						body = start + body
					}
					resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}
					svc := &GatewayService{}
					var result *ForwardResult
					var err error
					switch {
					case protocol == "responses" && stream:
						result, err = svc.handleResponsesStreamingResponse(resp, c, "claude-test", "claude-test", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
					case protocol == "responses":
						result, err = svc.handleResponsesBufferedStreamingResponse(resp, c, "claude-test", "claude-test", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
					case stream:
						result, err = svc.handleCCStreamingFromAnthropic(resp, c, "claude-test", "claude-test", nil, time.Now())
					default:
						result, err = svc.handleCCBufferedFromAnthropic(resp, c, "claude-test", "claude-test", nil, time.Now())
					}
					require.Error(t, err)
					var failover *UpstreamFailoverError
					if prefix == "none" {
						require.ErrorAs(t, err, &failover)
						require.Equal(t, UpstreamModelUnavailableReason, failover.Reason)
						require.Nil(t, result)
						require.False(t, c.Writer.Written())
					} else {
						require.False(t, errors.As(err, &failover), "observed usage or tool output must never be replayed")
						if prefix == "usage" {
							require.NotNil(t, result)
							require.Equal(t, 10, result.Usage.InputTokens)
						}
					}
				})
			}
		}
	}
}
