package llm

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// fakeDecisionClient is a dm.Client returning canned answers, so the
// decision nodes run deterministically in unit tests. It lives here and
// nowhere else: production code never sees it.
type fakeDecisionClient struct {
	answers    map[string]dm.Answer
	noul       float64 // default probability for noul questions without a canned answer
	err        error   // returned by Decide instead of answers, when set
	calls      [][]dm.Question
	lastStates []string
}

func (f *fakeDecisionClient) Decide(_ context.Context, state string, questions []dm.Question) (*dm.Result, error) {
	f.calls = append(f.calls, questions)
	f.lastStates = append(f.lastStates, state)
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]dm.Answer, len(questions))
	for _, q := range questions {
		if a, ok := f.answers[q.ID]; ok {
			a.Kind = q.Kind
			out[q.ID] = a
			continue
		}
		switch q.Kind {
		case dm.KindNoul:
			out[q.ID] = dm.Answer{Kind: q.Kind, Noul: f.noul}
		case dm.KindScore:
			out[q.ID] = dm.Answer{Kind: q.Kind, Score: 0}
		case dm.KindChoice:
			first := ""
			for id := range q.Options {
				if first == "" || id < first {
					first = id
				}
			}
			out[q.ID] = dm.Answer{Kind: q.Kind, Choice: first}
		}
	}
	return &dm.Result{
		Model:   "typesafe/jev-1.13",
		Answers: out,
		Usage:   dm.Usage{InputTokens: 42, Cost: 0.001},
	}, nil
}

func installFakeDecisionClient(t *testing.T, fake *fakeDecisionClient) {
	t.Helper()
	prev := decisionClient
	decisionClient = fake
	t.Cleanup(func() { decisionClient = prev })
}

func TestDecideChunksAndMerges(t *testing.T) {
	fake := &fakeDecisionClient{noul: 0.9}
	installFakeDecisionClient(t, fake)

	questions := make([]dm.Question, 0, 40)
	for i := range 40 {
		questions = append(questions, dm.Question{
			ID:           "q" + strings.Repeat("x", i+1),
			Kind:         dm.KindNoul,
			Instructions: "claim",
		})
	}

	answers, step, err := decide(context.Background(), "", "some state", questions)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(answers) != 40 {
		t.Errorf("answers = %d, want 40", len(answers))
	}
	if len(fake.calls) != 2 {
		t.Errorf("client calls = %d, want 2 chunks", len(fake.calls))
	}
	if step.Kind != model.StepKindDM {
		t.Errorf("step kind = %q, want dm", step.Kind)
	}
	payload := step.DM.Data()
	if payload.Model != "typesafe/jev-1.13" || payload.Usage.InputTokens != 84 || len(payload.Questions) != 40 || len(payload.Answers) != 40 {
		t.Errorf("payload = model %q tokens %d questions %d answers %d, want merged step",
			payload.Model, payload.Usage.InputTokens, len(payload.Questions), len(payload.Answers))
	}
	if payload.StateHash == "" || payload.State != "some state" {
		t.Errorf("payload state/hash missing: %+v", payload)
	}
}

func TestDecideNoQuestionsSkipsClient(t *testing.T) {
	fake := &fakeDecisionClient{}
	installFakeDecisionClient(t, fake)

	answers, step, err := decide(context.Background(), "", "state", nil)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(answers) != 0 || len(fake.calls) != 0 {
		t.Errorf("answers %d calls %d, want none", len(answers), len(fake.calls))
	}
	if step.DM.Data().State != "state" {
		t.Errorf("step should still record the state, got %+v", step.DM.Data())
	}
}

func TestModifierAt(t *testing.T) {
	table := []float64{1.0, 0.9, 0.8}
	if got := modifierAt(table, -1); got != 1.0 {
		t.Errorf("below range = %v, want 1.0", got)
	}
	if got := modifierAt(table, 5); got != 0.8 {
		t.Errorf("above range = %v, want 0.8", got)
	}
	if got := modifierAt(table, 0.5); got < 0.949 || got > 0.951 {
		t.Errorf("midpoint = %v, want ~0.95", got)
	}
}

func TestHealthNodeShortCircuit(t *testing.T) {
	result, step, err := runHealthNode(context.Background(), "", nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHealthNode: %v", err)
	}
	if result.VolumeModifier != 1.0 || result.IntensityModifier != 1.0 {
		t.Errorf("modifiers = %v/%v, want 1.0/1.0", result.VolumeModifier, result.IntensityModifier)
	}
	if step.Kind != model.StepKindDM {
		t.Errorf("step kind = %q, want dm", step.Kind)
	}
}

func TestHealthNodeDecision(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"recovery":      {Score: 3.0},
		"extend_warmup": {Noul: 0.9},
	}}
	installFakeDecisionClient(t, fake)

	snapshot := &model.HealthSnapshot{
		SleepHours: 5.5, SleepBaseline: 7.5, SleepDeviation: -26, SleepPresent: true,
		BaselineDays: 14,
	}
	result, step, err := runHealthNode(context.Background(), "", snapshot, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHealthNode: %v", err)
	}
	if result.VolumeModifier != 0.7 || result.IntensityModifier != 0.8 {
		t.Errorf("modifiers at score 3 = %v/%v, want 0.7/0.8", result.VolumeModifier, result.IntensityModifier)
	}
	if !result.ExtendWarmup {
		t.Error("extend warmup = false, want true at noul 0.9")
	}
	if !strings.Contains(result.Rationale, "significantly fatigued") {
		t.Errorf("rationale = %q, want level label", result.Rationale)
	}
	if step.DM.Data().Model != "typesafe/jev-1.13" {
		t.Errorf("step model = %q, want the fake's model", step.DM.Data().Model)
	}
}

func TestConstraintsNodeShortCircuit(t *testing.T) {
	result, _, err := runConstraintsNode(context.Background(), "", []model.Profile{{FirstName: "A"}}, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runConstraintsNode: %v", err)
	}
	if len(result.ContraindicatedPatterns) != 0 || len(result.Accommodations) != 0 {
		t.Errorf("result = %+v, want empty", result)
	}
}

func TestConstraintsNodeDecision(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"pattern:deep-knee-flexion":        {Noul: 0.92},
		"pattern:overhead-pressing":        {Noul: 0.2},
		"accommodation:reduce-squat-depth": {Noul: 0.8},
	}, noul: 0.1}
	installFakeDecisionClient(t, fake)

	profile := model.Profile{
		Data: datatypes.JSON(`{"injuries":[{"description":"torn ACL","year":2023}],"limitations":["knee instability"]}`),
	}
	result, _, err := runConstraintsNode(context.Background(), "", []model.Profile{profile}, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runConstraintsNode: %v", err)
	}
	if len(result.ContraindicatedPatterns) != 1 || result.ContraindicatedPatterns[0] != "deep knee flexion" {
		t.Errorf("patterns = %v, want [deep knee flexion]", result.ContraindicatedPatterns)
	}
	if len(result.Accommodations) != 1 || result.Accommodations[0] != "reduce squat depth" {
		t.Errorf("accommodations = %v, want [reduce squat depth]", result.Accommodations)
	}
	if result.Summary == "no movement restrictions" || result.Summary == "" {
		t.Errorf("summary = %q, want a restriction summary", result.Summary)
	}
}

func TestMatchMovements(t *testing.T) {
	matched := matchMovements(
		"3 rounds: 10 pull-up, 15 push-up, then squat jumps",
		nil,
		[]MovementCandidate{
			{Name: "Pull Up"},
			{Name: "Push Up"},
			{Name: "Incline Push Up"},
			{Name: "Squat"},
			{Name: "Squat Jump"},
			{Name: "Deadlift"},
		},
	)
	want := map[string]bool{"Pull Up": true, "Push Up": true, "Squat Jump": true}
	if len(matched) != len(want) {
		t.Fatalf("matched = %v, want keys of %v", matched, want)
	}
	for _, m := range matched {
		if !want[m] {
			t.Errorf("unexpected match %q", m)
		}
	}
}

// an Italian article names its movements in Italian: the catalog aliases
// must still pin them, returning canonical names (regression: a Spider-Man
// program article pinned only the two movements it spelled in English,
// and the delivered session silently lost pull-ups, dips and sit-ups).
func TestMatchMovementsItalianAliases(t *testing.T) {
	article := "Il Ladder prevede 1 trazione alla sbarra, 2 dip su parallele, " +
		"3 push-up, 4 addominali e 5 air squat, salendo fino a 10-20-30-40-50."
	matched := matchMovements(
		"replica questo allenamento",
		[]string{article},
		[]MovementCandidate{
			{Name: "Pull-Up", Aliases: []string{"trazioni", "trazioni alla sbarra"}},
			{Name: "Chest Dip", Aliases: []string{"dip", "parallele", "petto dip"}},
			{Name: "3/4 Sit-Up", Aliases: []string{"addominali"}},
			{Name: "Push-Up", Aliases: []string{"piegamenti", "flessioni"}},
			{Name: "Air Squat", Aliases: []string{"squat a corpo libero"}},
			{Name: "Deadlift", Aliases: []string{"stacco da terra"}},
		},
	)
	want := map[string]bool{
		"Pull-Up": true, "Chest Dip": true, "3/4 Sit-Up": true,
		"Push-Up": true, "Air Squat": true,
	}
	if len(matched) != len(want) {
		t.Fatalf("matched = %v, want keys of %v", matched, want)
	}
	for _, m := range matched {
		if !want[m] {
			t.Errorf("unexpected match %q", m)
		}
	}
}

// a long article names far more than it programs: scaling asides,
// examples, and a title that collides with catalog names. Only the
// movements the programs actually prescribe — contiguous, recurring
// or inside a rep scheme — may pin; scattered co-occurrence and
// one-off mentions must not (regression: a Spider-Man program article
// pinned spider curls and L-sit variants matched from transliterated
// aliases and stray words, and the dip fell out of the pin cap).
func TestMatchMovementsNoisyArticle(t *testing.T) {
	article := "L'allenamento a corpo libero di Spider-Man. " +
		"Primo programma: timer di 20 minuti, più round possibili di 5 trazioni, " +
		"10 piegamenti e 15 squat a corpo libero; in inglese 5 pull up, 10 push up " +
		"e 15 air squat. Varianti facilitate: trazioni orizzontali al TRX, " +
		"piegamenti sulle ginocchia, squat box con una panca dietro. " +
		"Secondo programma: 1 trazione alla sbarra, 2 dip, 3 push-up, 4 addominali " +
		"e 5 squat; si sale fino a 10 trazioni, 20 dip, 30 push-up, 40 addominali " +
		"e 50 squat, poi si ridiscende fino a 1. Esecuzione: 1 trazione alla " +
		"sbarra, 2 dip, 3 piegamenti, 4 sit-up, 5 squat. " +
		"Scalare: dip facilitati su panca o box, crunch a terra, box squat. " +
		"Personalizzare: elastici per le trazioni, esercizi monoarto come " +
		"one arm push up e one arm pull up, manubri tra le gambe come zavorra."
	matched := matchMovements(
		"replica l'allenamento di questo articolo",
		[]string{article},
		[]MovementCandidate{
			{Name: "Pull-Up", Aliases: []string{"trazioni", "trazioni alla sbarra"}},
			{Name: "Chest Dip", Aliases: []string{"dip", "parallele", "petto dip"}},
			{Name: "3/4 Sit-Up", Aliases: []string{"addominali"}},
			{Name: "Push-Up", Aliases: []string{"piegamenti", "flessioni"}},
			{Name: "Air Squat", Aliases: []string{"squat a corpo libero"}},
			{Name: "Cable Spider Curl", Aliases: []string{"cavo spider curl", "трос spider сгибание"}},
			{Name: "Dumbbell Spider Curl", Aliases: []string{"manubrio spider curl", "гантель spider сгибание"}},
			{Name: "L-Pull-Up", Aliases: []string{"l trazione su", "l тяга вверх"}},
			{Name: "L-Sit", Aliases: []string{"l seduta", "l сидя"}},
			{Name: "Ring L-Sit", Aliases: []string{"anello l seduta", "кольцо l сидя"}},
			{Name: "Spider Crawl Push Up", Aliases: []string{"spider strisciata spinta su", "spider ползание жим вверх"}},
			{Name: "One Arm Push Up", Aliases: []string{"spinta su un braccio"}},
			{Name: "Crunch Floor", Aliases: []string{"crunch a terra"}},
		},
	)
	want := map[string]bool{
		"Pull-Up": true, "Chest Dip": true, "3/4 Sit-Up": true,
		"Push-Up": true, "Air Squat": true,
	}
	if len(matched) != len(want) {
		t.Fatalf("matched = %v, want keys of %v", matched, want)
	}
	for _, m := range matched {
		if !want[m] {
			t.Errorf("unexpected match %q", m)
		}
	}
}

func TestDeriveNodeDecision(t *testing.T) {
	installProviders(t, staticLLM(`{"elements":[]}`))
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"methodology":        {Choice: "circuit"},
		"type":               {Choice: "free_weights"},
		"goal:hypertrophy":   {Noul: 0.9},
		"muscle:chest":       {Noul: 0.8},
		"equipment:dumbbell": {Noul: 0.7},
		"flag:plyometric":    {Noul: 0.9},
		"explicit_program":   {Noul: 0.95},
	}, noul: 0.1}
	installFakeDecisionClient(t, fake)

	derived, step, err := DeriveFreeTextParams(context.Background(), DeriveRequest{
		Correlator:         fixtureCorrelator(nil),
		FreeText:           "allenamento a circuito con 10 pull-up e 20 push-up",
		Methodologies:      []model.Methodology{{ID: "circuit", Name: "Circuit", Description: "rounds"}, {ID: "strength", Name: "Strength", Description: "heavy"}},
		AllGoals:           []model.Goal{{ID: "hypertrophy", Description: "muscle mass"}, {ID: "endurance", Description: "stamina"}},
		ValidMuscles:       []string{"chest", "legs"},
		ValidEquipment:     []string{"dumbbell", "barbell"},
		ValidTypes:         []model.ExerciseType{{ID: "free_weights", Aliases: []string{"free weights", "pesi liberi"}}, {ID: "bodyweight", Aliases: []string{"bodyweight", "corpo libero"}}},
		ValidFlags:         []model.ExerciseFlag{{ID: "plyometric", Aliases: []string{"plyometric", "pliometrico"}}, {ID: "ballistic", Aliases: []string{"ballistic", "balistico"}}},
		MovementCandidates: []MovementCandidate{{Name: "Pull Up"}, {Name: "Push Up"}, {Name: "Squat"}},
	})
	if err != nil {
		t.Fatalf("DeriveFreeTextParams: %v", err)
	}
	if derived.Methodology != "circuit" {
		t.Errorf("methodology = %q, want circuit", derived.Methodology)
	}
	if derived.Type != "free_weights" {
		t.Errorf("type = %q, want free_weights", derived.Type)
	}
	if len(derived.Flags) != 1 || derived.Flags[0] != "plyometric" {
		t.Errorf("flags = %v, want [plyometric]", derived.Flags)
	}
	if len(derived.Goals) != 1 || derived.Goals[0] != "hypertrophy" {
		t.Errorf("goals = %v, want [hypertrophy]", derived.Goals)
	}
	if len(derived.Muscles) != 1 || derived.Muscles[0] != "chest" {
		t.Errorf("muscles = %v, want [chest]", derived.Muscles)
	}
	if len(derived.Equipment) != 1 || derived.Equipment[0] != "dumbbell" {
		t.Errorf("equipment = %v, want [dumbbell]", derived.Equipment)
	}
	if !derived.ExplicitProgram || len(derived.Movements) != 2 {
		t.Errorf("explicit = %v movements = %v, want explicit with 2 movements", derived.ExplicitProgram, derived.Movements)
	}
	if !strings.Contains(derived.Summary, "Methodology: circuit") || !strings.Contains(derived.Summary, "pull-up") {
		t.Errorf("summary = %q, want derivation + request words", derived.Summary)
	}
	if !strings.Contains(derived.Summary, "Type: free_weights") || !strings.Contains(derived.Summary, "Flags: plyometric") {
		t.Errorf("summary = %q, want type and flags", derived.Summary)
	}
	if step.Kind != model.StepKindDM {
		t.Errorf("step kind = %q, want dm", step.Kind)
	}
}

func TestMuscleTargetingNodeDecision(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"muscle:back":  {Score: 1.9},
		"muscle:chest": {Score: 1.0},
		"muscle:legs":  {Score: 0.1},
	}}
	installFakeDecisionClient(t, fake)

	result, _, err := runMuscleTargetingNode(context.Background(), "",
		nil, nil, nil, nil,
		map[string]int{"back": 12, "chest": 10, "legs": 14},
		pipeline.ConstraintExtraction{}, pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		pipeline.HistoryAnalysis{}, "", false, NodeKnowledge{}, NewKnowledgeTracker(), nil, nil,
	)
	if err != nil {
		t.Fatalf("runMuscleTargetingNode: %v", err)
	}
	if len(result.PrimaryMuscles) != 1 || result.PrimaryMuscles[0] != "back" {
		t.Errorf("primary = %v, want [back]", result.PrimaryMuscles)
	}
	if len(result.SecondaryMuscles) != 1 || result.SecondaryMuscles[0] != "chest" {
		t.Errorf("secondary = %v, want [chest]", result.SecondaryMuscles)
	}
	if len(result.AvoidMuscles) != 1 || result.AvoidMuscles[0] != "legs" {
		t.Errorf("avoid = %v, want [legs]", result.AvoidMuscles)
	}
}

// pickTypeRequest builds an auto request whose work pool serves two
// Types: two free-weights exercises and one bodyweight exercise.
func pickTypeRequest() *TrainingGenerationRequest {
	return &TrainingGenerationRequest{
		Goals: []model.Goal{{ID: "hypertrophy", Description: "muscle mass"}},
		WorkExercises: []model.Exercise{
			{ID: "squat", Name: "Squat", Type: "free_weights"},
			{ID: "deadlift", Name: "Deadlift", Type: "free_weights"},
			{ID: "push-up", Name: "Push-Up", Type: "bodyweight"},
		},
		EquipmentIDs:         []string{"dumbbell"},
		FavoriteExercises:    []model.Exercise{{ID: "squat", Name: "Squat", Type: "free_weights"}},
		FavoriteEquipmentIDs: []string{"dumbbell"},
		Methodology:          &model.Methodology{ID: "strength", Name: "Strength"},
		Duration:             45,
		UserPrompt:           "build strength at home",
		Flags:                []string{"plyometric"},
		Muscles:              []string{"chest"},
		ValidTypes: []model.ExerciseType{
			{ID: "free_weights", Aliases: []string{"free weights", "pesi liberi"}},
			{ID: "bodyweight", Aliases: []string{"bodyweight", "corpo libero"}},
		},
	}
}

func pickTypeLayer0() (pipeline.HealthAssessment, pipeline.HistoryAnalysis, pipeline.ConstraintExtraction) {
	return pipeline.HealthAssessment{VolumeModifier: 0.8, IntensityModifier: 0.9, Rationale: "tired"},
		pipeline.HistoryAnalysis{AvoidExercises: []string{"squat"}, RecentIssue: `session "Leg Day" was rated bad`, RecentNames: []string{"Leg Day"}},
		pipeline.ConstraintExtraction{ContraindicatedPatterns: []string{"overhead press"}, Accommodations: []string{"reduce range"}}
}

func TestPickTypeNodeDecision(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"type":     {Choice: "bodyweight"},
		"type:why": {Choice: "goal"},
	}}
	installFakeDecisionClient(t, fake)

	req := pickTypeRequest()
	health, history, constraints := pickTypeLayer0()
	step, err := runPickTypeNode(context.Background(), req, health, history, constraints, false, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runPickTypeNode: %v", err)
	}
	if req.Type != "bodyweight" {
		t.Errorf("type = %q, want bodyweight", req.Type)
	}
	if len(req.WorkExercises) != 1 || req.WorkExercises[0].ID != "push-up" {
		t.Errorf("work pool = %v, want only push-up", req.WorkExercises)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("decision calls = %d, want 1", len(fake.calls))
	}
	if len(fake.calls[0]) != 2 || fake.calls[0][0].ID != "type" || fake.calls[0][1].ID != "type:why" {
		t.Fatalf("questions = %+v, want the type choice plus its why", fake.calls[0])
	}
	if len(fake.calls[0][0].Options) != 2 {
		t.Errorf("type options = %v, want the two servable types", fake.calls[0][0].Options)
	}
	why := fake.calls[0][1]
	if why.Kind != dm.KindChoice {
		t.Errorf("why kind = %q, want choice", why.Kind)
	}
	for _, factor := range []string{"goal", "equipment", "duration", "favorites", "recovery", "methodology"} {
		if _, ok := why.Options[factor]; !ok {
			t.Errorf("why options = %v, missing factor %q", why.Options, factor)
		}
	}
	if !strings.Contains(why.Options["goal"], "hypertrophy") ||
		!strings.Contains(why.Options["duration"], "45 minutes") ||
		!strings.Contains(why.Options["recovery"], "tired") {
		t.Errorf("why options carry no state text: %v", why.Options)
	}
	if step.Kind != model.StepKindDM {
		t.Errorf("step kind = %q, want dm", step.Kind)
	}
	payload := step.DM.Data()
	for _, want := range []string{
		"build strength at home", "hypertrophy", "45 minutes",
		"dumbbell", "free_weights: 2", "bodyweight: 1",
		"Squat (free_weights)", "strength (Strength)", "tired",
		"exercises to avoid: squat", "Leg Day", "overhead press",
		"plyometric", "chest",
	} {
		if !strings.Contains(payload.State, want) {
			t.Errorf("state missing %q:\n%s", want, payload.State)
		}
	}
	if len(payload.Answers) != 2 || payload.Answers[0].Choice != "bodyweight" || payload.Answers[1].Choice != "goal" {
		t.Errorf("answers = %+v, want the bodyweight choice plus the goal why recorded", payload.Answers)
	}
}

func TestPickTypeNodeSingleTypeNoCall(t *testing.T) {
	fake := &fakeDecisionClient{}
	installFakeDecisionClient(t, fake)

	req := pickTypeRequest()
	req.WorkExercises = req.WorkExercises[:2] // free weights only
	health, history, constraints := pickTypeLayer0()
	step, err := runPickTypeNode(context.Background(), req, health, history, constraints, false, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runPickTypeNode: %v", err)
	}
	if len(fake.calls) != 0 {
		t.Errorf("decision calls = %d, want none", len(fake.calls))
	}
	if req.Type != "free_weights" {
		t.Errorf("type = %q, want free_weights", req.Type)
	}
	if len(req.WorkExercises) != 2 {
		t.Errorf("work pool = %d exercises, want 2", len(req.WorkExercises))
	}
	if step.DM.Data().State == "" {
		t.Error("step should still record the state")
	}
}

func TestPickTypeNodeSkips(t *testing.T) {
	cases := map[string]struct {
		mutate   func(*TrainingGenerationRequest)
		explicit bool
		wantType string
		wantPool int
	}{
		"type already set": {
			mutate:   func(req *TrainingGenerationRequest) { req.Type = "bands" },
			wantType: "bands", wantPool: 3,
		},
		"explicit program": {
			mutate:   func(*TrainingGenerationRequest) {},
			explicit: true, wantPool: 3,
		},
		"empty pool": {
			mutate:   func(req *TrainingGenerationRequest) { req.WorkExercises = nil },
			wantPool: 0,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fakeDecisionClient{}
			installFakeDecisionClient(t, fake)

			req := pickTypeRequest()
			tc.mutate(req)
			health, history, constraints := pickTypeLayer0()
			step, err := runPickTypeNode(context.Background(), req, health, history, constraints, tc.explicit, nil, NewKnowledgeTracker())
			if err != nil {
				t.Fatalf("runPickTypeNode: %v", err)
			}
			if len(fake.calls) != 0 {
				t.Errorf("decision calls = %d, want none", len(fake.calls))
			}
			if req.Type != tc.wantType {
				t.Errorf("type = %q, want %q", req.Type, tc.wantType)
			}
			if len(req.WorkExercises) != tc.wantPool {
				t.Errorf("work pool = %d exercises, want %d", len(req.WorkExercises), tc.wantPool)
			}
			if step.Kind != model.StepKindDM {
				t.Errorf("step kind = %q, want dm", step.Kind)
			}
		})
	}
}

func TestPickTypeNodeDecisionError(t *testing.T) {
	fake := &fakeDecisionClient{err: errors.New("decision model unreachable")}
	installFakeDecisionClient(t, fake)

	req := pickTypeRequest()
	health, history, constraints := pickTypeLayer0()
	_, err := runPickTypeNode(context.Background(), req, health, history, constraints, false, nil, NewKnowledgeTracker())
	if err == nil {
		t.Fatal("runPickTypeNode with a failing decision client must fail")
	}
	if req.Type != "" {
		t.Errorf("type = %q, want empty after failure", req.Type)
	}
	if len(req.WorkExercises) != 3 {
		t.Errorf("work pool = %d exercises, want the unfiltered 3", len(req.WorkExercises))
	}
}

// the auto answer to the derivation Type question leaves the Type
// empty: the pick-type step decides it downstream.
func TestDeriveNodeAutoType(t *testing.T) {
	installProviders(t, staticLLM(`{"elements":[]}`))
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"methodology": {Choice: "auto"},
		"type":        {Choice: "auto"},
	}, noul: 0.1}
	installFakeDecisionClient(t, fake)

	derived, _, err := DeriveFreeTextParams(context.Background(), DeriveRequest{
		Correlator:    fixtureCorrelator(nil),
		FreeText:      "allenamento a corpo libero in casa",
		Methodologies: []model.Methodology{{ID: "circuit", Name: "Circuit", Description: "rounds"}},
		ValidTypes:    []model.ExerciseType{{ID: "free_weights", Aliases: []string{"free weights", "pesi liberi"}}, {ID: "bodyweight", Aliases: []string{"bodyweight", "corpo libero"}}},
	})
	if err != nil {
		t.Fatalf("DeriveFreeTextParams: %v", err)
	}
	if derived.Type != "" {
		t.Errorf("type = %q, want empty for the auto answer", derived.Type)
	}
}

func TestHistoryNodeProgressions(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{}}
	installFakeDecisionClient(t, fake)

	trainingID := uuid.New()
	trainings := []model.Training{
		{
			Name: "Push Day",
			Routines: []model.Routine{{Blocks: []model.Block{{Activities: []model.Activity{
				{ExerciseID: "bench-press", WeightKg: 60, Reps: 8},
				{ExerciseID: "squat", WeightKg: 80, Reps: 5},
				{ExerciseID: "deadlift", WeightKg: 100, Reps: 5},
			}}}}},
		},
	}
	feedback := map[uuid.UUID]model.TrainingFeedback{
		trainingID: {},
	}
	// the training carries no id of its own in this fixture; key feedback by its zero id instead
	trainings[0].ID = trainingID
	feedback[trainingID] = model.TrainingFeedback{
		ActivityFeedback: datatypes.JSON(`{"bench-press":"too_easy","squat":"impossible","deadlift":"too_hard"}`),
	}

	result, step, err := runHistoryNode(context.Background(), "", trainings, feedback, nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 0 {
		t.Errorf("avoid = %v, want none: first impossible recalibrates", result.AvoidExercises)
	}
	byExercise := map[string]pipeline.ProgressionSignal{}
	for _, p := range result.Progressions {
		byExercise[p.ExerciseID] = p
	}
	bench, ok := byExercise["bench-press"]
	if !ok || bench.Action != "increase_weight" ||
		float64(bench.FromWeight) != 60 {
		t.Errorf("bench progression = %+v, want increase_weight from 60kg", bench)
	}
	squat, ok := byExercise["squat"]
	if !ok || squat.Action != "decrease_weight" ||
		squat.Signal != "impossible" {
		t.Errorf("squat progression = %+v, want recalibrate decrease", squat)
	}
	deadlift, ok := byExercise["deadlift"]
	if !ok || deadlift.Action != "decrease_weight" ||
		deadlift.Signal != "too_hard" {
		t.Errorf("deadlift progression = %+v, want decrease_weight", deadlift)
	}
	if step.Kind != model.StepKindDM {
		t.Errorf("step kind = %q, want dm", step.Kind)
	}
	if len(result.RecentNames) != 1 || result.RecentNames[0] != "Push Day" {
		t.Errorf("recent names = %v", result.RecentNames)
	}
}

func TestHistoryNodeEmpty(t *testing.T) {
	result, step, err := runHistoryNode(context.Background(), "", nil, nil, nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.Progressions) != 0 || step.Kind != model.StepKindDM {
		t.Errorf("result = %+v step kind %q, want empty dm step", result, step.Kind)
	}
}

// twoProgramsArticle carries two distinct programs under their own
// headings plus prose sections that program nothing. It is a distilled
// paraphrase written for this test, not copied article text.
const twoProgramsArticle = `Allenamento a corpo libero completo
Due schemi diversi per allenarsi senza attrezzi, da scegliere in base
al tempo e al livello. Entrambi lavorano su spinta, trazione, gambe
e addome con movimenti base del calisthenics moderno.

Programma A: il Circuito Veloce
Timer di 20 minuti, più round possibili di 5 trazioni alla sbarra,
10 push-up e 15 air squat, senza pause lunghe tra un round e l'altro.
Il circuito veloce chiede densità: 5 trazioni alla sbarra, 10 push-up
e 15 air squat a ogni giro, restando vicino alla sbarra per non
perdere tempo negli spostamenti durante tutta la seduta a corpo
libero, in palestra oppure a casa propria con un minimo di spazio.

Programma B: la Scala
Si parte da 1 trazione alla sbarra, 2 dip, 3 push-up, 4 addominali
e 5 squat, poi si sale fino a 10 trazioni alla sbarra, 20 dip,
30 push-up, 40 addominali e 50 squat, e infine si ridiscende fino
a 1 trazione alla sbarra, 2 dip, 3 push-up, 4 addominali e 5 squat.
La scala completa dura circa un'ora, con recuperi liberi a
sensazione tra un round e l'altro in base al proprio livello.

Consigli pratici
Dormire bene, mangiare proteine a sufficienza e bere acqua aiuta
il recupero tra una seduta e l'altra, qualunque schema si scelga
per allenarsi con costanza durante la settimana lavorativa intera.`

func programTestCandidates() []MovementCandidate {
	return []MovementCandidate{
		{Name: "Pull-Up", Aliases: []string{"trazioni", "trazioni alla sbarra"}},
		{Name: "Chest Dip", Aliases: []string{"dip", "parallele", "petto dip"}},
		{Name: "3/4 Sit-Up", Aliases: []string{"addominali"}},
		{Name: "Push-Up", Aliases: []string{"piegamenti", "flessioni"}},
		{Name: "Air Squat", Aliases: []string{"squat a corpo libero"}},
	}
}

func movementSet(movements []string) map[string]bool {
	set := make(map[string]bool, len(movements))
	for _, m := range movements {
		set[m] = true
	}
	return set
}

func TestSegmentPrograms(t *testing.T) {
	programs := segmentPrograms([]string{twoProgramsArticle}, programTestCandidates())
	if len(programs) != 2 {
		t.Fatalf("programs = %d, want 2", len(programs))
	}
	circuit := movementSet(programs[0].Movements)
	for _, want := range []string{"Pull-Up", "Push-Up", "Air Squat"} {
		if !circuit[want] {
			t.Errorf("circuit movements = %v, missing %q", programs[0].Movements, want)
		}
	}
	if circuit["Chest Dip"] || circuit["3/4 Sit-Up"] {
		t.Errorf("circuit movements = %v, must not blend the ladder in", programs[0].Movements)
	}
	ladder := movementSet(programs[1].Movements)
	for _, want := range []string{"Pull-Up", "Chest Dip", "Push-Up", "3/4 Sit-Up", "Air Squat"} {
		if !ladder[want] {
			t.Errorf("ladder movements = %v, missing %q", programs[1].Movements, want)
		}
	}
	if !strings.Contains(programs[1].Title, "Scala") {
		t.Errorf("ladder title = %q, want the Scala heading", programs[1].Title)
	}
}

func TestSegmentProgramsSingleProgram(t *testing.T) {
	article := "Circuito semplice\n" +
		"Ripeti per 20 minuti 5 trazioni alla sbarra, 10 push-up e 15 air squat, " +
		"poi ancora 5 trazioni alla sbarra, 10 push-up e 15 air squat senza pause " +
		"lunghe, restando vicino alla sbarra per tutta la seduta a corpo libero, " +
		"in palestra oppure a casa propria con un minimo di spazio a disposizione."
	programs := segmentPrograms([]string{article}, programTestCandidates())
	if len(programs) != 1 {
		t.Fatalf("programs = %d, want 1", len(programs))
	}

	prose := "Consigli generali\n" +
		"Dormire bene e mangiare proteine aiuta il recupero tra una seduta " +
		"e l'altra, qualunque schema si scelga per allenarsi con costanza " +
		"durante la settimana, a casa oppure in palestra con gli amici."
	if got := segmentPrograms([]string{prose}, programTestCandidates()); len(got) != 0 {
		t.Fatalf("prose programs = %d, want 0", len(got))
	}
}

func TestMatchMovementsSingleTokenFormNeedsDigit(t *testing.T) {
	candidates := []MovementCandidate{
		{Name: "Bottoms-Up", Aliases: []string{"su", "arriba"}},
		{Name: "Chest Dip", Aliases: []string{"dip"}},
		{Name: "Pull-Up", Aliases: []string{"trazioni"}},
	}

	// "su" recurs through the prose but never stands digit-led: a lone
	// common word corroborates nothing in a long text, so Bottoms-Up
	// must not pin on it.
	prose := strings.Repeat("le mani su un rialzo e i piedi su una panca per variare la leva durante la seduta ", 10)
	if got := matchMovements("", []string{prose}, candidates); len(got) != 0 {
		t.Fatalf("prose pins = %v, want none", got)
	}

	// digit-led entries are scheme lines and pin their movements.
	scheme := strings.Repeat("respira e recupera tra un round e l'altro senza fermarti mai del tutto ", 10) +
		"Si esegue cosi: 5 trazioni alla sbarra, 2 dip e ancora 5 trazioni alla sbarra, 2 dip"
	got := movementSet(matchMovements("", []string{scheme}, candidates))
	for _, want := range []string{"Pull-Up", "Chest Dip"} {
		if !got[want] {
			t.Errorf("scheme pins = %v, missing %q", got, want)
		}
	}
	if got["Bottoms-Up"] {
		t.Errorf("scheme pins = %v, Bottoms-Up must stay out", got)
	}
}

func TestSegmentProgramsDropsFragmentCandidates(t *testing.T) {
	article := `Il Circuito
Timer di 20 minuti, piu round possibili di 5 trazioni alla sbarra,
10 push-up e 15 air squat a ogni giro, restando vicino alla sbarra
per non perdere tempo negli spostamenti durante tutta la seduta
intera, dall'inizio alla fine senza allontanarsi dalla postazione.
Round 1: 5 trazioni alla sbarra, 10 push-up, 15 air squat
Round 2: 5 trazioni alla sbarra, 10 push-up, 15 air squat

Valutazione dei livelli
Round completati in 20 minuti e livello raggiunto dal soggetto
Eccellente
Chiude 18 round o piu con 5 trazioni alla sbarra, 10 push-up e
15 air squat a ogni giro: resta il riferimento per chi si allena
da anni con costanza durante tutta la settimana lavorativa.`

	programs := segmentPrograms([]string{article}, programTestCandidates())
	if len(programs) != 1 {
		t.Fatalf("programs = %d, want only the circuit itself", len(programs))
	}
	if !strings.Contains(programs[0].Title, "Circuito") {
		t.Errorf("title = %q, want the circuit heading", programs[0].Title)
	}
	// the round table stays body copy inside the program: its rows
	// carry digits and must never cut the segment into fragments
	if !strings.Contains(programs[0].Text, "Round 2") {
		t.Errorf("program text lost the round table: %.120q", programs[0].Text)
	}
}

func TestDeriveProgramChoice(t *testing.T) {
	installProviders(t, staticLLM(`{"elements":[]}`))
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"methodology":      {Choice: "amrap"},
		"program":          {Choice: "program_1"},
		"explicit_program": {Noul: 0.95},
	}, noul: 0.1}
	installFakeDecisionClient(t, fake)

	derived, step, err := DeriveFreeTextParams(context.Background(), DeriveRequest{
		Correlator:         fixtureCorrelator(nil),
		FreeText:           "voglio replicare l'allenamento di questo articolo",
		Articles:           []string{twoProgramsArticle},
		Methodologies:      []model.Methodology{{ID: "amrap", Name: "AMRAP", Description: "rounds against the clock"}},
		MovementCandidates: programTestCandidates(),
	})
	if err != nil {
		t.Fatalf("DeriveFreeTextParams: %v", err)
	}
	if !derived.ExplicitProgram {
		t.Error("want explicit program")
	}
	got := movementSet(derived.Movements)
	for _, want := range []string{"Pull-Up", "Chest Dip", "Push-Up", "3/4 Sit-Up", "Air Squat"} {
		if !got[want] {
			t.Errorf("movements = %v, missing ladder movement %q", derived.Movements, want)
		}
	}
	if !strings.Contains(derived.ProgramText, "la Scala") {
		t.Errorf("program text missing the chosen segment: %.80q", derived.ProgramText)
	}
	if strings.Contains(derived.Summary, "Circuito Veloce") {
		t.Errorf("summary blends the unchosen program: %.200q", derived.Summary)
	}
	asked := false
	for _, call := range fake.calls {
		for _, q := range call {
			if q.ID == "program" {
				asked = true
			}
		}
	}
	if !asked {
		t.Error("program choice question was not asked")
	}
	if step.Kind != model.StepKindDM {
		t.Errorf("step kind = %q, want dm", step.Kind)
	}
}

// whyQuestionsOf collects the questions of every recorded decision call
// by id, for the why tests below.
func whyQuestionsOf(t *testing.T, fake *fakeDecisionClient) map[string]dm.Question {
	t.Helper()
	byID := make(map[string]dm.Question)
	for _, call := range fake.calls {
		for _, q := range call {
			byID[q.ID] = q
		}
	}
	return byID
}

// the derive why-questions ride the same battery as the choices they
// explain, and their options name only factors visible in the request:
// the article factor exists only when articles are linked.
func TestDeriveNodeWhyQuestions(t *testing.T) {
	installProviders(t, staticLLM(`{"elements":[]}`))
	deriveReq := func(articles []string) DeriveRequest {
		return DeriveRequest{
			Correlator:     fixtureCorrelator(nil),
			FreeText:       "allenamento a circuito per l'ipertrofia con manubri",
			Articles:       articles,
			Methodologies:  []model.Methodology{{ID: "circuit", Name: "Circuit", Description: "rounds"}, {ID: "strength", Name: "Strength", Description: "heavy"}},
			AllGoals:       []model.Goal{{ID: "hypertrophy", Description: "muscle mass"}},
			ValidMuscles:   []string{"chest"},
			ValidEquipment: []string{"dumbbell"},
			ValidTypes:     []model.ExerciseType{{ID: "free_weights", Aliases: []string{"free weights", "pesi liberi"}}, {ID: "bodyweight", Aliases: []string{"bodyweight", "corpo libero"}}},
			ValidFlags:     []model.ExerciseFlag{{ID: "plyometric", Aliases: []string{"plyometric", "pliometrico"}}},
		}
	}

	t.Run("with articles", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"methodology":      {Choice: "circuit"},
			"methodology:why":  {Choice: "goal"},
			"type":             {Choice: "free_weights"},
			"type:why":         {Choice: "equipment"},
			"goal:hypertrophy": {Noul: 0.9},
		}, noul: 0.1}
		installFakeDecisionClient(t, fake)

		derived, step, err := DeriveFreeTextParams(context.Background(), deriveReq([]string{"a linked article prescribes the circuit method"}))
		if err != nil {
			t.Fatalf("DeriveFreeTextParams: %v", err)
		}
		if derived.Methodology != "circuit" || derived.Type != "free_weights" {
			t.Errorf("derived = %+v, want circuit/free_weights", derived)
		}
		byID := whyQuestionsOf(t, fake)
		for _, id := range []string{"methodology:why", "type:why"} {
			q, ok := byID[id]
			if !ok {
				t.Fatalf("why question %q was not asked", id)
			}
			if q.Kind != dm.KindChoice {
				t.Errorf("%s kind = %q, want choice", id, q.Kind)
			}
			if _, ok := q.Options["article"]; !ok {
				t.Errorf("%s options = %v, want the article factor with a linked article", id, q.Options)
			}
		}
		if got := byID["methodology:why"].Options["goal"]; got != "The goal expressed in the request" {
			t.Errorf("methodology why goal option = %q", got)
		}
		payload := step.DM.Data()
		answers := map[string]string{}
		for _, a := range payload.Answers {
			answers[a.ID] = a.Choice
		}
		if answers["methodology:why"] != "goal" || answers["type:why"] != "equipment" {
			t.Errorf("why answers = %v, want goal/equipment recorded next to the choices", answers)
		}
	})

	t.Run("without articles", func(t *testing.T) {
		fake := &fakeDecisionClient{noul: 0.1}
		installFakeDecisionClient(t, fake)

		if _, _, err := DeriveFreeTextParams(context.Background(), deriveReq(nil)); err != nil {
			t.Fatalf("DeriveFreeTextParams: %v", err)
		}
		byID := whyQuestionsOf(t, fake)
		for _, id := range []string{"methodology:why", "type:why"} {
			q, ok := byID[id]
			if !ok {
				t.Fatalf("why question %q was not asked", id)
			}
			if _, ok := q.Options["article"]; ok {
				t.Errorf("%s options = %v, the article factor must not be offered without articles", id, q.Options)
			}
		}
	})
}

// a battery past the 32-question chunk cap still carries its
// why-questions: they ride the chunks with the choices (A-005).
func TestDeriveBatteryChunkSpill(t *testing.T) {
	installProviders(t, staticLLM(`{"elements":[]}`))
	fake := &fakeDecisionClient{noul: 0.1}
	installFakeDecisionClient(t, fake)

	goals := make([]model.Goal, 0, 10)
	for i := range 10 {
		goals = append(goals, model.Goal{ID: "goal" + strconv.Itoa(i), Description: "goal " + strconv.Itoa(i)})
	}
	muscles := make([]string, 0, 10)
	equipment := make([]string, 0, 10)
	for i := range 10 {
		muscles = append(muscles, "muscle"+strconv.Itoa(i))
		equipment = append(equipment, "equipment"+strconv.Itoa(i))
	}
	_, step, err := DeriveFreeTextParams(context.Background(), DeriveRequest{
		Correlator:     fixtureCorrelator(nil),
		FreeText:       "a long request",
		Methodologies:  []model.Methodology{{ID: "circuit", Name: "Circuit", Description: "rounds"}},
		AllGoals:       goals,
		ValidMuscles:   muscles,
		ValidEquipment: equipment,
		ValidTypes:     []model.ExerciseType{{ID: "free_weights", Aliases: []string{"free weights", "pesi liberi"}}, {ID: "bodyweight", Aliases: []string{"bodyweight", "corpo libero"}}},
		ValidFlags:     []model.ExerciseFlag{{ID: "plyometric", Aliases: []string{"plyometric", "pliometrico"}}, {ID: "ballistic", Aliases: []string{"ballistic", "balistico"}}},
	})
	if err != nil {
		t.Fatalf("DeriveFreeTextParams: %v", err)
	}
	// methodology + why + type + why + 10 goals + 10 muscles + 10
	// equipment + 2 flags + skip + explicit = 38 questions.
	if len(fake.calls) != 2 {
		t.Fatalf("decision calls = %d, want 2 chunks", len(fake.calls))
	}
	byID := whyQuestionsOf(t, fake)
	for _, id := range []string{"methodology:why", "type:why"} {
		if _, ok := byID[id]; !ok {
			t.Errorf("why question %q missing from the chunked battery", id)
		}
	}
	if got := len(step.DM.Data().Questions); got != 38 {
		t.Errorf("recorded questions = %d, want 38", got)
	}
}

// the recovery why-question offers only the metrics actually
// reported in the snapshot, and is skipped when a single metric
// leaves nothing to choose between.
func TestHealthNodeWhyQuestions(t *testing.T) {
	t.Run("full snapshot", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"recovery":      {Score: 2.0},
			"recovery:why":  {Choice: "sleep"},
			"extend_warmup": {Noul: 0.1},
		}}
		installFakeDecisionClient(t, fake)

		snapshot := &model.HealthSnapshot{
			SleepHours: 5.5, SleepBaseline: 7.5, SleepDeviation: -26, SleepPresent: true,
			HRVRMSSD: 42, HRVRecentAvg: 45, HRVPresent: true,
			RestingHR: 58, RHRBaseline: 55, RHRPresent: true,
			BaselineDays: 14,
			ExternalWorkouts: []model.ExternalWorkoutSummary{
				{DaysAgo: 1, ExerciseType: "run", DurationMins: 40},
			},
		}
		_, step, err := runHealthNode(context.Background(), "", snapshot, nil, NewKnowledgeTracker())
		if err != nil {
			t.Fatalf("runHealthNode: %v", err)
		}
		byID := whyQuestionsOf(t, fake)
		q, ok := byID["recovery:why"]
		if !ok {
			t.Fatal("recovery:why was not asked")
		}
		for _, factor := range []string{"sleep", "hrv", "resting_hr", "recent_load"} {
			if _, ok := q.Options[factor]; !ok {
				t.Errorf("recovery why options = %v, missing factor %q", q.Options, factor)
			}
		}
		if !strings.Contains(q.Options["sleep"], "5.5h") || !strings.Contains(q.Options["hrv"], "42ms") ||
			!strings.Contains(q.Options["resting_hr"], "58bpm") || !strings.Contains(q.Options["recent_load"], "run 40min") {
			t.Errorf("recovery why options carry no reported values: %v", q.Options)
		}
		answers := map[string]string{}
		for _, a := range step.DM.Data().Answers {
			answers[a.ID] = a.Choice
		}
		if answers["recovery:why"] != "sleep" {
			t.Errorf("recovery why answer = %q, want sleep recorded next to the score", answers["recovery:why"])
		}
	})

	t.Run("single metric asks no why", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"recovery":      {Score: 2.0},
			"extend_warmup": {Noul: 0.1},
		}}
		installFakeDecisionClient(t, fake)

		snapshot := &model.HealthSnapshot{
			SleepHours: 5.5, SleepBaseline: 7.5, SleepDeviation: -26, SleepPresent: true,
			BaselineDays: 14,
		}
		result, _, err := runHealthNode(context.Background(), "", snapshot, nil, NewKnowledgeTracker())
		if err != nil {
			t.Fatalf("runHealthNode: %v", err)
		}
		if result.VolumeModifier >= 1.0 {
			t.Errorf("modifiers = %v, want a reduction from the score", result.VolumeModifier)
		}
		if _, ok := whyQuestionsOf(t, fake)["recovery:why"]; ok {
			t.Error("recovery:why must not be asked with a single reported metric")
		}
	})
}

// one pattern why-question rides the battery per pattern, with
// options from the condition categories in the profile state; the
// trail consumes only the applied patterns, and a single category
// leaves nothing to choose between.
func TestConstraintsNodeWhyQuestions(t *testing.T) {
	profile := model.Profile{
		Data: datatypes.JSON(`{"injuries":[{"description":"torn ACL","year":2023}],"limitations":["knee instability"],"conditions":["asthma"]}`),
	}

	t.Run("applied pattern carries its why", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"pattern:deep-knee-flexion":        {Noul: 0.92},
			"pattern:deep-knee-flexion:why":    {Choice: "injury"},
			"pattern:overhead-pressing":        {Noul: 0.2},
			"pattern:overhead-pressing:why":    {Choice: "limitation"},
			"accommodation:reduce-squat-depth": {Noul: 0.8},
		}, noul: 0.1}
		installFakeDecisionClient(t, fake)

		result, step, err := runConstraintsNode(context.Background(), "", []model.Profile{profile}, nil, NewKnowledgeTracker())
		if err != nil {
			t.Fatalf("runConstraintsNode: %v", err)
		}
		if len(result.ContraindicatedPatterns) != 1 || result.ContraindicatedPatterns[0] != "deep knee flexion" {
			t.Fatalf("patterns = %v, want [deep knee flexion]", result.ContraindicatedPatterns)
		}
		byID := whyQuestionsOf(t, fake)
		whyCount := 0
		for id, q := range byID {
			if !strings.HasSuffix(id, ":why") {
				continue
			}
			whyCount++
			for _, factor := range []string{"injury", "limitation", "condition"} {
				if _, ok := q.Options[factor]; !ok {
					t.Errorf("%s options = %v, missing factor %q", id, q.Options, factor)
				}
			}
			if !strings.Contains(q.Options["injury"], "torn ACL (2023)") ||
				!strings.Contains(q.Options["limitation"], "knee instability") ||
				!strings.Contains(q.Options["condition"], "asthma") {
				t.Errorf("%s options carry no reported conditions: %v", id, q.Options)
			}
		}
		if whyCount != len(contraindicatedVocabulary) {
			t.Errorf("pattern why questions = %d, want one per pattern of the vocabulary", whyCount)
		}
		answers := map[string]string{}
		for _, a := range step.DM.Data().Answers {
			answers[a.ID] = a.Choice
		}
		if answers["pattern:deep-knee-flexion:why"] != "injury" {
			t.Errorf("applied pattern why = %q, want injury recorded", answers["pattern:deep-knee-flexion:why"])
		}
	})

	t.Run("single category asks no why", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"pattern:deep-knee-flexion": {Noul: 0.92},
		}, noul: 0.1}
		installFakeDecisionClient(t, fake)

		single := model.Profile{
			Data: datatypes.JSON(`{"injuries":[{"description":"torn ACL","year":2023}]}`),
		}
		result, _, err := runConstraintsNode(context.Background(), "", []model.Profile{single}, nil, NewKnowledgeTracker())
		if err != nil {
			t.Fatalf("runConstraintsNode: %v", err)
		}
		if len(result.ContraindicatedPatterns) != 1 {
			t.Fatalf("patterns = %v, want the applied pattern", result.ContraindicatedPatterns)
		}
		for id := range whyQuestionsOf(t, fake) {
			if strings.HasSuffix(id, ":why") {
				t.Errorf("why question %q must not be asked with a single condition category", id)
			}
		}
	})
}

// the targeting why-question is one overall choice over the factors
// present in the targeting state, and is skipped when a single
// factor leaves nothing to choose between.
func TestMuscleTargetingNodeWhyQuestions(t *testing.T) {
	t.Run("full state", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"muscle:back":   {Score: 1.9},
			"muscle:chest":  {Score: 1.0},
			"muscle:legs":   {Score: 0.1},
			"targeting:why": {Choice: "muscles"},
		}}
		installFakeDecisionClient(t, fake)

		_, step, err := runMuscleTargetingNode(context.Background(), "",
			[]string{"back"}, []string{"back"}, nil, []model.Goal{{ID: "hypertrophy", Description: "muscle mass"}},
			map[string]int{"back": 12, "chest": 10, "legs": 14},
			pipeline.ConstraintExtraction{ContraindicatedPatterns: []string{"overhead press"}},
			pipeline.HealthAssessment{VolumeModifier: 0.8, IntensityModifier: 0.9, Rationale: "tired"},
			pipeline.HistoryAnalysis{AvoidExercises: []string{"squat"}, RecentIssue: `session "Leg Day" was rated bad`},
			"build strength", false, NodeKnowledge{}, NewKnowledgeTracker(), nil, nil,
		)
		if err != nil {
			t.Fatalf("runMuscleTargetingNode: %v", err)
		}
		byID := whyQuestionsOf(t, fake)
		q, ok := byID["targeting:why"]
		if !ok {
			t.Fatal("targeting:why was not asked")
		}
		if len(byID) != 4 {
			t.Errorf("questions = %d, want 3 muscle scores plus one overall why", len(byID))
		}
		for _, factor := range []string{"muscles", "goals", "recovery", "history", "constraints"} {
			if _, ok := q.Options[factor]; !ok {
				t.Errorf("targeting why options = %v, missing factor %q", q.Options, factor)
			}
		}
		if !strings.Contains(q.Options["muscles"], "back") ||
			!strings.Contains(q.Options["goals"], "hypertrophy") ||
			!strings.Contains(q.Options["recovery"], "tired") ||
			!strings.Contains(q.Options["history"], "squat") ||
			!strings.Contains(q.Options["constraints"], "overhead press") {
			t.Errorf("targeting why options carry no state text: %v", q.Options)
		}
		answers := map[string]string{}
		for _, a := range step.DM.Data().Answers {
			answers[a.ID] = a.Choice
		}
		if answers["targeting:why"] != "muscles" {
			t.Errorf("targeting why answer = %q, want muscles recorded", answers["targeting:why"])
		}
	})

	t.Run("one factor asks no why", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"muscle:back":  {Score: 1.9},
			"muscle:chest": {Score: 1.0},
			"muscle:legs":  {Score: 0.1},
		}}
		installFakeDecisionClient(t, fake)

		_, _, err := runMuscleTargetingNode(context.Background(), "",
			nil, nil, nil, nil,
			map[string]int{"back": 12, "chest": 10, "legs": 14},
			pipeline.ConstraintExtraction{}, pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
			pipeline.HistoryAnalysis{}, "", false, NodeKnowledge{}, NewKnowledgeTracker(), nil, nil,
		)
		if err != nil {
			t.Fatalf("runMuscleTargetingNode: %v", err)
		}
		if _, ok := whyQuestionsOf(t, fake)["targeting:why"]; ok {
			t.Error("targeting:why must not be asked with a single factor in the state")
		}
	})
}
