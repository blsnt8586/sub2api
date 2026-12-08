package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpsSessionCaptureWriteChecksConsentAfterQueueDelay(t *testing.T) {
	svc := &OpsService{opsRepo: &opsRepoMock{}}
	cfg := defaultOpsAdvancedSettings()
	cfg.CaptureErrorSessions = true
	svc.storeAdvancedSettingsSnapshot(cfg)
	entry := &OpsInsertErrorLogInput{ErrorPhase: "request", SessionSnapshot: `{"input_items":2}`, CreatedAt: time.Now()}
	ctx := context.Background()
	require.True(t, svc.SessionCaptureEnabled(ctx))
	cfg.CaptureErrorSessions = false
	svc.storeAdvancedSettingsSnapshot(cfg)
	prepared, ok, err := svc.prepareErrorLogInput(ctx, entry)
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, prepared.SessionSnapshot)
}

func TestLegacyPreviewSettingDoesNotEnableFullContext(t *testing.T) {
	var settings OpsAdvancedSettings
	require.NoError(t, json.Unmarshal([]byte(`{"capture_encrypted_context_errors":true}`), &settings))
	require.False(t, settings.CaptureErrorSessions)
	require.NoError(t, json.Unmarshal([]byte(`{"capture_error_sessions":true}`), &settings))
	require.True(t, settings.CaptureErrorSessions)
}

func TestOpsAllErrorSessionCaptureDefaultsAndExplicitDisable(t *testing.T) {
	for _, raw := range []string{`{}`, `{"capture_full_encrypted_error_context":false}`, `{"capture_encrypted_context_errors":false}`} {
		cfg := defaultOpsAdvancedSettings()
		require.NoError(t, json.Unmarshal([]byte(raw), cfg))
		require.True(t, cfg.CaptureErrorSessions)
	}
	cfg := defaultOpsAdvancedSettings()
	require.NoError(t, json.Unmarshal([]byte(`{"capture_error_sessions":false}`), cfg))
	require.False(t, cfg.CaptureErrorSessions)
}
