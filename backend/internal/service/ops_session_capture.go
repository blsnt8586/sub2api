package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const OpsSessionSnapshotTTL = 72 * time.Hour

type opsErrorSessionCaptureKey struct{}

// The handler owns redaction and resource limits. WS errors must freeze their
// own turn's diagnostic context before a later frame replaces that body.
func WithOpsErrorSessionCapture(ctx context.Context, capture func(time.Time, int, string) string) context.Context {
	return context.WithValue(ctx, opsErrorSessionCaptureKey{}, capture)
}

func IsOpsSessionCredentialField(key string) bool {
	return isSensitiveKey(key) || IsSensitiveCredentialKey(key)
}

func (s *OpsService) SessionCaptureEnabled(ctx context.Context) bool {
	return s != nil && s.IsMonitoringEnabled(ctx) && s.OpsAdvancedSettingsSnapshot().CaptureErrorSessions
}

// Called only by the audited admin endpoint. Turning off capture stops new
// writes; existing snapshots stay available until their original deadline.
func (s *OpsService) GetErrorSessionSnapshot(ctx context.Context, id int64) (json.RawMessage, error) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	if s.opsRepo == nil {
		return nil, infraerrors.NotFound("OPS_ERROR_NOT_FOUND", "ops error log not found")
	}
	raw, err := s.opsRepo.GetErrorSessionSnapshot(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("OPS_ERROR_NOT_FOUND", "ops error log not found")
	}
	if err != nil {
		return nil, infraerrors.InternalServer("OPS_ERROR_LOAD_FAILED", "Failed to load session snapshot").WithCause(err)
	}
	return raw, nil
}
