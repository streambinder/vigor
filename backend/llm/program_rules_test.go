package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Armed regressions for the four defects of a strength session
// that closed with unrequested cardio work, stacked two heavy
// stations of one pattern under a contraindicated pattern,
// programmed transition rests the copy described as long rests,
// and claimed equipment and past feedback the program did not
// contain. Fixtures are generic: patterns, mechanic and the
// methodology record carry every rule.

func programRulesMethodology(work model.MethodologyWork) *model.Methodology {
	m := &model.Methodology{ID: "fixture", Name: "Fixture"}
	_ = m.SetWork(work)
	return m
}

func programRulesPool() []model.Exercise {
	return []model.Exercise{
		{ID: "cardio-a", Name: "Cardio A", MovementPattern: []string{"Cardio"}, Mechanic: "compound", Equipment: []string{"cardio machine"}},
		{ID: "cardio-b", Name: "Cardio B", MovementPattern: []string{"Cardio"}, Mechanic: "compound", Equipment: []string{"cardio machine"}},
		{ID: "hinge-a", Name: "Hinge A", MovementPattern: []string{"Hinge"}, Mechanic: "compound", Equipment: []string{"lever machine"}},
		{ID: "hinge-b", Name: "Hinge B", MovementPattern: []string{"Hinge"}, Mechanic: "compound", Equipment: []string{"smith machine"}},
		{ID: "push-a", Name: "Push A", MovementPattern: []string{"Push"}, Mechanic: "compound", Equipment: []string{"press machine"}},
		{ID: "extension-a", Name: "Extension A", MovementPattern: []string{"Hinge"}, Mechanic: "isolation", Patterns: []string{"spinal-extension"}},
	}
}

func programRulesByID(pool []model.Exercise) map[string]model.Exercise {
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	return byID
}

// Defect 1: cardio work only where the methodology admits it or
// a pin asked for it; an explicit program keeps its pool.
func TestFilterUnrequestedCardioWork(t *testing.T) {
	pool := programRulesPool()
	strength := programRulesMethodology(model.MethodologyWork{MinCompoundRestSeconds: 90})
	filtered := filterUnrequestedCardioWork(pool, strength, false,
		map[string]bool{"cardio-a": true})
	ids := make(map[string]bool)
	for _, ex := range filtered {
		ids[ex.ID] = true
	}
	if ids["cardio-b"] {
		t.Error("unrequested cardio station survived the pool filter")
	}
	if !ids["cardio-a"] {
		t.Error("pinned cardio opener left the pool")
	}
	conditioning := programRulesMethodology(model.MethodologyWork{AllowsCardioWork: true})
	if got := filterUnrequestedCardioWork(pool, conditioning, false, nil); len(got) != len(pool) {
		t.Errorf("cardio-admitting methodology pool = %d, want %d", len(got), len(pool))
	}
	if got := filterUnrequestedCardioWork(pool, strength, true, nil); len(got) != len(pool) {
		t.Errorf("explicit program pool = %d, want %d", len(got), len(pool))
	}
}

// Defect 1, gate net: an unpinned cardio station in work fails
// the gate where the methodology does not admit it; pinned,
// admitted and explicit-program cardio pass.
func TestGateUnrequestedCardioWork(t *testing.T) {
	in := judgeFixtureInput()
	in.EquipmentIDs = append(in.EquipmentIDs, "treadmill")
	in.Training.Routines[1].Blocks[0].Activities = append(
		in.Training.Routines[1].Blocks[0].Activities,
		model.Activity{ExerciseID: "treadmill-walk", Duration: 320})
	gate := DeterministicGate(in)
	if gate.Passed || !strings.Contains(strings.Join(gate.Violations, ";"), "unrequested cardio work") {
		t.Fatalf("gate = %+v, want unrequested cardio violation", gate)
	}
	in.CardioWorkAllowed = true
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("cardio-admitting gate = %+v, want pass", gate)
	}
	in.CardioWorkAllowed = false
	in.Elements = []pipeline.ExplicitElement{
		{Kind: "finisher", Name: "Walking On Incline Treadmill", ExerciseID: "treadmill-walk", Source: "request", Rank: 2, Matched: true},
	}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("pinned finisher gate = %+v, want pass", gate)
	}
}

// Defect 2: the non-pin heavy station of a duplicated pattern
// leaves the block under a contraindicated pattern; without the
// constraint it stays, and a pinned station counts as the first
// of its pattern wherever it sits, so its non-pin partner is
// the duplicate that leaves (cycle 074). The tagged extension
// exercise matches the contraindication through its data tag.
func TestDropDuplicateHeavyPatternActivities(t *testing.T) {
	byID := programRulesByID(programRulesPool())
	newLoad := func() pipeline.LoadProgramming {
		return pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{
				{Repeats: 3, Rest: 60, Activities: []pipeline.ProgrammedActivity{
					{ExerciseID: "hinge-a", Reps: 7, WeightKg: 70, Rest: 30},
					{ExerciseID: "push-a", Reps: 7, WeightKg: 45, Rest: 30},
					{ExerciseID: "hinge-b", Reps: 7, WeightKg: 55, Rest: 30},
				}},
			}},
		}}
	}
	got := dropDuplicateHeavyPatternActivities(newLoad(), true, nil, byID)
	activities := got.Routines[0].Blocks[0].Activities
	if len(activities) != 2 || activities[1].ExerciseID != "push-a" {
		t.Fatalf("activities = %+v, want the second hinge dropped", activities)
	}
	if got := dropDuplicateHeavyPatternActivities(newLoad(), false, nil, byID); len(got.Routines[0].Blocks[0].Activities) != 3 {
		t.Error("unconstrained program lost a station")
	}
	pinned := dropDuplicateHeavyPatternActivities(newLoad(), true,
		map[string]bool{"hinge-b": true}, byID)
	kept := pinned.Routines[0].Blocks[0].Activities
	if len(kept) != 2 || kept[0].ExerciseID != "push-a" ||
		kept[1].ExerciseID != "hinge-b" {
		t.Errorf("pinned activities = %+v, want the pin kept and its non-pin partner dropped", kept)
	}
	if !matchesContraindicatedPattern(byID["extension-a"], []string{"spinal extension"}) {
		t.Error("spinal-extension tag does not match the contraindicated pattern")
	}
}

// Defect 2, gate net: the duplicated heavy stack fails the gate
// under a contraindicated pattern and passes without one.
func TestGateDuplicatedHeavyPattern(t *testing.T) {
	in := judgeFixtureInput()
	exercises := judgeFixtureExercises()
	exercises["barbell-deadlift"] = model.Exercise{
		ID: "barbell-deadlift", Name: "Barbell Deadlift", Muscles: []string{"back"},
		Equipment: []string{"barbell"}, MovementPattern: []string{"Hinge"}, Mechanic: "compound",
	}
	exercises["romanian-deadlift"] = model.Exercise{
		ID: "romanian-deadlift", Name: "Romanian Deadlift", Muscles: []string{"glutes"},
		Equipment: []string{"barbell"}, MovementPattern: []string{"Hinge"}, Mechanic: "compound",
	}
	in.Exercises = exercises
	in.Training.Routines[1].Blocks[0].Activities = []model.Activity{
		{ExerciseID: "barbell-deadlift", Reps: 7, WeightKg: 70, Rest: 30},
		{ExerciseID: "romanian-deadlift", Reps: 7, WeightKg: 55, Rest: 30},
	}
	in.ContraindicatedPatterns = []string{"spinal extension"}
	gate := DeterministicGate(in)
	if gate.Passed || !strings.Contains(strings.Join(gate.Violations, ";"), "duplicated heavy pattern") {
		t.Fatalf("gate = %+v, want duplicated heavy pattern violation", gate)
	}
	in.ContraindicatedPatterns = nil
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("unconstrained gate = %+v, want pass", gate)
	}
}

// Defect 3: straight compound sets gain the declared rest floor;
// a rotating block whose same-exercise interval already meets it
// keeps its short transitions.
func TestEnforceCompoundRestFloor(t *testing.T) {
	byID := programRulesByID(programRulesPool())
	newStraight := func() pipeline.LoadProgramming {
		return pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{
				{Repeats: 3, Rest: 30, Activities: []pipeline.ProgrammedActivity{
					{ExerciseID: "hinge-a", Reps: 7, WeightKg: 70, Rest: 30},
				}},
			}},
		}}
	}
	got := enforceCompoundRestFloor(newStraight(), 90, 10, byID)
	activity := got.Routines[0].Blocks[0].Activities[0]
	// Cycle 051: the effective interval is the block rest alone,
	// never activity plus block; the deficit lands on the block
	// rest because that rest is the effective one.
	if got.Routines[0].Blocks[0].Rest < 90 || activity.Rest != 30 {
		t.Errorf("straight-set block rest = %ds activity rest = %ds, want block at the 90s floor",
			got.Routines[0].Blocks[0].Rest, activity.Rest)
	}
	rotating := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Rest: 60, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "hinge-a", Reps: 7, WeightKg: 70, Rest: 34},
				{ExerciseID: "push-a", Reps: 7, WeightKg: 45, Rest: 34},
				{ExerciseID: "hinge-b", Reps: 7, WeightKg: 55, Rest: 34},
			}},
		}},
	}}
	// hinge-b is a second hinge station; the floor accounting
	// reads each station's own interval, which rotation already
	// carries past the floor, so no rest moves.
	got = enforceCompoundRestFloor(rotating, 90, 10, byID)
	block := got.Routines[0].Blocks[0]
	if block.Rest != 60 || block.Activities[0].Rest != 34 {
		t.Errorf("rotating block rests moved: %+v", block)
	}
	if got := enforceCompoundRestFloor(newStraight(), 0, 10, byID); got.Routines[0].Blocks[0].Activities[0].Rest != 30 {
		t.Error("no declared floor moved a rest")
	}
}

// Defect 4: only applied progressions reach the copy; the
// program facts name the equipment actually used and the real
// transition rests; a conflict already woven in the copy
// language is not appended again in raw labels.
func TestCopyTruthProgramFacts(t *testing.T) {
	byID := programRulesByID(programRulesPool())
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Rest: 60, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "hinge-a", Reps: 7, WeightKg: 70, Rest: 34},
				{ExerciseID: "push-a", Reps: 7, WeightKg: 45, Rest: 34, Modifiers: []string{"pause"}},
			}},
		}},
	}}
	progressions := []pipeline.ProgressionSignal{
		{ExerciseID: "hinge-a", Action: "add_modifier", Signal: "too_easy"},
		{ExerciseID: "push-a", Action: "add_modifier", Signal: "too_easy"},
		{ExerciseID: "cardio-a", Action: "add_modifier", Signal: "too_easy"},
		{ExerciseID: "hinge-a", Action: "increase_weight", FromWeight: 60, Signal: "too_easy"},
	}
	kept := appliedProgressions(progressions, load)
	if len(kept) != 2 {
		t.Fatalf("applied progressions = %+v, want the modified and the heavier station only", kept)
	}
	facts := programCopyFacts(load, byID)
	for _, want := range []string{"lever machine", "press machine", "34-34s", "rotate in rounds"} {
		if !strings.Contains(facts, want) {
			t.Errorf("program facts %q missing %q", facts, want)
		}
	}
	if strings.Contains(facts, "cable") {
		t.Errorf("program facts claim unused equipment: %q", facts)
	}
	// The pool type label never reaches the copy: paraphrasing
	// its joined equipment kinds claimed kinds the program
	// does not use, generation after generation.
	summary := copyFacingDerivedSummary(
		"Methodology: strength. Type: machines_cables. Goals: posture")
	if strings.Contains(summary, "machines_cables") ||
		!strings.Contains(summary, "Methodology: strength") {
		t.Errorf("copy summary = %q, want the type segment gone", summary)
	}
	trail := copyFacingWhyTrail([]pipeline.DecisionReason{
		{Decision: "type", Subject: "machines_cables"},
		{Decision: "methodology", Subject: "strength"},
	})
	if len(trail) != 1 || trail[0].Decision != "methodology" {
		t.Errorf("copy why trail = %+v, want the type line gone", trail)
	}
	// A tagged core station matches its contraindicated phrase:
	// the data tag, not the exercise name, closes the filter.
	core := model.Exercise{
		ID: "core-a", Name: "Core A",
		Patterns: []string{"deep-spinal-flexion", "loaded-rotation"},
	}
	for _, phrase := range []string{"deep spinal flexion", "loaded rotation"} {
		if !matchesContraindicatedPattern(core, []string{phrase}) {
			t.Errorf("tagged core station does not match %q", phrase)
		}
	}

	muscles := []model.Muscle{{ID: "legs", Aliases: []string{"gambe"}}}
	conflicts := []pipeline.ConflictRecord{
		{Element: "legs", Kind: "muscle", Opponent: "recovery", Winner: "prompt"},
	}
	if !copyAlreadyWeavesConflicts(
		"Le gambe restano in sessione nonostante il recupero.", conflicts, muscles) {
		t.Error("woven conflict not recognized in the copy language")
	}
	if copyAlreadyWeavesConflicts(
		"Focus su gambe e schiena.", conflicts, muscles) {
		t.Error("muscle named without the opponent counted as woven")
	}
	line := conflictCopyLine(conflicts, "italian")
	if strings.Contains(line, "recovery") || !strings.Contains(line, "il recupero") {
		t.Errorf("conflict line = %q, want the opponent in the copy language", line)
	}
}

// The judge questions arm the three reading defects: unrequested
// cardio and density under coherence, the duplicated heavy stack
// under conflict, equipment and past-feedback claims under copy
// truth.
func TestJudgeQuestionsArmProgramDefects(t *testing.T) {
	coherence := judgeCriterionSpecs[pipeline.CriterionSessionCoherence].question
	for _, want := range []string{"cardio-pattern station", "no element asked for", "incoherent density"} {
		if !strings.Contains(coherence, want) {
			t.Errorf("coherence question missing %q", want)
		}
	}
	conflict := judgeCriterionSpecs[pipeline.CriterionConflictMitigation].question
	if !strings.Contains(conflict, "one movement pattern alternating in one block") {
		t.Error("conflict question does not arm the duplicated heavy stack")
	}
	copyTruth := judgeCriterionSpecs[pipeline.CriterionCopyTruth].question
	for _, want := range []string{"equipment kind", "past-feedback claim"} {
		if !strings.Contains(copyTruth, want) {
			t.Errorf("copy truth question missing %q", want)
		}
	}
}

// Rest step regression: the load rests quantize to the step,
// and the compound floor raises its rest rounded up to the
// step, so the interval meets the floor on the step instead
// of precise to the second.
func TestQuantizeLoadRestsAndFloorRoundsUp(t *testing.T) {
	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "warmup", Rest: 7, Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 1, Rest: 13, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "hinge-a", Duration: 20, Rest: 10},
			}},
		}},
		{Type: "work", Rest: 0, Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Rest: 30, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "hinge-a", Reps: 7, WeightKg: 70, Rest: 34},
			}},
		}},
	}}
	got := quantizeLoadRests(load, 10)
	warmup := got.Routines[0]
	if warmup.Rest != 10 || warmup.Blocks[0].Rest != 10 ||
		warmup.Blocks[0].Activities[0].Rest != 10 {
		t.Errorf("quantized warmup = %+v, want rests on the step", warmup)
	}
	if got.Routines[1].Blocks[0].Activities[0].Rest != 30 {
		t.Errorf("quantized work rest = %d, want 30",
			got.Routines[1].Blocks[0].Activities[0].Rest)
	}

	byID := programRulesByID(programRulesPool())
	// Effective interval is the 30s block rest against a 95s
	// floor: the deficit is 65, and the raised block rest rounds
	// up to 100. The activity rest is not effective here and
	// does not move.
	floored := enforceCompoundRestFloor(got, 95, 10, byID)
	activity := floored.Routines[1].Blocks[0].Activities[0]
	if floored.Routines[1].Blocks[0].Rest != 100 || activity.Rest != 30 {
		t.Errorf("floor-raised block rest = %ds activity rest = %ds, want 100 and 30",
			floored.Routines[1].Blocks[0].Rest, activity.Rest)
	}

	// A rotating block raises the shared block rest instead,
	// also rounded up: each station interval is 10 + 28 + 10 +
	// 28 + 10 = 86 at backend work seconds, so a 90s floor
	// needs 4 more seconds and the block rest lands on 10.
	rotating := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{
			{Repeats: 3, Rest: 0, Activities: []pipeline.ProgrammedActivity{
				{ExerciseID: "hinge-a", Reps: 7, WeightKg: 70, Rest: 10},
				{ExerciseID: "push-a", Reps: 7, WeightKg: 45, Rest: 10},
				{ExerciseID: "hinge-b", Reps: 7, WeightKg: 55, Rest: 10},
			}},
		}},
	}}
	floored = enforceCompoundRestFloor(rotating, 90, 10, byID)
	if blockRest := floored.Routines[0].Blocks[0].Rest; blockRest != 10 {
		t.Errorf("rotating floor block rest = %ds, want 10", blockRest)
	}
}

// Cycle 049: the work pool keeps only exercises the methodology
// declaration admits; pins and explicit programs stay literal.
func TestFilterMobilityWorkPool(t *testing.T) {
	pool := []model.Exercise{
		{ID: "squat"},
		{ID: "cat-cow", IsMobility: true},
		{ID: "windmill", IsMobility: true, Loadable: true},
	}
	ids := func(got []model.Exercise) map[string]bool {
		out := make(map[string]bool, len(got))
		for _, ex := range got {
			out[ex.ID] = true
		}
		return out
	}
	plain := programRulesMethodology(model.MethodologyWork{})
	if got := ids(filterMobilityWorkPool(pool, plain, false, nil)); got["cat-cow"] || got["windmill"] || !got["squat"] {
		t.Errorf("undeclared pool = %v, want squat only", got)
	}
	declared := programRulesMethodology(model.MethodologyWork{AllowsLoadedMobilityWork: true})
	if got := ids(filterMobilityWorkPool(pool, declared, false, nil)); got["cat-cow"] || !got["windmill"] {
		t.Errorf("declared pool = %v, want loaded mobility admitted", got)
	}
	mobility := programRulesMethodology(model.MethodologyWork{MobilityOnly: true})
	if got := ids(filterMobilityWorkPool(pool, mobility, false, nil)); got["squat"] || !got["cat-cow"] || !got["windmill"] {
		t.Errorf("mobility pool = %v, want flagged only", got)
	}
	if got := ids(filterMobilityWorkPool(pool, plain, false, map[string]bool{"cat-cow": true})); !got["cat-cow"] {
		t.Errorf("pinned pool = %v, want pin kept", got)
	}
	if got := filterMobilityWorkPool(pool, plain, true, nil); len(got) != len(pool) {
		t.Errorf("explicit program pool = %d, want %d", len(got), len(pool))
	}
}
