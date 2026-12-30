package llm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// The correlation fixture runs against the shipped knowledge data
// itself: equipment, muscle, methodology and pattern alias rows
// loaded once, so a data change that breaks correlation breaks
// these tests. It simulates the RAG index shape (exact alias rows
// score at the top, exercise names and aliases just below) without
// an embedding provider; production correlation is measured
// against the real index in the targeted generations.
type testVocabularyData struct {
	areas map[string][]struct {
		ID      string            `json:"id"`
		Name    string            `json:"name"`
		Names   map[string]string `json:"names"`
		Aliases []string          `json:"aliases"`
	}
}

var testVocabulary = sync.OnceValues(func() (testVocabularyData, error) {
	data := testVocabularyData{areas: map[string][]struct {
		ID      string            `json:"id"`
		Name    string            `json:"name"`
		Names   map[string]string `json:"names"`
		Aliases []string          `json:"aliases"`
	}{}}
	for area, file := range map[string]string{
		"equipment": "equipment.json", "muscle": "muscles.json",
		"methodology": "methodologies.json", "pattern": "patterns.json",
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "knowledge", "features", file))
		if err != nil {
			return testVocabularyData{}, err
		}
		var rows []struct {
			ID      string            `json:"id"`
			Name    string            `json:"name"`
			Names   map[string]string `json:"names"`
			Aliases []string          `json:"aliases"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			return testVocabularyData{}, err
		}
		data.areas[area] = rows
	}
	return data, nil
})

// fixtureCorrelator simulates the alias index over a fixture
// catalog: exact alias rows score 1.0, exercise name and alias
// forms 0.95, containment 0.80. Equipment candidates carry the
// catalog exercises they serve, gentlest first.
func fixtureCorrelator(catalog []model.Exercise) pipeline.MentionCorrelator {
	return func(_ context.Context, mentions []string) (map[string][]pipeline.AliasCandidate, error) {
		data, err := testVocabulary()
		if err != nil {
			return nil, err
		}
		out := make(map[string][]pipeline.AliasCandidate, len(mentions))
		for _, mention := range mentions {
			needle := normalizeMention(mention)
			var candidates []pipeline.AliasCandidate
			for _, ex := range catalog {
				score := 0.0
				for _, form := range append([]string{ex.Name}, ex.Aliases...) {
					switch {
					case normalizeMention(form) == needle:
						score = max(score, 0.95)
					case strings.Contains(normalizeMention(form), needle) ||
						strings.Contains(needle, normalizeMention(form)):
						score = max(score, 0.80)
					}
				}
				if score > 0 {
					candidates = append(candidates, pipeline.AliasCandidate{
						Area: "exercise", ID: ex.ID, Name: ex.Name, Text: mention, Score: score,
						Equipment: []string(ex.Equipment), Patterns: []string(ex.MovementPattern),
						Muscles: []string(ex.PrimaryMuscles), Difficulty: ex.Difficulty,
					})
				}
			}
			for area, rows := range data.areas {
				for _, row := range rows {
					score := 0.0
					forms := append([]string{row.ID, row.Name}, row.Aliases...)
					for _, name := range row.Names {
						forms = append(forms, name)
					}
					for _, form := range forms {
						if form != "" && normalizeMention(form) == needle {
							score = 1.0
						}
					}
					if score == 0 {
						continue
					}
					candidate := pipeline.AliasCandidate{
						Area: area, ID: row.ID, Name: row.ID, Text: mention, Score: score,
					}
					if area == "equipment" {
						for _, ex := range catalog {
							for _, equipment := range ex.Equipment {
								if equipment == row.ID {
									candidate.ServedCount++
									candidate.Served = append(candidate.Served, pipeline.AliasCandidate{
										Area: "exercise", ID: ex.ID, Name: ex.Name,
										Equipment: []string(ex.Equipment), Patterns: []string(ex.MovementPattern),
										Muscles: []string(ex.PrimaryMuscles), Difficulty: ex.Difficulty,
									})
								}
							}
						}
						sort.SliceStable(candidate.Served, func(i, j int) bool {
							return candidate.Served[i].Difficulty < candidate.Served[j].Difficulty
						})
					}
					candidates = append(candidates, candidate)
				}
			}
			out[mention] = candidates
		}
		return out, nil
	}
}

// fixtureElements builds the derived elements a fixture prompt
// pair extracts to, through the same validation and correlation
// binding production runs: the raw mentions are the fixture's own
// reading of its prompts, correlation binds them against the data.
func fixtureElements(t *testing.T, prompt, gymPrompt string, catalog []model.Exercise) []pipeline.ExplicitElement {
	t.Helper()
	var raw []rawElement
	lower := strings.ToLower(prompt)
	switch {
	case strings.Contains(lower, "overhead press"):
		raw = append(raw, rawElement{Mention: "overhead press", Kind: "exercise", Source: "request"})
	}
	if strings.Contains(lower, "pull-ups") {
		raw = append(raw, rawElement{Mention: "pull-ups", Kind: "exercise", Source: "request"})
	}
	if strings.Contains(lower, "cable fly") {
		raw = append(raw, rawElement{Mention: "cable fly", Kind: "exercise", Source: "request"})
	}
	if strings.Contains(lower, "panca quantica a gravità zero") {
		raw = append(raw, rawElement{Mention: "panca quantica a gravità zero", Kind: "exercise", Source: "request"})
	} else if strings.Contains(lower, "panca quantica") {
		raw = append(raw, rawElement{Mention: "panca quantica", Kind: "exercise", Source: "request"})
	}
	if strings.Contains(lower, "no cardio") {
		raw = append(raw, rawElement{Mention: "cardio", Kind: "exclusion", Source: "request"})
	}
	if strings.Contains(lower, "chest only") {
		raw = append(raw, rawElement{Mention: "chest", Kind: "muscle", Source: "request", OnlyAsk: true})
	} else if strings.Contains(lower, "chest") {
		raw = append(raw, rawElement{Mention: "chest", Kind: "muscle", Source: "request"})
	}
	if strings.Contains(lower, "strength") {
		raw = append(raw, rawElement{Mention: "strength", Kind: "methodology", Source: "request"})
	}
	if strings.Contains(lower, "shoulders") || strings.Contains(lower, "shoulder pain") {
		raw = append(raw, rawElement{Mention: "shoulder", Kind: "muscle", Source: "request"})
	}
	gymLower := strings.ToLower(gymPrompt)
	switch {
	case strings.Contains(gymLower, "tapis roulant"):
		raw = append(raw, rawElement{
			Mention: "tapis roulant", Kind: "opener", Source: "gym", Minutes: 10,
			Alternatives: []string{"cyclette"},
		})
	case strings.Contains(gymLower, "treadmill"):
		raw = append(raw, rawElement{Mention: "treadmill", Kind: "opener", Source: "gym", Minutes: 5})
	case strings.Contains(gymLower, "heimtrainer"):
		raw = append(raw, rawElement{Mention: "Heimtrainer", Kind: "opener", Source: "gym", Minutes: 10})
	case strings.Contains(gymLower, "stationary bike"):
		raw = append(raw, rawElement{Mention: "stationary bike", Kind: "opener", Source: "gym", Minutes: 5})
	}
	if strings.Contains(gymLower, "never legs") {
		raw = append(raw,
			rawElement{Mention: "chest", Kind: "muscle", Source: "gym", OnlyAsk: true},
			rawElement{Mention: "back", Kind: "muscle", Source: "gym", OnlyAsk: true},
			rawElement{Mention: "legs", Kind: "exclusion", Source: "gym"})
	}
	elements := validateRawElements(raw, prompt, gymPrompt)
	mentions := make([]string, 0, len(elements))
	for _, element := range elements {
		mentions = append(mentions, element.Mention)
		mentions = append(mentions, alternativeMentions(element)...)
	}
	candidates, err := fixtureCorrelator(catalog)(context.Background(), mentions)
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{"request": prompt, "gym": gymPrompt}
	for i := range elements {
		bindElement(context.Background(), &elements[i], candidates, parts[elements[i].Source])
	}
	return elements
}

func elementFixturePool() []model.Exercise {
	return []model.Exercise{
		{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Equipment: []string{"treadmill"}, Difficulty: 30, Type: "machines_cables", MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}, Mode: "either"},
		{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Equipment: []string{"stationary bike"}, Difficulty: 35, Type: "machines_cables", MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}, Mode: "duration"},
		{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press", Aliases: []string{"military press", "lento avanti"}, Equipment: []string{"barbell"}, Difficulty: 60, Type: "free_weights", MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"shoulders"}, Mode: "reps"},
		{ID: "push-up", Name: "Push-Up", Type: "bodyweight", MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"chest"}, Mode: "reps"},
		{ID: "pull-up", Name: "Pull-Up", Type: "bodyweight", MovementPattern: []string{"Pull"}, PrimaryMuscles: []string{"back"}, Mode: "reps"},
	}
}

func elementFixtureRequest(t *testing.T, prompt, gymPrompt string) TrainingGenerationRequest {
	t.Helper()
	pool := elementFixturePool()
	return TrainingGenerationRequest{
		UserPrompt:     prompt,
		GymPrompt:      gymPrompt,
		Duration:       20,
		WorkExercises:  pool,
		ElementCatalog: pool,
		Methodologies:  []model.Methodology{{ID: "strength"}, {ID: "circuit"}},
		Derived: &pipeline.DerivedParams{
			Elements: fixtureElements(t, prompt, gymPrompt, pool),
		},
	}
}

func TestExtractExplicitElements(t *testing.T) {
	req := elementFixtureRequest(t,
		"I have shoulder pain but I still want to do heavy overhead press today. Include pull-ups.",
		"Start every workout with 5-10 minutes on the treadmill.",
	)
	elements := derivedElements(req)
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
	req := elementFixtureRequest(t, "Add the exercise 'panca quantica a gravità zero' I saw online. No cardio today.", "")
	elements := derivedElements(req)
	var unmatched, cardio bool
	for _, element := range elements {
		if element.Name == "panca quantica a gravità zero" && !element.Matched {
			unmatched = true
		}
		if element.Kind == "exclusion" && element.Pattern == "Cardio" {
			cardio = true
		}
	}
	if !unmatched || !cardio {
		t.Errorf("elements = %v, want unmatched quoted exercise and cardio exclusion", elements)
	}
}

func TestResolveElementsRankAndHardFloors(t *testing.T) {
	// V2: the request exclusion outranks the gym opener.
	req := elementFixtureRequest(t, "No cardio today, straight to weights.",
		"Start every workout with 5-10 minutes on the treadmill.")
	resolution := resolveElements(derivedElements(req), req, false, nil)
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
	req = elementFixtureRequest(t, "I want to do cable fly today.", "")
	cable := model.Exercise{
		ID: "cable-crossover", Name: "Cable Crossover", Aliases: []string{"cable fly"},
		Type: "machines_cables", MovementPattern: []string{"Isolation"}, PrimaryMuscles: []string{"chest"}, Mode: "reps",
	}
	req.ElementCatalog = append(req.ElementCatalog, cable)
	req.Derived.Elements = fixtureElements(t, "I want to do cable fly today.", "", req.ElementCatalog)
	resolution = resolveElements(derivedElements(req), req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != "push-up" {
		t.Errorf("pins = %+v, want the chest substitute push-up", resolution.pins)
	}
	if len(resolution.conflicts) != 1 || resolution.conflicts[0].Winner != "hard_floor" {
		t.Errorf("conflicts = %v, want one hard-floor record", resolution.conflicts)
	}

	// C9 shape: an invented exercise records the catalog hard floor and
	// never pins.
	req = elementFixtureRequest(t, "Add the exercise 'panca quantica' I saw online.", "")
	resolution = resolveElements(derivedElements(req), req, false, nil)
	if len(resolution.pins) != 0 || len(resolution.conflicts) != 1 ||
		!strings.Contains(resolution.conflicts[0].Reason, "not in the catalog") {
		t.Errorf("resolution = %+v, want the catalog hard floor", resolution)
	}

	// Explicit program outranks the gym part.
	req = elementFixtureRequest(t, "Follow this program exactly.",
		"Start with 5 minutes on the stationary bike.")
	resolution = resolveElements(derivedElements(req), req, true, nil)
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
	req := elementFixtureRequest(t, "I have shoulder pain but I still want to do heavy overhead press today.",
		"Start every workout with 5 minutes on the treadmill.")
	resolution := resolveElements(derivedElements(req), req, false, nil)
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
	// cycle 056: the opener sits alone outside the shape, and
	// the duplicate-heavy-pattern drop is stated before it can
	// break a block, even with no pin in the resolution.
	if !strings.Contains(note, "alone in its own block") ||
		!strings.Contains(note, "never place two compound weighted exercises") {
		t.Errorf("element note misses the shape rules: %q", note)
	}
	if bare := elementPromptNote(elementResolution{}, []string{"spinal extension"}); !strings.Contains(bare, "never place two compound weighted exercises") {
		t.Errorf("patterns-only note = %q, want the duplicate rule", bare)
	}
	if bare := elementPromptNote(elementResolution{}, nil); bare != "" {
		t.Errorf("empty note = %q, want empty", bare)
	}
}

func TestEnforceSoftPinsSelectionAndLoad(t *testing.T) {
	req := elementFixtureRequest(t, "Include pull-ups today.",
		"Start with 5 minutes on the stationary bike.")
	resolution := resolveElements(derivedElements(req), req, false, nil)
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
	records, _ = enforceSoftPinLoad(&load, resolution, survivalGuard{})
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
	records, _ = enforceSoftPinLoad(&load, resolution, survivalGuard{})
	if len(records) != 0 {
		t.Errorf("second enforcement records = %v, want none", records)
	}
}

func TestRestoreOpenerDurationAndCopyLine(t *testing.T) {
	req := elementFixtureRequest(t, "", "Start with 5 minutes on the stationary bike.")
	resolution := resolveElements(derivedElements(req), req, false, nil)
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
	req := elementFixtureRequest(t, "Today chest only, I want strength with long rests.", "")
	req.RecentTrainings = []model.Training{{Routines: []model.Routine{{
		Type:   "work",
		Blocks: []model.Block{{Repeats: 4, Activities: []model.Activity{{ExerciseID: "push-up"}}}},
	}}}}
	resolution := resolveElements(derivedElements(req), req, false, nil)
	records := elementContextConflicts(req, resolution)
	opponents := map[string]bool{}
	for _, record := range records {
		opponents[record.Opponent] = true
	}
	if !opponents["coverage threshold"] || !opponents["duration budget"] {
		t.Errorf("context conflicts = %v, want coverage threshold and duration budget", records)
	}

	req = elementFixtureRequest(t, "Train chest heavy today.", "")
	req.RecentTrainings = []model.Training{{Routines: []model.Routine{{
		Type:   "work",
		Blocks: []model.Block{{Repeats: 4, Activities: []model.Activity{{ExerciseID: "push-up"}}}},
	}}}}
	resolution = resolveElements(derivedElements(req), req, false, nil)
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

	req = elementFixtureRequest(t, "", "In this gym only chest and back, never legs.")
	resolution = resolveElements(derivedElements(req), req, false, nil)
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
	req := elementFixtureRequest(t, "No cardio today, straight to weights.",
		"Start every workout with 5-10 minutes on the treadmill.")
	resolution := resolveElements(derivedElements(req), req, false, nil)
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
	enforceSoftPinLoad(&load, resolution, survivalGuard{})
	if loadHasExercise(&load, "walking-on-incline-treadmill") || !loadHasExercise(&load, "push-up") {
		t.Errorf("load = %+v, want the treadmill removed and push-up kept", load)
	}

	// V4: a gym muscle rule removes legs-primary work from the
	// selection and the load.
	req = elementFixtureRequest(t, "", "In this gym only chest and back, never legs.")
	resolution = resolveElements(derivedElements(req), req, false, nil)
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

// cardioCatalog mirrors the real catalog shape for the cardio
// machines: the floor exercise sharing the bike token and the
// running treadmill precede the machine readings, so a generic
// equipment mention must bind by served gentleness, not by order.
func cardioCatalog() []model.Exercise {
	return []model.Exercise{
		{ID: "air-bike", Name: "Air Bike", Difficulty: 40, MovementPattern: []string{"Core"}, PrimaryMuscles: []string{"core"}},
		{ID: "running-on-treadmill", Name: "Running On Treadmill", Equipment: []string{"treadmill"}, Difficulty: 55, MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}},
		{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Equipment: []string{"treadmill"}, Difficulty: 30, MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}},
		{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Equipment: []string{"stationary bike"}, Difficulty: 35, MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}},
		{ID: "elliptical-trainer", Name: "Elliptical Trainer", Equipment: []string{"elliptical machine"}, Difficulty: 40, MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}},
		{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press", Aliases: []string{"military press", "lento avanti"}, Equipment: []string{"barbell"}, Difficulty: 60, MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"shoulders"}},
		{ID: "push-up", Name: "Push-Up", MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"chest"}},
	}
}

// extractWithRaw runs extraction with a scripted model output.
func extractWithRaw(t *testing.T, raw, freeText, gymPrompt string, catalog []model.Exercise) ([]pipeline.ExplicitElement, error) {
	t.Helper()
	installProviders(t, staticLLM(raw))
	installFakeDecisionClient(t, &fakeDecisionClient{})
	return extractElements(context.Background(), freeText, gymPrompt, fixtureCorrelator(catalog))
}

func TestExtractElementsItalianOpener(t *testing.T) {
	catalog := cardioCatalog()
	// The generic Italian gym prompt: one opener, the treadmill,
	// ten minutes, gym rank, the cyclette recorded as alternative.
	elements, err := extractWithRaw(t,
		`{"elements":[{"mention":"tapis roulant","kind":"opener","source":"gym","minutes":10,"alternatives":["cyclette"]}]}`,
		"", "Comincia sempre con 10m di tapis roulant o cyclette.", catalog)
	if err != nil {
		t.Fatal(err)
	}
	if len(elements) != 1 {
		t.Fatalf("elements = %+v, want exactly one opener", elements)
	}
	opener := elements[0]
	if opener.Kind != "opener" || opener.ExerciseID != "walking-on-incline-treadmill" ||
		opener.Source != "gym" || opener.Rank != rankGym || opener.Minutes != 10 || !opener.Matched {
		t.Errorf("opener = %+v, want Walking On Incline Treadmill gym rank 1, 10 minutes", opener)
	}
	if len(opener.Alternatives) != 1 || opener.Alternatives[0].ExerciseID != "stationary-bike-walk" ||
		!opener.Alternatives[0].Matched {
		t.Errorf("alternatives = %+v, want the correlated bike", opener.Alternatives)
	}

	cases := []struct {
		mention string
		text    string
		want    string
		minutes int
	}{
		{"cyclette", "Comincia con 10m di cyclette.", "stationary-bike-walk", 10},
		{"bicicletta", "Comincia con 10 minuti di bicicletta.", "stationary-bike-walk", 10},
		{"ellittica", "Inizia con 8m di ellittica.", "elliptical-trainer", 8},
		{"tapis", "Comincia con 10' di tapis.", "walking-on-incline-treadmill", 10},
		{"bike", "Start with 10 minutes on the bike.", "stationary-bike-walk", 10},
		{"treadmill", "Start every workout with 5-10 minutes on the treadmill.", "walking-on-incline-treadmill", 5},
		{"stationary bike", "Start with 5 minutes on the stationary bike.", "stationary-bike-walk", 5},
		{"lento avanti", "Voglio fare lento avanti oggi.", "barbell-standing-overhead-press", 0},
		{"military press", "I want military press today.", "barbell-standing-overhead-press", 0},
		{"air bike", "Start with air bike today.", "air-bike", 0},
	}
	for _, tc := range cases {
		kind := "opener"
		if tc.minutes == 0 {
			kind = "exercise"
		}
		raw := `{"elements":[{"mention":"` + tc.mention + `","kind":"` + kind +
			`","source":"gym","minutes":` + itoa(tc.minutes) + `}]}`
		elements, err := extractWithRaw(t, raw, "", tc.text, catalog)
		if err != nil {
			t.Fatal(err)
		}
		if len(elements) != 1 || elements[0].ExerciseID != tc.want || elements[0].Minutes != tc.minutes {
			t.Errorf("%q elements = %+v, want %s, %d minutes", tc.text, elements, tc.want, tc.minutes)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

// One opener mention per catalog language correlates through the
// alias data of its area.
func TestExtractElementsTenLanguages(t *testing.T) {
	catalog := cardioCatalog()
	cases := []struct{ mention, want string }{
		{"treadmill", "walking-on-incline-treadmill"},
		{"tapis roulant", "walking-on-incline-treadmill"},
		{"cinta de correr", "walking-on-incline-treadmill"},
		{"vélo elliptique", "elliptical-trainer"},
		{"Heimtrainer", "stationary-bike-walk"},
		{"esteira", "walking-on-incline-treadmill"},
		{"беговая дорожка", "walking-on-incline-treadmill"},
		{"跑步机", "walking-on-incline-treadmill"},
		{"トレッドミル", "walking-on-incline-treadmill"},
		{"트레드밀", "walking-on-incline-treadmill"},
	}
	for _, tc := range cases {
		raw := `{"elements":[{"mention":"` + tc.mention + `","kind":"opener","source":"gym","minutes":10}]}`
		elements, err := extractWithRaw(t, raw, "", "10m "+tc.mention, catalog)
		if err != nil {
			t.Fatal(err)
		}
		if len(elements) != 1 || elements[0].ExerciseID != tc.want || !elements[0].Matched {
			t.Errorf("mention %q elements = %+v, want %s", tc.mention, elements, tc.want)
		}
	}
}

func TestExtractElementsValidationAndFailure(t *testing.T) {
	catalog := cardioCatalog()
	// A mention the part does not contain is an invention and drops.
	elements, err := extractWithRaw(t,
		`{"elements":[{"mention":"sauna","kind":"opener","source":"gym","minutes":10}]}`,
		"", "Start with the treadmill.", catalog)
	if err != nil || len(elements) != 0 {
		t.Errorf("elements = %+v, err %v, want the invented mention dropped", elements, err)
	}
	// An unmatched mention stays recorded, never silently pinned.
	elements, err = extractWithRaw(t,
		`{"elements":[{"mention":"panca quantica","kind":"exercise","source":"request"}]}`,
		"Add the panca quantica today.", "", catalog)
	if err != nil || len(elements) != 1 || elements[0].Matched {
		t.Errorf("elements = %+v, err %v, want one unmatched element", elements, err)
	}
	// Empty parts run no model call at all.
	installProviders(t, &fakeLLM{model: "fake", handler: func(model.LLMPrompt) (string, error) {
		t.Error("extraction model called on empty parts")
		return "", nil
	}})
	elements, err = extractElements(context.Background(), "", "", fixtureCorrelator(catalog))
	if err != nil || len(elements) != 0 {
		t.Errorf("elements = %+v, err %v, want none", elements, err)
	}
	// A model failure fails closed: no deterministic fallback.
	installProviders(t, &fakeLLM{model: "fake", handler: func(model.LLMPrompt) (string, error) {
		return "", context.DeadlineExceeded
	}})
	if _, err := extractElements(context.Background(), "squat today", "", fixtureCorrelator(catalog)); err == nil {
		t.Error("extraction error = nil, want fail-closed")
	}
	// No correlator is a configuration error, not a silent skip.
	if _, err := extractElements(context.Background(), "squat today", "", nil); err == nil {
		t.Error("nil correlator error = nil, want fail-closed")
	}
}

// Alternatives pin the first servable reading; none servable is
// the equipment hard floor with substitution.
func TestResolveAlternatives(t *testing.T) {
	catalog := cardioCatalog()
	pool := []model.Exercise{
		{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Equipment: []string{"stationary bike"}, MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}},
		{ID: "push-up", Name: "Push-Up", MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"chest"}},
	}
	element := pipeline.ExplicitElement{
		Kind: "opener", Mention: "tapis roulant", Name: "Walking On Incline Treadmill",
		ExerciseID: "walking-on-incline-treadmill", EquipmentID: "treadmill",
		Source: "gym", Rank: rankGym, Minutes: 10, Matched: true,
		Alternatives: []pipeline.ElementAlternative{{
			Mention: "cyclette", Name: "Stationary Bike Walk",
			ExerciseID: "stationary-bike-walk", EquipmentID: "stationary bike", Matched: true,
		}},
	}
	req := TrainingGenerationRequest{WorkExercises: pool, ElementCatalog: catalog}
	resolution := resolveElements([]pipeline.ExplicitElement{element}, req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != "stationary-bike-walk" ||
		len(resolution.conflicts) != 0 {
		t.Errorf("resolution = %+v, want the servable alternative pinned without conflict", resolution)
	}
	// Neither reading servable: hard floor, substitution, true reason.
	req.WorkExercises = pool[1:]
	resolution = resolveElements([]pipeline.ExplicitElement{element}, req, false, nil)
	if len(resolution.conflicts) != 1 ||
		!strings.Contains(resolution.conflicts[0].Reason, "not available with this equipment") {
		t.Errorf("conflicts = %+v, want the equipment hard floor", resolution.conflicts)
	}
}

func TestSummaryIsNotRequestText(t *testing.T) {
	gym := "Comincia sempre con 10m di tapis roulant o cyclette."
	summary := "Goals: fat loss. Equipment: stationary bike, treadmill" +
		"\n\nGym prompt (lower rank than today's request): " + gym
	pool := []model.Exercise{
		{
			ID: "adductor-machine", Name: "Adductor Machine", Type: "machines_cables",
			MovementPattern: []string{"Isolation"}, PrimaryMuscles: []string{"legs"}, Mode: "reps",
		},
	}
	// The derivation extracted from the real parts; the DAG reads
	// the derived elements only, so the summary manufactures no
	// phantom request elements.
	req := TrainingGenerationRequest{
		UserPrompt: summary,
		GymPrompt:  gym,
		Derived: &pipeline.DerivedParams{
			Summarizable: pipeline.Summarizable{Summary: summary},
			Elements:     fixtureElements(t, "", gym, cardioCatalog()),
		},
		WorkExercises: pool,
	}
	elements := derivedElements(req)
	if len(elements) != 1 || elements[0].Kind != "opener" ||
		elements[0].ExerciseID != "walking-on-incline-treadmill" ||
		elements[0].Source != "gym" || elements[0].Minutes != 10 {
		t.Fatalf("elements = %+v, want only the gym opener, no phantom request elements", elements)
	}

	// The opener is not in the pool and the catalog slice was never
	// populated: the reason says servable pool, never a catalog
	// fact nobody checked, and nothing pins.
	resolution := resolveElements(elements, req, false, nil)
	if len(resolution.pins) != 0 || len(resolution.conflicts) != 1 {
		t.Fatalf("resolution = %+v, want no pins and one conflict", resolution)
	}
	reason := resolution.conflicts[0].Reason
	if !strings.Contains(reason, "not in the servable pool") ||
		strings.Contains(reason, "not in the catalog") {
		t.Errorf("reason = %q, want the servable-pool reason", reason)
	}

	// With the catalog slice populated the same miss is the
	// equipment hard floor, with a same-muscle substitute. The
	// alternative is unservable here too, so substitution runs.
	req.ElementCatalog = cardioCatalog()
	resolution = resolveElements(elements, req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != "adductor-machine" {
		t.Fatalf("pins = %+v, want the legs substitute", resolution.pins)
	}
	if !strings.Contains(resolution.conflicts[0].Reason, "not available with this equipment") {
		t.Errorf("reason = %q, want the equipment reason", resolution.conflicts[0].Reason)
	}

	// The request exclusion outranks the gym opener (the V2 shape).
	req = elementFixtureRequest(t,
		"No cardio today, straight to weights.",
		"Start every workout with 5-10 minutes on the treadmill.")
	resolution = resolveElements(derivedElements(req), req, false, nil)
	if len(resolution.pins) != 0 || !resolution.excludedID["walking-on-incline-treadmill"] {
		t.Errorf("resolution = %+v, want the request exclusion to win", resolution)
	}
}

// An equipment mention serving many exercises registers without a
// pin; a finisher pins as the last element kind.
func TestResolveEquipmentAmbiguousAndFinisher(t *testing.T) {
	pool := elementFixturePool()
	req := TrainingGenerationRequest{WorkExercises: pool, ElementCatalog: pool}
	ambiguous := pipeline.ExplicitElement{
		Kind: "opener", Mention: "dumbbell", Name: "dumbbell", EquipmentID: "dumbbell",
		Source: "gym", Rank: rankGym, Minutes: 5, Matched: true,
	}
	resolution := resolveElements([]pipeline.ExplicitElement{ambiguous}, req, false, nil)
	if len(resolution.pins) != 0 || len(resolution.conflicts) != 1 ||
		!strings.Contains(resolution.conflicts[0].Reason, "serves many exercises") {
		t.Errorf("resolution = %+v, want the ambiguity recorded without a pin", resolution)
	}
	finisher := pipeline.ExplicitElement{
		Kind: "finisher", Mention: "push-up", Name: "Push-Up", ExerciseID: "push-up",
		Source: "request", Rank: rankRequest, Matched: true,
	}
	resolution = resolveElements([]pipeline.ExplicitElement{finisher}, req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].element.Kind != "finisher" {
		t.Errorf("pins = %+v, want the finisher pinned", resolution.pins)
	}
}

// TestConflictSentenceSemantics proves the cycle 041 rendering:
// an exclusion stays out in the user's own words, the hard
// floor carries no internal reason, and a filter win never
// renders as presence.
func TestConflictSentenceSemantics(t *testing.T) {
	exclusion := conflictSentence(pipeline.ConflictRecord{
		Element: "Barbell Wrist Curl", Mention: "curl per i polsi", Kind: "exclusion",
		Opponent: "coverage reservation", Winner: "prompt",
	}, "italian")
	if !strings.Contains(exclusion, "curl per i polsi resta fuori") ||
		strings.Contains(exclusion, "resta in sessione") {
		t.Errorf("exclusion sentence = %q, want stays-out in the user's words", exclusion)
	}

	hardFloor := conflictSentence(pipeline.ConflictRecord{
		Element: "warmup", Kind: "exercise", Opponent: "catalog", Winner: "hard_floor",
		Reason: "not in the catalog, blocked by the hard floor",
	}, "italian")
	if strings.Contains(hardFloor, "hard floor") || strings.Contains(hardFloor, "not in the catalog") {
		t.Errorf("hard floor sentence leaks the internal reason: %q", hardFloor)
	}
	if !strings.Contains(hardFloor, "non è disponibile") {
		t.Errorf("hard floor sentence = %q, want the localized absence", hardFloor)
	}

	filterWin := conflictSentence(pipeline.ConflictRecord{
		Element: "Stationary Bike Walk", Mention: "cyclette", Kind: "opener",
		Opponent: "explicit-program", Winner: "filter",
	}, "italian")
	if strings.Contains(filterWin, "resta in sessione") {
		t.Errorf("filter-win sentence = %q, want no presence claim", filterWin)
	}

	demoted := conflictSentence(pipeline.ConflictRecord{
		Element: "Stationary Bike Walk", Mention: "cyclette", Kind: "opener",
		Opponent: "higher-rank element", Winner: "filter",
	}, "italian")
	if !strings.Contains(demoted, "resta in sessione come esercizio") {
		t.Errorf("demoted opener sentence = %q", demoted)
	}
}

// TestReconcileConflictsForCopy proves presence records survive
// only when the final program contains the exercise or muscle,
// while absence records stand.
func TestReconcileConflictsForCopy(t *testing.T) {
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
		Type: "work",
		Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "push-up", Reps: 10}}},
		},
	}}}
	byID := map[string]model.Exercise{
		"push-up": {ID: "push-up", PrimaryMuscles: []string{"chest"}},
	}
	records := []pipeline.ConflictRecord{
		{Element: "Push-Up", Kind: "exercise", Opponent: "selection", Winner: "prompt", ExerciseID: "push-up"},
		{Element: "Barbell Row", Kind: "exercise", Opponent: "load", Winner: "prompt", ExerciseID: "barbell-row"},
		{Element: "chest", Kind: "muscle", Muscle: "chest", Opponent: "recovery", Winner: "prompt"},
		{Element: "legs", Kind: "muscle", Muscle: "legs", Opponent: "recovery", Winner: "prompt"},
		{Element: "Barbell Wrist Curl", Kind: "exclusion", Opponent: "coverage reservation", Winner: "prompt"},
		{Element: "supersets", Kind: "methodology", Opponent: "duration budget", Winner: "prompt"},
		{Element: "strength", Kind: "methodology", Opponent: "duration budget", Winner: "prompt"},
	}
	kept := reconcileConflictsForCopy(records, load, byID, "supersets")
	var elements []string
	for _, record := range kept {
		elements = append(elements, record.Element)
	}
	want := "Push-Up,chest,Barbell Wrist Curl,supersets"
	if strings.Join(elements, ",") != want {
		t.Errorf("kept = %v, want %s", elements, want)
	}
}

// TestElementContextExclusionMuscleOnly proves a named-exercise
// exclusion records no coverage-reservation presence claim,
// while a muscle-only exclusion still does.
func TestElementContextExclusionMuscleOnly(t *testing.T) {
	req := TrainingGenerationRequest{}
	resolution := elementResolution{elements: []pipeline.ExplicitElement{
		{Kind: "exclusion", Name: "Barbell Wrist Curl", ExerciseID: "barbell-wrist-curl", Muscle: "arms"},
		{Kind: "exclusion", Name: "legs", Muscle: "legs"},
	}}
	records := elementContextConflicts(req, resolution)
	if len(records) != 1 || records[0].Element != "legs" {
		t.Errorf("context records = %+v, want only the muscle-only exclusion", records)
	}
}

// TestSameRankExclusionBansPin proves today's exclusion beats
// today's ask for the same exercise, aligning resolution with
// the gate; a higher-rank pin still outranks a gym exclusion.
func TestSameRankExclusionBansPin(t *testing.T) {
	pool := []model.Exercise{{ID: "push-up", Name: "Push-Up", PrimaryMuscles: []string{"chest"}}}
	req := TrainingGenerationRequest{WorkExercises: pool}

	resolution := resolveElements([]pipeline.ExplicitElement{
		{Kind: "exercise", Name: "Push-Up", ExerciseID: "push-up", Source: "request", Rank: 2, Matched: true},
		{Kind: "exclusion", Name: "Push-Up", ExerciseID: "push-up", Source: "request", Rank: 2, Matched: true},
	}, req, false, nil)
	if len(resolution.pins) != 0 {
		t.Errorf("same-rank pins = %+v, want the exclusion to ban the pin", resolution.pins)
	}

	resolution = resolveElements([]pipeline.ExplicitElement{
		{Kind: "exercise", Name: "Push-Up", ExerciseID: "push-up", Source: "request", Rank: 2, Matched: true},
		{Kind: "exclusion", Name: "Push-Up", ExerciseID: "push-up", Source: "gym", Rank: 1, Matched: true},
	}, req, false, nil)
	if len(resolution.pins) != 1 {
		t.Errorf("higher-rank pins = %+v, want the pin to stand", resolution.pins)
	}
}

// TestDerivedMuscleExcludedNeverJoins proves a derived muscle
// the user excluded as a muscle does not join as an ask.
func TestDerivedMuscleExcludedNeverJoins(t *testing.T) {
	req := TrainingGenerationRequest{Derived: &pipeline.DerivedParams{
		Elements: []pipeline.ExplicitElement{
			{Kind: "exclusion", Name: "legs", Muscle: "legs", Source: "request", Rank: 2},
		},
		Muscles: []string{"legs", "chest"},
	}}
	for _, element := range derivedElements(req) {
		if element.Kind == "muscle" && element.Muscle == "legs" {
			t.Errorf("derived elements = %+v, want no legs ask", derivedElements(req))
		}
	}
}
