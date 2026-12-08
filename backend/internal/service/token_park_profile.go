package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

type TokenParkProfile struct {
	GameName string `json:"game_name"`
}

func normalizeTokenParkGameName(name string) (string, error) {
	// Reject controls before collapsing spaces; a newline must not become a valid name.
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", ErrTokenParkInvalidName
	}
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == ' ' }), " ")
	length := 0
	for _, char := range name {
		length++
		if unicode.IsLetter(char) || unicode.IsDigit(char) || char == ' ' || char == '_' || char == '-' || char == '.' {
			continue
		}
		return "", ErrTokenParkInvalidName
	}
	if length < 2 || length > 12 || strings.IndexFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
		return "", ErrTokenParkInvalidName
	}
	// Public names must not impersonate moderation or support staff.
	compact := strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, name))
	for _, term := range []string{"管理员", "官方客服", "administrator", "admin", "操你妈", "去死吧"} {
		if strings.Contains(compact, term) {
			return "", ErrTokenParkInvalidName
		}
	}
	return name, nil
}

func (s *TokenParkRewardService) LoadProfile(ctx context.Context, userID int64) (*TokenParkProfile, error) {
	if userID <= 0 || s == nil || s.entClient == nil {
		return nil, errors.New("invalid token park profile request")
	}
	if err := s.requireEligible(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := s.entClient.QueryContext(ctx, `SELECT game_name FROM token_park_profiles WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("load token park profile: %w", err)
	}
	defer rows.Close()
	profile := &TokenParkProfile{}
	if rows.Next() {
		if err := rows.Scan(&profile.GameName); err != nil {
			return nil, fmt.Errorf("scan token park profile: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read token park profile: %w", err)
	}
	return profile, nil
}

func (s *TokenParkRewardService) SaveProfile(ctx context.Context, userID int64, name string) (*TokenParkProfile, error) {
	if userID <= 0 || s == nil || s.entClient == nil {
		return nil, errors.New("invalid token park profile request")
	}
	name, err := normalizeTokenParkGameName(name)
	if err != nil {
		return nil, err
	}
	if err := s.requireEligible(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := s.entClient.QueryContext(ctx, `
		INSERT INTO token_park_profiles (user_id, game_name)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET game_name = EXCLUDED.game_name, updated_at = NOW()
		RETURNING game_name
	`, userID, name)
	if err != nil {
		return nil, fmt.Errorf("save token park profile: %w", err)
	}
	defer rows.Close()
	profile := &TokenParkProfile{}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("read saved token park profile: %w", err)
		}
		return nil, errors.New("save token park profile returned no row")
	}
	if err := rows.Scan(&profile.GameName); err != nil {
		return nil, fmt.Errorf("scan saved token park profile: %w", err)
	}
	return profile, nil
}
