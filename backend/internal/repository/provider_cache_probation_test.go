//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestProviderCacheProbationKeepsStableSessionsAndExpiresIdleSlots(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer client.Close()
	c := &gatewayCache{rdb: client}
	ctx := context.Background()
	now := time.Now()
	admit := func(account int64, generation, session string, at time.Time) bool {
		ok, err := c.AdmitProviderCacheProbation(ctx, account, generation, session, 2, at)
		require.NoError(t, err)
		return ok
	}
	require.True(t, admit(1, "a", "one", now))
	require.True(t, admit(1, "a", "two", now))
	require.False(t, admit(1, "a", "three", now))
	require.True(t, admit(1, "a", "one", now.Add(time.Minute)))
	require.False(t, admit(1, "a", "three", now.Add(time.Minute)))
	require.True(t, admit(1, "a", "three", now.Add(121*time.Second)), "idle session two releases a slot")
	require.True(t, admit(2, "a", "four", now))
	require.True(t, admit(1, "b", "four", now), "new policy/binding has independent probation")
}
