//go:build unit

package service

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestAdminQualityGradeRequiresEnoughEvidence(t *testing.T) {
	tests := []struct {
		name          string
		score         AdminQualityScore
		wantStability *int
		wantSpeed     *int
		wantCombined  *int
	}{
		{
			name:  "below request threshold",
			score: AdminQualityScore{Requests: 29, FirstSamples: 30, FirstP95MS: qualityIntPtr(1000)},
		},
		{
			name:          "stability only when ttft samples are insufficient",
			score:         AdminQualityScore{Requests: 30, Failures: 6, FirstSamples: 29, FirstP95MS: qualityIntPtr(1000)},
			wantStability: qualityIntPtr(0),
		},
		{
			name:          "perfect sample",
			score:         AdminQualityScore{Requests: 30, FirstSamples: 30, FirstP95MS: qualityIntPtr(5000)},
			wantStability: qualityIntPtr(100), wantSpeed: qualityIntPtr(100), wantCombined: qualityIntPtr(100),
		},
		{
			name:          "failure and speed floor",
			score:         AdminQualityScore{Requests: 30, Failures: 6, FirstSamples: 30, FirstP95MS: qualityIntPtr(30000)},
			wantStability: qualityIntPtr(0), wantSpeed: qualityIntPtr(0), wantCombined: qualityIntPtr(0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.score.grade()
			require.Equal(t, tt.wantStability, tt.score.Stability)
			require.Equal(t, tt.wantSpeed, tt.score.Speed)
			require.Equal(t, tt.wantCombined, tt.score.Score)
		})
	}
}

func TestAdminQualityDeduplicatesProviderFailover(t *testing.T) {
	dsn := os.Getenv("PROVIDER_QUALITY_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_QUALITY_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)

	_, err = db.ExecContext(context.Background(), `
CREATE TEMP TABLE accounts(
 id bigint primary key, name text, provider_id bigint, provider_api_key_id bigint,
 remote_group_id bigint, extra jsonb, deleted_at timestamptz
);
CREATE TEMP TABLE sub2api_provider_probe_targets(account_id bigint, provider_id bigint, route_changed_at timestamptz);
CREATE TEMP TABLE usage_logs(
 id bigserial primary key, account_id bigint, request_id text, created_at timestamptz,
 stream boolean, first_token_ms integer
);
CREATE TEMP TABLE ops_error_logs(
 id bigserial primary key, account_id bigint, request_id text, created_at timestamptz,
 is_business_limited boolean, status_code integer, error_phase text, error_owner text,
 error_type text, upstream_status_code integer, network_error_type text, error_source text
);
CREATE TEMP TABLE provider_cache_usage_samples(
 id bigserial primary key, account_id bigint, binding text, created_at timestamptz,
 input_tokens bigint, cache_read_tokens bigint
);
INSERT INTO accounts(id,name,provider_id,extra) VALUES
 (11,'Account A',7,'{}'), (12,'Account B',7,'{}');
`)
	require.NoError(t, err)

	now := time.Now().UTC()
	_, err = db.ExecContext(context.Background(), `
INSERT INTO ops_error_logs(account_id,request_id,created_at,is_business_limited,status_code,error_phase,error_owner,error_type,upstream_status_code,network_error_type,error_source)
SELECT 11,'request-'||n,$1,false,502,'upstream','provider','connection_error',502,'','upstream_http'
FROM generate_series(1,30) AS n;
`, now.Add(-time.Minute))
	require.NoError(t, err)
	_, err = db.ExecContext(context.Background(), `
INSERT INTO usage_logs(account_id,request_id,created_at,stream,first_token_ms)
SELECT 12,'request-'||n,$1,true,1000 FROM generate_series(1,30) AS n;
`, now.Add(-time.Minute))
	require.NoError(t, err)
	_, err = db.ExecContext(context.Background(), `
INSERT INTO provider_cache_usage_samples(account_id,binding,created_at,input_tokens,cache_read_tokens)
SELECT account_id,'7:0:0:<nil>',$1,100,50
FROM generate_series(1,30) AS n CROSS JOIN (VALUES (11::bigint),(12::bigint)) AS a(account_id);
`, now.Add(-time.Minute))
	require.NoError(t, err)

	snapshot, err := (&Sub2APIProviderProbeService{db: db}).AdminQuality(context.Background(), []int64{11, 12}, []int64{7}, now)
	require.NoError(t, err)
	require.Equal(t, int64(30), snapshot.Accounts[11].Requests)
	require.Equal(t, int64(30), snapshot.Accounts[11].Failures)
	require.Equal(t, int64(30), snapshot.Accounts[12].Requests)
	require.Equal(t, int64(0), snapshot.Accounts[12].Failures)
	require.Equal(t, int64(30), snapshot.Providers[7].Requests, "provider totals should deduplicate one request across failover accounts")
	require.Equal(t, int64(0), snapshot.Providers[7].Failures, "a successful failover should count as a provider success")
	require.Equal(t, 100, *snapshot.Providers[7].Score)
	require.NotNil(t, snapshot.Providers[7].CacheRate)
	require.InDelta(t, 0.5, *snapshot.Providers[7].CacheRate, 0.0001)
}

func qualityIntPtr(value int) *int { return &value }
