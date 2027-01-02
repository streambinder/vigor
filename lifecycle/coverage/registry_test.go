package coverage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/report"
)

func TestRegistryShape(t *testing.T) {
	seen := map[string]bool{}
	fit, enforced := 0, 0
	for _, feature := range Registry {
		if seen[feature.ID] {
			t.Errorf("duplicate feature %s", feature.ID)
		}
		seen[feature.ID] = true
		if feature.Assertion == "" {
			t.Errorf("%s without assertion or declaration", feature.ID)
		}
		if feature.Fit {
			fit++
			if feature.Status == "absent" && feature.Cycle == "" {
				t.Errorf("%s absent without closing cycle", feature.ID)
			}
		} else if feature.Enforced {
			t.Errorf("%s no-fit but enforced", feature.ID)
		}
		if feature.Enforced {
			enforced++
		}
	}
	if fit == 0 || enforced == 0 {
		t.Errorf("registry fit=%d enforced=%d", fit, enforced)
	}
	if _, ok := ByID("favorite-modifier"); !ok {
		t.Error("favorite-modifier declaration missing")
	}
	if _, ok := ByID("nope"); ok {
		t.Error("unknown ID resolved")
	}
	matrix, err := os.ReadFile("matrix.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, feature := range Registry {
		if !strings.Contains(string(matrix), feature.ID) {
			t.Errorf("matrix.md missing %s", feature.ID)
		}
	}
}

func trainedSession() report.SessionRecord {
	planID := uuid.New()
	skip := true
	return report.SessionRecord{
		Day: 0, Date: "2027-01-04", Action: "train", TrainingID: "t1",
		Intention: &actor.DayIntention{
			Action: "train", Prompt: "chest day", Type: "free_weights",
			Methodology: "strength", Comment: "felt good", SkipWarmup: &skip,
			Goals: []string{"endurance"},
		},
		VariantActions: []actor.VariantAction{
			{Kind: "flow"},
			{Kind: "refine", Text: "easier"},
			{Kind: "alternative-random"},
			{Kind: "alternative-catalog", Exercise: "push-up"},
			{Kind: "edit-override"},
			{Kind: "copy-training"},
			{Kind: "partner-add"},
			{Kind: "delete-training"},
			{Kind: "plan-create"},
			{Kind: "plan-edit"},
			{Kind: "plan-archive"},
			{Kind: "plan-restore"},
			{Kind: "progress-read"},
		},
		StateActions: []actor.StateAction{
			{
				Kind: "gym-create", Gym: "Custom gym", Equipment: []string{"dumbbell"},
				ModifierVariants: map[string][]float64{"weighted vest": {5}},
			},
			{Kind: "gym-equipment", Gym: "Custom gym", Equipment: []string{"dumbbell", "bench"}},
			{Kind: "gym-default", Gym: "Custom gym"},
			{Kind: "gym-prompt", Gym: "Custom gym", Text: "include push up"},
			{Kind: "gym-delete", Gym: "Custom gym"},
			{Kind: "custom-location", Gym: "Ad hoc location", Equipment: []string{"bench"}},
			{Kind: "sticky-prompt", Text: "include push up"},
			{Kind: "favorite-exercise-add", Exercise: "push-up"},
			{Kind: "favorite-equipment-add", Equipment: []string{"bench"}},
			{Kind: "profile-goals", Values: []string{"hypertrophy"}},
		},
		Training: &model.Training{
			Methodology: "mobility", PlanID: &planID,
		},
		StillSore:       []string{"legs"},
		MuscleChallenge: map[string]int{"chest": 1},
		Metrics: map[string]float64{
			"explicit_program_count":      1,
			"pin_adherence":               1,
			"plan_deviation_count":        0,
			"partner_present":             1,
			"favorite_count":              1,
			"favorite_equipment_count":    2,
			"joint_pain_count":            0,
			"readiness":                   72,
			"aversions_seeded":            1,
			"plan_slot_modifier_count":    2,
			"pending_feedback_count":      0,
			"duration_from_weekly_target": 1,
		},
	}
}

func TestCountAndGate(t *testing.T) {
	counters := Count([]report.SessionRecord{trainedSession(), {Action: "external"}})
	for _, id := range []string{
		"standard-generation", "explicit-program", "soft-pin", "mobility",
		"plan-generate", "plan-deviations", "partner-generation",
		"session-prompt", "session-selection", "message", "still-sore",
		"muscle-challenge",
		"joint-pain", "readiness", "slider-feedback", "actuals", "health-sync",
		"custom-gym", "custom-equipment-location", "skip-warmup-cooldown",
		"gym-prompt", "modifier-variants", "sticky-prompt",
		"profile-fields", "aversions",
	} {
		if counters[id] != 1 {
			t.Errorf("%s = %d, want 1", id, counters[id])
		}
	}
	if counters["gym-edit"] != 3 {
		t.Errorf("gym-edit = %d, want 3", counters["gym-edit"])
	}
	// External action is latent only until 090: never counted.
	if counters["health-external"] != 0 {
		t.Errorf("health-external faked: %d", counters["health-external"])
	}
	missing, pending := Gate(counters)
	if len(missing) != 0 {
		t.Errorf("missing enforced: %v", missing)
	}
	found := false
	for _, feature := range pending {
		if feature.ID == "plan-postpone" && feature.Cycle == "089" {
			found = true
		}
		if !feature.Fit {
			t.Errorf("no-fit pending: %s", feature.ID)
		}
	}
	if !found {
		t.Error("plan-postpone not pending with cycle")
	}
	missing, _ = Gate(Count(nil))
	if len(missing) == 0 {
		t.Error("empty sweep passed the gate")
	}
}

func writeRun(t *testing.T, dir, outcome string, sessions []report.SessionRecord) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, _ := json.Marshal(report.Manifest{Outcome: outcome})
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, session := range sessions {
		raw, err := json.Marshal(session)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, string(raw))
	}
	if err := os.WriteFile(filepath.Join(dir, "sessions.jsonl"),
		[]byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckDirs(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "good")
	writeRun(t, good, "complete", []report.SessionRecord{trainedSession()})
	summary, err := CheckDirs([]string{good})
	if err != nil {
		t.Fatalf("gate: %v\n%s", err, summary)
	}
	for _, want := range []string{"coverage gate: green", "plan-postpone (089)", "standard-generation: 1", "flow-session: 1"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
	empty := filepath.Join(root, "empty")
	writeRun(t, empty, "complete", nil)
	if summary, err := CheckDirs([]string{empty}); err == nil ||
		!strings.Contains(err.Error(), "zero exercises") {
		t.Errorf("empty sweep: err=%v summary=%s", err, summary)
	}
	failed := filepath.Join(root, "failed")
	writeRun(t, failed, "failed", nil)
	if _, err := CheckDirs([]string{failed}); err == nil ||
		!strings.Contains(err.Error(), "complete sweep") {
		t.Errorf("failed run gated: %v", err)
	}
	if _, err := CheckDirs(nil); err == nil {
		t.Error("no dirs passed")
	}
	if _, err := CheckDirs([]string{filepath.Join(root, "absent")}); err == nil {
		t.Error("absent dir passed")
	}
	broken := filepath.Join(root, "broken")
	writeRun(t, broken, "complete", nil)
	if err := os.WriteFile(filepath.Join(broken, "sessions.jsonl"), []byte("{nope\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckDirs([]string{broken}); err == nil {
		t.Error("broken sessions passed")
	}
	if err := os.WriteFile(filepath.Join(broken, "manifest.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckDirs([]string{broken}); err == nil {
		t.Error("broken manifest passed")
	}
}
