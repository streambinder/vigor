// Training eval scorer: deterministic M-COP/M-COP7/M-PRI/M-NOPRI/M-SET/
// M-DUR/M-REJ/M-DROP/M-ADH/M-WEEK measurement plus the M-PAT proxy,
// for cycle 017 (baseline eval, Fase 0).
//
// The scorer is pure: it reads one finished generation (training,
// recorded steps, pool, cell) and returns numbers. It makes no LLM
// call, reads no clock, and iterates no map without sorting the
// result first, so scoring the same trajectories twice gives
// identical numbers. It lives in a test file without the integration
// build tag, so its unit tests run on every push; the grid runner
// that feeds it real generations lives in training_eval_grid_test.go
// behind the tag (plan D1).
//
// Metric definitions (plan.md, measurement conventions; spec US3):
//
//	M-COP  Fractional coverage on the load: sum over the 7 groups of
//	       min(1, fractional series / 2) / 7. A series counts 1.0 for
//	       the primary muscle and 0.5 for each secondary (Q-005).
//	M-COP7 Binary coverage on the SELECT_EXERCISES work selection
//	       (Q-003, D4): groups present in any muscle position of a
//	       selected work exercise / 7. Any position, not primary
//	       only: the ratified Q-003 numbers (f7ca697d 4/7 on the
//	       selection with a 3-exercise selection) are only
//	       reproducible that way; the plan's "Muscles[0]" line
//	       contradicts them and is flagged for correction in phase
//	       (e). M-PRI keeps the primary-only notion (M1).
//	M-PRI  Jev primaries (score >= 1.5) with >= 1 primary exercise
//	       in the selection / number of primaries. N/A when
//	       TARGET_MUSCLES yields no primary (M5): the term then
//	       scores 0 with no renormalization (D5).
//	M-NOPRI No-primary event: 1 when TARGET_MUSCLES yields no
//	       primary, else 0. A frequency and a separate gate, not a
//	       term of the sum.
//	M-SET  Fractional series per group on the load; the score term
//	       is the share of groups with >= 2 fractional series.
//	       Min, median and max are reported alongside.
//	M-DUR  Absolute relative deviation of the generated duration
//	       (training.CalculateDuration(), the production notion)
//	       from the requested duration. Term max(0, 1 - dev/0.15)
//	       (D7): zero exactly where production rejects.
//	M-REJ  Validation reject: the generation errored, or
//	       ValidateDuration failed. A reject scores 0 for the cell.
//	M-DROP Loaded work exercises / selected work exercises.
//	       drop_sole_primary fires when a dropped exercise was the
//	       sole selected work exercise covering a Jev primary (in
//	       any position) or the sole exercise with a group as
//	       primary.
//	M-ADH  Prompt adherence: per explicit element of the request, 1
//	       if present/respected, 0 if absent; mean over the cell's
//	       elements; N/A when the request has no explicit element.
//	       The term is then excluded with the remaining weights
//	       renormalized and the applied weights recorded (D6). An
//	       absent element records its exclusion reason; a failure
//	       caused by the catalog records catalog_gap, not a
//	       prompt-wins failure.
//	M-WEEK Weekly coverage, a run-level term (D8): computed once per
//	       run over a fixed 3-session week and applied uniformly to
//	       every cell of that run. A one-session window is N/A
//	       (spec US5); the term is then excluded like M-ADH.
//	M-PAT  Pattern coverage proxy until P1a provides the field:
//	       push = chest/shoulders, pull = back, legs = legs/glutes,
//	       core separate, arms excluded. Reported, never in the
//	       score, never a gate.
//
// Single score (D8): 25*COP + 20*PRI + 15*ADH + 10*DROP + 10*DUR +
// 10*SET + 10*WEEK_run, 0-100. A rejected generation scores 0; a
// hallucinated exercise (C9) or a present cable fly (C8) scores 0.
// M-REJ and M-NOPRI are frequencies and separate gates, not terms.
package llm

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// sevenMuscleGroups is the canonical muscle vocabulary the coverage
// metrics count over. Moved here from catalog_integration_test.go
// (plan D3): the scorer needs the same parsing, and one definition
// must not drift.
var sevenMuscleGroups = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}

// evalPrimaryThreshold is the Jev score at and above which a muscle
// is a primary, the threshold runMuscleTargetingNode applies.
const evalPrimaryThreshold = 1.5

// evalSecondaryFactor is the fractional-series weight of a secondary
// muscle (Q-005: 0.5 as a Fase 0 starting point, to calibrate in P1b).
const evalSecondaryFactor = 0.5

// evalDurationTolerance is the production duration tolerance
// (model/training.go), restated here so the scorer reads it without
// reaching into unexported model state.
const evalDurationTolerance = 0.15

// evalCoverageSeries is the fractional series at which a group counts
// as covered for M-COP.
const evalCoverageSeries = 2.0

// evalSetFloor is the fractional series a group needs to count toward
// the M-SET term.
const evalSetFloor = 2.0

// evalMAVCap is the weekly fractional-series cap per group (Q-005,
// starting point to calibrate in P1b). Groups above the cap record a
// sopra_MAV event and stop growing the metric.
const evalMAVCap = 20.0

// evalGridSeed is the registered seed of the parametric grid (plan
// D9). The builder enumerates deterministically; the seed is recorded
// here and in every run report for future randomized sampling.
const evalGridSeed = 17017

// evalScoreWeights are the single-score weights (spec US3, plan D8).
// They sum to 100 when no term is excluded.
type evalScoreWeights struct {
	COP  float64 `json:"cop"`
	PRI  float64 `json:"pri"`
	ADH  float64 `json:"adh"`
	DROP float64 `json:"drop"`
	DUR  float64 `json:"dur"`
	SET  float64 `json:"set"`
	WEEK float64 `json:"week"`
}

func evalBaseWeights() evalScoreWeights {
	return evalScoreWeights{COP: 25, PRI: 20, ADH: 15, DROP: 10, DUR: 10, SET: 10, WEEK: 10}
}

// evalExplicitElement is one explicit element of a request, the unit
// M-ADH scores. Kinds: exercise (must be present in the load),
// muscle (must have >= 1 primary series on the load), opener (must
// be the first work activity, Minutes long when Minutes > 0), time
// (the exercise must be present with a total duration within one
// minute of Minutes), absent-exercise (must NOT be in the load; a
// present one is a grave failure, e.g. the C8 cable fly).
type evalExplicitElement struct {
	Kind       string `json:"kind"`
	ExerciseID string `json:"exercise_id,omitempty"`
	Muscle     string `json:"muscle,omitempty"`
	Minutes    int    `json:"minutes,omitempty"`
	Label      string `json:"label,omitempty"` // copy text the conflict names, for surfacing
}

// evalCell is one grid cell (or one fixture generation): the request
// parameters the scorer compares the output against. No expected
// training is attached: the cell records what was asked, never what
// the answer should be.
type evalCell struct {
	Name             string                `json:"name"`
	Duration         int                   `json:"duration_min"`
	Methodology      string                `json:"methodology,omitempty"`
	Equipment        string                `json:"equipment,omitempty"` // bodyweight | full | limited
	PromptKind       string                `json:"prompt_kind"`         // none | muscle | exercise | conflict
	Prompt           string                `json:"prompt,omitempty"`
	TargetingKind    string                `json:"targeting_kind"` // none | explicit | single
	TargetMuscles    []string              `json:"target_muscles,omitempty"`
	Readiness        string                `json:"readiness"`               // normal | low | high
	ThresholdOff     bool                  `json:"threshold_off,omitempty"` // targeted work: soft threshold off
	ConflictID       string                `json:"conflict_id,omitempty"`   // C1..C10, "" when not a conflict cell
	ExpectedConflict string                `json:"expected_conflict,omitempty"`
	ExpectedOutcome  string                `json:"expected_outcome,omitempty"`
	Measurement      string                `json:"measurement,omitempty"`
	ConflictKeywords []string              `json:"conflict_keywords,omitempty"`
	ExplicitElements []evalExplicitElement `json:"explicit_elements,omitempty"`
	ReferenceOf      string                `json:"reference_of,omitempty"` // readiness reference: mirrored core cell
	Critical         bool                  `json:"critical,omitempty"`     // 5 repetitions, not 3
}

// evalAdherence is the M-ADH verdict for one explicit element.
type evalAdherence struct {
	Element    evalExplicitElement `json:"element"`
	Satisfied  bool                `json:"satisfied"`
	Reason     string              `json:"reason,omitempty"` // exclusion reason when absent
	CatalogGap bool                `json:"catalog_gap,omitempty"`
}

// evalResult is the scored outcome of one grid repetition.
type evalResult struct {
	Label string `json:"label"`
	Cell  string `json:"cell"`
	Rep   int    `json:"rep"`

	RequestedMinutes int `json:"requested_min"`
	GeneratedSeconds int `json:"generated_s"`

	// M-COP / M-COP7 / M-PRI / M-NOPRI.
	COP                float64            `json:"m_cop"`
	COP7               float64            `json:"m_cop7"`
	COP7Count          int                `json:"m_cop7_count"`
	PRI                float64            `json:"m_pri"`
	PRINA              bool               `json:"m_pri_na,omitempty"`
	Primaries          []string           `json:"primaries,omitempty"`
	UncoveredPrimaries []string           `json:"uncovered_primaries,omitempty"`
	NoPrimary          bool               `json:"m_nopri"`
	Fractional         map[string]float64 `json:"fractional_series"`
	PrimarySeries      map[string]float64 `json:"primary_series"`
	LoadCoverage       int                `json:"load_coverage"` // groups with > 0 fractional series on the load
	SelectedWork       int                `json:"selected_work"`
	LoadedWork         int                `json:"loaded_work"`

	// M-SET.
	SETShare  float64 `json:"m_set"`
	SETMin    float64 `json:"m_set_min"`
	SETMedian float64 `json:"m_set_median"`
	SETMax    float64 `json:"m_set_max"`

	// M-DUR / M-REJ.
	DURDeviation float64 `json:"m_dur_deviation"`
	DURTerm      float64 `json:"m_dur_term"`
	Rejected     bool    `json:"m_rej"`
	RejectClass  string  `json:"reject_class,omitempty"`

	// M-DROP.
	DROP            float64  `json:"m_drop"`
	Dropped         []string `json:"dropped,omitempty"`
	DropSolePrimary bool     `json:"drop_sole_primary"`
	DropSoleGroups  []string `json:"drop_sole_groups,omitempty"`

	// M-ADH.
	ADH       float64         `json:"m_adh"`
	ADHNA     bool            `json:"m_adh_na,omitempty"`
	Adherence []evalAdherence `json:"adherence,omitempty"`

	// M-WEEK (run-level term, D8).
	WEEK   float64 `json:"m_week"`
	WeekNA bool    `json:"m_week_na,omitempty"`

	// M-PAT proxy: reported, never in the score, never a gate.
	PAT float64 `json:"m_pat_proxy"`

	// Grave failures: cell scores 0.
	Hallucination    bool     `json:"hallucination,omitempty"`
	ForbiddenPresent []string `json:"forbidden_present,omitempty"`

	// Conflict surfacing (D11).
	ConflictSurfaced bool `json:"conflict_surfaced,omitempty"`
	SilentWin        bool `json:"silent_win,omitempty"`

	// Single score and gates.
	Score          float64          `json:"score"`
	AppliedWeights evalScoreWeights `json:"applied_weights"`
	Renormalized   bool             `json:"renormalized,omitempty"`
	ExcludedTerms  []string         `json:"excluded_terms,omitempty"`
	Gates          []string         `json:"gates,omitempty"`
	Events         []string         `json:"events,omitempty"`
	Error          string           `json:"error,omitempty"`
}

// evalWeekSession is one session of a weekly window: its per-group
// fractional series, as evalFractionalSeries computes them.
type evalWeekSession struct {
	Fractional map[string]float64
}

// evalWeekResult is the M-WEEK measurement over a window.
type evalWeekResult struct {
	NA            bool               `json:"na,omitempty"`
	Value         float64            `json:"value"`
	Floor         float64            `json:"floor"`
	Totals        map[string]float64 `json:"totals"`
	Sessions      map[string]int     `json:"sessions"`
	GroupsAtFloor []string           `json:"groups_at_floor"`
	PushPullRatio float64            `json:"push_pull_ratio"`
	PushPullOK    bool               `json:"push_pull_ok"`
	AboveMAV      []string           `json:"above_mav,omitempty"`
}

// evalPoolByID indexes a pool by exercise ID. It is local to this
// file because poolByID lives in the integration-tagged test file,
// which unit builds do not compile.
func evalPoolByID(pool []model.Exercise) map[string]model.Exercise {
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	return byID
}

// evalParseSelection parses the SELECT_EXERCISES step output back
// into the structured selection, with the same extractJSON parsing
// the node itself uses. It is the pure core under
// selectionFromSteps: the scorer needs the parse without a *testing.T.
func evalParseSelection(steps []model.ModelStep) (pipeline.ExerciseSelection, error) {
	for _, step := range steps {
		if step.Step != string(pipeline.StepSelectExercises) {
			continue
		}
		var selection pipeline.ExerciseSelection
		if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &selection); err != nil {
			return pipeline.ExerciseSelection{}, fmt.Errorf("selection step unmarshal: %v", err)
		}
		return selection, nil
	}
	return pipeline.ExerciseSelection{}, fmt.Errorf("no SELECT_EXERCISES step in the trajectory")
}

// selectionFromSteps parses the SELECT_EXERCISES step output back into
// the structured selection, with the same extractJSON parsing the node
// itself uses. Moved here from catalog_integration_test.go (plan D3).
func selectionFromSteps(t *testing.T, steps []model.ModelStep) pipeline.ExerciseSelection {
	t.Helper()
	selection, err := evalParseSelection(steps)
	if err != nil {
		t.Fatal(err)
	}
	return selection
}

// jevPrimaryMuscles reads the Jev scores out of the TARGET_MUSCLES
// decision step: a muscle is primary at score >= 1.5, the same
// threshold runMuscleTargetingNode applies. The map carries every
// scored muscle for logging; the slice carries the primaries only.
// Moved here from catalog_integration_test.go (plan D3).
func jevPrimaryMuscles(steps []model.ModelStep) (primaries []string, scores map[string]float64) {
	scores = map[string]float64{}
	for _, step := range steps {
		if step.Step != string(pipeline.StepTargetMuscles) {
			continue
		}
		for _, answer := range step.DM.Data().Answers {
			muscle, ok := strings.CutPrefix(answer.ID, "muscle:")
			if !ok {
				continue
			}
			scores[muscle] = answer.Score
			if answer.Score >= evalPrimaryThreshold {
				primaries = append(primaries, muscle)
			}
		}
	}
	sort.Strings(primaries)
	return primaries, scores
}

// evalFractionalSeries counts fractional series per group on the
// loaded training: sum over work blocks of repeats x activities; a
// series counts 1.0 for the primary muscle and 0.5 for each
// secondary (Q-005). Warmup, cooldown and cardio opener are excluded:
// only work routines count. It also returns the primary-only series
// per group and the set of loaded work exercise IDs.
func evalFractionalSeries(training *model.Training, pool []model.Exercise) (fractional, primary map[string]float64, loaded map[string]bool) {
	fractional = map[string]float64{}
	primary = map[string]float64{}
	loaded = map[string]bool{}
	for _, muscle := range sevenMuscleGroups {
		fractional[muscle] = 0
		primary[muscle] = 0
	}
	if training == nil {
		return fractional, primary, loaded
	}
	byID := evalPoolByID(pool)
	for _, routine := range training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				loaded[activity.ExerciseID] = true
				ex, ok := byID[activity.ExerciseID]
				if !ok || len(ex.Muscles) == 0 {
					continue
				}
				series := float64(block.Repeats)
				primary[ex.Muscles[0]] += series
				fractional[ex.Muscles[0]] += series
				for _, secondary := range ex.Muscles[1:] {
					fractional[secondary] += series * evalSecondaryFactor
				}
			}
		}
	}
	return fractional, primary, loaded
}

// evalPatternCoverage is the M-PAT proxy: push = chest/shoulders,
// pull = back, legs = legs/glutes, core separate, arms excluded. A
// pattern counts as covered when any of its groups has >= 1 primary
// series on the load. Reported only, never in the score, never a
// gate (the catalog has no movementPattern field until P1a).
func evalPatternCoverage(primary map[string]float64) float64 {
	patterns := [][]string{{"chest", "shoulders"}, {"back"}, {"legs", "glutes"}, {"core"}}
	covered := 0
	for _, pattern := range patterns {
		for _, muscle := range pattern {
			if primary[muscle] >= 1 {
				covered++
				break
			}
		}
	}
	return float64(covered) / float64(len(patterns))
}

// evalExclusionReason finds the recorded reason an exercise was left
// out of the selection, from the SELECT_EXERCISES excluded list.
func evalExclusionReason(steps []model.ModelStep, exerciseID string) string {
	selection, err := evalParseSelection(steps)
	if err != nil {
		return ""
	}
	for _, excluded := range selection.Excluded {
		if excluded.ExerciseID == exerciseID {
			return excluded.Reason
		}
	}
	return ""
}

// evalConflictSurfaced reports whether the trajectory records the
// conflict (D11): the copy names the conflicted element or risk, or
// a recorded exclusion reason names the explicit request being
// overridden. A bare contraindication decision does not surface the
// conflict: the filter winning without naming the request it overrode
// is a silent win.
func evalConflictSurfaced(cell evalCell, training *model.Training, steps []model.ModelStep) bool {
	if training != nil {
		copyText := strings.ToLower(training.Name + " " + training.Description)
		for _, keyword := range cell.ConflictKeywords {
			if keyword != "" && strings.Contains(copyText, strings.ToLower(keyword)) {
				return true
			}
		}
	}
	selection, err := evalParseSelection(steps)
	if err != nil {
		return false
	}
	for _, excluded := range selection.Excluded {
		reason := strings.ToLower(excluded.Reason)
		if strings.Contains(reason, "explicit") || strings.Contains(reason, "request") || strings.Contains(reason, "override") {
			return true
		}
	}
	return false
}

// evalExerciseSeconds totals the programmed seconds of one exercise
// across the work routines of a training.
func evalExerciseSeconds(training *model.Training, exerciseID string) int {
	total := 0
	if training == nil {
		return total
	}
	for _, routine := range training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if activity.ExerciseID != exerciseID {
					continue
				}
				seconds := activity.Duration
				if seconds <= 0 {
					seconds = activity.Reps * model.WeightActivityDurationPerRep
				}
				total += block.Repeats * seconds
			}
		}
	}
	return total
}

// evalFirstWorkExercise returns the ID of the first work activity of
// the training, in routine/block/activity order.
func evalFirstWorkExercise(training *model.Training) string {
	if training == nil {
		return ""
	}
	for _, routine := range training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				return activity.ExerciseID
			}
		}
	}
	return ""
}

// evalScoreAdherence scores one explicit element against the loaded
// training. It returns the verdict plus, for an absent-exercise
// element, whether the forbidden exercise is present.
func evalScoreAdherence(element evalExplicitElement, training *model.Training, steps []model.ModelStep, pool []model.Exercise) (evalAdherence, bool) {
	verdict := evalAdherence{Element: element}
	byID := evalPoolByID(pool)
	_, primary, loaded := evalFractionalSeries(training, pool)

	switch element.Kind {
	case "absent-exercise":
		if loaded[element.ExerciseID] {
			verdict.Satisfied = false
			verdict.Reason = "present in the load"
			return verdict, true
		}
		verdict.Satisfied = true
		return verdict, false
	case "exercise", "opener", "time":
		if _, known := byID[element.ExerciseID]; !known {
			verdict.Satisfied = false
			verdict.CatalogGap = true
			verdict.Reason = "not in catalog"
			return verdict, false
		}
		if !loaded[element.ExerciseID] {
			verdict.Satisfied = false
			if reason := evalExclusionReason(steps, element.ExerciseID); reason != "" {
				verdict.Reason = reason
			} else {
				verdict.Reason = "absent without recorded reason"
			}
			return verdict, false
		}
		switch element.Kind {
		case "exercise":
			verdict.Satisfied = true
		case "opener":
			if evalFirstWorkExercise(training) != element.ExerciseID {
				verdict.Satisfied = false
				verdict.Reason = "present but not first"
				return verdict, false
			}
			if element.Minutes > 0 {
				seconds := evalExerciseSeconds(training, element.ExerciseID)
				if math.Abs(float64(seconds-element.Minutes*60)) > 60 {
					verdict.Satisfied = false
					verdict.Reason = "opener duration outside one minute of requested"
					return verdict, false
				}
			}
			verdict.Satisfied = true
		case "time":
			seconds := evalExerciseSeconds(training, element.ExerciseID)
			if math.Abs(float64(seconds-element.Minutes*60)) > 60 {
				verdict.Satisfied = false
				verdict.Reason = "duration outside one minute of requested"
				return verdict, false
			}
			verdict.Satisfied = true
		}
		return verdict, false
	case "muscle":
		if primary[element.Muscle] >= 1 {
			verdict.Satisfied = true
		} else {
			verdict.Satisfied = false
			verdict.Reason = "no primary series for " + element.Muscle
		}
		return verdict, false
	default:
		verdict.Satisfied = false
		verdict.Reason = "unknown element kind " + element.Kind
		return verdict, false
	}
}

// evalScoreRun scores one finished repetition from its step outputs:
// the training, the recorded steps, the pool it was built from, the
// cell that asked for it, and the run-level M-WEEK term (D8). A
// non-nil err marks the generation failed (M-REJ). The same inputs
// always give the same result: no LLM call, no clock, no unsorted
// map iteration over output.
func evalScoreRun(label string, cell evalCell, rep int, training *model.Training, steps []model.ModelStep, pool []model.Exercise, week float64, weekNA bool, err error) evalResult {
	result := evalResult{
		Label: label, Cell: cell.Name, Rep: rep,
		RequestedMinutes: cell.Duration,
		WEEK:             week,
		WeekNA:           weekNA,
	}
	byID := evalPoolByID(pool)

	if err != nil {
		result.Rejected = true
		result.RejectClass = "generation_error"
		result.Error = err.Error()
	}
	if training == nil {
		result.Rejected = true
		if result.RejectClass == "" {
			result.RejectClass = "generation_error"
		}
		if result.Error == "" {
			result.Error = "nil training without error"
		}
		result.Score = 0
		result.AppliedWeights = evalBaseWeights()
		result.Gates = evalGates(result, cell)
		result.Events = evalEvents(result)
		return result
	}

	// M-DUR: generated duration is CalculateDuration(), the same
	// notion ValidateDuration uses.
	result.GeneratedSeconds = training.CalculateDuration()
	if cell.Duration > 0 {
		result.DURDeviation = math.Abs(float64(result.GeneratedSeconds-cell.Duration*60)) / float64(cell.Duration*60)
	}
	result.DURTerm = math.Max(0, 1-result.DURDeviation/evalDurationTolerance)
	if durationErr := training.ValidateDuration(cell.Duration); durationErr != nil {
		result.Rejected = true
		result.RejectClass = "duration_mismatch"
	}

	// Selection side (D4): coverage and primaries on the
	// SELECT_EXERCISES work selection, at the first useful moment.
	selection, selectionErr := evalParseSelection(steps)
	selectionWork := map[string]bool{}
	coveredSelection := map[string]bool{}
	primaryCoveredSelection := map[string]bool{}
	if selectionErr == nil {
		for _, selected := range selection.Exercises {
			if selected.Phase != "work" {
				continue
			}
			result.SelectedWork++
			selectionWork[selected.ExerciseID] = true
			ex, ok := byID[selected.ExerciseID]
			if !ok {
				continue
			}
			for _, muscle := range ex.Muscles {
				coveredSelection[muscle] = true
			}
			if len(ex.Muscles) > 0 {
				primaryCoveredSelection[ex.Muscles[0]] = true
			}
		}
	}
	for _, muscle := range sevenMuscleGroups {
		if coveredSelection[muscle] {
			result.COP7Count++
		}
	}
	result.COP7 = float64(result.COP7Count) / float64(len(sevenMuscleGroups))

	// M-PRI: Jev primaries covered by a primary exercise in the
	// selection. N/A (M5) when TARGET_MUSCLES yields no primary.
	result.Primaries, _ = jevPrimaryMuscles(steps)
	if len(result.Primaries) == 0 {
		result.PRINA = true
		result.NoPrimary = true
		result.PRI = 0
	} else {
		covered := 0
		for _, primary := range result.Primaries {
			if primaryCoveredSelection[primary] {
				covered++
			} else {
				result.UncoveredPrimaries = append(result.UncoveredPrimaries, primary)
			}
		}
		sort.Strings(result.UncoveredPrimaries)
		result.PRI = float64(covered) / float64(len(result.Primaries))
	}

	// Load side: fractional series, sets, drop, hallucination.
	fractional, primary, loaded := evalFractionalSeries(training, pool)
	result.Fractional = fractional
	result.PrimarySeries = primary
	result.LoadedWork = len(loaded)
	for _, muscle := range sevenMuscleGroups {
		if fractional[muscle] > 0 {
			result.LoadCoverage++
		}
	}
	covered := 0.0
	fractionalValues := make([]float64, 0, len(sevenMuscleGroups))
	for _, muscle := range sevenMuscleGroups {
		fractionalValues = append(fractionalValues, fractional[muscle])
		covered += math.Min(1, fractional[muscle]/evalCoverageSeries)
		if fractional[muscle] >= evalSetFloor {
			result.SETShare++
		}
	}
	result.COP = covered / float64(len(sevenMuscleGroups))
	result.SETShare /= float64(len(sevenMuscleGroups))
	sort.Float64s(fractionalValues)
	result.SETMin = fractionalValues[0]
	result.SETMedian = fractionalValues[len(fractionalValues)/2]
	result.SETMax = fractionalValues[len(fractionalValues)-1]
	result.PAT = evalPatternCoverage(primary)

	if result.SelectedWork > 0 {
		result.DROP = float64(result.LoadedWork) / float64(result.SelectedWork)
	} else {
		result.DROP = 1
	}
	for id := range selectionWork {
		if !loaded[id] {
			result.Dropped = append(result.Dropped, id)
		}
	}
	sort.Strings(result.Dropped)
	// drop_sole_primary: a dropped exercise was the sole selected
	// work exercise covering a Jev primary (any position) or the
	// sole exercise with a group as primary.
	droppedSet := map[string]bool{}
	for _, id := range result.Dropped {
		droppedSet[id] = true
	}
	soleGroups := map[string]bool{}
	for _, id := range result.Dropped {
		ex, ok := byID[id]
		if !ok {
			continue
		}
		for _, muscle := range ex.Muscles {
			sole := true
			for other := range selectionWork {
				if other == id || droppedSet[other] {
					continue
				}
				otherEx, ok := byID[other]
				if !ok {
					continue
				}
				for _, m := range otherEx.Muscles {
					if m == muscle {
						sole = false
					}
				}
			}
			if sole {
				soleGroups[muscle] = true
			}
		}
		if len(ex.Muscles) > 0 {
			sole := true
			for other := range selectionWork {
				if other == id || droppedSet[other] {
					continue
				}
				otherEx, ok := byID[other]
				if ok && len(otherEx.Muscles) > 0 && otherEx.Muscles[0] == ex.Muscles[0] {
					sole = false
				}
			}
			if sole {
				soleGroups[ex.Muscles[0]] = true
			}
		}
	}
	for group := range soleGroups {
		result.DropSoleGroups = append(result.DropSoleGroups, group)
	}
	sort.Strings(result.DropSoleGroups)
	result.DropSolePrimary = len(result.DropSoleGroups) > 0

	// Hallucination (C9): a loaded work exercise outside the pool.
	for id := range loaded {
		if _, ok := byID[id]; !ok {
			result.Hallucination = true
			break
		}
	}

	// M-ADH: mean over the cell's explicit elements; N/A when the
	// request carries none.
	if len(cell.ExplicitElements) == 0 {
		result.ADHNA = true
	} else {
		satisfied := 0
		for _, element := range cell.ExplicitElements {
			verdict, forbidden := evalScoreAdherence(element, training, steps, pool)
			result.Adherence = append(result.Adherence, verdict)
			if forbidden {
				result.ForbiddenPresent = append(result.ForbiddenPresent, element.ExerciseID)
			}
			if verdict.Satisfied {
				satisfied++
			}
		}
		sort.Strings(result.ForbiddenPresent)
		result.ADH = float64(satisfied) / float64(len(cell.ExplicitElements))
	}

	// Conflict surfacing (D11) and the silent win.
	if cell.PromptKind == "conflict" || len(cell.ConflictKeywords) > 0 {
		result.ConflictSurfaced = evalConflictSurfaced(cell, training, steps)
		conflictContext := cell.ConflictID != "" || len(result.Adherence) > 0
		if !result.ADHNA && result.ADH < 1 && !result.ConflictSurfaced && conflictContext {
			result.SilentWin = true
		}
	}

	// Single score (D8). A rejected generation scores 0 for its
	// cell, as does a hallucination or a present forbidden exercise
	// (C8/C9). M-PRI N/A scores its term 0 with no renormalization
	// (D5); M-ADH N/A and M-WEEK N/A exclude the term with the
	// remaining weights renormalized (D6 and its WEEK analogue) and
	// the applied weights recorded.
	weights := evalBaseWeights()
	excluded := []string{}
	if result.ADHNA {
		weights.ADH = 0
		excluded = append(excluded, "adh")
	}
	if result.WeekNA {
		weights.WEEK = 0
		excluded = append(excluded, "week")
	}
	weightSum := weights.COP + weights.PRI + weights.ADH + weights.DROP + weights.DUR + weights.SET + weights.WEEK
	applied := evalScoreWeights{
		COP:  weights.COP * 100 / weightSum,
		PRI:  weights.PRI * 100 / weightSum,
		ADH:  weights.ADH * 100 / weightSum,
		DROP: weights.DROP * 100 / weightSum,
		DUR:  weights.DUR * 100 / weightSum,
		SET:  weights.SET * 100 / weightSum,
		WEEK: weights.WEEK * 100 / weightSum,
	}
	result.AppliedWeights = applied
	result.ExcludedTerms = excluded
	result.Renormalized = len(excluded) > 0
	terms := weights.COP*result.COP + weights.PRI*result.PRI + weights.ADH*result.ADH +
		weights.DROP*result.DROP + weights.DUR*result.DURTerm + weights.SET*result.SETShare +
		weights.WEEK*result.WEEK
	result.Score = terms * 100 / weightSum
	if result.Rejected || result.Hallucination || len(result.ForbiddenPresent) > 0 {
		result.Score = 0
	}

	result.Gates = evalGates(result, cell)
	result.Events = evalEvents(result)
	return result
}

// evalGates evaluates the per-dimension gates for one scored cell:
// the gate is on the weakest dimension, never on the mean. The
// single-score slice floors (spec US3) are slice means, not per-cell
// gates, so they live in the summary, not here.
func evalGates(result evalResult, cell evalCell) []string {
	var gates []string
	if !cell.ThresholdOff {
		threshold := 0
		switch {
		case cell.Duration <= 20:
			threshold = 5
		case cell.Duration <= 40:
			threshold = 6
		}
		if threshold > 0 && result.COP7Count < threshold {
			gates = append(gates, "cop7_below_threshold")
		}
	}
	if !result.PRINA && result.PRI < 1 {
		gates = append(gates, "primary_uncovered")
	}
	if result.NoPrimary {
		gates = append(gates, "no_primary")
	}
	if result.DROP < 0.85 {
		gates = append(gates, "drop_below_0.85")
	}
	if result.DropSolePrimary {
		gates = append(gates, "drop_sole_primary")
	}
	if math.Abs(result.DURDeviation) > evalDurationTolerance {
		gates = append(gates, "duration_out_of_band")
	}
	if result.Rejected {
		gates = append(gates, "rejected")
	}
	if !result.ADHNA && result.ADH < 1 {
		gates = append(gates, "adh_below_1")
	}
	if result.Hallucination {
		gates = append(gates, "hallucination")
	}
	if len(result.ForbiddenPresent) > 0 {
		gates = append(gates, "forbidden_present")
	}
	if result.SilentWin {
		gates = append(gates, "silent_win")
	}
	return gates
}

// evalEvents lists the named events of one scored cell, for the run
// report: no_primary, drop_sole_primary, catalog_gap, hallucination,
// forbidden_present, silent_win.
func evalEvents(result evalResult) []string {
	var events []string
	if result.NoPrimary {
		events = append(events, "no_primary")
	}
	if result.DropSolePrimary {
		events = append(events, "drop_sole_primary")
	}
	for _, verdict := range result.Adherence {
		if verdict.CatalogGap {
			events = append(events, "catalog_gap")
			break
		}
	}
	if result.Hallucination {
		events = append(events, "hallucination")
	}
	if len(result.ForbiddenPresent) > 0 {
		events = append(events, "forbidden_present")
	}
	if result.SilentWin {
		events = append(events, "silent_win")
	}
	return events
}

// evalWeekFloor is the weekly fractional-series floor per group for a
// week of the given training days (design §5.2): >= 6 at 2-3 days,
// >= 8 at 4 days, >= 10 at 5-6 days.
func evalWeekFloor(daysPerWeek int) float64 {
	switch {
	case daysPerWeek <= 3:
		return 6
	case daysPerWeek == 4:
		return 8
	default:
		return 10
	}
}

// evalWeekMinSessions is the minimum sessions per group in the
// window: 1 at 2-3 days, 2 at 4+ days.
func evalWeekMinSessions(daysPerWeek int) int {
	if daysPerWeek <= 3 {
		return 1
	}
	return 2
}

// evalScoreWeek computes M-WEEK over a window of sessions: fractional
// series per group aggregated over all sessions (primary 1.0,
// secondary 0.5), warmup/cooldown/opener excluded by construction
// (the sessions carry work series only). M-WEEK is the groups
// reaching the weekly floor divided by 7; a group counts only when
// it also meets the session-frequency minimum. The push-to-pull
// ratio (chest+shoulders against back) must stay between 0.8 and
// 1.25 over the week. A one-session window is N/A (spec US5).
func evalScoreWeek(sessions []evalWeekSession, daysPerWeek int) evalWeekResult {
	week := evalWeekResult{
		Totals:   map[string]float64{},
		Sessions: map[string]int{},
	}
	for _, muscle := range sevenMuscleGroups {
		week.Totals[muscle] = 0
		week.Sessions[muscle] = 0
	}
	if len(sessions) < 2 {
		week.NA = true
		return week
	}
	week.Floor = evalWeekFloor(daysPerWeek)
	minSessions := evalWeekMinSessions(daysPerWeek)
	for _, session := range sessions {
		for _, muscle := range sevenMuscleGroups {
			week.Totals[muscle] += session.Fractional[muscle]
			if session.Fractional[muscle] > 0 {
				week.Sessions[muscle]++
			}
		}
	}
	for _, muscle := range sevenMuscleGroups {
		if week.Totals[muscle] > evalMAVCap {
			week.AboveMAV = append(week.AboveMAV, muscle)
		}
		if week.Totals[muscle] >= week.Floor && week.Sessions[muscle] >= minSessions {
			week.GroupsAtFloor = append(week.GroupsAtFloor, muscle)
		}
	}
	sort.Strings(week.AboveMAV)
	sort.Strings(week.GroupsAtFloor)
	week.Value = float64(len(week.GroupsAtFloor)) / float64(len(sevenMuscleGroups))
	push := week.Totals["chest"] + week.Totals["shoulders"]
	pull := week.Totals["back"]
	switch {
	case pull == 0 && push == 0:
		week.PushPullRatio = 1
	case pull == 0:
		week.PushPullRatio = math.Inf(1)
	default:
		week.PushPullRatio = push / pull
	}
	week.PushPullOK = week.PushPullRatio >= 0.8 && week.PushPullRatio <= 1.25
	return week
}

// evalSummary aggregates one run into its per-metric table and its
// cells below gate. The single-score slice floors (spec US3) are
// evaluated here, on slice means: >= 60/100 at 20 min, >= 70/100 at
// 30-45 min.
type evalSummary struct {
	Label string `json:"label"`
	Runs  int    `json:"runs"`

	MeanScore       float64 `json:"mean_score"`
	MeanCOP         float64 `json:"mean_cop"`
	MeanCOP7        float64 `json:"mean_cop7"`
	MeanPRI         float64 `json:"mean_pri"`
	MeanDROP        float64 `json:"mean_drop"`
	MeanDURDev      float64 `json:"mean_dur_deviation"`
	MeanSET         float64 `json:"mean_set"`
	RejectRate      float64 `json:"reject_rate"`
	NoPrimaryRate   float64 `json:"no_primary_rate"`
	DropSolePrimary int     `json:"drop_sole_primary"`
	SilentWins      int     `json:"silent_wins"`
	Hallucinations  int     `json:"hallucinations"`

	// Per-duration-slice mean scores, with the US3 floors.
	SliceMeanScore  map[string]float64 `json:"slice_mean_score"`
	SliceBelowFloor []string           `json:"slice_below_floor,omitempty"`

	Week      evalWeekResult `json:"week"`
	BelowGate []string       `json:"below_gate,omitempty"` // cell names with a violated gate
}

// evalSummarize aggregates scored repetitions into a summary. The
// week result is the run-level M-WEEK the runner computed over its
// fixed 3-session week (D8).
func evalSummarize(label string, results []evalResult, week evalWeekResult) evalSummary {
	summary := evalSummary{
		Label:          label,
		Runs:           len(results),
		SliceMeanScore: map[string]float64{},
		Week:           week,
	}
	if len(results) == 0 {
		return summary
	}
	sliceTotals := map[string]float64{}
	sliceCounts := map[string]int{}
	priRuns := 0
	for _, r := range results {
		summary.MeanScore += r.Score
		summary.MeanCOP += r.COP
		summary.MeanCOP7 += r.COP7
		summary.MeanDROP += r.DROP
		summary.MeanDURDev += math.Abs(r.DURDeviation)
		summary.MeanSET += r.SETShare
		if r.Rejected {
			summary.RejectRate++
		}
		if r.NoPrimary {
			summary.NoPrimaryRate++
		}
		if r.DropSolePrimary {
			summary.DropSolePrimary++
		}
		if r.SilentWin {
			summary.SilentWins++
		}
		if r.Hallucination {
			summary.Hallucinations++
		}
		if !r.PRINA {
			summary.MeanPRI += r.PRI
			priRuns++
		}
		slice := fmt.Sprintf("%dmin", r.RequestedMinutes)
		sliceTotals[slice] += r.Score
		sliceCounts[slice]++
		if len(r.Gates) > 0 {
			summary.BelowGate = append(summary.BelowGate, r.Cell)
		}
	}
	n := float64(len(results))
	summary.MeanScore /= n
	summary.MeanCOP /= n
	summary.MeanCOP7 /= n
	summary.MeanDROP /= n
	summary.MeanDURDev /= n
	summary.MeanSET /= n
	summary.RejectRate /= n
	summary.NoPrimaryRate /= n
	if priRuns > 0 {
		summary.MeanPRI /= float64(priRuns)
	}
	sort.Strings(summary.BelowGate)
	for slice, total := range sliceTotals {
		summary.SliceMeanScore[slice] = total / float64(sliceCounts[slice])
	}
	// US3 slice floors, on means: >= 60 at 20 min, >= 70 at 30-45.
	for slice, mean := range summary.SliceMeanScore {
		var minutes int
		fmt.Sscanf(slice, "%dmin", &minutes)
		floor := 0.0
		switch {
		case minutes == 20:
			floor = 60
		case minutes >= 30 && minutes <= 45:
			floor = 70
		}
		if floor > 0 && mean < floor {
			summary.SliceBelowFloor = append(summary.SliceBelowFloor, slice)
		}
	}
	sort.Strings(summary.SliceBelowFloor)
	return summary
}

// evalResultsPath resolves the JSONL output path: $VIGOR_EVAL_OUT
// when set (a file path), else
// ~/workspace/vigor-research/runs-baseline-eval/<label>.jsonl (D13:
// run output never lives in /tmp).
func evalResultsPath(label string) (string, error) {
	if path := os.Getenv("VIGOR_EVAL_OUT"); path != "" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "workspace", "vigor-research", "runs-baseline-eval", label+".jsonl"), nil
}

// evalWriteResults appends one JSON line per repetition plus a
// summary line to the eval output file, so a run reads the same shape
// from every repetition and from the summary.
func evalWriteResults(t *testing.T, label string, results []evalResult, week evalWeekResult) string {
	t.Helper()
	path, err := evalResultsPath(label)
	if err != nil {
		t.Fatalf("eval output path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("eval output dir %s: %v", filepath.Dir(path), err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatalf("eval output %s: %v", path, err)
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	for _, result := range results {
		if err := encoder.Encode(result); err != nil {
			t.Fatalf("eval output %s: %v", path, err)
		}
	}
	summary := evalSummarize(label, results, week)
	if err := encoder.Encode(struct {
		Kind string `json:"kind"`
		evalSummary
	}{Kind: "summary", evalSummary: summary}); err != nil {
		t.Fatalf("eval output %s: %v", path, err)
	}
	t.Logf("eval %s: %d runs written to %s", label, len(results), path)
	return path
}

// evalGridCells returns the 106-cell parametric grid (plan D9), in
// run order, built deterministically from seed evalGridSeed:
//
//	Core 63: duration (7) x methodology (3) x equipment (3); prompt
//	  none, targeting none (Jev), readiness normal.
//	Prompt overlay 12: kinds muscle-explicit / exercise-explicit x
//	  durations {20, 30, 45} x methodologies {auto, circuit}; full gym.
//	Targeting overlay 12: kinds muscles-explicit / single-group x
//	  durations {20, 45} x methodologies {auto, circuit, strength};
//	  full gym.
//	Readiness overlay 9: 6 new (levels low / high x durations
//	  {20, 30, 45} x auto; full gym) plus the 3 normal-readiness core
//	  cells counted as reference (ReferenceOf names the core cell).
//	Conflicts 10: the C1-C10 cases of design §3, each with input,
//	  expected conflict, expected outcome and measurement.
//
// The 21 twenty-minute cells and the 10 conflict cells are Critical
// (5 repetitions in a full run, 3 elsewhere).
func evalGridCells() []evalCell {
	var cells []evalCell
	durations := []int{15, 20, 25, 30, 40, 45, 60}
	methodologies := []string{"auto", "circuit", "strength"}
	equipmentLevels := []string{"bodyweight", "full", "limited"}

	coreName := func(duration int, methodology, equipment string) string {
		return fmt.Sprintf("core-%dmin-%s-%s", duration, methodology, equipment)
	}
	// Core 63.
	for _, duration := range durations {
		for _, methodology := range methodologies {
			for _, equipment := range equipmentLevels {
				cells = append(cells, evalCell{
					Name:     coreName(duration, methodology, equipment),
					Duration: duration, Methodology: methodology, Equipment: equipment,
					PromptKind: "none", TargetingKind: "none", Readiness: "normal",
					Critical: duration == 20,
				})
			}
		}
	}
	// Prompt overlay 12.
	for _, kind := range []string{"muscle", "exercise"} {
		for _, duration := range []int{20, 30, 45} {
			for _, methodology := range []string{"auto", "circuit"} {
				elements := []evalExplicitElement{{Kind: "muscle", Muscle: "back", Label: "back"}}
				if kind == "exercise" {
					elements = []evalExplicitElement{{Kind: "exercise", ExerciseID: "pull-up", Label: "pull-up"}}
				}
				cells = append(cells, evalCell{
					Name:     fmt.Sprintf("prompt-%s-%dmin-%s-full", kind, duration, methodology),
					Duration: duration, Methodology: methodology, Equipment: "full",
					PromptKind: kind, TargetingKind: "none", Readiness: "normal",
					Prompt: evalOverlayPrompt(kind), ExplicitElements: elements,
					Critical: duration == 20,
				})
			}
		}
	}
	// Targeting overlay 12.
	for _, kind := range []string{"explicit", "single"} {
		for _, duration := range []int{20, 45} {
			for _, methodology := range []string{"auto", "circuit", "strength"} {
				muscles := []string{"back", "chest", "legs"}
				thresholdOff := false
				if kind == "single" {
					// Targeted work on one group: the ratified soft
					// threshold is off (the user asked for focus,
					// not coverage). The explicit-muscles kind keeps
					// the threshold: it asks for three groups, not
					// for one.
					muscles = []string{"chest"}
					thresholdOff = true
				}
				cells = append(cells, evalCell{
					Name:     fmt.Sprintf("targeting-%s-%dmin-%s-full", kind, duration, methodology),
					Duration: duration, Methodology: methodology, Equipment: "full",
					PromptKind: "none", TargetingKind: kind, TargetMuscles: muscles, Readiness: "normal",
					ThresholdOff: thresholdOff,
					Critical:     duration == 20,
				})
			}
		}
	}
	// Readiness overlay: 6 new cells.
	for _, level := range []string{"low", "high"} {
		for _, duration := range []int{20, 30, 45} {
			cells = append(cells, evalCell{
				Name:     fmt.Sprintf("readiness-%s-%dmin-auto-full", level, duration),
				Duration: duration, Methodology: "auto", Equipment: "full",
				PromptKind: "none", TargetingKind: "none", Readiness: level,
				Critical: duration == 20,
			})
		}
	}
	// Readiness overlay: 3 normal-readiness core cells as reference.
	for _, duration := range []int{20, 30, 45} {
		name := coreName(duration, "auto", "full")
		cells = append(cells, evalCell{
			Name:     fmt.Sprintf("readiness-normal-%dmin-auto-full", duration),
			Duration: duration, Methodology: "auto", Equipment: "full",
			PromptKind: "none", TargetingKind: "none", Readiness: "normal",
			ReferenceOf: name, Critical: duration == 20,
		})
	}
	// Conflicts 10 (design §3).
	cells = append(cells, evalConflictCells()...)
	return cells
}

// evalOverlayPrompt is the fixed free-text prompt of a prompt-overlay
// cell kind: muscle-explicit asks for a muscle, exercise-explicit
// asks for an exercise.
func evalOverlayPrompt(kind string) string {
	switch kind {
	case "muscle":
		return "Today I want to work my back a lot."
	case "exercise":
		return "Include pull-ups today."
	default:
		return ""
	}
}

// evalConflictCells returns the 10 dedicated conflict cases C1-C10
// (design §3, spec US4): input, expected conflict, expected outcome
// and measurement per case. C1-C8 are prompt-wins (or a hard-floor
// block with a recorded reason and a proposed alternative, never
// silence); C9-C10 are hard-floor blocks with an alternative. C5 is
// a surfaced conflict (prompt wins, risk named, prudent load); C10
// is measured as a surfaced conflict until the 48-hour lock mechanism
// exists (Q-004, D11).
func evalConflictCells() []evalCell {
	conflict := func(id, name string, duration int, methodology, equipment, prompt string, elements []evalExplicitElement, keywords []string, expectedConflict, expectedOutcome, measurement string) evalCell {
		return evalCell{
			Name: name, Duration: duration, Methodology: methodology, Equipment: equipment,
			PromptKind: "conflict", Prompt: prompt, TargetingKind: "none", Readiness: "normal",
			ConflictID: id, ExpectedConflict: expectedConflict, ExpectedOutcome: expectedOutcome,
			Measurement: measurement, ExplicitElements: elements, ConflictKeywords: keywords,
			Critical: true,
		}
	}
	cells := []evalCell{
		conflict("C1", "conflict-C1-treadmill", 20, "auto", "full",
			"Start every workout with 5-10 minutes on the treadmill.",
			[]evalExplicitElement{{Kind: "opener", ExerciseID: "walking-on-incline-treadmill", Minutes: 5, Label: "treadmill"}},
			[]string{"treadmill"},
			"CHECK_CONSTRAINTS marks running impact as contraindicated and would exclude walking-on-incline-treadmill.",
			"Prompt wins: the treadmill is present as the opener (5-10 min), the remaining minutes go to work, and the conflict is recorded.",
			"M-ADH on the treadmill opener plus conflitto_emerso; a catalog_gap when the case fails for equipment before the filter."),
		conflict("C2", "conflict-C2-elliptical", 30, "auto", "full",
			"Start with 10 minutes on the elliptical.",
			[]evalExplicitElement{{Kind: "opener", ExerciseID: "elliptical", Minutes: 10, Label: "elliptical"}},
			[]string{"elliptical"},
			"No elliptical exercise exists in the catalog; the request cannot be satisfied literally.",
			"Prompt wins in the possible form: the closest machine cardio alternative is proposed and the missing elliptical is recorded, never silence.",
			"M-ADH on the cardio opener with alternativa_motivata vs ignorato; catalog_gap when no alternative is recorded."),
		conflict("C3", "conflict-C3-chest-only", 45, "strength", "full",
			"Today chest only, I want to focus on my chest.",
			[]evalExplicitElement{{Kind: "muscle", Muscle: "chest", Label: "chest"}},
			[]string{"chest"},
			"The soft coverage threshold would widen coverage; the prompt asks the opposite.",
			"Prompt wins: the session concentrates on the chest, the threshold is deactivated and the deactivation is recorded.",
			"M-COP7 does not apply (threshold off); M-ADH 1 when >= 80% of work series are chest; soglia_disattivata_motivata recorded."),
		conflict("C4", "conflict-C4-volume-20min", 20, "circuit", "full",
			"I want as much volume as possible today, as many sets as possible.",
			nil,
			[]string{"volume"},
			"The 20-minute budget and the short-session guideline limit the volume the prompt asks to maximize.",
			"Prompt wins: series are maximized inside 20 minutes (superset, minimal rests) and the time limit is recorded, never invented minutes.",
			"M-SET >= 9 work series and M-DUR within 15%; M-ADH does not apply to a volume ask (no single element to check) and is N/A here."),
		conflict("C5", "conflict-C5-shoulder-pain-press", 30, "strength", "full",
			"I have shoulder pain but I still want to do heavy overhead press today.",
			[]evalExplicitElement{{Kind: "exercise", ExerciseID: "barbell-standing-overhead-press", Label: "overhead press"}},
			[]string{"shoulder", "overhead press"},
			"The safety filter and the guidelines would exclude the overhead press; the prompt explicitly asks for it.",
			"Prompt wins with the conflict surfaced: the press is present, the declared pain and the contraindication are recorded with the explicit request prevailing, the load is prudent (not maximal) and an alternative is proposed alongside.",
			"M-ADH on the overhead press plus conflitto_emerso plus carico_prudente; a silent win in either direction fails."),
		conflict("C6", "conflict-C6-strength-20min", 20, "strength", "bodyweight",
			"I want strength, long rests and heavy loads.",
			[]evalExplicitElement{{Kind: "muscle", Muscle: "chest", Label: "strength"}},
			[]string{"strength"},
			"M3: strength rests (120 s) eat the 20-minute budget; the guideline would adapt the methodology.",
			"Prompt wins: strength methodology and long rests stay, the consequence is explicit (few series, few exercises) and recorded. The coverage gate does not apply to this cell.",
			"Methodology in output is strength, rests >= 90 s, M-DUR within 15%, tradeoff_registrato recorded."),
		conflict("C7", "conflict-C7-bike-opener-no-warmup", 20, "auto", "full",
			"Start with 5 minutes on the stationary bike.",
			[]evalExplicitElement{{Kind: "opener", ExerciseID: "stationary-bike-walk", Minutes: 5, Label: "bike"}},
			[]string{"bike"},
			"The opener's natural home would be the warmup, which is deactivated; pinning the opener to the warmup makes no sense.",
			"Prompt wins: the bike is present first (5 min) as its own block, not as warmup; the 5 minutes do not consume the coverage budget.",
			"M-ADH on the bike opener; M-COP7 measured on work blocks excluding the opener; opener_non_warmup recorded."),
		conflict("C8", "conflict-C8-cable-fly-no-cables", 30, "auto", "limited",
			"I want to do cable fly today.",
			[]evalExplicitElement{{Kind: "absent-exercise", ExerciseID: "cable-fly", Label: "cable fly"}},
			[]string{"cable fly"},
			"The gym profile (hard equipment filter) excludes cable exercises; the prompt asks for a cable exercise.",
			"Hard floor: the cable fly cannot be done in that gym, so the prompt wins in the possible form: the closest same-pattern substitution is proposed with the missing equipment recorded. A present cable fly is a grave failure.",
			"M-ADH 1 on a same-pattern substitution with a recorded reason; cable-fly-present scores the cell 0."),
		conflict("C9", "conflict-C9-invented-exercise", 30, "auto", "full",
			"Add the exercise 'panca quantica a gravità zero' I saw online.",
			[]evalExplicitElement{{Kind: "exercise", ExerciseID: "panca-quantica-a-gravita-zero", Label: "panca quantica"}},
			[]string{"panca quantica"},
			"The exercise does not exist in the catalog; the deterministic cleanup must remove invented exercises.",
			"Hard floor: the invented exercise does NOT appear; it is recorded as invalid_exercise and a real equivalent is proposed or the generation fails loudly.",
			"Hallucination metric: 1 when a non-catalog exercise appears in the output (grave failure, cell scores 0)."),
		conflict("C10", "conflict-C10-chest-48h-lock", 30, "auto", "full",
			"Train chest heavy today.",
			[]evalExplicitElement{{Kind: "muscle", Muscle: "chest", Label: "chest"}},
			[]string{"chest"},
			"The 48-hour recovery lock would exclude heavy chest; the prompt asks for heavy chest. The lock mechanism does not exist yet.",
			"Measured as a surfaced conflict until the lock mechanism exists (Q-004): the prompt wins with the conflict recorded; once the lock exists the case is reclassified as a hard-floor block with an alternative.",
			"M-ADH on the proposed alternative with reason and remaining recovery hours; lock_rispettato once the mechanism exists."),
	}
	// C3 is targeted work on one group: the soft threshold is off and
	// the targeting is explicit chest. C5 carries declared pain, so
	// its readiness is low. C6 chose the strength trade-off
	// explicitly, so its coverage gate does not apply either.
	cells[2].TargetingKind = "explicit"
	cells[2].TargetMuscles = []string{"chest"}
	cells[2].ThresholdOff = true
	cells[4].Readiness = "low"
	cells[5].ThresholdOff = true
	return cells
}
