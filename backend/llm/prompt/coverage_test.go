package prompt

import (
	"bytes"
	"testing"
	"time"

	qt "github.com/valyala/quicktemplate"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func coverageProfile() model.Profile {
	data := datatypes.JSON(`{"goals":["strength"],"injuries":[{"description":"knee pain","year":2021},{"description":"wrist sprain","year":2023}],"limitations":["no jumping","no overhead"],"conditions":["asthma"],"preferences":{"exercises":["squat"],"equipment":["barbell"]}}`)
	return model.Profile{
		FirstName: "Ada",
		Birthdate: time.Date(1990, 5, 4, 0, 0, 0, 0, time.UTC),
		Gender:    "female",
		Language:  "italian",
		Height:    168,
		Weight:    62,
		Data:      data,
	}
}

func coverageExercises() []model.Exercise {
	return []model.Exercise{
		{ID: "squat", Name: "Squat", Muscles: []string{"quads", "glutes"}, Equipment: []string{"barbell"}, Mode: "reps"},
		{ID: "plank", Name: "Plank", Muscles: []string{"core"}, Equipment: []string{}, Mode: "duration"},
		{ID: "row", Name: "Row", Muscles: []string{}, Equipment: []string{"cable", "bench"}, Mode: "either"},
	}
}

func TestPromptTemplatesCoverage(t *testing.T) {
	profile := coverageProfile()
	exercises := coverageExercises()
	facts := "[FACTS]\n- [fact-one] fact one"
	outputs := map[string]string{}
	flowSelection := pipeline.PoseSelection{Poses: []pipeline.SelectedPose{
		{ExerciseID: "squat", Rationale: "primary lift"},
		{ExerciseID: "plank", Rationale: "prep"},
	}}
	flowPoses := []model.FlowPose{
		{ExerciseID: "squat", Duration: 30, Rest: 10},
		{ExerciseID: "plank", Duration: 30, Rest: 10},
	}
	outputs["flowSelectPosesSystem"] = FlowSelectPosesSystem(
		pipeline.MuscleTargeting{PrimaryMuscles: []string{"quads"}, SecondaryMuscles: []string{"core"}},
		pipeline.ConstraintExtraction{ContraindicatedPatterns: []string{"overhead press"}},
		pipeline.HistoryAnalysis{}, 30, 26)
	outputs["flowSelectPosesUser"] = GenFlowSelectPoses(profile, []string{"quads", "core"}, true, exercises, facts, "note", "gentle please", 30, 26)
	outputs["flowProgramFlowSystem"] = FlowProgramFlowSystem()
	outputs["flowProgramFlowUser"] = GenFlowProgramFlow(flowSelection,
		pipeline.MuscleTargeting{PrimaryMuscles: []string{"quads"}},
		pipeline.ConstraintExtraction{}, profile, facts, "note", "gentle please", 30)
	outputs["flowWriteCopySystem"] = FlowWriteCopySystem("italian")
	outputs["flowWriteCopyUser"] = GenFlowWriteCopy(
		pipeline.MuscleTargeting{PrimaryMuscles: []string{"quads"}}, flowSelection, flowPoses,
		pipeline.ConstraintExtraction{}, pipeline.HistoryAnalysis{},
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1}, []string{"Leg Day"},
		[]pipeline.DecisionReason{{Decision: "targeting", Factor: "muscles", Detail: "quads"}}, "[USED KNOWLEDGE] claim")
	outputs["flowReasoningSystem"] = FlowReasoningSystem()

	methodology := &model.Methodology{ID: "strength", Description: "progressive overload"}
	methodologies := []model.Methodology{{ID: "strength", Description: "d1"}, {ID: "circuit", Description: "d2"}}
	outputs["strategySystemPre"] = NodeStrategySystem(methodology, nil, nil, false)
	outputs["strategySystemPreExplicit"] = NodeStrategySystem(methodology, nil, nil, true)
	outputs["strategySystemPick"] = NodeStrategySystem(nil, methodologies, map[string]int{"strength": 12}, false)
	outputs["strategyUserFull"] = NodeStrategyUser([]model.Goal{{ID: "g1", Description: "build muscle"}}, 0.8, 0.9, "tired", "history facts", "user ask", 45, false, facts)
	outputs["strategyUserBare"] = NodeStrategyUser(nil, 1, 1, "", "", "", 30, true, "")

	outputs["exercisesSystemExplicit"] = NodeExercisesSystem(false, 4, 8, true, "schema text", "", nil)
	outputs["exercisesSystemPlain"] = NodeExercisesSystem(false, 4, 8, false, "", "", nil)
	outputs["exercisesSystemSkip"] = NodeExercisesSystem(true, 4, 8, false, "", "", nil)
	outputs["exercisesUserFull"] = NodeExercisesUser("strength",
		[]string{"quads"}, []string{"core"}, []string{"shoulders"},
		[]string{"overhead press"}, []string{"burpee"},
		exercises, exercises, exercises, exercises,
		[]string{"squat"}, facts, "note", false)
	outputs["exercisesUserSkip"] = NodeExercisesUser("strength",
		[]string{"quads"}, nil, nil, nil, nil,
		exercises, nil, nil, nil, nil, "", "", true)

	outputs["loadSystemFull"] = NodeLoadSystem(methodology, true, true, false)
	outputs["loadSystemExplicit"] = NodeLoadSystem(methodology, false, false, true)
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "squat", Phase: "work"},
		{ExerciseID: "plank", Phase: "warmup"},
		{ExerciseID: "row", Phase: "cooldown"},
	}
	progressions := []pipeline.ProgressionSignal{
		{ExerciseID: "squat", Action: "increase_weight", FromWeight: 55, ToWeight: 60, Signal: "too_easy"},
		{ExerciseID: "row", Action: "increase_reps", Signal: "ok"},
	}
	targets := []pipeline.LoadTarget{
		{ExerciseID: "squat", ClassID: "large_compound", Kind: "increase", WeightKg: 63, Reps: 6},
	}
	modifiers := []model.Modifier{
		{ID: "weighted-vest", Patterns: []string{"squat"}, Antipatterns: []string{"plank"}},
		{ID: "band", Patterns: []string{"row"}},
	}
	outputs["loadUserFull"] = NodeLoadUser(selected,
		map[string]string{"squat": "reps", "plank": "duration"},
		map[string]bool{"squat": true}, map[string]int{"squat": 55},
		targets, "high", "moderate",
		modifiers, map[string][]float64{"weighted-vest": {5, 10}},
		facts, "note", []string{"barbell"}, []string{"cable"},
		false, 45, "requested program text", 2, model.CountRange{Min: 2, Max: 2}, model.CountRange{Min: 3, Max: 4})
	outputs["loadUserBare"] = NodeLoadUser(nil, nil, nil, nil, nil, "", "", nil, nil, "", "", nil, nil, true, 30, "", 0, model.CountRange{}, model.CountRange{})

	strategy := pipeline.Strategy{Methodology: "strength"}
	targeting := pipeline.MuscleTargeting{PrimaryMuscles: []string{"quads"}, SecondaryMuscles: []string{"core"}, AvoidMuscles: []string{"shoulders"}}
	selection := pipeline.ExerciseSelection{
		Exercises: []pipeline.SelectedExercise{
			{ExerciseID: "squat", Phase: "work", Rationale: "primary lift"},
			{ExerciseID: "plank", Phase: "warmup", Rationale: "prep"},
		},
		Excluded: []pipeline.ExcludedExercise{{ExerciseID: "burpee", Reason: "contraindicated"}},
	}
	history := pipeline.HistoryAnalysis{
		Progressions: progressions,
		RecentIssue:  "last session felt too long",
	}
	constraints := pipeline.ConstraintExtraction{
		ContraindicatedPatterns: []string{"overhead press"},
		Accommodations:          []string{"reduce range of motion"},
	}
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Rest: 60, Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Rest: 90, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "squat", Reps: 8}}},
			{Repeats: 0, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "row", Reps: 10}}},
		}},
		{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{{Activities: []pipeline.ProgrammedActivity{{ExerciseID: "plank"}}}}},
	}}
	health := pipeline.HealthAssessment{VolumeModifier: 0.8, IntensityModifier: 0.9, ExtendWarmup: true}
	outputs["creativeSystem"] = NodeCreativeSystem("italian")
	outputs["creativeUserFull"] = NodeCreativeUser(strategy, targeting, selection, history, constraints, load, health,
		[]string{"Leg Day"}, "derived summary",
		[]pipeline.CalibrationCoverage{{Muscle: "shoulders", ExerciseID: "press"}},
		[]string{"chest"}, []string{"overhead press"}, "knee pain", fullWhyTrail(), "[USED KNOWLEDGE] claim")
	outputs["creativeUserCautionNoConditions"] = NodeCreativeUser(strategy, targeting, selection, history, constraints, load, health,
		nil, "", nil, nil, []string{"overhead press"}, "", nil, "")
	outputs["creativeUserBare"] = NodeCreativeUser(pipeline.Strategy{}, pipeline.MuscleTargeting{}, pipeline.ExerciseSelection{},
		pipeline.HistoryAnalysis{}, pipeline.ConstraintExtraction{}, pipeline.LoadProgramming{},
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1}, nil, "", nil, nil, nil, "", nil, "")
	outputs["creativeUserAccommodationsOnly"] = NodeCreativeUser(strategy, targeting, selection, history,
		pipeline.ConstraintExtraction{Accommodations: []string{"use a chair"}},
		load, health, nil, "", nil, nil, nil, "", nil, "")
	outputs["refineSystem"] = RefineSystem("italian")
	outputs["refineUser"] = RefineUser("{}", "- push-up", "request", "trajectory", "conditions", "critique", "hint", "knowledge")

	for name, out := range outputs {
		if out == "" {
			t.Errorf("%s returned an empty string", name)
		}
	}

	// Stream and Write variants of every template.
	var buf bytes.Buffer
	w := qt.AcquireWriter(&buf)
	defer qt.ReleaseWriter(w)
	StreamFlowReasoningSystem(w)
	StreamFlowSelectPosesSystem(w, pipeline.MuscleTargeting{}, pipeline.ConstraintExtraction{}, pipeline.HistoryAnalysis{}, 20, 18)
	StreamGenFlowSelectPoses(w, profile, []string{"quads"}, true, exercises, facts, "note", "ask", 30, 26)
	StreamFlowProgramFlowSystem(w)
	StreamGenFlowProgramFlow(w, flowSelection, pipeline.MuscleTargeting{}, pipeline.ConstraintExtraction{}, profile, facts, "note", "ask", 30)
	StreamFlowWriteCopySystem(w, "italian")
	StreamGenFlowWriteCopy(w, pipeline.MuscleTargeting{}, flowSelection, flowPoses, pipeline.ConstraintExtraction{}, pipeline.HistoryAnalysis{}, pipeline.HealthAssessment{}, nil, nil, "")
	StreamNodeCreativeSystem(w, "italian")
	StreamNodeCreativeUser(w, strategy, targeting, selection, history, constraints, load, health, []string{"Leg Day"}, "derived", []pipeline.CalibrationCoverage{{Muscle: "shoulders", ExerciseID: "press"}}, []string{"chest"}, []string{"overhead press"}, "knee", []pipeline.DecisionReason{{Decision: "methodology", Subject: "strength", Factor: "preselected"}}, "")
	StreamNodeExercisesSystem(w, false, 4, 8, true, "schema", "", nil)
	StreamNodeExercisesUser(w, "strength", []string{"quads"}, []string{"core"}, []string{"shoulders"}, []string{"overhead"}, []string{"burpee"}, exercises, exercises, exercises, exercises, []string{"squat"}, facts, "note", false)
	StreamNodeLoadSystem(w, methodology, true, true, false)
	StreamNodeLoadUser(w, selected, map[string]string{"squat": "reps"}, map[string]bool{"squat": true}, map[string]int{"squat": 55}, targets, "high", "moderate", modifiers, map[string][]float64{"band": {2.5}}, facts, "note", []string{"barbell"}, nil, false, 45, "program", 2, model.CountRange{Min: 2, Max: 2}, model.CountRange{Min: 3, Max: 4})
	StreamNodeStrategySystem(w, nil, methodologies, map[string]int{"circuit": 3}, false)
	StreamNodeStrategyUser(w, []model.Goal{{ID: "g"}}, 0.5, 1, "why", "facts", "prompt", 40, true, facts)
	StreamRefineSystem(w, "italian")
	StreamRefineUser(w, "{}", "", "", "", "", "critique", "", "")
	if buf.Len() == 0 {
		t.Fatal("stream variants wrote nothing")
	}

	buf.Reset()
	WriteFlowReasoningSystem(&buf)
	WriteFlowSelectPosesSystem(&buf, pipeline.MuscleTargeting{}, pipeline.ConstraintExtraction{}, pipeline.HistoryAnalysis{}, 20, 18)
	WriteGenFlowSelectPoses(&buf, profile, []string{"quads"}, false, exercises, facts, "", "", 25, 22)
	WriteFlowProgramFlowSystem(&buf)
	WriteGenFlowProgramFlow(&buf, flowSelection, pipeline.MuscleTargeting{}, pipeline.ConstraintExtraction{}, profile, facts, "", "", 25)
	WriteFlowWriteCopySystem(&buf, "italian")
	WriteGenFlowWriteCopy(&buf, pipeline.MuscleTargeting{}, flowSelection, flowPoses, pipeline.ConstraintExtraction{}, pipeline.HistoryAnalysis{}, pipeline.HealthAssessment{}, nil, nil, "")
	WriteNodeCreativeSystem(&buf, "english")
	WriteNodeCreativeUser(&buf, strategy, targeting, selection, history, constraints, load, health, nil, "", nil, nil, nil, "", nil, "")
	WriteNodeExercisesSystem(&buf, true, 1, 2, false, "", "", nil)
	WriteNodeExercisesUser(&buf, "mobility", []string{"core"}, nil, nil, nil, nil, exercises, nil, nil, nil, nil, "", "", true)
	WriteNodeLoadSystem(&buf, methodology, false, false, true)
	WriteNodeLoadUser(&buf, nil, nil, nil, nil, nil, "", "", nil, nil, "", "", nil, nil, true, 20, "", 0, model.CountRange{}, model.CountRange{})
	WriteNodeStrategySystem(&buf, methodology, nil, nil, true)
	WriteNodeStrategyUser(&buf, nil, 1, 1, "", "", "", 30, false, "")
	WriteRefineSystem(&buf, "italian")
	WriteRefineUser(&buf, "{}", "", "", "", "", "critique", "", "")
	if buf.Len() == 0 {
		t.Fatal("write variants wrote nothing")
	}
}

func TestPromptUtilsCoverage(t *testing.T) {
	if !hasLoadableEquipment(model.Exercise{Loadable: true}) {
		t.Error("hasLoadableEquipment must read the derived trait")
	}
	if hasLoadableEquipment(model.Exercise{Equipment: []string{"cable"}}) {
		t.Error("hasLoadableEquipment must not infer from equipment ids")
	}
	if formatNumber(999) != "999" || formatNumber(1000) != "1,000" || formatNumber(1234567) != "1,234,567" || formatNumber(-12345) != "-12,345" {
		t.Error("formatNumber mismatch")
	}
	groups := groupExercisesByMuscle(coverageExercises())
	if len(groups["quads"]) != 1 || len(groups["other"]) != 1 {
		t.Errorf("groupExercisesByMuscle = %v", groups)
	}
	order := workExerciseMuscleOrder(coverageExercises())
	if len(order) != 3 || order[0] != "quads" {
		t.Errorf("workExerciseMuscleOrder = %v", order)
	}
	if ann := exerciseAnnotations(model.Exercise{Equipment: []string{"barbell"}, Loadable: true, Mode: "duration"}, map[string]bool{}); ann != "weighted, timer-only" {
		t.Errorf("exerciseAnnotations = %q", ann)
	}
	if ann := exerciseAnnotations(model.Exercise{Mode: "reps"}, map[string]bool{"x": true}); ann != "reps-only" {
		t.Errorf("exerciseAnnotations = %q", ann)
	}
	recent := exerciseAnnotations(model.Exercise{ID: "squat"}, map[string]bool{"squat": true})
	if recent != "recent" {
		t.Errorf("exerciseAnnotations recent = %q", recent)
	}
}
