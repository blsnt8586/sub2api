//go:build unit

package service

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestRebuildDailyCostsUsesApplicationTimezoneAndMarksMissingCost(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PROFIT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PROFIT_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	require.NoError(t, timezone.Init("Asia/Shanghai"))
	t.Cleanup(func() { require.NoError(t, timezone.Init("UTC")) })
	_, err = db.ExecContext(ctx, `SET TIME ZONE 'UTC';
CREATE TEMP TABLE accounts(id bigint primary key, provider_id bigint);
CREATE TEMP TABLE usage_logs(
 account_id bigint, created_at timestamptz, duration_ms integer,
 input_tokens bigint, output_tokens bigint, cache_creation_tokens bigint, cache_read_tokens bigint,
 account_stats_cost numeric, total_cost numeric, account_rate_multiplier numeric,
 actual_cost numeric, request_id text, user_id bigint DEFAULT 1, api_key_id bigint DEFAULT 1
);
CREATE TEMP TABLE ops_error_logs(
 id bigint, account_id bigint, request_id text, created_at timestamptz,
 duration_ms integer, response_latency_ms integer, upstream_latency_ms integer,
 is_business_limited boolean, status_code integer, error_phase text, error_owner text,
 error_type text, upstream_status_code integer, network_error_type text, error_source text, user_id bigint DEFAULT 1, api_key_id bigint DEFAULT 1, client_request_id text
);
CREATE TEMP TABLE provider_account_daily_cost_snapshots(
 provider_id bigint, account_id bigint, stat_date date, request_count bigint,
 success_count bigint, error_count bigint, input_tokens bigint, output_tokens bigint,
 cache_tokens bigint, total_tokens bigint, estimated_upstream_cost numeric,
 local_revenue numeric, gross_profit numeric, base_cost numeric,
 base_cost_available boolean, avg_duration_ms numeric, p50_duration_ms numeric,
 p95_duration_ms numeric, multiplier_snapshot numeric, cost_source text,
 sampled_at timestamptz, updated_at timestamptz,
 PRIMARY KEY(provider_id,account_id,stat_date)
);
INSERT INTO accounts VALUES (11,7);
INSERT INTO provider_account_daily_cost_snapshots VALUES
 (7,11,'2026-11-08',2,2,0,20,4,0,20,3,5,2,3,true,100,100,100,1,'local_estimate',NOW(),NOW());
INSERT INTO usage_logs VALUES
 (11,'2026-11-09 01:00:00+08',100,10,2,0,0,4,NULL,1.5,10,'complete-cost'),
 (11,'2026-11-09 02:00:00+08',100,10,2,0,0,NULL,NULL,1,3,'missing-cost');`)
	require.NoError(t, err)

	start := time.Date(2026, 11, 8, 0, 0, 0, 0, timezone.Location())
	end := start.AddDate(0, 0, 3)
	svc := &Sub2APIProviderProbeService{db: db}
	require.NoError(t, svc.RebuildDailyCosts(ctx, 7, start, end))

	var statDate string
	var cost, revenue, profit float64
	var costAvailable bool
	var costSource string
	err = db.QueryRowContext(ctx, `SELECT stat_date::text,estimated_upstream_cost,local_revenue,gross_profit,base_cost_available,cost_source FROM provider_account_daily_cost_snapshots WHERE provider_id=7 AND account_id=11`).Scan(&statDate, &cost, &revenue, &profit, &costAvailable, &costSource)
	require.NoError(t, err)
	require.Equal(t, "2026-11-09", statDate, "snapshot date follows Asia/Shanghai despite the PostgreSQL session using UTC")
	require.Equal(t, 6.0, cost, "stored request multiplier is applied once to the saved base cost")
	require.Equal(t, 13.0, revenue, "customer charges stay separate from upstream cost")
	require.Equal(t, 4.0, profit, "partial numeric result is not considered available")
	require.False(t, costAvailable)
	require.Equal(t, "unavailable", costSource)
	var snapshotCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM provider_account_daily_cost_snapshots WHERE provider_id=7 AND account_id=11`).Scan(&snapshotCount))
	require.Equal(t, 1, snapshotCount, "old UTC-bucketed row is replaced by the correctly bucketed daily row")
	_, err = db.ExecContext(ctx, `DELETE FROM usage_logs`)
	require.NoError(t, err)
	require.NoError(t, svc.RebuildDailyCosts(ctx, 7, start, end))
	var persistedRevenue, persistedProfit float64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT local_revenue,gross_profit FROM provider_account_daily_cost_snapshots WHERE provider_id=7 AND account_id=11`).Scan(&persistedRevenue, &persistedProfit))
	require.Equal(t, 13.0, persistedRevenue, "rebuilding after request-log deletion must not erase a closed day's revenue")
	require.Equal(t, 4.0, persistedProfit, "rebuilding after request-log deletion must not erase a closed day's profit")
	// A billed partial stream is still a failed request. Keep its actual cost,
	// count it once, and never let its usage row erase the terminal failure.
	// Use a fresh snapshot for this case: closed-day snapshots intentionally
	// remain immutable when historical raw logs are later changed or deleted.
	_, err = db.ExecContext(ctx, `TRUNCATE provider_account_daily_cost_snapshots;
 INSERT INTO usage_logs VALUES
 (11,'2026-11-09 01:00:00+08',100,10,2,0,0,4,NULL,1.5,10,'client:partial');
 INSERT INTO ops_error_logs(id,account_id,request_id,client_request_id,created_at,status_code,error_phase,error_owner,error_type,upstream_status_code) VALUES
 (1,11,'gateway-partial','partial','2026-11-09 01:00:00+08',502,'upstream','provider','upstream_error',502);`)
	require.NoError(t, err)
	var correlated bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM usage_logs u,ops_error_logs o WHERE `+providerOpsUsageRequestMatchSQL+`)`).Scan(&correlated))
	require.True(t, correlated, "the partial usage row must match its terminal failure before rebuilding")
	require.NoError(t, svc.RebuildDailyCosts(ctx, 7, start, end))
	var requests, successes, failures int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT request_count,success_count,error_count,estimated_upstream_cost,local_revenue FROM provider_account_daily_cost_snapshots WHERE provider_id=7 AND account_id=11`).Scan(&requests, &successes, &failures, &cost, &revenue))
	require.Equal(t, 1, requests)
	require.Zero(t, successes)
	require.Equal(t, 1, failures)
	require.Equal(t, 6.0, cost)
	require.Equal(t, 10.0, revenue)
}
