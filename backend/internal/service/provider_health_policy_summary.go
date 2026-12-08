package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Admin-only presentation of the same per-account policy used by policy().
// A missing/failed lookup is unknown, never an assertion that health is enabled.
type ProviderHealthPolicySummary struct {
	ProviderName        string `json:"provider_name"`
	State               string `json:"state"`
	AccountFailureUsers int    `json:"account_failure_users,omitempty"`
	WindowSeconds       int    `json:"window_seconds,omitempty"`
}

func (s *RateLimitService) ProviderHealthPolicySummaries(ctx context.Context, ids []int64) map[int64]*ProviderHealthPolicySummary {
	if s == nil || s.providerHealth == nil || s.providerHealth.db == nil || len(ids) == 0 {
		return nil
	}
	args := make([]any, 0, len(ids))
	placeholders := make([]string, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
	}
	rows, err := s.providerHealth.db.QueryContext(ctx, `SELECT a.id,COALESCE(p.name,''),h.policy FROM accounts a
 LEFT JOIN sub2api_providers p ON p.id=a.provider_id
 LEFT JOIN provider_account_hybrid_health h ON h.account_id=a.id AND h.provider_id=a.provider_id
 WHERE a.provider_id IS NOT NULL AND a.deleted_at IS NULL AND a.id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make(map[int64]*ProviderHealthPolicySummary)
	for rows.Next() {
		var id int64
		var raw []byte
		v := &ProviderHealthPolicySummary{State: "unconfigured"}
		if err := rows.Scan(&id, &v.ProviderName, &raw); err != nil {
			return nil
		}
		if len(raw) > 0 {
			p := DefaultProviderAccountHealthPolicy()
			if json.Unmarshal(raw, &p) != nil {
				v.State = "unknown"
			} else if p.Enabled {
				v.State = "enabled"
				v.AccountFailureUsers, v.WindowSeconds = p.AccountFailureThreshold, p.WindowSeconds
			} else {
				v.State = "disabled"
			}
		}
		if s.providerHealth.cache == nil {
			v.State = "unavailable"
		}
		out[id] = v
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}
