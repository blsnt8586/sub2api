//go:build unit

package admin

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestCyberShrineSettingsSaveAndPreserveBudget(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	policy := service.CyberShrineRewardPolicy{MinUSD: 0.1, MaxUSD: 25, MonthlyCapUSD: 500, UnlockRechargeUSD: 17.25}
	rec := doUpdateSettings(t, h, map[string]any{"cyber_shrine_reward": policy}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var saved service.CyberShrineRewardPolicy
	require.NoError(t, json.Unmarshal([]byte(repo.values[service.SettingKeyCyberShrineReward]), &saved))
	require.Equal(t, policy, saved)
	require.Contains(t, rec.Body.String(), `"monthly_cap_usd":500`)
	require.Contains(t, rec.Body.String(), `"unlock_recharge_usd":17.25`)
	require.NotContains(t, rec.Body.String(), "weekly_cap_usd")
	rec = doUpdateSettings(t, h, map[string]any{"site_name": "Example"}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal([]byte(repo.values[service.SettingKeyCyberShrineReward]), &saved))
	require.Equal(t, policy, saved)
}

func TestCyberShrineSettingsRejectInvalidPolicyBeforeWrite(t *testing.T) {
	for _, policy := range []map[string]any{
		{"min_usd": 0.1, "max_usd": 0.5, "weekly_cap_usd": 2},
		{"min_usd": 0.1, "max_usd": 0.5, "monthly_cap_usd": 2},
		{"min_usd": 0.1, "max_usd": 0.5, "monthly_cap_usd": 2, "unlock_recharge_usd": nil},
		{"min_usd": 0.1, "max_usd": 0.5, "monthly_cap_usd": 2, "unlock_recharge_usd": -1},
		{"min_usd": 0.1, "max_usd": 0.5, "monthly_cap_usd": 2, "unlock_recharge_usd": 1.111},
		{"min_usd": 0.1, "max_usd": 0.5, "monthly_cap_usd": 5.001, "unlock_recharge_usd": 10},
		{"min_usd": 0.1, "max_usd": 0.5, "monthly_cap_usd": -1, "unlock_recharge_usd": 10},
		{"min_usd": 0.5, "max_usd": 0.1, "monthly_cap_usd": 3, "unlock_recharge_usd": 10},
		{"min_usd": 0.001, "max_usd": 0.5, "monthly_cap_usd": 3, "unlock_recharge_usd": 10},
	} {
		h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
		rec := doUpdateSettings(t, h, map[string]any{"cyber_shrine_reward": policy}, nil)
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		require.NotContains(t, repo.values, service.SettingKeyCyberShrineReward)
	}
}
