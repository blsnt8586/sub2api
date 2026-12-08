//go:build unit

package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestFarmLeaderboardPostgres(t *testing.T) {
	dsn := os.Getenv("TOKEN_FARM_TEST_DSN")
	if dsn == "" {
		t.Skip("requires TOKEN_FARM_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE users (id bigint PRIMARY KEY, deleted_at timestamptz);
CREATE TEMP TABLE token_park_progress (user_id bigint, game_id text, campaign_version text, state jsonb);
CREATE TEMP TABLE token_park_profiles (user_id bigint PRIMARY KEY, game_name text);`)
	require.NoError(t, err)
	svc := &TokenParkRewardService{entClient: dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))}
	now := time.Date(2026, 11, 17, 4, 0, 0, 0, time.UTC)
	week := farmLeaderboardWeek(now)
	insert := func(id int, game, campaign string, state any, deleted bool) {
		t.Helper()
		_, err := db.ExecContext(ctx, `INSERT INTO users VALUES ($1, CASE WHEN $2 THEN NOW() ELSE NULL END)`, id, deleted)
		require.NoError(t, err)
		raw, err := json.Marshal(state)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `INSERT INTO token_park_progress VALUES ($1,$2,$3,$4::jsonb)`, id, game, campaign, string(raw))
		require.NoError(t, err)
	}
	state := func(plots, xp, harvested, upgrades, w int, days []any) map[string]any {
		return map[string]any{"version": 10, "unlocked": plots, "xp": xp, "harvested": harvested,
			"buildings":   map[string]int{"house": upgrades + 1},
			"weeklyBoard": map[string]any{"week": w, "score": 999999999, "days": days}}
	}
	query := func(board string, user int64) *FarmLeaderboard {
		t.Helper()
		result, err := svc.queryFarmLeaderboard(ctx, user, board, now)
		require.NoError(t, err)
		return result
	}
	insert(1, "farm", "v1", state(12, 100000000, 6, 1, week, []any{map[string]int{"water": 2}, map[string]int{"harvest": 1}}), false)
	_, err = db.ExecContext(ctx, `INSERT INTO token_park_profiles VALUES (1, '晨光小满')`)
	require.NoError(t, err)
	customVillage := state(12, 0, 20, 2, week, []any{map[string]int{"help": 3}})
	customVillage["version"] = 12
	customVillage["layout"] = []any{}
	insert(2, "farm", "v1", customVillage, false)
	insert(3, "farm", "v1", state(20, 50, 30, 0, week-1, []any{map[string]int{"water": 10}}), false)
	insert(4, "farm", "v1", state(400, 0, 1000, 0, week, []any{map[string]int{"water": 10}}), true)
	insert(5, "farm", "other", state(400, 0, 1000, 0, week, nil), false)
	insert(6, "ocean", "v1", state(400, 0, 1000, 0, week, nil), false)
	insert(7, "farm", "v1", map[string]any{"version": 10, "unlocked": 6, "xp": "9999999999999999999999", "harvested": []int{5}, "buildings": false, "weeklyBoard": map[string]any{"week": week, "days": "bad"}}, false)
	insert(8, "farm", "v1", map[string]any{"version": 999, "unlocked": 400}, false)

	weekly := query("weekly", 1)
	require.Equal(t, 2, weekly.TotalPlayers)
	require.Equal(t, 2, weekly.MyRank)
	require.Equal(t, 6, weekly.Entries[0].Score)
	require.Equal(t, 5, weekly.Entries[1].Score, "server recomputes counts rather than trusting submitted score")
	require.True(t, weekly.Entries[1].IsCurrentUser)
	require.Equal(t, 40, weekly.Entries[1].Level)
	raw, err := json.Marshal(weekly)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "user_id")
	require.NotContains(t, string(raw), "email")
	require.Contains(t, weekly.Entries[0].DisplayName, "匿名账户-")
	require.Equal(t, "晨光小满", weekly.Entries[1].DisplayName)

	estate := query("estate", 1)
	require.Equal(t, 4, estate.TotalPlayers)
	require.Equal(t, 20, estate.Entries[0].Plots)
	require.Equal(t, 2, estate.Entries[1].Upgrades, "construction breaks equal land counts before experience")
	require.Equal(t, 3, estate.MyRank)
	harvest := query("harvest", 1)
	require.Equal(t, 30, harvest.Entries[0].Harvested)
	require.Equal(t, 20, harvest.Entries[1].Harvested)
	require.Equal(t, 0, query("weekly", 3).MyRank, "last week's scores do not appear this week")

	// Counts are clamped per day and future weekdays do not contribute.
	insert(9, "farm", "v1", state(6, 0, 0, 0, week, []any{map[string]int{"water": 99, "harvest": -1}, map[string]any{"deliver": 99, "produce": "bad"}, map[string]int{"water": 10}}), false)
	bounded := query("weekly", 9)
	require.Equal(t, 70, bounded.Entries[0].Score)
	require.Equal(t, 1, bounded.MyRank)

	_, err = db.ExecContext(ctx, `TRUNCATE pg_temp.token_park_progress, pg_temp.users`)
	require.NoError(t, err)
	for id := 1; id <= 35; id++ {
		insert(id, "farm", "v1", state(6, 0, 0, 0, week, []any{map[string]int{"water": 1}}), false)
	}
	result := query("weekly", 35)
	require.Len(t, result.Entries, 31, "return only the top 30 plus the current player")
	require.Equal(t, 35, result.MyRank)
	require.Equal(t, 35, result.TotalPlayers)
	require.True(t, result.Entries[30].IsCurrentUser)

	now = now.Add(7 * 24 * time.Hour)
	result = query("weekly", 35)
	require.Empty(t, result.Entries)
	require.Equal(t, 0, result.MyRank)
}
