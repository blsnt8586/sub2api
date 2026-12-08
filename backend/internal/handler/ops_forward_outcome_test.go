//go:build unit

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpsForwardOutcomeNeverRecoversAnUnfinished200(t *testing.T) {
	for _, outcome := range []service.OpsForwardOutcome{service.OpsForwardFailed, service.OpsForwardCancelled, service.OpsForwardUnknown, service.OpsForwardCompleted} {
		t.Run(string(outcome), func(t *testing.T) {
			setupOpsErrorLogTestQueue(t, 2)
			ops := service.NewOpsService(&ingressRejectOpsRepo{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			router := gin.New()
			router.Use(OpsErrorLoggerMiddleware(ops))
			router.POST("/v1/responses", func(c *gin.Context) {
				c.Set(service.OpsUpstreamErrorsKey, []*service.OpsUpstreamErrorEvent{{AccountID: 1, UpstreamStatusCode: 429, Message: "The service is busy. Please retry later."}})
				service.SetOpsForwardOutcome(c, outcome)
				// Reproduce server45: only earlier bytes reached the writer,
				// the terminal response.failed frame could not be captured.
				c.Data(200, "text/event-stream", []byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"))
			})
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/responses", nil))
			require.Equal(t, 200, recorder.Code)
			if outcome == service.OpsForwardCompleted {
				require.Equal(t, int64(1), OpsErrorLogQueueLength())
				job := <-opsErrorLogQueue
				require.Contains(t, job.entry.ErrorMessage, "Recovered")
			} else {
				for len(opsErrorLogQueue) > 0 {
					job := <-opsErrorLogQueue
					require.NotContains(t, job.entry.ErrorMessage, "Recovered")
					require.GreaterOrEqual(t, job.entry.StatusCode, 400)
					if outcome == service.OpsForwardCancelled {
						require.NotNil(t, job.entry.UpstreamStatusCode)
						require.Equal(t, http.StatusTooManyRequests, *job.entry.UpstreamStatusCode, "retain the actual upstream status instead of replacing it with synthetic 499")
					}
				}
			}
		})
	}
}

func TestOpsCancelledOutcomeDoesNotInventUpstream499(t *testing.T) {
	setupOpsErrorLogTestQueue(t, 2)
	settings := &opsAdvancedSettingsRepoStub{advanced: `{"ignore_context_canceled":false}`}
	ops := service.NewOpsService(&ingressRejectOpsRepo{}, settings, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(OpsErrorLoggerMiddleware(ops))
	router.POST("/v1/responses", func(c *gin.Context) {
		service.SetOpsForwardOutcome(c, service.OpsForwardCancelled)
		c.Data(http.StatusOK, "text/event-stream", []byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"))
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/responses", nil))

	require.Equal(t, http.StatusOK, recorder.Code, "the app's synthetic 499 is telemetry, not the already-committed wire status")
	require.Equal(t, int64(1), OpsErrorLogQueueLength())
	job := <-opsErrorLogQueue
	require.Equal(t, statusClientClosedRequest, job.entry.StatusCode)
	require.Nil(t, job.entry.UpstreamStatusCode, "a local/request cancellation must not be recorded as upstream HTTP 499")
	require.Nil(t, job.entry.UpstreamErrorMessage)
}
