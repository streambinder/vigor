package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Cycle 060: the focus-driving muscle list splits into what the
// user requested (preselected, or named in the request part) and
// what the pipeline inferred. A gym-part name is a standing
// instruction and stays inferred. An explicit program counts as
// requested. A caller without the declared capture keeps the
// legacy entry-field reading.
func TestSplitMuscleProvenance(t *testing.T) {
	cases := []struct {
		name          string
		req           TrainingGenerationRequest
		entry         []string
		wantRequested string
		wantInferred  string
	}{
		{
			name: "preselected only",
			req: TrainingGenerationRequest{
				Muscles: []string{"chest"}, DeclaredMuscles: []string{"chest"},
				DeclaredKnown: true,
			},
			wantRequested: "chest",
		},
		{
			name: "inferred only",
			req: TrainingGenerationRequest{
				Muscles: []string{"back", "core"}, DeclaredKnown: true,
			},
			wantInferred: "back,core",
		},
		{
			name: "named in the request part",
			req: TrainingGenerationRequest{
				Muscles: []string{"chest", "arms"}, DeclaredKnown: true,
				Derived: &pipeline.DerivedParams{Elements: []pipeline.ExplicitElement{
					{Kind: "muscle", Mention: "chest", Muscle: "chest", Source: "request"},
				}},
			},
			wantRequested: "chest",
			wantInferred:  "arms",
		},
		{
			name: "named only in the gym part",
			req: TrainingGenerationRequest{
				Muscles: []string{"core"}, DeclaredKnown: true,
				Derived: &pipeline.DerivedParams{Elements: []pipeline.ExplicitElement{
					{Kind: "muscle", Mention: "core", Muscle: "core", Source: "gym"},
				}},
			},
			wantInferred: "core",
		},
		{
			name: "synthesized element without a mention",
			req: TrainingGenerationRequest{
				Muscles: []string{"back"}, DeclaredKnown: true,
				Derived: &pipeline.DerivedParams{Elements: []pipeline.ExplicitElement{
					{Kind: "muscle", Name: "back", Muscle: "back", Source: "request"},
				}},
			},
			wantInferred: "back",
		},
		{
			name: "mixed preselected and inferred",
			req: TrainingGenerationRequest{
				Muscles:         []string{"chest", "back", "arms"},
				DeclaredMuscles: []string{"chest"}, DeclaredKnown: true,
			},
			wantRequested: "chest",
			wantInferred:  "back,arms",
		},
		{
			name: "explicit program",
			req: TrainingGenerationRequest{
				Muscles: []string{"legs", "glutes"}, DeclaredKnown: true,
				Derived: &pipeline.DerivedParams{ExplicitProgram: true},
			},
			wantRequested: "legs,glutes",
		},
		{
			name: "legacy caller without capture",
			req: TrainingGenerationRequest{
				Muscles: []string{"chest", "back"},
			},
			entry:         []string{"chest"},
			wantRequested: "chest",
			wantInferred:  "back",
		},
		{
			name: "duplicates collapse",
			req: TrainingGenerationRequest{
				Muscles: []string{"back", "back", ""}, DeclaredKnown: true,
			},
			wantInferred: "back",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requested, inferred := splitMuscleProvenance(tc.req, tc.entry)
			if got := strings.Join(requested, ","); got != tc.wantRequested {
				t.Errorf("requested = %q, want %q", got, tc.wantRequested)
			}
			if got := strings.Join(inferred, ","); got != tc.wantInferred {
				t.Errorf("inferred = %q, want %q", got, tc.wantInferred)
			}
		})
	}
}

func targetingStepWithWhy(choice string) model.ModelStep {
	return dmStepWith("targeting state",
		[]model.DMQuestion{{ID: "targeting:why", Kind: "choice", Options: map[string]string{
			"muscles": "chest, back, arms", "derived_muscles": "back, arms",
			"goals": "hypertrophy", "capacity": "chest 14.5 fractional sets last 7d",
			"recovery": "tired",
		}}},
		[]model.DMAnswer{whyChoice("targeting:why", choice)},
	)
}

func targetingLineFactors(lines []pipeline.DecisionReason) string {
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		parts = append(parts, line.Factor+"="+line.Detail)
	}
	return strings.Join(parts, " | ")
}

// Cycle 060: mixed provenance reaches the copy as two distinct
// lines under every dominant factor, and the requested detail
// never carries the inferred part, even when a recorded detail
// predates the split.
func TestTargetingWhyLineMixedProvenance(t *testing.T) {
	requested := []string{"chest"}
	inferred := []string{"back", "arms"}
	health := pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1}
	for _, dominant := range []string{"muscles", "derived_muscles", "goals", "capacity"} {
		lines := targetingWhyLine(targetingStepWithWhy(dominant), requested, inferred,
			[]model.Goal{{ID: "hypertrophy"}}, health, pipeline.HistoryAnalysis{},
			pipeline.ConstraintExtraction{}, nil, true)
		joined := targetingLineFactors(lines)
		if !strings.Contains(joined, "muscles=chest") ||
			strings.Contains(joined, "muscles=chest, back") {
			t.Errorf("dominant %s: requested line wrong: %s", dominant, joined)
		}
		if !strings.Contains(joined, "derived_muscles=back, arms") {
			t.Errorf("dominant %s: derived line missing: %s", dominant, joined)
		}
	}
}

// Cycle 060: a pure inferred focus carries the derived line and
// no requested claim; a pure requested focus keeps the single
// dominant line; a recovery dominant gated off still leaves the
// provenance lines standing.
func TestTargetingWhyLinePureProvenance(t *testing.T) {
	health := pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1}

	lines := targetingWhyLine(targetingStepWithWhy("goals"), nil, []string{"back", "core"},
		[]model.Goal{{ID: "hypertrophy"}}, health, pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{}, nil, true)
	joined := targetingLineFactors(lines)
	for _, line := range lines {
		if line.Factor == "muscles" {
			t.Errorf("pure inferred lines carry a requested claim: %s", joined)
		}
	}
	if !strings.Contains(joined, "derived_muscles=back, core") {
		t.Errorf("pure inferred lines = %s, want the derived line", joined)
	}

	lines = targetingWhyLine(targetingStepWithWhy("goals"), []string{"chest"}, nil,
		[]model.Goal{{ID: "hypertrophy"}}, health, pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{}, nil, true)
	if len(lines) != 1 || lines[0].Factor != "goals" {
		t.Errorf("pure requested lines = %s, want the single dominant line",
			targetingLineFactors(lines))
	}

	lines = targetingWhyLine(targetingStepWithWhy("recovery"), []string{"chest"},
		[]string{"arms"}, nil, health, pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{}, nil, false)
	joined = targetingLineFactors(lines)
	if strings.Contains(joined, "recovery") ||
		!strings.Contains(joined, "muscles=chest") ||
		!strings.Contains(joined, "derived_muscles=arms") {
		t.Errorf("gated recovery lines = %s", joined)
	}

	// No why answer and several factors: provenance still stands.
	lines = targetingWhyLine(model.ModelStep{}, []string{"chest"}, []string{"arms"},
		[]model.Goal{{ID: "hypertrophy"}}, health, pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{}, nil, true)
	joined = targetingLineFactors(lines)
	if !strings.Contains(joined, "muscles=chest") ||
		!strings.Contains(joined, "derived_muscles=arms") {
		t.Errorf("no-answer lines = %s", joined)
	}

	// A recorded provenance factor with an empty part states
	// nothing.
	lines = targetingWhyLine(targetingStepWithWhy("muscles"), nil, []string{"back"},
		nil, health, pipeline.HistoryAnalysis{}, pipeline.ConstraintExtraction{}, nil, true)
	joined = targetingLineFactors(lines)
	for _, line := range lines {
		if line.Factor == "muscles" {
			t.Errorf("empty-part lines carry a requested claim: %s", joined)
		}
	}
	if !strings.Contains(joined, "derived_muscles=back") {
		t.Errorf("empty-part lines = %s, want the derived line", joined)
	}
}

// Cycle 060: the targeting state and the why options label the
// two parts separately; the capacity factor joins the options.
func TestTargetingStateAndOptionsProvenance(t *testing.T) {
	state := muscleTargetingState([]string{"chest"}, []string{"arms"}, nil,
		[]string{"chest", "arms"}, map[string]int{"chest": 5, "arms": 5},
		pipeline.ConstraintExtraction{},
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		pipeline.HistoryAnalysis{}, "", "", "", "")
	if !strings.Contains(state, "User-requested muscles (explicit session target): chest") {
		t.Errorf("state misses the requested line:\n%s", state)
	}
	if !strings.Contains(state, "not explicitly requested): arms") {
		t.Errorf("state misses the inferred line:\n%s", state)
	}
	if strings.Contains(state, "explicit session target): chest, arms") {
		t.Errorf("state flattens provenance:\n%s", state)
	}

	options := targetingWhyOptions([]string{"chest"}, []string{"arms"}, nil,
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		pipeline.HistoryAnalysis{}, pipeline.ConstraintExtraction{},
		map[string]muscleCapacity{"back": {WeeklySets: 2}})
	if options["muscles"] != "chest" || options["derived_muscles"] != "arms" {
		t.Errorf("why options = %v, want split details", options)
	}
	if _, ok := options["capacity"]; !ok {
		t.Errorf("why options = %v, want the capacity factor", options)
	}
}

// Cycle 060: a primary books under its true tier; booking order
// and counts stay as before.
func TestPlanReservationProvenanceTiers(t *testing.T) {
	plan := planReservation(reservationInput{
		targeting: pipeline.MuscleTargeting{
			PrimaryMuscles: []string{"chest", "arms", "legs"},
			Scores:         map[string]float64{"chest": 1.9, "arms": 1.8, "legs": 1.7},
		},
		userMuscles:      []string{"chest", "arms"},
		requestedMuscles: []string{"chest"},
		inferredMuscles:  []string{"arms"},
		durationMinutes:  20,
		targeted:         true,
		slotCount:        6,
	})
	var reasons []string
	for _, slot := range plan {
		if slot.Muscle != "" {
			reasons = append(reasons, slot.Reason+":"+slot.Muscle)
		}
	}
	joined := strings.Join(reasons, " ")
	for _, want := range []string{"user-muscle:chest", "derived-muscle:arms", "jev-primary:legs"} {
		if !strings.Contains(joined, want) {
			t.Errorf("plan %q missing %q", joined, want)
		}
	}
}

// Cycle 060: the derived summary labels its muscle segment as
// derived, and the sanitizer applies declared precedence to the
// new segment and the legacy bare one alike.
func TestDerivedSummaryMuscleLabel(t *testing.T) {
	summary := deriveSummary(pipeline.DerivedParams{Muscles: []string{"back", "core"}},
		"a session please", nil, DeclaredParams{}, false)
	if !strings.Contains(summary, "Derived muscles: back, core") {
		t.Errorf("summary = %q, want the derived muscle segment", summary)
	}
	for _, in := range []string{
		"Derived muscles: back, core. Type: bodyweight",
		"Muscles: back, core. Type: bodyweight",
	} {
		got := SanitizeDerivedSummary(in, DeclaredParams{Muscles: []string{"chest"}})
		if strings.Contains(got, "back") {
			t.Errorf("sanitized %q = %q, want the contradicting segment dropped", in, got)
		}
	}
}
