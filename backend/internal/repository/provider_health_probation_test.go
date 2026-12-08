package repository

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestProviderHealthProbationSerializesOrdinaryAndLiveTraffic(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer client.Close()
	cache := &gatewayCache{rdb: client}
	slots := NewConcurrencyCache(client, 15, 900)
	ctx := context.Background()
	require.NoError(t, cache.SetProviderHealthProbation(ctx, 1, "generation-1"))
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ok, e := slots.AcquireAccountSlot(ctx, 1, 100, string(rune('a'+i)))
			if e == nil && ok {
				admitted.Add(1)
			}
		}(i)
	}
	wg.Wait()
	require.Equal(t, int32(1), admitted.Load())
	live := slots.(service.LiveConcurrencyCache)
	ok, err := live.AcquireLiveLease(ctx, 1, 100, 2, 100, 3, "live", false)
	require.NoError(t, err)
	require.False(t, ok)
	require.NoError(t, cache.ClearProviderHealthProbation(ctx, 1, "stale-generation"))
	ok, err = slots.AcquireAccountSlot(ctx, 1, 100, "still-blocked")
	require.NoError(t, err)
	require.False(t, ok)
	require.NoError(t, cache.ClearProviderHealthProbation(ctx, 1, "generation-1"))
	ok, err = slots.AcquireAccountSlot(ctx, 1, 100, "released")
	require.NoError(t, err)
	require.True(t, ok)
	// Unlimited configured concurrency must still respect health probation.
	require.NoError(t, cache.SetProviderHealthProbation(ctx, 2, "generation-2"))
	svc := service.NewConcurrencyService(slots)
	first, err := svc.AcquireAccountSlot(ctx, 2, 0)
	require.NoError(t, err)
	require.True(t, first.Acquired)
	second, err := svc.AcquireAccountSlot(ctx, 2, 0)
	require.NoError(t, err)
	require.False(t, second.Acquired)
	first.ReleaseFunc()
}
