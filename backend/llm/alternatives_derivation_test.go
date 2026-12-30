package llm

import (
	"context"
	"strings"
	"testing"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// alternativeFixturePool is a generic pool: two cardio machines an
// opener element offers as alternatives, plus ordinary work.
func alternativeFixturePool() []model.Exercise {
	return []model.Exercise{
		{ID: "machine-a", Name: "Machine A Walk", Equipment: []string{"machine-a"}, Type: "machines_cables", MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}, Muscles: []string{"legs"}, Mode: "either"},
		{ID: "machine-b", Name: "Machine B Walk", Equipment: []string{"machine-b"}, Type: "machines_cables", MovementPattern: []string{"Cardio"}, PrimaryMuscles: []string{"legs"}, Muscles: []string{"legs"}, Mode: "duration"},
		{ID: "leg-press", Name: "Leg Press", Type: "machines_cables", MovementPattern: []string{"Squat"}, PrimaryMuscles: []string{"legs"}, Muscles: []string{"legs"}, Mechanic: "compound", Mode: "reps"},
		{ID: "push-up", Name: "Push-Up", Type: "bodyweight", MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"chest"}, Muscles: []string{"chest"}, Mode: "reps"},
	}
}

func alternativeOpenerElement() pipeline.ExplicitElement {
	return pipeline.ExplicitElement{
		Kind: "opener", Mention: "machine a", Name: "Machine A Walk",
		ExerciseID: "machine-a", EquipmentID: "machine-a",
		Source: "gym", Rank: rankGym, Minutes: 10, Matched: true,
		Alternatives: []pipeline.ElementAlternative{{
			Mention: "machine b", Name: "Machine B Walk",
			ExerciseID: "machine-b", EquipmentID: "machine-b", Matched: true,
		}},
	}
}

// The unchosen reading of an "a or b" opener is marked unchosen,
// named in the prompt note as not free work, and deprioritized by
// the deterministic picks; a separate explicit element on the
// same exercise protects it, and an explicit program records no
// unchosen reading at all.
func TestUnchosenAlternativeMarkedAndDeprioritized(t *testing.T) {
	pool := alternativeFixturePool()
	req := TrainingGenerationRequest{WorkExercises: pool, ElementCatalog: pool}
	resolution := resolveElements([]pipeline.ExplicitElement{alternativeOpenerElement()}, req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != "machine-a" {
		t.Fatalf("pins = %+v, want machine-a opener", resolution.pins)
	}
	if len(resolution.unchosen) != 1 || resolution.unchosen[0].exercise.ID != "machine-b" ||
		resolution.unchosen[0].chosenID != "machine-a" {
		t.Fatalf("unchosen = %+v, want machine-b unchosen against machine-a", resolution.unchosen)
	}
	note := elementPromptNote(resolution, nil)
	for _, want := range []string{"Alternative not chosen", "Machine B Walk (machine-b)", "not a free work exercise"} {
		if !strings.Contains(note, want) {
			t.Errorf("prompt note %q missing %q", note, want)
		}
	}

	// compensation and coverage take another legs candidate while
	// one exists, and the unchosen reading only as last resort.
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "machine-a", Phase: "work"},
	}}
	got, injected := ensureMuscleCoverage(selection, map[string]int{"legs": 0},
		pool, nil, false, nil, nil, resolution.unchosenIDs(), nil)
	_ = got
	if injected["legs"] == "machine-b" {
		t.Errorf("coverage injected the unchosen alternative over other legs work: %v", injected)
	}
	onlyUnchosen := []model.Exercise{pool[1], pool[3]}
	emptySelection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
	}}
	_, injected = ensureMuscleCoverage(emptySelection, map[string]int{"legs": 0},
		onlyUnchosen, nil, false, nil, nil, resolution.unchosenIDs(), nil)
	if injected["legs"] != "machine-b" {
		t.Errorf("coverage last resort = %v, want machine-b when nothing else serves", injected)
	}
	filter := newCandidateFilter(selection, nil, nil, nil)
	filter.deprioritized = resolution.unchosenIDs()
	if ex, ok := pickPrimary(pool, "legs", filter); !ok || ex.ID == "machine-b" {
		t.Errorf("pickPrimary = %v %v, want a legs candidate other than the unchosen reading", ex.ID, ok)
	}

	// a separate explicit element on machine-b protects it.
	separate := pipeline.ExplicitElement{
		Kind: "finisher", Mention: "machine b", Name: "Machine B Walk",
		ExerciseID: "machine-b", Source: "request", Rank: rankRequest, Matched: true,
	}
	resolution = resolveElements(
		[]pipeline.ExplicitElement{alternativeOpenerElement(), separate}, req, false, nil)
	if len(resolution.unchosen) != 0 {
		t.Errorf("unchosen = %+v, want none when a separate element pins machine-b", resolution.unchosen)
	}
	if len(resolution.pins) != 2 {
		t.Errorf("pins = %+v, want opener and finisher", resolution.pins)
	}

	// an explicit program is literal: no unchosen record.
	resolution = resolveElements([]pipeline.ExplicitElement{alternativeOpenerElement()}, req, true, nil)
	if len(resolution.unchosen) != 0 || len(resolution.pins) != 0 {
		t.Errorf("explicit program resolution = %+v, want no pins and no unchosen", resolution)
	}
}

// A dropped pin with asked minutes returns as one bout at those
// minutes, never as a short duration multiplied by repeats.
func TestEnforceSoftPinLoadMinutesSingleBout(t *testing.T) {
	pool := alternativeFixturePool()
	req := TrainingGenerationRequest{WorkExercises: pool, ElementCatalog: pool}
	finisher := pipeline.ExplicitElement{
		Kind: "finisher", Mention: "machine b", Name: "Machine B Walk",
		ExerciseID: "machine-b", Source: "request", Rank: rankRequest,
		Minutes: 8, Matched: true,
	}
	resolution := resolveElements([]pipeline.ExplicitElement{finisher}, req, false, nil)
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
		Type:   "work",
		Blocks: []pipeline.ProgrammedBlock{{Repeats: 2, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "push-up", Reps: 10}}}},
	}}}
	enforceSoftPinLoad(&load, resolution, survivalGuard{})
	last := load.Routines[0].Blocks[len(load.Routines[0].Blocks)-1]
	if last.Repeats != 1 || len(last.Activities) != 1 ||
		last.Activities[0].ExerciseID != "machine-b" || last.Activities[0].Duration != 480 {
		t.Errorf("re-added finisher block = %+v, want 480s x1", last)
	}
}

// The rebalance after the opener restore extends a long bout's
// duration instead of adding a repeat, and the opener pin keeps
// its asked minutes.
func TestRestoreOpenerRebalanceExtendsLongBout(t *testing.T) {
	pool := alternativeFixturePool()
	req := TrainingGenerationRequest{WorkExercises: pool, ElementCatalog: pool}
	resolution := resolveElements([]pipeline.ExplicitElement{alternativeOpenerElement()}, req, false, nil)
	training := &model.Training{Routines: []model.Routine{{
		Type: "work",
		Blocks: []model.Block{
			{Repeats: 2, Activities: []model.Activity{{ExerciseID: "machine-a", Duration: 455}}},
			{Repeats: 1, Rest: 180, Activities: []model.Activity{{ExerciseID: "machine-b", Duration: 635, Rest: 180}}},
			{Repeats: 2, Rest: 60, Activities: []model.Activity{{ExerciseID: "leg-press", Reps: 10, Rest: 60}}},
		},
	}}}
	restoreOpenerDuration(training, resolution, 45)
	blocks := training.Routines[0].Blocks
	if blocks[0].Repeats != 1 || blocks[0].Activities[0].Duration != 600 {
		t.Errorf("opener = %+v, want 600s x1", blocks[0])
	}
	if blocks[1].Repeats != 1 {
		t.Errorf("long bout repeats = %d, want 1 (duration extends, repeats do not)", blocks[1].Repeats)
	}
}

// Readiness scaling skips the opener pin: its minutes are the
// explicit ask, the work around it scales.
func TestReadinessScalingSkipsOpenerPin(t *testing.T) {
	pool := alternativeFixturePool()
	req := TrainingGenerationRequest{WorkExercises: pool, ElementCatalog: pool}
	resolution := resolveElements([]pipeline.ExplicitElement{alternativeOpenerElement()}, req, false, nil)
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{{
		Type: "work",
		Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "machine-a", Duration: 600}}},
			{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "machine-b", Duration: 840}}},
		},
	}}}
	scaled, _, applied := applyReadinessScaling(load,
		pipeline.HealthAssessment{VolumeModifier: 0.76, IntensityModifier: 0.84},
		resolution.openerPinIDs(), 10)
	if !applied {
		t.Fatal("readiness scaling did not apply")
	}
	if got := scaled.Routines[0].Blocks[0].Activities[0].Duration; got != 600 {
		t.Errorf("opener duration = %d, want the asked 600 unscaled", got)
	}
	if got := scaled.Routines[0].Blocks[1].Activities[0].Duration; got >= 840 {
		t.Errorf("work duration = %d, want scaled below 840", got)
	}
}

// Goal inference excludes the gym prompt: a gym-only derivation
// derives no goal even when the decision model would answer one,
// and the summary carries its lower rank without contradicting
// the declared goals or equipment.
func TestDeriveGymPromptIsNotGoalEvidence(t *testing.T) {
	installProviders(t, staticLLM(`{"elements":[]}`))
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"goal:fat-loss":        {Noul: 0.95},
		"equipment:machine-a":  {Noul: 0.9},
		"equipment:machine-b":  {Noul: 0.9},
		"methodology":          {Choice: "auto"},
		"type":                 {Choice: "auto"},
		"explicit_program":     {Noul: 0.1},
		"skip_warmup_cooldown": {Noul: 0.1},
	}, noul: 0.1}
	installFakeDecisionClient(t, fake)

	derived, step, err := DeriveFreeTextParams(context.Background(), DeriveRequest{
		Correlator: fixtureCorrelator(nil),
		GymPrompt:  "open every session here with ten minutes on machine a or machine b",
		Declared: DeclaredParams{
			Goals:     []string{"hypertrophy", "posture"},
			Equipment: []string{"machine-a", "machine-b", "leg-press"},
		},
		Methodologies:  []model.Methodology{{ID: "circuit", Name: "Circuit"}},
		AllGoals:       []model.Goal{{ID: "hypertrophy"}, {ID: "posture"}, {ID: "fat-loss"}},
		ValidMuscles:   []string{"legs", "chest"},
		ValidEquipment: []string{"machine-a", "machine-b"},
	})
	if err != nil {
		t.Fatalf("DeriveFreeTextParams: %v", err)
	}
	if len(derived.Goals) != 0 {
		t.Errorf("derived goals = %v, want none from the gym prompt alone", derived.Goals)
	}
	for _, call := range fake.calls {
		for _, q := range call {
			if strings.HasPrefix(q.ID, "goal:") {
				t.Errorf("goal question %q asked on a gym-only derivation", q.ID)
			}
		}
	}
	if strings.Contains(derived.Summary, "fat-loss") || strings.Contains(derived.Summary, "Goals:") {
		t.Errorf("summary = %q, want no derived goal contradicting the declared goals", derived.Summary)
	}
	if strings.Contains(derived.Summary, "Equipment:") {
		t.Errorf("summary = %q, want no equipment line narrowing the declared equipment", derived.Summary)
	}
	if !strings.HasPrefix(derived.Summary, gymOnlySummaryLabel) &&
		!strings.HasPrefix(derived.Summary, "Gym prompt (lower rank") {
		t.Errorf("summary = %q, want a lower-rank label, never a bare user request", derived.Summary)
	}
	notes := strings.Join(step.DM.Data().Notes, " ")
	if !strings.Contains(notes, "no goal derived") {
		t.Errorf("step notes = %q, want the goal exclusion recorded", notes)
	}
}

// With a request of the day plus a gym prompt, the goal battery
// runs on a state that excludes the gym prompt, while the main
// battery still reads it.
func TestDeriveGoalStateExcludesGymPrompt(t *testing.T) {
	installProviders(t, staticLLM(`{"elements":[]}`))
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"goal:hypertrophy": {Noul: 0.9},
		"goal:fat-loss":    {Noul: 0.1},
		"methodology":      {Choice: "auto"},
		"type":             {Choice: "auto"},
	}, noul: 0.1}
	installFakeDecisionClient(t, fake)

	derived, _, err := DeriveFreeTextParams(context.Background(), DeriveRequest{
		Correlator:    fixtureCorrelator(nil),
		FreeText:      "build muscle today",
		GymPrompt:     "open every session here on machine a or machine b",
		Declared:      DeclaredParams{Goals: []string{"hypertrophy", "posture"}},
		Methodologies: []model.Methodology{{ID: "circuit", Name: "Circuit"}},
		AllGoals:      []model.Goal{{ID: "hypertrophy"}, {ID: "fat-loss"}},
		ValidMuscles:  []string{"legs"},
	})
	if err != nil {
		t.Fatalf("DeriveFreeTextParams: %v", err)
	}
	if len(derived.Goals) != 1 || derived.Goals[0] != "hypertrophy" {
		t.Errorf("derived goals = %v, want hypertrophy from today's request", derived.Goals)
	}
	var goalState, mainState string
	for i, call := range fake.calls {
		for _, q := range call {
			if strings.HasPrefix(q.ID, "goal:") {
				goalState = fake.lastStates[i]
			}
			if q.ID == "methodology" {
				mainState = fake.lastStates[i]
			}
		}
	}
	if goalState == "" || strings.Contains(goalState, "machine a or machine b") {
		t.Errorf("goal state = %q, want the gym prompt excluded", goalState)
	}
	if !strings.Contains(goalState, "build muscle today") {
		t.Errorf("goal state = %q, want today's request", goalState)
	}
	if !strings.Contains(mainState, "machine a or machine b") {
		t.Errorf("main state = %q, want the gym prompt for its legitimate uses", mainState)
	}
	if strings.Contains(derived.Summary, "Goals:") {
		t.Errorf("summary = %q, want no goal line over the declared goals", derived.Summary)
	}
}

// The summary sanitizer drops contradicting segments and keeps
// restatements, the request words and the gym tail.
func TestSanitizeDerivedSummary(t *testing.T) {
	summary := "Goals: fat-loss. Equipment: machine-a, machine-b. Type: machines_cables" +
		"\n\nGym prompt (lower rank than today's request): open on machine a or machine b"
	got := SanitizeDerivedSummary(summary, DeclaredParams{
		Goals: []string{"hypertrophy", "posture"}, Equipment: []string{"machine-a", "machine-b"},
	})
	if strings.Contains(got, "fat-loss") {
		t.Errorf("sanitized = %q, want the contradicting goal dropped", got)
	}
	if !strings.Contains(got, "Equipment: machine-a, machine-b") {
		t.Errorf("sanitized = %q, want the restated equipment kept", got)
	}
	if !strings.Contains(got, "Gym prompt") {
		t.Errorf("sanitized = %q, want the gym tail kept", got)
	}
}

// The judge state marks chosen and unchosen readings, a finisher
// pin counts as pinned, and the feedback names the unchosen
// alternative as not free work.
func TestJudgeAlternativeRoles(t *testing.T) {
	in := judgeFixtureInput()
	in.Elements = []pipeline.ExplicitElement{
		{
			Kind: "opener", Mention: "machine a", Name: "Machine A Walk",
			ExerciseID: "machine-a", Source: "gym", Rank: rankGym, Minutes: 10, Matched: true,
			Alternatives: []pipeline.ElementAlternative{{
				Mention: "machine b", Name: "Machine B Walk",
				ExerciseID: "machine-b", Matched: true,
			}},
		},
		{
			Kind: "finisher", Mention: "push-up", Name: "Push-Up",
			ExerciseID: "push-up", Source: "request", Rank: rankRequest, Matched: true,
		},
	}
	state := judgeState(in)
	for _, want := range []string{
		"chosen: Machine A Walk (machine-a)",
		"unchosen alternative, not asked for in addition: Machine B Walk (machine-b)",
		"PINNED EXERCISES",
		"push-up",
	} {
		if !strings.Contains(state, want) {
			t.Errorf("judge state missing %q:\n%s", want, state)
		}
	}
	if pins := in.pinnedExercises(); pins["push-up"].Kind != "finisher" {
		t.Errorf("pins = %v, want the finisher pinned", pins)
	}
	feedback := JudgeFeedback(nil, in)
	if !strings.Contains(feedback, "unchosen alternative is not free work") {
		t.Errorf("feedback = %q, want the unchosen alternative named", feedback)
	}
	question := judgeCriterionSpecs[pipeline.CriterionExplicitAdherence].question
	if !strings.Contains(question, "unchosen alternative present") {
		t.Errorf("adherence question missing the unchosen-alternative clause")
	}
}

// Integration regression for the whole filone: a gym opener with
// an unchosen alternative, declared hypertrophy/posture goals and
// a derived summary that contradicts them. The generation must
// open on the chosen reading at its asked minutes, never program
// the unchosen reading, and no downstream prompt or decision
// state may carry the contradicting derived goal.
func TestGenTrainingDAGAlternativeAndDeclaredGoalsRegression(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"muscle:legs":  {Score: 1.2},
		"muscle:chest": {Score: 1.0},
		"muscle:back":  {Score: 1.0},
		"muscle:core":  {Score: 0.8},
	}}
	installFakeDecisionClient(t, fake)
	base := dagLLM()
	var prompts []string
	draft := harnessFixtureDraft()
	draft.Selection.Exercises = append([]pipeline.SelectedExercise{
		{ExerciseID: "machine-a", Phase: "work", Rationale: "opener"},
	}, draft.Selection.Exercises...)
	for i := range draft.Selection.Exercises {
		if draft.Selection.Exercises[i].ExerciseID == "squat" {
			draft.Selection.Exercises[i].ExerciseID = "leg-press"
		}
	}
	draft.Load.Routines[1].Blocks[0].Activities[0].ExerciseID = "leg-press"
	draft.Load.Routines[1].Blocks = append([]pipeline.ProgrammedBlock{
		{Repeats: 1, Activities: []pipeline.ProgrammedActivity{
			{ExerciseID: "machine-a", Duration: 600},
		}},
	}, draft.Load.Routines[1].Blocks...)
	installProviders(t, &fakeLLM{model: "dag-fake", toolDraft: &draft, onToolPrompt: func(system, user string) {
		prompts = append(prompts, system+"\n"+user)
	}, handler: func(p model.LLMPrompt) (string, error) {
		prompts = append(prompts, p.System+"\n"+p.User)
		return base.handler(p)
	}})

	req := dagFixtures(t)
	req.Goals = []model.Goal{{ID: "hypertrophy"}, {ID: "posture"}}
	req.WorkExercises = append(alternativeFixturePool(), req.WorkExercises...)
	req.ElementCatalog = req.WorkExercises
	req.EquipmentIDs = []string{"machine-a", "machine-b", "leg-press", "barbell"}
	req.Type = "machines_cables"
	req.GymPrompt = "open every session here with ten minutes on machine a or machine b"
	summary := "Goals: fat-loss. Equipment: machine-a, machine-b" +
		"\n\nGym prompt (lower rank than today's request): " + req.GymPrompt
	req.UserPrompt = summary
	req.Derived = &pipeline.DerivedParams{
		Summarizable: pipeline.Summarizable{Summary: summary},
		Goals:        []string{"fat-loss"},
		Elements:     []pipeline.ExplicitElement{alternativeOpenerElement()},
	}

	training, _, err := GenTrainingDAG(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("GenTrainingDAG: %v", err)
	}
	var workBlocks []model.Block
	for _, routine := range training.Routines {
		if routine.Type == "work" {
			workBlocks = routine.Blocks
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if activity.ExerciseID == "machine-b" {
					t.Errorf("unchosen alternative programmed as work: %+v", block)
				}
				if activity.Duration >= model.LongDurationSeconds && block.Repeats > 1 &&
					activity.ExerciseID == "machine-a" {
					t.Errorf("opener bout multiplied by repeats: %+v", block)
				}
			}
		}
	}
	if len(workBlocks) == 0 || len(workBlocks[0].Activities) != 1 ||
		workBlocks[0].Activities[0].ExerciseID != "machine-a" ||
		workBlocks[0].Activities[0].Duration != 600 || workBlocks[0].Repeats != 1 {
		t.Errorf("first work block = %+v, want the chosen opener at 600s x1", workBlocks)
	}
	for _, prompt := range prompts {
		if strings.Contains(prompt, "fat-loss") {
			t.Errorf("downstream prompt carries the contradicting derived goal:\n%s", prompt)
		}
	}
	for _, state := range fake.lastStates {
		if strings.Contains(state, "fat-loss") {
			t.Errorf("decision state carries the contradicting derived goal:\n%s", state)
		}
	}
	joined := strings.Join(prompts, "\n")
	if !strings.Contains(joined, "Alternative not chosen") {
		t.Error("selection/load prompts never mark the unchosen alternative")
	}
}

// Cycle 041 regression: the gym prompt's standing opener, an
// explicit machine choice for today, and named exercises
// together. The explicit pick fills the gym opener slot inside
// the session: one opener pin at the asked minutes, the gym
// reading absorbed and unchosen (never a second cardio
// exercise), the named pins intact, and the gate passes the
// program that opens on the pick within the declared shape.
func TestGymOpenerExplicitChoiceAndNamedPins(t *testing.T) {
	pool := alternativeFixturePool()
	req := TrainingGenerationRequest{WorkExercises: pool, ElementCatalog: pool}
	elements := []pipeline.ExplicitElement{
		{
			Kind: "opener", Mention: "machine b", Name: "Machine B Walk",
			ExerciseID: "machine-b", EquipmentID: "machine-b",
			Source: "request", Rank: rankRequest, Minutes: 5, Matched: true,
		},
		{
			Kind: "exercise", Mention: "leg press", Name: "Leg Press",
			ExerciseID: "leg-press", Source: "request", Rank: rankRequest, Matched: true,
		},
		{
			Kind: "exercise", Mention: "push-up", Name: "Push-Up",
			ExerciseID: "push-up", Source: "request", Rank: rankRequest, Matched: true,
		},
		alternativeOpenerElement(),
	}
	resolution := resolveElements(elements, req, false, nil)
	var opener *softPin
	pinnedIDs := make(map[string]bool)
	for i := range resolution.pins {
		pin := &resolution.pins[i]
		pinnedIDs[pin.exercise.ID] = true
		if pin.element.Kind == "opener" {
			if opener != nil {
				t.Fatalf("two opener pins: %+v", resolution.pins)
			}
			opener = pin
		}
	}
	if opener == nil || opener.exercise.ID != "machine-b" || opener.element.Minutes != 5 {
		t.Fatalf("opener pin = %+v, want machine-b at the asked 5 minutes", opener)
	}
	if pinnedIDs["machine-a"] {
		t.Errorf("gym reading pinned as a second cardio exercise: %+v", resolution.pins)
	}
	if !pinnedIDs["leg-press"] || !pinnedIDs["push-up"] {
		t.Errorf("named pins = %v, want leg-press and push-up intact", pinnedIDs)
	}
	if !resolution.unchosenIDs()["machine-a"] {
		t.Errorf("unchosen = %+v, want the gym reading marked unchosen", resolution.unchosen)
	}
	for _, element := range resolution.elements {
		if element.Source == "gym" && element.ExerciseID != "" {
			t.Errorf("absorbed gym opener keeps pin identity %q for the gate", element.ExerciseID)
		}
	}

	// the finished program: opener inside the session at its
	// minutes, then the named pair inside the declared shape.
	in := JudgeInput{
		DurationMinutes: 40,
		Elements:        resolution.elements,
		Conflicts:       resolution.conflicts,
		Exercises: map[string]model.Exercise{
			"machine-a": pool[0], "machine-b": pool[1],
			"leg-press": pool[2], "push-up": pool[3],
		},
		EquipmentIDs:       []string{"machine-a", "machine-b"},
		ActivitiesPerBlock: model.CountRange{Min: 2, Max: 2},
		BlockRepeats:       model.CountRange{Min: 3, Max: 4},
		Training: &model.Training{Routines: []model.Routine{{
			Type: "work",
			Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{
					{ExerciseID: "machine-b", Duration: 300},
				}},
				{Repeats: 3, Activities: []model.Activity{
					{ExerciseID: "leg-press", Reps: 8},
					{ExerciseID: "push-up", Reps: 8},
				}},
			},
		}}},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("gate = %+v, want pass with the opener inside the session", gate)
	}
}
