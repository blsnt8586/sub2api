package repository

import (
	"context"
	"encoding/json"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.ProviderAccountBindingWriter = (*sub2APIAccountRepository)(nil)

// Persist identity and the Provider-managed billing multiplier together, with scheduler
// invalidation in the same statement. A stale read cannot overwrite a manual edit.
func (r *sub2APIAccountRepository) SyncProviderAccountBinding(ctx context.Context, account *service.Account, keyID, groupID *int64, name *string, multiplier, syncRate *float64) (bool, error) {
	credentials, err := json.Marshal(account.Credentials)
	if err != nil {
		return false, err
	}
	result, err := r.sql.ExecContext(ctx, `
 WITH changed AS (
 UPDATE accounts SET provider_api_key_id=$1,remote_group_id=$2,remote_group_name=$3,remote_group_multiplier=$4,
 extra=COALESCE(extra,'{}'::jsonb) || CASE WHEN provider_api_key_id IS DISTINCT FROM $1 OR remote_group_id IS DISTINCT FROM $2
 THEN jsonb_build_object('sub2api_provider_account_binding_generation',md5(random()::text || clock_timestamp()::text)) ELSE '{}'::jsonb END,
 rate_multiplier=CASE WHEN $5::numeric IS NOT NULL
 AND rate_multiplier IS DISTINCT FROM $5::numeric THEN $5::numeric ELSE rate_multiplier END,
 remote_group_synced_at=NOW(),updated_at=NOW()
 WHERE id=$6 AND provider_id=$7 AND provider_api_key_id IS NOT DISTINCT FROM $8::bigint
 AND credentials=$9::jsonb AND updated_at=$10 AND deleted_at IS NULL
 RETURNING id)
 INSERT INTO scheduler_outbox(event_type,account_id) SELECT $11,id FROM changed`,
		keyID, groupID, name, multiplier, syncRate, account.ID, account.ProviderID, account.ProviderAPIKeyID, string(credentials), account.UpdatedAt, service.SchedulerOutboxEventAccountChanged)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}
