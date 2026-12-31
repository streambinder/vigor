package llm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// finalizeFixtureEnv is the day-18 shape in miniature: a
// methodology declaring 3-4 repeats, targeting primaries back
// and shoulders, and a pool with one primary exercise per
// group. A draft that does not cover the reserved muscles gets
// reservation fills whose survival blocks repeat once, outside
// the declared shape.
func finalizeFixtureEnv(t *testing.T) *harnessEnv {
	t.Helper()
	methodology := model.Methodology{ID: "strength", Name: "Strength", Description: "straight sets"}
	if err := methodology.SetWork(model.MethodologyWork{
		MinDifficulty: 10, MaxDifficulty: 90,
		RestStepSeconds: 15, BlockShape: "straight_sets",
		ActivitiesPerBlock: model.CountRange{Min: 1, Max: 1},
		Repeats:            model.CountRange{Min: 3, Max: 4},
		Load:               model.MethodologyLoad{Kind: model.LoadKindRepRange, RepRange: model.CountRange{Min: 6, Max: 12}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := methodology.SetExercisesPerHour(model.ExerciseDensity{Min: 4, Max: 12}); err != nil {
		t.Fatal(err)
	}
	work := []model.Exercise{
		{ID: "chest-press", Name: "Chest Press", PrimaryMuscles: []string{"chest"}, Muscles: []string{"chest"}, Mode: "reps", Difficulty: 50},
		{ID: "back-row", Name: "Back Row", PrimaryMuscles: []string{"back"}, Muscles: []string{"back"}, Mode: "reps", Difficulty: 50},
		{ID: "shoulder-press", Name: "Shoulder Press", PrimaryMuscles: []string{"shoulders"}, Muscles: []string{"shoulders"}, Mode: "reps", Difficulty: 50},
		{ID: "arm-curl", Name: "Arm Curl", PrimaryMuscles: []string{"arms"}, Muscles: []string{"arms"}, Mode: "reps", Difficulty: 50},
		{ID: "core-plank", Name: "Core Plank", PrimaryMuscles: []string{"core"}, Muscles: []string{"core"}, Mode: "duration", Difficulty: 50},
		{ID: "glute-bridge", Name: "Glute Bridge", PrimaryMuscles: []string{"glutes"}, Muscles: []string{"glutes"}, Mode: "reps", Difficulty: 50},
		{ID: "leg-squat", Name: "Leg Squat", PrimaryMuscles: []string{"legs"}, Muscles: []string{"legs"}, Mode: "reps", Difficulty: 50},
	}
	req := TrainingGenerationRequest{
		Profiles:          []model.Profile{{Language: "italian"}},
		WorkExercises:     work,
		WarmupExercises:   []model.Exercise{{ID: "hip-stretch", Name: "Hip Stretch", Muscles: []string{"legs"}, Mode: "duration", IsMobility: true}},
		CooldownExercises: []model.Exercise{{ID: "cat-cow", Name: "Cat Cow", Muscles: []string{"core"}, Mode: "duration", IsMobility: true}},
		Methodologies:     []model.Methodology{methodology},
		Duration:          40,
		Modifiers:         []model.Modifier{{ID: "weighted vest", IsWeighted: true}},
	}
	return &harnessEnv{
		req:          req,
		health:       pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		workDuration: req.Duration,
		targeting: pipeline.MuscleTargeting{
			PrimaryMuscles: []string{"back", "shoulders"},
			Scores: map[string]float64{
				"back": 0.9, "shoulders": 0.85, "chest": 0.8,
				"legs": 0.75, "glutes": 0.7, "arms": 0.65, "core": 0.1,
			},
		},
		tracker: NewKnowledgeTracker(),
	}
}

func finalizeFixtureDraft(workIDs ...string) harnessDraft {
	draft := harnessDraft{
		Strategy: pipeline.Strategy{
			Methodology: "strength", MethodologyReason: "fits",
			VolumeTarget: "moderate", IntensityTarget: "moderate",
			Summarizable: pipeline.Summarizable{Summary: "strength chosen"},
		},
		Selection: pipeline.ExerciseSelection{
			Summarizable: pipeline.Summarizable{Summary: "balanced pick"},
		},
		Load: pipeline.LoadProgramming{
			Summarizable: pipeline.Summarizable{Summary: "structured load"},
		},
		Copy: pipeline.CreativeCopy{Name: "Iron Morning", Description: "a strong session"},
	}
	draft.Selection.Exercises = append(draft.Selection.Exercises,
		pipeline.SelectedExercise{ExerciseID: "hip-stretch", Phase: "warmup"})
	work := pipeline.ProgrammedRoutine{Type: "work", Rest: 60}
	for _, id := range workIDs {
		draft.Selection.Exercises = append(draft.Selection.Exercises,
			pipeline.SelectedExercise{ExerciseID: id, Phase: "work"})
		work.Blocks = append(work.Blocks, pipeline.ProgrammedBlock{
			Repeats: 3, Rest: 75,
			Activities: []pipeline.ProgrammedActivity{{ExerciseID: id, Reps: 9, Rest: 75}},
		})
	}
	draft.Selection.Exercises = append(draft.Selection.Exercises,
		pipeline.SelectedExercise{ExerciseID: "cat-cow", Phase: "cooldown"})
	draft.Load.Routines = []pipeline.ProgrammedRoutine{
		{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "hip-stretch", Duration: 30}}},
		}},
		work,
		{Type: "cooldown", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "cat-cow", Duration: 30}}},
		}},
	}
	return draft
}

// TestValidateFinalizationParityDay18Shape is the regression
// fixture for the cycle 065 lifecycle failure: a draft that
// leaves the reserved back and shoulders uncovered validated
// clean before shared finalization, then the post-commit gate
// rejected the survival blocks finalization appended. Validate
// must now report that block-shape violation itself, and the
// corrected draft that covers the reserved muscles must
// validate and finalize identically on repeat calls.
func TestValidateFinalizationParityDay18Shape(t *testing.T) {
	env := finalizeFixtureEnv(t)
	uncovered := finalizeFixtureDraft("chest-press", "leg-squat", "glute-bridge", "arm-curl")
	result := env.validateDraft(uncovered)
	if result.Valid {
		t.Fatalf("uncovered draft validated, want the finalization block-shape violation")
	}
	joined := strings.Join(result.Violations, "; ")
	if !strings.Contains(joined, "block shape") || !strings.Contains(joined, "outside the effective 3-4 repeats") {
		t.Errorf("violations = %v, want a block-shape repeats violation", result.Violations)
	}
	if !strings.Contains(joined, "back-row") && !strings.Contains(joined, "shoulder-press") {
		t.Errorf("violations = %v, want the injected reserved exercise named", result.Violations)
	}
	if len(result.Warnings) == 0 || !strings.Contains(strings.Join(result.Warnings, "; "), "reserved coverage slots uncovered") {
		t.Errorf("warnings = %v, want the reserved slots named", result.Warnings)
	}
	// repeated validate reads identical state: the dry-run
	// finalization must not mutate the environment or draft.
	again := env.validateDraft(uncovered)
	if strings.Join(again.Violations, "; ") != joined {
		t.Errorf("second validate violations = %v, want identical to first %v", again.Violations, result.Violations)
	}
	if len(env.req.WorkExercises) != 7 || env.targeting.Scores["back"] != 0.9 {
		t.Errorf("validate mutated the environment: pool %d scores %v", len(env.req.WorkExercises), env.targeting.Scores)
	}

	corrected := finalizeFixtureDraft(
		"chest-press", "back-row", "shoulder-press", "leg-squat", "glute-bridge", "arm-curl")
	if result := env.validateDraft(corrected); !result.Valid {
		t.Fatalf("corrected draft violations = %v, want valid", result.Violations)
	}
	first, err := env.finalizeDraft(corrected)
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.finalizeDraft(corrected)
	if err != nil {
		t.Fatal(err)
	}
	firstJSON, _ := json.Marshal(first.Training)
	secondJSON, _ := json.Marshal(second.Training)
	if string(firstJSON) != string(secondJSON) {
		t.Errorf("finalize is not deterministic:\n%s\n%s", firstJSON, secondJSON)
	}
	// the recorded load mirrors the judged training routines.
	loadJSON, _ := json.Marshal(first.Load.Routines)
	trainingRoutines, _ := json.Marshal(loadRoutinesFromTraining(first.Training))
	if string(loadJSON) != string(trainingRoutines) {
		t.Errorf("recorded load routines diverge from the training:\n%s\n%s", loadJSON, trainingRoutines)
	}
	for _, routine := range first.Training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			if block.Repeats < 3 || block.Repeats > 4 {
				t.Errorf("finalized work block repeats %d, outside the declared 3-4", block.Repeats)
			}
		}
	}
}

// TestFinalizeDraftOpenerProtectionAndQuantizedRests covers the
// representative parity surfaces on the draft path: a protected
// opener keeps its asked minutes through duration scaling, and
// rests land on the declared step.
func TestFinalizeDraftOpenerProtectionAndQuantizedRests(t *testing.T) {
	env := finalizeFixtureEnv(t)
	opener := model.Exercise{
		ID: "machine-walk", Name: "Machine Walk", Equipment: []string{"machine-walk"},
		MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"},
		Muscles: []string{"legs"}, Mode: "duration", Difficulty: 20,
	}
	env.req.WorkExercises = append([]model.Exercise{opener}, env.req.WorkExercises...)
	env.req.ElementCatalog = []model.Exercise{opener}
	element := pipeline.ExplicitElement{
		Kind: "opener", ExerciseID: "machine-walk", Source: "gym",
		Rank: 1, Minutes: 5, Matched: true,
	}
	env.resolution = elementResolution{
		elements: []pipeline.ExplicitElement{element},
		pins:     []softPin{{element: element, exercise: opener}},
		poolByID: map[string]model.Exercise{"machine-walk": opener},
	}
	env.workDuration = 35
	draft := finalizeFixtureDraft(
		"chest-press", "back-row", "shoulder-press", "leg-squat", "glute-bridge", "arm-curl")
	draft.Selection.Exercises = append([]pipeline.SelectedExercise{
		{ExerciseID: "machine-walk", Phase: "work"},
	}, draft.Selection.Exercises...)
	for i := range draft.Load.Routines[1].Blocks {
		draft.Load.Routines[1].Blocks[i].Rest = 62
		draft.Load.Routines[1].Blocks[i].Activities[0].Rest = 62
		draft.Load.Routines[1].Blocks[i].Activities[0].Reps = 8
	}
	draft.Load.Routines[1].Blocks = append([]pipeline.ProgrammedBlock{
		{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "machine-walk", Duration: 300}}},
	}, draft.Load.Routines[1].Blocks...)

	if result := env.validateDraft(draft); !result.Valid {
		t.Fatalf("opener draft violations = %v, want valid", result.Violations)
	}
	finalized, err := env.finalizeDraft(draft)
	if err != nil {
		t.Fatal(err)
	}
	var work *model.Routine
	for i := range finalized.Training.Routines {
		if finalized.Training.Routines[i].Type == "work" {
			work = &finalized.Training.Routines[i]
		}
	}
	if work == nil || len(work.Blocks) == 0 {
		t.Fatalf("finalized routines = %+v, want a work routine", finalized.Training.Routines)
	}
	openerBlock := work.Blocks[0]
	if len(openerBlock.Activities) != 1 || openerBlock.Activities[0].ExerciseID != "machine-walk" ||
		openerBlock.Activities[0].Duration != 300 || openerBlock.Repeats != 1 {
		t.Errorf("opener block = %+v, want machine-walk 300s x1 protected", openerBlock)
	}
	for _, block := range work.Blocks[1:] {
		if block.Rest%15 != 0 {
			t.Errorf("block rest %d not quantized to the declared 15s step", block.Rest)
		}
		for _, activity := range block.Activities {
			if activity.Rest%15 != 0 {
				t.Errorf("activity rest %d not quantized to the declared 15s step", activity.Rest)
			}
		}
	}
}

// TestFinalizeDraftDegenerateAndUnknown covers the loud
// failures finalization returns instead of an empty artifact.
func TestFinalizeDraftDegenerateAndUnknown(t *testing.T) {
	env := finalizeFixtureEnv(t)
	unknown := finalizeFixtureDraft("chest-press")
	unknown.Strategy.Methodology = "nope"
	if _, err := env.finalizeDraft(unknown); err == nil ||
		!strings.Contains(err.Error(), "unknown methodology") {
		t.Errorf("unknown methodology err = %v", err)
	}
	empty := finalizeFixtureDraft()
	if _, err := env.finalizeDraft(empty); err == nil {
		t.Error("a draft with no work must fail finalization loud")
	}
	if result := env.validateDraft(empty); result.Valid {
		t.Error("a draft with no work must not validate")
	}
}

// TestFinalizeTrainingArtifactNormalization covers the shared
// artifact normalization: modifier canonicalization, weight
// modifier attach, rest quantization, reps/duration purge,
// non-work strip, routine reorder, opener protection, and
// idempotence on its own output.
func TestFinalizeTrainingArtifactNormalization(t *testing.T) {
	training := &model.Training{
		Name: "Fixture", Methodology: "strength",
		Routines: []model.Routine{
			{Type: "cooldown", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "cat-cow", Duration: 30},
			}}}},
			{Type: "work", Rest: 62, Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{
					{ExerciseID: "machine-walk", Duration: 300},
				}},
				{Repeats: 3, Rest: 62, Activities: []model.Activity{
					{
						ExerciseID: "squat", Reps: 9, Duration: 40, WeightKg: 40, Rest: 62,
						Modifiers: []string{"Weighted_Vest"},
					},
				}},
				{Repeats: 3, Rest: 62, Activities: []model.Activity{
					{ExerciseID: "press", Reps: 9, WeightKg: 20, Rest: 62},
				}},
			}},
			{Type: "warmup", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "hip-stretch", Duration: 30},
			}}}},
		},
	}
	opts := FinalizeArtifactOptions{
		RestStepSeconds: 15, MaxBlockRepeats: 4,
		TargetMinutes: 20, EnforceDuration: true, AmrapCap: true,
		WeightedModifierIDs: map[string]bool{"weighted vest": true, model.WeightModifierID: true},
		WeightModifier:      model.WeightModifierID,
		OpenerMinutes:       map[string]int{"machine-walk": 5},
		PinIDs:              map[string]bool{"machine-walk": true},
	}
	if err := FinalizeTrainingArtifact(training, opts); err != nil {
		t.Fatal(err)
	}
	if training.Routines[0].Type != "warmup" || training.Routines[2].Type != "cooldown" {
		t.Errorf("routine order = %v, want warmup/work/cooldown", training.Routines)
	}
	work := training.Routines[1]
	if work.Blocks[0].Activities[0].Duration != 300 || work.Blocks[0].Repeats != 1 {
		t.Errorf("opener block = %+v, want 300s x1 protected", work.Blocks[0])
	}
	squat := work.Blocks[1].Activities[0]
	if squat.Duration != 0 || squat.Reps == 0 {
		t.Errorf("purged squat = %+v, want reps kept and duration purged", squat)
	}
	if len(squat.Modifiers) != 1 || squat.Modifiers[0] != "weighted vest" {
		t.Errorf("canonicalized modifiers = %v, want [weighted vest]", squat.Modifiers)
	}
	press := work.Blocks[2].Activities[0]
	if len(press.Modifiers) != 1 || press.Modifiers[0] != model.WeightModifierID {
		t.Errorf("auto-attached modifiers = %v, want [%s]", press.Modifiers, model.WeightModifierID)
	}
	if work.Rest%15 != 0 || work.Blocks[1].Rest%15 != 0 || squat.Rest%15 != 0 {
		t.Errorf("rests not quantized: routine %d block %d activity %d", work.Rest, work.Blocks[1].Rest, squat.Rest)
	}
	if training.Duration != training.CalculateDuration() {
		t.Errorf("duration %d, want computed %d", training.Duration, training.CalculateDuration())
	}
	before, _ := json.Marshal(training)
	if err := FinalizeTrainingArtifact(training, opts); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(training)
	if string(before) != string(after) {
		t.Errorf("finalize is not idempotent:\n%s\n%s", before, after)
	}

	// duration-based purge keeps duration; strip drops
	// non-work; an unenforced length is the computed length.
	durationBased := &model.Training{
		Name: "Fixture", Methodology: "mobility",
		Routines: []model.Routine{
			{Type: "warmup", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "hip-stretch", Duration: 30},
			}}}},
			{Type: "work", Blocks: []model.Block{{Repeats: 2, Activities: []model.Activity{
				{ExerciseID: "plank", Reps: 10, Duration: 45},
			}}}},
		},
	}
	if err := FinalizeTrainingArtifact(durationBased, FinalizeArtifactOptions{
		DurationBased: true, StripNonWork: true, TargetMinutes: 30,
	}); err != nil {
		t.Fatal(err)
	}
	if len(durationBased.Routines) != 1 || durationBased.Routines[0].Type != "work" {
		t.Errorf("stripped routines = %+v, want work only", durationBased.Routines)
	}
	plank := durationBased.Routines[0].Blocks[0].Activities[0]
	if plank.Reps != 0 || plank.Duration != 45 {
		t.Errorf("duration-based purge = %+v, want duration kept", plank)
	}
	if durationBased.Duration != durationBased.CalculateDuration() {
		t.Errorf("unenforced duration %d, want computed %d", durationBased.Duration, durationBased.CalculateDuration())
	}
}

// TestFinalizeTrainingArtifactAmrapAndValidation covers the
// AMRAP cap semantics and the structural-validation seam: a
// failing validation keeps the computed length unscaled.
func TestFinalizeTrainingArtifactAmrapAndValidation(t *testing.T) {
	amrap := &model.Training{
		Name: "Fixture", Methodology: "amrap",
		Routines: []model.Routine{
			{Type: "warmup", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "plank", Duration: 300},
			}}}},
			{Type: "work", Blocks: []model.Block{{Repeats: 3, Activities: []model.Activity{
				{ExerciseID: "squat", Reps: 10},
			}}}},
			{Type: "cooldown", Blocks: []model.Block{{Repeats: 1, Activities: []model.Activity{
				{ExerciseID: "plank", Duration: 300},
			}}}},
		},
	}
	opts := FinalizeArtifactOptions{TargetMinutes: 30, EnforceDuration: true, AmrapCap: true}
	if err := FinalizeTrainingArtifact(amrap, opts); err != nil {
		t.Fatal(err)
	}
	if amrap.Duration != 1200 {
		t.Errorf("amrap work cap = %d, want 1200", amrap.Duration)
	}
	before, _ := json.Marshal(amrap)
	if err := FinalizeTrainingArtifact(amrap, opts); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(amrap)
	if string(before) != string(after) {
		t.Errorf("amrap finalize is not idempotent:\n%s\n%s", before, after)
	}
	// unenforced AMRAP still caps, without opener restore.
	unenforced := &model.Training{
		Name: "Fixture", Methodology: "amrap",
		Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{{Repeats: 3, Activities: []model.Activity{
				{ExerciseID: "squat", Reps: 10},
			}}}},
		},
	}
	if err := FinalizeTrainingArtifact(unenforced, FinalizeArtifactOptions{
		TargetMinutes: 30, AmrapCap: true,
		OpenerMinutes: map[string]int{"squat": 5},
	}); err != nil {
		t.Fatal(err)
	}
	if unenforced.Duration != 1800 || unenforced.Routines[0].Blocks[0].Repeats != 3 {
		t.Errorf("unenforced amrap = %+v duration %d, want cap 1800 and repeats untouched",
			unenforced.Routines[0].Blocks[0], unenforced.Duration)
	}

	invalid := &model.Training{
		Name: "Fixture", Methodology: "strength",
		Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{{Repeats: 3, Activities: []model.Activity{
				{ExerciseID: "squat", Reps: 10, Rest: 60},
			}}}},
		},
	}
	err := FinalizeTrainingArtifact(invalid, FinalizeArtifactOptions{
		TargetMinutes: 30, EnforceDuration: true,
		Validate: func() error { return &model.ValidationError{Code: "fixture", Message: "invalid"} },
	})
	if err == nil {
		t.Fatal("validation error must pass through")
	}
	if invalid.Routines[0].Blocks[0].Repeats != 3 {
		t.Errorf("invalid training scaled to repeats %d, want unscaled 3", invalid.Routines[0].Blocks[0].Repeats)
	}
	if invalid.Duration != invalid.CalculateDuration() {
		t.Errorf("invalid duration %d, want computed %d", invalid.Duration, invalid.CalculateDuration())
	}
}
