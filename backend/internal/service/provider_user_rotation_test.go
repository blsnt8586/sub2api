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
