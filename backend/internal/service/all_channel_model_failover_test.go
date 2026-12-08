//go:build unit

package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAllChannelModelFailover_MappingMissIsFiltered(t *testing.T) {
	for _, tc := range []struct {
		name, platform, accountType, model string
	}{
		{"anthropic_api_key", PlatformAnthropic, AccountTypeAPIKey, "claude-regression-unmapped"},
		{"anthropic_oauth", PlatformAnthropic, AccountTypeOAuth, "claude-regression-unmapped"},
		{"gemini", PlatformGemini, AccountTypeAPIKey, "gemini-regression-unmapped"},
		{"antigravity", PlatformAntigravity, AccountTypeOAuth, "gemini-regression-unmapped"},
		{"bedrock", PlatformAnthropic, AccountTypeBedrock, "claude-regression-unmapped"},
		{"openai_api_key", PlatformOpenAI, AccountTypeAPIKey, "gpt-regression-unmapped"},
		{"openai_oauth", PlatformOpenAI, AccountTypeOAuth, "gpt-regression-unmapped"},
		{"grok", PlatformGrok, AccountTypeAPIKey, "grok-regression-unmapped"},
		{"kimi", PlatformKimi, AccountTypeAPIKey, "kimi-regression-unmapped"},
		{"zhipu", PlatformZhipu, AccountTypeAPIKey, "glm-regression-unmapped"},
		{"deepseek", PlatformDeepseek, AccountTypeAPIKey, "deepseek-regression-unmapped"},
		{"minimax", PlatformMiniMax, AccountTypeAPIKey, "minimax-regression-unmapped"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, configured := range []bool{false, true} {
				t.Run(fmt.Sprintf("mapping_configured=%t", configured), func(t *testing.T) {
					account := &Account{ID: 4101, Platform: tc.platform, Type: tc.accountType}
					if configured {
						account.Credentials = map[string]any{
							"model_mapping": map[string]any{"another-public-model": "another-upstream-model"},
						}
					}
					_, matched := account.ResolveMappedModel(tc.model)
					require.False(t, matched, "fixture must exercise a real mapping miss")
					want := !configured && tc.platform != PlatformAntigravity && tc.platform != PlatformGrok && tc.platform != PlatformDeepseek
					require.Equal(t, want, accountCanAttemptMappedModel(account, tc.model))
					require.Equal(t, want, accountCanAttemptModelWithContext(context.Background(), account, tc.model))
					require.Equal(t, want, accountCanAttemptModelWithContext(WithThinkingEnabled(context.Background(), true, false), account, tc.model))
					require.Equal(t, tc.model, account.GetMappedModel(tc.model), "a miss must preserve the requested model")
				})
			}
		})
	}
}

func TestAllChannelModelFailover_ExplicitMappingsRemainForwardingRewrites(t *testing.T) {
	for _, tc := range []struct {
		name, platform, accountType, target string
	}{
		{"anthropic", PlatformAnthropic, AccountTypeAPIKey, "claude-sonnet-4-6"},
		{"gemini", PlatformGemini, AccountTypeAPIKey, "gemini-2.5-pro"},
		{"antigravity", PlatformAntigravity, AccountTypeOAuth, "claude-sonnet-4-6"},
		{"bedrock", PlatformAnthropic, AccountTypeBedrock, "arn:aws:bedrock:us-east-1:123456789012:inference-profile/regression-profile"},
		{"openai_compatible", PlatformOpenAI, AccountTypeAPIKey, "gpt-6.1-sol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{Platform: tc.platform, Type: tc.accountType, Credentials: map[string]any{
				"model_mapping": map[string]any{
					"public-regression-exact": tc.target,
					"public-regression-*":     tc.target,
					"public-*":                "less-specific-target",
				},
			}}
			for _, model := range []string{"public-regression-exact", "public-regression-wildcard"} {
				require.True(t, accountCanAttemptMappedModel(account, model))
				require.True(t, accountCanAttemptModelWithContext(context.Background(), account, model))
				mapped, matched := account.ResolveMappedModel(model)
				require.True(t, matched)
				require.Equal(t, tc.target, mapped)
				if tc.platform == PlatformAntigravity {
					require.Equal(t, tc.target, (&AntigravityGatewayService{}).getMappedModel(account, model))
				}
				if account.IsBedrock() {
					mapped, ok := ResolveBedrockModelID(account, model)
					require.True(t, ok)
					require.Equal(t, tc.target, mapped)
				}
			}
		})
	}
}

func TestAllChannelModelFailover_HardModelConstraintsRemain(t *testing.T) {
	for _, tc := range []struct {
		name    string
		account *Account
		model   string
		want    bool
	}{
		{"nil_account", nil, "gpt-6.1-sol", false},
		{"empty_model_defers_validation", &Account{Platform: PlatformAnthropic}, " ", true},
		{"oauth_foreign_family", &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}, "claude-regression", false},
		{"setup_token_foreign_family", &Account{Platform: PlatformOpenAI, Type: AccountTypeSetupToken}, "gemini-regression", false},
		{"oauth_retired_target", &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}, "gpt-5.5", false},
		{"api_key_retirement_does_not_apply", &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, "gpt-5.5", true},
		{"explicit_mapping_to_valid_oauth_target", &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{
			"model_mapping": map[string]any{"claude-regression": "gpt-6.1-sol"},
		}}, "claude-regression", true},
		{"explicit_mapping_to_retired_oauth_target", &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{
			"model_mapping": map[string]any{"public-regression": "gpt-5.5"},
		}}, "public-regression", false},
		{"passthrough_explicit_filter_rejects_miss", &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Extra:       map[string]any{"openai_passthrough": true, "openai_passthrough_model_filter": true},
			Credentials: map[string]any{"model_mapping": map[string]any{"allowed-model": "upstream-only"}},
		}, "gpt-regression", false},
		{"passthrough_filter_accepts_source", &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Extra:       map[string]any{"openai_passthrough": true, "openai_passthrough_model_filter": true},
			Credentials: map[string]any{"model_mapping": map[string]any{"allowed-model": "upstream-only"}},
		}, "allowed-model", true},
		{"passthrough_targets_do_not_grant_access", &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Extra:       map[string]any{"openai_passthrough": true, "openai_passthrough_model_filter": true},
			Credentials: map[string]any{"model_mapping": map[string]any{"allowed-model": "upstream-only"}},
		}, "upstream-only", false},
		{"passthrough_without_filter_ignores_leftover_mapping", &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Extra:       map[string]any{"openai_passthrough": true},
			Credentials: map[string]any{"model_mapping": map[string]any{"allowed-model": "upstream-only"}},
		}, "gpt-regression", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, accountCanAttemptMappedModel(tc.account, tc.model))
			require.Equal(t, tc.want, accountCanAttemptModelWithContext(context.Background(), tc.account, tc.model))
		})
	}
}

func TestAllChannelModelFailover_CompositeAccountOwnershipRemainsStrict(t *testing.T) {
	for _, platform := range []string{PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformOpenAI} {
		t.Run(platform, func(t *testing.T) {
			const publicModel = "public-owned-regression"
			const upstreamModel = "mapped-upstream-regression"
			ctx := WithCompositeRouteDecision(context.Background(), CompositeRouteDecision{
				Matched: true, Source: CompositeRouteSourceAccount, PublicModel: publicModel,
				TargetPlatform: platform, UpstreamModel: upstreamModel,
			})
			nonOwner := &Account{Platform: platform, Type: AccountTypeAPIKey, Credentials: map[string]any{
				"model_mapping": map[string]any{"another-public-model": upstreamModel},
			}}
			owner := &Account{Platform: platform, Type: AccountTypeAPIKey, Credentials: map[string]any{
				"model_mapping": map[string]any{publicModel: upstreamModel},
			}}
			require.False(t, accountCanAttemptModelWithContext(context.Background(), nonOwner, upstreamModel))
			require.False(t, accountCanAttemptModelWithContext(ctx, nonOwner, upstreamModel))
			require.True(t, accountCanAttemptModelWithContext(ctx, owner, upstreamModel))
		})
	}
}

func TestAllChannelModelFailover_SchedulerPreservesPlatformAndCooldownConstraints(t *testing.T) {
	ctx := context.Background()
	svc := &GatewayService{}
	future := time.Now().Add(time.Hour)
	for _, platform := range []string{PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformOpenAI} {
		t.Run(platform, func(t *testing.T) {
			account := &Account{Platform: platform, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
				Credentials: map[string]any{"model_mapping": map[string]any{"public-regression": "upstream-regression"}},
			}
			require.False(t, accountCanAttemptModelWithContext(ctx, account, "mapping-miss-regression"))
			require.True(t, svc.isAccountAllowedForPlatform(account, platform, false))
			require.False(t, svc.isAccountAllowedForPlatform(account, PlatformKiro, false))
			require.True(t, svc.isAccountSchedulableForModelSelection(ctx, account, "public-regression"))
			account.Extra = map[string]any{modelRateLimitsKey: map[string]any{
				"upstream-regression": map[string]any{"rate_limit_reset_at": future.Format(time.RFC3339)},
			}}
			require.False(t, svc.isAccountSchedulableForModelSelection(ctx, account, "public-regression"), "existing model cooldown remains binding")
			account.Extra = nil
			account.TempUnschedulableUntil = &future
			require.False(t, svc.isAccountSchedulableForModelSelection(ctx, account, "mapping-miss-regression"))
			account.TempUnschedulableUntil = nil
			account.Status = StatusDisabled
			require.False(t, svc.isAccountSchedulableForModelSelection(ctx, account, "mapping-miss-regression"))
		})
	}
	t.Run("openai_explicit_passthrough_allowlist", func(t *testing.T) {
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
			Extra:       map[string]any{"openai_passthrough": true, "openai_passthrough_model_filter": true},
			Credentials: map[string]any{"model_mapping": map[string]any{"allowed-model": "upstream-only"}},
		}
		require.True(t, isOpenAICompatibleAccountEligibleForRequestBeforeProfit(ctx, account, PlatformOpenAI, "allowed-model", false, ""))
		require.False(t, isOpenAICompatibleAccountEligibleForRequestBeforeProfit(ctx, account, PlatformOpenAI, "unlisted-model", false, ""))
	})
}

func TestAllChannelModelFailover_ModelUnavailableNativeMessages(t *testing.T) {
	for _, tc := range []struct {
		name, platform, accountType string
		status                      int
		body                        string
	}{
		{"claude_invalid_request", PlatformAnthropic, AccountTypeAPIKey, 400, `{"type":"error","error":{"type":"invalid_request_error","message":"The model 'claude-regression' does not exist."}}`},
		{"claude_native_not_found", PlatformAnthropic, AccountTypeOAuth, 404, `{"type":"error","error":{"type":"not_found_error","message":"The model 'claude-regression' was not found."}}`},
		{"gemini_numeric_404", PlatformGemini, AccountTypeAPIKey, 404, `{"error":{"code":404,"status":"NOT_FOUND","message":"models/gemini-regression is not found for API version v1beta, or is not supported for generateContent. Call ListModels to see the list of available models and their supported methods."}}`},
		{"gemini_hyphenated_model_not_found", PlatformGemini, AccountTypeAPIKey, 404, `{"error":{"code":404,"message":"models/gemini-x is not found for API version v1beta"}}`},
		{"gemini_generate_content_not_supported", PlatformGemini, AccountTypeAPIKey, 404, `{"error":{"code":404,"status":"NOT_FOUND","message":"models/gemini-regression is not supported for generateContent."}}`},
		{"antigravity_native_404", PlatformAntigravity, AccountTypeOAuth, 404, `{"error":{"code":404,"status":"NOT_FOUND","message":"Requested entity was not found."}}`},
		{"bedrock_invalid_identifier", PlatformAnthropic, AccountTypeBedrock, 400, `{"message":"The provided model identifier is invalid."}`},
		{"bedrock_validation_exception", PlatformAnthropic, AccountTypeBedrock, 400, `{"__type":"ValidationException","message":"The provided model identifier is invalid."}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.True(t, IsUpstreamModelUnavailableError(&Account{Platform: tc.platform, Type: tc.accountType}, tc.status, []byte(tc.body)), tc.body)
		})
	}
}

func TestAllChannelModelFailover_ExplicitModelErrorCodesAndTypes(t *testing.T) {
	for _, platform := range []string{PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformOpenAI, PlatformGrok, PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax} {
		for _, status := range []int{400, 404, 503} {
			for _, field := range []string{"code", "type"} {
				for _, code := range []string{"model_not_found", "model_not_supported"} {
					t.Run(fmt.Sprintf("%s/%d/%s/%s", platform, status, field, code), func(t *testing.T) {
						body := []byte(fmt.Sprintf(`{"error":{"%s":%q,"message":"The requested model cannot be served."}}`, field, code))
						require.True(t, IsUpstreamModelUnavailableError(&Account{Platform: platform, Type: AccountTypeAPIKey}, status, body))
					})
				}
			}
		}
	}
}

func TestAllChannelModelFailover_ClassifierRejectsAmbiguousAndEchoedErrors(t *testing.T) {
	for _, platform := range []string{PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformOpenAI} {
		t.Run(platform, func(t *testing.T) {
			account := &Account{Platform: platform, Type: AccountTypeAPIKey}
			for _, tc := range []struct {
				name   string
				status int
				body   string
			}{
				{"empty_body", 404, ""},
				{"bare_404", 404, "404 page not found"},
				{"endpoint_404", 404, `{"error":{"message":"Endpoint not found"}}`},
				{"ambiguous_model_or_endpoint", 404, `{"error":{"type":"not_found_error","message":"The requested model or endpoint is unavailable."}}`},
				{"html_model_error", 404, "<!doctype html><html><body>model not found</body></html>"},
				{"html_wrapped_explicit_code", 503, `<html><script>{"error":{"code":"model_not_found"}}</script></html>`},
				{"echoed_request", 400, `{"error":{"type":"invalid_request_error","message":"Invalid messages payload"},"request":{"model":"model_not_found","messages":[{"content":"unknown model: regression"}]}}`},
				{"echoed_error_object", 404, `{"error":{"message":"Endpoint missing"},"request":{"error":{"code":"model_not_supported"}}}`},
				{"json_inside_error_message", 400, `{"error":{"type":"invalid_request_error","message":"Invalid request payload: {\"model\":\"model not found\"}"}}`},
				{"object_valued_error_message", 404, `{"error":{"message":{"model":"unknown model: regression"}}}`},
				{"ordinary_400", 400, `{"error":{"type":"invalid_request_error","message":"max_tokens must be greater than zero"}}`},
				{"ordinary_gemini_400", 400, `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"contents is not specified"}}`},
				{"model_output_format_unsupported", 400, `{"error":{"type":"invalid_request_error","message":"This model output format is not supported"}}`},
				{"model_context_length_unsupported", 400, `{"error":{"type":"invalid_request_error","message":"The model context length is not supported"}}`},
				{"model_parameter_unsupported", 400, `{"error":{"type":"invalid_request_error","message":"The model parameter temperature is not supported."}}`},
				{"unrelated_resource_not_found", 404, `{"error":{"type":"not_found_error","message":"File model.json not found"}}`},
				{"unrelated_tool_not_found", 400, `{"error":{"type":"invalid_request_error","message":"Tool model_search was not found"}}`},
				{"explicit_auth_code_wins", 400, `{"error":{"code":"invalid_api_key","message":"The model regression was not found."}}`},
				{"successful_status", 200, `{"error":{"code":"model_not_found"}}`},
				{"auth_status", 401, `{"error":{"code":"model_not_found"}}`},
				{"permission_status", 403, `{"error":{"code":"model_not_supported"}}`},
				{"rate_limit_status", 429, `{"error":{"code":"model_not_found"}}`},
			} {
				t.Run(tc.name, func(t *testing.T) {
					require.False(t, IsUpstreamModelUnavailableError(account, tc.status, []byte(tc.body)), tc.body)
				})
			}
		})
	}
	require.False(t, IsUpstreamModelUnavailableError(nil, 404, []byte(`{"error":{"code":"model_not_found"}}`)))
}

func TestAllChannelModelFailover_ModelErrorSignalHasNoAccountHealthPenalty(t *testing.T) {
	for _, status := range []int{400, 404, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			body := []byte(`{"error":{"code":"model_not_supported"}}`)
			headers := http.Header{"X-Request-Id": {"regression-upstream"}}
			failover := NewUpstreamModelUnavailableFailoverError(status, headers, body)
			require.Equal(t, status, failover.StatusCode)
			require.Equal(t, GatewayFailureScopeModel, failover.Scope)
			require.Equal(t, UpstreamModelUnavailableReason, failover.Reason)
			require.True(t, failover.ShouldRetryNextAccount())
			require.False(t, failover.RetryableOnSameAccount)
			require.False(t, failover.ShouldReportAccountScheduleFailure())
			require.False(t, providerHealthFailure(failover))
			require.False(t, providerHealthSessionAvoidance(failover))
			headers.Set("X-Request-Id", "mutated")
			body[0] = '!'
			require.Equal(t, "regression-upstream", failover.ResponseHeaders.Get("X-Request-Id"))
			require.JSONEq(t, `{"error":{"code":"model_not_supported"}}`, string(failover.ResponseBody))
		})
	}
}

func TestAllChannelModelFailover_RealGatewaySchedulerSkipsMappingMiss(t *testing.T) {
	for _, tc := range []struct {
		name, platform, accountType, model string
	}{
		{"anthropic", PlatformAnthropic, AccountTypeAPIKey, "claude-regression-unmapped"},
		{"gemini", PlatformGemini, AccountTypeAPIKey, "gemini-regression-unmapped"},
		{"antigravity", PlatformAntigravity, AccountTypeOAuth, "gemini-regression-unmapped"},
		{"bedrock", PlatformAnthropic, AccountTypeBedrock, "claude-regression-unmapped"},
	} {
		for _, loadBatch := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/load_batch=%t", tc.name, loadBatch), func(t *testing.T) {
				const groupID = int64(6100)
				account := Account{ID: 6101, Platform: tc.platform, Type: tc.accountType,
					Status: StatusActive, Schedulable: true, Concurrency: 2,
					AccountGroups: []AccountGroup{{AccountID: 6101, GroupID: groupID}},
					Credentials:   map[string]any{"model_mapping": map[string]any{"another-public-model": "another-upstream-model"}},
				}
				matching := account
				matching.ID, matching.Priority = 6102, 10
				matching.Credentials = map[string]any{"model_mapping": map[string]any{tc.model: tc.model}}
				repo := &mockAccountRepoForPlatform{accounts: []Account{account, matching}, accountsByID: map[int64]*Account{account.ID: &account, matching.ID: &matching}}
				groupRepo := &mockGroupRepoForGateway{groups: map[int64]*Group{
					groupID: {ID: groupID, Platform: tc.platform, Status: StatusActive, Hydrated: true},
				}}
				cfg := testConfig()
				cfg.Gateway.Scheduling.LoadBatchEnabled = loadBatch
				svc := &GatewayService{accountRepo: repo, groupRepo: groupRepo, cfg: cfg, cache: &mockGatewayCacheForPlatform{},
					concurrencyService: NewConcurrencyService(&mockConcurrencyCache{}),
				}
				group := groupID
				selection, err := svc.SelectAccountWithLoadAwareness(context.Background(), &group, "", tc.model, nil, "", 0)
				require.NoError(t, err)
				require.NotNil(t, selection)
				require.Equal(t, matching.ID, selection.Account.ID)
				require.Equal(t, tc.model, selection.Account.GetMappedModel(tc.model))
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				selection, err = svc.SelectAccountWithLoadAwareness(context.Background(), &group, "", tc.model, map[int64]struct{}{matching.ID: {}}, "", 0)
				require.Error(t, err, "excluding the last matching candidate must not admit a mapping miss")
				require.Nil(t, selection)
			})
		}
	}
}

func TestAllChannelModelFailover_RealOpenAISchedulerSkipsMappingMiss(t *testing.T) {
	for _, loadBatch := range []bool{false, true} {
		t.Run(fmt.Sprintf("load_batch=%t", loadBatch), func(t *testing.T) {
			groupID := int64(6200)
			account := Account{ID: 6201, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Status: StatusActive, Schedulable: true, Concurrency: 2, GroupIDs: []int64{groupID},
				Credentials: map[string]any{"model_mapping": map[string]any{"another-public-model": "another-upstream-model"}},
			}
			matching := account
			matching.ID, matching.Priority = 6202, 10
			matching.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-regression-unmapped": "gpt-regression-unmapped"}}
			cfg := &config.Config{}
			cfg.Gateway.Scheduling.LoadBatchEnabled = loadBatch
			svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{account, matching}},
				cache: &schedulerTestGatewayCache{}, cfg: cfg, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
			}
			selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-regression-unmapped", nil, OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, matching.ID, selection.Account.ID)
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			selection, _, err = svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-regression-unmapped", map[int64]struct{}{matching.ID: {}}, OpenAIUpstreamTransportAny, false)
			require.Error(t, err)
			require.Nil(t, selection)
		})
	}
}

func TestAllChannelModelFailover_OpenAIStreamModelErrorsOverrideGenericInvalidRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, event := range []string{"response.failed", "error"} {
		for _, code := range []string{"model_not_found", "model_not_supported"} {
			t.Run(event+"/"+code, func(t *testing.T) {
				const message = "The requested model cannot be served."
				errorObject := fmt.Sprintf(`{"type":"invalid_request_error","code":%q,"message":%q}`, code, message)
				raw := fmt.Sprintf(`{"type":"error","error":%s}`, errorObject)
				if event == "response.failed" {
					raw = fmt.Sprintf(`{"type":"response.failed","response":{"status":"failed","error":%s}}`, errorObject)
				}
				payload := []byte(raw)
				body, ok := openAIStreamModelUnavailableBody(payload)
				require.True(t, ok)
				require.Equal(t, code, gjson.GetBytes(body, "error.code").String())
				require.True(t, openAIStreamFailedEventShouldFailover(payload, message))
				require.True(t, openAIStreamErrorEventShouldFailover(payload, message))
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				account := &Account{ID: 6301, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
					Status: StatusActive, Schedulable: true,
					Credentials: map[string]any{"pool_mode": true, "pool_mode_retry_count": 3},
				}
				failure := (&OpenAIGatewayService{}).newOpenAIStreamFailoverErrorWithModel(c, account, false, "stream-model-regression", payload, message, "gpt-regression")
				require.Equal(t, UpstreamModelUnavailableReason, failure.Reason)
				require.Equal(t, GatewayFailureScopeModel, failure.Scope)
				require.False(t, failure.RetryableOnSameAccount)
				require.True(t, failure.ShouldRetryNextAccount())
				require.False(t, failure.ShouldReportAccountScheduleFailure())
				require.False(t, providerHealthFailure(failure))
				require.False(t, providerHealthSessionAvoidance(failure))
				require.Nil(t, account.TempUnschedulableUntil)
				require.Nil(t, account.RateLimitResetAt)
			})
		}
	}
}

func TestAllChannelModelFailover_StreamClassifierIgnoresEchoesAndOrdinary400(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
	}{
		{"ordinary_invalid_request", `{"type":"response.failed","response":{"error":{"type":"invalid_request_error","code":"invalid_request_error","message":"Invalid tool schema"}}}`},
		{"echoed_request_error", `{"type":"response.failed","response":{"error":{"type":"invalid_request_error","message":"Invalid tool schema"}},"request":{"error":{"code":"model_not_supported"}}}`},
		{"nonterminal_object_echo", `{"type":"response.created","response":{"error":{"code":"model_not_supported"}}}`},
		{"html", `<html>{"error":{"code":"model_not_supported"}}</html>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ok := openAIStreamModelUnavailableBody([]byte(tc.payload))
			require.False(t, ok)
			if strings.Contains(tc.name, "invalid_request") || tc.name == "echoed_request_error" {
				require.False(t, openAIStreamFailedEventShouldFailover([]byte(tc.payload), "Invalid tool schema"))
				require.False(t, openAIStreamErrorEventShouldFailover([]byte(tc.payload), "Invalid tool schema"))
			}
		})
	}
}

func TestAllChannelModelFailover_AnthropicStreamModelErrorsStayRequestLocal(t *testing.T) {
	for _, code := range []string{"model_not_found", "model_not_supported"} {
		t.Run(code, func(t *testing.T) {
			raw := fmt.Sprintf(`{"type":"error","error":{"type":"invalid_request_error","code":%q,"message":"The requested model cannot be served."}}`, code)
			failure := newAnthropicStreamEventFailover(raw, http.StatusBadGateway)
			require.Equal(t, UpstreamModelUnavailableReason, failure.Reason)
			require.Equal(t, GatewayFailureScopeModel, failure.Scope)
			require.True(t, failure.ShouldRetryNextAccount())
			require.False(t, failure.RetryableOnSameAccount)
			require.False(t, failure.ShouldReportAccountScheduleFailure())
			require.False(t, providerHealthFailure(failure))
			require.False(t, providerHealthSessionAvoidance(failure))
		})
	}
}
