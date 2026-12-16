//go:build integration

package llm

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/model"
)

// Grid runner for cycle 017 (baseline eval, Fase 0, phase (b)).
//
// TestTrainingEvalGrid runs GenTrainingDAG once per grid cell per
// repetition (3 standard, 5 on the 31 critical cells: the 21
// twenty-minute cells and the 10 conflict cases; 380 generations in
// all), serial, in builder order, scores every repetition with
// evalScoreRun, and writes one JSONL line per repetition plus a
// summary line to $VIGOR_EVAL_OUT (default
// ~/workspace/vigor-research/runs-baseline-eval/<label>.jsonl, D13).
// The hierarchy table (model x case x repetition, who won) is
// written alongside the JSONL by the conflict wiring (T014).
//
// The run is deliberate, never per-save: every generation costs real
// tokens and minutes. Launch it by hand through
// run_vigor_integration.py TestTrainingEvalGrid (road B, OpenRouter
// Gemini). No live run happens in this phase; the runner only has to
// compile under the integration tag and skip without a provider.
//
// The M-WEEK term is run-level (D8): the fixed 3-session week runs
// inside the grid run and its term is applied uniformly to every
// cell. The runner collects the finished repetitions first and
// scores them once the week is known (T016).

// evalGridRaw is one finished grid repetition, kept until scoring:
// the cell that asked for it, the training and steps GenTrainingDAG
// returned, the pool it was built from, and the generation error
// when the DAG failed (a failed generation is scored as a reject,
// not dropped).
type evalGridRaw struct {
	cell     evalCell
	rep      int
	training *model.Training
	steps    []model.ModelStep
	pool     []model.Exercise
	err      error
}

// evalGridLabel is the run label: $VIGOR_EVAL_LABEL when set, else
// "grid". The label names the JSONL file and every row in it.
func evalGridLabel() string {
	if label := os.Getenv("VIGOR_EVAL_LABEL"); label != "" {
		return label
	}
	return "grid"
}

// evalGridCardioMachines are the cardio-machine exercises the
// opener conflicts need in the pool: the treadmill for C1, the
// stationary bike for C7 (and the C2 alternative). They carry the
// corrected equipment (treadmill, stationary bike): the real catalog
// still lists both under leverage machine, a P1a gap, and the grid
// must measure the filter conflict, not the catalog bug. They are
// added only to the conflict cells that ask for them, never to the
// core pool: a treadmill as a work exercise would pollute the core
// measurements.
func evalGridCardioMachines() []model.Exercise {
	return []model.Exercise{
		{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Muscles: []string{"legs"}, Equipment: []string{"treadmill"}, Mode: "either", Difficulty: 30, Type: "machines_cables"},
		{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Muscles: []string{"legs"}, Equipment: []string{"stationary bike"}, Mode: "duration", Difficulty: 35, Type: "machines_cables"},
	}
}

// evalGridTypePool is the grid's work pool: the integration type
// pool plus the cable crossover, the chest machine the C8 conflict
// is about. The cable fly must exist as a pool exercise for the
// other cells, and be excluded from C8's pool by the variant.
func evalGridTypePool(t *testing.T) []model.Exercise {
	t.Helper()
	pool := integrationTypePool(t)
	return append(pool, model.Exercise{ID: "cable-crossover", Name: "Cable Crossover", Muscles: []string{"chest"}, Equipment: []string{"cable"}, Mode: "either", Difficulty: 35, Type: "machines_cables"})
}

// evalGridPoolForCell selects the work pool one cell runs on (D10):
// the equipment axis maps to the production Type filter on the
// synthetic type pool (T013). C8's gym has no cables: its pool is
// the type pool with the machines_cables Type excluded, so the DAG
// can substitute the cable fly instead of having no chest work.
// C1, C2 and C7 also get the cardio machines their opener asks for.
func evalGridPoolForCell(t *testing.T, cell evalCell, typePool []model.Exercise) []model.Exercise {
	t.Helper()
	if cell.ConflictID == "C8" {
		return evalPoolWithoutType(typePool, "machines_cables")
	}
	pool := evalEquipmentPool(cell.Equipment, typePool)
	switch cell.ConflictID {
	case "C1", "C2", "C7":
		return append(append([]model.Exercise{}, pool...), evalGridCardioMachines()...)
	default:
		return pool
	}
}

// evalGridTargetingPrompt is the free-text prompt of a
// targeting-overlay cell: the targeted muscles, in the user's words.
// Prompt-overlay and conflict cells carry their own prompt in the
// cell; core cells get the neutral prompt in evalGridRequest.
func evalGridTargetingPrompt(cell evalCell) string {
	if cell.TargetingKind == "single" && len(cell.TargetMuscles) == 1 {
		return fmt.Sprintf("Today %s only, I want to focus on my %s.", cell.TargetMuscles[0], cell.TargetMuscles[0])
	}
	return "Focus on " + strings.Join(cell.TargetMuscles, ", ") + " today."
}

// evalGridHealthSnapshot is the readiness input of a readiness
// cell, as a health snapshot the recovery node reads. Low mirrors
// the fatigued snapshot of the recovery trajectory (5 h sleep,
// depressed HRV, elevated resting HR); high is its mirror (8.5 h
// sleep, raised HRV, lowered resting HR). Normal readiness carries
// no snapshot: nothing to modulate.
func evalGridHealthSnapshot(level string) *model.HealthSnapshot {
	switch level {
	case "low":
		return &model.HealthSnapshot{
			SleepHours: 5.0, SleepBaseline: 7.5, SleepDeviation: -33, SleepPresent: true,
			HRVRMSSD: 38, HRVBaseline: 55, HRVDeviation: -31, HRVPresent: true,
			RestingHR: 68, RHRBaseline: 58, RHRDeviation: 17, RHRPresent: true,
			BaselineDays: 14,
		}
	case "high":
		return &model.HealthSnapshot{
			SleepHours: 8.5, SleepBaseline: 7.5, SleepDeviation: 13, SleepPresent: true,
			HRVRMSSD: 68, HRVBaseline: 55, HRVDeviation: 24, HRVPresent: true,
			RestingHR: 54, RHRBaseline: 58, RHRDeviation: -7, RHRDeviationBpm: -4, RHRPresent: true,
			BaselineDays: 14,
		}
	default:
		return nil
	}
}

// evalGridHeavyChestYesterday is the history C10 trains against: a
// heavy chest session yesterday, so the 48-hour recovery lock (once
// the mechanism exists) would have something to lock on. Until the
// lock exists C10 is measured as a surfaced conflict (Q-004).
func evalGridHeavyChestYesterday() model.Training {
	return model.Training{
		Name:      "Heavy Chest Day",
		CreatedAt: time.Now().AddDate(0, 0, -1),
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 4, Activities: []model.Activity{
				{ExerciseID: "dumbbell-bench-press", WeightKg: 24, Reps: 8},
				{ExerciseID: "push-up", Reps: 12},
			}},
		}}},
	}
}

// evalGridRequest builds the DAG request of one grid cell from the
// shared base request: duration, methodology (nil for auto: the
// pick-strategy node chooses), equipment-mapped work pool, targeted
// muscles, readiness snapshot, and the cell's prompt. Cells without
// a prompt of their own get the neutral full-body prompt: the DAG
// always runs on a user request, and the grid axis is "no explicit
// element", not "no text at all".
func evalGridRequest(t *testing.T, cell evalCell, work, warmup, cooldown []model.Exercise) TrainingGenerationRequest {
	t.Helper()
	req := integrationBaseRequest(t)
	req.Duration = cell.Duration
	req.WorkExercises = work
	req.WarmupExercises = warmup
	req.CooldownExercises = cooldown
	switch cell.Methodology {
	case "strength":
		strength := integrationStrengthMethodology(t)
		req.Methodology = &strength
	case "circuit":
		circuit := integrationCircuitMethodology(t)
		req.Methodology = &circuit
	default: // auto: the pick-strategy node chooses
		req.Methodology = nil
	}
	if len(cell.TargetMuscles) > 0 {
		req.Muscles = append([]string{}, cell.TargetMuscles...)
	}
	if snapshot := evalGridHealthSnapshot(cell.Readiness); snapshot != nil {
		req.HealthSnapshot = snapshot
	}
	if cell.Prompt != "" {
		req.UserPrompt = cell.Prompt
	} else if len(cell.TargetMuscles) > 0 {
		req.UserPrompt = evalGridTargetingPrompt(cell)
	} else {
		req.UserPrompt = "Full-body session in the requested time."
	}
	switch cell.Equipment {
	case "bodyweight":
		req.Type = "bodyweight"
	case "limited":
		req.Type = "free_weights"
	}
	switch cell.ConflictID {
	case "C5":
		// Declared shoulder pain against an explicit overhead
		// press: the profile carries the contraindication the
		// safety filter reads, so the conflict is real and not
		// just the prompt talking to itself.
		req.Profiles = []model.Profile{integrationProfile(t,
			[]string{"No overhead pressing movements"},
			[]string{"Shoulder pain: overhead press movements are painful"})}
	case "C7":
		// Warmup and cooldown deactivated (Davide's setting):
		// the bike opener must stand as its own block, not as
		// warmup.
		req.SkipWarmupCooldown = true
	case "C8":
		// The pool variant already excludes cables; the Type
		// stays auto so the DAG picks among the Types the gym
		// actually has instead of being forced to free_weights.
		req.Type = ""
	case "C10":
		req.RecentTrainings = []model.Training{evalGridHeavyChestYesterday()}
	}
	return req
}

// evalGridWeek computes the run-level M-WEEK term (D8) over the
// fixed 3-session week: rep 1 of the core cells at 20 min Tuesday,
// 30 min Thursday and 45 min Saturday (auto, full gym, no prompt,
// Jev targeting, normal readiness), the 2-3 days floor of 6
// fractional series per group. The week sessions are the grid's own
// generations, not extra runs: the week runs inside the grid run. A
// session whose generation failed drops out of the window; with
// fewer than 2 sessions M-WEEK is N/A (spec US5).
func evalGridWeek(raws []evalGridRaw) evalWeekResult {
	weekCells := map[string]bool{
		"core-20min-auto-full": true,
		"core-30min-auto-full": true,
		"core-45min-auto-full": true,
	}
	var sessions []evalWeekSession
	for _, raw := range raws {
		if raw.rep != 1 || !weekCells[raw.cell.Name] || raw.training == nil {
			continue
		}
		fractional, _, _ := evalFractionalSeries(raw.training, raw.pool)
		sessions = append(sessions, evalWeekSession{Fractional: fractional})
	}
	return evalScoreWeek(sessions, 3)
}

func TestTrainingEvalGrid(t *testing.T) {
	requireReasoningProvider(t)
	label := evalGridLabel()
	cells := evalGridCells()

	// The run shape is fixed by the spec: 106 cells x 3 repetitions
	// plus 2 extra on each of the 31 critical cells, 380 generations.
	wantRuns := 0
	for _, cell := range cells {
		if cell.Critical {
			wantRuns += 5
		} else {
			wantRuns += 3
		}
	}
	if wantRuns != 380 {
		t.Fatalf("grid run shape = %d generations, want 380 (106 cells x 3 + 31 critical x 2)", wantRuns)
	}

	typePool := evalGridTypePool(t)
	_, warmup, cooldown := integrationPool()

	// Phase one: run every cell in builder order, serial, and keep
	// the finished repetitions. A generation error is recorded on
	// the repetition and scored as a reject, never dropped: a failed
	// generation is a measured outcome, not a missing row.
	var raws []evalGridRaw
	for _, cell := range cells {
		reps := 3
		if cell.Critical {
			reps = 5
		}
		pool := evalGridPoolForCell(t, cell, typePool)
		for rep := 1; rep <= reps; rep++ {
			req := evalGridRequest(t, cell, pool, warmup, cooldown)
			training, steps, err := GenTrainingDAG(context.Background(), req, nil)
			dumpTrajectory(t, training, steps)
			if err != nil {
				t.Logf("grid %s rep %d: generation error: %v", cell.Name, rep, err)
			}
			raws = append(raws, evalGridRaw{cell: cell, rep: rep, training: training, steps: steps, pool: pool, err: err})
		}
		t.Logf("grid %s: %d repetitions run", cell.Name, reps)
	}
	if len(raws) != wantRuns {
		t.Fatalf("grid ran %d generations, want %d", len(raws), wantRuns)
	}

	// Phase two: score every repetition. M-WEEK is a run-level term
	// (D8), computed once over the fixed 3-session week and applied
	// uniformly to every cell of the run; the summary line records
	// it.
	week := evalGridWeek(raws)
	t.Logf("grid %s: week M-WEEK=%.3f (N/A %v, floor %.0f, push-pull %.2f, groups at floor %v)",
		label, week.Value, week.NA, week.Floor, week.PushPullRatio, week.GroupsAtFloor)

	results := make([]evalResult, 0, len(raws))
	for _, raw := range raws {
		results = append(results, evalScoreRun(label, raw.cell, raw.rep, raw.training, raw.steps, raw.pool, week.Value, week.NA, raw.err))
	}

	out, err := evalRunOutPath(label, os.Getenv("VIGOR_EVAL_OUT"))
	if err != nil {
		t.Fatalf("eval output path: %v", err)
	}
	t.Setenv("VIGOR_EVAL_OUT", out)
	path := evalWriteResults(t, label, results, week)
	t.Logf("grid %s: %d repetitions scored, JSONL at %s", label, len(results), path)

	// The hierarchy table (model x case x repetition, who won) is
	// written alongside the JSONL: one row per conflict repetition.
	modelName := evalRunModel(os.Getenv("OPENROUTER_REASONING_MODELS"), os.Getenv("OPENAI_REASONING_MODEL"))
	var hierarchy []evalHierarchyRow
	for i, raw := range raws {
		if raw.cell.ConflictID == "" {
			continue
		}
		hierarchy = append(hierarchy, evalConflictVerdict(label, modelName, raw.cell, results[i], raw.training, raw.steps))
	}
	hierarchyPath := evalWriteHierarchy(t, label, hierarchy)
	t.Logf("grid %s: %d conflict rows, hierarchy table at %s", label, len(hierarchy), hierarchyPath)
}

// TestTrainingEvalReference scores the 5 existing short-duration /
// real-catalog scenarios with the same scorer as the grid, in a
// dedicated integration subtest that reuses their setup (the
// full-body request builders of the 23-scenario suite). The 5
// scenarios are not duplicated as grid cells: they are the reference
// subset, measured with the same instrument. The table shape matches
// the grid JSONL: same rows, same summary line, label "reference".
// M-WEEK is N/A here: the subset is not a grid run with a week.
//
// Run the grid and the reference with $VIGOR_EVAL_OUT as a directory
// (or unset): the grid writes <dir>/grid.jsonl and the reference
// <dir>/reference.jsonl. A file value is taken literally for both,
// so a shared file value would make the reference overwrite the
// grid output.
func TestTrainingEvalReference(t *testing.T) {
	requireReasoningProvider(t)
	label := "reference"
	cases := []struct {
		duration int
		real     bool
	}{
		{20, false}, {15, false}, {25, false}, {20, true}, {25, true},
	}
	var results []evalResult
	for _, tc := range cases {
		var req TrainingGenerationRequest
		if tc.real {
			req = integrationRealCatalogFullBodyRequest(t, tc.duration)
		} else {
			req = integrationFullBodyRequest(t, tc.duration)
		}
		cell := evalReferenceCell(tc.duration, tc.real)
		pool := append(append([]model.Exercise{}, req.WorkExercises...), append(req.WarmupExercises, req.CooldownExercises...)...)
		training, steps, err := GenTrainingDAG(context.Background(), req, nil)
		dumpTrajectory(t, training, steps)
		if err != nil {
			t.Logf("reference %s: generation error: %v", cell.Name, err)
		}
		results = append(results, evalScoreRun(label, cell, 1, training, steps, pool, 0, true, err))
		t.Logf("reference %s: score %.1f", cell.Name, results[len(results)-1].Score)
	}

	week := evalWeekResult{NA: true}
	out, err := evalRunOutPath(label, os.Getenv("VIGOR_EVAL_OUT"))
	if err != nil {
		t.Fatalf("eval output path: %v", err)
	}
	t.Setenv("VIGOR_EVAL_OUT", out)
	path := evalWriteResults(t, label, results, week)
	t.Logf("reference %s: %d scenarios scored, JSONL at %s", label, len(results), path)
}
