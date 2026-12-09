//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

func rotationTestHealth() (*ProviderRequestHealthService, *providerHealthRecordingCache) {
	state := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Hour, time.Hour)}
	health.policies.SetDefault("38101", providerRuntimePolicy{
		Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-24 * time.Hour),
	})
	return health, state
}

func rotationTestContext(group *Group) context.Context {
	ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(62)))
	ctx = context.WithValue(ctx, ctxkey.Group, group)
	if group.ProfitControlEnabled {
		ctx = context.WithValue(ctx, openAIProfitControlGateCtxKey{}, &openAIProfitControlGate{groupID: group.ID, platform: group.Platform, threshold: 0.5})
	}
	return ctx
}

func recordRotationTestTimeout(health *ProviderRequestHealthService, ctx context.Context, account *Account, groupID int64, session string) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	latency := 35081
	// The next request is more than five minutes later, matching the incident.
	health.Observe(ctx, c, account, groupID, session, time.Now().Add(-10*time.Minute), true, true, &latency, nil)
}

func TestProviderUserRotationKeepsOpenAIThirdRequestOnReplacement(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		for _, profit := range []bool{false, true} {
			t.Run(fmt.Sprintf("advanced=%t/profit=%t", advanced, profit), func(t *testing.T) {
				resetOpenAIAdvancedSchedulerSettingCacheForTest()
				t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
				group := gatewayProfitTestGroup(38110, PlatformOpenAI)
				group.ProfitControlEnabled = profit
				accounts := newLegacySchedulerDecisionTestAccounts(group.ID, true)
				providerID, rate := int64(32), 0.1
				for i := range accounts {
					accounts[i].RateMultiplier = &rate
				}
				accounts[0].ProviderID = &providerID
				svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
				health, state := rotationTestHealth()
				svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(advanced))
				svc.rateLimitService.providerHealth = health
				const session = "user62-session"
				ctx := rotationTestContext(group)
				require.NoError(t, svc.BindStickySession(ctx, &group.ID, session, accounts[0].ID))
				recordRotationTestTimeout(health, ctx, &accounts[0], group.ID, session)
				require.Len(t, state.avoidBySession[providerUserHealthKey(62)], 1)
				next := rotationTestContext(group)
				selection, _, err := svc.SelectAccountWithScheduler(next, &group.ID, "", session, "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.NotNil(t, selection)
				releaseLegacySchedulerDecisionSelection(selection)
				require.Equal(t, accounts[1].ID, selection.Account.ID)
				require.NoError(t, svc.BindStickySessionAfterProfitAdmission(next, &group.ID, session, selection.Account.ID))
				bound, err := svc.getStickySessionAccountID(next, &group.ID, session)
				require.NoError(t, err)
				require.Equal(t, accounts[1].ID, bound, "health rotation replaces old sticky even with profit control")
				require.Len(t, state.avoidBySession[providerUserHealthKey(62)], 1, "selection alone does not acknowledge success")
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				fast := 1000
				svc.ObserveProviderRequestHealth(next, c, selection.Account, &group.ID, session, time.Now(), &OpenAIForwardResult{Stream: true, FirstTokenMs: &fast, UpstreamTerminalEvent: "response.completed"}, nil)
				require.Empty(t, state.avoidBySession[providerUserHealthKey(62)])
				third := rotationTestContext(group)
				selection, decision, err := svc.SelectAccountWithScheduler(third, &group.ID, "", session, "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.NotNil(t, selection)
				releaseLegacySchedulerDecisionSelection(selection)
				require.Equal(t, accounts[1].ID, selection.Account.ID, "old higher-priority account must not take the session back")
				require.True(t, decision.StickySessionHit)
			})
		}
	}
}

func TestProviderUserRotationMigratesGatewayStickyForEveryPlatform(t *testing.T) {
	for _, platform := range []string{PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformGrok} {
		for _, session := range []string{"provider-session", "gemini:provider-session", ""} {
			for _, profit := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/profit=%t/session=%s", platform, profit, session), func(t *testing.T) {
					group := gatewayProfitTestGroup(27, platform)
					group.ProfitControlEnabled = profit
					providerID := int64(32)
					primary := gatewayProfitTestAccount(38101, platform, 0.1, group.ID)
					primary.ProviderID = &providerID
					backup := gatewayProfitTestAccount(38102, platform, 0.1, group.ID)
					cache := &schedulerTestGatewayCache{}
					health, state := rotationTestHealth()
					repo := &mockAccountRepoForPlatform{accounts: []Account{primary, backup}, accountsByID: map[int64]*Account{primary.ID: &primary, backup.ID: &backup}}
					svc := &GatewayService{accountRepo: repo, cfg: testConfig(), cache: cache, rateLimitService: &RateLimitService{providerHealth: health}}
					ctx := rotationTestContext(group)
					require.NoError(t, svc.BindStickySession(ctx, &group.ID, session, primary.ID))
					recordRotationTestTimeout(health, ctx, &primary, group.ID, session)
					next := rotationTestContext(group)
					excluded := health.Exclusions(next, group.ID, session, nil)
					require.Contains(t, excluded, primary.ID)
					require.NotContains(t, excluded, backup.ID)
					selected, err := svc.SelectAccountForModelWithExclusions(next, &group.ID, session, "", nil)
					require.NoError(t, err)
					require.Equal(t, backup.ID, selected.ID)
					routingSession := svc.providerUserRoutingSession(next, &group.ID, session)
					require.NoError(t, svc.BindStickySessionAfterProfitAdmission(next, &group.ID, session, backup.ID))
					require.Equal(t, backup.ID, cache.sessionBindings[routingSession])
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					fast := 1000
					svc.ObserveProviderRequestHealth(next, c, &backup, &group.ID, session, time.Now(), &ForwardResult{Stream: true, FirstTokenMs: &fast}, nil)
					require.Empty(t, state.avoidBySession[providerUserHealthKey(62)])
					require.Empty(t, health.Exclusions(rotationTestContext(group), group.ID, session, nil))
					selected, err = svc.SelectAccountForModelWithExclusions(rotationTestContext(group), &group.ID, session, "", nil)
					require.NoError(t, err)
					require.Equal(t, backup.ID, selected.ID, "third request keeps the migrated session")
					bound, err := svc.GetCachedSessionAccountID(next, &group.ID, routingSession)
					require.NoError(t, err)
					require.Equal(t, backup.ID, bound)
				})
			}
		}
	}

}

func TestProviderUserRotationSurvivesUnsuccessfulHandover(t *testing.T) {
	for _, scenario := range []string{"failed", "cancelled", "newer_binding", "binding_error", "no_session", "same_account"} {
		t.Run(scenario, func(t *testing.T) {
			health, state := rotationTestHealth()
			group := gatewayProfitTestGroup(27, PlatformOpenAI)
			ctx := rotationTestContext(group)
			pending := ProviderSessionAvoidance{AccountID: 38101, Generation: "g1", Token: "failed-request"}
			state.avoidBySession = map[string][]ProviderSessionAvoidance{providerUserHealthKey(62): {pending}}
			providerHealthTracking(ctx).rotations.Store(pending.AccountID, pending)
			session, target := "sticky", int64(38102)
			if scenario == "cancelled" {
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}
			if scenario == "no_session" {
				session = ""
			}
			if scenario == "same_account" {
				target = pending.AccountID
			}
			if scenario != "failed" {
				health.completeUserRotation(ctx, session, target, func(context.Context, []int64) (bool, error) {
					if scenario == "binding_error" {
						return false, errors.New("redis write failed")
					}
					return scenario != "newer_binding", nil
				})
			}
			require.Len(t, state.avoidBySession[providerUserHealthKey(62)], 1)
		})
	}
}

func TestProviderUserRotationLateCompletionPreservesNewSticky(t *testing.T) {
	cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:session": 38103}}
	svc := &OpenAIGatewayService{cache: cache}
	health, state := rotationTestHealth()
	group := gatewayProfitTestGroup(27, PlatformOpenAI)
	ctx := rotationTestContext(group)
	pending := ProviderSessionAvoidance{AccountID: 38101, Generation: "g1", Token: "failure"}
	state.avoidBySession = map[string][]ProviderSessionAvoidance{providerUserHealthKey(62): {pending}}
	providerHealthTracking(ctx).rotations.Store(pending.AccountID, pending)
	require.NoError(t, svc.BindStickySessionAfterProfitAdmission(ctx, &group.ID, "session", 38102))
	health.completeUserRotation(ctx, "session", 38102, func(writeCtx context.Context, previous []int64) (bool, error) {
		return svc.bindProviderUserRotation(writeCtx, &group.ID, "session", 38102, previous)
	})
	require.Equal(t, int64(38103), cache.sessionBindings["openai:session"])
	require.Len(t, state.avoidBySession[providerUserHealthKey(62)], 1)
}

func TestProviderUserRotationOldGenerationCannotMoveSticky(t *testing.T) {
	health, state := rotationTestHealth()
	group := gatewayProfitTestGroup(27, PlatformOpenAI)
	ctx := rotationTestContext(group)
	pending := ProviderSessionAvoidance{AccountID: 38101, Generation: "g1", Token: "before-admin-reset"}
	state.avoidBySession = map[string][]ProviderSessionAvoidance{providerUserHealthKey(62): {pending}}
	providerHealthTracking(ctx).rotations.Store(pending.AccountID, pending)
	health.policies.SetDefault("38101", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g2", Since: time.Now()})
	bindCalls := 0
	health.completeUserRotation(ctx, "session", 38102, func(context.Context, []int64) (bool, error) {
		bindCalls++
		return true, nil
	})
	require.Zero(t, bindCalls, "administrator ownership changes invalidate old handovers")
	require.Empty(t, health.Exclusions(ctx, group.ID, "session", nil))
	require.Empty(t, state.avoidBySession[providerUserHealthKey(62)], "positively stale pending state is cleaned up")
}

func TestProviderUserRotationFallsBackToRealEligibleAccountWhenAllMarked(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)

	groupID := int64(38110)
	accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
	state := &providerHealthRecordingCache{avoidBySession: map[string][]ProviderSessionAvoidance{
		providerUserHealthKey(62): {
			{AccountID: accounts[0].ID, Generation: "g1", Token: "rotation-a"},
			{AccountID: accounts[1].ID, Generation: "g1", Token: "rotation-b"},
		},
	}}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Minute, time.Minute)}
	for _, account := range accounts {
		health.policies.SetDefault(strconv.FormatInt(account.ID, 10), providerRuntimePolicy{
			Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour),
		})
	}
	svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
	svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
	svc.rateLimitService.providerHealth = health
	ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(62)))

	selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", "rotation-deadlock", "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
	require.NoError(t, err, "stacked rotation markers must not return no-available-accounts before trying eligible accounts")
	require.NotNil(t, selection)
	require.Contains(t, []int64{accounts[0].ID, accounts[1].ID}, selection.Account.ID)
	releaseLegacySchedulerDecisionSelection(selection)
}

func TestProviderUserRotationFallbackAppliesAcrossGenericPlatforms(t *testing.T) {
	for _, platform := range []string{PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformTypeSafe, PlatformGrok} {
		t.Run(platform, func(t *testing.T) {
			group := gatewayProfitTestGroup(38120, platform)
			primary := gatewayProfitTestAccount(38121, platform, 0.1, group.ID)
			backup := gatewayProfitTestAccount(38122, platform, 0.1, group.ID)
			providerID := int64(32)
			primary.ProviderID, backup.ProviderID = &providerID, &providerID
			state := &providerHealthRecordingCache{avoidBySession: map[string][]ProviderSessionAvoidance{
				providerUserHealthKey(62): {
					{AccountID: primary.ID, Generation: "g1", Token: "rotation-primary"},
					{AccountID: backup.ID, Generation: "g1", Token: "rotation-backup"},
				},
			}}
			health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Minute, time.Minute)}
			for _, account := range []*Account{&primary, &backup} {
				health.policies.SetDefault(strconv.FormatInt(account.ID, 10), providerRuntimePolicy{
					Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour),
				})
			}
			accountsByID := map[int64]*Account{primary.ID: &primary, backup.ID: &backup}
			repo := &mockAccountRepoForPlatform{accounts: []Account{primary, backup}, accountsByID: accountsByID}
			accountSnapshot := []*Account{&primary, &backup}
			svc := &GatewayService{
				accountRepo: repo, cfg: testConfig(), cache: &schedulerTestGatewayCache{},
				concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
				rateLimitService:   &RateLimitService{providerHealth: health},
				schedulerSnapshot: &SchedulerSnapshotService{cache: &openAISnapshotCacheStub{
					snapshotAccounts: accountSnapshot, accountsByID: accountsByID,
				}},
			}
			groupID := group.ID
			ctx := rotationTestContext(group)

			selected, err := svc.SelectAccountForModelWithExclusions(ctx, &groupID, "rotation-all-platforms", "", nil)
			require.NoError(t, err, "pending rotations must not deadlock %s account selection", platform)
			require.Contains(t, []int64{primary.ID, backup.ID}, selected.ID)

			for _, batch := range []bool{false, true} {
				svc.cfg.Gateway.Scheduling.LoadBatchEnabled = batch
				loadAwareCtx := rotationTestContext(group)
				result, err := svc.SelectAccountWithLoadAwareness(loadAwareCtx, &groupID, "rotation-load-aware", "", map[int64]struct{}{primary.ID: {}}, "", 62)
				require.NoError(t, err, "load-aware %s selection must also relax stacked rotation markers", platform)
				require.NotNil(t, result)
				require.Equal(t, backup.ID, result.Account.ID, "caller exclusions must survive fallback")
				if result.ReleaseFunc != nil {
					result.ReleaseFunc()
				}
			}
		})
	}
}

func TestProviderRotationCompatibleGroupSelectors(t *testing.T) {
	groupID := int64(38110)
	for _, spec := range append(domain.Platforms(), domain.PlatformSpec{ID: PlatformComposite, Gateway: domain.PlatformGatewayOpenAI}) {
		if spec.Gateway != domain.PlatformGatewayOpenAI {
			continue
		}
		t.Run(spec.ID, func(t *testing.T) {
			ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(62)))
			platform := spec.ID
			if platform == PlatformComposite {
				ctx = WithCompositeCandidatePlatforms(ctx, []string{PlatformDeepseek, PlatformKimi})
				platform = PlatformKimi
			}
			accounts := []Account{compositePoolTestAccount(38101, platform, groupID, 0, map[string]any{"alias": "mapped"}), compositePoolTestAccount(38102, platform, groupID, 5, map[string]any{"alias": "mapped"})}
			svc := newCompositePoolAdvancedTestService(t, accounts, &compositePoolTestCache{})
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			health, state := rotationTestHealth()
			svc.rateLimitService.providerHealth = health
			policy, _ := health.policies.Get("38101")
			health.policies.SetDefault("38102", policy)
			state.avoidBySession = map[string][]ProviderSessionAvoidance{providerUserHealthKey(62): {{AccountID: 38101, Generation: "g1", Token: "a"}, {AccountID: 38102, Generation: "g1", Token: "b"}}}
			selectAccount := func(ex map[int64]struct{}) (*AccountSelectionResult, error) {
				s, _, e := svc.SelectAccountWithSchedulerForCapability(ctx, &groupID, "", "s", "alias", ex, OpenAIUpstreamTransportAny, "", false, false, false, platform)
				return s, e
			}
			require.NoError(t, svc.BindStickySession(ctx, &groupID, "s", 38101))
			r, e := selectAccount(nil)
			require.NoError(t, e)
			require.EqualValues(t, 38102, r.Account.ID)
			releaseLegacySchedulerDecisionSelection(r)
			r, e = selectAccount(map[int64]struct{}{38101: {}, 38102: {}})
			require.Error(t, e)
			require.Nil(t, r)
		})
	}
}

func TestProviderRotationFallbackSuccessConsumesOnlyAdmittedVersion(t *testing.T) {
	for _, newer := range []bool{false, true} {
		t.Run(fmt.Sprintf("newer=%t", newer), func(t *testing.T) {
			h, state := rotationTestHealth()
			ctx := rotationTestContext(gatewayProfitTestGroup(27, PlatformAnthropic))
			key := providerUserHealthKey(62)
			original := ProviderSessionAvoidance{AccountID: 38101, Generation: "g1", Token: "first"}
			state.avoidBySession = map[string][]ProviderSessionAvoidance{key: {original}}
			h.Exclusions(ctx, 27, "sticky", nil)
			recordRotationFallback(ctx, original.AccountID)
			require.Len(t, state.avoidBySession[key], 1, "selection alone cannot clear a rotation")
			if newer {
				state.avoidBySession[key][0].Token = "new"
			}
			h.completeUserRotation(ctx, "sticky", original.AccountID, func(context.Context, []int64) (bool, error) { return true, nil })
			if newer {
				require.Len(t, state.avoidBySession[key], 1)
				require.Equal(t, "new", state.avoidBySession[key][0].Token)
			} else {
				require.Empty(t, state.avoidBySession[key])
			}
		})
	}
}
