package llm

import (
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func mechExercise(id, primary, pattern, mechanic string, secondary ...string) model.Exercise {
	return model.Exercise{
		ID:               id,
		Name:             id,
		Muscles:          append([]string{primary}, secondary...),
		PrimaryMuscles:   []string{primary},
		SecondaryMuscles: secondary,
		MovementPattern:  []string{pattern},
		Mechanic:         mechanic,
		Force:            "push",
		Mode:             "reps",
	}
}

func TestPricedSlotBudget(t *testing.T) {
	// paces are the slot_pace values the methodology records
	// declare in knowledge: strength 2.6, circuit 0.85, and a
	// zero pace is neutral. Cycle 036: a straight-set exercise
	// costs its sets, so 30 minutes of strength buys four work
	// exercises, not eight.
	cases := []struct {
		duration   int
		pace       float64
		wantCount  int
		wantMargin int
	}{
		{0, 0.85, 0, 0},
		{10, 0.85, 3, 4},
		{15, 0.85, 4, 4},
		{20, 2.6, 4, 4},
		{20, 0.85, 6, 4},
		{20, 0, 5, 4},
		{25, 0, 7, 4},
		{30, 2.6, 4, 4},
		{45, 2.6, 5, 2},
		{60, 0.85, 8, 2},
	}
	for _, tc := range cases {
		budget := pricedSlotBudget(tc.duration, tc.pace)
		if budget.count() != tc.wantCount || budget.Margin != tc.wantMargin {
			t.Errorf("pricedSlotBudget(%d, %v) = %d slots margin %d, want %d/%d",
				tc.duration, tc.pace, budget.count(), budget.Margin, tc.wantCount, tc.wantMargin)
		}
	}
	// prices decrease by position and the core slot is cheapest.
	budget := pricedSlotBudget(20, 0.85)
	for i := 1; i < len(budget.Slots); i++ {
		if budget.Slots[i] > budget.Slots[i-1] {
			t.Errorf("slot prices not decreasing: %v", budget.Slots)
		}
	}
	if text := budget.describe(20); !strings.Contains(text, "6 priced work slots") {
		t.Errorf("describe = %q", text)
	}
	if text := (slotBudget{}).describe(20); text != "" {
		t.Errorf("empty describe = %q", text)
	}
}

func TestSoftThresholdGroups(t *testing.T) {
	cases := []struct {
		duration int
		targeted bool
		want     int
	}{
		{15, false, 5},
		{20, false, 5},
		{25, false, 6},
		{40, false, 6},
		{45, false, 0},
		{60, false, 0},
		{20, true, 0},
		{0, false, 0},
	}
	for _, tc := range cases {
		if got := softThresholdGroups(tc.duration, tc.targeted); got != tc.want {
			t.Errorf("softThresholdGroups(%d, %v) = %d, want %d", tc.duration, tc.targeted, got, tc.want)
		}
	}
}

func TestTargetingFallback(t *testing.T) {
	// user muscles outrank the scores.
	primaries, rule := targetingFallback([]string{"chest"}, map[string]float64{"legs": 1.4})
	if rule != "user-muscles" || len(primaries) != 1 || primaries[0] != "chest" {
		t.Errorf("user fallback = %v %q", primaries, rule)
	}
	// top score plus everything within 0.15, in score order.
	primaries, rule = targetingFallback(nil, map[string]float64{
		"legs": 1.44, "back": 1.36, "chest": 1.20, "core": 0.70,
	})
	if rule != "top-score-within-0.15" || len(primaries) != 2 ||
		primaries[0] != "legs" || primaries[1] != "back" {
		t.Errorf("top-score fallback = %v %q", primaries, rule)
	}
	if primaries, rule := targetingFallback(nil, nil); primaries != nil || rule != "" {
		t.Errorf("empty fallback = %v %q", primaries, rule)
	}
}

func TestPlanReservationOrder(t *testing.T) {
	plan := planReservation(reservationInput{
		targeting: pipeline.MuscleTargeting{
			PrimaryMuscles: []string{"legs", "chest"},
			AvoidMuscles:   []string{"shoulders"},
			Scores:         map[string]float64{"legs": 1.8, "chest": 1.6, "back": 1.2, "core": 1.1, "glutes": 1.0, "arms": 0.9},
		},
		userMuscles:     []string{"chest"},
		calibrationGaps: map[string]int{"arms": 0},
		durationMinutes: 20,
		slotCount:       6,
	})
	var reasons []string
	for _, slot := range plan {
		reasons = append(reasons, slot.Reason+":"+slot.Muscle)
	}
	joined := strings.Join(reasons, " ")
	for _, want := range []string{"jev-primary:legs", "jev-primary:chest", "calibration:arms", "coverage:back", "pattern:"} {
		if !strings.Contains(joined, want) {
			t.Errorf("plan %q missing %q", joined, want)
		}
	}
	if strings.Contains(joined, "shoulders") {
		t.Errorf("plan books a resting muscle: %q", joined)
	}
	// threshold 5 groups booked before pattern slots.
	muscleSlots := 0
	for _, slot := range plan {
		if slot.Muscle != "" {
			muscleSlots++
		}
	}
	if muscleSlots < 5 {
		t.Errorf("booked %d muscle slots, want >= 5 (soft threshold)", muscleSlots)
	}
}

func TestPlanReservationTargetedAndMAV(t *testing.T) {
	// targeted work: no coverage booking, no pattern slots.
	plan := planReservation(reservationInput{
		targeting:       pipeline.MuscleTargeting{PrimaryMuscles: []string{"chest"}},
		userMuscles:     []string{"chest"},
		durationMinutes: 20,
		targeted:        true,
	})
	if len(plan) != 1 || plan[0].Muscle != "chest" {
		t.Errorf("targeted plan = %+v", plan)
	}
	// a group at its weekly MAV cap gets no coverage slot.
	plan = planReservation(reservationInput{
		targeting: pipeline.MuscleTargeting{
			Scores: map[string]float64{"back": 1.4, "legs": 1.3, "core": 1.2, "arms": 1.1, "glutes": 1.0, "chest": 0.9, "shoulders": 0.8},
		},
		durationMinutes: 20,
		weeklySeries:    map[string]float64{"back": 22.5},
	})
	for _, slot := range plan {
		if slot.Muscle == "back" && slot.Reason == "coverage" {
			t.Errorf("coverage booked above MAV cap: %+v", plan)
		}
	}
}

func TestApplyReservationFillsAndReports(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("push-up", "chest", "Push", "compound", "arms"),
		mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
		mechExercise("crunch", "core", "Core", "isolation"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
	}}
	plan := []pipeline.ReservationRecord{
		{Muscle: "chest", Reason: "jev-primary"},
		{Muscle: "legs", Reason: "jev-primary"},
		{Muscle: "shoulders", Reason: "coverage"},
		{Reason: "pattern"},
		{Reason: "pattern"},
		{Reason: "pattern"},
	}
	got, records, injected := applyReservation(selection, plan, pool, nil, nil, nil, 6, 0, nil, nil)
	if injected["legs"] != "air-squat" {
		t.Errorf("injected = %v", injected)
	}
	byMuscle := map[string]pipeline.ReservationRecord{}
	patternFilled := 0
	for _, record := range records {
		byMuscle[record.Muscle] = record
		if record.Reason == "pattern" && record.Filled {
			patternFilled++
		}
	}
	if !byMuscle["chest"].Filled || byMuscle["chest"].Note == "" {
		t.Errorf("chest record = %+v", byMuscle["chest"])
	}
	if byMuscle["shoulders"].Filled || byMuscle["shoulders"].Note == "" {
		t.Errorf("unfillable slot must be reported, got %+v", byMuscle["shoulders"])
	}
	if patternFilled != 3 {
		t.Errorf("pattern slots filled = %d, want 3 (records %+v)", patternFilled, records)
	}
	work := 0
	for _, s := range got.Exercises {
		if s.Phase == "work" {
			work++
		}
	}
	if work > 6 {
		t.Errorf("work count %d exceeds slot budget", work)
	}
}

func TestApplyReservationSwapAtCap(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("push-up", "chest", "Push", "compound", "arms"),
		mechExercise("dip", "arms", "Push", "compound", "chest"),
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "dip", Phase: "work"},
	}}
	plan := []pipeline.ReservationRecord{{Muscle: "legs", Reason: "jev-primary"}}
	got, records, _ := applyReservation(selection, plan, pool, nil, nil, nil, 2, 0, nil, nil)
	if !records[0].Filled || records[0].ExerciseID != "air-squat" {
		t.Fatalf("swap fill = %+v", records)
	}
	if len(got.Exercises) != 2 {
		t.Errorf("swap grew the selection: %+v", got.Exercises)
	}
}

func TestCompensateConstraintsSubstitute(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("cable-fly", "chest", "Isolation", "isolation"),
		mechExercise("push-up", "chest", "Push", "compound", "arms"),
		mechExercise("band-fly", "chest", "Isolation", "isolation"),
		mechExercise("pull-up", "back", "Pull", "compound", "arms"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "pull-up", Phase: "work"},
	}}
	removed := []model.Exercise{pool[0]}
	got, records, injected := compensateConstraints(selection, removed,
		pipeline.MuscleTargeting{Scores: map[string]float64{"chest": 1.6}},
		pool, nil, nil, nil, 6, nil, nil)
	if len(records) != 1 || records[0].Kind != "substitute" || records[0].ExerciseID != "band-fly" {
		t.Fatalf("compensation = %+v, want exact-pattern substitute band-fly", records)
	}
	if injected["chest"] != "band-fly" || len(got.Exercises) != 2 {
		t.Errorf("injected %v selection %+v", injected, got.Exercises)
	}
}

func TestCompensateConstraintsReallocation(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("bench", "chest", "Push", "compound"),
		mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
		mechExercise("crunch", "core", "Core", "isolation"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "pull-up", Phase: "work"},
	}}
	removed := []model.Exercise{pool[0]}
	targeting := pipeline.MuscleTargeting{
		AvoidMuscles: []string{"chest"},
		Scores:       map[string]float64{"legs": 1.4, "core": 1.2, "back": 1.0},
	}
	_, records, _ := compensateConstraints(selection, removed, targeting, pool, nil, nil, nil, 6, nil, nil)
	if len(records) != 1 || records[0].Kind != "reallocation" || records[0].Muscle != "legs" {
		t.Fatalf("reallocation = %+v, want legs (top surviving score)", records)
	}
}

func TestCleanupSelectionAndLoad(t *testing.T) {
	pool := []model.Exercise{mechExercise("squat", "legs", "Squat", "compound")}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "squat", Phase: "work"},
		{ExerciseID: "squat", Phase: "work"},
		{ExerciseID: "invented", Phase: "work"},
	}}
	got, notes := cleanupSelection(selection, pool, nil, nil)
	if len(got.Exercises) != 1 || len(notes) != 2 {
		t.Errorf("cleanup selection = %+v notes %v", got.Exercises, notes)
	}

	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "squat", Reps: 8},
				{ExerciseID: "squat", Reps: 8},
				{ExerciseID: "invented", Reps: 8},
				{ExerciseID: "squat"},
			}},
		}},
	}}
	cleaned, notes, usable := cleanupLoad(load, got, pool)
	if usable != 1 || len(notes) != 3 {
		t.Errorf("cleanup load usable=%d notes=%v", usable, notes)
	}
	if len(cleaned.Routines) != 1 || len(cleaned.Routines[0].Blocks[0].Activities) != 1 {
		t.Errorf("cleaned load = %+v", cleaned)
	}
	// zero usable is the loud-failure signal.
	_, _, usable = cleanupLoad(pipeline.LoadProgramming{}, got, pool)
	if usable != 0 {
		t.Errorf("empty load usable = %d", usable)
	}
}

// TestLoadKeepsSelection is the M2 regression shape: a selection of
// N work exercises whose load programming keeps all N must survive
// the deterministic post-load pipeline at N (the 7→2 collapse of
// 14/12 must not return through cleanup or deload).
func TestLoadKeepsSelection(t *testing.T) {
	var pool []model.Exercise
	var activities []pipeline.ProgrammedActivity
	for i := 0; i < 7; i++ {
		id := string(rune('a'+i)) + "-exercise"
		pool = append(pool, mechExercise(id, "legs", "Squat", "compound"))
		activities = append(activities, pipeline.ProgrammedActivity{ExerciseID: id, Reps: 8, WeightKg: 40})
	}
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{{Repeats: 3, Activities: activities}}},
	}}
	load, _ = applyDeload(load, map[string]bool{"a-exercise": true})
	var selected []pipeline.SelectedExercise
	for _, ex := range pool {
		selected = append(selected, pipeline.SelectedExercise{ExerciseID: ex.ID, Phase: "work"})
	}
	cleaned, notes, usable := cleanupLoad(load, pipeline.ExerciseSelection{Exercises: selected}, pool)
	if usable != 7 || len(notes) != 0 {
		t.Errorf("post-load pipeline dropped exercises: usable=%d notes=%v", usable, notes)
	}
	if len(cleaned.Routines[0].Blocks[0].Activities) != 7 {
		t.Errorf("activities = %d, want 7", len(cleaned.Routines[0].Blocks[0].Activities))
	}
}

// TestCleanupLoadPhaseIntegrity is the cycle 042 regression: a
// mobility exercise selected for cooldown and re-emitted by the
// load node inside a work pair is removed, the same exercise in
// cooldown stands, and mobility-pool work stands.
func TestCleanupLoadPhaseIntegrity(t *testing.T) {
	work := []model.Exercise{mechExercise("pull-up", "back", "Pull", "compound")}
	stretch := mechExercise("stretch-a", "back", "Stretch", "isolation")
	stretch.IsMobility = true
	cooldown := []model.Exercise{stretch}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "pull-up", Phase: "work"},
		{ExerciseID: "stretch-a", Phase: "cooldown"},
	}}
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 2, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "pull-up", Reps: 7},
				{ExerciseID: "stretch-a", Reps: 18},
			}},
		}},
		{Type: "cooldown", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "stretch-a", Duration: 30},
			}},
		}},
	}}
	cleaned, notes, usable := cleanupLoad(load, selection, work, cooldown)
	if usable != 1 || len(notes) != 1 {
		t.Fatalf("usable=%d notes=%v, want 1 and one removal", usable, notes)
	}
	if len(cleaned.Routines) != 2 ||
		len(cleaned.Routines[0].Blocks[0].Activities) != 1 ||
		cleaned.Routines[0].Blocks[0].Activities[0].ExerciseID != "pull-up" ||
		len(cleaned.Routines[1].Blocks[0].Activities) != 1 {
		t.Errorf("cleaned load = %+v", cleaned)
	}
	// mobility methodology: the selection placed it in work.
	mobility := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "stretch-a", Duration: 30},
			}},
		}},
	}}
	mobilitySelection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "stretch-a", Phase: "work"},
	}}
	if _, notes, usable := cleanupLoad(mobility, mobilitySelection, cooldown); usable != 1 || len(notes) != 0 {
		t.Errorf("mobility work usable=%d notes=%v, want kept", usable, notes)
	}
}

func TestDeloadSignalAndApply(t *testing.T) {
	if deloadSignal([]performedLoad{{weight: 60, reps: 8}}) {
		t.Error("one session must not deload")
	}
	if !deloadSignal([]performedLoad{{weight: 60, reps: 8}, {weight: 60, reps: 8}}) {
		t.Error("two equal sessions must deload")
	}
	if deloadSignal([]performedLoad{{weight: 62.5, reps: 8}, {weight: 60, reps: 8}}) {
		t.Error("progression must not deload")
	}
	if !deloadSignal([]performedLoad{{reps: 10}, {reps: 12}}) {
		t.Error("bodyweight regression must deload")
	}

	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 4, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "bench", Reps: 8, WeightKg: 60},
			}},
			{Repeats: 3, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "row", Reps: 10, WeightKg: 40},
			}},
		}},
	}}
	got, notes := applyDeload(load, map[string]bool{"bench": true})
	bench := got.Routines[0].Blocks[0]
	if bench.Repeats != 2 || bench.Activities[0].WeightKg != 54 {
		t.Errorf("deloaded bench = %+v, want repeats 2 weight 54", bench)
	}
	row := got.Routines[0].Blocks[1]
	if row.Repeats != 3 || row.Activities[0].WeightKg != 40 {
		t.Errorf("non-deloaded row changed: %+v", row)
	}
	if len(notes) != 1 {
		t.Errorf("deload notes = %v", notes)
	}
}

func TestWeeklyFractionalSeries(t *testing.T) {
	pool := []model.Exercise{mechExercise("bench", "chest", "Push", "compound", "arms")}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	trainings := []model.Training{
		{CreatedAt: now.AddDate(0, 0, -1), Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Repeats: 4, Activities: []model.Activity{{ExerciseID: "bench"}}},
			}},
		}},
		{CreatedAt: now.AddDate(0, 0, -10), Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Repeats: 4, Activities: []model.Activity{{ExerciseID: "bench"}}},
			}},
		}},
	}
	series := weeklyFractionalSeries(trainings, pool, nil, now)
	if series["chest"] != 4 || series["arms"] != 2 {
		t.Errorf("weekly series = %v, want chest 4 arms 2", series)
	}
}

func TestRemovedWorkExercises(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("bench", "chest", "Push", "compound"),
		mechExercise("row", "back", "Pull", "compound"),
	}
	before := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "bench", Phase: "work"},
		{ExerciseID: "row", Phase: "work"},
	}}
	after := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "row", Phase: "work"},
	}}
	removed := removedWorkExercises(before, after, pool)
	if len(removed) != 1 || removed[0].ID != "bench" {
		t.Errorf("removed = %+v", removed)
	}
}

// A Jev primary slot at a full budget swaps out an exercise whose
// only contribution is any-position coverage of an unbooked group:
// the primary outranks the secondary touch (15-minute cells left
// legs uncovered before this relaxation).
func TestApplyReservationPrimarySwapRelaxesAnyPos(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("push-up", "chest", "Push", "compound", "arms"),
		mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		mechExercise("crunch", "core", "Core", "isolation"),
		mechExercise("calf-raise", "arms", "Isolation", "isolation", "shoulders"),
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "pull-up", Phase: "work"},
		{ExerciseID: "crunch", Phase: "work"},
		{ExerciseID: "calf-raise", Phase: "work"},
	}}
	plan := []pipeline.ReservationRecord{{Muscle: "legs", Reason: "jev-primary"}}
	got, records, _ := applyReservation(selection, plan, pool, nil, nil, nil, 4, 0, nil, nil)
	if !records[0].Filled || records[0].ExerciseID != "air-squat" {
		t.Fatalf("primary swap = %+v selection %+v", records, got.Exercises)
	}
}

// At a binding budget a Jev primary swaps out the sole primary of
// a coverage-booked group: primaries outrank the soft threshold.
func TestApplyReservationPrimaryOutranksCoverage(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("push-up", "chest", "Push", "compound", "arms"),
		mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		mechExercise("crunch", "core", "Core", "isolation"),
		mechExercise("curl", "arms", "Isolation", "isolation"),
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "pull-up", Phase: "work"},
		{ExerciseID: "crunch", Phase: "work"},
		{ExerciseID: "curl", Phase: "work"},
	}}
	plan := []pipeline.ReservationRecord{
		{Muscle: "legs", Reason: "jev-primary"},
		{Muscle: "arms", Reason: "coverage"},
		{Muscle: "chest", Reason: "coverage"},
	}
	_, records, _ := applyReservation(selection, plan, pool, nil, nil, nil, 4, 0, nil, nil)
	if !records[0].Filled || records[0].ExerciseID != "air-squat" {
		t.Fatalf("priority swap = %+v", records)
	}
}

// TestBookedSurvivalExercises proves every filled reservation
// slot resolves to a load-survival exercise (cycle 041),
// including slots the selection covered without an exercise ID.
func TestBookedSurvivalExercises(t *testing.T) {
	workByID := map[string]model.Exercise{
		"push-up": {ID: "push-up", PrimaryMuscles: []string{"chest"}},
		"row":     {ID: "row", PrimaryMuscles: []string{"back"}},
		"squat":   {ID: "squat", PrimaryMuscles: []string{"legs"}},
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "row", Phase: "work"},
		{ExerciseID: "squat", Phase: "warmup"},
	}}
	reservations := []pipeline.ReservationRecord{
		{Muscle: "chest", Reason: "coverage", Filled: true, Note: "covered by the selection"},
		{Muscle: "back", Reason: "jev-primary", Filled: true, Note: "covered by the selection"},
		{Muscle: "legs", Reason: "coverage", Filled: true, ExerciseID: "squat"},
		{Muscle: "arms", Reason: "coverage", Filled: false},
	}
	booked := bookedSurvivalExercises(reservations, selection, nil, workByID)
	want := map[string]string{"chest": "push-up", "back": "row", "legs": "squat"}
	if len(booked) != len(want) {
		t.Fatalf("booked = %v, want %v", booked, want)
	}
	for muscle, exerciseID := range want {
		if booked[muscle] != exerciseID {
			t.Errorf("booked[%s] = %s, want %s", muscle, booked[muscle], exerciseID)
		}
	}
}
