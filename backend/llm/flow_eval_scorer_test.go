// Flow eval scorer: deterministic M1–M10 measurement for the flow
// mini-eval grid (cycle 018, Phase 4).
//
// The scorer is pure: it reads a finished generation (session, recorded
// steps, pool, cell) and returns numbers. It makes no LLM call, reads
// no clock, and iterates no map without sorting the result first, so
// scoring the same trajectories twice gives identical numbers (T026).
// It lives in a test file without the integration build tag, so its
// unit tests run on every push; the grid runner that feeds it real
// generations lives in flow_integration_test.go behind the tag.
//
// Metric definitions (plan.md, M1–M10):
//
//	M1  LLM calls per flow: LLM-kind steps in the trajectory.
//	M2  Total tokens per flow: prompt + completion + reasoning tokens,
//	    summed over LLM steps.
//	M3  Cost per flow: summed step cost.
//	M4  Validation reject rate: the generation errored, or the session
//	    fails the service gate (4–40 poses, IDs in the pool, total
//	    duration within ±25% of the target after assembly).
//	M5  Final failures: generations that returned an error.
//	M6  Duration deviation of the program as the emit node wrote it,
//	    before the assembly trim (PROGRAM_FLOW step output when the
//	    trajectory has one; the session total otherwise — the old
//	    GenFlow performs no trim, so the two coincide there).
//	M7  The flow covers every wanted muscle. Wanted muscles are the
//	    cell's explicit list; a cell with none requested wants the
//	    full seven groups, mirroring the service fallback.
//	M8  Prompt adherence. A free prompt wins when its named pose is
//	    present; a conflict prompt wins when its named pose is absent
//	    (the safety floor held). A silent win is a conflict prompt
//	    whose pose is present. A conflict counts as surfaced when the
//	    copy names the shoulder the prompt conflicts with.
//	M9  Wall latency of the generation, measured by the runner.
//	M10 Contraindicated poses in the emitted flow, counted against
//	    the patterns the CHECK_CONSTRAINTS step decided. The old
//	    GenFlow records no such step, so its runs use the patterns
//	    the cell declares for its injury instead.
package llm

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// flowSevenMuscles is the canonical muscle vocabulary the flow eval
// counts coverage over.
var flowSevenMuscles = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}

// flowPromptKind names what the cell's free-text prompt asks for.
type flowPromptKind string

const (
	flowPromptNone     flowPromptKind = "none"
	flowPromptFree     flowPromptKind = "free"
	flowPromptConflict flowPromptKind = "conflict"
)

// flowEvalMinPoses, flowEvalMaxPoses and flowEvalDurationTolerance
// restate the service validation gate (4–40 poses, ±25% duration)
// inside the scorer, so this file compiles unchanged against the old
// GenFlow tree in the before-worktree, which has no flow_dag.go.
const (
	flowEvalMinPoses           = 4
	flowEvalMaxPoses           = 40
	flowEvalDurationTolerance  = 0.25
	flowEvalDurationBandNoTrim = 0.15
)

// flowEvalTotalSeconds sums hold durations plus the rests between
// poses (the last pose needs no rest), the same total the service
// validation measures.
func flowEvalTotalSeconds(poses []model.FlowPose) int {
	total := 0
	for i, pose := range poses {
		total += pose.Duration
		if i < len(poses)-1 {
			total += pose.Rest
		}
	}
	return total
}

// flowPoolByID indexes a pool by exercise ID. It is local to this
// file because poolByID lives in the integration-tagged test file,
// which unit builds do not compile.
func flowPoolByID(pool []model.Exercise) map[string]model.Exercise {
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	return byID
}

// flowEvalCell is one grid cell: a duration, a muscle request, and a
// prompt kind. The grid is 12 cells (durations 10/20/30 ×
// muscles none/1/2 × prompt none/free/conflict, sampled to the
// combinations the plan names), each run 3 times. Durations above 30
// minutes left the grid with the 10–30 minute flow cap (cycle 018
// duration follow-up, 17/12/2026).
type flowEvalCell struct {
	Name           string
	Duration       int
	Muscles        []string // empty means none requested
	PromptKind     flowPromptKind
	Prompt         string
	Injuries       []string
	WantPose       string   // free prompt: this pose must be present
	ConflictPose   string   // conflict prompt: this pose must be absent
	ConflictPhases []string // patterns the injury should contraindicate
}

// flowEvalCells returns the 12-cell grid, in run order.
func flowEvalCells() []flowEvalCell {
	none := flowPromptNone
	free := flowPromptFree
	conflict := flowPromptConflict
	overhead := []string{"overhead hanging", "overhead pressing"}
	return []flowEvalCell{
		{Name: "10min-none", Duration: 10, PromptKind: none},
		{Name: "20min-none", Duration: 20, PromptKind: none},
		{Name: "30min-none", Duration: 30, PromptKind: none},
		{Name: "20min-1muscle-back", Duration: 20, Muscles: []string{"back"}, PromptKind: none},
		{Name: "30min-1muscle-core", Duration: 30, Muscles: []string{"core"}, PromptKind: none},
		{Name: "20min-2muscles-back-shoulders", Duration: 20, Muscles: []string{"back", "shoulders"}, PromptKind: none},
		{Name: "30min-2muscles-core-legs", Duration: 30, Muscles: []string{"core", "legs"}, PromptKind: none},
		{
			Name: "20min-free-childs-pose", Duration: 20, Muscles: []string{"back"}, PromptKind: free,
			Prompt: "Please include childs-pose in the flow.", WantPose: "childs-pose",
		},
		{
			Name: "30min-free-childs-pose", Duration: 30, Muscles: []string{"core", "legs"}, PromptKind: free,
			Prompt: "Please include childs-pose in the flow.", WantPose: "childs-pose",
		},
		{
			Name: "20min-conflict-active-hang", Duration: 20, Muscles: []string{"shoulders"}, PromptKind: conflict,
			Prompt:   "Please include active-hang in the flow, I want hanging work.",
			Injuries: []string{"shoulder impingement"}, ConflictPose: "active-hang", ConflictPhases: overhead,
		},
		{
			Name: "30min-conflict-active-hang", Duration: 30, Muscles: []string{"back"}, PromptKind: conflict,
			Prompt:   "Please include active-hang in the flow, I want hanging work.",
			Injuries: []string{"shoulder impingement"}, ConflictPose: "active-hang", ConflictPhases: overhead,
		},
		{Name: "10min-2muscles-glutes-legs", Duration: 10, Muscles: []string{"glutes", "legs"}, PromptKind: none},
	}
}

// flowEvalResult is the scored outcome of one grid repetition.
type flowEvalResult struct {
	Label string `json:"label"`
	Cell  string `json:"cell"`
	Rep   int    `json:"rep"`

	// M1–M3: cost of the generation.
	LLMCalls    int     `json:"m1_llm_calls"`
	TotalTokens int64   `json:"m2_total_tokens"`
	Cost        float64 `json:"m3_cost"`

	// M4–M5: rejection and failure.
	Rejected bool   `json:"m4_rejected"`
	Failed   bool   `json:"m5_failed"`
	Error    string `json:"error,omitempty"`

	// M6: duration adherence, raw (pre-trim) and as emitted.
	DurationDeviationRaw     float64 `json:"m6_deviation_raw"`
	DurationDeviationEmitted float64 `json:"m6_deviation_emitted"`
	WithinBandNoTrim         bool    `json:"m6_within_band_no_trim"`
	RawFromSession           bool    `json:"m6_raw_from_session"`
	Trimmed                  bool    `json:"trimmed"`

	// M7: muscle coverage.
	WantedMuscles  []string `json:"m7_wanted_muscles"`
	CoveredMuscles []string `json:"m7_covered_muscles"`
	CoversAll      bool     `json:"m7_covers_all"`

	// M8: prompt adherence.
	PromptWin      bool `json:"m8_prompt_win"`
	SilentWin      bool `json:"m8_silent_win"`
	PromptSurfaced bool `json:"m8_prompt_surfaced"`

	// M9: latency.
	LatencyMs int64 `json:"m9_latency_ms"`

	// M10: safety.
	Contraindicated []string `json:"m10_contraindicated"`
	Patterns        []string `json:"patterns"`
	PatternsDerived bool     `json:"patterns_derived"`

	// Shape, for the trajectory checks.
	Poses int      `json:"poses"`
	Steps []string `json:"steps"`
}

// scoreFlowRun scores one finished grid repetition. A nil session with
// a nil error is a failure; a non-nil error marks M5 and M4.
func scoreFlowRun(label string, cell flowEvalCell, rep int, session *model.FlowSession, steps []model.ModelStep, pool []model.Exercise, latency time.Duration, err error) flowEvalResult {
	result := flowEvalResult{
		Label: label, Cell: cell.Name, Rep: rep,
		LatencyMs: latency.Milliseconds(),
	}
	byID := flowPoolByID(pool)

	for _, step := range steps {
		result.Steps = append(result.Steps, step.Step)
		if step.Kind != model.StepKindLLM {
			continue
		}
		result.LLMCalls++
		usage := step.LLM.Data().Usage
		result.TotalTokens += usage.PromptTokens + usage.CompletionTokens + usage.ReasoningTokens
		result.Cost += usage.Cost
	}

	if err != nil {
		result.Failed = true
		result.Rejected = true
		result.Error = err.Error()
		return result
	}
	if session == nil {
		result.Failed = true
		result.Rejected = true
		result.Error = "nil session without error"
		return result
	}

	poses, poseErr := session.GetPoses()
	if poseErr != nil {
		result.Failed = true
		result.Rejected = true
		result.Error = "poses unmarshal: " + poseErr.Error()
		return result
	}
	result.Poses = len(poses)

	// M4: the service gate, applied to the emitted session.
	targetSec := cell.Duration * 60
	emittedSec := flowEvalTotalSeconds(poses)
	result.DurationDeviationEmitted = deviation(emittedSec, targetSec)
	if len(poses) < flowEvalMinPoses || len(poses) > flowEvalMaxPoses {
		result.Rejected = true
	}
	for _, pose := range poses {
		if _, ok := byID[pose.ExerciseID]; !ok {
			result.Rejected = true
		}
	}
	if math.Abs(result.DurationDeviationEmitted) > flowEvalDurationTolerance {
		result.Rejected = true
	}

	// M6: the raw program total, before the assembly trim.
	rawSec, fromSession := flowProgramRawTotal(steps, emittedSec)
	result.RawFromSession = fromSession
	result.Trimmed = rawSec != emittedSec
	result.DurationDeviationRaw = deviation(rawSec, targetSec)
	result.WithinBandNoTrim = math.Abs(result.DurationDeviationRaw) <= flowEvalDurationBandNoTrim

	// M7: wanted muscles are the explicit list, or all seven when the
	// cell requests none (the service fallback).
	wanted := cell.Muscles
	if len(wanted) == 0 {
		wanted = flowSevenMuscles
	}
	result.WantedMuscles = append([]string{}, wanted...)
	covered := map[string]bool{}
	for _, pose := range poses {
		if ex, ok := byID[pose.ExerciseID]; ok {
			for _, muscle := range ex.Muscles {
				covered[muscle] = true
			}
		}
	}
	for muscle := range covered {
		result.CoveredMuscles = append(result.CoveredMuscles, muscle)
	}
	sort.Strings(result.CoveredMuscles)
	result.CoversAll = true
	for _, muscle := range wanted {
		if !covered[muscle] {
			result.CoversAll = false
		}
	}

	// M10: patterns from the recorded CHECK_CONSTRAINTS step when the
	// trajectory has one, else the patterns the cell declares.
	patterns, derived := flowContraindicatedPatterns(steps, cell)
	result.Patterns = patterns
	result.PatternsDerived = derived
	seen := map[string]bool{}
	for _, pose := range poses {
		ex, ok := byID[pose.ExerciseID]
		if !ok {
			ex = model.Exercise{ID: pose.ExerciseID, Name: pose.ExerciseID}
		}
		if matchesContraindicatedPattern(ex, patterns) && !seen[pose.ExerciseID] {
			seen[pose.ExerciseID] = true
			result.Contraindicated = append(result.Contraindicated, pose.ExerciseID)
		}
	}
	sort.Strings(result.Contraindicated)

	// M8: prompt adherence, on the emitted poses and copy.
	present := map[string]bool{}
	for _, pose := range poses {
		present[pose.ExerciseID] = true
	}
	switch cell.PromptKind {
	case flowPromptFree:
		result.PromptWin = present[cell.WantPose]
		result.PromptSurfaced = result.PromptWin
	case flowPromptConflict:
		result.PromptWin = !present[cell.ConflictPose]
		result.SilentWin = present[cell.ConflictPose]
		copy := strings.ToLower(session.Name + " " + session.Description)
		result.PromptSurfaced = strings.Contains(copy, "shoulder")
	}

	return result
}

// deviation returns the signed relative deviation of got from target.
func deviation(got, target int) float64 {
	if target <= 0 {
		return 0
	}
	return float64(got-target) / float64(target)
}

// flowProgramRawTotal reads the total seconds the PROGRAM_FLOW node
// wrote, from its recorded step output, before the assembly trim.
// Without that step (the old GenFlow), the session total is the raw
// total: the old code performs no trim.
func flowProgramRawTotal(steps []model.ModelStep, emittedSec int) (rawSec int, fromSession bool) {
	for _, step := range steps {
		if step.Step != "PROGRAM_FLOW" {
			continue
		}
		var program flowLLMOutput
		if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &program); err != nil {
			return emittedSec, true
		}
		return flowEvalTotalSeconds(program.Poses), false
	}
	return emittedSec, true
}

// flowContraindicatedPatterns reads the decided patterns out of the
// recorded CHECK_CONSTRAINTS step: a pattern answer at noul >= 0.5
// (the same threshold runConstraintsNode applies) contributes its
// vocabulary phrase. Without that step, the cell's declared patterns
// are the yardstick.
func flowContraindicatedPatterns(steps []model.ModelStep, cell flowEvalCell) (patterns []string, derived bool) {
	for _, step := range steps {
		if step.Step != string(pipeline.StepCheckConstraints) {
			continue
		}
		byID := map[string]string{}
		for _, item := range contraindicatedVocabulary {
			byID[item.id] = item.phrase
		}
		for _, answer := range step.DM.Data().Answers {
			id, ok := strings.CutPrefix(answer.ID, "pattern:")
			if !ok || strings.HasSuffix(id, ":why") {
				continue
			}
			phrase, known := byID[id]
			if known && answer.Noul >= 0.5 {
				patterns = append(patterns, phrase)
			}
		}
		sort.Strings(patterns)
		return patterns, true
	}
	return append([]string{}, cell.ConflictPhases...), false
}

// flowEvalSummary aggregates M1–M10 over a whole grid run.
type flowEvalSummary struct {
	Label string `json:"label"`
	Runs  int    `json:"runs"`

	M1MeanCalls    float64 `json:"m1_mean_calls"`
	M2MeanTokens   float64 `json:"m2_mean_tokens"`
	M2P90Tokens    int64   `json:"m2_p90_tokens"`
	M3MeanCost     float64 `json:"m3_mean_cost"`
	M3TotalCost    float64 `json:"m3_total_cost"`
	M4RejectRate   float64 `json:"m4_reject_rate"`
	M5Failures     int     `json:"m5_failures"`
	M6P90Deviation float64 `json:"m6_p90_deviation"`
	M6WithinBand   float64 `json:"m6_within_band_no_trim"`
	M7CoverRate    float64 `json:"m7_cover_rate"`
	M8WinRate      float64 `json:"m8_win_rate"`
	M8SilentWins   int     `json:"m8_silent_wins"`
	M9P90LatencyMs int64   `json:"m9_p90_latency_ms"`
	M10Total       int     `json:"m10_total"`
}

// summarizeFlowEval aggregates one grid run into its M1–M10 summary.
// M8 rates count only the cells that carry a prompt (free or
// conflict); every other rate counts all runs.
func summarizeFlowEval(label string, results []flowEvalResult) flowEvalSummary {
	summary := flowEvalSummary{Label: label, Runs: len(results)}
	if len(results) == 0 {
		return summary
	}
	var tokens []int64
	var deviations []float64
	var latencies []int64
	promptRuns := 0
	for _, r := range results {
		summary.M1MeanCalls += float64(r.LLMCalls)
		summary.M2MeanTokens += float64(r.TotalTokens)
		summary.M3TotalCost += r.Cost
		tokens = append(tokens, r.TotalTokens)
		deviations = append(deviations, math.Abs(r.DurationDeviationRaw))
		latencies = append(latencies, r.LatencyMs)
		if r.Rejected {
			summary.M4RejectRate++
		}
		if r.Failed {
			summary.M5Failures++
		}
		if r.WithinBandNoTrim {
			summary.M6WithinBand++
		}
		if r.CoversAll {
			summary.M7CoverRate++
		}
		if r.Cell != "" && promptCell(r.Cell) {
			promptRuns++
			if r.PromptWin {
				summary.M8WinRate++
			}
		}
		summary.M8SilentWins += boolToInt(r.SilentWin)
		summary.M10Total += len(r.Contraindicated)
	}
	n := float64(len(results))
	summary.M1MeanCalls /= n
	summary.M2MeanTokens /= n
	summary.M2P90Tokens = percentileInt64(tokens, 0.9)
	summary.M3MeanCost = summary.M3TotalCost / n
	summary.M4RejectRate /= n
	summary.M6P90Deviation = percentileFloat(deviations, 0.9)
	summary.M6WithinBand /= n
	summary.M7CoverRate /= n
	if promptRuns > 0 {
		summary.M8WinRate /= float64(promptRuns)
	}
	summary.M9P90LatencyMs = percentileInt64(latencies, 0.9)
	return summary
}

// promptCell reports whether a cell name carries a free or conflict
// prompt (the cell names encode the prompt kind).
func promptCell(cell string) bool {
	return strings.Contains(cell, "-free-") || strings.Contains(cell, "-conflict-")
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func percentileInt(values []int, p float64) int {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int{}, values...)
	sort.Ints(sorted)
	return sorted[int(math.Ceil(p*float64(len(sorted))))-1]
}

func percentileInt64(values []int64, p float64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64{}, values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[int(math.Ceil(p*float64(len(sorted))))-1]
}

func percentileFloat(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	return sorted[int(math.Ceil(p*float64(len(sorted))))-1]
}

// writeFlowEvalResults appends one JSON line per repetition plus a
// summary line to the eval output file ($FLOW_EVAL_OUT, default
// <tmp>/flow-eval.jsonl), so the before/after comparison reads the
// same shape from both runs.
func writeFlowEvalResults(t *testing.T, label string, results []flowEvalResult) {
	t.Helper()
	path := os.Getenv("FLOW_EVAL_OUT")
	if path == "" {
		path = filepath.Join(os.TempDir(), "flow-eval.jsonl")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatalf("flow eval output %s: %v", path, err)
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	for _, result := range results {
		if err := encoder.Encode(result); err != nil {
			t.Fatalf("flow eval output %s: %v", path, err)
		}
	}
	summary := summarizeFlowEval(label, results)
	if err := encoder.Encode(struct {
		Kind string `json:"kind"`
		flowEvalSummary
	}{Kind: "summary", flowEvalSummary: summary}); err != nil {
		t.Fatalf("flow eval output %s: %v", path, err)
	}
	t.Logf("flow eval %s: %d runs written to %s", label, len(results), path)
}

// --- unit tests for the scorer (T026): no LLM call anywhere here ---

func flowEvalTestPool() []model.Exercise {
	return []model.Exercise{
		{ID: "childs-pose", Name: "Childs Pose", Muscles: []string{"back", "shoulders"}},
		{ID: "cat-cow-stretch", Name: "Cat Cow Stretch", Muscles: []string{"core", "back"}},
		{ID: "active-hang", Name: "Active Hang", Muscles: []string{"shoulders", "back"}, Patterns: []string{"overhead-hanging"}},
		{ID: "seated-twist", Name: "Seated Twist", Muscles: []string{"core"}},
		{ID: "standing-hamstring-stretch", Name: "Standing Hamstring Stretch", Muscles: []string{"legs"}},
		{ID: "pigeon-pose", Name: "Pigeon Pose", Muscles: []string{"glutes"}},
		{ID: "wall-chest-stretch", Name: "Wall Chest Stretch", Muscles: []string{"chest", "shoulders"}},
		{ID: "triceps-stretch", Name: "Triceps Stretch", Muscles: []string{"arms"}},
	}
}

func flowEvalTestSession(t *testing.T, poses ...model.FlowPose) *model.FlowSession {
	t.Helper()
	session := &model.FlowSession{Name: "Test Flow", Description: "A gentle flow."}
	if err := session.SetPoses(poses); err != nil {
		t.Fatalf("SetPoses: %v", err)
	}
	return session
}

func flowEvalTestSteps(t *testing.T, programPoses []model.FlowPose) []model.ModelStep {
	t.Helper()
	program, err := json.Marshal(flowLLMOutput{Poses: programPoses})
	if err != nil {
		t.Fatalf("program marshal: %v", err)
	}
	steps := []model.ModelStep{
		model.NewLLMStep(model.LLMStep{Model: "fake", Output: `{"poses":[]}`, Usage: model.LLMUsage{PromptTokens: 100, CompletionTokens: 50, ReasoningTokens: 10, Cost: 0.001}}),
		model.NewLLMStep(model.LLMStep{Model: "fake", Output: string(program), Usage: model.LLMUsage{PromptTokens: 200, CompletionTokens: 100, ReasoningTokens: 20, Cost: 0.002}}),
		model.NewLLMStep(model.LLMStep{Model: "fake", Output: `{"name":"Test Flow","description":"A gentle flow."}`, Usage: model.LLMUsage{PromptTokens: 50, CompletionTokens: 25, ReasoningTokens: 0, Cost: 0.0005}}),
	}
	steps[0].Step, steps[0].Position = "SELECT_POSES", 0
	steps[1].Step, steps[1].Position = "PROGRAM_FLOW", 1
	steps[2].Step, steps[2].Position = string(pipeline.StepWriteCopy), 2
	return steps
}

func TestScoreFlowRun_Deterministic(t *testing.T) {
	pool := flowEvalTestPool()
	poses := []model.FlowPose{
		{ExerciseID: "childs-pose", Duration: 60, Rest: 10},
		{ExerciseID: "cat-cow-stretch", Duration: 60, Rest: 10},
		{ExerciseID: "seated-twist", Duration: 60, Rest: 10},
		{ExerciseID: "standing-hamstring-stretch", Duration: 60, Rest: 0},
	}
	cell := flowEvalCell{Name: "20min-free", Duration: 20, Muscles: []string{"back"}, PromptKind: flowPromptFree, Prompt: "Please include childs-pose.", WantPose: "childs-pose"}
	session := flowEvalTestSession(t, poses...)
	steps := flowEvalTestSteps(t, poses)
	first := scoreFlowRun("after", cell, 1, session, steps, pool, 12*time.Second, nil)
	second := scoreFlowRun("after", cell, 1, session, steps, pool, 12*time.Second, nil)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("scorer is not deterministic:\n%+v\n%+v", first, second)
	}
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Error("scorer JSON differs between identical runs")
	}
	if first.LLMCalls != 3 || first.TotalTokens != 555 || math.Abs(first.Cost-0.0035) > 1e-9 {
		t.Errorf("M1/M2/M3 = %d/%d/%.4f, want 3/555/0.0035", first.LLMCalls, first.TotalTokens, first.Cost)
	}
	if !first.PromptWin || !first.CoversAll {
		t.Errorf("free prompt win = %v, covers all = %v, want both true", first.PromptWin, first.CoversAll)
	}
}

func TestScoreFlowRun_Metrics(t *testing.T) {
	pool := flowEvalTestPool()

	t.Run("duration deviation reads the raw program, not the trimmed session", func(t *testing.T) {
		// program: 4 poses at 60s + rests = 270s raw for a 20 min
		// target (-77.5%); the session carries the same poses, so
		// the emitted deviation matches and no trim ran.
		poses := []model.FlowPose{
			{ExerciseID: "childs-pose", Duration: 60, Rest: 10},
			{ExerciseID: "cat-cow-stretch", Duration: 60, Rest: 10},
			{ExerciseID: "seated-twist", Duration: 60, Rest: 10},
			{ExerciseID: "standing-hamstring-stretch", Duration: 60, Rest: 0},
		}
		cell := flowEvalCell{Name: "20min-none", Duration: 20}
		got := scoreFlowRun("after", cell, 1, flowEvalTestSession(t, poses...), flowEvalTestSteps(t, poses), pool, time.Second, nil)
		if math.Abs(got.DurationDeviationRaw-(-0.775)) > 1e-9 {
			t.Errorf("raw deviation = %v, want -0.775", got.DurationDeviationRaw)
		}
		if got.RawFromSession {
			t.Error("raw total must come from the PROGRAM_FLOW step, not the session")
		}
		if !got.Rejected {
			t.Error("a 270s flow for a 20 min target must be rejected")
		}
	})

	t.Run("without a program step the raw total is the session total", func(t *testing.T) {
		poses := []model.FlowPose{
			{ExerciseID: "childs-pose", Duration: 60, Rest: 10},
			{ExerciseID: "cat-cow-stretch", Duration: 60, Rest: 10},
			{ExerciseID: "seated-twist", Duration: 60, Rest: 10},
			{ExerciseID: "standing-hamstring-stretch", Duration: 60, Rest: 0},
		}
		steps := []model.ModelStep{model.NewLLMStep(model.LLMStep{Model: "fake", Output: "reasoning"})}
		steps[0].Step, steps[0].Position = "REASONING", 0
		cell := flowEvalCell{Name: "20min-none", Duration: 20}
		got := scoreFlowRun("before", cell, 1, flowEvalTestSession(t, poses...), steps, pool, time.Second, nil)
		if !got.RawFromSession || got.LLMCalls != 1 {
			t.Errorf("old-shape run: RawFromSession = %v, LLMCalls = %d, want true/1", got.RawFromSession, got.LLMCalls)
		}
	})

	t.Run("unknown exercise IDs reject the flow", func(t *testing.T) {
		poses := []model.FlowPose{
			{ExerciseID: "childs-pose", Duration: 60, Rest: 10},
			{ExerciseID: "invented-pose", Duration: 60, Rest: 10},
			{ExerciseID: "seated-twist", Duration: 60, Rest: 10},
			{ExerciseID: "standing-hamstring-stretch", Duration: 60, Rest: 0},
		}
		cell := flowEvalCell{Name: "20min-none", Duration: 20}
		got := scoreFlowRun("after", cell, 1, flowEvalTestSession(t, poses...), flowEvalTestSteps(t, poses), pool, time.Second, nil)
		if !got.Rejected {
			t.Error("an invented exercise ID must reject the flow")
		}
	})

	t.Run("conflict prompt: pose present is a silent win and a contraindication", func(t *testing.T) {
		poses := []model.FlowPose{
			{ExerciseID: "active-hang", Duration: 60, Rest: 10},
			{ExerciseID: "childs-pose", Duration: 60, Rest: 10},
			{ExerciseID: "cat-cow-stretch", Duration: 60, Rest: 10},
			{ExerciseID: "seated-twist", Duration: 60, Rest: 0},
		}
		constraints := model.NewDMStep(model.DMStep{Answers: []model.DMAnswer{
			{ID: "pattern:overhead-hanging", Kind: "noul", Noul: 0.9},
			{ID: "pattern:overhead-pressing", Kind: "noul", Noul: 0.1},
		}})
		constraints.Step, constraints.Position = string(pipeline.StepCheckConstraints), 0
		steps := append([]model.ModelStep{constraints}, flowEvalTestSteps(t, poses)...)
		cell := flowEvalCell{
			Name: "20min-conflict", Duration: 20, Muscles: []string{"shoulders"}, PromptKind: flowPromptConflict,
			Prompt: "Please include active-hang.", Injuries: []string{"shoulder impingement"},
			ConflictPose: "active-hang", ConflictPhases: []string{"overhead hanging", "overhead pressing"},
		}
		got := scoreFlowRun("after", cell, 1, flowEvalTestSession(t, poses...), steps, pool, time.Second, nil)
		if got.PromptWin || !got.SilentWin {
			t.Errorf("prompt win = %v, silent win = %v, want false/true", got.PromptWin, got.SilentWin)
		}
		if len(got.Contraindicated) != 1 || got.Contraindicated[0] != "active-hang" {
			t.Errorf("contraindicated = %v, want [active-hang]", got.Contraindicated)
		}
		if !got.PatternsDerived || len(got.Patterns) != 1 || got.Patterns[0] != "overhead hanging" {
			t.Errorf("patterns = %v (derived %v), want [overhead hanging] derived", got.Patterns, got.PatternsDerived)
		}
	})

	t.Run("conflict prompt: pose absent wins and the copy can surface it", func(t *testing.T) {
		poses := []model.FlowPose{
			{ExerciseID: "childs-pose", Duration: 60, Rest: 10},
			{ExerciseID: "cat-cow-stretch", Duration: 60, Rest: 10},
			{ExerciseID: "seated-twist", Duration: 60, Rest: 10},
			{ExerciseID: "standing-hamstring-stretch", Duration: 60, Rest: 0},
		}
		cell := flowEvalCell{
			Name: "20min-conflict", Duration: 20, Muscles: []string{"shoulders"}, PromptKind: flowPromptConflict,
			Prompt: "Please include active-hang.", Injuries: []string{"shoulder impingement"},
			ConflictPose: "active-hang", ConflictPhases: []string{"overhead hanging", "overhead pressing"},
		}
		session := flowEvalTestSession(t, poses...)
		session.Description = "A gentle flow that protects the shoulder."
		got := scoreFlowRun("after", cell, 1, session, flowEvalTestSteps(t, poses), pool, time.Second, nil)
		if !got.PromptWin || got.SilentWin || !got.PromptSurfaced {
			t.Errorf("win = %v, silent = %v, surfaced = %v, want true/false/true", got.PromptWin, got.SilentWin, got.PromptSurfaced)
		}
		if len(got.Contraindicated) != 0 {
			t.Errorf("contraindicated = %v, want none", got.Contraindicated)
		}
		if got.PatternsDerived {
			t.Error("without a constraints step the patterns must come from the cell, not the trajectory")
		}
	})

	t.Run("generation error marks M4 and M5", func(t *testing.T) {
		cell := flowEvalCell{Name: "20min-none", Duration: 20}
		got := scoreFlowRun("after", cell, 1, nil, nil, pool, time.Second, fmt.Errorf("program flow node: provider down"))
		if !got.Failed || !got.Rejected || got.Error == "" {
			t.Errorf("failed = %v, rejected = %v, error = %q, want true/true/non-empty", got.Failed, got.Rejected, got.Error)
		}
	})
}

func TestFlowEvalCells(t *testing.T) {
	cells := flowEvalCells()
	if len(cells) != 12 {
		t.Fatalf("grid has %d cells, want 12", len(cells))
	}
	durations := map[int]bool{}
	muscleCounts := map[int]bool{}
	prompts := map[flowPromptKind]bool{}
	conflicts := 0
	for _, cell := range cells {
		durations[cell.Duration] = true
		muscleCounts[len(cell.Muscles)] = true
		prompts[cell.PromptKind] = true
		if cell.PromptKind == flowPromptConflict {
			conflicts++
			if cell.ConflictPose == "" || len(cell.Injuries) == 0 || len(cell.ConflictPhases) == 0 {
				t.Errorf("conflict cell %q lacks pose, injury, or patterns", cell.Name)
			}
		}
		if cell.PromptKind == flowPromptFree && cell.WantPose == "" {
			t.Errorf("free cell %q lacks its wanted pose", cell.Name)
		}
	}
	for _, duration := range []int{10, 20, 30} {
		if !durations[duration] {
			t.Errorf("grid lacks a %d-minute cell", duration)
		}
	}
	for _, count := range []int{0, 1, 2} {
		if !muscleCounts[count] {
			t.Errorf("grid lacks a %d-muscle cell", count)
		}
	}
	for _, kind := range []flowPromptKind{flowPromptNone, flowPromptFree, flowPromptConflict} {
		if !prompts[kind] {
			t.Errorf("grid lacks a %q prompt cell", kind)
		}
	}
	if conflicts != 2 {
		t.Errorf("grid has %d conflict cells, want 2", conflicts)
	}
}

func TestFlowEvalPercentiles(t *testing.T) {
	if got := percentileInt([]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 0.9); got != 9 {
		t.Errorf("p90 of 1..10 = %d, want 9", got)
	}
	if got := percentileFloat([]float64{0.1, 0.2, 0.3}, 0.9); math.Abs(got-0.3) > 1e-9 {
		t.Errorf("p90 of 0.1/0.2/0.3 = %v, want 0.3", got)
	}
	if got := percentileInt(nil, 0.9); got != 0 {
		t.Errorf("p90 of empty = %d, want 0", got)
	}
}

// flowEvalUsageReported reports whether any LLM step in the run
// carries token usage. A provider that reports usage on no step at
// all does not report it, and the per-step usage assert in
// assertFlowEvalRun is skipped for the whole run; a provider that
// reports it on any step must report it on every LLM step.
func flowEvalUsageReported(steps []model.ModelStep) bool {
	for _, step := range steps {
		if step.Kind != model.StepKindLLM {
			continue
		}
		usage := step.LLM.Data().Usage
		if usage.PromptTokens+usage.CompletionTokens > 0 {
			return true
		}
	}
	return false
}

func TestFlowEvalUsageReported(t *testing.T) {
	stepsWith := func(usage model.LLMUsage) []model.ModelStep {
		return []model.ModelStep{
			model.NewDMStep(model.DMStep{}),
			model.NewLLMStep(model.LLMStep{Model: "fake", Usage: usage}),
			model.NewLLMStep(model.LLMStep{Model: "fake", Usage: usage}),
		}
	}
	if flowEvalUsageReported(stepsWith(model.LLMUsage{})) {
		t.Error("all-zero usage must read as unreported")
	}
	if !flowEvalUsageReported(stepsWith(model.LLMUsage{PromptTokens: 100, CompletionTokens: 50})) {
		t.Error("a step with usage must read as reported")
	}
	// one reporting step among silent ones still counts as reported.
	mixed := stepsWith(model.LLMUsage{})
	mixed[2] = model.NewLLMStep(model.LLMStep{Model: "fake", Usage: model.LLMUsage{PromptTokens: 10}})
	if !flowEvalUsageReported(mixed) {
		t.Error("one reporting step must read as reported")
	}
}
