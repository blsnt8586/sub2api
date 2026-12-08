package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// A successful refresh is fenced too: a delayed rotation must never replace
// credentials that an administrator has re-imported while the request ran.
func (r *Sub2APIProviderRepository) PersistRefreshedTokenPair(ctx context.Context, p *ent.Sub2APIProvider, access, refresh string, expiresAt, refreshedAt time.Time) (bool, error) {
	db, err := ProvideSQLDB(r.client)
	if err != nil {
		return false, err
	}
	var id int64
	err = db.QueryRowContext(ctx, `UPDATE sub2api_providers SET access_token_encrypted=$8,refresh_token_encrypted=$9,
 access_token_expires_at=$10,last_token_refresh_at=$11,last_auth_error=NULL,updated_at=NOW()
 WHERE id=$1 AND deleted_at IS NULL AND provider_type=$2 AND base_url=$3 AND email=$4 AND auth_mode=$5
 AND access_token_encrypted IS NOT DISTINCT FROM $6 AND refresh_token_encrypted IS NOT DISTINCT FROM $7 RETURNING id`,
		p.ID, p.ProviderType, p.BaseURL, p.Email, p.AuthMode, p.AccessTokenEncrypted, p.RefreshTokenEncrypted,
		access, refresh, expiresAt, refreshedAt).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *Sub2APIProviderRepository) ProviderCredentialRefreshState(ctx context.Context, id int64) (*service.ProviderCredentialRefreshState, error) {
	db, err := ProvideSQLDB(r.client)
	if err != nil {
		return nil, err
	}
	var state service.ProviderCredentialRefreshState
	err = db.QueryRowContext(ctx, `SELECT credential_version,requires_reimport,failures,retry_at,error_code FROM provider_credential_refresh_states WHERE provider_id=$1`, id).Scan(&state.Version, &state.RequiresReimport, &state.Failures, &state.RetryAt, &state.Code)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &state, err
}

// The provider row is locked and compared to the credential snapshot before
// persisting. A delayed old refresh cannot poison newly imported credentials.
func (r *Sub2APIProviderRepository) SaveProviderCredentialRefreshState(ctx context.Context, p *ent.Sub2APIProvider, state service.ProviderCredentialRefreshState) (bool, error) {
	db, err := ProvideSQLDB(r.client)
	if err != nil {
		return false, err
	}
	message := "Management credential refresh delayed; automatic retry is scheduled"
	if state.RequiresReimport {
		message = "Management session revoked or invalid; re-import dedicated session credentials"
	}
	if state.Code != "" {
		message += " (" + state.Code + ")"
	}
	var id int64
	err = db.QueryRowContext(ctx, `WITH current_provider AS (
 SELECT id FROM sub2api_providers WHERE id=$1 AND deleted_at IS NULL AND provider_type=$2 AND base_url=$3 AND email=$4 AND auth_mode=$5
 AND access_token_encrypted IS NOT DISTINCT FROM $6 AND refresh_token_encrypted IS NOT DISTINCT FROM $7 FOR UPDATE
), saved AS (
 INSERT INTO provider_credential_refresh_states(provider_id,credential_version,requires_reimport,failures,retry_at,error_code)
 SELECT id,$8,$9,$10,$11,$12 FROM current_provider
 ON CONFLICT(provider_id) DO UPDATE SET credential_version=EXCLUDED.credential_version,requires_reimport=EXCLUDED.requires_reimport,
 failures=EXCLUDED.failures,retry_at=EXCLUDED.retry_at,error_code=EXCLUDED.error_code,updated_at=NOW() RETURNING provider_id
) UPDATE sub2api_providers p SET last_auth_error=$13 FROM saved WHERE p.id=saved.provider_id RETURNING p.id`,
		p.ID, p.ProviderType, p.BaseURL, p.Email, p.AuthMode, p.AccessTokenEncrypted, p.RefreshTokenEncrypted,
		state.Version, state.RequiresReimport, state.Failures, state.RetryAt, state.Code, message).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
