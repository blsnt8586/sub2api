//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

const radarLeaderboardFixture = `{
  "schema":"codex-four-task-results/1","protocol":"codex-four-weighted-150-v2",
  "publication_status":"complete","round_id":"test-round","score_snapshot_at":"2026-11-18T17:26:26Z",
  "score_max":150,"task_weights":{"combined":60,"pompeii":45,"pelican":22.5,"candy":22.5},
  "efforts":["high","low"],"model_efforts":{"gpt-6.1-sol":["low"]},
  "rows":[{"model":"gpt-6.1-sol","effort":"low",
    "combined":{"score":50,"cost_usd":0.25,"model_elapsed_seconds":60},
    "pompeii":{"score100":80,"cost_usd":0.25,"model_elapsed_seconds":120},
    "pelican":{"score":40,"cost_usd":0.25,"model_elapsed_seconds":240},
    "candy":{"correct":false,"cost_usd":0,"model_elapsed_seconds":60}
  }]
}`

func TestCodexRadarLeaderboardSync(t *testing.T) {
	var response atomic.Value
	response.Store(radarLeaderboardFixture)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != radarLeaderboardPath {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(response.Load().(string)))
	}))
	defer srv.Close()
	s := NewCodexRadarService()
	s.benchURL = srv.URL
	s.minRetry = 0
	s.EnsureFresh(context.Background())
	first := s.DataSnapshot()
	require.True(t, first.Available)
	var data radarLeaderboardData
	require.NoError(t, json.Unmarshal(first.Intelligence, &data))
	require.Equal(t, 1, data.Fresh)
	p := data.Points[0]
	require.Equal(t, 75.0, p.Score)
	require.NotNil(t, p.Cost)
	require.Equal(t, 0.75, *p.Cost)
	require.NotNil(t, p.Elapsed)
	require.Equal(t, 480.0, *p.Elapsed)
	require.NotNil(t, p.Sources["candy"].Correct)
	require.False(t, *p.Sources["candy"].Correct)

	for _, body := range []string{
		strings.Replace(radarLeaderboardFixture, `"complete"`, `"provisional"`, 1),
		strings.Replace(radarLeaderboardFixture, `["low"]`, `["high","low"]`, 1),
		strings.Replace(radarLeaderboardFixture, `2026-11-18`, `2026-11-17`, 1),
		"bad gateway",
	} {
		response.Store(body)
		s.forceRefresh(context.Background())
		require.Equal(t, first, s.DataSnapshot(), "an invalid or older publication must not replace the cache")
	}
}

func TestCodexRadarLeaderboardLive(t *testing.T) {
	if os.Getenv("RADAR_LIVE_TEST") != "1" {
		t.Skip("explicit live verification only")
	}
	s := NewCodexRadarService()
	s.EnsureFresh(context.Background())
	snap := s.DataSnapshot()
	require.True(t, snap.Available)
	var data radarLeaderboardData
	require.NoError(t, json.Unmarshal(snap.Intelligence, &data))
	require.NotEmpty(t, data.Points)
	t.Logf("round=%s points=%d/%d", data.Round, data.Fresh, data.Expected)
}
