//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGetErrorLogByID_APIKeyPrefixAndUpstreamStatus(t *testing.T) {
	ctx := context.Background()
	_, _ = integrationDB.ExecContext(ctx, "TRUNCATE ops_error_logs RESTART IDENTITY CASCADE")
	repo := NewOpsRepository(integrationDB).(*opsRepository)

	var plainID int64
	err := integrationDB.QueryRowContext(ctx, `
		INSERT INTO ops_error_logs (
			error_phase, error_type, severity, status_code, created_at
		) VALUES (
			'upstream', 'upstream_error', 'error', 500, NOW()
		) RETURNING id`,
	).Scan(&plainID)
	require.NoError(t, err)

	plain, err := repo.GetErrorLogByID(ctx, plainID)
	require.NoError(t, err)
	require.Empty(t, plain.APIKeyPrefix)

	validID, err := repo.InsertErrorLog(ctx, &service.OpsInsertErrorLogInput{
		ErrorPhase:   "request",
		ErrorType:    "api_error",
		Severity:     "error",
		StatusCode:   402,
		CreatedAt:    time.Now(),
		APIKeyPrefix: "sk-valid",
	})
	require.NoError(t, err)

	valid, err := repo.GetErrorLogByID(ctx, validID)
	require.NoError(t, err)
	require.Equal(t, "sk-valid", valid.APIKeyPrefix)

	zero := 0
	credentialFailureID, err := repo.InsertErrorLog(ctx, &service.OpsInsertErrorLogInput{
		ErrorPhase:         "account_auth",
		ErrorType:          "upstream_error",
		Severity:           "error",
		StatusCode:         503,
		UpstreamStatusCode: &zero,
		CreatedAt:          time.Now(),
	})
	require.NoError(t, err)

	credentialFailure, err := repo.GetErrorLogByID(ctx, credentialFailureID)
	require.NoError(t, err)
	require.NotNil(t, credentialFailure.UpstreamStatusCode)
	require.Zero(t, *credentialFailure.UpstreamStatusCode)
}

func TestOpsSchedulingDiagnosticsRoundTrip(t *testing.T) {
	ctx := context.Background()
	repo := NewOpsRepository(integrationDB)
	now := time.Now().UTC().Truncate(time.Microsecond)
	elapsed := int64(12345)
	snapshot := &service.OpsSchedulingSnapshot{
		CandidatePoolSize:      5,
		Candidates:             []service.OpsSchedulingCandidate{{AccountID: 21, Reason: "user_health_avoidance", ExpiresAt: &now}, {AccountID: 22, Reason: "model_rate_limited"}},
		FailedUpstreamAttempts: 2, LastAccountID: 24, FinalAccountID: 24, Outcome: service.OpsForwardCompleted,
	}
	input := &service.OpsInsertErrorLogInput{ErrorPhase: "upstream", ErrorType: "upstream_error", Severity: "error", StatusCode: 200, CreatedAt: now, DurationMs: &elapsed, ProviderErrorCode: "upstream_stream_read_error", ProviderErrorType: "upstream_error", SchedulingDiagnostics: snapshot}
	id, err := repo.InsertErrorLog(ctx, input)
	require.NoError(t, err)
	detail, err := repo.GetErrorLogByID(ctx, id)
	require.NoError(t, err)
	require.Equal(t, &elapsed, detail.DurationMs)
	require.Equal(t, input.ProviderErrorCode, detail.ProviderErrorCode)
	require.Equal(t, input.ProviderErrorType, detail.ProviderErrorType)
	require.Equal(t, 5, detail.SchedulingDiagnostics.CandidatePoolSize)
	require.Equal(t, int64(24), detail.SchedulingDiagnostics.FinalAccountID)
	require.True(t, detail.SchedulingDiagnostics.Candidates[0].ExpiresAt.Equal(now))
	input.RequestID = "audit-batch-roundtrip"
	count, err := repo.BatchInsertErrorLogs(ctx, []*service.OpsInsertErrorLogInput{input})
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	var storedDuration int64
	var storedCode string
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT duration_ms,provider_error_code FROM ops_error_logs WHERE request_id=$1`, input.RequestID).Scan(&storedDuration, &storedCode))
	require.Equal(t, elapsed, storedDuration)
	require.Equal(t, input.ProviderErrorCode, storedCode)
}
