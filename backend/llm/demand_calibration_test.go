package llm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// Cycle 085: a stated kilogram dose prices as the explicit
// target over the prior, kind explicit, never the silent
// prior the advanced profile received.
func TestDemandExplicitDosePricesOverPrior(t *testing.T) {
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}
	targets := extractLoadTargets(selected, catalog, nil,
		shippedLoadClasses(t), strengthLoadRules(), 80, nil, nil,
		map[string]float64{"machine-press": 140})
	target := targetFor(t, targets, "machine-press")
	if target.Kind != "explicit" || target.WeightKg != 140 {
		t.Fatalf("target = %+v, want explicit 140kg", target)
	}
}

// Cycle 085: extraction keeps a stated dose only when the
// number appears in the claimed part; an invented dose drops
// while the element stands.
func TestDemandExplicitDoseProvenance(t *testing.T) {
	raw := []rawElement{
		{Mention: "squat", Kind: "exercise", Source: "request", WeightKg: 140},
		{Mention: "press", Kind: "exercise", Source: "request", WeightKg: 999},
	}
	elements := validateRawElements(raw,
		"squat 1x3 at 140 kg, then press", "")
	if len(elements) != 2 || elements[0].WeightKg != 140 ||
		elements[1].WeightKg != 0 {
		t.Fatalf("elements = %+v, want dose 140 kept, 999 dropped", elements)
	}
}

// Cycle 085: a contraindicated pin prices no explicit dose
// and the conflict record names the withheld dose.
func TestDemandContraindicatedDoseWithheld(t *testing.T) {
	exercise := model.Exercise{
		ID: "overhead-press", Name: "Overhead Press",
		PrimaryMuscles:  []string{"shoulders"},
		MovementPattern: []string{"overhead press"},
		Loadable:        true, Mode: "reps",
	}
	resolution := elementResolution{pins: []softPin{{
		element: pipeline.ExplicitElement{
			Kind: "exercise", Name: "overhead press",
			Source: "request", Rank: rankRequest, WeightKg: 60,
		},
		exercise: exercise,
	}}}
	patterns := []string{"overhead press"}
	if doses := resolution.explicitDoses(patterns); len(doses) != 0 {
		t.Fatalf("doses = %v, want withheld under contraindication", doses)
	}
	records := contraindicationConflicts(resolution, patterns, nil)
	if len(records) != 1 ||
		!strings.Contains(records[0].Reason, "60kg dose is withheld") {
		t.Fatalf("records = %+v, want withheld-dose bubble", records)
	}
}

// Cycle 085: challenge 0 twice running steps the anchored
// load by the class minimum instead of a second rep
// increment at a fixed weight; once keeps the rep path.
func TestDemandChallengeRunStepsLoad(t *testing.T) {
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}
	anchors := []pipeline.LoadAnchor{{
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 100, LastReps: 8,
	}}
	classes := shippedLoadClasses(t)
	once := targetFor(t, extractLoadTargets(selected, catalog,
		anchors, classes, strengthLoadRules(), 80,
		map[string]int{"chest": 0}, map[string]int{"chest": 1},
		nil), "machine-press")
	if once.WeightKg != 100 || once.Reps != 10 {
		t.Fatalf("once = %+v, want 100kg x10 rep path", once)
	}
	twice := targetFor(t, extractLoadTargets(selected, catalog,
		anchors, classes, strengthLoadRules(), 80,
		map[string]int{"chest": 0}, map[string]int{"chest": 2},
		nil), "machine-press")
	if twice.WeightKg <= 100 || twice.Reps != strengthLoadRules().RepRange.Min {
		t.Fatalf("twice = %+v, want load step and rep reset", twice)
	}
}

// Cycle 085: a draft below its priced target violates
// without a declared brake reason and warns only with one.
func TestDemandValidateTargetDeviation(t *testing.T) {
	strength := model.Methodology{ID: "strength", Name: "Strength"}
	work := model.MethodologyWork{
		MinDifficulty: 10, MaxDifficulty: 90,
		ActivitiesPerBlock: model.CountRange{Min: 1, Max: 6},
		Repeats:            model.CountRange{Min: 1, Max: 6},
		Load:               strengthLoadRules(),
	}
	if err := strength.SetWork(work); err != nil {
		t.Fatal(err)
	}
	exercise := loadFixtureCatalog()["machine-press"]
	exercise.Name = "Machine Press"
	exercise.Difficulty = 50
	env := &harnessEnv{
		req: TrainingGenerationRequest{
			Profiles:      []model.Profile{{Weight: 80}},
			WorkExercises: []model.Exercise{exercise},
			Methodologies: []model.Methodology{strength},
			LoadClasses:   shippedLoadClasses(t),
			Duration:      45,
		},
		history: pipeline.HistoryAnalysis{Anchors: []pipeline.LoadAnchor{{
			ExerciseID: "machine-press", Performed: true,
			LastWeight: 100, LastReps: 8,
		}}},
		workDuration: 45,
		tracker:      NewKnowledgeTracker(),
	}
	draft := harnessDraft{
		Strategy: pipeline.Strategy{
			Methodology: "strength", VolumeTarget: "high",
			IntensityTarget: "moderate",
			Summarizable:    pipeline.Summarizable{Summary: "s"},
		},
		Selection: pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "machine-press", Phase: "work"},
			},
			Summarizable: pipeline.Summarizable{Summary: "s"},
		},
		Load: pipeline.LoadProgramming{
			Routines: []pipeline.ProgrammedRoutine{
				{Type: "work", Rest: 60, Blocks: []pipeline.ProgrammedBlock{
					{Repeats: 3, Rest: 90, Activities: []pipeline.ProgrammedActivity{
						{ExerciseID: "machine-press", Reps: 8, WeightKg: 50, Rest: 90},
					}},
				}},
			},
			Summarizable: pipeline.Summarizable{Summary: "s"},
		},
		Copy: pipeline.CreativeCopy{Name: "Iron", Description: "session"},
	}
	result := env.validateDraft(draft)
	found := false
	for _, violation := range result.Violations {
		if strings.Contains(violation, "differs from priced target 100kg") {
			found = true
		}
	}
	if !found {
		t.Fatalf("violations = %v, want priced-target violation", result.Violations)
	}
	env.feedback.jointPain = []string{"chest"}
	result = env.validateDraft(draft)
	for _, violation := range result.Violations {
		if strings.Contains(violation, "differs from priced target") {
			t.Fatalf("joint-pain deviation violated: %v", result.Violations)
		}
	}
	warned := false
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "joint pain caution") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("warnings = %v, want joint-pain caution warning", result.Warnings)
	}
}

// Cycle 085: a cautious-scaled serve performed as served
// anchors next at the pre-scaling capacity, never ratcheted
// down to the braked dose.
func TestDemandScalingAntiRatchet(t *testing.T) {
	installAnchorClock(t)
	session := anchorSession("machine-press", 90, 8, 3)
	load := pipeline.LoadProgramming{
		LoadTargets: []pipeline.LoadTarget{{
			ExerciseID: "machine-press", Kind: "anchor",
			WeightKg: 100, Reps: 8,
			PreScalingWeightKg: 100,
			ScalingReason:      "joint-pain caution",
		}},
	}
	encoded, err := json.Marshal(load)
	if err != nil {
		t.Fatal(err)
	}
	session.Trajectory = &model.Trajectory{Steps: []model.ModelStep{{
		Step: string(pipeline.StepProgramLoad),
		LLM:  datatypes.NewJSONType(model.LLMStep{Output: string(encoded)}),
	}}}
	anchors := CollectLoadAnchors(
		[]model.Training{session},
		anchorFeedback([]model.Training{session}, "", nil))
	if len(anchors) != 1 || anchors[0].LastWeight != 90 ||
		anchors[0].CapacityWeightKg != 100 {
		t.Fatalf("anchors = %+v, want performed 90 capacity 100", anchors)
	}
	target := targetFor(t, extractLoadTargets(
		[]pipeline.SelectedExercise{
			{ExerciseID: "machine-press", Phase: "work"},
		},
		loadFixtureCatalog(), anchors, shippedLoadClasses(t),
		strengthLoadRules(), 80, nil, nil, nil), "machine-press")
	if target.WeightKg != 100 {
		t.Fatalf("target = %+v, want capacity 100kg, no ratchet", target)
	}

	// annotation records the brake on the served target
	annotated := annotateScaledTargets(
		[]pipeline.LoadTarget{{
			ExerciseID: "machine-press", WeightKg: 100,
		}},
		pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{
				{Repeats: 3, Activities: []pipeline.ProgrammedActivity{
					{ExerciseID: "machine-press", Reps: 8, WeightKg: 90},
				}},
			}},
		}},
		map[string]string{"machine-press": "joint-pain caution"})
	if annotated[0].PreScalingWeightKg != 100 ||
		annotated[0].ScalingReason != "joint-pain caution" {
		t.Fatalf("annotated = %+v, want pre-scaling provenance", annotated)
	}
}
