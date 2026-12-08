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
	for _, policy := range []CyberShrineRewardPolicy{
		{0, 0.5, 3}, {0.4, 0.1, 3}, {0.1, 3.01, 3}, {0.1, 0.5, 3.01},
		{0.001, 0.5, 3}, {0.1, 0.555, 3}, {0.1, 0.5, -1}, {0.1, 0.5, 0.001},
		{math.NaN(), 0.5, 3}, {0.1, math.Inf(1), 3},
	} {
		require.Error(t, policy.validate(), "%+v", policy)
	}
	for _, policy := range []CyberShrineRewardPolicy{{0.1, 0.5, 3}, {0.01, 3, 3}, {0.1, 0.1, 0}, {0.5, 0.5, 0.2}} {
		require.NoError(t, policy.validate())
	}
}

func TestCyberShrinePolicyRoundTripAndOmittedPreservation(t *testing.T) {
	ctx := context.Background()
	repo := &settingUpdateRepoStub{}
	svc := &SettingService{settingRepo: repo, cfg: &config.Config{}}
	policy := CyberShrineRewardPolicy{0.15, 0.60, 2.5}
	require.NoError(t, svc.UpdateSettings(ctx, &SystemSettings{CyberShrineReward: &policy}))
	stored, err := parseCyberShrineRewardPolicy(repo.updates[SettingKeyCyberShrineReward])
	require.NoError(t, err)
	require.Equal(t, policy, stored)
	parsed := svc.parseSettings(map[string]string{SettingKeyCyberShrineReward: repo.updates[SettingKeyCyberShrineReward]})
	require.Equal(t, policy, *parsed.CyberShrineReward)
	require.NoError(t, svc.UpdateSettings(ctx, &SystemSettings{}))
	require.NotContains(t, repo.updates, SettingKeyCyberShrineReward, "an unrelated settings update cannot reset the budget")
	policy.WeeklyCapUSD = 3.01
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
	for _, raw := range []string{"", "null", "bad json", `{"min_usd":0.1,"max_usd":0.5,"weekly_cap_usd":4}`} {
		repo.raw = &raw
		_, err = svc.GetCyberShrineRewardPolicy(ctx)
		require.Error(t, err, raw)
	}
}

func TestCyberShrineWeekBoundaries(t *testing.T) {
	svc := NewCyberShrineService(nil, nil, nil, nil)
	for _, tc := range []struct{ instant, day, start, reset string }{
		{"2026-11-29T15:59:59Z", "2026-11-29", "2026-11-23", "2026-11-30"},
		{"2026-11-29T16:00:00Z", "2026-11-30", "2026-11-30", "2026-12-07"},
		{"2027-01-01T00:00:00Z", "2027-01-01", "2026-12-28", "2027-01-04"},
	} {
		now, err := time.Parse(time.RFC3339, tc.instant)
		require.NoError(t, err)
		svc.now = func() time.Time { return now }
		status := svc.today(defaultCyberShrineRewardPolicy())
		start, end := status.weekDates()
		require.Equal(t, tc.day, status.Day)
		require.Equal(t, tc.start, start)
		require.Equal(t, tc.reset, end)
		require.Equal(t, 0, status.WeeklyReset.Hour())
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
