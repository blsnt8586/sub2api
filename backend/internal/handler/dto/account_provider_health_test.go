package dto

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestAccountProviderHealthFullAndLiteProjection(t *testing.T) {
	id := int64(18)
	account := AccountFromServiceShallow(&service.Account{ID: 1, ProviderID: &id})
	require.Equal(t, &id, account.ProviderID)
	account.ProviderHealth = &service.ProviderHealthPolicySummary{ProviderName: "synthetic-provider", State: "enabled", AccountFailureUsers: 3}
	lite := AccountListItemFromAccount(account)
	require.Equal(t, account.ProviderID, lite.ProviderID)
	require.Equal(t, account.ProviderHealth, lite.ProviderHealth)
	manual := AccountListItemFromAccount(AccountFromServiceShallow(&service.Account{ID: 2}))
	require.Nil(t, manual.ProviderID)
	require.Nil(t, manual.ProviderHealth)
}
