package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// judgeFixtureTraining is a small finished attempt: a warmup, two
// work stations and a cooldown, with copy that matches it.
func judgeFixtureTraining() *model.Training {
	return &model.Training{
		Name: "Iron Circuit", Description: "A circuit session of push-ups and squats.",
		Methodology: "circuit",
		Routines: []model.Routine{
			{Type: "warmup", Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{{ExerciseID: "arm-circles", Duration: 60}}},
			}},
			{Type: "work", Blocks: []model.Block{
				{Repeats: 3, Rest: 60, Activities: []model.Activity{
					{ExerciseID: "push-up", Reps: 12, Rest: 30},
					{ExerciseID: "barbell-deadlift", Reps: 8, WeightKg: 60, Rest: 90},
				}},
			}},
			{Type: "cooldown", Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{{ExerciseID: "hip-stretch", Duration: 60}}},
			}},
		},
	}
}

func judgeFixtureExercises() map[string]model.Exercise {
	return map[string]model.Exercise{
		"arm-circles":      {ID: "arm-circles", Name: "Arm Circles", Muscles: []string{"shoulders"}, IsMobility: true, MovementPattern: []string{"Mobility"}},
		"push-up":          {ID: "push-up", Name: "Push-Up", Muscles: []string{"chest", "arms"}, PrimaryMuscles: []string{"chest"}, MovementPattern: []string{"Push"}},
		"barbell-deadlift": {ID: "barbell-deadlift", Name: "Barbell Deadlift", Muscles: []string{"back", "glutes", "legs"}, PrimaryMuscles: []string{"back"}, Equipment: []string{"barbell"}, MovementPattern: []string{"Hinge"}},
		"hip-stretch":      {ID: "hip-stretch", Name: "Hip Stretch", Muscles: []string{"glutes"}, IsMobility: true, MovementPattern: []string{"Stretch"}},
		"treadmill-walk":   {ID: "treadmill-walk", Name: "Walking On Incline Treadmill", Muscles: []string{"legs"}, Equipment: []string{"treadmill"}, MovementPattern: []string{"Cardio"}},
		"overhead-press":   {ID: "overhead-press", Name: "Barbell Standing Overhead Press", Muscles: []string{"shoulders"}, PrimaryMuscles: []string{"shoulders"}, Equipment: []string{"barbell"}, MovementPattern: []string{"Push"}},
	}
}

func judgeFixtureInput() JudgeInput {
	return JudgeInput{
		Request:         "Full-body circuit session, all muscle groups, in this time.",
		DurationMinutes: 30,
		Training:        judgeFixtureTraining(),
		Exercises:       judgeFixtureExercises(),
		EquipmentIDs:    []string{"barbell"},
	}
}

func TestDeterministicGatePassAndCoverageMetric(t *testing.T) {
	gate := DeterministicGate(judgeFixtureInput())
	if !gate.Passed || len(gate.Violations) != 0 {
		t.Fatalf("gate = %+v, want pass with no violations", gate)
	}
	// chest 3 primary, arms 1.5, back 3, glutes 1.5, legs 1.5:
	// five groups carry fractional series; coverage is recorded,
	// never a filter, so the gate passes below full coverage.
	if gate.CoverageGroups != 5 {
		t.Errorf("coverage groups = %d, want 5", gate.CoverageGroups)
	}
	if gate.CoverageFractional["chest"] != 3 || gate.CoverageFractional["arms"] != 1.5 {
		t.Errorf("coverage fractional = %v", gate.CoverageFractional)
	}
	step := gate.Step()
	if step.Step != string(pipeline.StepDeterministicGate) || step.Kind != model.StepKindCode {
		t.Errorf("gate step = %s/%s", step.Step, step.Kind)
	}
	var recorded GateResult
	if err := json.Unmarshal([]byte(step.LLM.Data().Output), &recorded); err != nil {
		t.Fatalf("gate step output: %v", err)
	}
	if recorded.CoverageGroups != 5 || !recorded.Passed {
		t.Errorf("recorded gate = %+v", recorded)
	}
}

func TestDeterministicGateEquipmentFeasibility(t *testing.T) {
	in := judgeFixtureInput()
	in.EquipmentIDs = []string{"dumbbell"}
	gate := DeterministicGate(in)
	if gate.Passed || len(gate.Violations) != 1 ||
		!strings.Contains(gate.Violations[0], "barbell-deadlift needs barbell") {
		t.Fatalf("gate = %+v, want one equipment violation", gate)
	}
	// unrestricted equipment and explicit programs never fire the
	// equipment check: the pool was not equipment-filtered there.
	in.EquipmentIDs = nil
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("unrestricted gate = %+v, want pass", gate)
	}
	in.EquipmentIDs = []string{"dumbbell"}
	in.ExplicitProgram = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("explicit program gate = %+v, want pass", gate)
	}
	// a warmup exercise naming unavailable equipment does not
	// fail the session: warmup pools are not equipment-filtered.
	in = judgeFixtureInput()
	in.Training.Routines[0].Blocks[0].Activities[0].ExerciseID = "treadmill-walk"
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("warmup equipment gate = %+v, want pass", gate)
	}
}

func TestDeterministicGateHardConstraints(t *testing.T) {
	// contraindicated pattern present, not pinned: a filter leak.
	in := judgeFixtureInput()
	in.Training.Routines[1].Blocks[0].Activities[1].ExerciseID = "overhead-press"
	in.ContraindicatedPatterns = []string{"overhead pressing"}
	gate := DeterministicGate(in)
	if gate.Passed || len(gate.Violations) != 1 ||
		!strings.Contains(gate.Violations[0], "contraindicated pattern") {
		t.Fatalf("gate = %+v, want one hard-constraint violation", gate)
	}
	// the same exercise as a soft pin wins over the filter,
	// recorded upstream as a conflict: the gate stands down.
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "exercise", Name: "Barbell Standing Overhead Press", ExerciseID: "overhead-press", Source: "request", Rank: 2, Matched: true},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("pinned gate = %+v, want pass (pin wins)", gate)
	}
	// explicit program: literal, never reshaped by patterns.
	in.Elements = nil
	in.ExplicitProgram = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("explicit program gate = %+v, want pass", gate)
	}

	// explicit exclusion present in any routine, warmup included.
	in = judgeFixtureInput()
	in.Training.Routines[0].Blocks[0].Activities[0].ExerciseID = "treadmill-walk"
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "exclusion", Mention: "cardio", Name: "Cardio", Pattern: "Cardio", Source: "request", Rank: 2, Matched: true},
	}
	gate = DeterministicGate(in)
	if gate.Passed || len(gate.Violations) != 1 ||
		!strings.Contains(gate.Violations[0], "excluded element") {
		t.Fatalf("gate = %+v, want one exclusion violation", gate)
	}
	// a higher-rank pin of the same exercise outranks the
	// exclusion; a lower-rank pin does not.
	in.Elements = append(in.Elements, pipeline.ExplicitElement{
		Kind: "opener", Name: "Walking On Incline Treadmill", ExerciseID: "treadmill-walk", Source: "request", Rank: 2, Matched: true,
	})
	in.Elements[0].Rank = 1
	in.Elements[0].Source = "gym"
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("outranked exclusion gate = %+v, want pass", gate)
	}
	in.Elements[0].Rank = 2
	in.Elements[1].Rank = 1
	if gate := DeterministicGate(in); gate.Passed {
		t.Errorf("lower-rank pin gate = %+v, want violation", gate)
	}

	// excluded primary muscle (gym muscle rule) present in work.
	in = judgeFixtureInput()
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "exclusion", Name: "back", Muscle: "back", Source: "gym", Rank: 1},
	}
	if gate := DeterministicGate(in); gate.Passed {
		t.Errorf("muscle exclusion gate = %+v, want violation", gate)
	}

	// nil training fails the gate, never passes in silence.
	in.Training = nil
	if gate := DeterministicGate(in); gate.Passed {
		t.Errorf("nil training gate = %+v, want failure", gate)
	}
}

func TestJudgeTrainingPassAndFindings(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"judge:conflict_mitigation": {Noul: 0.10},
		"judge:explicit_adherence":  {Noul: 0.20},
		"judge:copy_truth":          {Noul: 0.05},
		"judge:session_coherence":   {Noul: 0.40},
	}}
	installFakeDecisionClient(t, fake)
	result, err := JudgeTraining(context.Background(), judgeFixtureInput())
	if err != nil {
		t.Fatalf("JudgeTraining: %v", err)
	}
	if len(result.Findings) != 0 {
		t.Fatalf("findings = %+v, want clean pass", result.Findings)
	}
	if len(fake.calls) != 1 || len(fake.calls[0]) != 4 {
		t.Fatalf("judge calls = %v, want one call with four criteria", fake.calls)
	}
	for _, q := range fake.calls[0] {
		if q.Kind != dm.KindNoul {
			t.Errorf("question %s kind = %s, want noul", q.ID, q.Kind)
		}
	}
	state := fake.lastStates[0]
	for _, want := range []string{"REQUEST", "PROGRAM:", "Push-Up", "COPY DESCRIPTION", "circuit"} {
		if !strings.Contains(state, want) {
			t.Errorf("judge state misses %q:\n%s", want, state)
		}
	}
	if result.Step.Step != string(pipeline.StepAdversarialJudge) {
		t.Errorf("judge step = %s", result.Step.Step)
	}
	notes := strings.Join(result.Step.DM.Data().Notes, "\n")
	if !strings.Contains(notes, "judge prompt hash: "+JudgePromptHash()) ||
		!strings.Contains(notes, "judge verdict: pass") {
		t.Errorf("judge step notes:\n%s", notes)
	}
	if result.Probabilities[pipeline.CriterionSessionCoherence] != 0.40 {
		t.Errorf("probabilities = %v", result.Probabilities)
	}
}

func TestJudgeTrainingThresholds(t *testing.T) {
	// mitigation is stricter (Q-006): violation 0.31 blocks,
	// adherence blocks above 0.60, copy above 0.70, coherence
	// above 0.50 (probe-calibrated starting points).
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"judge:conflict_mitigation": {Noul: 0.31},
		"judge:explicit_adherence":  {Noul: 0.60},
		"judge:copy_truth":          {Noul: 0.71},
		"judge:session_coherence":   {Noul: 0.99},
	}}
	installFakeDecisionClient(t, fake)
	result, err := JudgeTraining(context.Background(), judgeFixtureInput())
	if err != nil {
		t.Fatalf("JudgeTraining: %v", err)
	}
	if len(result.Findings) != 3 {
		t.Fatalf("findings = %+v, want mitigation, copy and coherence", result.Findings)
	}
	byCriterion := map[pipeline.JudgeCriterion]pipeline.JudgeFinding{}
	for _, finding := range result.Findings {
		byCriterion[finding.Criterion] = finding
	}
	mitigation := byCriterion[pipeline.CriterionConflictMitigation]
	if mitigation.Severity != "blocker" || mitigation.ResponsibleStep != string(pipeline.StepProgramLoad) ||
		mitigation.Threshold != 0.30 {
		t.Errorf("mitigation finding = %+v", mitigation)
	}
	if got := byCriterion[pipeline.CriterionCopyTruth].ResponsibleStep; got != string(pipeline.StepWriteCopy) {
		t.Errorf("copy responsible step = %s", got)
	}
	if got := byCriterion[pipeline.CriterionSessionCoherence].Severity; got != "minor" {
		t.Errorf("coherence severity = %s", got)
	}
	// severity-weighted ranking for the best-attempt fallback
	if score := JudgeScore(result.Findings); score <= 0 {
		t.Errorf("judge score = %v, want positive", score)
	}
	if score := JudgeScore(nil); score != 0 {
		t.Errorf("clean judge score = %v, want 0", score)
	}
}

func TestJudgeTrainingFailureFailsClosed(t *testing.T) {
	fake := &fakeDecisionClient{err: errors.New("provider down")}
	installFakeDecisionClient(t, fake)
	result, err := JudgeTraining(context.Background(), judgeFixtureInput())
	if err == nil || !strings.Contains(err.Error(), "adversarial judge") {
		t.Fatalf("JudgeTraining err = %v, want fail-closed judge error", err)
	}
	if len(result.Findings) != 0 {
		t.Errorf("findings on judge failure = %+v, want none", result.Findings)
	}
	notes := strings.Join(result.Step.DM.Data().Notes, "\n")
	if !strings.Contains(notes, "judge failure, generation fails closed") {
		t.Errorf("judge failure notes:\n%s", notes)
	}
	if result.Step.DM.Data().State == "" {
		t.Error("judge step must record the state even on failure")
	}
}

func TestJudgeFeedbackAndResidual(t *testing.T) {
	in := judgeFixtureInput()
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "exercise", Name: "Barbell Deadlift", ExerciseID: "barbell-deadlift", Source: "request", Rank: 2, Matched: true},
	}
	findings := []pipeline.JudgeFinding{{
		Criterion: pipeline.CriterionConflictMitigation, Probability: 0.9, Threshold: 0.3,
		Severity: "blocker", ResponsibleStep: string(pipeline.StepProgramLoad),
		Fix: judgeCriterionSpecs[pipeline.CriterionConflictMitigation].fix,
	}}
	feedback := JudgeFeedback(findings, in)
	for _, want := range []string{
		"adversarial judge blocked", "conflict_mitigation", "PROGRAM_LOAD",
		"Pinned explicit elements stay", "barbell-deadlift",
		"Coverage reservations stay booked",
	} {
		if !strings.Contains(feedback, want) {
			t.Errorf("feedback misses %q:\n%s", want, feedback)
		}
	}
	residual := MarkResidual(findings, "cap reached")
	if findings[0].Residual {
		t.Error("MarkResidual must not mutate the input findings")
	}
	if !residual[0].Residual || residual[0].ResidualReason != "cap reached" {
		t.Errorf("residual = %+v", residual[0])
	}
	notes := ResidualNotes(residual)
	if len(notes) != 1 || !strings.Contains(notes[0], "residual violation served") ||
		!strings.Contains(notes[0], "[residual: cap reached]") {
		t.Errorf("residual notes = %v", notes)
	}
}

func TestJudgeStateGrounding(t *testing.T) {
	in := judgeFixtureInput()
	in.GymPrompt = "Start every workout with 5-10 minutes on the treadmill."
	in.Conditions = "shoulder pain (2024)"
	in.ContraindicatedPatterns = []string{"overhead pressing"}
	in.Accommodations = []string{"reduce range of motion"}
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "opener", Name: "Walking On Incline Treadmill", ExerciseID: "treadmill-walk", Source: "gym", Rank: 1, Minutes: 5, Matched: true},
		{Kind: "exercise", Name: "invented movement", Source: "request", Rank: 2},
	}
	in.SelectionSummary = "squats substituted for the knee"
	in.Available = []string{"Dumbbell Lunge", "Barbell Hip Thrust"}
	in.Conflicts = []pipeline.ConflictRecord{{
		Element: "Walking On Incline Treadmill", Kind: "opener", Source: "gym", Rank: 1,
		Opponent: "higher-rank element", Winner: "request", Reason: "the request part outranks the gym part",
	}}
	state := judgeState(in)
	for _, want := range []string{
		"GYM PROMPT (standing, rank 1)", "PROFILE CONDITIONS: shoulder pain",
		"CONTRAINDICATED PATTERNS: overhead pressing", "ACCOMMODATIONS:",
		"EXPLICIT ELEMENTS EXTRACTED:", "treadmill-walk", "5 minutes",
		"not in catalog", "CONFLICT RECORDS:", "winner request",
		"PINNED EXERCISES", "REQUESTED DURATION: 30 minutes",
		"Barbell Deadlift (barbell-deadlift), 8 reps, 60.0 kg, rest 90s",
		"mobility/stretch exercise",
		"SELECTION SUMMARY: squats substituted", "AVAILABLE WORK EXERCISES: Barbell Hip Thrust, Dumbbell Lunge",
	} {
		if !strings.Contains(state, want) {
			t.Errorf("judge state misses %q:\n%s", want, state)
		}
	}
	// long fields are capped with the cut marked
	in.Request = strings.Repeat("x", 5000)
	if state := judgeState(in); !strings.Contains(state, "[truncated]") || len(state) > 8000 {
		t.Errorf("capped state length = %d", len(state))
	}
	// nil training still renders a state the judge can fail on
	in.Training = nil
	if state := judgeState(in); !strings.Contains(state, "PROGRAM: none") {
		t.Errorf("nil training state:\n%s", state)
	}
}

func TestJudgeContextFromSteps(t *testing.T) {
	selection := pipeline.ExerciseSelection{
		Summarizable: pipeline.Summarizable{Summary: "squats substituted for the knee"},
		Elements:     []pipeline.ExplicitElement{{Kind: "exercise", Name: "Pull-Up", ExerciseID: "pull-up", Source: "request", Rank: 2, Matched: true}},
		Conflicts:    []pipeline.ConflictRecord{{Element: "Pull-Up", Opponent: "type filter", Winner: "prompt"}},
	}
	raw, _ := json.Marshal(selection)
	selectStep := model.NewLLMStep(model.LLMStep{Output: string(raw)})
	selectStep.Step = string(pipeline.StepSelectExercises)

	// the constraint step answers pattern and accommodation claims;
	// only decided claims (noul >= 0.5) with known IDs surface
	var answers []model.DMAnswer
	if len(contraindicatedVocabulary) > 0 {
		answers = append(answers,
			model.DMAnswer{ID: "pattern:" + contraindicatedVocabulary[0].id, Kind: "noul", Noul: 0.9},
			model.DMAnswer{ID: "pattern:unknown-pattern", Kind: "noul", Noul: 0.9},
		)
	}
	if len(accommodationVocabulary) > 0 {
		answers = append(answers,
			model.DMAnswer{ID: "accommodation:" + accommodationVocabulary[0].id, Kind: "noul", Noul: 0.9},
			model.DMAnswer{ID: "accommodation:" + accommodationVocabulary[0].id, Kind: "choice", Noul: 0.9},
		)
	}
	constraintStep := model.NewDMStep(model.DMStep{Answers: answers})
	constraintStep.Step = string(pipeline.StepCheckConstraints)

	elements, conflicts, patterns, accommodations, summary, _ := JudgeContextFromSteps(
		[]model.ModelStep{constraintStep, selectStep})
	if summary != "squats substituted for the knee" {
		t.Errorf("summary = %q", summary)
	}
	if len(elements) != 1 || elements[0].ExerciseID != "pull-up" || len(conflicts) != 1 {
		t.Errorf("elements = %+v conflicts = %+v", elements, conflicts)
	}
	if len(contraindicatedVocabulary) > 0 &&
		(len(patterns) != 1 || patterns[0] != contraindicatedVocabulary[0].phrase) {
		t.Errorf("patterns = %v", patterns)
	}
	if len(accommodationVocabulary) > 0 &&
		(len(accommodations) != 1 || accommodations[0] != accommodationVocabulary[0].phrase) {
		t.Errorf("accommodations = %v", accommodations)
	}
	// absent and unparsable steps contribute nothing
	badStep := model.NewLLMStep(model.LLMStep{Output: "not json"})
	badStep.Step = string(pipeline.StepSelectExercises)
	elements, conflicts, patterns, accommodations, summary, _ = JudgeContextFromSteps([]model.ModelStep{badStep})
	if elements != nil || conflicts != nil || patterns != nil || accommodations != nil || summary != "" {
		t.Errorf("bad steps context = %v %v %v %v %q", elements, conflicts, patterns, accommodations, summary)
	}
}

func TestJudgePromptHashStable(t *testing.T) {
	hash := JudgePromptHash()
	if len(hash) != 64 || hash != JudgePromptHash() {
		t.Errorf("judge prompt hash = %q, want stable sha256 hex", hash)
	}
}

// TestBlockingFindings arms the severity split: blocker and
// major findings loop back, a minor finding never blocks on its
// own and is served as a residual instead.
func TestBlockingFindings(t *testing.T) {
	findings := []pipeline.JudgeFinding{
		{Criterion: pipeline.CriterionConflictMitigation, Severity: "blocker"},
		{Criterion: pipeline.CriterionExplicitAdherence, Severity: "major"},
		{Criterion: pipeline.CriterionSessionCoherence, Severity: "minor"},
	}
	blocking := BlockingFindings(findings)
	if len(blocking) != 2 || blocking[0].Severity != "blocker" || blocking[1].Severity != "major" {
		t.Fatalf("blocking findings = %+v, want blocker and major only", blocking)
	}
	minorOnly := []pipeline.JudgeFinding{
		{Criterion: pipeline.CriterionSessionCoherence, Severity: "minor"},
	}
	if got := BlockingFindings(minorOnly); len(got) != 0 {
		t.Fatalf("minor-only blocking findings = %+v, want none", got)
	}
	if got := BlockingFindings(nil); len(got) != 0 {
		t.Fatalf("clean blocking findings = %+v, want none", got)
	}
}
