package repository

import (
	"context"
	"sort"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *usageLogRepository) GetProviderDailySnapshots(ctx context.Context, providerID int64, accountIDs []int64, endTime time.Time) (map[int64]service.ProviderDailySnapshot, error) {
	batch, err := r.GetProviderDailySnapshotsBatch(ctx, map[int64][]int64{providerID: accountIDs}, endTime)
	if err != nil {
		return nil, err
	}
	if batch[providerID] == nil {
		return map[int64]service.ProviderDailySnapshot{}, nil
	}
	return batch[providerID], nil
}

// GetProviderDailySnapshotsBatch reads every requested provider in two queries.
// Aggregate raw history by local day BEFORE checking snapshot coverage: doing
// that check per request made the old read path repeatedly compare the same
// account/date pairs. Closed-day snapshots, including deleted-account history,
// remain authoritative. Recharge and wallet balances never enter this query.
func (r *usageLogRepository) GetProviderDailySnapshotsBatch(ctx context.Context, accountIDsByProvider map[int64][]int64, endTime time.Time) (map[int64]map[int64]service.ProviderDailySnapshot, error) {
	result := make(map[int64]map[int64]service.ProviderDailySnapshot, len(accountIDsByProvider))
	providers := make([]int64, 0, len(accountIDsByProvider))
	for id := range accountIDsByProvider {
		if id > 0 {
			providers = append(providers, id)
		}
	}
	sort.Slice(providers, func(i, j int) bool { return providers[i] < providers[j] })
	var providerIDs, accountIDs []int64
	for _, id := range providers {
		result[id] = make(map[int64]service.ProviderDailySnapshot)
		for _, accountID := range accountIDsByProvider[id] {
			if accountID <= 0 {
				continue
			}
			if _, exists := result[id][accountID]; exists {
				continue
			}
			result[id][accountID] = service.ProviderDailySnapshot{AccountID: accountID, CostAvailable: true, BaseCostAvailable: true, TodayCostAvailable: true, TodayEstimatedCostAvailable: true, MonthCostAvailable: true}
			providerIDs = append(providerIDs, id)
			accountIDs = append(accountIDs, accountID)
		}
	}
	if len(accountIDs) == 0 {
		return result, nil
	}
	if endTime.IsZero() {
		endTime = time.Now()
	}
	today := timezone.StartOfDay(endTime)
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	appTimezone := timezone.Name()
	if appTimezone == "" || appTimezone == "Local" {
		appTimezone = "Asia/Shanghai"
	}
	rows, err := r.sql.QueryContext(ctx, `
WITH requested AS (
    SELECT * FROM unnest($1::bigint[], $2::bigint[]) AS r(provider_id, account_id)
), raw_days AS MATERIALIZED (
    SELECT r.provider_id,u.account_id,(u.created_at AT TIME ZONE $5::text)::date AS stat_date,
           (u.created_at AT TIME ZONE current_setting('TIMEZONE'))::date AS legacy_date,
           COALESCE(SUM(u.input_tokens+u.output_tokens+u.cache_creation_tokens+u.cache_read_tokens),0) AS total_tokens,
           COALESCE(SUM(u.actual_cost),0) AS local_revenue,
           COALESCE(SUM(u.actual_cost-COALESCE(u.account_stats_cost,u.total_cost)*COALESCE(u.account_rate_multiplier,1)),0) AS gross_profit,
           BOOL_AND(u.actual_cost IS NOT NULL AND COALESCE(u.account_stats_cost,u.total_cost) IS NOT NULL AND COALESCE(u.account_stats_cost,u.total_cost)>=0 AND COALESCE(u.account_rate_multiplier,1)>=0) AS cost_available
      FROM usage_logs u
      JOIN accounts a ON a.id=u.account_id
      JOIN requested r ON r.account_id=u.account_id AND r.provider_id=a.provider_id
     WHERE u.created_at < $3 AND u.created_at < $7
     GROUP BY r.provider_id,u.account_id,stat_date,legacy_date
), historical AS (
    SELECT s.provider_id,s.account_id,s.stat_date,s.total_tokens,s.local_revenue,s.gross_profit,
           (COALESCE(s.cost_source,'local_estimate') <> 'unavailable' AND s.local_revenue IS NOT NULL AND s.estimated_upstream_cost IS NOT NULL AND s.estimated_upstream_cost >= 0 AND s.gross_profit IS NOT NULL) AS cost_available
      FROM provider_account_daily_cost_snapshots s
      JOIN requested r ON r.provider_id=s.provider_id AND r.account_id=s.account_id
     WHERE s.stat_date < $4::date
    UNION ALL
    SELECT d.provider_id,d.account_id,d.stat_date,d.total_tokens,d.local_revenue,d.gross_profit,d.cost_available
      FROM raw_days d
     WHERE NOT EXISTS (
         SELECT 1 FROM provider_account_daily_cost_snapshots s
          WHERE s.provider_id=d.provider_id AND s.account_id=d.account_id
            AND s.stat_date IN (d.stat_date,d.legacy_date)
     )
)
SELECT h.provider_id,h.account_id,
       COALESCE(SUM(h.total_tokens),0),
       COALESCE(SUM(h.local_revenue) FILTER (WHERE h.stat_date >= $6::date),0),
       COALESCE(SUM(h.local_revenue),0),
       COALESCE(SUM(h.gross_profit) FILTER (WHERE h.stat_date >= $6::date),0),
       COALESCE(SUM(h.gross_profit),0),
       BOOL_AND(h.cost_available),
       COALESCE(BOOL_AND(h.cost_available) FILTER (WHERE h.stat_date >= $6::date),TRUE)
  FROM historical h
 GROUP BY h.provider_id,h.account_id`, pq.Array(providerIDs), pq.Array(accountIDs), endTime, today.Format("2006-01-02"), appTimezone, monthStart.Format("2006-01-02"), today)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var providerID int64
		var item service.ProviderDailySnapshot
		if err := rows.Scan(&providerID, &item.AccountID, &item.TotalTokens, &item.MonthRevenue, &item.TotalRevenue, &item.MonthProfit, &item.CumulativeProfit, &item.CostAvailable, &item.MonthCostAvailable); err != nil {
			_ = rows.Close()
			return nil, err
		}
		item.HasData = true
		item.BaseCostAvailable = item.CostAvailable
		item.TodayCostAvailable = true
		item.TodayEstimatedCostAvailable = true
		result[providerID][item.AccountID] = item
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	rows, err = r.sql.QueryContext(ctx, `
WITH requested AS (
    SELECT * FROM unnest($1::bigint[], $2::bigint[]) AS r(provider_id, account_id)
)
SELECT r.provider_id,u.account_id,
       COALESCE(SUM(u.input_tokens+u.output_tokens+u.cache_creation_tokens+u.cache_read_tokens),0),
       COALESCE(SUM(u.actual_cost),0),
       COALESCE(SUM(u.actual_cost-COALESCE(u.account_stats_cost,u.total_cost)*COALESCE(u.account_rate_multiplier,1)),0),
       BOOL_AND(u.actual_cost IS NOT NULL AND COALESCE(u.account_stats_cost,u.total_cost) IS NOT NULL AND COALESCE(u.account_stats_cost,u.total_cost)>=0 AND COALESCE(u.account_rate_multiplier,1)>=0)
  FROM usage_logs u
  JOIN accounts a ON a.id=u.account_id
  JOIN requested r ON r.account_id=u.account_id AND r.provider_id=a.provider_id
 WHERE u.created_at >= $3 AND u.created_at < $4
 GROUP BY r.provider_id,u.account_id`, pq.Array(providerIDs), pq.Array(accountIDs), today, endTime)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var providerID int64
		var item service.ProviderDailySnapshot
		var available bool
		if err := rows.Scan(&providerID, &item.AccountID, &item.TodayTokens, &item.TodayRevenue, &item.TodayProfit, &available); err != nil {
			return nil, err
		}
		item.HasData = true
		item.BaseCostAvailable = true
		item.TodayEstimatedUpstreamCost = item.TodayRevenue - item.TodayProfit
		item.TodayEstimatedCostAvailable = available
		item.MonthRevenue = item.TodayRevenue
		item.TotalRevenue = item.TodayRevenue
		item.MonthProfit = item.TodayProfit
		item.CumulativeProfit = item.TodayProfit
		item.TotalTokens = item.TodayTokens
		result[providerID][item.AccountID] = mergeProviderDailySnapshot(result[providerID][item.AccountID], item, available)
	}
	return result, rows.Err()
}
