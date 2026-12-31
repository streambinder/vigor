package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func TestExerciseCountBand(t *testing.T) {
	// helper: build a methodology with the given per-hour density
	withDensity := func(minPH, maxPH int) *model.Methodology {
		m := &model.Methodology{}
		_ = m.SetExercisesPerHour(model.ExerciseDensity{Min: minPH, Max: maxPH})
		return m
	}

	tests := []struct {
		name     string
		density  *model.Methodology
		duration int
		wantMin  int
		wantMax  int
	}{
		// strength 5-8/hr: 30m → round(2.5)=3 .. round(4)=4 — the original bug scenario,
		// where a 30m session used to collapse to the 2-4 floor
		{"strength 30m", withDensity(5, 8), 30, 3, 4},
		{"strength 60m", withDensity(5, 8), 60, 5, 8},
		// circuit 12-20/hr: 30m → 6..10, far above the old flat floor
		{"circuit 30m", withDensity(12, 20), 30, 6, 10},
		// endurance 3-6/hr at 20m → round(1)=1, round(2)=2, both below floor → clamped to 3
		{"endurance 20m floor", withDensity(3, 6), 20, 3, 3},
		// hard floor: a 10m session of a low-density methodology still yields >=3
		{"low density short session floor", withDensity(4, 8), 10, 3, 3},
		// max never falls below min after flooring
		{"min clamp lifts max", withDensity(3, 4), 15, 3, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotMin, gotMax := exerciseCountBand(tt.density, tt.duration)
			if gotMin != tt.wantMin || gotMax != tt.wantMax {
				t.Errorf("exerciseCountBand() = (%d, %d), want (%d, %d)", gotMin, gotMax, tt.wantMin, tt.wantMax)
			}
			if gotMax < gotMin {
				t.Errorf("max %d < min %d — band must be non-empty", gotMax, gotMin)
			}
		})
	}
}

func TestExerciseCountBand_MissingDensityFallsBack(t *testing.T) {
	// a methodology with no seeded density should not collapse selection: GetExercisesPerHour
	// returns a conservative default (4-8/hr) so a 60m session still gets a sane band
	gotMin, gotMax := exerciseCountBand(&model.Methodology{}, 60)
	if gotMin != 4 || gotMax != 8 {
		t.Errorf("fallback band = (%d, %d), want (4, 8)", gotMin, gotMax)
	}
}

// TestServablePoolMinimum pins the cycle 073 servability
// threshold: the largest of the declared density band minimum,
// the priced-slot floor, and one whole declared block. Records
// mirror knowledge/features/methodologies.json; no methodology
// ID is named in code.
func TestServablePoolMinimum(t *testing.T) {
	withRecord := func(minPH, maxPH int, work model.MethodologyWork) *model.Methodology {
		m := &model.Methodology{}
		_ = m.SetExercisesPerHour(model.ExerciseDensity{Min: minPH, Max: maxPH})
		_ = m.SetWork(work)
		return m
	}
	cases := []struct {
		name        string
		methodology *model.Methodology
		duration    int
		want        int
	}{
		// density 12-24/h at 30m: band minimum 6 dominates the
		// priced floor of 4; a pool of 2 is below the minimum,
		// pools of 12 and 71 clear it.
		{"high density 30m", withRecord(12, 24, model.MethodologyWork{}), 30, 6},
		// density 12-20/h, blocks of 6-10, at 15m: one whole
		// declared block dominates band minimum 3 and floor 4.
		{"declared block 15m", withRecord(12, 20, model.MethodologyWork{
			ActivitiesPerBlock: model.CountRange{Min: 6, Max: 10},
		}), 15, 6},
		// density 4-7/h, single-activity blocks, at 30m: the
		// priced floor of 4 dominates band minimum 3.
		{"priced floor 30m", withRecord(4, 7, model.MethodologyWork{
			ActivitiesPerBlock: model.CountRange{Min: 1, Max: 1},
		}), 30, 4},
		// no methodology: fallback density band, priced floor.
		{"nil methodology 30m", nil, 30, 4},
		// short session: sanity floor of 3.
		{"short 10m", withRecord(4, 7, model.MethodologyWork{}), 10, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ServablePoolMinimum(tc.methodology, tc.duration); got != tc.want {
				t.Errorf("ServablePoolMinimum = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestLoadRepeatGuide(t *testing.T) {
	// records mirror the canonical work fields declared in
	// knowledge/features/methodologies.json (cycle 036): the
	// guide extracts shape numbers, it knows no methodology ID.
	withWork := func(work model.MethodologyWork) *model.Methodology {
		m := &model.Methodology{}
		_ = m.SetWork(work)
		return m
	}
	rounds := withWork(model.MethodologyWork{
		BlockShape: "rounds", Repeats: model.CountRange{Min: 2, Max: 3}, SecondsPerRepeat: 60,
	})
	straight := withWork(model.MethodologyWork{
		BlockShape: "straight_sets", ActivitiesPerBlock: model.CountRange{Min: 1, Max: 1},
		Repeats: model.CountRange{Min: 3, Max: 4}, SecondsPerRepeat: 140,
	})
	pairs := withWork(model.MethodologyWork{
		BlockShape: "antagonist_pairs", ActivitiesPerBlock: model.CountRange{Min: 2, Max: 2},
		Repeats: model.CountRange{Min: 3, Max: 4}, SecondsPerRepeat: 75,
	})
	undeclared := withWork(model.MethodologyWork{BlockShape: "rounds"})

	tests := []struct {
		name          string
		methodology   *model.Methodology
		duration      int
		workExercises int
		explicit      bool
		want          int
	}{
		// rounds: the quantified short durations pull the load
		// off the standard 3-round circuit onto 2 rounds
		{"rounds 20m 7 work", rounds, 20, 7, false, 2},
		{"rounds 15m 5 work", rounds, 15, 5, false, 2},
		{"rounds 30m 8 work", rounds, 30, 8, false, 3},
		{"rounds 60m 8 work", rounds, 60, 8, false, 3},
		// straight sets: repeats are sets, clamped to the
		// declared 3-4, never the old universal cap of 3 and
		// never below 3 however short the session
		{"straight 45m 5 work", straight, 45, 5, false, 3},
		{"straight 60m 5 work", straight, 60, 5, false, 4},
		{"straight 30m 4 work", straight, 30, 4, false, 3},
		// antagonist pairs: repeats are sets per pair
		{"pairs 45m 6 work", pairs, 45, 6, false, 4},
		{"pairs 30m 6 work", pairs, 30, 6, false, 3},
		// no guidance where the record declares no range or
		// estimate, for explicit programs, or without inputs
		{"undeclared range", undeclared, 20, 7, false, 0},
		{"explicit program", rounds, 20, 7, true, 0},
		{"zero duration", rounds, 0, 7, false, 0},
		{"zero work exercises", rounds, 20, 0, false, 0},
		{"nil methodology", nil, 20, 7, false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := loadRepeatGuide(tt.methodology, tt.duration, tt.workExercises, tt.explicit); got != tt.want {
				t.Errorf("loadRepeatGuide(%s, %d, %d, %v) = %d, want %d",
					tt.name, tt.duration, tt.workExercises, tt.explicit, got, tt.want)
			}
		})
	}
}

func TestResolvePrimaryMuscles(t *testing.T) {
	coverage := map[string]int{"chest": 8, "back": 6, "legs": 4}

	t.Run("user-selected muscles win over LLM output", func(t *testing.T) {
		got := resolvePrimaryMuscles([]string{"back"}, []string{"chest"}, coverage)
		if len(got) != 1 || got[0] != "back" {
			t.Errorf("resolvePrimaryMuscles() = %v, want [back]", got)
		}
	})

	t.Run("LLM output kept when no user selection", func(t *testing.T) {
		got := resolvePrimaryMuscles(nil, []string{"chest", "legs"}, coverage)
		if len(got) != 2 || got[0] != "chest" || got[1] != "legs" {
			t.Errorf("resolvePrimaryMuscles() = %v, want [chest legs]", got)
		}
	})

	t.Run("empty model output defers to the targeting fallback", func(t *testing.T) {
		// cycle 021, R4: the best-covered fallback is gone; the
		// caller applies targetingFallback and records the rule.
		if got := resolvePrimaryMuscles(nil, nil, coverage); got != nil {
			t.Errorf("resolvePrimaryMuscles() = %v, want nil", got)
		}
	})
}

// TestProgressionsForSelected is the regression guard for the description hallucinating
// rep bumps on exercises not in the session: only progressions whose exercise is actually
// selected must survive.
func TestProgressionsForSelected(t *testing.T) {
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "inverted-row"},
		{ExerciseID: "hanging-leg-raise"},
	}
	progressions := []pipeline.ProgressionSignal{
		{ExerciseID: "inverted-row", Action: "increase_reps", Signal: "easy"}, // in session → keep
		{ExerciseID: "triceps-dips-floor", Action: "increase_reps"},           // not in session → drop
		{ExerciseID: "arch-body-circle", Action: "increase_reps"},             // not in session → drop
		{ExerciseID: "hanging-leg-raise", Action: "add_modifier"},             // in session → keep
	}

	kept := progressionsForSelected(progressions, selected)

	if len(kept) != 2 {
		t.Fatalf("kept %d progressions, want 2: %+v", len(kept), kept)
	}
	for _, p := range kept {
		if p.ExerciseID != "inverted-row" && p.ExerciseID != "hanging-leg-raise" {
			t.Errorf("kept progression for non-selected exercise %q", p.ExerciseID)
		}
	}
}

func TestProgressionsForSelected_NoneMatch(t *testing.T) {
	// all past progressions reference exercises not in this session → empty result,
	// so the copy has nothing to (falsely) narrate
	kept := progressionsForSelected(
		[]pipeline.ProgressionSignal{{ExerciseID: "muscle-up"}, {ExerciseID: "pistol-squat"}},
		[]pipeline.SelectedExercise{{ExerciseID: "push-up"}},
	)
	if len(kept) != 0 {
		t.Errorf("kept %d progressions, want 0", len(kept))
	}
}

func TestMuscleCoverage(t *testing.T) {
	exercises := []model.Exercise{
		{Muscles: []string{"back", "arms"}},
		{Muscles: []string{"back", "shoulders"}},
		{Muscles: []string{"arms"}},
	}
	cov := muscleCoverage(exercises)
	if cov["back"] != 2 {
		t.Errorf("back = %d, want 2", cov["back"])
	}
	if cov["arms"] != 2 {
		t.Errorf("arms = %d, want 2", cov["arms"])
	}
	if cov["shoulders"] != 1 {
		t.Errorf("shoulders = %d, want 1", cov["shoulders"])
	}
	// a muscle no exercise trains must be absent (count 0 via missing key), so the
	// strategy prompt won't offer it as a primary-muscle option
	if _, ok := cov["glutes"]; ok {
		t.Error("glutes should be absent — no exercise trains it")
	}
}

func TestSanitizeSelection(t *testing.T) {
	selection := pipeline.ExerciseSelection{
		Exercises: []pipeline.SelectedExercise{
			{ExerciseID: "push-up (weighted)"},
			{ExerciseID: "pull-up"},
		},
		Excluded: []pipeline.ExcludedExercise{
			{ExerciseID: "overhead-press (recent)", Reason: "trained two days ago"},
		},
	}

	sanitizeSelection(&selection)

	if selection.Exercises[0].ExerciseID != "push-up" {
		t.Errorf("selected id = %q, want %q", selection.Exercises[0].ExerciseID, "push-up")
	}
	if selection.Excluded[0].ExerciseID != "overhead-press" {
		t.Errorf("excluded id = %q, want %q", selection.Excluded[0].ExerciseID, "overhead-press")
	}
	if selection.Exercises[1].ExerciseID != "pull-up" {
		t.Errorf("clean id must stay untouched, got %q", selection.Exercises[1].ExerciseID)
	}
}

func TestNormalizeDerivedParams(t *testing.T) {
	methodologies := []model.Methodology{{ID: "strength"}, {ID: "circuit"}}
	validMuscles := []string{"chest", "quads"}
	validGoals := []string{"strength", "hypertrophy"}
	validEquipment := []string{"barbell", "dumbbell"}

	t.Run("invalid ids are dropped", func(t *testing.T) {
		validTypes := []model.ExerciseType{{ID: "free_weights"}, {ID: "bodyweight"}}
		validFlags := []model.ExerciseFlag{{ID: "plyometric"}, {ID: "ballistic"}}
		derived := normalizeDerivedParams(pipeline.DerivedParams{
			Methodology: "crossfit",
			Muscles:     []string{"chest", "abs"},
			Goals:       []string{"strength", "flying"},
			Equipment:   []string{"barbell", "jetpack"},
			Type:        "Free_Weights",
			Flags:       []string{"plyometric", "bogus"},
		}, methodologies, validMuscles, validGoals, validEquipment, validTypes, validFlags)

		if derived.Methodology != "" {
			t.Fatalf("unknown methodology should be dropped, got %q", derived.Methodology)
		}
		if len(derived.Muscles) != 1 || derived.Muscles[0] != "chest" {
			t.Fatalf("unexpected muscles: %v", derived.Muscles)
		}
		if len(derived.Goals) != 1 || derived.Goals[0] != "strength" {
			t.Fatalf("unexpected goals: %v", derived.Goals)
		}
		if len(derived.Equipment) != 1 || derived.Equipment[0] != "barbell" {
			t.Fatalf("unexpected equipment: %v", derived.Equipment)
		}
		if derived.Type != "free_weights" {
			t.Fatalf("expected canonical type id, got %q", derived.Type)
		}
		if len(derived.Flags) != 1 || derived.Flags[0] != "plyometric" {
			t.Fatalf("unexpected flags: %v", derived.Flags)
		}
	})

	t.Run("unknown type is dropped", func(t *testing.T) {
		derived := normalizeDerivedParams(pipeline.DerivedParams{
			Type:  "nope",
			Flags: []string{"bogus"},
		}, methodologies, validMuscles, validGoals, validEquipment, []model.ExerciseType{{ID: "free_weights"}}, []model.ExerciseFlag{{ID: "plyometric"}})

		if derived.Type != "" {
			t.Fatalf("unknown type should be dropped, got %q", derived.Type)
		}
		if len(derived.Flags) != 0 {
			t.Fatalf("unknown flags should be dropped, got %v", derived.Flags)
		}
	})

	t.Run("case-insensitive matches resolve to canonical ids", func(t *testing.T) {
		derived := normalizeDerivedParams(pipeline.DerivedParams{
			Methodology: "Strength",
			Muscles:     []string{"QUADS"},
		}, methodologies, validMuscles, validGoals, validEquipment, nil, nil)

		if derived.Methodology != "strength" {
			t.Fatalf("expected canonical methodology id, got %q", derived.Methodology)
		}
		if len(derived.Muscles) != 1 || derived.Muscles[0] != "quads" {
			t.Fatalf("expected canonical muscle id, got %v", derived.Muscles)
		}
	})

	t.Run("movements are sanitized but their wording is kept", func(t *testing.T) {
		derived := normalizeDerivedParams(pipeline.DerivedParams{
			Movements: []string{" pull-up ", "PULL-UP", "sit-up", ""},
		}, methodologies, validMuscles, validGoals, validEquipment, nil, nil)

		if len(derived.Movements) != 2 || derived.Movements[0] != "pull-up" || derived.Movements[1] != "sit-up" {
			t.Fatalf("unexpected movements: %v", derived.Movements)
		}
	})

	t.Run("movements are capped", func(t *testing.T) {
		movements := make([]string, maxDerivedMovements+3)
		for i := range movements {
			movements[i] = strings.Repeat("m", i+1)
		}
		derived := normalizeDerivedParams(pipeline.DerivedParams{
			Movements: movements,
		}, methodologies, validMuscles, validGoals, validEquipment, nil, nil)

		if len(derived.Movements) != maxDerivedMovements {
			t.Fatalf("expected movements cap at %d, got %d", maxDerivedMovements, len(derived.Movements))
		}
	})

	t.Run("derived summary is capped", func(t *testing.T) {
		derived := normalizeDerivedParams(pipeline.DerivedParams{
			Summarizable: pipeline.Summarizable{Summary: strings.Repeat("x", maxDerivedSummaryLen+100)},
		}, methodologies, validMuscles, validGoals, validEquipment, nil, nil)

		if len(derived.Summary) != maxDerivedSummaryLen {
			t.Fatalf("expected summary cap at %d, got %d", maxDerivedSummaryLen, len(derived.Summary))
		}
	})

	t.Run("valid derivation survives untouched", func(t *testing.T) {
		input := pipeline.DerivedParams{
			Methodology:        "circuit",
			Goals:              []string{"hypertrophy"},
			Muscles:            []string{"chest"},
			Equipment:          []string{"dumbbell"},
			SkipWarmupCooldown: true,
			Summarizable:       pipeline.Summarizable{Summary: "3 rounds of 5x10"},
		}
		derived := normalizeDerivedParams(input, methodologies, validMuscles, validGoals, validEquipment, nil, nil)
		if derived.Methodology != "circuit" || !derived.SkipWarmupCooldown || derived.Summary == "" {
			t.Fatalf("valid derivation mangled: %+v", derived)
		}
	})
}

func TestOrderedSteps(t *testing.T) {
	node := func(output string) model.ModelStep {
		return model.NewLLMStep(model.LLMStep{Model: "m", Output: output})
	}

	t.Run("canonical round order with compact positions", func(t *testing.T) {
		steps := orderedSteps(map[pipeline.GenerationStep]model.ModelStep{
			pipeline.StepWriteCopy:       node("copy"),
			pipeline.StepAnalyzeRecovery: node("health"),
			pipeline.StepPickStrategy:    node("strategy"),
		})
		want := []pipeline.GenerationStep{
			pipeline.StepAnalyzeRecovery,
			pipeline.StepPickStrategy,
			pipeline.StepWriteCopy,
		}
		if len(steps) != len(want) {
			t.Fatalf("orderedSteps() = %d steps, want %d", len(steps), len(want))
		}
		for i, genStep := range want {
			if steps[i].Step != string(genStep) {
				t.Errorf("steps[%d].Step = %q, want %q", i, steps[i].Step, genStep)
			}
			if steps[i].Position != i {
				t.Errorf("steps[%d].Position = %d, want %d", i, steps[i].Position, i)
			}
		}
	})

	t.Run("guided runs skip the derive pre-step without position gaps", func(t *testing.T) {
		steps := orderedSteps(map[pipeline.GenerationStep]model.ModelStep{
			pipeline.StepSelectExercises: node("exercises"),
		})
		if len(steps) != 1 || steps[0].Position != 0 || steps[0].Step != string(pipeline.StepSelectExercises) {
			t.Errorf("orderedSteps() = %+v, want single SELECT_EXERCISES step at position 0", steps)
		}
	})
}

func TestEnforceExplicitPins(t *testing.T) {
	pins := []model.Exercise{
		{ID: "reverse-dip", Name: "Reverse Dip"},
		{ID: "34-sit-up", Name: "3/4 Sit-Up"},
	}
	work := func(id, rationale string) pipeline.SelectedExercise {
		return pipeline.SelectedExercise{ExerciseID: id, Rationale: rationale, Phase: "work"}
	}

	t.Run("swapped pin takes back a non-pin work slot", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			work("triceps-dip", "chosen over reverse-dip for recency"),
			work("34-sit-up", "core work"),
		}}
		enforceExplicitPins(sel, pins, nil, nil)
		ids := []string{sel.Exercises[0].ExerciseID, sel.Exercises[1].ExerciseID}
		if ids[0] != "reverse-dip" || ids[1] != "34-sit-up" {
			t.Errorf("exercises = %v, want [reverse-dip 34-sit-up]", ids)
		}
		if sel.Exercises[0].Rationale != "pinned by the requested program" {
			t.Errorf("rationale = %q, want deterministic pin rationale", sel.Exercises[0].Rationale)
		}
		if sel.Exercises[0].Phase != "work" {
			t.Errorf("phase = %q, want work", sel.Exercises[0].Phase)
		}
	})

	t.Run("pin appended when selection holds pins only", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			work("reverse-dip", "back work"),
		}}
		enforceExplicitPins(sel, pins, nil, nil)
		if len(sel.Exercises) != 2 || sel.Exercises[1].ExerciseID != "34-sit-up" {
			t.Errorf("exercises = %+v, want 34-sit-up appended", sel.Exercises)
		}
	})

	t.Run("contraindicated pin keeps the LLM substitution", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			work("triceps-dip", "reverse-dip contraindicated"),
		}}
		enforceExplicitPins(sel, []model.Exercise{{ID: "reverse-dip", Name: "Reverse Dip"}}, []string{"reverse dip"}, nil)
		if sel.Exercises[0].ExerciseID != "triceps-dip" {
			t.Errorf("exercises = %+v, want substitution to stand", sel.Exercises)
		}
	})

	t.Run("avoid-listed pin keeps the LLM substitution", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			work("triceps-dip", "reverse-dip on avoid list"),
		}}
		enforceExplicitPins(sel, []model.Exercise{{ID: "reverse-dip", Name: "Reverse Dip"}}, nil, []string{"reverse-dip"})
		if sel.Exercises[0].ExerciseID != "triceps-dip" {
			t.Errorf("exercises = %+v, want substitution to stand", sel.Exercises)
		}
	})

	t.Run("all pins present is a no-op", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			work("reverse-dip", "back work"),
			work("34-sit-up", "core work"),
		}}
		enforceExplicitPins(sel, pins, nil, nil)
		if len(sel.Exercises) != 2 || sel.Exercises[0].Rationale != "back work" {
			t.Errorf("exercises = %+v, want untouched", sel.Exercises)
		}
	})

	t.Run("no pins is a no-op", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			work("triceps-dip", "push work"),
		}}
		enforceExplicitPins(sel, nil, nil, nil)
		if len(sel.Exercises) != 1 || sel.Exercises[0].ExerciseID != "triceps-dip" {
			t.Errorf("exercises = %+v, want untouched", sel.Exercises)
		}
	})

	t.Run("restored pin exclusion is dropped", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				work("triceps-dip", "chosen over reverse-dip for recency"),
				work("34-sit-up", "core work"),
			},
			Excluded: []pipeline.ExcludedExercise{
				{ExerciseID: "reverse-dip", Reason: "recent"},
				{ExerciseID: "burpee", Reason: "contraindicated"},
			},
		}
		enforceExplicitPins(sel, pins, nil, nil)
		if len(sel.Excluded) != 1 || sel.Excluded[0].ExerciseID != "burpee" {
			t.Errorf("excluded = %+v, want only burpee", sel.Excluded)
		}
	})

	t.Run("exclusion stands when pin keeps substitution", func(t *testing.T) {
		sel := &pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				work("triceps-dip", "reverse-dip contraindicated"),
			},
			Excluded: []pipeline.ExcludedExercise{
				{ExerciseID: "reverse-dip", Reason: "recent"},
			},
		}
		enforceExplicitPins(sel, []model.Exercise{{ID: "reverse-dip", Name: "Reverse Dip"}}, []string{"reverse dip"}, nil)
		if len(sel.Excluded) != 1 || sel.Excluded[0].ExerciseID != "reverse-dip" {
			t.Errorf("excluded = %+v, want reverse-dip kept", sel.Excluded)
		}
	})
}

// TestEnforceExplicitPinLoad proves cycle 067: a pin the load
// dropped returns with a valid dose, the opener pin returns
// like every other pin, and the avoid-list and the loadable
// weight guard refuse with a record instead of serving an
// invalid activity.
func TestEnforceExplicitPinLoad(t *testing.T) {
	workLoad := func() *pipeline.LoadProgramming {
		return &pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
			Type: "work",
			Blocks: []pipeline.ProgrammedBlock{
				{Repeats: 4, Rest: 60, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "pull-up", Reps: 5}}},
			},
		}}}
	}
	activityOf := func(load *pipeline.LoadProgramming, id string) (pipeline.ProgrammedBlock, pipeline.ProgrammedActivity, bool) {
		for _, routine := range load.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					if activity.ExerciseID == id {
						return block, activity, true
					}
				}
			}
		}
		return pipeline.ProgrammedBlock{}, pipeline.ProgrammedActivity{}, false
	}

	t.Run("dropped loadable pin restored with its load target dose", func(t *testing.T) {
		load := workLoad()
		pins := []model.Exercise{
			{ID: "pull-up", Name: "Pull-Up"},
			{ID: "cable-row", Name: "Cable Row", Loadable: true},
		}
		guard := survivalGuard{targets: map[string]pipeline.LoadTarget{
			"cable-row": {ExerciseID: "cable-row", Kind: "anchor", WeightKg: 40, Reps: 10},
		}}
		records, survivals := enforceExplicitPinLoad(load, pins,
			pipeline.PromptConstraints{}, model.CountRange{Min: 3, Max: 4}, guard)
		block, activity, found := activityOf(load, "cable-row")
		if !found || activity.WeightKg != 40 || activity.Reps != 10 || block.Repeats != 3 {
			t.Errorf("restored pin = block %+v activity %+v found %v, want 3 repeats at 40kg for 10 reps", block, activity, found)
		}
		if len(records) != 1 || records[0].Winner != "prompt" || records[0].ExerciseID != "cable-row" {
			t.Errorf("records = %+v, want the prompt win recorded", records)
		}
		if len(survivals) != 1 || survivals[0].Kind != "appended" {
			t.Errorf("survivals = %+v, want one appended", survivals)
		}
	})

	t.Run("schema caps declare the restored dose", func(t *testing.T) {
		load := workLoad()
		pins := []model.Exercise{{ID: "dumbbell-curl", Name: "Dumbbell Curl", Loadable: true}}
		guard := survivalGuard{targets: map[string]pipeline.LoadTarget{
			"dumbbell-curl": {ExerciseID: "dumbbell-curl", Kind: "anchor", WeightKg: 12, Reps: 15},
		}}
		constraints := pipeline.PromptConstraints{Caps: []pipeline.PromptCap{
			{Kind: "sets", Max: 2},
			{Kind: "reps", Max: 12},
		}}
		enforceExplicitPinLoad(load, pins, constraints, model.CountRange{Min: 3, Max: 4}, guard)
		block, activity, found := activityOf(load, "dumbbell-curl")
		if !found || block.Repeats != 2 || activity.Reps != 12 || activity.WeightKg != 12 {
			t.Errorf("restored pin = block %+v activity %+v found %v, want the schema dose 2x12 at 12kg", block, activity, found)
		}
	})

	t.Run("opener pin restored like the others", func(t *testing.T) {
		load := workLoad()
		pins := []model.Exercise{
			{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Mode: "duration"},
			{ID: "pull-up", Name: "Pull-Up"},
		}
		enforceExplicitPinLoad(load, pins, pipeline.PromptConstraints{},
			model.CountRange{Min: 3, Max: 4}, survivalGuard{})
		blocks := load.Routines[0].Blocks
		last := blocks[len(blocks)-1]
		if len(blocks) != 2 || blocks[0].Activities[0].ExerciseID != "pull-up" ||
			len(last.Activities) != 1 || last.Activities[0].ExerciseID != "stationary-bike-walk" ||
			last.Repeats != 1 || last.Activities[0].Duration <= 0 {
			t.Errorf("blocks = %+v, want the opener pin appended as one duration bout, not placed first", blocks)
		}
	})

	t.Run("avoid-listed pin refused and recorded", func(t *testing.T) {
		load := workLoad()
		pins := []model.Exercise{{ID: "cable-row", Name: "Cable Row", Loadable: true}}
		guard := survivalGuard{
			avoid: map[string]bool{"cable-row": true},
			targets: map[string]pipeline.LoadTarget{
				"cable-row": {ExerciseID: "cable-row", Kind: "anchor", WeightKg: 40, Reps: 10},
			},
		}
		records, survivals := enforceExplicitPinLoad(load, pins,
			pipeline.PromptConstraints{}, model.CountRange{Min: 3, Max: 4}, guard)
		if loadHasExercise(load, "cable-row") {
			t.Errorf("load = %+v, want the avoid-listed pin absent", load)
		}
		if len(survivals) != 1 || survivals[0].Kind != "unfilled" {
			t.Errorf("survivals = %+v, want the refusal recorded", survivals)
		}
		if len(records) != 1 || records[0].Winner != "load" ||
			!strings.Contains(records[0].Reason, "avoid-listed exercise") {
			t.Errorf("records = %+v, want the avoid-list exception recorded for the gate", records)
		}
	})

	t.Run("loadable pin without a target refused, never weightless", func(t *testing.T) {
		load := workLoad()
		pins := []model.Exercise{{ID: "cable-row", Name: "Cable Row", Loadable: true}}
		records, survivals := enforceExplicitPinLoad(load, pins,
			pipeline.PromptConstraints{}, model.CountRange{Min: 3, Max: 4}, survivalGuard{})
		if loadHasExercise(load, "cable-row") {
			t.Errorf("load = %+v, want no weightless cable row", load)
		}
		if len(survivals) != 1 || survivals[0].Kind != "unfilled" ||
			!strings.Contains(survivals[0].Note, "no load target") {
			t.Errorf("survivals = %+v, want the weight guard refusal recorded", survivals)
		}
		if len(records) != 1 || records[0].Winner != "load" {
			t.Errorf("records = %+v, want the load win recorded", records)
		}
	})

	t.Run("present pins and no pins are no-ops", func(t *testing.T) {
		load := workLoad()
		records, survivals := enforceExplicitPinLoad(load,
			[]model.Exercise{{ID: "pull-up", Name: "Pull-Up"}},
			pipeline.PromptConstraints{}, model.CountRange{Min: 3, Max: 4}, survivalGuard{})
		if len(records) != 0 || len(survivals) != 0 || len(load.Routines[0].Blocks) != 1 {
			t.Errorf("records = %+v survivals = %+v load = %+v, want untouched", records, survivals, load)
		}
		if records, survivals := enforceExplicitPinLoad(load, nil,
			pipeline.PromptConstraints{}, model.CountRange{}, survivalGuard{}); records != nil || survivals != nil {
			t.Errorf("no pins = %+v %+v, want nil", records, survivals)
		}
		if records, survivals := enforceExplicitPinLoad(nil,
			[]model.Exercise{{ID: "pull-up", Name: "Pull-Up"}},
			pipeline.PromptConstraints{}, model.CountRange{}, survivalGuard{}); records != nil || survivals != nil {
			t.Errorf("nil load = %+v %+v, want nil", records, survivals)
		}
	})
}

func TestFilterContraindicatedExercises(t *testing.T) {
	pools := []model.Exercise{
		{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press"},
		{ID: "active-hang", Name: "Active Hang"},
		{ID: "push-up", Name: "Push-Up"},
		{ID: "arm-circles", Name: "Arm Circles"},
	}
	sel := func(id, phase string) pipeline.SelectedExercise {
		return pipeline.SelectedExercise{ExerciseID: id, Phase: phase}
	}
	ids := func(s pipeline.ExerciseSelection) []string {
		var out []string
		for _, e := range s.Exercises {
			out = append(out, e.ExerciseID)
		}
		return out
	}

	t.Run("drops contraindicated exercises from every phase", func(t *testing.T) {
		got := filterContraindicatedExercises(pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			sel("active-hang", "warmup"),
			sel("barbell-standing-overhead-press", "work"),
			sel("active-hang", "cooldown"),
			sel("push-up", "work"),
			sel("arm-circles", "warmup"),
		}}, []string{"overhead press"}, nil, pools)
		if !equalStrings(ids(got), []string{"push-up", "arm-circles"}) {
			t.Errorf("exercises = %v, want [push-up arm-circles]", ids(got))
		}
	})

	t.Run("drops avoid-listed exercises from every phase", func(t *testing.T) {
		got := filterContraindicatedExercises(pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			sel("push-up", "warmup"),
			sel("push-up", "work"),
			sel("arm-circles", "cooldown"),
		}}, nil, []string{"push-up"}, pools)
		if !equalStrings(ids(got), []string{"arm-circles"}) {
			t.Errorf("exercises = %v, want [arm-circles]", ids(got))
		}
	})

	t.Run("empty inputs keep the selection untouched", func(t *testing.T) {
		input := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			sel("active-hang", "warmup"), sel("push-up", "work"),
		}}
		got := filterContraindicatedExercises(input, nil, nil, pools)
		if !equalStrings(ids(got), []string{"active-hang", "push-up"}) {
			t.Errorf("exercises = %v, want [active-hang push-up]", ids(got))
		}
	})

	t.Run("clean exercises survive a non-empty filter", func(t *testing.T) {
		got := filterContraindicatedExercises(pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			sel("push-up", "work"), sel("arm-circles", "cooldown"),
		}}, []string{"overhead press"}, []string{"barbell-deadlift"}, pools)
		if !equalStrings(ids(got), []string{"push-up", "arm-circles"}) {
			t.Errorf("exercises = %v, want [push-up arm-circles]", ids(got))
		}
	})
}

func TestFilterContraindicatedNeckLoading(t *testing.T) {
	pools := []model.Exercise{
		{ID: "fixture-behind-neck-press", Name: "Fixture Behind Neck Press", Patterns: []string{"neck-loading"}},
		{ID: "fixture-neck-side-stretch", Name: "Fixture Neck Side Stretch"},
		{ID: "fixture-arm-circles", Name: "Fixture Arm Circles"},
	}
	got := filterContraindicatedExercises(pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "fixture-behind-neck-press", Phase: "work"},
		{ExerciseID: "fixture-neck-side-stretch", Phase: "cooldown"},
		{ExerciseID: "fixture-arm-circles", Phase: "warmup"},
	}}, []string{"neck loading"}, nil, pools)
	var ids []string
	for _, e := range got.Exercises {
		ids = append(ids, e.ExerciseID)
	}
	if !equalStrings(ids, []string{"fixture-neck-side-stretch", "fixture-arm-circles"}) {
		t.Errorf("exercises = %v, want [fixture-neck-side-stretch fixture-arm-circles]", ids)
	}
}

func TestFilterContraindicatedActivities(t *testing.T) {
	pools := []model.Exercise{
		{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press"},
		{ID: "active-hang", Name: "Active Hang"},
		{ID: "push-up", Name: "Push-Up"},
		{ID: "arm-circles", Name: "Arm Circles"},
	}
	act := func(id string) pipeline.ProgrammedActivity {
		return pipeline.ProgrammedActivity{ExerciseID: id, Reps: 10}
	}
	acts := func(ids ...string) []pipeline.ProgrammedActivity {
		var out []pipeline.ProgrammedActivity
		for _, id := range ids {
			out = append(out, act(id))
		}
		return out
	}
	load := func(ids ...string) pipeline.LoadProgramming {
		return pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
			Type:   "work",
			Blocks: []pipeline.ProgrammedBlock{{Activities: acts(ids...)}},
		}}}
	}
	ids := func(l pipeline.LoadProgramming) []string {
		var out []string
		for _, r := range l.Routines {
			for _, b := range r.Blocks {
				for _, a := range b.Activities {
					out = append(out, a.ExerciseID)
				}
			}
		}
		return out
	}

	t.Run("drops contraindicated activities from the program", func(t *testing.T) {
		got := filterContraindicatedActivities(
			load("push-up", "barbell-standing-overhead-press", "active-hang"),
			[]string{"overhead press"}, nil, pools)
		if !equalStrings(ids(got), []string{"push-up"}) {
			t.Errorf("activities = %v, want [push-up]", ids(got))
		}
	})

	t.Run("overhead pattern covers hang activities in the program", func(t *testing.T) {
		got := filterContraindicatedActivities(
			load("push-up", "active-hang"), []string{"overhead pressing"}, nil, pools)
		if !equalStrings(ids(got), []string{"push-up"}) {
			t.Errorf("activities = %v, want [push-up]", ids(got))
		}
	})

	t.Run("drops avoid-listed activities from the program", func(t *testing.T) {
		got := filterContraindicatedActivities(
			load("push-up", "arm-circles"), nil, []string{"push-up"}, pools)
		if !equalStrings(ids(got), []string{"arm-circles"}) {
			t.Errorf("activities = %v, want [arm-circles]", ids(got))
		}
	})

	t.Run("unknown exercise IDs are matched by ID text alone", func(t *testing.T) {
		got := filterContraindicatedActivities(
			load("push-up", "dead-hang"), []string{"overhead hanging"}, nil, pools)
		if !equalStrings(ids(got), []string{"push-up"}) {
			t.Errorf("activities = %v, want [push-up]", ids(got))
		}
	})

	t.Run("empty inputs keep the program untouched", func(t *testing.T) {
		got := filterContraindicatedActivities(
			load("active-hang", "push-up"), nil, nil, pools)
		if !equalStrings(ids(got), []string{"active-hang", "push-up"}) {
			t.Errorf("activities = %v, want [active-hang push-up]", ids(got))
		}
	})
}

func TestMatchesContraindicatedPattern(t *testing.T) {
	cases := []struct {
		name     string
		exercise model.Exercise
		patterns []string
		want     bool
	}{
		{"overhead press matches by name", model.Exercise{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press"}, []string{"overhead press"}, true},
		{"overhead pattern covers active hang", model.Exercise{ID: "active-hang", Name: "Active Hang"}, []string{"overhead press"}, true},
		{"overhead pattern covers dead hang", model.Exercise{ID: "dead-hang", Name: "Dead Hang"}, []string{"overhead pressing"}, true},
		{"non-overhead pattern does not cover hang", model.Exercise{ID: "active-hang", Name: "Active Hang"}, []string{"high-impact jumping"}, false},
		{"push-up does not match overhead press", model.Exercise{ID: "push-up", Name: "Push-Up"}, []string{"overhead press"}, false},
		{"empty patterns never match", model.Exercise{ID: "active-hang", Name: "Active Hang"}, nil, false},
		{"pressing pattern covers press by token prefix", model.Exercise{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press"}, []string{"overhead pressing"}, true},
		{"push-up does not match overhead pressing", model.Exercise{ID: "push-up", Name: "Push-Up"}, []string{"overhead pressing"}, false},
		{"scapular pull-up evades the hanging pattern without a tag", model.Exercise{ID: "scapular-pull-up", Name: "Scapular Pull-Up"}, []string{"overhead hanging"}, false},
		{"hanging tag covers the scapular pull up", model.Exercise{ID: "scapular-pull-up", Name: "Scapular Pull-Up", Patterns: []string{"overhead-hanging"}}, []string{"overhead hanging"}, true},
		{"pressing tag covers the pike push up", model.Exercise{ID: "elevated-pike-push-up", Name: "Elevated Pike Push-Up", Patterns: []string{"overhead-pressing"}}, []string{"overhead pressing"}, true},
		{"unrelated tag does not match", model.Exercise{ID: "scapular-pull-up", Name: "Scapular Pull-Up", Patterns: []string{"overhead-hanging"}}, []string{"high-impact jumping"}, false},
		{"neck-loading tag covers the behind-neck press", model.Exercise{ID: "fixture-behind-neck-press", Name: "Fixture Behind Neck Press", Patterns: []string{"neck-loading"}}, []string{"neck loading"}, true},
		{"untagged neck stretch does not match neck loading", model.Exercise{ID: "fixture-neck-side-stretch", Name: "Fixture Neck Side Stretch"}, []string{"neck loading"}, false},
		{"clean exercise does not match neck loading", model.Exercise{ID: "fixture-arm-circles", Name: "Fixture Arm Circles"}, []string{"neck loading"}, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchesContraindicatedPattern(tt.exercise, tt.patterns); got != tt.want {
				t.Errorf("matchesContraindicatedPattern(%s, %v) = %v, want %v", tt.exercise.ID, tt.patterns, got, tt.want)
			}
		})
	}
}

func TestNormalizeBlockActivityOrder(t *testing.T) {
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "pull-up", Phase: "work"},
		{ExerciseID: "chest-dip", Phase: "work"},
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "34-sit-up", Phase: "work"},
		{ExerciseID: "air-squat", Phase: "work"},
	}}
	acts := func(ids ...string) []pipeline.ProgrammedActivity {
		var out []pipeline.ProgrammedActivity
		for _, id := range ids {
			out = append(out, pipeline.ProgrammedActivity{ExerciseID: id, Reps: 10})
		}
		return out
	}
	idsOf := func(acts []pipeline.ProgrammedActivity) []string {
		var ids []string
		for _, a := range acts {
			ids = append(ids, a.ExerciseID)
		}
		return ids
	}
	want := []string{"pull-up", "chest-dip", "push-up", "34-sit-up", "air-squat"}

	t.Run("rotated blocks are pinned to the selection order", func(t *testing.T) {
		load := &pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{
				{Activities: acts("pull-up", "chest-dip", "push-up", "34-sit-up", "air-squat")},
				{Activities: acts("air-squat", "pull-up", "chest-dip", "push-up", "34-sit-up")},
				{Activities: acts("34-sit-up", "air-squat", "pull-up", "chest-dip", "push-up")},
			}},
		}}
		normalizeBlockActivityOrder(load, selection)
		for i, b := range load.Routines[0].Blocks {
			if got := idsOf(b.Activities); !equalStrings(got, want) {
				t.Errorf("block %d = %v, want %v", i, got, want)
			}
		}
	})

	t.Run("unknown exercises keep relative order at the end", func(t *testing.T) {
		load := &pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{
				{Activities: acts("zzz-custom", "push-up", "pull-up", "yyy-custom")},
			}},
		}}
		normalizeBlockActivityOrder(load, selection)
		want := []string{"pull-up", "push-up", "zzz-custom", "yyy-custom"}
		if got := idsOf(load.Routines[0].Blocks[0].Activities); !equalStrings(got, want) {
			t.Errorf("activities = %v, want %v", got, want)
		}
	})

	t.Run("non-work routines are untouched", func(t *testing.T) {
		load := &pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{
				{Activities: acts("air-squat", "pull-up")},
			}},
		}}
		normalizeBlockActivityOrder(load, selection)
		want := []string{"air-squat", "pull-up"}
		if got := idsOf(load.Routines[0].Blocks[0].Activities); !equalStrings(got, want) {
			t.Errorf("activities = %v, want %v", got, want)
		}
	})

	t.Run("empty selection order is a no-op", func(t *testing.T) {
		load := &pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{
				{Activities: acts("air-squat", "pull-up")},
			}},
		}}
		normalizeBlockActivityOrder(load, pipeline.ExerciseSelection{})
		want := []string{"air-squat", "pull-up"}
		if got := idsOf(load.Routines[0].Blocks[0].Activities); !equalStrings(got, want) {
			t.Errorf("activities = %v, want %v", got, want)
		}
	})
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDropProgressionsWithoutSignal(t *testing.T) {
	mk := func(exerciseID, action, signal string) pipeline.ProgressionSignal {
		return pipeline.ProgressionSignal{ExerciseID: exerciseID, Action: action, Signal: signal}
	}

	t.Run("progressions without documented signal are dropped", func(t *testing.T) {
		result := pipeline.HistoryAnalysis{Progressions: []pipeline.ProgressionSignal{
			mk("chest-dip", "anchor", "ok"),
			mk("curl", "progress", "easy"),
			mk("pull-up", "increase_weight", "too_easy"),
			mk("air-squat", "decrease_reps", "too_hard"),
			mk("push-up", "replace", "impossible"),
			mk("plank", "increase_reps", "quality_bad"),
			mk("row", "increase_weight", ""),
		}}
		dropProgressionsWithoutSignal(&result)
		var ids []string
		for _, p := range result.Progressions {
			ids = append(ids, p.ExerciseID)
		}
		if !equalStrings(ids, []string{"chest-dip", "curl", "pull-up", "air-squat", "push-up", "plank"}) {
			t.Errorf("progressions = %v, want only documented signals kept", ids)
		}
	})

	t.Run("empty progressions stay empty", func(t *testing.T) {
		result := pipeline.HistoryAnalysis{}
		dropProgressionsWithoutSignal(&result)
		if len(result.Progressions) != 0 {
			t.Errorf("progressions = %v, want empty", result.Progressions)
		}
	})
}

// TestPreselectedProvenance proves declared provenance wins
// over derivation-filled fields (cycle 041): Auto is not
// preselected, a declared choice is.
func TestPreselectedProvenance(t *testing.T) {
	req := TrainingGenerationRequest{
		Methodology:   &model.Methodology{ID: "supersets"},
		Type:          "machines_cables",
		DeclaredKnown: true,
	}
	if methodology, typ := preselectedProvenance(req); methodology != "" || typ != "" {
		t.Errorf("derived provenance = %q/%q, want empty", methodology, typ)
	}
	req.DeclaredMethodology = "strength"
	req.DeclaredType = "free_weights"
	if methodology, typ := preselectedProvenance(req); methodology != "strength" || typ != "free_weights" {
		t.Errorf("declared provenance = %q/%q", methodology, typ)
	}
	req.DeclaredKnown = false
	if methodology, typ := preselectedProvenance(req); methodology != "supersets" || typ != "machines_cables" {
		t.Errorf("legacy provenance = %q/%q", methodology, typ)
	}
}
