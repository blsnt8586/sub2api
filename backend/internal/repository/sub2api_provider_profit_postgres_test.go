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

func TestProviderLocalUsageSeparatesCustomerChargeAndUpstreamCost(t *testing.T) {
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
	_, err = conn.ExecContext(ctx, `SET TIME ZONE 'UTC'`)
	require.NoError(t, err)
	require.NoError(t, timezone.Init("Asia/Shanghai"))
	t.Cleanup(func() { require.NoError(t, timezone.Init("UTC")) })
	today := timezone.Today()
	_, err = conn.ExecContext(ctx, `CREATE TEMP TABLE usage_logs(
	 account_id bigint, created_at timestamptz, input_tokens bigint, output_tokens bigint,
	 cache_creation_tokens bigint, cache_read_tokens bigint, actual_cost numeric,
	 account_stats_cost numeric, total_cost numeric, account_rate_multiplier numeric, duration_ms integer
	);`)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `INSERT INTO usage_logs VALUES (11,$1,10,2,0,0,10,NULL,5,1.2,100)`, today.Add(time.Hour))
	require.NoError(t, err)

	repo := &usageLogRepository{sql: conn}
	got, err := repo.GetProviderLocalUsage(ctx, []int64{11}, time.Time{}, today.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, 10.0, got.TodayActualCost, "actual_cost is customer charge and stays separate")
	require.Equal(t, 6.0, got.TodayEstimatedUpstreamCost, "upstream estimate uses request cost times its saved multiplier")
	require.True(t, got.TodayEstimatedCostAvailable)
}

func TestProviderProfitAccountListIncludesSoftDeletedAccounts(t *testing.T) {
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
	_, err = conn.ExecContext(ctx, `CREATE TEMP TABLE accounts(
 id bigint primary key, name text, platform text, status text, extra jsonb,
 provider_id bigint, provider_api_key_id bigint, remote_group_id bigint, remote_group_name text,
 remote_group_multiplier numeric, remote_group_synced_at timestamptz,
 sub2api_optimize_enabled boolean, sub2api_min_multiplier numeric, sub2api_max_multiplier numeric,
 sub2api_test_model text, sub2api_optimize_group_id bigint, deleted_at timestamptz
);
INSERT INTO accounts(id,name,platform,status,extra,provider_id,deleted_at) VALUES
 (11,'active','openai','active','{}',7,NULL),
 (12,'deleted','openai','disabled','{}',7,NOW());`)
	require.NoError(t, err)

	repo := &sub2APIAccountRepository{sql: conn}
	active, err := repo.ListByProviderID(ctx, 7)
	require.NoError(t, err)
	require.Len(t, active, 1)
	require.Equal(t, int64(11), active[0].ID)

	history, err := repo.ListByProviderIDForProfit(ctx, 7)
	require.NoError(t, err)
	require.Len(t, history, 2)
	require.Equal(t, []int64{11, 12}, []int64{history[0].ID, history[1].ID})
}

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
	_, err = conn.ExecContext(ctx, `SET TIME ZONE 'UTC'`)
	require.NoError(t, err)
	require.NoError(t, timezone.Init("Asia/Shanghai"))
	t.Cleanup(func() { require.NoError(t, timezone.Init("UTC")) })
	_, err = conn.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key, provider_id bigint, remote_group_multiplier numeric);
 CREATE TEMP TABLE usage_logs(account_id bigint, input_tokens bigint, output_tokens bigint, cache_creation_tokens bigint, cache_read_tokens bigint, total_cost numeric, actual_cost numeric, account_stats_cost numeric, account_rate_multiplier numeric, created_at timestamptz);
 CREATE TEMP TABLE provider_account_daily_cost_snapshots(provider_id bigint, account_id bigint, stat_date date, total_tokens bigint, local_revenue numeric, estimated_upstream_cost numeric, base_cost numeric, base_cost_available boolean, cost_source text, gross_profit numeric);
 INSERT INTO accounts VALUES (11,7,NULL),(12,7,99),(13,7,NULL);`)
	require.NoError(t, err)
	today := time.Date(2026, 11, 9, 0, 0, 0, 0, timezone.Location())
	_, err = conn.ExecContext(ctx, `INSERT INTO provider_account_daily_cost_snapshots VALUES
 (7,11,'2026-11-08',100,10,5,0,true,'local_estimate',5),
 (7,11,'2026-11-09',10,2,0.5,5,true,'local_estimate',1.5),
 (7,12,'2026-10-09',100,10,NULL,0,false,'local_estimate',NULL);`)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `INSERT INTO usage_logs VALUES
 (11,8,2,0,0,5,2,NULL,0.2,$1),
 (11,8,2,0,0,5,2,NULL,0.2,$2),
 (11,80,20,0,0,50,10,NULL,0.1,$3),
 (13,8,2,0,0,5,2,NULL,0.1,$3);`, today.Add(time.Hour), today.Add(90*time.Minute), today.Add(-time.Hour))
	require.NoError(t, err)
	repo := &usageLogRepository{sql: conn}
	got, err := repo.GetProviderDailySnapshots(ctx, 7, []int64{11, 12, 13, 14}, today.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, int64(120), got[11].TotalTokens, "today snapshot and closed-day raw logs must not be counted twice")
	require.Equal(t, int64(20), got[11].TodayTokens)
	require.Equal(t, 14.0, got[11].TotalRevenue)
	require.InDelta(t, 2.0, got[11].TodayProfit, 1e-9)
	require.InDelta(t, 2.0, got[11].TodayEstimatedUpstreamCost, 1e-9)
	require.True(t, got[11].TodayEstimatedCostAvailable)
	require.InDelta(t, 7.0, got[11].CumulativeProfit, 1e-9)
	require.InDelta(t, 7.0, got[11].MonthProfit, 1e-9)
	require.True(t, got[11].CostAvailable, "legacy base cost is unnecessary when persisted cost exists")
	require.True(t, got[11].TodayCostAvailable)
	require.False(t, got[12].CostAvailable, "missing old cost does not become zero")
	require.True(t, got[12].MonthCostAvailable, "missing prior-month cost does not hide this month")
	require.True(t, got[12].TodayCostAvailable)
	require.True(t, got[13].HasData, "historical raw request data must select the durable-reader path")
	require.Equal(t, 2.0, got[13].TotalRevenue, "historical raw requests without a daily snapshot remain included")
	require.InDelta(t, 1.5, got[13].CumulativeProfit, 1e-9)
	require.True(t, got[14].CostAvailable, "an unused account does not hide other accounts' profit")
	_, err = conn.ExecContext(ctx, `INSERT INTO provider_account_daily_cost_snapshots VALUES
 (7,13,'2026-11-08',10,2,0.5,5,true,'local_estimate',1.5);`)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `DELETE FROM usage_logs WHERE created_at<$1`, today)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `UPDATE accounts SET remote_group_multiplier=99`)
	require.NoError(t, err)
	after, err := repo.GetProviderDailySnapshots(ctx, 7, []int64{11, 12, 13, 14}, today.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, got, after, "pruning closed-day requests and changing rates must preserve aggregates")
}

func TestProviderDailySnapshotsBatchSumsDailyProfitAcrossProviders(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PROFIT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PROFIT_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	conn, err := db.Conn(context.Background())
	require.NoError(t, err)
	defer conn.Close()
	ctx := context.Background()
	require.NoError(t, timezone.Init("Asia/Shanghai"))
	t.Cleanup(func() { require.NoError(t, timezone.Init("UTC")) })
	_, err = conn.ExecContext(ctx, `SET TIME ZONE 'UTC';
CREATE TEMP TABLE accounts(id bigint primary key,provider_id bigint,deleted_at timestamptz);
CREATE TEMP TABLE usage_logs(account_id bigint,created_at timestamptz,input_tokens bigint DEFAULT 1,output_tokens bigint DEFAULT 1,cache_creation_tokens bigint DEFAULT 0,cache_read_tokens bigint DEFAULT 0,actual_cost numeric,total_cost numeric,account_stats_cost numeric,account_rate_multiplier numeric);
CREATE TEMP TABLE provider_account_daily_cost_snapshots(provider_id bigint,account_id bigint,stat_date date,total_tokens bigint,local_revenue numeric,estimated_upstream_cost numeric,gross_profit numeric,cost_source text);
INSERT INTO accounts VALUES (11,7,NOW()),(21,8,NULL);
INSERT INTO provider_account_daily_cost_snapshots VALUES
 (7,11,'2026-11-09',20,30,10,19.99,'local_estimate');
INSERT INTO usage_logs(account_id,created_at,actual_cost,total_cost,account_rate_multiplier) VALUES
 (11,'2026-09-29 12:00:00+08',15.72,183.80,1),
 (11,'2026-11-09 12:00:00+08',999,0,1),
 (11,'2026-11-10 01:00:00+08',10,20,0.25),
 (21,'2026-11-10 01:00:00+08',8,20,0.2);`)
	require.NoError(t, err)
	end := time.Date(2026, 11, 10, 2, 0, 0, 0, timezone.Location())
	repo := &usageLogRepository{sql: conn}
	batch, err := repo.GetProviderDailySnapshotsBatch(ctx, map[int64][]int64{7: {11, 11}, 8: {21}}, end)
	require.NoError(t, err)
	require.InDelta(t, -168.08+19.99+5, batch[7][11].CumulativeProfit, 1e-9,
		"sum settled daily profits plus uncovered historical days and today, including deleted accounts")
	require.InDelta(t, 19.99+5, batch[7][11].MonthProfit, 1e-9)
	require.Equal(t, 5.0, batch[7][11].TodayProfit)
	require.Equal(t, 4.0, batch[8][21].CumulativeProfit, "providers must not share each other's requests")
	require.True(t, batch[7][11].CostAvailable)
	_, err = conn.ExecContext(ctx, `DELETE FROM usage_logs WHERE created_at >= '2026-11-09 00:00:00+08' AND created_at < '2026-11-10 00:00:00+08'`)
	require.NoError(t, err)
	after, err := repo.GetProviderDailySnapshotsBatch(ctx, map[int64][]int64{7: {11}, 8: {21}}, end)
	require.NoError(t, err)
	require.Equal(t, batch, after, "pruning requests already settled in daily snapshots preserves profit")
}
