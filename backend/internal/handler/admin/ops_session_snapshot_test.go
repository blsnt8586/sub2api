package admin

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type snapshotTestSettings struct{ service.SettingRepository }

func (snapshotTestSettings) GetValue(context.Context, string) (string, error) {
	return "", service.ErrSettingNotFound
}
func (snapshotTestSettings) Set(context.Context, string, string) error { return nil }

func (snapshotTestSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingKeyOpsAdvancedSettings: `{"capture_error_sessions":true}`}, nil
}

type snapshotDetailRepo struct {
	service.OpsRepository
	row *service.OpsErrorLogDetail
}

func (repo snapshotDetailRepo) GetErrorLogByID(context.Context, int64) (*service.OpsErrorLogDetail, error) {
	return repo.row, nil
}

func (repo snapshotDetailRepo) GetErrorSessionSnapshot(context.Context, int64) (json.RawMessage, error) {
	return json.RawMessage(`{"text_preview":"sample-text"}`), nil
}

func TestOpsSessionSnapshotRequiresExplicitRead(t *testing.T) {
	uid := int64(26)
	now := time.Now().Truncate(time.Microsecond)
	row := &service.OpsErrorLogDetail{HasSessionSnapshot: true, OpsErrorLog: service.OpsErrorLog{ID: 4, RequestID: "test-id", CreatedAt: now, UserID: &uid}}
	svc := service.NewOpsService(snapshotDetailRepo{row: row}, snapshotTestSettings{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	t.Cleanup(func() { svc.SetMonitoringEnabled(false) })
	h := NewOpsHandler(svc)
	r := gin.New()
	r.GET("/errors/:id", h.GetErrorLogByID)
	r.GET("/errors/:id/session-snapshot", h.GetErrorSessionSnapshot)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	ordinary := get("/errors/4")
	require.Equal(t, 200, ordinary.Code)
	require.Contains(t, ordinary.Body.String(), `"has_session_snapshot":true`)
	require.NotContains(t, ordinary.Body.String(), "sample-text")
	view := get("/errors/4/session-snapshot")
	require.Equal(t, 200, view.Code)
	require.Contains(t, view.Body.String(), "sample-text")
	require.Contains(t, view.Header().Get("Cache-Control"), "no-store")
	svc.SetMonitoringEnabled(false)
	require.NotEqual(t, 200, get("/errors/4/session-snapshot").Code)
	svc.SetMonitoringEnabled(true)
	require.Contains(t, get("/errors/4/session-snapshot").Body.String(), `"text_preview":"sample-text"`)
}
