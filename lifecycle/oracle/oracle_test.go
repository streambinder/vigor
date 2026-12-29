package oracle

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

func act(id, phase, typ string, muscles ...string) athlete.Activity {
	return athlete.Activity{
		ID: id, ExerciseID: id, Phase: phase, Type: typ,
		PrimaryMuscles: muscles, Sets: 3, Reps: 10, RestSec: 90,
		Equipment: []string{"dumbbell"},
	}
}

func goodInput() Input {
	readiness := 90
	return Input{
		Profile:           profiles.Profile{ID: "test", FavoriteExercises: []string{"a"}},
		RequestedDuration: 30,
		RequestedType:     "free_weights",
		GymEquipment:      []string{"dumbbell", "bench"},
		Activities: []athlete.Activity{
			act("warm", "warmup", "bodyweight", "legs"),
			act("a", "work", "free_weights", "chest"),
			act("b", "work", "free_weights", "back"),
			act("c", "work", "free_weights", "legs"),
			act("cool", "cooldown", "bodyweight", "core"),
		},
		Execution: athlete.Execution{
			Actuals:         map[string]athlete.Actual{"a": {}, "b": {}, "c": {}},
			MuscleChallenge: map[string]int{"chest": 0, "back": 1, "legs": 0},
			Quality:         true, DemandRatio: 1,
		},
		LatentFatigue: [7]float64{10, 10, 10, 10, 10, 10, 10},
		Readiness:     &readiness,
	}
}

func hasAnomaly(res Result, prefix string) bool {
	for _, a := range res.Anomalies {
		if strings.HasPrefix(a, prefix) {
			return true
		}
	}
	return false
}

func TestEvaluateGood(t *testing.T) {
	res := Evaluate(goodInput())
	if len(res.Anomalies) != 0 {
		t.Errorf("good session anomalies: %v", res.Anomalies)
	}
	for key, want := range map[string]float64{
		"work_activities": 3, "work_type_count": 1, "unservable_count": 0,
		"has_warmup": 1, "has_cooldown": 1, "favorite_retention_rate": 0.33,
		"sets_chest": 3, "total_primary_sets": 9, "muscle_coverage": 0.43,
		"challenge_rate": 0.33, "too_hard_rate": 0, "easy_rate": 0,
		"demand_ratio": 1, "quality": 1, "readiness": 90, "latent_fatigue_avg": 10,
	} {
		if res.Metrics[key] != want {
			t.Errorf("metric %s = %v, want %v", key, res.Metrics[key], want)
		}
	}
	if res.Metrics["duration_min"] <= 0 || res.Metrics["duration_ratio"] <= 0 {
		t.Errorf("duration metrics: %v", res.Metrics)
	}
}

func TestEvaluateAnomalies(t *testing.T) {
	in := goodInput()
	in.RequestedDuration = 90
	in.Activities[2].Type = "machines_cables"
	in.Activities[2].Equipment = []string{"cable"}
	in.SkipWarmupCooldown = true
	in.LatentFatigue = [7]float64{90, 90, 90, 90, 90, 90, 90}
	res := Evaluate(in)
	for _, prefix := range []string{
		"duration_out_of_band", "work_type_mismatch",
		"unservable_equipment", "warmup_cooldown_present_despite_skip",
		"readiness_incoherent",
	} {
		if !hasAnomaly(res, prefix) {
			t.Errorf("missing %s in %v", prefix, res.Anomalies)
		}
	}
}

func TestEvaluateMixedAndMissingPhases(t *testing.T) {
	in := goodInput()
	in.RequestedType = ""
	in.Activities = in.Activities[1:4]
	in.Activities[1].Type = "bodyweight"
	res := Evaluate(in)
	for _, prefix := range []string{"mixed_work_type", "missing_warmup", "missing_cooldown"} {
		if !hasAnomaly(res, prefix) {
			t.Errorf("missing %s in %v", prefix, res.Anomalies)
		}
	}
	// Skip preference with no warmup/cooldown is clean on phases.
	in.SkipWarmupCooldown = true
	in.Activities[1].Type = "free_weights"
	res = Evaluate(in)
	if hasAnomaly(res, "missing_") || hasAnomaly(res, "warmup_cooldown") {
		t.Errorf("skip phases flagged: %v", res.Anomalies)
	}
}

func TestEvaluateEmpty(t *testing.T) {
	res := Evaluate(Input{})
	if !hasAnomaly(res, "no_activities") {
		t.Errorf("empty anomalies: %v", res.Anomalies)
	}
	in := goodInput()
	in.Activities = in.Activities[:1]
	in.Readiness = nil
	in.RequestedDuration = 0
	res = Evaluate(in)
	if !hasAnomaly(res, "no_work_activities") {
		t.Errorf("warmup-only anomalies: %v", res.Anomalies)
	}
	if _, ok := res.Metrics["readiness"]; ok {
		t.Error("readiness metric without readiness")
	}
	if _, ok := res.Metrics["duration_ratio"]; ok {
		t.Error("duration ratio without request")
	}
}

func TestEvaluateMonopolyImbalanceChallenge(t *testing.T) {
	in := goodInput()
	in.Activities = []athlete.Activity{
		act("warm", "warmup", "bodyweight", "legs"),
		act("a", "work", "free_weights", "chest"),
		act("a", "work", "free_weights", "chest"),
		act("a", "work", "free_weights", "chest"),
		act("b", "work", "free_weights", "chest"),
		act("cool", "cooldown", "bodyweight", "core"),
	}
	in.Execution.MuscleChallenge = map[string]int{"chest": 2, "back": 2}
	in.Execution.Actuals = map[string]athlete.Actual{"a": {Skipped: true}, "b": {}}
	in.Execution.JointPain = []string{"chest"}
	in.Execution.Abandoned = true
	res := Evaluate(in)
	for _, prefix := range []string{"favorite_monopoly", "muscle_imbalance", "over_challenge"} {
		if !hasAnomaly(res, prefix) {
			t.Errorf("missing %s in %v", prefix, res.Anomalies)
		}
	}
	if res.Metrics["skipped_rate"] != 0.5 || res.Metrics["joint_pain_count"] != 1 ||
		res.Metrics["abandoned"] != 1 || res.Metrics["too_hard_rate"] != 1 {
		t.Errorf("execution metrics: %v", res.Metrics)
	}
	in.Execution.MuscleChallenge = map[string]int{"chest": -2, "back": -1, "legs": -1}
	res = Evaluate(in)
	if !hasAnomaly(res, "under_challenge") {
		t.Errorf("missing under_challenge in %v", res.Anomalies)
	}
	if res.Metrics["easy_rate"] != 1 {
		t.Errorf("easy rate %v", res.Metrics["easy_rate"])
	}
	// No challenge entries: no rates, no challenge anomaly.
	in.Execution.MuscleChallenge = nil
	res = Evaluate(in)
	if _, ok := res.Metrics["challenge_rate"]; ok {
		t.Error("challenge rate without entries")
	}
}
