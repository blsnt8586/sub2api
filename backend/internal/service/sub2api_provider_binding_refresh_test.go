//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
	"github.com/stretchr/testify/require"
)

type bindingRefreshRepo struct {
	Sub2APIAccountRepository
	account              *Account
	applied              bool
	keyID, groupID       *int64
	multiplier, syncRate *float64
}

func (r *bindingRefreshRepo) GetByID(context.Context, int64) (*Account, error) { return r.account, nil }
func (r *bindingRefreshRepo) SyncProviderAccountBinding(_ context.Context, _ *Account, keyID, groupID *int64, _ *string, multiplier, syncRate *float64) (bool, error) {
	r.keyID, r.groupID, r.multiplier, r.syncRate = keyID, groupID, multiplier, syncRate
	return r.applied, nil
}
func TestProviderBindingRefreshRepairsKeyAndSyncsRateIndependently(t *testing.T) {
	providerID, oldKey := int64(18), int64(65120)
	for _, tc := range []struct {
		name                    string
		enabled, known, applied bool
		rate                    float64
		wantRate                bool
	}{
		{"enabled", true, true, true, .15, true},
		{"billing switches disabled", false, true, true, .15, true},
		{"rate overrides unavailable", true, false, true, .15, false},
		{"invalid rate", true, true, true, 101, false},
		{"concurrent edit", true, true, false, .15, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := Account{ID: 457, ProviderID: &providerID, ProviderAPIKeyID: &oldKey,
				Credentials: map[string]any{"api_key": "sk-test-exact-key"}, Extra: map[string]any{UpstreamBillingRateSyncEnabledExtraKey: tc.enabled, UpstreamBillingProbeEnabledExtraKey: tc.enabled}, UpdatedAt: time.Now()}
			fresh := account
			repo := &bindingRefreshRepo{account: &fresh, applied: tc.applied}
			keys := []sub2api.APIKey{{ID: 50763, Key: "sk-test-exact-key", GroupID: 151}}
			handled, applied, err := syncProviderBinding(context.Background(), repo, &account, keys, map[int64]sub2api.Group{151: {ID: 151, Name: "Enterprise", RateMultiplier: tc.rate}}, tc.known)
			require.NoError(t, err)
			require.True(t, handled)
			require.Equal(t, tc.applied, applied)
			require.Equal(t, int64(50763), *repo.keyID)
			require.Equal(t, tc.wantRate, repo.syncRate != nil)
			if tc.applied {
				require.Equal(t, int64(50763), *account.ProviderAPIKeyID)
			} else {
				require.Equal(t, oldKey, *account.ProviderAPIKeyID)
			}
		})
	}
}
func TestProviderBindingKeyMatchRequiresUniqueFullKey(t *testing.T) {
	id := int64(9)
	account := &Account{ID: 1, ProviderAPIKeyID: &id, Credentials: map[string]any{"api_key": "sk-test-full"}}
	key, err := matchProviderAccountKey(account, []sub2api.APIKey{{ID: 10, Key: "sk-test-full"}, {ID: 11, LegacyKey: "sk-test-full"}})
	require.Error(t, err)
	require.Nil(t, key)
	key, err = matchProviderAccountKey(account, []sub2api.APIKey{{ID: 10, Name: "same name", Key: "sk-...full"}})
	require.NoError(t, err)
	require.Nil(t, key)
	_, err = matchProviderAccountKey(account, []sub2api.APIKey{{ID: 9, Key: "sk-test-other"}})
	require.Error(t, err)
	key, err = matchProviderAccountKey(account, []sub2api.APIKey{{ID: 10, Key: "test-full"}})
	require.NoError(t, err)
	require.Equal(t, int64(10), key.ID, "New API may omit the sk- prefix")
	key, err = matchProviderAccountKey(account, []sub2api.APIKey{{ID: 9, Key: "sk-...full"}})
	require.NoError(t, err)
	require.Equal(t, int64(9), key.ID, "known identity can use a masked list, but cannot repair a different ID")
}

func (r *bindingRefreshRepo) ListByProviderID(context.Context, int64) ([]Account, error) {
	return []Account{*r.account}, nil
}

func TestProviderBindingControlRefreshUpdatesRateAndTargetTogether(t *testing.T) {
	providerID, oldKey := int64(18), int64(65120)
	repo := &bindingRefreshRepo{
		applied: true,
		account: &Account{ID: 457, ProviderID: &providerID, ProviderAPIKeyID: &oldKey, Platform: PlatformOpenAI,
			Credentials: map[string]any{"api_key": "sk-test-exact-key"},
			Extra:       map[string]any{UpstreamBillingRateSyncEnabledExtraKey: true, UpstreamBillingProbeEnabledExtraKey: true}},
	}
	targets := &controlBindingProbeRepoStub{targets: []*ent.Sub2APIProviderProbeTarget{{ID: 1, AccountID: 457, ProviderID: 18, ProviderAPIKeyID: &oldKey}}}
	svc := &Sub2APIProviderProbeService{accountRepo: repo, probeRepo: targets}
	result, err := svc.syncControlProbeBindingsLocked(context.Background(), 18,
		[]sub2api.APIKey{{ID: 50763, Key: "sk-test-exact-key", GroupID: 151}},
		[]sub2api.Group{{ID: 151, Name: "Enterprise", RateMultiplier: .25}}, map[int64]float64{151: .15}, true)
	require.NoError(t, err)
	require.Equal(t, 1, result.AccountsUpdated)
	require.Equal(t, 1, result.TargetsUpdated)
	require.InDelta(t, .15, *repo.syncRate, 1e-9, "user-specific base rate must override catalog rate")
	require.Equal(t, int64(50763), *targets.updates[0].keyID)
	require.Equal(t, int64(151), *targets.updates[0].groupID)
}
