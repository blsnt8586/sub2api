//go:build unit

package service

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func cacheTestSamples(start time.Time, n int, ratio float64, model string, offset int64) []providerCacheSample {
	out := make([]providerCacheSample, 0, n)
	for i := 0; i < n; i++ {
		at := start.Add(time.Duration(i) * time.Second)
		out = append(out, providerCacheSample{ID: offset + int64(i) + 1, At: at, StartedAt: at, Session: []string{"session-a", "session-b"}[i%2], Model: model, Input: 100000, Read: int64(100000 * ratio)})
	}
	return out
}
func TestProviderCacheProtectionNeedsNewIndependentBatches(t *testing.T) {
	p := DefaultProviderCacheProtectionPolicy()
	p.Enabled = true
	base := time.Now().Add(-time.Minute)
	st := ProviderCacheProtectionStatus{Phase: "observing", ObserveSince: base}
	// Two sessions have a warmup each; 12 raw requests give 10 eligible samples.
	samples := cacheTestSamples(base, 12, .3, "gpt-6.1-sol", 0)
	now := base.Add(15 * time.Second)
	st = advanceProviderCacheProtection(st, p, samples, now)
	require.Equal(t, "suspect", st.Phase)
	require.Equal(t, 1, st.LowBatches)
	require.Equal(t, 10, st.SampleCount)
	for range 20 {
		st = advanceProviderCacheProtection(st, p, samples, now.Add(time.Second))
	}
	require.Equal(t, 1, st.LowBatches, "page/runner refresh cannot recount the same evidence")
	samples = append(samples, cacheTestSamples(base.Add(20*time.Second), 10, .4, "gpt-6.1-sol", 12)...)
	st = advanceProviderCacheProtection(st, p, samples, base.Add(35*time.Second))
	require.Equal(t, "cooling", st.Phase)
	require.Equal(t, 2, st.LowBatches)
	until := *st.CooldownUntil
	st = advanceProviderCacheProtection(st, p, samples, until.Add(-time.Second))
	require.Equal(t, "cooling", st.Phase)
	st = advanceProviderCacheProtection(st, p, samples, until)
	require.Equal(t, "probation", st.Phase)
	require.Equal(t, until, st.ObserveSince)
	st = advanceProviderCacheProtection(st, p, samples, until.Add(time.Second))
	require.Equal(t, 0, st.LowBatches)
	require.Equal(t, 0, st.SampleCount, "pre-cooldown evidence is never reused")
	healthy := cacheTestSamples(until.Add(2*time.Second), 12, .9, "gpt-6.1-sol", 30)
	st = advanceProviderCacheProtection(st, p, healthy, until.Add(20*time.Second))
	require.Equal(t, "observing", st.Phase)
}
func TestProviderCacheProtectionRejectsSparseOrAmbiguousEvidence(t *testing.T) {
	base := time.Now().Add(-time.Minute)
	p := DefaultProviderCacheProtectionPolicy()
	p.Enabled = true
	cases := map[string][]providerCacheSample{
		"three cold requests":              cacheTestSamples(base, 3, 0, "sol", 0),
		"token gate":                       cacheTestSamples(base, 20, 0, "sol", 0),
		"one session":                      cacheTestSamples(base, 30, 0, "sol", 0),
		"different sessions every request": cacheTestSamples(base, 30, 0, "sol", 0),
		"minor low-cache model":            append(cacheTestSamples(base, 22, .9, "sol", 0), cacheTestSamples(base, 7, .033, "luna", 30)...),
	}
	for i := range cases["token gate"] {
		cases["token gate"][i].Input = 2048
	}
	for i := range cases["one session"] {
		cases["one session"][i].Session = "single"
	}
	for i := range cases["different sessions every request"] {
		cases["different sessions every request"][i].Session = time.Unix(int64(i), 0).String()
	}
	for name, samples := range cases {
		t.Run(name, func(t *testing.T) {
			st := advanceProviderCacheProtection(ProviderCacheProtectionStatus{Phase: "observing", ObserveSince: base}, p, samples, base.Add(time.Minute))
			require.NotEqual(t, "cooling", st.Phase)
			require.Zero(t, st.LowBatches)
		})
	}
}
func TestProviderCacheProtectionExpiresStaleConfirmationAndUsesRecoveryHysteresis(t *testing.T) {
	p := DefaultProviderCacheProtectionPolicy()
	base := time.Now().Add(-2 * time.Hour)
	at := base
	st := ProviderCacheProtectionStatus{Phase: "suspect", ObserveSince: base, LowBatches: 1, LastBatchAt: &at}
	st = advanceProviderCacheProtection(st, p, cacheTestSamples(base.Add(time.Hour), 12, .3, "sol", 20), base.Add(time.Hour+time.Minute))
	require.Equal(t, 1, st.LowBatches, "an old low batch must expire")
	st = ProviderCacheProtectionStatus{Phase: "probation", ObserveSince: base}
	st = advanceProviderCacheProtection(st, p, cacheTestSamples(base, 12, .75, "sol", 0), base.Add(time.Minute))
	require.Equal(t, "probation", st.Phase, "75 percent stops low streak but does not pass 80 percent recovery")
	require.Zero(t, st.LowBatches)
}

func TestProviderCacheProtectionDoesNotPenalizeSparseSessions(t *testing.T) {
	p := DefaultProviderCacheProtectionPolicy()
	p.Enabled = true
	base := time.Now().Add(-30 * time.Minute)
	samples := cacheTestSamples(base, 12, 0, "sol", 0)
	// An account has 12 requests in 30 minutes, but each of the two sessions
	// returns only every 5 minutes. None is evidence of a warm-cache failure.
	for i := range samples {
		samples[i].At = base.Add(time.Duration(i/2)*5*time.Minute + time.Duration(i%2)*time.Second)
		samples[i].StartedAt = samples[i].At
	}
	st := advanceProviderCacheProtection(ProviderCacheProtectionStatus{Phase: "observing", ObserveSince: base}, p, samples, base.Add(26*time.Minute))
	require.Equal(t, "observing", st.Phase)
	require.Zero(t, st.SampleCount)
	require.Zero(t, st.LowBatches)
	require.Nil(t, st.HitRate)
}

func TestProviderCacheProtectionIdleRestartWarmsEachSessionAndModel(t *testing.T) {
	p := DefaultProviderCacheProtectionPolicy()
	base := time.Now().Add(-10 * time.Minute)
	st := ProviderCacheProtectionStatus{Phase: "observing", ObserveSince: base}
	// A consumed batch can anchor continuity, but its two sessions have gone
	// idle before this batch. The first returning turn from each is warmup.
	samples := cacheTestSamples(base, 12, .3, "sol", 0)
	st = advanceProviderCacheProtection(st, p, samples, base.Add(20*time.Second))
	require.Equal(t, 1, st.LowBatches)
	samples = append(samples, cacheTestSamples(base.Add(6*time.Minute), 10, 0, "sol", 12)...)
	st = advanceProviderCacheProtection(st, p, samples, base.Add(6*time.Minute+15*time.Second))
	require.Equal(t, 8, st.SampleCount)
	require.Equal(t, 1, st.LowBatches, "two returning cold turns cannot complete a second batch")
	// Another model has its own warmup even in these same active sessions.
	samples = append(samples, cacheTestSamples(base.Add(6*time.Minute+16*time.Second), 2, 0, "luna", 22)...)
	st = advanceProviderCacheProtection(st, p, samples, base.Add(6*time.Minute+20*time.Second))
	require.Equal(t, 8, st.SampleCount)
	samples = append(samples, cacheTestSamples(base.Add(6*time.Minute+21*time.Second), 2, 0, "sol", 24)...)
	st = advanceProviderCacheProtection(st, p, samples, base.Add(6*time.Minute+25*time.Second))
	require.Equal(t, 10, st.SampleCount)
	require.Equal(t, "cooling", st.Phase, "rapid followups provide a new independent low batch")
}

func TestProviderCacheProtectionIdleBoundaryAndUncertainTiming(t *testing.T) {
	p := DefaultProviderCacheProtectionPolicy()
	base := time.Now().Add(-15 * time.Minute)
	for _, tc := range []struct {
		name               string
		previousDuration   time.Duration
		startGap, duration time.Duration
		eligible           int
	}{
		{name: "at configured boundary", startGap: 240 * time.Second, eligible: 1},
		{name: "over configured boundary", startGap: 240*time.Second + time.Nanosecond},
		{name: "long prior response disguises idle gap", previousDuration: 8 * time.Minute, startGap: 10 * time.Minute},
		{name: "long current response", startGap: time.Minute, duration: 6 * time.Minute},
		{name: "overlapping requests", previousDuration: 2 * time.Minute, startGap: time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			samples := cacheTestSamples(base, 2, 0, "sol", 0)
			samples[1].Session = samples[0].Session
			samples[0].At = base.Add(tc.previousDuration)
			samples[1].StartedAt = base.Add(tc.startGap)
			samples[1].At = samples[1].StartedAt.Add(tc.duration)
			st := advanceProviderCacheProtection(ProviderCacheProtectionStatus{Phase: "observing", ObserveSince: base}, p, samples, base.Add(15*time.Minute))
			require.Equal(t, tc.eligible, st.SampleCount)
		})
	}
}
func TestProviderRawCacheUsageIsSeparateFromBillingAndUnknownZero(t *testing.T) {
	id := int64(7)
	a := &Account{ID: 3, ProviderID: &id}
	usage := rawProviderCacheUsage(a, 10000, 3000, true, false)
	require.Equal(t, int64(10000), usage.InputTokens)
	require.Equal(t, int64(3000), usage.CacheReadTokens)
	require.Nil(t, rawProviderCacheUsage(a, 10000, 0, false, false))
	require.NotNil(t, rawProviderCacheUsage(a, 10000, 0, true, false))
	require.Nil(t, rawProviderCacheUsage(a, 1000, 0, true, false))
	require.Nil(t, rawProviderCacheUsage(a, 10000, 0, true, true))
	require.Nil(t, rawProviderCacheUsage(a, 10000, 20000, true, false))
	require.NotEqual(t, ProviderCacheSessionHash(1, 2, "same"), ProviderCacheSessionHash(2, 2, "same"))
	require.NotEqual(t, ProviderCacheSessionHash(1, 2, "same"), ProviderCacheSessionHash(1, 3, "same"))
	u, ok := openAIUsageFromGJSON(gjson.Parse(`{"input_tokens":10000,"output_tokens":5}`))
	require.True(t, ok)
	require.False(t, u.CacheReadObserved)
	u, ok = openAIUsageFromGJSON(gjson.Parse(`{"input_tokens":10000,"input_tokens_details":{"cached_tokens":0}}`))
	require.True(t, ok)
	require.True(t, u.CacheReadObserved)
}
func TestProviderCachePolicyValidation(t *testing.T) {
	p := DefaultProviderCacheProtectionPolicy()
	require.NoError(t, p.Validate())
	require.False(t, p.Enabled)
	p.Enabled = true
	for _, bad := range []float64{-1, 0, 101, math.NaN(), math.Inf(1)} {
		q := p
		q.ThresholdPercent = bad
		require.Error(t, q.Validate())
	}
	p.RecoveryPercent = 69
	require.Error(t, p.Validate())
}

func TestProviderCachePolicyIdleLimitCompatibility(t *testing.T) {
	p := DefaultProviderCacheProtectionPolicy()
	p.Enabled = true
	p.MaxIdleSeconds = 0
	require.NoError(t, p.Validate())
	require.Equal(t, 240, p.normalized().MaxIdleSeconds, "omitted legacy limit gets the conservative default")
	for _, bad := range []int{-1, 1, 29, 86401} {
		p.MaxIdleSeconds = bad
		require.Error(t, p.Validate())
	}
	p.MaxIdleSeconds = 120
	require.NoError(t, p.Validate())
	require.Equal(t, 120, p.normalized().MaxIdleSeconds)
}
