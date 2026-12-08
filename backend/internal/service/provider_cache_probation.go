package service

import (
	"context"
	"time"
)

// Optional cache port limits recovery observation to a few stable sessions,
// shared across replicas. Redis/DB outages fail open; this cost policy must
// never become an availability dependency.
type providerCacheProbationLimiter interface {
	AdmitProviderCacheProbation(context.Context, int64, string, string, int, time.Time) (bool, error)
}
type providerCacheProbationAccount struct {
	ID         int64
	GroupID    int64
	Generation string
	Sessions   int
}

func (s *ProviderRequestHealthService) cacheProbationExclusions(ctx context.Context, userID, groupID int64, session string, existing map[int64]struct{}) map[int64]struct{} {
	if s == nil || s.db == nil || s.policies == nil || userID <= 0 {
		return existing
	}
	limiter, ok := s.cache.(providerCacheProbationLimiter)
	if !ok {
		return existing
	}
	const key = "cache-probation-accounts"
	var accounts []providerCacheProbationAccount
	if v, found := s.policies.Get(key); found {
		accounts = v.([]providerCacheProbationAccount)
	} else {
		v, err, _ := s.sf.Do(key, func() (any, error) {
			rows, e := s.db.QueryContext(ctx, `SELECT c.account_id,COALESCE(g.group_id,0),c.generation,GREATEST(2,COALESCE((h.policy->'cache_protection'->>'minimum_sessions')::int,2)) FROM provider_cache_protection_states c JOIN accounts a ON a.id=c.account_id LEFT JOIN account_groups g ON g.account_id=a.id JOIN provider_account_hybrid_health h ON h.account_id=a.id JOIN sub2api_providers p ON p.id=a.provider_id WHERE (c.phase='probation' OR (c.phase='cooling' AND c.cooldown_until<=NOW())) AND h.policy @> '{"cache_protection":{"enabled":true}}'::jsonb AND a.deleted_at IS NULL AND a.status='active' AND a.schedulable AND p.status='active' AND p.deleted_at IS NULL`)
			if e != nil {
				return nil, e
			}
			defer rows.Close()
			out := []providerCacheProbationAccount{}
			for rows.Next() {
				var a providerCacheProbationAccount
				if e = rows.Scan(&a.ID, &a.GroupID, &a.Generation, &a.Sessions); e != nil {
					return nil, e
				}
				out = append(out, a)
			}
			if e = rows.Err(); e != nil {
				return nil, e
			}
			s.policies.SetDefault(key, out)
			return out, nil
		})
		if err != nil {
			return existing
		}
		accounts = v.([]providerCacheProbationAccount)
	}
	out := existing
	for _, a := range accounts {
		if a.GroupID != groupID {
			continue
		}
		if _, excluded := out[a.ID]; excluded {
			continue
		}
		admitted, err := limiter.AdmitProviderCacheProbation(ctx, a.ID, a.Generation, providerSessionKey(userID, groupID, session), a.Sessions, time.Now())
		if err != nil || admitted {
			continue
		}
		if out == nil {
			out = map[int64]struct{}{}
		}
		// Copy before mutation: callers can reuse their failover exclusion set.
		if len(out) == len(existing) {
			copy := make(map[int64]struct{}, len(out)+1)
			for id := range out {
				copy[id] = struct{}{}
			}
			out = copy
		}
		RecordOpsSchedulingDecision(ctx, a.ID, "cache_recovery_probation", nil)
		out[a.ID] = struct{}{}
	}
	return out
}
