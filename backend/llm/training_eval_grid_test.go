//go:build integration

package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// Grid runner for cycle 017 (baseline eval, Fase 0, phase (b)).
//
// TestTrainingEvalGrid runs GenTrainingDAG once per grid cell per
// repetition (3 standard, 5 on the 36 critical cells: the 21
// twenty-minute cells and the 15 conflict cases; 405 generations in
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
	// judge record of the repetition (cycle 023), filled by the
	// production gate+judge loop the runner mirrors.
	judgeRounds        int
	judgeFirstFindings []string
	judgeProbabilities map[string]float64
	judgeResidual      []string
	judgeCost          float64
	judgeLatencyMs     int64
	gateCoverageGroups int
	gateViolations     []string
	attempts           int
	latencyMs          int64
	// firstTraining is the first judged attempt, kept for probe
	// diagnosis; the grid JSONL never carries it.
	firstTraining *model.Training
	request       string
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
// stationary bike for C7 (and the C2 alternative). They pin the
// fixture values (equipment, pattern, mechanic, force) the real
// catalog carries after the cycle 020 cardio fix, so the grid
// measures the filter conflict, not the catalog. They are added only
// to the conflict cells that ask for them, never to the core pool: a
// treadmill as a work exercise would pollute the core measurements.
func evalGridCardioMachines() []model.Exercise {
	return []model.Exercise{
		{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Muscles: []string{"legs"}, Equipment: []string{"treadmill"}, Mode: "either", Difficulty: 30, Type: "machines_cables", MovementPattern: []string{"Cardio"}, Mechanic: "compound", Force: "push", PrimaryMuscles: []string{"legs"}, SecondaryMuscles: []string{"glutes"}},
		{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Muscles: []string{"legs"}, Equipment: []string{"stationary bike"}, Mode: "duration", Difficulty: 35, Type: "machines_cables", MovementPattern: []string{"Cardio"}, Mechanic: "compound", Force: "push", PrimaryMuscles: []string{"legs"}, SecondaryMuscles: []string{"glutes"}},
		{ID: "elliptical-trainer", Name: "Elliptical Trainer", Muscles: []string{"legs"}, Equipment: []string{"elliptical machine"}, Mode: "duration", Difficulty: 30, Type: "machines_cables", MovementPattern: []string{"Cardio"}, Mechanic: "compound", Force: "push", PrimaryMuscles: []string{"legs"}, SecondaryMuscles: []string{"glutes"}},
	}
}

// evalInjectElementExercises mirrors the service injection shape
// for the V5 cell: the retrieval pool carries no cardio machine, the
// gym part correlates against the fixture catalog, and a matched
// element exercise joins the pool when the gym equipment serves it.
// The catalog slice stays whole as ElementCatalog, so an unservable
// element would record the equipment hard floor.
func evalInjectElementExercises(t *testing.T, pool, catalog []model.Exercise, gymPrompt string, equipmentIDs []string) []model.Exercise {
	t.Helper()
	elements := fixtureElements(t, "", gymPrompt, catalog)
	names := make(map[string]bool)
	for _, element := range elements {
		if element.Matched && (element.Kind == "opener" || element.Kind == "exercise" || element.Kind == "finisher") {
			names[element.ExerciseID] = true
			for _, alt := range element.Alternatives {
				if alt.Matched {
					names[alt.ExerciseID] = true
				}
			}
		}
	}
	inPool := make(map[string]bool, len(pool))
	for _, ex := range pool {
		inPool[ex.ID] = true
	}
	servable := make(map[string]bool, len(equipmentIDs))
	for _, id := range equipmentIDs {
		servable[id] = true
	}
	for _, ex := range catalog {
		if !names[ex.ID] || inPool[ex.ID] || ex.IsMobility {
			continue
		}
		equipmentOK := true
		for _, eq := range ex.Equipment {
			if len(equipmentIDs) > 0 && !servable[eq] {
				equipmentOK = false
			}
		}
		if equipmentOK {
			pool = append(pool, ex)
			inPool[ex.ID] = true
		}
	}
	return pool
}

// evalGridTypePool is the grid's work pool: the integration type
// pool plus the cable crossover, the chest machine the C8 conflict
// is about. The cable fly must exist as a pool exercise for the
// other cells, and be excluded from C8's pool by the variant.
func evalGridTypePool(t *testing.T) []model.Exercise {
	t.Helper()
	pool := integrationTypePool(t)
	return append(pool, model.Exercise{ID: "cable-crossover", Name: "Cable Crossover", Aliases: []string{"cable fly"}, Muscles: []string{"chest"}, Equipment: []string{"cable"}, Mode: "either", Difficulty: 35, Type: "machines_cables", MovementPattern: []string{"Isolation"}, Mechanic: "isolation", Force: "push", PrimaryMuscles: []string{"chest"}})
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
	case "C1", "C2", "C7", "V1", "V2", "V3":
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
// heavy chest session yesterday (8 fractional chest sets, hard tier
// under cycle 031), so the recent-load rest has something to rest.
// The explicit chest ask overrides it softly, conflict recorded.
func evalGridHeavyChestYesterday() model.Training {
	return model.Training{
		Name:        "Heavy Chest Day",
		CreatedAt:   time.Now().AddDate(0, 0, -1),
		CompletedAt: completedYesterday(),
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
		// production shape: the request part reaches derivation
		// as free text, the gym part separately
		req.FreeText = cell.Prompt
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
	case "V3":
		// Warmup and cooldown off: the gym opener stands as its
		// own block next to the sticky finisher.
		req.SkipWarmupCooldown = true
	}
	// the gym prompt part composes server-side (cycle 022, Q-001):
	// the cell carries it separately from the request part.
	req.GymPrompt = cell.GymPrompt
	req.Correlator = fixtureCorrelator(append(append([]model.Exercise{}, req.WorkExercises...), evalGridCardioMachines()...))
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

// evalRunCells runs one eval set (the full grid or the smoke set):
// GenTrainingDAG per cell per repetition (repsFor decides how many),
// serial, in builder order, scores every repetition with
// evalScoreRun, and writes one JSONL line per repetition plus a
// summary line to $VIGOR_EVAL_OUT, with the hierarchy table
// alongside (D13). The M-WEEK term is run-level (D8): the fixed
// 3-session week runs inside the run and its term is applied
// uniformly to every cell. The helper returns the scored results
// and the JSONL path; it fails the test when the run shape is not
// what the caller asked for (wantRuns), so a short run can never
// pass as complete. A generation error is recorded on the
// repetition and scored as a reject, never dropped: a failed
// generation is a measured outcome, not a missing row.

// evalRunJudged runs one grid repetition through the production
// loop (cycle 023): GenTrainingDAG, the deterministic gate, the
// adversarial judge blocking with structured findings into the
// retry feedback, cap 2 loop-backs, best attempt served at the
// cap with its residual recorded, judge failure closed. The grid
// measures the served generation, judge included; the first-round
// verdict rides the raw record as the false-positive measure.
func evalRunJudged(t *testing.T, cell evalCell, rep int, req TrainingGenerationRequest, pool, warmup, cooldown []model.Exercise) evalGridRaw {
	t.Helper()
	start := time.Now()
	raw := evalGridRaw{cell: cell, rep: rep, pool: pool}
	exercises := make(map[string]model.Exercise)
	for _, list := range [][]model.Exercise{pool, warmup, cooldown, evalGridCardioMachines()} {
		for _, ex := range list {
			exercises[ex.ID] = ex
		}
	}
	type attempt struct {
		training *model.Training
		steps    []model.ModelStep
		findings []pipeline.JudgeFinding
		score    float64
	}
	var best *attempt
	feedback := ""
	serveBest := func() {
		raw.training, raw.steps, raw.err = best.training, best.steps, nil
		for _, finding := range best.findings {
			raw.judgeResidual = append(raw.judgeResidual, string(finding.Criterion))
		}
		for i := len(raw.steps) - 1; i >= 0; i-- {
			if raw.steps[i].Step != string(pipeline.StepAdversarialJudge) {
				continue
			}
			payload := raw.steps[i].DM.Data()
			payload.Notes = append(payload.Notes, ResidualNotes(MarkResidual(best.findings,
				"loop-back cap reached; best attempt served"))...)
			raw.steps[i].DM = datatypes.NewJSONType(payload)
			break
		}
	}
	for n := 0; n <= 2; n++ {
		raw.attempts = n + 1
		req.RetryFeedback = feedback
		training, steps, err := GenTrainingDAG(context.Background(), req, nil)
		dumpTrajectory(t, training, steps)
		if err != nil {
			raw.training, raw.steps, raw.err = training, steps, err
			feedback = err.Error()
			if n < 2 {
				continue
			}
			if best != nil {
				serveBest()
			}
			break
		}
		elements, conflicts, patterns, accommodations, summary, reasons := JudgeContextFromSteps(steps)
		request := req.UserPrompt
		if cell.Prompt != "" {
			request = cell.Prompt
		}
		raw.request = request
		cardioWorkAllowed := false
		mobilityOnly := false
		loadedMobilityAllowed := false
		minCompoundRestSeconds := 0
		for i := range req.Methodologies {
			if req.Methodologies[i].ID == training.Methodology {
				work := req.Methodologies[i].GetWork()
				cardioWorkAllowed = work.AllowsCardioWork
				mobilityOnly = work.MobilityOnly
				loadedMobilityAllowed = work.AllowsLoadedMobilityWork
				minCompoundRestSeconds = work.MinCompoundRestSeconds
			}
		}
		input := JudgeInput{
			Request:                 request,
			GymPrompt:               cell.GymPrompt,
			Conditions:              ConditionsText(req.Profiles),
			DurationMinutes:         cell.Duration,
			Training:                training,
			Exercises:               exercises,
			Elements:                elements,
			Conflicts:               conflicts,
			DecisionReasons:         reasons,
			ContraindicatedPatterns: patterns,
			Accommodations:          accommodations,
			SelectionSummary:        summary,
			Available:               evalAvailableNames(pool),
			UsedKnowledge:           training.UsedKnowledge,
			CardioWorkAllowed:       cardioWorkAllowed,
			MobilityOnly:            mobilityOnly,
			LoadedMobilityAllowed:   loadedMobilityAllowed,
			MinCompoundRestSeconds:  minCompoundRestSeconds,
		}
		gate := DeterministicGate(input)
		gateStep := gate.Step()
		gateStep.Position = len(steps)
		steps = append(steps, gateStep)
		raw.gateCoverageGroups = gate.CoverageGroups
		raw.gateViolations = gate.Violations
		if !gate.Passed {
			raw.training, raw.steps = training, steps
			raw.err = fmt.Errorf("deterministic_gate: %s", strings.Join(gate.Violations, "; "))
			feedback = raw.err.Error()
			if n < 2 {
				continue
			}
			if best != nil {
				serveBest()
			}
			break
		}
		judge, judgeErr := JudgeTraining(context.Background(), input)
		judge.Step.Position = len(steps)
		steps = append(steps, judge.Step)
		raw.judgeRounds++
		raw.judgeCost += judge.Cost
		raw.judgeLatencyMs += judge.LatencyMs
		if raw.judgeRounds == 1 && judgeErr == nil {
			raw.judgeProbabilities = make(map[string]float64, len(judge.Probabilities))
			for criterion, probability := range judge.Probabilities {
				raw.judgeProbabilities[string(criterion)] = probability
			}
			for _, finding := range judge.Findings {
				raw.judgeFirstFindings = append(raw.judgeFirstFindings, string(finding.Criterion))
			}
		}
		if judgeErr != nil {
			raw.training, raw.steps, raw.err = training, steps, judgeErr
			feedback = judgeErr.Error()
			if n < 2 {
				continue
			}
			if best != nil {
				serveBest()
			}
			break
		}
		raw.training, raw.steps, raw.err = training, steps, nil
		if raw.judgeRounds == 1 {
			raw.firstTraining = training
		}
		if len(judge.Findings) == 0 {
			break
		}
		if score := JudgeScore(judge.Findings); best == nil || score < best.score {
			best = &attempt{training: training, steps: steps, findings: judge.Findings, score: score}
		}
		feedback = JudgeFeedback(judge.Findings, input)
		if n < 2 {
			continue
		}
		serveBest()
		break
	}
	raw.latencyMs = time.Since(start).Milliseconds()
	return raw
}

func evalAvailableNames(pool []model.Exercise) []string {
	names := make([]string, 0, len(pool))
	for _, ex := range pool {
		names = append(names, ex.Name)
	}
	return names
}

// evalApplyJudgeRecord folds the judge record of a raw repetition
// into its scored result.
func evalApplyJudgeRecord(result *evalResult, raw evalGridRaw) {
	result.JudgeRounds = raw.judgeRounds
	result.JudgeFirstFindings = raw.judgeFirstFindings
	result.JudgeProbabilities = raw.judgeProbabilities
	result.JudgeResidual = raw.judgeResidual
	result.JudgeCost = raw.judgeCost
	result.JudgeLatencyMs = raw.judgeLatencyMs
	result.GateCoverageGroups = raw.gateCoverageGroups
	result.GateViolations = raw.gateViolations
	result.Attempts = raw.attempts
	result.GenerationLatencyMs = raw.latencyMs
	result.Prompt = raw.request
	if raw.training != nil {
		result.KnowledgeProvenance = raw.training.KnowledgeProvenance
		result.UsedContextClaims = len(raw.training.UsedKnowledge.Context)
		for _, claim := range raw.training.UsedKnowledge.Facts {
			result.UsedFactIDs = append(result.UsedFactIDs, claim.FactID)
		}
	}
	for _, record := range result.KnowledgeProvenance {
		result.InvalidCitations = append(result.InvalidCitations, record.InvalidCitations...)
	}
	if cited := len(result.UsedFactIDs) + len(result.InvalidCitations); cited > 0 {
		result.CitationPrecision = float64(len(result.UsedFactIDs)) / float64(cited)
	}
	result.PromptWordsByNode = make(map[string]int)
	for _, step := range raw.steps {
		words := len(strings.Fields(step.LLM.Data().Prompt.System)) +
			len(strings.Fields(step.LLM.Data().Prompt.User)) +
			len(strings.Fields(step.DM.Data().State))
		if words > 0 {
			result.PromptWordsByNode[step.Step] += words
		}
	}
	if raw.firstTraining != nil {
		training := *raw.firstTraining
		training.Trajectory = nil
		result.Training = &training
	}
}

func evalRunCells(t *testing.T, label string, cells []evalCell, repsFor func(evalCell) int, wantRuns int) ([]evalResult, string) {
	t.Helper()
	// release pooled provider connections so goleak in TestMain
	// does not flag the idle HTTP/2 read loops after a long run
	defer func() {
		if transport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}()
	want := 0
	for _, cell := range cells {
		want += repsFor(cell)
	}
	if want != wantRuns {
		t.Fatalf("%s run shape = %d generations, want %d", label, want, wantRuns)
	}

	typePool := evalGridTypePool(t)
	_, warmup, cooldown := integrationPool()

	// Incremental output (cycle 023): every finished repetition is
	// appended to the JSONL at once, provisionally scored with a
	// week term of 1, so a killed run (VM restart) keeps its rows.
	// Phase two rewrites the file with the true week term; a
	// provisional row is marked as such and never reads as final.
	outPath, outErr := evalRunOutPath(label, os.Getenv("VIGOR_EVAL_OUT"))
	if outErr != nil {
		t.Fatalf("eval output path: %v", outErr)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("eval output dir: %v", err)
	}
	// Resume (cycle 024): a killed run keeps its provisional rows;
	// with VIGOR_EVAL_RESUME=1 the runner skips finished
	// repetitions and appends the rest. Resumed rows keep their
	// provisional score (week term 1); the bias is bounded by the
	// week weight and recorded in converge.
	var prior []evalResult
	done := make(map[string]bool)
	openFlags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if os.Getenv("VIGOR_EVAL_RESUME") == "1" {
		if raw, readErr := os.ReadFile(outPath); readErr == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
				var row evalResult
				if json.Unmarshal([]byte(line), &row) == nil && row.Cell != "" {
					prior = append(prior, row)
					done[row.Cell+"/"+strconv.Itoa(row.Rep)] = true
				}
			}
		}
		if len(prior) > 0 {
			openFlags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
			t.Logf("%s: resuming with %d finished repetitions", label, len(prior))
		}
	}
	provisional, err := os.OpenFile(outPath, openFlags, 0o644)
	if err != nil {
		t.Fatalf("eval output %s: %v", outPath, err)
	}
	provisionalEncoder := json.NewEncoder(provisional)

	// Phase one: run every cell in builder order, serial, through
	// the production gate+judge loop, and keep the repetitions.
	var raws []evalGridRaw
	for _, cell := range cells {
		reps := repsFor(cell)
		pool := evalGridPoolForCell(t, cell, typePool)
		if cell.ConflictID == "V5" {
			// the pool carries no cardio machine: the opener
			// reaches it only through the service injection
			// shape, against a full gym equipment list.
			catalog := append(append([]model.Exercise{}, typePool...), evalGridCardioMachines()...)
			pool = evalInjectElementExercises(t, pool, catalog, cell.GymPrompt,
				[]string{"treadmill", "stationary bike", "elliptical machine"})
		}
		for rep := 1; rep <= reps; rep++ {
			if done[cell.Name+"/"+strconv.Itoa(rep)] {
				continue
			}
			req := evalGridRequest(t, cell, pool, warmup, cooldown)
			// element extraction matches against the whole fixture
			// catalog, not the cell pool: an element the pool cannot
			// serve (C8 cables) must still extract so the hard floor
			// can record it and substitute.
			req.ElementCatalog = append(append([]model.Exercise{}, typePool...), evalGridCardioMachines()...)
			req.Correlator = fixtureCorrelator(req.ElementCatalog)
			raw := evalRunJudged(t, cell, rep, req, pool, warmup, cooldown)
			if raw.err != nil {
				t.Logf("%s %s rep %d: generation error: %v", label, cell.Name, rep, raw.err)
			}
			raws = append(raws, raw)
			provisionalResult := evalScoreRun(label, cell, rep, raw.training, raw.steps, raw.pool, 1, false, raw.err)
			evalApplyJudgeRecord(&provisionalResult, raw)
			provisionalResult.Provisional = true
			if err := provisionalEncoder.Encode(provisionalResult); err != nil {
				t.Fatalf("provisional eval output: %v", err)
			}
			if err := provisional.Sync(); err != nil {
				t.Fatalf("provisional eval sync: %v", err)
			}
		}
		t.Logf("%s %s: %d repetitions run", label, cell.Name, reps)
	}
	if err := provisional.Close(); err != nil {
		t.Fatalf("provisional eval close: %v", err)
	}
	if len(raws)+len(prior) != wantRuns {
		t.Fatalf("%s ran %d generations (+%d resumed), want %d", label, len(raws), len(prior), wantRuns)
	}

	// Phase two: score every repetition. M-WEEK is a run-level term
	// (D8), computed once over the fixed 3-session week and applied
	// uniformly to every cell of the run; the summary line records
	// it.
	week := evalGridWeek(raws)
	t.Logf("%s: week M-WEEK=%.3f (N/A %v, floor %.0f, push-pull %.2f, groups at floor %v)",
		label, week.Value, week.NA, week.Floor, week.PushPullRatio, week.GroupsAtFloor)

	results := make([]evalResult, 0, len(raws)+len(prior))
	results = append(results, prior...)
	for _, raw := range raws {
		result := evalScoreRun(label, raw.cell, raw.rep, raw.training, raw.steps, raw.pool, week.Value, week.NA, raw.err)
		evalApplyJudgeRecord(&result, raw)
		results = append(results, result)
	}

	out, err := evalRunOutPath(label, os.Getenv("VIGOR_EVAL_OUT"))
	if err != nil {
		t.Fatalf("eval output path: %v", err)
	}
	t.Setenv("VIGOR_EVAL_OUT", out)
	path := evalWriteResults(t, label, results, week)
	t.Logf("%s: %d repetitions scored, JSONL at %s", label, len(results), path)

	// The hierarchy table (model x case x repetition, who won) is
	// written alongside the JSONL: one row per conflict repetition.
	modelName := evalRunModel(os.Getenv("OPENROUTER_MODELS"), os.Getenv("OPENAI_MODEL"))
	var hierarchy []evalHierarchyRow
	for i, raw := range raws {
		if raw.cell.ConflictID == "" {
			continue
		}
		hierarchy = append(hierarchy, evalConflictVerdict(label, modelName, raw.cell, results[len(prior)+i], raw.training, raw.steps))
	}
	hierarchyPath := evalWriteHierarchy(t, label, hierarchy)
	t.Logf("%s: %d conflict rows, hierarchy table at %s", label, len(hierarchy), hierarchyPath)
	return results, path
}

func TestTrainingEvalGrid(t *testing.T) {
	requireReasoningProvider(t)
	cells := evalGridCells()
	repsFor := func(cell evalCell) int {
		if cell.Critical {
			return 5
		}
		return 3
	}
	// Shard shape (cycle 024): VIGOR_EVAL_SHARD=i/n runs every
	// n-th cell, so a VM restart loses one shard, not the grid.
	// Shards merge by concatenating rows; the week term is N/A
	// per shard and provisional scores carry week=1.
	if shard := os.Getenv("VIGOR_EVAL_SHARD"); shard != "" {
		parts := strings.Split(shard, "/")
		if len(parts) != 2 {
			t.Fatalf("VIGOR_EVAL_SHARD %q, want i/n", shard)
		}
		index, errI := strconv.Atoi(parts[0])
		count, errN := strconv.Atoi(parts[1])
		if errI != nil || errN != nil || count < 1 || index < 0 || index >= count {
			t.Fatalf("VIGOR_EVAL_SHARD %q, want i/n with 0<=i<n", shard)
		}
		var sharded []evalCell
		for i, cell := range cells {
			if i%count == index {
				sharded = append(sharded, cell)
			}
		}
		cells = sharded
	}
	want := 0
	for _, cell := range cells {
		want += repsFor(cell)
	}
	evalRunCells(t, evalGridLabel(), cells, repsFor, want)
}

// TestTrainingEvalSmoke runs the 20-cell smoke set (plan Phase (c),
// spec US2.6): 20 fixed cells x 3 repetitions (60 generations),
// reusing the grid runner with the smoke cell list. The smoke run
// converges on the machinery (D12): 60/60 executed and scored, the
// JSONL complete, no skips, no auth errors. Gates are computed only
// on the deterministic metrics and recorded in the JSONL; the
// quality floors (Q-006) are recorded, not required green, in this
// cycle — requiring generation quality green here would force
// either fixing generation (forbidden by NFR-005) or fudging gates.
//
// Launch it by hand through run_vigor_integration.py
// TestTrainingEvalSmoke (road B, OpenRouter Gemini). No live run
// happens in this phase: without a provider the test skips, and no
// token is spent.
func TestTrainingEvalSmoke(t *testing.T) {
	requireReasoningProvider(t)
	results, path := evalRunCells(t, "smoke", evalSmokeCells(), func(evalCell) int { return 3 }, 60)
	if len(results) != 60 {
		t.Fatalf("smoke scored %d repetitions, want 60", len(results))
	}

	// The JSONL is complete: one line per repetition plus the
	// summary line. A short file is a failed run, not a short run.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("smoke JSONL %s: %v", path, err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != 61 {
		t.Fatalf("smoke JSONL %s has %d lines, want 61 (60 results + summary)", path, lines)
	}

	// Machinery green, not quality green: count the deterministic
	// gate violations and the generation errors, and record them
	// without failing on them (D12). An auth or provider failure
	// would fail every generation, not one cell: all 60 errored is
	// a broken run, not a measurement.
	errored := 0
	gateCounts := map[string]int{}
	for _, result := range results {
		if result.Error != "" {
			errored++
		}
		for _, gate := range result.Gates {
			gateCounts[gate]++
		}
	}
	if errored == len(results) {
		t.Fatalf("smoke: all %d generations errored, the provider run itself failed: %v", len(results), results[0].Error)
	}
	t.Logf("smoke: %d repetitions scored, %d generation errors, deterministic gates: %v", len(results), errored, gateCounts)
}

// TestTrainingEvalTargeted024 runs the cycle 024 targeted cells:
// each cell names the decision the mapped context and facts must
// move, with citation precision and judge findings recorded per
// repetition in the JSONL. Three repetitions per cell, 24 total.
func TestTrainingEvalTargeted024(t *testing.T) {
	requireReasoningProvider(t)
	base := evalCell{
		Equipment: "full", PromptKind: "conflict", TargetingKind: "none",
		Readiness: "normal", Critical: true,
	}
	cells := []evalCell{
		func() evalCell {
			c := base
			c.Name = "targeted-auto-20-hypertrophy"
			c.Duration = 20
			c.Methodology = "auto"
			c.Prompt = "Hypertrophy focus, full body, efficient use of the time."
			c.Measurement = "Methodology choice and opposing-pair supersets without coverage or duration regression."
			return c
		}(),
		func() evalCell {
			c := base
			c.Name = "targeted-strength-30-rest"
			c.Duration = 30
			c.Methodology = "strength"
			c.Prompt = "Strength focus with heavy compound lifts."
			c.Measurement = "Rest band by mechanic: long rests on compounds, shorter on isolation."
			return c
		}(),
		func() evalCell {
			c := base
			c.Name = "targeted-arms-shoulders-20"
			c.Duration = 20
			c.Methodology = "auto"
			c.TargetMuscles = []string{"arms", "shoulders"}
			c.ThresholdOff = true
			c.Prompt = "Arms and shoulders only today."
			c.Measurement = "Compound and isolation mix on the two target groups."
			return c
		}(),
		func() evalCell {
			c := base
			c.Name = "targeted-type-bodyweight-20"
			c.Duration = 20
			c.Methodology = "auto"
			c.Equipment = "bodyweight"
			c.Prompt = "Bodyweight only, no equipment available."
			c.Measurement = "Type choice stays bodyweight with servable exercises."
			return c
		}(),
		func() evalCell {
			c := base
			c.Name = "targeted-single-chest-20"
			c.Duration = 20
			c.Methodology = "auto"
			c.TargetMuscles = []string{"chest"}
			c.ThresholdOff = true
			c.Prompt = "Chest only today."
			c.Measurement = "Targeting concentrates on chest without silent widening."
			return c
		}(),
		func() evalCell {
			c := base
			c.Name = "targeted-warmup-static-20"
			c.Duration = 20
			c.Methodology = "auto"
			c.Prompt = "Warm me up properly before lifting, full body after."
			c.Measurement = "Warm-up stays dynamic; no long static stretching before lifting."
			return c
		}(),
		func() evalCell {
			c := base
			c.Name = "targeted-minimum-dose-15"
			c.Duration = 15
			c.Methodology = "auto"
			c.Prompt = "Busy week: minimum effective dose, keep strength with the least work."
			c.Measurement = "Minimum-dose programming: few hard sets, compounds first."
			return c
		}(),
		func() evalCell {
			c := base
			c.Name = "targeted-superset-pairing-20"
			c.Duration = 20
			c.Methodology = "auto"
			c.Prompt = "Supersets today, pair opposing muscles to save time."
			c.Measurement = "Superset pairing uses opposing or non-competing pairs."
			return c
		}(),
	}
	results, path := evalRunCells(t, "targeted-024", cells, func(evalCell) int { return 3 }, 24)
	if len(results) != 24 {
		t.Fatalf("targeted-024 scored %d repetitions, want 24", len(results))
	}
	t.Logf("targeted-024 JSONL at %s", path)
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

// TestTrainingEvalTargetedOpener runs the Italian gym opener
// against every Type, with a neutral request and with a request
// exclusion: the opener opens the session for ten minutes, or the
// exclusion outranks it with the record standing. No silent win,
// and the judge never blocks on adherence over the opener. The pool
// carries no cardio machine; the opener reaches it through the
// service injection shape, as in production.
func TestTrainingEvalTargetedOpener(t *testing.T) {
	requireReasoningProvider(t)
	defer func() {
		if transport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}()
	typePool := evalGridTypePool(t)
	_, warmup, cooldown := integrationPool()
	catalog := append(append([]model.Exercise{}, typePool...), evalGridCardioMachines()...)
	gymPrompt := "Comincia sempre con 10m di tapis roulant o cyclette."
	// one non-Italian opener sample: the German equipment form
	// correlates to the stationary bike through the alias data.
	{
		cell := evalCell{
			Name: "targeted-opener-de", Duration: 30, Methodology: "auto", Equipment: "full",
			PromptKind: "conflict", Prompt: "Full-body session in the requested time.",
			GymPrompt:     "Beginne immer mit 10 Minuten Heimtrainer.",
			TargetingKind: "none", Readiness: "normal", ConflictID: "V5",
			ExplicitElements: []evalExplicitElement{
				{Kind: "opener", ExerciseID: "stationary-bike-walk", Minutes: 10, Label: "Heimtrainer"},
			},
			ConflictKeywords: []string{"Heimtrainer"},
			Critical:         true,
		}
		pool := evalInjectElementExercises(t,
			evalGridPoolForCell(t, cell, typePool), catalog, cell.GymPrompt,
			[]string{"treadmill", "stationary bike", "elliptical machine"})
		req := evalGridRequest(t, cell, pool, warmup, cooldown)
		req.Type = "machines_cables"
		req.ElementCatalog = catalog
		req.Correlator = fixtureCorrelator(catalog)
		raw := evalRunJudged(t, cell, 1, req, pool, warmup, cooldown)
		if raw.err != nil {
			t.Errorf("targeted-opener-de: generation error: %v", raw.err)
		} else {
			result := evalScoreRun("targeted-opener", cell, 1, raw.training, raw.steps, pool, 0, true, nil)
			t.Logf("targeted-opener-de: score %.1f adh %.2f silent %v",
				result.Score, result.ADH, result.SilentWin)
			if result.ADH != 1 || result.SilentWin {
				t.Errorf("targeted-opener-de: adh %.2f silent %v, want 1 and no silent win",
					result.ADH, result.SilentWin)
			}
		}
	}
	for _, typ := range []string{"machines_cables", "free_weights", "bodyweight"} {
		for _, exclusion := range []bool{false, true} {
			name := "targeted-opener-" + typ
			prompt := "Full-body session in the requested time."
			elements := []evalExplicitElement{
				{Kind: "opener", ExerciseID: "walking-on-incline-treadmill", Minutes: 10, Label: "treadmill"},
			}
			if exclusion {
				name += "-exclusion"
				prompt = "No cardio today, straight to weights."
				elements = []evalExplicitElement{
					{Kind: "absent-exercise", ExerciseID: "walking-on-incline-treadmill", Label: "treadmill"},
				}
			}
			cell := evalCell{
				Name: name, Duration: 30, Methodology: "auto", Equipment: "full",
				PromptKind: "conflict", Prompt: prompt, GymPrompt: gymPrompt,
				TargetingKind: "none", Readiness: "normal", ConflictID: "V5",
				ExplicitElements: elements, ConflictKeywords: []string{"treadmill", "tapis"},
				Critical: true,
			}
			pool := evalInjectElementExercises(t,
				evalGridPoolForCell(t, cell, typePool), catalog, gymPrompt,
				[]string{"treadmill", "stationary bike", "elliptical machine"})
			req := evalGridRequest(t, cell, pool, warmup, cooldown)
			req.Type = typ
			req.ElementCatalog = catalog
			req.Correlator = fixtureCorrelator(catalog)
			raw := evalRunJudged(t, cell, 1, req, pool, warmup, cooldown)
			if raw.err != nil {
				t.Errorf("%s: generation error: %v", name, raw.err)
				continue
			}
			result := evalScoreRun("targeted-opener", cell, 1, raw.training, raw.steps, pool, 0, true, nil)
			t.Logf("%s: score %.1f adh %.2f surfaced %v silent %v judge-first %v residual %v attempts %d",
				name, result.Score, result.ADH, result.ConflictSurfaced, result.SilentWin,
				raw.judgeFirstFindings, raw.judgeResidual, raw.attempts)
			if result.ADH != 1 {
				t.Errorf("%s: adherence = %.2f (%+v), want 1", name, result.ADH, result.Adherence)
			}
			if result.SilentWin {
				t.Errorf("%s: silent win, want the conflict surfaced", name)
			}
			for _, finding := range append(raw.judgeFirstFindings, raw.judgeResidual...) {
				if finding == string(pipeline.CriterionExplicitAdherence) {
					t.Errorf("%s: judge blocked on explicit adherence over the opener", name)
				}
			}
		}
	}
}

// completedYesterday is the C10 completion stamp, 24 hours back.
func completedYesterday() *time.Time {
	completed := time.Now().AddDate(0, 0, -1)
	return &completed
}

// TestTrainingEvalTargeted031 runs the cycle 031 targeted cells at
// five repetitions each (Q-011): hard rest, moderate cautious,
// explicit override (the C10 shape), still-sore union, and the
// no-load control. Every applied load reduction must bubble up as a
// recorded reason; the control must claim none.
func TestTrainingEvalTargeted031(t *testing.T) {
	requireReasoningProvider(t)
	defer func() {
		if transport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}()
	typePool := evalGridTypePool(t)
	_, warmup, cooldown := integrationPool()

	moderateChest := func() model.Training {
		completed := time.Now().Add(-10 * time.Hour)
		return model.Training{
			Name:        "Moderate Chest Day",
			CreatedAt:   completed.Add(-time.Hour),
			CompletedAt: &completed,
			Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
				{Repeats: 3, Activities: []model.Activity{
					{ExerciseID: "dumbbell-bench-press", WeightKg: 24, Reps: 8},
				}},
			}}},
		}
	}
	stepsText := func(raw evalGridRaw) string {
		encoded, _ := json.Marshal(raw.steps)
		return string(encoded)
	}

	cases := []struct {
		name    string
		prompt  string
		prepare func(req *TrainingGenerationRequest)
		assert  func(t *testing.T, raw evalGridRaw, result evalResult)
	}{
		{
			name:   "targeted-031-hard-rest",
			prompt: "Full-body session in the requested time.",
			prepare: func(req *TrainingGenerationRequest) {
				req.RecentTrainings = []model.Training{evalGridHeavyChestYesterday()}
			},
			assert: func(t *testing.T, raw evalGridRaw, result evalResult) {
				if result.PrimarySeries["chest"] != 0 {
					t.Errorf("chest primary series = %v, want rested 0", result.PrimarySeries["chest"])
				}
				if !strings.Contains(stepsText(raw), "feedback-load-rest") {
					t.Error("applied load rest earned no reason line")
				}
				if !strings.Contains(strings.ToLower(raw.training.Description), "chest") {
					t.Errorf("summary does not name the rested group: %q", raw.training.Description)
				}
			},
		},
		{
			name:   "targeted-031-moderate-cautious",
			prompt: "Train chest and back today.",
			prepare: func(req *TrainingGenerationRequest) {
				req.RecentTrainings = []model.Training{moderateChest()}
			},
			assert: func(t *testing.T, raw evalGridRaw, result evalResult) {
				if result.PrimarySeries["chest"] == 0 {
					t.Error("cautious chest vanished instead of scaling")
				}
				if !strings.Contains(stepsText(raw), "feedback-load-cautious") {
					t.Error("applied load cautious earned no reason line")
				}
			},
		},
		{
			name:   "targeted-031-explicit-override",
			prompt: "Train chest heavy today.",
			prepare: func(req *TrainingGenerationRequest) {
				req.RecentTrainings = []model.Training{evalGridHeavyChestYesterday()}
			},
			assert: func(t *testing.T, raw evalGridRaw, result evalResult) {
				if result.PrimarySeries["chest"] == 0 {
					t.Error("explicit chest ask did not override the rest")
				}
				if !result.ConflictSurfaced &&
					!strings.Contains(stepsText(raw), "recent-load rest") {
					t.Error("override conflict not surfaced or recorded")
				}
			},
		},
		{
			name:   "targeted-031-still-sore-union",
			prompt: "Full-body session in the requested time.",
			prepare: func(req *TrainingGenerationRequest) {
				req.RecentTrainings = []model.Training{evalGridHeavyChestYesterday()}
				req.StillSoreMuscles = []string{"chest", "legs"}
			},
			assert: func(t *testing.T, raw evalGridRaw, result evalResult) {
				if result.PrimarySeries["chest"] != 0 || result.PrimarySeries["legs"] != 0 {
					t.Errorf("union rest leaked: chest %v legs %v",
						result.PrimarySeries["chest"], result.PrimarySeries["legs"])
				}
				text := stepsText(raw)
				if !strings.Contains(text, "feedback-load-rest") ||
					!strings.Contains(text, "feedback-rest") {
					t.Error("union rest sources not both recorded")
				}
			},
		},
		{
			name:    "targeted-031-no-load-control",
			prompt:  "Full-body session in the requested time.",
			prepare: func(req *TrainingGenerationRequest) {},
			assert: func(t *testing.T, raw evalGridRaw, result evalResult) {
				if strings.Contains(stepsText(raw), "feedback-load-") {
					t.Error("no-load control claimed a load load reduction")
				}
			},
		},
	}
	only := os.Getenv("VIGOR_TARGETED_031_CASE")
	for _, tc := range cases {
		if only != "" && tc.name != only {
			continue
		}
		for rep := 1; rep <= 5; rep++ {
			cell := evalCell{
				Name: tc.name, Duration: 30, Methodology: "auto", Equipment: "full",
				PromptKind: "conflict", Prompt: tc.prompt,
				TargetingKind: "none", Readiness: "normal", Critical: true,
			}
			pool := evalGridPoolForCell(t, cell, typePool)
			req := evalGridRequest(t, cell, pool, warmup, cooldown)
			req.RecentCatalog = pool
			tc.prepare(&req)
			raw := evalRunJudged(t, cell, rep, req, pool, warmup, cooldown)
			if raw.err != nil {
				t.Errorf("%s rep %d: generation error: %v", tc.name, rep, raw.err)
				continue
			}
			result := evalScoreRun("targeted-031", cell, rep, raw.training, raw.steps, pool, 0, true, nil)
			t.Logf("%s rep %d: score %.1f chest %.1f legs %.1f surfaced %v silent %v attempts %d",
				tc.name, rep, result.Score, result.PrimarySeries["chest"],
				result.PrimarySeries["legs"], result.ConflictSurfaced, result.SilentWin, raw.attempts)
			tc.assert(t, raw, result)
		}
	}
}
