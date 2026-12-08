//go:build unit

package service

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestTokenParkFarmProgressRejectsStaleSaves(t *testing.T) {
	testTokenParkExactRevision(t, "farm")
}

func TestTokenParkGugaProgressRejectsStaleSaves(t *testing.T) {
	testTokenParkExactRevision(t, "guga")
}

func testTokenParkExactRevision(t *testing.T, game string) {
	t.Helper()
	dsn := os.Getenv("TOKEN_FARM_TEST_DSN")
	if dsn == "" {
		t.Skip("requires TOKEN_FARM_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE token_park_progress (
 user_id bigint NOT NULL, game_id varchar(32) NOT NULL, campaign_version varchar(32) NOT NULL,
 state jsonb NOT NULL, updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(user_id,game_id,campaign_version))`)
	require.NoError(t, err)
	save := func(state, token string) (string, error) {
		var next string
		err := db.QueryRowContext(ctx, tokenParkFarmSaveSQL, 90001, game, "v1", state, token).Scan(&next)
		return next, err
	}
	initial, err := save(`{"harvested":0}`, "")
	require.NoError(t, err)
	require.NotEmpty(t, initial)
	_, err = save(`{"harvested":999}`, "")
	require.ErrorIs(t, err, sql.ErrNoRows, "an older client cannot overwrite an existing farm without a version")
	next, err := save(`{"harvested":1}`, initial)
	require.NoError(t, err)
	require.NotEqual(t, initial, next)
	_, err = save(`{"harvested":0}`, initial)
	require.ErrorIs(t, err, sql.ErrNoRows, "the other tab's old token is rejected after the first tab saves")
	var harvested int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT (state->>'harvested')::int FROM token_park_progress`).Scan(&harvested))
	require.Equal(t, 1, harvested)
	_, err = db.ExecContext(ctx, `DELETE FROM token_park_progress`)
	require.NoError(t, err)
	_, err = save(`{"harvested":2}`, next)
	require.ErrorIs(t, err, sql.ErrNoRows, "a stale page cannot recreate a farm deleted in another session")
	_, err = save(`{"harvested":0}`, "")
	require.NoError(t, err, "a genuinely fresh farm can be created")
}
