package service

import (
	"context"
	"math"
	"sort"
	"strconv"
	"time"
)

func markProviderFirstOutputRetry(ctx context.Context) {
	if t := providerHealthTracking(ctx); t != nil {
		t.firstOutputRetry.Store(true)
	}
}

func providerFirstOutputRetry(ctx context.Context) bool {
	t := providerHealthTracking(ctx)
	return t != nil && t.firstOutputRetry.Load()
}

type providerRetryQuality struct {
	score   float64
	samples int
	binding string
}

func retryQualityKey(id int64) string { return "retry-quality:" + strconv.FormatInt(id, 10) }

// Short-lived, process-local feedback. No DB/Redis lookups on candidate selection.
func (s *ProviderRequestHealthService) recordRetryQuality(a *Account, ttft *int, failed bool) {
	if s == nil || s.policies == nil || a == nil || a.ProviderID == nil {
		return
	}
	key, binding := retryQualityKey(a.ID), providerHealthAccountBinding(a)
	value := 0.0
	if !failed {
		if ttft == nil || *ttft <= 0 {
			return
		}
		value = 75 + 25*(1-math.Min(float64(*ttft)/45000, 1))
	}
	s.qualityMu.Lock()
	defer s.qualityMu.Unlock()
	q := providerRetryQuality{score: value, samples: 1, binding: binding}
	if prev, ok := s.policies.Get(key); ok {
		if old, valid := prev.(providerRetryQuality); valid && old.binding == binding {
			q.score = 0.75*old.score + 0.25*value
			q.samples = old.samples + 1
		}
	}
	s.policies.Set(key, q, 15*time.Minute)
}

func (s *RateLimitService) retryQuality(a *Account) (float64, bool) {
	if s != nil && s.providerHealth != nil && s.providerHealth.policies != nil && a != nil && a.ProviderID != nil {
		if v, ok := s.providerHealth.policies.Get(retryQualityKey(a.ID)); ok {
			q, valid := v.(providerRetryQuality)
			if valid && q.samples >= 3 && q.binding == providerHealthAccountBinding(a) {
				return q.score, true
			}
		}
	}
	return 75, false
}

// Snapshot once so concurrent observations cannot change the order mid-selection.
func (s *RateLimitService) providerRetryScores(ctx context.Context, candidates []accountWithLoad) map[int64]float64 {
	if !providerFirstOutputRetry(ctx) || len(candidates) < 2 {
		return nil
	}
	scores := make(map[int64]float64, len(candidates))
	known := false
	for _, c := range candidates {
		score, ok := s.retryQuality(c.account)
		scores[c.account.ID] = score
		known = known || ok
	}
	if !known {
		return nil
	}
	return scores
}

func bestProviderRetryTier(pool []accountWithLoad, scores map[int64]float64) []accountWithLoad {
	if len(scores) == 0 || len(pool) < 2 {
		return pool
	}
	best := scores[pool[0].account.ID]
	for _, c := range pool[1:] {
		best = math.Max(best, scores[c.account.ID])
	}
	out := make([]accountWithLoad, 0, len(pool))
	for _, c := range pool {
		if scores[c.account.ID] == best {
			out = append(out, c)
		}
	}
	return out
}

func (s *RateLimitService) sortProviderRetryCandidates(ctx context.Context, candidates []accountWithLoad) {
	scores := s.providerRetryScores(ctx, candidates)
	if len(scores) == 0 {
		return
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.account.Priority != b.account.Priority {
			return a.account.Priority < b.account.Priority
		}
		return scores[a.account.ID] > scores[b.account.ID]
	})
}
