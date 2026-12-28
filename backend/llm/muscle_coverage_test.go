package llm

import (
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func TestEnsureMuscleCoverage(t *testing.T) {
	candidates := []model.Exercise{
		{ID: "chest-a", Muscles: []string{"chest"}},
		{ID: "chest-b", Muscles: []string{"chest"}},
		{ID: "back-a", Muscles: []string{"back"}},
	}

	t.Run("no gaps leaves selection untouched", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "chest-a", Phase: "work"}},
		}
		got, injected := ensureMuscleCoverage(selection, nil, candidates, nil, false, nil, nil, nil)
		if len(got.Exercises) != 1 {
			t.Errorf("got %d exercises, want 1", len(got.Exercises))
		}
		if len(injected) != 0 {
			t.Errorf("got %d injected, want 0", len(injected))
		}
	})

	t.Run("covered gap muscle is not appended", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "chest-a", Phase: "work"}},
		}
		gaps := map[string]int{"chest": 0}
		got, injected := ensureMuscleCoverage(selection, gaps, candidates, nil, false, nil, nil, nil)
		if len(got.Exercises) != 1 {
			t.Errorf("got %d exercises, want 1", len(got.Exercises))
		}
		if len(injected) != 0 {
			t.Errorf("got %d injected, want 0", len(injected))
		}
	})

	t.Run("warmup-only gap muscle still gets a work exercise", func(t *testing.T) {
		// warmup/cooldown selections never produce proficiency records, so a
		// gap muscle appearing only there must still be injected as work.
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "chest-a", Phase: "warmup"}},
		}
		gaps := map[string]int{"chest": 0}
		got, injected := ensureMuscleCoverage(selection, gaps, candidates, nil, false, nil, nil, nil)
		if len(got.Exercises) != 2 {
			t.Fatalf("got %d exercises, want 2", len(got.Exercises))
		}
		if got.Exercises[1].ExerciseID != "chest-b" {
			t.Errorf("appended %s, want chest-b", got.Exercises[1].ExerciseID)
		}
		if injected["chest"] != "chest-b" {
			t.Errorf("injected chest = %s, want chest-b", injected["chest"])
		}
	})

	t.Run("uncovered gap muscle appends first valid candidate", func(t *testing.T) {
		// the selection's exclusion list is an LLM opinion: it cannot veto a
		// calibration requirement, so the excluded-but-safe candidate is used.
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "chest-a", Phase: "work"}},
			Excluded:  []pipeline.ExcludedExercise{{ExerciseID: "back-a", Reason: "targets resting muscle"}},
		}
		gaps := map[string]int{"back": 0}
		got, injected := ensureMuscleCoverage(selection, gaps, candidates, nil, false, nil, nil, nil)
		if len(got.Exercises) != 2 {
			t.Fatalf("got %d exercises, want 2", len(got.Exercises))
		}
		if injected["back"] != "back-a" {
			t.Errorf("injected back = %s, want back-a", injected["back"])
		}
	})

	t.Run("avoid-listed and contraindicated candidates are never injected", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "chest-a", Phase: "work"}},
		}
		gaps := map[string]int{"back": 0}

		// back-a is the only back candidate: on the history avoid list → no injection
		got, injected := ensureMuscleCoverage(selection, gaps, candidates, nil, false, nil, []string{"back-a"}, nil)
		if len(got.Exercises) != 1 || len(injected) != 0 {
			t.Errorf("avoid-listed candidate injected: exercises=%d injected=%v", len(got.Exercises), injected)
		}

		// same with a contraindicated pattern covering the exercise name
		got, injected = ensureMuscleCoverage(selection, gaps, candidates, nil, false, []string{"back a"}, nil, nil)
		if len(got.Exercises) != 1 || len(injected) != 0 {
			t.Errorf("contraindicated candidate injected: exercises=%d injected=%v", len(got.Exercises), injected)
		}
	})

	t.Run("uncovered gap muscle picks first safe candidate over the exclusion list", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Excluded: []pipeline.ExcludedExercise{{ExerciseID: "chest-a", Reason: "targets resting muscle"}},
		}
		gaps := map[string]int{"chest": 0}
		// exclusion does not demote chest-a: first safe candidate wins
		got, injected := ensureMuscleCoverage(selection, gaps, candidates, nil, false, nil, nil, nil)
		if len(got.Exercises) != 1 {
			t.Fatalf("got %d exercises, want 1", len(got.Exercises))
		}
		if got.Exercises[0].ExerciseID != "chest-a" {
			t.Errorf("appended %s, want chest-a", got.Exercises[0].ExerciseID)
		}
		if got.Exercises[0].Phase != "work" {
			t.Errorf("appended phase %s, want work", got.Exercises[0].Phase)
		}
		if injected["chest"] != "chest-a" {
			t.Errorf("injected chest = %s, want chest-a", injected["chest"])
		}
	})

	t.Run("recent candidate is skipped", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "chest-a", Phase: "work"}},
		}
		gaps := map[string]int{"back": 0}
		got, _ := ensureMuscleCoverage(selection, gaps, candidates, []string{"back-a"}, false, nil, nil, nil)
		if len(got.Exercises) != 1 {
			t.Errorf("recent candidate should be skipped, got %d exercises", len(got.Exercises))
		}
	})

	t.Run("explicit program is left untouched", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "chest-a", Phase: "work"}},
		}
		gaps := map[string]int{"back": 0}
		got, injected := ensureMuscleCoverage(selection, gaps, candidates, nil, true, nil, nil, nil)
		if len(got.Exercises) != 1 {
			t.Errorf("got %d exercises, want 1", len(got.Exercises))
		}
		if len(injected) != 0 {
			t.Errorf("got %d injected, want 0", len(injected))
		}
	})
}

func TestEnsureTargetedMuscleCoverage(t *testing.T) {
	candidates := []model.Exercise{
		{ID: "push-up", Muscles: []string{"chest"}},
		{ID: "back-lever", Muscles: []string{"back"}, Patterns: []string{"overhead-hanging"}},
		{ID: "bodyweight-row", Muscles: []string{"back"}},
		{ID: "dead-bug", Muscles: []string{"core"}},
	}
	targeting := pipeline.MuscleTargeting{PrimaryMuscles: []string{"chest", "back", "core"}}

	t.Run("requested primary muscle filtered out gets a substitute", func(t *testing.T) {
		// the selection as the contraindication filter left it: the only
		// back pick was a hanging lever, so back has no exercise left
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		got, injected := ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest", "back", "core"},
			candidates, nil, false, []string{"overhead-hanging"}, nil, 0,
			nil)
		if injected["back"] != "bodyweight-row" {
			t.Fatalf("injected = %v, want back -> bodyweight-row", injected)
		}
		if injected["core"] != "dead-bug" {
			t.Fatalf("injected = %v, want core -> dead-bug", injected)
		}
		last := got.Exercises[len(got.Exercises)-1]
		if last.Phase != "work" {
			t.Errorf("substitute phase = %s, want work", last.Phase)
		}
		if last.Rationale != "deterministic coverage for requested muscle core" {
			t.Errorf("substitute rationale = %q", last.Rationale)
		}
	})

	t.Run("covered requested muscle is left alone", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "push-up", Phase: "work"},
				{ExerciseID: "bodyweight-row", Phase: "work"},
			},
		}
		_, injected := ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest", "back"},
			candidates, nil, false, []string{"overhead-hanging"}, nil, 0,
			nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none", injected)
		}
	})

	t.Run("primary muscle the user did not request is not forced", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		_, injected := ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest"},
			candidates, nil, false, []string{"overhead-hanging"}, nil, 0,
			nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none", injected)
		}
	})

	t.Run("no safe candidate leaves the muscle uncovered", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		_, injected := ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest", "back"},
			candidates, nil, false, []string{"overhead-hanging"}, []string{"bodyweight-row"}, 0,
			nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none", injected)
		}
	})

	t.Run("explicit program and free generation are untouched", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		if _, injected := ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest", "back"},
			candidates, nil, true, []string{"overhead-hanging"}, nil, 0,
			nil); len(injected) != 0 {
			t.Errorf("explicit program injected = %v, want none", injected)
		}
		if _, injected := ensureTargetedMuscleCoverage(
			selection, targeting, nil,
			candidates, nil, false, []string{"overhead-hanging"}, nil, 0,
			nil); len(injected) != 0 {
			t.Errorf("no-request injected = %v, want none", injected)
		}
	})

	t.Run("muscle covered only as secondary needs no substitute", func(t *testing.T) {
		// coverage counts any muscle position, like the trajectory
		// metric: arms is trained secondarily by the push-up, so no
		// arms-primary substitute is injected even though no selected
		// exercise has arms as its primary muscle.
		multi := []model.Exercise{
			{ID: "push-up", Muscles: []string{"chest", "arms"}},
			{ID: "curl", Muscles: []string{"arms"}},
			{ID: "bodyweight-row", Muscles: []string{"back"}},
		}
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		_, injected := ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest", "arms", "back"},
			multi, nil, false, nil, nil, 0,
			nil)
		if len(injected) != 1 || injected["back"] != "bodyweight-row" {
			t.Errorf("injected = %v, want only back -> bodyweight-row", injected)
		}
	})

	t.Run("density band caps injections in targeting order", func(t *testing.T) {
		// selection holds 1 work exercise, band cap 2: room for one
		// injection only, and the first gap in targeting order (back)
		// wins over the later one (core).
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		got, injected := ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest", "back", "core"},
			candidates, nil, false, []string{"overhead-hanging"}, nil, 2,
			nil)
		if len(injected) != 1 || injected["back"] != "bodyweight-row" {
			t.Errorf("injected = %v, want only back -> bodyweight-row", injected)
		}
		if len(got.Exercises) != 2 {
			t.Errorf("got %d exercises, want 2 (selection + 1 injection)", len(got.Exercises))
		}

		// cap at the current work count: no room, no injection.
		_, injected = ensureTargetedMuscleCoverage(
			selection, targeting, []string{"chest", "back", "core"},
			candidates, nil, false, []string{"overhead-hanging"}, nil, 1,
			nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none at a full band", injected)
		}
	})
}

func TestReconcileTargetingForCopy(t *testing.T) {
	t.Run("injected muscle is removed from avoid, others untouched", func(t *testing.T) {
		targeting := pipeline.MuscleTargeting{
			PrimaryMuscles:   []string{"chest"},
			SecondaryMuscles: []string{"arms"},
			AvoidMuscles:     []string{"back", "legs", "glutes"},
		}
		injected := map[string]string{"back": "inverted-row"}
		got := reconcileTargetingForCopy(targeting, injected)
		if len(got.AvoidMuscles) != 2 || got.AvoidMuscles[0] != "legs" || got.AvoidMuscles[1] != "glutes" {
			t.Errorf("avoid = %v, want [legs glutes]", got.AvoidMuscles)
		}
		if len(got.PrimaryMuscles) != 1 || got.PrimaryMuscles[0] != "chest" {
			t.Errorf("primary = %v, want [chest] untouched", got.PrimaryMuscles)
		}
		if len(got.SecondaryMuscles) != 1 || got.SecondaryMuscles[0] != "arms" {
			t.Errorf("secondary = %v, want [arms] untouched", got.SecondaryMuscles)
		}
		// the persisted targeting must keep the original rest decision
		if len(targeting.AvoidMuscles) != 3 {
			t.Errorf("original avoid mutated = %v, want [back legs glutes]", targeting.AvoidMuscles)
		}
	})

	t.Run("no injection leaves targeting untouched", func(t *testing.T) {
		targeting := pipeline.MuscleTargeting{
			AvoidMuscles: []string{"back"},
		}
		got := reconcileTargetingForCopy(targeting, nil)
		if len(got.AvoidMuscles) != 1 || got.AvoidMuscles[0] != "back" {
			t.Errorf("avoid = %v, want [back]", got.AvoidMuscles)
		}
	})

	t.Run("multiple injected muscles are all removed", func(t *testing.T) {
		targeting := pipeline.MuscleTargeting{
			AvoidMuscles: []string{"back", "legs", "core"},
		}
		injected := map[string]string{"back": "inverted-row", "core": "bicycle-crunch"}
		got := reconcileTargetingForCopy(targeting, injected)
		if len(got.AvoidMuscles) != 1 || got.AvoidMuscles[0] != "legs" {
			t.Errorf("avoid = %v, want [legs]", got.AvoidMuscles)
		}
	})

	t.Run("empty avoid stays empty", func(t *testing.T) {
		targeting := pipeline.MuscleTargeting{}
		got := reconcileTargetingForCopy(targeting, map[string]string{"back": "inverted-row"})
		if len(got.AvoidMuscles) != 0 {
			t.Errorf("avoid = %v, want empty", got.AvoidMuscles)
		}
	})
}

func TestSortedCalibrationCoverage(t *testing.T) {
	t.Run("empty injection yields no coverage", func(t *testing.T) {
		if got := sortedCalibrationCoverage(nil); len(got) != 0 {
			t.Errorf("got %v, want empty", got)
		}
		if got := sortedCalibrationCoverage(map[string]string{}); len(got) != 0 {
			t.Errorf("got %v, want empty", got)
		}
	})

	t.Run("coverage is ordered by muscle deterministically", func(t *testing.T) {
		injected := map[string]string{
			"legs": "air-squat",
			"back": "inverted-row",
			"core": "bicycle-crunch",
		}
		got := sortedCalibrationCoverage(injected)
		want := []pipeline.CalibrationCoverage{
			{Muscle: "back", ExerciseID: "inverted-row"},
			{Muscle: "core", ExerciseID: "bicycle-crunch"},
			{Muscle: "legs", ExerciseID: "air-squat"},
		}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
		// repeated calls must agree: map iteration order must not leak
		for range 5 {
			again := sortedCalibrationCoverage(injected)
			for i := range want {
				if again[i] != want[i] {
					t.Fatalf("non-deterministic order: got %v, want %v", again, want)
				}
			}
		}
	})
}

func TestEnforceMuscleCoverage(t *testing.T) {
	byID := map[string]model.Exercise{
		"chest-a": {ID: "chest-a", Muscles: []string{"chest"}},
		"chest-b": {ID: "chest-b", Muscles: []string{"chest"}},
		"back-a":  {ID: "back-a", Muscles: []string{"back"}},
		"legs-a":  {ID: "legs-a", Muscles: []string{"legs"}},
	}
	modes := map[string]string{"legs-a": "duration"}

	workRoutine := func(ids ...string) pipeline.ProgrammedRoutine {
		r := pipeline.ProgrammedRoutine{Type: "work"}
		for _, id := range ids {
			r.Blocks = append(r.Blocks, pipeline.ProgrammedBlock{
				Activities: []pipeline.ProgrammedActivity{{ExerciseID: id, Reps: 10}},
				Repeats:    1,
			})
		}
		return r
	}

	t.Run("no injected muscles leaves program untouched", func(t *testing.T) {
		load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{workRoutine("chest-a")}}
		got := enforceMuscleCoverage(load, map[string]string{}, byID, modes)
		if len(got.Routines[0].Blocks) != 1 {
			t.Errorf("got %d blocks, want 1", len(got.Routines[0].Blocks))
		}
	})

	t.Run("dropped injected muscle is appended as work block", func(t *testing.T) {
		load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{workRoutine("chest-a")}}
		injected := map[string]string{"legs": "legs-a"}
		got := enforceMuscleCoverage(load, injected, byID, modes)
		blocks := got.Routines[0].Blocks
		if len(blocks) != 2 {
			t.Fatalf("got %d blocks, want 2", len(blocks))
		}
		last := blocks[1].Activities[0]
		if last.ExerciseID != "legs-a" {
			t.Errorf("appended %s, want legs-a", last.ExerciseID)
		}
		// duration-mode exercise gets a duration default, not reps
		if last.Duration != 60 || last.Reps != 0 {
			t.Errorf("got reps=%d duration=%d, want reps=0 duration=60", last.Reps, last.Duration)
		}
	})

	t.Run("muscle programmed with another exercise is left alone", func(t *testing.T) {
		load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{workRoutine("chest-b")}}
		injected := map[string]string{"chest": "chest-a"}
		got := enforceMuscleCoverage(load, injected, byID, modes)
		if len(got.Routines[0].Blocks) != 1 {
			t.Errorf("got %d blocks, want 1 (chest already covered by chest-b)", len(got.Routines[0].Blocks))
		}
	})

	t.Run("warmup-only activity does not count as coverage", func(t *testing.T) {
		load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{
				{Activities: []pipeline.ProgrammedActivity{{ExerciseID: "legs-a"}}},
			}},
			workRoutine("chest-a"),
		}}
		injected := map[string]string{"legs": "legs-a"}
		got := enforceMuscleCoverage(load, injected, byID, modes)
		var workBlocks int
		for _, r := range got.Routines {
			if r.Type == "work" {
				workBlocks += len(r.Blocks)
			}
		}
		if workBlocks != 2 {
			t.Errorf("got %d work blocks, want 2 (legs enforced as work)", workBlocks)
		}
	})

	t.Run("reps-mode exercise gets reps default", func(t *testing.T) {
		load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{workRoutine("chest-a")}}
		injected := map[string]string{"back": "back-a"}
		got := enforceMuscleCoverage(load, injected, byID, map[string]string{})
		last := got.Routines[0].Blocks[1].Activities[0]
		if last.Reps != 10 || last.Duration != 0 {
			t.Errorf("got reps=%d duration=%d, want reps=10 duration=0", last.Reps, last.Duration)
		}
	})
}

func TestUncoveredPrimaryMuscles(t *testing.T) {
	workByID := map[string]model.Exercise{
		"inverted-row": {ID: "inverted-row", Muscles: []string{"back", "arms"}},
		"push-up":      {ID: "push-up", Muscles: []string{"chest", "triceps"}},
		"dead-bug":     {ID: "dead-bug", Muscles: []string{"core"}},
	}
	loadWith := func(routineType string, ids ...string) pipeline.LoadProgramming {
		var acts []pipeline.ProgrammedActivity
		for _, id := range ids {
			acts = append(acts, pipeline.ProgrammedActivity{ExerciseID: id, Reps: 10})
		}
		return pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
			Type:   routineType,
			Blocks: []pipeline.ProgrammedBlock{{Activities: acts}},
		}}}
	}
	targeting := pipeline.MuscleTargeting{PrimaryMuscles: []string{"back", "core", "chest"}}

	t.Run("muscle without a work activity is uncovered", func(t *testing.T) {
		got := uncoveredPrimaryMuscles(targeting, loadWith("work", "inverted-row", "push-up"), workByID)
		if !equalStrings(got, []string{"core"}) {
			t.Errorf("uncovered = %v, want [core]", got)
		}
	})

	t.Run("all covered returns nil", func(t *testing.T) {
		got := uncoveredPrimaryMuscles(targeting, loadWith("work", "inverted-row", "push-up", "dead-bug"), workByID)
		if len(got) != 0 {
			t.Errorf("uncovered = %v, want none", got)
		}
	})

	t.Run("non-work routines do not cover", func(t *testing.T) {
		got := uncoveredPrimaryMuscles(targeting, loadWith("warmup", "dead-bug"), workByID)
		if !equalStrings(got, []string{"back", "core", "chest"}) {
			t.Errorf("uncovered = %v, want [back core chest]", got)
		}
	})

	t.Run("unknown exercises do not cover", func(t *testing.T) {
		got := uncoveredPrimaryMuscles(targeting, loadWith("work", "mystery-move"), workByID)
		if !equalStrings(got, []string{"back", "core", "chest"}) {
			t.Errorf("uncovered = %v, want [back core chest]", got)
		}
	})
}

func TestEnsureJevPrimaryCoverage(t *testing.T) {
	// the real-catalog M1 shape: biceps-pull-up reads as back work by
	// name, but the catalog files it under arms, so back is trained
	// only secondarily; the 15-minute shape: the selection is already
	// at the density-band cap, so the fix must swap, not append.
	candidates := []model.Exercise{
		{ID: "pull-up", Muscles: []string{"back", "arms"}, Patterns: []string{"spinal-loading"}},
		{ID: "inverted-row", Muscles: []string{"back", "arms"}, Patterns: []string{"spinal-loading"}},
		{ID: "push-up", Muscles: []string{"chest", "arms"}},
		{ID: "air-squat", Muscles: []string{"legs", "glutes"}},
		{ID: "barbell-deadlift", Muscles: []string{"back", "glutes", "legs"}, Patterns: []string{"spinal-loading"}},
		{ID: "barbell-standing-overhead-press", Muscles: []string{"shoulders"}},
		{ID: "bicycle-crunch", Muscles: []string{"core"}},
		{ID: "biceps-pull-up", Muscles: []string{"arms", "back", "shoulders"}},
	}
	workIDs := func(selection pipeline.ExerciseSelection) []string {
		var ids []string
		for _, s := range selection.Exercises {
			if s.Phase == "work" {
				ids = append(ids, s.ExerciseID)
			}
		}
		return ids
	}
	primaryOf := func(selection pipeline.ExerciseSelection, byID map[string]model.Exercise, muscle string) bool {
		for _, s := range selection.Exercises {
			if s.Phase != "work" {
				continue
			}
			if ex, ok := byID[s.ExerciseID]; ok && len(ex.Muscles) > 0 && ex.Muscles[0] == muscle {
				return true
			}
		}
		return false
	}
	byID := map[string]model.Exercise{}
	for _, ex := range candidates {
		byID[ex.ID] = ex
	}

	t.Run("no primaries leaves selection untouched", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		got, injected := ensureJevPrimaryCoverage(selection, map[string]float64{"chest": 1.4}, candidates, nil, false, nil, nil, 0, nil, nil)
		if len(got.Exercises) != 1 || len(injected) != 0 {
			t.Errorf("exercises=%d injected=%v, want untouched", len(got.Exercises), injected)
		}
	})

	t.Run("primary already covered is left alone", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "pull-up", Phase: "work"}},
		}
		_, injected := ensureJevPrimaryCoverage(selection, map[string]float64{"back": 1.9}, candidates, nil, false, nil, nil, 0, nil, nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none", injected)
		}
	})

	t.Run("secondary-only primary appends within the band", func(t *testing.T) {
		// biceps-pull-up trains back only secondarily: back is a Jev
		// primary (1.56) with no primary exercise.
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "biceps-pull-up", Phase: "work"},
				{ExerciseID: "push-up", Phase: "work"},
				{ExerciseID: "bicycle-crunch", Phase: "work"},
			},
		}
		got, injected := ensureJevPrimaryCoverage(selection,
			map[string]float64{"back": 1.56, "chest": 1.45, "core": 1.63},
			candidates, nil, false, nil, nil, 7, nil, nil)
		if injected["back"] != "pull-up" {
			t.Fatalf("injected = %v, want back -> pull-up", injected)
		}
		if !primaryOf(got, byID, "back") {
			t.Errorf("work primaries lost back: %v", workIDs(got))
		}
		if len(workIDs(got)) != 4 {
			t.Errorf("work exercises = %v, want 4 (selection + 1 append)", workIDs(got))
		}
		if got.Exercises[len(got.Exercises)-1].Rationale != "deterministic primary coverage for back" {
			t.Errorf("appended rationale = %q", got.Exercises[len(got.Exercises)-1].Rationale)
		}
	})

	t.Run("at the band cap the fix swaps instead of appending", func(t *testing.T) {
		// the 15-minute shape: 5 work exercises at cap 5, legs a Jev
		// primary (1.55) trained only secondarily by the deadlift.
		// pull-up is the first swappable exercise: back stays covered
		// by the deadlift, arms by the push-up, so air-squat takes
		// its slot and legs gains a primary exercise.
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "pull-up", Phase: "work"},
				{ExerciseID: "push-up", Phase: "work"},
				{ExerciseID: "barbell-deadlift", Phase: "work"},
				{ExerciseID: "barbell-standing-overhead-press", Phase: "work"},
				{ExerciseID: "bicycle-crunch", Phase: "work"},
			},
		}
		got, injected := ensureJevPrimaryCoverage(selection,
			map[string]float64{"chest": 1.63, "legs": 1.55},
			candidates, nil, false, nil, nil, 5, nil, nil)
		if injected["legs"] != "air-squat" {
			t.Fatalf("injected = %v, want legs -> air-squat", injected)
		}
		if ids := workIDs(got); len(ids) != 5 || ids[0] != "air-squat" {
			t.Errorf("work exercises = %v, want 5 with air-squat in pull-up's slot", ids)
		}
		if !primaryOf(got, byID, "legs") {
			t.Errorf("work primaries lost legs: %v", workIDs(got))
		}
		// any-position coverage is preserved: back (deadlift), arms
		// (push-up), glutes (deadlift, air-squat) all stay trained.
		for _, muscle := range []string{"back", "arms", "glutes", "chest", "shoulders", "core", "legs"} {
			covered := false
			for _, id := range workIDs(got) {
				for _, m := range byID[id].Muscles {
					if m == muscle {
						covered = true
					}
				}
			}
			if !covered {
				t.Errorf("muscle %s lost all coverage after the swap", muscle)
			}
		}
	})

	t.Run("swap never drops a Jev primary or any-position coverage", func(t *testing.T) {
		// legs is the only missing primary, but every work exercise
		// is the sole cover of its own muscles: no swap is safe, so
		// legs stays unserved rather than breaking coverage.
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "pull-up", Phase: "work"},
				{ExerciseID: "push-up", Phase: "work"},
			},
		}
		_, injected := ensureJevPrimaryCoverage(selection,
			map[string]float64{"back": 1.8, "chest": 1.7, "legs": 1.55},
			candidates, nil, false, nil, nil, 2, nil, nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none: no safe swap exists", injected)
		}
	})

	t.Run("highest score wins when room runs out", func(t *testing.T) {
		// two missing primaries, room for one append: back (1.9)
		// outranks legs (1.55).
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		_, injected := ensureJevPrimaryCoverage(selection,
			map[string]float64{"legs": 1.55, "back": 1.9},
			candidates, nil, false, nil, nil, 2, nil, nil)
		if len(injected) != 1 || injected["back"] != "pull-up" {
			t.Errorf("injected = %v, want only back -> pull-up", injected)
		}
	})

	t.Run("avoid-listed, recent and contraindicated candidates are never used", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		scores := map[string]float64{"back": 1.9}
		// pull-up is the first back candidate; inverted-row the second.
		// avoid-listing pull-up must fall through to inverted-row.
		_, injected := ensureJevPrimaryCoverage(selection, scores, candidates, nil, false, nil, []string{"pull-up"}, 0, nil, nil)
		if injected["back"] != "inverted-row" {
			t.Errorf("injected = %v, want back -> inverted-row", injected)
		}
		// all three back candidates avoided: no injection.
		_, injected = ensureJevPrimaryCoverage(selection, scores, candidates, nil, false, nil, []string{"pull-up", "inverted-row", "barbell-deadlift"}, 0, nil, nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none", injected)
		}
		// all three back candidates recent: no injection.
		_, injected = ensureJevPrimaryCoverage(selection, scores, candidates, []string{"pull-up", "inverted-row", "barbell-deadlift"}, false, nil, nil, 0, nil, nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none", injected)
		}
		// all three back candidates contraindicated: no injection.
		_, injected = ensureJevPrimaryCoverage(selection, scores, candidates, nil, false, []string{"spinal-loading"}, nil, 0, nil, nil)
		if len(injected) != 0 {
			t.Errorf("injected = %v, want none", injected)
		}
	})

	t.Run("explicit program is left untouched", func(t *testing.T) {
		selection := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		got, injected := ensureJevPrimaryCoverage(selection,
			map[string]float64{"back": 1.9}, candidates, nil, true, nil, nil, 0, nil, nil)
		if len(got.Exercises) != 1 || len(injected) != 0 {
			t.Errorf("exercises=%d injected=%v, want untouched", len(got.Exercises), injected)
		}
	})
}

func TestReconcileSelectionForCopy(t *testing.T) {
	byID := map[string]model.Exercise{
		"pull-up":          {ID: "pull-up", Muscles: []string{"back", "arms"}},
		"inverted-row":     {ID: "inverted-row", Muscles: []string{"back", "arms"}},
		"barbell-deadlift": {ID: "barbell-deadlift", Muscles: []string{"back", "glutes", "legs"}},
		"air-squat":        {ID: "air-squat", Muscles: []string{"legs", "glutes"}},
		"active-hang":      {ID: "active-hang", Muscles: []string{"shoulders", "back"}},
		"push-up":          {ID: "push-up", Muscles: []string{"chest", "arms"}},
	}
	// the calibration scenario: back is injected as pull-up, but the
	// selection excluded the back movements with a stale rest claim.
	selection := pipeline.ExerciseSelection{
		Exercises: []pipeline.SelectedExercise{
			{ExerciseID: "push-up", Phase: "work"},
			{ExerciseID: "pull-up", Phase: "work", Rationale: "deterministic calibration coverage for back"},
		},
		Excluded: []pipeline.ExcludedExercise{
			{ExerciseID: "pull-up", Reason: "Back muscles must rest."},
			{ExerciseID: "inverted-row", Reason: "Back muscles must rest."},
			{ExerciseID: "barbell-deadlift", Reason: "Back and legs must rest."},
			{ExerciseID: "active-hang", Reason: "Uses back, which is resting."},
			{ExerciseID: "air-squat", Reason: "Leg muscles must rest."},
		},
	}
	injected := map[string]string{"back": "pull-up"}

	t.Run("injected exercise and stale rest claims are dropped, true rests kept", func(t *testing.T) {
		// active-hang is shoulders-primary but trains back
		// secondarily: the any-position rule must drop it too, or the
		// copy quotes its rest reason verbatim.
		got := reconcileSelectionForCopy(selection, injected, byID)
		if len(got.Excluded) != 1 || got.Excluded[0].ExerciseID != "air-squat" {
			t.Errorf("excluded = %v, want only [air-squat]", got.Excluded)
		}
		// the persisted selection is untouched: reconciliation is
		// copy-facing only.
		if len(selection.Excluded) != 5 {
			t.Errorf("original excluded = %d, want 5", len(selection.Excluded))
		}
	})

	t.Run("no injection leaves exclusions untouched", func(t *testing.T) {
		// pull-up is not selected here, so no rule fires: all five
		// exclusions stay, stale rest claim included.
		sel := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "push-up", Phase: "work"},
			},
			Excluded: selection.Excluded,
		}
		got := reconcileSelectionForCopy(sel, nil, byID)
		if len(got.Excluded) != 5 {
			t.Errorf("excluded = %d, want 5", len(got.Excluded))
		}
	})

	t.Run("unknown exercise keeps its exclusion", func(t *testing.T) {
		sel := pipeline.ExerciseSelection{
			Excluded: []pipeline.ExcludedExercise{{ExerciseID: "mystery-move", Reason: "Back muscles must rest."}},
		}
		got := reconcileSelectionForCopy(sel, injected, byID)
		if len(got.Excluded) != 1 {
			t.Errorf("excluded = %v, want the unknown exercise kept", got.Excluded)
		}
	})

	t.Run("no exclusions returns the selection as-is", func(t *testing.T) {
		sel := pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{{ExerciseID: "push-up", Phase: "work"}},
		}
		if got := reconcileSelectionForCopy(sel, injected, byID); len(got.Exercises) != 1 {
			t.Errorf("exercises = %d, want 1", len(got.Exercises))
		}
	})
}

// TestFilterSelectionToLoadForCopy pins cycle 041 copy truth:
// the copy-facing selection names only exercises the final
// program carries, so a selected-but-dropped movement never
// narrates as present.
func TestFilterSelectionToLoadForCopy(t *testing.T) {
	selection := pipeline.ExerciseSelection{
		Exercises: []pipeline.SelectedExercise{
			{ExerciseID: "push-up", Phase: "work"},
			{ExerciseID: "pull-up", Phase: "work"},
			{ExerciseID: "air-squat", Phase: "warmup"},
		},
	}
	load := pipeline.LoadProgramming{
		Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{
				{Repeats: 3, Activities: []pipeline.ProgrammedActivity{
					{ExerciseID: "push-up"},
				}},
			}},
			{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{
				{Repeats: 1, Activities: []pipeline.ProgrammedActivity{
					{ExerciseID: "air-squat"},
				}},
			}},
		},
	}
	got := filterSelectionToLoadForCopy(selection, load)
	if len(got.Exercises) != 2 ||
		got.Exercises[0].ExerciseID != "push-up" ||
		got.Exercises[1].ExerciseID != "air-squat" {
		t.Errorf("exercises = %v, want push-up and air-squat", got.Exercises)
	}
	if len(selection.Exercises) != 3 {
		t.Errorf("original exercises = %d, want 3 untouched", len(selection.Exercises))
	}
}
