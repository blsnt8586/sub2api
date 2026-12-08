package service

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type FarmLeaderboardEntry struct {
	Rank          int    `json:"rank"`
	DisplayName   string `json:"display_name"`
	Score         int    `json:"score"`
	Level         int    `json:"level"`
	Plots         int    `json:"plots"`
	Harvested     int    `json:"harvested"`
	Upgrades      int    `json:"upgrades"`
	IsCurrentUser bool   `json:"is_current_user"`
}

type FarmLeaderboard struct {
	Entries      []FarmLeaderboardEntry `json:"entries"`
	MyRank       int                    `json:"my_rank"`
	TotalPlayers int                    `json:"total_players"`
	Week         int                    `json:"week"`
}

func farmLeaderboardWeek(now time.Time) int {
	day := now.UTC().Add(8*time.Hour).Unix() / 86400
	return int((day + 3) / 7)
}

func (s *TokenParkRewardService) FarmLeaderboard(ctx context.Context, userID int64, board string) (*FarmLeaderboard, error) {
	if userID <= 0 || s == nil || s.entClient == nil {
		return nil, errors.New("invalid farm leaderboard request")
	}
	if board != "weekly" && board != "estate" && board != "harvest" {
		return nil, errors.New("invalid farm leaderboard board")
	}
	if err := s.requireEligible(ctx, userID); err != nil {
		return nil, err
	}
	return s.queryFarmLeaderboard(ctx, userID, board, time.Now())
}

func (s *TokenParkRewardService) queryFarmLeaderboard(ctx context.Context, userID int64, board string, now time.Time) (*FarmLeaderboard, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	week := farmLeaderboardWeek(now)
	weekday := int(now.UTC().Add(8*time.Hour).Unix()/86400) + 3 - week*7
	rows, err := s.entClient.QueryContext(ctx, farmLeaderboardSQL, TokenParkCampaignVersion, week, userID, board, weekday)
	if err != nil {
		return nil, fmt.Errorf("query farm leaderboard: %w", err)
	}
	defer rows.Close()
	result := &FarmLeaderboard{Entries: []FarmLeaderboardEntry{}, Week: week}
	for rows.Next() {
		var user int64
		var entry FarmLeaderboardEntry
		if err := rows.Scan(&entry.Rank, &entry.DisplayName, &user, &entry.Score, &entry.Level, &entry.Plots, &entry.Harvested, &entry.Upgrades, &result.TotalPlayers); err != nil {
			return nil, fmt.Errorf("scan farm leaderboard: %w", err)
		}
		if entry.DisplayName == "" {
			entry.DisplayName = anonymousTokenParkName(user)
		}
		entry.IsCurrentUser = user == userID
		if entry.IsCurrentUser {
			result.MyRank = entry.Rank
		}
		result.Entries = append(result.Entries, entry)
	}
	return result, rows.Err()
}

// A leaderboard is a display of client-submitted progress, not a reward proof.
// Guard every JSON cast so malformed or oversized values cannot break the board.
const farmLeaderboardSQL = `
WITH parsed AS (
  SELECT p.user_id, COALESCE(NULLIF(profile.game_name, ''), '') AS display_name,
    CASE WHEN p.state #>> '{weeklyBoard,week}' ~ '^[0-9]{1,8}$' THEN (p.state #>> '{weeklyBoard,week}')::int ELSE -1 END AS week,
    CASE WHEN $4 = 'weekly' THEN (
      SELECT COALESCE(SUM(CASE WHEN (p.state #> '{weeklyBoard,days}' -> d.day ->> a.activity) ~ '^[0-9]{1,2}$'
        THEN LEAST((p.state #> '{weeklyBoard,days}' -> d.day ->> a.activity)::int, 10) * a.points ELSE 0 END), 0)::int
      FROM generate_series(0, $5::int) AS d(day)
      CROSS JOIN (VALUES ('water',1),('harvest',3),('help',2),('care',1),('produce',4),('deliver',6)) AS a(activity,points)
    ) ELSE 0 END AS score,
    CASE WHEN p.state->>'unlocked' ~ '^[0-9]{1,3}$' THEN (p.state->>'unlocked')::int ELSE 0 END AS plots,
    CASE WHEN p.state->>'xp' ~ '^[0-9]{1,9}$' THEN LEAST((p.state->>'xp')::int, 100000000) ELSE 0 END AS xp,
    CASE WHEN p.state->>'harvested' ~ '^[0-9]{1,8}$' THEN LEAST((p.state->>'harvested')::int, 10000000) ELSE 0 END AS harvested,
    (SELECT COALESCE(SUM(CASE WHEN p.state->'buildings'->>b.id ~ '^[1-3]$'
       THEN (p.state->'buildings'->>b.id)::int - 1 ELSE 0 END), 0)::int
     FROM (VALUES ('house'),('workshop'),('windmill'),('pond'),('garden')) AS b(id)) AS upgrades
  FROM token_park_progress p
  JOIN users u ON u.id = p.user_id AND u.deleted_at IS NULL
  LEFT JOIN token_park_profiles profile ON profile.user_id = p.user_id
  WHERE p.game_id = 'farm' AND p.campaign_version = $1
    AND p.state->>'version' ~ '^([1-9]|10|11|12)$'
), ranked AS (
  SELECT user_id, display_name, score, plots, harvested, upgrades,
    LEAST(40, 1 + FLOOR(SQRT(xp::numeric / 50)))::int AS level,
    ROW_NUMBER() OVER (ORDER BY
      CASE WHEN $4 = 'weekly' THEN score END DESC,
      CASE WHEN $4 = 'estate' THEN plots END DESC,
      CASE WHEN $4 = 'estate' THEN upgrades END DESC,
      CASE WHEN $4 = 'estate' THEN xp END DESC,
      CASE WHEN $4 = 'harvest' THEN harvested END DESC,
      user_id ASC)::int AS rank,
    COUNT(*) OVER ()::int AS total_players
  FROM parsed
  WHERE plots BETWEEN 6 AND 400 AND ($4 <> 'weekly' OR (week = $2 AND score > 0))
)
SELECT rank, display_name, user_id, score, level, plots, harvested, upgrades, total_players
FROM ranked WHERE rank <= 30 OR user_id = $3
ORDER BY rank
`
