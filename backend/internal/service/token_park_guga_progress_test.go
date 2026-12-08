package service

import (
	"encoding/json"
	"testing"
)

func gugaProgressFixture() map[string]any {
	return map[string]any{
		"version": 1, "rulesVersion": 18, "stage": 1, "elapsed": 0, "total": 0, "bestScore": 0, "completed": false,
		"state": map[string]any{
			"levelId": 1, "status": "running", "score": 0,
			"player":  map[string]any{"hp": 4, "maxHp": 4, "x": 0, "z": 2, "crewCount": 1, "projectileCount": 1, "weapon": "pistol", "bombCharges": 0},
			"enemies": []any{}, "gates": []any{}, "obstacles": []any{}, "pickups": []any{}, "bullets": []any{}, "events": []any{}, "segments": []any{}, "hazards": []any{},
		},
	}
}

func TestGugaProgressValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(map[string]any)
		valid  bool
	}{
		{"new campaign", func(s map[string]any) {}, true},
		{"negative gate penalty", func(s map[string]any) { s["state"].(map[string]any)["score"] = -50 }, true},
		{"completed campaign", func(s map[string]any) {
			s["stage"], s["completed"] = 50, true
			state := s["state"].(map[string]any)
			state["levelId"], state["status"] = 50, "won"
		}, true},
		{"future version", func(s map[string]any) { s["version"] = 2 }, false},
		{"future rules", func(s map[string]any) { s["rulesVersion"] = 19 }, false},
		{"invalid stage", func(s map[string]any) { s["stage"] = 51 }, false},
		{"mismatched stage", func(s map[string]any) { s["stage"] = 2 }, false},
		{"false completion", func(s map[string]any) { s["completed"] = true }, false},
		{"missing player", func(s map[string]any) { delete(s["state"].(map[string]any), "player") }, false},
		{"missing collection", func(s map[string]any) { delete(s["state"].(map[string]any), "gates") }, false},
		{"excess enemies", func(s map[string]any) { s["state"].(map[string]any)["enemies"] = make([]any, 1001) }, false},
		{"invalid weapon", func(s map[string]any) { s["state"].(map[string]any)["player"].(map[string]any)["weapon"] = "unknown" }, false},
		{"invalid crew", func(s map[string]any) { s["state"].(map[string]any)["player"].(map[string]any)["crewCount"] = 6 }, false},
		{"fractional bombs", func(s map[string]any) { s["state"].(map[string]any)["player"].(map[string]any)["bombCharges"] = 1.5 }, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			save := gugaProgressFixture()
			test.mutate(save)
			raw, err := json.Marshal(save)
			if err != nil {
				t.Fatal(err)
			}
			if got := validateTokenParkGugaProgress(string(raw)); (got == nil) != test.valid {
				t.Fatalf("valid=%v, validation error=%v", test.valid, got)
			}
		})
	}
	for _, raw := range []string{"null", "{}", "{", `{"version":1e999}`} {
		if validateTokenParkGugaProgress(raw) == nil {
			t.Fatalf("accepted invalid data %q", raw)
		}
	}
}

func TestGugaClientClaimsNeverAuthorizeBalanceRewards(t *testing.T) {
	if !containsTokenParkGame("guga") {
		t.Fatal("Guga must be registered for progress")
	}
	for _, level := range []int{0, 50, 100, 1000000} {
		if proofComplete("guga", TokenParkProof{Level: level}) {
			t.Fatalf("client level %d authorized a balance reward", level)
		}
	}
	if isTokenParkCompletion("guga", `{"completed":true,"stage":50,"state":{"status":"won"}}`) {
		t.Fatal("client win must not become a verified reward completion")
	}
}
