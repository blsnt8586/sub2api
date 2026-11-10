//go:build unit

package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func cacheProtectionTestDB(t *testing.T) (*Sub2APIProviderProbeService, *Account, ProviderCacheProtectionPolicy, time.Time) {
	t.Helper()
	dsn := os.Getenv("PROVIDER_PROFIT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PROFIT_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE sub2api_providers(id bigint primary key,status text,deleted_at timestamptz);
 CREATE TEMP TABLE accounts(id bigint primary key,provider_id bigint,provider_api_key_id bigint,remote_group_id bigint,platform text,type text,credentials jsonb DEFAULT '{}',extra jsonb DEFAULT '{}',status text,schedulable bool,deleted_at timestamptz,temp_unschedulable_until timestamptz,temp_unschedulable_reason text DEFAULT '',rate_limit_reset_at timestamptz,overload_until timestamptz,expires_at timestamptz,auto_pause_on_expired bool,updated_at timestamptz DEFAULT NOW());
 CREATE TEMP TABLE provider_account_hybrid_health(account_id bigint primary key,policy jsonb);
 CREATE TEMP TABLE account_groups(account_id bigint,group_id bigint);
 CREATE TEMP TABLE scheduler_outbox(event_type text,account_id bigint);
 INSERT INTO sub2api_providers VALUES(1,'active',NULL);
 INSERT INTO accounts(id,provider_id,platform,type,status,schedulable) VALUES(10,1,'openai','apikey','active',true),(20,1,'openai','apikey','active',true);
 INSERT INTO account_groups VALUES(10,5),(20,5);`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/273_provider_cache_protection.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, strings.ReplaceAll(string(migration), "CREATE TABLE IF NOT EXISTS", "CREATE TEMP TABLE"))
	require.NoError(t, err)
	p := DefaultProviderCacheProtectionPolicy()
	p.Enabled = true
	policy := DefaultProviderAccountHealthPolicy()
	policy.CacheProtection = p
	raw, _ := json.Marshal(policy)
	_, err = db.ExecContext(ctx, `INSERT INTO provider_account_hybrid_health VALUES(10,$1)`, string(raw))
	require.NoError(t, err)
	provider := int64(1)
	a := &Account{ID: 10, ProviderID: &provider, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true}
	return &Sub2APIProviderProbeService{db: db}, a, p, time.Now().UTC().Truncate(time.Second)
}
func cacheInsertSamples(t *testing.T, s *Sub2APIProviderProbeService, a *Account, at time.Time, n int, offset int64, read int64) {
	t.Helper()
	for i := 0; i < n; i++ {
		_, err := s.db.ExecContext(context.Background(), `INSERT INTO provider_cache_usage_samples(provider_id,account_id,api_key_id,request_id,binding,session_hash,model,input_tokens,cache_read_tokens,created_at,started_at) VALUES(1,10,1,$1,$2,$3,'gpt-6.1-sol',100000,$4,$5,$5)`, time.Unix(offset+int64(i), 0).String(), ProviderCacheBinding(a), []string{"one", "two"}[i%2], read, at.Add(time.Duration(i)*time.Second))
		require.NoError(t, err)
	}
}

func TestProviderCacheProtectionPostgresIdleRequestsNeverTriggerCooldown(t *testing.T) {
	s, a, p, base := cacheProtectionTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base))
	for i := range 6 {
		cacheInsertSamples(t, s, a, base.Add(time.Duration(i)*5*time.Minute+time.Second), 2, int64(100+i*10), 0)
	}
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(26*time.Minute)))
	st, err := scanProviderCacheStatus(s.db.QueryRowContext(ctx, `SELECT `+providerCacheStatusColumns+` FROM provider_cache_protection_states WHERE account_id=10`))
	require.NoError(t, err)
	require.Equal(t, "observing", st.Phase)
	require.Zero(t, st.SampleCount)
	require.Zero(t, st.LowBatches)
	var unblocked bool
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT temp_unschedulable_until IS NULL FROM accounts WHERE id=10`).Scan(&unblocked))
	require.True(t, unblocked, "twelve cold requests in the collection window must not pause the account")
	// Once both sessions start sending frequent followups, two fresh eligible
	// low-cache batches can still protect the account.
	cacheInsertSamples(t, s, a, base.Add(26*time.Minute+time.Second), 10, 200, 0)
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(26*time.Minute+20*time.Second)))
	cacheInsertSamples(t, s, a, base.Add(26*time.Minute+21*time.Second), 10, 300, 0)
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(26*time.Minute+40*time.Second)))
	var phase string
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT phase FROM provider_cache_protection_states WHERE account_id=10`).Scan(&phase))
	require.Equal(t, "cooling", phase)
}
func TestProviderCacheProtectionPostgresCoolingAndRecovery(t *testing.T) {
	s, a, p, base := cacheProtectionTestDB(t)
	ctx := context.Background()
	check := func(at time.Time) ProviderCacheProtectionStatus {
		require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, at))
		st, err := scanProviderCacheStatus(s.db.QueryRowContext(ctx, `SELECT `+providerCacheStatusColumns+` FROM provider_cache_protection_states WHERE account_id=10`))
		require.NoError(t, err)
		return st
	}
	require.Equal(t, "observing", check(base).Phase)
	cacheInsertSamples(t, s, a, base.Add(time.Second), 12, 100, 30000)
	require.Equal(t, "suspect", check(base.Add(20*time.Second)).Phase)
	require.Equal(t, 1, check(base.Add(21*time.Second)).LowBatches)
	cacheInsertSamples(t, s, a, base.Add(22*time.Second), 10, 200, 30000)
	st := check(base.Add(40 * time.Second))
	require.Equal(t, "cooling", st.Phase)
	var status, reason string
	var sched bool
	var until time.Time
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT status,schedulable,temp_unschedulable_until,temp_unschedulable_reason FROM accounts WHERE id=10`).Scan(&status, &sched, &until, &reason))
	require.Equal(t, StatusActive, status)
	require.True(t, sched)
	require.Equal(t, st.BlockReason, reason)
	st = check(until)
	require.Equal(t, "probation", st.Phase)
	require.Nil(t, st.CooldownUntil)
	var cleared bool
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT temp_unschedulable_until IS NULL FROM accounts WHERE id=10`).Scan(&cleared))
	require.True(t, cleared)
	require.Zero(t, check(until.Add(time.Second)).LowBatches, "old samples do not recool account")
	cacheInsertSamples(t, s, a, until.Add(2*time.Second), 12, 300, 90000)
	require.Equal(t, "observing", check(until.Add(20*time.Second)).Phase)
}
func TestProviderCacheProtectionPostgresPreservesManualAndForeignBlocks(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(map[bool]string{false: "foreign health", true: "manual pause"}[manual], func(t *testing.T) {
			s, a, p, base := cacheProtectionTestDB(t)
			ctx := context.Background()
			require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base))
			_, err := s.db.ExecContext(ctx, `UPDATE accounts SET temp_unschedulable_until=$1,temp_unschedulable_reason='foreign',schedulable=$2 WHERE id=10`, base.Add(time.Hour), !manual)
			require.NoError(t, err)
			cacheInsertSamples(t, s, a, base.Add(time.Second), 24, 100, 0)
			require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(time.Minute)))
			var reason string
			require.NoError(t, s.db.QueryRowContext(ctx, `SELECT temp_unschedulable_reason FROM accounts WHERE id=10`).Scan(&reason))
			require.Equal(t, "foreign", reason)
		})
	}
}
func TestProviderCacheProtectionPostgresDoesNotPauseLastGroupAccount(t *testing.T) {
	s, a, p, base := cacheProtectionTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base))
	_, err := s.db.ExecContext(ctx, `UPDATE accounts SET schedulable=false WHERE id=20`)
	require.NoError(t, err)
	cacheInsertSamples(t, s, a, base.Add(time.Second), 12, 100, 0)
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(20*time.Second)))
	cacheInsertSamples(t, s, a, base.Add(22*time.Second), 10, 200, 0)
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(40*time.Second)))
	var blocked bool
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT temp_unschedulable_until IS NOT NULL FROM accounts WHERE id=10`).Scan(&blocked))
	require.False(t, blocked)
}

func TestProviderCacheProtectionPostgresPolicyChangeAndDisableReleaseOnlyOwnedCooldown(t *testing.T) {
	for _, disable := range []bool{false, true} {
		t.Run(map[bool]string{false: "change threshold", true: "disable"}[disable], func(t *testing.T) {
			s, a, p, base := cacheProtectionTestDB(t)
			ctx := context.Background()
			require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base))
			cacheInsertSamples(t, s, a, base.Add(time.Second), 12, 100, 0)
			require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(20*time.Second)))
			cacheInsertSamples(t, s, a, base.Add(22*time.Second), 10, 200, 0)
			require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(40*time.Second)))
			if disable {
				p.Enabled = false
			} else {
				p.ThresholdPercent = 65
			}
			policy := DefaultProviderAccountHealthPolicy()
			policy.CacheProtection = p
			raw, _ := json.Marshal(policy)
			_, err := s.db.ExecContext(ctx, `UPDATE provider_account_hybrid_health SET policy=$1 WHERE account_id=10`, string(raw))
			require.NoError(t, err)
			require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(41*time.Second)))
			var blocked bool
			require.NoError(t, s.db.QueryRowContext(ctx, `SELECT temp_unschedulable_until IS NOT NULL FROM accounts WHERE id=10`).Scan(&blocked))
			require.False(t, blocked)
			if !disable {
				var phase string
				require.NoError(t, s.db.QueryRowContext(ctx, `SELECT phase FROM provider_cache_protection_states WHERE account_id=10`).Scan(&phase))
				require.Equal(t, "observing", phase)
			}
		})
	}
}
func TestProviderCacheProtectionPostgresRequiresModelCompatibleBackup(t *testing.T) {
	s, a, p, base := cacheProtectionTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base))
	_, err := s.db.ExecContext(ctx, `UPDATE accounts SET credentials='{"model_mapping":{"unrelated-model":"unrelated-model"}}' WHERE id=20`)
	require.NoError(t, err)
	cacheInsertSamples(t, s, a, base.Add(time.Second), 12, 100, 0)
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(20*time.Second)))
	cacheInsertSamples(t, s, a, base.Add(22*time.Second), 10, 200, 0)
	require.NoError(t, s.evaluateProviderCacheProtection(ctx, a, p, base.Add(40*time.Second)))
	var blocked bool
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT temp_unschedulable_until IS NOT NULL FROM accounts WHERE id=10`).Scan(&blocked))
	require.False(t, blocked)
}
