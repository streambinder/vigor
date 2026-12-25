package llm

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// recentLoadRequest builds a generation request whose only recent
// session trained chest for the given fractional sets, completed
// the given hours ago.
func recentLoadRequest(hoursAgo float64, repeats int, challenge *int) TrainingGenerationRequest {
	completed := time.Now().Add(-time.Duration(hoursAgo * float64(time.Hour)))
	training := model.Training{
		ID:          uuid.New(),
		CreatedAt:   completed.Add(-time.Hour),
		CompletedAt: &completed,
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: repeats, Activities: []model.Activity{{ID: "a1", ExerciseID: "bench-press"}}},
		}}},
	}
	req := TrainingGenerationRequest{
		WorkExercises: []model.Exercise{
			mechExercise("bench-press", "chest", "Push", "compound", "arms"),
			mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		},
		RecentTrainings: []model.Training{training},
		RecentFeedback:  map[uuid.UUID]model.TrainingFeedback{},
	}
	if challenge != nil {
		req.RecentFeedback[training.ID] = model.TrainingFeedback{
			MuscleChallenge: datatypes.NewJSONType(map[string]int{"chest": *challenge}),
		}
	}
	return req
}

func TestLoadRestraintDerivation(t *testing.T) {
	// Hard chest yesterday rests chest only.
	fb := deriveMuscleFeedback(recentLoadRequest(20, 8, nil), elementResolution{}, false)
	if !fb.rest["chest"] || !fb.loadRest["chest"] || fb.rest["back"] {
		t.Fatalf("hard load rest = %v loadRest %v", fb.rest, fb.loadRest)
	}
	if note := feedbackPromptNote(fb); !strings.Contains(note, "Recent-load rest") ||
		!strings.Contains(note, "chest") {
		t.Fatalf("prompt note misses load rest: %q", note)
	}

	// Moderate chest this morning scales cautiously, never rests.
	fb = deriveMuscleFeedback(recentLoadRequest(10, 3, nil), elementResolution{}, false)
	if fb.rest["chest"] || len(fb.loadCautious) != 1 || fb.loadCautious[0] != "chest" {
		t.Fatalf("moderate load = rest %v cautious %v", fb.rest, fb.loadCautious)
	}

	// Explicit chest ask overrides the rest softly, conflict named.
	req := recentLoadRequest(20, 8, nil)
	req.Muscles = []string{"chest"}
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if fb.rest["chest"] || len(fb.loadOverride) != 1 {
		t.Fatalf("override = rest %v loadOverride %v", fb.rest, fb.loadOverride)
	}
	conflicts := feedbackConflicts(fb, elementResolution{})
	if len(conflicts) != 1 || conflicts[0].Opponent != "recent-load rest" ||
		conflicts[0].Winner != "prompt" {
		t.Fatalf("load conflict = %+v", conflicts)
	}

	// Still-sore and load rest union: both sources recorded.
	req = recentLoadRequest(20, 8, nil)
	req.StillSoreMuscles = []string{"chest", "legs"}
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if !fb.soreRest["chest"] || !fb.loadRest["chest"] || !fb.rest["legs"] {
		t.Fatalf("union = sore %v load %v rest %v", fb.soreRest, fb.loadRest, fb.rest)
	}

	// Partner generation derives no restraint (Q-009 boundary).
	req = recentLoadRequest(20, 8, nil)
	req.PartnerGeneration = true
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if len(fb.rest) != 0 || len(fb.loadCautious) != 0 {
		t.Fatalf("partner restraint leaked: %+v", fb)
	}

	// An explicit program is literal: no load rest reshapes it.
	fb = deriveMuscleFeedback(recentLoadRequest(20, 8, nil), elementResolution{}, true)
	if len(fb.rest) != 0 || len(fb.loadCautious) != 0 {
		t.Fatalf("explicit program restrained: %+v", fb)
	}

	// Emphasis never lands on a load-cautious group.
	challenge := 0
	req = recentLoadRequest(10, 3, &challenge)
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if _, ok := fb.emphasis["chest"]; ok {
		t.Fatalf("load-cautious chest emphasized: %v", fb.emphasis)
	}
}

func TestLoadBubbleUpReasons(t *testing.T) {
	poolByID := map[string]model.Exercise{
		"bench-press": mechExercise("bench-press", "chest", "Push", "compound", "arms"),
		"pull-up":     mechExercise("pull-up", "back", "Pull", "compound", "arms"),
	}
	backOnly := feedbackLoad(pipeline.ProgrammedActivity{ExerciseID: "pull-up", Reps: 8})
	withChest := feedbackLoad(
		pipeline.ProgrammedActivity{ExerciseID: "bench-press", Reps: 8, WeightKg: 60},
		pipeline.ProgrammedActivity{ExerciseID: "pull-up", Reps: 8},
	)

	// Applied rest earns its line with the recorded derivation.
	fb := deriveMuscleFeedback(recentLoadRequest(20, 8, nil), elementResolution{}, false)
	reasons := feedbackEffectReasons(fb, nil, backOnly, poolByID, nil, nil, nil, "")
	if len(reasons) != 1 || reasons[0].Decision != "feedback-load-rest" ||
		!strings.Contains(reasons[0].Detail, "chest rested") ||
		!strings.Contains(reasons[0].Detail, "hard load") ||
		!strings.Contains(reasons[0].Detail, "8.0 fractional sets") {
		t.Fatalf("load rest reasons = %+v", reasons)
	}
	// A programme that trains the rested group anyway earns no
	// rest line: the load reduction did not apply.
	if reasons := feedbackEffectReasons(fb, nil, withChest, poolByID, nil, nil, nil, ""); len(reasons) != 0 {
		t.Fatalf("unapplied rest earned a line: %+v", reasons)
	}

	// Override covered by the programme declares the conflict.
	req := recentLoadRequest(20, 8, nil)
	req.Muscles = []string{"chest"}
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	reasons = feedbackEffectReasons(fb, nil, withChest, poolByID, nil, nil, nil, "")
	if len(reasons) != 1 || reasons[0].Decision != "feedback-load-override" {
		t.Fatalf("load override reasons = %+v", reasons)
	}

	// Cautious scaling applied earns its line; unapplied, none.
	fb = deriveMuscleFeedback(recentLoadRequest(10, 3, nil), elementResolution{}, false)
	reasons = feedbackEffectReasons(fb, nil, withChest, poolByID, nil, []string{"chest"}, nil, "")
	if len(reasons) != 1 || reasons[0].Decision != "feedback-load-cautious" ||
		!strings.Contains(reasons[0].Detail, "chest load kept cautious") {
		t.Fatalf("load cautious reasons = %+v", reasons)
	}
	if reasons := feedbackEffectReasons(fb, nil, withChest, poolByID, nil, nil, nil, ""); len(reasons) != 0 {
		t.Fatalf("unapplied cautious earned a line: %+v", reasons)
	}

	// Deload notes bubble up as their own reason.
	reasons = feedbackEffectReasons(muscleFeedback{}, nil, withChest, poolByID,
		nil, nil, []string{"deloaded bench-press (-10% load, -50% sets)"}, "")
	if len(reasons) != 1 || reasons[0].Decision != "feedback-deload" ||
		!strings.Contains(reasons[0].Detail, "bench-press") {
		t.Fatalf("deload reasons = %+v", reasons)
	}

	// No load reduction, no line.
	if reasons := feedbackEffectReasons(muscleFeedback{}, nil, withChest, poolByID,
		nil, nil, nil, ""); len(reasons) != 0 {
		t.Fatalf("no-load reduction reasons = %+v", reasons)
	}
}

func TestDeloadNotesTruthful(t *testing.T) {
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 4, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "bench-press", Reps: 8, WeightKg: 60},
			}},
			{Repeats: 3, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "push-up", Reps: 10},
				{ExerciseID: "pull-up", Reps: 8},
			}},
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "air-squat", Reps: 12},
			}},
		}},
	}}
	got, notes := applyDeload(load, map[string]bool{
		"bench-press": true, "push-up": true, "air-squat": true,
	})
	joined := strings.Join(notes, " | ")
	if !strings.Contains(joined, "deloaded bench-press (-10% load, -50% sets)") {
		t.Fatalf("bench note = %q", joined)
	}
	// Shared block, bodyweight: nothing changed, no line.
	if strings.Contains(joined, "push-up") || strings.Contains(joined, "air-squat") {
		t.Fatalf("unchanged exercise earned a deload note: %q", joined)
	}
	if got.Routines[0].Blocks[0].Repeats != 2 ||
		got.Routines[0].Blocks[1].Repeats != 3 {
		t.Fatalf("deload repeats = %+v", got.Routines[0].Blocks)
	}
}

func TestFlowRecoveryScalingBubbleUp(t *testing.T) {
	poses := []model.FlowPose{
		{ExerciseID: "pose-a", Duration: 40, Rest: 10},
		{ExerciseID: "pose-b", Duration: 10, Rest: 5},
	}
	scaled, detail := scaleFlowRecovery(poses,
		pipeline.HealthAssessment{VolumeModifier: 0.8, IntensityModifier: 0.9})
	if detail == "" || !strings.Contains(detail, "80%") {
		t.Fatalf("flow detail = %q", detail)
	}
	if scaled[0].Duration != 32 || scaled[0].Rest != 15 {
		t.Fatalf("scaled pose = %+v, want 32s hold rest capped 15", scaled[0])
	}
	if scaled[1].Duration != 10 || scaled[1].Rest != 5 {
		t.Fatalf("floor pose changed: %+v", scaled[1])
	}
	if poses[0].Duration != 40 {
		t.Fatal("scaling mutated the input poses")
	}
	// Neutral modifiers change nothing and claim nothing.
	same, detail := scaleFlowRecovery(poses,
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 0.8})
	if detail != "" || same[0].Duration != 40 {
		t.Fatalf("neutral flow scaling = %+v %q", same, detail)
	}
	// Holds already at the floor: no applied load reduction, no line.
	_, detail = scaleFlowRecovery([]model.FlowPose{{ExerciseID: "p", Duration: 10, Rest: 5}},
		pipeline.HealthAssessment{VolumeModifier: 0.7})
	if detail != "" {
		t.Fatalf("floor-only flow claimed load reduction: %q", detail)
	}
}
