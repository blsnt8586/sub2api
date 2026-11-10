package repository

import (
	"context"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *usageLogRepository) RecordProviderRawCacheUsage(ctx context.Context, u *service.UsageLog) error {
	raw := u.ProviderRawCacheUsage
	if raw == nil || raw.ProviderID <= 0 || u.AccountID <= 0 || strings.TrimSpace(u.RequestID) == "" || u.SessionID == nil || u.DurationMs == nil || *u.DurationMs < 0 {
		return nil
	}
	groupID := int64(0)
	if u.GroupID != nil {
		groupID = *u.GroupID
	}
	session := service.ProviderCacheSessionHash(u.UserID, groupID, *u.SessionID)
	if session == "" {
		return nil
	}
	model := u.Model
	if u.UpstreamModel != nil && strings.TrimSpace(*u.UpstreamModel) != "" {
		model = *u.UpstreamModel
	}
	startedAt := u.CreatedAt.Add(-time.Duration(*u.DurationMs) * time.Millisecond)
	// Collect only for explicitly opted-in accounts, using the current policy.
	_, err := r.sql.ExecContext(ctx, `INSERT INTO provider_cache_usage_samples(provider_id,account_id,api_key_id,request_id,binding,session_hash,model,input_tokens,cache_read_tokens,created_at,requested_model,started_at)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12 FROM accounts a JOIN provider_account_hybrid_health h ON h.account_id=a.id
 WHERE a.id=$2 AND a.provider_id=$1 AND a.deleted_at IS NULL AND h.policy @> '{"cache_protection":{"enabled":true}}'::jsonb
 ON CONFLICT(request_id,api_key_id) DO NOTHING`, raw.ProviderID, u.AccountID, u.APIKeyID, u.RequestID, raw.Binding, session, model, raw.InputTokens, raw.CacheReadTokens, u.CreatedAt, u.RequestedModel, startedAt)
	return err
}
