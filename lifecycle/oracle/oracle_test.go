package oracle

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"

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

func goodTraining() *model.Training {
	work := model.Routine{Type: "work"}
	for i := 0; i < 3; i++ {
		work.Blocks = append(work.Blocks, model.Block{
			Repeats: 3, Rest: 120,
			Activities: []model.Activity{{ExerciseID: "x", Reps: 10}},
		})
	}
	return &model.Training{
		Methodology: "strength",
		Routines: []model.Routine{
			{Type: "warmup", Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{{ExerciseID: "warm", Duration: 300}}},
			}},
			work,
			{Type: "cooldown", Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{{ExerciseID: "cool", Duration: 300}}},
			}},
		},
	}
}

func goodInput() Input {
	readiness := 90
	return Input{
		Training:          goodTraining(),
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

// Duration fidelity (cycle 051): the oracle reads the backend
// duration on the served structure. Straight sets carry their rest
// on the block; the flattened view alone once read a 55-minute
// session as a quarter of an hour.
func TestEvaluateDurationFromServedStructure(t *testing.T) {
	straight := &model.Training{Methodology: "strength"}
	work := model.Routine{Type: "work"}
	for i := 0; i < 5; i++ {
		work.Blocks = append(work.Blocks, model.Block{
			Repeats: 4, Rest: 150,
			Activities: []model.Activity{{ExerciseID: "x", Reps: 10, Rest: 0}},
		})
	}
	straight.Routines = []model.Routine{work}
	in := goodInput()
	in.Training = straight
	in.RequestedDuration = 55
	res := Evaluate(in)
	if hasAnomaly(res, "duration_out_of_band") {
		t.Errorf("block-rest session flagged: %v", res.Anomalies)
	}
	if want := float64(straight.CalculateDuration()) / 60; res.Metrics["duration_min"] < want-0.01 || res.Metrics["duration_min"] > want+0.01 {
		t.Errorf("duration_min = %v, want backend %v", res.Metrics["duration_min"], want)
	}

	// Activity-rest fallback and superset rotation read the same
	// backend measure.
	for name, training := range map[string]*model.Training{
		"activity rest": {Methodology: "strength", Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Repeats: 3, Rest: 0, Activities: []model.Activity{{ExerciseID: "x", Reps: 10, Rest: 90}}},
			}},
		}},
		"superset": {Methodology: "supersets", Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Repeats: 3, Rest: 60, Activities: []model.Activity{
					{ExerciseID: "x", Reps: 10, Rest: 10},
					{ExerciseID: "y", Reps: 5, Rest: 10},
				}},
			}},
		}},
	} {
		in.Training = training
		in.RequestedDuration = training.CalculateDuration() / 60
		res = Evaluate(in)
		if hasAnomaly(res, "duration_out_of_band") {
			t.Errorf("%s flagged: %v", name, res.Anomalies)
		}
	}
}

// Cycle 061: readiness and latent fatigue are different constructs.
// Extreme disagreement records metrics and fires no anomaly.
func TestReadinessMetricsOnly(t *testing.T) {
	for _, tc := range []struct {
		readiness int
		fatigue   float64
	}{{42, 10}, {95, 90}} {
		in := goodInput()
		in.Readiness = &tc.readiness
		for i := range in.LatentFatigue {
			in.LatentFatigue[i] = tc.fatigue
		}
		res := Evaluate(in)
		if hasAnomaly(res, "readiness") {
			t.Errorf("readiness %d fatigue %v anomalies %v", tc.readiness, tc.fatigue, res.Anomalies)
		}
		if res.Metrics["readiness"] != float64(tc.readiness) ||
			res.Metrics["latent_fatigue_avg"] != tc.fatigue {
			t.Errorf("readiness metrics: %v", res.Metrics)
		}
	}
	if Version != 8 {
		t.Errorf("oracle version %d, want 8", Version)
	}
}

// Cycle 072: favorites and reported pins/openers/survival fills
// cross the type pool filter by design, so they never count as
// work_type_mismatch; a non-exempt cross-type exercise still
// does, and exempt work does not make a session mixed.
func TestEvaluateWorkTypeExemption(t *testing.T) {
	in := goodInput()
	in.Activities = []athlete.Activity{
		act("warm", "warmup", "bodyweight", "legs"),
		act("opener", "work", "machines_cables", "legs"),
		act("a", "work", "bodyweight", "chest"),
		act("b", "work", "free_weights", "back"),
		act("c", "work", "machines_cables", "legs"),
		act("cool", "cooldown", "bodyweight", "core"),
	}
	in.TypeExemptExerciseIDs = []string{"opener"}
	res := Evaluate(in)
	mismatches := 0
	for _, anomaly := range res.Anomalies {
		if strings.HasPrefix(anomaly, "work_type_mismatch") {
			mismatches++
			if !strings.Contains(anomaly, "c is machines_cables") {
				t.Errorf("exempt exercise counted: %s", anomaly)
			}
		}
	}
	if mismatches != 1 {
		t.Errorf("mismatches = %d, want 1: %v", mismatches, res.Anomalies)
	}
	if res.Metrics["work_type_mismatch_count"] != 1 ||
		res.Metrics["work_type_exempt_count"] != 2 ||
		res.Metrics["work_type_count"] != 2 {
		t.Errorf("type metrics: %v", res.Metrics)
	}
	// No requested type: exempt work does not mix the session.
	in.RequestedType = ""
	in.Activities = in.Activities[:4]
	res = Evaluate(in)
	if hasAnomaly(res, "mixed_work_type") {
		t.Errorf("exempt work read as mixed: %v", res.Anomalies)
	}
	if Version != 8 {
		t.Errorf("oracle version %d, want 8", Version)
	}
}

// Cycle 075: an explicit program carries its own session
// length, so a literal program far under the requested
// duration is designed behaviour, not an anomaly. The
// fixture is the advanced day-21 form: four work blocks
// with schema 5, 4, 3 and 3 sets serving 24 minutes
// against a requested 85, ratio 0.28. Explicit records the
// separate ratio and count and no duration_ratio; the
// identical non-explicit session still flags.
func TestEvaluateExplicitProgramDuration(t *testing.T) {
	work := model.Routine{Type: "work"}
	for _, repeats := range []int{5, 4, 3, 3} {
		work.Blocks = append(work.Blocks, model.Block{
			Repeats: repeats, Rest: 60,
			Activities: []model.Activity{{ExerciseID: "x", Duration: 40}},
		})
	}
	in := goodInput()
	in.Training = &model.Training{
		Methodology: "strength", Routines: []model.Routine{work},
	}
	in.RequestedDuration = 85
	in.ExplicitProgram = true
	res := Evaluate(in)
	if res.Metrics["duration_min"] != 24 {
		t.Fatalf("served duration = %v, want 24", res.Metrics["duration_min"])
	}
	if hasAnomaly(res, "duration_out_of_band") {
		t.Errorf("explicit program flagged: %v", res.Anomalies)
	}
	if res.Metrics["explicit_duration_ratio"] != 0.28 ||
		res.Metrics["explicit_program_count"] != 1 {
		t.Errorf("explicit metrics: %v", res.Metrics)
	}
	if _, ok := res.Metrics["duration_ratio"]; ok {
		t.Errorf("explicit session carries duration_ratio: %v", res.Metrics)
	}
	// The identical served session, not explicit, still flags
	// and keeps the ordinary ratio.
	in.ExplicitProgram = false
	res = Evaluate(in)
	if !hasAnomaly(res, "duration_out_of_band") {
		t.Errorf("non-explicit collapse unflagged: %v", res.Anomalies)
	}
	if res.Metrics["duration_ratio"] != 0.28 ||
		res.Metrics["explicit_program_count"] != 0 {
		t.Errorf("non-explicit metrics: %v", res.Metrics)
	}
	if _, ok := res.Metrics["explicit_duration_ratio"]; ok {
		t.Errorf("non-explicit session carries explicit ratio: %v", res.Metrics)
	}
	if Version != 8 {
		t.Errorf("oracle version %d, want 8", Version)
	}
}

// Cycle 083: the explicit class kept despite missing
// equipment counts as unservable_explicit, never as an
// unservable anomaly; the same exercise unexempt still flags.
func TestEvaluateExplicitEquipmentExempt(t *testing.T) {
	in := goodInput()
	in.Activities[2].Equipment = []string{"cable"}
	in.EquipmentExemptExerciseIDs = []string{in.Activities[2].ExerciseID}
	res := Evaluate(in)
	if hasAnomaly(res, "unservable_equipment") {
		t.Errorf("anomalies = %v, want no unservable anomaly", res.Anomalies)
	}
	if res.Metrics["unservable_explicit"] != 1 || res.Metrics["unservable_count"] != 0 {
		t.Errorf("metrics = %v, want unservable_explicit 1, count 0", res.Metrics)
	}
	in.EquipmentExemptExerciseIDs = nil
	res = Evaluate(in)
	if !hasAnomaly(res, "unservable_equipment") || res.Metrics["unservable_count"] != 1 {
		t.Errorf("unexempt = %v %v, want the anomaly to stand", res.Anomalies, res.Metrics)
	}
}

// Cycle 084: distinct-share denominator is distinct work
// exercises; has_favorite marks sessions serving a favorite,
// so its run mean is the sessions-with-favorite share.
func TestFavoriteDistinctAndHasFavorite(t *testing.T) {
	in := goodInput()
	in.Profile.FavoriteExercises = []string{"a", "b"}
	res := Evaluate(in)
	for key, want := range map[string]float64{
		"favorite_count": 2, "has_favorite": 1,
		"favorite_distinct_share": 0.67,
		"favorite_retention_rate": 0.67,
	} {
		if res.Metrics[key] != want {
			t.Errorf("metric %s = %v, want %v", key, res.Metrics[key], want)
		}
	}
	in.Profile.FavoriteExercises = []string{"ghost"}
	res = Evaluate(in)
	if res.Metrics["has_favorite"] != 0 ||
		res.Metrics["favorite_distinct_share"] != 0 ||
		res.Metrics["favorite_count"] != 0 {
		t.Errorf("no-favorite metrics = %v", res.Metrics)
	}
}
