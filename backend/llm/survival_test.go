package llm

import (
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Cycle 050 regression: a load-time survival append serves the
// same validity as a selected exercise. A loadable exercise
// appends with its load target weight; without a target, or
// contraindicated, avoided or rested, the append is refused and
// recorded, never served invalid.
func TestSurvivalAppendValidity(t *testing.T) {
	byID := map[string]model.Exercise{
		"chest-a": {ID: "chest-a", Muscles: []string{"chest"}},
		"core-machine": {
			ID: "core-machine", Muscles: []string{"core"},
			Loadable: true, Patterns: []string{"deep-flexion"},
		},
		"core-carry": {
			ID: "core-carry", Muscles: []string{"core"}, Loadable: true,
		},
	}
	modes := map[string]string{"core-machine": "reps", "core-carry": "duration"}
	load := func() pipeline.LoadProgramming {
		return pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
			Type: "work",
			Blocks: []pipeline.ProgrammedBlock{{
				Activities: []pipeline.ProgrammedActivity{{ExerciseID: "chest-a", Reps: 10}},
				Repeats:    1,
			}},
		}}}
	}
	injected := map[string]string{"core": "core-machine"}

	t.Run("loadable append carries the load target dose", func(t *testing.T) {
		guard := survivalGuard{targets: map[string]pipeline.LoadTarget{
			"core-machine": {ExerciseID: "core-machine", Kind: "anchor", WeightKg: 32.5, Reps: 12},
		}}
		got, records := enforceMuscleCoverage(load(), injected, byID, modes, guard)
		blocks := got.Routines[0].Blocks
		if len(blocks) != 2 {
			t.Fatalf("got %d blocks, want 2", len(blocks))
		}
		act := blocks[1].Activities[0]
		if act.WeightKg != 32.5 || act.Reps != 12 {
			t.Errorf("appended dose = %v kg x %d, want 32.5 kg x 12", act.WeightKg, act.Reps)
		}
		if len(records) != 1 || records[0].Kind != "appended" {
			t.Errorf("records = %+v, want one appended", records)
		}
	})

	t.Run("loadable without target is refused and recorded", func(t *testing.T) {
		got, records := enforceMuscleCoverage(load(), injected, byID, modes, survivalGuard{})
		if len(got.Routines[0].Blocks) != 1 {
			t.Fatalf("got %d blocks, want 1: no invalid append", len(got.Routines[0].Blocks))
		}
		if len(records) != 1 || records[0].Kind != "unfilled" || records[0].Note == "" {
			t.Errorf("records = %+v, want one unfilled with reason", records)
		}
	})

	t.Run("duration loadable without target is refused", func(t *testing.T) {
		got, records := enforceMuscleCoverage(load(),
			map[string]string{"core": "core-carry"}, byID, modes, survivalGuard{})
		if len(got.Routines[0].Blocks) != 1 || len(records) != 1 || records[0].Kind != "unfilled" {
			t.Errorf("blocks=%d records=%+v, want refused", len(got.Routines[0].Blocks), records)
		}
	})

	t.Run("contraindicated append is refused even with a target", func(t *testing.T) {
		guard := survivalGuard{
			patterns: []string{"deep flexion"},
			targets: map[string]pipeline.LoadTarget{
				"core-machine": {ExerciseID: "core-machine", WeightKg: 20, Reps: 10},
			},
		}
		got, records := enforceMuscleCoverage(load(), injected, byID, modes, guard)
		if len(got.Routines[0].Blocks) != 1 || records[0].Kind != "unfilled" {
			t.Errorf("blocks=%d records=%+v, want refused", len(got.Routines[0].Blocks), records)
		}
	})

	t.Run("avoided and rested appends are refused", func(t *testing.T) {
		targets := map[string]pipeline.LoadTarget{
			"core-machine": {ExerciseID: "core-machine", WeightKg: 20, Reps: 10},
		}
		for name, guard := range map[string]survivalGuard{
			"avoided": {avoid: map[string]bool{"core-machine": true}, targets: targets},
			"rested":  {rest: map[string]bool{"core": true}, targets: targets},
		} {
			got, records := enforceMuscleCoverage(load(), injected, byID, modes, guard)
			if len(got.Routines[0].Blocks) != 1 || records[0].Kind != "unfilled" {
				t.Errorf("%s: blocks=%d records=%+v, want refused", name, len(got.Routines[0].Blocks), records)
			}
		}
	})

	t.Run("soft-pin exemption keeps contraindication precedence, dose still valid", func(t *testing.T) {
		guard := survivalGuard{
			patterns: []string{"deep flexion"},
			keepIDs:  map[string]bool{"core-machine": true},
			targets: map[string]pipeline.LoadTarget{
				"core-machine": {ExerciseID: "core-machine", WeightKg: 20, Reps: 10},
			},
		}
		got, records := enforceMuscleCoverage(load(), injected, byID, modes, guard)
		if len(got.Routines[0].Blocks) != 2 || records[0].Kind != "appended" {
			t.Errorf("blocks=%d records=%+v, want appended pin", len(got.Routines[0].Blocks), records)
		}
	})
}

// Cycle 050: targeted and Jev coverage picks honor still-sore
// rest, as reservation and compensation picks already did.
func TestCoveragePicksHonorRest(t *testing.T) {
	candidates := []model.Exercise{
		{ID: "push-up", Muscles: []string{"chest"}},
		{ID: "row-a", Muscles: []string{"back"}},
	}
	selection := pipeline.ExerciseSelection{
		Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
	}
	rest := map[string]bool{"back": true}

	_, injected := ensureMuscleCoverage(selection, map[string]int{"back": 0},
		candidates, nil, false, nil, nil, nil, rest)
	if len(injected) != 0 {
		t.Errorf("gap injected = %v, want none for a rested muscle", injected)
	}
	_, injected = ensureJevPrimaryCoverage(selection,
		map[string]float64{"back": 1.9}, candidates, nil, false, nil, nil, 0, nil, nil, rest)
	if len(injected) != 0 {
		t.Errorf("jev injected = %v, want none for a rested muscle", injected)
	}
}
