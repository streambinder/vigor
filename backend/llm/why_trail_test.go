package llm

import (
	"strings"
	"testing"

	"gorm.io/datatypes"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// dmStepWith builds a recorded trajectory step from its questions and
// answers, the way decide() records them.
func dmStepWith(state string, questions []model.DMQuestion, answers []model.DMAnswer) model.ModelStep {
	return model.NewDMStep(model.DMStep{State: state, Questions: questions, Answers: answers})
}

func whyChoice(id, choice string) model.DMAnswer {
	return model.DMAnswer{ID: id, Kind: "choice", Choice: choice}
}

func whyNoul(id string, p float64) model.DMAnswer {
	return model.DMAnswer{ID: id, Kind: "noul", Noul: p}
}

// fullTrailInput builds the input of a generation where every
// influencing step ran and every why-question was asked.
func fullTrailInput() whyTrailInput {
	req := &TrainingGenerationRequest{
		AllGoals:     []model.Goal{{ID: "hypertrophy", Description: "muscle mass"}},
		Goals:        []model.Goal{{ID: "hypertrophy", Description: "muscle mass"}},
		Type:         "bodyweight",
		Muscles:      []string{"chest"},
		EquipmentIDs: []string{"dumbbell"},
		Duration:     45,
		HealthSnapshot: &model.HealthSnapshot{
			SleepHours: 5.5, SleepBaseline: 7.5, SleepPresent: true,
			HRVRMSSD: 42, HRVRecentAvg: 45, HRVPresent: true,
			RestingHR: 58, RHRBaseline: 55, RHRPresent: true,
		},
		Profiles: []model.Profile{
			{Data: datatypes.JSON(`{"injuries":[{"description":"torn ACL","year":2023}],"limitations":["knee instability"],"conditions":["asthma"]}`)},
		},
	}
	derived := &pipeline.DerivedParams{
		Methodology: "circuit",
		Goals:       []string{"hypertrophy"},
		Equipment:   []string{"dumbbell"},
	}
	deriveStep := dmStepWith("request state",
		[]model.DMQuestion{
			{ID: "methodology", Kind: "choice", Options: map[string]string{"circuit": "Circuit", "strength": "Strength"}},
			{ID: "methodology:why", Kind: "choice", Options: map[string]string{
				"explicit_request": "The request names a methodology explicitly",
				"goal":             "The goal expressed in the request",
				"article":          "A linked article prescribes the methodology",
			}},
		},
		[]model.DMAnswer{
			whyChoice("methodology", "circuit"),
			whyChoice("methodology:why", "goal"),
		},
	)
	healthStep := dmStepWith("health state",
		[]model.DMQuestion{
			{ID: "recovery", Kind: "score", Levels: recoveryLevels},
			{ID: "recovery:why", Kind: "choice", Options: map[string]string{
				"sleep":       "sleep last night: 5.5h (baseline 7.5h)",
				"hrv":         "HRV 42ms RMSSD today; 7-day average 45ms",
				"resting_hr":  "resting HR 58bpm (baseline 55bpm)",
				"recent_load": "external workouts in the last 7 days: run 40min 1 day ago",
			}},
		},
		[]model.DMAnswer{
			{ID: "recovery", Kind: "score", Score: 2.0},
			whyChoice("recovery:why", "sleep"),
		},
	)
	constraintStep := dmStepWith("profile state",
		[]model.DMQuestion{
			{ID: "pattern:deep-knee-flexion", Kind: "noul"},
			{ID: "pattern:deep-knee-flexion:why", Kind: "choice", Options: map[string]string{
				"injury":     "torn ACL (2023)",
				"limitation": "knee instability",
				"condition":  "asthma",
			}},
			{ID: "pattern:overhead-pressing", Kind: "noul"},
		},
		[]model.DMAnswer{
			whyNoul("pattern:deep-knee-flexion", 0.92),
			whyChoice("pattern:deep-knee-flexion:why", "injury"),
			whyNoul("pattern:overhead-pressing", 0.2),
		},
	)
	pickStep := dmStepWith("pick state",
		[]model.DMQuestion{
			{ID: "type", Kind: "choice", Options: map[string]string{"free_weights": "free weights", "bodyweight": "bodyweight"}},
			{ID: "type:why", Kind: "choice", Options: map[string]string{
				"goal":        "hypertrophy",
				"equipment":   "dumbbell",
				"duration":    "45 minutes",
				"favorites":   "Squat",
				"recovery":    "tired",
				"methodology": "Circuit",
			}},
		},
		[]model.DMAnswer{
			whyChoice("type", "bodyweight"),
			whyChoice("type:why", "goal"),
		},
	)
	targetingStep := dmStepWith("targeting state",
		[]model.DMQuestion{
			{ID: "muscle:chest", Kind: "score"},
			{ID: "targeting:why", Kind: "choice", Options: map[string]string{
				"muscles":     "chest",
				"goals":       "hypertrophy",
				"recovery":    "tired",
				"history":     "avoiding squat",
				"constraints": "deep knee flexion",
			}},
		},
		[]model.DMAnswer{
			{ID: "muscle:chest", Kind: "score", Score: 1.9},
			whyChoice("targeting:why", "goals"),
		},
	)
	return whyTrailInput{
		req:        req,
		derived:    derived,
		deriveStep: deriveStep,
		health:     pipeline.HealthAssessment{VolumeModifier: 0.85, IntensityModifier: 0.9},
		healthStep: healthStep,
		history:    pipeline.HistoryAnalysis{AvoidExercises: []string{"squat"}},
		constraints: pipeline.ConstraintExtraction{
			ContraindicatedPatterns: []string{"deep knee flexion"},
		},
		constraintStep:   constraintStep,
		pickStep:         pickStep,
		strategy:         pipeline.Strategy{Methodology: "circuit"},
		targetingStep:    targetingStep,
		requestedMuscles: []string{"chest"},
		// the full generation scaled its load for recovery, so
		// the recovery line is anchored to an applied effect
		readinessApplied: true,
	}
}

// the full trail carries one reason line per influencing step that
// ran, in DAG order, exactly one type line, and nothing from
// WriteCopy or Structure.
func TestBuildWhyTrailFull(t *testing.T) {
	trail := buildWhyTrail(fullTrailInput())
	want := []pipeline.DecisionReason{
		{Decision: "methodology", Subject: "circuit", Factor: "goal", Detail: "hypertrophy"},
		{Decision: "type", Subject: "bodyweight", Factor: "goal", Detail: "hypertrophy"},
		{Decision: "recovery", Subject: "fatigued", Factor: "sleep", Detail: "sleep last night: 5.5h (baseline 7.5h)"},
		{Decision: "pattern", Subject: "deep knee flexion", Factor: "injury", Detail: "torn ACL (2023)"},
		{Decision: "strategy", Subject: "circuit", Factor: "goal", Detail: "hypertrophy"},
		{Decision: "targeting", Factor: "goals", Detail: "hypertrophy"},
	}
	if len(trail) != len(want) {
		t.Fatalf("trail = %+v, want %d lines", trail, len(want))
	}
	for i, line := range want {
		if trail[i] != line {
			t.Errorf("trail[%d] = %+v, want %+v", i, trail[i], line)
		}
	}
	for _, line := range trail {
		if line.Decision == "write_copy" || line.Decision == "structure" || line.Decision == "load" {
			t.Errorf("trail carries a line from a non-influencing step: %+v", line)
		}
	}
	typeLines := 0
	for _, line := range trail {
		if line.Decision == "type" {
			typeLines++
		}
	}
	if typeLines != 1 {
		t.Errorf("type lines = %d, want exactly one", typeLines)
	}
}

// a partial trail — pick-type skipped for a single servable Type,
// no recovery snapshot — contributes no why-line for the skipped
// steps and renders the code facts as facts instead.
func TestBuildWhyTrailPartial(t *testing.T) {
	in := whyTrailInput{
		req: &TrainingGenerationRequest{
			Type:    "free_weights",
			Muscles: []string{"chest"},
		},
		methodologyPreselected: "strength",
		requestedMuscles:       []string{"chest"},
		health:                 pipeline.HealthAssessment{VolumeModifier: 1.0, IntensityModifier: 1.0},
		strategy:               pipeline.Strategy{Methodology: "strength"},
		pickStep:               dmStepWith("pick state", nil, nil),
	}
	trail := buildWhyTrail(in)
	want := []pipeline.DecisionReason{
		{Decision: "methodology", Subject: "strength", Factor: pipeline.WhyFactorPreselected},
		{Decision: "type", Subject: "free_weights", Factor: pipeline.WhyFactorOnlyServable},
		{Decision: "strategy", Subject: "strength", Factor: pipeline.WhyFactorPreselected},
		{Decision: "targeting", Factor: "muscles", Detail: "chest"},
	}
	if len(trail) != len(want) {
		t.Fatalf("trail = %+v, want %+v", trail, want)
	}
	for i, line := range want {
		if trail[i] != line {
			t.Errorf("trail[%d] = %+v, want %+v", i, trail[i], line)
		}
	}
	for _, line := range trail {
		if line.Decision == "recovery" || line.Decision == "pattern" {
			t.Errorf("skipped step contributes a line: %+v", line)
		}
	}
}

// a derivation done upfront without its step still leaves a fact:
// the methodology was derived from the request, even though the
// why-answer was not recorded.
func TestBuildWhyTrailMissingDeriveStep(t *testing.T) {
	in := fullTrailInput()
	in.deriveStep = model.ModelStep{}
	in.pickStep = model.ModelStep{}
	in.req.Type = ""
	trail := buildWhyTrail(in)
	byDecision := map[string]pipeline.DecisionReason{}
	for _, line := range trail {
		byDecision[line.Decision] = line
	}
	if got := byDecision["methodology"]; got.Factor != pipeline.WhyFactorDerived || got.Subject != "circuit" {
		t.Errorf("methodology line = %+v, want the derived fact", got)
	}
	if got := byDecision["strategy"]; got.Factor != pipeline.WhyFactorDerived {
		t.Errorf("strategy line = %+v, want the derived fact", got)
	}
	if _, ok := byDecision["type"]; ok {
		t.Errorf("trail carries a type line without a pick step or a derived type: %+v", trail)
	}
}

// an auto methodology answer decides nothing: no methodology line,
// and the strategy line falls back to the strategy-choice fact.
func TestBuildWhyTrailAutoMethodology(t *testing.T) {
	in := fullTrailInput()
	in.derived = &pipeline.DerivedParams{}
	in.deriveStep = dmStepWith("request state",
		[]model.DMQuestion{
			{ID: "methodology", Kind: "choice"},
			{ID: "methodology:why", Kind: "choice"},
		},
		[]model.DMAnswer{
			whyChoice("methodology", "auto"),
			whyChoice("methodology:why", "goal"),
		},
	)
	trail := buildWhyTrail(in)
	for _, line := range trail {
		if line.Decision == "methodology" {
			t.Errorf("auto methodology must not produce a line: %+v", line)
		}
		if line.Decision == "strategy" && line.Factor != pipeline.WhyFactorStrategyChoice {
			t.Errorf("strategy line = %+v, want the strategy-choice fact", line)
		}
	}
}

// a single reported metric, or a single condition category, is the
// code fact the trail renders: no why-question was asked, but the
// factor is still named.
func TestBuildWhyTrailSingleFactorFacts(t *testing.T) {
	t.Run("single recovery metric", func(t *testing.T) {
		in := fullTrailInput()
		in.healthStep = dmStepWith("health state",
			[]model.DMQuestion{{ID: "recovery", Kind: "score", Levels: recoveryLevels}},
			[]model.DMAnswer{{ID: "recovery", Kind: "score", Score: 2.0}},
		)
		in.req.HealthSnapshot = &model.HealthSnapshot{
			SleepHours: 5.5, SleepBaseline: 7.5, SleepPresent: true,
		}
		trail := buildWhyTrail(in)
		found := false
		for _, line := range trail {
			if line.Decision != "recovery" {
				continue
			}
			found = true
			if line.Factor != "sleep" || !strings.Contains(line.Detail, "5.5h") {
				t.Errorf("recovery line = %+v, want the single sleep metric as a fact", line)
			}
		}
		if !found {
			t.Error("single-metric recovery contributes no line")
		}
	})

	t.Run("single condition category", func(t *testing.T) {
		in := fullTrailInput()
		in.constraintStep = dmStepWith("profile state",
			[]model.DMQuestion{{ID: "pattern:deep-knee-flexion", Kind: "noul"}},
			[]model.DMAnswer{whyNoul("pattern:deep-knee-flexion", 0.92)},
		)
		in.req.Profiles = []model.Profile{
			{Data: datatypes.JSON(`{"injuries":[{"description":"torn ACL","year":2023}]}`)},
		}
		trail := buildWhyTrail(in)
		found := false
		for _, line := range trail {
			if line.Decision != "pattern" {
				continue
			}
			found = true
			if line.Factor != "injury" || !strings.Contains(line.Detail, "torn ACL (2023)") {
				t.Errorf("pattern line = %+v, want the single injury category as a fact", line)
			}
		}
		if !found {
			t.Error("single-category constraint contributes no line")
		}
	})
}

// the flow trail carries the same shared lines as the training
// trail, minus methodology, type and strategy, which a flow never
// decides; pose selection contributes no line of its own.
func TestBuildFlowWhyTrail(t *testing.T) {
	full := fullTrailInput()
	in := flowWhyTrailInput{
		profile:        full.req.Profiles[0],
		muscles:        full.req.Muscles,
		health:         full.health,
		healthStep:     full.healthStep,
		healthSnapshot: full.req.HealthSnapshot,
		history:        full.history,
		constraints:    full.constraints,
		constraintStep: full.constraintStep,
		targetingStep:  full.targetingStep,
		recoveryDetail: "pose holds lightened to 85% for recovery, saved seconds returned as rest",
	}
	trail := buildFlowWhyTrail(in)
	if len(trail) != 4 {
		t.Fatalf("flow trail = %d lines, want 4: %+v", len(trail), trail)
	}
	if trail[0].Decision != "recovery" || trail[0].Factor != "sleep" {
		t.Errorf("trail[0] = %+v, want the recovery/sleep line", trail[0])
	}
	if trail[1].Decision != "feedback-readiness" ||
		!strings.Contains(trail[1].Detail, "85%") {
		t.Errorf("trail[1] = %+v, want the applied load reduction line", trail[1])
	}
	if trail[2].Decision != "pattern" || trail[2].Factor != "injury" {
		t.Errorf("trail[2] = %+v, want the pattern/injury line", trail[2])
	}
	if trail[3].Decision != "targeting" || trail[3].Factor != "goals" {
		t.Errorf("trail[3] = %+v, want the targeting/goals line", trail[3])
	}
	// Without an applied load reduction, no recovery line reaches copy.
	in.recoveryDetail = ""
	for _, line := range buildFlowWhyTrail(in) {
		if line.Decision == "recovery" || line.Decision == "feedback-readiness" {
			t.Errorf("unapplied load reduction earned a line: %+v", line)
		}
	}
}

func TestBuildFlowWhyTrail_Empty(t *testing.T) {
	// no adjustment, no pattern decided, no targeting factor: the
	// trail is empty instead of inventing a reason.
	trail := buildFlowWhyTrail(flowWhyTrailInput{
		health:         pipeline.HealthAssessment{VolumeModifier: 1.0, IntensityModifier: 1.0},
		healthStep:     dmStepWith("", nil, nil),
		constraintStep: dmStepWith("", nil, nil),
		targetingStep:  dmStepWith("", nil, nil),
	})
	if len(trail) != 0 {
		t.Errorf("flow trail = %+v, want empty", trail)
	}
}
