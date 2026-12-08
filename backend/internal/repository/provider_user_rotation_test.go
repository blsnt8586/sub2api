//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestProviderUserRotationSurvivesIdleTimeAndReplicaRestart(t *testing.T) {
	for _, kind := range []string{"timeout", "failure", "consecutive_slow", "capacity"} {
		t.Run(kind, func(t *testing.T) {
			mr := miniredis.RunT(t)
			rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = rdb.Close() })
			cache := &gatewayCache{rdb: rdb}
			ctx := context.Background()
			now := time.Now().UTC().Truncate(time.Millisecond)
			e := service.ProviderRequestHealthEvent{
				AccountID: 501, UserID: 62, Session: "user:62", Generation: "policy-6", RequestID: "first",
				StartedAt: now, CompletedAt: now.Add(time.Second), Policy: service.DefaultProviderAccountHealthPolicy(),
			}
			e.Failed = kind == "failure" || kind == "timeout"
			e.TimedOut = kind == "timeout"
			e.Degraded = kind == "consecutive_slow"
			e.AvoidSession = kind == "capacity"
			require.NoError(t, cache.ObserveProviderRequestHealth(ctx, e))
			if e.Degraded {
				items, err := cache.ProviderSessionAvoidances(ctx, e.Session, e.CompletedAt)
				require.NoError(t, err)
				require.Empty(t, items)
				e.RequestID = "second"
				e.StartedAt, e.CompletedAt = now.Add(2*time.Second), now.Add(3*time.Second)
				require.NoError(t, cache.ObserveProviderRequestHealth(ctx, e))
			}
			mr.FastForward(24 * time.Hour)
			// A new gateway instance reads the same pending state after all the
			// short-lived metrics/deduplication keys have expired.
			replica := &gatewayCache{rdb: rdb}
			items, err := replica.ProviderSessionAvoidances(ctx, e.Session, now.Add(24*time.Hour))
			require.NoError(t, err)
			require.Len(t, items, 1)
			require.Equal(t, int64(501), items[0].AccountID)
			require.Equal(t, e.RequestID, items[0].Token)
			require.True(t, items[0].ExpiresAt.IsZero())
			require.Zero(t, mr.TTL(providerUserRotationKey(e.Session)))
			other, err := replica.ProviderSessionAvoidances(ctx, "user:63", now.Add(24*time.Hour))
			require.NoError(t, err)
			require.Empty(t, other)
			require.NoError(t, replica.ResolveProviderUserRotations(ctx, e.Session, items))
			remaining, err := replica.ProviderSessionAvoidances(ctx, e.Session, now.Add(24*time.Hour))
			require.NoError(t, err)
			require.Empty(t, remaining)
			require.False(t, mr.Exists(providerUserRotationKey(e.Session)))
		})
	}
}

func TestProviderUserRotationCompletionCannotClearNewerFailure(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	e := service.ProviderRequestHealthEvent{AccountID: 501, UserID: 62, Session: "user:62", Generation: "g1", RequestID: "old-failure", StartedAt: now, CompletedAt: now, Failed: true, Policy: service.DefaultProviderAccountHealthPolicy()}
	require.NoError(t, cache.ObserveProviderRequestHealth(ctx, e))
	snapshot, err := cache.ProviderSessionAvoidances(ctx, e.Session, now)
	require.NoError(t, err)
	require.Len(t, snapshot, 1)
	e.RequestID = "new-failure"
	e.StartedAt, e.CompletedAt = now.Add(time.Second), now.Add(time.Second)
	require.NoError(t, cache.ObserveProviderRequestHealth(ctx, e))
	require.NoError(t, cache.ResolveProviderUserRotations(ctx, e.Session, snapshot))
	remaining, err := cache.ProviderSessionAvoidances(ctx, e.Session, e.CompletedAt)
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	require.Equal(t, "new-failure", remaining[0].Token)
	// Completing this user's switch cannot touch another user's state either.
	require.NoError(t, cache.ResolveProviderUserRotations(ctx, "user:63", remaining))
	remaining, err = cache.ProviderSessionAvoidances(ctx, e.Session, e.CompletedAt)
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	require.NoError(t, cache.ResolveProviderUserRotations(ctx, e.Session, remaining))
	remaining, err = cache.ProviderSessionAvoidances(ctx, e.Session, e.CompletedAt)
	require.NoError(t, err)
	require.Empty(t, remaining)
}

func TestProviderUserRotationRedisStickyHandoverKeepsThirdRequestOnNewAccount(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	const groupID, oldAccount, newAccount = int64(19), int64(501), int64(532)
	const session = "openai:user62-session"
	now := time.Now().UTC().Truncate(time.Millisecond)
	require.NoError(t, cache.SetSessionAccountID(ctx, groupID, session, oldAccount, time.Hour))
	require.NoError(t, cache.ObserveProviderRequestHealth(ctx, service.ProviderRequestHealthEvent{
		AccountID: oldAccount, UserID: 62, Session: "user:62", Generation: "g1", RequestID: "35-second-first-token",
		StartedAt: now.Add(-35 * time.Second), CompletedAt: now, Failed: true, TimedOut: true, Policy: service.DefaultProviderAccountHealthPolicy(),
	}))
	mr.FastForward(9 * time.Minute)
	items, err := cache.ProviderSessionAvoidances(ctx, "user:62", now.Add(9*time.Minute))
	require.NoError(t, err)
	require.Len(t, items, 1, "the next request still has to switch after nine minutes idle")
	bound, err := cache.CompareAndBindSessionAccountID(ctx, groupID, session, newAccount, []int64{oldAccount}, time.Hour)
	require.NoError(t, err)
	require.True(t, bound)
	require.NoError(t, cache.ResolveProviderUserRotations(ctx, "user:62", items))
	items, err = cache.ProviderSessionAvoidances(ctx, "user:62", now.Add(10*time.Minute))
	require.NoError(t, err)
	require.Empty(t, items)
	thirdAccount, err := cache.GetSessionAccountID(ctx, groupID, session)
	require.NoError(t, err)
	require.Equal(t, newAccount, thirdAccount)
	// A delayed old completion cannot take over the binding established by B.
	bound, err = cache.CompareAndBindSessionAccountID(ctx, groupID, session, oldAccount, []int64{oldAccount}, time.Hour)
	require.NoError(t, err)
	require.False(t, bound)
	thirdAccount, err = cache.GetSessionAccountID(ctx, groupID, session)
	require.NoError(t, err)
	require.Equal(t, newAccount, thirdAccount)
}
