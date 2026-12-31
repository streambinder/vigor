package llm

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// roundsFixtureEnv is the cycle 071 shape in miniature: a
// methodology declaring 6-10 activities per block and 2-3
// repeats over a servable work pool of the given size, at a
// 20-minute request. The declared minimum exceeds a small
// pool, so no draft can fill a declared block without
// duplicates.
func roundsFixtureEnv(t *testing.T, pool int) *harnessEnv {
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
		Load: model.MethodologyLoad{
			Kind: model.LoadKindRepRange, RepRange: model.CountRange{Min: 10, Max: 20},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := methodology.SetExercisesPerHour(model.ExerciseDensity{Min: 12, Max: 24}); err != nil {
		t.Fatal(err)
	}
	muscles := []string{"back", "arms", "core", "chest", "legs", "shoulders", "glutes"}
	work := make([]model.Exercise, 0, pool)
	for i := range pool {
		muscle := muscles[i%len(muscles)]
		work = append(work, model.Exercise{
			ID: fmt.Sprintf("station-%d", i+1), Name: fmt.Sprintf("Station %d", i+1),
			PrimaryMuscles: []string{muscle}, Muscles: []string{muscle},
			Equipment: []string{"bands"}, Mode: "reps", Difficulty: 50,
		})
	}
	req := TrainingGenerationRequest{
		Profiles:           []model.Profile{{Language: "english"}},
		WorkExercises:      work,
		Methodologies:      []model.Methodology{methodology},
		Duration:           20,
		SkipWarmupCooldown: true,
	}
	return &harnessEnv{
		req:          req,
		health:       pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		workDuration: req.Duration,
		tracker:      NewKnowledgeTracker(),
	}
}

// roundsFixtureDraft is the only session a pool of two can
// serve at 20 minutes: one block holding both stations,
// repeated six times at a declared-range dose.
func roundsFixtureDraft() harnessDraft {
	return harnessDraft{
		Strategy: pipeline.Strategy{
			Methodology: "rounds", MethodologyReason: "fits the pool",
			VolumeTarget: "moderate", IntensityTarget: "moderate",
			Summarizable: pipeline.Summarizable{Summary: "rounds chosen"},
		},
		Selection: pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "station-1", Phase: "work", Rationale: "first station"},
				{ExerciseID: "station-2", Phase: "work", Rationale: "second station"},
			},
			Summarizable: pipeline.Summarizable{Summary: "the whole servable pool"},
		},
		Load: pipeline.LoadProgramming{
			Routines: []pipeline.ProgrammedRoutine{
				{Type: "work", Blocks: []pipeline.ProgrammedBlock{
					{Repeats: 6, Rest: 60, Activities: []pipeline.ProgrammedActivity{
						{ExerciseID: "station-1", Reps: 18, Rest: 10},
						{ExerciseID: "station-2", Reps: 18, Rest: 10},
					}},
				}},
			},
			Summarizable: pipeline.Summarizable{Summary: "one block, six rounds"},
		},
		Copy: pipeline.CreativeCopy{Name: "Two Stations", Description: "a short rounds session"},
	}
}

// TestEffectiveBlockShapePoolTwoRegression is the cycle 071
// single-generation regression: pool 2 under a declared 6-10
// shape with 2-3 repeats, a 20-minute draft holding one
// 2-activity block at repeats 6 validates with zero
// violations and commits through the tool state. Before the
// fix the same fixture violates the declared shape on both
// axes (2 outside 6-10, repeats 6 outside 2-3) and the loop
// dies at the turn cap searching for stations that do not
// exist.
func TestEffectiveBlockShapePoolTwoRegression(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	draft := roundsFixtureDraft()
	result := env.validateDraft(draft)
	if !result.Valid || len(result.Violations) != 0 {
		t.Fatalf("pool-2 draft violations = %v, want zero", result.Violations)
	}
	stats := harnessStats{ToolCalls: map[string]int{}}
	state := &harnessToolState{env: env, stats: &stats}
	state.execute(ToolCall{Name: "validate", Arguments: draftJSON(t, draft)})
	if _, committed := state.execute(ToolCall{Name: "commit", Arguments: "{}"}); !committed {
		t.Fatal("pool-2 draft did not commit through the tool state")
	}
}

// TestEffectiveBlockShapeRanges pins the cap arithmetic
// (cycle 071): the effective range intersects the declared
// range with the pool, the repeats maximum widens by the
// station-visit ratio only below the declared minimum, the
// minimum never moves, and a repeats range fixed at one, an
// undeclared shape, and an empty pool change nothing.
func TestEffectiveBlockShapeRanges(t *testing.T) {
	rounds := model.MethodologyWork{
		ActivitiesPerBlock: model.CountRange{Min: 6, Max: 10},
		Repeats:            model.CountRange{Min: 2, Max: 3},
	}
	for pool, want := range map[int][2]model.CountRange{
		2:  {{Min: 2, Max: 2}, {Min: 2, Max: 9}},
		4:  {{Min: 4, Max: 4}, {Min: 2, Max: 5}},
		5:  {{Min: 5, Max: 5}, {Min: 2, Max: 4}},
		8:  {{Min: 6, Max: 8}, {Min: 2, Max: 3}},
		10: {{Min: 6, Max: 10}, {Min: 2, Max: 3}},
		12: {{Min: 6, Max: 10}, {Min: 2, Max: 3}},
	} {
		work, capped := effectiveBlockShape(rounds, pool)
		if work.ActivitiesPerBlock != want[0] || work.Repeats != want[1] {
			t.Errorf("pool %d effective = %v/%v, want %v/%v",
				pool, work.ActivitiesPerBlock, work.Repeats, want[0], want[1])
		}
		if wantCapped := pool < 10; capped != wantCapped {
			t.Errorf("pool %d capped = %v, want %v", pool, capped, wantCapped)
		}
	}
	pairs := model.MethodologyWork{
		ActivitiesPerBlock: model.CountRange{Min: 2, Max: 2},
		Repeats:            model.CountRange{Min: 3, Max: 4},
	}
	if work, capped := effectiveBlockShape(pairs, 1); !capped ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 1, Max: 1}) ||
		work.Repeats != (model.CountRange{Min: 3, Max: 8}) {
		t.Errorf("pairs pool 1 effective = %+v capped %v, want 1-1 and 3-8", work, capped)
	}
	fixed := model.MethodologyWork{
		ActivitiesPerBlock: model.CountRange{Min: 2, Max: 4},
		Repeats:            model.CountRange{Min: 1, Max: 1},
	}
	if work, _ := effectiveBlockShape(fixed, 1); work.Repeats != fixed.Repeats {
		t.Errorf("fixed-1 repeats widened to %v, want %v", work.Repeats, fixed.Repeats)
	}
	if work, capped := effectiveBlockShape(rounds, 0); capped || work != rounds {
		t.Errorf("empty pool effective = %+v capped %v, want declared unchanged", work, capped)
	}
	undeclared := model.MethodologyWork{Repeats: model.CountRange{Min: 2, Max: 3}}
	if work, capped := effectiveBlockShape(undeclared, 2); capped || work != undeclared {
		t.Errorf("undeclared shape effective = %+v capped %v, want unchanged", work, capped)
	}
	noRepeats := model.MethodologyWork{ActivitiesPerBlock: model.CountRange{Min: 6, Max: 10}}
	if work, capped := effectiveBlockShape(noRepeats, 2); !capped ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 2, Max: 2}) ||
		work.Repeats != (model.CountRange{}) {
		t.Errorf("undeclared repeats effective = %+v capped %v, want 2-2 and no repeats", work, capped)
	}
}

// TestEffectiveBlockShapeSlotBudget pins the slot cap
// (cycle 071): a budget priced at eight slots against a pool
// of two caps to two, a pool of eight caps only the shape
// maximum, and a wide pool leaves budget and shape unchanged.
func TestEffectiveBlockShapeSlotBudget(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	env.workDuration = 40
	methodology := &env.req.Methodologies[0]
	if slotCount, _, _ := env.slotPlan(methodology); slotCount != 2 {
		t.Errorf("pool 2 slot count = %d, want 2 (priced 8 capped at the pool)", slotCount)
	}

	env = roundsFixtureEnv(t, 8)
	env.workDuration = 40
	methodology = &env.req.Methodologies[0]
	if slotCount, _, _ := env.slotPlan(methodology); slotCount != 8 {
		t.Errorf("pool 8 slot count = %d, want 8", slotCount)
	}
	work, pool, capped := env.effectiveWork(methodology)
	if pool != 8 || !capped ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 6, Max: 8}) ||
		work.Repeats != (model.CountRange{Min: 2, Max: 3}) {
		t.Errorf("pool 8 effective = %+v pool %d capped %v, want 6-8 and 2-3",
			work, pool, capped)
	}

	env = roundsFixtureEnv(t, 12)
	env.workDuration = 40
	methodology = &env.req.Methodologies[0]
	if slotCount, _, _ := env.slotPlan(methodology); slotCount != 8 {
		t.Errorf("wide pool slot count = %d, want priced 8 unchanged", slotCount)
	}
	work, pool, capped = env.effectiveWork(methodology)
	if pool != 12 || capped ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 6, Max: 10}) ||
		work.Repeats != (model.CountRange{Min: 2, Max: 3}) {
		t.Errorf("wide pool effective = %+v pool %d capped %v, want declared unchanged",
			work, pool, capped)
	}
}

// TestEffectiveBlockShapePromptDeclaration pins the prompt
// surfaces (cycle 071): the rules line renders the effective
// ranges, the servable pool, and the declared range when
// capped, and the selection note states the effective shape
// with no further stations to search for. A wide pool renders
// the declared shape alone.
func TestEffectiveBlockShapePromptDeclaration(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	_, user := env.contextPrompt()
	for _, want := range []string{
		"activities_per_block=2-2", "repeats=2-9", "servable_pool=2",
		"declared_activities_per_block=6-10", "declared_repeats=2-3",
		"slot_count=2",
		"Effective block shape: every work block holds 2-2 activities and repeats 2-9 times",
		"servable work pool holds only 2 distinct exercises",
		"no further stations exist to search for",
		"use repeats as the volume lever",
	} {
		if !strings.Contains(user, want) {
			t.Errorf("capped prompt misses %q", want)
		}
	}

	env = roundsFixtureEnv(t, 12)
	_, user = env.contextPrompt()
	for _, want := range []string{
		"activities_per_block=6-10", "repeats=2-3", "servable_pool=12",
		"Declared block shape: every work block holds 6-10 activities",
	} {
		if !strings.Contains(user, want) {
			t.Errorf("wide prompt misses %q", want)
		}
	}
	if strings.Contains(user, "declared_activities_per_block") ||
		strings.Contains(user, "Effective block shape") {
		t.Error("wide prompt declares a cap that did not happen")
	}
}

// TestEffectiveBlockShapeOpenerOutsidePool pins the opener
// rule (cycle 071): a pinned opener is servable and search
// returns it, but it never counts toward the shape pool or
// the slot cap, and its own block stays gate-exempt.
func TestEffectiveBlockShapeOpenerOutsidePool(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	opener := model.Exercise{
		ID: "opener-1", Name: "Opener One", PrimaryMuscles: []string{"legs"},
		Muscles: []string{"legs"}, Mode: "duration", Difficulty: 20,
	}
	env.req.WorkExercises = append(env.req.WorkExercises, opener)
	env.resolution.pins = []softPin{{
		element:  pipeline.ExplicitElement{Kind: "opener", ExerciseID: "opener-1", Minutes: 5},
		exercise: opener,
	}}
	env.workDuration = 40
	methodology := &env.req.Methodologies[0]
	work, pool, capped := env.effectiveWork(methodology)
	if pool != 2 || !capped ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 2, Max: 2}) ||
		work.Repeats != (model.CountRange{Min: 2, Max: 9}) {
		t.Errorf("opener effective = %+v pool %d capped %v, want pool 2, 2-2, 2-9",
			work, pool, capped)
	}
	if slotCount, _, _ := env.slotPlan(methodology); slotCount != 2 {
		t.Errorf("opener slot count = %d, want 2 with the opener outside", slotCount)
	}
	result, err := env.searchExercises(harnessSearchArgs{Phase: "work", Methodology: "rounds"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	if !strings.Contains(string(encoded), `"opener-1"`) {
		t.Errorf("search dropped the pinned opener: %s", encoded)
	}

	gate := DeterministicGate(JudgeInput{
		DurationMinutes: 25,
		Training: &model.Training{Methodology: "rounds", Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{
					{ExerciseID: "opener-1", Duration: 300},
				}},
				{Repeats: 6, Rest: 60, Activities: []model.Activity{
					{ExerciseID: "station-1", Reps: 18, Rest: 10},
					{ExerciseID: "station-2", Reps: 18, Rest: 10},
				}},
			}},
		}},
		Elements: []pipeline.ExplicitElement{
			{Kind: "opener", Name: "Opener One", ExerciseID: "opener-1", Minutes: 5, Rank: 2, Matched: true},
		},
		ActivitiesPerBlock: work.ActivitiesPerBlock,
		BlockRepeats:       work.Repeats,
	})
	for _, violation := range gate.Violations {
		if strings.Contains(violation, "block shape") {
			t.Errorf("opener gate violation = %q, want the opener block exempt", violation)
		}
	}
}

// TestEffectiveBlockShapePoolMembership pins what counts
// toward the shape pool (cycle 071): a favorite outside the
// work pool never raises it, and a contraindicated
// non-opener pin counts because search admits it as a
// station.
func TestEffectiveBlockShapePoolMembership(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	env.req.FavoriteExercises = []model.Exercise{
		{
			ID: "favorite-1", Name: "Favorite One", PrimaryMuscles: []string{"chest"},
			Muscles: []string{"chest"}, Mode: "reps",
		},
	}
	methodology := &env.req.Methodologies[0]
	if pool := env.shapePoolSize(methodology); pool != 2 {
		t.Errorf("favorite outside pool raised shape pool to %d, want 2", pool)
	}

	env = roundsFixtureEnv(t, 2)
	pinned := model.Exercise{
		ID: "station-3", Name: "Station Three", PrimaryMuscles: []string{"core"},
		Muscles: []string{"core"}, Patterns: []string{"overhead"},
		Mode: "reps", Difficulty: 50,
	}
	env.req.WorkExercises = append(env.req.WorkExercises, pinned)
	env.effectivePatterns = []string{"overhead"}
	methodology = &env.req.Methodologies[0]
	if pool := env.shapePoolSize(methodology); pool != 2 {
		t.Errorf("contraindicated unpinned pool = %d, want 2", pool)
	}
	env.resolution.pins = []softPin{{
		element:  pipeline.ExplicitElement{Kind: "exercise", ExerciseID: "station-3"},
		exercise: pinned,
	}}
	work, pool, _ := env.effectiveWork(methodology)
	if pool != 3 ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 3, Max: 3}) ||
		work.Repeats != (model.CountRange{Min: 2, Max: 6}) {
		t.Errorf("contraindicated pin effective = %+v pool %d, want pool 3, 3-3, 2-6",
			work, pool)
	}
}

// TestServableWorkPoolSharedWithSearch pins the one pool
// definition (cycle 071): admission, subset, avoid list,
// exclusions, contraindications, and rested primaries shrink
// the search result and the shape pool identically.
func TestServableWorkPoolSharedWithSearch(t *testing.T) {
	env := roundsFixtureEnv(t, 6)
	env.req.WorkExercises = append(env.req.WorkExercises,
		model.Exercise{
			ID: "cardio-1", Name: "Cardio One", PrimaryMuscles: []string{"legs"},
			Muscles: []string{"legs"}, MovementPattern: []string{"Cardio"}, Mode: "duration",
		},
		model.Exercise{
			ID: "mobility-1", Name: "Mobility One", PrimaryMuscles: []string{"legs"},
			Muscles: []string{"legs"}, Mode: "duration", IsMobility: true,
		},
	)
	env.history.AvoidExercises = []string{"station-6"}
	env.resolution.excludedID = map[string]bool{"station-5": true}
	env.feedback.rest = map[string]bool{"chest": true} // station-4
	env.req.WorkExercises[2].Patterns = []string{"overhead"}
	env.effectivePatterns = []string{"overhead"} // station-3
	methodology := &env.req.Methodologies[0]
	if pool := env.shapePoolSize(methodology); pool != 2 {
		t.Errorf("filtered shape pool = %d, want 2", pool)
	}
	result, err := env.searchExercises(harnessSearchArgs{Phase: "work", Methodology: "rounds"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	if !strings.Contains(string(encoded), `"servable":2`) {
		t.Errorf("search servable diverges from the shape pool: %s", encoded)
	}
	for _, banned := range []string{
		"station-3", "station-4", "station-5", "station-6", "cardio-1", "mobility-1",
	} {
		if strings.Contains(string(encoded), `"`+banned+`"`) {
			t.Errorf("search returned filtered %s", banned)
		}
	}

	env = roundsFixtureEnv(t, 6)
	env.promptConstraints = pipeline.PromptConstraints{
		SubsetMode: "exclusive", SubsetMuscles: []string{"back", "arms"},
	}
	if pool := env.shapePoolSize(&env.req.Methodologies[0]); pool != 2 {
		t.Errorf("subset shape pool = %d, want 2", pool)
	}
}

// TestEffectiveBlockShapeRecordRoundTrip pins the parity
// record (cycle 071): finalization records the effective
// shape on the selection, the step extraction reads it back
// identical, and absent or empty records extract as none.
func TestEffectiveBlockShapeRecordRoundTrip(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	draft := roundsFixtureDraft()
	// Cycle 075: a harness session is never explicit, so
	// finalization clears the record over the draft.
	draft.Selection.ExplicitProgram = true
	finalized, err := env.finalizeDraft(draft)
	if err != nil {
		t.Fatal(err)
	}
	if finalized.Selection.ExplicitProgram {
		t.Error("harness finalization kept the explicit record")
	}
	record := finalized.Selection.EffectiveBlockShape
	want := pipeline.BlockShapeRecord{
		ActivitiesMin: 2, ActivitiesMax: 2,
		RepeatsMin: 2, RepeatsMax: 9, ServablePool: 2, FeasibleBlock: 2,
	}
	if record == nil || *record != want {
		t.Fatalf("recorded effective shape = %+v, want %+v", record, want)
	}
	raw, err := json.Marshal(finalized.Selection)
	if err != nil {
		t.Fatal(err)
	}
	step := model.NewLLMStep(model.LLMStep{Output: string(raw)})
	step.Step = string(pipeline.StepSelectExercises)
	if got := EffectiveBlockShapeFromSteps([]model.ModelStep{step}); got == nil || *got != want {
		t.Errorf("extracted effective shape = %+v, want %+v", got, want)
	}
	if got := EffectiveBlockShapeFromSteps(nil); got != nil {
		t.Errorf("no steps extracted %+v, want none", got)
	}
	raw, _ = json.Marshal(pipeline.ExerciseSelection{})
	step = model.NewLLMStep(model.LLMStep{Output: string(raw)})
	step.Step = string(pipeline.StepSelectExercises)
	if got := EffectiveBlockShapeFromSteps([]model.ModelStep{step}); got != nil {
		t.Errorf("recordless selection extracted %+v, want none", got)
	}
	raw, _ = json.Marshal(pipeline.ExerciseSelection{
		EffectiveBlockShape: &pipeline.BlockShapeRecord{ServablePool: 2},
	})
	step = model.NewLLMStep(model.LLMStep{Output: string(raw)})
	step.Step = string(pipeline.StepSelectExercises)
	if got := EffectiveBlockShapeFromSteps([]model.ModelStep{step}); got != nil {
		t.Errorf("empty record extracted %+v, want none", got)
	}
}

// TestEffectiveBlockShapePromptCapWins pins the precedence
// (cycle 071): a prompt repeats cap intersects after the
// effective range, so the user cap narrows the widened
// maximum in the gate range and the scaler, while the
// recorded range stays the effective one.
func TestEffectiveBlockShapePromptCapWins(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	env.promptConstraints = pipeline.PromptConstraints{Caps: []pipeline.PromptCap{
		{Kind: "rounds", Max: 4, Mention: "max 4 rounds", Source: "request", Rank: 2},
	}}
	methodology := &env.req.Methodologies[0]
	work, _, _ := env.effectiveWork(methodology)
	if got := intersectedBlockRepeats(work, env.promptConstraints); got != (model.CountRange{Min: 2, Max: 4}) {
		t.Errorf("capped effective repeats = %v, want 2-4", got)
	}
	finalized, err := env.finalizeDraft(roundsFixtureDraft())
	if err != nil {
		t.Fatal(err)
	}
	if finalized.Training.MaxBlockRepeats != 4 {
		t.Errorf("scaler maximum = %d, want the prompt cap 4", finalized.Training.MaxBlockRepeats)
	}
	if record := finalized.Selection.EffectiveBlockShape; record == nil || record.RepeatsMax != 9 {
		t.Errorf("recorded repeats maximum = %+v, want effective 9 before the cap", record)
	}
}

// TestLoadRepeatGuideEffectiveClamp pins the DAG load parity
// (cycle 071): the guide over the effective record clamps to
// the widened maximum, the declared wrapper keeps the
// declared clamp, and an explicit program guides nothing.
func TestLoadRepeatGuideEffectiveClamp(t *testing.T) {
	env := roundsFixtureEnv(t, 2)
	methodology := &env.req.Methodologies[0]
	work, _, _ := env.effectiveWork(methodology)
	if got := loadRepeatGuideWork(work, 20, 2); got != 6 {
		t.Errorf("effective guide = %d, want 6 inside the widened 2-9", got)
	}
	if got := loadRepeatGuide(methodology, 20, 2, false); got != 3 {
		t.Errorf("declared guide = %d, want clamped to declared 3", got)
	}
	if got := loadRepeatGuide(methodology, 20, 2, true); got != 0 {
		t.Errorf("explicit guide = %d, want no guidance", got)
	}
	note := blockShapeSelectionNote(methodology, false, 2, 2)
	if !strings.Contains(note, "Effective block shape: every work block holds 2-2") {
		t.Errorf("DAG selection note misses the effective shape: %q", note)
	}
}

// TestSearchExercisesPhasesAndFilters covers the search
// surface the servable pool extraction reshaped (cycle 071):
// warmup and cooldown keep the avoid, exclusion, and
// contraindication filters with pins admitted, a
// methodology-less work search applies no admission filter,
// and muscle and limit filters read the servable pool.
func TestSearchExercisesPhasesAndFilters(t *testing.T) {
	env := roundsFixtureEnv(t, 6)
	env.req.WarmupExercises = []model.Exercise{
		{ID: "warm-1", Name: "Warm One", Muscles: []string{"legs"}, Mode: "duration"},
		{ID: "warm-2", Name: "Warm Two", Muscles: []string{"legs"}, Mode: "duration"},
	}
	env.req.CooldownExercises = []model.Exercise{
		{
			ID: "cool-1", Name: "Cool One", Muscles: []string{"core"}, Mode: "duration",
			Patterns: []string{"overhead"},
		},
		{ID: "cool-2", Name: "Cool Two", Muscles: []string{"core"}, Mode: "duration"},
	}
	env.history.AvoidExercises = []string{"warm-2"}
	env.effectivePatterns = []string{"overhead"}
	servable := func(args harnessSearchArgs) int {
		t.Helper()
		result, err := env.searchExercises(args)
		if err != nil {
			t.Fatal(err)
		}
		return result.(map[string]any)["servable"].(int)
	}
	if got := servable(harnessSearchArgs{Phase: "warmup"}); got != 1 {
		t.Errorf("warmup servable = %d, want 1 after the avoid filter", got)
	}
	if got := servable(harnessSearchArgs{Phase: "cooldown"}); got != 1 {
		t.Errorf("cooldown servable = %d, want 1 after the contraindication filter", got)
	}
	env.resolution.pins = []softPin{{
		element:  pipeline.ExplicitElement{Kind: "exercise", ExerciseID: "warm-2"},
		exercise: env.req.WarmupExercises[1],
	}}
	if got := servable(harnessSearchArgs{Phase: "warmup"}); got != 2 {
		t.Errorf("warmup servable with pin = %d, want the avoided pin admitted", got)
	}
	env.resolution.pins = nil
	env.effectivePatterns = nil
	if got := servable(harnessSearchArgs{Phase: "work", Muscle: "back"}); got != 1 {
		t.Errorf("muscle-filtered servable = %d, want 1", got)
	}
	result, err := env.searchExercises(harnessSearchArgs{Phase: "work", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if result.(map[string]any)["returned"].(int) != 2 ||
		result.(map[string]any)["servable"].(int) != 6 {
		t.Errorf("limited search = %v, want returned 2 of servable 6", result)
	}
	env.req.WorkExercises = append(env.req.WorkExercises, model.Exercise{
		ID: "cardio-1", Name: "Cardio One", PrimaryMuscles: []string{"legs"},
		Muscles: []string{"legs"}, MovementPattern: []string{"Cardio"}, Mode: "duration",
	})
	if got := servable(harnessSearchArgs{Phase: "work"}); got != 7 {
		t.Errorf("methodology-less servable = %d, want 7 with no admission filter", got)
	}
	if got := servable(harnessSearchArgs{Phase: "work", Methodology: "rounds"}); got != 6 {
		t.Errorf("methodology servable = %d, want 6 with admission applied", got)
	}
	if work, pool, capped := env.effectiveWork(nil); pool != 0 || capped ||
		work != (model.MethodologyWork{}) {
		t.Errorf("nil methodology effective = %+v pool %d capped %v, want zero", work, pool, capped)
	}
}

// TestSlotPlanPromptCapAndSubset covers the slot budget
// branches beside the pool cap (cycle 071): a prompt
// exercises cap still wins below the pool, and subset scope
// decides the targeted flag.
func TestSlotPlanPromptCapAndSubset(t *testing.T) {
	env := roundsFixtureEnv(t, 12)
	env.workDuration = 40
	env.promptConstraints = pipeline.PromptConstraints{Caps: []pipeline.PromptCap{
		{Kind: "exercises", Max: 3, Mention: "max 3 exercises", Source: "request", Rank: 2},
	}}
	methodology := &env.req.Methodologies[0]
	if slotCount, _, _ := env.slotPlan(methodology); slotCount != 3 {
		t.Errorf("prompt-capped slot count = %d, want 3", slotCount)
	}
	env.promptConstraints = pipeline.PromptConstraints{
		SubsetMode: "exclusive", SubsetMuscles: []string{"back", "arms"},
	}
	if _, _, targeted := env.slotPlan(methodology); !targeted {
		t.Error("exclusive subset slot plan not targeted")
	}
	env.promptConstraints.SubsetMode = "emphasis"
	if _, _, targeted := env.slotPlan(methodology); targeted {
		t.Error("emphasis subset slot plan targeted, want global coverage")
	}
}
