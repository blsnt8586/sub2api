//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sub2api"
	"github.com/stretchr/testify/require"
)

func TestNewAPIProviderAuthenticationValidation(t *testing.T) {
	s := &Sub2APIProviderService{encryptor: providerAuthTestEncryptor{}, providerTokenKeyConfigured: true}
	token := "browser-session-secret"
	_, err := s.prepareCreateProviderAuth(&CreateProviderInput{ProviderType: "newapi", AuthMode: domain.Sub2APIProviderAuthModeBrowserSession, AccessToken: &token})
	require.ErrorContains(t, err, "credentials are missing")
	prepared, err := s.prepareCreateProviderAuth(&CreateProviderInput{ProviderType: "newapi", AuthMode: domain.Sub2APIProviderAuthModeBrowserSession, AccessToken: &token, RefreshToken: &token})
	require.NoError(t, err)
	require.Equal(t, "encrypted:browser-session-secret", *prepared.accessEncrypted)
	require.Equal(t, "encrypted:browser-session-secret", *prepared.refreshEncrypted)
	require.NotNil(t, prepared.expiresAt)
	existing := &ent.Sub2APIProvider{ProviderType: "newapi", AuthMode: domain.Sub2APIProviderAuthModeBrowserSession, AccessTokenEncrypted: prepared.accessEncrypted, RefreshTokenEncrypted: prepared.refreshEncrypted}
	update, err := s.prepareUpdateProviderAuth(existing, &UpdateProviderInput{})
	require.NoError(t, err)
	require.Nil(t, update.AccessTokenEncrypted)
	require.False(t, update.TokenPairUpdated)
	rotated := "rotated"
	update, err = s.prepareUpdateProviderAuth(existing, &UpdateProviderInput{AccessToken: &rotated})
	require.ErrorContains(t, err, "credentials are missing")
	rotatedExisting := &ent.Sub2APIProvider{ProviderType: "newapi", AuthMode: domain.Sub2APIProviderAuthModeBrowserSession, AccessTokenEncrypted: prepared.accessEncrypted, RefreshTokenEncrypted: prepared.refreshEncrypted}
	update, err = s.prepareUpdateProviderAuth(rotatedExisting, &UpdateProviderInput{AccessToken: &rotated})
	require.ErrorContains(t, err, "credentials are missing")
	update, err = s.prepareUpdateProviderAuth(existing, &UpdateProviderInput{AccessToken: &rotated, RefreshToken: &rotated})
	require.NoError(t, err)
	require.Equal(t, "encrypted:rotated", *update.AccessTokenEncrypted)
	require.Equal(t, "encrypted:rotated", *update.RefreshTokenEncrypted)
	noCookieExisting := &ent.Sub2APIProvider{ProviderType: "newapi", AuthMode: domain.Sub2APIProviderAuthModeBrowserSession, AccessTokenEncrypted: prepared.accessEncrypted}
	update, err = s.prepareUpdateProviderAuth(noCookieExisting, &UpdateProviderInput{})
	require.NoError(t, err)
	require.False(t, update.ClearRefreshToken)
	for _, input := range []CreateProviderInput{{ProviderType: "newapi", AuthMode: "token_pair", AccessToken: &token, RefreshToken: &token}, {ProviderType: "sub2api", AuthMode: "access_token", AccessToken: &token}} {
		_, err = s.prepareCreateProviderAuth(&input)
		require.ErrorIs(t, err, ErrInvalidProviderAuth)
	}
	s.providerTokenKeyConfigured = false
	_, err = s.prepareCreateProviderAuth(&CreateProviderInput{ProviderType: "newapi", AuthMode: domain.Sub2APIProviderAuthModeBrowserSession, AccessToken: &token, RefreshToken: &token})
	require.ErrorContains(t, err, "provider_token_key")
}

func TestNewAPISwitchToAccessTokenDiscardsBrowserCookie(t *testing.T) {
	s := &Sub2APIProviderService{encryptor: providerAuthTestEncryptor{}, providerTokenKeyConfigured: true}
	p := newAPIRefreshTestProvider("https://upstream.example")
	mode, token, cookie := domain.Sub2APIProviderAuthModeAccessToken, "new-bearer", "unused-cookie"
	_, err := s.prepareUpdateProviderAuth(p, &UpdateProviderInput{AuthMode: &mode})
	require.Error(t, err)
	update, err := s.prepareUpdateProviderAuth(p, &UpdateProviderInput{AuthMode: &mode, AccessToken: &token, RefreshToken: &cookie})
	require.NoError(t, err)
	require.Equal(t, "encrypted:new-bearer", *update.AccessTokenEncrypted)
	require.True(t, update.ClearRefreshToken)
	require.Nil(t, update.RefreshTokenEncrypted)
	require.Nil(t, update.AccessTokenExpiresAt)
	require.True(t, update.TokenPairUpdated)
}

func TestNewAPIProviderIdentity(t *testing.T) {
	for _, tt := range []struct {
		protocol, mode, identity string
		valid                    bool
	}{
		{"newapi", "password", "username", true}, {"newapi", "access_token", "42", true}, {"newapi", "browser_session", "42", true}, {"newapi", "browser_session", "user@example.com", false}, {"newapi", "access_token", "user@example.com", false}, {"newapi", "access_token", "0", false}, {"newapi", "access_token", "-1", false},
		{"sub2api", "password", "user@example.com", true}, {"sub2api", "password", "username", false}, {"sub2api", "token_pair", "user@example.com", true}, {"newapi", "token_pair", "user@example.com", false},
	} {
		t.Run(tt.protocol+tt.mode+tt.identity, func(t *testing.T) {
			err := validateProviderIdentity(tt.protocol, tt.mode, tt.identity)
			if tt.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestNewAPIProviderOverviewUsesActualConsumption(t *testing.T) {
	for _, tc := range []struct {
		name, quota, usedQuota               string
		divisor, balance, consumed, credited float64
	}{
		{"custom divisor", "1000000", "750000", 2, 1, .75, 1.75},
		{"wallet screenshot", "10020000", "69980000", 1, 20.04, 139.96, 160},
		{"empty wallet", "0", "0", 1, 0, 0, 0},
		{"exhausted wallet", "0", "80000000", 1, 0, 160, 160},
		{"overdraft", "-500000", "1500000", 1, -1, 3, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var profileRequests int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/status":
					_, _ = w.Write([]byte(`{"success":true,"data":{"quota_per_unit":500000}}`))
				case "/api/user/self":
					profileRequests++
					require.Equal(t, "Bearer management-secret", r.Header.Get("Authorization"))
					_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"id": 42, "quota": json.Number(tc.quota), "used_quota": json.Number(tc.usedQuota)}})
				case "/api/user/self/groups":
					_, _ = w.Write([]byte(`{"success":true,"data":{"default":{"ratio":0.3,"desc":"effective"}}}`))
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			encrypted := "encrypted:management-secret"
			p := &ent.Sub2APIProvider{ID: 5, ProviderType: domain.ProviderTypeNewAPI, BaseURL: server.URL, Email: "42", AuthMode: "access_token", AccessTokenEncrypted: &encrypted}
			client, err := newAuthedSub2APIProviderClient(context.Background(), p, &providerAuthTestRepo{}, sub2api.NewTokenCache(), providerAuthTestEncryptor{})
			require.NoError(t, err)
			groups, err := client.GetGroups(context.Background(), "")
			require.NoError(t, err)
			before := profileRequests
			overview, err := collectSub2APIProviderRemoteOverview(context.Background(), p.ID, client, groups, tc.divisor, "test", p.CreatedAt)
			require.NoError(t, err)
			require.Equal(t, before+1, profileRequests, "one coherent wallet snapshot per refresh")
			require.InDelta(t, tc.balance, overview.Balance, 1e-9)
			require.InDelta(t, tc.consumed, overview.Usage.TotalConsumed, 1e-9)
			require.InDelta(t, tc.credited, overview.Usage.TotalRecharged, 1e-9, "balance + lifetime consumption, with one currency divisor")
			require.True(t, overview.Usage.FundingSummaryAvailable)
			require.Equal(t, "balance_plus_consumed", overview.Usage.FundingSummarySource)
			require.Nil(t, overview.Usage.FundingSummaryError)
			require.Zero(t, overview.Usage.OrderRecharged)
			require.Zero(t, overview.Usage.RedeemRecharged)
			require.False(t, overview.Usage.DashboardAvailable)
			require.Equal(t, .3, overview.Groups[0].EffectiveMultiplier)
		})
	}
}

func TestNewAPIProviderCreditedAmountTracksWalletRefresh(t *testing.T) {
	quota, used := 20.04, 139.96
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status":
			_, _ = w.Write([]byte(`{"success":true,"data":{"quota_per_unit":500000}}`))
		case "/api/user/self":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"id": 42, "quota": quota * 500000, "used_quota": used * 500000}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := sub2api.NewClient(server.URL, "42", "")
	require.NoError(t, client.ConfigureNewAPI("management-secret"))
	read := func() *Sub2APIProviderRemoteOverview {
		t.Helper()
		result, err := collectSub2APIProviderRemoteOverview(context.Background(), 5, client, nil, 1, "control_probe", time.Now())
		require.NoError(t, err)
		return result
	}
	first := read()
	require.InDelta(t, 160, first.Usage.TotalRecharged, 1e-9)
	quota, used = 10.04, 149.96
	afterConsumption := read()
	require.InDelta(t, 10.04, afterConsumption.Balance, 1e-9)
	require.InDelta(t, 149.96, afterConsumption.Usage.TotalConsumed, 1e-9)
	require.InDelta(t, 160, afterConsumption.Usage.TotalRecharged, 1e-9, "consumption alone does not change lifetime funding")
	quota = 50.04
	afterRecharge := read()
	require.InDelta(t, 200, afterRecharge.Usage.TotalRecharged, 1e-9, "new credit appears on the next ordinary wallet refresh")
	require.InDelta(t, 160, first.Usage.TotalRecharged, 1e-9, "refresh must not mutate previously cached snapshots")
}
