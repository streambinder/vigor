package prompt

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func TestNodeLoadExplicitProgramBullets(t *testing.T) {
	system := NodeLoadSystem(&model.Methodology{ID: "circuit", Description: "circuit"}, false, false, true)
	for _, bullet := range []string{
		"The [REQUESTED PROGRAM] section is this session's spec, not inspiration",
		"emit one block per round with repeats=1",
		"never flatten it into a uniform rep circuit",
	} {
		if !strings.Contains(system, bullet) {
			t.Fatalf("explicit load system prompt misses %q", bullet)
		}
	}

	compact := NodeLoadSystem(&model.Methodology{ID: "circuit", Description: "circuit"}, false, false, false)
	if strings.Contains(compact, "[REQUESTED PROGRAM] section") {
		t.Fatal("non-explicit load system prompt carries the requested program bullets")
	}
}

func TestNodeLoadRequestedProgramSection(t *testing.T) {
	user := NodeLoadUser(
		[]pipeline.SelectedExercise{}, map[string]string{}, map[string]bool{}, map[string]int{},
		nil,
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 35, true,
		"1 pull-up, then 2 pull-ups, up to 10 and back down",
		0,
		model.CountRange{}, model.CountRange{},
	)
	if !strings.Contains(user, "[REQUESTED PROGRAM]\n1 pull-up, then 2 pull-ups, up to 10 and back down") {
		t.Fatalf("explicit load user prompt misses the requested program section: %q", user)
	}

	plain := NodeLoadUser(
		[]pipeline.SelectedExercise{}, map[string]string{}, map[string]bool{}, map[string]int{},
		nil,
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 35, false,
		"",
		0,
		model.CountRange{}, model.CountRange{},
	)
	if strings.Contains(plain, "[REQUESTED PROGRAM]") {
		t.Fatal("non-explicit load user prompt carries the requested program section")
	}
}

func TestNodeLoadTargetRoundsLine(t *testing.T) {
	guided := NodeLoadUser(
		[]pipeline.SelectedExercise{}, map[string]string{}, map[string]bool{}, map[string]int{},
		nil,
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 20, false,
		"",
		2,
		model.CountRange{Min: 2, Max: 2}, model.CountRange{Min: 3, Max: 4},
	)
	if !strings.Contains(guided, "Declared block shape: every work block holds 2-2 activities and repeats 3-4 times") {
		t.Fatalf("guided load user prompt misses the declared block shape line: %q", guided)
	}
	// cycle 056: the shape line exempts the pinned opener, so a
	// correction retry never pairs it to fill a block.
	if !strings.Contains(guided, "pinned opener or finisher") ||
		!strings.Contains(guided, "never pair it with a work exercise") {
		t.Fatalf("guided load user prompt misses the opener shape exemption: %q", guided)
	}
	if !strings.Contains(guided, "Target rounds: 2 for the work block(s) — the session must total about 20 minutes. Warmup and cooldown: one round each.") {
		t.Fatalf("guided load user prompt misses the target rounds line: %q", guided)
	}

	unguided := NodeLoadUser(
		[]pipeline.SelectedExercise{}, map[string]string{}, map[string]bool{}, map[string]int{},
		nil,
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 20, false,
		"",
		0,
		model.CountRange{}, model.CountRange{},
	)
	if strings.Contains(unguided, "Declared block shape:") {
		t.Fatal("unguided load user prompt carries a declared block shape line")
	}
	if strings.Contains(unguided, "Target rounds:") {
		t.Fatal("unguided load user prompt carries a target rounds line")
	}
}

func TestNodeLoadExplicitProgramHidesRecipe(t *testing.T) {
	recipe := "Create ONE block of 2-3 rounds. Rep ranges: 10-20 per station."
	explicit := NodeLoadSystem(&model.Methodology{ID: "circuit", Description: recipe}, false, false, true)
	if strings.Contains(explicit, recipe) {
		t.Fatal("explicit load system prompt still carries the generic recipe")
	}
	if !strings.Contains(explicit, "overrides any generic recipe detail") {
		t.Fatal("explicit load system prompt misses the recipe-override line")
	}

	generic := NodeLoadSystem(&model.Methodology{ID: "circuit", Description: recipe}, false, false, false)
	if !strings.Contains(generic, recipe) {
		t.Fatal("non-explicit load system prompt lost the methodology recipe")
	}
}

// Rest step rule: the step text lives in the methodology
// knowledge record and reaches the load prompt through its
// description; an explicit program reproduces its rests
// verbatim instead and the description stays background.
func TestNodeLoadRestStepRule(t *testing.T) {
	description := "intervals. REST STEP: every rest is a multiple of the declared step."
	plain := NodeLoadSystem(&model.Methodology{ID: "fixture", Description: description}, false, false, false)
	if !strings.Contains(plain, description) {
		t.Fatalf("load system prompt misses the methodology description: %q", plain)
	}
	explicit := NodeLoadSystem(&model.Methodology{ID: "fixture", Description: description}, false, false, true)
	if strings.Contains(explicit, description) ||
		!strings.Contains(explicit, "Rests reproduce the [REQUESTED PROGRAM] verbatim") {
		t.Fatalf("explicit load system prompt rest rule = %q", explicit)
	}
}

// Cycle 037: load targets render exact in the user prompt and
// the system prompt forbids inventing a different load.
func TestNodeLoadTargetsExact(t *testing.T) {
	user := NodeLoadUser(
		[]pipeline.SelectedExercise{{ExerciseID: "machine-press", Phase: "work"}},
		map[string]string{}, map[string]bool{}, map[string]int{},
		[]pipeline.LoadTarget{{
			ExerciseID: "machine-press", ClassID: "large_compound_machine",
			Kind: "prior", WeightKg: 28, Reps: 6,
		}},
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 45, false,
		"",
		0,
		model.CountRange{}, model.CountRange{},
	)
	if !strings.Contains(user,
		"[LOAD TARGETS]\n- machine-press: weight_kg 28, reps 6 (prior, class large_compound_machine)") {
		t.Fatalf("load user prompt misses exact target: %q", user)
	}
	system := NodeLoadSystem(
		&model.Methodology{ID: "strength", Description: "strength"},
		false, false, false)
	if !strings.Contains(system, "never invent a different load") ||
		!strings.Contains(system, `"prior" target is a first-session load`) {
		t.Fatalf("load system prompt misses target rules: %q", system)
	}
	// cycle 079: a stale anchor target names its age and decay;
	// a fresh one stays silent
	stale := NodeLoadUser(
		[]pipeline.SelectedExercise{{ExerciseID: "machine-press", Phase: "work"}},
		map[string]string{}, map[string]bool{}, map[string]int{},
		[]pipeline.LoadTarget{{
			ExerciseID: "machine-press", ClassID: "large_compound_machine",
			Kind: "anchor", WeightKg: 92, Reps: 8, AnchorAgeDays: 60,
		}},
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 45, false,
		"",
		0,
		model.CountRange{}, model.CountRange{},
	)
	if !strings.Contains(stale,
		"(anchor, class large_compound_machine, anchor from 60 days ago, decayed)") {
		t.Fatalf("load user prompt misses stale anchor age: %q", stale)
	}
	if strings.Contains(user, "days ago") {
		t.Fatalf("fresh target names an age: %q", user)
	}
}

// Cycle 042: the load lines carry the declared difficulty and the
// system prompt binds every exercise to its selected phase.
func TestNodeLoadDifficultyAndPhaseBinding(t *testing.T) {
	user := NodeLoadUser(
		[]pipeline.SelectedExercise{
			{ExerciseID: "advanced-pull", Phase: "work"},
			{ExerciseID: "light-curl", Phase: "work"},
			{ExerciseID: "neck-stretch", Phase: "cooldown"},
		},
		map[string]string{}, map[string]bool{},
		map[string]int{"advanced-pull": 70, "light-curl": 25, "neck-stretch": 15},
		nil, "medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 25, false, "",
		0, model.CountRange{}, model.CountRange{},
	)
	for _, line := range []string{
		"- advanced-pull (work, d70)",
		"- light-curl (work, d25)",
		"- neck-stretch (cooldown, d15)",
	} {
		if !strings.Contains(user, line) {
			t.Fatalf("load user prompt misses %q: %q", line, user)
		}
	}
	system := NodeLoadSystem(
		&model.Methodology{ID: "supersets", Description: "pairs"},
		false, false, false)
	if !strings.Contains(system, "Never move an exercise to a different phase") {
		t.Fatalf("load system prompt misses the phase-binding rule: %q", system)
	}
}

// Cycle 054: a duration-kind target renders weight only with
// the duration dose, and the system prompt states the exact
// target rule plus weight_kg 0 for an untargeted weighted
// exercise. A rep_range methodology keeps the reps wording.
func TestNodeLoadDurationTargets(t *testing.T) {
	user := NodeLoadUser(
		[]pipeline.SelectedExercise{{ExerciseID: "loaded-carry", Phase: "work"}},
		map[string]string{}, map[string]bool{}, map[string]int{},
		[]pipeline.LoadTarget{{
			ExerciseID: "loaded-carry", ClassID: "large_compound",
			Kind: "prior", WeightKg: 14, Reps: 0,
		}},
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 30, false,
		"",
		0,
		model.CountRange{}, model.CountRange{},
	)
	if !strings.Contains(user,
		"[LOAD TARGETS]\n- loaded-carry: weight_kg 14, duration dose (prior, class large_compound)") {
		t.Fatalf("load user prompt misses duration target: %q", user)
	}
	if strings.Contains(user, "reps 0") {
		t.Fatalf("duration target renders reps: %q", user)
	}

	methodology := &model.Methodology{ID: "fixture", Description: "duration fixture"}
	if err := methodology.SetWork(model.MethodologyWork{
		Load: model.MethodologyLoad{
			Kind: model.LoadKindDuration, PriorFraction: 0.5,
		},
	}); err != nil {
		t.Fatal(err)
	}
	system := NodeLoadSystem(methodology, false, false, false)
	for _, rule := range []string{
		"exact weight_kg for a duration dose",
		"take the duration from the methodology rules above",
		"never invent kilograms",
		"weight_kg 0",
	} {
		if !strings.Contains(system, rule) {
			t.Errorf("duration load system prompt misses %q", rule)
		}
	}
	if strings.Contains(system, `"weighted" exercises require weight_kg > 0`) {
		t.Error("duration load system prompt still requires a weighted weight")
	}

	// cycle 055: an explicit program in a duration methodology
	// keeps the exact-target and weight 0 rules, with the
	// program's own prescribed load as the only exception
	explicit := NodeLoadSystem(methodology, false, false, true)
	for _, rule := range []string{
		"exact weight_kg for a duration dose",
		"only from [LOAD TARGETS] or from a load the [REQUESTED PROGRAM] prescribes",
		"without a listed target and without a prescribed load emits weight_kg 0",
		"the [REQUESTED PROGRAM] wins on exercises, durations, rounds, rests",
	} {
		if !strings.Contains(explicit, rule) {
			t.Errorf("explicit duration load system prompt misses %q", rule)
		}
	}
	if strings.Contains(explicit, `"weighted" exercises require weight_kg > 0`) {
		t.Error("explicit duration load system prompt still requires a weighted weight")
	}
}

// Cycle 055: an explicit program in a rep_range methodology
// receives exact target weights at the program's reps. The
// system prompt states the precedence, and the user prompt
// renders the target without reps that could contradict the
// program scheme. Guided rendering keeps the target reps.
func TestNodeLoadExplicitProgramTargets(t *testing.T) {
	system := NodeLoadSystem(
		&model.Methodology{ID: "supersets", Description: "pairs"},
		false, false, true)
	for _, rule := range []string{
		"the [REQUESTED PROGRAM] wins on exercises, reps, rounds, rests, and any load it explicitly prescribes (kilograms, percent, or RPE wording)",
		"[LOAD TARGETS] fills only a load the program does not prescribe",
		"exact weight_kg at the program's reps",
		"keep the program's reps verbatim",
	} {
		if !strings.Contains(system, rule) {
			t.Errorf("explicit load system prompt misses %q", rule)
		}
	}
	if strings.Contains(system, "exact weight_kg and reps") {
		t.Error("explicit load system prompt still prices target reps")
	}

	targets := []pipeline.LoadTarget{{
		ExerciseID: "machine-curl", ClassID: "small_isolation",
		Kind: "prior", WeightKg: 6.5, Reps: 8,
	}}
	user := NodeLoadUser(
		[]pipeline.SelectedExercise{{ExerciseID: "machine-curl", Phase: "work"}},
		map[string]string{}, map[string]bool{"machine-curl": true},
		map[string]int{}, targets,
		"medium", "high", nil, nil, "", "", nil, nil,
		false, 40, true, "machine-curl 4x12, superset pairs",
		0, model.CountRange{}, model.CountRange{},
	)
	if !strings.Contains(user,
		"[LOAD TARGETS]\n- machine-curl: weight_kg 6.5, program reps (prior, class small_isolation)") {
		t.Fatalf("explicit load user prompt target rendering = %q", user)
	}
	if strings.Contains(user, "reps 8") {
		t.Fatalf("explicit target renders contradicting reps: %q", user)
	}

	guided := NodeLoadUser(
		[]pipeline.SelectedExercise{{ExerciseID: "machine-curl", Phase: "work"}},
		map[string]string{}, map[string]bool{"machine-curl": true},
		map[string]int{}, targets,
		"medium", "high", nil, nil, "", "", nil, nil,
		false, 40, false, "",
		0, model.CountRange{}, model.CountRange{},
	)
	if !strings.Contains(guided,
		"[LOAD TARGETS]\n- machine-curl: weight_kg 6.5, reps 8 (prior, class small_isolation)") {
		t.Fatalf("guided load user prompt target rendering = %q", guided)
	}
}

// Cycle 064: a bodyweight target renders as exact repetitions
// at weight zero, and the system prompt states the repetition
// progression never resets.
func TestNodeLoadBodyweightTarget(t *testing.T) {
	user := NodeLoadUser(
		[]pipeline.SelectedExercise{{ExerciseID: "bodyweight-pull", Phase: "work"}},
		map[string]string{}, map[string]bool{}, map[string]int{},
		[]pipeline.LoadTarget{{
			ExerciseID: "bodyweight-pull", Kind: "progress", Reps: 8,
		}},
		"medium", "high",
		nil, nil, "", "",
		nil, nil,
		false, 45, false,
		"",
		0,
		model.CountRange{}, model.CountRange{},
	)
	if !strings.Contains(user,
		"[LOAD TARGETS]\n- bodyweight-pull: weight_kg 0, reps 8 exact bodyweight (progress)") {
		t.Fatalf("load user prompt misses bodyweight target: %q", user)
	}
	system := NodeLoadSystem(
		&model.Methodology{ID: "strength", Description: "strength"},
		false, false, false)
	if !strings.Contains(system,
		"A bodyweight target lists weight_kg 0 with exact reps") ||
		!strings.Contains(system, "never reset them") {
		t.Fatalf("load system prompt misses bodyweight rule: %q", system)
	}
}
