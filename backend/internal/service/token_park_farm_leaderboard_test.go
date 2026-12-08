//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFarmLeaderboardWeek(t *testing.T) {
	sunday, err := time.Parse(time.RFC3339, "2026-11-15T15:59:59Z")
	require.NoError(t, err)
	require.Equal(t, farmLeaderboardWeek(sunday)+1, farmLeaderboardWeek(sunday.Add(time.Second)))
	require.Equal(t, farmLeaderboardWeek(sunday), farmLeaderboardWeek(sunday.In(time.FixedZone("offset", -7*3600))))
}
