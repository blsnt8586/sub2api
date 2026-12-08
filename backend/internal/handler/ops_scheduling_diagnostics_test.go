package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpsMiddlewarePersistsDiagnosticsAndProviderCodeAfterQueueSanitization(t *testing.T) {
	setupOpsErrorLogTestQueue(t, 2)
	repo := &ingressRejectOpsRepo{}
	ops := service.NewOpsService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(OpsErrorLoggerMiddleware(ops))
	router.POST("/v1/responses", func(c *gin.Context) {
		service.RecordOpsSchedulingPool(c.Request.Context(), 5)
		service.RecordOpsSchedulingDecision(c.Request.Context(), 11, "user_health_avoidance", nil)
		c.Set(opsAccountIDKey, int64(12))
		c.Set(service.OpsUpstreamErrorsKey, []*service.OpsUpstreamErrorEvent{{AccountID: 11, UpstreamStatusCode: 502, UpstreamResponseBody: `{"type":"error","code":"upstream_stream_read_error"}`}})
		service.SetOpsForwardOutcome(c, service.OpsForwardCompleted)
		c.JSON(200, gin.H{"status": "completed"})
	})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/responses", nil))
	job := <-opsErrorLogQueue
	require.Nil(t, job.entry.UpstreamErrors)
	require.NotNil(t, job.entry.DurationMs)
	require.Equal(t, "upstream_stream_read_error", job.entry.ProviderErrorCode)
	require.Equal(t, int64(12), job.entry.SchedulingDiagnostics.FinalAccountID)
	require.Equal(t, 1, job.entry.SchedulingDiagnostics.FailedUpstreamAttempts)
	// Run the actual service's second validation pass, not just a repository insert.
	flushOpsErrorLogBatch([]opsErrorLogJob{job})
	require.Len(t, repo.entries, 1)
	require.Equal(t, "upstream_stream_read_error", repo.entries[0].ProviderErrorCode)
	require.NotNil(t, repo.entries[0].DurationMs)
	require.Equal(t, 5, repo.entries[0].SchedulingDiagnostics.CandidatePoolSize)
	require.Equal(t, service.OpsForwardCompleted, repo.entries[0].SchedulingDiagnostics.Outcome)
}
