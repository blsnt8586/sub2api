package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshotGroupRequireStreamRoundtrip(t *testing.T) {
	group := &Group{ID: 1, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true, RequireStream: true}
	key := &APIKey{ID: 2, GroupID: &group.ID, Group: group, User: &User{ID: 3, Status: StatusActive}}
	svc := &APIKeyService{}
	payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), key)})
	require.NoError(t, err)
	var cached APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &cached))

	materialized, used, err := svc.applyAuthCacheEntry("test-key", &cached)
	require.NoError(t, err)
	require.True(t, used)
	require.True(t, materialized.Group.RequireStream)

	cached.Snapshot.Version--
	_, used, err = svc.applyAuthCacheEntry("test-key", &cached)
	require.NoError(t, err)
	require.False(t, used, "pre-policy snapshots must not bypass the persisted restriction")
}
