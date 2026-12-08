//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdminServiceGroupRequireStream(t *testing.T) {
	ctx := context.Background()
	repo := &groupRepoStubForAdmin{}
	invalidator := &authCacheInvalidatorStub{}
	svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}
	_, err := svc.CreateGroup(ctx, &CreateGroupInput{Name: "stream-only", Platform: PlatformAnthropic, RateMultiplier: 1, RequireStream: true})
	require.NoError(t, err)
	require.True(t, repo.created.RequireStream)

	repo.getByID = &Group{ID: 1, Name: "stream-only", Platform: PlatformAnthropic, Status: StatusActive, RequireStream: true}
	_, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{})
	require.NoError(t, err)
	require.True(t, repo.updated.RequireStream, "omission preserves the current setting")

	unrestricted := false
	_, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{RequireStream: &unrestricted})
	require.NoError(t, err)
	require.False(t, repo.updated.RequireStream)
	require.Equal(t, []int64{1, 1}, invalidator.groupIDs)
}
