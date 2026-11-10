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

func TestProviderBindingRefreshPostgresAtomicRateAndIdentity(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PASSIVE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PASSIVE_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key,provider_id bigint,provider_api_key_id bigint,
 remote_group_id bigint,remote_group_name text,remote_group_multiplier numeric,rate_multiplier numeric,
 credentials jsonb,extra jsonb,remote_group_synced_at timestamptz,updated_at timestamptz,deleted_at timestamptz);
 CREATE TEMP TABLE scheduler_outbox(event_type text,account_id bigint);`)
	require.NoError(t, err)
	repo := &sub2APIAccountRepository{sql: conn}
	providerID, oldKey, newKey, groupID := int64(18), int64(65120), int64(50763), int64(151)
	name, rate := "Enterprise", .15
	tests := []struct {
		name        string
		mutate      string
		wantApplied bool
		wantRate    float64
	}{
		{"enabled", "", true, .15},
		{"disabled switch", `UPDATE accounts SET extra='{"upstream_billing_rate_sync_enabled":false}'`, true, .15},
		{"probe disabled", `UPDATE accounts SET extra='{"upstream_billing_rate_sync_enabled":true,"upstream_billing_probe_enabled":false}'`, true, .15},
		{"switches absent", `UPDATE accounts SET extra='{}'`, true, .15},
		{"same rate", `UPDATE accounts SET rate_multiplier=0.15`, true, .15},
		{"credentials changed", `UPDATE accounts SET credentials='{"api_key":"other"}'`, false, .25},
		{"relinked", `UPDATE accounts SET provider_id=19`, false, .25},
		{"key changed", `UPDATE accounts SET provider_api_key_id=999`, false, .25},
		{"concurrent edit", `UPDATE accounts SET updated_at=updated_at+interval '1 second'`, false, .25},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			at := time.Now().UTC().Truncate(time.Microsecond)
			_, err := conn.ExecContext(ctx, `TRUNCATE accounts,scheduler_outbox`)
			require.NoError(t, err)
			_, err = conn.ExecContext(ctx, `INSERT INTO accounts(id,provider_id,provider_api_key_id,rate_multiplier,credentials,extra,updated_at)
 VALUES(457,18,65120,0.25,'{"api_key":"exact-key"}','{"upstream_billing_rate_sync_enabled":true,"upstream_billing_probe_enabled":true}',$1)`, at)
			require.NoError(t, err)
			snapshot := &service.Account{ID: 457, ProviderID: &providerID, ProviderAPIKeyID: &oldKey, Credentials: map[string]any{"api_key": "exact-key"}, UpdatedAt: at}
			if tc.mutate != "" {
				_, err = conn.ExecContext(ctx, tc.mutate)
				require.NoError(t, err)
			}
			applied, err := repo.SyncProviderAccountBinding(ctx, snapshot, &newKey, &groupID, &name, &rate, &rate)
			require.NoError(t, err)
			require.Equal(t, tc.wantApplied, applied)
			var gotRate float64
			var storedKey int64
			require.NoError(t, conn.QueryRowContext(ctx, `SELECT rate_multiplier,provider_api_key_id FROM accounts WHERE id=457`).Scan(&gotRate, &storedKey))
			require.InDelta(t, tc.wantRate, gotRate, 1e-9)
			if applied {
				require.Equal(t, newKey, storedKey)
			}
			var events int
			require.NoError(t, conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduler_outbox WHERE account_id=457`).Scan(&events))
			if applied {
				require.Equal(t, 1, events)
			} else {
				require.Zero(t, events)
			}
		})
	}
}
