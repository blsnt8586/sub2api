package service

import (
	"encoding/json"
	"errors"
)

// Guga saves are practice data. They never authorize real balance rewards.
// The shape guard rejects unknown versions and broken simulation state before
// replacing a cloud save. Gameplay outcomes remain client-side claims.
func validateTokenParkGugaProgress(raw string) error {
	var save struct {
		Version      int     `json:"version"`
		RulesVersion int     `json:"rulesVersion"`
		Stage        int     `json:"stage"`
		Elapsed      float64 `json:"elapsed"`
		Total        float64 `json:"total"`
		BestScore    int64   `json:"bestScore"`
		Completed    bool    `json:"completed"`
		State        struct {
			LevelID int    `json:"levelId"`
			Status  string `json:"status"`
			Score   int64  `json:"score"`
			Player  *struct {
				HP              float64 `json:"hp"`
				MaxHP           float64 `json:"maxHp"`
				X               float64 `json:"x"`
				Z               float64 `json:"z"`
				CrewCount       int     `json:"crewCount"`
				ProjectileCount int     `json:"projectileCount"`
				Weapon          string  `json:"weapon"`
				BombCharges     int     `json:"bombCharges"`
			} `json:"player"`
			Enemies   []json.RawMessage `json:"enemies"`
			Gates     []json.RawMessage `json:"gates"`
			Obstacles []json.RawMessage `json:"obstacles"`
			Pickups   []json.RawMessage `json:"pickups"`
			Bullets   []json.RawMessage `json:"bullets"`
			Events    []json.RawMessage `json:"events"`
			Segments  []json.RawMessage `json:"segments"`
			Hazards   []json.RawMessage `json:"hazards"`
		} `json:"state"`
	}
	invalid := errors.New("invalid or unsupported guga progress")
	if err := json.Unmarshal([]byte(raw), &save); err != nil {
		return invalid
	}
	s, p := save.State, save.State.Player
	if save.Version != 1 || save.RulesVersion != 18 || save.Stage < 1 || save.Stage > 50 || s.LevelID != save.Stage ||
		save.Elapsed < 0 || save.Elapsed > 86400 || save.Total < 0 || save.Total > 1e9 || save.BestScore < 0 || s.Score < -1e9 ||
		p == nil || p.HP < 0 || p.HP > 4 || p.MaxHP != 4 || p.X < -3 || p.X > 3 || p.Z < 0 || p.Z > 10000 ||
		p.CrewCount < 1 || p.CrewCount > 5 || p.ProjectileCount < 1 || p.ProjectileCount > 7 || p.BombCharges < 0 || p.BombCharges > 3 {
		return invalid
	}
	switch s.Status {
	case "ready", "running", "lost", "won":
	default:
		return invalid
	}
	switch p.Weapon {
	case "pistol", "rifle", "gatling", "shotgun", "tech":
	default:
		return invalid
	}
	if save.Completed && (save.Stage != 50 || s.Status != "won") {
		return invalid
	}
	for _, collection := range []struct {
		items []json.RawMessage
		limit int
	}{{s.Enemies, 1000}, {s.Gates, 100}, {s.Obstacles, 300}, {s.Pickups, 300}, {s.Bullets, 3000}, {s.Events, 3000}, {s.Segments, 100}, {s.Hazards, 300}} {
		if collection.items == nil || len(collection.items) > collection.limit {
			return invalid
		}
	}
	return nil
}
