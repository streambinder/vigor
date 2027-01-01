package llm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// freshFixture is a snapshot with positive evidence on every
// signal and a fully recovered score (cycle 082).
func freshFixture() (pipeline.HealthAssessment, *model.HealthSnapshot) {
	score := 0.0
	health := pipeline.HealthAssessment{
		VolumeModifier: 1, IntensityModifier: 1,
		RecoveryScore: &score,
	}
	snapshot := &model.HealthSnapshot{
		SleepHours: 8, SleepBaseline: 7.5, SleepPresent: true,
		HRVRMSSD: 60, HRVZScore: 0.4, HRVHasZScore: true,
		HRVPresent: true,
		RestingHR:  52, RHRBaseline: 55, RHRPresent: true,
	}
	return health, snapshot
}

func freshLoad() pipeline.LoadProgramming {
	return pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "machine-press", Reps: 8, WeightKg: 100, Rest: 90},
				{ExerciseID: "machine-row", Reps: 8, WeightKg: 80, Rest: 90},
			}},
		}},
	}}
}

func freshTargets(t *testing.T) []pipeline.LoadTarget {
	t.Helper()
	catalog := loadFixtureCatalog()
	classes := shippedLoadClasses(t)
	var targets []pipeline.LoadTarget
	for _, id := range []string{"machine-press", "machine-row"} {
		class, matched := model.LoadClassFor(classes, catalog[id])
		if !matched {
			t.Fatalf("no class for %s", id)
		}
		weight := 100.0
		if id == "machine-row" {
			weight = 80
		}
		targets = append(targets, pipeline.LoadTarget{
			ExerciseID: id, ClassID: class.ID, Kind: "anchor",
			WeightKg: weight, Reps: 8,
		})
	}
	return targets
}

// Cycle 082: a fresh gate with joint pain on a primary
// muscle leaves that muscle alone and accelerates the other
// work at most +5 percent, reps untouched.
func TestReadinessAccelerationJointPainSkip(t *testing.T) {
	health, snapshot := freshFixture()
	feedback := muscleFeedback{jointPain: []string{"chest"}}
	load, detail, applied, accelerated := applyReadiness(
		freshLoad(), health, snapshot, feedback, nil,
		freshTargets(t), shippedLoadClasses(t),
		loadFixtureCatalog(), nil, 10)
	if !applied || !strings.Contains(detail, "accelerated") {
		t.Fatalf("detail = %q applied %v", detail, applied)
	}
	work := load.Routines[0].Blocks[0].Activities
	if work[0].WeightKg != 100 {
		t.Fatalf("joint-pain chest accelerated: %+v", work[0])
	}
	if work[1].WeightKg <= 80 || work[1].WeightKg > 84 ||
		work[1].Reps != 8 {
		t.Fatalf("fresh row = %+v, want load up at most 5%%, reps held", work[1])
	}
	if accelerated["machine-press"] || !accelerated["machine-row"] {
		t.Fatalf("accelerated = %v", accelerated)
	}
	// provenance annotates the bonus serve only
	annotated := annotateScaledTargets(freshTargets(t), load,
		scalingReasons(freshTargets(t), nil, nil, nil, nil,
			true, accelerated))
	for _, target := range annotated {
		if target.ExerciseID == "machine-row" &&
			(target.PreScalingWeightKg != 80 ||
				target.ScalingReason != readinessAccelerationReason) {
			t.Fatalf("row provenance = %+v", target)
		}
		if target.ExerciseID == "machine-press" &&
			target.ScalingReason != "" {
			t.Fatalf("press provenance = %+v, want none", target)
		}
	}
}

// Cycle 082: a missing snapshot earns no bonus, and a quiet
// snapshot without positive evidence does not pass the gate.
func TestReadinessAccelerationGateEvidence(t *testing.T) {
	health, snapshot := freshFixture()
	if factor, _ := freshReadinessFactor(health, nil, model.LoadState{}); factor != 1 {
		t.Fatalf("missing snapshot factor = %v, want 1", factor)
	}
	load, detail, applied, _ := applyReadiness(
		freshLoad(), health, nil, muscleFeedback{}, nil,
		freshTargets(t), shippedLoadClasses(t),
		loadFixtureCatalog(), nil, 10)
	if applied || detail != "" ||
		load.Routines[0].Blocks[0].Activities[0].WeightKg != 100 {
		t.Fatalf("missing snapshot accelerated: %+v %q", load, detail)
	}
	// score alone, every signal negative or absent and a
	// moderate load inside 48 hours: no bonus
	quiet := &model.HealthSnapshot{
		SleepHours: 6, SleepBaseline: 7.5, SleepPresent: true,
	}
	loadState := model.LoadState{Sessions: []model.SessionLoad{
		{HoursAgo: 20, FractionalSets: map[string]float64{"chest": 4}},
	}}
	if factor, signals := freshReadinessFactor(health, quiet, loadState); factor != 1 || signals != 0 {
		t.Fatalf("quiet factor %v signals %d, want 1/0", factor, signals)
	}
	// gradient endpoints and midpoint
	for score, want := range map[float64]float64{
		0: 1.05, 0.125: 1.025, 0.25: 1,
	} {
		health.RecoveryScore = &score
		if factor, _ := freshReadinessFactor(health, snapshot, model.LoadState{}); factor != want {
			t.Fatalf("score %v factor %v, want %v", score, factor, want)
		}
	}
	score := 0.26
	health.RecoveryScore = &score
	if factor, _ := freshReadinessFactor(health, snapshot, model.LoadState{}); factor != 1 {
		t.Fatalf("above gate factor = %v, want 1", factor)
	}
}

// Cycle 082: an explicit stated dose is a ceiling; the
// bonus never serves above the kilograms asked, and the
// class minimum step caps the bonus below +5 percent.
func TestReadinessAccelerationExplicitCeiling(t *testing.T) {
	health, snapshot := freshFixture()
	targets := freshTargets(t)
	targets[0].Kind = "explicit"
	load, _, _, accelerated := applyReadiness(
		freshLoad(), health, snapshot, muscleFeedback{}, nil,
		targets, shippedLoadClasses(t), loadFixtureCatalog(), nil, 10)
	work := load.Routines[0].Blocks[0].Activities
	if work[0].WeightKg != 100 || accelerated["machine-press"] {
		t.Fatalf("explicit dose accelerated: %+v", work[0])
	}
	// small isolation class step 2.5 percent caps the bonus
	catalog := loadFixtureCatalog()
	classes := shippedLoadClasses(t)
	class, _ := model.LoadClassFor(classes, catalog["dumbbell-curl"])
	curlLoad := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "dumbbell-curl", Reps: 10, WeightKg: 20, Rest: 60},
			}},
		}},
	}}
	curlTargets := []pipeline.LoadTarget{{
		ExerciseID: "dumbbell-curl", ClassID: class.ID,
		Kind: "anchor", WeightKg: 20, Reps: 10,
	}}
	load, _, applied, _ := applyReadiness(
		curlLoad, health, snapshot, muscleFeedback{}, nil,
		curlTargets, classes, catalog, nil, 10)
	got := load.Routines[0].Blocks[0].Activities[0].WeightKg
	if !applied || got != 20.5 {
		t.Fatalf("curl = %v applied %v, want 20.5 class-step cap", got, applied)
	}
}

// Cycle 082: a bonus serve performed as served anchors next
// at the pre-bonus weight; the bonus does not compound into
// permanent capacity. A reduction keeps the performed dose.
func TestReadinessAccelerationNoCompounding(t *testing.T) {
	installAnchorClock(t)
	session := anchorSession("machine-press", 105, 8, 3)
	load := pipeline.LoadProgramming{
		LoadTargets: []pipeline.LoadTarget{{
			ExerciseID: "machine-press", Kind: "anchor",
			WeightKg: 100, Reps: 8,
			PreScalingWeightKg: 100,
			ScalingReason:      readinessAccelerationReason,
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
	if len(anchors) != 1 || anchors[0].LastWeight != 100 {
		t.Fatalf("anchors = %+v, want pre-bonus 100, no compounding", anchors)
	}
	target := targetFor(t, extractLoadTargets(
		[]pipeline.SelectedExercise{
			{ExerciseID: "machine-press", Phase: "work"},
		},
		loadFixtureCatalog(), anchors, shippedLoadClasses(t),
		strengthLoadRules(), 80, nil, nil, nil), "machine-press")
	if target.WeightKg != 100 {
		t.Fatalf("target = %+v, want base 100kg", target)
	}
}
