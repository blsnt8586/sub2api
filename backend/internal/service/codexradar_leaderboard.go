package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const radarLeaderboardPath = "/data/codex-four-task-results.json"

var radarLeaderboardTasks = [...]string{"combined", "pompeii", "pelican", "candy"}

type radarLeaderboardMetrics struct {
	Cost    *float64 `json:"cost_usd"`
	Elapsed *float64 `json:"model_elapsed_seconds"`
}

type radarLeaderboardTask struct {
	radarLeaderboardMetrics
	Score    *float64 `json:"score"`
	Score100 *float64 `json:"score100"`
	Correct  *bool    `json:"correct"`
	Asset    struct {
		URL string `json:"url"`
	} `json:"asset"`
}

type radarLeaderboardRow struct {
	radarSelection
	Combined radarLeaderboardTask `json:"combined"`
	Pompeii  radarLeaderboardTask `json:"pompeii"`
	Pelican  radarLeaderboardTask `json:"pelican"`
	Candy    radarLeaderboardTask `json:"candy"`
}

type radarLeaderboardDimension struct {
	radarLeaderboardMetrics
	Score   float64 `json:"score"`
	Correct *bool   `json:"correct,omitempty"`
	Asset   string  `json:"asset_path,omitempty"`
}

type radarLeaderboardPoint struct {
	radarSelection
	radarLeaderboardDimension
	Sources    map[string]radarLeaderboardDimension `json:"source_scores"`
	ObservedAt time.Time                            `json:"observed_at"`
}

type radarLeaderboardData struct {
	Benchmark string                  `json:"benchmark"`
	Round     string                  `json:"round_id"`
	Published time.Time               `json:"score_snapshot_at"`
	ScoreMax  int                     `json:"score_max"`
	Weights   map[string]float64      `json:"task_weights"`
	Efforts   []string                `json:"efforts"`
	Points    []radarLeaderboardPoint `json:"points"`
	Expected  int                     `json:"expected"`
	Fresh     int                     `json:"fresh"`
}

func (s *CodexRadarService) fetchLeaderboard(ctx context.Context, prev *codexRadarSnapshot) *codexRadarSnapshot {
	ctx, cancel := context.WithTimeout(ctx, codexRadarFetchTimeout)
	defer cancel()
	raw, _, _, err := s.get(ctx, s.benchURL+radarLeaderboardPath, codexRadarMaxSummaryBytes)
	var data radarLeaderboardData
	if err == nil {
		data, err = decodeRadarLeaderboard(raw, time.Now().UTC())
	}
	if err != nil {
		slog.Warn("codexradar: leaderboard unavailable", "error", err)
		return nil
	}
	// A stale mirror response must not replace a more recent published round.
	if prev != nil {
		var previous radarLeaderboardData
		if json.Unmarshal(prev.intelligenceBytes, &previous) == nil && data.Published.Before(previous.Published) {
			return nil
		}
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	return &codexRadarSnapshot{intelligenceBytes: payload, fetchedAt: time.Now(), ok: true}
}

func decodeRadarLeaderboard(raw []byte, observed time.Time) (radarLeaderboardData, error) {
	var wire struct {
		Schema     string                `json:"schema"`
		Protocol   string                `json:"protocol"`
		Status     string                `json:"publication_status"`
		Round      string                `json:"round_id"`
		Published  time.Time             `json:"score_snapshot_at"`
		Max        float64               `json:"score_max"`
		Weights    map[string]float64    `json:"task_weights"`
		Efforts    []string              `json:"efforts"`
		Selections map[string][]string   `json:"model_efforts"`
		Rows       []radarLeaderboardRow `json:"rows"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return radarLeaderboardData{}, err
	}
	if wire.Schema != "codex-four-task-results/1" || wire.Protocol != "codex-four-weighted-150-v2" || wire.Status != "complete" || wire.Max != 150 || wire.Round == "" || wire.Published.IsZero() || len(wire.Rows) == 0 || len(wire.Rows) > 100 || len(wire.Efforts) == 0 || len(wire.Efforts) > 12 {
		return radarLeaderboardData{}, fmt.Errorf("invalid Codex Radar leaderboard metadata")
	}
	var max float64
	for _, name := range radarLeaderboardTasks {
		weight := wire.Weights[name]
		if weight <= 0 || weight > wire.Max {
			return radarLeaderboardData{}, fmt.Errorf("invalid leaderboard weight: %s", name)
		}
		max += weight
	}
	if max != wire.Max || len(wire.Weights) != len(radarLeaderboardTasks) {
		return radarLeaderboardData{}, fmt.Errorf("invalid leaderboard total weight")
	}
	efforts := make(map[string]bool, len(wire.Efforts))
	for _, effort := range wire.Efforts {
		if effort == "" || efforts[effort] {
			return radarLeaderboardData{}, fmt.Errorf("invalid leaderboard effort catalog")
		}
		efforts[effort] = true
	}
	remaining := make(map[radarSelection]bool, len(wire.Rows))
	for model, list := range wire.Selections {
		for _, effort := range list {
			selection := radarSelection{model, effort}
			if model == "" || !efforts[effort] || remaining[selection] || len(remaining) == len(wire.Rows) {
				return radarLeaderboardData{}, fmt.Errorf("invalid leaderboard selection catalog")
			}
			remaining[selection] = true
		}
	}
	if len(remaining) != len(wire.Rows) {
		return radarLeaderboardData{}, fmt.Errorf("incomplete leaderboard round")
	}
	result := radarLeaderboardData{
		Benchmark: wire.Protocol, Round: wire.Round, Published: wire.Published, ScoreMax: int(wire.Max),
		Weights: wire.Weights, Efforts: wire.Efforts, Expected: len(wire.Rows), Fresh: len(wire.Rows),
		Points: make([]radarLeaderboardPoint, 0, len(wire.Rows)),
	}
	for _, row := range wire.Rows {
		if !remaining[row.radarSelection] || row.Candy.Correct == nil {
			return radarLeaderboardData{}, fmt.Errorf("invalid leaderboard row: %v", row.radarSelection)
		}
		delete(remaining, row.radarSelection)
		candy := 0.0
		if *row.Candy.Correct {
			candy = 100
		}
		tasks := [...]radarLeaderboardTask{row.Combined, row.Pompeii, row.Pelican, row.Candy}
		scores := [...]*float64{row.Combined.Score, row.Pompeii.Score100, row.Pelican.Score, &candy}
		point := radarLeaderboardPoint{radarSelection: row.radarSelection, ObservedAt: observed, Sources: make(map[string]radarLeaderboardDimension, len(tasks))}
		var cost, elapsed float64
		completeCost, completeElapsed := true, true
		for i, name := range radarLeaderboardTasks {
			task, score := tasks[i], scores[i]
			if score == nil || *score < 0 || *score > 100 || (task.Cost != nil && *task.Cost < 0) || (task.Elapsed != nil && *task.Elapsed < 0) {
				return radarLeaderboardData{}, fmt.Errorf("invalid leaderboard task: %v %s", row.radarSelection, name)
			}
			part := radarLeaderboardDimension{radarLeaderboardMetrics: task.radarLeaderboardMetrics, Score: *score, Correct: task.Correct}
			if strings.HasPrefix(task.Asset.URL, "/assets/codex-four-task-") {
				part.Asset = task.Asset.URL
			}
			point.Sources[name] = part
			point.Score += *score * (wire.Weights[name] / 100)
			if task.Cost != nil {
				cost += *task.Cost
			} else {
				completeCost = false
			}
			if task.Elapsed != nil {
				elapsed += *task.Elapsed
			} else {
				completeElapsed = false
			}
		}
		if completeCost {
			point.Cost = &cost
		}
		if completeElapsed {
			point.Elapsed = &elapsed
		}
		result.Points = append(result.Points, point)
	}
	return result, nil
}
