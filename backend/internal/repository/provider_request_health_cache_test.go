//go:build unit

package repository

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestProviderRequestHealthCacheCountsDistinctAffectedUsers(t *testing.T) {
	mr := miniredis.RunT(t)
	c := &gatewayCache{rdb: redis.NewClient(&redis.Options{Addr: mr.Addr()})}
	ctx := context.Background()
	p := service.DefaultProviderAccountHealthPolicy()
	p.FailureThreshold = 100 // Legacy threshold must not delay error avoidance.
	p.AccountFailureThreshold = 3
	base := time.Now().UTC().Truncate(time.Millisecond)
	event := func(user int64, session, request string, at time.Time, failed bool) service.ProviderRequestHealthEvent {
		return service.ProviderRequestHealthEvent{AccountID: 9, UserID: user, Generation: "g1", Session: session, RequestID: request, StartedAt: at, CompletedAt: at.Add(time.Millisecond), Failed: failed, Policy: p}
	}
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, event(1, "u1", "u1-1", base, true)))
	avoid, err := c.ProviderSessionAvoidances(ctx, "u1", base.Add(2*time.Second))
	require.NoError(t, err)
	require.Len(t, avoid, 1)
	require.Equal(t, int64(9), avoid[0].AccountID)
	for _, session := range []string{"u2", "u1-other-session"} {
		items, readErr := c.ProviderSessionAvoidances(ctx, session, base.Add(2*time.Second))
		require.NoError(t, readErr)
		require.Empty(t, items, "failure avoidance is limited to the affected user session")
	}
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(2*time.Second), p.WindowSeconds))
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, event(1, "u1", "u1-2", base.Add(time.Second), true)))
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, event(1, "u1", "u1-1", base, true)))
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(2*time.Second), p.WindowSeconds), "another request and retry from one caller still count as one user")

	// A success resets the streak, but an active avoidance must run to expiry.
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, event(1, "u1", "u1-ok", base.Add(3*time.Second), false)))
	avoid, err = c.ProviderSessionAvoidances(ctx, "u1", base.Add(4*time.Second))
	require.NoError(t, err)
	require.Len(t, avoid, 1)
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(4*time.Second), p.WindowSeconds), "a successful request does not erase earlier account failures")

	require.NoError(t, c.ObserveProviderRequestHealth(ctx, event(1, "u1", "u1-3", base.Add(5*time.Second), true)))
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(6*time.Second), p.WindowSeconds), "one user cannot reach the account threshold")
	for user := int64(2); user <= 3; user++ {
		require.NoError(t, c.ObserveProviderRequestHealth(ctx, event(user, "other-user", fmt.Sprint(user), base.Add(6*time.Second), true)))
		require.Equal(t, int(user), mustRecentFailures(t, c, ctx, base.Add(7*time.Second), p.WindowSeconds))
	}
	require.Equal(t, 0, mustRecentFailures(t, c, ctx, base.Add(6*time.Minute), p.WindowSeconds), "the window is rolling")

	// A request may start before the rolling window and only fail after a long
	// upstream timeout. Account health uses failure time, so it still counts.
	late := event(2, "u2", "late-timeout", base.Add(-6*time.Minute), true)
	late.CompletedAt = base.Add(7 * time.Minute)
	late.RequestID = "late-timeout"
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, late))
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(7*time.Minute), p.WindowSeconds))
}

func TestProviderSessionOnlyAvoidanceDoesNotCountAccountFailure(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	c := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	p := service.ProviderAccountHealthPolicy{}
	now := time.Now().UTC().Truncate(time.Millisecond)
	e := service.ProviderRequestHealthEvent{
		AccountID: 9, UserID: 6, Generation: "pool-session", Session: "user6-group27-sessionA", RequestID: "queue-full",
		StartedAt: now, CompletedAt: now.Add(time.Second), AvoidSession: true, AvoidSeconds: 30, Policy: p,
	}
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, e))
	items, err := c.ProviderSessionAvoidances(ctx, e.Session, now.Add(2*time.Second))
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, int64(9), items[0].AccountID)
	count, err := c.ProviderRecentFailures(ctx, e.AccountID, e.Generation, now.Add(2*time.Second), 300)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Zero(t, mustRecentAccountDegradations(t, c, ctx, 9, e.Generation, now.Add(2*time.Second), 300))
	mr.FastForward(30 * time.Second)
	items, err = c.ProviderSessionAvoidances(ctx, e.Session, e.CompletedAt.Add(30*time.Second))
	require.NoError(t, err)
	require.Empty(t, items)
	require.Len(t, mr.Keys(), 0, "session-only evidence must expire without leaving account counters")
}

func TestProviderHealthDistinctUsersRollingWindowAndAccountIsolation(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	c := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Millisecond)
	p := service.DefaultProviderAccountHealthPolicy()
	observe := func(user, account int64, generation string, seconds int, failed bool) {
		at := base.Add(time.Duration(seconds) * time.Second)
		require.NoError(t, c.ObserveProviderRequestHealth(ctx, service.ProviderRequestHealthEvent{
			AccountID: account, UserID: user, Generation: generation, Session: fmt.Sprintf("user:%d", user),
			RequestID: fmt.Sprintf("%d:%d:%s:%d", user, account, generation, seconds), StartedAt: at, CompletedAt: at,
			Failed: failed, Policy: p,
		}))
	}
	// Old request counters must not become distinct-user evidence after upgrade.
	require.NoError(t, rdb.ZAdd(ctx, "provider_health:v1:account:9:"+providerHealthDigest("g1")+":failed-requests",
		redis.Z{Score: float64(base.UnixMilli()), Member: "old-request"}).Err())
	for i := 0; i < 10; i++ {
		observe(1, 9, "g1", i, true)
	}
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(10*time.Second), p.WindowSeconds))
	observe(2, 9, "g1", 20, true)
	observe(3, 9, "g1", 30, true)
	require.Equal(t, 3, mustRecentFailures(t, c, ctx, base.Add(31*time.Second), p.WindowSeconds))
	observe(4, 9, "g1", 40, false)
	items, err := c.ProviderSessionAvoidances(ctx, "user:1", base.Add(41*time.Second))
	require.NoError(t, err)
	require.Len(t, items, 1, "another user's success cannot release this user")
	observe(1, 10, "g1", 50, false)
	require.Equal(t, 3, mustRecentFailures(t, c, ctx, base.Add(51*time.Second), p.WindowSeconds), "other accounts cannot reset evidence")
	observe(1, 9, "g1", 250, true)
	require.Equal(t, 2, mustRecentFailures(t, c, ctx, base.Add(321*time.Second), p.WindowSeconds), "the user's most recent failure renews its window")
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(331*time.Second), p.WindowSeconds))
	count, err := c.ProviderRecentFailures(ctx, 9, "g2", base.Add(331*time.Second), p.WindowSeconds)
	require.NoError(t, err)
	require.Zero(t, count, "policy generations do not share counts")
	require.Zero(t, mustRecentFailures(t, c, ctx, base.Add(551*time.Second), p.WindowSeconds))
	items, err = c.ProviderSessionAvoidances(ctx, "user:1", base.Add(551*time.Second))
	require.NoError(t, err)
	require.Len(t, items, 1, "pending rotation survives the rolling health window")
}

func TestProviderHealthDistinctUserCountsAreAtomicAcrossReplicas(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	c := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Millisecond)
	p := service.DefaultProviderAccountHealthPolicy()
	observeConcurrent := func(users []int64) {
		var wg sync.WaitGroup
		errors := make(chan error, len(users)*10)
		for _, user := range users {
			for i := 0; i < 10; i++ {
				wg.Add(1)
				go func(user int64, request int) {
					defer wg.Done()
					// Independent gateway instances share Redis, not in-process counters.
					replica := &gatewayCache{rdb: rdb}
					errors <- replica.ObserveProviderRequestHealth(ctx, service.ProviderRequestHealthEvent{
						AccountID: 9, UserID: user, Generation: "g1", Session: fmt.Sprintf("user:%d", user),
						RequestID: fmt.Sprintf("request-%d", request), StartedAt: base, CompletedAt: base,
						Failed: true, Policy: p,
					})
				}(user, i)
			}
		}
		wg.Wait()
		close(errors)
		for err := range errors {
			require.NoError(t, err)
		}
	}
	observeConcurrent([]int64{1})
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(time.Second), p.WindowSeconds))
	observeConcurrent([]int64{1, 2, 3})
	require.Equal(t, 3, mustRecentFailures(t, c, ctx, base.Add(time.Second), p.WindowSeconds))
}

func mustRecentFailures(t *testing.T, c *gatewayCache, ctx context.Context, now time.Time, window int) int {
	t.Helper()
	n, err := c.ProviderRecentFailures(ctx, 9, "g1", now, window)
	require.NoError(t, err)
	return n
}

func mustRecentAccountDegradations(t *testing.T, c *gatewayCache, ctx context.Context, accountID int64, generation string, now time.Time, window int) int {
	t.Helper()
	n, err := c.ProviderRecentDegradations(ctx, accountID, generation, now, window)
	require.NoError(t, err)
	return n
}

func TestProviderDegradedRequestsCountUsersAndPreserveWindow(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	c := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	p := service.DefaultProviderAccountHealthPolicy()
	base := time.Now().UTC().Truncate(time.Millisecond)
	event := func(session, request string, offset int, slow bool) service.ProviderRequestHealthEvent {
		started := base.Add(time.Duration(offset) * time.Second)
		return service.ProviderRequestHealthEvent{AccountID: 9, UserID: 1, Generation: "g1", Session: session, RequestID: request, StartedAt: started, CompletedAt: started.Add(time.Millisecond), Degraded: slow, Policy: p}
	}
	observe := func(e service.ProviderRequestHealthEvent) { require.NoError(t, c.ObserveProviderRequestHealth(ctx, e)) }
	avoid := func(session string, offset int) []service.ProviderSessionAvoidance {
		items, err := c.ProviderSessionAvoidances(ctx, session, base.Add(time.Duration(offset)*time.Second))
		require.NoError(t, err)
		return items
	}
	slowCount := func(offset int) int {
		n, err := c.ProviderRecentDegradations(ctx, 9, "g1", base.Add(time.Duration(offset)*time.Second), p.WindowSeconds)
		require.NoError(t, err)
		return n
	}
	observe(event("user1-sessionA", "slow1", 0, true))
	require.Empty(t, avoid("user1-sessionA", 1))
	observe(event("user1-sessionA", "slow2", 2, true))
	require.Len(t, avoid("user1-sessionA", 3), 1)
	require.Empty(t, avoid("user1-sessionB", 3), "other conversations remain usable")
	require.Empty(t, avoid("user2-sessionA", 3), "other users remain usable")
	require.Equal(t, 1, slowCount(3))
	require.Zero(t, mustRecentFailures(t, c, ctx, base.Add(3*time.Second), p.WindowSeconds), "slow successes are not upstream errors")
	observe(event("user1-sessionA", "slow2", 2, true))
	require.Equal(t, 1, slowCount(3), "retries count once")
	observe(event("user2-sessionA", "other-fast", 4, false))
	require.Len(t, avoid("user1-sessionA", 5), 1)
	oldFast := event("user1-sessionA", "old-fast", -1, false)
	oldFast.CompletedAt = base.Add(6 * time.Second)
	observe(oldFast)
	require.Len(t, avoid("user1-sessionA", 7), 1, "older fast completion cannot clear newer slow requests")
	hardFailure := event("user1-sessionA", "failed", 8, false)
	hardFailure.Failed = true
	hardFailure.Degraded = true // Failure takes precedence even for a malformed event.
	observe(hardFailure)
	require.Len(t, avoid("user1-sessionA", 9), 1, "a hard failure is not a fast success")
	require.Equal(t, 1, slowCount(9), "timeouts and slow successes are separate")
	observe(event("user1-sessionA", "fast", 10, false))
	require.Len(t, avoid("user1-sessionA", 11), 1, "success must not release active avoidance")
	require.Equal(t, 1, slowCount(11), "fast completion does not erase account totals")
	observe(event("user1-sessionA", "slow3", 12, true))
	require.Len(t, avoid("user1-sessionA", 13), 1)
	oldSlow := event("user1-sessionA", "old-slow", 1, true)
	oldSlow.CompletedAt = base.Add(14 * time.Second)
	observe(oldSlow)
	require.Len(t, avoid("user1-sessionA", 15), 1)
	require.Equal(t, 1, slowCount(15))
	observe(event("user1-sessionB", "slow4", 16, true))
	require.Equal(t, 1, slowCount(17), "more sessions of one user cannot trip the account threshold")
	otherGeneration, err := c.ProviderRecentDegradations(ctx, 9, "new-policy", base.Add(17*time.Second), p.WindowSeconds)
	require.NoError(t, err)
	require.Zero(t, otherGeneration)
	require.Len(t, avoid("user1-sessionA", 303), 1, "slow requests can renew cooldown while still reaching the account")
	require.Zero(t, slowCount(317), "rolling window expires past evidence")
	require.Len(t, avoid("user1-sessionA", 317), 1, "rotation remains pending until an actual sticky handover")
}

func TestProviderSingleTimeoutKeepsRotationPendingWithoutExpiry(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	c := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	p := service.DefaultProviderAccountHealthPolicy()
	p.FailureThreshold = 5 // A timeout must not wait for ordinary failure counts.
	base := time.Now().UTC().Truncate(time.Millisecond)
	timeout := service.ProviderRequestHealthEvent{
		AccountID: 9, UserID: 6, Generation: "g1", Session: "user6-group27-sessionA", RequestID: "timeout",
		StartedAt: base, CompletedAt: base.Add(170 * time.Second), Failed: true, TimedOut: true, Policy: p,
	}
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, timeout))
	avoid := func(session string, seconds int) []service.ProviderSessionAvoidance {
		items, err := c.ProviderSessionAvoidances(ctx, session, base.Add(time.Duration(seconds)*time.Second))
		require.NoError(t, err)
		return items
	}
	require.Len(t, avoid(timeout.Session, 171), 1, "one timeout avoids this account immediately")
	for _, session := range []string{"user6-group27-sessionB", "user7-group27-sessionA", "user6-group28-sessionA"} {
		require.Empty(t, avoid(session, 171), "other conversations, users and groups remain independent")
	}
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, base.Add(171*time.Second), p.WindowSeconds), "one timeout remains one account failure")
	for _, tc := range []struct {
		request    string
		start, end int
		degraded   bool
	}{
		{"fast-next-request", 171, 180, false},
		{"older-parallel-success", -1, 181, false},
		{"slow-next-request", 182, 216, true},
	} {
		e := timeout
		e.RequestID, e.Failed, e.TimedOut, e.Degraded = tc.request, false, false, tc.degraded
		e.StartedAt, e.CompletedAt = base.Add(time.Duration(tc.start)*time.Second), base.Add(time.Duration(tc.end)*time.Second)
		require.NoError(t, c.ObserveProviderRequestHealth(ctx, e))
		require.Len(t, avoid(timeout.Session, tc.end+1), 1, "successful completions cannot clear the cooldown")
	}
	require.Len(t, avoid(timeout.Session, 469), 1, "cooldown lasts 300 seconds after the timeout completes")
	require.Len(t, avoid(timeout.Session, 471), 1, "time passing cannot consume a required account switch")
}

func TestProviderTimeoutOlderThanWindowStillAvoidsOnCompletion(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	c := &gatewayCache{rdb: rdb}
	ctx := context.Background()
	p := service.DefaultProviderAccountHealthPolicy()
	now := time.Now().UTC().Truncate(time.Millisecond)
	e := service.ProviderRequestHealthEvent{AccountID: 9, UserID: 1, Generation: "g1", Session: "s", RequestID: "long-timeout", StartedAt: now.Add(-6 * time.Minute), CompletedAt: now, Failed: true, TimedOut: true, Policy: p}
	require.NoError(t, c.ObserveProviderRequestHealth(ctx, e))
	items, err := c.ProviderSessionAvoidances(ctx, "s", now.Add(time.Second))
	require.NoError(t, err)
	require.Len(t, items, 1, "a long request must not age out before its timeout is observed")
	require.Equal(t, 1, mustRecentFailures(t, c, ctx, now.Add(time.Second), p.WindowSeconds))
}

func TestProviderDegradedThresholdsAreIndependentAndConfigurable(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		session, account, requests, avoid int
	}{
		{"custom session threshold waits", 3, 5, 2, 0},
		{"custom session threshold reached", 3, 5, 3, 1},
		{"account-only rule", 0, 5, 3, 0},
		{"session-only rule", 2, 0, 2, 1},
		{"both disabled", 0, 0, 3, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mr := miniredis.RunT(t)
			rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = rdb.Close() })
			c := &gatewayCache{rdb: rdb}
			p := service.DefaultProviderAccountHealthPolicy()
			p.DegradedThreshold, p.AccountDegradedThreshold = tc.session, tc.account
			ctx := context.Background()
			base := time.Now()
			for i := 0; i < tc.requests; i++ {
				at := base.Add(time.Duration(i) * time.Second)
				require.NoError(t, c.ObserveProviderRequestHealth(ctx, service.ProviderRequestHealthEvent{AccountID: 9, UserID: 1, Generation: "g1", Session: "s", RequestID: at.String(), StartedAt: at, CompletedAt: at, Degraded: true, Policy: p}))
			}
			items, err := c.ProviderSessionAvoidances(ctx, "s", base.Add(10*time.Second))
			require.NoError(t, err)
			require.Len(t, items, tc.avoid)
			n, err := c.ProviderRecentDegradations(ctx, 9, "g1", base.Add(10*time.Second), 300)
			require.NoError(t, err)
			if tc.session == 0 && tc.account == 0 {
				require.Zero(t, n)
			} else {
				require.Equal(t, 1, n, "the global lane counts distinct users")
			}
		})
	}
}
