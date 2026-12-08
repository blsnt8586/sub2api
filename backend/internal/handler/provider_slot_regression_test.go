//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestProviderBusySlotsReselectAndTerminate(t *testing.T) {
	for _, freeID := range []int64{3, 0} {
		t.Run(map[int64]string{3: "third_slot_free", 0: "all_slots_busy"}[freeID], func(t *testing.T) {
			var acquisitions []int64
			cache := &concurrencyCacheMock{acquireAccountSlotFn: func(_ context.Context, id int64, _ int, _ string) (bool, error) {
				acquisitions = append(acquisitions, id)
				return id == freeID, nil
			}}
			upstream := &stabilityReviewUpstream{healthyID: 3}
			accounts := stabilityReviewAccounts(3)
			for i := range accounts {
				accounts[i].Concurrency = 1
			}
			h := newOpenAIResponsesFailoverTestHandlerWithConcurrency(t, upstream, cache, accounts...)
			c, rec := newOpenAIResponsesFailoverTestContext(t, context.Background())
			c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"hello"}`))
			h.Responses(c)
			for _, id := range []int64{1, 2, 3} {
				n := 0
				for _, acquiredID := range acquisitions {
					if acquiredID == id {
						n++
					}
				}
				require.LessOrEqual(t, n, 2, "each busy account has a scheduler attempt and one quick recheck")
			}
			if freeID > 0 {
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				require.Equal(t, []int64{3}, upstream.ids)
				require.Contains(t, rec.Body.String(), "stable final answer")
				require.Equal(t, int32(1), atomic.LoadInt32(&cache.releaseAccountCalled))
			} else {
				require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
				require.Empty(t, upstream.ids)
				require.Zero(t, atomic.LoadInt32(&cache.releaseAccountCalled))
			}
		})
	}
}

func TestProviderAcquiredSlotReleasedOnceOnCancelAndFinish(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c, _ := newOpenAIResponsesFailoverTestContext(t, ctx)
	var releases atomic.Int32
	selection := &service.AccountSelectionResult{Account: &service.Account{ID: 1}, Acquired: true, ReleaseFunc: func() { releases.Add(1) }}
	h := &OpenAIGatewayHandler{gatewayService: &service.OpenAIGatewayService{}}
	started := false
	release, status := h.acquireResponsesAccountSlot(c, nil, "", selection, true, &started, zap.NewNop())
	require.Equal(t, openAISlotAcquireOK, status)
	cancel()
	release()
	release()
	require.Equal(t, int32(1), releases.Load())
}
