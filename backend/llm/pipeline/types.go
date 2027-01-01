// package pipeline defines intermediate types for the training generation DAG.
// these are internal to the LLM pipeline — not DB models, not DTOs.
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// GenerationStep identifies a DAG node for progress reporting.
// the app maps these to localized strings client-side.
type GenerationStep string

const (
	StepDeriveParams     GenerationStep = "DERIVE_PARAMS"
	StepAnalyzeRecovery  GenerationStep = "ANALYZE_RECOVERY"
	StepReviewHistory    GenerationStep = "REVIEW_HISTORY"
	StepCheckConstraints GenerationStep = "CHECK_CONSTRAINTS"
	StepPickType         GenerationStep = "PICK_TYPE"
	StepPickStrategy     GenerationStep = "PICK_STRATEGY"
	StepTargetMuscles    GenerationStep = "TARGET_MUSCLES"
	// StepHarnessLoop is the agentic tool loop of standard
	// training generation (cycle 065): one model loop replacing
	// the strategy, selection, load, and creative nodes. Its
	// step carries the full tool trace; the draft parts ride
	// the strategy, selection, load, and copy steps.
	StepHarnessLoop     GenerationStep = "HARNESS_LOOP"
	StepSelectExercises GenerationStep = "SELECT_EXERCISES"
	StepProgramLoad     GenerationStep = "PROGRAM_LOAD"
	StepSelectPoses     GenerationStep = "SELECT_POSES"
	StepProgramFlow     GenerationStep = "PROGRAM_FLOW"
	StepWriteCopy       GenerationStep = "WRITE_COPY"
	StepStructure       GenerationStep = "STRUCTURE"
	StepRefineTraining  GenerationStep = "REFINE_TRAINING"
	// StepDeterministicGate and StepAdversarialJudge are the final
	// adversarial step (cycle 023): the deterministic post-checks
	// and the cross-family judge that runs behind them. They run
	// in the service layer, after the DAG, once per attempt.
	StepDeterministicGate GenerationStep = "DETERMINISTIC_GATE"
	StepAdversarialJudge  GenerationStep = "ADVERSARIAL_JUDGE"
	// StepFinalizationRestart records the decision-model ranking
	// that picks the DAG node a finalization loop-back restarts
	// from, with the full probability ranking behind the choice.
	StepFinalizationRestart GenerationStep = "FINALIZATION_RESTART"
)

// FinalizationNotice tells the client why a finished attempt went
// back: the finalization step (deterministic gate or adversarial
// judge) rejected it, and the generation restarts from RestartStep
// instead of from the beginning. The app renders the reason in its
// own language from Criterion; Severity and ResponsibleStep name
// the finding that blocked, Attempt the attempt that failed and
// NextAttempt the one about to run. Criterion is a judge criterion
// or "deterministic_gate" for a gate rejection.
type FinalizationNotice struct {
	Criterion       string `json:"criterion"`
	Severity        string `json:"severity"`
	ResponsibleStep string `json:"responsible_step"`
	RestartStep     string `json:"restart_step"`
	Attempt         int    `json:"attempt"`
	NextAttempt     int    `json:"next_attempt"`
}

// ProgressEvent is one generation progress report: a DAG node
// completed, or a finalization rejection carrying its notice. A
// notice event names the finalization step that failed in Step.
type ProgressEvent struct {
	Step   GenerationStep      `json:"step"`
	Notice *FinalizationNotice `json:"notice,omitempty"`
}

// JudgeCriterion identifies one binary criterion of the adversarial
// judge (cycle 023, Q-002). The judge answers each criterion with
// the probability that the generation violates it; code turns the
// probability into a finding at the criterion threshold.
type JudgeCriterion string

const (
	// CriterionConflictMitigation: a surfaced or recorded conflict
	// is mitigated in the program itself, not only mentioned in
	// the copy.
	CriterionConflictMitigation JudgeCriterion = "conflict_mitigation"
	// CriterionExplicitAdherence: every explicit element of the
	// request is present, or its absence is recorded with a
	// reason, paraphrased elements included.
	CriterionExplicitAdherence JudgeCriterion = "explicit_adherence"
	// CriterionCopyTruth: the copy claims match the program.
	CriterionCopyTruth JudgeCriterion = "copy_truth"
	// CriterionSessionCoherence: the work phase contains training
	// work in a sensible order.
	CriterionSessionCoherence JudgeCriterion = "session_coherence"
)

// JudgeFinding is one failed judge criterion (cycle 023, R4): the
// criterion, the violation probability the judge returned, the
// threshold it crossed, the severity, the step responsible for the
// fix, and the actionable fix the loop-back hands to that step.
// Residual marks a finding that survives to the served training:
// the cap was reached, or a soft pin outranked the finding. A
// residual is recorded, never silent.
type JudgeFinding struct {
	Criterion       JudgeCriterion `json:"criterion"`
	Probability     float64        `json:"probability"`
	Threshold       float64        `json:"threshold"`
	Severity        string         `json:"severity"` // blocker, major, minor
	ResponsibleStep string         `json:"responsible_step"`
	Fix             string         `json:"fix"`
	Residual        bool           `json:"residual,omitempty"`
	ResidualReason  string         `json:"residual_reason,omitempty"`
}

// DerivedParams is the output of the free text param derivation node.
// deduced from the user's free text (and any linked articles), these stand in
// for the classic tuning knobs of a guided request. the embedded summary
// carries the compact schema of the requested program, and flows downstream
// to the strategy and muscle nodes. the session length is not derived: it is
// computed deterministically from the generated program.
type DerivedParams struct {
	Summarizable
	Methodology        string   `json:"methodology"`
	Goals              []string `json:"goals"`
	Muscles            []string `json:"muscles"`
	Equipment          []string `json:"equipment"`
	SkipWarmupCooldown bool     `json:"skip_warmup_cooldown"`
	// Type is the deduced training Type, one of the vocabulary IDs
	// in knowledge/features/types.json. Empty means the request
	// says nothing about the Type.
	Type string `json:"type"`
	// Flags are the deduced transversal traits, vocabulary IDs from
	// knowledge/features/flags.json.
	Flags           []string `json:"flags"`
	ExplicitProgram bool     `json:"explicit_program"`
	// Movements are the program's exercises in the request's own vocabulary
	// ("pull-up", "push-up"); populated only when the request pins a concrete
	// set, and matched against the exercise catalog downstream — never IDs
	Movements []string `json:"movements"`
	// ProgramText is the linked text of the single program the session
	// follows when the source carried several distinct programs: the one
	// segment downstream nodes should treat as the requested program,
	// instead of the whole article. Empty when no choice was made.
	ProgramText string `json:"program_text,omitempty"`
	// Elements are the explicit elements the composed prompt parts
	// name (cycle 022, R3): opener and named exercises, muscle
	// focus, methodology asks, each with its source part and rank.
	// Exercise elements become soft pins downstream.
	Elements []ExplicitElement `json:"elements,omitempty"`
	// Constraints are the structured prompt constraints
	// (cycle 052): the muscle subset scope and numeric caps
	// extraction derived, schema declared in
	// knowledge/features/prompt_constraints.json.
	Constraints PromptConstraints `json:"constraints,omitempty"`
}

// PromptCap is one numeric maximum the prompt asks for
// (cycle 052): kind sets, rounds, reps or exercises, the
// verbatim mention it came from, and its part rank. A cap
// narrows the declared methodology range by intersection
// and never widens it.
type PromptCap struct {
	Kind    string `json:"kind"`
	Max     int    `json:"max"`
	Mention string `json:"mention,omitempty"`
	Source  string `json:"source"`
	Rank    int    `json:"rank"`
}

// PromptConstraints is the structured constraint record one
// generation enforces (cycle 052). SubsetMode is exclusive
// or emphasis, empty when the prompt names no subset;
// SubsetMuscles are its canonical groups. Caps are the
// numeric maxima, one per kind after rank resolution.
type PromptConstraints struct {
	SubsetMode    string      `json:"subset_mode,omitempty"`
	SubsetMuscles []string    `json:"subset_muscles,omitempty"`
	Caps          []PromptCap `json:"caps,omitempty"`
}

// ExclusiveSubset is the subset set when the mode is
// exclusive, nil otherwise.
func (c PromptConstraints) ExclusiveSubset() map[string]bool {
	if c.SubsetMode != "exclusive" || len(c.SubsetMuscles) == 0 {
		return nil
	}
	subset := make(map[string]bool, len(c.SubsetMuscles))
	for _, muscle := range c.SubsetMuscles {
		subset[muscle] = true
	}
	return subset
}

// Cap returns the maximum of one cap kind, zero when the
// prompt set none.
func (c PromptConstraints) Cap(kind string) int {
	for _, cap := range c.Caps {
		if cap.Kind == kind {
			return cap.Max
		}
	}
	return 0
}

// RepeatsCap is the sets/rounds maximum: both kinds bound
// block repeats, the tighter one wins.
func (c PromptConstraints) RepeatsCap() int {
	cap := c.Cap("sets")
	if rounds := c.Cap("rounds"); rounds > 0 && (cap == 0 || rounds < cap) {
		cap = rounds
	}
	return cap
}

// ExplicitElement is one explicit ask extracted from a prompt part
// (cycle 022, R3). Kind is opener, exercise, muscle, methodology or
// exclusion (a negated ask: "no cardio today"). Source is the part
// it came from: request (rank 2, the sticky prompt lives inside it)
// or gym (rank 1). An explicit program outranks both (rank 3) and
// never produces elements: its movements are already literal pins.
// Name carries the catalog name for a matched exercise element, the
// user's own words for an unmatched one; Matched says which.
type ExplicitElement struct {
	Kind string `json:"kind"`
	// Mention is the verbatim text the extraction model quoted from
	// the prompt part; Name is the catalog name correlation bound it
	// to (the mention itself when nothing bound).
	Mention      string               `json:"mention,omitempty"`
	Name         string               `json:"name,omitempty"`
	ExerciseID   string               `json:"exercise_id,omitempty"`
	EquipmentID  string               `json:"equipment_id,omitempty"`
	Muscle       string               `json:"muscle,omitempty"`
	Methodology  string               `json:"methodology,omitempty"`
	Pattern      string               `json:"pattern,omitempty"`
	Alternatives []ElementAlternative `json:"alternatives,omitempty"`
	Source       string               `json:"source"`
	Rank         int                  `json:"rank"`
	Minutes      int                  `json:"minutes,omitempty"`
	// WeightKg is the kilogram dose the part states for this
	// element (cycle 085), zero when none is stated. It prices
	// the explicit load target; a contraindicated pattern
	// withholds it with a recorded conflict.
	WeightKg float64 `json:"weight_kg,omitempty"`
	OnlyAsk  bool    `json:"only_ask,omitempty"`
	// Scope is the subset scope of a muscle element
	// (cycle 052): exclusive or emphasis, empty otherwise.
	Scope   string `json:"scope,omitempty"`
	Matched bool   `json:"matched,omitempty"`
}

// ElementAlternative is one alternative mention of an element ("a
// or b"): correlation binds each alternative on its own, resolution
// pins the first servable one in mention order.
type ElementAlternative struct {
	Mention     string `json:"mention"`
	Name        string `json:"name,omitempty"`
	ExerciseID  string `json:"exercise_id,omitempty"`
	EquipmentID string `json:"equipment_id,omitempty"`
	Matched     bool   `json:"matched,omitempty"`
}

// AliasCandidate is one knowledge row a mention correlates with:
// an exercise, equipment, muscle or methodology alias row with its
// embedding score. Served carries the exercises an equipment
// candidate serves (gentlest first, capped), ServedCount their
// total, so a generic equipment mention can bind to the work it
// names when it names little enough of it.
type AliasCandidate struct {
	Area        string
	ID          string
	Name        string
	Text        string
	Score       float64
	Equipment   []string
	Patterns    []string
	Muscles     []string
	Difficulty  int
	ServedCount int
	Served      []AliasCandidate
}

// MentionCorrelator correlates verbatim mentions against the
// knowledge alias rows, batch-embedding the mentions and returning
// top candidates per mention across every area.
type MentionCorrelator func(ctx context.Context, mentions []string) (map[string][]AliasCandidate, error)

// ConflictRecord is one explicit element meeting an opponent
// mechanism (cycle 022, R5): the Type filter, the contraindication
// filter, the reservation, a hard floor, or a higher-rank element.
// Winner is prompt, filter or hard_floor. A win or loss without a
// record is a defect, measured as a silent win.
type ConflictRecord struct {
	Element string `json:"element"`
	// Mention is the user's own words for the element, when
	// extraction quoted them (cycle 041): copy renders the
	// mention, never the canonical catalog name alone. Muscle
	// is the canonical muscle identity a muscle record claims,
	// so copy reconciliation can verify it against the program.
	Mention    string `json:"mention,omitempty"`
	Muscle     string `json:"muscle,omitempty"`
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	Rank       int    `json:"rank"`
	Opponent   string `json:"opponent"`
	Winner     string `json:"winner"`
	Reason     string `json:"reason"`
	ExerciseID string `json:"exercise_id,omitempty"`
	// MissingEquipment names the declared-equipment items the
	// element's exercise needs and the gym does not declare
	// (cycle 083), and ReplacementID/Name the substitute a
	// hard floor chose. Additive: absent outside an equipment
	// conflict.
	MissingEquipment []string `json:"missing_equipment,omitempty"`
	ReplacementID    string   `json:"replacement_id,omitempty"`
	ReplacementName  string   `json:"replacement_name,omitempty"`
}

// Summarizable is the embedded base for all pipeline node outputs.
// embed it in any response struct to get a Summary field.
type Summarizable struct {
	Summary string `json:"summary"` // one-liner for the creative copy node
}

// HealthAssessment is the output of the health assessment node.
// quantifies how recovery status should influence training design.
type HealthAssessment struct {
	Summarizable
	VolumeModifier    float64 `json:"volume_modifier"`    // 0.0-1.0, 1.0 = no reduction
	IntensityModifier float64 `json:"intensity_modifier"` // 0.0-1.0, 1.0 = no reduction
	ExtendWarmup      bool    `json:"extend_warmup"`
	Rationale         string  `json:"rationale"` // internal, not user-facing
	// RecoveryScore is the judged rubric position (cycle
	// 082): 0 fully recovered, higher worse. Nil when no
	// snapshot was judged, so absent data never reads as a
	// fresh score. Finalization reads it for the fresh gate.
	RecoveryScore *float64 `json:"recovery_score,omitempty"`
}

// ProgressionSignal captures a single feedback-driven adjustment from history.
// From is the proposed dose the rating rates; To is the dose
// the next proposal anchors at. For a rating the user already
// corrected in the gym, To is the performed dose (cycle 035).
type ProgressionSignal struct {
	ExerciseID   string      `json:"exercise_id"`
	Action       string      `json:"action"` // increase_weight, decrease_weight, increase_reps, decrease_reps, decrease_duration, replace, add_modifier, deload
	FromWeight   FlexFloat64 `json:"from_weight,omitempty"`
	ToWeight     FlexFloat64 `json:"to_weight,omitempty"`
	FromReps     int         `json:"from_reps,omitempty"`
	ToReps       int         `json:"to_reps,omitempty"`
	FromDuration int         `json:"from_duration,omitempty"`
	ToDuration   int         `json:"to_duration,omitempty"`
	Signal       string      `json:"signal"` // the feedback that triggered it (too_easy, too_hard, impossible)
}

var flexFloatPrefix = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)`)

// FlexFloat64 unmarshals a JSON number or a string carrying a numeric value
// with an optional unit suffix (e.g. "5kg", "7.5 kg"), because LLM nodes
// occasionally emit weights as labeled strings instead of bare numbers.
type FlexFloat64 float64

// UnmarshalJSON implements json.Unmarshaler.
func (f *FlexFloat64) UnmarshalJSON(data []byte) error {
	var num float64
	if err := json.Unmarshal(data, &num); err == nil {
		*f = FlexFloat64(num)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("flex float: expected number or string, got %s", strings.TrimSpace(string(data)))
	}
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	num, err := strconv.ParseFloat(flexFloatPrefix.FindString(s), 64)
	if err != nil {
		return fmt.Errorf("flex float: no numeric value in %q", s)
	}
	*f = FlexFloat64(num)
	return nil
}

// LoadAnchor is one exercise's extracted load facts from
// history (cycle 037): the last performed dose the next
// proposal anchors at, the latest rating with the proposed
// dose it rates and the dose performed under it, and how many
// unmitigated impossible ratings stand. Extraction reads the
// long anchor window (cycle 079): AgeDays is the whole days
// since the performed dose, or since the rating or proposal
// when nothing was performed, and DecayFactor is the time
// decay the pricing applies to the anchored target. A rating
// over 90 days degrades to unrated at extraction and the
// impossible count reads only ratings at most 90 days old.
// Extraction only; the load target arithmetic reads the
// declared knowledge rules.
type LoadAnchor struct {
	ExerciseID string `json:"exercise_id"`
	// Performed reports a performed dose exists, weighted or
	// bodyweight repetitions at weight zero (cycle 064).
	Performed  bool    `json:"performed"`
	LastWeight float64 `json:"last_weight,omitempty"`
	LastReps   int     `json:"last_reps,omitempty"`
	// Rating is the latest difficulty rating, empty unrated.
	// It rates ProposedWeight, never the performed dose.
	Rating         string  `json:"rating,omitempty"`
	ProposedWeight float64 `json:"proposed_weight,omitempty"`
	ProposedReps   int     `json:"proposed_reps,omitempty"`
	ActualWeight   float64 `json:"actual_weight,omitempty"`
	ActualReps     int     `json:"actual_reps,omitempty"`
	// Reduced reports the performed dose was already below
	// the proposed dose: the rating correction stands and
	// charges nothing further (cycle 035).
	Reduced bool `json:"reduced,omitempty"`
	// ImpossibleCount counts unmitigated impossible ratings:
	// the first recalibrates, a repeat avoids (cycle 037).
	ImpossibleCount int `json:"impossible_count,omitempty"`
	// AgeDays and DecayFactor carry the anchor age and its
	// time decay (cycle 079). DecayFactor zero means the
	// anchor predates the field and prices undecayed.
	AgeDays     int     `json:"age_days,omitempty"`
	DecayFactor float64 `json:"decay_factor,omitempty"`
	// CapacityWeightKg is the pre-scaling weight of a scaled
	// serve performed as served (cycle 085): the capacity the
	// brake hid, so the anchor does not ratchet down. Zero
	// when no scaled serve stands behind the anchor.
	CapacityWeightKg float64 `json:"capacity_weight_kg,omitempty"`
}

// LoadTarget is one exact load prescription extracted for the
// load node (cycles 037, 054): the weight and reps the prompt
// states unchanged for the exercise, the knowledge load class
// that priced the step, and the kind of call (anchor,
// progress, increase, decrease, recalibrate, prior). A
// duration-kind target carries Reps 0: the weight is exact
// and the dose is duration. A bodyweight target (cycle 064)
// carries WeightKg 0 and no class: the repetitions are exact
// and the dose is the repetition progression. An anchored
// target records its provenance (cycle 079): the anchor age,
// the decay factor applied, and the weight before decay, so
// a decayed serve never reads as a capability drop.
type LoadTarget struct {
	ExerciseID string  `json:"exercise_id"`
	ClassID    string  `json:"class_id"`
	Kind       string  `json:"kind"`
	WeightKg   float64 `json:"weight_kg"`
	Reps       int     `json:"reps"`
	// AnchorAgeDays, DecayFactor, and PreDecayWeightKg are
	// set on anchored targets only; prior targets carry none.
	AnchorAgeDays    int     `json:"anchor_age_days,omitempty"`
	DecayFactor      float64 `json:"decay_factor,omitempty"`
	PreDecayWeightKg float64 `json:"pre_decay_weight_kg,omitempty"`
	// PreScalingWeightKg and ScalingReason record a serve a
	// scaling brake cut below the priced target (cycle 085):
	// the weight before the brake and the brake that cut it,
	// so the next anchor tells a braked serve from a
	// capability drop. Both empty on an unbraked serve.
	PreScalingWeightKg float64 `json:"pre_scaling_weight_kg,omitempty"`
	ScalingReason      string  `json:"scaling_reason,omitempty"`
}

// HistoryAnalysis is the output of the history analysis node.
type HistoryAnalysis struct {
	Summarizable
	Progressions   []ProgressionSignal `json:"progressions"`
	Anchors        []LoadAnchor        `json:"anchors,omitempty"`
	AvoidExercises []string            `json:"avoid_exercises"` // exercises rated impossible repeatedly or consistently too_hard
	RecentNames    []string            `json:"recent_names"`    // training names to avoid reusing
}

// ConstraintExtraction is the output of the constraint extraction node.
type ConstraintExtraction struct {
	Summarizable
	ContraindicatedPatterns []string `json:"contraindicated_patterns"` // movement patterns to avoid (e.g. "overhead press", "high-impact jumping")
	Accommodations          []string `json:"accommodations"`           // modifications to apply (e.g. "reduce range of motion on squats")
}

// Strategy is the output of the strategy node.
type Strategy struct {
	Summarizable
	Methodology       string `json:"methodology"` // chosen methodology ID
	MethodologyReason string `json:"methodology_reason"`
	VolumeTarget      string `json:"volume_target"`    // low, moderate, high
	IntensityTarget   string `json:"intensity_target"` // low, moderate, high
	// Slots is the priced-slot budget the strategy node spent
	// (cycle 021, R1): the duration converted to priced slots
	// before any exercise was chosen. Code computes it, the model
	// only reads it; it is recorded in the step so the budget the
	// methodology was chosen against stays reviewable.
	Slots      []float64 `json:"slots,omitempty"`
	SlotMargin int       `json:"slot_margin,omitempty"` // minutes held back from the budget
	// FactIDs are the mapped facts this node cited as used
	// (cycle 024); code resolves them against the injected set.
	FactIDs []string `json:"fact_ids,omitempty"`
}

// MuscleTargeting is the output of the muscle targeting node.
// decides which muscles the session emphasizes, which it maintains, and which it rests.
type MuscleTargeting struct {
	Summarizable
	PrimaryMuscles   []string `json:"primary_muscles"`             // high-volume emphasis
	SecondaryMuscles []string `json:"secondary_muscles,omitempty"` // maintenance volume
	AvoidMuscles     []string `json:"avoid_muscles,omitempty"`     // muscles to rest for the session
	Rationale        string   `json:"rationale"`                   // internal, not user-facing
	// Scores carries the Jev emphasis score per muscle the node judged
	// on: a muscle is a primary at 1.5 and above. It is in-memory only
	// (json:"-"): the persisted TARGET_MUSCLES step already records the
	// scores, and the selection node needs them to guarantee that every
	// Jev primary leaves the selection with a primary exercise.
	Scores map[string]float64 `json:"-"`
	// Fallback names the deterministic rule that fixed the primaries
	// when Jev returned none (cycle 021, R4): "user-muscles" when the
	// user's requested muscles outranked the scores,
	// "top-score-within-0.15" otherwise. Empty when Jev named a
	// primary itself. The rule is also recorded in the step notes:
	// a fallback is never silent.
	Fallback string `json:"fallback,omitempty"`
}

// SelectedExercise is a single exercise picked by the exercise selection node.
type SelectedExercise struct {
	ExerciseID string `json:"exercise_id"`
	Rationale  string `json:"rationale"` // brief reason for selection
	Phase      string `json:"phase"`     // warmup, work, cooldown
}

// ExcludedExercise is a pool exercise the selection node consciously left out.
type ExcludedExercise struct {
	ExerciseID string `json:"exercise_id"`
	Reason     string `json:"reason"` // brief reason for exclusion (contraindicated, recent, avoid-list, coverage)
}

// ExerciseSelection is the output of the exercise selection node.
type ExerciseSelection struct {
	Summarizable
	Exercises []SelectedExercise `json:"exercises"`
	Excluded  []ExcludedExercise `json:"excluded,omitempty"`
	// Deterministic records (cycle 021): what the reservation, the
	// compensation and the cleanup did to the model's selection, in
	// the step that applied them. A reserved slot that could not be
	// filled is reported here, never silently dropped.
	Reservations  []ReservationRecord  `json:"reservations,omitempty"`
	Compensations []CompensationRecord `json:"compensations,omitempty"`
	Cleanup       []string             `json:"cleanup,omitempty"`
	// Elements and Conflicts are the explicit-element extraction
	// and its conflict records (cycle 022, R3/R5), recorded in the
	// selection step so the trajectory shows what the prompt asked
	// for, what opposed it, and who won.
	Elements  []ExplicitElement `json:"elements,omitempty"`
	Conflicts []ConflictRecord  `json:"conflicts,omitempty"`
	// Constraints records the structured prompt constraints
	// the DAG enforced (cycle 052), so the gate and judge
	// read the same record.
	Constraints PromptConstraints `json:"constraints,omitempty"`
	// FeedbackReasons are the deterministic decision reasons of
	// the per-muscle feedback effects that applied (cycle 025,
	// R6), recorded in the selection step so copy and judge read
	// the same record. No applied effect, no line.
	FeedbackReasons []DecisionReason `json:"feedback_reasons,omitempty"`
	// Survivals are the load-time survival appends (cycle 050):
	// every deterministic block restored after load programming,
	// and every append refused with its named reason. No append
	// and no refusal is silent.
	Survivals []SurvivalRecord `json:"survivals,omitempty"`
	// EffectiveBlockShape is the block shape finalization
	// judged against (cycle 071): the declared range capped
	// at the servable work pool, recorded code-side only so
	// the service gate extraction reads the identical range.
	// Absent on an explicit program, an undeclared shape, and
	// trajectories recorded before the record existed; the
	// declared extraction stands there.
	EffectiveBlockShape *BlockShapeRecord `json:"effective_block_shape,omitempty"`
	// ExplicitProgram records that the session is a literal
	// user program (cycle 075): it carries its own session
	// length, unscaled and unbounded by the requested
	// duration. Code-written over whatever the draft
	// carried, on the selection step only, so trajectory
	// readers see the classification the generation ran
	// under. Absent means not explicit, which also reads
	// trajectories recorded before the record existed.
	ExplicitProgram bool     `json:"explicit_program,omitempty"`
	FactIDs         []string `json:"fact_ids,omitempty"`
}

// BlockShapeRecord is the effective block shape of one
// generation (cycle 071): activities per block and repeats
// after the servable-pool cap, with the pool size the cap
// read and the largest block the pattern rules admitted from
// it (cycle 074). The repeats range is the effective range
// before any prompt cap narrows it, so the cap still wins
// downstream.
type BlockShapeRecord struct {
	ActivitiesMin int `json:"activities_min"`
	ActivitiesMax int `json:"activities_max"`
	RepeatsMin    int `json:"repeats_min,omitempty"`
	RepeatsMax    int `json:"repeats_max,omitempty"`
	ServablePool  int `json:"servable_pool"`
	FeasibleBlock int `json:"feasible_block,omitempty"`
}

// ReservationRecord is one coverage slot booked before selection
// (cycle 021, R2/R9) and how it was filled.
type ReservationRecord struct {
	Muscle     string `json:"muscle,omitempty"`  // reserved muscle group, "" for a pattern slot
	Pattern    string `json:"pattern,omitempty"` // reserved movement pattern, "" for a muscle slot
	Reason     string `json:"reason"`            // jev-primary, user-muscle, derived-muscle, challenge-primary, challenge-emphasis, coverage, pattern
	ExerciseID string `json:"exercise_id,omitempty"`
	// Extra marks a challenge-emphasis slot booked on top of a
	// muscle another tier already booked (cycle 025): it is
	// filled only by a second distinct primary exercise for the
	// muscle, never by the coverage the first slot already had.
	Extra  bool   `json:"extra,omitempty"`
	Filled bool   `json:"filled"`
	Note   string `json:"note,omitempty"` // why an unfilled slot stayed empty
}

// CompensationRecord is one deterministic repair after the
// contraindication filter removed a selected exercise (cycle 021,
// R3): a same-pattern substitute, or a reallocation of the freed
// slot to a surviving group when the muscle must rest.
type CompensationRecord struct {
	RemovedExerciseID string `json:"removed_exercise_id"`
	Muscle            string `json:"muscle"`
	Kind              string `json:"kind"` // substitute, reallocation, unfilled
	ExerciseID        string `json:"exercise_id,omitempty"`
	Pattern           string `json:"pattern,omitempty"`
	Note              string `json:"note,omitempty"`
}

// SurvivalRecord is one load-time survival decision (cycle 050):
// a deterministic append that restored a booked exercise after
// load programming, or a refused append. A refusal names why the
// append would have served an invalid or contraindicated
// activity, so the coverage loss is recorded, never silent.
type SurvivalRecord struct {
	Muscle     string `json:"muscle,omitempty"`
	ExerciseID string `json:"exercise_id"`
	Kind       string `json:"kind"` // appended, unfilled
	Note       string `json:"note,omitempty"`
}

// ProgrammedActivity is a fully specified activity from the load programming node.
type ProgrammedActivity struct {
	ExerciseID string   `json:"exercise_id"`
	Reps       int      `json:"reps"`
	Duration   int      `json:"duration"` // seconds
	WeightKg   float64  `json:"weight_kg"`
	Rest       int      `json:"rest"` // seconds
	Modifiers  []string `json:"modifiers"`
}

// ProgrammedBlock is a group of activities with repeat count.
type ProgrammedBlock struct {
	Activities []ProgrammedActivity `json:"activities"`
	Repeats    int                  `json:"repeats"`
	Rest       int                  `json:"rest"` // seconds between repeats
}

// ProgrammedRoutine is a named routine (warmup/work/cooldown) with blocks.
type ProgrammedRoutine struct {
	Type   string            `json:"type"` // warmup, work, cooldown
	Blocks []ProgrammedBlock `json:"blocks"`
	Rest   int               `json:"rest"` // seconds after routine
}

// LoadProgramming is the output of the load programming node.
type LoadProgramming struct {
	Summarizable
	Routines    []ProgrammedRoutine `json:"routines"`
	FactIDs     []string            `json:"fact_ids,omitempty"`     // mapped facts cited as used
	FactIndices []int               `json:"fact_indices,omitempty"` // legacy index citations, resolved then dropped
	// LoadTargets records the exact targets extraction priced
	// for the node (cycle 054): written by code after the
	// model answers, never by the model, so the deterministic
	// gate reads the same record the prompt carried.
	LoadTargets []LoadTarget `json:"load_targets,omitempty"`
}

// DecisionReason is one reason line for the creative copy node: the
// decision that ran, the factor Jev chose for it (or the code fact
// behind a decision no model judged), and the state text filling the
// fixed template the creative prompt renders it through. Factor ""
// means a code fact, not a Jev judgment. The trail is built from the
// recorded trajectory steps, never recomputed.
type DecisionReason struct {
	Decision string `json:"decision"` // methodology, type, recovery, pattern, targeting, strategy, feedback-*
	Subject  string `json:"subject"`  // what was decided: methodology ID, Type ID, pattern phrase
	Factor   string `json:"factor"`   // why factor ID, or "" for a code fact
	Detail   string `json:"detail"`   // state text filling the fixed template
}

// code-fact factors: a decision no model judged, stated as a fact.
const (
	// WhyFactorPreselected marks a choice the user made: methodology
	// or Type set on the request before generation.
	WhyFactorPreselected = "preselected"
	// WhyFactorDerived marks a choice the derivation made but whose
	// why-answer was not recorded (a derivation done upfront without
	// its step): the derivation itself is the fact.
	WhyFactorDerived = "derived"
	// WhyFactorOnlyServable marks a Type picked in code because it
	// was the only Type the exercise pool could serve.
	WhyFactorOnlyServable = "only-servable"
	// WhyFactorStrategyChoice marks a methodology the strategy step
	// itself chose: no derivation ran and the user preselected none.
	WhyFactorStrategyChoice = "strategy-choice"
)

// SelectedPose is a single pose picked by the flow pose selection node.
// the array order is the flow sequence order: a flow is one continuous
// sequence, so there is no phase split like the training selection has.
type SelectedPose struct {
	ExerciseID string `json:"exercise_id"`
	Rationale  string `json:"rationale"` // brief reason for selection
}

// PoseSelection is the output of the flow pose selection node.
type PoseSelection struct {
	Summarizable
	Poses    []SelectedPose     `json:"poses"`
	Excluded []ExcludedExercise `json:"excluded,omitempty"`
	FactIDs  []string           `json:"fact_ids,omitempty"`
}

// CreativeCopy is the output of the creative copy node.
type CreativeCopy struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// NodeFactCaps is the per-node mapped-fact cap (cycle 024,
// Q-006): pinned core plus semantic ranking inside the node,
// never past the cap. Structure is deterministic and receives
// none; copy and judge receive used claims only. Selection
// carries one more slot since cycle 064: its pinned core grew
// by the continuity fact and the semantic slot stays.
var NodeFactCaps = map[GenerationStep]int{
	StepDeriveParams:     2,
	StepAnalyzeRecovery:  2,
	StepReviewHistory:    2,
	StepCheckConstraints: 2,
	StepPickType:         2,
	StepPickStrategy:     3,
	StepTargetMuscles:    3,
	StepHarnessLoop:      5,
	StepSelectExercises:  5,
	StepProgramLoad:      4,
	StepSelectPoses:      4,
	StepProgramFlow:      4,
	StepWriteCopy:        3,
	StepStructure:        0,
	StepRefineTraining:   3,
}
