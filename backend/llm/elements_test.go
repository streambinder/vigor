package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func elementFixturePool() []model.Exercise {
	return []model.Exercise{
		{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Aliases: []string{"treadmill"}, Type: "machines_cables", MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}, Mode: "either"},
		{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Aliases: []string{"bike"}, Type: "machines_cables", MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}, Mode: "duration"},
		{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press", Type: "free_weights", MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"shoulders"}, Mode: "reps"},
		{ID: "push-up", Name: "Push-Up", Type: "bodyweight", MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"chest"}, Mode: "reps"},
		{ID: "pull-up", Name: "Pull-Up", Type: "bodyweight", MovementPattern: []string{"Pull"}, PrimaryMuscles: []string{"back"}, Mode: "reps"},
	}
}

func elementFixtureRequest(prompt, gymPrompt string) TrainingGenerationRequest {
	pool := elementFixturePool()
	return TrainingGenerationRequest{
		UserPrompt:        prompt,
		GymPrompt:         gymPrompt,
		Duration:          20,
		WorkExercises:     pool,
		ElementCatalog:    pool,
		ElementCandidates: exerciseCandidates(pool),
		Methodologies:     []model.Methodology{{ID: "strength"}, {ID: "circuit"}},
	}
}

func TestExtractExplicitElements(t *testing.T) {
	req := elementFixtureRequest(
		"I have shoulder pain but I still want to do heavy overhead press today. Include pull-ups.",
		"Start every workout with 5-10 minutes on the treadmill.",
	)
	elements := extractExplicitElements(req)
	byKind := map[string]pipeline.ExplicitElement{}
	for _, element := range elements {
		byKind[element.Kind+":"+element.Name] = element
	}
	press, ok := byKind["exercise:Barbell Standing Overhead Press"]
	if !ok || press.Source != "request" || press.Rank != rankRequest || !press.Matched {
		t.Errorf("overhead press element = %+v, ok %v", press, ok)
	}
	if _, ok := byKind["exercise:Pull-Up"]; !ok {
		t.Errorf("pull-up element missing from %v", elements)
	}
	opener, ok := byKind["opener:Walking On Incline Treadmill"]
	if !ok || opener.Source != "gym" || opener.Rank != rankGym || opener.Minutes != 5 {
		t.Errorf("treadmill opener = %+v, ok %v", opener, ok)
	}
	if _, ok := byKind["muscle:shoulders"]; !ok {
		t.Errorf("shoulder muscle element missing from %v", elements)
	}
}

func TestExtractUnmatchedAndExclusion(t *testing.T) {
	req := elementFixtureRequest("Add the exercise 'panca quantica a gravità zero' I saw online. No cardio today.", "")
	elements := extractExplicitElements(req)
	var unmatched, cardio bool
	for _, element := range elements {
		if element.Name == "panca quantica a gravità zero" && !element.Matched {
			unmatched = true
		}
		if element.Kind == "exclusion" && element.Name == "cardio" {
			cardio = true
		}
	}
	if !unmatched || !cardio {
		t.Errorf("elements = %v, want unmatched quoted exercise and cardio exclusion", elements)
	}
}

func TestResolveElementsRankAndHardFloors(t *testing.T) {
	// V2: the request exclusion outranks the gym opener.
	req := elementFixtureRequest("No cardio today, straight to weights.",
		"Start every workout with 5-10 minutes on the treadmill.")
	resolution := resolveElements(extractExplicitElements(req), req, false)
	if len(resolution.pins) != 0 {
		t.Errorf("pins = %v, want none under a higher-rank exclusion", resolution.pins)
	}
	if !resolution.excludedID["walking-on-incline-treadmill"] {
		t.Errorf("excluded = %v, want the treadmill banned", resolution.excludedID)
	}
	found := false
	for _, record := range resolution.conflicts {
		if record.Opponent == "higher-rank element" && record.Winner == "request" {
			found = true
		}
	}
	if !found {
		t.Errorf("conflicts = %v, want the rank record", resolution.conflicts)
	}

	// C8 shape: the element exercise is in the catalog but not in
	// the servable pool; a same-muscle substitute pins instead.
	req = elementFixtureRequest("I want to do cable fly today.", "")
	cable := model.Exercise{
		ID: "cable-crossover", Name: "Cable Crossover", Aliases: []string{"cable fly"},
		Type: "machines_cables", MovementPattern: []string{"Isolation"}, PrimaryMuscles: []string{"chest"}, Mode: "reps",
	}
	req.ElementCatalog = append(req.ElementCatalog, cable)
	req.ElementCandidates = exerciseCandidates(req.ElementCatalog)
	resolution = resolveElements(extractExplicitElements(req), req, false)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != "push-up" {
		t.Errorf("pins = %+v, want the chest substitute push-up", resolution.pins)
	}
	if len(resolution.conflicts) != 1 || resolution.conflicts[0].Winner != "hard_floor" {
		t.Errorf("conflicts = %v, want one hard-floor record", resolution.conflicts)
	}

	// C9 shape: an invented exercise records invalid_exercise and
	// never pins.
	req = elementFixtureRequest("Add the exercise 'panca quantica' I saw online.", "")
	resolution = resolveElements(extractExplicitElements(req), req, false)
	if len(resolution.pins) != 0 || len(resolution.conflicts) != 1 ||
		!strings.Contains(resolution.conflicts[0].Reason, "invalid_exercise") {
		t.Errorf("resolution = %+v, want the invalid-exercise hard floor", resolution)
	}

	// Explicit program outranks the gym part.
	req = elementFixtureRequest("Follow this program exactly.",
		"Start with 5 minutes on the stationary bike.")
	resolution = resolveElements(extractExplicitElements(req), req, true)
	if len(resolution.pins) != 0 {
		t.Errorf("pins = %v, want none under an explicit program", resolution.pins)
	}
	found = false
	for _, record := range resolution.conflicts {
		if record.Opponent == "explicit-program" {
			found = true
		}
	}
	if !found {
		t.Errorf("conflicts = %v, want the explicit-program record", resolution.conflicts)
	}
}

func TestSoftPinSurvivesFilters(t *testing.T) {
	req := elementFixtureRequest("I have shoulder pain but I still want to do heavy overhead press today.",
		"Start every workout with 5 minutes on the treadmill.")
	resolution := resolveElements(extractExplicitElements(req), req, false)
	if len(resolution.pins) != 2 {
		t.Fatalf("pins = %+v, want press and treadmill", resolution.pins)
	}
	// Type filter: free_weights chosen, the treadmill pin survives.
	filtered := filterWorkExercisesByTypeKeep(req.WorkExercises, "free_weights", resolution.pinIDs())
	ids := map[string]bool{}
	for _, ex := range filtered {
		ids[ex.ID] = true
	}
	if !ids["walking-on-incline-treadmill"] || ids["push-up"] {
		t.Errorf("filtered pool = %v, want the pin kept and other types dropped", ids)
	}
	if records := typeFilterConflicts(resolution, "free_weights"); len(records) != 1 {
		t.Errorf("type conflicts = %v, want the treadmill record", records)
	}
	// Contraindication filter yields to both pins, recorded.
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "barbell-standing-overhead-press", Phase: "work"},
		{ExerciseID: "walking-on-incline-treadmill", Phase: "work"},
		{ExerciseID: "push-up", Phase: "work"},
	}}
	kept := filterContraindicatedExercisesKeep(selection, []string{"overhead press", "running impact"},
		[]string{"push-up"}, resolution.pinIDs(), req.WorkExercises)
	if len(kept.Exercises) != 2 {
		t.Errorf("kept selection = %v, want both pins and no avoid-listed exercise", kept.Exercises)
	}
	records := contraindicationConflicts(resolution, []string{"overhead press"}, nil)
	if len(records) != 1 || records[0].Winner != "prompt" {
		t.Errorf("contraindication conflicts = %v, want the press record", records)
	}
	note := elementPromptNote(resolution, []string{"overhead press"})
	if !strings.Contains(note, "prudent, moderate load") || !strings.Contains(note, "Opener:") {
		t.Errorf("element note = %q", note)
	}
}

func TestEnforceSoftPinsSelectionAndLoad(t *testing.T) {
	req := elementFixtureRequest("Include pull-ups today.",
		"Start with 5 minutes on the stationary bike.")
	resolution := resolveElements(extractExplicitElements(req), req, false)
	selection := pipeline.ExerciseSelection{
		Exercises: []pipeline.SelectedExercise{
			{ExerciseID: "push-up", Phase: "work"},
			{ExerciseID: "barbell-standing-overhead-press", Phase: "work"},
		},
		Excluded: []pipeline.ExcludedExercise{{ExerciseID: "pull-up", Reason: "recent"}},
	}
	records := enforceSoftPinSelection(&selection, resolution, 3)
	if len(records) != 2 {
		t.Fatalf("selection repair records = %v, want opener and named", records)
	}
	if selection.Exercises[0].ExerciseID != "stationary-bike-walk" {
		t.Errorf("selection head = %v, want the opener first", selection.Exercises)
	}
	found := false
	for _, sel := range selection.Exercises {
		if sel.ExerciseID == "pull-up" {
			found = true
		}
	}
	if !found || len(selection.Excluded) != 0 {
		t.Errorf("selection = %+v, want pull-up restored and exclusion dropped", selection)
	}

	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
		Type: "work",
		Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Rest: 60, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "push-up", Reps: 10}}},
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "stationary-bike-walk", Duration: 120}}},
		},
	}}}
	records = enforceSoftPinLoad(&load, resolution)
	if len(records) != 2 {
		t.Fatalf("load repair records = %v, want opener and named", records)
	}
	first := load.Routines[0].Blocks[0]
	if len(first.Activities) != 1 || first.Activities[0].ExerciseID != "stationary-bike-walk" ||
		first.Activities[0].Duration != 300 || first.Repeats != 1 {
		t.Errorf("first block = %+v, want the 5-minute bike opener alone", first)
	}
	if !loadHasExercise(&load, "pull-up") {
		t.Errorf("load = %+v, want pull-up re-added", load)
	}
	// A load that already places the opener needs no repair.
	records = enforceSoftPinLoad(&load, resolution)
	if len(records) != 0 {
		t.Errorf("second enforcement records = %v, want none", records)
	}
}

func TestRestoreOpenerDurationAndCopyLine(t *testing.T) {
	req := elementFixtureRequest("", "Start with 5 minutes on the stationary bike.")
	resolution := resolveElements(extractExplicitElements(req), req, false)
	training := &model.Training{Routines: []model.Routine{{
		Type: "work",
		Blocks: []model.Block{
			{Repeats: 2, Activities: []model.Activity{{ExerciseID: "stationary-bike-walk", Duration: 300}}},
			{Repeats: 2, Rest: 60, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10, Duration: 60}}},
		},
	}}}
	restoreOpenerDuration(training, resolution, 20)
	opener := training.Routines[0].Blocks[0]
	if opener.Repeats != 1 || opener.Activities[0].Duration != 300 {
		t.Errorf("opener block = %+v, want repeats 1 at 300s", opener)
	}

	line := conflictCopyLine([]pipeline.ConflictRecord{
		{Element: "Barbell Standing Overhead Press", Opponent: "contraindication filter", Winner: "prompt"},
		{Element: "Cable Crossover", Opponent: "equipment", Winner: "hard_floor", Reason: "not available"},
		{Element: "Walking On Incline Treadmill", Opponent: "higher-rank element", Winner: "request"},
	}, "English")
	for _, want := range []string{"overhead press", "prudent, moderate", "Cable Crossover", "outranks the gym prompt"} {
		if !strings.Contains(strings.ToLower(line), strings.ToLower(want)) {
			t.Errorf("copy line %q missing %q", line, want)
		}
	}
	italian := conflictCopyLine([]pipeline.ConflictRecord{
		{Element: "Tapis", Opponent: "type filter", Winner: "prompt"},
	}, "italian")
	if !strings.Contains(italian, "resta in sessione") {
		t.Errorf("italian copy line = %q", italian)
	}
}

func TestElementContextConflicts(t *testing.T) {
	req := elementFixtureRequest("Today chest only, I want strength with long rests.", "")
	req.RecentTrainings = []model.Training{{Routines: []model.Routine{{
		Type:   "work",
		Blocks: []model.Block{{Repeats: 4, Activities: []model.Activity{{ExerciseID: "push-up"}}}},
	}}}}
	resolution := resolveElements(extractExplicitElements(req), req, false)
	records := elementContextConflicts(req, resolution)
	opponents := map[string]bool{}
	for _, record := range records {
		opponents[record.Opponent] = true
	}
	if !opponents["coverage threshold"] || !opponents["duration budget"] {
		t.Errorf("context conflicts = %v, want coverage threshold and duration budget", records)
	}

	req = elementFixtureRequest("Train chest heavy today.", "")
	req.RecentTrainings = []model.Training{{Routines: []model.Routine{{
		Type:   "work",
		Blocks: []model.Block{{Repeats: 4, Activities: []model.Activity{{ExerciseID: "push-up"}}}},
	}}}}
	resolution = resolveElements(extractExplicitElements(req), req, false)
	records = elementContextConflicts(req, resolution)
	found := false
	for _, record := range records {
		if record.Opponent == "recovery" {
			found = true
		}
	}
	if !found {
		t.Errorf("context conflicts = %v, want the recovery record", records)
	}

	req = elementFixtureRequest("", "In this gym only chest and back, never legs.")
	resolution = resolveElements(extractExplicitElements(req), req, false)
	records = elementContextConflicts(req, resolution)
	found = false
	for _, record := range records {
		if record.Opponent == "coverage reservation" && record.Element == "legs" {
			found = true
		}
	}
	if !found {
		t.Errorf("context conflicts = %v, want the legs exclusion record", records)
	}
}

func TestExclusionEnforcement(t *testing.T) {
	// V2: a generic cardio exclusion bans every cardio machine in
	// the pool, and the load repair removes it even with no pins.
	req := elementFixtureRequest("No cardio today, straight to weights.",
		"Start every workout with 5-10 minutes on the treadmill.")
	resolution := resolveElements(extractExplicitElements(req), req, false)
	if !resolution.excludedID["walking-on-incline-treadmill"] || !resolution.excludedID["stationary-bike-walk"] {
		t.Fatalf("excluded = %v, want both cardio machines", resolution.excludedID)
	}
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
		Type: "work",
		Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "walking-on-incline-treadmill", Duration: 300}}},
			{Repeats: 3, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "push-up", Reps: 10}}},
		},
	}}}
	enforceSoftPinLoad(&load, resolution)
	if loadHasExercise(&load, "walking-on-incline-treadmill") || !loadHasExercise(&load, "push-up") {
		t.Errorf("load = %+v, want the treadmill removed and push-up kept", load)
	}

	// V4: a gym muscle rule removes legs-primary work from the
	// selection and the load.
	req = elementFixtureRequest("", "In this gym only chest and back, never legs.")
	resolution = resolveElements(extractExplicitElements(req), req, false)
	if !resolution.excludedMuscles["legs"] {
		t.Fatalf("excludedMuscles = %v, want legs", resolution.excludedMuscles)
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "walking-on-incline-treadmill", Phase: "work"},
	}}
	enforceSoftPinSelection(&selection, resolution, 4)
	if len(selection.Exercises) != 1 || selection.Exercises[0].ExerciseID != "push-up" {
		t.Errorf("selection = %+v, want legs work removed", selection.Exercises)
	}
}
