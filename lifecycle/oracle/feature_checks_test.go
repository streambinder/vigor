package oracle

import (
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// Cycle 087: selection, prompt adherence, exclusion, partner,
// plan fidelity and favorite-equipment checks.
func TestCoverageChecks(t *testing.T) {
	in := goodInput()
	in.Profile.FavoriteEquipment = []string{"dumbbell"}
	in.RequestedMethodology = "strength"
	in.RequestedMuscles = []string{"chest", "back"}
	in.RequestedFlags = []string{"compound"}
	in.Activities[1].Flags = []string{"compound"}
	in.ExplicitElements = []ExplicitElement{
		{ExerciseID: "a", Kind: "exercise", Source: "request"},
		{ExerciseID: "opener-x", Kind: "opener", Source: "gym", Explained: true},
		{ExerciseID: "", Kind: "muscle", Source: "request"},
	}
	in.ExcludedExerciseIDs = []string{"contra"}
	in.ExplicitElements = append(in.ExplicitElements,
		ExplicitElement{ExerciseID: "avoided", Kind: "exclusion", Source: "request"})
	in.PartnerRequested = true
	in.PartnerPresent = true
	res := Evaluate(in)
	for _, prefix := range []string{
		"methodology_mismatch", "requested_muscle_missing",
		"requested_flag_missing", "silent_pin_loss",
		"excluded_exercise_served", "partner_missing",
	} {
		if hasAnomaly(res, prefix) {
			t.Errorf("unexpected %s: %v", prefix, res.Anomalies)
		}
	}
	if res.Metrics["pin_adherence"] != 0.5 ||
		res.Metrics["pin_adherence_request"] != 1 ||
		res.Metrics["pin_adherence_gym"] != 0 ||
		res.Metrics["requested_muscle_hit_rate"] != 1 ||
		res.Metrics["requested_flag_hit_rate"] != 1 ||
		res.Metrics["favorite_equipment_count"] != 3 ||
		res.Metrics["partner_present"] != 1 ||
		res.Metrics["excluded_served_count"] != 0 {
		t.Errorf("metrics: %v", res.Metrics)
	}
}

func TestCoverageAnomalies(t *testing.T) {
	in := goodInput()
	in.RequestedMethodology = "mobility"
	in.RequestedMuscles = []string{"glutes"}
	in.RequestedFlags = []string{"ballistic"}
	in.ExplicitElements = []ExplicitElement{
		{ExerciseID: "missing-pin", Kind: "exercise", Source: "request"},
	}
	in.ExcludedExerciseIDs = []string{"b"}
	in.ExplicitElements = append(in.ExplicitElements,
		ExplicitElement{ExerciseID: "b", Kind: "exclusion", Source: "request"},
		ExplicitElement{ExerciseID: "avoided", Kind: "exclusion", Source: "gym"})
	in.PartnerRequested = true
	res := Evaluate(in)
	for _, prefix := range []string{
		"methodology_mismatch", "requested_muscle_missing",
		"requested_flag_missing", "silent_pin_loss",
		"excluded_exercise_served", "partner_missing",
	} {
		if !hasAnomaly(res, prefix) {
			t.Errorf("missing %s: %v", prefix, res.Anomalies)
		}
	}
	// An explicit program carries its own selection: muscle
	// and flag misses measure, the missing movement names
	// itself, and no silent-pin-loss fires beside it.
	in.ExplicitProgram = true
	res = Evaluate(in)
	if hasAnomaly(res, "requested_muscle_missing") ||
		hasAnomaly(res, "requested_flag_missing") ||
		hasAnomaly(res, "silent_pin_loss") ||
		!hasAnomaly(res, "explicit_movement_missing") {
		t.Errorf("explicit program anomalies: %v", res.Anomalies)
	}
}

func TestPlanFidelity(t *testing.T) {
	in := goodInput()
	planID := uuid.New()
	snapshot := &model.PlanDay{
		ID: "day-1",
		Work: []model.PlanSection{{Blocks: []model.PlanBlock{
			{ID: "block-1", Repeats: 3, Slots: []model.PlanSlot{
				{ID: "slot-a", Alternatives: []model.PlanAlternative{{ExerciseID: "a"}}},
				{ID: "slot-b", Alternatives: []model.PlanAlternative{
					{ExerciseID: "gone"}, {ExerciseID: "b"},
				}},
				{ID: "slot-c", Alternatives: []model.PlanAlternative{{ExerciseID: "gone-c"}}},
				{ID: "slot-d", Alternatives: []model.PlanAlternative{{ExerciseID: "gone-d"}}},
			}},
		}}},
	}
	in.Training.PlanID = &planID
	in.Training.PlanSnapshot = datatypes.NewJSONType(snapshot)
	in.Training.PlanDeviations = datatypes.NewJSONType([]model.PlanDeviation{
		{SlotID: "slot-c", ExerciseID: "gone-c", Kind: model.PlanDeviationSkip},
	})
	res := Evaluate(in)
	if res.Metrics["plan_fidelity"] != 0.5 ||
		res.Metrics["plan_slot_count"] != 4 ||
		res.Metrics["plan_deviation_count"] != 1 {
		t.Errorf("plan metrics: %v", res.Metrics)
	}
	if !hasAnomaly(res, "plan_slot_unexplained: slot slot-d") {
		t.Errorf("unexplained slot not flagged: %v", res.Anomalies)
	}
	if hasAnomaly(res, "plan_slot_unexplained: slot slot-c") {
		t.Errorf("deviated slot flagged: %v", res.Anomalies)
	}
	// No snapshot: deviations still count, fidelity stays absent.
	in.Training.PlanSnapshot = datatypes.NewJSONType[*model.PlanDay](nil)
	res = Evaluate(in)
	if _, ok := res.Metrics["plan_fidelity"]; ok {
		t.Errorf("fidelity without snapshot: %v", res.Metrics)
	}
	// A plan session is exempt from the declared selection
	// and partner checks: the plan prescription governs.
	in.RequestedMethodology = "mobility"
	in.RequestedMuscles = []string{"glutes"}
	in.PartnerRequested = true
	res = Evaluate(in)
	for _, prefix := range []string{
		"methodology_mismatch", "requested_muscle_missing", "partner_missing",
	} {
		if hasAnomaly(res, prefix) {
			t.Errorf("plan session judged on selection: %v", res.Anomalies)
		}
	}
	// Custom generation: no plan metrics at all.
	in.Training.PlanID = nil
	res = Evaluate(in)
	if _, ok := res.Metrics["plan_deviation_count"]; ok {
		t.Errorf("plan metrics on custom: %v", res.Metrics)
	}
}

// Cycle 088: served modifiers measure against the active gym
// declared variants.
func TestServedModifierMetrics(t *testing.T) {
	in := goodInput()
	in.ModifierVariants = map[string][]float64{
		"weighted vest": {5, 10}, "dip belt": {2.5},
	}
	in.Activities[1].Modifiers = []string{"weighted vest"}
	in.Activities[1].WeightKG = 10
	in.Activities[2].Modifiers = []string{"weighted vest", "parallettes"}
	in.Activities[2].WeightKG = 7
	res := Evaluate(in)
	if res.Metrics["served_modifier_count"] != 2 ||
		res.Metrics["served_modifier_distinct"] != 2 ||
		res.Metrics["modifier_variant_count"] != 2 ||
		res.Metrics["modifier_variant_served_count"] != 2 ||
		res.Metrics["modifier_variant_weight_match_rate"] != 0.5 {
		t.Errorf("modifier metrics: %v", res.Metrics)
	}
	if Version != 7 {
		t.Errorf("oracle version %d, want 7", Version)
	}
}
