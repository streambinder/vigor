package prompt

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func flowTestTargeting() pipeline.MuscleTargeting {
	return pipeline.MuscleTargeting{
		PrimaryMuscles:   []string{"core"},
		SecondaryMuscles: []string{"back"},
		AvoidMuscles:     []string{"legs"},
	}
}

func flowTestConstraints() pipeline.ConstraintExtraction {
	return pipeline.ConstraintExtraction{
		ContraindicatedPatterns: []string{"overhead pressing"},
		Accommodations:          []string{"limit overhead range"},
	}
}

func TestFlowSelectPosesSystemConstraints(t *testing.T) {
	out := FlowSelectPosesSystem(flowTestTargeting(), flowTestConstraints(),
		pipeline.HistoryAnalysis{AvoidExercises: []string{"child-pose"}}, 20, 18)
	for _, want := range []string{
		"pose selection specialist",
		"gentle mobilization → deeper stretches → calming/restorative poses",
		"Avoid poses matching any contraindicated pattern: overhead pressing",
		"Accommodations to respect: limit overhead range",
		"Avoid these exercises: child-pose",
		"Select exactly 18 distinct poses",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("select system missing %q in:\n%s", want, out)
		}
	}

	out = FlowSelectPosesSystem(flowTestTargeting(), pipeline.ConstraintExtraction{}, pipeline.HistoryAnalysis{}, 20, 18)
	for _, leak := range []string{
		"Avoid poses matching any contraindicated pattern",
		"Accommodations to respect",
		"Avoid these exercises",
	} {
		if strings.Contains(out, leak) {
			t.Errorf("empty constraints leaked %q into:\n%s", leak, out)
		}
	}
}

func TestGenFlowSelectPosesUser(t *testing.T) {
	profile := model.Profile{Gender: "female", Language: "Italian"}
	profile.Data = []byte(`{"injuries":[{"description":"shoulder impingement","year":2024}],"limitations":["no deep squats"],"conditions":["asthma"]}`)
	out := GenFlowSelectPoses(
		profile,
		[]string{"core", "back"},
		true,
		[]model.Exercise{
			{ID: "cat-cow", Name: "Cat Cow", Muscles: []string{"core"}},
			{ID: "child-pose", Name: "Child Pose", Muscles: []string{"back"}},
		},
		"[FACTS]\n- [hold-stretch] Hold each stretch at least 20 seconds.",
		"[MOBILITY CONTEXT] applies_when: recovery days",
		"gentle morning flow",
		20,
		18,
	)
	for _, want := range []string{
		"Design a 20-minute flow session",
		"[USER REQUEST]\ngentle morning flow",
		"Recently trained — prioritize these for recovery:",
		"core, back",
		"Injuries: shoulder impingement(2024)",
		"Limitations: no deep squats",
		"Conditions: asthma",
		"cat-cow: Cat Cow[core], child-pose: Child Pose[back]",
		"[FACTS]\n- [hold-stretch] Hold each stretch at least 20 seconds.",
		"Output language: Italian",
		"CRITICAL: avoid all poses contraindicated by injuries: shoulder impingement",
		"TARGET: total session must be approximately 1200 seconds",
		"Select exactly 18 poses",
		"ONLY use exercise IDs from the [EXERCISES] list above",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("select user missing %q in:\n%s", want, out)
		}
	}

	out = GenFlowSelectPoses(
		model.Profile{Gender: "male"},
		[]string{"core"},
		false,
		[]model.Exercise{{ID: "cat-cow", Name: "Cat Cow", Muscles: []string{"core"}}},
		"",
		"",
		"",
		10,
		9,
	)
	for _, leak := range []string{"[USER REQUEST]", "[FACTS]", "CRITICAL: avoid", "Recently trained"} {
		if strings.Contains(out, leak) {
			t.Errorf("thin input leaked %q into:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, "Full body flow:") || !strings.Contains(out, "Output language: English") {
		t.Errorf("thin input missing defaults in:\n%s", out)
	}
}

func TestFlowProgramFlowSystem(t *testing.T) {
	out := FlowProgramFlowSystem()
	for _, want := range []string{
		"flow programming specialist",
		"in that order — never invent IDs, never reorder, never add or drop a pose",
		"Hold duration: 10–60 seconds per pose",
		"Rest after each pose: 5–15 seconds",
		"Respond with valid JSON only",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("program system missing %q in:\n%s", want, out)
		}
	}
}

func TestGenFlowProgramFlowUser(t *testing.T) {
	selection := pipeline.PoseSelection{Poses: []pipeline.SelectedPose{
		{ExerciseID: "cat-cow", Rationale: "opens the spine"},
		{ExerciseID: "child-pose", Rationale: "calms the back"},
	}}
	out := GenFlowProgramFlow(
		selection,
		flowTestTargeting(),
		flowTestConstraints(),
		model.Profile{Gender: "female", Language: "Italian"},
		"[FACTS]\n- [hold-stretch] Hold each stretch at least 20 seconds.",
		"[MOBILITY CONTEXT] applies_when: recovery days",
		"gentle morning flow",
		20,
	)
	for _, want := range []string{
		"Duration: 20 minutes — total session (holds + rests) must be approximately 1200 seconds.",
		"- cat-cow: opens the spine\n- child-pose: calms the back",
		"Focus: core",
		"Secondary muscles: back",
		"Muscles to rest this session: legs",
		"Patterns already excluded from the selection — do not reintroduce them: overhead pressing",
		"Accommodations applied: limit overhead range",
		"[USER REQUEST]\ngentle morning flow",
		"[FACTS]\n- [hold-stretch] Hold each stretch at least 20 seconds.",
		"Output language: Italian",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("program user missing %q in:\n%s", want, out)
		}
	}

	out = GenFlowProgramFlow(
		pipeline.PoseSelection{Poses: []pipeline.SelectedPose{{ExerciseID: "cat-cow", Rationale: "opens the spine"}}},
		pipeline.MuscleTargeting{PrimaryMuscles: []string{"core"}},
		pipeline.ConstraintExtraction{},
		model.Profile{},
		"",
		"",
		"",
		10,
	)
	for _, leak := range []string{"Patterns already excluded", "Accommodations applied", "[USER REQUEST]", "[FACTS]"} {
		if strings.Contains(out, leak) {
			t.Errorf("thin input leaked %q into:\n%s", leak, out)
		}
	}
}

func TestFlowWriteCopySystem(t *testing.T) {
	out := FlowWriteCopySystem("Italian")
	for _, want := range []string{
		"flow copywriter",
		"All output must be in Italian.",
		"name: string (3-4 memorable words)",
		"description: string (3-5 sentences)",
		"Never use: all caps, generic terms",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("copy system missing %q in:\n%s", want, out)
		}
	}
}

func TestGenFlowWriteCopyUser(t *testing.T) {
	targeting := flowTestTargeting()
	targeting.Summary = "focuses on the core while letting the legs recover"
	selection := pipeline.PoseSelection{
		Poses: []pipeline.SelectedPose{
			{ExerciseID: "cat-cow", Rationale: "opens the spine"},
		},
		Excluded: []pipeline.ExcludedExercise{
			{ExerciseID: "overhead-press", Reason: "contraindicated"},
		},
	}
	selection.Summary = "opens the spine with gentle seated work"
	out := GenFlowWriteCopy(
		targeting,
		selection,
		[]model.FlowPose{{ExerciseID: "cat-cow", Duration: 60, Rest: 15}},
		flowTestConstraints(),
		pipeline.HistoryAnalysis{RecentIssue: "last flow felt too intense"},
		pipeline.HealthAssessment{VolumeModifier: 1.0, IntensityModifier: 1.0},
		[]string{"Old Flow"},
		[]pipeline.DecisionReason{{Decision: "targeting", Factor: "muscles", Detail: "core"}},
		"[USED KNOWLEDGE] claim",
	)
	for _, want := range []string{
		"Focus: core",
		"Secondary muscles: back",
		"Muscles to rest: legs",
		"Targeting: focuses on the core while letting the legs recover",
		"Selection: opens the spine with gentle seated work",
		"- cat-cow: 60s hold, 15s rest",
		"- overhead-press: contraindicated",
		"Patterns avoided: overhead pressing",
		"Accommodations applied: limit overhead range",
		"No recovery load reduction was applied to the pose holds.",
		"Recent issue: last flow felt too intense",
		"Do not reuse these names: Old Flow",
		"Muscle focus follows the user-requested muscles (core)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("copy user missing %q in:\n%s", want, out)
		}
	}

	// Cycle 031 bubble-up: the copy prompt claims no recovery
	// load reduction from the modifiers alone; the applied scaling
	// line in the why-trail is the single claim source, and no
	// extended warmup is ever claimed for a flow.
	out = GenFlowWriteCopy(
		targeting,
		selection,
		[]model.FlowPose{{ExerciseID: "cat-cow", Duration: 48, Rest: 15}},
		pipeline.ConstraintExtraction{},
		pipeline.HistoryAnalysis{},
		pipeline.HealthAssessment{VolumeModifier: 0.8, IntensityModifier: 1.0, ExtendWarmup: true},
		nil,
		[]pipeline.DecisionReason{{
			Decision: "feedback-readiness", Subject: "pose holds", Factor: "recovery",
			Detail: "pose holds lightened to 80% for recovery, saved seconds returned as rest",
		}},
		"",
	)
	if !strings.Contains(out, "pose holds lightened to 80% for recovery") {
		t.Errorf("copy user missing applied load reduction line in:\n%s", out)
	}
	if strings.Contains(out, "extended warmup.") || strings.Contains(out, "intensity at") {
		t.Errorf("copy user claims unapplied recovery adjustment:\n%s", out)
	}
}
