package service

import (
	"strings"
	"time"
)

// Classes are deliberately finite. Never persist an arbitrary provider message
// as an identity: request IDs and changing details must not reset the backoff.
func hybridProbeFailureClass(reason string) string {
	r := strings.ToLower(reason)
	for _, rule := range []struct {
		class   string
		markers []string
	}{
		{"balance", []string{"insufficient_balance", "insufficient balance", "余额不足"}},
		{"quota", []string{"insufficient_quota", "quota exceeded", "quota_exceeded", "额度不足"}},
		{"credentials", []string{"unauthorized", "invalid_api_key", "invalid api key", "revoked", "http 401"}},
		{"permission", []string{"forbidden", "permission_denied", "http 403"}},
		{"rate_limit", []string{"rate_limit", "rate limit", "http 429"}},
		{"configuration", []string{"configure a text test model", "model_not_found", "model not found", "model_not_supported"}},
		{"latency", []string{"latency threshold"}},
		{"timeout", []string{"timeout", "timed out", "deadline exceeded"}},
	} {
		for _, marker := range rule.markers {
			if strings.Contains(r, marker) {
				return rule.class
			}
		}
	}
	return "upstream_error"
}

func nextHybridProbeBackoff(h ProviderAccountHealthState, healthy bool, reason string) (int, string, time.Duration) {
	base := time.Duration(max(h.Policy.ProbeIntervalSeconds, 30)) * time.Second
	if healthy {
		return 0, "", base
	}
	class := hybridProbeFailureClass(reason)
	failures := 1
	if h.ProbeFailureClass == class {
		failures = min(max(h.ProbeFailures, 0)+1, 16)
	}
	// Respect administrators who already configured a longer interval. For the
	// default 60s: 60s, 120s, 240s, 480s, 960s, then 30m. A successful probe or
	// a change of failure class resets the streak; recovery still needs all
	// configured successes before real traffic is admitted.
	capDelay := 30 * time.Minute
	if base > capDelay {
		capDelay = base
	}
	delay := min(base*time.Duration(1<<uint(failures-1)), capDelay)
	return failures, class, delay
}
