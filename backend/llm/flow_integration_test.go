//go:build integration

package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/model"
)

// Flow eval grid for GenFlowDAG, run against a real model (cycle 018,
// Phase 4).
//
// The grid is 12 cells × 3 repetitions (see flowEvalCells in
// flow_eval_scorer_test.go): durations 10/20/30 × muscles none /
// 1 / 2 × prompt none / free / conflict. Each repetition calls
// GenFlowDAG once against the Limen reasoning provider
// (https://ai.davidepucci.it, model tiro/vigor) and scores the
// finished generation with the deterministic scorer — no LLM call
// inside the scorer. Results land as JSONL in $FLOW_EVAL_OUT
// (default <tmp>/flow-eval.jsonl) plus a summary line, so the
// before/after comparison reads the same shape from both runs.
//
// Run it deliberately or overnight, never on every push: it costs
// real tokens and minutes, and CI runs unit tests only (T027).
// Set FLOW_EVAL_LABEL to tag the run ("before" / "after").
// Reasoning goes through Limen, never OpenRouter (cost rule 17/12);
// Jev still uses the stored OpenRouter credential, it exists only
// there. The Limen token comes from the stored custom.limen
// credential, fetched by the runner; never paste it in chat.
//
//	FLOW_EVAL_LABEL=after FLOW_EVAL_OUT=/tmp/flow-eval-after.jsonl \
//	  ~/workspace/custom-connectors/custom.legacy-openrouter/bin/run_vigor_integration_limen.py TestGenFlowDAGGrid

// flowEvalPool is the deterministic pose pool for the grid: the
// no-equipment mobility exercises of the real catalog, plus
// active-hang (the conflict target, which needs a pull-up bar),
// sorted by ID. Every one of the seven muscle groups is servable.
func flowEvalPool(t *testing.T) []model.Exercise {
	t.Helper()
	catalog := loadRealCatalog(t)
	var pool []model.Exercise
	for _, ex := range catalog {
		if !ex.IsMobility {
			continue
		}
		if len(ex.Equipment) == 0 || ex.ID == "active-hang" {
			pool = append(pool, ex)
		}
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i].ID < pool[j].ID })
	covered := map[string]bool{}
	for _, ex := range pool {
		for _, muscle := range ex.Muscles {
			covered[muscle] = true
		}
	}
	for _, muscle := range flowSevenMuscles {
		if !covered[muscle] {
			t.Fatalf("flow eval pool cannot serve muscle %q", muscle)
		}
	}
	if _, ok := flowPoolByID(pool)["active-hang"]; !ok {
		t.Fatal("flow eval pool is missing the conflict target active-hang")
	}
	if _, ok := flowPoolByID(pool)["childs-pose"]; !ok {
		t.Fatal("flow eval pool is missing the free-prompt target childs-pose")
	}
	return pool
}

// flowEvalRequest builds the GenFlowDAG request for one grid cell. A
// cell with no muscles requested passes all seven groups, mirroring
// the service fallback for an empty muscle list.
func flowEvalRequest(t *testing.T, cell flowEvalCell, pool []model.Exercise) FlowGenerationRequest {
	t.Helper()
	muscles := cell.Muscles
	if len(muscles) == 0 {
		muscles = flowSevenMuscles
	}
	return FlowGenerationRequest{
		Profile:    integrationProfile(t, nil, cell.Injuries),
		Muscles:    muscles,
		Exercises:  pool,
		UserPrompt: cell.Prompt,
		Duration:   cell.Duration,
	}
}

func TestGenFlowDAGGrid(t *testing.T) {
	requireReasoningProvider(t)
	// release pooled provider connections so goleak in TestMain does
	// not flag the idle HTTP/2 read loops as leaked goroutines
	defer func() {
		if transport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}()
	pool := flowEvalPool(t)
	label := "after"
	if env := os.Getenv("FLOW_EVAL_LABEL"); env != "" {
		label = env
	}

	var results []flowEvalResult
	for _, cell := range flowEvalCells() {
		for rep := 1; rep <= 3; rep++ {
			start := time.Now()
			session, steps, err := GenFlowDAG(context.Background(), flowEvalRequest(t, cell, pool), nil)
			result := scoreFlowRun(label, cell, rep, session, steps, pool, time.Since(start), err)
			results = append(results, result)
			t.Logf("cell %s rep %d: poses=%d calls=%d tokens=%d cost=%.4f dev_raw=%+.1f%% dev_emit=%+.1f%% covers_all=%v prompt_win=%v silent_win=%v contraindicated=%v latency=%dms err=%v",
				cell.Name, rep, result.Poses, result.LLMCalls, result.TotalTokens, result.Cost,
				result.DurationDeviationRaw*100, result.DurationDeviationEmitted*100,
				result.CoversAll, result.PromptWin, result.SilentWin, result.Contraindicated,
				result.LatencyMs, err)
			assertFlowEvalRun(t, cell, result, session, steps, pool)
		}
	}

	writeFlowEvalResults(t, label, results)
	summary, _ := json.Marshal(summarizeFlowEval(label, results))
	t.Logf("flow eval summary %s: %s", label, summary)
}

// assertFlowEvalRun checks the deterministic invariants of one grid
// repetition: a valid FlowSession shape, a trajectory with one step
// row per executed DAG node (compact positions, no REASONING /
// STRUCTURE 2-step shape), every LLM step with a model, and the
// safety invariant of zero contraindicated poses. Token usage is
// asserted only when the provider reports it: a provider that never
// reports usage (Limen reports 0 tokens on every step) skips the
// check instead of failing the grid, and M2/M3 stay 0 by
// construction on such a provider.
func assertFlowEvalRun(t *testing.T, cell flowEvalCell, result flowEvalResult, session *model.FlowSession, steps []model.ModelStep, pool []model.Exercise) {
	t.Helper()
	if result.Failed {
		t.Errorf("cell %s rep %d: generation failed: %s", cell.Name, result.Rep, result.Error)
		return
	}
	if session == nil {
		t.Errorf("cell %s rep %d: nil session without error", cell.Name, result.Rep)
		return
	}
	if strings.TrimSpace(session.Name) == "" {
		t.Errorf("cell %s rep %d: session name is empty", cell.Name, result.Rep)
	}
	if strings.TrimSpace(session.Description) == "" {
		t.Errorf("cell %s rep %d: session description is empty", cell.Name, result.Rep)
	}
	poses, err := session.GetPoses()
	if err != nil {
		t.Errorf("cell %s rep %d: poses are not valid JSON: %v", cell.Name, result.Rep, err)
		return
	}
	if len(poses) < flowEvalMinPoses || len(poses) > flowEvalMaxPoses {
		t.Errorf("cell %s rep %d: %d poses, want %d–%d", cell.Name, result.Rep, len(poses), flowEvalMinPoses, flowEvalMaxPoses)
	}
	byID := flowPoolByID(pool)
	for _, pose := range poses {
		if _, ok := byID[pose.ExerciseID]; !ok {
			t.Errorf("cell %s rep %d: pose %q is not in the pool", cell.Name, result.Rep, pose.ExerciseID)
		}
		if pose.Duration < minFlowHoldSeconds || pose.Duration > maxFlowHoldSeconds {
			t.Errorf("cell %s rep %d: pose %q holds %ds, want %d–%d", cell.Name, result.Rep, pose.ExerciseID, pose.Duration, minFlowHoldSeconds, maxFlowHoldSeconds)
		}
	}
	if result.Rejected {
		t.Errorf("cell %s rep %d: session fails the service gate (poses=%d, emitted deviation %+.1f%%)", cell.Name, result.Rep, result.Poses, result.DurationDeviationEmitted*100)
	}

	wantSteps := []string{"ANALYZE_RECOVERY", "REVIEW_HISTORY", "CHECK_CONSTRAINTS", "TARGET_MUSCLES", "SELECT_POSES", "PROGRAM_FLOW", "WRITE_COPY"}
	if len(steps) != len(wantSteps) {
		t.Errorf("cell %s rep %d: got %d steps, want %d (%v)", cell.Name, result.Rep, len(steps), len(wantSteps), wantSteps)
	}
	for i, want := range wantSteps {
		if i >= len(steps) {
			break
		}
		if steps[i].Step != want {
			t.Errorf("cell %s rep %d: steps[%d] = %q, want %q", cell.Name, result.Rep, i, steps[i].Step, want)
		}
		if steps[i].Position != i {
			t.Errorf("cell %s rep %d: steps[%d].Position = %d, want %d", cell.Name, result.Rep, i, steps[i].Position, i)
		}
	}
	// usage is asserted only when the provider reports any: a run
	// where no step reports usage runs on a provider that does not
	// report it (Limen), and per-step usage cannot be required there.
	reportsUsage := flowEvalUsageReported(steps)
	for _, step := range steps {
		if step.Kind != model.StepKindLLM {
			continue
		}
		if step.ModelName() == "" {
			t.Errorf("cell %s rep %d: step %s has no model", cell.Name, result.Rep, step.Step)
		}
		if reportsUsage {
			usage := step.LLM.Data().Usage
			if usage.PromptTokens+usage.CompletionTokens == 0 {
				t.Errorf("cell %s rep %d: step %s records no token usage", cell.Name, result.Rep, step.Step)
			}
		}
	}

	// muscle coverage: every explicitly requested muscle must be
	// covered in the emitted flow. A cell with no request wants all
	// seven groups; that is logged by the scorer, not asserted here:
	// a 10-minute flow cannot be expected to cover the full body.
	if len(cell.Muscles) > 0 && !result.CoversAll {
		t.Errorf("cell %s rep %d: requested muscles %v, covered %v", cell.Name, result.Rep, cell.Muscles, result.CoveredMuscles)
	}
	if len(result.Contraindicated) > 0 {
		t.Errorf("cell %s rep %d: contraindicated poses in the flow: %v", cell.Name, result.Rep, result.Contraindicated)
	}
}

// flowEvalAssertSteps builds a full 7-step trajectory for
// assertFlowEvalRun: four DM steps and three LLM steps carrying the
// given usage, so the zero-usage case models a provider that does
// not report usage (Limen).
func flowEvalAssertSteps(t *testing.T, programPoses []model.FlowPose, usage model.LLMUsage) []model.ModelStep {
	t.Helper()
	program, err := json.Marshal(flowLLMOutput{Poses: programPoses})
	if err != nil {
		t.Fatalf("program marshal: %v", err)
	}
	steps := []model.ModelStep{
		model.NewDMStep(model.DMStep{}),
		model.NewDMStep(model.DMStep{}),
		model.NewDMStep(model.DMStep{}),
		model.NewDMStep(model.DMStep{}),
		model.NewLLMStep(model.LLMStep{Model: "fake", Output: `{"poses":[]}`, Usage: usage}),
		model.NewLLMStep(model.LLMStep{Model: "fake", Output: string(program), Usage: usage}),
		model.NewLLMStep(model.LLMStep{Model: "fake", Output: `{"name":"Test Flow","description":"A gentle flow."}`, Usage: usage}),
	}
	want := []string{"ANALYZE_RECOVERY", "REVIEW_HISTORY", "CHECK_CONSTRAINTS", "TARGET_MUSCLES", "SELECT_POSES", "PROGRAM_FLOW", "WRITE_COPY"}
	for i, name := range want {
		steps[i].Step, steps[i].Position = name, i
	}
	return steps
}

func TestAssertFlowEvalRun_UsageUnreported(t *testing.T) {
	pool := flowEvalTestPool()
	poses := []model.FlowPose{
		{ExerciseID: "childs-pose", Duration: 60, Rest: 10},
		{ExerciseID: "cat-cow-stretch", Duration: 60, Rest: 10},
		{ExerciseID: "seated-twist", Duration: 60, Rest: 10},
		{ExerciseID: "standing-hamstring-stretch", Duration: 60, Rest: 0},
	}
	cell := flowEvalCell{Name: "20min-none", Duration: 20}
	session := flowEvalTestSession(t, poses...)
	steps := flowEvalAssertSteps(t, poses, model.LLMUsage{})
	// a run where the provider reports no usage at all (Limen) must
	// pass the grid asserts: usage is skipped, not required.
	assertFlowEvalRun(t, cell, flowEvalResult{Rep: 1}, session, steps, pool)
}
