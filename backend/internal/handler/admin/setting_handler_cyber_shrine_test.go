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
	policy := service.CyberShrineRewardPolicy{MinUSD: 0.1, MaxUSD: 0.6, WeeklyCapUSD: 2.5}
	rec := doUpdateSettings(t, h, map[string]any{"cyber_shrine_reward": policy}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var saved service.CyberShrineRewardPolicy
	require.NoError(t, json.Unmarshal([]byte(repo.values[service.SettingKeyCyberShrineReward]), &saved))
	require.Equal(t, policy, saved)
	require.Contains(t, rec.Body.String(), `"weekly_cap_usd":2.5`)
	rec = doUpdateSettings(t, h, map[string]any{"site_name": "Example"}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal([]byte(repo.values[service.SettingKeyCyberShrineReward]), &saved))
	require.Equal(t, policy, saved)
}

func TestCyberShrineSettingsRejectOversizedBudgetBeforeWrite(t *testing.T) {
	for _, policy := range []map[string]float64{
		{"min_usd": 0.1, "max_usd": 0.5, "weekly_cap_usd": 3.01},
		{"min_usd": 0.5, "max_usd": 0.1, "weekly_cap_usd": 3},
		{"min_usd": 0.001, "max_usd": 0.5, "weekly_cap_usd": 3},
	} {
		h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
		rec := doUpdateSettings(t, h, map[string]any{"cyber_shrine_reward": policy}, nil)
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		require.NotContains(t, repo.values, service.SettingKeyCyberShrineReward)
	}
}
