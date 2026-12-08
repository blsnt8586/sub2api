package service

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/lib/pq"
)

const qualityMinSamples = 30

type AdminQualityScore struct {
	AccountName    string   `json:"account_name,omitempty"`
	ProviderID     *int64   `json:"provider_id,omitempty"`
	Score          *int     `json:"score"`
	Stability      *int     `json:"stability"`
	Speed          *int     `json:"speed"`
	Requests       int64    `json:"requests"`
	Failures       int64    `json:"failures"`
	AuthFailures   int64    `json:"auth_failures"`
	TransportFails int64    `json:"transport_failures"`
	FirstSamples   int64    `json:"first_samples"`
	FirstP95MS     *int     `json:"first_p95_ms"`
	CacheSamples   int64    `json:"cache_samples"`
	CacheRate      *float64 `json:"cache_rate"`
}

type AdminQualitySnapshot struct {
	AsOf       time.Time                   `json:"as_of"`
	MinSamples int                         `json:"min_samples"`
	Accounts   map[int64]AdminQualityScore `json:"accounts"`
	Providers  map[int64]AdminQualityScore `json:"providers"`
}

func (s *AdminQualityScore) grade() {
	if s.Requests < qualityMinSamples {
		return
	}
	// Concentrate the stability scale on the first 20 percentage points of failures.
	stability := 100 * math.Max(0, 1-5*float64(s.Failures)/float64(s.Requests))
	value := int(math.Round(stability))
	s.Stability = &value
	if s.FirstSamples < qualityMinSamples || s.FirstP95MS == nil {
		return
	}
	speed := 100 * math.Max(0, math.Min(1, float64(30000-*s.FirstP95MS)/25000))
	speedValue := int(math.Round(speed))
	combined := int(math.Round(.75*stability + .25*speed))
	s.Speed, s.Score = &speedValue, &combined
}

// Same-account retries collapse into one outcome. A recovered failure on a
// different account stays visible in that account's score, while the provider
// score deduplicates the request and reflects whether any account succeeded.
const adminQualitySQL = `WITH selected AS MATERIALIZED (
 SELECT a.id, a.name, a.provider_id, GREATEST($3::timestamptz, t.changed) AS since,
   concat_ws(':',a.provider_id,COALESCE(a.provider_api_key_id,0),COALESCE(a.remote_group_id,0),
     COALESCE(a.extra->>'sub2api_admin_account_state_generation','<nil>')) AS binding
 FROM accounts a LEFT JOIN LATERAL (
   SELECT MAX(route_changed_at) AS changed FROM sub2api_provider_probe_targets
   WHERE account_id=a.id AND provider_id=a.provider_id
 ) t ON true
 WHERE a.deleted_at IS NULL AND (a.id=ANY($1::bigint[]) OR a.provider_id=ANY($2::bigint[]))
), outcomes AS (
 SELECT u.account_id, COALESCE(NULLIF(u.request_id,''),'usage:'||u.id) AS request_key,
   true AS has_usage, false AS terminal_failure, false AS error, false AS auth, false AS transport,
   CASE WHEN u.stream AND u.first_token_ms > 0 THEN u.first_token_ms END AS ttft
 FROM selected a JOIN usage_logs u ON u.account_id=a.id AND u.created_at>=a.since AND u.created_at<$4
 UNION ALL
 SELECT o.account_id, COALESCE(NULLIF(o.request_id,''),'error:'||o.id),
   false, COALESCE(o.status_code,0)>=400, true,
   o.error_phase='account_auth' OR COALESCE(o.upstream_status_code,o.status_code,0) IN (401,403),
   COALESCE(o.network_error_type,'')<>'' OR COALESCE(o.error_source,'') IN ('upstream_network','upstream_stream')
     OR COALESCE(o.error_type,'') IN ('stream_error','timeout_error','connection_error'), NULL
 FROM selected a JOIN ops_error_logs o ON o.account_id=a.id AND o.created_at>=a.since AND o.created_at<$4
 WHERE (` + ProviderAttributableErrorSQL + `) OR (o.error_phase='account_auth' AND o.error_owner='provider')
), requests AS (
 SELECT account_id, request_key, BOOL_OR(has_usage) AS has_usage,
        BOOL_OR(terminal_failure) OR (NOT BOOL_OR(has_usage) AND BOOL_OR(error)) AS failed,
        BOOL_OR(auth) AS auth, BOOL_OR(transport) AS transport,
        MIN(ttft) FILTER (WHERE has_usage AND NOT terminal_failure) AS ttft
 FROM outcomes GROUP BY account_id, request_key
), provider_requests AS (
 SELECT a.provider_id, r.request_key, BOOL_AND(r.failed) AS failed,
        BOOL_OR(r.auth) AS auth, BOOL_OR(r.transport) AS transport,
        MIN(r.ttft) FILTER (WHERE NOT r.failed) AS ttft
 FROM requests r JOIN selected a ON a.id=r.account_id
 GROUP BY a.provider_id, r.request_key
), traffic AS (
 SELECT 0::int AS provider_row, a.id AS id,
   MIN(a.name) AS account_name, a.provider_id,
   COUNT(r.account_id) AS requests, COUNT(*) FILTER (WHERE r.failed) AS failures,
   COUNT(*) FILTER (WHERE r.failed AND r.auth) AS auth,
   COUNT(*) FILTER (WHERE r.failed AND r.transport) AS transport,
   COUNT(r.ttft) FILTER (WHERE NOT r.failed) AS first_samples,
   (percentile_cont(0.95) WITHIN GROUP (ORDER BY r.ttft) FILTER (WHERE NOT r.failed))::int AS first_p95
 FROM selected a LEFT JOIN requests r ON r.account_id=a.id
 GROUP BY a.id,a.provider_id
 UNION ALL
 SELECT 1::int AS provider_row, a.provider_id AS id,
   ''::text AS account_name, a.provider_id,
   COUNT(r.provider_id) AS requests, COUNT(*) FILTER (WHERE r.failed) AS failures,
   COUNT(*) FILTER (WHERE r.failed AND r.auth) AS auth,
   COUNT(*) FILTER (WHERE r.failed AND r.transport) AS transport,
   COUNT(r.ttft) FILTER (WHERE NOT r.failed) AS first_samples,
   (percentile_cont(0.95) WITHIN GROUP (ORDER BY r.ttft) FILTER (WHERE NOT r.failed))::int AS first_p95
 FROM (SELECT DISTINCT provider_id FROM selected WHERE provider_id IS NOT NULL) a
 LEFT JOIN provider_requests r ON r.provider_id=a.provider_id
 GROUP BY a.provider_id
), cache AS (
 SELECT GROUPING(a.id) AS provider_row, COALESCE(a.id,a.provider_id) AS id,
   COUNT(c.id) AS samples, SUM(c.cache_read_tokens)::float8/NULLIF(SUM(c.input_tokens)::float8,0) AS rate
 FROM selected a LEFT JOIN provider_cache_usage_samples c ON c.account_id=a.id AND c.binding=a.binding
   AND c.created_at>=a.since AND c.created_at<$4
 GROUP BY GROUPING SETS ((a.id,a.provider_id),(a.provider_id))
)
SELECT t.provider_row,t.id,t.account_name,t.provider_id,t.requests,t.failures,t.auth,t.transport,t.first_samples,t.first_p95,c.samples,c.rate
FROM traffic t JOIN cache c USING (provider_row,id)
WHERE t.id IS NOT NULL AND (t.provider_row=0 OR t.id=ANY($2::bigint[]))`

func (s *Sub2APIProviderProbeService) AdminQuality(ctx context.Context, accounts, providers []int64, now time.Time) (AdminQualitySnapshot, error) {
	out := AdminQualitySnapshot{AsOf: now, MinSamples: qualityMinSamples, Accounts: map[int64]AdminQualityScore{}, Providers: map[int64]AdminQualityScore{}}
	if len(accounts) == 0 && len(providers) == 0 {
		return out, nil
	}
	if s == nil || s.db == nil {
		return out, errors.New("quality statistics database unavailable")
	}
	// Arrays must encode empty slices as '{}' for the account/provider OR filter.
	readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(readCtx, adminQualitySQL, pq.Array(append([]int64{}, accounts...)), pq.Array(append([]int64{}, providers...)), now.Add(-24*time.Hour), now)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var score AdminQualityScore
		var providerRow int
		var id int64
		if err := rows.Scan(&providerRow, &id, &score.AccountName, &score.ProviderID, &score.Requests, &score.Failures, &score.AuthFailures, &score.TransportFails, &score.FirstSamples, &score.FirstP95MS, &score.CacheSamples, &score.CacheRate); err != nil {
			return out, err
		}
		score.grade()
		if providerRow == 1 {
			out.Providers[id] = score
		} else {
			out.Accounts[id] = score
		}
	}
	return out, rows.Err()
}
