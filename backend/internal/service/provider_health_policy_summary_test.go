//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestProviderHealthPolicySummaryBatchAndUnknown(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	svc := &RateLimitService{providerHealth: &ProviderRequestHealthService{db: db, cache: &providerHealthCacheSimulation{}}}
	mock.ExpectQuery("SELECT a.id").WithArgs(int64(1), int64(2), int64(3), int64(4)).WillReturnRows(
		sqlmock.NewRows([]string{"id", "provider_name", "policy"}).
			AddRow(int64(1), "synthetic-provider", `{"enabled":true,"account_failure_threshold":7,"window_seconds":600,"session_avoid_seconds":120}`).
			AddRow(int64(2), "synthetic-provider", `{"enabled":false}`).AddRow(int64(3), "synthetic-provider", nil).AddRow(int64(4), "synthetic-provider", `invalid`))
	states := svc.ProviderHealthPolicySummaries(context.Background(), []int64{1, 2, 3, 4})
	require.Equal(t, "enabled", states[1].State)
	require.Equal(t, 7, states[1].AccountFailureUsers)
	require.Equal(t, 600, states[1].WindowSeconds)
	require.Equal(t, "disabled", states[2].State)
	require.Equal(t, "unconfigured", states[3].State)
	require.Equal(t, "unknown", states[4].State)
	mock.ExpectQuery("SELECT a.id").WithArgs(int64(1)).WillReturnError(context.DeadlineExceeded)
	require.Nil(t, svc.ProviderHealthPolicySummaries(context.Background(), []int64{1}))
	require.Nil(t, svc.ProviderHealthPolicySummaries(context.Background(), nil))
	require.NoError(t, mock.ExpectationsWereMet())
}
