package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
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
		"windmill":         {ID: "windmill", Name: "Windmill", Muscles: []string{"core"}, PrimaryMuscles: []string{"core"}, Equipment: []string{"kettlebell"}, IsMobility: true, Loadable: true, MovementPattern: []string{"Hinge", "Rotation"}},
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

// TestDeterministicGateMobilityPhase proves the cycle 049 gate:
// unloaded mobility in ordinary work violates, admitted loaded
// mobility and mobility-only work pass, pins and explicit
// programs keep their exemption.
func TestDeterministicGateMobilityPhase(t *testing.T) {
	in := judgeFixtureInput()
	in.Training.Routines[1].Blocks[0].Activities[0].ExerciseID = "hip-stretch"
	gate := DeterministicGate(in)
	if gate.Passed || len(gate.Violations) != 1 ||
		!strings.Contains(gate.Violations[0], "mobility phase") {
		t.Fatalf("gate = %+v, want one mobility phase violation", gate)
	}
	in.MobilityOnly = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("mobility-only gate = %+v, want pass", gate)
	}
	in = judgeFixtureInput()
	in.Training.Routines[1].Blocks[0].Activities[0].ExerciseID = "windmill"
	// loaded mobility carries its weight: a loadable work
	// exercise at weight 0 is the missing_weight violation
	// (cycle 069), not the mobility phase under test here.
	in.Training.Routines[1].Blocks[0].Activities[0].WeightKg = 16
	in.EquipmentIDs = []string{"barbell", "kettlebell"}
	if gate := DeterministicGate(in); gate.Passed {
		t.Errorf("undeclared loaded mobility gate = %+v, want violation", gate)
	}
	in.LoadedMobilityAllowed = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("declared loaded mobility gate = %+v, want pass", gate)
	}
	in = judgeFixtureInput()
	in.Training.Routines[1].Blocks[0].Activities[0].ExerciseID = "hip-stretch"
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "exercise", Name: "Hip Stretch", ExerciseID: "hip-stretch", Source: "request", Rank: 2, Matched: true},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("pinned mobility gate = %+v, want pass", gate)
	}
	in.Elements = nil
	in.ExplicitProgram = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("explicit program mobility gate = %+v, want pass", gate)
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
		Kind: "opener", Name: "Walking On Incline Treadmill", ExerciseID: "treadmill-walk", Source: "request", Rank: 2, Matched: true, Minutes: 5,
	})
	// the opener pin opens the work program (cycle 041 gate);
	// the exclusion it outranks still meets it there.
	in.Training.Routines[0].Blocks[0].Activities[0].ExerciseID = "arm-circles"
	in.Training.Routines[1].Blocks = append([]model.Block{
		{Repeats: 1, Activities: []model.Activity{{ExerciseID: "treadmill-walk", Duration: 300}}},
	}, in.Training.Routines[1].Blocks...)
	in.EquipmentIDs = append(in.EquipmentIDs, "treadmill")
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

// TestRankRestartNodeRanksCandidates arms the restart ranking:
// one open choice question over the DAG nodes, every node role
// explained in the state, the findings that blocked the attempt
// named, and the answer distribution kept as the ranking.
func TestRankRestartNodeRanksCandidates(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"restart:node": {
			Choice: "SELECT_EXERCISES",
			Probabilities: map[string]float64{
				"SELECT_EXERCISES": 0.62,
				"WRITE_COPY":       0.21,
				"PROGRAM_LOAD":     0.17,
			},
		},
	}}
	installFakeDecisionClient(t, fake)

	findings := []pipeline.JudgeFinding{{
		Criterion:       pipeline.CriterionConflictMitigation,
		Probability:     0.53,
		Threshold:       0.30,
		Severity:        "blocker",
		ResponsibleStep: string(pipeline.StepProgramLoad),
		Fix:             "mitigate in the program",
	}}
	ranking, err := RankRestartNode(context.Background(), judgeFixtureInput(), findings, nil)
	if err != nil {
		t.Fatalf("RankRestartNode: %v", err)
	}
	if ranking.Node != pipeline.StepSelectExercises {
		t.Errorf("restart node = %s, want SELECT_EXERCISES", ranking.Node)
	}
	if ranking.Probabilities["WRITE_COPY"] != 0.21 {
		t.Errorf("ranking probabilities = %v, want the full distribution kept", ranking.Probabilities)
	}
	if ranking.Step.Step != string(pipeline.StepFinalizationRestart) {
		t.Errorf("step = %s, want FINALIZATION_RESTART", ranking.Step.Step)
	}
	if len(fake.calls) != 1 || len(fake.calls[0]) != 1 {
		t.Fatalf("decision calls = %v, want one question in one call", fake.calls)
	}
	question := fake.calls[0][0]
	if question.Kind != dm.KindChoice {
		t.Errorf("question kind = %s, want choice", question.Kind)
	}
	for _, candidate := range RestartCandidates() {
		if _, ok := question.Options[string(candidate)]; !ok {
			t.Errorf("candidate %s missing from the ranking options", candidate)
		}
	}
	if _, ok := question.Options[string(pipeline.StepStructure)]; ok {
		t.Error("STRUCTURE is deterministic assembly and must not be a restart candidate")
	}
	state := fake.lastStates[0]
	for _, want := range []string{
		"FINALIZATION DEFECTS",
		"conflict_mitigation (blocker",
		"GENERATION DAG NODES",
		"SELECT_EXERCISES: selects the exercises",
		"WRITE_COPY: writes the session name and description",
		"STRUCTURE: deterministic assembly",
		"reuses every result upstream of the restart node",
	} {
		if !strings.Contains(state, want) {
			t.Errorf("ranking state misses %q", want)
		}
	}
	line := ranking.Line()
	if !strings.Contains(line, "restart from SELECT_EXERCISES") ||
		!strings.Contains(line, "SELECT_EXERCISES 0.62") {
		t.Errorf("ranking line = %q, want restart node and ranked probabilities", line)
	}
}

// TestRankRestartNodeGateViolations arms the gate path: the
// violations reach the ranking state as the defects to blame.
func TestRankRestartNodeGateViolations(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"restart:node": {Choice: "PROGRAM_LOAD"},
	}}
	installFakeDecisionClient(t, fake)

	ranking, err := RankRestartNode(context.Background(), judgeFixtureInput(), nil,
		[]string{"equipment: work exercise squat needs barbell, which is not available"})
	if err != nil {
		t.Fatalf("RankRestartNode gate: %v", err)
	}
	if ranking.Node != pipeline.StepProgramLoad {
		t.Errorf("restart node = %s, want PROGRAM_LOAD", ranking.Node)
	}
	if !strings.Contains(fake.lastStates[0], "deterministic gate: equipment:") {
		t.Errorf("ranking state misses the gate violation: %s", fake.lastStates[0])
	}
}

// TestRankRestartNodeShapeFloor pins cycle 056: a block-shape
// rejection restarts from selection even when the ranking blames
// the load node, because a load-only retry reuses the exercise
// set that could not form whole blocks. An earlier ranking and
// non-shape defects stand as ranked.
func TestRankRestartNodeShapeFloor(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"restart:node": {Choice: "PROGRAM_LOAD"},
	}}
	installFakeDecisionClient(t, fake)
	ranking, err := RankRestartNode(context.Background(), judgeFixtureInput(), nil,
		[]string{"block shape: work block [press] holds 1 activities, outside the effective 2-2 per block"})
	if err != nil {
		t.Fatalf("RankRestartNode shape: %v", err)
	}
	if ranking.Node != pipeline.StepSelectExercises {
		t.Errorf("shape restart node = %s, want SELECT_EXERCISES", ranking.Node)
	}
	if got := shapeRestartFloor(pipeline.StepPickStrategy,
		[]string{"block shape: work block [press] holds 1 activities"}); got != pipeline.StepPickStrategy {
		t.Errorf("earlier shape ranking = %s, want it to stand", got)
	}
	if got := shapeRestartFloor(pipeline.StepProgramLoad,
		[]string{"equipment: work exercise squat needs barbell"}); got != pipeline.StepProgramLoad {
		t.Errorf("non-shape ranking = %s, want it to stand", got)
	}
}

// TestRankRestartNodeFailsClosed arms the no-fallback rule: a
// decision-model failure, and an answer naming no candidate
// node, both fail the ranking instead of restarting from a node
// code picked instead.
func TestRankRestartNodeFailsClosed(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{err: errors.New("dm down")})
	if _, err := RankRestartNode(context.Background(), judgeFixtureInput(), nil, nil); err == nil {
		t.Error("ranking over a failed decision model must error")
	}

	installFakeDecisionClient(t, &fakeDecisionClient{answers: map[string]dm.Answer{
		"restart:node": {Choice: "STRUCTURE"},
	}})
	if _, err := RankRestartNode(context.Background(), judgeFixtureInput(), nil, nil); err == nil {
		t.Error("ranking naming a non-candidate node must error")
	}
}

// TestFinalizationNoticeFor arms the client notice: the worst
// blocking finding names the reason, a minor finding never does,
// and a gate rejection names the gate.
func TestFinalizationNoticeFor(t *testing.T) {
	notice := FinalizationNoticeFor([]pipeline.JudgeFinding{
		{
			Criterion: pipeline.CriterionCopyTruth, Severity: "major", Probability: 0.75,
			ResponsibleStep: string(pipeline.StepWriteCopy),
		},
		{
			Criterion: pipeline.CriterionConflictMitigation, Severity: "blocker", Probability: 0.53,
			ResponsibleStep: string(pipeline.StepProgramLoad),
		},
		{
			Criterion: pipeline.CriterionSessionCoherence, Severity: "minor", Probability: 0.99,
			ResponsibleStep: string(pipeline.StepSelectExercises),
		},
	}, pipeline.StepSelectExercises, 1)
	if notice.Criterion != "conflict_mitigation" || notice.Severity != "blocker" ||
		notice.ResponsibleStep != "PROGRAM_LOAD" || notice.RestartStep != "SELECT_EXERCISES" ||
		notice.Attempt != 1 || notice.NextAttempt != 2 {
		t.Errorf("notice = %+v, want the blocker finding and the restart", notice)
	}

	gate := FinalizationNoticeFor(nil, pipeline.StepProgramLoad, 2)
	if gate.Criterion != "deterministic_gate" || gate.ResponsibleStep != "DETERMINISTIC_GATE" ||
		gate.RestartStep != "PROGRAM_LOAD" || gate.NextAttempt != 3 {
		t.Errorf("gate notice = %+v, want the gate named as the reason", gate)
	}
}

// TestGenTrainingDAGResumeRestartsFromRankedNode arms the
// partial restart: a loop-back attempt reuses the upstream
// decision-model precompute and re-runs the harness loop with
// everything downstream of it (cycle 065), whatever node the
// ranking named.
func TestGenTrainingDAGResumeRestartsFromRankedNode(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{answers: map[string]dm.Answer{
		"muscle:quads": {Score: 2.0},
		"muscle:back":  {Score: 1.0},
		"muscle:core":  {Score: 0.1},
	}})
	installProviders(t, dagLLM())

	resume := &TrainingDAGResume{}
	req := dagFixtures(t)
	req.Resume = resume
	if _, _, err := GenTrainingDAG(context.Background(), req, nil); err != nil {
		t.Fatalf("first attempt: %v", err)
	}
	if len(resume.Steps) == 0 {
		t.Fatal("resume holds no completed nodes after the first attempt")
	}

	run := func(restart pipeline.GenerationStep) []pipeline.GenerationStep {
		var mu sync.Mutex
		var progressed []pipeline.GenerationStep
		req := dagFixtures(t)
		req.Resume = resume
		req.RestartNode = restart
		req.RetryFeedback = "adversarial judge blocked the previous attempt"
		training, steps, err := GenTrainingDAG(context.Background(), req,
			func(event pipeline.ProgressEvent) {
				mu.Lock()
				progressed = append(progressed, event.Step)
				mu.Unlock()
			})
		if err != nil {
			t.Fatalf("restart from %s: %v", restart, err)
		}
		if training.Name != "Iron Morning" {
			t.Errorf("restart from %s training = %+v", restart, training)
		}
		// the trajectory still records every node: reused
		// upstream steps ride along with the re-run ones
		seen := make(map[string]bool, len(steps))
		for _, step := range steps {
			seen[step.Step] = true
		}
		for _, want := range []pipeline.GenerationStep{
			pipeline.StepAnalyzeRecovery, pipeline.StepSelectExercises,
			pipeline.StepProgramLoad, pipeline.StepWriteCopy,
		} {
			if !seen[string(want)] {
				t.Errorf("restart from %s trajectory misses %s", restart, want)
			}
		}
		return progressed
	}

	for _, restart := range []pipeline.GenerationStep{
		pipeline.StepWriteCopy, pipeline.StepSelectExercises, pipeline.StepHarnessLoop,
	} {
		progressed := run(restart)
		reran := make(map[pipeline.GenerationStep]bool, len(progressed))
		for _, step := range progressed {
			reran[step] = true
		}
		for _, want := range []pipeline.GenerationStep{
			pipeline.StepHarnessLoop, pipeline.StepSelectExercises,
			pipeline.StepProgramLoad, pipeline.StepWriteCopy,
		} {
			if !reran[want] {
				t.Errorf("restart from %s did not re-run %s", restart, want)
			}
		}
		for _, reused := range []pipeline.GenerationStep{
			pipeline.StepAnalyzeRecovery, pipeline.StepReviewHistory,
			pipeline.StepCheckConstraints, pipeline.StepTargetMuscles,
		} {
			if reran[reused] {
				t.Errorf("restart from %s re-ran upstream %s", restart, reused)
			}
		}
	}
}

// Cycle 031 bubble-up: copy-truth blocks invented load reductions and
// summaries that omit or contradict a recorded rest.
func TestJudgeCopyTruthLoadReduction(t *testing.T) {
	question := judgeCriterionSpecs[pipeline.CriterionCopyTruth].question
	for _, want := range []string{
		"A load reduction claim",
		"that no decision reason records is a false claim",
		"trains a muscle group a decision",
		"omits every rested or lightened",
	} {
		if !strings.Contains(question, want) {
			t.Errorf("copy-truth question misses %q", want)
		}
	}
}

// Rest step regression: a generated rest off the step fails
// the gate; an explicit user program keeps its exact rests.
func TestDeterministicGateRestStep(t *testing.T) {
	in := judgeFixtureInput()
	in.RestStepSeconds = 10
	in.Training.Routines[1].Rest = 7
	in.Training.Routines[1].Blocks[0].Rest = 45
	in.Training.Routines[1].Blocks[0].Activities[0].Rest = 34
	gate := DeterministicGate(in)
	if gate.Passed ||
		!strings.Contains(strings.Join(gate.Violations, ";"), "rest off step") {
		t.Fatalf("gate = %+v, want rest off step violations", gate)
	}
	if len(gate.Violations) != 3 {
		t.Errorf("violations = %v, want routine, block and activity", gate.Violations)
	}

	in.ExplicitProgram = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("explicit program gate = %+v, want pass with verbatim rests", gate)
	}
}

// TestDeterministicGateBlockShape proves the cycle 041 shape
// gate: a work block outside the declared activity or repeat
// range fails, a compliant pair passes, a pinned opener block
// is exempt, and undeclared ranges or explicit programs check
// nothing.
func TestDeterministicGateBlockShape(t *testing.T) {
	shape := func(in *JudgeInput) {
		in.ActivitiesPerBlock = model.CountRange{Min: 2, Max: 2}
		in.BlockRepeats = model.CountRange{Min: 3, Max: 4}
	}

	// one activity repeated far past the declared maximum.
	in := judgeFixtureInput()
	shape(&in)
	in.Training.Routines[1].Blocks[0] = model.Block{
		Repeats: 17, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 16, Rest: 30}},
	}
	gate := DeterministicGate(in)
	if gate.Passed || len(gate.Violations) != 2 {
		t.Fatalf("degenerate shape gate = %+v, want activity and repeat violations", gate)
	}
	// cycle 056: the violation names the broken block, so the
	// correction feedback identifies the orphaned exercise.
	if !strings.Contains(strings.Join(gate.Violations, ";"), "work block [push-up] holds 1 activities") {
		t.Errorf("shape violations = %v, want the orphan block named", gate.Violations)
	}

	// the compliant pair passes.
	in = judgeFixtureInput()
	shape(&in)
	in.Training.Routines[1].Blocks[0].Repeats = 4
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("compliant shape gate = %+v, want pass", gate)
	}

	// a pinned opener block alone at one repeat is exempt.
	in = judgeFixtureInput()
	shape(&in)
	in.Training.Routines[1].Blocks = append([]model.Block{
		{Repeats: 1, Activities: []model.Activity{{ExerciseID: "treadmill-walk", Duration: 300}}},
	}, in.Training.Routines[1].Blocks...)
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "opener", Name: "Walking On Incline Treadmill", ExerciseID: "treadmill-walk", Minutes: 5},
	}
	in.EquipmentIDs = append(in.EquipmentIDs, "treadmill")
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("opener shape gate = %+v, want pass", gate)
	}

	// undeclared ranges and explicit programs check nothing.
	in = judgeFixtureInput()
	in.Training.Routines[1].Blocks[0].Repeats = 17
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("undeclared shape gate = %+v, want pass", gate)
	}
	shape(&in)
	in.ExplicitProgram = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("explicit shape gate = %+v, want pass", gate)
	}
}

// TestDeterministicGatePinPresence proves the cycle 041 pin
// gate: an absent asked exercise and a displaced opener fail,
// while a pin that lost on the record and a demoted second
// opener pass.
func TestDeterministicGatePinPresence(t *testing.T) {
	in := judgeFixtureInput()
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "exercise", Name: "Barbell Standing Overhead Press", ExerciseID: "overhead-press"},
	}
	if gate := DeterministicGate(in); gate.Passed ||
		!strings.Contains(strings.Join(gate.Violations, " "), "pin presence") {
		t.Fatalf("absent pin gate = %+v, want pin presence violation", gate)
	}

	// the same pin lost to a hard floor on the record: absent
	// by design, substitution recorded upstream.
	in.Conflicts = []pipeline.ConflictRecord{
		{
			Element: "Barbell Standing Overhead Press", Kind: "exercise",
			Opponent: "equipment", Winner: "hard_floor",
		},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("hard-floor pin gate = %+v, want pass", gate)
	}

	// an opener present but not opening at its asked minutes.
	in = judgeFixtureInput()
	in.Training.Routines[1].Blocks = append(in.Training.Routines[1].Blocks, model.Block{
		Repeats: 1, Activities: []model.Activity{{ExerciseID: "treadmill-walk", Duration: 300}},
	})
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "opener", Name: "Walking On Incline Treadmill", ExerciseID: "treadmill-walk", Minutes: 5},
	}
	in.EquipmentIDs = append(in.EquipmentIDs, "treadmill")
	if gate := DeterministicGate(in); gate.Passed ||
		!strings.Contains(strings.Join(gate.Violations, " "), "does not open") {
		t.Fatalf("displaced opener gate = %+v, want opener violation", gate)
	}

	// demoted second opener: present as a named exercise, the
	// position claim is exempt on the record.
	in.Conflicts = []pipeline.ConflictRecord{
		{
			Element: "Walking On Incline Treadmill", Kind: "opener",
			Opponent: "higher-rank element", Winner: "filter", ExerciseID: "treadmill-walk",
		},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("demoted opener gate = %+v, want pass", gate)
	}
}

// TestDeterministicGateExplicitPinPresence proves cycle 067:
// an explicit program movement absent from the work program
// violates in the soft-pin presence form, a present pin passes,
// the recorded avoid-list refusal is the only exception, and a
// refusal for a missing load target still violates.
func TestDeterministicGateExplicitPinPresence(t *testing.T) {
	in := judgeFixtureInput()
	in.ExplicitProgram = true
	in.ExplicitPinIDs = []string{"push-up", "overhead-press"}
	gate := DeterministicGate(in)
	if gate.Passed || len(gate.Violations) != 1 ||
		!strings.Contains(gate.Violations[0], "pin presence") ||
		!strings.Contains(gate.Violations[0], "overhead-press") {
		t.Fatalf("absent explicit pin gate = %+v, want one pin presence violation", gate)
	}

	in.ExplicitPinIDs = []string{"push-up", "barbell-deadlift"}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("present explicit pins gate = %+v, want pass", gate)
	}

	in.ExplicitPinIDs = []string{"push-up", "overhead-press"}
	in.Conflicts = []pipeline.ConflictRecord{{
		Element: "Barbell Standing Overhead Press", Kind: "exercise",
		Opponent: "load", Winner: "load", ExerciseID: "overhead-press",
		Reason: "the explicit program pin could not be restored with a valid dose: avoid-listed exercise",
	}}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("avoid-listed explicit pin gate = %+v, want pass", gate)
	}

	in.Conflicts[0].Reason = "the explicit program pin could not be restored with a valid dose: no load target for loadable exercise"
	if gate := DeterministicGate(in); gate.Passed {
		t.Errorf("untargeted explicit pin gate = %+v, want the violation to stand", gate)
	}
}

// Cycle 054: in a duration-kind methodology a weighted work
// station carrying kilograms extraction never priced is
// invented load and fails the gate. A priced target, a pin,
// an explicit program, a rep_range methodology, and weight 0
// all pass.
func TestDeterministicGateInventedLoad(t *testing.T) {
	input := func() JudgeInput {
		return JudgeInput{
			DurationMinutes: 30,
			Training: &model.Training{
				Methodology: "fixture",
				Routines: []model.Routine{
					{Type: "work", Blocks: []model.Block{
						{Repeats: 4, Activities: []model.Activity{
							{ExerciseID: "loaded-carry", Duration: 40, WeightKg: 20},
						}},
					}},
				},
			},
			Exercises: map[string]model.Exercise{
				"loaded-carry": {
					ID: "loaded-carry", Name: "Loaded Carry",
					Muscles: []string{"legs"}, PrimaryMuscles: []string{"legs"},
					Equipment: []string{"dumbbell"}, Loadable: true,
					MovementPattern: []string{"Carry"},
				},
			},
			LoadKind: model.LoadKindDuration,
		}
	}
	gate := DeterministicGate(input())
	if gate.Passed || len(gate.Violations) != 1 ||
		!strings.Contains(gate.Violations[0], "invented load") {
		t.Fatalf("gate = %+v, want one invented load violation", gate)
	}

	targeted := input()
	targeted.LoadTargets = []pipeline.LoadTarget{{
		ExerciseID: "loaded-carry", ClassID: "large_compound",
		Kind: "prior", WeightKg: 14,
	}}
	if gate := DeterministicGate(targeted); !gate.Passed {
		t.Errorf("targeted gate = %+v, want pass", gate)
	}

	pinned := input()
	pinned.Elements = []pipeline.ExplicitElement{{
		Kind: "exercise", ExerciseID: "loaded-carry", Rank: 2,
	}}
	if gate := DeterministicGate(pinned); !gate.Passed {
		t.Errorf("pinned gate = %+v, want pass", gate)
	}

	explicit := input()
	explicit.ExplicitProgram = true
	if gate := DeterministicGate(explicit); !gate.Passed {
		t.Errorf("explicit gate = %+v, want pass", gate)
	}

	repRange := input()
	repRange.LoadKind = model.LoadKindRepRange
	if gate := DeterministicGate(repRange); !gate.Passed {
		t.Errorf("rep_range gate = %+v, want pass", gate)
	}

	zero := input()
	zero.Training.Routines[0].Blocks[0].Activities[0].WeightKg = 0
	if gate := DeterministicGate(zero); !gate.Passed {
		t.Errorf("weight zero gate = %+v, want pass", gate)
	}
}

// Cycle 054: the priced targets ride the recorded load step
// and the gate reads them back from it.
func TestLoadTargetsFromSteps(t *testing.T) {
	load := pipeline.LoadProgramming{LoadTargets: []pipeline.LoadTarget{{
		ExerciseID: "loaded-carry", ClassID: "large_compound",
		Kind: "prior", WeightKg: 14,
	}}}
	raw, err := json.Marshal(load)
	if err != nil {
		t.Fatal(err)
	}
	steps := []model.ModelStep{{
		Step: string(pipeline.StepProgramLoad),
		LLM:  datatypes.NewJSONType(model.LLMStep{Output: string(raw)}),
	}}
	targets := LoadTargetsFromSteps(steps)
	if len(targets) != 1 || targets[0].ExerciseID != "loaded-carry" ||
		targets[0].WeightKg != 14 {
		t.Fatalf("targets from steps = %+v", targets)
	}
	if got := LoadTargetsFromSteps(nil); got != nil {
		t.Fatalf("targets without steps = %+v, want none", got)
	}
}
