package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestProviderCredentialRefreshStatePostgresVersionFence(t *testing.T) {
	dsn := os.Getenv("PROVIDER_PASSIVE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PROVIDER_PASSIVE_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE sub2api_providers(id bigint primary key,provider_type text,base_url text,email text,auth_mode text,
 access_token_encrypted text,refresh_token_encrypted text,last_auth_error text,deleted_at timestamptz,
 access_token_expires_at timestamptz,last_token_refresh_at timestamptz,updated_at timestamptz DEFAULT NOW());
 CREATE TEMP TABLE provider_credential_refresh_states(provider_id bigint primary key,credential_version text,requires_reimport boolean,failures int,retry_at timestamptz,error_code text,updated_at timestamptz DEFAULT NOW());
 INSERT INTO sub2api_providers(id,provider_type,base_url,email,auth_mode,access_token_encrypted,refresh_token_encrypted)
 VALUES(1,'sub2api','https://example.test','admin@example.test','token_pair','access-1','refresh-1');`)
	require.NoError(t, err)
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := &Sub2APIProviderRepository{client: client}
	a, r := "access-1", "refresh-1"
	p := &ent.Sub2APIProvider{ID: 1, ProviderType: "sub2api", BaseURL: "https://example.test", Email: "admin@example.test", AuthMode: "token_pair", AccessTokenEncrypted: &a, RefreshTokenEncrypted: &r}
	state := service.ProviderCredentialRefreshState{Version: service.ProviderCredentialVersion(p), RequiresReimport: true, Failures: 1, RetryAt: time.Now(), Code: "REFRESH_TOKEN_INVALID"}
	saved, err := repo.SaveProviderCredentialRefreshState(ctx, p, state)
	require.NoError(t, err)
	require.True(t, saved)
	got, err := repo.ProviderCredentialRefreshState(ctx, 1)
	require.NoError(t, err)
	require.True(t, got.RequiresReimport)
	require.Equal(t, state.Version, got.Version)
	_, err = db.ExecContext(ctx, `UPDATE sub2api_providers SET refresh_token_encrypted='refresh-2',last_auth_error=NULL WHERE id=1`)
	require.NoError(t, err)
	saved, err = repo.SaveProviderCredentialRefreshState(ctx, p, state)
	require.NoError(t, err)
	require.False(t, saved, "late old failure cannot overwrite a new import")
	var message *string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT last_auth_error FROM sub2api_providers WHERE id=1`).Scan(&message))
	require.Nil(t, message)
	saved, err = repo.PersistRefreshedTokenPair(ctx, p, "late-access", "late-refresh", time.Now().Add(time.Hour), time.Now())
	require.NoError(t, err)
	require.False(t, saved, "late old success cannot replace a new import either")
	r = "refresh-2"
	saved, err = repo.PersistRefreshedTokenPair(ctx, p, "current-access", "current-refresh", time.Now().Add(time.Hour), time.Now())
	require.NoError(t, err)
	require.True(t, saved)
	var storedAccess, storedRefresh string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT access_token_encrypted,refresh_token_encrypted FROM sub2api_providers WHERE id=1`).Scan(&storedAccess, &storedRefresh))
	require.Equal(t, "current-access", storedAccess)
	require.Equal(t, "current-refresh", storedRefresh)
}
