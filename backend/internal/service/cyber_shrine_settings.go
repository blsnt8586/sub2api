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

// The operator's absolute per-user budget cannot be raised through settings.
const cyberShrineMaxWeeklyCents int64 = 300

type CyberShrineRewardPolicy struct {
	MinUSD       float64 `json:"min_usd"`
	MaxUSD       float64 `json:"max_usd"`
	WeeklyCapUSD float64 `json:"weekly_cap_usd"`
}

func defaultCyberShrineRewardPolicy() CyberShrineRewardPolicy {
	return CyberShrineRewardPolicy{MinUSD: 0.10, MaxUSD: 0.50, WeeklyCapUSD: 3}
}

func shrineCents(amount float64) (int64, bool) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount > 3 {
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
	cap, capOK := shrineCents(p.WeeklyCapUSD)
	if !minOK || !maxOK || !capOK || min < 1 || min > max || cap > cyberShrineMaxWeeklyCents {
		return apperrors.BadRequest("INVALID_CYBER_SHRINE_REWARD", "Shrine rewards must use whole cents: 0.01 <= minimum <= maximum <= 3.00; weekly cap must be between 0 and 3.00 USD")
	}
	return nil
}

func parseCyberShrineRewardPolicy(raw string) (CyberShrineRewardPolicy, error) {
	if raw == "" {
		return defaultCyberShrineRewardPolicy(), nil
	}
	var policy CyberShrineRewardPolicy
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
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
