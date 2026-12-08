package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const providerLocalStatisticsRefreshInterval = 30 * time.Second

// A failed collection preserves the last successful asset snapshot, possibly
// for weeks. Its "today" fields must not be displayed under today's date.
// Derive freshness at read time in the application's timezone, including for
// snapshots written before this field existed; never change the shared cache.
func applyProviderRemoteFreshness(overview *Sub2APIProviderRemoteOverview, now time.Time) {
	overview.RemoteTodayAvailable = overview.Available && !overview.SampledAt.IsZero() &&
		!overview.SampledAt.After(now) && timezone.StartOfDay(overview.SampledAt).Equal(timezone.StartOfDay(now))
}

type providerLocalStatistics struct {
	profit    *Sub2APIProviderProfitSummary
	usage     *Sub2APIProviderRemoteUsageStats
	updatedAt time.Time
}

type providerLocalStatisticsCache struct {
	mu          sync.Mutex
	items       map[int64]providerLocalStatistics
	refreshing  bool
	attemptedAt time.Time
	err         string
}

// RefreshLocalStatistics precomputes a complete local projection. The existing
// background runner calls it independently of page visits. Readers never wait
// for this work, and a failed refresh retains the last complete projection.
func (s *Sub2APIProviderService) RefreshLocalStatistics(ctx context.Context) error {
	return s.refreshLocalStatistics(ctx, false)
}

func (s *Sub2APIProviderService) refreshLocalStatistics(ctx context.Context, async bool) error {
	if s == nil || s.repo == nil || s.accountRepo == nil || s.usageRepo == nil {
		return nil
	}
	now := time.Now().UTC()
	cache := &s.localStatistics
	cache.mu.Lock()
	if cache.refreshing || (!cache.attemptedAt.IsZero() && now.Sub(cache.attemptedAt) < providerLocalStatisticsRefreshInterval && timezone.StartOfDay(now).Equal(timezone.StartOfDay(cache.attemptedAt))) {
		cache.mu.Unlock()
		return nil
	}
	cache.refreshing, cache.attemptedAt = true, now
	cache.mu.Unlock()
	work := func(ctx context.Context) error {
		items, err := s.collectLocalStatistics(ctx, now)
		cache.mu.Lock()
		defer cache.mu.Unlock()
		cache.refreshing = false
		if err != nil {
			cache.err = "local statistics refresh failed"
			return err
		}
		cache.items, cache.err = items, ""
		return nil
	}
	if async {
		go func() {
			refreshCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_ = work(refreshCtx)
		}()
		return nil
	}
	return work(ctx)
}

func (s *Sub2APIProviderService) collectLocalStatistics(ctx context.Context, now time.Time) (map[int64]providerLocalStatistics, error) {
	providers, err := s.repo.ListAll(ctx, &Sub2APIProviderFilters{})
	if err != nil {
		return nil, err
	}
	accounts := make(map[int64][]Account, len(providers))
	accountIDs := make(map[int64][]int64, len(providers))
	for _, provider := range providers {
		linked, err := listProviderAccountsForProfit(ctx, s.accountRepo, provider.ID)
		if err != nil {
			return nil, fmt.Errorf("read provider %d profit accounts: %w", provider.ID, err)
		}
		accounts[provider.ID] = linked
		accountIDs[provider.ID] = []int64{}
		for _, account := range linked {
			accountIDs[provider.ID] = append(accountIDs[provider.ID], account.ID)
		}
	}
	items := make(map[int64]providerLocalStatistics, len(providers))
	if reader, ok := s.usageRepo.(ProviderDailySnapshotBatchReader); ok {
		snapshots, err := reader.GetProviderDailySnapshotsBatch(ctx, accountIDs, now)
		if err != nil {
			return nil, err
		}
		for id, linked := range accounts {
			items[id] = providerLocalStatistics{profit: providerDailyProfitSnapshot(linked, snapshots[id], now), usage: providerDailyUsageSnapshot(snapshots[id]), updatedAt: now}
		}
		return items, nil
	}
	// Narrow optional readers keep previews/test repositories usable. Production
	// implements the batch reader, so all providers share the same two queries.
	for id, linked := range accounts {
		if reader, ok := s.usageRepo.(ProviderDailySnapshotReader); ok {
			snapshots, err := reader.GetProviderDailySnapshots(ctx, id, accountIDs[id], now)
			if err != nil {
				return nil, err
			}
			items[id] = providerLocalStatistics{profit: providerDailyProfitSnapshot(linked, snapshots, now), usage: providerDailyUsageSnapshot(snapshots), updatedAt: now}
		} else {
			profit := collectProviderProfitSnapshot(ctx, linked, s.usageRepo, now)
			if profit.Error != nil {
				return nil, fmt.Errorf("provider %d profit aggregation failed", id)
			}
			var usage *Sub2APIProviderRemoteUsageStats
			if reader, ok := s.usageRepo.(ProviderLocalUsageReader); ok {
				local, err := reader.GetProviderLocalUsage(ctx, accountIDs[id], time.Time{}, now)
				if err != nil {
					return nil, err
				}
				usage = localUsageSnapshot(local)
			}
			items[id] = providerLocalStatistics{profit: profit, usage: usage, updatedAt: now}
		}
	}
	return items, nil
}

func (s *Sub2APIProviderService) applyCachedLocalStatistics(overview *Sub2APIProviderRemoteOverview) {
	cache := &s.localStatistics
	cache.mu.Lock()
	defer cache.mu.Unlock()
	item, exists := cache.items[overview.ProviderID]
	overview.LocalStatisticsUpdatedAt, overview.LocalStatisticsError = nil, nil
	// A prior day's "today" must never appear as the current day's value.
	if exists && timezone.StartOfDay(item.updatedAt).Equal(timezone.StartOfDay(time.Now())) {
		overview.Profit, overview.LocalUsage = item.profit, item.usage
		overview.LocalStatisticsUpdatedAt = &item.updatedAt
	} else {
		overview.Profit, overview.LocalUsage = nil, nil
	}
	overview.LocalStatisticsRefreshing = cache.refreshing
	if cache.err != "" {
		message := cache.err
		overview.LocalStatisticsError = &message
	}
}
