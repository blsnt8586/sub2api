package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const SettingKeyCyberShrineReward = "cyber_shrine_reward"

type CyberShrineRewardPolicy struct {
	MinUSD            float64 `json:"min_usd"`
	MaxUSD            float64 `json:"max_usd"`
	MonthlyCapUSD     float64 `json:"monthly_cap_usd"`
	UnlockRechargeUSD float64 `json:"unlock_recharge_usd"`
}

func defaultCyberShrineRewardPolicy() CyberShrineRewardPolicy {
	return CyberShrineRewardPolicy{MinUSD: 0.10, MaxUSD: 0.50, MonthlyCapUSD: 3, UnlockRechargeUSD: 10}
}

// The unlock amount is independent of the much smaller reward budget.
func shrineCents(amount float64) (int64, bool) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount*100 > 1<<53-1 {
		return 0, false
	}
	cents := math.Round(amount * 100)
	if math.Abs(amount*100-cents) > 1e-8 {
		return 0, false
	}
	return int64(cents), true
}

func (p CyberShrineRewardPolicy) validate() error {
	min, minOK := shrineCents(p.MinUSD)
	max, maxOK := shrineCents(p.MaxUSD)
	_, capOK := shrineCents(p.MonthlyCapUSD)
	_, unlockOK := shrineCents(p.UnlockRechargeUSD)
	if !minOK || !maxOK || !capOK || !unlockOK || min < 1 || min > max {
		return apperrors.BadRequest("INVALID_CYBER_SHRINE_REWARD", "Shrine amounts must use whole cents; minimum reward must be at least 0.01 USD and no greater than maximum reward; monthly cap and unlock recharge must be non-negative")
	}
	return nil
}

// A missing or null threshold must never mean an explicit opt-out (zero).
// Accept the legacy shape only when reading stored settings, not on admin writes.
func (p *CyberShrineRewardPolicy) UnmarshalJSON(data []byte) error {
	return p.decode(data, false)
}

func (p *CyberShrineRewardPolicy) decode(data []byte, allowLegacy bool) error {
	var wire struct {
		MinUSD            float64  `json:"min_usd"`
		MaxUSD            float64  `json:"max_usd"`
		MonthlyCapUSD     *float64 `json:"monthly_cap_usd"`
		UnlockRechargeUSD *float64 `json:"unlock_recharge_usd"`
		WeeklyCapUSD      *float64 `json:"weekly_cap_usd"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if allowLegacy && wire.MonthlyCapUSD == nil && wire.WeeklyCapUSD != nil {
		wire.MonthlyCapUSD = wire.WeeklyCapUSD
		if wire.UnlockRechargeUSD == nil {
			defaults := defaultCyberShrineRewardPolicy()
			wire.UnlockRechargeUSD = &defaults.UnlockRechargeUSD
		}
	}
	if wire.MonthlyCapUSD == nil || wire.UnlockRechargeUSD == nil {
		return errors.New("monthly_cap_usd and unlock_recharge_usd are required")
	}
	*p = CyberShrineRewardPolicy{MinUSD: wire.MinUSD, MaxUSD: wire.MaxUSD, MonthlyCapUSD: *wire.MonthlyCapUSD, UnlockRechargeUSD: *wire.UnlockRechargeUSD}
	return nil
}

func parseCyberShrineRewardPolicy(raw string) (CyberShrineRewardPolicy, error) {
	if raw == "" {
		return defaultCyberShrineRewardPolicy(), nil
	}
	var policy CyberShrineRewardPolicy
	if err := policy.decode([]byte(raw), true); err != nil {
		return policy, fmt.Errorf("parse shrine reward settings: %w", err)
	}
	return policy, policy.validate()
}

func (s *SettingService) GetCyberShrineRewardPolicy(ctx context.Context) (CyberShrineRewardPolicy, error) {
	if s == nil || s.settingRepo == nil {
		return defaultCyberShrineRewardPolicy(), nil
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyCyberShrineReward)
	if errors.Is(err, ErrSettingNotFound) {
		return defaultCyberShrineRewardPolicy(), nil
	}
	if err != nil {
		return CyberShrineRewardPolicy{}, err
	}
	if raw == "" {
		return CyberShrineRewardPolicy{}, errors.New("empty stored shrine reward settings")
	}
	// An invalid stored policy or a failed read must not silently enable payouts.
	return parseCyberShrineRewardPolicy(raw)
}
