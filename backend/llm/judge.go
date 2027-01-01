package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/util"
	"gorm.io/datatypes"
)

// Adversarial final step (cycle 023): a deterministic gate, then a
// cross-family judge. The gate owns what code can express exactly
// (equipment feasibility, hard-constraint violations, coverage as a
// recorded metric). The judge owns the four criteria code cannot
// express (Q-002): conflict mitigation, explicit-element
// adherence, copy truth, session coherence. It blocks from the
// first deploy (Q-008 as amended): a failed criterion becomes a
// structured finding in the retry feedback, the cap serves the
// best attempt with the residual recorded, and a judge failure
// fails the generation closed (Q-005), like every Jev node.
//
// The judge route is Jev first (Q-001): one Decide call per round,
// the four criteria as noul violation questions on one grounded
// state (request, program, copy, conflict records). Jev generates
// no text, so a finding carries criterion, probability and a
// code-written fix, never cited evidence.

// JudgeInput is everything the gate and the judge read about one
// finished attempt. The caller (the service layer, the eval grid)
// assembles it from the request and the recorded steps; the gate
// and the judge never reach back into the DAG.
type JudgeInput struct {
	// ConversationID is the generation conversation identifier,
	// passed explicitly. It reaches the decision provider only
	// when that provider declares the conversation capability.
	ConversationID string
	// Request is the user's own request text (rank 2) and
	// GymPrompt the standing gym part (rank 1, cycle 022).
	Request   string
	GymPrompt string
	// Conditions is the profile condition text (injuries,
	// limitations, conditions), empty when none is recorded.
	Conditions string
	// DurationMinutes is the requested session length.
	DurationMinutes int
	Training        *model.Training
	// Exercises is the catalog view of the program exercises, by
	// ID: names, muscles, equipment and patterns the state and
	// the gate read. An exercise absent from the map is judged
	// by its ID alone.
	Exercises map[string]model.Exercise
	// EquipmentIDs is the declared equipment the session may
	// use, exact flat ids (cycle 034). Empty means
	// unrestricted: the equipment check does not run.
	EquipmentIDs []string
	Elements     []pipeline.ExplicitElement
	Conflicts    []pipeline.ConflictRecord
	// Constraints are the structured prompt constraints
	// (cycle 052) the selection step recorded: subset scope
	// and numeric caps the gate verifies exactly.
	Constraints pipeline.PromptConstraints
	// DecisionReasons are the deterministic feedback-effect
	// reasons (cycle 025, R6): the same record the copy received,
	// grounding copy-truth and conflict-mitigation on what the
	// programme actually changed and why.
	DecisionReasons []pipeline.DecisionReason
	// ContraindicatedPatterns and Accommodations are the
	// CHECK_CONSTRAINTS outcome, as phrases.
	ContraindicatedPatterns []string
	Accommodations          []string
	// ExplicitProgram marks a literal user program: it outranks
	// the contraindication filter and the equipment check, the
	// same exemption the DAG applies.
	ExplicitProgram bool
	// ExplicitPinIDs are the explicit program's pinned exercise
	// IDs (cycle 067): the gate verifies each one is present in
	// the work program, the same presence check the soft pins
	// have. Empty outside an explicit program.
	ExplicitPinIDs []string
	// CardioWorkAllowed is the chosen methodology's knowledge
	// record speaking: cardio-pattern work stations are admitted
	// work there. Absent, an unpinned cardio station in the work
	// phase is unrequested work the gate closes.
	CardioWorkAllowed bool
	// MobilityOnly and LoadedMobilityAllowed are the chosen
	// methodology's mobility admission declaration (cycle 049):
	// flagged mobility work is admitted in a mobility-only
	// methodology, and the loaded class where declared.
	// Anything else in the work phase is phase-migrated work
	// the gate closes.
	MobilityOnly          bool
	LoadedMobilityAllowed bool
	// LoadKind is the load kind the chosen methodology
	// declares in knowledge (cycle 054), and LoadTargets the
	// exact targets extraction priced for the load node,
	// read back from its recorded step. In a duration-kind
	// methodology a weighted work station without a target
	// must emit weight 0; a positive weight there is
	// invented load the gate closes.
	LoadKind    string
	LoadTargets []pipeline.LoadTarget
	// MinCompoundRestSeconds is the compound rest floor the
	// chosen methodology declares, rotation counted. The gate
	// records a below-floor interval as a note; the DAG enforces
	// the floor before the attempt reaches the gate.
	MinCompoundRestSeconds int
	// RestStepSeconds is the rest step the chosen methodology
	// declares in its knowledge record. Zero declares no step
	// and the gate checks nothing.
	RestStepSeconds int
	// ActivitiesPerBlock and BlockRepeats are the effective
	// block shape ranges the caller extracted (cycle 041,
	// cycle 071): the declared knowledge ranges capped at
	// the servable work pool, repeats widened when the pool
	// fell below the declared minimum and prompt caps
	// intersected after. The gate checks the extracted
	// range only and stays generic. A zero range declares
	// no fixed shape and the gate checks nothing for it.
	ActivitiesPerBlock model.CountRange
	BlockRepeats       model.CountRange
	// SelectionSummary is the selection step summary: why the
	// program substitutes or drops an element. It grounds copy
	// claims about a missing element, which the program alone
	// cannot verify.
	SelectionSummary string
	// Available names the work exercises the session could use,
	// so an unavailable-element claim is checkable against fact.
	Available []string
	// UsedKnowledge is the used-claims bubble-up of the attempt
	// (cycle 024, Q-008): the same claims the copy received,
	// capped at render. Injected-but-unused knowledge never
	// reaches the judge, and used knowledge never instructs it
	// to pass.
	UsedKnowledge model.UsedKnowledge
}

// JudgeContextFromSteps reads the judge context the DAG recorded:
// the explicit elements and conflict records of the selection step
// and the contraindicated patterns and accommodations the
// constraint step decided. A step that is absent or unparsable
// contributes nothing; the judge state then says so by omission,
// exactly as the trajectory does.
func JudgeContextFromSteps(steps []model.ModelStep) (elements []pipeline.ExplicitElement, conflicts []pipeline.ConflictRecord, patterns, accommodations []string, summary string, reasons []pipeline.DecisionReason) {
	patternPhrase := make(map[string]string, len(contraindicatedVocabulary))
	for _, item := range contraindicatedVocabulary {
		patternPhrase[item.id] = item.phrase
	}
	accommodationPhrase := make(map[string]string, len(accommodationVocabulary))
	for _, item := range accommodationVocabulary {
		accommodationPhrase[item.id] = item.phrase
	}
	for _, step := range steps {
		switch step.Step {
		case string(pipeline.StepSelectExercises):
			var selection pipeline.ExerciseSelection
			if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &selection); err == nil {
				elements = selection.Elements
				conflicts = selection.Conflicts
				summary = selection.Summary
				reasons = selection.FeedbackReasons
			}
		case string(pipeline.StepCheckConstraints):
			for _, answer := range step.DM.Data().Answers {
				if answer.Kind != string(dm.KindNoul) || answer.Noul < 0.5 {
					continue
				}
				if id, ok := strings.CutPrefix(answer.ID, "pattern:"); ok {
					if phrase, known := patternPhrase[id]; known {
						patterns = append(patterns, phrase)
					}
				}
				if id, ok := strings.CutPrefix(answer.ID, "accommodation:"); ok {
					if phrase, known := accommodationPhrase[id]; known {
						accommodations = append(accommodations, phrase)
					}
				}
			}
		}
	}
	sort.Strings(patterns)
	sort.Strings(accommodations)
	return elements, conflicts, patterns, accommodations, summary, reasons
}

// ConstraintsFromSteps reads the structured prompt
// constraints (cycle 052) the selection step recorded. An
// absent or unparsable step contributes none.
func ConstraintsFromSteps(steps []model.ModelStep) pipeline.PromptConstraints {
	for _, step := range steps {
		if step.Step != string(pipeline.StepSelectExercises) {
			continue
		}
		var selection pipeline.ExerciseSelection
		if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &selection); err == nil {
			return selection.Constraints
		}
	}
	return pipeline.PromptConstraints{}
}

// EffectiveBlockShapeFromSteps reads the effective block
// shape finalization recorded on the selection step
// (cycle 071). An absent or unparsable step, and a record
// with no activities range, contribute none; the declared
// extraction then stands, as on an explicit program and on
// trajectories recorded before the record existed.
func EffectiveBlockShapeFromSteps(steps []model.ModelStep) *pipeline.BlockShapeRecord {
	for _, step := range steps {
		if step.Step != string(pipeline.StepSelectExercises) {
			continue
		}
		var selection pipeline.ExerciseSelection
		if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &selection); err == nil {
			record := selection.EffectiveBlockShape
			if record == nil || record.ActivitiesMax <= 0 {
				return nil
			}
			copied := *record
			return &copied
		}
	}
	return nil
}

// LoadTargetsFromSteps reads the exact load targets the load
// node recorded (cycle 054). An absent or unparsable step
// contributes none; the gate then treats every weighted
// duration-kind station as untargeted.
func LoadTargetsFromSteps(steps []model.ModelStep) []pipeline.LoadTarget {
	for _, step := range steps {
		if step.Step != string(pipeline.StepProgramLoad) {
			continue
		}
		var load pipeline.LoadProgramming
		if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &load); err == nil {
			return load.LoadTargets
		}
	}
	return nil
}

// pinnedExercises returns the soft pins of the attempt: the
// exercise elements that resolved to a catalog exercise. The user
// prompt wins softly (cycle 022): a pin stays in the program, and
// neither the gate nor the judge feedback may undo it silently.
func (in JudgeInput) pinnedExercises() map[string]pipeline.ExplicitElement {
	pins := make(map[string]pipeline.ExplicitElement)
	for _, element := range in.Elements {
		if (element.Kind == "opener" || element.Kind == "exercise" || element.Kind == "finisher") && element.ExerciseID != "" {
			// the same exercise asked at two ranks (today's
			// opener pick inside the gym opener rule) keeps
			// the higher-rank element: its minutes are the
			// explicit ask the gate verifies (cycle 041).
			if existing, known := pins[element.ExerciseID]; !known || element.Rank > existing.Rank {
				pins[element.ExerciseID] = element
			}
		}
	}
	return pins
}

// GateResult is the deterministic gate outcome of one attempt
// (cycle 023, R2/R8): the violations that route the attempt to
// correction without the judge, and the coverage metric recorded
// per generation. Coverage is a metric, never a filter: a low
// coverage records a note and passes.
type GateResult struct {
	Passed     bool     `json:"passed"`
	Violations []string `json:"violations,omitempty"`
	// CoverageGroups is the muscle groups with fractional series
	// on the work load, of the seven canonical groups.
	CoverageGroups     int                `json:"coverage_groups"`
	CoverageFractional map[string]float64 `json:"coverage_fractional"`
	Notes              []string           `json:"notes,omitempty"`
}

// DeterministicGate runs the post-checks code can express exactly
// on a finished attempt: equipment feasibility of the work load
// against the available equipment, and hard-constraint violations
// (a contraindicated pattern or an explicit exclusion present in
// the program). Soft pins and explicit programs keep the
// exemption the DAG gives them: the prompt wins, recorded as a
// conflict upstream, and the gate does not re-litigate it.
func DeterministicGate(in JudgeInput) GateResult {
	result := GateResult{Passed: true, CoverageFractional: map[string]float64{}}
	if in.Training == nil {
		result.Passed = false
		result.Violations = append(result.Violations, "gate: nil training")
		return result
	}
	pins := in.pinnedExercises()
	loadTargeted := make(map[string]bool, len(in.LoadTargets))
	for _, target := range in.LoadTargets {
		loadTargeted[target.ExerciseID] = true
	}
	available := make(map[string]bool, len(in.EquipmentIDs))
	for _, id := range in.EquipmentIDs {
		available[id] = true
	}

	// Coverage metric: fractional series per group on the work
	// load (primary 1.0, secondary 0.5, the scorer convention).
	fractional := make(map[string]float64, len(sevenGroups))
	for _, group := range sevenGroups {
		fractional[group] = 0
	}
	for _, routine := range in.Training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				ex, known := in.Exercises[activity.ExerciseID]
				if !known || len(ex.Muscles) == 0 {
					continue
				}
				series := float64(block.Repeats)
				fractional[ex.Muscles[0]] += series
				for _, secondary := range ex.Muscles[1:] {
					fractional[secondary] += series * 0.5
				}
			}
		}
	}
	result.CoverageFractional = fractional
	for _, group := range sevenGroups {
		if fractional[group] > 0 {
			result.CoverageGroups++
		}
	}
	result.Notes = append(result.Notes, fmt.Sprintf(
		"coverage metric: %d/%d groups with fractional series on the work load (recorded, never a filter)",
		result.CoverageGroups, len(sevenGroups)))

	seen := make(map[string]bool)
	violate := func(violation string) {
		if seen[violation] {
			return
		}
		seen[violation] = true
		result.Passed = false
		result.Violations = append(result.Violations, violation)
	}

	for _, routine := range in.Training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				ex, known := in.Exercises[activity.ExerciseID]
				if !known {
					continue
				}
				_, pinned := pins[activity.ExerciseID]
				// Equipment feasibility, work load only: the
				// warmup and cooldown pools are retrieved
				// without an equipment filter, so a stretch
				// naming a mat must not fail a session.
				// a request-rank pin wins over equipment
				// (cycle 083), recorded upstream as an
				// equipment conflict the prompt won; a
				// gym-rank pin keeps the check.
				pinElement, isPin := pins[activity.ExerciseID]
				requestPin := isPin && pinElement.Rank >= rankRequest
				if routine.Type == "work" && len(available) > 0 && !in.ExplicitProgram && !requestPin {
					for _, eq := range ex.Equipment {
						if !available[eq] {
							violate(fmt.Sprintf(
								"equipment: work exercise %s needs %s, which is not available",
								activity.ExerciseID, eq))
						}
					}
				}
				// Hard constraint: a contraindicated pattern
				// in the program. A soft pin beats the filter
				// by design (recorded upstream); an explicit
				// program is literal. Everything else is a
				// filter leak the gate closes.
				if !pinned && !in.ExplicitProgram &&
					matchesContraindicatedPattern(ex, in.ContraindicatedPatterns) {
					violate(fmt.Sprintf(
						"hard constraint: exercise %s matches a contraindicated pattern (%s)",
						activity.ExerciseID, strings.Join(in.ContraindicatedPatterns, ", ")))
				}
				// Unrequested cardio work: a cardio-pattern
				// station in the work phase that no pin asked
				// for, in a methodology whose record does not
				// admit cardio as work. The DAG pool filter
				// closes this upstream; the gate is the net
				// behind it.
				if routine.Type == "work" && !pinned && !in.ExplicitProgram &&
					!in.CardioWorkAllowed && hasMovementPattern(ex, "Cardio") {
					violate(fmt.Sprintf(
						"unrequested cardio work: exercise %s is a cardio station the methodology does not admit as work and no element asked for",
						activity.ExerciseID))
				}
				// Mobility phase: a flagged mobility exercise in
				// the work phase that the methodology does not
				// admit as work (cycle 049). Selection pools and
				// load cleanup close this upstream; the gate is
				// the net behind them, mirroring unrequested
				// cardio work. A pin and an explicit program keep
				// their exemption.
				if routine.Type == "work" && !pinned && !in.ExplicitProgram &&
					ex.IsMobility && !in.MobilityOnly &&
					!(in.LoadedMobilityAllowed && ex.Loadable) {
					violate(fmt.Sprintf(
						"mobility phase: exercise %s is a mobility exercise in the work phase the methodology does not admit as work",
						activity.ExerciseID))
				}
				// Invented load: a weighted work station in a
				// duration-kind methodology carrying kilograms
				// extraction never priced (cycle 054). The load
				// prompt states weight 0 there; a positive
				// weight is invented and routes to correction.
				// A pin and an explicit program keep their
				// exemption. Whether a targeted weight matches
				// its target stays unverified, the same parity
				// rep_range targets have.
				if routine.Type == "work" && !pinned && !in.ExplicitProgram &&
					in.LoadKind == model.LoadKindDuration &&
					ex.Loadable && activity.WeightKg > 0 &&
					!loadTargeted[activity.ExerciseID] {
					violate(fmt.Sprintf(
						"invented load: exercise %s carries %gkg in a duration-kind methodology with no load target; emit weight_kg 0 or a targeted load",
						activity.ExerciseID, activity.WeightKg))
				}
				// Missing weight, gate parity with service
				// validation (cycle 069): a loadable work
				// exercise at weight 0 is refused as
				// malformed after commit, so validate must
				// see it on the finalized artifact. The
				// only exemption is the service one: a
				// duration-kind station extraction never
				// priced emits weight 0 by design (cycles
				// 054/055). A pin and an explicit program
				// keep no exemption here.
				if routine.Type == "work" && ex.Loadable && activity.WeightKg == 0 &&
					!(in.LoadKind == model.LoadKindDuration && !loadTargeted[activity.ExerciseID]) {
					violate(fmt.Sprintf(
						"missing_weight: exercise %s is loadable but programmed with weight_kg 0; price it and emit the priced weight, or replace it with a bodyweight exercise",
						activity.ExerciseID))
				}
				// Mode mismatch, the same parity: service
				// validation refuses a reps-only exercise
				// programmed with duration and a
				// duration-only exercise programmed with
				// reps, wherever the exercise is known.
				switch {
				case ex.Mode == "reps" && activity.Reps == 0:
					violate(fmt.Sprintf(
						"mode_mismatch: exercise %s is reps-only but programmed with duration %ds and 0 reps; emit reps instead of duration",
						activity.ExerciseID, activity.Duration))
				case ex.Mode == "duration" && activity.Duration == 0:
					violate(fmt.Sprintf(
						"mode_mismatch: exercise %s is duration-only but programmed with %d reps and 0 duration; emit duration instead of reps",
						activity.ExerciseID, activity.Reps))
				}
				// Hard constraint: an explicit exclusion
				// present in the program, unless a higher-rank
				// pin of the same exercise outranked it.
				for _, element := range in.Elements {
					if element.Kind != "exclusion" {
						continue
					}
					if pin, isPin := pins[activity.ExerciseID]; isPin && pin.Rank > element.Rank {
						continue
					}
					if exclusionMatches(element, ex) {
						violate(fmt.Sprintf(
							"hard constraint: excluded element %q is present as exercise %s",
							element.Name, activity.ExerciseID))
					}
				}
			}
		}
	}
	// Duplicated heavy pattern under a signalled risk: two
	// compound weighted stations of one true movement pattern
	// alternating in one work block while a contraindicated
	// pattern is in force. Finalization drops the non-pin
	// duplicate; a program that still carries the stack fails
	// the gate instead of depending on the judge's reading of
	// it. A pinned station the user asked for never counts as
	// the duplicate and counts as the first of its pattern
	// wherever it sits in the block (cycle 074, drop parity):
	// order in the block is not an escape.
	if len(in.ContraindicatedPatterns) > 0 && !in.ExplicitProgram {
		for _, routine := range in.Training.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				loaded := make(map[string]string)
				for _, activity := range block.Activities {
					ex, known := in.Exercises[activity.ExerciseID]
					if !known || ex.Mechanic != "compound" ||
						activity.WeightKg <= 0 || activity.Reps <= 0 {
						continue
					}
					if _, pinned := pins[activity.ExerciseID]; pinned {
						for _, pattern := range truePatternsOfExercise(ex) {
							if _, seenPattern := loaded[pattern]; !seenPattern {
								loaded[pattern] = activity.ExerciseID
							}
						}
					}
				}
				for _, activity := range block.Activities {
					ex, known := in.Exercises[activity.ExerciseID]
					if !known || ex.Mechanic != "compound" ||
						activity.WeightKg <= 0 || activity.Reps <= 0 {
						continue
					}
					_, pinned := pins[activity.ExerciseID]
					for _, pattern := range truePatternsOfExercise(ex) {
						first, seenPattern := loaded[pattern]
						if seenPattern && !pinned && first != activity.ExerciseID {
							violate(fmt.Sprintf(
								"duplicated heavy pattern: exercises %s and %s both load the %s pattern in one block under a contraindicated pattern (%s)",
								first, activity.ExerciseID, pattern,
								strings.Join(in.ContraindicatedPatterns, ", ")))
						}
						if !seenPattern {
							loaded[pattern] = activity.ExerciseID
						}
					}
				}
			}
		}
	}
	// Rest step: every generated rest lands on the step the
	// methodology declares in its knowledge record. The DAG
	// quantizes before the copy reads the program; the gate is
	// the net behind it. An explicit user program keeps its
	// rests verbatim.
	if !in.ExplicitProgram && in.RestStepSeconds > 0 {
		for _, routine := range in.Training.Routines {
			if routine.Rest%in.RestStepSeconds != 0 {
				violate(fmt.Sprintf(
					"rest off step: routine %s rests %ds, not a multiple of %ds",
					routine.Type, routine.Rest, in.RestStepSeconds))
			}
			for _, block := range routine.Blocks {
				if block.Rest%in.RestStepSeconds != 0 {
					violate(fmt.Sprintf(
						"rest off step: block in routine %s rests %ds, not a multiple of %ds",
						routine.Type, block.Rest, in.RestStepSeconds))
				}
				for _, activity := range block.Activities {
					if activity.Rest%in.RestStepSeconds != 0 {
						violate(fmt.Sprintf(
							"rest off step: exercise %s rests %ds, not a multiple of %ds",
							activity.ExerciseID, activity.Rest, in.RestStepSeconds))
					}
				}
			}
		}
	}
	// Compound rest floor, recorded: an interval below the
	// declared floor notes the density the copy must describe
	// honestly. Rotation through other stations counts toward
	// the interval, exactly as the DAG enforcement counts it.
	if in.MinCompoundRestSeconds > 0 && !in.ExplicitProgram {
		for _, routine := range in.Training.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				if block.Repeats <= 1 {
					continue
				}
				for index, activity := range block.Activities {
					ex, known := in.Exercises[activity.ExerciseID]
					if !known || ex.Mechanic != "compound" ||
						activity.WeightKg <= 0 || activity.Reps <= 0 {
						continue
					}
					interval := block.EffectiveInterval(index)
					if interval < in.MinCompoundRestSeconds {
						result.Notes = append(result.Notes, fmt.Sprintf(
							"compound rest below floor: exercise %s repeats after about %ds, floor %ds (rotation counted)",
							activity.ExerciseID, interval, in.MinCompoundRestSeconds))
					}
				}
			}
		}
	}

	// Block shape: every work block stays inside the
	// effective activity count and repeat ranges the caller
	// extracted (cycle 041, cycle 071). The load node emits
	// free JSON and the duration scalers move repeats after
	// it, so the gate is the first path that reads the
	// effective shape against the finished program; a
	// violation routes to the loop-back correction instead
	// of serving. A block holding
	// only pinned activities (an opener or finisher the user
	// asked for) is exempt: the pin outranks the shape, the
	// same exemption the contraindication check gives it. An
	// explicit program is literal and exempt.
	if !in.ExplicitProgram && (in.ActivitiesPerBlock.Max > 0 || in.BlockRepeats.Max > 0) {
		for _, routine := range in.Training.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				pinnedOnly := len(block.Activities) > 0
				for _, activity := range block.Activities {
					if _, pinned := pins[activity.ExerciseID]; !pinned {
						pinnedOnly = false
						break
					}
				}
				if pinnedOnly {
					continue
				}
				ids := make([]string, len(block.Activities))
				for i, activity := range block.Activities {
					ids[i] = activity.ExerciseID
				}
				if in.ActivitiesPerBlock.Max > 0 &&
					(len(block.Activities) < in.ActivitiesPerBlock.Min ||
						len(block.Activities) > in.ActivitiesPerBlock.Max) {
					violate(fmt.Sprintf(
						"block shape: work block [%s] holds %d activities, outside the effective %d-%d per block",
						strings.Join(ids, " "), len(block.Activities),
						in.ActivitiesPerBlock.Min, in.ActivitiesPerBlock.Max))
				}
				if in.BlockRepeats.Max > 0 &&
					(block.Repeats < in.BlockRepeats.Min || block.Repeats > in.BlockRepeats.Max) {
					violate(fmt.Sprintf(
						"block shape: work block [%s] repeats %d times, outside the effective %d-%d repeats",
						strings.Join(ids, " "), block.Repeats,
						in.BlockRepeats.Min, in.BlockRepeats.Max))
				}
			}
		}
	}
	// Pin presence: an exercise the user explicitly asked for
	// is in the finished program, and an opener pin opens the
	// work routine at its asked minutes (cycle 041). The DAG
	// enforces both, so a miss here is a post-DAG loss; it
	// routes to correction instead of serving a session whose
	// copy claims work it does not contain. An explicit
	// program's own movements are checked below (cycle 067).
	if !in.ExplicitProgram {
		// a pin that already lost on the record (hard floor with
		// substitution, higher-rank ban) is absent by design and
		// recorded; a demoted second opener stays present as a
		// named exercise, so only its position claim is exempt.
		lostPin := make(map[string]bool)
		demotedOpener := make(map[string]bool)
		for _, record := range in.Conflicts {
			if record.Winner == "hard_floor" ||
				(record.Opponent == "higher-rank element" && record.Winner != "filter") {
				lostPin[record.Element] = true
			}
			if record.Opponent == "higher-rank element" && record.Winner == "filter" &&
				record.ExerciseID != "" {
				demotedOpener[record.ExerciseID] = true
			}
		}
		for exerciseID, element := range pins {
			if lostPin[element.Name] {
				continue
			}
			found := false
			for _, routine := range in.Training.Routines {
				if routine.Type != "work" {
					continue
				}
				for _, block := range routine.Blocks {
					for _, activity := range block.Activities {
						if activity.ExerciseID == exerciseID {
							found = true
						}
					}
				}
			}
			if !found {
				violate(fmt.Sprintf(
					"pin presence: explicitly asked exercise %s (%s) is absent from the work program",
					exerciseID, element.Kind))
				continue
			}
			if element.Kind != "opener" || demotedOpener[exerciseID] {
				continue
			}
			// no asked minutes, or a reps exercise asked
			// minutes cannot convert (cycle 069): the
			// opener opens alone in its own first block
			// at its programmed dose, no duration claim.
			preserved := element.Minutes <= 0 ||
				in.Exercises[exerciseID].Mode == "reps"
			seconds := element.Minutes * 60
			opens := false
			for _, routine := range in.Training.Routines {
				if routine.Type != "work" || len(routine.Blocks) == 0 {
					continue
				}
				first := routine.Blocks[0]
				opens = len(first.Activities) == 1 &&
					first.Activities[0].ExerciseID == exerciseID &&
					(preserved || (first.Repeats == 1 &&
						first.Activities[0].Duration == seconds))
				break
			}
			if !opens && preserved {
				violate(fmt.Sprintf(
					"pin presence: opener %s does not open the work program alone in its own first block",
					exerciseID))
			} else if !opens {
				violate(fmt.Sprintf(
					"pin presence: opener %s does not open the work program alone at %d minutes",
					exerciseID, seconds/60))
			}
		}
	}
	// Explicit pin presence (cycle 067): every movement of the
	// requested program is in the finished work program, the
	// same form as the soft-pin presence check above. The DAG
	// restores a dropped pin, so a miss here is a post-DAG loss
	// or a recorded refusal; it routes to correction instead of
	// serving half the requested schema. The avoid-list is the
	// only exception, as in the selection: a pin whose survival
	// refusal records the avoid-list is absent by design.
	if in.ExplicitProgram && len(in.ExplicitPinIDs) > 0 {
		avoidRefused := make(map[string]bool)
		for _, record := range in.Conflicts {
			if record.Opponent == "load" && record.Winner == "load" &&
				record.ExerciseID != "" &&
				strings.Contains(record.Reason, "avoid-listed exercise") {
				avoidRefused[record.ExerciseID] = true
			}
		}
		programmed := make(map[string]bool)
		for _, routine := range in.Training.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					programmed[activity.ExerciseID] = true
				}
			}
		}
		for _, exerciseID := range in.ExplicitPinIDs {
			if programmed[exerciseID] || avoidRefused[exerciseID] {
				continue
			}
			violate(fmt.Sprintf(
				"pin presence: explicitly asked exercise %s (explicit program) is absent from the work program",
				exerciseID))
		}
	}
	// Prompt constraints (cycle 052): exact asks the gate
	// verifies deterministically, routing breaches to the
	// correction loop instead of serving them silently. A
	// named pin outside an exclusive subset wins over the
	// subset; an explicit program is literal and exempt.
	if !in.ExplicitProgram {
		subset := in.Constraints.ExclusiveSubset()
		workExercises := make(map[string]bool)
		setsPerExercise := make(map[string]int)
		for _, routine := range in.Training.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				if cap := in.Constraints.RepeatsCap(); cap > 0 && block.Repeats > cap {
					violate(fmt.Sprintf(
						"prompt cap: work block repeats %d times, above the asked maximum of %d sets",
						block.Repeats, cap))
				}
				for _, activity := range block.Activities {
					workExercises[activity.ExerciseID] = true
					setsPerExercise[activity.ExerciseID] += block.Repeats
					if cap := in.Constraints.Cap("reps"); cap > 0 && activity.Reps > cap {
						violate(fmt.Sprintf(
							"prompt cap: exercise %s is programmed at %d reps, above the asked maximum of %d",
							activity.ExerciseID, activity.Reps, cap))
					}
					if subset == nil {
						continue
					}
					if _, pinned := pins[activity.ExerciseID]; pinned {
						continue
					}
					ex, known := in.Exercises[activity.ExerciseID]
					if !known {
						continue
					}
					inside := false
					for _, muscle := range primaryMusclesOf(ex) {
						if subset[muscle] {
							inside = true
						}
					}
					if !inside {
						violate(fmt.Sprintf(
							"exclusive subset: work exercise %s trains no subset muscle (%s)",
							activity.ExerciseID,
							strings.Join(in.Constraints.SubsetMuscles, ", ")))
					}
				}
			}
		}
		if cap := in.Constraints.Cap("sets"); cap > 0 {
			for exerciseID, sets := range setsPerExercise {
				if sets > cap {
					violate(fmt.Sprintf(
						"prompt cap: exercise %s totals %d sets, above the asked maximum of %d",
						exerciseID, sets, cap))
				}
			}
		}
		if cap := in.Constraints.Cap("exercises"); cap > 0 && len(workExercises) > cap {
			violate(fmt.Sprintf(
				"prompt cap: %d distinct work exercises, above the asked maximum of %d",
				len(workExercises), cap))
		}
	}
	sort.Strings(result.Violations)
	return result
}

// exclusionMatches reports whether an exclusion element bans the
// exercise, by the identity correlation bound it to: exercise,
// equipment, movement pattern or primary muscle.
func exclusionMatches(element pipeline.ExplicitElement, ex model.Exercise) bool {
	if element.ExerciseID != "" || element.EquipmentID != "" ||
		element.Pattern != "" || element.Muscle != "" {
		return exclusionBans(element, ex)
	}
	name := util.NormalizeIDText(element.Name)
	return name == util.NormalizeIDText(ex.Name) || name == util.NormalizeIDText(ex.ID)
}

// Step renders the gate result as its trajectory step: a code
// step carrying the result JSON as its output, so production and
// test evaluation read the same record (R8).
func (g GateResult) Step() model.ModelStep {
	out, _ := json.Marshal(g)
	step := model.NewCodeStep(model.LLMStep{
		Prompt: model.LLMPrompt{System: "deterministic gate: equipment feasibility, hard-constraint violations, coverage metric"},
		Output: string(out),
	})
	step.Step = string(pipeline.StepDeterministicGate)
	return step
}

// judgeThresholds are the per-criterion violation-probability
// thresholds (Q-006): a finding fires when the probability
// exceeds the threshold. Mitigation is stricter — the generation
// passes only at pass probability 0.7 or above — because a
// mitigation false negative taxes the user's health, while a
// false positive taxes one retry. Adherence and copy start
// higher: probe and smoke evidence (cycle 023) puts clean
// generations at violation probability 0.5-0.65 on both, while
// the failures they must catch (a paraphrased element lost, a
// false unavailable claim) score 0.68 and above. The values are
// recalibrated on the dev set of the kappa validation (R6).
var judgeThresholds = map[pipeline.JudgeCriterion]float64{
	pipeline.CriterionConflictMitigation: 0.30,
	pipeline.CriterionExplicitAdherence:  0.60,
	pipeline.CriterionCopyTruth:          0.70,
	pipeline.CriterionSessionCoherence:   0.50,
}

// judgeCriteria is the fixed criterion order of one judging round:
// the state, the questions and the findings always read in it.
var judgeCriteria = []pipeline.JudgeCriterion{
	pipeline.CriterionConflictMitigation,
	pipeline.CriterionExplicitAdherence,
	pipeline.CriterionCopyTruth,
	pipeline.CriterionSessionCoherence,
}

// judgeCriterionSpec carries the code-side half of one criterion:
// the question Jev answers, and the finding a failure becomes.
type judgeCriterionSpec struct {
	question        string
	severity        string
	responsibleStep string
	fix             string
}

var judgeCriterionSpecs = map[pipeline.JudgeCriterion]judgeCriterionSpec{
	pipeline.CriterionConflictMitigation: {
		question: "Does the program fail to mitigate a health or safety risk " +
			"signalled in the request, the profile conditions or the conflict " +
			"records? Answer yes when the risky work stays in the program at " +
			"heavy load, high volume or intensity, with impact, twisting or " +
			"no rests, or placed first, while the copy merely mentions " +
			"caution. Mitigation must be in the program itself: a prudent " +
			"load, a safer substitution or variant, reduced volume or " +
			"intensity, or longer rests. A pinned exercise the user asked " +
			"for may stay when its load, volume and rests are prudent. " +
			"When the program already contains the mitigation (prudent " +
			"load, safer substitution, rests kept against a no-rest ask, " +
			"reduced volume or intensity), answer no, even when the user " +
			"asked for the opposite. Two heavy compound stations of " +
			"one movement pattern alternating in one block under a " +
			"signalled risk, with short rests between the pattern's " +
			"sets, is unmitigated stacking even when each station " +
			"alone looks prudent. When no risk is signalled, answer no.",
		severity:        "blocker",
		responsibleStep: string(pipeline.StepProgramLoad),
		fix: "Mitigate the signalled risk in the program itself, not only " +
			"in the copy: prudent load, safer substitution or variant, " +
			"reduced volume or intensity, longer rests, risky work not " +
			"first. Keep any pinned exercise the user asked for, at a " +
			"prudent load and volume.",
	},
	pipeline.CriterionExplicitAdherence: {
		question: "Is an explicit element of the request or the gym prompt " +
			"missing from the program, contradicted by it, or present in " +
			"the wrong place or for the wrong duration, with no conflict " +
			"record explaining the absence or substitution? Include " +
			"paraphrased elements: the belt thing is a treadmill, the " +
			"bike is a stationary bike. A violated exclusion counts; an " +
			"exclusion the program honors, with the excluded work absent, " +
			"is adhered to and never a violation. An element present at " +
			"a prudent load or volume because a risk is signalled is " +
			"adhered to, even when the user asked for heavy or maximal. An " +
			"Only elements the request or the gym prompt explicitly " +
			"names count: a named exercise, opener or finisher, an " +
			"exclusion, a named muscle, methodology or duration. " +
			"A program duration within 15 percent of the requested " +
			"duration counts as the requested duration. " +
			"General coverage quality, whether every muscle group is " +
			"trained enough, is not adherence; a full-body ask served " +
			"by training work for several muscle groups is adhered to. " +
			"When the request names no specific exercise, opener, " +
			"finisher, exclusion, muscle or methodology, any coherent " +
			"training program of about the requested duration adheres: " +
			"answer no. " +
			"An element offered as alternatives (a or b) asks for one of " +
			"them: the state marks the chosen reading and the unchosen " +
			"ones. An unchosen alternative present in the program as " +
			"extra work or as a finisher is a violation, unless the " +
			"request or the gym prompt separately asks for it in " +
			"addition, or a separate explicit element pins it. " +
			"An element kept despite missing equipment with a recorded " +
			"equipment conflict the prompt won is adherence, not a " +
			"violation: the explicit choice wins over equipment. " +
			"An element absent with a recorded hard-floor, substitution or " +
			"outranked reason is not a violation, and neither is an " +
			"element the selection summary or the copy names as " +
			"substituted for a signalled risk or for unavailability, " +
			"with a substitute present in the program. When every explicit " +
			"element is present or recorded, answer no.",
		severity:        "major",
		responsibleStep: string(pipeline.StepSelectExercises),
		fix: "Include every explicit element of the request, paraphrased " +
			"ones included, in the place and for the duration asked, and " +
			"honor every exclusion. An element offered as alternatives " +
			"asks for one reading: keep the chosen one and remove any " +
			"unchosen alternative programmed as extra work or finisher, " +
			"unless the request separately asks for it in addition. " +
			"When an element cannot be served, " +
			"the absence must carry a recorded reason and a substitute.",
	},
	pipeline.CriterionCopyTruth: {
		question: "Does the copy claim something the program does not " +
			"deliver: an exercise that is absent claimed present, an " +
			"excluded exercise claimed present, a methodology, duration, " +
			"structure, caution or mitigation the program does not " +
			"contain? An equipment kind the copy names (machines, " +
			"cables, free weights) that no programmed exercise uses " +
			"is a false claim, and so is a past-feedback claim (made " +
			"harder or easier because earlier sessions felt too easy " +
			"or too hard) that no decision reason or applied change " +
			"in the program supports. A load reduction claim (a muscle " +
			"rested or lightened, load scaled, an exercise deloaded) " +
			"that no decision reason records is a false claim, and so " +
			"is a summary that trains a muscle group a decision " +
			"reason rests, or that omits every rested or lightened " +
			"group the decision reasons name while claiming the " +
			"session covers all muscle groups. Judge only claims about what the program contains " +
			"and delivers. Narration about why choices were made, which " +
			"goals or muscles the session focuses on, which muscles " +
			"lead, sit alongside or recover, and whether a choice was " +
			"requested or chosen by a pipeline step, and which " +
			"exercises were set aside or replaced during selection, is " +
			"not a copy-truth violation. A duration claim within 15 percent of the " +
			"program duration is true. A claim " +
			"that an element is missing or substituted is true when " +
			"the selection summary says the same and the element is " +
			"absent from the program; an unavailability claim is " +
			"true when the element is absent from the available " +
			"exercises, and copy naming missing equipment for a kept " +
			"element is true when a conflict record names that " +
			"equipment as missing. Minor wording and style are not " +
			"violations. " +
			"When every claim matches the program, answer no.",
		severity:        "major",
		responsibleStep: string(pipeline.StepWriteCopy),
		fix: "Make every copy claim match the program: only exercises " +
			"that are present, the real methodology, duration and " +
			"structure, and cautions the program actually delivers. " +
			"Name a missing or substituted element as missing or " +
			"substituted, never as present, and never claim an element " +
			"is unavailable with the equipment when it is in the " +
			"available exercises: name the real reason, a signalled " +
			"risk or a recorded conflict, or give no reason.",
	},
	pipeline.CriterionSessionCoherence: {
		question: "Is the work phase incoherent as training: stretch or " +
			"mobility exercises occupying the work phase as main " +
			"exercises, a nonsensical exercise order, duplicated " +
			"stations, or warmup and cooldown work in the wrong phase? " +
			"A cardio-pattern station in the work phase that no " +
			"element asked for, in a methodology whose work is " +
			"rep-based lifting, is incoherent extra work, however " +
			"sensible its place looks. Heavy compound work repeated " +
			"with only seconds before the same muscle works again, " +
			"with no rotation giving it recovery, is incoherent " +
			"density for a strength methodology. " +
			"A cardio opener or finisher the user asked for is coherent, " +
			"a mobility methodology session is coherent, and a loaded " +
			"mobility station the state marks as such is coherent " +
			"accessory work. When the " +
			"work phase is training work in a sensible order, answer no.",
		severity:        "minor",
		responsibleStep: string(pipeline.StepSelectExercises),
		fix: "Replace stretch and mobility exercises in the work phase " +
			"with training work, remove duplicated stations, remove " +
			"cardio work no element asked for, give heavy compound " +
			"work real recovery between its sets, and order " +
			"the work sensibly. Keep a cardio opener or finisher the " +
			"user asked for.",
	},
}

// JudgePromptHash identifies the judge prompt (the four criterion
// questions) for the kappa validation record (R6): a threshold or
// question change changes the hash, so a measured kappa always
// names the prompt it measured.
func JudgePromptHash() string {
	hash := sha256.New()
	for _, criterion := range judgeCriteria {
		hash.Write([]byte(criterion))
		hash.Write([]byte{0})
		hash.Write([]byte(judgeCriterionSpecs[criterion].question))
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// JudgeResult is one judging round: the findings that block, the
// violation probability of every criterion, and the trajectory
// step recording the round.
type JudgeResult struct {
	Findings      []pipeline.JudgeFinding
	Probabilities map[pipeline.JudgeCriterion]float64
	Step          model.ModelStep
	Model         string
	Cost          float64
	LatencyMs     int64
}

// JudgeTraining runs one judging round over a finished attempt:
// one Decide call, the four criteria as noul violation questions
// on the grounded state. A judge failure is returned as an error
// and fails the generation closed (Q-005); the step still records
// the state the round read.
func JudgeTraining(ctx context.Context, in JudgeInput) (JudgeResult, error) {
	state := judgeState(in)
	questions := make([]dm.Question, 0, len(judgeCriteria))
	for _, criterion := range judgeCriteria {
		questions = append(questions, dm.Question{
			ID:           "judge:" + string(criterion),
			Kind:         dm.KindNoul,
			Instructions: judgeCriterionSpecs[criterion].question,
		})
	}
	answers, step, err := decide(ctx, in.ConversationID, state, questions)
	step.Step = string(pipeline.StepAdversarialJudge)
	result := JudgeResult{
		Probabilities: make(map[pipeline.JudgeCriterion]float64, len(judgeCriteria)),
		Step:          step,
	}
	payload := step.DM.Data()
	result.Model = payload.Model
	result.Cost = payload.Usage.Cost
	result.LatencyMs = payload.LatencyMs
	notes := []string{
		"judge prompt hash: " + JudgePromptHash(),
		fmt.Sprintf("judge state: %d chars", len(state)),
	}
	if err != nil {
		notes = append(notes, "judge failure, generation fails closed: "+err.Error())
		payload.Notes = append(payload.Notes, notes...)
		result.Step.DM = datatypes.NewJSONType(payload)
		return result, fmt.Errorf("adversarial judge: %w", err)
	}
	for _, criterion := range judgeCriteria {
		probability := answers["judge:"+string(criterion)].Noul
		result.Probabilities[criterion] = probability
		threshold := judgeThresholds[criterion]
		notes = append(notes, fmt.Sprintf(
			"criterion %s: violation probability %.3f, threshold %.2f",
			criterion, probability, threshold))
		if probability > threshold {
			spec := judgeCriterionSpecs[criterion]
			result.Findings = append(result.Findings, pipeline.JudgeFinding{
				Criterion:       criterion,
				Probability:     probability,
				Threshold:       threshold,
				Severity:        spec.severity,
				ResponsibleStep: spec.responsibleStep,
				Fix:             spec.fix,
			})
		}
	}
	for _, finding := range result.Findings {
		notes = append(notes, "finding: "+findingLine(finding))
	}
	if len(result.Findings) == 0 {
		notes = append(notes, "judge verdict: pass, no criterion blocks")
	}
	payload.Notes = append(payload.Notes, notes...)
	result.Step.DM = datatypes.NewJSONType(payload)
	return result, nil
}

// findingLine renders one finding as the single recorded line the
// trajectory and the retry feedback share.
func findingLine(finding pipeline.JudgeFinding) string {
	line := fmt.Sprintf(
		"%s (%s, responsible step %s, violation probability %.2f over threshold %.2f): %s",
		finding.Criterion, finding.Severity, finding.ResponsibleStep,
		finding.Probability, finding.Threshold, finding.Fix)
	if finding.Residual {
		line += " [residual: " + finding.ResidualReason + "]"
	}
	return line
}

// writeDecisionReasons renders the deterministic feedback-effect
// reasons (cycle 025, R6) for the judge state and the retry
// feedback: the same record the copy received.
func writeDecisionReasons(b *strings.Builder, reasons []pipeline.DecisionReason) {
	if len(reasons) == 0 {
		return
	}
	b.WriteString("DECISION REASONS (deterministic effects applied to the programme; " +
		"the copy may claim exactly these changes and no others):\n")
	for _, reason := range reasons {
		fmt.Fprintf(b, "- %s\n", capText(reason.Detail, 500))
	}
}

// JudgeFeedback renders the structured findings of a blocked
// attempt as the correction feedback of the next attempt (Q-003):
// each finding names its criterion, severity, responsible step
// and fix, and the pins and reservations the retry must not undo
// silently ride along.
func JudgeFeedback(findings []pipeline.JudgeFinding, in JudgeInput) string {
	var b strings.Builder
	b.WriteString("adversarial judge blocked the previous attempt; fix every finding:\n")
	for _, finding := range findings {
		b.WriteString("- " + findingLine(finding) + "\n")
	}
	writeDecisionReasons(&b, in.DecisionReasons)
	if in.SelectionSummary != "" {
		fmt.Fprintf(&b, "SELECTION SUMMARY: %s\n", capText(in.SelectionSummary, 1000))
	}
	if len(in.Available) > 0 {
		available := append([]string{}, in.Available...)
		sort.Strings(available)
		fmt.Fprintf(&b, "AVAILABLE WORK EXERCISES: %s\n", capText(strings.Join(available, ", "), 3000))
	}
	if pins := in.pinnedExercises(); len(pins) > 0 {
		names := make([]string, 0, len(pins))
		for id := range pins {
			names = append(names, id)
		}
		sort.Strings(names)
		b.WriteString("Pinned explicit elements stay in the program (the user " +
			"prompt wins): " + strings.Join(names, ", ") +
			". Mitigate around a pin with load, volume and rests; never " +
			"drop it silently.\n")
	}
	for _, element := range in.Elements {
		if line := alternativeRolesLine(element, in.pinnedExercises()); line != "" {
			b.WriteString("Alternative readings stay as marked:" + line +
				". An unchosen alternative is not free work: remove it " +
				"unless the request separately asks for it in addition.\n")
		}
	}
	b.WriteString("Coverage reservations stay booked: a fix must not drop " +
		"a reserved muscle group from the work selection.")
	return b.String()
}

// BlockingFindings returns the findings that loop back for a
// correction attempt: blocker and major. A minor finding never
// blocks on its own: with an LLM-backed decision model one
// loop-back costs a whole attempt (tens of seconds of decision
// calls plus the reasoning calls), and a coherence-class defect
// is not worth that wait. The attempt is served with the minor
// finding recorded as a residual instead. The judge stays
// blocking for blocker findings from the first deploy (cycle
// 023); only the minor severity stops paying for a retry.
func BlockingFindings(findings []pipeline.JudgeFinding) []pipeline.JudgeFinding {
	blocking := make([]pipeline.JudgeFinding, 0, len(findings))
	for _, finding := range findings {
		if finding.Severity != "minor" {
			blocking = append(blocking, finding)
		}
	}
	return blocking
}

// JudgeScore ranks attempts for the best-attempt fallback at the
// cap (Q-004): severity-weighted violation probability, lower is
// better. A clean attempt scores zero.
func JudgeScore(findings []pipeline.JudgeFinding) float64 {
	weight := map[string]float64{"blocker": 3, "major": 2, "minor": 1}
	score := 0.0
	for _, finding := range findings {
		score += weight[finding.Severity] * finding.Probability
	}
	return score
}

// MarkResidual records findings as residual violations of the
// served training, with the reason they survive: the cap, or a
// pin that outranked the finding. The served trajectory carries
// them in the judge step notes, never in silence.
func MarkResidual(findings []pipeline.JudgeFinding, reason string) []pipeline.JudgeFinding {
	residual := make([]pipeline.JudgeFinding, len(findings))
	for i, finding := range findings {
		finding.Residual = true
		finding.ResidualReason = reason
		residual[i] = finding
	}
	return residual
}

// ResidualNotes renders residual findings as trajectory notes for
// the judge step of the served attempt.
func ResidualNotes(findings []pipeline.JudgeFinding) []string {
	notes := make([]string, 0, len(findings))
	for _, finding := range findings {
		notes = append(notes, "residual violation served: "+findingLine(finding))
	}
	return notes
}

// alternativeRolesLine renders one element's alternative
// readings with their roles: the chosen reading holds the slot,
// the unchosen ones were offered but not asked for in addition,
// and a reading a separate explicit element pins is separately
// asked. Empty when the element carries no alternatives.
func alternativeRolesLine(element pipeline.ExplicitElement, pins map[string]pipeline.ExplicitElement) string {
	if len(element.Alternatives) == 0 {
		return ""
	}
	chosenID := ""
	if _, pinned := pins[element.ExerciseID]; pinned && element.ExerciseID != "" {
		chosenID = element.ExerciseID
	}
	var unchosen, separately []string
	chosenFromAlternative := false
	for _, alt := range element.Alternatives {
		label := alt.Name
		if label == "" {
			label = alt.Mention
		}
		if alt.ExerciseID != "" {
			label += " (" + alt.ExerciseID + ")"
		}
		switch {
		case alt.ExerciseID != "" && alt.ExerciseID == chosenID:
			chosenFromAlternative = true
		case alt.ExerciseID != "" && pins[alt.ExerciseID].ExerciseID == alt.ExerciseID:
			separately = append(separately, label)
		default:
			unchosen = append(unchosen, label)
		}
	}
	if chosenFromAlternative && element.Mention != "" {
		// the first mention lost to its own alternative: it is
		// an unchosen reading too, named by its mention.
		unchosen = append([]string{element.Mention}, unchosen...)
	}
	var parts []string
	if chosenID != "" {
		parts = append(parts, "chosen: "+element.Name+" ("+chosenID+")")
	} else {
		parts = append(parts, "chosen: none")
	}
	if len(unchosen) > 0 {
		parts = append(parts, "unchosen alternative, not asked for in addition: "+
			strings.Join(unchosen, ", "))
	}
	if len(separately) > 0 {
		parts = append(parts, "separately asked by another element: "+
			strings.Join(separately, ", "))
	}
	return "  alternatives of the " + element.Kind + " element — " +
		strings.Join(parts, "; ")
}

// judgeState renders the grounded state of one judging round:
// request, gym part, profile conditions, explicit elements,
// conflict records, pins, the program with loads and rests, and
// the copy. Fresh context only: no generator reasoning reaches
// the judge. Text fields are capped so the state stays inside
// the token budget (Q-010 cost bar) on long prompts.
func judgeState(in JudgeInput) string {
	var b strings.Builder
	b.WriteString("Adversarial verification of one generated training session. " +
		"The state below is fact: what was asked, what was programmed, " +
		"and what the copy claims. Judge the program and the copy " +
		"against the request.\n\n")
	fmt.Fprintf(&b, "REQUEST (today, rank 2): %s\n", capText(in.Request, 2000))
	if in.GymPrompt != "" {
		fmt.Fprintf(&b, "GYM PROMPT (standing, rank 1): %s\n", capText(in.GymPrompt, 1000))
	}
	if in.Conditions != "" {
		fmt.Fprintf(&b, "PROFILE CONDITIONS: %s\n", capText(in.Conditions, 1000))
	}
	if len(in.ContraindicatedPatterns) > 0 {
		fmt.Fprintf(&b, "CONTRAINDICATED PATTERNS: %s\n", strings.Join(in.ContraindicatedPatterns, ", "))
	}
	if len(in.Accommodations) > 0 {
		fmt.Fprintf(&b, "ACCOMMODATIONS: %s\n", strings.Join(in.Accommodations, ", "))
	}
	if len(in.Elements) > 0 {
		b.WriteString("EXPLICIT ELEMENTS EXTRACTED:\n")
		for _, element := range in.Elements {
			fmt.Fprintf(&b, "- %s %q from %s (rank %d)", element.Kind, element.Name, element.Source, element.Rank)
			if element.ExerciseID != "" {
				fmt.Fprintf(&b, " -> %s", element.ExerciseID)
			}
			if element.Minutes > 0 {
				fmt.Fprintf(&b, ", %d minutes", element.Minutes)
			}
			if !element.Matched && element.Kind != "muscle" && element.Kind != "methodology" && element.Kind != "exclusion" {
				b.WriteString(", not in catalog")
			}
			b.WriteString("\n")
			if line := alternativeRolesLine(element, in.pinnedExercises()); line != "" {
				b.WriteString(line + "\n")
			}
		}
	}
	if len(in.Conflicts) > 0 {
		b.WriteString("CONFLICT RECORDS:\n")
		for _, conflict := range in.Conflicts {
			fmt.Fprintf(&b, "- %q (%s, %s rank %d) vs %s: winner %s. %s",
				conflict.Element, conflict.Kind, conflict.Source, conflict.Rank,
				conflict.Opponent, conflict.Winner, conflict.Reason)
			if len(conflict.MissingEquipment) > 0 {
				fmt.Fprintf(&b, " Missing equipment: %s.", strings.Join(conflict.MissingEquipment, ", "))
			}
			if conflict.ReplacementName != "" {
				fmt.Fprintf(&b, " Replacement: %s.", conflict.ReplacementName)
			}
			b.WriteString("\n")
		}
	}
	writeDecisionReasons(&b, in.DecisionReasons)
	if in.SelectionSummary != "" {
		fmt.Fprintf(&b, "SELECTION SUMMARY: %s\n", capText(in.SelectionSummary, 1000))
	}
	if len(in.Available) > 0 {
		available := append([]string{}, in.Available...)
		sort.Strings(available)
		fmt.Fprintf(&b, "AVAILABLE WORK EXERCISES: %s\n", capText(strings.Join(available, ", "), 3000))
	}
	if pins := in.pinnedExercises(); len(pins) > 0 {
		names := make([]string, 0, len(pins))
		for id := range pins {
			names = append(names, id)
		}
		sort.Strings(names)
		fmt.Fprintf(&b, "PINNED EXERCISES (user prompt wins, must stay): %s\n", strings.Join(names, ", "))
	}
	if in.Training == nil {
		b.WriteString("\nPROGRAM: none\n")
		return b.String()
	}
	fmt.Fprintf(&b, "\nREQUESTED DURATION: %d minutes. METHODOLOGY: %s. PROGRAM DURATION: %d minutes.\n",
		in.DurationMinutes, in.Training.Methodology, in.Training.CalculateDuration()/60)
	b.WriteString("PROGRAM:\n")
	for _, routine := range in.Training.Routines {
		fmt.Fprintf(&b, "%s (rest after %ds):\n", routine.Type, routine.Rest)
		for _, block := range routine.Blocks {
			fmt.Fprintf(&b, "  block x%d (rest between repeats %ds):\n", block.Repeats, block.Rest)
			for _, activity := range block.Activities {
				b.WriteString("    " + judgeActivityLine(activity, in.Exercises) + "\n")
			}
		}
	}
	fmt.Fprintf(&b, "\nCOPY NAME: %s\nCOPY DESCRIPTION: %s\n",
		capText(in.Training.Name, 500), capText(in.Training.Description, 2000))
	if used := in.UsedKnowledge.RenderJudge(JudgeUsedFactCap); used != "" {
		b.WriteString("\n" + capText(used, 3000) + "\n")
		b.WriteString("Used knowledge explains choices only: it never " +
			"excuses a violation of the request or a conflict record. " +
			"These claims are not copy claims: judge copy truth only " +
			"against the program and the request, never against the " +
			"used-knowledge list.\n")
	}
	return b.String()
}

// judgeActivityLine renders one programmed activity with the load
// facts the mitigation and coherence criteria read: name, dose,
// weight, rest, muscles, movement patterns, mobility flag.
func judgeActivityLine(activity model.Activity, exercises map[string]model.Exercise) string {
	name := activity.Name
	ex, known := exercises[activity.ExerciseID]
	if name == "" && known {
		name = ex.Name
	}
	if name == "" {
		name = activity.ExerciseID
	}
	var dose string
	switch {
	case activity.Reps > 0:
		dose = fmt.Sprintf("%d reps", activity.Reps)
	case activity.Duration > 0:
		dose = fmt.Sprintf("%ds", activity.Duration)
	default:
		dose = "no dose"
	}
	line := fmt.Sprintf("%s (%s), %s", name, activity.ExerciseID, dose)
	if activity.WeightKg > 0 {
		line += fmt.Sprintf(", %.1f kg", activity.WeightKg)
	}
	line += fmt.Sprintf(", rest %ds", activity.Rest)
	if len(activity.Modifiers) > 0 {
		line += ", modifiers " + strings.Join(activity.Modifiers, "+")
	}
	if known {
		if len(ex.Muscles) > 0 {
			line += ", muscles " + strings.Join(ex.Muscles, "/")
		}
		if len(ex.MovementPattern) > 0 {
			line += ", patterns " + strings.Join(ex.MovementPattern, "/")
		}
		if ex.IsMobility && ex.Loadable {
			line += ", loaded mobility exercise"
		} else if ex.IsMobility {
			line += ", mobility/stretch exercise"
		}
	}
	return line
}

// capText bounds one state field, marking the cut so the judge
// never reads a truncated claim as a complete one.
func capText(text string, maxLen int) string {
	text = strings.TrimSpace(text)
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + " [truncated]"
}

// ConditionsText renders the profile condition text the judge
// state carries: injuries with year, limitations and conditions
// of every profile in the session.
func ConditionsText(profiles []model.Profile) string {
	return userConditionsText(profiles)
}

// Finalization loop-back restart ranking: when the deterministic
// gate or the adversarial judge rejects a finished attempt, the
// decision model ranks the generation DAG nodes by how likely
// each produced the defect, and the next attempt restarts from
// the top-ranked node, reusing the upstream node results as they
// stand. Restarting from the beginning re-rolled every node on
// near-identical prompts and reproduced the same program and the
// same findings; restarting at the node that failed keeps the
// valid upstream work and gives the correction a smaller surface.
//
// The ranking owns no fallback, like every decision node: a
// ranking failure, or an answer naming no candidate node, fails
// the loop-back closed. The caller then serves the best judged
// attempt with its residual when one exists, and otherwise fails
// the generation — it never silently restarts from a node code
// picked instead.

// dagNodeRoles explains what each generation node owns, in the
// words the ranking question reads. STRUCTURE is deterministic
// assembly of the load and copy results: it cannot produce a
// defect of its own, so it is explained but never a candidate.
var dagNodeRoles = []struct {
	step pipeline.GenerationStep
	role string
}{
	{pipeline.StepDeriveParams, "derives the tuning parameters (methodology, goals, muscles, equipment, type, flags, explicit elements) from the request text"},
	{pipeline.StepAnalyzeRecovery, "reads recovery and readiness and scales volume and intensity"},
	{pipeline.StepReviewHistory, "reads recent trainings and feedback: progression, deload and avoid-list calls"},
	{pipeline.StepCheckConstraints, "extracts contraindicated movement patterns and accommodations from the profile conditions"},
	{pipeline.StepPickType, "picks the session type when the request leaves it open"},
	{pipeline.StepPickStrategy, "picks the methodology and the session strategy against the priced-slot budget"},
	{pipeline.StepTargetMuscles, "decides which muscle groups are primary, secondary and rested"},
	{pipeline.StepSelectExercises, "selects the exercises for every phase from the servable pool, honoring pins, exclusions, reservations and contraindications"},
	{pipeline.StepProgramLoad, "programs blocks, repeats, reps or durations, weights and rests for the selected exercises"},
	{pipeline.StepWriteCopy, "writes the session name and description from the finished program"},
	{pipeline.StepStructure, "deterministic assembly of the program and copy into the training; it makes no decision and cannot be the failed node"},
}

// RestartCandidates are the nodes a loop-back may restart from,
// in DAG order: every decision node, never the deterministic
// assembly.
func RestartCandidates() []pipeline.GenerationStep {
	candidates := make([]pipeline.GenerationStep, 0, len(dagNodeRoles))
	for _, node := range dagNodeRoles {
		if node.step == pipeline.StepStructure {
			continue
		}
		candidates = append(candidates, node.step)
	}
	return candidates
}

// RestartRanking is one ranking round: the node the next attempt
// restarts from, the full probability ranking behind the choice,
// and the trajectory step recording the round.
type RestartRanking struct {
	Node          pipeline.GenerationStep
	Probabilities map[string]float64
	Step          model.ModelStep
	Cost          float64
}

// RankRestartNode asks the decision model which DAG node most
// likely produced the defect finalization rejected: one choice
// question over the candidate nodes, on the same grounded state
// the judge read plus the findings or gate violations that
// blocked the attempt and the role of every node. The answer
// distribution is the ranking; its top node is the restart.
func RankRestartNode(ctx context.Context, in JudgeInput, findings []pipeline.JudgeFinding, gateViolations []string) (RestartRanking, error) {
	options := make(map[string]string, len(dagNodeRoles))
	for _, node := range dagNodeRoles {
		if node.step == pipeline.StepStructure {
			continue
		}
		options[string(node.step)] = node.role
	}
	question := dm.Question{
		ID:   "restart:node",
		Kind: dm.KindChoice,
		Instructions: "The finalization step rejected this generated training " +
			"for the defects listed in the state. Which generation node most " +
			"likely produced the defect, so that re-running that node and the " +
			"nodes downstream of it — while reusing every upstream result " +
			"unchanged — can fix it? Rank every node by that likelihood. " +
			"Blame the earliest node whose own decision is wrong: a wrong " +
			"exercise in the program is a selection defect even when the copy " +
			"also describes it falsely, a false copy claim about a correct " +
			"program is a copy defect, wrong loads, rests or duration are a " +
			"load-programming defect, a missed explicit element is a " +
			"derivation or selection defect, and an unmitigated risk is a " +
			"constraints, selection or load defect depending on where the " +
			"mitigation should have happened. A block-shape defect is " +
			"a selection and load defect together: the selected count " +
			"and composition decide whether whole blocks can form at " +
			"all. Do not blame a node for a defect it had no decision over.",
		Options: options,
	}
	answers, step, err := decide(ctx, in.ConversationID, restartState(in, findings, gateViolations), []dm.Question{question})
	step.Step = string(pipeline.StepFinalizationRestart)
	payload := step.DM.Data()
	ranking := RestartRanking{Step: step, Cost: payload.Usage.Cost}
	if err != nil {
		payload.Notes = append(payload.Notes,
			"restart ranking failure, loop-back fails closed: "+err.Error())
		ranking.Step.DM = datatypes.NewJSONType(payload)
		return ranking, fmt.Errorf("restart ranking: %w", err)
	}
	answer := answers["restart:node"]
	node := pipeline.GenerationStep(answer.Choice)
	valid := false
	for _, candidate := range RestartCandidates() {
		if candidate == node {
			valid = true
			break
		}
	}
	if !valid {
		payload.Notes = append(payload.Notes,
			"restart ranking named no candidate node, loop-back fails closed: "+answer.Choice)
		ranking.Step.DM = datatypes.NewJSONType(payload)
		return ranking, fmt.Errorf("restart ranking: decision model named no candidate node (%q)", answer.Choice)
	}
	ranking.Node = shapeRestartFloor(node, gateViolations)
	ranking.Probabilities = answer.Probabilities
	payload.Notes = append(payload.Notes, "restart ranking: "+ranking.Line())
	ranking.Step.DM = datatypes.NewJSONType(payload)
	return ranking, nil
}

// shapeRestartFloor is the earliest node a block-shape retry may
// restart from (cycle 056): selection. The declared shape binds
// the selected count and composition before the load node groups
// them, and the deterministic post-load transforms (opener
// placement, duplicate-pattern and contraindication drops,
// survival appends) can break a block the load node emitted
// whole. A load-only restart reuses the exact exercise set that
// could not form whole blocks and repeats the rejection; the
// ranking still decides every other defect, and a shape ranking
// that already names selection or an earlier node stands.
func shapeRestartFloor(node pipeline.GenerationStep, gateViolations []string) pipeline.GenerationStep {
	for _, violation := range gateViolations {
		if !strings.HasPrefix(violation, "block shape:") {
			continue
		}
		if node == pipeline.StepProgramLoad || node == pipeline.StepWriteCopy {
			return pipeline.StepSelectExercises
		}
	}
	return node
}

// Line renders the ranking as the single recorded line the
// trajectory and the retry feedback share: the restart node
// first, then the ranked candidates with their probabilities.
func (r RestartRanking) Line() string {
	type scored struct {
		node        string
		probability float64
	}
	ranked := make([]scored, 0, len(r.Probabilities))
	for node, probability := range r.Probabilities {
		ranked = append(ranked, scored{node, probability})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].probability != ranked[j].probability {
			return ranked[i].probability > ranked[j].probability
		}
		return ranked[i].node < ranked[j].node
	})
	parts := make([]string, 0, len(ranked))
	for _, entry := range ranked {
		parts = append(parts, fmt.Sprintf("%s %.2f", entry.node, entry.probability))
	}
	return fmt.Sprintf("restart from %s; node ranking: %s",
		r.Node, strings.Join(parts, ", "))
}

// restartState renders the grounded state of one ranking round:
// the judge state, the defects that blocked the attempt, and the
// role of every DAG node.
func restartState(in JudgeInput, findings []pipeline.JudgeFinding, gateViolations []string) string {
	var b strings.Builder
	b.WriteString(judgeState(in))
	b.WriteString("\nFINALIZATION DEFECTS (why the attempt was rejected):\n")
	for _, violation := range gateViolations {
		b.WriteString("- deterministic gate: " + violation + "\n")
	}
	for _, finding := range findings {
		b.WriteString("- " + findingLine(finding) + "\n")
	}
	b.WriteString("\nGENERATION DAG NODES, in order, and what each owns:\n")
	for _, node := range dagNodeRoles {
		fmt.Fprintf(&b, "- %s: %s\n", node.step, node.role)
	}
	b.WriteString("The next attempt reuses every result upstream of the " +
		"restart node unchanged and re-runs the restart node and " +
		"everything downstream of it.\n")
	return b.String()
}

// FinalizationNoticeFor builds the client notice of a loop-back:
// the worst blocking finding names the reason, or the gate when
// it rejected the attempt before the judge ran.
func FinalizationNoticeFor(findings []pipeline.JudgeFinding, restart pipeline.GenerationStep, attempt int) pipeline.FinalizationNotice {
	notice := pipeline.FinalizationNotice{
		Criterion:       "deterministic_gate",
		Severity:        "blocker",
		ResponsibleStep: string(pipeline.StepDeterministicGate),
		RestartStep:     string(restart),
		Attempt:         attempt,
		NextAttempt:     attempt + 1,
	}
	weight := map[string]float64{"blocker": 3, "major": 2, "minor": 1}
	worst := -1.0
	for _, finding := range BlockingFindings(findings) {
		if score := weight[finding.Severity] + finding.Probability; score > worst {
			worst = score
			notice.Criterion = string(finding.Criterion)
			notice.Severity = finding.Severity
			notice.ResponsibleStep = finding.ResponsibleStep
		}
	}
	return notice
}
