//go:build unit

package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

type statisticsProviderRepo struct {
	Sub2APIProviderRepository
	ids []int64
}

func (r *statisticsProviderRepo) ListAll(context.Context, *Sub2APIProviderFilters) ([]*ent.Sub2APIProvider, error) {
	out := make([]*ent.Sub2APIProvider, 0, len(r.ids))
	for _, id := range r.ids {
		out = append(out, &ent.Sub2APIProvider{ID: id})
	}
	return out, nil
}

type statisticsBatchRepo struct {
	UsageLogRepository
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
	err     error
}

func (r *statisticsBatchRepo) GetProviderDailySnapshotsBatch(ctx context.Context, ids map[int64][]int64, _ time.Time) (map[int64]map[int64]ProviderDailySnapshot, error) {
	r.calls.Add(1)
	if r.started != nil {
		r.started <- struct{}{}
	}
	if r.release != nil {
		select {
		case <-r.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	out := map[int64]map[int64]ProviderDailySnapshot{}
	for providerID, accounts := range ids {
		out[providerID] = map[int64]ProviderDailySnapshot{}
		for _, accountID := range accounts {
			out[providerID][accountID] = ProviderDailySnapshot{AccountID: accountID, HasData: true, CostAvailable: true, TodayCostAvailable: true, MonthCostAvailable: true, TodayEstimatedCostAvailable: true, TodayRevenue: 10, TodayProfit: 4, MonthRevenue: 30, MonthProfit: 12, TotalRevenue: 50, CumulativeProfit: 20}
		}
	}
	return out, nil
}

func TestProviderStatisticsReadsNeverWaitForColdAggregation(t *testing.T) {
	usage := &statisticsBatchRepo{started: make(chan struct{}, 1), release: make(chan struct{})}
	svc := &Sub2APIProviderService{
		repo:        &statisticsProviderRepo{ids: []int64{7, 8}},
		accountRepo: &providerProfitAccountRepoStub{historical: []Account{{ID: 1, Name: "deleted history"}}},
		usageRepo:   usage,
	}
	// The aggregation is deliberately blocked. A read still completes and
	// reports pending statistics rather than inventing zero profit.
	rows, err := svc.GetCachedRemoteOverviews(context.Background(), []int64{7, 8})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Nil(t, rows[0].Profit)
	require.True(t, rows[0].LocalStatisticsRefreshing)
	<-usage.started
	for i := 0; i < 10; i++ {
		_, err := svc.GetCachedRemoteOverviews(context.Background(), []int64{7})
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), usage.calls.Load(), "overlapping readers share one aggregation")
	close(usage.release)
	require.Eventually(t, func() bool {
		svc.localStatistics.mu.Lock()
		defer svc.localStatistics.mu.Unlock()
		return !svc.localStatistics.refreshing
	}, time.Second, time.Millisecond)
	rows, err = svc.GetCachedRemoteOverviews(context.Background(), []int64{7, 8})
	require.NoError(t, err)
	for _, row := range rows {
		require.Equal(t, 20.0, row.Profit.CumulativeGrossProfit)
		require.Equal(t, 0.4, row.Profit.CumulativeGrossMargin)
		require.NotNil(t, row.LocalStatisticsUpdatedAt)
	}
	require.Equal(t, int32(1), usage.calls.Load(), "fresh snapshots are reused")
}

func TestProviderStatisticsKeepsCompleteSnapshotOnFailedRefresh(t *testing.T) {
	usage := &statisticsBatchRepo{}
	svc := &Sub2APIProviderService{repo: &statisticsProviderRepo{ids: []int64{7}}, accountRepo: &providerProfitAccountRepoStub{historical: []Account{{ID: 1}}}, usageRepo: usage}
	require.NoError(t, svc.RefreshLocalStatistics(context.Background()))
	svc.localStatistics.mu.Lock()
	svc.localStatistics.attemptedAt = time.Now().Add(-time.Minute)
	svc.localStatistics.mu.Unlock()
	usage.err = errors.New("database unavailable")
	require.Error(t, svc.RefreshLocalStatistics(context.Background()))
	rows, err := svc.GetCachedRemoteOverviews(context.Background(), []int64{7})
	require.NoError(t, err)
	require.Equal(t, 20.0, rows[0].Profit.CumulativeGrossProfit)
	require.NotNil(t, rows[0].LocalStatisticsError)
	require.NotNil(t, rows[0].LocalStatisticsUpdatedAt)
	// Today's numbers from yesterday must not survive the date boundary.
	svc.localStatistics.mu.Lock()
	old := svc.localStatistics.items[7]
	old.updatedAt = old.updatedAt.AddDate(0, 0, -1)
	svc.localStatistics.items[7] = old
	svc.localStatistics.mu.Unlock()
	rows, err = svc.GetCachedRemoteOverviews(context.Background(), []int64{7})
	require.NoError(t, err)
	require.Nil(t, rows[0].Profit)
	require.Nil(t, rows[0].LocalUsage)
}

func TestProviderRemoteTodayFreshnessUsesApplicationDate(t *testing.T) {
	originalZone := timezone.Name()
	require.NoError(t, timezone.Init("Asia/Shanghai"))
	t.Cleanup(func() { require.NoError(t, timezone.Init(originalZone)) })
	now := time.Date(2026, 12, 4, 0, 5, 0, 0, timezone.Location())
	for _, tc := range []struct {
		name    string
		sampled time.Time
		want    bool
	}{
		{"same local day despite prior UTC date", now.Add(-time.Minute).UTC(), true},
		{"yesterday before local midnight", now.Add(-6 * time.Minute), false},
		{"weeks old successful snapshot", now.AddDate(0, 0, -20), false},
		{"no successful snapshot", time.Time{}, false},
		{"future snapshot", now.Add(time.Minute), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := &Sub2APIProviderRemoteOverview{Available: true, SampledAt: tc.sampled}
			applyProviderRemoteFreshness(row, now)
			require.Equal(t, tc.want, row.RemoteTodayAvailable)
		})
	}
}

func TestProviderCachedOverviewRechecksRemoteDateWithoutChangingStoredSnapshot(t *testing.T) {
	original := &Sub2APIProviderRemoteOverview{
		ProviderID: 27, Available: true, SampledAt: time.Now().AddDate(0, 0, -20),
		RemoteTodayAvailable: true, Balance: 16.15825336,
		Usage: &Sub2APIProviderRemoteUsageStats{DashboardAvailable: true, TodayTokens: 119163, TodayActualCost: 0.016731394},
	}
	svc := &Sub2APIProviderService{remoteOverviewCache: &remoteOverviewCacheStub{items: map[int64]*Sub2APIProviderRemoteOverview{27: original}}}
	rows, err := svc.GetCachedRemoteOverviews(context.Background(), []int64{27})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.False(t, rows[0].RemoteTodayAvailable)
	require.Equal(t, original.Balance, rows[0].Balance)
	require.True(t, original.RemoteTodayAvailable, "read-time freshness must not mutate a shared snapshot")
}
