//go:build unit

package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

// Temporary tables on a dedicated connection shadow the application tables.
// No account, credential or request in the local preview database is modified.
func TestProviderLocalProfitPostgresPeriodsAndMultiplier(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PROFIT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PROFIT_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key, remote_group_multiplier numeric);
 CREATE TEMP TABLE usage_logs(account_id bigint, total_cost numeric, actual_cost numeric, account_stats_cost numeric, account_rate_multiplier numeric, created_at timestamptz);
 INSERT INTO accounts VALUES (1,0.1),(2,NULL),(3,0),(4,0.2),(5,NULL);`)
	require.NoError(t, err)
	end := time.Date(2026, 11, 3, 12, 0, 0, 0, timezone.Location())
	insert := func(account int, base, revenue float64, stats any, at time.Time) {
		rate := 0.1
		if account == 3 {
			rate = 0
		}
		if account == 4 {
			rate = 0.2
		}
		_, err := conn.ExecContext(ctx, `INSERT INTO usage_logs VALUES($1,$2,$3,$4,$6,$5)`, account, base, revenue, stats, at, rate)
		require.NoError(t, err)
	}
	// Local sale rate 0.2, upstream 0.1 => 10*(0.2-0.1) = 1.
	insert(1, 10, 2, nil, end.Add(-time.Hour))
	// Special account pricing and the request-time multiplier are honored.
	insert(1, 10, 1, 5.0, end.AddDate(0, 0, -1))
	insert(1, 10, 0.5, nil, end.AddDate(0, -1, 0)) // Historical loss -0.5.
	insert(1, 100, 100, nil, end.Add(time.Hour))   // Future logs excluded.
	insert(2, 10, 2, nil, end.Add(-time.Hour))
	_, err = conn.ExecContext(ctx, `UPDATE usage_logs SET total_cost=NULL WHERE account_id=2`)
	require.NoError(t, err)                    // An actually missing historical cost stays unavailable.
	insert(3, 10, 2, nil, end.Add(-time.Hour)) // Explicit free upstream: profit 2.
	insert(4, 10, 0, nil, end.Add(-time.Hour)) // Free customer still incurs a loss.
	repo := &usageLogRepository{sql: conn}
	got, err := repo.GetProviderAccountLocalProfit(ctx, []int64{1, 2, 3, 4, 5, 1, -1}, end)
	require.NoError(t, err)
	require.Len(t, got, 5)
	require.True(t, got[1].CostAvailable)
	require.Equal(t, 2.0, got[1].TodayRevenue)
	require.InDelta(t, 1.0, got[1].TodayProfit, 1e-9)
	require.InDelta(t, 1.5, got[1].MonthProfit, 1e-9)
	require.InDelta(t, 1.0, got[1].CumulativeProfit, 1e-9)
	require.Equal(t, 3.5, got[1].CumulativeRevenue)
	require.False(t, got[2].CostAvailable)
	require.True(t, got[3].CostAvailable)
	require.Equal(t, 2.0, got[3].TodayProfit)
	require.Equal(t, -2.0, got[4].TodayProfit)
	require.True(t, got[5].CostAvailable) // No requests means zero, no assumed cost.
	require.Zero(t, got[5].CumulativeProfit)
	_, err = conn.ExecContext(ctx, `UPDATE accounts SET remote_group_multiplier=99`)
	require.NoError(t, err)
	after, err := repo.GetProviderAccountLocalProfit(ctx, []int64{1}, end)
	require.NoError(t, err)
	require.Equal(t, got[1], after[1], "current rates must not reprice past requests")
	// A missing legacy multiplier has the established 1x meaning.
	_, err = conn.ExecContext(ctx, `INSERT INTO usage_logs VALUES(6,10,12,NULL,NULL,$1),(7,NULL,1,NULL,0.1,$2)`, end.Add(-time.Hour), end.AddDate(0, -1, 0))
	require.NoError(t, err)
	more, err := repo.GetProviderAccountLocalProfit(ctx, []int64{6, 7}, end)
	require.NoError(t, err)
	require.Equal(t, 2.0, more[6].TodayProfit)
	require.True(t, more[6].CostAvailable)
	require.False(t, more[7].CostAvailable)
	require.True(t, more[7].TodayCostAvailable)
	require.True(t, more[7].MonthCostAvailable)
}

func TestProviderDailySnapshotsPreserveClosedDayMetrics(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PROFIT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PROFIT_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key, provider_id bigint, remote_group_multiplier numeric);
 CREATE TEMP TABLE usage_logs(account_id bigint, input_tokens bigint, output_tokens bigint, cache_creation_tokens bigint, cache_read_tokens bigint, total_cost numeric, actual_cost numeric, account_stats_cost numeric, account_rate_multiplier numeric, created_at timestamptz);
 CREATE TEMP TABLE provider_account_daily_cost_snapshots(provider_id bigint, account_id bigint, stat_date date, total_tokens bigint, local_revenue numeric, estimated_upstream_cost numeric, base_cost numeric, base_cost_available boolean);
 INSERT INTO accounts VALUES (11,7,NULL),(12,7,99),(13,7,NULL);`)
	require.NoError(t, err)
	today := time.Date(2026, 11, 9, 0, 0, 0, 0, timezone.Location())
	_, err = conn.ExecContext(ctx, `INSERT INTO provider_account_daily_cost_snapshots VALUES
 (7,11,'2026-11-08',100,10,5,0,false),
 (7,11,'2026-11-09',10,2,0.5,5,true),
 (7,12,'2026-10-09',100,10,NULL,0,false);`)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `INSERT INTO usage_logs VALUES
 (11,8,2,0,0,5,2,NULL,0.1,$1),
 (11,8,2,0,0,5,2,NULL,0.3,$2),
 (11,80,20,0,0,50,10,NULL,0.1,$3),
 (13,8,2,0,0,5,2,NULL,0.1,$1);`, today.Add(time.Hour), today.Add(90*time.Minute), today.Add(-time.Hour))
	require.NoError(t, err)
	repo := &usageLogRepository{sql: conn}
	got, err := repo.GetProviderDailySnapshots(ctx, 7, []int64{11, 12, 13, 14}, today.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, int64(120), got[11].TotalTokens, "today snapshot and closed-day raw logs must not be counted twice")
	require.Equal(t, int64(20), got[11].TodayTokens)
	require.Equal(t, 14.0, got[11].TotalRevenue)
	require.InDelta(t, 2.0, got[11].TodayProfit, 1e-9)
	require.InDelta(t, 7.0, got[11].CumulativeProfit, 1e-9)
	require.InDelta(t, 7.0, got[11].MonthProfit, 1e-9)
	require.True(t, got[11].CostAvailable, "legacy base cost is unnecessary when persisted cost exists")
	require.True(t, got[11].TodayCostAvailable)
	require.False(t, got[12].CostAvailable, "missing old cost does not become zero")
	require.True(t, got[12].MonthCostAvailable, "missing prior-month cost does not hide this month")
	require.True(t, got[12].TodayCostAvailable)
	require.True(t, got[13].HasData, "current-day-only data must select the durable-reader path")
	require.True(t, got[14].CostAvailable, "an unused account does not hide other accounts' profit")
	_, err = conn.ExecContext(ctx, `DELETE FROM usage_logs WHERE created_at<$1`, today)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `UPDATE accounts SET remote_group_multiplier=99`)
	require.NoError(t, err)
	after, err := repo.GetProviderDailySnapshots(ctx, 7, []int64{11, 12, 13, 14}, today.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, got, after, "pruning closed-day requests and changing rates must preserve aggregates")
}
