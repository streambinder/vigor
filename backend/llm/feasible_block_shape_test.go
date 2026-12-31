package llm

import (
	"fmt"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// feasibleFixtureEnv is the cycle 074 composition in miniature:
// a declared 6-10 shape with 2-3 repeats at 45 minutes,
// contraindicated patterns in force, and a servable pool of 10
// holding 5 compound loadable stations of one true pattern, 3
// of a second, 1 isolation loadable, and 1 cardio duration
// station, with pins on a first-pattern station and the cardio.
// The largest gate-valid block holds 4 stations, below the
// declared minimum, so no draft satisfied the declared shape.
func feasibleFixtureEnv(t *testing.T) *harnessEnv {
	t.Helper()
	methodology := model.Methodology{
		ID: "rounds", Name: "Rounds",
		Description: "rotate through stations in rounds",
	}
	if err := methodology.SetWork(model.MethodologyWork{
		BlockShape:         "rounds",
		ActivitiesPerBlock: model.CountRange{Min: 6, Max: 10},
		Repeats:            model.CountRange{Min: 2, Max: 3},
		SecondsPerRepeat:   60,
		SlotPace:           0.85,
		RestStepSeconds:    10,
		AllowsCardioWork:   true,
		Load: model.MethodologyLoad{
			Kind: model.LoadKindRepRange, RepRange: model.CountRange{Min: 10, Max: 20},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := methodology.SetExercisesPerHour(model.ExerciseDensity{Min: 12, Max: 24}); err != nil {
		t.Fatal(err)
	}
	station := func(id, mechanic, pattern, muscle, mode string, loadable bool) model.Exercise {
		return model.Exercise{
			ID: id, Name: id, Mechanic: mechanic,
			MovementPattern: []string{pattern},
			PrimaryMuscles:  []string{muscle}, Muscles: []string{muscle},
			Equipment: []string{"machine"}, Type: "machines_cables",
			Mode: mode, Loadable: loadable, Difficulty: 50,
		}
	}
	work := []model.Exercise{
		station("pull-pin", "compound", "Pull", "back", "reps", true),
	}
	for i := 2; i <= 5; i++ {
		work = append(work, station(fmt.Sprintf("pull-%d", i),
			"compound", "Pull", "back", "reps", true))
	}
	for i := 1; i <= 3; i++ {
		work = append(work, station(fmt.Sprintf("push-%d", i),
			"compound", "Push", "chest", "reps", true))
	}
	work = append(work,
		station("iso-1", "isolation", "Isolation", "chest", "reps", true),
		station("cardio-pin", "isolation", "Cardio", "legs", "duration", false),
	)
	class := func(id, mechanic string) model.LoadClass {
		return model.LoadClass{
			ID: id, Mechanic: mechanic,
			PrimaryMuscles:     []string{"back", "chest"},
			StepPercentMin:     2.5,
			StepPercentMax:     5,
			DecreasePercent:    10,
			BodyweightFraction: 0.5,
			PriorFraction:      1,
			RoundingKg:         1,
		}
	}
	req := TrainingGenerationRequest{
		Profiles:           []model.Profile{{Language: "english", Weight: 80}},
		WorkExercises:      work,
		Methodologies:      []model.Methodology{methodology},
		Methodology:        &methodology,
		Duration:           45,
		Muscles:            []string{"back", "chest"},
		EquipmentIDs:       []string{"machine"},
		LoadClasses:        []model.LoadClass{class("compound", "compound"), class("isolation", "isolation")},
		SkipWarmupCooldown: true,
	}
	env := &harnessEnv{
		req:               req,
		health:            pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		workDuration:      req.Duration,
		tracker:           NewKnowledgeTracker(),
		effectivePatterns: []string{"kneeling pressure"},
	}
	for _, id := range []string{"pull-pin", "cardio-pin"} {
		for _, ex := range work {
			if ex.ID == id {
				env.resolution.pins = append(env.resolution.pins, softPin{
					element:  pipeline.ExplicitElement{Kind: "exercise", ExerciseID: id},
					exercise: ex,
				})
			}
		}
	}
	return env
}

// feasibleFixtureDraft builds a draft over the given blocks at
// the given repeats, every station priced at the fixture load.
func feasibleFixtureDraft(blocks [][]string, repeats int) harnessDraft {
	draft := harnessDraft{
		Strategy: pipeline.Strategy{
			Methodology: "rounds", MethodologyReason: "preselected",
			VolumeTarget: "moderate", IntensityTarget: "moderate",
			Summarizable: pipeline.Summarizable{Summary: "rounds declared"},
		},
		Selection: pipeline.ExerciseSelection{
			Summarizable: pipeline.Summarizable{Summary: "fixture stations"},
		},
		Load: pipeline.LoadProgramming{
			Summarizable: pipeline.Summarizable{Summary: "fixture load"},
		},
		Copy: pipeline.CreativeCopy{Name: "Fixture Rounds", Description: "a fixture session"},
	}
	routine := pipeline.ProgrammedRoutine{Type: "work"}
	for _, ids := range blocks {
		block := pipeline.ProgrammedBlock{Repeats: repeats, Rest: 60}
		for _, id := range ids {
			draft.Selection.Exercises = append(draft.Selection.Exercises,
				pipeline.SelectedExercise{ExerciseID: id, Phase: "work", Rationale: "station"})
			activity := pipeline.ProgrammedActivity{
				ExerciseID: id, Reps: 15, WeightKg: 40, Rest: 20,
				Modifiers: []string{},
			}
			if id == "cardio-pin" {
				activity.Reps, activity.Duration, activity.WeightKg = 0, 90, 0
			}
			block.Activities = append(block.Activities, activity)
		}
		routine.Blocks = append(routine.Blocks, block)
	}
	draft.Load.Routines = []pipeline.ProgrammedRoutine{routine}
	return draft
}

// TestFeasibleBlockShapeRegression is the cycle 074
// single-generation regression: pool 10 under a declared 6-10
// shape whose pattern rules admit a block of at most 4. The
// 4-activity block at widened repeats validates with zero
// violations and commits; the paired grouping under the
// declared shape stays invalid, because the methodology
// semantics is not rewritten in silence. Before the fix the
// same fixture violated block shape on every draft (the
// 6-activity block finalized to 5 with a duplicated pattern,
// the pairs outside 6-10) and the loop died at the turn cap.
func TestFeasibleBlockShapeRegression(t *testing.T) {
	env := feasibleFixtureEnv(t)
	methodology := &env.req.Methodologies[0]
	work, pool, capped := env.effectiveWork(methodology)
	if pool != 10 || !capped ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 4, Max: 4}) ||
		work.Repeats != (model.CountRange{Min: 2, Max: 5}) {
		t.Fatalf("effective = %+v pool %d capped %v, want pool 10, 4-4, 2-5",
			work, pool, capped)
	}
	if slotCount, _, _ := env.slotPlan(methodology); slotCount != 4 {
		t.Errorf("slot count = %d, want 4 capped at the feasible block", slotCount)
	}
	_, user := env.contextPrompt()
	for _, want := range []string{
		"activities_per_block=4-4", "repeats=2-5", "servable_pool=10",
		"feasible_block=4", "declared_activities_per_block=6-10",
		"slot_count=4", "[MODIFIERS]", "emit []",
	} {
		if !strings.Contains(user, want) {
			t.Errorf("prompt misses %q", want)
		}
	}

	green := feasibleFixtureDraft(
		[][]string{{"cardio-pin", "pull-pin", "push-1", "iso-1"}}, 5)
	result := env.validateDraft(green)
	if !result.Valid || len(result.Violations) != 0 {
		t.Fatalf("feasible draft violations = %v, want zero", result.Violations)
	}
	if result.Metrics["servable_pool"] != 10 ||
		result.Metrics["feasible_block"] != 4 ||
		result.Metrics["effective_activities_per_block"] != "4-4" ||
		result.Metrics["effective_repeats"] != "2-5" {
		t.Errorf("metrics = %v, want pool 10 feasible 4 shape 4-4 repeats 2-5",
			result.Metrics)
	}
	stats := harnessStats{ToolCalls: map[string]int{}}
	state := &harnessToolState{env: env, stats: &stats}
	state.execute(ToolCall{Name: "validate", Arguments: draftJSON(t, green)})
	if _, committed := state.execute(ToolCall{Name: "commit", Arguments: "{}"}); !committed {
		t.Fatal("feasible draft did not commit through the tool state")
	}

	pairs := feasibleFixtureDraft([][]string{
		{"pull-pin", "push-1"},
		{"pull-2", "push-2"},
		{"pull-3", "iso-1"},
		{"cardio-pin", "push-3"},
	}, 3)
	result = env.validateDraft(pairs)
	if result.Valid ||
		!strings.Contains(strings.Join(result.Violations, ";"), "block shape") {
		t.Errorf("paired draft violations = %v, want block shape under the declared shape",
			result.Violations)
	}
}

// TestFeasibleModifierFeedback pins the closed vocabulary
// feedback (cycle 074): an invented modifier on an empty
// vocabulary draws the empty emit, and on a declared
// vocabulary the valid set, never a bare unknown.
func TestFeasibleModifierFeedback(t *testing.T) {
	env := feasibleFixtureEnv(t)
	draft := feasibleFixtureDraft(
		[][]string{{"cardio-pin", "pull-pin", "push-1", "iso-1"}}, 5)
	draft.Load.Routines[0].Blocks[0].Activities[2].Modifiers = []string{"bodyweight"}
	result := env.validateDraft(draft)
	joined := strings.Join(result.Violations, ";")
	if result.Valid || !strings.Contains(joined, `unknown modifier "bodyweight"`) ||
		!strings.Contains(joined, "emit []") {
		t.Errorf("empty-vocabulary violations = %v, want unknown modifier with the empty emit",
			result.Violations)
	}

	env.req.Modifiers = []model.Modifier{{ID: "paused"}}
	result = env.validateDraft(draft)
	joined = strings.Join(result.Violations, ";")
	if result.Valid || !strings.Contains(joined, "valid modifiers: paused") {
		t.Errorf("declared-vocabulary violations = %v, want the valid set named",
			result.Violations)
	}
}

// TestFeasibleDoseModeSingleReport pins the dose-mode dedupe
// (cycle 074): a reps-only station programmed with duration is
// one fact and draws one violation, not the validate report
// plus the gate mode mismatch for the same station.
func TestFeasibleDoseModeSingleReport(t *testing.T) {
	env := feasibleFixtureEnv(t)
	draft := feasibleFixtureDraft(
		[][]string{{"cardio-pin", "pull-pin", "push-1", "iso-1"}}, 5)
	activity := &draft.Load.Routines[0].Blocks[0].Activities[2]
	activity.Reps, activity.Duration = 0, 60
	result := env.validateDraft(draft)
	reports := 0
	for _, violation := range result.Violations {
		if strings.Contains(violation, "push-1") &&
			(strings.Contains(violation, "reps-only") ||
				strings.Contains(violation, "mode_mismatch")) {
			reports++
		}
	}
	if reports != 1 {
		t.Errorf("dose-mode reports = %d in %v, want exactly one",
			reports, result.Violations)
	}
}

// TestFeasibleBlockSizeUnits pins the feasible arithmetic
// (cycle 074): the fixture composition admits 4, an
// unconstrained pool admits itself, free station classes never
// constrain, multi-pattern stations block every pattern they
// carry, and pinned stations count first without duplicating
// each other.
func TestFeasibleBlockSizeUnits(t *testing.T) {
	env := feasibleFixtureEnv(t)
	pool := env.req.WorkExercises
	pins := map[string]bool{"pull-pin": true, "cardio-pin": true}
	if got := feasibleBlockSize(pool, true, pins); got != 4 {
		t.Errorf("fixture feasible = %d, want 4", got)
	}
	if got := feasibleBlockSize(pool, false, pins); got != 10 {
		t.Errorf("unconstrained feasible = %d, want the pool 10", got)
	}
	if got := feasibleBlockSize(append(pool, pool[0]), true, pins); got != 4 {
		t.Errorf("duplicated pool entry feasible = %d, want 4", got)
	}
	station := func(id, mechanic, mode string, loadable bool, patterns ...string) model.Exercise {
		return model.Exercise{
			ID: id, Name: id, Mechanic: mechanic, Mode: mode,
			Loadable: loadable, MovementPattern: patterns,
		}
	}
	free := []model.Exercise{
		station("iso", "isolation", "reps", true, "Push"),
		station("body", "compound", "reps", false, "Push"),
		station("timer", "compound", "duration", true, "Push"),
		station("either", "compound", "either", true, "Push"),
		station("plain", "compound", "reps", true, "Isolation"),
	}
	if got := feasibleBlockSize(free, true, nil); got != 5 {
		t.Errorf("free classes feasible = %d, want 5", got)
	}
	multi := []model.Exercise{
		station("both-a", "compound", "reps", true, "Pull", "Push"),
		station("both-b", "compound", "reps", true, "Pull", "Push"),
	}
	if got := feasibleBlockSize(multi, true, nil); got != 1 {
		t.Errorf("multi-pattern feasible = %d, want 1", got)
	}
	pinned := []model.Exercise{
		station("pin-a", "compound", "reps", true, "Pull"),
		station("pin-b", "compound", "reps", true, "Pull"),
		station("pull-c", "compound", "reps", true, "Pull"),
		station("push-a", "compound", "reps", true, "Push"),
	}
	pinIDs := map[string]bool{"pin-a": true, "pin-b": true}
	if got := feasibleBlockSize(pinned, true, pinIDs); got != 3 {
		t.Errorf("pinned feasible = %d, want 3 (both pins and the push)", got)
	}
}

// TestFeasibleModifierSchema pins the closed vocabulary in
// the tool schema (cycle 074): a declared vocabulary is the
// enum, an empty vocabulary closes the array at zero items
// with the empty emit in the description.
func TestFeasibleModifierSchema(t *testing.T) {
	modifierSchema := func(modifiers []model.Modifier) map[string]any {
		t.Helper()
		for _, tool := range harnessToolDefinitions(modifiers) {
			if tool.Name != "validate" {
				continue
			}
			params := tool.Parameters
			draft := params["properties"].(map[string]any)["draft"].(map[string]any)
			load := draft["properties"].(map[string]any)["load"].(map[string]any)
			routines := load["properties"].(map[string]any)["routines"].(map[string]any)
			routine := routines["items"].(map[string]any)
			blocks := routine["properties"].(map[string]any)["blocks"].(map[string]any)
			block := blocks["items"].(map[string]any)
			activities := block["properties"].(map[string]any)["activities"].(map[string]any)
			activity := activities["items"].(map[string]any)
			return activity["properties"].(map[string]any)["modifiers"].(map[string]any)
		}
		t.Fatal("validate tool missing")
		return nil
	}
	empty := modifierSchema(nil)
	if empty["maxItems"] != 0 ||
		!strings.Contains(empty["description"].(string), "emit []") {
		t.Errorf("empty modifier schema = %v, want zero items and the empty emit", empty)
	}
	declared := modifierSchema([]model.Modifier{{ID: "paused"}, {ID: "paused"}, {ID: "tempo"}})
	items := declared["items"].(map[string]any)
	enum, ok := items["enum"].([]string)
	if !ok || len(enum) != 2 || enum[0] != "paused" || enum[1] != "tempo" {
		t.Errorf("declared modifier schema = %v, want the deduplicated enum", declared)
	}
}

// TestFeasibleSelectionNote pins the note wording when
// feasibility binds (cycle 074): the pool size, the feasible
// size, and the pattern rule are all stated.
func TestFeasibleSelectionNote(t *testing.T) {
	env := feasibleFixtureEnv(t)
	note := blockShapeSelectionNote(&env.req.Methodologies[0], false, 10, 4)
	for _, want := range []string{
		"Effective block shape: every work block holds 4-4 activities and repeats 2-5 times",
		"servable work pool holds 10 distinct exercises",
		"at most 4 stations without two compound weighted exercises sharing a movement pattern",
		"use repeats as the volume lever",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("feasible note misses %q: %q", want, note)
		}
	}
}

// TestFeasibleGatePinOrderParity pins the gate reading of a
// pinned heavy station (cycle 074): the pin counts as the
// first of its pattern wherever it sits, so a non-pin station
// of the same pattern before the pin still violates, matching
// the deterministic drop.
func TestFeasibleGatePinOrderParity(t *testing.T) {
	env := feasibleFixtureEnv(t)
	byID := map[string]model.Exercise{}
	for _, ex := range env.req.WorkExercises {
		byID[ex.ID] = ex
	}
	gate := DeterministicGate(JudgeInput{
		DurationMinutes: 45,
		Training: &model.Training{Methodology: "rounds", Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Repeats: 3, Rest: 60, Activities: []model.Activity{
					{ExerciseID: "pull-2", Reps: 15, WeightKg: 40, Rest: 20},
					{ExerciseID: "pull-pin", Reps: 15, WeightKg: 40, Rest: 20},
				}},
			}},
		}},
		Exercises: byID,
		Elements: []pipeline.ExplicitElement{
			{Kind: "exercise", ExerciseID: "pull-pin", Rank: 2, Matched: true},
		},
		ContraindicatedPatterns: []string{"kneeling pressure"},
		CardioWorkAllowed:       true,
	})
	joined := strings.Join(gate.Violations, ";")
	if gate.Passed || !strings.Contains(joined,
		"duplicated heavy pattern: exercises pull-pin and pull-2") {
		t.Errorf("gate violations = %v, want the pin-first duplicated pattern", gate.Violations)
	}
}
