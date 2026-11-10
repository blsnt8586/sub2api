package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
)

// ProviderAccountBindingWriter protects refreshes against edits made while the
// upstream list was being read. Provider refresh owns the linked account rate
// independently of the separate upstream billing probe switches.
type ProviderAccountBindingWriter interface {
	SyncProviderAccountBinding(context.Context, *Account, *int64, *int64, *string, *float64, *float64) (bool, error)
}

// Match full credentials only. Names, prefixes and masked keys cannot repair an
// identity. A conflicting/ambiguous credential must never select another key.
func matchProviderAccountKey(account *Account, keys []sub2api.APIKey) (*sub2api.APIKey, error) {
	secret := strings.TrimSpace(account.GetCredential("api_key"))
	var exact *sub2api.APIKey
	var byID *sub2api.APIKey
	for i := range keys {
		key := &keys[i]
		if account.ProviderAPIKeyID != nil && key.ID == *account.ProviderAPIKeyID {
			byID = key
		}
		for _, candidate := range []string{key.Key, key.LegacyKey} {
			if providerAPIKeysEquivalent(secret, candidate) {
				if exact != nil && exact.ID != key.ID {
					return nil, fmt.Errorf("account %d has ambiguous upstream key matches", account.ID)
				}
				exact = key
			}
		}
	}
	if exact != nil {
		return exact, nil
	}
	if byID != nil {
		value := byID.Key
		if value == "" {
			value = byID.LegacyKey
		}
		if secret != "" && value != "" && !strings.ContainsAny(value, "*…") && !strings.Contains(value, "...") {
			return nil, fmt.Errorf("account %d upstream key identity does not match credentials", account.ID)
		}
	}
	return byID, nil
}

// syncProviderBinding handles the production atomic path; narrow legacy test
// adapters can continue using the older binding-only interface.
func syncProviderBinding(ctx context.Context, repo Sub2APIAccountRepository, account *Account, keys []sub2api.APIKey, groups map[int64]sub2api.Group, ratesKnown bool) (handled, applied bool, err error) {
	writer, ok := repo.(ProviderAccountBindingWriter)
	if !ok {
		return false, false, nil
	}
	fresh, err := repo.GetByID(ctx, account.ID)
	if err != nil {
		return true, false, err
	}
	if fresh.ProviderID == nil || account.ProviderID == nil || *fresh.ProviderID != *account.ProviderID {
		return true, false, nil
	}
	key, err := matchProviderAccountKey(fresh, keys)
	if err != nil {
		return true, false, err
	}
	keyID := fresh.ProviderAPIKeyID
	var groupID *int64
	var name *string
	var multiplier, syncRate *float64
	if key != nil {
		keyID = &key.ID
		if binding, found := resolveProviderRemoteKeyGroup(*key, groups); found {
			groupID = &binding.id
			if binding.complete {
				name, multiplier = &binding.name, &binding.multiplier
				if ratesKnown {
					if rate, valid := upstreamBillingProbeSyncRate(map[string]any{"resolved_rate_multiplier": binding.multiplier}); valid {
						syncRate = &rate
					}
				}
			}
		}
	}
	applied, err = writer.SyncProviderAccountBinding(ctx, fresh, keyID, groupID, name, multiplier, syncRate)
	if err != nil || !applied {
		return true, applied, err
	}
	account.ProviderAPIKeyID, account.RemoteGroupID = keyID, groupID
	account.RemoteGroupName, account.RemoteGroupMultiplier = name, multiplier
	return true, true, nil
}
