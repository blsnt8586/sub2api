//go:build unit

package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestProviderCacheRawUsagePostgresIsOptInAndDeduplicated(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PROFIT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PROFIT_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key,provider_id bigint,deleted_at timestamptz);
 CREATE TEMP TABLE provider_account_hybrid_health(account_id bigint primary key,policy jsonb);
 CREATE TEMP TABLE provider_cache_usage_samples(id bigserial,provider_id bigint,account_id bigint,api_key_id bigint,request_id text,binding text,session_hash text,model text,input_tokens bigint,cache_read_tokens bigint,created_at timestamptz,requested_model text,started_at timestamptz,UNIQUE(request_id,api_key_id));
 INSERT INTO accounts VALUES(10,1,NULL);INSERT INTO provider_account_hybrid_health VALUES(10,'{}');`)
	require.NoError(t, err)
	repo := &usageLogRepository{sql: db}
	session := "same-session"
	model := "gpt-6.1-sol"
	durationMs := 8000
	u := &service.UsageLog{AccountID: 10, APIKeyID: 3, UserID: 2, SessionID: &session, RequestID: "logical-1", Model: model, RequestedModel: model, CreatedAt: time.Now().UTC().Truncate(time.Microsecond), DurationMs: &durationMs, InputTokens: 0, CacheReadTokens: 100000,
		ProviderRawCacheUsage: &service.ProviderRawCacheUsage{ProviderID: 1, Binding: "binding", InputTokens: 100000, CacheReadTokens: 30000}}
	require.NoError(t, repo.RecordProviderRawCacheUsage(ctx, u))
	var n int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM provider_cache_usage_samples`).Scan(&n))
	require.Zero(t, n, "old/disabled policies never collect evidence")
	_, err = db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET policy='{"cache_protection":{"enabled":true}}'`)
	require.NoError(t, err)
	require.NoError(t, repo.RecordProviderRawCacheUsage(ctx, u))
	require.NoError(t, repo.RecordProviderRawCacheUsage(ctx, u))
	var input, read int64
	var hashed string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*),max(input_tokens),max(cache_read_tokens),max(session_hash) FROM provider_cache_usage_samples`).Scan(&n, &input, &read, &hashed))
	require.Equal(t, 1, n)
	require.Equal(t, int64(100000), input)
	require.Equal(t, int64(30000), read, "raw cache usage is separate from synthetic 100 percent cache billing")
	require.NotEqual(t, session, hashed)
	require.Equal(t, 100000, u.CacheReadTokens, "billing fields remain untouched")
	var startedAt time.Time
	require.NoError(t, db.QueryRowContext(ctx, `SELECT started_at FROM provider_cache_usage_samples`).Scan(&startedAt))
	require.True(t, u.CreatedAt.Add(-8*time.Second).Equal(startedAt), "request timing is separate from completion time")
	u.RequestID = "no-duration"
	u.DurationMs = nil
	require.NoError(t, repo.RecordProviderRawCacheUsage(ctx, u))
	u.DurationMs = &durationMs
	u.SessionID = nil
	u.RequestID = "logical-2"
	require.NoError(t, repo.RecordProviderRawCacheUsage(ctx, u))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM provider_cache_usage_samples`).Scan(&n))
	require.Equal(t, 1, n)
}
