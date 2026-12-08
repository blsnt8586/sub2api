//go:build unit

package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestAccountModelAdmission_WhitelistAndMappingAreHardGates(t *testing.T) {
	for _, platform := range []string{
		PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformOpenAI,
		PlatformGrok, PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax, PlatformKiro,
	} {
		for _, tc := range []struct {
			name  string
			model string
			want  bool
		}{
			{"whitelist_hit", "allowed-image", true},
			{"exact_mapping_hit", "public-model", true},
			{"wildcard_mapping_hit", "public-family-new", true},
			{"mapping_target_is_not_a_public_permission", "private-upstream", false},
			{"unlisted_model", "unlisted-dialogue", false},
		} {
			t.Run(platform+"/"+tc.name, func(t *testing.T) {
				account := &Account{Platform: platform, Type: AccountTypeAPIKey, Credentials: map[string]any{
					"model_mapping": map[string]any{
						"allowed-image": "allowed-image", "public-model": "private-upstream",
						"public-family-*": "private-family",
					},
				}}
				require.Equal(t, tc.want, accountCanAttemptMappedModel(account, tc.model))
				require.Equal(t, tc.want, accountCanAttemptModelWithContext(context.Background(), account, tc.model))
			})
		}
	}
}

func TestOpenAIModelAdmission_CompactMappingIsRequestScoped(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"model_mapping":         map[string]any{"gpt-image-2": "gpt-image-2"},
		"compact_model_mapping": map[string]any{"public-compact": "gpt-6.1-sol"},
	}}
	require.Equal(t, "model_not_supported", openAIAccountSchedulingModelFailureReason(account, "public-compact", false))
	require.Empty(t, openAIAccountSchedulingModelFailureReason(account, "public-compact", true))
	require.Equal(t, "model_not_supported", openAIAccountSchedulingModelFailureReason(account, "unlisted", true))
	for _, advanced := range []bool{false, true} {
		for _, loadBatch := range []bool{false, true} {
			t.Run(fmt.Sprintf("advanced=%t/load_batch=%t", advanced, loadBatch), func(t *testing.T) {
				resetOpenAIAdvancedSchedulerSettingCacheForTest()
				candidate := *account
				candidate.ID, candidate.Concurrency = 6231, 2
				candidate.Status, candidate.Schedulable = StatusActive, true
				cfg := &config.Config{}
				cfg.Gateway.Scheduling.LoadBatchEnabled = loadBatch
				svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{candidate}},
					cache: &schedulerTestGatewayCache{}, cfg: cfg, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
				}
				if advanced {
					svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
				}
				selection, _, err := svc.SelectAccountWithScheduler(context.Background(), nil, "", "", "public-compact", nil, OpenAIUpstreamTransportAny, true)
				require.NoError(t, err)
				require.NotNil(t, selection)
				require.Equal(t, candidate.ID, selection.Account.ID)
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
			})
		}
	}
}

func TestOpenAIModelAdmission_DBRecheckSkipsChangedRules(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		for _, loadBatch := range []bool{false, true} {
			t.Run(fmt.Sprintf("advanced=%t/load_batch=%t", advanced, loadBatch), func(t *testing.T) {
				resetOpenAIAdvancedSchedulerSettingCacheForTest()
				const groupID = int64(6220)
				const model = "gpt-6.1-sol"
				primary := &Account{ID: 6221, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
					Status: StatusActive, Schedulable: true, Concurrency: 2, GroupIDs: []int64{groupID},
					Credentials: map[string]any{"model_mapping": map[string]any{model: model}},
				}
				backup := *primary
				backup.ID, backup.Priority = 6222, 10
				dbPrimary := *primary
				dbPrimary.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-image-2": "gpt-image-2"}}
				cfg := &config.Config{RunMode: config.RunModeStandard}
				cfg.Gateway.Scheduling.LoadBatchEnabled = loadBatch
				svc := &OpenAIGatewayService{
					accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{dbPrimary, backup}},
					cache:       &schedulerTestGatewayCache{}, cfg: cfg,
					schedulerSnapshot: &SchedulerSnapshotService{cache: &openAISnapshotCacheStub{
						snapshotAccounts: []*Account{primary, &backup},
						accountsByID:     map[int64]*Account{primary.ID: primary, backup.ID: &backup},
					}},
					concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
				}
				if advanced {
					svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
				}
				group := groupID
				selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &group, "", "", model, nil, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.NotNil(t, selection)
				require.Equal(t, backup.ID, selection.Account.ID, "fresh database model permissions must override stale scheduler snapshots")
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
			})
		}
	}
}

func TestOpenAIModelAdmission_MixedPoolSkipsUnlistedAccountAndSticky(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		for _, loadBatch := range []bool{false, true} {
			for _, sticky := range []bool{false, true} {
				t.Run(fmt.Sprintf("advanced=%t/load_batch=%t/sticky=%t", advanced, loadBatch, sticky), func(t *testing.T) {
					resetOpenAIAdvancedSchedulerSettingCacheForTest()
					const groupID = int64(6210)
					const model = "gpt-6.1-sol"
					image := Account{ID: 339, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
						Status: StatusActive, Schedulable: true, Concurrency: 2, GroupIDs: []int64{groupID},
						Credentials: map[string]any{"model_mapping": map[string]any{"gpt-image-2": "gpt-image-2"}},
					}
					text := image
					text.ID, text.Priority = 6211, 10
					text.Credentials = map[string]any{"model_mapping": map[string]any{model: "upstream-dialogue"}}
					cfg := &config.Config{}
					cfg.Gateway.Scheduling.LoadBatchEnabled = loadBatch
					cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{}}
					sessionHash := ""
					if sticky {
						sessionHash = "image-account-sticky"
						cache.sessionBindings["openai:"+sessionHash] = image.ID
					}
					svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{image, text}},
						cache: cache, cfg: cfg, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
					}
					if advanced {
						svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
					}
					group := groupID
					selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &group, "", sessionHash, model, nil, OpenAIUpstreamTransportAny, false)
					require.NoError(t, err)
					require.NotNil(t, selection)
					require.Equal(t, text.ID, selection.Account.ID, "unlisted image accounts must be skipped before forwarding, even when sticky or higher priority")
					if selection.ReleaseFunc != nil {
						selection.ReleaseFunc()
					}
					selection, _, err = svc.SelectAccountWithScheduler(context.Background(), &group, "", sessionHash, model, map[int64]struct{}{text.ID: {}}, OpenAIUpstreamTransportAny, false)
					require.Error(t, err, "failover must not fall back to an account outside the model rules")
					require.Nil(t, selection)
				})
			}
		}
	}
}
