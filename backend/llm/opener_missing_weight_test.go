package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// openerMainLiftEnv is the cycle 069 lifecycle shape in
// miniature: a main lift asked to open the session with no
// asked minutes, on a reps-only loadable exercise, over the
// finalize fixture pool and methodology.
func openerMainLiftEnv(t *testing.T, minutes int) (*harnessEnv, model.Exercise) {
	t.Helper()
	env := finalizeFixtureEnv(t)
	mainLift := model.Exercise{
		ID: "main-lift", Name: "Main Lift", Equipment: []string{"barbell"},
		MovementPattern: []string{"Hinge"}, PrimaryMuscles: []string{"legs"},
		Muscles: []string{"legs", "glutes", "back"}, Mode: "reps",
		Loadable: true, Difficulty: 60,
	}
	env.req.WorkExercises = append([]model.Exercise{mainLift}, env.req.WorkExercises...)
	env.req.ElementCatalog = []model.Exercise{mainLift}
	element := pipeline.ExplicitElement{
		Kind: "opener", Name: "Main Lift", ExerciseID: "main-lift",
		Source: "request", Rank: 2, Minutes: minutes, Matched: true,
	}
	env.resolution = elementResolution{
		elements: []pipeline.ExplicitElement{element},
		pins:     []softPin{{element: element, exercise: mainLift}},
		poolByID: map[string]model.Exercise{"main-lift": mainLift},
	}
	return env, mainLift
}

func openerMainLiftDraft() harnessDraft {
	draft := finalizeFixtureDraft(
		"chest-press", "back-row", "shoulder-press", "glute-bridge", "arm-curl")
	draft.Selection.Exercises = append([]pipeline.SelectedExercise{
		{ExerciseID: "main-lift", Phase: "work"},
	}, draft.Selection.Exercises...)
	work := &draft.Load.Routines[1]
	work.Blocks = append(work.Blocks, pipeline.ProgrammedBlock{})
	copy(work.Blocks[2:], work.Blocks[1:])
	work.Blocks[1] = pipeline.ProgrammedBlock{
		Repeats: 3, Rest: 240,
		Activities: []pipeline.ProgrammedActivity{
			{ExerciseID: "main-lift", Reps: 6, WeightKg: 32, Rest: 240},
		},
	}
	return draft
}

// TestFinalizeDraftOpenerMainLiftKeepsDose is the single
// integration regression for cycle 069: an opener main lift
// with no asked minutes, drafted at reps and weight on a
// reps-only loadable exercise, must survive full
// finalization with its dose intact and pass validate and
// the deterministic gate. Before the fix, placement and
// restore recreated it as a 300s duration activity at weight
// 0, which service validation refused as missing_weight
// after validate had called the draft valid.
func TestFinalizeDraftOpenerMainLiftKeepsDose(t *testing.T) {
	env, _ := openerMainLiftEnv(t, 0)
	env.req.Duration = 45
	env.workDuration = 45
	draft := openerMainLiftDraft()
	if result := env.validateDraft(draft); !result.Valid {
		t.Fatalf("main-lift opener draft violations = %v, want valid", result.Violations)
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
	first := work.Blocks[0]
	if len(first.Activities) != 1 || first.Activities[0].ExerciseID != "main-lift" {
		t.Fatalf("first work block = %+v, want the main lift alone first", first)
	}
	activity := first.Activities[0]
	if first.Repeats != 3 || activity.Reps != 6 || activity.Duration != 0 ||
		activity.WeightKg != 32 || activity.Rest != 240 {
		t.Errorf("opener block = %+v, want repeats 3, reps 6, duration 0, weight 32, rest 240", first)
	}
	byID := make(map[string]model.Exercise, len(env.req.WorkExercises))
	for _, ex := range env.req.WorkExercises {
		byID[ex.ID] = ex
	}
	gate := DeterministicGate(JudgeInput{
		Training:    finalized.Training,
		Exercises:   byID,
		Elements:    finalized.Selection.Elements,
		Conflicts:   finalized.Conflicts,
		LoadKind:    model.LoadKindRepRange,
		LoadTargets: finalized.LoadTargets,
	})
	if !gate.Passed {
		t.Errorf("gate violations = %v, want pass on the finalized artifact", gate.Violations)
	}
}

// TestFinalizeDraftOpenerAskedMinutesOnRepsExercise: asked
// minutes never convert a reps-mode exercise to duration;
// mode validation is hard and the reps dose stands.
func TestFinalizeDraftOpenerAskedMinutesOnRepsExercise(t *testing.T) {
	env, _ := openerMainLiftEnv(t, 5)
	finalized, err := env.finalizeDraft(openerMainLiftDraft())
	if err != nil {
		t.Fatal(err)
	}
	for _, routine := range finalized.Training.Routines {
		if routine.Type != "work" || len(routine.Blocks) == 0 {
			continue
		}
		first := routine.Blocks[0]
		if len(first.Activities) != 1 || first.Activities[0].ExerciseID != "main-lift" ||
			first.Activities[0].Reps != 6 || first.Activities[0].Duration != 0 ||
			first.Activities[0].WeightKg != 32 {
			t.Errorf("first work block = %+v, want the main lift at reps 6 and 32kg", first)
		}
		return
	}
	t.Fatal("finalized training has no work routine")
}

// TestDeterministicGateMissingWeightAndMode proves gate
// parity with service validation on the finalized artifact:
// a loadable work exercise at weight 0 and a dose against
// the exercise mode violate, with only the duration-kind
// untargeted exemption service validation grants.
func TestDeterministicGateMissingWeightAndMode(t *testing.T) {
	weightless := func() JudgeInput {
		in := judgeFixtureInput()
		ex := in.Exercises["barbell-deadlift"]
		ex.Mode = "reps"
		ex.Loadable = true
		in.Exercises["barbell-deadlift"] = ex
		in.Training.Routines[1].Blocks[0].Activities[1].WeightKg = 0
		return in
	}
	gate := DeterministicGate(weightless())
	if gate.Passed || !strings.Contains(strings.Join(gate.Violations, "; "), "missing_weight") {
		t.Errorf("gate = %+v, want a missing_weight violation", gate)
	}
	// a pin keeps no exemption: the prompt wins on presence,
	// never on a weightless loadable dose.
	pinned := weightless()
	pinned.Elements = []pipeline.ExplicitElement{{
		Kind: "exercise", Name: "Barbell Deadlift",
		ExerciseID: "barbell-deadlift", Rank: 2, Matched: true,
	}}
	if gate := DeterministicGate(pinned); gate.Passed ||
		!strings.Contains(strings.Join(gate.Violations, "; "), "missing_weight") {
		t.Errorf("pinned gate = %+v, want a missing_weight violation", gate)
	}
	// duration-kind untargeted station: weight 0 by design.
	untargeted := weightless()
	untargeted.LoadKind = model.LoadKindDuration
	if gate := DeterministicGate(untargeted); !gate.Passed {
		t.Errorf("untargeted gate = %+v, want pass", gate)
	}
	// the same station priced: the weight must stand.
	targeted := weightless()
	targeted.LoadKind = model.LoadKindDuration
	targeted.LoadTargets = []pipeline.LoadTarget{
		{ExerciseID: "barbell-deadlift", WeightKg: 60},
	}
	if gate := DeterministicGate(targeted); gate.Passed ||
		!strings.Contains(strings.Join(gate.Violations, "; "), "missing_weight") {
		t.Errorf("targeted gate = %+v, want a missing_weight violation", gate)
	}

	repsAsDuration := judgeFixtureInput()
	ex := repsAsDuration.Exercises["barbell-deadlift"]
	ex.Mode = "reps"
	ex.Loadable = true
	repsAsDuration.Exercises["barbell-deadlift"] = ex
	activity := &repsAsDuration.Training.Routines[1].Blocks[0].Activities[1]
	activity.Reps = 0
	activity.Duration = 300
	activity.WeightKg = 0
	gate = DeterministicGate(repsAsDuration)
	joined := strings.Join(gate.Violations, "; ")
	if gate.Passed || !strings.Contains(joined, "mode_mismatch") ||
		!strings.Contains(joined, "missing_weight") {
		t.Errorf("gate = %+v, want mode_mismatch and missing_weight violations", gate)
	}

	durationAsReps := judgeFixtureInput()
	ex = durationAsReps.Exercises["treadmill-walk"]
	ex.Mode = "duration"
	durationAsReps.Exercises["treadmill-walk"] = ex
	durationAsReps.Training.Routines[1].Blocks[0].Activities[0] = model.Activity{ExerciseID: "treadmill-walk", Reps: 12, Rest: 30}
	if gate := DeterministicGate(durationAsReps); gate.Passed ||
		!strings.Contains(strings.Join(gate.Violations, "; "), "mode_mismatch") {
		t.Errorf("gate = %+v, want a mode_mismatch violation", gate)
	}
}

// TestEnforceSoftPinLoadAbsentOpenerSurvival: a no-minutes
// opener the load dropped returns through survival at its
// priced dose and opens the work routine; without a load
// target a loadable opener is refused and recorded, never
// appended weightless or as an invented duration bout.
func TestEnforceSoftPinLoadAbsentOpenerSurvival(t *testing.T) {
	_, mainLift := openerMainLiftEnv(t, 0)
	element := pipeline.ExplicitElement{
		Kind: "opener", Name: "Main Lift", ExerciseID: "main-lift",
		Source: "request", Rank: 2, Matched: true,
	}
	resolution := elementResolution{
		elements: []pipeline.ExplicitElement{element},
		pins:     []softPin{{element: element, exercise: mainLift}},
	}
	load := func() *pipeline.LoadProgramming {
		return &pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
			Type: "work",
			Blocks: []pipeline.ProgrammedBlock{
				{Repeats: 3, Rest: 60, Activities: []pipeline.ProgrammedActivity{
					{ExerciseID: "push-up", Reps: 10},
				}},
			},
		}}}
	}
	guard := survivalGuard{
		keepIDs: map[string]bool{"main-lift": true},
		targets: map[string]pipeline.LoadTarget{
			"main-lift": {ExerciseID: "main-lift", WeightKg: 32, Reps: 6, Kind: "anchor"},
		},
	}
	restored := load()
	records, survivals := enforceSoftPinLoad(restored, resolution, guard)
	first := restored.Routines[0].Blocks[0]
	if len(first.Activities) != 1 || first.Activities[0].ExerciseID != "main-lift" ||
		first.Activities[0].Reps != 6 || first.Activities[0].Duration != 0 ||
		first.Activities[0].WeightKg != 32 {
		t.Errorf("first block = %+v, want the priced main lift first at reps 6 and 32kg", first)
	}
	if len(survivals) != 1 || survivals[0].Kind != "appended" || len(records) != 1 {
		t.Errorf("records = %+v survivals = %+v, want one appended survival recorded", records, survivals)
	}

	refused := load()
	records, survivals = enforceSoftPinLoad(refused, resolution, survivalGuard{
		keepIDs: map[string]bool{"main-lift": true},
	})
	if loadHasExercise(refused, "main-lift") {
		t.Errorf("load = %+v, want no weightless main lift appended", refused.Routines)
	}
	if len(survivals) != 1 || survivals[0].Kind != "unfilled" ||
		len(records) != 1 || records[0].Winner != "load" {
		t.Errorf("records = %+v survivals = %+v, want the refusal recorded", records, survivals)
	}
}

// TestFinalizeTrainingArtifactOpenerForms covers the shared
// normalization forms directly: asked minutes on a duration
// exercise stay one bout through scaling and restore, a
// no-minutes opener keeps its dose, and preparing the
// finalized artifact again changes nothing (the service
// prepare idempotence cycle 065 requires).
func TestFinalizeTrainingArtifactOpenerForms(t *testing.T) {
	bout := &model.Training{
		Name: "Fixture", Methodology: "strength",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 2, Activities: []model.Activity{
				{ExerciseID: "machine-walk", Duration: 240},
			}},
			{Repeats: 3, Rest: 60, Activities: []model.Activity{
				{ExerciseID: "press", Reps: 9, WeightKg: 20, Rest: 60},
			}},
		}}},
	}
	boutOpts := FinalizeArtifactOptions{
		TargetMinutes: 20, EnforceDuration: true,
		OpenerMinutes: map[string]int{"machine-walk": 5},
		OpenerModes:   map[string]string{"machine-walk": "duration"},
		PinIDs:        map[string]bool{"machine-walk": true},
	}
	if err := FinalizeTrainingArtifact(bout, boutOpts); err != nil {
		t.Fatal(err)
	}
	first := bout.Routines[0].Blocks[0]
	if first.Repeats != 1 || first.Activities[0].Duration != 300 ||
		first.Activities[0].Reps != 0 {
		t.Errorf("bout opener = %+v, want 300s x1 at the asked minutes", first)
	}

	preserved := &model.Training{
		Name: "Fixture", Methodology: "strength",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Rest: 240, Activities: []model.Activity{
				{ExerciseID: "main-lift", Reps: 6, WeightKg: 32, Rest: 240},
			}},
			{Repeats: 3, Rest: 60, Activities: []model.Activity{
				{ExerciseID: "press", Reps: 9, WeightKg: 20, Rest: 60},
			}},
		}}},
	}
	preservedOpts := FinalizeArtifactOptions{
		TargetMinutes: 30, EnforceDuration: true,
		OpenerMinutes: map[string]int{"main-lift": 0},
		OpenerModes:   map[string]string{"main-lift": "reps"},
		PinIDs:        map[string]bool{"main-lift": true},
	}
	if err := FinalizeTrainingArtifact(preserved, preservedOpts); err != nil {
		t.Fatal(err)
	}
	first = preserved.Routines[0].Blocks[0]
	if first.Repeats != 3 || first.Activities[0].Reps != 6 ||
		first.Activities[0].Duration != 0 || first.Activities[0].WeightKg != 32 ||
		first.Activities[0].Rest != 240 {
		t.Errorf("preserved opener = %+v, want repeats 3 at reps 6, 32kg, rest 240", first)
	}
	before := preserved.Routines[0].Blocks[0]
	duration := preserved.Duration
	if err := FinalizeTrainingArtifact(preserved, preservedOpts); err != nil {
		t.Fatal(err)
	}
	after := preserved.Routines[0].Blocks[0]
	if after.Repeats != before.Repeats ||
		after.Activities[0].Reps != before.Activities[0].Reps ||
		after.Activities[0].WeightKg != before.Activities[0].WeightKg ||
		after.Activities[0].Rest != before.Activities[0].Rest ||
		preserved.Duration != duration {
		t.Errorf("second finalize moved the opener: %+v duration %d, want %+v duration %d",
			after, preserved.Duration, before, duration)
	}
}
