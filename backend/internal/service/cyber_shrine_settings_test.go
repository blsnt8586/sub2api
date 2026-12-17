//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestCyberShrinePolicyRejectsUnsafeAmounts(t *testing.T) {
	for _, tc := range []struct {
		min, max, cap, unlock float64
	}{
		{0, 0.5, 3, 10}, {0.4, 0.1, 3, 10}, {0.1, 3.001, 3, 10}, {0.1, 0.5, 5.001, 10},
		{0.001, 0.5, 3, 10}, {0.1, 0.555, 3, 10}, {0.1, 0.5, -1, 10}, {0.1, 0.5, 0.001, 10},
		{math.NaN(), 0.5, 3, 10}, {0.1, math.Inf(1), 3, 10},
		{0.1, 0.5, 3, -1}, {0.1, 0.5, 3, 10.001}, {0.1, 0.5, 3, math.NaN()}, {0.1, 0.5, 3, math.Inf(1)},
	} {
		policy := CyberShrineRewardPolicy{MinUSD: tc.min, MaxUSD: tc.max, MonthlyCapUSD: tc.cap, UnlockRechargeUSD: tc.unlock}
		require.Error(t, policy.validate(), "%+v", policy)
	}
	for _, policy := range []CyberShrineRewardPolicy{
		defaultCyberShrineRewardPolicy(),
		{MinUSD: 0.01, MaxUSD: 100, MonthlyCapUSD: 500, UnlockRechargeUSD: 100.01},
		{MinUSD: 0.10, MaxUSD: 25, MonthlyCapUSD: 500, UnlockRechargeUSD: 10},
		{MinUSD: 0.1, MaxUSD: 0.1, MonthlyCapUSD: 0, UnlockRechargeUSD: 0},
		{MinUSD: 0.5, MaxUSD: 0.5, MonthlyCapUSD: 0.2, UnlockRechargeUSD: 0.01},
	} {
		require.NoError(t, policy.validate())
	}
}

func TestCyberShrinePolicyLegacyBudget(t *testing.T) {
	for _, cap := range []float64{0, 2} {
		raw, err := json.Marshal(map[string]float64{"min_usd": 0.10, "max_usd": 0.30, "weekly_cap_usd": cap})
		require.NoError(t, err)
		stored := string(raw)
		svc := &SettingService{settingRepo: &shrineSettingsRepo{raw: &stored}, cfg: &config.Config{}}
		policy, err := svc.GetCyberShrineRewardPolicy(context.Background())
		require.NoError(t, err)
		require.Equal(t, CyberShrineRewardPolicy{MinUSD: 0.10, MaxUSD: 0.30, MonthlyCapUSD: cap, UnlockRechargeUSD: 10}, policy)
		require.Equal(t, policy, *svc.parseSettings(map[string]string{SettingKeyCyberShrineReward: stored}).CyberShrineReward)
	}
}

func TestCyberShrinePolicyRoundTripAndOmittedPreservation(t *testing.T) {
	ctx := context.Background()
	repo := &settingUpdateRepoStub{}
	svc := &SettingService{settingRepo: repo, cfg: &config.Config{}}
	policy := CyberShrineRewardPolicy{MinUSD: 0.15, MaxUSD: 25, MonthlyCapUSD: 500, UnlockRechargeUSD: 12.34}
	require.NoError(t, svc.UpdateSettings(ctx, &SystemSettings{CyberShrineReward: &policy}))
	stored, err := parseCyberShrineRewardPolicy(repo.updates[SettingKeyCyberShrineReward])
	require.NoError(t, err)
	require.Equal(t, policy, stored)
	parsed := svc.parseSettings(map[string]string{SettingKeyCyberShrineReward: repo.updates[SettingKeyCyberShrineReward]})
	require.Equal(t, policy, *parsed.CyberShrineReward)
	require.NoError(t, svc.UpdateSettings(ctx, &SystemSettings{}))
	require.NotContains(t, repo.updates, SettingKeyCyberShrineReward, "an unrelated settings update cannot reset the budget")
	policy.MonthlyCapUSD = 5.001
	require.Error(t, svc.UpdateSettings(ctx, &SystemSettings{CyberShrineReward: &policy}))
}

type shrineSettingsRepo struct {
	SettingRepository
	policy CyberShrineRewardPolicy
	err    error
	raw    *string
}

func (r *shrineSettingsRepo) GetValue(context.Context, string) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	if r.raw != nil {
		return *r.raw, nil
	}
	b, err := json.Marshal(r.policy)
	return string(b), err
}

func TestCyberShrinePolicyReadFailureCannotEnablePayout(t *testing.T) {
	ctx := context.Background()
	policy, err := (*SettingService)(nil).GetCyberShrineRewardPolicy(ctx)
	require.NoError(t, err)
	require.Equal(t, defaultCyberShrineRewardPolicy(), policy)
	repo := &shrineSettingsRepo{err: ErrSettingNotFound}
	svc := &SettingService{settingRepo: repo}
	policy, err = svc.GetCyberShrineRewardPolicy(ctx)
	require.NoError(t, err)
	require.Equal(t, defaultCyberShrineRewardPolicy(), policy)
	repo.err = errors.New("settings unavailable")
	_, err = svc.GetCyberShrineRewardPolicy(ctx)
	require.Error(t, err)
	repo.err = nil
	for _, raw := range []string{"", "null", "bad json", `{"min_usd":0.1,"max_usd":0.5,"weekly_cap_usd":90071992547409.92}`} {
		repo.raw = &raw
		_, err = svc.GetCyberShrineRewardPolicy(ctx)
		require.Error(t, err, raw)
	}
}

func TestCyberShrineMonthBoundaries(t *testing.T) {
	svc := NewCyberShrineService(nil, nil, nil, nil)
	for _, tc := range []struct{ instant, day, start, reset string }{
		{"2026-11-30T15:59:59Z", "2026-11-30", "2026-11-01", "2026-12-01"},
		{"2026-11-30T16:00:00Z", "2026-12-01", "2026-12-01", "2027-01-01"},
		{"2026-12-31T16:00:00Z", "2027-01-01", "2027-01-01", "2027-02-01"},
		{"2027-02-28T15:59:59Z", "2027-02-28", "2027-02-01", "2027-03-01"},
		{"2028-02-29T15:59:59Z", "2028-02-29", "2028-02-01", "2028-03-01"},
	} {
		now, err := time.Parse(time.RFC3339, tc.instant)
		require.NoError(t, err)
		svc.now = func() time.Time { return now }
		status := svc.today(defaultCyberShrineRewardPolicy())
		start, end := status.monthDates()
		require.Equal(t, tc.day, status.Day)
		require.Equal(t, tc.start, start)
		require.Equal(t, tc.reset, end)
		require.Equal(t, 0, status.MonthlyReset.Hour())
	}
}

func TestCyberShrineDrawUsesInclusiveCentRange(t *testing.T) {
	for range 100 {
		value, err := drawShrineReward(10, 50)
		require.NoError(t, err)
		require.GreaterOrEqual(t, value, int64(10))
		require.LessOrEqual(t, value, int64(50))
	}
	value, err := drawShrineReward(7, 7)
	require.NoError(t, err)
	require.Equal(t, int64(7), value)
}
