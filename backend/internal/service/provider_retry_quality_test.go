//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProviderRetryQualityOrdersEligibleAlternatesOnlyOnRetry(t *testing.T) {
	id := int64(8)
	good := &Account{ID: 1, ProviderID: &id}
	bad := &Account{ID: 2, ProviderID: &id}
	unknown := &Account{ID: 3, ProviderID: &id}
	rate := firstOutputTestHealth(good, time.Second)
	ttft := 1200
	for range 3 {
		rate.providerHealth.recordRetryQuality(good, &ttft, false)
		rate.providerHealth.recordRetryQuality(bad, nil, true)
	}
	pool := []accountWithLoad{{account: bad}, {account: unknown}, {account: good}}
	ctx := WithProviderRequestHealth(context.Background())
	rate.sortProviderRetryCandidates(ctx, pool)
	require.Same(t, bad, pool[0].account)
	markProviderFirstOutputRetry(ctx)
	rate.sortProviderRetryCandidates(ctx, pool)
	require.Same(t, good, pool[0].account)
	require.Same(t, unknown, pool[1].account)
	require.Same(t, bad, pool[2].account)
	require.Equal(t, pool[:1], bestProviderRetryTier(pool, rate.providerRetryScores(ctx, pool)))
	good.ProviderAPIKeyID = &id
	_, ok := rate.retryQuality(good)
	require.False(t, ok, "old binding must not supply a score")
}

func TestProviderRetryQualityAdvancedOrderUsesScore(t *testing.T) {
	ranked := []openAIAccountCandidateScore{{account: &Account{ID: 1}, score: 1}, {account: &Account{ID: 2}, score: 3}, {account: &Account{ID: 3}, score: 2}}
	plan := openAIAccountLoadPlan{candidates: ranked, topK: 2, preferRetryScore: true}
	req := OpenAIAccountScheduleRequest{StickyWeighted: true, StickyAccountID: 3}
	out := (&defaultOpenAIAccountScheduler{}).buildOpenAISelectionOrder(req, plan)
	require.Len(t, out, 2)
	require.EqualValues(t, 2, out[0].account.ID)
	require.EqualValues(t, 3, out[1].account.ID)
}
