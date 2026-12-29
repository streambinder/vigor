package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// TestPromptConstraintsResolution covers cycle 052 derivation:
// exclusive and emphasis subsets, rank precedence, excluded
// muscles never joining, and no prompt deriving nothing.
func TestPromptConstraintsResolution(t *testing.T) {
	muscle := func(name, scope, source string, rank int) pipeline.ExplicitElement {
		return pipeline.ExplicitElement{
			Kind: "muscle", Name: name, Muscle: name, Scope: scope,
			Source: source, Rank: rank, Matched: true,
		}
	}
	exclusive := derivePromptConstraints([]pipeline.ExplicitElement{
		muscle("legs", "exclusive", "request", rankRequest),
		muscle("glutes", "exclusive", "request", rankRequest),
		muscle("chest", "emphasis", "gym", rankGym),
	}, nil)
	if exclusive.SubsetMode != "exclusive" ||
		strings.Join(exclusive.SubsetMuscles, ",") != "glutes,legs" {
		t.Errorf("exclusive = %+v, want glutes,legs exclusive", exclusive)
	}
	emphasis := derivePromptConstraints([]pipeline.ExplicitElement{
		muscle("chest", "emphasis", "request", rankRequest),
	}, nil)
	if emphasis.SubsetMode != "emphasis" || emphasis.ExclusiveSubset() != nil {
		t.Errorf("emphasis = %+v, want emphasis with no exclusive set", emphasis)
	}
	none := derivePromptConstraints(nil, nil)
	if none.SubsetMode != "" || len(none.Caps) != 0 {
		t.Errorf("no prompt = %+v, want empty constraints", none)
	}
	excluded := derivePromptConstraints([]pipeline.ExplicitElement{
		muscle("legs", "exclusive", "request", rankRequest),
		{
			Kind: "exclusion", Name: "legs", Muscle: "legs",
			Source: "request", Rank: rankRequest, Matched: true,
		},
	}, nil)
	if excluded.SubsetMode != "" {
		t.Errorf("excluded subset = %+v, want no subset", excluded)
	}
}

// TestValidateRawCaps covers cap provenance and rank
// resolution: invented mentions drop, higher rank wins,
// tighter maximum breaks a rank tie.
func TestValidateRawCaps(t *testing.T) {
	caps := validateRawCaps([]rawCap{
		{Kind: "sets", Max: 6, Mention: "max 6 sets", Source: "gym"},
		{Kind: "sets", Max: 4, Mention: "max 4 sets", Source: "request"},
		{Kind: "reps", Max: 20, Mention: "max 20 reps", Source: "request"},
		{Kind: "reps", Max: 12, Mention: "max 12 reps", Source: "request"},
		{Kind: "sets", Max: 2, Mention: "max 2 sets", Source: "request"},
		{Kind: "bogus", Max: 3, Mention: "max 3", Source: "request"},
	}, "max 4 sets, max 20 reps, max 12 reps", "max 6 sets")
	if len(caps) != 2 || caps[0].Kind != "sets" || caps[0].Max != 4 ||
		caps[1].Kind != "reps" || caps[1].Max != 12 {
		t.Errorf("caps = %+v, want sets 4 and reps 12", caps)
	}
}

// TestIntersectRepeatsRange covers cap intersection: inside
// the range narrows, above the maximum never widens, below
// the minimum collapses with a conflict.
func TestIntersectRepeatsRange(t *testing.T) {
	declared := model.CountRange{Min: 3, Max: 6}
	cap := func(max int) pipeline.PromptConstraints {
		return pipeline.PromptConstraints{Caps: []pipeline.PromptCap{
			{Kind: "sets", Max: max, Mention: "max sets", Source: "request", Rank: rankRequest},
		}}
	}
	if got, conflict := intersectRepeatsRange(declared, cap(4)); got != (model.CountRange{Min: 3, Max: 4}) || conflict {
		t.Errorf("in range = %+v conflict %v, want 3-4 no conflict", got, conflict)
	}
	if got, _ := intersectRepeatsRange(declared, cap(9)); got != declared {
		t.Errorf("above max = %+v, want declared %v unchanged", got, declared)
	}
	if got, conflict := intersectRepeatsRange(declared, cap(2)); got != (model.CountRange{Min: 2, Max: 2}) || !conflict {
		t.Errorf("below min = %+v conflict %v, want collapsed 2-2 with conflict", got, conflict)
	}
	if got, _ := intersectRepeatsRange(declared, pipeline.PromptConstraints{}); got != declared {
		t.Errorf("no cap = %+v, want declared unchanged", got)
	}
}

// TestPlanReservationPromptSubset covers coverage inside an
// exclusive subset and global coverage under emphasis: the
// reservation books subset groups only when exclusive, and
// books outside groups when not.
func TestPlanReservationPromptSubset(t *testing.T) {
	base := reservationInput{
		targeting: pipeline.MuscleTargeting{
			PrimaryMuscles: []string{"chest"},
			Scores:         map[string]float64{"chest": 2, "legs": 1, "back": 1},
		},
		userMuscles:     []string{"legs"},
		durationMinutes: 40,
		targeted:        true,
		subset:          map[string]bool{"legs": true, "glutes": true},
	}
	plan := planReservation(base)
	for _, slot := range plan {
		if slot.Muscle != "" && !base.subset[slot.Muscle] {
			t.Errorf("exclusive plan books outside subset: %+v", plan)
		}
	}
	booked := make(map[string]bool)
	for _, slot := range plan {
		booked[slot.Muscle] = true
	}
	if !booked["legs"] || !booked["glutes"] {
		t.Errorf("exclusive plan = %+v, want coverage inside subset legs+glutes", plan)
	}
	emphasis := base
	emphasis.subset = nil
	emphasis.targeted = false
	emphasis.userMuscles = []string{"chest"}
	plan = planReservation(emphasis)
	booked = make(map[string]bool)
	for _, slot := range plan {
		booked[slot.Muscle] = true
	}
	if len(booked) < 6 {
		t.Errorf("emphasis plan = %+v, want global coverage to threshold", plan)
	}
}

// TestFilterWorkPoolToSubset covers pool narrowing and the
// pin outside the subset winning.
func TestFilterWorkPoolToSubset(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("squat", "legs", "Squat", "compound"),
		mechExercise("bench", "chest", "Push", "compound"),
		mechExercise("row", "back", "Pull", "compound"),
	}
	constraints := pipeline.PromptConstraints{
		SubsetMode: "exclusive", SubsetMuscles: []string{"legs"},
	}
	kept := filterWorkPoolToSubset(pool, constraints, map[string]bool{"row": true})
	if len(kept) != 2 || kept[0].ID != "squat" || kept[1].ID != "row" {
		t.Errorf("kept = %+v, want squat plus pinned row", kept)
	}
	emphasis := pipeline.PromptConstraints{
		SubsetMode: "emphasis", SubsetMuscles: []string{"legs"},
	}
	if kept := filterWorkPoolToSubset(pool, emphasis, nil); len(kept) != 3 {
		t.Errorf("emphasis pool = %d exercises, want untouched", len(kept))
	}
}

// TestDeterministicGatePromptConstraints covers the cycle
// 052 gate: subset and cap breaches violate into the
// correction loop, emphasis and pins pass, no constraints
// pass unchanged.
func TestDeterministicGatePromptConstraints(t *testing.T) {
	in := judgeFixtureInput()
	in.Constraints = pipeline.PromptConstraints{
		SubsetMode: "exclusive", SubsetMuscles: []string{"chest"},
		Caps: []pipeline.PromptCap{
			{Kind: "sets", Max: 2, Mention: "max 2 sets", Source: "request", Rank: rankRequest},
			{Kind: "reps", Max: 10, Mention: "max 10 reps", Source: "request", Rank: rankRequest},
			{Kind: "exercises", Max: 1, Mention: "max 1 exercise", Source: "request", Rank: rankRequest},
		},
	}
	gate := DeterministicGate(in)
	if gate.Passed || len(gate.Violations) < 4 {
		t.Fatalf("gate = %+v, want subset, sets, reps and exercises violations", gate)
	}
	joined := strings.Join(gate.Violations, "; ")
	for _, want := range []string{"exclusive subset", "maximum of 2 sets", "totals 3 sets", "maximum of 10", "maximum of 1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("violations %q missing %q", joined, want)
		}
	}
	// emphasis is not exclusive and caps at the served dose pass.
	in.Constraints.SubsetMode = "emphasis"
	in.Constraints.Caps = []pipeline.PromptCap{
		{Kind: "sets", Max: 3, Mention: "max 3 sets", Source: "request", Rank: rankRequest},
		{Kind: "reps", Max: 12, Mention: "max 12 reps", Source: "request", Rank: rankRequest},
		{Kind: "exercises", Max: 2, Mention: "max 2 exercises", Source: "request", Rank: rankRequest},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("emphasis gate = %+v, want pass", gate)
	}
	// a named pin outside the exclusive subset wins.
	in.Constraints.SubsetMode = "exclusive"
	in.Constraints.Caps = nil
	in.Elements = []pipeline.ExplicitElement{
		{
			Kind: "exercise", Name: "Barbell Deadlift", ExerciseID: "barbell-deadlift",
			Source: "request", Rank: rankRequest, Matched: true,
		},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("pin outside subset gate = %+v, want pass", gate)
	}
	// no constraints: unchanged pass.
	in = judgeFixtureInput()
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("no-constraints gate = %+v, want pass", gate)
	}
}

// TestPromptConstraintConflicts covers the declared wins:
// cap below the methodology minimum and pin outside subset.
func TestPromptConstraintConflicts(t *testing.T) {
	constraints := pipeline.PromptConstraints{
		SubsetMode: "exclusive", SubsetMuscles: []string{"legs"},
		Caps: []pipeline.PromptCap{
			{Kind: "sets", Max: 2, Mention: "max 2 sets", Source: "request", Rank: rankRequest},
		},
	}
	resolution := elementResolution{pins: []softPin{{
		element:  pipeline.ExplicitElement{Kind: "exercise", Name: "Row", Source: "request", Rank: rankRequest},
		exercise: mechExercise("row", "back", "Pull", "compound"),
	}}}
	records := promptConstraintConflicts(
		constraints, model.CountRange{Min: 3, Max: 6}, resolution)
	if len(records) != 2 {
		t.Fatalf("records = %+v, want cap and pin records", records)
	}
	for _, record := range records {
		if record.Winner != "prompt" {
			t.Errorf("record %+v winner, want prompt", record)
		}
	}
	note := promptConstraintNote(constraints)
	if !strings.Contains(note, "only legs") || !strings.Contains(note, "at most 2 sets") {
		t.Errorf("note = %q, want subset and cap lines", note)
	}
	if note := promptConstraintNote(pipeline.PromptConstraints{}); note != "" {
		t.Errorf("empty note = %q, want empty", note)
	}
}
