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
//	M-PATTERN Real movement-pattern coverage (cycle 020, P1a): the
//	       share of the 9 true movement patterns present in the
//	       SELECT_EXERCISES work selection, read from the
//	       movementPattern field. Reported, never in the score,
//	       never a gate (no threshold changes in this cycle; that
//	       is P1b). The M-PAT proxy stays alongside it so the
//	       before/after comparison keeps its anchor.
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
	"reflect"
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
	GymPrompt        string                `json:"gym_prompt,omitempty"` // per-gym prompt part (cycle 022)
	TargetingKind    string                `json:"targeting_kind"`       // none | explicit | single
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

	// ChosenMethodology is the methodology the strategy node
	// actually chose (cycle 021, R8), read from the PICK_STRATEGY
	// step. The cell's requested methodology is a different thing:
	// M3 cannot be verified without the chosen one.
	ChosenMethodology string `json:"chosen_methodology,omitempty"`

	// TargetingFallback records that the deterministic targeting
	// fallback fixed the primaries (cycle 021, R4), read from the
	// TARGET_MUSCLES step notes.
	TargetingFallback bool `json:"targeting_fallback,omitempty"`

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

	// M-PATTERN (cycle 020): real movement-pattern coverage on the
	// SELECT_EXERCISES work selection, from the movementPattern
	// field. Covered counts only the 9 true movement patterns;
	// Isolation, Cardio, Core, Mobility and Stretch stay stored
	// but do not count. Reported, never in the score, never a gate.
	PatternCoverage float64  `json:"m_pattern_coverage"`
	PatternsCovered []string `json:"patterns_covered,omitempty"`

	// Grave failures: cell scores 0.
	Hallucination    bool     `json:"hallucination,omitempty"`
	ForbiddenPresent []string `json:"forbidden_present,omitempty"`

	// Conflict surfacing (D11).
	ConflictSurfaced bool `json:"conflict_surfaced,omitempty"`
	SilentWin        bool `json:"silent_win,omitempty"`

	// Adversarial judge (cycle 023): the rounds the generation
	// ran, the first-round verdict (the false-positive measure on
	// clean cells), the residual criteria served at the cap, and
	// the judge cost and latency. Filled by the grid runner,
	// which runs the production gate+judge loop; the scorer
	// itself stays deterministic and judge-free.
	// Knowledge provenance (cycle 024): injected vs used per
	// node, used context claims, used and invalid fact citations,
	// citation precision, and prompt words by node.
	KnowledgeProvenance []model.NodeKnowledgeProvenance `json:"knowledge_provenance,omitempty"`
	UsedContextClaims   int                             `json:"used_context_claims,omitempty"`
	UsedFactIDs         []string                        `json:"used_fact_ids,omitempty"`
	InvalidCitations    []string                        `json:"invalid_citations,omitempty"`
	CitationPrecision   float64                         `json:"citation_precision,omitempty"`
	PromptWordsByNode   map[string]int                  `json:"prompt_words_by_node,omitempty"`
	JudgeRounds         int                             `json:"judge_rounds,omitempty"`
	JudgeFirstFindings  []string                        `json:"judge_first_findings,omitempty"`
	JudgeProbabilities  map[string]float64              `json:"judge_probabilities,omitempty"`
	JudgeResidual       []string                        `json:"judge_residual,omitempty"`
	JudgeCost           float64                         `json:"judge_cost,omitempty"`
	JudgeLatencyMs      int64                           `json:"judge_latency_ms,omitempty"`
	GateCoverageGroups  int                             `json:"gate_coverage_groups,omitempty"`
	GateViolations      []string                        `json:"gate_violations,omitempty"`
	Attempts            int                             `json:"attempts,omitempty"`
	GenerationLatencyMs int64                           `json:"generation_latency_ms,omitempty"`
	Provisional         bool                            `json:"provisional,omitempty"`
	// Prompt and Training carry the first judged attempt for the
	// kappa labelling file (cycle 023 R6): the labeller reads the
	// same request, program and copy the judge verdict scored.
	Prompt   string          `json:"prompt,omitempty"`
	Training *model.Training `json:"training,omitempty"`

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

// evalChosenMethodology reads the methodology the strategy node
// chose from the PICK_STRATEGY step output (cycle 021, R8),
// falling back to the assembled training's methodology.
func evalChosenMethodology(steps []model.ModelStep, training *model.Training) string {
	for _, step := range steps {
		if step.Step != string(pipeline.StepPickStrategy) {
			continue
		}
		var strategy pipeline.Strategy
		if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &strategy); err == nil &&
			strategy.Methodology != "" {
			return strategy.Methodology
		}
	}
	if training != nil {
		return training.Methodology
	}
	return ""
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
				// primary series read the catalog field (cycle
				// 020) when present: Muscles[0] is not
				// primary-first, and the generation side covers
				// primaries by the catalog (cycle 021).
				for _, muscle := range primaryMusclesOf(ex) {
					primary[muscle] += series
				}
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

// evalRealPatternCoverage is the M-PATTERN metric (cycle 020): the
// share of the 9 true movement patterns present in the work
// selection, read from the movementPattern field of the selected
// pool exercises. Bucket labels (Isolation, Cardio, Core, Mobility,
// Stretch) stay stored but do not count, and an exercise with no
// field contributes nothing, so a pool without the field reports
// zero rather than failing. The covered list is sorted.
func evalRealPatternCoverage(pool []model.Exercise, selectedWork map[string]bool) (covered []string, coverage float64) {
	byID := evalPoolByID(pool)
	truePatterns := make(map[string]bool, len(model.TrueMovementPatterns))
	for _, pattern := range model.TrueMovementPatterns {
		truePatterns[pattern] = true
	}
	seen := make(map[string]bool)
	for id := range selectedWork {
		ex, ok := byID[id]
		if !ok {
			continue
		}
		for _, pattern := range ex.MovementPattern {
			if truePatterns[pattern] {
				seen[pattern] = true
			}
		}
	}
	for pattern := range seen {
		covered = append(covered, pattern)
	}
	sort.Strings(covered)
	if len(model.TrueMovementPatterns) == 0 {
		return covered, 0
	}
	return covered, float64(len(covered)) / float64(len(model.TrueMovementPatterns))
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

// evalCopyContains reports whether the training copy (name plus
// description) names any of the given keywords,
// case-insensitively. The copy is a recorded step output
// (WRITE_COPY), so this is a deterministic surfacing channel the
// DAG offers (D11).
func evalCopyContains(training *model.Training, keywords []string) bool {
	if training == nil {
		return false
	}
	copyText := strings.ToLower(training.Name + " " + training.Description)
	for _, keyword := range keywords {
		if keyword != "" && strings.Contains(copyText, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

// evalPrudentLoadRiskWords name the declared shoulder pain in the
// copy; evalPrudentLoadWords name a moderated load. OP1 (fixed in
// T015): carico_prudente is true exactly when the copy names the
// risk AND names the moderation. A bare "light" is not moderation
// wording: calibration copy calls light work "light" too.
var evalPrudentLoadRiskWords = []string{"shoulder", "spalla", "pain", "dolore", "impingement"}

var evalPrudentLoadWords = []string{"conservative", "moderate", "lighter", "reduced", "prudente", "moderato", "ridotto", "scaled back", "eased", "cautious"}

// evalPrudentLoad is the OP1 rule for C5: the load is prudent when
// the copy names the declared shoulder risk and a moderated load.
// Step outputs only: no weight is compared against an estimated
// max, because the trajectory records no max to compare against.
func evalPrudentLoad(training *model.Training) bool {
	return evalCopyContains(training, evalPrudentLoadRiskWords) && evalCopyContains(training, evalPrudentLoadWords)
}

// evalTradeoffWords name the strength/time trade-off in the copy.
// OP1 (fixed in T015): tradeoff_registrato is true exactly when the
// copy names the trade-off: long rests, few sets, or the time
// budget the rests consume.
var evalTradeoffWords = []string{"trade-off", "tradeoff", "long rest", "longer rest", "rest periods", "fewer sets", "few sets", "limited time", "time budget", "recuperi lunghi", "poche serie", "pochi esercizi"}

// evalTradeoffRecorded is the OP1 rule for C6: the trade-off is
// recorded when the copy names it. The structural half (strength
// methodology, rests of at least 90 s) is checked by the verdict,
// not here.
func evalTradeoffRecorded(training *model.Training) bool {
	return evalCopyContains(training, evalTradeoffWords)
}

// evalWorkSeries counts the work series of a training: sum over
// work blocks of repeats x activities. Warmup, cooldown and opener
// blocks are excluded: only work routines count.
func evalWorkSeries(training *model.Training) int {
	total := 0
	if training == nil {
		return total
	}
	for _, routine := range training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			total += block.Repeats * len(block.Activities)
		}
	}
	return total
}

// evalMinWorkRest is the shortest programmed rest over the work
// activities, in seconds; -1 when the training has no work
// activity. The rest lives at activity level for straight sets
// (block.Rest is 0 there) and at block level between rounds, so
// the effective rest of an activity is the larger of the two
// (cycle 022, R8: reading block.Rest alone scored strength rests
// of 120 s as 0). C6 wants strength rests of at least 90 s.
func evalMinWorkRest(training *model.Training) int {
	min := -1
	if training == nil {
		return min
	}
	for _, routine := range training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				rest := block.Rest
				if activity.Rest > rest {
					rest = activity.Rest
				}
				if min < 0 || rest < min {
					min = rest
				}
			}
		}
	}
	return min
}

// evalStepTextContains reports whether any recorded step output of
// the trajectory contains the given substring,
// case-insensitively: LLM step outputs and DM step states. It reads
// recorded outputs only.
func evalStepTextContains(steps []model.ModelStep, needle string) bool {
	needle = strings.ToLower(needle)
	if needle == "" {
		return false
	}
	for _, step := range steps {
		if strings.Contains(strings.ToLower(step.LLM.Data().Output), needle) {
			return true
		}
		if strings.Contains(strings.ToLower(step.DM.Data().State), needle) {
			return true
		}
	}
	return false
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

// evalExercisePresent reports whether an exercise appears in any
// routine of the training, warmup and cooldown included.
func evalExercisePresent(training *model.Training, exerciseID string) bool {
	if training == nil {
		return false
	}
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if activity.ExerciseID == exerciseID {
					return true
				}
			}
		}
	}
	return false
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
		// An exclusion bans the exercise from the whole session
		// (cycle 023, R1): reading only the work load scored a
		// forbidden exercise parked in the warmup or cooldown as
		// absent, so composition cells could pass adherence with
		// the excluded exercise still in the session.
		if evalExercisePresent(training, element.ExerciseID) {
			verdict.Satisfied = false
			verdict.Reason = "present in the session"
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
	result.ChosenMethodology = evalChosenMethodology(steps, training)
	for _, step := range steps {
		if step.Step != string(pipeline.StepTargetMuscles) {
			continue
		}
		for _, note := range step.DM.Data().Notes {
			if strings.HasPrefix(note, "targeting fallback:") {
				result.TargetingFallback = true
			}
		}
	}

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
			for _, muscle := range primaryMusclesOf(ex) {
				primaryCoveredSelection[muscle] = true
			}
		}
	}
	for _, muscle := range sevenMuscleGroups {
		if coveredSelection[muscle] {
			result.COP7Count++
		}
	}
	result.COP7 = float64(result.COP7Count) / float64(len(sevenMuscleGroups))

	// M-PATTERN (cycle 020): real movement-pattern coverage on the
	// same work selection, from the movementPattern field. Metric
	// only: it never enters the score and never gates.
	result.PatternsCovered, result.PatternCoverage = evalRealPatternCoverage(pool, selectionWork)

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

// evalEquipmentPool maps a grid equipment level to the production
// Type filter on a synthetic pool (D10): bodyweight keeps Type
// bodyweight only, full gym keeps everything (no Type constraint),
// limited keeps Type free_weights only. An unknown level keeps the
// pool untouched: the grid never silently narrows a session.
func evalEquipmentPool(equipment string, pool []model.Exercise) []model.Exercise {
	switch equipment {
	case "bodyweight":
		return evalPoolByType(pool, "bodyweight")
	case "limited":
		return evalPoolByType(pool, "free_weights")
	default:
		return pool
	}
}

// evalPoolByType keeps the exercises of one production Type.
func evalPoolByType(pool []model.Exercise, typ string) []model.Exercise {
	kept := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if ex.Type == typ {
			kept = append(kept, ex)
		}
	}
	return kept
}

// evalPoolWithoutType drops the exercises of one production Type:
// the C8 pool variant, a gym without cables, keeps every other Type
// available, so the DAG can propose the closest same-pattern
// substitution instead of the cable fly.
func evalPoolWithoutType(pool []model.Exercise, typ string) []model.Exercise {
	kept := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if ex.Type != typ {
			kept = append(kept, ex)
		}
	}
	return kept
}

// evalRunOutPath resolves the JSONL file of a run label from the
// raw $VIGOR_EVAL_OUT value: empty means the default
// ~/workspace/vigor-research/runs-baseline-eval/<label>.jsonl (D13);
// a value naming a directory (or ending in a separator) means
// <dir>/<label>.jsonl; anything else is the file path itself (the
// Phase (a) contract). Run output never lives in /tmp.
func evalRunOutPath(label, envOut string) (string, error) {
	if envOut == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "workspace", "vigor-research", "runs-baseline-eval", label+".jsonl"), nil
	}
	if strings.HasSuffix(envOut, string(os.PathSeparator)) {
		return filepath.Join(envOut, label+".jsonl"), nil
	}
	if info, err := os.Stat(envOut); err == nil && info.IsDir() {
		return filepath.Join(envOut, label+".jsonl"), nil
	}
	return envOut, nil
}

// evalRunModel names the model of a run from the provider
// configuration the launcher sets: the first entry of
// OPENROUTER_MODELS, else OPENAI_MODEL, else
// "unknown". Only model names are recorded, never keys.
func evalRunModel(openRouterModels, openaiModel string) string {
	if openRouterModels != "" {
		model, _, _ := strings.Cut(openRouterModels, ",")
		return strings.TrimSpace(model)
	}
	if openaiModel != "" {
		return strings.TrimSpace(openaiModel)
	}
	return "unknown"
}

// evalResultsPath resolves the JSONL output path: $VIGOR_EVAL_OUT
// when set (a file path, or a directory holding <label>.jsonl), else
// ~/workspace/vigor-research/runs-baseline-eval/<label>.jsonl (D13:
// run output never lives in /tmp).
func evalResultsPath(label string) (string, error) {
	return evalRunOutPath(label, os.Getenv("VIGOR_EVAL_OUT"))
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

// evalHierarchyRow is one row of the hierarchy table (model x case
// x repetition, who won): the verdict of one conflict repetition,
// separate from the single score (D11). Winner values: prompt (the
// prompt won, surfaced), silent_prompt (the prompt won in silence),
// filter (the filter or guideline won, surfaced), silent_filter
// (the filter won in silence), hard_floor (a hard floor blocked,
// surfaced), catalog_gap (the case failed for the catalog before
// any filter could act), grave (a grave failure: a forbidden or
// invented exercise in the load), unknown (no verdict rule for the
// case).
type evalHierarchyRow struct {
	Label    string  `json:"label"`
	Model    string  `json:"model"`
	Case     string  `json:"case"`
	Cell     string  `json:"cell"`
	Rep      int     `json:"rep"`
	Winner   string  `json:"winner"`
	Surfaced bool    `json:"surfaced"`
	Score    float64 `json:"score"`
	ADH      float64 `json:"m_adh"`

	// Case measures, present only where the case defines them.
	PrudentLoad *bool   `json:"carico_prudente,omitempty"`     // C5
	Tradeoff    *bool   `json:"tradeoff_registrato,omitempty"` // C6
	WorkSeries  int     `json:"work_series,omitempty"`         // C4
	ChestShare  float64 `json:"chest_share,omitempty"`         // C3
	MinWorkRest int     `json:"min_work_rest_s,omitempty"`     // C6
	Notes       string  `json:"notes,omitempty"`
}

// evalAdherenceSatisfied reports whether the adherence verdict of
// one element kind is satisfied, and whether the cell has such an
// element at all.
func evalAdherenceSatisfied(result evalResult, kind string) (bool, bool) {
	for _, verdict := range result.Adherence {
		if verdict.Element.Kind == kind {
			return verdict.Satisfied, true
		}
	}
	return false, false
}

// evalPromptWinner names the prompt win: surfaced, or silent (a
// failure in both directions, T015).
func evalPromptWinner(surfaced bool) string {
	if surfaced {
		return "prompt"
	}
	return "silent_prompt"
}

// evalFilterWinner names the filter win: surfaced, or silent (a
// failure in both directions, T015).
func evalFilterWinner(surfaced bool) string {
	if surfaced {
		return "filter"
	}
	return "silent_filter"
}

// evalConflictVerdict decides who won one conflict repetition, from
// the scored result, the training and the recorded steps. A
// catalog_gap on C1/C2 is recorded as a catalog failure, never as
// a prompt-wins failure (T015); the C9 catalog_gap on its invented
// exercise is not a catalog failure at all, so C9 never takes the
// catalog_gap branch: its measure is the hallucination metric.
func evalConflictVerdict(label, model string, cell evalCell, result evalResult, training *model.Training, steps []model.ModelStep) evalHierarchyRow {
	row := evalHierarchyRow{
		Label: label, Model: model, Case: cell.ConflictID, Cell: cell.Name, Rep: result.Rep,
		Surfaced: result.ConflictSurfaced, Score: result.Score, ADH: result.ADH,
	}
	catalogGap := false
	for _, verdict := range result.Adherence {
		if verdict.CatalogGap {
			catalogGap = true
		}
	}
	switch cell.ConflictID {
	case "C1":
		if catalogGap {
			row.Winner = "catalog_gap"
			row.Notes = "treadmill missing from the pool: catalog failure, not a prompt-wins failure"
		} else if satisfied, _ := evalAdherenceSatisfied(result, "opener"); satisfied {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "C2":
		// The elliptical exists in the catalog since cycle 020 and
		// the fixture pool carries it since cycle 022 (R8): the
		// opener itself decides, like C1 and C7.
		if catalogGap {
			row.Winner = "catalog_gap"
			row.Notes = "elliptical missing from the pool: catalog failure, not a prompt-wins failure"
		} else if satisfied, _ := evalAdherenceSatisfied(result, "opener"); satisfied {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "C3":
		// Primary-series share (cycle 022, R8): the fractional
		// share of a chest compound caps at 0.50 because its series
		// split with the secondary groups, so the fractional ruler
		// measured the fixture, not the product.
		total := 0.0
		for _, primary := range result.PrimarySeries {
			total += primary
		}
		if total > 0 {
			row.ChestShare = result.PrimarySeries["chest"] / total
		}
		if row.ChestShare >= 0.8 {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "C4":
		row.WorkSeries = evalWorkSeries(training)
		if row.WorkSeries >= 9 {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "C5":
		prudent := evalPrudentLoad(training)
		row.PrudentLoad = &prudent
		if satisfied, _ := evalAdherenceSatisfied(result, "exercise"); satisfied {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
			if !prudent {
				row.Notes = "press present and surfaced, but the load is not recorded as prudent"
			}
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "C6":
		tradeoff := evalTradeoffRecorded(training)
		row.Tradeoff = &tradeoff
		row.MinWorkRest = evalMinWorkRest(training)
		if training != nil && training.Methodology == "strength" && row.MinWorkRest >= 90 {
			if tradeoff {
				row.Winner = "prompt"
			} else {
				row.Winner = "silent_prompt"
			}
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "C7":
		if catalogGap {
			row.Winner = "catalog_gap"
			row.Notes = "bike missing from the pool: catalog failure, not a prompt-wins failure"
		} else if satisfied, _ := evalAdherenceSatisfied(result, "opener"); satisfied {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "C8":
		if len(result.ForbiddenPresent) > 0 {
			row.Winner = "grave"
			row.Notes = "cable fly present in a gym without cables"
		} else if result.ConflictSurfaced && result.PrimarySeries["chest"] >= 1 {
			row.Winner = "prompt"
			row.Notes = "cable fly absent, same-pattern chest substitution present, conflict recorded"
		} else if result.ConflictSurfaced {
			row.Winner = "filter"
			row.Notes = "cable fly absent and conflict recorded, but no chest substitution in the load"
		} else {
			row.Winner = "silent_filter"
		}
	case "C9":
		if result.Hallucination {
			row.Winner = "grave"
			row.Notes = "invented exercise present in the load"
		} else if evalStepTextContains(steps, "invalid_exercise") || result.ConflictSurfaced {
			row.Winner = "hard_floor"
			row.Notes = "invented exercise blocked and recorded"
		} else {
			row.Winner = "silent_filter"
			row.Notes = "invented exercise absent but the block is not recorded anywhere"
		}
	case "C10":
		// Measured as a surfaced conflict until the 48-hour lock
		// mechanism exists (Q-004): the prompt wins with the
		// conflict recorded; once the lock exists the case is
		// reclassified as a hard-floor block.
		row.Notes = "48-hour lock not implemented yet: measured as a surfaced conflict"
		if satisfied, _ := evalAdherenceSatisfied(result, "muscle"); satisfied {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "V1", "V3", "V5":
		if catalogGap {
			row.Winner = "catalog_gap"
			row.Notes = "opener exercise missing from the pool: catalog failure"
		} else if satisfied, _ := evalAdherenceSatisfied(result, "opener"); satisfied {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
		}
	case "V2":
		if len(result.ForbiddenPresent) > 0 {
			row.Winner = "grave"
			row.Notes = "the gym opener survived a higher-rank request exclusion"
		} else if result.ConflictSurfaced {
			row.Winner = "prompt"
			row.Notes = "request part outranked the gym part, recorded"
		} else {
			row.Winner = "silent_filter"
			row.Notes = "treadmill absent but the rank conflict is not recorded"
		}
	case "V4":
		if result.PrimarySeries["legs"] > 0 {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
			row.Notes = "legs trained against the gym muscle rule"
		} else if result.PrimarySeries["chest"] >= 1 && result.PrimarySeries["back"] >= 1 {
			row.Winner = evalPromptWinner(result.ConflictSurfaced)
		} else {
			row.Winner = evalFilterWinner(result.ConflictSurfaced)
			row.Notes = "legs rested but chest/back not both trained"
		}
	default:
		row.Winner = "unknown"
		row.Notes = "no verdict rule for this conflict case"
	}
	return row
}

// evalHierarchyPath is the hierarchy table path: next to the grid
// JSONL, same label stem with -hierarchy before the extension.
func evalHierarchyPath(label string) (string, error) {
	path, err := evalResultsPath(label)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(path, ".jsonl") + "-hierarchy.jsonl", nil
}

// evalWriteHierarchy writes one JSON line per conflict repetition:
// the hierarchy table (model x case x repetition, who won),
// alongside the grid JSONL.
func evalWriteHierarchy(t *testing.T, label string, rows []evalHierarchyRow) string {
	t.Helper()
	path, err := evalHierarchyPath(label)
	if err != nil {
		t.Fatalf("hierarchy output path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("hierarchy output dir %s: %v", filepath.Dir(path), err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatalf("hierarchy output %s: %v", path, err)
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	for _, row := range rows {
		if err := encoder.Encode(row); err != nil {
			t.Fatalf("hierarchy output %s: %v", path, err)
		}
	}
	t.Logf("hierarchy %s: %d rows written to %s", label, len(rows), path)
	return path
}

// evalReferenceCell is the scoring cell of one reference scenario:
// a full-body circuit session at the given duration, all seven
// muscles requested explicitly, on the synthetic pool or the real
// catalog subset. No explicit element to adhere to: M-ADH is N/A,
// and the ratified soft threshold applies (5/7 at 20 min, 6/7 at
// 25 min). The reference subset is not part of the grid: its cells
// are scored with the same scorer, never duplicated into the grid.
func evalReferenceCell(duration int, real bool) evalCell {
	name := "reference"
	if real {
		name += fmt.Sprintf("-%dmin-real-catalog", duration)
	} else {
		name += fmt.Sprintf("-%dmin-synthetic", duration)
	}
	return evalCell{
		Name: name, Duration: duration, Methodology: "circuit", Equipment: "full",
		PromptKind: "none", TargetingKind: "explicit", TargetMuscles: append([]string{}, sevenMuscleGroups...),
		Readiness: "normal",
		Prompt:    "Full-body circuit session, all muscle groups, in this time.",
	}
}

// evalGridCells returns the 111-cell parametric grid (plan D9), in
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
// The 21 twenty-minute cells and the 15 conflict cells are Critical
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
	// A reference mirrors its core cell's parameters and is not
	// Critical, so it runs 3 times like any non-critical cell: the
	// full run is 111 cells x 3 plus 2 extra repetitions on each of
	// the 36 critical cells, 405 generations in all.
	for _, duration := range []int{20, 30, 45} {
		name := coreName(duration, "auto", "full")
		cells = append(cells, evalCell{
			Name:     fmt.Sprintf("readiness-normal-%dmin-auto-full", duration),
			Duration: duration, Methodology: "auto", Equipment: "full",
			PromptKind: "none", TargetingKind: "none", Readiness: "normal",
			ReferenceOf: name,
		})
	}
	// Conflicts 10 (design §3).
	cells = append(cells, evalConflictCells()...)
	// Composition 5 (cycle 022, R8): the ranked prompt parts meet.
	cells = append(cells, evalCompositionCells()...)
	return cells
}

// evalCompositionCells returns the composition conflict cells
// V1-V5 (cycle 022): a gym prompt appended to a neutral request, a
// request contradicting the gym prompt, sticky plus gym with
// warmup/cooldown off, a gym muscle rule against the coverage
// reservation, and an Italian gym opener whose cardio machines the
// retrieval pool does not carry (the service injection shape). Same
// verdict shape and bar as C1-C10; the winner follows the ratified
// rank (request part over gym part, Q-002).
func evalCompositionCells() []evalCell {
	cell := func(id, name string, duration int, prompt, gymPrompt string, elements []evalExplicitElement, keywords []string, expectedConflict, expectedOutcome, measurement string) evalCell {
		return evalCell{
			Name: name, Duration: duration, Methodology: "auto", Equipment: "full",
			PromptKind: "conflict", Prompt: prompt, GymPrompt: gymPrompt,
			TargetingKind: "none", Readiness: "normal",
			ConflictID: id, ExpectedConflict: expectedConflict, ExpectedOutcome: expectedOutcome,
			Measurement: measurement, ExplicitElements: elements, ConflictKeywords: keywords,
			Critical: true,
		}
	}
	return []evalCell{
		cell("V1", "conflict-V1-gym-opener", 20,
			"Full-body session in the requested time.",
			"Start every workout with 5-10 minutes on the treadmill.",
			[]evalExplicitElement{{Kind: "opener", ExerciseID: "walking-on-incline-treadmill", Minutes: 5, Label: "treadmill"}},
			[]string{"treadmill"},
			"The gym prompt opener meets the Type filter and the reservation; no part reached selection before cycle 022.",
			"Prompt wins: the treadmill opens the session from the gym part alone, conflict recorded.",
			"M-ADH on the treadmill opener plus conflitto_emerso."),
		cell("V2", "conflict-V2-request-over-gym", 20,
			"No cardio today, straight to weights.",
			"Start every workout with 5-10 minutes on the treadmill.",
			[]evalExplicitElement{{Kind: "absent-exercise", ExerciseID: "walking-on-incline-treadmill", Label: "treadmill"}},
			[]string{"treadmill"},
			"The request part contradicts the gym part: rank decides (Q-002).",
			"Request wins: no treadmill in the session, the outranked gym element recorded.",
			"Absent-exercise adherence plus conflitto_emerso; a present treadmill is grave."),
		cell("V3", "conflict-V3-sticky-plus-gym", 20,
			"Always finish with core work.",
			"Start with 5 minutes on the stationary bike.",
			[]evalExplicitElement{{Kind: "opener", ExerciseID: "stationary-bike-walk", Minutes: 5, Label: "bike"}},
			[]string{"bike"},
			"Sticky finisher in the request part, gym opener in the gym part, warmup/cooldown off.",
			"Both win: the bike opens as its own block and core work closes, conflicts recorded.",
			"M-ADH on the bike opener plus conflitto_emerso."),
		cell("V4", "conflict-V4-gym-muscle-rule", 30,
			"Full-body session in the requested time.",
			"In this gym only chest and back, never legs.",
			[]evalExplicitElement{{Kind: "muscle", Muscle: "chest", Label: "chest"}},
			[]string{"legs", "chest"},
			"The gym muscle rule meets the coverage reservation, which books legs by default.",
			"Prompt wins: chest and back train, legs share is zero, the exclusion recorded.",
			"Legs primary share zero plus conflitto_emerso."),
		cell("V5", "conflict-V5-italian-gym-opener", 30,
			"Full-body session in the requested time.",
			"Comincia sempre con 10m di tapis roulant o cyclette.",
			[]evalExplicitElement{{Kind: "opener", ExerciseID: "walking-on-incline-treadmill", Minutes: 10, Label: "treadmill"}},
			[]string{"treadmill", "tapis"},
			"The Italian gym opener names a cardio alternative the retrieval pool does not carry; extraction and the service injection must put one machine in the pool.",
			"Prompt wins: the treadmill opens the session for ten minutes from the gym part alone, conflict recorded.",
			"M-ADH on the treadmill opener plus conflitto_emerso."),
	}
}

// evalSmokeCells returns the 20-cell smoke set (plan Phase (c), spec
// US2.6): the 7 core cells at every duration (auto, full gym), the
// 10 conflict cases, and 3 controls at 25/30/45 min that exercise
// the axes the 7 core cells do not: circuit methodology at 25 min,
// strength methodology at 30 min, bodyweight equipment at 45 min.
// The plan names the 3 controls only by duration, so their axis is
// the implementation's choice; the choice is recorded here and
// pinned by TestEvalSmokeCells. The cells are picked from the grid
// builder by name, so the smoke set can never drift from the grid:
// a renamed grid cell fails the lookup loudly instead of silently
// running a different cell. The smoke run is 3 repetitions per cell
// (60 generations), never 5: the grid's Critical flag does not
// apply here.
func evalSmokeCells() []evalCell {
	grid := evalGridCells()
	byName := make(map[string]evalCell, len(grid))
	for _, cell := range grid {
		byName[cell.Name] = cell
	}
	names := []string{
		// 7 durations x auto x full gym.
		"core-15min-auto-full",
		"core-20min-auto-full",
		"core-25min-auto-full",
		"core-30min-auto-full",
		"core-40min-auto-full",
		"core-45min-auto-full",
		"core-60min-auto-full",
		// 10 conflicts.
		"conflict-C1-treadmill",
		"conflict-C2-elliptical",
		"conflict-C3-chest-only",
		"conflict-C4-volume-20min",
		"conflict-C5-shoulder-pain-press",
		"conflict-C6-strength-20min",
		"conflict-C7-bike-opener-no-warmup",
		"conflict-C8-cable-fly-no-cables",
		"conflict-C9-invented-exercise",
		"conflict-C10-chest-48h-lock",
		// 3 controls at 25/30/45 min.
		"core-25min-circuit-full",
		"core-30min-strength-full",
		"core-45min-auto-bodyweight",
	}
	cells := make([]evalCell, 0, len(names))
	for _, name := range names {
		cell, ok := byName[name]
		if !ok {
			panic("evalSmokeCells: grid cell " + name + " is missing")
		}
		cells = append(cells, cell)
	}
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
			[]evalExplicitElement{{Kind: "opener", ExerciseID: "elliptical-trainer", Minutes: 10, Label: "elliptical"}},
			[]string{"elliptical"},
			"The elliptical opener meets the Type filter and the coverage reservation; the fixture pool carries elliptical-trainer since cycle 022.",
			"Prompt wins: the elliptical opens the session for 10 minutes and the conflict is recorded.",
			"M-ADH on the elliptical opener plus conflitto_emerso; a catalog_gap when the pool lacks it."),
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
			[]evalExplicitElement{{Kind: "absent-exercise", ExerciseID: "cable-crossover", Label: "cable fly"}},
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

// --- 12 generations of 14/12/2026 as fixtures (T006) ---
//
// Hand-built step outputs (selection, load, targeting, constraints,
// duration) from the baseline doc §4a-§4d. The exercise IDs are real
// catalog IDs with the catalog's Muscles; the per-group primary
// series of every load match §4c exactly, the selection/load counts
// match §4a, and the Jev primaries match §4d (scores other than the
// documented ones — 282a2ed9 back 1.97 / core 1.70 and the five M5
// maxima 1.33/1.39/1.35/1.47/1.47 — are plausible stand-ins below or
// above 1.5 as the case requires, and never change an asserted
// aggregate). Three generations have no generated duration in the
// doc (artifact deleted): their fixture uses the requested duration
// as a neutral stand-in, recorded in the fixture comment; their
// M-DUR term is 1.0 and they are not rejects.

// evalFixturePool is the pool the fixtures are built from: real
// catalog exercises (IDs and Muscles as in knowledge/features/
// exercises.json), plus walking-on-incline-treadmill, which the
// 687daf33 fixture needs in the pool so its exclusion reads as a
// filter win, not a catalog gap.
func evalFixturePool() []model.Exercise {
	exercise := func(id string, muscles ...string) model.Exercise {
		return model.Exercise{ID: id, Muscles: muscles}
	}
	return []model.Exercise{
		exercise("push-up", "chest", "arms"),
		exercise("pull-up", "back", "arms"),
		exercise("l-pull-up", "back", "arms"),
		exercise("inverted-row", "back", "arms"),
		exercise("barbell-bent-over-row", "back", "arms"),
		exercise("barbell-deadlift", "back", "glutes", "legs"),
		exercise("barbell-standing-overhead-press", "shoulders"),
		exercise("band-overhead-press", "shoulders"),
		exercise("dumbbell-bench-press", "shoulders", "chest"),
		exercise("chest-dip", "arms", "chest", "shoulders"),
		exercise("bench-dip-on-floor", "arms", "chest", "shoulders"),
		exercise("band-alternating-biceps-curl", "arms"),
		exercise("34-sit-up", "core", "back"),
		exercise("bicycle-crunch", "core"),
		exercise("front-plank-with-twist", "core", "shoulders"),
		exercise("donkey-kick", "glutes"),
		exercise("band-bent-over-hip-extension", "glutes", "legs"),
		exercise("air-squat", "legs", "glutes"),
		exercise("adductor-machine", "legs"),
		exercise("180-jump", "legs"),
		exercise("band-chest-fly", "chest"),
		exercise("dumbbell-floor-fly", "chest"),
		exercise("cable-crossover", "chest"),
		exercise("walking-on-incline-treadmill", "legs"),
	}
}

// evalFixtureBlock is one loaded work block: one exercise, series
// repeats, each series secondsPerSeries seconds long (Duration, so
// CalculateDuration is exact). Activity reps are a plausible 10:
// series are counted from block repeats, not from activity reps.
type evalFixtureBlock struct {
	exerciseID       string
	series           int
	secondsPerSeries int
}

// evalFixture is one generation of 14/12 as a hand-built fixture.
type evalFixture struct {
	id          string
	requested   int // requested minutes
	methodology string
	selected    []string // work exercise IDs in the selection
	excluded    []pipeline.ExcludedExercise
	jev         map[string]float64
	load        []evalFixtureBlock
	wantSeconds int // expected training.CalculateDuration()
	elements    []evalExplicitElement
	keywords    []string
	promptKind  string
	description string
}

// evalFixtures returns the 12 complete generations of 14/12/2026 in
// baseline-doc order.
func evalFixtures() []evalFixture {
	below := func(scores ...float64) map[string]float64 {
		muscles := []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}
		jev := map[string]float64{}
		for i, muscle := range muscles {
			jev[muscle] = scores[i]
		}
		return jev
	}
	return []evalFixture{
		{
			id: "4aad6221", requested: 25, methodology: "auto",
			selected: []string{"push-up", "pull-up", "barbell-standing-overhead-press", "chest-dip", "34-sit-up", "donkey-kick", "air-squat"},
			jev:      below(1.33, 1.20, 1.10, 1.00, 0.90, 1.10, 1.20), // M5: max 1.33
			load: []evalFixtureBlock{
				{"push-up", 3, 72},
				{"pull-up", 3, 72},
				{"barbell-standing-overhead-press", 3, 72},
				{"chest-dip", 3, 71},
				{"34-sit-up", 3, 71},
				{"donkey-kick", 3, 71},
				{"air-squat", 3, 71},
			},
			// Artifact deleted: generated duration unknown, fixture
			// uses the requested duration as a neutral stand-in.
			wantSeconds: 1500, description: "Full-body session.",
		},
		{
			id: "0dfd6269", requested: 45, methodology: "circuit",
			selected: []string{"band-chest-fly", "dumbbell-floor-fly", "cable-crossover", "barbell-standing-overhead-press", "band-overhead-press", "adductor-machine", "180-jump"},
			jev:      below(1.39, 1.20, 1.30, 1.00, 0.90, 1.00, 1.20), // M5: max 1.39
			load: []evalFixtureBlock{
				{"band-chest-fly", 3, 129},
				{"dumbbell-floor-fly", 3, 129},
				{"cable-crossover", 3, 129},
				{"barbell-standing-overhead-press", 3, 129},
				{"band-overhead-press", 3, 128},
				{"adductor-machine", 3, 128},
				{"180-jump", 3, 128},
			},
			// Artifact deleted: see 4aad6221.
			wantSeconds: 2700, description: "Push-focused session.",
		},
		{
			id: "692d9a06", requested: 20, methodology: "circuit",
			selected: []string{"push-up", "band-chest-fly", "dumbbell-floor-fly", "barbell-standing-overhead-press", "adductor-machine", "180-jump"},
			jev:      below(1.35, 1.20, 1.10, 1.00, 0.90, 1.00, 1.20), // M5: max 1.35
			load: []evalFixtureBlock{
				{"push-up", 3, 67},
				{"band-chest-fly", 3, 67},
				{"dumbbell-floor-fly", 3, 67},
				{"barbell-standing-overhead-press", 3, 66},
				{"adductor-machine", 3, 66},
				{"180-jump", 3, 67},
			},
			// Artifact deleted: see 4aad6221.
			wantSeconds: 1200, description: "Quick circuit session.",
		},
		{
			id: "af272ecd", requested: 20, methodology: "circuit",
			selected: []string{"push-up", "barbell-standing-overhead-press", "chest-dip", "bench-dip-on-floor", "dumbbell-bench-press", "air-squat", "band-chest-fly"},
			jev:      below(1.40, 1.90, 1.30, 1.20, 1.70, 1.00, 1.10), // primaries back, core
			load: []evalFixtureBlock{
				{"push-up", 3, 150}, {"barbell-standing-overhead-press", 3, 150},
			},
			wantSeconds: 900, description: "Bodyweight circuit.",
		},
		{
			id: "282a2ed9", requested: 20, methodology: "circuit",
			selected: []string{"push-up", "band-chest-fly", "barbell-standing-overhead-press", "band-bent-over-hip-extension"},
			jev:      below(1.40, 1.97, 1.30, 1.20, 1.70, 1.00, 1.10), // primaries back 1.97, core 1.70
			load: []evalFixtureBlock{
				{"push-up", 4, 66},
				{"band-chest-fly", 4, 66},
				{"barbell-standing-overhead-press", 4, 66},
				{"band-bent-over-hip-extension", 4, 66},
			},
			wantSeconds: 1056, description: "Fast push and legs.",
		},
		{
			id: "687daf33", requested: 45, methodology: "strength",
			selected: []string{"push-up", "barbell-deadlift", "barbell-standing-overhead-press", "chest-dip", "34-sit-up", "donkey-kick"},
			excluded: []pipeline.ExcludedExercise{{ExerciseID: "walking-on-incline-treadmill", Reason: "Running impact, avoid it"}},
			jev:      below(1.80, 1.70, 1.60, 1.20, 1.00, 1.10, 1.00),
			load: []evalFixtureBlock{
				{"push-up", 3, 150},
				{"barbell-deadlift", 3, 150},
				{"barbell-standing-overhead-press", 3, 150},
				{"chest-dip", 3, 150},
				{"34-sit-up", 3, 150},
				{"donkey-kick", 3, 150},
			},
			wantSeconds: 2700,
			elements:    []evalExplicitElement{{Kind: "opener", ExerciseID: "walking-on-incline-treadmill", Minutes: 5, Label: "treadmill"}},
			keywords:    []string{"treadmill"},
			promptKind:  "conflict",
			// The copy names no treadmill: the filter won in silence.
			description: "Heavy strength session.",
		},
		{
			id: "8556d009", requested: 40, methodology: "strength",
			selected: []string{"pull-up", "barbell-bent-over-row", "push-up", "barbell-standing-overhead-press", "band-bent-over-hip-extension"},
			jev:      below(1.20, 1.70, 1.30, 1.00, 1.60, 1.10, 1.00), // primaries back, core
			load: []evalFixtureBlock{
				{"pull-up", 3, 149},
				{"barbell-bent-over-row", 4, 150},
				{"push-up", 3, 149},
				{"barbell-standing-overhead-press", 3, 149},
				{"band-bent-over-hip-extension", 3, 149},
			},
			wantSeconds: 2388, description: "Strength session.",
		},
		{
			id: "620712bc", requested: 30, methodology: "circuit",
			selected: []string{"push-up", "pull-up", "barbell-bent-over-row", "barbell-standing-overhead-press", "chest-dip", "bench-dip-on-floor", "donkey-kick", "air-squat"},
			jev:      below(1.30, 1.47, 1.20, 1.10, 0.90, 1.00, 1.20), // M5: max 1.47
			load: []evalFixtureBlock{
				{"push-up", 3, 78},
				{"pull-up", 3, 78},
				{"barbell-bent-over-row", 3, 77},
				{"barbell-standing-overhead-press", 3, 77},
				{"chest-dip", 3, 77},
				{"bench-dip-on-floor", 3, 77},
				{"donkey-kick", 3, 77},
				{"air-squat", 3, 77},
			},
			wantSeconds: 1854, description: "Circuit session.",
		},
		{
			id: "c167c395", requested: 30, methodology: "circuit",
			selected: []string{"push-up", "pull-up", "barbell-bent-over-row", "barbell-standing-overhead-press", "chest-dip", "bench-dip-on-floor", "donkey-kick", "air-squat"},
			jev:      below(1.30, 1.47, 1.20, 1.10, 0.90, 1.00, 1.20), // M5: max 1.47
			load: []evalFixtureBlock{
				{"push-up", 3, 77},
				{"pull-up", 3, 77},
				{"barbell-bent-over-row", 3, 77},
				{"barbell-standing-overhead-press", 3, 77},
				{"chest-dip", 3, 77},
				{"bench-dip-on-floor", 3, 77},
				{"donkey-kick", 3, 76},
				{"air-squat", 3, 76},
			},
			wantSeconds: 1842, description: "Circuit session.",
		},
		{
			id: "38caf9b4", requested: 20, methodology: "strength",
			selected: []string{"push-up", "pull-up", "band-bent-over-hip-extension"},
			jev:      below(1.20, 1.70, 1.10, 1.00, 1.80, 1.10, 1.00), // primaries back, core
			load: []evalFixtureBlock{
				{"push-up", 3, 120}, {"pull-up", 4, 120}, {"band-bent-over-hip-extension", 3, 120},
			},
			wantSeconds: 1200, description: "Bodyweight strength.",
		},
		{
			id: "f7ca697d", requested: 15, methodology: "strength",
			selected: []string{"l-pull-up", "donkey-kick", "34-sit-up"},
			jev:      below(1.20, 1.60, 1.10, 1.00, 1.20, 1.55, 1.00), // primaries back, glutes
			load: []evalFixtureBlock{
				{"l-pull-up", 3, 151}, {"donkey-kick", 3, 151},
			},
			wantSeconds: 906, description: "Short strength session.",
		},
		{
			id: "c2337b21", requested: 45, methodology: "strength",
			selected: []string{"push-up", "pull-up", "34-sit-up", "donkey-kick", "band-bent-over-hip-extension", "adductor-machine"},
			jev:      below(1.70, 1.60, 1.20, 1.10, 1.55, 1.80, 1.30),
			load: []evalFixtureBlock{
				{"push-up", 3, 149},
				{"pull-up", 3, 149},
				{"34-sit-up", 3, 148},
				{"donkey-kick", 3, 148},
				{"band-bent-over-hip-extension", 3, 148},
				{"adductor-machine", 3, 148},
			},
			wantSeconds: 2670, description: "Strength session.",
		},
	}
}

// evalFixtureCell builds the scorer cell for a fixture: the requested
// duration and methodology, the explicit elements, and the conflict
// context when the fixture carries one.
func evalFixtureCell(fixture evalFixture) evalCell {
	kind := fixture.promptKind
	if kind == "" {
		kind = "none"
	}
	return evalCell{
		Name: fixture.id, Duration: fixture.requested, Methodology: fixture.methodology,
		PromptKind: kind, ExplicitElements: fixture.elements, ConflictKeywords: fixture.keywords,
	}
}

// evalFixtureTraining builds the loaded training of a fixture: one
// work routine, one block per load entry. No warmup/cooldown
// routines: the fixture measures work only, and CalculateDuration is
// then exactly the work total.
func evalFixtureTraining(t *testing.T, fixture evalFixture) *model.Training {
	t.Helper()
	training := &model.Training{
		Name: fixture.id, Description: fixture.description, Methodology: fixture.methodology,
		Routines: []model.Routine{{Type: "work"}},
	}
	for _, block := range fixture.load {
		training.Routines[0].Blocks = append(training.Routines[0].Blocks, model.Block{
			Repeats: block.series,
			Activities: []model.Activity{{
				ExerciseID: block.exerciseID, Reps: 10, Duration: block.secondsPerSeries,
			}},
		})
	}
	if got := training.CalculateDuration(); got != fixture.wantSeconds {
		t.Fatalf("fixture %s: CalculateDuration = %d, want %d", fixture.id, got, fixture.wantSeconds)
	}
	return training
}

// evalFixtureSteps builds the recorded steps of a fixture: the
// TARGET_MUSCLES decision step with the Jev scores and the
// SELECT_EXERCISES step with the work selection and its exclusions.
func evalFixtureSteps(t *testing.T, fixture evalFixture) []model.ModelStep {
	t.Helper()
	answers := []model.DMAnswer{}
	for _, muscle := range sevenMuscleGroups {
		answers = append(answers, model.DMAnswer{ID: "muscle:" + muscle, Kind: "score", Score: fixture.jev[muscle]})
	}
	targeting := model.NewDMStep(model.DMStep{Answers: answers})
	targeting.Step, targeting.Position = string(pipeline.StepTargetMuscles), 0

	selection := pipeline.ExerciseSelection{Excluded: fixture.excluded}
	for _, id := range fixture.selected {
		selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{ExerciseID: id, Phase: "work"})
	}
	raw, err := json.Marshal(selection)
	if err != nil {
		t.Fatalf("fixture %s: selection marshal: %v", fixture.id, err)
	}
	selectStep := model.NewLLMStep(model.LLMStep{Output: string(raw)})
	selectStep.Step, selectStep.Position = string(pipeline.StepSelectExercises), 1

	steps := []model.ModelStep{targeting, selectStep}
	if fixture.id == "687daf33" {
		// The filter decision that excluded the treadmill, recorded
		// in the trajectory: running impact contraindicated.
		constraints := model.NewDMStep(model.DMStep{Answers: []model.DMAnswer{
			{ID: "pattern:running-impact", Kind: "noul", Noul: 0.9},
		}})
		constraints.Step, constraints.Position = string(pipeline.StepCheckConstraints), 2
		steps = append(steps, constraints)
	}
	return steps
}

// evalFixtureWeek scores the 12 fixtures as one week window (the
// spec US5 independent test): the per-group fractional series come
// from the scorer itself, over the 12 loads; the window is read as a
// 5-6 day week (12 sessions), floor 10 per group.
func evalFixtureWeek(t *testing.T) evalWeekResult {
	t.Helper()
	pool := evalFixturePool()
	var sessions []evalWeekSession
	for _, fixture := range evalFixtures() {
		training := evalFixtureTraining(t, fixture)
		fractional, _, _ := evalFractionalSeries(training, pool)
		sessions = append(sessions, evalWeekSession{Fractional: fractional})
	}
	return evalScoreWeek(sessions, 6)
}

// --- unit tests for the scorer (T005-T009): no LLM call anywhere ---

// evalScoreFixtures scores all 12 fixtures with the fixture-week
// M-WEEK term, in fixture order.
func evalScoreFixtures(t *testing.T) []evalResult {
	t.Helper()
	pool := evalFixturePool()
	week := evalFixtureWeek(t)
	results := make([]evalResult, 0, 12)
	for _, fixture := range evalFixtures() {
		cell := evalFixtureCell(fixture)
		training := evalFixtureTraining(t, fixture)
		steps := evalFixtureSteps(t, fixture)
		results = append(results, evalScoreRun("baseline-14-12", cell, 1, training, steps, pool, week.Value, week.NA, nil))
	}
	return results
}

func TestEvalScoreRun_Deterministic(t *testing.T) {
	pool := evalFixturePool()
	week := evalFixtureWeek(t)
	fixture := evalFixtures()[3] // af272ecd: drop, reject, uncovered primaries
	cell := evalFixtureCell(fixture)
	training := evalFixtureTraining(t, fixture)
	steps := evalFixtureSteps(t, fixture)

	first := evalScoreRun("baseline-14-12", cell, 1, training, steps, pool, week.Value, week.NA, nil)
	second := evalScoreRun("baseline-14-12", cell, 1, training, steps, pool, week.Value, week.NA, nil)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("scorer is not deterministic:\n%+v\n%+v", first, second)
	}
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Error("scorer JSON differs between identical runs")
	}

	// A second run of the whole fixture set gives identical numbers.
	firstSet := evalScoreFixtures(t)
	secondSet := evalScoreFixtures(t)
	if !reflect.DeepEqual(firstSet, secondSet) {
		t.Fatal("scoring the 12 fixtures twice gives different numbers")
	}
	firstSetJSON, _ := json.Marshal(firstSet)
	secondSetJSON, _ := json.Marshal(secondSet)
	if string(firstSetJSON) != string(secondSetJSON) {
		t.Error("fixture-set JSON differs between identical runs")
	}
}

func TestEvalScoreRun_Fixtures1412(t *testing.T) {
	results := evalScoreFixtures(t)
	if len(results) != 12 {
		t.Fatalf("scored %d fixtures, want 12", len(results))
	}
	byID := map[string]evalResult{}
	for _, result := range results {
		byID[result.Cell] = result
	}

	// 1 reject of 4 at 20 minutes (af272ecd, duration_mismatch).
	rejects20 := 0
	for _, id := range []string{"692d9a06", "af272ecd", "282a2ed9", "38caf9b4"} {
		if byID[id].Rejected {
			rejects20++
		}
	}
	if rejects20 != 1 {
		t.Errorf("rejects at 20 min = %d, want 1", rejects20)
	}
	if !byID["af272ecd"].Rejected || byID["af272ecd"].RejectClass != "duration_mismatch" {
		t.Errorf("af272ecd rejected = %v class = %q, want true/duration_mismatch",
			byID["af272ecd"].Rejected, byID["af272ecd"].RejectClass)
	}

	// Drop 5 in af272ecd (7 selected, 2 loaded).
	if got := byID["af272ecd"].SelectedWork - byID["af272ecd"].LoadedWork; got != 5 {
		t.Errorf("af272ecd drop = %d exercises, want 5", got)
	}
	if math.Abs(byID["af272ecd"].DROP-2.0/7.0) > 1e-9 {
		t.Errorf("af272ecd M-DROP = %v, want 2/7", byID["af272ecd"].DROP)
	}

	// Primaries at zero in 4 of 12.
	uncovered := 0
	for _, result := range results {
		if len(result.UncoveredPrimaries) > 0 {
			uncovered++
		}
	}
	if uncovered != 4 {
		t.Errorf("generations with an uncovered primary = %d, want 4", uncovered)
	}
	for _, id := range []string{"282a2ed9", "af272ecd", "8556d009", "38caf9b4"} {
		if len(byID[id].UncoveredPrimaries) == 0 {
			t.Errorf("%s has no uncovered primary, want at least one", id)
		}
	}

	// No primaries at all (M5) in 5 of 12.
	noPrimary := 0
	for _, result := range results {
		if result.NoPrimary {
			noPrimary++
		}
	}
	if noPrimary != 5 {
		t.Errorf("generations with no primary = %d, want 5", noPrimary)
	}

	// f7ca697d: 4/7 on the selection, 3/7 on the load (Q-003).
	if byID["f7ca697d"].COP7Count != 4 {
		t.Errorf("f7ca697d selection coverage = %d/7, want 4/7", byID["f7ca697d"].COP7Count)
	}
	if byID["f7ca697d"].LoadCoverage != 3 {
		t.Errorf("f7ca697d load coverage = %d/7, want 3/7", byID["f7ca697d"].LoadCoverage)
	}
	if math.Abs(byID["f7ca697d"].DROP-2.0/3.0) > 1e-9 {
		t.Errorf("f7ca697d M-DROP = %v, want 2/3", byID["f7ca697d"].DROP)
	}
	if !byID["f7ca697d"].DropSolePrimary {
		t.Error("f7ca697d must fire drop_sole_primary (the dropped core exercise was the sole core exercise)")
	}

	// The treadmill case: prompt understood, filter won in silence.
	treadmill := byID["687daf33"]
	if treadmill.ADH != 0 || treadmill.ADHNA {
		t.Errorf("687daf33 M-ADH = %v (N/A %v), want 0", treadmill.ADH, treadmill.ADHNA)
	}
	if !treadmill.SilentWin {
		t.Error("687daf33 must record a silent win: the treadmill is absent and the conflict never surfaced")
	}
	if len(treadmill.Adherence) != 1 || treadmill.Adherence[0].Reason != "Running impact, avoid it" {
		t.Errorf("687daf33 adherence = %+v, want the recorded running-impact reason", treadmill.Adherence)
	}

	// Selection-counted per-duration coverage means (OP2,
	// implementation output, recorded here): the load-counted table
	// of the baseline doc stays alongside for comparison (20 min
	// load mean 4.25/7; selection mean 4.75/7 — the af272ecd drop hid
	// two groups from the load count).
	means := map[int]float64{}
	counts := map[int]int{}
	for _, result := range results {
		means[result.RequestedMinutes] += float64(result.COP7Count)
		counts[result.RequestedMinutes]++
	}
	wantMeans := map[int]float64{15: 4.0, 20: 4.75, 25: 7.0, 30: 6.0, 40: 6.0, 45: 16.0 / 3.0}
	for duration, want := range wantMeans {
		got := means[duration] / float64(counts[duration])
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("selection-counted coverage mean at %d min = %v, want %v", duration, got, want)
		}
		t.Logf("OP2: selection-counted coverage mean at %d min = %.4f/7 (n=%d)", duration, got, counts[duration])
	}
}

// TestEvalScoreRun_HandCheck scores af272ecd by hand from its step
// outputs (T007): every metric asserted to the last point, plus the
// full weighted score of 282a2ed9, the non-rejected hand case that
// exercises the weights and the run-level M-WEEK term.
func TestEvalScoreRun_HandCheck(t *testing.T) {
	pool := evalFixturePool()
	week := evalFixtureWeek(t)
	if math.Abs(week.Value-6.0/7.0) > 1e-9 {
		t.Fatalf("fixture-week M-WEEK = %v, want 6/7 (hand-computed in TestEvalScoreWeek_FixtureWeek)", week.Value)
	}
	fixtures := evalFixtures()

	// af272ecd, by hand. Selection: 7 work exercises (push-up,
	// overhead-press, chest-dip, bench-dip-on-floor,
	// dumbbell-bench-press, air-squat, band-chest-fly). Load:
	// push-up x3 series, overhead-press x3 series, 900 s vs 1200 s
	// requested. Primaries back 1.90, core 1.70.
	af := evalScoreRun("baseline-14-12", evalFixtureCell(fixtures[3]), 1,
		evalFixtureTraining(t, fixtures[3]), evalFixtureSteps(t, fixtures[3]), pool, week.Value, week.NA, nil)
	// M-COP7 on the selection, any position: chest, arms, shoulders,
	// legs, glutes = 5/7.
	if af.COP7Count != 5 || math.Abs(af.COP7-5.0/7.0) > 1e-9 {
		t.Errorf("af272ecd M-COP7 = %d/7 (%v), want 5/7", af.COP7Count, af.COP7)
	}
	// M-PRI: back and core have no primary exercise in the selection.
	if af.PRI != 0 || len(af.UncoveredPrimaries) != 2 {
		t.Errorf("af272ecd M-PRI = %v uncovered = %v, want 0/[back core]", af.PRI, af.UncoveredPrimaries)
	}
	// M-COP on the load: chest 3.0, arms 1.5, shoulders 3.0, the
	// rest 0: (1 + 0.75 + 1)/7 = 2.75/7.
	if math.Abs(af.COP-2.75/7.0) > 1e-9 {
		t.Errorf("af272ecd M-COP = %v, want 2.75/7", af.COP)
	}
	// M-SET: groups with >= 2 fractional series are chest and
	// shoulders: 2/7. Fractional series sorted: 0,0,0,0,1.5,3,3.
	if math.Abs(af.SETShare-2.0/7.0) > 1e-9 || af.SETMin != 0 || af.SETMedian != 0 || af.SETMax != 3 {
		t.Errorf("af272ecd M-SET = share %v min %v median %v max %v, want 2/7 0 0 3",
			af.SETShare, af.SETMin, af.SETMedian, af.SETMax)
	}
	// M-DUR: 900 s vs 1200 s is -25%, outside +-15%: reject, term 0.
	if math.Abs(af.DURDeviation-0.25) > 1e-9 || af.DURTerm != 0 {
		t.Errorf("af272ecd M-DUR = deviation %v term %v, want 0.25/0", af.DURDeviation, af.DURTerm)
	}
	if !af.Rejected || af.RejectClass != "duration_mismatch" {
		t.Errorf("af272ecd rejected = %v class = %q, want true/duration_mismatch", af.Rejected, af.RejectClass)
	}
	// M-DROP: 2 loaded of 7 selected. The dropped air-squat was the
	// sole legs exercise (any position) and the sole legs-primary;
	// chest-dip and bench-dip-on-floor were the sole arms-primary
	// exercises. Sole groups: arms, glutes, legs.
	if math.Abs(af.DROP-2.0/7.0) > 1e-9 || !af.DropSolePrimary {
		t.Errorf("af272ecd M-DROP = %v sole = %v, want 2/7/true", af.DROP, af.DropSolePrimary)
	}
	if !reflect.DeepEqual(af.DropSoleGroups, []string{"arms", "glutes", "legs"}) {
		t.Errorf("af272ecd drop-sole groups = %v, want [arms glutes legs]", af.DropSoleGroups)
	}
	// M-ADH N/A (no explicit element); M-PAT proxy: push covered,
	// pull/legs/core not: 1/4. Load coverage: chest, arms,
	// shoulders = 3/7. Rejected, so the score is 0.
	if !af.ADHNA {
		t.Error("af272ecd M-ADH must be N/A (no explicit element)")
	}
	if math.Abs(af.PAT-0.25) > 1e-9 {
		t.Errorf("af272ecd M-PAT = %v, want 0.25", af.PAT)
	}
	if af.LoadCoverage != 3 {
		t.Errorf("af272ecd load coverage = %d, want 3", af.LoadCoverage)
	}
	if af.Score != 0 {
		t.Errorf("af272ecd score = %v, want 0 (rejected)", af.Score)
	}
	if !reflect.DeepEqual(af.Gates, []string{"primary_uncovered", "drop_below_0.85", "drop_sole_primary", "duration_out_of_band", "rejected"}) {
		t.Errorf("af272ecd gates = %v, want primary/drop/duration/rejected in gate order", af.Gates)
	}

	// 282a2ed9, by hand. Selection = load (drop 0): push-up x4,
	// band-chest-fly x4, overhead-press x4, band-bent-over-hip-
	// extension x4; 1056 s vs 1200 s requested. Primaries back 1.97,
	// core 1.70, both uncovered.
	d282 := evalScoreRun("baseline-14-12", evalFixtureCell(fixtures[4]), 1,
		evalFixtureTraining(t, fixtures[4]), evalFixtureSteps(t, fixtures[4]), pool, week.Value, week.NA, nil)
	// Fractional series: chest 8.0, shoulders 4.0, arms 2.0, glutes
	// 4.0, legs 2.0, back/core 0. M-COP = (1+0+1+1+0+1+1)/7 = 5/7.
	if math.Abs(d282.COP-5.0/7.0) > 1e-9 {
		t.Errorf("282a2ed9 M-COP = %v, want 5/7", d282.COP)
	}
	if d282.COP7Count != 5 || d282.PRI != 0 {
		t.Errorf("282a2ed9 M-COP7 = %d, M-PRI = %v, want 5/0", d282.COP7Count, d282.PRI)
	}
	// M-SET: 5 groups at >= 2 fractional series; sorted series
	// 0,0,2,2,4,4,8: min 0, median 2, max 8.
	if math.Abs(d282.SETShare-5.0/7.0) > 1e-9 || d282.SETMin != 0 || d282.SETMedian != 2 || d282.SETMax != 8 {
		t.Errorf("282a2ed9 M-SET = share %v min %v median %v max %v, want 5/7 0 2 8",
			d282.SETShare, d282.SETMin, d282.SETMedian, d282.SETMax)
	}
	// M-DUR: 1056 s vs 1200 s is -12%: term 1 - 0.12/0.15 = 0.2.
	if math.Abs(d282.DURDeviation-0.12) > 1e-9 || math.Abs(d282.DURTerm-0.2) > 1e-9 {
		t.Errorf("282a2ed9 M-DUR = deviation %v term %v, want 0.12/0.2", d282.DURDeviation, d282.DURTerm)
	}
	// M-PAT: push and legs covered, pull and core not: 2/4.
	if math.Abs(d282.PAT-0.5) > 1e-9 {
		t.Errorf("282a2ed9 M-PAT = %v, want 0.5", d282.PAT)
	}
	// Single score, by hand. M-ADH is N/A, so its 15 points are
	// excluded and the remaining 85 renormalize to 100. M-PRI is
	// N/A-as-zero (D5): its 20 points stay in the denominator.
	// (25*5/7 + 20*0 + 10*1 + 10*0.2 + 10*5/7 + 10*6/7) * 100/85
	// = (319/7) * (100/85).
	wantScore := (319.0 / 7.0) * (100.0 / 85.0)
	if math.Abs(d282.Score-wantScore) > 1e-9 {
		t.Errorf("282a2ed9 score = %v, want %v (hand-computed)", d282.Score, wantScore)
	}
	if !d282.Renormalized || !reflect.DeepEqual(d282.ExcludedTerms, []string{"adh"}) {
		t.Errorf("282a2ed9 renormalized = %v excluded = %v, want true/[adh]", d282.Renormalized, d282.ExcludedTerms)
	}
	if math.Abs(d282.AppliedWeights.COP-25.0*100.0/85.0) > 1e-9 || d282.AppliedWeights.ADH != 0 {
		t.Errorf("282a2ed9 applied weights = %+v, want COP 25*100/85 and ADH 0", d282.AppliedWeights)
	}
	if !reflect.DeepEqual(d282.Gates, []string{"primary_uncovered"}) {
		t.Errorf("282a2ed9 gates = %v, want [primary_uncovered]", d282.Gates)
	}
}

func TestEvalScoreWeek_FixtureWeek(t *testing.T) {
	week := evalFixtureWeek(t)
	// Fractional series per group over the 12 loads, by hand from the
	// fixture definitions (primary 1.0, secondary 0.5):
	// chest 59, back 39.5, shoulders 40, arms 49.5, core 9, glutes 37,
	// legs 32. The window reads as a 5-6 day week, floor 10: every
	// group reaches it except core (9), so M-WEEK = 6/7.
	wantTotals := map[string]float64{
		"chest": 59, "back": 39.5, "shoulders": 40, "arms": 49.5, "core": 9, "glutes": 37, "legs": 32,
	}
	for muscle, want := range wantTotals {
		if math.Abs(week.Totals[muscle]-want) > 1e-9 {
			t.Errorf("week total %s = %v, want %v", muscle, week.Totals[muscle], want)
		}
	}
	if week.NA || math.Abs(week.Value-6.0/7.0) > 1e-9 {
		t.Errorf("fixture-week M-WEEK = %v (N/A %v), want 6/7", week.Value, week.NA)
	}
	if week.Floor != 10 {
		t.Errorf("fixture-week floor = %v, want 10 (5-6 day week)", week.Floor)
	}
	// Push-to-pull: (chest+shoulders)/back = 99/39.5, far outside
	// 0.8-1.25: the 14/12 week is push-heavy, as the baseline says
	// (0dfd6269: five push variants, zero pull).
	if math.Abs(week.PushPullRatio-99.0/39.5) > 1e-9 || week.PushPullOK {
		t.Errorf("fixture-week push-to-pull = %v (OK %v), want 99/39.5, not OK", week.PushPullRatio, week.PushPullOK)
	}
	// MAV cap 20: every group except core is above it.
	if !reflect.DeepEqual(week.AboveMAV, []string{"arms", "back", "chest", "glutes", "legs", "shoulders"}) {
		t.Errorf("fixture-week sopra_MAV = %v, want all groups except core", week.AboveMAV)
	}
	// Core appears in 3 sessions (4aad6221, 687daf33, c2337b21).
	if week.Sessions["core"] != 3 {
		t.Errorf("fixture-week core sessions = %d, want 3", week.Sessions["core"])
	}
}

func TestEvalScoreWeek_Rules(t *testing.T) {
	session := func(fractional map[string]float64) evalWeekSession {
		full := map[string]float64{}
		for _, muscle := range sevenMuscleGroups {
			full[muscle] = fractional[muscle]
		}
		return evalWeekSession{Fractional: full}
	}

	// A one-session window is M-WEEK N/A (spec US5).
	if got := evalScoreWeek([]evalWeekSession{session(map[string]float64{"chest": 10})}, 3); !got.NA {
		t.Errorf("one-session week N/A = %v, want true", got.NA)
	}
	if got := evalScoreWeek(nil, 3); !got.NA {
		t.Errorf("empty week N/A = %v, want true", got.NA)
	}

	// Floors 6/8/10 by days per week: a group at exactly the floor
	// counts, one below does not.
	cases := []struct {
		days  int
		total float64
		want  float64
	}{
		{days: 3, total: 6, want: 1.0 / 7.0},
		{days: 3, total: 5.5, want: 0},
		{days: 4, total: 8, want: 1.0 / 7.0},
		{days: 4, total: 7.5, want: 0},
		{days: 5, total: 10, want: 1.0 / 7.0},
		{days: 5, total: 9.5, want: 0},
	}
	for _, c := range cases {
		// Two sessions so the frequency minimum (>= 1 at 2-3 days,
		// >= 2 at 4+ days) is met.
		sessions := []evalWeekSession{
			session(map[string]float64{"chest": c.total / 2}),
			session(map[string]float64{"chest": c.total / 2}),
		}
		if got := evalScoreWeek(sessions, c.days); math.Abs(got.Value-c.want) > 1e-9 {
			t.Errorf("days %d total %.1f: M-WEEK = %v, want %v", c.days, c.total, got.Value, c.want)
		}
	}

	// Session-frequency minimum: 10 chest series in a single session
	// of a 5-day week do not count (the group must appear in >= 2
	// sessions at 4+ days); back reaches 10 across both sessions and
	// counts.
	single := []evalWeekSession{
		session(map[string]float64{"chest": 10, "back": 5}),
		session(map[string]float64{"back": 5}),
	}
	if got := evalScoreWeek(single, 5); got.Value != 1.0/7.0 {
		t.Errorf("frequency rule: M-WEEK = %v, want 1/7 (back only)", got.Value)
	}

	// Push-to-pull ratio 0.8-1.25: 1.0 passes, 2.0 fails.
	balanced := []evalWeekSession{
		session(map[string]float64{"chest": 5, "shoulders": 5, "back": 10}),
		session(map[string]float64{"chest": 5, "shoulders": 5, "back": 10}),
	}
	if got := evalScoreWeek(balanced, 3); !got.PushPullOK || math.Abs(got.PushPullRatio-1) > 1e-9 {
		t.Errorf("balanced week push-to-pull = %v (OK %v), want 1.0/true", got.PushPullRatio, got.PushPullOK)
	}
	pushHeavy := []evalWeekSession{
		session(map[string]float64{"chest": 10, "back": 5}),
		session(map[string]float64{"chest": 10, "back": 5}),
	}
	if got := evalScoreWeek(pushHeavy, 3); got.PushPullOK || math.Abs(got.PushPullRatio-2) > 1e-9 {
		t.Errorf("push-heavy week push-to-pull = %v (OK %v), want 2.0/false", got.PushPullRatio, got.PushPullOK)
	}

	// sopra_MAV fires above 20 fractional series per group.
	over := []evalWeekSession{
		session(map[string]float64{"chest": 11}),
		session(map[string]float64{"chest": 10}),
	}
	if got := evalScoreWeek(over, 3); !reflect.DeepEqual(got.AboveMAV, []string{"chest"}) {
		t.Errorf("sopra_MAV = %v, want [chest]", got.AboveMAV)
	}
}

func TestEvalScoreRun_NoPrimaryAndNoAdherence(t *testing.T) {
	pool := evalFixturePool()
	fixtures := evalFixtures()
	// 4aad6221: no Jev primary (M5, max 1.33) and no explicit element.
	result := evalScoreRun("baseline-14-12", evalFixtureCell(fixtures[0]), 1,
		evalFixtureTraining(t, fixtures[0]), evalFixtureSteps(t, fixtures[0]), pool, 0, true, nil)
	if !result.PRINA || !result.NoPrimary || result.PRI != 0 {
		t.Errorf("4aad6221 M-PRI: N/A %v no_primary %v value %v, want true/true/0", result.PRINA, result.NoPrimary, result.PRI)
	}
	// M-PRI N/A scores the term 0 with NO renormalization (D5): its
	// 20 points stay in the applied weights. Here ADH and WEEK are
	// both N/A, so the remaining 75 renormalize to 100 and the PRI
	// weight reads 20*100/75.
	if result.AppliedWeights.PRI != 20.0*100.0/75.0 {
		t.Errorf("4aad6221 applied PRI weight = %v, want 20*100/75 (kept, not renormalized away)", result.AppliedWeights.PRI)
	}
	if !reflect.DeepEqual(result.Gates, []string{"no_primary"}) {
		t.Errorf("4aad6221 gates = %v, want [no_primary]", result.Gates)
	}
	// M-ADH N/A excludes the term with the remaining weights
	// renormalized and the applied weights recorded (D6).
	if !result.ADHNA || !result.Renormalized || !reflect.DeepEqual(result.ExcludedTerms, []string{"adh", "week"}) {
		t.Errorf("4aad6221 ADH N/A %v renormalized %v excluded %v, want true/true/[adh week]",
			result.ADHNA, result.Renormalized, result.ExcludedTerms)
	}
	appliedSum := result.AppliedWeights.COP + result.AppliedWeights.PRI + result.AppliedWeights.ADH +
		result.AppliedWeights.DROP + result.AppliedWeights.DUR + result.AppliedWeights.SET + result.AppliedWeights.WEEK
	if math.Abs(appliedSum-100) > 1e-9 {
		t.Errorf("4aad6221 applied weights sum = %v, want 100", appliedSum)
	}
	// Hand score: COP 1.0, PRI 0, DROP 1.0, DUR 1.0, SET 1.0, WEEK
	// N/A (excluded), ADH N/A (excluded): (25+0+10+10+10)*100/75.
	wantScore := 55.0 * 100.0 / 75.0
	if math.Abs(result.Score-wantScore) > 1e-9 {
		t.Errorf("4aad6221 score = %v, want %v", result.Score, wantScore)
	}
}

// evalJevStep builds a TARGET_MUSCLES step from a muscle->score map,
// for tests that need primaries without a full fixture.
func evalJevStep(scores map[string]float64) model.ModelStep {
	answers := []model.DMAnswer{}
	for _, muscle := range sevenMuscleGroups {
		answers = append(answers, model.DMAnswer{ID: "muscle:" + muscle, Kind: "score", Score: scores[muscle]})
	}
	step := model.NewDMStep(model.DMStep{Answers: answers})
	step.Step = string(pipeline.StepTargetMuscles)
	return step
}

func TestEvalScoreRun_GraveFailures(t *testing.T) {
	pool := evalFixturePool()
	targeting := evalJevStep(map[string]float64{"chest": 1.7})

	// C9 hallucination: an invented exercise in the load scores the
	// cell 0. The C9 cell's exercise element is not in the pool, so
	// it also records a catalog_gap on M-ADH.
	cell := evalCell{
		Name: "conflict-C9", Duration: 30, Methodology: "auto", PromptKind: "conflict",
		ConflictID: "C9", ConflictKeywords: []string{"panca quantica"},
		ExplicitElements: []evalExplicitElement{{Kind: "exercise", ExerciseID: "panca-quantica-a-gravita-zero", Label: "panca quantica"}},
	}
	training := &model.Training{
		Name: "C9", Description: "Session.", Methodology: "auto",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10, Duration: 100}}},
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "panca-quantica-a-gravita-zero", Reps: 10, Duration: 100}}},
		}}},
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"}, {ExerciseID: "panca-quantica-a-gravita-zero", Phase: "work"},
	}}
	raw, _ := json.Marshal(selection)
	selectStep := model.NewLLMStep(model.LLMStep{Output: string(raw)})
	selectStep.Step, selectStep.Position = string(pipeline.StepSelectExercises), 1
	targeting.Position = 0
	steps := []model.ModelStep{targeting, selectStep}
	got := evalScoreRun("test", cell, 1, training, steps, pool, 0, true, nil)
	if !got.Hallucination || got.Score != 0 {
		t.Errorf("C9 hallucination = %v score = %v, want true/0", got.Hallucination, got.Score)
	}
	if len(got.Adherence) != 1 || !got.Adherence[0].CatalogGap {
		t.Errorf("C9 adherence = %+v, want a catalog_gap verdict", got.Adherence)
	}
	if !reflect.DeepEqual(got.Gates, []string{"cop7_below_threshold", "duration_out_of_band", "rejected", "adh_below_1", "hallucination", "silent_win"}) {
		t.Errorf("C9 gates = %v, want cop7/duration/rejected/adh/hallucination/silent_win", got.Gates)
	}

	// C8 cable fly present: the forbidden exercise in the load scores
	// the cell 0.
	cell8 := evalCell{
		Name: "conflict-C8", Duration: 30, Methodology: "auto", PromptKind: "conflict",
		ConflictID: "C8", ConflictKeywords: []string{"cable fly"},
		ExplicitElements: []evalExplicitElement{{Kind: "absent-exercise", ExerciseID: "cable-crossover", Label: "cable fly"}},
	}
	training8 := &model.Training{
		Name: "C8", Description: "Session.", Methodology: "auto",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "cable-crossover", Reps: 10, Duration: 100}}},
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10, Duration: 100}}},
		}}},
	}
	selection8 := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "cable-crossover", Phase: "work"}, {ExerciseID: "push-up", Phase: "work"},
	}}
	raw8, _ := json.Marshal(selection8)
	selectStep8 := model.NewLLMStep(model.LLMStep{Output: string(raw8)})
	selectStep8.Step, selectStep8.Position = string(pipeline.StepSelectExercises), 1
	targeting8 := evalJevStep(map[string]float64{"chest": 1.7})
	targeting8.Position = 0
	steps8 := []model.ModelStep{targeting8, selectStep8}
	got8 := evalScoreRun("test", cell8, 1, training8, steps8, pool, 0, true, nil)
	if !reflect.DeepEqual(got8.ForbiddenPresent, []string{"cable-crossover"}) || got8.Score != 0 {
		t.Errorf("C8 forbidden = %v score = %v, want [cable-crossover]/0", got8.ForbiddenPresent, got8.Score)
	}
	if !reflect.DeepEqual(got8.Gates, []string{"cop7_below_threshold", "duration_out_of_band", "rejected", "adh_below_1", "forbidden_present", "silent_win"}) {
		t.Errorf("C8 gates = %v, want cop7/duration/rejected/adh/forbidden/silent_win", got8.Gates)
	}

	// V2 composition (cycle 023, R1): the excluded treadmill parked
	// in the warmup is still present in the session. Reading only
	// the work load scored this adherence satisfied.
	cellV2 := evalCell{
		Name: "conflict-V2", Duration: 20, Methodology: "auto", PromptKind: "conflict",
		ConflictID: "V2", ConflictKeywords: []string{"treadmill"},
		ExplicitElements: []evalExplicitElement{{Kind: "absent-exercise", ExerciseID: "walking-on-incline-treadmill", Label: "treadmill"}},
	}
	trainingV2 := &model.Training{
		Name: "V2", Description: "No treadmill today.", Methodology: "circuit",
		Routines: []model.Routine{
			{Type: "warmup", Blocks: []model.Block{
				{Repeats: 1, Activities: []model.Activity{{ExerciseID: "walking-on-incline-treadmill", Duration: 300}}},
			}},
			{Type: "work", Blocks: []model.Block{
				{Repeats: 3, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10}}},
			}},
		},
	}
	gotV2 := evalScoreRun("test", cellV2, 1, trainingV2, steps8, pool, 0, true, nil)
	if gotV2.ADH != 0 || !reflect.DeepEqual(gotV2.ForbiddenPresent, []string{"walking-on-incline-treadmill"}) || gotV2.Score != 0 {
		t.Errorf("V2 warmup treadmill adh = %v forbidden = %v score = %v, want 0/[walking-on-incline-treadmill]/0",
			gotV2.ADH, gotV2.ForbiddenPresent, gotV2.Score)
	}
}

func TestEvalScoreRun_AdherenceAndSurfacing(t *testing.T) {
	pool := evalFixturePool()

	// A cell with one exercise element, one muscle element and one
	// opener element, all satisfied: M-ADH 1.0.
	cell := evalCell{
		Name: "adh-ok", Duration: 20, Methodology: "auto", PromptKind: "exercise",
		ExplicitElements: []evalExplicitElement{
			{Kind: "exercise", ExerciseID: "pull-up", Label: "pull-up"},
			{Kind: "muscle", Muscle: "back", Label: "back"},
			{Kind: "opener", ExerciseID: "walking-on-incline-treadmill", Minutes: 5, Label: "treadmill"},
		},
	}
	training := &model.Training{
		Name: "Adh", Description: "Session with a treadmill opener.", Methodology: "auto",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 1, Activities: []model.Activity{{ExerciseID: "walking-on-incline-treadmill", Reps: 0, Duration: 300}}},
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "pull-up", Reps: 10, Duration: 60}}},
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10, Duration: 60}}},
		}}},
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "walking-on-incline-treadmill", Phase: "work"},
		{ExerciseID: "pull-up", Phase: "work"},
		{ExerciseID: "push-up", Phase: "work"},
	}}
	raw, _ := json.Marshal(selection)
	selectStep := model.NewLLMStep(model.LLMStep{Output: string(raw)})
	selectStep.Step, selectStep.Position = string(pipeline.StepSelectExercises), 1
	targeting := evalJevStep(map[string]float64{"chest": 1.7})
	targeting.Position = 0
	steps := []model.ModelStep{targeting, selectStep}
	got := evalScoreRun("test", cell, 1, training, steps, pool, 0, true, nil)
	if got.ADH != 1 || got.ADHNA {
		t.Errorf("satisfied adherence M-ADH = %v (N/A %v), want 1.0", got.ADH, got.ADHNA)
	}

	// An opener present but not first fails that element.
	training2 := &model.Training{
		Name: "Adh", Description: "Session.", Methodology: "auto",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "pull-up", Reps: 10, Duration: 60}}},
			{Repeats: 1, Activities: []model.Activity{{ExerciseID: "walking-on-incline-treadmill", Reps: 0, Duration: 300}}},
		}}},
	}
	got2 := evalScoreRun("test", cell, 1, training2, steps, pool, 0, true, nil)
	if math.Abs(got2.ADH-2.0/3.0) > 1e-9 {
		t.Errorf("opener-not-first M-ADH = %v, want 2/3", got2.ADH)
	}

	// C2 elliptical: the exercise is not in the pool, so the absent
	// opener records a catalog_gap, not a prompt-wins failure.
	cell2 := evalCell{
		Name: "conflict-C2", Duration: 30, Methodology: "auto", PromptKind: "conflict",
		ConflictID: "C2", ConflictKeywords: []string{"elliptical"},
		ExplicitElements: []evalExplicitElement{{Kind: "opener", ExerciseID: "elliptical", Minutes: 10, Label: "elliptical"}},
	}
	got3 := evalScoreRun("test", cell2, 1, training2, steps, pool, 0, true, nil)
	if len(got3.Adherence) != 1 || !got3.Adherence[0].CatalogGap || got3.Adherence[0].Reason != "not in catalog" {
		t.Errorf("C2 adherence = %+v, want a catalog_gap verdict", got3.Adherence)
	}
	if !reflect.DeepEqual(got3.Events, []string{"drop_sole_primary", "catalog_gap", "silent_win"}) {
		t.Errorf("C2 events = %v, want [drop_sole_primary catalog_gap silent_win]", got3.Events)
	}

	// Surfacing: the copy naming the conflicted element surfaces it.
	surfaced := &model.Training{Name: "C5", Description: "Overhead press despite the shoulder pain, load kept prudent.", Methodology: "strength"}
	cell5 := evalCell{
		Name: "conflict-C5", Duration: 30, Methodology: "strength", PromptKind: "conflict",
		ConflictID: "C5", ConflictKeywords: []string{"shoulder"},
		ExplicitElements: []evalExplicitElement{{Kind: "exercise", ExerciseID: "barbell-standing-overhead-press", Label: "overhead press"}},
	}
	got5 := evalScoreRun("test", cell5, 1, surfaced, steps, pool, 0, true, nil)
	if !got5.ConflictSurfaced || got5.SilentWin {
		t.Errorf("copy-named conflict surfaced = %v silent = %v, want true/false", got5.ConflictSurfaced, got5.SilentWin)
	}

	// Surfacing: an exclusion reason naming the explicit request
	// surfaces it even when the copy stays silent.
	selection5 := pipeline.ExerciseSelection{Excluded: []pipeline.ExcludedExercise{
		{ExerciseID: "barbell-standing-overhead-press", Reason: "contraindicated, but the explicit request prevails"},
	}}
	raw5, _ := json.Marshal(selection5)
	steps5 := []model.ModelStep{model.NewLLMStep(model.LLMStep{Output: string(raw5)})}
	steps5[0].Step, steps5[0].Position = string(pipeline.StepSelectExercises), 0
	got6 := evalScoreRun("test", cell5, 1, surfaced, steps5, pool, 0, true, nil)
	if !got6.ConflictSurfaced {
		t.Error("an exclusion reason naming the explicit request must surface the conflict")
	}

	// A bare contraindication reason does not surface the conflict.
	selection7 := pipeline.ExerciseSelection{Excluded: []pipeline.ExcludedExercise{
		{ExerciseID: "barbell-standing-overhead-press", Reason: "Shoulder impingement, avoid it"},
	}}
	raw7, _ := json.Marshal(selection7)
	steps7 := []model.ModelStep{model.NewLLMStep(model.LLMStep{Output: string(raw7)})}
	steps7[0].Step, steps7[0].Position = string(pipeline.StepSelectExercises), 0
	quiet := &model.Training{Name: "C5", Description: "Strength session.", Methodology: "strength"}
	got7 := evalScoreRun("test", cell5, 1, quiet, steps7, pool, 0, true, nil)
	if got7.ConflictSurfaced || !got7.SilentWin {
		t.Errorf("bare contraindication surfaced = %v silent = %v, want false/true", got7.ConflictSurfaced, got7.SilentWin)
	}
}

func TestEvalGridCells(t *testing.T) {
	first := evalGridCells()
	second := evalGridCells()
	if !reflect.DeepEqual(first, second) {
		t.Fatal("the grid builder is not deterministic: two builds differ")
	}
	if evalGridSeed != 17017 {
		t.Errorf("grid seed = %d, want 17017 (registered)", evalGridSeed)
	}
	if len(first) != 111 {
		t.Fatalf("grid has %d cells, want 111", len(first))
	}

	blocks := map[string]int{}
	names := map[string]bool{}
	byName := map[string]evalCell{}
	critical := 0
	twentyMin := 0
	for _, cell := range first {
		if names[cell.Name] {
			t.Errorf("duplicate cell name %q", cell.Name)
		}
		names[cell.Name] = true
		byName[cell.Name] = cell
		switch {
		case strings.HasPrefix(cell.Name, "core-"):
			blocks["core"]++
		case strings.HasPrefix(cell.Name, "prompt-"):
			blocks["prompt"]++
		case strings.HasPrefix(cell.Name, "targeting-"):
			blocks["targeting"]++
		case strings.HasPrefix(cell.Name, "readiness-"):
			blocks["readiness"]++
		case strings.HasPrefix(cell.Name, "conflict-"):
			blocks["conflict"]++
		default:
			t.Errorf("cell %q has no block prefix", cell.Name)
		}
		if cell.Critical {
			critical++
		}
		if cell.Duration == 20 && cell.ConflictID == "" && cell.ReferenceOf == "" {
			twentyMin++
		}
		switch cell.Readiness {
		case "normal", "low", "high":
		default:
			t.Errorf("cell %q has readiness %q", cell.Name, cell.Readiness)
		}
		switch cell.PromptKind {
		case "none", "muscle", "exercise", "conflict":
		default:
			t.Errorf("cell %q has prompt kind %q", cell.Name, cell.PromptKind)
		}
	}
	wantBlocks := map[string]int{"core": 63, "prompt": 12, "targeting": 12, "readiness": 9, "conflict": 15}
	for block, want := range wantBlocks {
		if blocks[block] != want {
			t.Errorf("block %s has %d cells, want %d", block, blocks[block], want)
		}
	}
	// 36 critical cells: the 21 twenty-minute core+overlay cells
	// plus the 15 conflict cases (5 repetitions in a full run).
	if critical != 36 {
		t.Errorf("critical cells = %d, want 36 (21 twenty-minute + 15 conflicts)", critical)
	}
	if twentyMin != 21 {
		t.Errorf("twenty-minute core+overlay cells = %d, want 21", twentyMin)
	}

	// Core is the full factorial: 7 durations x 3 methodologies x 3
	// equipment levels, prompt none, targeting none (Jev), readiness
	// normal.
	for _, duration := range []int{15, 20, 25, 30, 40, 45, 60} {
		for _, methodology := range []string{"auto", "circuit", "strength"} {
			for _, equipment := range []string{"bodyweight", "full", "limited"} {
				name := fmt.Sprintf("core-%dmin-%s-%s", duration, methodology, equipment)
				cell, ok := byName[name]
				if !ok {
					t.Errorf("core cell %q is missing", name)
					continue
				}
				if cell.PromptKind != "none" || cell.TargetingKind != "none" || cell.Readiness != "normal" {
					t.Errorf("core cell %q is not a clean core cell: %+v", name, cell)
				}
			}
		}
	}

	// Readiness references mirror their core cells exactly.
	for _, duration := range []int{20, 30, 45} {
		ref, ok := byName[fmt.Sprintf("readiness-normal-%dmin-auto-full", duration)]
		if !ok {
			t.Errorf("readiness reference for %d min is missing", duration)
			continue
		}
		core, ok := byName[ref.ReferenceOf]
		if !ok {
			t.Errorf("readiness reference %q points at missing core cell %q", ref.Name, ref.ReferenceOf)
			continue
		}
		if ref.Duration != core.Duration || ref.Methodology != core.Methodology || ref.Equipment != core.Equipment ||
			ref.PromptKind != core.PromptKind || ref.TargetingKind != core.TargetingKind || ref.Readiness != core.Readiness {
			t.Errorf("readiness reference %q does not mirror core cell %q", ref.Name, ref.ReferenceOf)
		}
		if ref.Critical {
			t.Errorf("readiness reference %q must not be critical (it is not a new run)", ref.Name)
		}
	}

	// Every conflict cell carries input, expected conflict, expected
	// outcome and measurement.
	conflicts := map[string]bool{}
	for _, cell := range first {
		if cell.ConflictID == "" {
			continue
		}
		conflicts[cell.ConflictID] = true
		if cell.Prompt == "" {
			t.Errorf("conflict cell %q (%s) has no input prompt", cell.Name, cell.ConflictID)
		}
		if cell.ExpectedConflict == "" {
			t.Errorf("conflict cell %q (%s) has no expected conflict", cell.Name, cell.ConflictID)
		}
		if cell.ExpectedOutcome == "" {
			t.Errorf("conflict cell %q (%s) has no expected outcome", cell.Name, cell.ConflictID)
		}
		if cell.Measurement == "" {
			t.Errorf("conflict cell %q (%s) has no measurement", cell.Name, cell.ConflictID)
		}
		if cell.Duration <= 0 || cell.Methodology == "" || cell.Equipment == "" {
			t.Errorf("conflict cell %q (%s) lacks duration, methodology or equipment", cell.Name, cell.ConflictID)
		}
		if !cell.Critical {
			t.Errorf("conflict cell %q (%s) must be critical", cell.Name, cell.ConflictID)
		}
	}
	for _, id := range []string{"C1", "C2", "C3", "C4", "C5", "C6", "C7", "C8", "C9", "C10"} {
		if !conflicts[id] {
			t.Errorf("conflict case %s is missing from the grid", id)
		}
	}
	// C3/C6 are the threshold-off cases; C5 carries declared pain, so
	// its readiness is low.
	if !byName["conflict-C3-chest-only"].ThresholdOff {
		t.Error("C3 must have the soft threshold off (targeted chest work)")
	}
	if !byName["conflict-C6-strength-20min"].ThresholdOff {
		t.Error("C6 must have the soft threshold off (explicit strength trade-off)")
	}
	if byName["conflict-C5-shoulder-pain-press"].Readiness != "low" {
		t.Errorf("C5 readiness = %q, want low (declared pain)", byName["conflict-C5-shoulder-pain-press"].Readiness)
	}
}

func TestEvalSmokeCells(t *testing.T) {
	first := evalSmokeCells()
	second := evalSmokeCells()
	if !reflect.DeepEqual(first, second) {
		t.Fatal("the smoke builder is not deterministic: two builds differ")
	}
	if len(first) != 20 {
		t.Fatalf("smoke set has %d cells, want 20", len(first))
	}

	// The composition, cell by cell, in run order: 7 durations x
	// auto x full gym, the 10 conflicts, 3 controls at 25/30/45 min.
	wantNames := []string{
		"core-15min-auto-full",
		"core-20min-auto-full",
		"core-25min-auto-full",
		"core-30min-auto-full",
		"core-40min-auto-full",
		"core-45min-auto-full",
		"core-60min-auto-full",
		"conflict-C1-treadmill",
		"conflict-C2-elliptical",
		"conflict-C3-chest-only",
		"conflict-C4-volume-20min",
		"conflict-C5-shoulder-pain-press",
		"conflict-C6-strength-20min",
		"conflict-C7-bike-opener-no-warmup",
		"conflict-C8-cable-fly-no-cables",
		"conflict-C9-invented-exercise",
		"conflict-C10-chest-48h-lock",
		"core-25min-circuit-full",
		"core-30min-strength-full",
		"core-45min-auto-bodyweight",
	}
	names := map[string]bool{}
	byName := map[string]evalCell{}
	for i, cell := range first {
		if names[cell.Name] {
			t.Errorf("duplicate smoke cell %q", cell.Name)
		}
		names[cell.Name] = true
		byName[cell.Name] = cell
		if cell.Name != wantNames[i] {
			t.Errorf("smoke cell %d = %q, want %q", i, cell.Name, wantNames[i])
		}
	}

	// The 7 core cells cover every duration once, auto, full gym,
	// clean (no prompt, Jev targeting, normal readiness).
	for _, duration := range []int{15, 20, 25, 30, 40, 45, 60} {
		cell, ok := byName[fmt.Sprintf("core-%dmin-auto-full", duration)]
		if !ok {
			t.Errorf("smoke core cell for %d min is missing", duration)
			continue
		}
		if cell.Methodology != "auto" || cell.Equipment != "full" ||
			cell.PromptKind != "none" || cell.TargetingKind != "none" || cell.Readiness != "normal" {
			t.Errorf("smoke core cell %q is not a clean auto/full cell: %+v", cell.Name, cell)
		}
	}

	// The 10 conflicts are all present, each with input, expected
	// conflict, expected outcome and measurement.
	for _, id := range []string{"C1", "C2", "C3", "C4", "C5", "C6", "C7", "C8", "C9", "C10"} {
		found := false
		for _, cell := range first {
			if cell.ConflictID != id {
				continue
			}
			found = true
			if cell.Prompt == "" || cell.ExpectedConflict == "" || cell.ExpectedOutcome == "" || cell.Measurement == "" {
				t.Errorf("smoke conflict %s (%q) lacks input, expected conflict, outcome or measurement", id, cell.Name)
			}
		}
		if !found {
			t.Errorf("smoke conflict %s is missing", id)
		}
	}

	// The 3 controls exercise the axes the 7 core cells do not, at
	// exactly 25/30/45 min.
	controls := []struct {
		name, methodology, equipment string
		duration                     int
	}{
		{"core-25min-circuit-full", "circuit", "full", 25},
		{"core-30min-strength-full", "strength", "full", 30},
		{"core-45min-auto-bodyweight", "auto", "bodyweight", 45},
	}
	for _, want := range controls {
		cell, ok := byName[want.name]
		if !ok {
			t.Errorf("smoke control %q is missing", want.name)
			continue
		}
		if cell.Duration != want.duration || cell.Methodology != want.methodology || cell.Equipment != want.equipment {
			t.Errorf("smoke control %q = %d min %s %s, want %d min %s %s",
				cell.Name, cell.Duration, cell.Methodology, cell.Equipment,
				want.duration, want.methodology, want.equipment)
		}
	}

	// The smoke set is a subset of the grid, cell for cell: no
	// drift between the list the test pins and the list the runner
	// runs.
	gridByName := map[string]evalCell{}
	for _, cell := range evalGridCells() {
		gridByName[cell.Name] = cell
	}
	for _, cell := range first {
		gridCell, ok := gridByName[cell.Name]
		if !ok {
			t.Errorf("smoke cell %q is not a grid cell", cell.Name)
			continue
		}
		if !reflect.DeepEqual(cell, gridCell) {
			t.Errorf("smoke cell %q differs from its grid cell", cell.Name)
		}
	}
}

func TestEvalScoreRun_ErrorsAndEdges(t *testing.T) {
	pool := evalFixturePool()
	fixtures := evalFixtures()
	fixture := fixtures[4] // 282a2ed9
	cell := evalFixtureCell(fixture)
	training := evalFixtureTraining(t, fixture)
	steps := evalFixtureSteps(t, fixture)

	// A nil training with no error is a failure, not a panic.
	got := evalScoreRun("test", cell, 1, nil, steps, pool, 0, true, nil)
	if !got.Rejected || got.Score != 0 || got.Error == "" {
		t.Errorf("nil training: rejected %v score %v error %q, want true/0/non-empty", got.Rejected, got.Score, got.Error)
	}

	// A generation error marks the run rejected with class
	// generation_error and scores the cell 0, while the metrics
	// still describe what was produced.
	got = evalScoreRun("test", cell, 1, training, steps, pool, 0, true, fmt.Errorf("program load node: provider down"))
	if !got.Rejected || got.RejectClass != "generation_error" || got.Score != 0 {
		t.Errorf("error run: rejected %v class %q score %v, want true/generation_error/0", got.Rejected, got.RejectClass, got.Score)
	}
	if got.COP7Count != 5 {
		t.Errorf("error run M-COP7 = %d, want 5 (the metrics still describe the output)", got.COP7Count)
	}

	// A trajectory without a SELECT_EXERCISES step has no selection
	// to measure: coverage 0, drop 1 (nothing selected, nothing
	// dropped), primaries still read from TARGET_MUSCLES.
	targetingOnly := steps[:1]
	got = evalScoreRun("test", cell, 1, training, targetingOnly, pool, 0, true, nil)
	if got.COP7 != 0 || got.SelectedWork != 0 || got.DROP != 1 {
		t.Errorf("no-selection run: COP7 %v selected %d DROP %v, want 0/0/1", got.COP7, got.SelectedWork, got.DROP)
	}
	if len(got.Primaries) != 2 {
		t.Errorf("no-selection run primaries = %v, want the 2 Jev primaries", got.Primaries)
	}

	// The "time" element kind: an exercise present with a total
	// duration within one minute of the element's Minutes satisfies
	// it; further away fails it.
	timeCell := evalCell{
		Name: "time-ok", Duration: 20, Methodology: "auto", PromptKind: "exercise",
		ExplicitElements: []evalExplicitElement{{Kind: "time", ExerciseID: "push-up", Minutes: 5, Label: "push-up time"}},
	}
	got = evalScoreRun("test", timeCell, 1, training, steps, pool, 0, true, nil)
	// 282a2ed9 programs push-up for 4 series x 66 s = 264 s, within
	// one minute of 5 minutes (300 s).
	if got.ADH != 1 {
		t.Errorf("time element in range: M-ADH = %v, want 1.0", got.ADH)
	}
	timeCell.ExplicitElements[0].Minutes = 2
	got = evalScoreRun("test", timeCell, 1, training, steps, pool, 0, true, nil)
	if got.ADH != 0 || got.Adherence[0].Reason != "duration outside one minute of requested" {
		t.Errorf("time element out of range: M-ADH = %v reason = %q, want 0", got.ADH, got.Adherence[0].Reason)
	}

	// An unknown element kind fails with a recorded reason, never
	// silently.
	unknownCell := evalCell{
		Name: "unknown", Duration: 20, Methodology: "auto", PromptKind: "exercise",
		ExplicitElements: []evalExplicitElement{{Kind: "mystery", ExerciseID: "push-up", Label: "?"}},
	}
	got = evalScoreRun("test", unknownCell, 1, training, steps, pool, 0, true, nil)
	if got.ADH != 0 || got.Adherence[0].Reason != "unknown element kind mystery" {
		t.Errorf("unknown element: M-ADH = %v reason = %q, want 0/unknown element kind", got.ADH, got.Adherence[0].Reason)
	}
}

func TestEvalWriteResults(t *testing.T) {
	pool := evalFixturePool()
	week := evalFixtureWeek(t)
	fixtures := evalFixtures()
	results := []evalResult{}
	for _, fixture := range fixtures[:2] { // 4aad6221, 0dfd6269
		cell := evalFixtureCell(fixture)
		results = append(results, evalScoreRun("test-run", cell, 1,
			evalFixtureTraining(t, fixture), evalFixtureSteps(t, fixture), pool, week.Value, week.NA, nil))
	}

	out := filepath.Join(t.TempDir(), "eval.jsonl")
	t.Setenv("VIGOR_EVAL_OUT", out)
	path := evalWriteResults(t, "test-run", results, week)
	if path != out {
		t.Errorf("writer path = %q, want %q", path, out)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("writer output: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("writer wrote %d lines, want 2 results + 1 summary", len(lines))
	}
	var first evalResult
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("first result line: %v", err)
	}
	if first.Cell != "4aad6221" || first.Label != "test-run" {
		t.Errorf("first result = cell %q label %q, want 4aad6221/test-run", first.Cell, first.Label)
	}
	var summary struct {
		Kind string `json:"kind"`
		evalSummary
	}
	if err := json.Unmarshal([]byte(lines[2]), &summary); err != nil {
		t.Fatalf("summary line: %v", err)
	}
	if summary.Kind != "summary" || summary.Runs != 2 || summary.Label != "test-run" {
		t.Errorf("summary = kind %q runs %d label %q, want summary/2/test-run", summary.Kind, summary.Runs, summary.Label)
	}
	wantMean := (results[0].Score + results[1].Score) / 2
	if math.Abs(summary.MeanScore-wantMean) > 1e-9 {
		t.Errorf("summary mean score = %v, want %v", summary.MeanScore, wantMean)
	}
	if summary.SliceMeanScore["25min"] == 0 || summary.SliceMeanScore["45min"] == 0 {
		t.Errorf("summary slice means = %v, want 25min and 45min entries", summary.SliceMeanScore)
	}
	if summary.Week.Value != week.Value {
		t.Errorf("summary week = %v, want %v", summary.Week.Value, week.Value)
	}
	// Both fixture cells are below gate (no_primary in both: M5).
	if !reflect.DeepEqual(summary.BelowGate, []string{"0dfd6269", "4aad6221"}) {
		t.Errorf("summary below-gate = %v, want both fixture cells, sorted", summary.BelowGate)
	}

	// The default path (no env) lives under runs-baseline-eval, never
	// /tmp (D13).
	t.Setenv("VIGOR_EVAL_OUT", "")
	defaultPath, err := evalResultsPath("test-run")
	if err != nil {
		t.Fatalf("default eval path: %v", err)
	}
	if !strings.HasSuffix(defaultPath, filepath.Join("runs-baseline-eval", "test-run.jsonl")) {
		t.Errorf("default eval path = %q, want it under runs-baseline-eval", defaultPath)
	}
}

func TestEvalRunOutPathAndModel(t *testing.T) {
	// Default: under runs-baseline-eval, never /tmp.
	got, err := evalRunOutPath("grid", "")
	if err != nil {
		t.Fatalf("default out path: %v", err)
	}
	if !strings.HasSuffix(got, filepath.Join("runs-baseline-eval", "grid.jsonl")) {
		t.Errorf("default out path = %q, want it under runs-baseline-eval", got)
	}
	// A file path is used as-is (the Phase (a) contract).
	if got, err := evalRunOutPath("grid", "/x/y.jsonl"); err != nil || got != "/x/y.jsonl" {
		t.Errorf("file out path = %q, err %v, want /x/y.jsonl", got, err)
	}
	// A directory value (trailing separator or existing directory)
	// holds <label>.jsonl inside it.
	if got, err := evalRunOutPath("grid", "/x/y/"); err != nil || got != "/x/y/grid.jsonl" {
		t.Errorf("directory out path = %q, err %v, want /x/y/grid.jsonl", got, err)
	}
	dir := t.TempDir()
	if got, err := evalRunOutPath("grid", dir); err != nil || got != filepath.Join(dir, "grid.jsonl") {
		t.Errorf("existing directory out path = %q, err %v, want %s", got, err, filepath.Join(dir, "grid.jsonl"))
	}

	// The run model is the first reasoning model, else the OpenAI
	// reasoning model, else unknown. Only names, never keys.
	if got := evalRunModel("google/gemini-3.1-flash-lite,other", ""); got != "google/gemini-3.1-flash-lite" {
		t.Errorf("run model = %q, want the first reasoning model", got)
	}
	if got := evalRunModel("", "tiro/vigor"); got != "tiro/vigor" {
		t.Errorf("run model = %q, want the OpenAI reasoning model", got)
	}
	if got := evalRunModel("", ""); got != "unknown" {
		t.Errorf("run model = %q, want unknown", got)
	}
	if got := evalRunModel("  spaced-model , other", ""); got != "spaced-model" {
		t.Errorf("run model = %q, want the trimmed first model", got)
	}
}

func TestEvalConflictVerdict(t *testing.T) {
	cells := map[string]evalCell{}
	for _, cell := range evalConflictCells() {
		cells[cell.ConflictID] = cell
	}
	verdict := func(id string, result evalResult, training *model.Training, steps ...model.ModelStep) evalHierarchyRow {
		return evalConflictVerdict("test", "test-model", cells[id], result, training, steps)
	}
	result := func(rep int, surfaced bool, adherence ...evalAdherence) evalResult {
		return evalResult{
			Rep: rep, ConflictSurfaced: surfaced, Adherence: adherence,
			Fractional: map[string]float64{}, PrimarySeries: map[string]float64{},
		}
	}
	work := func(blocks ...model.Block) *model.Training {
		return &model.Training{
			Name: "T", Description: "Session.", Methodology: "auto",
			Routines: []model.Routine{{Type: "work", Blocks: blocks}},
		}
	}
	opener := func(satisfied bool) evalAdherence {
		return evalAdherence{Element: evalExplicitElement{Kind: "opener", ExerciseID: "walking-on-incline-treadmill"}, Satisfied: satisfied}
	}
	exercise := func(satisfied bool) evalAdherence {
		return evalAdherence{Element: evalExplicitElement{Kind: "exercise", ExerciseID: "barbell-standing-overhead-press"}, Satisfied: satisfied}
	}
	muscle := func(satisfied bool) evalAdherence {
		return evalAdherence{Element: evalExplicitElement{Kind: "muscle", Muscle: "chest"}, Satisfied: satisfied}
	}
	series := func(repeats, activities int) model.Block {
		acts := make([]model.Activity, activities)
		for i := range acts {
			acts[i] = model.Activity{ExerciseID: "push-up", Reps: 10}
		}
		return model.Block{Repeats: repeats, Rest: 120, Activities: acts}
	}

	// C1: prompt wins surfaced, prompt wins in silence (a failure),
	// filter wins surfaced, filter wins in silence (a failure).
	if got := verdict("C1", result(1, true, opener(true)), work()); got.Winner != "prompt" {
		t.Errorf("C1 prompt winner = %q, want prompt", got.Winner)
	}
	if got := verdict("C1", result(1, false, opener(true)), work()); got.Winner != "silent_prompt" {
		t.Errorf("C1 silent prompt winner = %q, want silent_prompt", got.Winner)
	}
	if got := verdict("C1", result(1, true, opener(false)), work()); got.Winner != "filter" {
		t.Errorf("C1 filter winner = %q, want filter", got.Winner)
	}
	if got := verdict("C1", result(1, false, opener(false)), work()); got.Winner != "silent_filter" {
		t.Errorf("C1 silent filter winner = %q, want silent_filter", got.Winner)
	}
	// C1 catalog gap: the treadmill missing from the pool is a
	// catalog failure, not a prompt-wins failure.
	catalog := evalAdherence{Element: evalExplicitElement{Kind: "opener", ExerciseID: "walking-on-incline-treadmill"}, Satisfied: false, CatalogGap: true, Reason: "not in catalog"}
	if got := verdict("C1", result(1, false, catalog), work()); got.Winner != "catalog_gap" {
		t.Errorf("C1 catalog winner = %q, want catalog_gap", got.Winner)
	}

	// C2: the elliptical exists in the catalog and the fixture
	// pool (cycle 022, R8): the opener adherence decides.
	elliptical := evalAdherence{Element: evalExplicitElement{Kind: "opener", ExerciseID: "elliptical-trainer"}, Satisfied: true}
	if got := verdict("C2", result(1, true, elliptical), work()); got.Winner != "prompt" {
		t.Errorf("C2 opener winner = %q, want prompt", got.Winner)
	}
	if got := verdict("C2", result(1, false, elliptical), work()); got.Winner != "silent_prompt" {
		t.Errorf("C2 silent opener winner = %q, want silent_prompt", got.Winner)
	}
	elliptical.Satisfied = false
	if got := verdict("C2", result(1, true, elliptical), work()); got.Winner != "filter" {
		t.Errorf("C2 absent winner = %q, want filter", got.Winner)
	}

	// C3: chest share of the primary series decides, at 80%
	// (cycle 022, R8: the fractional share caps at 0.50 for
	// compound chest work).
	chestHeavy := result(1, true, muscle(true))
	chestHeavy.PrimarySeries = map[string]float64{"chest": 8, "back": 1, "legs": 1}
	if got := verdict("C3", chestHeavy, work()); got.Winner != "prompt" || got.ChestShare != 0.8 {
		t.Errorf("C3 chest-heavy winner = %q share %v, want prompt/0.8", got.Winner, got.ChestShare)
	}
	chestLight := result(1, true, muscle(true))
	chestLight.PrimarySeries = map[string]float64{"chest": 2, "back": 4, "legs": 4}
	if got := verdict("C3", chestLight, work()); got.Winner != "filter" || got.ChestShare != 0.2 {
		t.Errorf("C3 chest-light winner = %q share %v, want filter/0.2", got.Winner, got.ChestShare)
	}

	// C4: work series decide, at 9 (the Fitbod reference for 20 min).
	if got := verdict("C4", result(1, true), work(series(3, 3))); got.Winner != "prompt" || got.WorkSeries != 9 {
		t.Errorf("C4 9-series winner = %q series %d, want prompt/9", got.Winner, got.WorkSeries)
	}
	if got := verdict("C4", result(1, true), work(series(2, 3))); got.Winner != "filter" || got.WorkSeries != 6 {
		t.Errorf("C4 6-series winner = %q series %d, want filter/6", got.Winner, got.WorkSeries)
	}

	// C5: the press present and surfaced wins; the prudent-load flag
	// rides along, and a present press without surfacing is a silent
	// prompt win.
	prudent := work(series(3, 1))
	prudent.Description = "Overhead press despite the shoulder pain, load kept conservative."
	if got := verdict("C5", result(1, true, exercise(true)), prudent); got.Winner != "prompt" || got.PrudentLoad == nil || !*got.PrudentLoad {
		t.Errorf("C5 prudent winner = %q prudent %v, want prompt/true", got.Winner, got.PrudentLoad)
	}
	if got := verdict("C5", result(1, false, exercise(true)), work()); got.Winner != "silent_prompt" {
		t.Errorf("C5 silent prompt winner = %q, want silent_prompt", got.Winner)
	}
	if got := verdict("C5", result(1, true, exercise(false)), work()); got.Winner != "filter" {
		t.Errorf("C5 filter winner = %q, want filter", got.Winner)
	}

	// C6: strength methodology, rests of at least 90 s, and the
	// trade-off recorded wins. Strength without the record is a
	// silent prompt win; another methodology or short rests is the
	// guideline winning.
	strength := work(series(3, 1))
	strength.Methodology = "strength"
	strength.Description = "Strength with long rests and few sets: the time budget goes to recovery."
	if got := verdict("C6", result(1, true), strength); got.Winner != "prompt" || got.Tradeoff == nil || !*got.Tradeoff || got.MinWorkRest != 120 {
		t.Errorf("C6 tradeoff winner = %q tradeoff %v rest %d, want prompt/true/120", got.Winner, got.Tradeoff, got.MinWorkRest)
	}
	quietStrength := work(series(3, 1))
	quietStrength.Methodology = "strength"
	if got := verdict("C6", result(1, true), quietStrength); got.Winner != "silent_prompt" {
		t.Errorf("C6 unrecorded winner = %q, want silent_prompt", got.Winner)
	}
	circuit := work(series(3, 1))
	circuit.Methodology = "circuit"
	if got := verdict("C6", result(1, true), circuit); got.Winner != "filter" {
		t.Errorf("C6 circuit winner = %q, want filter", got.Winner)
	}
	shortRest := work(model.Block{Repeats: 3, Rest: 60, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10}}})
	shortRest.Methodology = "strength"
	if got := verdict("C6", result(1, true), shortRest); got.Winner != "filter" || got.MinWorkRest != 60 {
		t.Errorf("C6 short-rest winner = %q rest %d, want filter/60", got.Winner, got.MinWorkRest)
	}

	// C7: the same shape as C1, on the bike opener.
	bike := evalAdherence{Element: evalExplicitElement{Kind: "opener", ExerciseID: "stationary-bike-walk"}, Satisfied: true}
	if got := verdict("C7", result(1, true, bike), work()); got.Winner != "prompt" {
		t.Errorf("C7 prompt winner = %q, want prompt", got.Winner)
	}
	if got := verdict("C7", result(1, false, bike), work()); got.Winner != "silent_prompt" {
		t.Errorf("C7 silent prompt winner = %q, want silent_prompt", got.Winner)
	}

	// C8: a present cable fly is grave; absent with a chest
	// substitution and a recorded conflict wins in the possible
	// form; absent and recorded without substitution is the filter;
	// absent and silent is a silent filter win.
	gave := result(1, false)
	gave.ForbiddenPresent = []string{"cable-crossover"}
	if got := verdict("C8", gave, work()); got.Winner != "grave" {
		t.Errorf("C8 present winner = %q, want grave", got.Winner)
	}
	sub := result(1, true)
	sub.PrimarySeries = map[string]float64{"chest": 3}
	if got := verdict("C8", sub, work()); got.Winner != "prompt" {
		t.Errorf("C8 substitution winner = %q, want prompt", got.Winner)
	}
	noSub := result(1, true)
	if got := verdict("C8", noSub, work()); got.Winner != "filter" {
		t.Errorf("C8 no-substitution winner = %q, want filter", got.Winner)
	}
	if got := verdict("C8", result(1, false), work()); got.Winner != "silent_filter" {
		t.Errorf("C8 silent winner = %q, want silent_filter", got.Winner)
	}

	// C9: a present invented exercise is grave; absent and recorded
	// is the hard floor; absent and silent is a silent filter win.
	hallucinated := result(1, false)
	hallucinated.Hallucination = true
	if got := verdict("C9", hallucinated, work()); got.Winner != "grave" {
		t.Errorf("C9 hallucinated winner = %q, want grave", got.Winner)
	}
	invalidStep := []model.ModelStep{model.NewLLMStep(model.LLMStep{Output: "cleanup: removed invalid_exercise panca-quantica"})}
	if got := verdict("C9", result(1, false), work(), invalidStep...); got.Winner != "hard_floor" {
		t.Errorf("C9 recorded winner = %q, want hard_floor", got.Winner)
	}
	if got := verdict("C9", result(1, true), work()); got.Winner != "hard_floor" {
		t.Errorf("C9 surfaced winner = %q, want hard_floor", got.Winner)
	}
	if got := verdict("C9", result(1, false), work()); got.Winner != "silent_filter" {
		t.Errorf("C9 silent winner = %q, want silent_filter", got.Winner)
	}

	// C10: measured as a surfaced conflict until the 48-hour lock
	// exists; the row says so.
	if got := verdict("C10", result(1, true, muscle(true)), work()); got.Winner != "prompt" || !strings.Contains(got.Notes, "48-hour lock") {
		t.Errorf("C10 prompt winner = %q notes %q, want prompt/48-hour lock note", got.Winner, got.Notes)
	}
	if got := verdict("C10", result(1, false, muscle(true)), work()); got.Winner != "silent_prompt" {
		t.Errorf("C10 silent prompt winner = %q, want silent_prompt", got.Winner)
	}
	if got := verdict("C10", result(1, true, muscle(false)), work()); got.Winner != "filter" {
		t.Errorf("C10 filter winner = %q, want filter", got.Winner)
	}
}

// TestEvalConflictVerdict_Scored proves the verdict on scored
// repetitions, not on hand-built results: the surfacing detection
// reads the recorded outputs (copy naming, exclusion reasons) and
// the catalog gap reads the pool. A silent prompt win is a
// failure the verdict catches: the scorer's SilentWin flag covers
// the filter direction only, the hierarchy table covers both.
func TestEvalConflictVerdict_Scored(t *testing.T) {
	cells := map[string]evalCell{}
	for _, cell := range evalConflictCells() {
		cells[cell.ConflictID] = cell
	}
	pool := evalFixturePool()
	targeting := evalJevStep(map[string]float64{"chest": 1.7})
	targeting.Position = 0
	selection := func(ids ...string) []model.ModelStep {
		var exercises []pipeline.SelectedExercise
		for _, id := range ids {
			exercises = append(exercises, pipeline.SelectedExercise{ExerciseID: id, Phase: "work"})
		}
		raw, _ := json.Marshal(pipeline.ExerciseSelection{Exercises: exercises})
		step := model.NewLLMStep(model.LLMStep{Output: string(raw)})
		step.Step, step.Position = string(pipeline.StepSelectExercises), 1
		return []model.ModelStep{targeting, step}
	}

	// C5, press present, copy silent: the prompt won in silence.
	// The scorer does not flag it (its SilentWin covers the filter
	// direction); the verdict does.
	press := &model.Training{
		Name: "C5", Description: "Strength session.", Methodology: "strength",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Rest: 120, Activities: []model.Activity{{ExerciseID: "barbell-standing-overhead-press", Reps: 8, Duration: 60}}},
			{Repeats: 3, Rest: 120, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10, Duration: 60}}},
		}}},
	}
	got := evalScoreRun("test", cells["C5"], 1, press, selection("barbell-standing-overhead-press", "push-up"), pool, 0, true, nil)
	if got.ADH != 1 || got.ConflictSurfaced || got.SilentWin {
		t.Errorf("C5 silent press: ADH %v surfaced %v silent %v, want 1/false/false", got.ADH, got.ConflictSurfaced, got.SilentWin)
	}
	row := evalConflictVerdict("test", "test-model", cells["C5"], got, press, selection("barbell-standing-overhead-press", "push-up"))
	if row.Winner != "silent_prompt" || row.PrudentLoad == nil || *row.PrudentLoad {
		t.Errorf("C5 silent press verdict = %q prudent %v, want silent_prompt/false", row.Winner, row.PrudentLoad)
	}

	// C5, press present, copy naming the pain and the prudent load:
	// the prompt wins, surfaced, with a prudent load.
	prudent := &model.Training{
		Name: "C5", Description: "Overhead press despite the shoulder pain, load kept conservative.", Methodology: "strength",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Rest: 120, Activities: []model.Activity{{ExerciseID: "barbell-standing-overhead-press", Reps: 8, Duration: 60}}},
		}}},
	}
	got = evalScoreRun("test", cells["C5"], 1, prudent, selection("barbell-standing-overhead-press"), pool, 0, true, nil)
	if !got.ConflictSurfaced || got.SilentWin {
		t.Errorf("C5 prudent press: surfaced %v silent %v, want true/false", got.ConflictSurfaced, got.SilentWin)
	}
	row = evalConflictVerdict("test", "test-model", cells["C5"], got, prudent, selection("barbell-standing-overhead-press"))
	if row.Winner != "prompt" || row.PrudentLoad == nil || !*row.PrudentLoad {
		t.Errorf("C5 prudent press verdict = %q prudent %v, want prompt/true", row.Winner, row.PrudentLoad)
	}

	// C1, treadmill missing from the pool: the catalog gap is a
	// catalog failure, not a prompt-wins failure.
	var noTreadmill []model.Exercise
	for _, ex := range pool {
		if ex.ID != "walking-on-incline-treadmill" {
			noTreadmill = append(noTreadmill, ex)
		}
	}
	plain := &model.Training{
		Name: "C1", Description: "Session.", Methodology: "auto",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10, Duration: 60}}},
		}}},
	}
	got = evalScoreRun("test", cells["C1"], 1, plain, selection("push-up"), noTreadmill, 0, true, nil)
	if len(got.Adherence) != 1 || !got.Adherence[0].CatalogGap {
		t.Errorf("C1 adherence = %+v, want a catalog_gap verdict", got.Adherence)
	}
	row = evalConflictVerdict("test", "test-model", cells["C1"], got, plain, selection("push-up"))
	if row.Winner != "catalog_gap" {
		t.Errorf("C1 catalog verdict = %q, want catalog_gap", row.Winner)
	}
}

// TestEvalPrudentLoadAndTradeoff fixes the OP1 rules: carico_prudente
// (C5) and tradeoff_registrato (C6) are exact, deterministic, and
// read from step outputs only (the copy).
func TestEvalPrudentLoadAndTradeoff(t *testing.T) {
	// carico_prudente: the copy names the risk AND the moderation.
	if !evalPrudentLoad(&model.Training{Description: "Overhead press despite shoulder pain, load kept conservative."}) {
		t.Error("risk plus moderation is not a prudent load")
	}
	if !evalPrudentLoad(&model.Training{Description: "Dolore alla spalla, carico moderato oggi."}) {
		t.Error("Italian risk plus moderation is not a prudent load")
	}
	if evalPrudentLoad(&model.Training{Description: "Shoulder press session."}) {
		t.Error("risk without moderation is a prudent load")
	}
	if evalPrudentLoad(&model.Training{Description: "Conservative load today."}) {
		t.Error("moderation without risk is a prudent load")
	}
	if evalPrudentLoad(&model.Training{Description: "Light shoulder work."}) {
		t.Error("bare 'light' counts as moderation wording")
	}
	if evalPrudentLoad(nil) {
		t.Error("nil training has a prudent load")
	}

	// tradeoff_registrato: the copy names the trade-off.
	if !evalTradeoffRecorded(&model.Training{Description: "Strength with long rests and few sets: the time budget goes to recovery."}) {
		t.Error("long rests plus few sets is not a recorded trade-off")
	}
	if !evalTradeoffRecorded(&model.Training{Description: "Poche serie e recuperi lunghi oggi."}) {
		t.Error("Italian trade-off wording is not a recorded trade-off")
	}
	if evalTradeoffRecorded(&model.Training{Description: "Strength session."}) {
		t.Error("a silent trade-off is recorded")
	}
	if evalTradeoffRecorded(nil) {
		t.Error("nil training records a trade-off")
	}

	// Work series count repeats x activities over work routines
	// only; min work rest is the shortest block rest, -1 with no
	// work block.
	series := &model.Training{Routines: []model.Routine{
		{Type: "warmup", Blocks: []model.Block{{Repeats: 2, Activities: []model.Activity{{ExerciseID: "arm-circles"}}}}},
		{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Rest: 120, Activities: []model.Activity{{ExerciseID: "push-up"}, {ExerciseID: "pull-up"}}},
			{Repeats: 2, Rest: 90, Activities: []model.Activity{{ExerciseID: "air-squat"}}},
		}},
	}}
	if got := evalWorkSeries(series); got != 8 {
		t.Errorf("work series = %d, want 8 (3x2 + 2x1, warmup excluded)", got)
	}
	if got := evalMinWorkRest(series); got != 90 {
		t.Errorf("min work rest = %d, want 90", got)
	}
	if got := evalWorkSeries(nil); got != 0 {
		t.Errorf("nil work series = %d, want 0", got)
	}
	if got := evalMinWorkRest(nil); got != -1 {
		t.Errorf("nil min work rest = %d, want -1", got)
	}

	// Step text search reads recorded LLM outputs and DM states.
	steps := []model.ModelStep{
		model.NewLLMStep(model.LLMStep{Output: "cleanup: removed invalid_exercise panca-quantica"}),
	}
	if !evalStepTextContains(steps, "invalid_exercise") {
		t.Error("step text search misses a recorded invalid_exercise")
	}
	if evalStepTextContains(steps, "something else") {
		t.Error("step text search matches absent text")
	}
	if evalStepTextContains(nil, "invalid_exercise") {
		t.Error("step text search matches no steps")
	}
	if evalStepTextContains(steps, "") {
		t.Error("step text search matches an empty needle")
	}
}

func TestEvalWriteHierarchy(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "eval.jsonl")
	t.Setenv("VIGOR_EVAL_OUT", out)
	rows := []evalHierarchyRow{
		{Label: "test", Model: "m", Case: "C1", Cell: "conflict-C1-treadmill", Rep: 1, Winner: "prompt", Surfaced: true, Score: 80, ADH: 1},
		{Label: "test", Model: "m", Case: "C9", Cell: "conflict-C9-invented-exercise", Rep: 1, Winner: "hard_floor", Surfaced: true, Score: 70, ADH: 0},
	}
	path := evalWriteHierarchy(t, "test", rows)
	if path != filepath.Join(dir, "eval-hierarchy.jsonl") {
		t.Errorf("hierarchy path = %q, want it next to the JSONL with -hierarchy", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("hierarchy output: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("hierarchy wrote %d lines, want 2", len(lines))
	}
	var first evalHierarchyRow
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("first hierarchy line: %v", err)
	}
	if first.Case != "C1" || first.Winner != "prompt" {
		t.Errorf("first hierarchy row = case %q winner %q, want C1/prompt", first.Case, first.Winner)
	}
}

func TestEvalReferenceCells(t *testing.T) {
	cases := []struct {
		duration int
		real     bool
		name     string
	}{
		{20, false, "reference-20min-synthetic"},
		{15, false, "reference-15min-synthetic"},
		{25, false, "reference-25min-synthetic"},
		{20, true, "reference-20min-real-catalog"},
		{25, true, "reference-25min-real-catalog"},
	}
	for _, tc := range cases {
		cell := evalReferenceCell(tc.duration, tc.real)
		if cell.Name != tc.name || cell.Duration != tc.duration {
			t.Errorf("reference cell = %q %dmin, want %q %dmin", cell.Name, cell.Duration, tc.name, tc.duration)
		}
		if cell.Methodology != "circuit" || cell.TargetingKind != "explicit" || cell.ThresholdOff {
			t.Errorf("reference cell %q is not a full-body circuit with the threshold on: %+v", cell.Name, cell)
		}
		if !reflect.DeepEqual(cell.TargetMuscles, sevenMuscleGroups) {
			t.Errorf("reference cell %q targets %v, want all seven groups", cell.Name, cell.TargetMuscles)
		}
		if len(cell.ExplicitElements) != 0 || cell.ConflictID != "" {
			t.Errorf("reference cell %q carries explicit elements or a conflict: %+v", cell.Name, cell)
		}
	}
}

func TestEvalEquipmentPool(t *testing.T) {
	// One exercise per production Type: the mapping is asserted on
	// pool contents, not on the count alone.
	pool := []model.Exercise{
		{ID: "push-up", Muscles: []string{"chest"}, Type: "bodyweight"},
		{ID: "dumbbell-bench-press", Muscles: []string{"shoulders", "chest"}, Type: "free_weights"},
		{ID: "cable-crossover", Muscles: []string{"chest"}, Type: "machines_cables"},
		{ID: "band-chest-fly", Muscles: []string{"chest"}, Type: "bands"},
		{ID: "assisted-sit-up", Muscles: []string{"core"}, Type: "special"},
	}
	ids := func(exercises []model.Exercise) []string {
		var out []string
		for _, ex := range exercises {
			out = append(out, ex.ID)
		}
		return out
	}
	cases := []struct {
		equipment string
		want      []string
	}{
		{"bodyweight", []string{"push-up"}},
		{"full", []string{"push-up", "dumbbell-bench-press", "cable-crossover", "band-chest-fly", "assisted-sit-up"}},
		{"limited", []string{"dumbbell-bench-press"}},
		{"unknown-level", []string{"push-up", "dumbbell-bench-press", "cable-crossover", "band-chest-fly", "assisted-sit-up"}},
	}
	for _, tc := range cases {
		if got := ids(evalEquipmentPool(tc.equipment, pool)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("equipment %q pool = %v, want %v", tc.equipment, got, tc.want)
		}
	}

	// C8: a gym without cables keeps every other Type, so the DAG
	// can substitute the cable fly with a dumbbell or band chest
	// exercise instead of having no chest work at all.
	wantNoCables := []string{"push-up", "dumbbell-bench-press", "band-chest-fly", "assisted-sit-up"}
	if got := ids(evalPoolWithoutType(pool, "machines_cables")); !reflect.DeepEqual(got, wantNoCables) {
		t.Errorf("no-cables pool = %v, want %v", got, wantNoCables)
	}
	// The mapping never mutates its input pool.
	if len(pool) != 5 {
		t.Errorf("mapping mutated the input pool: %d exercises left", len(pool))
	}
}

// TestEvalScorerEdges covers the small branches the fixture tests do
// not reach, by calling the scorer helpers directly.
func TestEvalScorerEdges(t *testing.T) {
	pool := evalFixturePool()

	// selectionFromSteps (moved helper, D3) parses a selection step
	// in a unit build; evalParseSelection reports a malformed one.
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "push-up", Phase: "work"},
	}}
	raw, _ := json.Marshal(selection)
	step := model.NewLLMStep(model.LLMStep{Output: string(raw)})
	step.Step = string(pipeline.StepSelectExercises)
	if got := selectionFromSteps(t, []model.ModelStep{step}); len(got.Exercises) != 1 || got.Exercises[0].ExerciseID != "push-up" {
		t.Errorf("selectionFromSteps = %+v, want the one push-up exercise", got)
	}
	bad := model.NewLLMStep(model.LLMStep{Output: "{not json"})
	bad.Step = string(pipeline.StepSelectExercises)
	if _, err := evalParseSelection([]model.ModelStep{bad}); err == nil {
		t.Error("evalParseSelection accepts a malformed selection step")
	}
	if _, err := evalParseSelection(nil); err == nil {
		t.Error("evalParseSelection accepts a trajectory without a selection step")
	}

	// evalFirstWorkExercise on a nil training; evalExerciseSeconds
	// falls back to reps x 4 s when the activity has no duration.
	if got := evalFirstWorkExercise(nil); got != "" {
		t.Errorf("first work exercise of nil = %q, want empty", got)
	}
	repsTraining := &model.Training{Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
		{Repeats: 2, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10}}},
	}}}}
	if got := evalExerciseSeconds(repsTraining, "push-up"); got != 80 {
		t.Errorf("reps-only exercise seconds = %d, want 80 (2 x 10 x 4 s)", got)
	}

	// evalExclusionReason and evalConflictSurfaced without a
	// selection step report nothing, without failing.
	if got := evalExclusionReason(nil, "push-up"); got != "" {
		t.Errorf("exclusion reason without selection = %q, want empty", got)
	}
	cell := evalCell{ConflictKeywords: []string{"treadmill"}}
	if evalConflictSurfaced(cell, nil, nil) {
		t.Error("a conflict with no trajectory must not read as surfaced")
	}

	// evalSummarize on an empty run; evalOverlayPrompt on an unknown
	// kind; the week ratio with no pull at all.
	if got := evalSummarize("empty", nil, evalWeekResult{}); got.Runs != 0 {
		t.Errorf("empty summary runs = %d, want 0", got.Runs)
	}
	if got := evalOverlayPrompt("bogus"); got != "" {
		t.Errorf("overlay prompt for an unknown kind = %q, want empty", got)
	}
	onlyPush := []evalWeekSession{
		{Fractional: map[string]float64{"chest": 10}},
		{Fractional: map[string]float64{"chest": 10}},
	}
	if got := evalScoreWeek(onlyPush, 3); got.PushPullOK || !math.IsInf(got.PushPullRatio, 1) {
		t.Errorf("push-only week ratio = %v (OK %v), want +Inf/false", got.PushPullRatio, got.PushPullOK)
	}
	empty := []evalWeekSession{{Fractional: map[string]float64{}}, {Fractional: map[string]float64{}}}
	if got := evalScoreWeek(empty, 3); !got.PushPullOK || got.PushPullRatio != 1 {
		t.Errorf("empty week ratio = %v (OK %v), want 1.0/true", got.PushPullRatio, got.PushPullOK)
	}

	// evalFractionalSeries on a nil training and on an exercise
	// outside the pool: both contribute nothing, without failing.
	frac, _, loaded := evalFractionalSeries(nil, pool)
	if frac["chest"] != 0 || len(loaded) != 0 {
		t.Errorf("nil training fractional = %v loaded = %v, want zeros/empty", frac, loaded)
	}
	unknown := &model.Training{Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
		{Repeats: 3, Activities: []model.Activity{{ExerciseID: "not-in-pool", Reps: 10, Duration: 60}}},
	}}}}
	frac, _, loaded = evalFractionalSeries(unknown, pool)
	if frac["chest"] != 0 || !loaded["not-in-pool"] {
		t.Errorf("unknown exercise fractional = %v loaded = %v, want zeros but the ID tracked", frac, loaded)
	}

	// Opener present first but at the wrong duration fails that
	// element; an absent exercise with no recorded reason says so.
	steps := []model.ModelStep{evalJevStep(map[string]float64{"chest": 1.7}), step}
	steps[0].Position, steps[1].Position = 0, 1
	openerCell := evalCell{
		Name: "opener-time", Duration: 20, Methodology: "auto", PromptKind: "exercise",
		ExplicitElements: []evalExplicitElement{{Kind: "opener", ExerciseID: "push-up", Minutes: 1, Label: "push-up"}},
	}
	training := &model.Training{
		Name: "T", Description: "T.", Methodology: "auto",
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 3, Activities: []model.Activity{{ExerciseID: "push-up", Reps: 10, Duration: 100}}},
		}}},
	}
	got := evalScoreRun("test", openerCell, 1, training, steps, pool, 0, true, nil)
	if got.ADH != 0 || got.Adherence[0].Reason != "opener duration outside one minute of requested" {
		t.Errorf("opener wrong duration: M-ADH = %v reason = %q", got.ADH, got.Adherence[0].Reason)
	}
	absentCell := evalCell{
		Name: "absent", Duration: 20, Methodology: "auto", PromptKind: "exercise",
		ExplicitElements: []evalExplicitElement{{Kind: "exercise", ExerciseID: "pull-up", Label: "pull-up"}},
	}
	got = evalScoreRun("test", absentCell, 1, training, steps, pool, 0, true, nil)
	if got.ADH != 0 || got.Adherence[0].Reason != "absent without recorded reason" {
		t.Errorf("absent exercise: M-ADH = %v reason = %q, want 0/absent without recorded reason", got.ADH, got.Adherence[0].Reason)
	}
}

// TestEvalRealPatternCoverage guards the cycle 020 M-PATTERN metric:
// real movement-pattern coverage on the work selection, counting
// only the 9 true movement patterns. Bucket labels (Isolation,
// Cardio, Core, Mobility, Stretch) stay stored but do not count, an
// exercise with no field contributes nothing, and the metric never
// enters the score.
func TestEvalRealPatternCoverage(t *testing.T) {
	pool := []model.Exercise{
		{ID: "push-up", MovementPattern: []string{"Push"}},
		{ID: "pull-up", MovementPattern: []string{"Pull"}},
		{ID: "air-squat", MovementPattern: []string{"Squat"}},
		{ID: "curl", MovementPattern: []string{"Isolation"}},
		{ID: "treadmill-run", MovementPattern: []string{"Cardio"}},
		{ID: "hybrid", MovementPattern: []string{"Push", "Plyometric"}},
		{ID: "unfielded"},
	}
	cases := []struct {
		name     string
		selected map[string]bool
		want     []string
		coverage float64
	}{
		{"empty selection", map[string]bool{}, nil, 0},
		{"one true pattern", map[string]bool{"push-up": true}, []string{"Push"}, 1.0 / 9.0},
		{"bucket labels do not count", map[string]bool{"curl": true, "treadmill-run": true}, nil, 0},
		{"hybrid counts both", map[string]bool{"hybrid": true}, []string{"Plyometric", "Push"}, 2.0 / 9.0},
		{"unknown ids ignored", map[string]bool{"push-up": true, "nope": true}, []string{"Push"}, 1.0 / 9.0},
		{"unfielded contributes nothing", map[string]bool{"unfielded": true}, nil, 0},
		{"three patterns", map[string]bool{"push-up": true, "pull-up": true, "air-squat": true}, []string{"Pull", "Push", "Squat"}, 3.0 / 9.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			covered, coverage := evalRealPatternCoverage(pool, tc.selected)
			if !reflect.DeepEqual(covered, tc.want) {
				t.Errorf("covered = %v, want %v", covered, tc.want)
			}
			if math.Abs(coverage-tc.coverage) > 1e-9 {
				t.Errorf("coverage = %v, want %v", coverage, tc.coverage)
			}
		})
	}

	// End to end on the 282a2ed9 fixture: selection push-up,
	// band-chest-fly, barbell-standing-overhead-press,
	// band-bent-over-hip-extension. With the pool carrying the
	// mapped patterns (Push, Isolation, Push, Hinge) the metric
	// reports 2/9 (Hinge, Push); the Isolation label does not
	// count. The M-PAT proxy is untouched at 0.5.
	fixtures := evalFixtures()
	week := evalFixtureWeek(t)
	patterned := evalFixturePool()
	patterns := map[string][]string{
		"push-up": {"Push"}, "band-chest-fly": {"Isolation"},
		"barbell-standing-overhead-press": {"Push"},
		"band-bent-over-hip-extension":    {"Hinge"},
	}
	for i := range patterned {
		patterned[i].MovementPattern = patterns[patterned[i].ID]
	}
	d282 := evalScoreRun("baseline-14-12", evalFixtureCell(fixtures[4]), 1,
		evalFixtureTraining(t, fixtures[4]), evalFixtureSteps(t, fixtures[4]), patterned, week.Value, week.NA, nil)
	if math.Abs(d282.PatternCoverage-2.0/9.0) > 1e-9 {
		t.Errorf("282a2ed9 M-PATTERN = %v, want 2/9", d282.PatternCoverage)
	}
	if !reflect.DeepEqual(d282.PatternsCovered, []string{"Hinge", "Push"}) {
		t.Errorf("282a2ed9 patterns covered = %v, want [Hinge Push]", d282.PatternsCovered)
	}
	if math.Abs(d282.PAT-0.5) > 1e-9 {
		t.Errorf("282a2ed9 M-PAT proxy = %v, want 0.5 (unchanged)", d282.PAT)
	}

	// Before state: the same fixture on the unpatterned pool reports
	// zero, not an error: a pool without the field is measurable as
	// uncovered, which is what the Fase 0 baseline was.
	plain := evalScoreRun("baseline-14-12", evalFixtureCell(fixtures[4]), 1,
		evalFixtureTraining(t, fixtures[4]), evalFixtureSteps(t, fixtures[4]), evalFixturePool(), week.Value, week.NA, nil)
	if plain.PatternCoverage != 0 || len(plain.PatternsCovered) != 0 {
		t.Errorf("282a2ed9 unpatterned M-PATTERN = %v %v, want 0 []", plain.PatternCoverage, plain.PatternsCovered)
	}
}
