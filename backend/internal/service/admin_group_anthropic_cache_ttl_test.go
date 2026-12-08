//go:build unit

package service

import (
	"context"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestAdminGroupAnthropicCacheTTL(t *testing.T) {
	ctx := context.Background()
	repo := &groupRepoStubForAdmin{}
	invalidator := &authCacheInvalidatorStub{}
	svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}

	_, err := svc.CreateGroup(ctx, &CreateGroupInput{Name: "invalid-ttl", RateMultiplier: 1, AnthropicCacheTTL: "30m"})
	require.Equal(t, "INVALID_ANTHROPIC_CACHE_TTL", infraerrors.Reason(err))
	_, err = svc.CreateGroup(ctx, &CreateGroupInput{Name: "test-ttl", RateMultiplier: 1, AnthropicCacheTTL: "1h"})
	require.NoError(t, err)
	require.Equal(t, "1h", repo.created.AnthropicCacheTTL)

	existing := &Group{ID: 1, Name: "test-ttl", Status: StatusActive, Platform: PlatformAnthropic, AnthropicCacheTTL: "1h"}
	repo.getByID = existing
	_, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{AnthropicCacheTTL: ptrString("30m")})
	require.Equal(t, "INVALID_ANTHROPIC_CACHE_TTL", infraerrors.Reason(err))
	_, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{})
	require.NoError(t, err)
	require.Equal(t, "1h", repo.updated.AnthropicCacheTTL, "omission preserves the current policy")
	_, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{AnthropicCacheTTL: ptrString("")})
	require.NoError(t, err)
	require.Empty(t, repo.updated.AnthropicCacheTTL)
	require.Equal(t, []int64{1, 1}, invalidator.groupIDs)

	_, err = svc.CreateGroup(ctx, &CreateGroupInput{Name: "not-claude", Platform: PlatformOpenAI, RateMultiplier: 1, AnthropicCacheTTL: "1h"})
	require.NoError(t, err)
	require.Empty(t, repo.created.AnthropicCacheTTL)
}
