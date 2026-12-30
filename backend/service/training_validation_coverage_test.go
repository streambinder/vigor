package service

import (
	"encoding/json"
	"testing"

	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// validationTestContext builds the lookup tables prepareGeneratedTraining
// needs for the squat/plank fixture exercises.
func validationTestContext() generatedValidationContext {
	return generatedValidationContext{
		validExerciseIDs:    map[string]string{"squat": "squat", "plank": "plank"},
		exerciseModes:       map[string]string{"squat": "reps", "plank": "duration"},
		validModifierIDs:    map[string]bool{"weight": true, "weighted vest": true},
		validRoutineTypes:   map[string]bool{"warmup": true, "work": true, "cooldown": true},
		weightedModifierIDs: map[string]bool{"weight": true, "weighted vest": true},
		weightedExerciseIDs: map[string]bool{},
		targetMinutes:       30,
		enforceDuration:     true,
	}
}

func validationTestTraining() *model.Training {
	return &model.Training{
		Name:        "Fixture",
		Methodology: "strength",
		Routines: []model.Routine{
			{Type: "warmup", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "plank", Duration: 300},
			}}}},
			{Type: "work", Blocks: []model.Block{{Repeats: 3, Rest: 60, Activities: []model.Activity{
				{ExerciseID: "squat", Reps: 30, Rest: 30},
			}}}},
			{Type: "cooldown", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "plank", Duration: 300},
			}}}},
		},
	}
}

func TestPrepareGeneratedTrainingCoverage(t *testing.T) {
	// happy path with duration enforcement
	training := validationTestTraining()
	if err := prepareGeneratedTraining(training, validationTestContext()); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if training.Duration < 1530 || training.Duration > 2070 {
		t.Fatalf("scaled duration = %d", training.Duration)
	}

	// modifier IDs are canonicalized and the weight modifier is
	// auto-attached to loaded activities without one
	training = validationTestTraining()
	training.Routines[1].Blocks[0].Activities[0].WeightKg = 40
	training.Routines[1].Blocks[0].Activities[0].Modifiers = []string{"Weighted_Vest"}
	if err := prepareGeneratedTraining(training, validationTestContext()); err != nil {
		t.Fatalf("prepare weighted: %v", err)
	}
	mods := training.Routines[1].Blocks[0].Activities[0].Modifiers
	if len(mods) != 1 || mods[0] != "weighted vest" {
		t.Fatalf("canonicalized modifiers = %v", mods)
	}
	training = validationTestTraining()
	training.Routines[1].Blocks[0].Activities[0].WeightKg = 40
	if err := prepareGeneratedTraining(training, validationTestContext()); err != nil {
		t.Fatalf("prepare auto-attach: %v", err)
	}
	mods = training.Routines[1].Blocks[0].Activities[0].Modifiers
	if len(mods) != 1 || mods[0] != WeightModifier {
		t.Fatalf("auto-attached modifiers = %v", mods)
	}

	// duration-based methodologies purge reps instead of durations
	training = validationTestTraining()
	training.Routines[1].Blocks[0].Activities[0] = model.Activity{ExerciseID: "plank", Reps: 10, Duration: 45}
	ctx := validationTestContext()
	ctx.durationBased = true
	ctx.enforceDuration = false
	if err := prepareGeneratedTraining(training, ctx); err != nil {
		t.Fatalf("prepare duration-based: %v", err)
	}
	act := training.Routines[1].Blocks[0].Activities[0]
	if act.Reps != 0 || act.Duration != 45 {
		t.Fatalf("purged activity = %+v", act)
	}

	// stripNonWork drops warmup and cooldown before validation
	training = validationTestTraining()
	ctx = validationTestContext()
	ctx.stripNonWork = true
	ctx.requireWarmupCooldown = false
	ctx.enforceDuration = false
	if err := prepareGeneratedTraining(training, ctx); err != nil {
		t.Fatalf("prepare strip: %v", err)
	}
	if len(training.Routines) != 1 || training.Routines[0].Type != "work" {
		t.Fatalf("stripped routines = %v", training.Routines)
	}

	// structural validation errors pass through untouched
	training = validationTestTraining()
	training.Routines = training.Routines[:1] // warmup only
	ctx = validationTestContext()
	ctx.requireWarmupCooldown = true
	if err := prepareGeneratedTraining(training, ctx); err == nil {
		t.Fatal("missing phases must fail validation")
	}

	// an AMRAP session keeps its own length: SetDuration only writes
	// the time cap when duration is not enforced
	training = validationTestTraining()
	training.Methodology = "amrap"
	ctx = validationTestContext()
	ctx.enforceDuration = false
	if err := prepareGeneratedTraining(training, ctx); err != nil {
		t.Fatalf("prepare amrap: %v", err)
	}
	if training.Duration != 1200 {
		t.Fatalf("amrap work budget = %d", training.Duration)
	}

	// without enforcement and without AMRAP the computed length stands
	training = validationTestTraining()
	ctx = validationTestContext()
	ctx.enforceDuration = false
	if err := prepareGeneratedTraining(training, ctx); err != nil {
		t.Fatalf("prepare plain: %v", err)
	}
	if training.Duration != 1140 {
		t.Fatalf("computed duration = %d", training.Duration)
	}
}

// TestPrepareFinalizedArtifactByteParity is the cycle 065
// parity contract at the service boundary: preparing an
// artifact the shared finalization already produced changes
// nothing, byte for byte, opener and repeats included.
func TestPrepareFinalizedArtifactByteParity(t *testing.T) {
	training := &model.Training{
		Name: "Fixture", Methodology: "strength",
		Routines: []model.Routine{
			{Type: "warmup", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "plank", Duration: 60},
			}}}},
			{Type: "work", Rest: 60, Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{
					{ExerciseID: "plank", Duration: 300},
				}},
				{Repeats: 3, Rest: 75, Activities: []model.Activity{
					{ExerciseID: "squat", Reps: 9, WeightKg: 40, Rest: 75},
				}},
				{Repeats: 3, Rest: 75, Activities: []model.Activity{
					{ExerciseID: "squat", Reps: 9, Rest: 75, Modifiers: []string{"Weighted_Vest"}},
				}},
			}},
			{Type: "cooldown", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "plank", Duration: 60},
			}}}},
		},
	}
	ctx := validationTestContext()
	ctx.targetMinutes = 20
	ctx.restStepSeconds = 15
	ctx.maxBlockRepeats = 4
	ctx.openerMinutes = map[string]int{"plank": 5}
	ctx.pinIDs = map[string]bool{"plank": true}
	// the shared finalization production ran: prepare on its
	// output must be a byte no-op.
	if err := llm.FinalizeTrainingArtifact(training, llm.FinalizeArtifactOptions{
		RestStepSeconds: ctx.restStepSeconds, MaxBlockRepeats: ctx.maxBlockRepeats,
		TargetMinutes: ctx.targetMinutes, EnforceDuration: ctx.enforceDuration,
		AmrapCap: true, WeightedModifierIDs: ctx.weightedModifierIDs,
		WeightModifier: WeightModifier, OpenerMinutes: ctx.openerMinutes,
		PinIDs: ctx.pinIDs,
	}); err != nil {
		t.Fatalf("finalize: %v", err)
	}
	before, err := json.Marshal(training)
	if err != nil {
		t.Fatal(err)
	}
	if err := prepareGeneratedTraining(training, ctx); err != nil {
		t.Fatalf("prepare again: %v", err)
	}
	after, err := json.Marshal(training)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("prepare moved a finalized artifact:\n%s\n%s", before, after)
	}
	opener := training.Routines[1].Blocks[0]
	if opener.Repeats != 1 || opener.Activities[0].Duration != 300 {
		t.Errorf("opener block = %+v, want 300s x1 protected", opener)
	}
}

// TestOpenerAndPinIDs covers the element extraction prepare
// protects: opener minutes keep the higher rank, exercise and
// finisher elements are pins, other kinds are not.
func TestOpenerAndPinIDs(t *testing.T) {
	openerMinutes, pinIDs := openerAndPinIDs([]pipeline.ExplicitElement{
		{Kind: "opener", ExerciseID: "machine-a", Minutes: 10, Rank: 1},
		{Kind: "opener", ExerciseID: "machine-a", Minutes: 5, Rank: 2},
		{Kind: "opener", ExerciseID: "machine-b", Minutes: 8, Rank: 1},
		{Kind: "exercise", ExerciseID: "squat"},
		{Kind: "finisher", ExerciseID: "plank"},
		{Kind: "muscle", Muscle: "back"},
		{Kind: "exclusion", ExerciseID: "deadlift"},
		{Kind: "opener", ExerciseID: "", Minutes: 5},
	})
	if openerMinutes["machine-a"] != 5 || openerMinutes["machine-b"] != 8 || len(openerMinutes) != 2 {
		t.Errorf("openerMinutes = %v, want machine-a 5 (higher rank) and machine-b 8", openerMinutes)
	}
	for _, id := range []string{"machine-a", "machine-b", "squat", "plank"} {
		if !pinIDs[id] {
			t.Errorf("pinIDs missing %s: %v", id, pinIDs)
		}
	}
	if pinIDs["deadlift"] || len(pinIDs) != 4 {
		t.Errorf("pinIDs = %v, want exactly the opener/exercise/finisher pins", pinIDs)
	}
}
