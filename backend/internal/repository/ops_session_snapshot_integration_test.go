//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOpsSessionSnapshotDurableExpiry(t *testing.T) {
	ctx := context.Background()
	writer := NewOpsRepository(integrationDB)
	now := time.Now().UTC().Truncate(time.Microsecond)
	input := func(at time.Time, payload string) *service.OpsInsertErrorLogInput {
		return &service.OpsInsertErrorLogInput{ErrorType: "invalid_request_error", ErrorPhase: "request", Severity: "P3", StatusCode: 400, RequestID: "snapshot-test", CreatedAt: at, SessionSnapshot: payload}
	}
	sample := `{"request_context":{"instructions":"private test instructions","input":[{"role":"developer","content":"first"},{"type":"function_call_output","output":"` + strings.Repeat("synthetic output ", 128*1024) + `"},{"role":"user","content":"last"}]}}`
	current := input(now.Add(-71*time.Hour), sample)
	inserted, err := writer.BatchInsertErrorLogs(ctx, []*service.OpsInsertErrorLogInput{current})
	require.NoError(t, err)
	require.EqualValues(t, 1, inserted)
	var currentID int64
	var expires time.Time
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT id,session_snapshot_expires_at FROM ops_error_logs WHERE request_id=$1 AND created_at=$2`, current.RequestID, current.CreatedAt).Scan(&currentID, &expires))
	require.True(t, expires.Equal(current.CreatedAt.Add(72*time.Hour)))
	expiredID, err := writer.InsertErrorLog(ctx, input(now.Add(-72*time.Hour), sample))
	require.NoError(t, err)
	plainID, err := writer.InsertErrorLog(ctx, input(now, ""))
	require.NoError(t, err)
	reader := NewOpsRepository(integrationDB)
	detail, err := reader.GetErrorLogByID(ctx, currentID)
	require.NoError(t, err)
	require.True(t, detail.HasSessionSnapshot)
	ordinary, err := json.Marshal(detail)
	require.NoError(t, err)
	require.NotContains(t, string(ordinary), "private test instructions")
	raw, err := reader.GetErrorSessionSnapshot(ctx, currentID)
	require.NoError(t, err)
	require.JSONEq(t, sample, string(raw))
	for _, id := range []int64{expiredID, plainID} {
		raw, err = reader.GetErrorSessionSnapshot(ctx, id)
		require.NoError(t, err)
		require.Nil(t, raw)
		detail, err = reader.GetErrorLogByID(ctx, id)
		require.NoError(t, err)
		require.False(t, detail.HasSessionSnapshot)
	}
	count, err := reader.ClearExpiredErrorSessionSnapshots(ctx, 500)
	require.NoError(t, err)
	require.Positive(t, count)
	var cleared bool
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT session_snapshot IS NULL AND session_snapshot_expires_at IS NULL FROM ops_error_logs WHERE id=$1`, expiredID).Scan(&cleared))
	require.True(t, cleared)
	raw, err = reader.GetErrorSessionSnapshot(ctx, currentID)
	require.NoError(t, err)
	require.JSONEq(t, sample, string(raw))
}
