package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// scriptedToolSession replays canned model turns for the loop
// tests: text turns, tool calls, and transport errors.
type scriptedToolSession struct {
	turns []ToolTurn
	err   error
	sent  []string
	// onSend observes the system and each user text, for
	// prompt-content regressions.
	system string
	onSend func(system, user string)
}

func (s *scriptedToolSession) send(_ context.Context, user string, _ []ToolResult) (ToolTurn, error) {
	s.sent = append(s.sent, user)
	if s.onSend != nil && user != "" {
		s.onSend(s.system, user)
	}
	if s.err != nil {
		return ToolTurn{}, s.err
	}
	if len(s.turns) == 0 {
		return ToolTurn{Text: "no more turns"}, nil
	}
	turn := s.turns[0]
	s.turns = s.turns[1:]
	turn.Step.Model = "scripted"
	return turn, nil
}

func toolTurn(name, arguments string) ToolTurn {
	return ToolTurn{Calls: []ToolCall{{ID: "call_" + name, Name: name, Arguments: arguments}}}
}

func draftJSON(t *testing.T, draft harnessDraft) string {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"draft": draft})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// harnessFixtureDraft is the canned committed draft the fake
// provider drives through validate and commit: the same
// session dagLLM answers node by node, with the load at the
// unpriced weight the fixture prices.
func harnessFixtureDraft() harnessDraft {
	return harnessDraft{
		Strategy: pipeline.Strategy{
			Methodology: "strength", MethodologyReason: "fits",
			VolumeTarget: "high", IntensityTarget: "moderate",
			Summarizable: pipeline.Summarizable{Summary: "strength chosen"},
		},
		Selection: pipeline.ExerciseSelection{
			Exercises: []pipeline.SelectedExercise{
				{ExerciseID: "squat", Phase: "work", Rationale: "main lift"},
				{ExerciseID: "hip-stretch", Phase: "warmup", Rationale: "prep"},
				{ExerciseID: "cat-cow", Phase: "cooldown", Rationale: "downshift"},
			},
			Summarizable: pipeline.Summarizable{Summary: "balanced pick"},
		},
		Load: pipeline.LoadProgramming{
			Routines: []pipeline.ProgrammedRoutine{
				{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{
					{Repeats: 1, Activities: []pipeline.ProgrammedActivity{
						{ExerciseID: "hip-stretch", Duration: 30},
					}},
				}},
				{Type: "work", Rest: 60, Blocks: []pipeline.ProgrammedBlock{
					{Repeats: 3, Rest: 90, Activities: []pipeline.ProgrammedActivity{
						{ExerciseID: "squat", Reps: 8, Rest: 90},
					}},
				}},
				{Type: "cooldown", Blocks: []pipeline.ProgrammedBlock{
					{Repeats: 1, Activities: []pipeline.ProgrammedActivity{
						{ExerciseID: "cat-cow", Duration: 40},
					}},
				}},
			},
			Summarizable: pipeline.Summarizable{Summary: "structured load"},
		},
		Copy: pipeline.CreativeCopy{Name: "Iron Morning", Description: "a strong session"},
	}
}

func harnessFixtureEnv(t *testing.T) *harnessEnv {
	t.Helper()
	req := dagFixtures(t)
	return &harnessEnv{
		req:          req,
		workDuration: req.Duration,
		tracker:      NewKnowledgeTracker(),
	}
}

func TestHarnessValidateFixtureDraft(t *testing.T) {
	env := harnessFixtureEnv(t)
	result := env.validateDraft(harnessFixtureDraft())
	if !result.Valid {
		t.Fatalf("fixture draft violations = %v", result.Violations)
	}
}

func TestHarnessValidateEnforcement(t *testing.T) {
	env := harnessFixtureEnv(t)
	cases := map[string]func(*harnessDraft){
		"unknown methodology": func(d *harnessDraft) { d.Strategy.Methodology = "nope" },
		"unknown exercise": func(d *harnessDraft) {
			d.Selection.Exercises[0].ExerciseID = "ghost"
		},
		"invented load": func(d *harnessDraft) {
			d.Load.Routines[1].Blocks[0].Activities[0].WeightKg = 60
		},
		"duplicate selection": func(d *harnessDraft) {
			d.Selection.Exercises = append(d.Selection.Exercises, d.Selection.Exercises[0])
		},
		"negative dose": func(d *harnessDraft) {
			d.Load.Routines[1].Blocks[0].Activities[0].Reps = -1
			d.Load.Routines[1].Blocks[0].Activities[0].Duration = 10
		},
		"unknown modifier": func(d *harnessDraft) {
			d.Load.Routines[1].Blocks[0].Activities[0].Modifiers = []string{"nope"}
		},
		"empty copy": func(d *harnessDraft) { d.Copy.Name = "" },
		"bad volume target": func(d *harnessDraft) {
			d.Strategy.VolumeTarget = "extreme"
		},
	}
	for name, mutate := range cases {
		draft := harnessFixtureDraft()
		mutate(&draft)
		if result := env.validateDraft(draft); result.Valid {
			t.Errorf("%s: draft validated, want violations", name)
		}
	}
}

func TestHarnessSearchServableOnly(t *testing.T) {
	env := harnessFixtureEnv(t)
	env.history.AvoidExercises = []string{"deadlift"}
	env.effectivePatterns = []string{"Squat"}
	env.feedback.rest = map[string]bool{"core": true}
	result, err := env.searchExercises(harnessSearchArgs{Phase: "work", Methodology: "strength"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	for _, banned := range []string{"deadlift", "plank"} {
		if strings.Contains(string(encoded), `"`+banned+`"`) {
			t.Errorf("search returned %s: %s", banned, encoded)
		}
	}
	if _, err := env.searchExercises(harnessSearchArgs{Methodology: "nope"}); err == nil {
		t.Error("unknown methodology must error, not be ignored")
	}
	if _, err := env.searchExercises(harnessSearchArgs{Phase: "sideways"}); err == nil {
		t.Error("unknown phase must error")
	}
	if _, err := env.searchExercises(harnessSearchArgs{Limit: 500}); err == nil {
		t.Error("out-of-range limit must error")
	}
}

func TestHarnessPriceLoad(t *testing.T) {
	env := harnessFixtureEnv(t)
	result, err := env.priceLoad(harnessPriceArgs{
		ExerciseIDs: []string{"squat", "squat"}, Methodology: "strength",
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	if !strings.Contains(string(encoded), "never invent kilograms") {
		t.Errorf("unpriced rule missing: %s", encoded)
	}
	if _, err := env.priceLoad(harnessPriceArgs{
		ExerciseIDs: []string{"ghost"}, Methodology: "strength",
	}); err == nil {
		t.Error("unknown exercise id must error")
	}
	if _, err := env.priceLoad(harnessPriceArgs{Methodology: "nope"}); err == nil {
		t.Error("unknown methodology must error")
	}
}

func TestHarnessCommitRefusal(t *testing.T) {
	env := harnessFixtureEnv(t)
	stats := harnessStats{ToolCalls: map[string]int{}}
	state := &harnessToolState{env: env, stats: &stats}
	if _, committed := state.execute(ToolCall{Name: "commit", Arguments: "{}"}); committed {
		t.Error("commit before validate must refuse")
	}
	invalid := harnessFixtureDraft()
	invalid.Copy.Name = ""
	state.execute(ToolCall{Name: "validate", Arguments: draftJSON(t, invalid)})
	if _, committed := state.execute(ToolCall{Name: "commit", Arguments: "{}"}); committed {
		t.Error("commit of a violated draft must refuse")
	}
	state.execute(ToolCall{Name: "validate", Arguments: draftJSON(t, harnessFixtureDraft())})
	if _, committed := state.execute(ToolCall{Name: "commit", Arguments: "{}"}); !committed {
		t.Error("commit of a zero-violation draft must succeed")
	}
	if _, committed := state.execute(ToolCall{Name: "nope", Arguments: "{}"}); committed {
		t.Error("unknown tool must not commit")
	}
	if _, committed := state.execute(ToolCall{Name: "validate", Arguments: `{"draft":{},"extra":1}`}); committed {
		t.Error("unknown argument field must not commit")
	}
}

// installScriptedTools points the reasoning pool at a fake
// provider whose tool session replays the given turns.
func installScriptedTools(t *testing.T, session *scriptedToolSession) {
	t.Helper()
	installProviders(t, &fakeLLM{model: "scripted", toolSession: session})
}

func TestHarnessLoopContinuationThenCommit(t *testing.T) {
	session := &scriptedToolSession{turns: []ToolTurn{
		{Text: `{"methodology":"strength"}`},
		toolTurn("validate", draftJSON(t, harnessFixtureDraft())),
		toolTurn("commit", "{}"),
	}}
	installScriptedTools(t, session)
	result, err := runHarnessLoop(context.Background(), harnessFixtureEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Stats.Committed || result.Stats.Continuations != 1 {
		t.Errorf("stats = %+v, want committed after one continuation", result.Stats)
	}
	if len(session.sent) != 3 || !strings.Contains(session.sent[1], "no tool call") {
		t.Errorf("continuation not sent: %q", session.sent)
	}
}

func TestHarnessLoopContinuationCapFailsLoud(t *testing.T) {
	session := &scriptedToolSession{turns: []ToolTurn{
		{Text: "plan"}, {Text: "plan"}, {Text: "plan"},
	}}
	installScriptedTools(t, session)
	result, err := runHarnessLoop(context.Background(), harnessFixtureEnv(t))
	if err == nil || !strings.Contains(err.Error(), "continuation cap") {
		t.Fatalf("err = %v, want continuation cap", err)
	}
	if result == nil || len(result.Stats.Trace) != 3 {
		t.Errorf("partial result trace = %+v, want the three text turns recorded", result)
	}
}

func TestHarnessLoopTurnCapFailsLoud(t *testing.T) {
	turns := make([]ToolTurn, 0, harnessMaxTurns)
	for range harnessMaxTurns {
		turns = append(turns, toolTurn("search_exercises", `{"phase":"work"}`))
	}
	installScriptedTools(t, &scriptedToolSession{turns: turns})
	if _, err := runHarnessLoop(context.Background(), harnessFixtureEnv(t)); err == nil ||
		!strings.Contains(err.Error(), "turn cap") {
		t.Fatalf("err = %v, want turn cap", err)
	}
}

func TestHarnessLoopTransportErrorFailsLoud(t *testing.T) {
	installScriptedTools(t, &scriptedToolSession{err: errors.New("upstream down")})
	if _, err := runHarnessLoop(context.Background(), harnessFixtureEnv(t)); err == nil ||
		!strings.Contains(err.Error(), "upstream down") {
		t.Fatalf("err = %v, want the transport error named", err)
	}
}

func TestHarnessPromptHasNoStrategyJSONInstruction(t *testing.T) {
	env := harnessFixtureEnv(t)
	system, user := env.contextPrompt()
	if strings.Contains(system, "Output a JSON object") {
		t.Error("harness system carries the strategy node JSON instruction")
	}
	for _, want := range []string{"search_exercises", "price_load", "validate", "commit", "strength"} {
		if !strings.Contains(system, want) {
			t.Errorf("harness system misses %q", want)
		}
	}
	for _, want := range []string{"DECISION MODEL PRECOMPUTE", "METHODOLOGY WORK RULES", "slot_count="} {
		if !strings.Contains(user, want) {
			t.Errorf("harness user misses %q", want)
		}
	}
}

var _ = model.LLMStep{}
