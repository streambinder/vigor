package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/dm"
	dmprompt "github.com/streambinder/vigor/dm/prompt"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/prompt"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/util"
	"gorm.io/datatypes"
)

// DAGProgressFunc is called after each node completes, and when
// finalization rejects an attempt (the event then carries the
// notice the app shows for the loop-back).
type DAGProgressFunc func(event pipeline.ProgressEvent)

// dagStepOrder is the canonical DAG round order used to flatten node results
// into steps: position is assigned compactly across the executed nodes only,
// so the first executed node always sits at position zero.
var dagStepOrder = []pipeline.GenerationStep{
	pipeline.StepDeriveParams,
	pipeline.StepAnalyzeRecovery,
	pipeline.StepReviewHistory,
	pipeline.StepCheckConstraints,
	pipeline.StepPickType,
	pipeline.StepPickStrategy,
	pipeline.StepTargetMuscles,
	pipeline.StepHarnessLoop,
	pipeline.StepSelectExercises,
	pipeline.StepProgramLoad,
	pipeline.StepWriteCopy,
	pipeline.StepStructure,
}

// orderedSteps flattens executed DAG nodes into steps ordered by round.
func orderedSteps(nodes map[pipeline.GenerationStep]model.ModelStep) []model.ModelStep {
	return orderedStepsIn(dagStepOrder, nodes)
}

// orderedStepsIn flattens executed nodes into steps ordered by the given
// round order. The flow DAG shares it with its own order (flowStepOrder).
func orderedStepsIn(order []pipeline.GenerationStep, nodes map[pipeline.GenerationStep]model.ModelStep) []model.ModelStep {
	steps := make([]model.ModelStep, 0, len(nodes))
	for _, genStep := range order {
		node, ok := nodes[genStep]
		if !ok {
			continue
		}
		node.Step = string(genStep)
		node.Position = len(steps)
		steps = append(steps, node)
	}
	return steps
}

// TrainingDAGResume carries the completed node results of a
// GenTrainingDAG attempt, so a finalization loop-back resumes
// from the ranked node instead of restarting the whole DAG.
// Exercises and Load are the raw node outputs: the deterministic
// transforms downstream of them re-run on every attempt, so a
// resumed attempt re-derives the same program state from the
// reused selection or load. Steps is the recorded trajectory of
// the completed nodes, the source of truth for which nodes
// completed and may be reused.
type TrainingDAGResume struct {
	// Derived and DerivedStep carry the derivation the last
	// attempt ran with, so a restart from DERIVE_PARAMS hands
	// its fresh derivation to the attempts after it instead of
	// reverting to the one the service derived upfront.
	Derived     *pipeline.DerivedParams
	DerivedStep *model.ModelStep
	Health      pipeline.HealthAssessment
	History     pipeline.HistoryAnalysis
	Constraints pipeline.ConstraintExtraction
	PickedType  string
	Strategy    pipeline.Strategy
	Targeting   pipeline.MuscleTargeting
	Exercises   pipeline.ExerciseSelection
	Load        pipeline.LoadProgramming
	Steps       map[pipeline.GenerationStep]model.ModelStep
}

// restartOrdinal is the position in dagStepOrder from which a
// loop-back attempt re-runs: the restart node and everything
// downstream of it. The parallel layers restart as a layer —
// naming one of ANALYZE_RECOVERY, REVIEW_HISTORY or
// CHECK_CONSTRAINTS re-runs all three, and likewise
// PICK_STRATEGY with TARGET_MUSCLES — because their results feed
// each other through the deterministic glue between layers.
// -1 means no resume: no restart node, an unknown node, or a nil
// resume all re-run the whole DAG.
func restartOrdinal(req TrainingGenerationRequest) int {
	if req.Resume == nil || req.RestartNode == "" {
		return -1
	}
	for i, step := range dagStepOrder {
		if step != req.RestartNode {
			continue
		}
		switch step {
		case pipeline.StepReviewHistory, pipeline.StepCheckConstraints:
			return 1
		case pipeline.StepTargetMuscles:
			return 5
		case pipeline.StepHarnessLoop:
			// a harness loop-back reuses the decision-model
			// precompute and re-runs the loop (cycle 065):
			// restart at selection, downstream of the loop.
			return 8
		default:
			return i
		}
	}
	return -1
}

// cloneNodeResult deep-copies a node result through JSON, so the
// deterministic transforms that mutate a result never reach the
// copy the resume holds for the next attempt.
func cloneNodeResult[T any](result T) T {
	raw, err := json.Marshal(result)
	if err != nil {
		return result
	}
	var clone T
	if err := json.Unmarshal(raw, &clone); err != nil {
		return result
	}
	return clone
}

// retryFeedbackNote renders the correction note a retried generation
// hands to the nodes that produce exercises and activities: the exact
// failure the previous attempt was rejected with, and the standing
// rules that failure class violates. Empty feedback renders empty.
func retryFeedbackNote(feedback string) string {
	if feedback == "" {
		return ""
	}
	return "\n\n## Previous attempt rejected\n" +
		"A previous generation attempt for this same request failed: " + feedback + "\n" +
		"Do not repeat that failure. Use only exercise IDs from the provided pool, " +
		"exactly as written. Give rep-based exercises reps and duration-based exercises a duration, never the other way round. " +
		"If the failure names the copy, make every copy claim match the program."
}

// preselectedProvenance reports the methodology and type the
// user set before generation. When the service captured
// declared provenance (cycle 041), only declared values count:
// a methodology its upfront derivation filled is derived, not
// preselected, and Auto never narrates as a user choice.
// Callers without the capture keep the legacy request fields.
func preselectedProvenance(req TrainingGenerationRequest) (string, string) {
	if req.DeclaredKnown {
		return req.DeclaredMethodology, req.DeclaredType
	}
	methodology := ""
	if req.Methodology != nil {
		methodology = req.Methodology.ID
	}
	return methodology, req.Type
}

// splitMuscleProvenance divides the focus-driving muscle list
// into the part the user requested and the part the pipeline
// inferred (cycle 060). Requested means preselected before
// derivation or named by an explicit muscle element from the
// request part. A muscle named only in the gym prompt is a
// standing instruction, not the request of the day, and stays
// inferred. An explicit program is the user's literal request,
// so its muscles count as requested. Callers without the
// declared capture keep the legacy entry-field reading: the
// muscles they handed in are theirs. The split reads the
// derived elements as extracted, so it runs before element
// resolution rewrites them. A synthesized muscle element
// carries no verbatim mention and never counts as named: a
// retry reads the rewritten elements and must not promote an
// inference into a request.
func splitMuscleProvenance(req TrainingGenerationRequest, entryMuscles []string) (requested, inferred []string) {
	declared := req.DeclaredMuscles
	if !req.DeclaredKnown {
		declared = entryMuscles
	}
	asked := make(map[string]bool, len(declared))
	for _, muscle := range declared {
		asked[muscle] = true
	}
	explicitProgram := false
	if req.Derived != nil {
		explicitProgram = req.Derived.ExplicitProgram
		for _, element := range req.Derived.Elements {
			if element.Kind == "muscle" && element.Source == "request" &&
				element.Muscle != "" && element.Mention != "" {
				asked[element.Muscle] = true
			}
		}
	}
	seen := make(map[string]bool, len(req.Muscles))
	for _, muscle := range req.Muscles {
		if muscle == "" || seen[muscle] {
			continue
		}
		seen[muscle] = true
		if explicitProgram || asked[muscle] {
			requested = append(requested, muscle)
		} else {
			inferred = append(inferred, muscle)
		}
	}
	return requested, inferred
}

// GenTrainingDAG generates a training using a multi-node DAG instead of a single monolith.
// onProgress is called after each node completes (may be nil). The
// context carries the caller's cancellation: it is checked between
// layers and threaded into every model call, so a cancelled generation
// abandons its in-flight work instead of running to completion.
func GenTrainingDAG(ctx context.Context, req TrainingGenerationRequest, onProgress DAGProgressFunc) (*model.Training, []model.ModelStep, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	progress := func(step pipeline.GenerationStep) {
		if onProgress != nil {
			onProgress(pipeline.ProgressEvent{Step: step})
		}
	}

	// favorite soft bias (cycle 084): stamp the profile
	// favorites on the pool copies before any node or pick
	// reads them.
	markFavorites(&req)

	goalIDs := make([]string, len(req.Goals))
	for i, g := range req.Goals {
		goalIDs[i] = g.ID
	}

	// the why-trail needs to know which choices the user made before
	// generation: the derivation and the pick-type step may set the
	// same fields afterwards, so the preselected values are captured
	// here, before any node runs.
	methodologyPreselected, typePreselected := preselectedProvenance(req)
	entryMuscles := append([]string{}, req.Muscles...)

	nodes := make(map[pipeline.GenerationStep]model.ModelStep)
	tracker := req.Tracker
	if tracker == nil {
		tracker = NewKnowledgeTracker()
	}
	// a finalization loop-back resumes from the ranked node: the
	// upstream node results and their provenance stand, the rest
	// re-runs. Any other attempt re-earns everything but derive.
	restart := restartOrdinal(req)
	resume := req.Resume
	if resume != nil && resume.Steps == nil {
		resume.Steps = make(map[pipeline.GenerationStep]model.ModelStep)
	}
	reuse := func(step pipeline.GenerationStep) bool {
		if restart < 0 || resume == nil {
			return false
		}
		for i, candidate := range dagStepOrder {
			if candidate == step {
				_, done := resume.Steps[step]
				return done && i < restart
			}
		}
		return false
	}
	record := func(step pipeline.GenerationStep, nodeStep model.ModelStep) {
		nodes[step] = nodeStep
		if resume != nil {
			resume.Steps[step] = nodeStep
		}
	}
	if restart >= 0 {
		tracker.resetFrom(dagStepOrder, restart)
		if restart == 0 {
			// the ranking blamed the derivation itself: drop
			// the cached derivation and derive again.
			req.Derived = nil
			req.DerivedStep = nil
		}
	} else {
		tracker.resetExcept(pipeline.StepDeriveParams)
	}

	// pre-conditional step, prompted requests only: the tuning parameters a
	// guided request would carry are deduced from the raw prompt (and any
	// linked articles) before every other layer. the derivation is cached on
	// the request so generator retries — and a service layer that derived
	// upfront — reuse it instead of paying for it again.
	if req.FreeText != "" || req.GymPrompt != "" {
		if req.Derived == nil {
			declared := DeclaredParams{
				Muscles: req.Muscles, Equipment: req.EquipmentIDs,
				Type: req.Type, Flags: req.Flags,
			}
			for _, goal := range req.Goals {
				declared.Goals = append(declared.Goals, goal.ID)
			}
			if req.Methodology != nil {
				declared.Methodology = req.Methodology.ID
			}
			derived, deriveStep, err := DeriveFreeTextParams(ctx, DeriveRequest{
				Declared:           declared,
				FreeText:           req.FreeText,
				GymPrompt:          req.GymPrompt,
				Articles:           req.Articles,
				Methodologies:      req.Methodologies,
				AllGoals:           req.AllGoals,
				ValidMuscles:       req.ValidMuscles,
				ValidEquipment:     req.ValidEquipment,
				ValidTypes:         req.ValidTypes,
				ValidFlags:         req.ValidFlags,
				MovementCandidates: exerciseCandidates(req.WorkExercises, req.WarmupExercises, req.CooldownExercises),
				Correlator:         req.Correlator,
				Knowledge:          req.Knowledge,
				Tracker:            tracker,
				ConversationID:     req.Conversation.ID(),
			})
			if err != nil {
				return nil, orderedSteps(nodes), fmt.Errorf("derive params node: %w", err)
			}
			req.Derived = &derived
			record(pipeline.StepDeriveParams, deriveStep)
			progress(pipeline.StepDeriveParams)
		} else if req.DerivedStep != nil {
			record(pipeline.StepDeriveParams, *req.DerivedStep)
		}
		applyDerivedParams(&req)
		if resume != nil && req.Derived != nil {
			resume.Derived = req.Derived
			if step, ok := nodes[pipeline.StepDeriveParams]; ok {
				resume.DerivedStep = &step
			}
		}
	}

	// muscle provenance (cycle 060): which focus muscles the
	// user requested and which the pipeline inferred. Computed
	// here, while the derived elements still read as extracted:
	// element resolution later rewrites them and synthesizes
	// muscle elements from the derivation itself.
	requestedMuscles, inferredMuscles := splitMuscleProvenance(req, entryMuscles)

	// layer 0: parallel fan-out — health, history, constraints are independent
	var (
		healthResult                            pipeline.HealthAssessment
		historyResult                           pipeline.HistoryAnalysis
		constraintResult                        pipeline.ConstraintExtraction
		healthErr, historyErr, constraintErr    error
		healthStep, historyStep, constraintStep model.ModelStep
	)

	var wg sync.WaitGroup
	if reuse(pipeline.StepAnalyzeRecovery) &&
		reuse(pipeline.StepReviewHistory) &&
		reuse(pipeline.StepCheckConstraints) {
		healthResult = cloneNodeResult(resume.Health)
		historyResult = cloneNodeResult(resume.History)
		constraintResult = cloneNodeResult(resume.Constraints)
		healthStep = resume.Steps[pipeline.StepAnalyzeRecovery]
		historyStep = resume.Steps[pipeline.StepReviewHistory]
		constraintStep = resume.Steps[pipeline.StepCheckConstraints]
	} else {
		wg.Add(3)

		go func() {
			defer wg.Done()
			healthResult, healthStep, healthErr = runHealthNode(ctx, req.Conversation.ID(), req.HealthSnapshot, req.Knowledge.FactsFor(pipeline.StepAnalyzeRecovery), tracker)
			progress(pipeline.StepAnalyzeRecovery)
		}()

		go func() {
			defer wg.Done()
			historyResult, historyStep, historyErr = runHistoryNode(ctx, req.Conversation.ID(), req.RecentTrainings, req.RecentFeedback, req.AnchorTrainings, req.AnchorFeedback, req.RecentHR, req.Knowledge.FactsFor(pipeline.StepReviewHistory), tracker)
			progress(pipeline.StepReviewHistory)
		}()

		go func() {
			defer wg.Done()
			constraintResult, constraintStep, constraintErr = runConstraintsNode(ctx, req.Conversation.ID(), req.Profiles, req.Knowledge.FactsFor(pipeline.StepCheckConstraints), tracker)
			progress(pipeline.StepCheckConstraints)
		}()

		wg.Wait()
	}

	record(pipeline.StepAnalyzeRecovery, healthStep)
	record(pipeline.StepReviewHistory, historyStep)
	record(pipeline.StepCheckConstraints, constraintStep)
	if resume != nil && healthErr == nil && historyErr == nil && constraintErr == nil {
		resume.Health = cloneNodeResult(healthResult)
		resume.History = cloneNodeResult(historyResult)
		resume.Constraints = cloneNodeResult(constraintResult)
	}

	if healthErr != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("health node: %w", healthErr)
	}
	if historyErr != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("history node: %w", historyErr)
	}
	if constraintErr != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("constraints node: %w", constraintErr)
	}
	if err := ctx.Err(); err != nil {
		return nil, orderedSteps(nodes), err
	}

	// pick-type step: an auto request (no Type set, no explicit
	// program) gets one Type for the whole session, chosen from
	// the retrieved pool, before layer 1 computes its coverages
	// from the filtered pool.
	explicitProgram := req.Derived != nil && req.Derived.ExplicitProgram

	// explicit elements (cycle 022, R3-R5): the composed parts are
	// extracted with provenance and rank, exercise elements resolve
	// to soft pins against the servable pool, and the gym part joins
	// the user prompt labeled, ranked below today's request.
	if req.GymPrompt != "" && !strings.Contains(req.UserPrompt, req.GymPrompt) {
		if req.UserPrompt != "" {
			req.UserPrompt += "\n\n"
		}
		req.UserPrompt += "Gym prompt (standing instruction for this gym, lower rank than today's request): " + req.GymPrompt
	}
	elements := derivedElements(req)
	// a code-chosen substitute never matches a contraindicated
	// pattern (cycle 059); an explicit program is literal and
	// resolves without patterns, as its selection does.
	resolutionPatterns := constraintResult.ContraindicatedPatterns
	if explicitProgram {
		resolutionPatterns = nil
	}
	resolution := resolveElements(elements, req, explicitProgram, resolutionPatterns)
	// structured prompt constraints (cycle 052): subset scope
	// and numeric caps the derivation extracted. An explicit
	// program is literal and exempt.
	var promptConstraints pipeline.PromptConstraints
	if !explicitProgram && req.Derived != nil {
		promptConstraints = req.Derived.Constraints
		if promptConstraints.SubsetMode == "" && len(promptConstraints.Caps) == 0 {
			promptConstraints = derivePromptConstraints(elements, nil)
		}
	}
	conflicts := append([]pipeline.ConflictRecord{}, resolution.conflicts...)
	conflicts = append(conflicts, elementContextConflicts(req, resolution)...)

	// per-muscle feedback (cycle 025): the signals resolve against
	// the explicit elements here, before targeting, so rest caps
	// the targeting vote, emphasis books its reservation, and an
	// explicit ask that beats a signal records its conflict. No
	// signal, no change anywhere downstream. Joint pain joins the
	// constraints as a declared-pain accommodation (Q-006), the
	// shape cycle 022 already carries to selection, load and copy.
	feedback := deriveMuscleFeedback(req, resolution, explicitProgram)
	// the capacity state labels a group explicitly requested
	// only when the user asked for it (cycle 060): a requested
	// focus muscle, a named muscle element, or a pinned
	// exercise primary. An inferred-only muscle keeps its
	// feedback precedence and loses the label. This reads the
	// derived elements before the rewrite below.
	if len(feedback.capacity) > 0 {
		labelled := make(map[string]bool, len(requestedMuscles))
		for _, muscle := range requestedMuscles {
			labelled[muscle] = true
		}
		if req.Derived != nil {
			for _, element := range req.Derived.Elements {
				if element.Kind == "muscle" && element.Source == "request" &&
					element.Muscle != "" && element.Mention != "" {
					labelled[element.Muscle] = true
				}
			}
		}
		for _, pin := range resolution.pins {
			for _, muscle := range primaryMusclesOf(pin.exercise) {
				labelled[muscle] = true
			}
		}
		for muscle, entry := range feedback.capacity {
			entry.Requested = labelled[muscle]
			feedback.capacity[muscle] = entry
		}
	}
	conflicts = append(conflicts, feedbackConflicts(feedback, resolution)...)
	if phrases := jointPainAccommodations(feedback); len(phrases) > 0 {
		constraintResult.Accommodations = append(constraintResult.Accommodations, phrases...)
		constraintResult.Summary = constraintSummary(constraintResult)
	}
	if req.Derived != nil {
		req.Derived.Elements = resolution.elements
	}
	openerMinutes := resolution.openerMinutes()
	workDuration := req.Duration
	if openerMinutes > 0 && workDuration > openerMinutes {
		// opener minutes count toward the session duration but sit
		// outside the coverage budget and the priced slots (Q-005).
		workDuration -= openerMinutes
	}

	var pickStep model.ModelStep
	var err error
	if reuse(pipeline.StepPickType) {
		req.Type = resume.PickedType
		pickStep = resume.Steps[pipeline.StepPickType]
	} else {
		pickStep, err = runPickTypeNode(ctx, &req, healthResult, historyResult, constraintResult, explicitProgram, resolution.pinIDs(), tracker)
		if err == nil {
			progress(pipeline.StepPickType)
		}
	}
	record(pipeline.StepPickType, pickStep)
	if err != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("pick-type node: %w", err)
	}
	if resume != nil {
		resume.PickedType = req.Type
	}
	if err := ctx.Err(); err != nil {
		return nil, orderedSteps(nodes), err
	}

	// layer 1: strategy and muscle targeting in parallel — both depend on layer 0 only
	// explicit program mode engages when the derivation marks the request as a
	// fully specified session: downstream nodes follow its schema faithfully
	// instead of redesigning it
	derivedSummary := ""
	if req.Derived != nil {
		derivedSummary = req.Derived.Summary
	}

	var (
		strategyResult              pipeline.Strategy
		targetingResult             pipeline.MuscleTargeting
		strategyErr, targetingErr   error
		strategyStep, targetingStep model.ModelStep
	)

	// the priced-slot budget (cycle 021, R1): the duration becomes
	// slots before any exercise is chosen, and the strategy node
	// picks the methodology against the slots, not free minutes.
	// The pace follows the preselected methodology when there is
	// one; the selection budget is recomputed on the chosen one.
	strategyPace := 0.0
	if req.Methodology != nil {
		strategyPace = req.Methodology.GetWork().SlotPace
	}
	strategyBudget := pricedSlotBudget(workDuration, strategyPace)

	// standard training generation runs the agentic harness
	// (cycle 065): targeting alone at layer 1, then one tool
	// loop replaces strategy, selection, load, and creative.
	// An explicit program stays on the DAG nodes.
	harness := !explicitProgram
	if harness {
		if reuse(pipeline.StepTargetMuscles) {
			targetingResult = cloneTargeting(resume.Targeting)
			targetingStep = resume.Steps[pipeline.StepTargetMuscles]
		} else {
			targetingResult, targetingStep, targetingErr = runMuscleTargetingNode(
				ctx, req.Conversation.ID(), req.Muscles, requestedMuscles, inferredMuscles,
				req.Goals, muscleCoverage(req.WorkExercises),
				constraintResult, healthResult, historyResult, req.UserPrompt,
				explicitProgram, req.Knowledge, tracker, feedback.rest,
				feedback.capacity,
			)
			if targetingErr == nil {
				progress(pipeline.StepTargetMuscles)
			}
		}
	} else if reuse(pipeline.StepPickStrategy) && reuse(pipeline.StepTargetMuscles) {
		strategyResult = cloneNodeResult(resume.Strategy)
		targetingResult = cloneTargeting(resume.Targeting)
		strategyStep = resume.Steps[pipeline.StepPickStrategy]
		targetingStep = resume.Steps[pipeline.StepTargetMuscles]
	} else {
		wg.Add(2)

		go func() {
			defer wg.Done()
			strategyResult, strategyStep, strategyErr = runStrategyNode(
				ctx, req.Conversation, req.Goals, req.Methodology, req.Methodologies,
				methodologyCoverage(req.WorkExercises, req.Methodologies),
				healthResult, historyResult,
				req.UserPrompt, req.Duration, req.SkipWarmupCooldown,
				explicitProgram, strategyBudget,
				req.Knowledge.FactsFor(pipeline.StepPickStrategy), tracker,
			)
			progress(pipeline.StepPickStrategy)
		}()

		go func() {
			defer wg.Done()
			targetingResult, targetingStep, targetingErr = runMuscleTargetingNode(
				ctx, req.Conversation.ID(), req.Muscles, requestedMuscles, inferredMuscles,
				req.Goals, muscleCoverage(req.WorkExercises),
				constraintResult, healthResult, historyResult, req.UserPrompt,
				explicitProgram, req.Knowledge, tracker, feedback.rest,
				feedback.capacity,
			)
			progress(pipeline.StepTargetMuscles)
		}()

		wg.Wait()
	}

	if !harness {
		record(pipeline.StepPickStrategy, strategyStep)
	}
	record(pipeline.StepTargetMuscles, targetingStep)
	if resume != nil && strategyErr == nil && targetingErr == nil {
		if !harness {
			resume.Strategy = cloneNodeResult(strategyResult)
		}
		resume.Targeting = cloneTargeting(targetingResult)
	}

	if strategyErr != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("strategy node: %w", strategyErr)
	}
	if targetingErr != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("muscle targeting node: %w", targetingErr)
	}
	targetingResult = reconcileFeedbackTargeting(targetingResult, feedback)

	if harness {
		progress(pipeline.StepHarnessLoop)
		env := &harnessEnv{
			req: req, health: healthResult, history: historyResult,
			constraints: constraintResult, targeting: targetingResult,
			resolution: resolution, feedback: feedback,
			promptConstraints: promptConstraints, conflicts: conflicts,
			workDuration: workDuration, openerMinutes: openerMinutes,
			derivedSummary:    derivedSummary,
			effectivePatterns: constraintResult.ContraindicatedPatterns,
			requestedMuscles:  requestedMuscles,
			inferredMuscles:   inferredMuscles,
			tracker:           tracker,
		}
		// the servable pool can empty after retrieval returned
		// trainable stations (cycle 077): an exclusion, a
		// contraindicated pattern, the avoid list, a rested
		// primary, or an exclusive subset removes the last
		// stations of the pool retrieval narrowed. The loop
		// never starts on an empty search pool; the typed
		// diagnosis names the binding dimensions so the
		// service drops a derived one and re-retrieves, or
		// returns the pool-empty error for a declared one.
		if empty, emptyErr := env.servablePoolEmpty(); emptyErr != nil {
			return nil, orderedSteps(nodes), emptyErr
		} else if empty != nil {
			return nil, orderedSteps(nodes), empty
		}
		outcome, err := runHarnessLoop(ctx, env)
		if outcome != nil {
			record(pipeline.StepHarnessLoop, harnessStep(outcome))
		}
		if err != nil {
			return nil, orderedSteps(nodes), err
		}
		// production finalization is the shared path validate
		// already judged: the committed draft takes every
		// deterministic post-commit transformation once, here,
		// and the artifact returned is the artifact validate
		// approved. No downstream transform chain re-runs for
		// the harness; the explicit-program DAG below is
		// unchanged.
		finalized, err := env.finalizeDraft(outcome.Draft)
		if err != nil {
			return nil, orderedSteps(nodes), err
		}
		strategyResult = finalized.Strategy
		record(pipeline.StepPickStrategy, harnessPartStep(outcome, strategyResult))
		progress(pipeline.StepPickStrategy)
		record(pipeline.StepSelectExercises, harnessPartStep(outcome, finalized.Selection))
		progress(pipeline.StepSelectExercises)
		record(pipeline.StepProgramLoad, harnessPartStep(outcome, finalized.Load))
		progress(pipeline.StepProgramLoad)
		record(pipeline.StepWriteCopy, harnessPartStep(outcome, finalized.Copy))
		progress(pipeline.StepWriteCopy)
		if resume != nil {
			resume.Strategy = cloneNodeResult(strategyResult)
			resume.Exercises = cloneNodeResult(finalized.Selection)
			resume.Load = cloneNodeResult(finalized.Load)
		}
		training := finalized.Training
		progress(pipeline.StepStructure)
		for node, step := range nodes {
			if rec, ok := tracker.RecordFor(node); ok {
				nodes[node] = annotateStepKnowledge(step, rec)
			}
		}
		training.KnowledgeProvenance = tracker.provenance()
		training.UsedKnowledge = tracker.usedKnowledge()
		training.FactIndices = nil
		return training, orderedSteps(nodes), nil
	}

	// resolve the strategy's chosen methodology to the full knowledge object.
	// done before exercise selection so the density band (exercises_per_hour) and
	// reps/duration mode can be sourced from the record rather than hardcoded.
	resolvedMethodology := req.Methodology
	if resolvedMethodology == nil || resolvedMethodology.ID != strategyResult.Methodology {
		for i := range req.Methodologies {
			if req.Methodologies[i].ID == strategyResult.Methodology {
				resolvedMethodology = &req.Methodologies[i]
				break
			}
		}
	}
	if resolvedMethodology == nil {
		return nil, orderedSteps(nodes), fmt.Errorf("strategy picked unknown methodology: %s", strategyResult.Methodology)
	}

	// cardio work only where the methodology admits it or the
	// user pinned it: an unrequested cardio station must not fill
	// a coverage slot of a rep-based session. The pool narrows
	// here, before selection, so compensation and coverage
	// injection read the same pool and cannot re-add it.
	req.WorkExercises = filterUnrequestedCardioWork(
		req.WorkExercises, resolvedMethodology, explicitProgram, resolution.pinIDs())
	req.WorkExercises = filterMobilityWorkPool(
		req.WorkExercises, resolvedMethodology, explicitProgram, resolution.pinIDs())
	// an exclusive subset narrows the pool to subset primary
	// work plus pins (cycle 052); a pin outside wins, declared.
	if !explicitProgram {
		req.WorkExercises = filterWorkPoolToSubset(
			req.WorkExercises, promptConstraints, resolution.pinIDs())
		conflicts = append(conflicts, promptConstraintConflicts(
			promptConstraints, resolvedMethodology.GetWork().Repeats, resolution)...)
	}

	// the selection budget on the chosen methodology's pace, and the
	// coverage reservation booked against it (cycle 021, R2/R9):
	// Jev primaries, user muscles, coverage to the soft
	// threshold, pattern slots. Explicit programs transcribe
	// their source and book nothing.
	selectionBudget := pricedSlotBudget(workDuration, resolvedMethodology.GetWork().SlotPace)
	slotCount := selectionBudget.count()
	if slotCount == 0 {
		_, slotCount = exerciseCountBand(resolvedMethodology, workDuration)
	}
	targeted := len(req.Muscles) > 0 && len(req.Muscles) < len(sevenGroups)
	// subset scope decides targeted (cycle 052): exclusive
	// scopes coverage inside the subset, emphasis keeps the
	// global threshold the derived muscles would switch off.
	switch promptConstraints.SubsetMode {
	case "exclusive":
		targeted = true
	case "emphasis":
		targeted = false
	}
	if cap := promptConstraints.Cap("exercises"); cap > 0 && cap < slotCount {
		slotCount = cap
	}
	if !explicitProgram {
		// whole blocks only (cycle 056): a fixed block size
		// above one rounds the budget down to a count the
		// declared shape can hold.
		slotCount = shapeSlotCount(slotCount, resolvedMethodology.GetWork())
	}
	var reservationPlan []pipeline.ReservationRecord
	if !explicitProgram {
		// the capacity derivation already counted the weekly
		// series on the same boundary; partner generation
		// derives no capacity and counts here as before.
		weeklySeries := feedback.weeklySeries
		if weeklySeries == nil {
			weeklySeries = weeklyFractionalSeries(req.RecentTrainings,
				recentCatalogOrPool(req), req.RecentFeedback, clock.Now())
		}
		reservationPlan = planReservation(reservationInput{
			targeting:        targetingResult,
			userMuscles:      req.Muscles,
			requestedMuscles: requestedMuscles,
			inferredMuscles:  inferredMuscles,
			durationMinutes:  workDuration,
			targeted:         targeted,
			slotCount:        slotCount,
			weeklySeries:     weeklySeries,
			restMuscles:      feedback.rest,
			emphasis:         feedback.emphasis,
			subset:           promptConstraints.ExclusiveSubset(),
		})
	}

	// an explicit program is the user's own literal request: contraindicated
	// patterns never filter or reshape it. The selection, the deterministic
	// filter and pin enforcement all run without them, and the patterns
	// surface downstream as cautions in the session copy instead.
	effectivePatterns := constraintResult.ContraindicatedPatterns
	selectionConstraints := constraintResult
	if explicitProgram {
		effectivePatterns = nil
		selectionConstraints.ContraindicatedPatterns = nil
	}

	// an exclusive subset masks targeting scores outside it
	// (cycle 052), so no downstream reader of the raw scores
	// books or injects outside work.
	if subset := promptConstraints.ExclusiveSubset(); subset != nil {
		for muscle := range targetingResult.Scores {
			if !subset[muscle] {
				delete(targetingResult.Scores, muscle)
			}
		}
	}

	// layer 2: exercise selection
	var exerciseResult pipeline.ExerciseSelection
	var exerciseStep model.ModelStep
	if reuse(pipeline.StepSelectExercises) {
		exerciseResult = cloneNodeResult(resume.Exercises)
		exerciseStep = resume.Steps[pipeline.StepSelectExercises]
	} else {
		exerciseResult, exerciseStep, err = runExercisesNode(
			ctx, req.Conversation, strategyResult, targetingResult, selectionConstraints, historyResult,
			req.WorkExercises, req.WarmupExercises, req.CooldownExercises,
			req.FavoriteExercises, req.RecentExerciseIDs,
			req.Knowledge.FactsFor(pipeline.StepSelectExercises),
			chosenKnowledgeNote(resolvedMethodology, req.Knowledge, req.Flags), tracker,
			resolvedMethodology, req.SkipWarmupCooldown, workDuration,
			explicitProgram, req.Type, req.Flags, derivedSummary, req.RetryFeedback,
			reservationPlan, slotCount+openerSlot(resolution), slotCount,
			reservationSoftFloor(workDuration, targeted, feedback.rest),
			elementPromptNote(resolution, effectivePatterns)+promptConstraintNote(promptConstraints)+feedbackPromptNote(feedback)+staleAnchorNote(historyResult)+progressionCeilingNote(req, historyResult, resolvedMethodology, feedback.challenge),
			feedback.rest, resolution.unchosenIDs(),
		)
		if err == nil {
			progress(pipeline.StepSelectExercises)
		}
	}
	record(pipeline.StepSelectExercises, exerciseStep)
	if err != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("exercises node: %w", err)
	}
	if resume != nil {
		resume.Exercises = cloneNodeResult(exerciseResult)
	}

	// deterministic safety net: the selection LLM can still leak a
	// contraindicated or avoided exercise into a warmup/cooldown phase, so
	// drop any such selection across all phases before pin enforcement.
	// Explicit programs run without patterns (see above): only the
	// history avoid-list still drops selections there.
	selectionBeforeFilter := exerciseResult
	// soft pins survive the filter (cycle 022, R4): the explicit
	// element wins over the contraindication, recorded below.
	exerciseResult = filterContraindicatedExercisesKeep(exerciseResult,
		effectivePatterns, historyResult.AvoidExercises, resolution.pinIDs(),
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
	// still-sore rest (cycle 025, R3): a selected primary exercise
	// for a rested muscle drops here, and the compensation below
	// reallocates its slot to the surviving groups. Soft pins
	// survive: the explicit override already recorded its conflict.
	exerciseResult = filterRestedSelection(exerciseResult, feedback.rest,
		resolution.pinIDs(), req.WorkExercises)
	conflicts = append(conflicts, typeFilterConflicts(resolution, req.Type)...)
	conflicts = append(conflicts, contraindicationConflicts(resolution, effectivePatterns, historyResult.AvoidExercises)...)

	// deterministic compensation (cycle 021, R3): the filter can only
	// remove; what it removed is repaired here — a same-pattern
	// substitute when the muscle may train, a reallocation to the
	// surviving groups when it must rest — instead of the session
	// collapsing onto whatever survived (M4).
	var injectedCompensation map[string]string
	if !explicitProgram {
		var compensations []pipeline.CompensationRecord
		exerciseResult, compensations, injectedCompensation = compensateConstraints(
			exerciseResult,
			removedWorkExercises(selectionBeforeFilter, exerciseResult, req.WorkExercises),
			targetingResult, req.WorkExercises,
			req.RecentExerciseIDs, historyResult.AvoidExercises,
			effectivePatterns, slotCount, feedback.rest, resolution.unchosenIDs(),
		)
		exerciseResult.Compensations = compensations
	}

	// soft-pin enforcement (cycle 022, R4): a pin the selection
	// dropped takes its slot back, recorded.
	conflicts = append(conflicts, enforceSoftPinSelection(&exerciseResult, resolution, slotCount+openerSlot(resolution))...)

	if explicitProgram {
		// the selection node may still swap a pinned movement for a pool
		// neighbor; restore pins deterministically. The avoid-list is the
		// only grounded substitution left: contraindications never are.
		enforceExplicitPins(&exerciseResult, req.PinnedExercises,
			effectivePatterns, historyResult.AvoidExercises)
	}

	// deterministic targeting coverage: a muscle the user requested and
	// the targeting node made primary must not lose every exercise to
	// the contraindication filter without a substitute. The filter above
	// can only drop; this appends the first pool exercise for the muscle
	// that passes the same filters, so the session still trains what was
	// asked for instead of silently collapsing onto the surviving muscles.
	// The injection respects the selection density band: the band caps
	// the work-exercise count for this duration, so an injection that
	// would push past it is skipped instead of inflating the work block
	// the load then multiplies by repeats.
	// the slot budget caps the injection: a reserved slot is never
	// blocked by it, an unreserved one is.
	exerciseResult, injectedTargeted := ensureTargetedMuscleCoverage(
		exerciseResult,
		targetingResult,
		req.Muscles,
		req.WorkExercises,
		req.RecentExerciseIDs,
		explicitProgram,
		effectivePatterns,
		historyResult.AvoidExercises,
		slotCount+openerSlot(resolution), resolution.unchosenIDs(), feedback.rest,
	)

	// the element extraction and its conflict records ride the
	// selection step (cycle 022, R5). The explicit flag rides
	// it too (cycle 075), code-written over whatever the
	// selection draft carried: trajectory readers see the
	// classification this generation ran under.
	exerciseResult.Elements = resolution.elements
	exerciseResult.Conflicts = conflicts
	exerciseResult.ExplicitProgram = explicitProgram

	// loud failure (cycle 021, R6): a selection with no usable work
	// exercise fails here instead of flowing into the load node and
	// returning an empty session in silence.
	workSelected := 0
	for _, s := range exerciseResult.Exercises {
		if s.Phase == "work" {
			workSelected++
		}
	}
	if workSelected == 0 {
		return nil, orderedSteps(nodes), fmt.Errorf("exercises node: %w", ErrDegenerateGeneration)
	}

	// the persisted selection step shows the selection the session
	// actually trains from: reservation, compensation and cleanup
	// records included.
	if out, err := json.Marshal(exerciseResult); err == nil {
		payload := exerciseStep.LLM.Data()
		payload.Output = string(out)
		exerciseStep.LLM = datatypes.NewJSONType(payload)
		nodes[pipeline.StepSelectExercises] = exerciseStep
	}

	// build exercise metadata maps for the load node (mode tags, weighted flags)
	exerciseModes := make(map[string]string)
	weightedExercises := make(map[string]bool)
	exerciseDifficulty := make(map[string]int)
	workByID := make(map[string]model.Exercise, len(req.WorkExercises))
	exercisesByID := make(map[string]model.Exercise, len(req.WorkExercises)+len(req.WarmupExercises)+len(req.CooldownExercises))
	for _, ex := range req.WorkExercises {
		exerciseModes[ex.ID] = ex.Mode
		exerciseDifficulty[ex.ID] = ex.Difficulty
		workByID[ex.ID] = ex
		exercisesByID[ex.ID] = ex
		if ex.Loadable {
			weightedExercises[ex.ID] = true
		}
	}
	for _, ex := range req.WarmupExercises {
		exerciseModes[ex.ID] = ex.Mode
		exerciseDifficulty[ex.ID] = ex.Difficulty
		exercisesByID[ex.ID] = ex
	}
	for _, ex := range req.CooldownExercises {
		exerciseModes[ex.ID] = ex.Mode
		exerciseDifficulty[ex.ID] = ex.Difficulty
		exercisesByID[ex.ID] = ex
	}
	// the element and pinned catalogs join the metadata view
	// (cycle 041): a pinned exercise the pool did not carry
	// still prices its load target, the same catalog view the
	// gate and judge already read.
	for _, pool := range [][]model.Exercise{req.ElementCatalog, req.PinnedExercises} {
		for _, ex := range pool {
			if _, known := exercisesByID[ex.ID]; known {
				continue
			}
			exerciseModes[ex.ID] = ex.Mode
			exerciseDifficulty[ex.ID] = ex.Difficulty
			exercisesByID[ex.ID] = ex
			if ex.Loadable {
				weightedExercises[ex.ID] = true
			}
		}
	}

	// layer 3: load programming
	var loadTargets []pipeline.LoadTarget
	var loadResult pipeline.LoadProgramming
	var loadStep model.ModelStep
	if reuse(pipeline.StepProgramLoad) {
		loadResult = cloneNodeResult(resume.Load)
		loadStep = resume.Steps[pipeline.StepProgramLoad]
	} else {
		loadTargets = loadTargetsFor(req, exerciseResult, historyResult,
			resolvedMethodology, exercisesByID, feedback, resolution, effectivePatterns)
		loadResult, loadStep, err = runLoadNode(
			ctx, req.Conversation, strategyResult, exerciseResult, historyResult,
			loadTargets,
			healthResult,
			exerciseModes, weightedExercises, exerciseDifficulty, resolvedMethodology,
			req.Modifiers, req.ModifierVariants,
			req.Knowledge.FactsFor(pipeline.StepProgramLoad),
			chosenKnowledgeNote(resolvedMethodology, req.Knowledge, nil), tracker,
			req.EquipmentIDs, req.FavoriteEquipmentIDs,
			req.SkipWarmupCooldown, req.Duration,
			explicitProgram, derivedSummary, req.RetryFeedback,
			elementPromptNote(resolution, effectivePatterns)+promptConstraintNote(promptConstraints)+feedbackPromptNote(feedback)+staleAnchorNote(historyResult)+progressionCeilingNote(req, historyResult, resolvedMethodology, feedback.challenge),
			promptConstraints,
		)
		if err == nil {
			progress(pipeline.StepProgramLoad)
		}
	}
	record(pipeline.StepProgramLoad, loadStep)
	if err != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("load node: %w", err)
	}
	if resume != nil {
		resume.Load = cloneNodeResult(loadResult)
	}

	// deterministic cleanup + loud failure on the raw load output
	// (cycle 021, R6): invented, duplicated and unusable activities
	// go first. Zero usable work fails the generation here, before
	// the coverage enforcement below: enforcement recovers a dropped
	// booked exercise, it never resurrects an empty program.
	var rawUsableWork int
	var rawCleanupNotes []string
	loadResult, rawCleanupNotes, rawUsableWork = cleanupLoad(loadResult, exerciseResult,
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises, req.ElementCatalog, req.PinnedExercises)
	for _, note := range rawCleanupNotes {
		log.Debug().Str("note", note).Msg("load cleanup")
	}
	if rawUsableWork == 0 {
		return nil, orderedSteps(nodes), fmt.Errorf("program load node: %w", ErrDegenerateGeneration)
	}

	if explicitProgram {
		// the load node occasionally rotates exercises between rounds of an
		// explicit program; pin every work block to the selection's own order.
		normalizeBlockActivityOrder(&loadResult, exerciseResult)
	}

	// the load node is an LLM and may drop injected exercises when
	// building routines; the survival guarantee holds for the targeted
	// substitutes
	// injected at selection time: the load node must not drop the only
	// exercise that trains a requested primary muscle.
	// survival guard (cycle 050): a restored block honors the same
	// contraindication, avoid-list, rest and dose validity as a
	// selected exercise; a refused append is recorded.
	targetByID := make(map[string]pipeline.LoadTarget, len(loadTargets))
	for _, target := range loadTargets {
		targetByID[target.ExerciseID] = target
	}
	avoidSet := make(map[string]bool, len(historyResult.AvoidExercises))
	for _, id := range historyResult.AvoidExercises {
		avoidSet[id] = true
	}
	guard := survivalGuard{
		patterns: effectivePatterns,
		avoid:    avoidSet,
		rest:     feedback.rest,
		targets:  targetByID,
		keepIDs:  resolution.pinIDs(),
	}
	var survivals []pipeline.SurvivalRecord
	var survivalRecords []pipeline.SurvivalRecord
	loadResult, survivalRecords = enforceMuscleCoverage(loadResult, injectedTargeted, workByID, exerciseModes, guard)
	survivals = append(survivals, survivalRecords...)

	// and for the reservation fills and compensation substitutes
	// (cycle 021, R2/R3): a booked slot the load drops is re-added,
	// so the coverage the reservation promised survives programming.
	injectedBooked := bookedSurvivalExercises(
		exerciseResult.Reservations, exerciseResult, injectedCompensation, workByID)
	loadResult, survivalRecords = enforceMuscleCoverage(loadResult, injectedBooked, workByID, exerciseModes, guard)
	survivals = append(survivals, survivalRecords...)
	// an extra emphasis slot keeps its second primary exercise
	// through the load the same way (cycle 025): one surviving
	// exercise is the first slot's coverage, not the emphasis.
	loadResult, survivalRecords = enforceEmphasisLoad(loadResult, exerciseResult.Reservations,
		exerciseResult, workByID, exerciseModes, guard)
	survivals = append(survivals, survivalRecords...)

	// soft-pin survival in the load (cycle 022, R4): the opener
	// opens the work routine at the asked minutes, a dropped named
	// exercise returns, an excluded exercise leaves. Repairs
	// record the load as the opponent the prompt beat, and the
	// selection step is re-recorded with the final records.
	records, pinSurvivals := enforceSoftPinLoad(&loadResult, resolution, guard)
	survivals = append(survivals, pinSurvivals...)
	if len(records) > 0 || len(survivals) > 0 {
		conflicts = append(conflicts, records...)
		exerciseResult.Conflicts = conflicts
		exerciseResult.Survivals = survivals
		if out, err := json.Marshal(exerciseResult); err == nil {
			payload := exerciseStep.LLM.Data()
			payload.Output = string(out)
			exerciseStep.LLM = datatypes.NewJSONType(payload)
			nodes[pipeline.StepSelectExercises] = exerciseStep
		}
	}

	// last safety net: the load node output is what gets persisted, so
	// re-check its activities against the same patterns and avoid-list
	// that guarded the selection, before the copy node sees the program.
	// Explicit programs run without patterns (see above): only the
	// history avoid-list still drops activities there.
	loadResult = filterContraindicatedActivitiesKeep(loadResult,
		effectivePatterns, historyResult.AvoidExercises, resolution.pinIDs(),
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
	loadResult = filterRestedLoad(loadResult, feedback.rest,
		resolution.pinIDs(), req.WorkExercises)
	// one heavy station per movement pattern per block while a
	// contraindicated pattern is in force: the duplicated stack
	// leaves deterministically instead of depending on the
	// judge's reading of it. Pins stay, recorded upstream.
	if !explicitProgram {
		loadResult = dropDuplicateHeavyPatternActivities(loadResult,
			len(effectivePatterns) > 0, resolution.pinIDs(), exercisesByID)
	}

	// explicit-pin survival in the load (cycle 067): the literal
	// program's pins were guaranteed only in the selection, so a
	// pin the load node dropped, or a filter above removed, is
	// restored here with a valid dose, recorded. Rest yields to
	// the literal program, as it does in the selection; the
	// avoid-list does not, and its refusal is recorded.
	if explicitProgram {
		explicitGuard := guard
		explicitGuard.rest = nil
		explicitRecords, explicitSurvivals := enforceExplicitPinLoad(
			&loadResult, req.PinnedExercises, promptConstraints,
			resolvedMethodology.GetWork().Repeats, explicitGuard)
		if len(explicitRecords) > 0 || len(explicitSurvivals) > 0 {
			conflicts = append(conflicts, explicitRecords...)
			survivals = append(survivals, explicitSurvivals...)
			exerciseResult.Conflicts = conflicts
			exerciseResult.Survivals = survivals
			if out, err := json.Marshal(exerciseResult); err == nil {
				payload := exerciseStep.LLM.Data()
				payload.Output = string(out)
				exerciseStep.LLM = datatypes.NewJSONType(payload)
				nodes[pipeline.StepSelectExercises] = exerciseStep
			}
		}
	}

	// single-exercise deload (cycle 021, R5): a stalled exercise is
	// lightened alone; the rest of the session keeps progressing.
	deloaded := make(map[string]bool)
	for _, progression := range historyResult.Progressions {
		if progression.Action == "deload" {
			deloaded[progression.ExerciseID] = true
		}
	}
	var deloadNotes []string
	loadResult, deloadNotes = applyDeload(loadResult, deloaded)
	for _, note := range deloadNotes {
		log.Debug().Str("note", note).Msg("deload applied")
	}

	// joint-pain cautious load and readiness scaling (cycle 025,
	// Q-006/Q-008), after the deload and never stacking on it: an
	// exercise one mechanism scaled is skipped by the next. An
	// explicit program is literal and scales nothing; its joint
	// pain surfaces as cautions and conflict records instead.
	var cautiousApplied []string
	var loadCautiousApplied []string
	var readinessDetail string
	var cautiousScaled, loadCautiousScaled, skipScaling map[string]bool
	var accelerated map[string]bool
	var readinessApplied bool
	if !explicitProgram {
		loadResult, cautiousApplied, cautiousScaled = applyCautiousLoad(
			loadResult, feedback.jointPain, workByID, deloaded,
			resolvedMethodology.GetWork().RestStepSeconds)
		// recent-load cautious scaling (cycle 031) rides the same
		// mechanism and skip set: one mechanism owns an exercise,
		// and each applied scaling earns its own reason line.
		skipCautious := make(map[string]bool, len(deloaded)+len(cautiousScaled))
		for id := range deloaded {
			skipCautious[id] = true
		}
		for id := range cautiousScaled {
			skipCautious[id] = true
		}
		loadResult, loadCautiousApplied, loadCautiousScaled = applyCautiousLoad(
			loadResult, feedback.loadCautious, workByID, skipCautious,
			resolvedMethodology.GetWork().RestStepSeconds)
		skipScaling = make(map[string]bool,
			len(deloaded)+len(cautiousScaled)+len(loadCautiousScaled))
		for id := range skipCautious {
			skipScaling[id] = true
		}
		for id := range loadCautiousScaled {
			skipScaling[id] = true
		}
		// the opener minutes are the user's explicit ask:
		// readiness scaling moves the work around them, never
		// the opener pin itself.
		for id := range resolution.openerPinIDs() {
			skipScaling[id] = true
		}
		loadResult, readinessDetail, readinessApplied, accelerated = applyReadiness(
			loadResult, healthResult, req.HealthSnapshot, feedback,
			skipScaling, loadResult.LoadTargets, req.LoadClasses,
			workByID, effectivePatterns,
			resolvedMethodology.GetWork().RestStepSeconds)
		if !readinessApplied {
			readinessDetail = ""
		}
	}

	// deterministic cleanup + loud failure (cycle 021, R6): invented,
	// duplicated and unusable activities go; zero usable work
	// exercises fails the generation instead of returning a degraded
	// session in silence.
	var cleanupNotes []string
	var usableWork int
	loadResult, cleanupNotes, usableWork = cleanupLoad(loadResult, exerciseResult,
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises, req.ElementCatalog, req.PinnedExercises)
	for _, note := range cleanupNotes {
		log.Debug().Str("note", note).Msg("load cleanup")
	}
	if usableWork == 0 {
		return nil, orderedSteps(nodes), fmt.Errorf("program load node: %w", ErrDegenerateGeneration)
	}

	// scaling provenance rides the recorded targets (cycle
	// 085) and the load step re-records the scaled program,
	// so anchor extraction reads the brake that cut the
	// serve instead of ratcheting the capacity down.
	loadResult.LoadTargets = annotateScaledTargets(
		loadResult.LoadTargets, loadResult,
		scalingReasons(loadResult.LoadTargets, deloaded,
			cautiousScaled, loadCautiousScaled, skipScaling,
			readinessApplied, accelerated))
	if out, err := json.Marshal(loadResult); err == nil {
		payload := loadStep.LLM.Data()
		payload.Output = string(out)
		loadStep.LLM = datatypes.NewJSONType(payload)
		nodes[pipeline.StepProgramLoad] = loadStep
	}

	// rests land on the step the methodology declares in its
	// knowledge record first, then the compound rest floor it
	// declares applies, rotation counted: straight sets gain
	// the rest they lack, rounded up to the step, and a
	// rotating block whose interval already meets the floor
	// stands. An explicit program keeps its rests.
	if !explicitProgram {
		work := resolvedMethodology.GetWork()
		loadResult = quantizeLoadRests(loadResult, work.RestStepSeconds)
		loadResult = enforceCompoundRestFloor(loadResult,
			work.MinCompoundRestSeconds, work.RestStepSeconds, exercisesByID)
	}

	copyTargeting := targetingResult
	// copy-facing selection: the same staleness reaches the copy node
	// through the selection's excluded list — an injected exercise
	// listed as set aside, or an exclusion blaming a muscle the
	// program trains by construction. The persisted selection keeps
	// the original; only the creative node sees the reconciled view.
	injectedAll := make(map[string]string, len(injectedTargeted))
	for muscle, exerciseID := range injectedTargeted {
		injectedAll[muscle] = exerciseID
	}
	copyExercises := filterSelectionToLoadForCopy(
		reconcileSelectionForCopy(exerciseResult, injectedAll, exercisesByID), loadResult)
	uncoveredMuscles := uncoveredPrimaryMuscles(targetingResult, loadResult, workByID)
	// the copy focus names only primaries the program covers
	// (cycle 041); the uncovered list still reaches the copy
	// node as the explicit do-not-claim record.
	if len(uncoveredMuscles) > 0 {
		uncovered := make(map[string]bool, len(uncoveredMuscles))
		for _, muscle := range uncoveredMuscles {
			uncovered[muscle] = true
		}
		kept := make([]string, 0, len(copyTargeting.PrimaryMuscles))
		for _, muscle := range copyTargeting.PrimaryMuscles {
			if !uncovered[muscle] {
				kept = append(kept, muscle)
			}
		}
		copyTargeting.PrimaryMuscles = kept
	}

	// layer 4: creative copy (language-native)
	language := "English"
	if len(req.Profiles) > 0 && req.Profiles[0].Language != "" {
		language = req.Profiles[0].Language
	}
	// explicit-program cautions: the requested movements stay in the session
	// even where they touch a contraindicated pattern; the copy flags them.
	var cautionMovements []string
	if explicitProgram && len(constraintResult.ContraindicatedPatterns) > 0 {
		cautionMovements = requestedMovementNames(exerciseResult, req, workByID)
	}
	// soft-pin cautions (cycle 022, R4): a pin that beat the
	// contraindication filter is flagged in the copy with the same
	// care instruction as an explicit-program movement.
	for _, pin := range resolution.pins {
		if matchesContraindicatedPattern(pin.exercise, constraintResult.ContraindicatedPatterns) {
			cautionMovements = append(cautionMovements, pin.exercise.Name)
		}
	}
	// joint-pain cautions (cycle 025, Q-006): a pinned exercise
	// training a joint-pain muscle as primary is flagged the same
	// way, declared-pain shape.
	for _, pin := range resolution.pins {
		for _, muscle := range feedback.jointPain {
			if hasPrimaryMuscle(pin.exercise, muscle) {
				cautionMovements = append(cautionMovements, pin.exercise.Name)
				break
			}
		}
	}

	// the feedback decision reasons (cycle 025, R6): one line per
	// effect that actually applied, recorded in the selection step
	// so copy and judge read the same record.
	feedbackReasons := feedbackEffectReasons(feedback, exerciseResult.Reservations,
		loadResult, workByID, cautiousApplied, loadCautiousApplied,
		deloadNotes, readinessDetail)
	exerciseResult.FeedbackReasons = feedbackReasons
	conflicts = enrichConflictRecords(conflicts, resolution.elements)
	exerciseResult.Conflicts = conflicts
	exerciseResult.Constraints = promptConstraints
	if out, err := json.Marshal(exerciseResult); err == nil {
		payload := exerciseStep.LLM.Data()
		payload.Output = string(out)
		exerciseStep.LLM = datatypes.NewJSONType(payload)
		nodes[pipeline.StepSelectExercises] = exerciseStep
	}

	// copy-facing constraints (cycle 025): the joint-pain
	// accommodation copy and why-trail read is anchored to the
	// effect that actually applied — avoided primary work never
	// declares a cautious load, and no effect declares nothing.
	copyConstraints := copyFacingConstraints(constraintResult, feedback,
		loadResult, workByID, cautiousApplied)

	// the why-trail carries every influencing step's reason to the
	// creative node: it is read out of the recorded trajectory steps,
	// never recomputed.
	whyTrail := buildWhyTrail(whyTrailInput{
		req:                    &req,
		derived:                req.Derived,
		deriveStep:             nodes[pipeline.StepDeriveParams],
		methodologyPreselected: methodologyPreselected,
		typePreselected:        typePreselected,
		requestedMuscles:       requestedMuscles,
		inferredMuscles:        inferredMuscles,
		health:                 healthResult,
		healthStep:             nodes[pipeline.StepAnalyzeRecovery],
		history:                historyResult,
		constraints:            copyConstraints,
		constraintStep:         nodes[pipeline.StepCheckConstraints],
		pickStep:               nodes[pipeline.StepPickType],
		strategy:               strategyResult,
		targetingStep:          nodes[pipeline.StepTargetMuscles],
		capacity:               feedback.capacity,
		feedbackReasons:        feedbackReasons,
		readinessApplied:       readinessDetail != "",
	})
	// one why-trail line carries the conflict records to the copy
	// (cycle 022, R5): every element that met an opponent is named
	// with who won, so no win is silent.
	copyConflicts := reconcileConflictsForCopy(
		append([]pipeline.ConflictRecord{}, conflicts...),
		loadResult, exercisesByID, strategyResult.Methodology)
	conflictLine := conflictCopyLine(copyConflicts, language)
	if conflictLine != "" {
		whyTrail = append(whyTrail, pipeline.DecisionReason{
			Decision: "explicit-element",
			Subject:  "explicit elements",
			Detail:   conflictLine,
		})
	}

	var creativeResult pipeline.CreativeCopy
	var creativeStep model.ModelStep
	creativeResult, creativeStep, err = runCreativeNode(
		ctx, req.Conversation, language, strategyResult, copyTargeting, copyExercises, historyResult, copyConstraints,
		loadResult, healthResult, derivedSummary, uncoveredMuscles,
		cautionMovements, userConditionsText(req.Profiles), whyTrail, req.RetryFeedback,
		tracker.usedKnowledge().Render(NodeFactCaps[pipeline.StepWriteCopy]),
		readinessDetail != "",
		programCopyFacts(loadResult, exercisesByID),
	)
	record(pipeline.StepWriteCopy, creativeStep)
	if err != nil {
		return nil, orderedSteps(nodes), fmt.Errorf("creative node: %w", err)
	}
	progress(pipeline.StepWriteCopy)

	// the conflict line is guaranteed in the copy, not left to the
	// model's discretion: when the description omitted an element
	// that met an opponent, the line is appended verbatim.
	if conflictLine != "" {
		// the copy may already weave the conflict in its own
		// language (the muscle alias, the opponent in local
		// words): appending the raw line then only duplicates
		// the claim in internal labels.
		if !copyAlreadyWeavesConflicts(
			creativeResult.Description, copyConflicts, req.Knowledge.Muscles) {
			creativeResult.Description = strings.TrimSpace(creativeResult.Description + " " + conflictLine)
		}
	}

	// assemble training from load programming + creative copy
	training := assembleTraining(loadResult, creativeResult, strategyResult)
	if !explicitProgram {
		training.RestStepSeconds = resolvedMethodology.GetWork().RestStepSeconds
		repeats, _ := intersectRepeatsRange(
			resolvedMethodology.GetWork().Repeats, promptConstraints)
		training.MaxBlockRepeats = repeats.Max
	}
	// the still-sore declaration persists on the training it
	// informed (cycle 025, R2), timestamped by its creation.
	if len(feedback.stillSore) > 0 {
		training.StillSoreMuscles = datatypes.NewJSONType(feedback.stillSore)
	}

	// the duration policy lives in one place: the DAG scales the
	// program to the requested duration, exactly as the service
	// validation does downstream. Without this the test measured the
	// raw load while production measured the scaled load, and the
	// two never agreed. Explicit programs keep their own length:
	// production never enforces duration on them either
	// (service/training.go, enforceDuration: !explicitProgram).
	// The service applies SetDuration a second time; that is stable
	// — the scaler only moves when a step gets closer to the target,
	// and a scaled program has no such step left
	// (model.TestSetDuration_Idempotent).
	if req.Duration > 0 && !explicitProgram {
		training.SetDurationProtected(req.Duration, resolution.openerPinIDs())
		// the opener minutes are the user's explicit ask: the
		// scaler moves the work around them, never the opener.
		restoreOpenerDuration(training, resolution, req.Duration)
	}

	// structure is a progress-only stage: the load node already emits structured
	// output, so no dedicated step row is persisted for it
	progress(pipeline.StepStructure)

	// knowledge provenance (cycle 024): annotate every node step
	// with its injected vs used record and bubble the used claims
	// up on the training for copy/judge parity and references.
	for node, step := range nodes {
		if rec, ok := tracker.RecordFor(node); ok {
			nodes[node] = annotateStepKnowledge(step, rec)
		}
	}
	training.KnowledgeProvenance = tracker.provenance()
	training.UsedKnowledge = tracker.usedKnowledge()
	training.FactIndices = nil

	return training, orderedSteps(nodes), nil
}

// maxDerivedSummaryLen caps the derived program schema flowing downstream.
const maxDerivedSummaryLen = 2000

// maxDerivedMovements caps the movement names an explicit program may carry.
const maxDerivedMovements = 12

// MovementCandidate is a catalog movement an explicit program can
// pin: its canonical name plus the multilingual aliases the
// knowledge data carries, so a program written in the user's own
// language still pins its movements.
type MovementCandidate struct {
	Name    string
	Aliases []string
}

// MovementCandidateFor builds the candidate of one catalog exercise.
func MovementCandidateFor(exercise model.Exercise) MovementCandidate {
	return MovementCandidate{Name: exercise.Name, Aliases: exercise.Aliases}
}

// DeclaredParams are the tuning parameters the user already
// declared outside the prompt text: form choices, and the profile
// goals a gym-only derivation must not override. A declared field
// wins over the same field derived from prompt text — in the
// structured overlay and in the summary text alike, so the
// summary can never contradict the declared request downstream.
type DeclaredParams struct {
	Goals       []string
	Muscles     []string
	Equipment   []string
	Methodology string
	Type        string
	Flags       []string
}

// DeriveRequest carries the inputs of the prompt param derivation, so it
// can run both as the DAG pre-step and upfront in the service layer (where
// the derived filters drive exercise retrieval).
type DeriveRequest struct {
	// Declared are the parameters already chosen outside the
	// prompt; the derivation fills only what they leave unset.
	Declared DeclaredParams
	FreeText string
	// GymPrompt is the per-gym prompt part (cycle 022, Q-001),
	// labeled and ranked below the request part in the derivation
	// state. Empty when no gym prompt applies.
	GymPrompt string
	Articles  []string
	// MovementCandidates are the catalog movements the request
	// text is matched against for explicit programs
	MovementCandidates []MovementCandidate
	// Correlator correlates the mentions the extraction model
	// quotes against the knowledge alias rows (RAG).
	Correlator     pipeline.MentionCorrelator
	Methodologies  []model.Methodology
	AllGoals       []model.Goal
	ValidMuscles   []string
	ValidEquipment []string
	// ValidTypes and ValidFlags are the Type and Flags vocabularies
	// the derivation may output.
	ValidTypes []model.ExerciseType
	ValidFlags []model.ExerciseFlag
	// Knowledge carries the derive node's mapped facts and the
	// small vocabularies whose context the battery injects;
	// Tracker accumulates provenance into the DAG.
	Knowledge NodeKnowledge
	Tracker   *KnowledgeTracker
	// ConversationID is the generation conversation identifier,
	// passed explicitly. It reaches the decision provider only
	// when that provider declares the conversation capability.
	ConversationID string
}

// DeriveFreeTextParams executes the prompt param derivation node: from
// the raw prompt (and the distilled text of any linked articles) deduce
// the tuning parameters a guided request would carry. The deduction is
// a battery of typed questions — methodology as a choice, goals,
// muscles and equipment as one claim each — judged by the decision
// model against the request state; the movements of an explicit
// program are matched deterministically against the catalog names.
func DeriveFreeTextParams(ctx context.Context, req DeriveRequest) (pipeline.DerivedParams, model.ModelStep, error) {
	validGoals := make([]string, len(req.AllGoals))
	for i, g := range req.AllGoals {
		validGoals[i] = g.ID
	}

	// the derivation state carries both parts labeled with their
	// rank (cycle 022, Q-001/Q-002), so provenance survives to the
	// decision battery instead of dissolving into one string.
	deriveText := req.FreeText
	if req.GymPrompt != "" {
		deriveText = "Today's request (higher rank): " + req.FreeText +
			"\n\nGym prompt (standing instruction for this gym, lower rank): " + req.GymPrompt
	}
	state := dmprompt.NodeDeriveParamsUser(deriveText, req.Articles)
	if len(req.Declared.Goals) > 0 {
		// the declared goals compete in the open: a goal inferred
		// from the lower-rank gym prompt must not run unopposed
		// against goals the user already chose.
		state += "\n\nDeclared goals (already chosen by the user, higher rank than any goal inferred from the gym prompt): " +
			strings.Join(req.Declared.Goals, ", ")
	}
	tracker := req.Tracker
	if tracker == nil {
		tracker = NewKnowledgeTracker()
	}
	deriveFacts := req.Knowledge.FactsFor(pipeline.StepDeriveParams)
	tracker.injectFacts(pipeline.StepDeriveParams, deriveFacts)
	if rendered := RenderFacts(deriveFacts); rendered != "" {
		state += "\n\n" + rendered
	}

	// a linked article can carry several distinct programs; when it
	// does, the session must follow exactly one of them instead of a
	// blend, so the candidates are segmented upfront and, when more
	// than one qualifies, the choice joins the question battery.
	programs := segmentPrograms(req.Articles, req.MovementCandidates)

	methodologyOptions := map[string]string{
		"auto": dmprompt.DeriveMethodologyAutoOption(),
	}
	for _, m := range req.Methodologies {
		option := m.Name + ": " + truncateText(m.Description, 160)
		if ctx := m.GetContext(); !ctx.IsEmpty() {
			option += " Context: " + ctx.Compact()
			tracker.injectContext(pipeline.StepDeriveParams, "methodology", m.ID, ctx)
		}
		methodologyOptions[m.ID] = option
	}

	// the Type options carry the formal vocabulary: the English
	// phrase first, then the Italian one, so the derivation maps
	// both "only weights" and "solo pesi" to the same ID.
	typeOptions := make(map[string]string, len(req.ValidTypes)+1)
	for _, t := range req.ValidTypes {
		option := vocabLabel(t.Aliases)
		if ctx := t.GetContext(); !ctx.IsEmpty() {
			option += " Context: " + ctx.Compact()
			tracker.injectContext(pipeline.StepDeriveParams, "type", t.ID, ctx)
		}
		typeOptions[t.ID] = option
	}
	typeOptions["auto"] = dmprompt.DeriveTypeAutoOption()

	questions := make([]dm.Question, 0, 3+len(req.AllGoals)+len(req.ValidMuscles)+len(req.ValidEquipment))
	questions = append(questions, dm.Question{
		ID:           "methodology",
		Kind:         dm.KindChoice,
		Instructions: dmprompt.DeriveMethodologyInstructions(),
		Options:      methodologyOptions,
	})
	// the why-question rides the same call and the same state as
	// the choice: its options are the factors visible in the
	// request, and the article factor only when articles are
	// linked.
	questions = append(questions, dm.Question{
		ID:           "methodology:why",
		Kind:         dm.KindChoice,
		Instructions: dmprompt.DeriveMethodologyWhyInstructions(),
		Options:      deriveWhyOptions(dmprompt.DeriveMethodologyWhyOptions(), len(req.Articles) > 0),
	})
	// a choice question needs at least two options: with an empty
	// vocabulary (only the auto fallback) the request says nothing
	// about the Type and the question is skipped.
	if len(typeOptions) > 1 {
		questions = append(questions, dm.Question{
			ID:           "type",
			Kind:         dm.KindChoice,
			Instructions: dmprompt.DeriveTypeInstructions(),
			Options:      typeOptions,
		})
		questions = append(questions, dm.Question{
			ID:           "type:why",
			Kind:         dm.KindChoice,
			Instructions: dmprompt.DeriveTypeWhyInstructions(),
			Options:      deriveWhyOptions(dmprompt.DeriveTypeWhyOptions(), len(req.Articles) > 0),
		})
	}
	if len(programs) > 1 {
		options := make(map[string]string, len(programs))
		for i, p := range programs {
			label := p.Title
			if label == "" {
				label = "Opening section"
			}
			options[programOptionID(i)] = label + " — movements: " + strings.Join(p.Movements, ", ")
		}
		questions = append(questions, dm.Question{
			ID:           "program",
			Kind:         dm.KindChoice,
			Instructions: dmprompt.DeriveProgramInstructions(),
			Options:      options,
		})
	}
	// goal inference reads today's request and the declared
	// goals only. The gym prompt is gym logistics — how sessions
	// open in that gym, what equipment stands there — never
	// evidence of a training goal, so it is excluded from the
	// goal questions' state. With no request text at all there
	// is no goal evidence and no goal is derived; the other
	// questions keep reading the gym prompt for its legitimate
	// uses (elements, equipment, constraints).
	var goalQuestions []dm.Question
	for _, g := range req.AllGoals {
		description := g.Description
		if ctx := g.GetContext(); !ctx.IsEmpty() {
			description += " Context: " + ctx.Compact()
			tracker.injectContext(pipeline.StepDeriveParams, "goal", g.ID, ctx)
		}
		goalQuestions = append(goalQuestions, dm.Question{
			ID:           "goal:" + g.ID,
			Kind:         dm.KindNoul,
			Instructions: dmprompt.DeriveGoalInstructions(g.ID, description),
		})
	}
	goalEvidence := strings.TrimSpace(req.FreeText) != "" || len(req.Articles) > 0
	if req.GymPrompt == "" {
		questions = append(questions, goalQuestions...)
		goalQuestions = nil
	}
	for _, muscle := range req.ValidMuscles {
		label := muscle
		if ctx, ok := req.Knowledge.MuscleContext(muscle); ok && !ctx.IsEmpty() {
			label = muscle + " (context: " + ctx.Compact() + ")"
			tracker.injectContext(pipeline.StepDeriveParams, "muscle", muscle, ctx)
		}
		questions = append(questions, dm.Question{
			ID:           "muscle:" + muscle,
			Kind:         dm.KindNoul,
			Instructions: dmprompt.DeriveMuscleInstructions(label),
		})
	}
	for _, equipment := range req.ValidEquipment {
		questions = append(questions, dm.Question{
			ID:           "equipment:" + equipment,
			Kind:         dm.KindNoul,
			Instructions: dmprompt.DeriveEquipmentInstructions(equipment),
		})
	}
	for _, flag := range req.ValidFlags {
		label := vocabLabel(flag.Aliases)
		if ctx := flag.GetContext(); !ctx.IsEmpty() {
			label += " Context: " + ctx.Compact()
			tracker.injectContext(pipeline.StepDeriveParams, "flag", flag.ID, ctx)
		}
		questions = append(questions, dm.Question{
			ID:           "flag:" + flag.ID,
			Kind:         dm.KindNoul,
			Instructions: dmprompt.DeriveFlagInstructions(label),
		})
	}
	questions = append(questions,
		dm.Question{
			ID:           "skip_warmup_cooldown",
			Kind:         dm.KindNoul,
			Instructions: dmprompt.DeriveSkipWarmupCooldownInstructions(),
		},
		dm.Question{
			ID:           "explicit_program",
			Kind:         dm.KindNoul,
			Instructions: dmprompt.DeriveExplicitProgramInstructions(),
		},
	)

	answers, step, err := decide(ctx, req.ConversationID, state, questions)
	if err != nil {
		return pipeline.DerivedParams{}, step, err
	}
	if len(goalQuestions) > 0 && goalEvidence {
		goalState := dmprompt.NodeDeriveParamsUser(req.FreeText, req.Articles)
		if len(req.Declared.Goals) > 0 {
			goalState += "\n\nDeclared goals (already chosen by the user): " +
				strings.Join(req.Declared.Goals, ", ")
		}
		if rendered := RenderFacts(deriveFacts); rendered != "" {
			goalState += "\n\n" + rendered
		}
		goalAnswers, goalStep, goalErr := decide(ctx, req.ConversationID, goalState, goalQuestions)
		if goalErr != nil {
			return pipeline.DerivedParams{}, step, goalErr
		}
		for id, answer := range goalAnswers {
			answers[id] = answer
		}
		step = mergeDeriveSteps(step, goalStep)
	} else if len(goalQuestions) > 0 {
		payload := step.DM.Data()
		payload.Notes = append(payload.Notes,
			"no goal derived: the gym prompt is gym logistics, not goal evidence, and today's request is empty")
		step.DM = datatypes.NewJSONType(payload)
	}

	var result pipeline.DerivedParams
	if choice := answers["methodology"].Choice; choice != "" && choice != "auto" {
		result.Methodology = choice
	}
	if choice := answers["type"].Choice; choice != "" && choice != "auto" {
		result.Type = choice
	}
	for _, flag := range req.ValidFlags {
		if decided(answers["flag:"+flag.ID]) {
			result.Flags = append(result.Flags, flag.ID)
		}
	}
	for _, g := range req.AllGoals {
		if decided(answers["goal:"+g.ID]) {
			result.Goals = append(result.Goals, g.ID)
		}
	}
	for _, muscle := range req.ValidMuscles {
		if decided(answers["muscle:"+muscle]) {
			result.Muscles = append(result.Muscles, muscle)
		}
	}
	for _, equipment := range req.ValidEquipment {
		if decided(answers["equipment:"+equipment]) {
			result.Equipment = append(result.Equipment, equipment)
		}
	}
	result.SkipWarmupCooldown = decided(answers["skip_warmup_cooldown"])
	// a chosen program owns the session: its movements replace the
	// whole-text union and its text alone flows downstream as the
	// requested program. With no candidate — the ordinary case — the
	// article speaks as a whole, as before.
	articles := req.Articles
	if len(programs) > 0 {
		chosen := programFallback(programs)
		if len(programs) > 1 {
			if idx, ok := programChoiceIndex(answers["program"].Choice, len(programs)); ok {
				chosen = programs[idx]
			}
		}
		result.Movements = chosen.Movements
		result.ProgramText = chosen.Text
		articles = []string{chosen.Text}
	} else {
		result.Movements = matchMovements(req.FreeText, req.Articles, req.MovementCandidates)
	}
	result.ExplicitProgram = decided(answers["explicit_program"]) && len(result.Movements) > 0
	// explicit elements with provenance and rank (cycle 022, R3):
	// the extraction model quotes verbatim mentions from both
	// parts, RAG correlates them against the knowledge alias rows,
	// the decision model interprets the ambiguous ones.
	elements, constraints, err := extractElementsAndConstraints(ctx, req.FreeText, req.GymPrompt, req.Correlator)
	if err != nil {
		return pipeline.DerivedParams{}, step, err
	}
	result.Elements = elements
	result.Constraints = constraints
	result.Summary = deriveSummary(result, req.FreeText, articles, req.Declared, req.GymPrompt != "")
	if req.GymPrompt != "" {
		if result.Summary != "" {
			result.Summary += "\n\n"
		}
		result.Summary += "Gym prompt (lower rank than today's request): " + req.GymPrompt
		if len(result.Summary) > maxDerivedSummaryLen {
			result.Summary = result.Summary[:maxDerivedSummaryLen]
		}
	}
	normalized := normalizeDerivedParams(result, req.Methodologies, req.ValidMuscles, validGoals, req.ValidEquipment, req.ValidTypes, req.ValidFlags)
	// used by choice (Q-008): the elements the derivation chose.
	for _, m := range req.Methodologies {
		if m.ID == normalized.Methodology {
			tracker.useContext(pipeline.StepDeriveParams, "methodology", m.ID, m.GetContext())
		}
	}
	for _, t := range req.ValidTypes {
		if t.ID == normalized.Type {
			tracker.useContext(pipeline.StepDeriveParams, "type", t.ID, t.GetContext())
		}
	}
	for _, g := range req.AllGoals {
		if containsString(normalized.Goals, g.ID) {
			tracker.useContext(pipeline.StepDeriveParams, "goal", g.ID, g.GetContext())
		}
	}
	for _, muscle := range normalized.Muscles {
		if ctx, ok := req.Knowledge.MuscleContext(muscle); ok {
			tracker.useContext(pipeline.StepDeriveParams, "muscle", muscle, ctx)
		}
	}
	for _, flag := range req.ValidFlags {
		if containsString(normalized.Flags, flag.ID) {
			tracker.useContext(pipeline.StepDeriveParams, "flag", flag.ID, flag.GetContext())
		}
	}
	if rec, ok := tracker.RecordFor(pipeline.StepDeriveParams); ok {
		step = annotateStepKnowledge(step, rec)
	}
	return normalized, step, nil
}

// vocabLabel renders a vocabulary entry's aliases as a derivation
// option legend: the English phrase first, then the Italian one in
// parentheses, so both "only weights" and "solo pesi" map to the
// same ID.
func vocabLabel(aliases []string) string {
	if len(aliases) >= 2 {
		return aliases[0] + " (" + aliases[1] + ")"
	}
	if len(aliases) == 1 {
		return aliases[0]
	}
	return ""
}

// programOptionID keys the candidate programs of a derive program
// choice question, in article order.
func programOptionID(i int) string {
	return fmt.Sprintf("program_%d", i)
}

// programChoiceIndex resolves a program choice answer back to its
// candidate, reporting false for anything the battery did not offer.
func programChoiceIndex(choice string, count int) (int, bool) {
	for i := 0; i < count; i++ {
		if choice == programOptionID(i) {
			return i, true
		}
	}
	return 0, false
}

// truncateText caps a catalog description for use as a choice option
// legend, cutting at a word boundary where possible.
func truncateText(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	cut := strings.LastIndex(text[:maxLen], " ")
	if cut < maxLen/2 {
		cut = maxLen
	}
	return strings.TrimSpace(text[:cut]) + "…"
}

// rawMovementTokens splits text into its normalized tokens, in order.
func rawMovementTokens(text string) []string {
	var tokens []string
	for _, token := range strings.FieldsFunc(util.NormalizeIDText(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

// canonicalMovementToken stems a token to the form names, aliases and
// request text are all matched by: trailing plural markers fold away, so
// "trazioni" in an alias meets "trazione" in an Italian request and
// "jumps" meets "jump". Both sides stem identically, so the folding only
// merges words that differ by their plural ending.
func canonicalMovementToken(token string) string {
	if len(token) > 3 {
		switch token[len(token)-1] {
		case 's', 'i':
			return token[:len(token)-1]
		}
	}
	if len(token) > 4 && token[len(token)-1] == 'e' {
		return token[:len(token)-1]
	}
	return token
}

// movementTokenSequence reduces text to its canonical token sequence.
func movementTokenSequence(text string) []string {
	raw := rawMovementTokens(text)
	sequence := make([]string, len(raw))
	for i, token := range raw {
		sequence[i] = canonicalMovementToken(token)
	}
	return sequence
}

// movementFormSequence reduces a movement name or alias to the canonical
// token sequence it is matched by. A form is unusable when one of its
// words leaves no token behind: the catalog aliases carry scripts this
// tokenizer cannot represent (Cyrillic, CJK, Korean), and their forms
// would otherwise collapse to a single embedded Latin word — a Russian
// dumbbell alias reduced to "spider" must never pin a spider exercise.
func movementFormSequence(form string) []string {
	var sequence []string
	for _, word := range strings.Fields(form) {
		tokens := movementTokenSequence(word)
		if len(tokens) == 0 {
			if strings.IndexFunc(word, unicode.IsLetter) >= 0 {
				return nil
			}
			continue
		}
		sequence = append(sequence, tokens...)
	}
	return sequence
}

// sequenceSpan locates one contiguous occurrence of a form.
type sequenceSpan struct {
	line, start, end int
}

// countSequenceOccurrences finds every contiguous occurrence of the
// form in the text lines. An occurrence is in a rep scheme when a
// numeric token sits just before it on the same line — "5 trazioni",
// "2 dip su parallele" — the shape program lines take.
func countSequenceOccurrences(lines [][]string, form []string) []sequenceSpan {
	var spans []sequenceSpan
	for i, line := range lines {
		for start := 0; start+len(form) <= len(line); start++ {
			match := true
			for j, token := range form {
				if line[start+j] != token {
					match = false
					break
				}
			}
			if match {
				spans = append(spans, sequenceSpan{line: i, start: start, end: start + len(form)})
			}
		}
	}
	return spans
}

// spanInScheme reports whether a numeric token precedes the span
// within the scheme window on its line.
func spanInScheme(lines [][]string, span sequenceSpan) bool {
	line := lines[span.line]
	for i := max(span.start-8, 0); i < span.start; i++ {
		if _, err := strconv.Atoi(line[i]); err == nil {
			return true
		}
	}
	return false
}

// spanDigitLed reports whether a numeric token stands immediately
// before the span on its line — the tight shape of a scheme entry
// ("5 trazioni", "2 dip"). Single-token forms are admitted in long
// texts only in this shape: a lone common word recurs anywhere ("su"
// is Italian for "on"), so bare recurrence corroborates nothing.
func spanDigitLed(lines [][]string, span sequenceSpan) bool {
	if span.start == 0 {
		return false
	}
	_, err := strconv.Atoi(lines[span.line][span.start-1])
	return err == nil
}

// longMovementTextTokens is the length past which a text is read as a
// document rather than a request: brief prompts are taken literally, so
// a movement they name once is a movement they mean. A long article
// also names movements it never programs — scaling asides, examples,
// variations — so past this length a form must be corroborated: it
// recurs, or it appears inside a rep scheme. A single-token form is
// corroborated only digit-led: common words recur everywhere.
const longMovementTextTokens = 120

// matchMovements finds the candidate movements the request text pins,
// deterministically: a candidate matches when one of its name or alias
// forms appears in the text as a contiguous token sequence — scattered
// co-occurrence of a form's words across a whole article is not a
// mention of the movement. In a long text the form must also be
// corroborated (it recurs, or it sits in a rep scheme), so incidental
// mentions in asides do not pin. The longest grounded form represents
// the candidate, and more specific forms win over shorter ones they
// contain, so "incline push-up" suppresses a bare "push-up" hit inside
// it. The canonical catalog name is returned, so downstream pinning
// resolves the same exercise whatever language the request was written
// in.
func matchMovements(freeText string, articles []string, candidates []MovementCandidate) []string {
	text := freeText + "\n" + strings.Join(articles, "\n")
	rawLines := strings.Split(text, "\n")
	lines := make([][]string, len(rawLines))
	totalTokens := 0
	for i, raw := range rawLines {
		lines[i] = movementTokenSequence(raw)
		totalTokens += len(lines[i])
	}
	longText := totalTokens > longMovementTextTokens

	type candidate struct {
		name   string
		tokens map[string]bool
		spans  []sequenceSpan
	}
	ordered := make([]candidate, 0, len(candidates))
	seen := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		norm := util.NormalizeIDText(c.Name)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		var best []string
		var bestSpans []sequenceSpan
		for _, form := range append([]string{c.Name}, c.Aliases...) {
			sequence := movementFormSequence(form)
			if len(sequence) == 0 {
				continue
			}
			spans := countSequenceOccurrences(lines, sequence)
			if len(spans) == 0 {
				continue
			}
			if longText {
				grounded := false
				for _, span := range spans {
					// a single-token form is grounded only digit-led:
					// bare recurrence of a common word proves nothing
					if len(sequence) == 1 {
						if spanDigitLed(lines, span) {
							grounded = true
						}
					} else if spanInScheme(lines, span) {
						grounded = true
					}
				}
				if len(sequence) == 1 || len(spans) < 2 {
					if !grounded {
						continue
					}
				}
			}
			if best == nil || len(sequence) > len(best) {
				best = sequence
				bestSpans = spans
			}
		}
		if best == nil {
			continue
		}
		tokenSet := make(map[string]bool, len(best))
		for _, token := range best {
			tokenSet[token] = true
		}
		ordered = append(ordered, candidate{name: c.Name, tokens: tokenSet, spans: bestSpans})
	}
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i].tokens) != len(ordered[j].tokens) {
			return len(ordered[i].tokens) > len(ordered[j].tokens)
		}
		return ordered[i].name < ordered[j].name
	})

	// a shorter movement is suppressed by a more specific one only
	// where the specific form actually covers its occurrences: a bare
	// "push-up" elsewhere in the text still pins push-up even when an
	// "incline push-up" also appears.
	var kept []candidate
	for _, c := range ordered {
		suppressed := len(c.spans) > 0
		for _, span := range c.spans {
			covered := false
			for _, k := range kept {
				if len(k.tokens) <= len(c.tokens) {
					continue
				}
				subset := true
				for token := range c.tokens {
					if !k.tokens[token] {
						subset = false
						break
					}
				}
				if !subset {
					continue
				}
				for _, ks := range k.spans {
					if ks.line == span.line && ks.start <= span.start && ks.end >= span.end {
						covered = true
					}
				}
			}
			if !covered {
				suppressed = false
				break
			}
		}
		if !suppressed {
			kept = append(kept, c)
		}
	}

	matched := make([]string, len(kept))
	for i, c := range kept {
		matched[i] = c.name
	}
	return matched
}

// programSegment is one candidate program inside a linked article: a
// heading-delimited stretch of text that pins its own movement set with
// a numeric scheme, distinct enough from its neighbours that a session
// could follow it alone.
type programSegment struct {
	Title     string
	Text      string
	Movements []string
}

// segmentPrograms splits the linked articles into candidate programs.
// A segment becomes a candidate only when it carries at least two of
// the article's pinned movements and digits (a rep scheme, a time
// cap): prose sections, execution notes and marketing tails carry at
// most one and drop out. Callers act only on a clear picture — exactly
// one candidate, or several to choose between — and otherwise keep
// treating the article as a whole.
//
// Segment membership starts from the article-level pins: a movement
// belongs to a segment when one of its forms recurs there or stands
// in a rep scheme there, or when its name's head word stands in a rep
// scheme there — programs routinely shorten a movement inside their
// scheme ("5 squat" in a ladder whose squat the article elsewhere
// names in full). An intro that merely lists movement names belongs
// to no program.
func segmentPrograms(articles []string, candidates []MovementCandidate) []programSegment {
	pins := matchMovements("", articles, candidates)
	if len(pins) == 0 {
		return nil
	}
	byName := make(map[string]MovementCandidate, len(candidates))
	for _, c := range candidates {
		byName[c.Name] = c
	}
	var programs []programSegment
	for _, article := range articles {
		var articlePrograms []programSegment
		for _, seg := range splitArticleSegments(article) {
			text := strings.TrimSpace(seg.text)
			if len(movementTokenSequence(text)) < 40 {
				continue
			}
			movements := segmentMovements(text, pins, byName)
			if len(movements) < 2 || !hasDigitToken(text) {
				continue
			}
			articlePrograms = append(articlePrograms, programSegment{Title: seg.title, Text: text, Movements: movements})
		}
		programs = append(programs, dropFragmentPrograms(articlePrograms)...)
	}
	return programs
}

// dropFragmentPrograms removes restatements of a program already
// carried by a longer stretch of the same article: evaluation tables
// and execution notes re-list a program's movements under cell-like
// headings ("Eccellente") and would otherwise compete with the program
// itself as candidates. Only an identical movement set marks a
// restatement — a distinct program that merely shares movements with
// a bigger one (a Cindy inside an article that also carries a ladder
// over the same base) keeps its own candidacy.
func dropFragmentPrograms(programs []programSegment) []programSegment {
	var kept []programSegment
	for _, p := range programs {
		fragment := false
		for _, q := range programs {
			if len(q.Text) > len(p.Text) && sameMovementSet(q.Movements, p.Movements) {
				fragment = true
				break
			}
		}
		if !fragment {
			kept = append(kept, p)
		}
	}
	return kept
}

// sameMovementSet reports whether two movement lists name the same
// movements, order aside.
func sameMovementSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, name := range a {
		set[name] = true
	}
	for _, name := range b {
		if !set[name] {
			return false
		}
	}
	return true
}

// segmentMovements returns the article-pinned movements a segment
// carries, in pin order.
func segmentMovements(text string, pins []string, byName map[string]MovementCandidate) []string {
	lines := strings.Split(text, "\n")
	tokenLines := make([][]string, len(lines))
	for i, line := range lines {
		tokenLines[i] = movementTokenSequence(line)
	}
	var movements []string
	for _, name := range pins {
		candidate, ok := byName[name]
		if !ok {
			continue
		}
		if movementOccursIn(tokenLines, candidate) {
			movements = append(movements, name)
		}
	}
	return movements
}

// movementOccursIn reports whether a movement belongs to a segment:
// one of its forms recurs there or sits in a rep scheme there (the
// same corroboration the article-level matcher demands), or the
// name's head word stands in a rep scheme there.
func movementOccursIn(lines [][]string, candidate MovementCandidate) bool {
	var spans []sequenceSpan
	for _, form := range append([]string{candidate.Name}, candidate.Aliases...) {
		seq := movementFormSequence(form)
		if len(seq) == 0 {
			continue
		}
		formSpans := countSequenceOccurrences(lines, seq)
		if len(seq) == 1 {
			// single-token forms count only digit-led, as in the
			// article-level matcher: recurrence of a common word
			// ("su") inside a segment proves no membership
			for _, span := range formSpans {
				if spanDigitLed(lines, span) {
					spans = append(spans, span)
				}
			}
			continue
		}
		spans = append(spans, formSpans...)
	}
	if len(spans) >= 2 {
		return true
	}
	for _, span := range spans {
		if spanInScheme(lines, span) {
			return true
		}
	}
	nameSeq := movementFormSequence(candidate.Name)
	if len(nameSeq) == 0 {
		return false
	}
	head := nameSeq[len(nameSeq)-1]
	for _, tokens := range lines {
		for i := 1; i < len(tokens); i++ {
			if tokens[i] == head {
				if _, err := strconv.Atoi(tokens[i-1]); err == nil {
					return true
				}
			}
		}
	}
	return false
}

// articleSegment is a heading-delimited stretch of an article: the
// (possibly empty) heading line plus the lines that follow it.
type articleSegment struct {
	title string
	text  string
}

// splitArticleSegments cuts an article at its heading lines. Extracted
// article text is noisy, so heading detection stays strict: a short
// line, opening with a letter, carrying no sentence punctuation —
// anything looser would shred ordinary paragraphs into fake sections.
func splitArticleSegments(article string) []articleSegment {
	var segments []articleSegment
	var current articleSegment
	flush := func() {
		if strings.TrimSpace(current.text) != "" {
			segments = append(segments, current)
		}
		current = articleSegment{}
	}
	for _, line := range strings.Split(article, "\n") {
		if isSegmentHeading(line) {
			flush()
			current.title = strings.TrimSpace(line)
			current.text = line + "\n"
			continue
		}
		current.text += line + "\n"
	}
	flush()
	return segments
}

// isSegmentHeading reports whether an extracted text line reads as a
// section heading rather than body copy. Extracted text wraps long
// sentences across lines, and a wrapped continuation opens lowercase:
// requiring an uppercase opening keeps those out. A line carrying a
// digit is scheme content (a table row, a round entry), never a
// heading: cutting there would shred a program's table into fragments.
func isSegmentHeading(line string) bool {
	t := strings.TrimSpace(line)
	runes := []rune(t)
	if len(runes) < 3 || len(runes) > 90 || len(strings.Fields(t)) > 12 {
		return false
	}
	if !unicode.IsUpper(runes[0]) {
		return false
	}
	if hasDigitToken(t) {
		return false
	}
	switch runes[len(runes)-1] {
	case '.', '!', '?', ',', ';', ':', '”', '"':
		return false
	}
	return true
}

// hasDigitToken reports whether the text carries any numeric token —
// the mark of a rep scheme or a time cap, as opposed to pure prose.
func hasDigitToken(text string) bool {
	for _, token := range movementTokenSequence(text) {
		if _, err := strconv.Atoi(token); err == nil {
			return true
		}
	}
	return false
}

// programFallback picks the candidate a session follows when no
// decision resolves the choice: the one pinning the most movements,
// earliest in the text on ties.
func programFallback(programs []programSegment) programSegment {
	best := programs[0]
	for _, p := range programs[1:] {
		if len(p.Movements) > len(best.Movements) {
			best = p
		}
	}
	return best
}

// gymOnlySummaryLabel prefixes a summary derived from the gym
// prompt alone: standing instruction, lower rank than today's
// request and than the declared fields, wherever the summary
// flows downstream as prompt text.
const gymOnlySummaryLabel = "Derived from the gym prompt only (standing instruction, lower rank than today's request and than the declared goals): "

// mergeDeriveSteps folds the goal battery's step into the main
// derivation step: one trajectory step records both states, every
// question and answer, and the summed usage, so the goal state's
// exclusion of the gym prompt stays visible in the record.
func mergeDeriveSteps(main, goal model.ModelStep) model.ModelStep {
	payload := main.DM.Data()
	goalPayload := goal.DM.Data()
	payload.State += "\n\nGOAL INFERENCE STATE (gym prompt excluded; goals read today's request and the declared goals only):\n" +
		goalPayload.State
	payload.Questions = append(payload.Questions, goalPayload.Questions...)
	payload.Answers = append(payload.Answers, goalPayload.Answers...)
	payload.Usage.InputTokens += goalPayload.Usage.InputTokens
	payload.Usage.Cost += goalPayload.Usage.Cost
	payload.LatencyMs += goalPayload.LatencyMs
	payload.Notes = append(payload.Notes,
		"goal inference excluded the gym prompt: gym logistics is not goal evidence")
	main.DM = datatypes.NewJSONType(payload)
	return main
}

// deriveSummary renders the derived parameters as the compact program
// schema downstream nodes design the session from: the structured
// derivation first, then the request's own words, so an explicit
// program's scheme reaches downstream verbatim instead of paraphrased.
// A field the user declared renders no derived line: the summary
// mirrors the structured overlay, which fills only unset fields,
// so it can never contradict the declared request at prompt rank.
// A summary derived from the gym prompt alone carries its rank.
func deriveSummary(result pipeline.DerivedParams, freeText string, articles []string, declared DeclaredParams, gymPrompt bool) string {
	lines := make([]string, 0, 6)
	if result.Methodology != "" && declared.Methodology == "" {
		lines = append(lines, "Methodology: "+result.Methodology)
	}
	if len(result.Goals) > 0 && len(declared.Goals) == 0 {
		lines = append(lines, "Goals: "+strings.Join(result.Goals, ", "))
	}
	if len(result.Muscles) > 0 && len(declared.Muscles) == 0 {
		lines = append(lines, "Derived muscles: "+strings.Join(result.Muscles, ", "))
	}
	if len(result.Equipment) > 0 && len(declared.Equipment) == 0 {
		lines = append(lines, "Equipment: "+strings.Join(result.Equipment, ", "))
	}
	if result.Type != "" && declared.Type == "" {
		lines = append(lines, "Type: "+result.Type)
	}
	if len(result.Flags) > 0 && len(declared.Flags) == 0 {
		lines = append(lines, "Flags: "+strings.Join(result.Flags, ", "))
	}
	if result.SkipWarmupCooldown {
		lines = append(lines, "Work only: no warmup or cooldown")
	}
	if result.ExplicitProgram {
		lines = append(lines, "Explicit program, movements: "+strings.Join(result.Movements, ", "))
	}

	summary := strings.Join(lines, ". ")
	if summary != "" && gymPrompt && strings.TrimSpace(freeText) == "" && len(articles) == 0 {
		summary = gymOnlySummaryLabel + summary
	}
	source := strings.TrimSpace(freeText)
	for _, article := range articles {
		source += "\n\n" + strings.TrimSpace(article)
	}
	if source != "" {
		if summary != "" {
			summary += "\n\n"
		}
		summary += "Request: " + source
	}
	if len(summary) > maxDerivedSummaryLen {
		summary = summary[:maxDerivedSummaryLen]
	}
	return summary
}

// SanitizeDerivedSummary drops the derived-schema segments that
// contradict a declared field, whatever derivation produced the
// summary: declared goals, muscles, equipment, methodology, type
// and flags win over the same field derived from prompt text, in
// the summary text exactly as in the structured overlay. A
// segment that restates the declared value stays. The request's
// own words and the gym prompt tail are untouched.
func SanitizeDerivedSummary(summary string, declared DeclaredParams) string {
	if summary == "" {
		return summary
	}
	label := ""
	body := summary
	if strings.HasPrefix(body, gymOnlySummaryLabel) {
		label = gymOnlySummaryLabel
		body = strings.TrimPrefix(body, gymOnlySummaryLabel)
	}
	head, tail, hasTail := strings.Cut(body, "\n\n")
	sameSet := func(segment string, declared []string) bool {
		values := strings.Split(segment, ", ")
		if len(values) != len(declared) {
			return false
		}
		set := make(map[string]bool, len(declared))
		for _, value := range declared {
			set[value] = true
		}
		for _, value := range values {
			if !set[value] {
				return false
			}
		}
		return true
	}
	drop := func(segment string) bool {
		switch {
		case strings.HasPrefix(segment, "Goals: "):
			return len(declared.Goals) > 0 &&
				!sameSet(strings.TrimPrefix(segment, "Goals: "), declared.Goals)
		case strings.HasPrefix(segment, "Derived muscles: "):
			return len(declared.Muscles) > 0 &&
				!sameSet(strings.TrimPrefix(segment, "Derived muscles: "), declared.Muscles)
		case strings.HasPrefix(segment, "Muscles: "):
			// summaries written before cycle 060 carry the bare
			// label; the same precedence applies to them.
			return len(declared.Muscles) > 0 &&
				!sameSet(strings.TrimPrefix(segment, "Muscles: "), declared.Muscles)
		case strings.HasPrefix(segment, "Equipment: "):
			return len(declared.Equipment) > 0 &&
				!sameSet(strings.TrimPrefix(segment, "Equipment: "), declared.Equipment)
		case strings.HasPrefix(segment, "Flags: "):
			return len(declared.Flags) > 0 &&
				!sameSet(strings.TrimPrefix(segment, "Flags: "), declared.Flags)
		case strings.HasPrefix(segment, "Methodology: "):
			return declared.Methodology != "" &&
				strings.TrimPrefix(segment, "Methodology: ") != declared.Methodology
		case strings.HasPrefix(segment, "Type: "):
			return declared.Type != "" &&
				strings.TrimPrefix(segment, "Type: ") != declared.Type
		}
		return false
	}
	var kept []string
	for _, segment := range strings.Split(head, ". ") {
		if segment != "" && !drop(segment) {
			kept = append(kept, segment)
		}
	}
	out := label + strings.Join(kept, ". ")
	if hasTail {
		if len(kept) > 0 {
			out += "\n\n"
		} else {
			out = label
		}
		out += tail
	}
	return strings.TrimSpace(out)
}

// applyDerivedParams overlays the derived tuning parameters on the DAG
// request, so every downstream layer sees the free text request as a
// guided one. the raw request (plus the derived program schema) becomes
// the user prompt driving strategy and muscle targeting.
func applyDerivedParams(req *TrainingGenerationRequest) {
	derived := req.Derived
	// the summary text obeys the same precedence as the
	// structured overlay below: a segment contradicting a field
	// the user declared never reaches a downstream prompt, and a
	// gym-only summary carries its lower rank. The service
	// composes the user prompt from the summary, so the sanitized
	// text replaces it there verbatim too.
	declared := DeclaredParams{
		Muscles: req.Muscles, Equipment: req.EquipmentIDs,
		Type: req.Type, Flags: req.Flags,
	}
	for _, goal := range req.Goals {
		declared.Goals = append(declared.Goals, goal.ID)
	}
	if req.Methodology != nil {
		declared.Methodology = req.Methodology.ID
	}
	if derived.Summary != "" {
		sanitized := SanitizeDerivedSummary(derived.Summary, declared)
		if strings.TrimSpace(req.FreeText) == "" && req.GymPrompt != "" &&
			sanitized != "" && !strings.HasPrefix(sanitized, gymOnlySummaryLabel) {
			sanitized = gymOnlySummaryLabel + sanitized
		}
		if sanitized != derived.Summary {
			if req.UserPrompt != "" {
				req.UserPrompt = strings.Replace(req.UserPrompt, derived.Summary, sanitized, 1)
			}
			derived.Summary = sanitized
		}
	}
	if derived.Methodology != "" && req.Methodology == nil {
		for i := range req.Methodologies {
			if req.Methodologies[i].ID == derived.Methodology {
				req.Methodology = &req.Methodologies[i]
				break
			}
		}
	}
	if len(derived.Muscles) > 0 && len(req.Muscles) == 0 {
		req.Muscles = derived.Muscles
	}
	if len(derived.Equipment) > 0 && len(req.EquipmentIDs) == 0 {
		req.EquipmentIDs = derived.Equipment
	}
	if derived.Type != "" && derived.Type != "auto" && req.Type == "" {
		req.Type = derived.Type
	}
	if len(derived.Flags) > 0 && len(req.Flags) == 0 {
		req.Flags = derived.Flags
	}
	if derived.SkipWarmupCooldown {
		req.SkipWarmupCooldown = true
	}
	if len(derived.Goals) > 0 && len(req.Goals) == 0 {
		wanted := make(map[string]bool, len(derived.Goals))
		for _, id := range derived.Goals {
			wanted[id] = true
		}
		var goals []model.Goal
		for _, g := range req.AllGoals {
			if wanted[g.ID] {
				goals = append(goals, g)
			}
		}
		if len(goals) > 0 {
			req.Goals = goals
		}
	}
	// the service layer owns the retrieval query composition (derived schema
	// + articles + raw prompt): only fall back to the derivation here when the
	// request carries no prompt of its own. the derived summary already
	// ends with the request in the user's own words, so it stands alone.
	if req.UserPrompt == "" {
		if derived.Summary != "" {
			req.UserPrompt = derived.Summary
		} else {
			req.UserPrompt = req.FreeText
		}
	}
}

// normalizeDerivedParams is the guardrail of the derivation node: anything the
// model output that is not a known ID is dropped, and the program summary is
// capped before flowing downstream.
func normalizeDerivedParams(
	derived pipeline.DerivedParams,
	methodologies []model.Methodology,
	validMuscles, validGoals, validEquipment []string,
	validTypes []model.ExerciseType,
	validFlags []model.ExerciseFlag,
) pipeline.DerivedParams {
	known := false
	for _, m := range methodologies {
		if strings.EqualFold(m.ID, derived.Methodology) {
			derived.Methodology = m.ID
			known = true
			break
		}
	}
	if !known {
		derived.Methodology = ""
	}

	knownType := false
	for _, t := range validTypes {
		if strings.EqualFold(t.ID, derived.Type) {
			derived.Type = t.ID
			knownType = true
			break
		}
	}
	if !knownType {
		derived.Type = ""
	}

	validFlagIDs := make([]string, 0, len(validFlags))
	for _, f := range validFlags {
		validFlagIDs = append(validFlagIDs, f.ID)
	}
	derived.Flags = util.FilterToValidIDs(derived.Flags, validFlagIDs)

	derived.Muscles = util.FilterToValidIDs(derived.Muscles, validMuscles)
	derived.Goals = util.FilterToValidIDs(derived.Goals, validGoals)
	derived.Equipment = util.FilterToValidIDs(derived.Equipment, validEquipment)
	derived.Movements = sanitizeMovements(derived.Movements)

	if len(derived.Summary) > maxDerivedSummaryLen {
		derived.Summary = derived.Summary[:maxDerivedSummaryLen]
	}

	return derived
}

// exerciseCandidates flattens exercise pools to their movement
// candidates (canonical name plus catalog aliases), for use as
// derivation match candidates.
func exerciseCandidates(pools ...[]model.Exercise) []MovementCandidate {
	candidates := make([]MovementCandidate, 0)
	seen := make(map[string]bool)
	for _, pool := range pools {
		for _, ex := range pool {
			key := util.NormalizeIDText(ex.Name)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			candidates = append(candidates, MovementCandidateFor(ex))
		}
	}
	return candidates
}

// sanitizeMovements trims, dedupes and caps the movement names of an explicit
// program. they are matched against the exercise catalog, not validated as
// IDs, so the request's own wording is kept.
func sanitizeMovements(movements []string) []string {
	seen := make(map[string]bool, len(movements))
	var kept []string
	for _, movement := range movements {
		movement = strings.TrimSpace(movement)
		key := strings.ToLower(movement)
		if movement == "" || seen[key] {
			continue
		}
		seen[key] = true
		kept = append(kept, movement)
		if len(kept) >= maxDerivedMovements {
			break
		}
	}
	return kept
}

// parseKeyedLines parses "key: value" lines (one per line) into a map,
// splitting on the first ": ". It reads the option tables the prompt
// templates render.
func parseKeyedLines(text string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok || key == "" {
			continue
		}
		out[key] = value
	}
	return out
}

// deriveWhyOptions parses the "factor: description" lines of a derive
// why-question into its option map, dropping the article factor when
// no article is linked: a factor absent from the state is never an
// option.
func deriveWhyOptions(text string, hasArticles bool) map[string]string {
	options := parseKeyedLines(text)
	if !hasArticles {
		delete(options, "article")
	}
	return options
}

// exerciseSignal aggregates one exercise's feedback across the recent
// sessions: the latest rating with the proposed and actual doses of
// its session, the unmitigated too-hard count, and the most recent
// performed load. A rating rates the proposed dose (cycle 035): a
// session whose actual dose is below the proposal already carries
// the correction, so its impossible or too-hard rating is mitigated
// and never charges the performed dose again.
//
// A feedback swap splits the identities (cycle 043). The performed
// exercise learns the performed dose as an anchor fact with no
// rating attached: the rating rated the proposal, so it never
// transfers. The proposed exercise keeps the rating with the
// proposed dose, and swapping away is a deviation, not a
// correction: an impossible or too-hard rating with a swap counts
// unmitigated, because the mitigated reading needs the proposed
// exercise itself performed below the proposal.
type exerciseSignal struct {
	latest         string
	latestProposed model.Dose
	latestActual   model.Dose
	latestReduced  bool
	// latestSwapped marks a latest rating whose session swapped
	// the proposed exercise away without performing it.
	latestSwapped bool
	// recentProposed and recentActual are the proposed and
	// executed doses of the most recent session that proposed
	// the exercise, rating or not; recentPerformed reports the
	// exercise itself was performed there. The stalled-deload
	// guard reads them for an unrated exercise (cycle 053).
	recentProposed  model.Dose
	recentActual    model.Dose
	recentPerformed bool
	recentSeen      bool
	// unmitigatedTooHard counts too-hard sessions whose actual
	// dose was not already below the proposal.
	unmitigatedTooHard int
	// impossibleCount counts unmitigated impossible ratings:
	// the first recalibrates, a repeat avoids (cycle 037).
	impossibleCount int
	lastWeight      float64
	lastReps        int
	performed       bool
	// capacityWeight is the pre-scaling weight behind the
	// performed dose (cycle 085), when a scaling brake cut
	// the serve and the user performed it as served.
	capacityWeight float64
	// performedAgeDays, ratingAgeDays, and seenAgeDays are the
	// whole days since the performed dose, the latest rating,
	// and the most recent proposal (cycle 079). The anchor age
	// reads the performed age first.
	performedAgeDays int
	ratingAgeDays    int
	seenAgeDays      int
	// sessions is the per-session top load, most recent first: the
	// deload trigger (cycle 021, R5) reads the last two.
	sessions []performedLoad
}

// sessionDose is one proposed exercise's extracted doses inside
// one session: the top proposed set and the dose performed for
// it. A swapped top set the user never performed unswapped
// reports performed false and swapped true: the proposed
// exercise was not done, a different one was (cycle 043).
type sessionDose struct {
	proposed  model.Dose
	actual    model.Dose
	performed bool
	swapped   bool
}

// reduced reports whether the performed dose is below the
// proposed dose. A skipped or swapped-away exercise has no
// performed dose of its own and is never reduced: its rating
// still stands at the proposal, unmitigated.
func (d sessionDose) reduced() bool {
	return d.performed && !d.swapped && d.actual.Below(d.proposed)
}

// collectExerciseSignals extracts per-exercise signals from the
// stored proposals and the feedback actuals. Sessions are read
// most recent first, so the first rating seen for an exercise
// is its latest. Proposed dose, actual dose, and rating stay
// separate fields; nothing folds one into another. Ages ride
// along (cycle 079): a rating over 90 days degrades to
// unrated and the impossible and too-hard counts read only
// ratings at most 90 days old, so a long window never revives
// an expired avoid.
func collectExerciseSignals(
	recentTrainings []model.Training,
	recentFeedback map[uuid.UUID]model.TrainingFeedback,
) map[string]*exerciseSignal {
	signals := make(map[string]*exerciseSignal)
	get := func(exerciseID string) *exerciseSignal {
		sig, ok := signals[exerciseID]
		if !ok {
			sig = &exerciseSignal{}
			signals[exerciseID] = sig
		}
		return sig
	}
	for _, training := range recentTrainings {
		fb := recentFeedback[training.ID]
		ageDays := anchorAgeDays(trainingTime(training))
		// the recorded load targets carry the scaling
		// provenance of this session (cycle 085)
		preScaling := make(map[string]float64)
		acceleratedServe := make(map[string]bool)
		if training.Trajectory != nil {
			for _, target := range LoadTargetsFromSteps(training.Trajectory.Steps) {
				if target.PreScalingWeightKg > 0 {
					preScaling[target.ExerciseID] = target.PreScalingWeightKg
					if target.ScalingReason == readinessAccelerationReason {
						acceleratedServe[target.ExerciseID] = true
					}
				}
			}
		}
		actuals := fb.Actuals()
		doses := make(map[string]sessionDose)
		unswapped := make(map[string]sessionDose)
		sessionTop := make(map[string]performedLoad)
		for _, routine := range training.Routines {
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					actual, recorded := actuals[activity.ID]
					performedDose, performed := activity.ActualDose(actual, recorded)
					proposed := activity.ProposedDose()
					swapped := recorded && actual.Swapped(activity.ExerciseID)
					if current, ok := doses[activity.ExerciseID]; !ok ||
						proposed.Above(current.proposed) {
						dose := sessionDose{
							proposed:  proposed,
							actual:    performedDose,
							performed: performed,
							swapped:   swapped,
						}
						if swapped {
							// the proposed exercise was not
							// performed; its actual dose is
							// absent, not the substitute's
							dose.actual = model.Dose{}
							dose.performed = false
						}
						doses[activity.ExerciseID] = dose
					}
					if performed && !swapped {
						if current, ok := unswapped[activity.ExerciseID]; !ok ||
							proposed.Above(current.proposed) {
							unswapped[activity.ExerciseID] = sessionDose{
								proposed:  proposed,
								actual:    performedDose,
								performed: true,
							}
						}
					}
					if !performed {
						continue
					}
					// the performed load credits the performed
					// identity (cycle 043), never the proposal
					// it replaced
					performedID := actual.PerformedExerciseID(activity.ExerciseID)
					sig := get(performedID)
					// a bodyweight dose carries repetitions and no
					// weight: it anchors the same way (cycle 064),
					// or the no-load channel has no executed dose
					// to progress from.
					if !sig.performed &&
						(performedDose.WeightKg > 0 || performedDose.Reps > 0) {
						sig.lastWeight = performedDose.WeightKg
						sig.lastReps = performedDose.Reps
						sig.performed = true
						sig.performedAgeDays = ageDays
						// a braked serve performed as served
						// keeps its pre-scaling capacity
						// (cycle 085); a user reduction below
						// the serve is capability evidence and
						// carries no capacity.
						if capacity := preScaling[performedID]; capacity > performedDose.WeightKg &&
							performedDose.WeightKg >= proposed.WeightKg-0.01 {
							sig.capacityWeight = capacity
						}
						// a readiness bonus performed as served
						// is not yet permanent capacity (cycle
						// 082): the anchor caps at the pre-bonus
						// weight, so the next fresh day pushes
						// from the same base instead of
						// compounding. A reduction below the
						// serve keeps the performed dose.
						if acceleratedServe[performedID] &&
							performedDose.WeightKg >= proposed.WeightKg-0.01 {
							if base := preScaling[performedID]; base > 0 &&
								base < sig.lastWeight {
								sig.lastWeight = base
							}
						}
					}
					// per-session top load for the deload trigger:
					// one entry per training, the heaviest set.
					if performedDose.WeightKg > 0 || performedDose.Reps > 0 {
						load := performedLoad{
							weight: performedDose.WeightKg,
							reps:   performedDose.Reps,
						}
						if top, ok := sessionTop[performedID]; !ok ||
							estimated1RM(load) > estimated1RM(top) {
							sessionTop[performedID] = load
						}
					}
				}
			}
		}
		// an exercise also performed unswapped in the session was
		// performed: that performance stands for the rating, and
		// a swapped sibling instance does not unmitigate it
		for exerciseID, dose := range unswapped {
			entry := doses[exerciseID]
			entry.actual = dose.actual
			entry.performed = true
			entry.swapped = false
			doses[exerciseID] = entry
		}
		// sessions arrive most recent first: the first dose seen
		// for an exercise is its most recent proposed dose
		for exerciseID, dose := range doses {
			sig := get(exerciseID)
			if !sig.recentSeen {
				sig.recentSeen = true
				sig.recentProposed = dose.proposed
				sig.recentActual = dose.actual
				sig.recentPerformed = dose.performed && !dose.swapped
				sig.seenAgeDays = ageDays
			}
		}
		var activityFeedback map[string]string
		if err := json.Unmarshal(fb.ActivityFeedback, &activityFeedback); err == nil {
			for exerciseID, rating := range activityFeedback {
				if ageDays > anchorRatingMaxAgeDays {
					// a stale rating degrades to unrated and
					// counts toward no avoid (cycle 079)
					continue
				}
				sig := get(exerciseID)
				dose := doses[exerciseID]
				if sig.latest == "" {
					sig.latest = rating
					sig.latestProposed = dose.proposed
					sig.latestActual = dose.actual
					sig.latestReduced = dose.reduced()
					sig.latestSwapped = dose.swapped
					sig.ratingAgeDays = ageDays
				}
				if rating == "too_hard" && !dose.reduced() {
					sig.unmitigatedTooHard++
				}
				if rating == "impossible" && !dose.reduced() {
					sig.impossibleCount++
				}
			}
		}
		for exerciseID, load := range sessionTop {
			sig := get(exerciseID)
			sig.sessions = append(sig.sessions, load)
		}
	}
	return signals
}

// unratedExecutedProposal reports whether an exercise carries
// no rating and its most recent executed dose is at or above
// the proposed dose (cycle 053). The stalled deload stays off
// for it: the flat trajectory comes from the repeated
// proposal, not from the user failing to progress.
func unratedExecutedProposal(sig *exerciseSignal) bool {
	return sig.latest == "" && sig.recentPerformed &&
		!sig.recentActual.Below(sig.recentProposed)
}

// recalibrationProgression records the correction the user
// already performed for a mitigated impossible or too-hard
// rating: decrease from the proposed dose to the actual dose,
// so the next proposal anchors at the performed dose instead
// of repeating the proposal or decreasing further.
func recalibrationProgression(
	exerciseID string,
	sig *exerciseSignal,
) pipeline.ProgressionSignal {
	progression := pipeline.ProgressionSignal{
		ExerciseID:   exerciseID,
		Signal:       sig.latest,
		FromWeight:   pipeline.FlexFloat64(sig.latestProposed.WeightKg),
		ToWeight:     pipeline.FlexFloat64(sig.latestActual.WeightKg),
		FromReps:     sig.latestProposed.Reps,
		ToReps:       sig.latestActual.Reps,
		FromDuration: sig.latestProposed.Duration,
		ToDuration:   sig.latestActual.Duration,
	}
	switch {
	case sig.latestActual.WeightKg < sig.latestProposed.WeightKg:
		progression.Action = "decrease_weight"
	case sig.latestActual.Reps < sig.latestProposed.Reps:
		progression.Action = "decrease_reps"
	default:
		progression.Action = "decrease_duration"
	}
	return progression
}

// runHistoryNode executes the history analysis node. Avoid
// lists, anchor facts, and progression calls are extraction
// over the feedback record and the canonical rating IDs; the
// rating rules are declared in the methodology knowledge
// text, and the load target arithmetic reads the declared
// class and rep-range data at the load node (cycle 037). The
// step records the rendered history state; no judgment call
// remains for the decision model here. Anchors and the avoid
// list extract from the long anchor window (cycle 079);
// names, progressions, and the rendered state stay on the
// recent window. A caller without an anchor window falls
// back to the recent window for both.
func runHistoryNode(
	ctx context.Context,
	conversationID string,
	recentTrainings []model.Training,
	recentFeedback map[uuid.UUID]model.TrainingFeedback,
	anchorTrainings []model.Training,
	anchorFeedback map[uuid.UUID]model.TrainingFeedback,
	recentHR map[uuid.UUID]*model.HealthExerciseSession,
	facts []model.Fact,
	tracker *KnowledgeTracker,
) (pipeline.HistoryAnalysis, model.ModelStep, error) {
	if len(anchorTrainings) == 0 {
		anchorTrainings, anchorFeedback = recentTrainings, recentFeedback
	}
	if len(recentTrainings) == 0 && len(anchorTrainings) == 0 {
		return pipeline.HistoryAnalysis{}, model.NewDMStep(model.DMStep{}), nil
	}

	var result pipeline.HistoryAnalysis
	for _, training := range recentTrainings {
		result.RecentNames = append(result.RecentNames, training.Name)
	}

	anchorSignals := collectExerciseSignals(anchorTrainings, anchorFeedback)
	anchorIDs := make([]string, 0, len(anchorSignals))
	for exerciseID := range anchorSignals {
		anchorIDs = append(anchorIDs, exerciseID)
	}
	sort.Strings(anchorIDs)
	for _, exerciseID := range anchorIDs {
		sig := anchorSignals[exerciseID]
		result.Anchors = append(result.Anchors,
			loadAnchorFromSignal(exerciseID, sig))
		if anchorAvoided(sig) {
			result.AvoidExercises = append(result.AvoidExercises, exerciseID)
		}
	}

	signals := collectExerciseSignals(recentTrainings, recentFeedback)
	exerciseIDs := make([]string, 0, len(signals))
	for exerciseID := range signals {
		exerciseIDs = append(exerciseIDs, exerciseID)
	}
	sort.Strings(exerciseIDs)
	for _, exerciseID := range exerciseIDs {
		sig := signals[exerciseID]
		progression := pipeline.ProgressionSignal{
			ExerciseID: exerciseID,
			Signal:     sig.latest,
		}
		if sig.performed {
			progression.FromWeight = pipeline.FlexFloat64(sig.lastWeight)
			progression.FromReps = sig.lastReps
		} else if sig.latestSwapped &&
			(sig.latest == "easy" || sig.latest == "too_easy" ||
				sig.latest == "too_hard") {
			// swapped away and never performed: the rating
			// progresses the proposed exercise from the
			// proposed dose it rated (cycle 043)
			progression.FromWeight = pipeline.FlexFloat64(sig.latestProposed.WeightKg)
			progression.FromReps = sig.latestProposed.Reps
			progression.FromDuration = sig.latestProposed.Duration
		}
		switch {
		case (sig.latest == "impossible" || sig.latest == "too_hard") &&
			sig.latestReduced:
			// the rating rates the proposed dose and the user
			// already performed below it: the correction stands,
			// the exercise stays, and no further decrease charges
			// the performed dose again (cycle 035).
			result.Progressions = append(result.Progressions,
				recalibrationProgression(exerciseID, sig))
		case sig.latest == "impossible" && sig.impossibleCount >= 2:
			// impossible again after a recalibration: the
			// exercise leaves the pool and is replaced. The
			// avoid list itself extracts from the anchor
			// window above (cycle 079).
			progression.Action = "replace"
			progression.FromWeight = pipeline.FlexFloat64(sig.latestProposed.WeightKg)
			progression.FromReps = sig.latestProposed.Reps
			progression.FromDuration = sig.latestProposed.Duration
			result.Progressions = append(result.Progressions, progression)
		case sig.latest == "impossible":
			// a first impossible rating recalibrates instead of
			// discarding: the exercise stays and the load target
			// drops by the declared decrease percent.
			progression.Action = "decrease_weight"
			if !sig.performed {
				progression.FromWeight = pipeline.FlexFloat64(sig.latestProposed.WeightKg)
				progression.FromReps = sig.latestProposed.Reps
			}
			result.Progressions = append(result.Progressions, progression)
		case sig.unmitigatedTooHard >= 2:
			// consistently too hard at the proposed dose: the
			// exercise leaves the pool through the anchor
			// window avoid list above (cycle 079).
		case sig.latest != "easy" && sig.latest != "too_easy" &&
			!unratedExecutedProposal(sig) &&
			deloadSignal(sig.sessions):
			// stalled (cycle 021, R5): no progression in the last
			// two sessions. The deload is deterministic arithmetic,
			// not a judgment call: -50% sets, -10% load, this
			// exercise alone. An unrated exercise executed at or
			// above the proposal never deloads (cycle 053):
			// compliance with a repeated dose is not a stall.
			progression.Action = "deload"
			progression.Signal = "stalled"
			if sig.performed {
				progression.ToWeight = pipeline.FlexFloat64(math.Round(sig.lastWeight*0.9*2) / 2)
			}
			result.Progressions = append(result.Progressions, progression)
		case sig.latest == "ok":
			// ok anchors the last performed load; double
			// progression moves reps first at the load node.
			progression.Action = "anchor"
			progression.ToWeight = progression.FromWeight
			progression.ToReps = progression.FromReps
			result.Progressions = append(result.Progressions, progression)
		case sig.latest == "easy":
			// easy progresses, faster than ok: never ignored.
			progression.Action = "progress"
			result.Progressions = append(result.Progressions, progression)
		case sig.latest == "too_easy":
			progression.Action = "increase_weight"
			result.Progressions = append(result.Progressions, progression)
		case sig.latest == "too_hard":
			progression.Action = "decrease_weight"
			result.Progressions = append(result.Progressions, progression)
		}
	}
	dropProgressionsWithoutSignal(&result)

	state := dmprompt.NodeHistoryUser(recentTrainings, recentFeedback, recentHR)
	tracker.injectFacts(pipeline.StepReviewHistory, facts)
	if rendered := RenderFacts(facts); rendered != "" {
		state += "\n\n" + rendered
	}
	_, step, err := decide(ctx, conversationID, state, nil)
	if err != nil {
		return pipeline.HistoryAnalysis{}, step, err
	}
	result.Summary = historySummary(result)
	return result, step, nil
}

// historySummary renders the history outcome as the one-liner the
// creative copy node weaves into the training description.
func historySummary(result pipeline.HistoryAnalysis) string {
	parts := make([]string, 0, 3)
	if len(result.Progressions) > 0 {
		parts = append(parts, fmt.Sprintf("%d progression adjustments from recent feedback", len(result.Progressions)))
	}
	if len(result.AvoidExercises) > 0 {
		parts = append(parts, "avoiding "+strings.Join(result.AvoidExercises, ", "))
	}
	if len(parts) == 0 {
		return "no actionable signals from recent sessions"
	}
	return strings.Join(parts, "; ")
}

// historyFacts renders the history outcome as the compact fact block
// downstream LLM prompts (strategy, creative) read in place of the
// free-form pattern notes the node used to produce.
func historyFacts(history pipeline.HistoryAnalysis) string {
	parts := make([]string, 0, 3)
	if len(history.Progressions) > 0 {
		actions := make([]string, 0, len(history.Progressions))
		for _, p := range history.Progressions {
			actions = append(actions, fmt.Sprintf("%s: %s (%s)", p.ExerciseID, p.Action, p.Signal))
		}
		parts = append(parts, "progressions: "+strings.Join(actions, ", "))
	}
	if len(history.AvoidExercises) > 0 {
		parts = append(parts, "exercises to avoid: "+strings.Join(history.AvoidExercises, ", "))
	}
	// material decay only reaches the copy facts (cycle 079):
	// immaterial decay stays silent, a stale clue never reads
	// as fresh
	if fact := materialDecayFact(history); fact != "" {
		parts = append(parts, fact)
	}
	return strings.Join(parts, "; ")
}

// validProgressionSignals are the only feedback values a
// progression may be attributed to, plus the stalled deload
// signal. Ok anchors and easy progresses (cycle 037).
var validProgressionSignals = map[string]bool{
	"ok": true, "easy": true, "too_easy": true, "too_hard": true,
	"impossible": true, "stalled": true,
}

// dropProgressionsWithoutSignal removes progression signals
// attributed to anything outside the documented feedback
// vocabulary.
func dropProgressionsWithoutSignal(result *pipeline.HistoryAnalysis) {
	kept := result.Progressions[:0]
	for _, p := range result.Progressions {
		if validProgressionSignals[p.Signal] {
			kept = append(kept, p)
		} else {
			log.Warn().Str("exercise", p.ExerciseID).Str("signal", p.Signal).
				Msg("history node: dropped progression on undocumented signal")
		}
	}
	result.Progressions = kept
}

// constraintVocabulary is the closed set of movement patterns and
// accommodations the constraint node can report, as rendered by the
// prompt templates ("id | phrase | claim" lines). Phrases land verbatim in
// ConstraintExtraction: downstream prompts read them, and the
// deterministic exercise filter matches them against exercise names.
type constraintItem struct {
	id     string
	phrase string
	claim  string
}

var contraindicatedVocabulary = parseConstraintVocabulary(dmprompt.ConstraintContraindicatedVocabulary())

var accommodationVocabulary = parseConstraintVocabulary(dmprompt.ConstraintAccommodationVocabulary())

// parseConstraintVocabulary parses the "id | phrase | claim" lines the
// constraint vocabulary templates render into constraint items.
func parseConstraintVocabulary(text string) []constraintItem {
	var items []constraintItem
	for _, line := range strings.Split(text, "\n") {
		parts := strings.Split(line, " | ")
		if len(parts) != 3 {
			continue
		}
		items = append(items, constraintItem{id: parts[0], phrase: parts[1], claim: parts[2]})
	}
	return items
}

// constraintWhyOptions builds the pattern why-question options from
// the condition categories present in the profile state: injury,
// limitation, condition. Each description lists the reported items,
// so a category absent from the state is never an option.
func constraintWhyOptions(profiles []model.Profile) map[string]string {
	var injuries, limitations, conditions []string
	for _, p := range profiles {
		for _, injury := range p.Injuries() {
			if injury.Year > 0 {
				injuries = append(injuries, fmt.Sprintf("%s (%d)", injury.Description, injury.Year))
			} else {
				injuries = append(injuries, injury.Description)
			}
		}
		limitations = append(limitations, p.Limitations()...)
		conditions = append(conditions, p.Conditions()...)
	}
	options := make(map[string]string)
	if len(injuries) > 0 {
		options["injury"] = strings.Join(injuries, ", ")
	}
	if len(limitations) > 0 {
		options["limitation"] = strings.Join(limitations, ", ")
	}
	if len(conditions) > 0 {
		options["condition"] = strings.Join(conditions, ", ")
	}
	return options
}

// runConstraintsNode executes the constraint extraction node: each
// pattern and accommodation of the closed vocabulary is a noul claim
// the decision model judges against the profile state.
func runConstraintsNode(ctx context.Context,
	conversationID string, profiles []model.Profile, facts []model.Fact, tracker *KnowledgeTracker,
) (pipeline.ConstraintExtraction, model.ModelStep, error) {
	// short-circuit: no injuries/limitations/conditions → empty constraints
	hasConstraints := false
	for _, p := range profiles {
		if len(p.Injuries()) > 0 || len(p.Limitations()) > 0 || len(p.Conditions()) > 0 {
			hasConstraints = true
			break
		}
	}
	if !hasConstraints {
		return pipeline.ConstraintExtraction{}, model.NewDMStep(model.DMStep{}), nil
	}

	state := dmprompt.NodeConstraintsUser(profiles)
	tracker.injectFacts(pipeline.StepCheckConstraints, facts)
	if rendered := RenderFacts(facts); rendered != "" {
		state += "\n\n" + rendered
	}
	questions := make([]dm.Question, 0, len(contraindicatedVocabulary)+len(accommodationVocabulary))
	for _, item := range contraindicatedVocabulary {
		questions = append(questions, dm.Question{
			ID:           "pattern:" + item.id,
			Kind:         dm.KindNoul,
			Instructions: item.claim + ".",
		})
	}
	for _, item := range accommodationVocabulary {
		questions = append(questions, dm.Question{
			ID:           "accommodation:" + item.id,
			Kind:         dm.KindNoul,
			Instructions: item.claim + ".",
		})
	}
	// one why-question per pattern rides the same battery as the
	// claims: a single call cannot know which patterns apply until
	// the answers return, so the trail consumes a why-answer only
	// for a pattern the noul answers actually applied. A choice
	// question needs at least two options: with a single condition
	// category in the state there is nothing to choose between.
	if whyOptions := constraintWhyOptions(profiles); len(whyOptions) >= 2 {
		for _, item := range contraindicatedVocabulary {
			questions = append(questions, dm.Question{
				ID:           "pattern:" + item.id + ":why",
				Kind:         dm.KindChoice,
				Instructions: dmprompt.ConstraintPatternWhyInstructions(item.phrase),
				Options:      whyOptions,
			})
		}
	}

	answers, step, err := decide(ctx, conversationID, state, questions)
	if err != nil {
		return pipeline.ConstraintExtraction{}, step, err
	}

	var result pipeline.ConstraintExtraction
	for _, item := range contraindicatedVocabulary {
		if decided(answers["pattern:"+item.id]) {
			result.ContraindicatedPatterns = append(result.ContraindicatedPatterns, item.phrase)
		}
	}
	for _, item := range accommodationVocabulary {
		if decided(answers["accommodation:"+item.id]) {
			result.Accommodations = append(result.Accommodations, item.phrase)
		}
	}
	result.Summary = constraintSummary(result)
	return result, step, nil
}

// constraintSummary renders the constraint outcome as the one-liner the
// creative copy node weaves into the training description.
func constraintSummary(result pipeline.ConstraintExtraction) string {
	if len(result.ContraindicatedPatterns) == 0 && len(result.Accommodations) == 0 {
		return "no movement restrictions"
	}
	parts := make([]string, 0, 2)
	if len(result.ContraindicatedPatterns) > 0 {
		parts = append(parts, "movement selection avoids "+strings.Join(result.ContraindicatedPatterns, ", "))
	}
	if len(result.Accommodations) > 0 {
		parts = append(parts, "accommodations: "+strings.Join(result.Accommodations, ", "))
	}
	return strings.Join(parts, "; ")
}

// recoveryLevels is the rubric of the health node's recovery score,
// from fully recovered to severely compromised, as rendered by
// dmprompt.HealthRecoveryLevels (one level per line).
var recoveryLevels = strings.Split(dmprompt.HealthRecoveryLevels(), "\n")

// volume and intensity multipliers per recovery level: the decision
// model judges the state, the arithmetic stays in code.
var (
	recoveryVolumeByLevel    = []float64{1.0, 0.95, 0.85, 0.7, 0.5}
	recoveryIntensityByLevel = []float64{1.0, 1.0, 0.9, 0.8, 0.65}
)

// modifierAt interpolates a per-level multiplier table at a fractional
// score position.
func modifierAt(table []float64, score float64) float64 {
	if score <= 0 {
		return table[0]
	}
	if score >= float64(len(table)-1) {
		return table[len(table)-1]
	}
	lo := int(score)
	return table[lo] + (score-float64(lo))*(table[lo+1]-table[lo])
}

// recoverySummary renders the recovery score as the one-liner the
// creative copy node weaves into the training description.
func recoverySummary(score float64) string {
	switch {
	case score < 0.5:
		return "no adjustment — recovery looks solid"
	case score < 1.5:
		return "slight reduction to match recovery"
	case score < 2.5:
		return "reduced volume due to fatigue"
	case score < 3.5:
		return "significantly reduced load to support recovery"
	default:
		return "major reduction — recovery is compromised"
	}
}

// recoveryWhyOptions builds the recovery why-question options from
// the metrics actually reported in the snapshot: a metric that was
// not reported can never be chosen. Each description names the
// reported value, so the factor is a real factor of the state.
func recoveryWhyOptions(snapshot *model.HealthSnapshot) map[string]string {
	options := make(map[string]string)
	if snapshot.SleepPresent {
		options["sleep"] = fmt.Sprintf("sleep last night: %.1fh (baseline %.1fh)", snapshot.SleepHours, snapshot.SleepBaseline)
	}
	if snapshot.HRVPresent {
		options["hrv"] = fmt.Sprintf("HRV %.0fms RMSSD today; 7-day average %.0fms", snapshot.HRVRMSSD, snapshot.HRVRecentAvg)
	}
	if snapshot.RHRPresent {
		options["resting_hr"] = fmt.Sprintf("resting HR %dbpm (baseline %.0fbpm)", snapshot.RestingHR, snapshot.RHRBaseline)
	}
	if len(snapshot.ExternalWorkouts) > 0 {
		parts := make([]string, 0, len(snapshot.ExternalWorkouts))
		for _, w := range snapshot.ExternalWorkouts {
			ago := fmt.Sprintf("%d days ago", w.DaysAgo)
			if w.DaysAgo == 1 {
				ago = "1 day ago"
			}
			parts = append(parts, fmt.Sprintf("%s %dmin %s", w.ExerciseType, w.DurationMins, ago))
		}
		options["recent_load"] = "external workouts in the last 7 days: " + strings.Join(parts, ", ")
	}
	return options
}

// runHealthNode executes the health assessment node: the decision model
// scores the recovery state against the snapshot, code maps the score
// to volume and intensity multipliers.
func runHealthNode(ctx context.Context,
	conversationID string, healthSnapshot *model.HealthSnapshot, facts []model.Fact, tracker *KnowledgeTracker,
) (pipeline.HealthAssessment, model.ModelStep, error) {
	// short-circuit: no snapshot, or a snapshot with no actually-reported recovery metric
	// (e.g. device synced only steps=0/sleep=0 rows) → no adjustment. this prevents a missing
	// metric rendered as "0" from being read as an extreme value.
	if healthSnapshot == nil || !healthSnapshot.HasRecoverySignal() {
		return pipeline.HealthAssessment{
			VolumeModifier: 1.0, IntensityModifier: 1.0,
		}, model.NewDMStep(model.DMStep{}), nil
	}

	state := dmprompt.NodeHealthUser(healthSnapshot)
	tracker.injectFacts(pipeline.StepAnalyzeRecovery, facts)
	if rendered := RenderFacts(facts); rendered != "" {
		state += "\n\n" + rendered
	}
	questions := []dm.Question{
		{
			ID:           "recovery",
			Kind:         dm.KindScore,
			Instructions: dmprompt.HealthRecoveryInstructions(),
			Levels:       recoveryLevels,
		},
	}
	// the why-question rides the same call and the same state as the
	// score: its options are the metrics actually reported, so a
	// metric that was not reported can never be chosen. A choice
	// question needs at least two options: with a single reported
	// metric there is nothing to choose between, and the metric
	// itself is the trail's code fact.
	if whyOptions := recoveryWhyOptions(healthSnapshot); len(whyOptions) >= 2 {
		questions = append(questions, dm.Question{
			ID:           "recovery:why",
			Kind:         dm.KindChoice,
			Instructions: dmprompt.HealthRecoveryWhyInstructions(),
			Options:      whyOptions,
		})
	}
	questions = append(questions, dm.Question{
		ID:           "extend_warmup",
		Kind:         dm.KindNoul,
		Instructions: dmprompt.HealthExtendWarmupInstructions(),
	})
	answers, step, err := decide(ctx, conversationID, state, questions)
	if err != nil {
		return pipeline.HealthAssessment{}, step, err
	}

	score := answers["recovery"].Score
	volume := modifierAt(recoveryVolumeByLevel, score)
	intensity := modifierAt(recoveryIntensityByLevel, score)
	level := recoveryLevels[int(score+0.5)]
	result := pipeline.HealthAssessment{
		VolumeModifier:    volume,
		IntensityModifier: intensity,
		ExtendWarmup:      decided(answers["extend_warmup"]),
		RecoveryScore:     &score,
		Rationale: fmt.Sprintf("recovery rated %q (score %.2f of %d): volume at %.0f%%, intensity at %.0f%%",
			level, score, len(recoveryLevels)-1, volume*100, intensity*100),
	}
	result.Summary = recoverySummary(score)
	return result, step, nil
}

// runStrategyNode executes the strategy & methodology selection node.
func runStrategyNode(
	ctx context.Context,
	conversation *GenerationConversation,
	goals []model.Goal,
	methodology *model.Methodology,
	methodologies []model.Methodology,
	coverage map[string]int,
	health pipeline.HealthAssessment,
	history pipeline.HistoryAnalysis,
	userPrompt string,
	duration int,
	skipWarmupCooldown bool,
	explicitProgram bool,
	budget slotBudget,
	facts []model.Fact,
	tracker *KnowledgeTracker,
) (pipeline.Strategy, model.ModelStep, error) {
	p := model.LLMPrompt{
		System: prompt.NodeStrategySystem(methodology, methodologies, coverage, explicitProgram),
		User: prompt.NodeStrategyUser(
			goals,
			health.VolumeModifier, health.IntensityModifier, health.Rationale,
			historyFacts(history),
			userPrompt, duration, skipWarmupCooldown,
			RenderFacts(facts),
		),
	}
	if !explicitProgram {
		if text := budget.describe(duration); text != "" {
			p.User += "\n" + text + "\n"
		}
	}

	// picks a methodology against goals, coverage counts and recovery — real trade-off
	step, err := getLLM(StageReasoning, "").query(p,
		// low effort: the trade-off inputs arrive pre-digested from the dm steps, and
		// medium was measured spending up to ~1700 tokens thinking over the same calls
		queryOpts{ctx: ctx, conversation: conversation, temperature: 0.3, maxTokens: 3000, effort: effortLow, timeout: 60 * time.Second})
	if err != nil {
		return pipeline.Strategy{}, model.NewLLMStep(step), err
	}

	var result pipeline.Strategy
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &result); err != nil {
		return pipeline.Strategy{}, model.NewLLMStep(step), fmt.Errorf("strategy unmarshal: %w", err)
	}

	// if methodology was preselected, enforce it regardless of LLM output
	if methodology != nil {
		result.Methodology = methodology.ID
	}
	for _, m := range methodologies {
		tracker.injectContext(pipeline.StepPickStrategy, "methodology", m.ID, m.GetContext())
		if m.ID == result.Methodology {
			tracker.useContext(pipeline.StepPickStrategy, "methodology", m.ID, m.GetContext())
		}
	}
	if methodology != nil {
		tracker.useContext(pipeline.StepPickStrategy, "methodology", methodology.ID, methodology.GetContext())
	}
	for _, goal := range goals {
		tracker.useContext(pipeline.StepPickStrategy, "goal", goal.ID, goal.GetContext())
	}
	result.FactIDs = tracker.citeFacts(pipeline.StepPickStrategy, facts, result.FactIDs)
	// record the priced-slot budget the methodology was chosen
	// against (cycle 021, R1) in the result and the step.
	result.Slots = budget.Slots
	result.SlotMargin = budget.Margin
	if out, err := json.Marshal(result); err == nil {
		step.Output = string(out)
	}
	return result, model.NewLLMStep(step), nil
}

// muscleEmphasisLevels is the rubric of the muscle targeting score,
// from deliberate rest to session emphasis, as rendered by
// dmprompt.MuscleEmphasisLevels (one level per line).
var muscleEmphasisLevels = strings.Split(dmprompt.MuscleEmphasisLevels(), "\n")

// runMuscleTargetingNode executes the muscle targeting node: the
// decision model scores every trainable muscle's emphasis against the
// session state, code maps the scores to primary, secondary and rest
// sets. The focus-driving muscles keep their deterministic priority via
// resolvePrimaryMuscles. Requested and inferred muscles render as
// separate state lines and why factors (cycle 060): the vote never
// reads an inferred muscle as a user request. A still-sore rested muscle (cycle 025)
// gets no Jev vote at all: its score is capped below the avoid
// threshold by rule and it rests, whatever the state would score.
// The capacity state (cycle 044) renders into the judged state
// when derived; it informs the vote and changes nothing
// deterministic.
func runMuscleTargetingNode(
	ctx context.Context,
	conversationID string,
	userMuscles []string,
	requestedMuscles []string,
	inferredMuscles []string,
	goals []model.Goal,
	coverage map[string]int,
	constraints pipeline.ConstraintExtraction,
	health pipeline.HealthAssessment,
	history pipeline.HistoryAnalysis,
	userPrompt string,
	explicitProgram bool,
	knowledge NodeKnowledge,
	tracker *KnowledgeTracker,
	restMuscles map[string]bool,
	capacity map[string]muscleCapacity,
) (pipeline.MuscleTargeting, model.ModelStep, error) {
	if len(coverage) == 0 {
		return pipeline.MuscleTargeting{}, model.NewDMStep(model.DMStep{}), fmt.Errorf("no trainable muscles in the exercise pool")
	}

	muscles := make([]string, 0, len(coverage))
	for muscle := range coverage {
		muscles = append(muscles, muscle)
	}
	sort.Slice(muscles, func(i, j int) bool {
		if coverage[muscles[i]] != coverage[muscles[j]] {
			return coverage[muscles[i]] > coverage[muscles[j]]
		}
		return muscles[i] < muscles[j]
	})

	facts := knowledge.FactsFor(pipeline.StepTargetMuscles)
	tracker.injectFacts(pipeline.StepTargetMuscles, facts)
	var muscleContextLines []string
	for _, muscle := range muscles {
		if ctx, ok := knowledge.MuscleContext(muscle); ok && !ctx.IsEmpty() {
			muscleContextLines = append(muscleContextLines, "- "+muscle+": "+ctx.Render("best_for"))
			tracker.injectContext(pipeline.StepTargetMuscles, "muscle", muscle, ctx)
		}
	}
	for _, goal := range goals {
		tracker.injectContext(pipeline.StepTargetMuscles, "goal", goal.ID, goal.GetContext())
	}
	state := muscleTargetingState(requestedMuscles, inferredMuscles, goals, muscles, coverage, constraints, health, history,
		renderMuscleCapacity(muscles, capacity), userPrompt,
		strings.Join(muscleContextLines, "\n"), RenderFacts(facts))
	questions := make([]dm.Question, 0, len(muscles)+1)
	for _, muscle := range muscles {
		if restMuscles[muscle] {
			continue
		}
		questions = append(questions, dm.Question{
			ID:           "muscle:" + muscle,
			Kind:         dm.KindScore,
			Instructions: dmprompt.MuscleTargetingInstructions(muscle),
			Levels:       muscleEmphasisLevels,
		})
	}
	// one overall why-question rides the same call and the same
	// state as the scores: it asks which factor drove the primary
	// set most. With fewer than two factors present in the state
	// there is nothing to choose between.
	if whyOptions := targetingWhyOptions(requestedMuscles, inferredMuscles, goals, health, history, constraints, capacity); len(whyOptions) >= 2 {
		questions = append(questions, dm.Question{
			ID:           "targeting:why",
			Kind:         dm.KindChoice,
			Instructions: dmprompt.MuscleTargetingWhyInstructions(),
			Options:      whyOptions,
		})
	}

	answers, step, err := decide(ctx, conversationID, state, questions)
	if err != nil {
		return pipeline.MuscleTargeting{}, step, err
	}

	scores := make(map[string]float64, len(muscles))
	for _, muscle := range muscles {
		if restMuscles[muscle] {
			// capped below the avoid threshold by rule: the
			// still-sore declaration, not a Jev vote, rests it
			scores[muscle] = 0
			continue
		}
		scores[muscle] = answers["muscle:"+muscle].Score
	}
	byScore := func(list []string) {
		sort.SliceStable(list, func(i, j int) bool {
			if scores[list[i]] != scores[list[j]] {
				return scores[list[i]] > scores[list[j]]
			}
			return list[i] < list[j]
		})
	}

	var result pipeline.MuscleTargeting
	for _, muscle := range muscles {
		switch score := scores[muscle]; {
		case score >= 1.5:
			result.PrimaryMuscles = append(result.PrimaryMuscles, muscle)
		case score >= 0.7:
			result.SecondaryMuscles = append(result.SecondaryMuscles, muscle)
		case score < 0.35:
			result.AvoidMuscles = append(result.AvoidMuscles, muscle)
		}
	}

	if explicitProgram {
		// an explicit program is followed faithfully: never rest a
		// muscle the request itself targets.
		requested := make(map[string]bool, len(userMuscles))
		for _, muscle := range userMuscles {
			requested[muscle] = true
		}
		kept := result.AvoidMuscles[:0]
		for _, muscle := range result.AvoidMuscles {
			if !requested[muscle] {
				kept = append(kept, muscle)
			}
		}
		result.AvoidMuscles = kept
	}

	// a muscle cannot be both emphasized and rested: emphasis wins.
	emphasized := make(map[string]bool, len(result.PrimaryMuscles)+len(result.SecondaryMuscles))
	for _, muscle := range result.PrimaryMuscles {
		emphasized[muscle] = true
	}
	secondary := result.SecondaryMuscles[:0]
	for _, muscle := range result.SecondaryMuscles {
		if !emphasized[muscle] {
			secondary = append(secondary, muscle)
			emphasized[muscle] = true
		}
	}
	result.SecondaryMuscles = secondary
	resting := result.AvoidMuscles[:0]
	for _, muscle := range result.AvoidMuscles {
		if !emphasized[muscle] {
			resting = append(resting, muscle)
		}
	}
	result.AvoidMuscles = resting

	// explicit targeting fallback (cycle 021, R4): when Jev returns
	// no primary, a deterministic rule fixes the emphasis and the
	// rule is recorded in the step. This covers Jev answering
	// without primaries; a Jev failure still fails the generation.
	if len(result.PrimaryMuscles) == 0 {
		fallbackScores := scores
		if len(restMuscles) > 0 {
			fallbackScores = make(map[string]float64, len(scores))
			for muscle, score := range scores {
				if !restMuscles[muscle] {
					fallbackScores[muscle] = score
				}
			}
		}
		primaries, rule := targetingFallback(userMuscles, fallbackScores)
		result.PrimaryMuscles = primaries
		result.Fallback = rule
		if rule != "" {
			recordStepNote(&step, "targeting fallback: "+rule+
				" (primaries: "+strings.Join(primaries, ", ")+")")
			log.Debug().Str("rule", rule).Strs("primaries", primaries).
				Msg("targeting fallback applied")
		}
		// a fallback primary is emphasized, not maintained or rested.
		primarySet := make(map[string]bool, len(primaries))
		for _, muscle := range primaries {
			primarySet[muscle] = true
		}
		secondary := result.SecondaryMuscles[:0]
		for _, muscle := range result.SecondaryMuscles {
			if !primarySet[muscle] {
				secondary = append(secondary, muscle)
			}
		}
		result.SecondaryMuscles = secondary
		resting := result.AvoidMuscles[:0]
		for _, muscle := range result.AvoidMuscles {
			if !primarySet[muscle] {
				resting = append(resting, muscle)
			}
		}
		result.AvoidMuscles = resting
	} else {
		result.PrimaryMuscles = resolvePrimaryMuscles(userMuscles, result.PrimaryMuscles, coverage)
	}
	for _, muscle := range sortedMuscles(restMuscles) {
		found := false
		for _, avoid := range result.AvoidMuscles {
			if avoid == muscle {
				found = true
			}
		}
		if !found {
			result.AvoidMuscles = append(result.AvoidMuscles, muscle)
		}
	}
	if len(restMuscles) > 0 {
		recordStepNote(&step, "still-sore rest: "+strings.Join(sortedMuscles(restMuscles), ", ")+
			" (score capped below the avoid threshold by rule, no Jev vote)")
	}
	byScore(result.PrimaryMuscles)
	byScore(result.SecondaryMuscles)
	byScore(result.AvoidMuscles)
	for _, muscle := range append(append([]string{}, result.PrimaryMuscles...), result.SecondaryMuscles...) {
		if ctx, ok := knowledge.MuscleContext(muscle); ok {
			tracker.useContext(pipeline.StepTargetMuscles, "muscle", muscle, ctx)
		}
	}
	for _, goal := range goals {
		tracker.useContext(pipeline.StepTargetMuscles, "goal", goal.ID, goal.GetContext())
	}
	result.Rationale = targetingRationale(result)
	result.Summary = targetingSummary(result)
	result.Scores = scores
	return result, step, nil
}

// targetingWhyOptions builds the targeting why-question options from
// the factors present in the targeting state. Each description names
// the state text behind the factor. Requested and inferred muscles
// are separate factors with separate details (cycle 060).
func targetingWhyOptions(requestedMuscles, inferredMuscles []string, goals []model.Goal, health pipeline.HealthAssessment, history pipeline.HistoryAnalysis, constraints pipeline.ConstraintExtraction, capacity map[string]muscleCapacity) map[string]string {
	options := make(map[string]string)
	if len(requestedMuscles) > 0 {
		options["muscles"] = strings.Join(requestedMuscles, ", ")
	}
	if len(inferredMuscles) > 0 {
		options["derived_muscles"] = strings.Join(inferredMuscles, ", ")
	}
	if len(goals) > 0 {
		ids := make([]string, 0, len(goals))
		for _, g := range goals {
			ids = append(ids, g.ID)
		}
		options["goals"] = strings.Join(ids, ", ")
	}
	if health.VolumeModifier < 1.0 || health.IntensityModifier < 1.0 {
		options["recovery"] = recoveryWhyDetail(health)
	}
	if facts := historyFacts(history); facts != "" {
		options["history"] = facts
	}
	if len(constraints.ContraindicatedPatterns) > 0 || len(constraints.Accommodations) > 0 {
		parts := append(append([]string{}, constraints.ContraindicatedPatterns...), constraints.Accommodations...)
		options["constraints"] = strings.Join(parts, ", ")
	}
	if detail := capacityWhyDetail(capacity); detail != "" {
		options["capacity"] = detail
	}
	return options
}

// capacityWhyDetail names the groups carrying a capacity signal:
// weekly work or a recorded recent load. An all-zero state is
// no factor, so the why question never offers it.
func capacityWhyDetail(capacity map[string]muscleCapacity) string {
	var parts []string
	for _, muscle := range sevenGroups {
		entry, ok := capacity[muscle]
		if !ok || entry.WeeklySets <= 0 && !entry.HasLoad {
			continue
		}
		part := fmt.Sprintf("%s %.1f fractional sets last 7d", muscle, entry.WeeklySets)
		if entry.HasLoad {
			part += fmt.Sprintf(", %s load %.0fh ago", entry.Tier, entry.HoursAgo)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "; ")
}

// renderMuscleCapacity renders the capacity state lines for the
// trainable muscles, zeros included: an untouched group is the
// emphasis signal, so its line renders too. Empty capacity
// renders empty and the state section disappears.
func renderMuscleCapacity(muscles []string, capacity map[string]muscleCapacity) string {
	if len(capacity) == 0 {
		return ""
	}
	lines := make([]string, 0, len(muscles))
	for _, muscle := range muscles {
		entry := capacity[muscle]
		line := fmt.Sprintf("- %s: %.1f fractional sets in the last 7 days",
			muscle, entry.WeeklySets)
		if entry.HasLoad {
			line += fmt.Sprintf("; %s load %.0fh ago (%.1f fractional sets)",
				entry.Tier, entry.HoursAgo, entry.DrivingSets)
		} else {
			line += "; no recorded load in the last 72h"
		}
		if entry.Cautious {
			line += "; cautious, load already lightened downstream"
		}
		if entry.Requested {
			line += "; explicitly requested"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// muscleTargetingState renders the session facts the targeting scores
// are judged against.
func muscleTargetingState(
	requestedMuscles []string,
	inferredMuscles []string,
	goals []model.Goal,
	muscles []string,
	coverage map[string]int,
	constraints pipeline.ConstraintExtraction,
	health pipeline.HealthAssessment,
	history pipeline.HistoryAnalysis,
	capacity string,
	userPrompt string,
	muscleContext string,
	facts string,
) string {
	return dmprompt.MuscleTargetingState(requestedMuscles, inferredMuscles, goals, muscles, coverage,
		constraints, health, historyFacts(history), capacity, userPrompt, muscleContext, facts)
}

// targetingRationale renders the targeting outcome as the internal
// one-liner downstream prompts read.
func targetingRationale(result pipeline.MuscleTargeting) string {
	parts := make([]string, 0, 3)
	if len(result.PrimaryMuscles) > 0 {
		parts = append(parts, "emphasis on "+strings.Join(result.PrimaryMuscles, ", "))
	}
	if len(result.SecondaryMuscles) > 0 {
		parts = append(parts, "maintenance on "+strings.Join(result.SecondaryMuscles, ", "))
	}
	if len(result.AvoidMuscles) > 0 {
		parts = append(parts, "resting "+strings.Join(result.AvoidMuscles, ", "))
	}
	if len(parts) == 0 {
		return "balanced session across the trainable muscles"
	}
	return strings.Join(parts, "; ")
}

// targetingSummary renders the targeting outcome as the one-liner the
// creative copy node weaves into the training description.
func targetingSummary(result pipeline.MuscleTargeting) string {
	switch {
	case len(result.PrimaryMuscles) > 0 && len(result.AvoidMuscles) > 0:
		return fmt.Sprintf("targets %s while letting %s recover",
			strings.Join(result.PrimaryMuscles, " and "), strings.Join(result.AvoidMuscles, " and "))
	case len(result.PrimaryMuscles) > 0:
		return "focuses on " + strings.Join(result.PrimaryMuscles, " and ")
	case len(result.AvoidMuscles) > 0:
		return "lets " + strings.Join(result.AvoidMuscles, " and ") + " recover"
	default:
		return "balanced session across the trainable muscles"
	}
}

// resolvePrimaryMuscles settles the session's primary emphasis. user-selected muscles are an
// explicit request, like a preselected methodology: they win over the LLM output. When the
// model returns nothing usable, the targeting fallback (cycle 021, R4) decides instead:
// this helper returns nil and the caller records the rule applied.
func resolvePrimaryMuscles(userMuscles, llmMuscles []string, coverage map[string]int) []string {
	if len(userMuscles) > 0 {
		return userMuscles
	}
	if len(llmMuscles) > 0 {
		return llmMuscles
	}
	return nil
}

// typeVocabularyOrder is the canonical Type vocabulary order from
// knowledge/features/types.json.
var typeVocabularyOrder = []string{"free_weights", "machines_cables", "bodyweight", "bands", "special"}

// runPickTypeNode executes the pick-type node: for an auto request it
// chooses the one training Type the session trains with, from the
// Types the retrieved work pool can serve. A set Type (user choice
// or derived from text) or an explicit program skips it. With
// exactly one servable Type the pick is deterministic and costs no
// decision call; with none the step skips and leaves the Type empty,
// so the downstream selection fails as it does today. A decision
// error fails the node, and with it the generation: decision nodes
// own no fallback.
func runPickTypeNode(
	ctx context.Context,
	req *TrainingGenerationRequest,
	health pipeline.HealthAssessment,
	history pipeline.HistoryAnalysis,
	constraints pipeline.ConstraintExtraction,
	explicitProgram bool,
	keepIDs map[string]bool,
	tracker *KnowledgeTracker,
) (model.ModelStep, error) {
	if req.Type != "" || explicitProgram {
		return model.NewDMStep(model.DMStep{}), nil
	}

	// per-Type servable counts from the retrieved work pool, in
	// vocabulary order; an exercise with no Type counts for none.
	labels := make(map[string]string, len(req.ValidTypes))
	for _, t := range req.ValidTypes {
		labels[t.ID] = vocabLabel(t.Aliases)
	}
	counts := make(map[string]int, len(typeVocabularyOrder))
	var servable []string
	for _, typ := range typeVocabularyOrder {
		for _, ex := range req.WorkExercises {
			if ex.Type == typ {
				counts[typ]++
			}
		}
		if counts[typ] > 0 {
			servable = append(servable, typ)
			if labels[typ] == "" {
				labels[typ] = typ
			}
		}
	}
	if len(servable) == 0 {
		return model.NewDMStep(model.DMStep{}), nil
	}

	facts := req.Knowledge.FactsFor(pipeline.StepPickType)
	tracker.injectFacts(pipeline.StepPickType, facts)
	var typeContextLines []string
	for _, typ := range servable {
		if ctx, ok := req.Knowledge.TypeContext(typ); ok && !ctx.IsEmpty() {
			typeContextLines = append(typeContextLines, "- "+typ+": "+ctx.Compact())
			tracker.injectContext(pipeline.StepPickType, "type", typ, ctx)
		}
	}
	for _, goal := range req.Goals {
		tracker.injectContext(pipeline.StepPickType, "goal", goal.ID, goal.GetContext())
	}
	state := dmprompt.PickTypeState(
		req.UserPrompt, req.Goals, req.Duration, req.EquipmentIDs,
		servable, counts, req.FavoriteExercises, req.FavoriteEquipmentIDs,
		req.Methodology, health, history, constraints,
		req.Flags, req.Muscles,
		strings.Join(typeContextLines, "\n"), RenderFacts(facts),
	)

	if len(servable) == 1 {
		// a choice question needs at least two options: the only
		// servable Type is picked in code, and the state is still
		// recorded in the trajectory step.
		_, step, err := decide(ctx, req.Conversation.ID(), state, nil)
		if err != nil {
			return step, err
		}
		req.Type = servable[0]
		if ctx, ok := req.Knowledge.TypeContext(servable[0]); ok {
			tracker.useContext(pipeline.StepPickType, "type", servable[0], ctx)
		}
		req.WorkExercises = filterWorkExercisesByTypeKeep(req.WorkExercises, servable[0], keepIDs)
		return step, nil
	}

	options := make(map[string]string, len(servable))
	for _, typ := range servable {
		option := labels[typ]
		if ctx, ok := req.Knowledge.TypeContext(typ); ok && !ctx.IsEmpty() {
			option += " Context: " + ctx.Compact()
		}
		options[typ] = option
	}
	pickCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	questions := []dm.Question{{
		ID:           "type",
		Kind:         dm.KindChoice,
		Instructions: dmprompt.PickTypeInstructions(),
		Options:      options,
	}}
	// the why-question rides the same call and the same state as
	// the choice: its options are the factors present in the
	// pick-type state. With fewer than two factors present there
	// is nothing to choose between, and the choice itself is the
	// trail's code fact.
	if whyOptions := pickTypeWhyOptions(req, health); len(whyOptions) >= 2 {
		questions = append(questions, dm.Question{
			ID:           "type:why",
			Kind:         dm.KindChoice,
			Instructions: dmprompt.PickTypeWhyInstructions(),
			Options:      whyOptions,
		})
	}
	answers, step, err := decide(pickCtx, req.Conversation.ID(), state, questions)
	if err != nil {
		return step, err
	}
	chosen := answers["type"].Choice
	if _, ok := options[chosen]; !ok {
		return step, fmt.Errorf("pick-type decision returned unknown type %q", chosen)
	}
	req.Type = chosen
	if ctx, ok := req.Knowledge.TypeContext(chosen); ok {
		tracker.useContext(pipeline.StepPickType, "type", chosen, ctx)
	}
	req.WorkExercises = filterWorkExercisesByTypeKeep(req.WorkExercises, chosen, keepIDs)
	return step, nil
}

// pickTypeWhyOptions builds the pick-type why-question options from
// the factors present in the pick-type state. Each description names
// the state text behind the factor.
func pickTypeWhyOptions(req *TrainingGenerationRequest, health pipeline.HealthAssessment) map[string]string {
	options := make(map[string]string)
	if len(req.Goals) > 0 {
		ids := make([]string, 0, len(req.Goals))
		for _, g := range req.Goals {
			ids = append(ids, g.ID)
		}
		options["goal"] = strings.Join(ids, ", ")
	}
	if len(req.EquipmentIDs) > 0 {
		options["equipment"] = strings.Join(req.EquipmentIDs, ", ")
	}
	if req.Duration > 0 {
		options["duration"] = fmt.Sprintf("%d minutes", req.Duration)
	}
	if len(req.FavoriteExercises) > 0 || len(req.FavoriteEquipmentIDs) > 0 {
		var names []string
		for _, ex := range req.FavoriteExercises {
			names = append(names, ex.Name)
		}
		names = append(names, req.FavoriteEquipmentIDs...)
		options["favorites"] = strings.Join(names, ", ")
	}
	if health.Rationale != "" {
		options["recovery"] = health.Rationale
	}
	if req.Methodology != nil {
		name := req.Methodology.Name
		if name == "" {
			name = req.Methodology.ID
		}
		options["methodology"] = name
	}
	return options
}

// recoveryWhyDetail renders the recovery status for a why option
// description: the health rationale when the node computed one, the
// modifiers otherwise.
func recoveryWhyDetail(health pipeline.HealthAssessment) string {
	if health.Rationale != "" {
		return health.Rationale
	}
	return fmt.Sprintf("volume at %.0f%%, intensity at %.0f%%", health.VolumeModifier*100, health.IntensityModifier*100)
}

// filterWorkExercisesByType keeps only the work exercises of the
// given Type. Warmup and cooldown pools are untouched: the Type
// filter applies to work only, as in retrieval.
func filterWorkExercisesByType(pool []model.Exercise, typ string) []model.Exercise {
	return filterWorkExercisesByTypeKeep(pool, typ, nil)
}

// filterWorkExercisesByTypeKeep is the Type pool filter with the
// soft-pin exemption (cycle 022, R4): an explicit element survives
// the filter whatever Type the session picked.
func filterWorkExercisesByTypeKeep(pool []model.Exercise, typ string, keepIDs map[string]bool) []model.Exercise {
	filtered := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if ex.Type == typ || keepIDs[ex.ID] {
			filtered = append(filtered, ex)
		}
	}
	return filtered
}

// exerciseCountBand derives the work-exercise selection range from the methodology's
// per-hour density and the session duration, replacing the old hardcoded duration ladder.
// enforces a hard floor of 3 so short sessions of any methodology stay non-degenerate,
// and guarantees max >= min.
func exerciseCountBand(methodology *model.Methodology, durationMinutes int) (int, int) {
	const floor = 3
	density := methodology.GetExercisesPerHour()
	hours := float64(durationMinutes) / 60.0

	// round to nearest rather than truncate — a 30m session shouldn't lose an exercise to floor()
	minCount := max(int(float64(density.Min)*hours+0.5), floor)
	maxCount := max(int(float64(density.Max)*hours+0.5), minCount)
	return minCount, maxCount
}

// loadRepeatGuide computes the repeat target the load node
// should aim at: the work budget (requested minutes minus the
// warmup and cooldown allowance) divided by the declared cost
// of one repeat of the selected work exercises, clamped to
// the repeat range the methodology declares in knowledge
// (cycle 036). Sets for straight sets and antagonist pairs,
// rounds for rounds: the shape and its numbers are canonical
// data, this is extraction arithmetic only. Before the guide
// the load prompt told the model the duration was adjusted
// server-side, and it emitted a standard 3-round circuit at
// any duration (repeats 2-5, never 1, in 25/25 quantified
// runs; median overshoot +36-84%).
//
// Calibration from those 25 runs (16/12/2026, 15/20/25 min,
// synthetic pool and real catalog): warmup+cooldown cost a
// median 420 s (range 240-570 s). The estimate rounds down
// unless it clears the next integer by 0.6: the server scaler
// can double repeats but the observed failure is overshoot,
// so the guide errs low.
//
// No guidance (0) for explicit programs (the source schema is
// the spec), when the methodology declares no repeat range
// or no seconds-per-repeat estimate, and when the inputs
// cannot support an estimate.
func loadRepeatGuide(methodology *model.Methodology, durationMinutes, workExercises int, explicitProgram bool) int {
	if explicitProgram || methodology == nil {
		return 0
	}
	return loadRepeatGuideWork(methodology.GetWork(), durationMinutes, workExercises)
}

// loadRepeatGuideWork is the guide over one work record: the
// load node hands it the effective record (cycle 071), so
// the guide clamps to the effective repeats maximum a small
// selected pool widened, never the declared one.
func loadRepeatGuideWork(work model.MethodologyWork, durationMinutes, workExercises int) int {
	if durationMinutes <= 0 || workExercises <= 0 {
		return 0
	}
	if work.Repeats.Max <= 0 || work.SecondsPerRepeat <= 0 {
		return 0
	}
	const warmupCooldownAllowanceSecs = 420 // median warmup+cooldown, 25 quantified runs
	workBudget := durationMinutes*60 - warmupCooldownAllowanceSecs
	estimate := float64(workBudget)/float64(workExercises*work.SecondsPerRepeat) + 0.4
	repeats := int(estimate)
	if repeats < work.Repeats.Min {
		repeats = work.Repeats.Min
	}
	if repeats > work.Repeats.Max {
		repeats = work.Repeats.Max
	}
	return repeats
}

// runExercisesNode executes the exercise selection node.
func runExercisesNode(
	ctx context.Context,
	conversation *GenerationConversation,
	strategy pipeline.Strategy,
	targeting pipeline.MuscleTargeting,
	constraints pipeline.ConstraintExtraction,
	history pipeline.HistoryAnalysis,
	workExercises, warmupExercises, cooldownExercises []model.Exercise,
	favoriteExercises []model.Exercise,
	recentExerciseIDs []string,
	facts []model.Fact,
	knowledgeNote string,
	tracker *KnowledgeTracker,
	methodology *model.Methodology,
	skipWarmupCooldown bool,
	duration int,
	explicitProgram bool,
	exerciseType string,
	flags []string,
	derivedSummary string,
	retryFeedback string,
	reservationPlan []pipeline.ReservationRecord,
	slotCount int,
	workCount int,
	softThreshold int,
	elementNote string,
	restMuscles map[string]bool,
	deprioritized map[string]bool,
) (pipeline.ExerciseSelection, model.ModelStep, error) {
	// the priced-slot budget is the selection count (cycle 021,
	// R1): the density band is only the sanity floor inside the
	// budget, not a second budget. Without a budget (no duration)
	// the band still governs.
	minExercises, maxExercises := exerciseCountBand(methodology, duration)
	// the prompt count is work exercises only (cycle 056): an
	// opener pin rides outside the priced budget, so counting it
	// in the band made selection add one work exercise past the
	// budget and break the declared block shape. slotCount stays
	// the total selection cap the reservation and coverage
	// repairs below enforce.
	if workCount > 0 && !explicitProgram {
		minExercises, maxExercises = workCount, workCount
	}
	p := model.LLMPrompt{
		System: prompt.NodeExercisesSystem(skipWarmupCooldown, minExercises, maxExercises, explicitProgram, derivedSummary, exerciseType, flags),
		User: prompt.NodeExercisesUser(
			strategy.Methodology,
			targeting.PrimaryMuscles, targeting.SecondaryMuscles, targeting.AvoidMuscles,
			constraints.ContraindicatedPatterns, history.AvoidExercises,
			workExercises, warmupExercises, cooldownExercises,
			favoriteExercises, recentExerciseIDs, RenderFacts(facts), knowledgeNote,
			skipWarmupCooldown,
		),
	}
	if len(reservationPlan) > 0 {
		var booked []string
		for _, slot := range reservationPlan {
			if slot.Muscle != "" {
				entry := slot.Muscle + " (" + slot.Reason + ")"
				if slot.Extra {
					entry += " — extra slot: a second distinct primary exercise for " + slot.Muscle
				}
				booked = append(booked, entry)
			}
		}
		if len(booked) > 0 {
			p.User += "\nReserved coverage slots, in priority order: " +
				strings.Join(booked, ", ") +
				". Cover each reserved muscle with a primary work exercise.\n"
		}
	}
	// the note reads the effective shape over the filtered
	// pool handed to the node (cycle 071), the same helper
	// the harness prompt reads; an explicit program renders
	// nothing, as before.
	p.User += blockShapeSelectionNote(methodology, explicitProgram,
		distinctPoolSize(workExercises),
		feasibleBlockSize(workExercises, len(constraints.ContraindicatedPatterns) > 0, nil))
	p.User += elementNote
	p.User += retryFeedbackNote(retryFeedback)

	// the hard one: satisfy family coverage, muscles, equipment and avoid-lists at once
	step, err := getLLM(StageReasoning, "").query(p,
		queryOpts{ctx: ctx, conversation: conversation, temperature: 0.5, maxTokens: 4000, topP: 0.9, effort: effortLow, timeout: 90 * time.Second})
	if err != nil {
		return pipeline.ExerciseSelection{}, model.NewLLMStep(step), err
	}

	var result pipeline.ExerciseSelection
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &result); err != nil {
		return pipeline.ExerciseSelection{}, model.NewLLMStep(step), fmt.Errorf("exercises unmarshal: %w", err)
	}

	sanitizeSelection(&result)
	result.FactIDs = tracker.citeFacts(pipeline.StepSelectExercises, facts, result.FactIDs)
	if skipWarmupCooldown {
		// the node occasionally emits warmup/cooldown phases anyway; the
		// request asked for work only, so drop them here instead of burning
		// tokens on phases the load node discards.
		workOnly := result.Exercises[:0]
		for _, ex := range result.Exercises {
			if ex.Phase == "work" {
				workOnly = append(workOnly, ex)
			} else {
				log.Debug().Str("exercise", ex.ExerciseID).Str("phase", ex.Phase).Msg("exercises node: dropped non-work phase on skip")
			}
		}
		result.Exercises = workOnly
	}

	// deterministic cleanup (cycle 021, R6): invented and duplicated
	// selections go before anything builds on them, recorded in the
	// selection itself.
	var cleanupNotes []string
	result, cleanupNotes = cleanupSelection(result, workExercises, warmupExercises, cooldownExercises)
	result.Cleanup = cleanupNotes

	// coverage reservation (cycle 021, R2/R9): the booked slots are
	// filled deterministically — appended while the slot budget has
	// room, swapped in at the cap, reported unfilled when neither
	// works. The guarantee runs here, before the step is built, so
	// the persisted step shows the selection actually produced.
	if !explicitProgram && len(reservationPlan) > 0 {
		var records []pipeline.ReservationRecord
		result, records, _ = applyReservation(result, reservationPlan,
			workExercises, recentExerciseIDs, history.AvoidExercises,
			constraints.ContraindicatedPatterns, slotCount, softThreshold, restMuscles, deprioritized)
		result.Reservations = records
	}

	// deterministic primary guarantee: a Jev primary with no primary
	// exercise in the selection must not leave this node — the
	// trajectories assert on this step's output (M1), and no
	// post-selection mechanism can repair a step already persisted.
	// The compensation runs here, before the step is built, so the
	// persisted step shows the selection the node actually produced,
	// injected exercises marked as deterministic in their rationale.
	// The post-node targeted injection sees the muscle covered and
	// stays out, so nothing is injected twice.
	workByID := make(map[string]model.Exercise, len(workExercises))
	for _, ex := range workExercises {
		workByID[ex.ID] = ex
	}
	result, _ = ensureJevPrimaryCoverage(result, targeting.Scores,
		workExercises, recentExerciseIDs, explicitProgram,
		constraints.ContraindicatedPatterns, history.AvoidExercises,
		max(maxExercises, slotCount), emphasisProtectedIDs(result, result.Reservations, workByID), deprioritized, restMuscles)
	// the step output is the deterministic final selection, records
	// included, not the model's raw answer.
	if out, err := json.Marshal(result); err == nil {
		step.Output = string(out)
	} else {
		log.Warn().Err(err).Msg("exercises node: cannot re-marshal compensated selection into step output")
	}
	return result, model.NewLLMStep(step), nil
}

// sanitizeSelection strips annotations the LLM may have echoed into exercise IDs,
// in both the selected and the excluded lists.
func sanitizeSelection(selection *pipeline.ExerciseSelection) {
	for i := range selection.Exercises {
		selection.Exercises[i].ExerciseID = stripExerciseTags(selection.Exercises[i].ExerciseID)
	}
	for i := range selection.Excluded {
		selection.Excluded[i].ExerciseID = stripExerciseTags(selection.Excluded[i].ExerciseID)
	}
}

// normalizeBlockActivityOrder aligns every work block's activity order to the
// work-phase exercise order of the selection node. the load node occasionally
// rotates exercises between rounds of an explicit program, so blocks are
// reordered deterministically to the program's own order instead of the
// rotated one; activities unknown to the selection keep their relative order
// at the end.
func normalizeBlockActivityOrder(load *pipeline.LoadProgramming, selection pipeline.ExerciseSelection) {
	if load == nil {
		return
	}
	var order []string
	for _, ex := range selection.Exercises {
		if ex.Phase == "work" {
			order = append(order, ex.ExerciseID)
		}
	}
	if len(order) == 0 {
		return
	}
	rank := make(map[string]int, len(order))
	for i, id := range order {
		if _, ok := rank[id]; !ok {
			rank[id] = i
		}
	}
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			acts := load.Routines[i].Blocks[j].Activities
			sorted := make([]pipeline.ProgrammedActivity, len(acts))
			copy(sorted, acts)
			sort.SliceStable(sorted, func(a, b int) bool {
				ra, oka := rank[sorted[a].ExerciseID]
				rb, okb := rank[sorted[b].ExerciseID]
				if oka && okb {
					return ra < rb
				}
				return oka && !okb
			})
			load.Routines[i].Blocks[j].Activities = sorted
		}
	}
}

// requestedMovementNames returns the names of the session's work
// exercises the user literally requested — derived program movements or
// pinned exercises — in selection order.
func requestedMovementNames(selection pipeline.ExerciseSelection, req TrainingGenerationRequest, byID map[string]model.Exercise) []string {
	wanted := make(map[string]bool)
	if req.Derived != nil {
		for _, name := range req.Derived.Movements {
			wanted[util.NormalizeIDText(name)] = true
		}
	}
	for _, pin := range req.PinnedExercises {
		wanted[util.NormalizeIDText(pin.Name)] = true
	}
	var names []string
	seen := make(map[string]bool)
	for _, sel := range selection.Exercises {
		if sel.Phase != "work" {
			continue
		}
		ex, ok := byID[sel.ExerciseID]
		if !ok || !wanted[util.NormalizeIDText(ex.Name)] || seen[ex.Name] {
			continue
		}
		seen[ex.Name] = true
		names = append(names, ex.Name)
	}
	return names
}

// userConditionsText renders the profiles' declared injuries, limitations
// and conditions as one line, the way the copy cautions quote them.
func userConditionsText(profiles []model.Profile) string {
	var parts []string
	for _, p := range profiles {
		for _, injury := range p.Injuries() {
			if injury.Year > 0 {
				parts = append(parts, fmt.Sprintf("%s (%d)", injury.Description, injury.Year))
			} else {
				parts = append(parts, injury.Description)
			}
		}
		parts = append(parts, p.Limitations()...)
		parts = append(parts, p.Conditions()...)
	}
	return strings.Join(parts, ", ")
}

// enforceExplicitPins restores pinned explicit-program movements the selection
// node swapped for pool neighbors: a pin is mandatory, so a missing pin takes
// back the first non-pin work slot (or is appended when the selection holds
// pins only). the only exception is a grounded contraindication — a matching
// contraindicated pattern or avoid-list entry — where the LLM's substitution
// stands untouched. Callers pass no patterns for explicit programs: a
// literally requested program is never reshaped by contraindications.
func enforceExplicitPins(
	selection *pipeline.ExerciseSelection,
	pins []model.Exercise,
	contraindicatedPatterns []string,
	avoidExercises []string,
) {
	if len(pins) == 0 || selection == nil {
		return
	}
	avoid := make(map[string]bool, len(avoidExercises))
	for _, id := range avoidExercises {
		avoid[id] = true
	}
	pinIDs := make(map[string]bool, len(pins))
	selected := make(map[string]bool, len(selection.Exercises))
	for _, ex := range selection.Exercises {
		selected[ex.ExerciseID] = true
	}
	for _, pin := range pins {
		pinIDs[pin.ID] = true
	}
	for _, pin := range pins {
		if selected[pin.ID] {
			continue
		}
		if avoid[pin.ID] || matchesContraindicatedPattern(pin, contraindicatedPatterns) {
			log.Debug().Str("exercise", pin.ID).
				Msg("explicit pin left substituted: grounded contraindication")
			continue
		}
		restored := false
		for i := range selection.Exercises {
			if selection.Exercises[i].Phase != "work" || pinIDs[selection.Exercises[i].ExerciseID] {
				continue
			}
			log.Info().Str("pin", pin.ID).Str("replaced", selection.Exercises[i].ExerciseID).
				Msg("explicit pin enforced over selection swap")
			selection.Exercises[i].ExerciseID = pin.ID
			selection.Exercises[i].Rationale = "pinned by the requested program"
			restored = true
			break
		}
		if !restored {
			selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{
				ExerciseID: pin.ID,
				Rationale:  "pinned by the requested program",
				Phase:      "work",
			})
		}
		selected[pin.ID] = true
	}
	// a restored pin is selected by definition; drop its exclusion entry so
	// downstream context never sees it as both chosen and left out.
	if len(selection.Excluded) > 0 {
		kept := selection.Excluded[:0]
		for _, e := range selection.Excluded {
			if pinIDs[e.ExerciseID] && selected[e.ExerciseID] {
				log.Debug().Str("exercise", e.ExerciseID).
					Msg("explicit pin exclusion dropped after restore")
				continue
			}
			kept = append(kept, e)
		}
		selection.Excluded = kept
	}
}

// enforceExplicitPinLoad guarantees the explicit program's pins
// in the programmed load (cycle 067), the same semantics the
// soft pins have in enforceSoftPinLoad: a pin absent from the
// work program is re-added through the guarded survival append
// (cycle 050), so a loadable pin carries its load target weight
// and repetitions, and a pin that cannot be restored with a
// valid dose is refused and recorded, never appended weightless.
// The avoid-list is the only grounded exception, as in the
// selection: its refusal records the exception the gate reads.
// The dose repeats come from the requested schema when the
// prompt constraints declare a sets or rounds cap, else from
// the methodology's declared repeat range minimum, else the
// soft-pin default of two. A duration pin is one continuous
// bout. The opener pin is restored like every other pin; it
// does not take the soft opener's placeOpener position.
func enforceExplicitPinLoad(
	load *pipeline.LoadProgramming,
	pins []model.Exercise,
	constraints pipeline.PromptConstraints,
	methodologyRepeats model.CountRange,
	guard survivalGuard,
) ([]pipeline.ConflictRecord, []pipeline.SurvivalRecord) {
	if load == nil || len(pins) == 0 {
		return nil, nil
	}
	var records []pipeline.ConflictRecord
	var survivals []pipeline.SurvivalRecord
	for _, pin := range pins {
		if loadHasExercise(load, pin.ID) {
			continue
		}
		repeats := 2
		if methodologyRepeats.Min > 0 {
			repeats = methodologyRepeats.Min
		}
		if cap := constraints.RepeatsCap(); cap > 0 {
			repeats = cap
		}
		mode := pin.Mode
		if mode == "duration" {
			repeats = 1
		}
		var survival pipeline.SurvivalRecord
		*load, survival = appendSurvivalBlock(*load, "", pin, mode, repeats, guard)
		if survival.Kind == "appended" {
			if cap := constraints.Cap("reps"); cap > 0 {
				clampSurvivalReps(load, pin.ID, cap)
			}
		}
		survivals = append(survivals, survival)
		record := pipeline.ConflictRecord{
			Element: pin.Name, Kind: "exercise", Source: "request",
			Rank: 3, Opponent: "load", ExerciseID: pin.ID,
		}
		if survival.Kind != "appended" {
			record.Winner = "load"
			record.Reason = "the explicit program pin could not be restored with a valid dose: " + survival.Note
		} else {
			record.Winner = "prompt"
			record.Reason = "the load dropped the explicit program pin; the requested program wins"
		}
		records = append(records, record)
	}
	return records, survivals
}

// clampSurvivalReps caps the restored pin's repetitions at the
// maximum the requested schema declares, when it declares one.
func clampSurvivalReps(load *pipeline.LoadProgramming, exerciseID string, cap int) {
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			for k := range load.Routines[i].Blocks[j].Activities {
				activity := &load.Routines[i].Blocks[j].Activities[k]
				if activity.ExerciseID == exerciseID && activity.Reps > cap {
					activity.Reps = cap
				}
			}
		}
	}
}

// filterContraindicatedExercises deterministically drops any selected
// exercise in any phase (warmup, work, cooldown) that is on the history
// avoid-list or whose pool exercise matches a contraindicated pattern. It
// is the safety net behind the selection prompt: the LLM may still leak a
// mobility exercise past an "overhead" constraint, so the drop happens here
// regardless of phase. Unknown exercise IDs are matched by ID text alone.
func filterContraindicatedExercises(
	selection pipeline.ExerciseSelection,
	contraindicatedPatterns []string,
	avoidExercises []string,
	pools ...[]model.Exercise,
) pipeline.ExerciseSelection {
	return filterContraindicatedExercisesKeep(selection, contraindicatedPatterns, avoidExercises, nil, pools...)
}

// filterContraindicatedExercisesKeep is the contraindication filter
// with the soft-pin exemption (cycle 022, R4): the filter yields to
// an explicit element, and the yield is recorded as a conflict.
func filterContraindicatedExercisesKeep(
	selection pipeline.ExerciseSelection,
	contraindicatedPatterns []string,
	avoidExercises []string,
	keepIDs map[string]bool,
	pools ...[]model.Exercise,
) pipeline.ExerciseSelection {
	if len(contraindicatedPatterns) == 0 && len(avoidExercises) == 0 {
		return selection
	}
	byID := make(map[string]model.Exercise)
	for _, pool := range pools {
		for _, ex := range pool {
			byID[ex.ID] = ex
		}
	}
	avoid := make(map[string]bool, len(avoidExercises))
	for _, id := range avoidExercises {
		avoid[id] = true
	}
	kept := selection.Exercises[:0]
	for _, sel := range selection.Exercises {
		if keepIDs[sel.ExerciseID] {
			kept = append(kept, sel)
			continue
		}
		if avoid[sel.ExerciseID] {
			log.Debug().Str("exercise", sel.ExerciseID).Str("phase", sel.Phase).
				Msg("exercises node: dropped avoid-listed exercise")
			continue
		}
		ex, ok := byID[sel.ExerciseID]
		if !ok {
			ex = model.Exercise{ID: sel.ExerciseID, Name: sel.ExerciseID}
		}
		if matchesContraindicatedPattern(ex, contraindicatedPatterns) {
			log.Debug().Str("exercise", sel.ExerciseID).Str("phase", sel.Phase).
				Msg("exercises node: dropped contraindicated exercise")
			continue
		}
		kept = append(kept, sel)
	}
	selection.Exercises = kept
	return selection
}

// filterContraindicatedActivities deterministically drops any programmed
// activity in any routine whose exercise is on the history avoid-list or
// matches a contraindicated pattern. It is the last safety net before the
// training is assembled: the selection filter guards the selection, this
// one guards the load node output, so an exercise that reaches the program
// through any later stage is checked again before it is persisted and
// before the copy node describes the session. Unknown exercise IDs are
// matched by ID text alone.
func filterContraindicatedActivities(
	load pipeline.LoadProgramming,
	contraindicatedPatterns []string,
	avoidExercises []string,
	pools ...[]model.Exercise,
) pipeline.LoadProgramming {
	return filterContraindicatedActivitiesKeep(load, contraindicatedPatterns, avoidExercises, nil, pools...)
}

// filterContraindicatedActivitiesKeep is the load filter with the
// soft-pin exemption (cycle 022, R4).
func filterContraindicatedActivitiesKeep(
	load pipeline.LoadProgramming,
	contraindicatedPatterns []string,
	avoidExercises []string,
	keepIDs map[string]bool,
	pools ...[]model.Exercise,
) pipeline.LoadProgramming {
	if len(contraindicatedPatterns) == 0 && len(avoidExercises) == 0 {
		return load
	}
	byID := make(map[string]model.Exercise)
	for _, pool := range pools {
		for _, ex := range pool {
			byID[ex.ID] = ex
		}
	}
	avoid := make(map[string]bool, len(avoidExercises))
	for _, id := range avoidExercises {
		avoid[id] = true
	}
	for i := range load.Routines {
		for j := range load.Routines[i].Blocks {
			acts := load.Routines[i].Blocks[j].Activities
			kept := acts[:0]
			for _, act := range acts {
				if keepIDs[act.ExerciseID] {
					kept = append(kept, act)
					continue
				}
				if avoid[act.ExerciseID] {
					log.Info().Str("exercise", act.ExerciseID).
						Msg("program node: dropped avoid-listed activity")
					continue
				}
				ex, ok := byID[act.ExerciseID]
				if !ok {
					ex = model.Exercise{ID: act.ExerciseID, Name: act.ExerciseID}
				}
				if matchesContraindicatedPattern(ex, contraindicatedPatterns) {
					log.Info().Str("exercise", act.ExerciseID).
						Msg("program node: dropped contraindicated activity")
					continue
				}
				kept = append(kept, act)
			}
			load.Routines[i].Blocks[j].Activities = kept
		}
	}
	return load
}

// matchesContraindicatedPattern reports whether a free-text contraindicated
// pattern (e.g. "overhead press") covers the exercise, by substring or
// token-subset match against its normalized ID, name and knowledge-base
// pattern tags. A pattern carrying the "overhead" token also covers hang
// exercises (overhead traction under the same shoulder contraindication,
// e.g. active-hang).
func matchesContraindicatedPattern(ex model.Exercise, patterns []string) bool {
	keys := []string{util.NormalizeIDText(ex.ID), util.NormalizeIDText(ex.Name)}
	for _, tag := range ex.Patterns {
		keys = append(keys, util.NormalizeIDText(tag))
	}
	normID := util.NormalizeIDText(ex.ID)
	for _, pattern := range patterns {
		norm := util.NormalizeIDText(pattern)
		if norm == "" {
			continue
		}
		patternTokens := strings.Split(norm, "-")
		for _, token := range patternTokens {
			if token == "overhead" && strings.Contains(normID, "hang") {
				return true
			}
		}
		for _, key := range keys {
			if strings.Contains(key, norm) || isTokenSubset(patternTokens, strings.Split(key, "-")) {
				return true
			}
		}
	}
	return false
}

// isTokenSubset reports whether every token of needle appears in haystack.
// Tokens match when equal or when one is a prefix of the other, so the
// pattern token "pressing" covers the exercise token "press" (and "hang"
// covers "hanging"). Tokens shorter than four characters match only when
// equal, so short tokens do not over-match.
func isTokenSubset(needle, haystack []string) bool {
	for _, t := range needle {
		found := false
		for _, h := range haystack {
			if tokenMatches(t, h) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// tokenMatches reports whether two normalized tokens are the same token or
// one is a prefix of the other. The prefix rule needs at least four
// characters on both sides.
func tokenMatches(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// load token budgets: compact sessions on the left, an explicit program's full
// scheme expansion on the right
const (
	loadMaxTokens                = 6000
	loadMaxTokensExplicitProgram = 12000
)

// runLoadNode executes the load programming node.
func runLoadNode(
	ctx context.Context,
	conversation *GenerationConversation,
	strategy pipeline.Strategy,
	exercises pipeline.ExerciseSelection,
	history pipeline.HistoryAnalysis,
	targets []pipeline.LoadTarget,
	health pipeline.HealthAssessment,
	exerciseModes map[string]string,
	weightedExercises map[string]bool,
	exerciseDifficulty map[string]int,
	methodology *model.Methodology,
	modifiers []model.Modifier,
	modifierVariants map[string][]float64,
	facts []model.Fact,
	knowledgeNote string,
	tracker *KnowledgeTracker,
	equipmentIDs, favoriteEquipmentIDs []string,
	skipWarmupCooldown bool,
	duration int,
	explicitProgram bool,
	requestedProgram string,
	retryFeedback string,
	elementNote string,
	constraints pipeline.PromptConstraints,
) (pipeline.LoadProgramming, model.ModelStep, error) {
	// the load-side duration guide: the server scaler only moves
	// repeats within [1, 2x] of what the model emits, so the model
	// must start near the target instead of emitting a standard
	// 3-round circuit at any duration (see loadRepeatGuide).
	workExercises := 0
	for _, ex := range exercises.Exercises {
		if ex.Phase == "work" {
			workExercises++
		}
	}
	// the load node extracts the effective shape over the
	// selected work count (cycle 071), the same helper the
	// harness reads, and the repeat guide clamps to the
	// effective maximum. An explicit program stays literal:
	// no guide, no shape.
	var activitiesPerBlock, blockRepeats model.CountRange
	targetRounds := 0
	if methodology != nil && !explicitProgram {
		work, _ := effectiveBlockShape(methodology.GetWork(), workExercises)
		activitiesPerBlock, blockRepeats = work.ActivitiesPerBlock, work.Repeats
		blockRepeats, _ = intersectRepeatsRange(blockRepeats, constraints)
		targetRounds = loadRepeatGuideWork(work, duration, workExercises)
	}
	if cap := constraints.RepeatsCap(); cap > 0 && targetRounds > cap {
		targetRounds = cap
	}
	p := model.LLMPrompt{
		System: prompt.NodeLoadSystem(methodology, len(modifiers) > 0, len(modifierVariants) > 0, explicitProgram),
		User: prompt.NodeLoadUser(
			exercises.Exercises, exerciseModes, weightedExercises, exerciseDifficulty,
			targets,
			strategy.VolumeTarget, strategy.IntensityTarget,
			modifiers, modifierVariants, RenderFacts(facts), knowledgeNote,
			equipmentIDs, favoriteEquipmentIDs,
			skipWarmupCooldown, duration, explicitProgram, requestedProgram, targetRounds,
			activitiesPerBlock, blockRepeats,
		),
	}
	p.User += elementNote
	p.User += retryFeedbackNote(retryFeedback)

	// sets/reps/load per exercise under methodology rules — arithmetic, and wrong answers show.
	// a verbatim ladder/pyramid serializes to one block per rung, so an explicit
	// scheme gets the room of ~19 blocks instead of the compact default
	maxTokens := loadMaxTokens
	if explicitProgram {
		maxTokens = loadMaxTokensExplicitProgram
	}
	step, err := getLLM(StageReasoning, "").query(p,
		queryOpts{ctx: ctx, conversation: conversation, temperature: 0.2, maxTokens: maxTokens, effort: effortMedium, timeout: 90 * time.Second})
	if err != nil {
		return pipeline.LoadProgramming{}, model.NewLLMStep(step), err
	}

	var result pipeline.LoadProgramming
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &result); err != nil {
		return pipeline.LoadProgramming{}, model.NewLLMStep(step), fmt.Errorf("load unmarshal: %w", err)
	}
	// the priced targets ride the recorded step (cycle 054):
	// code overwrites whatever the model echoed, so the gate
	// reads the extraction record, not a model claim.
	result.LoadTargets = targets
	cited := result.FactIDs
	for _, idx := range result.FactIndices {
		if idx >= 0 && idx < len(facts) {
			cited = append(cited, facts[idx].Slug)
		} else {
			cited = append(cited, fmt.Sprintf("index:%d", idx))
		}
	}
	result.FactIDs = tracker.citeFacts(pipeline.StepProgramLoad, facts, cited)
	result.FactIndices = nil
	if out, err := json.Marshal(result); err == nil {
		step.Output = string(out)
	}
	return result, model.NewLLMStep(step), nil
}

// progressionsForSelected keeps only the progression signals whose exercise is part of the
// current session, so the copy never narrates rep/weight changes on exercises not present.
func progressionsForSelected(progressions []pipeline.ProgressionSignal, selectedExercises []pipeline.SelectedExercise) []pipeline.ProgressionSignal {
	selected := make(map[string]bool, len(selectedExercises))
	for _, ex := range selectedExercises {
		selected[ex.ExerciseID] = true
	}
	var kept []pipeline.ProgressionSignal
	for _, p := range progressions {
		if selected[p.ExerciseID] {
			kept = append(kept, p)
		}
	}
	return kept
}

// runCreativeNode executes the creative copy (title + description) node.
// each pipeline node result embeds Summarizable, so the creative copy can read
// the one-liner summary from every step and weave them into a single description.
func runCreativeNode(
	ctx context.Context,
	conversation *GenerationConversation,
	language string,
	strategy pipeline.Strategy,
	targeting pipeline.MuscleTargeting,
	exercises pipeline.ExerciseSelection,
	history pipeline.HistoryAnalysis,
	constraints pipeline.ConstraintExtraction,
	loadResult pipeline.LoadProgramming,
	health pipeline.HealthAssessment,
	derivedSummary string,
	uncoveredMuscles []string,
	cautionMovements []string,
	conditions string,
	whyTrail []pipeline.DecisionReason,
	retryFeedback string,
	usedKnowledge string,
	readinessApplied bool,
	programFacts string,
) (pipeline.CreativeCopy, model.ModelStep, error) {
	// the copy-facing health assessment (cycle 025, Q-008): the
	// recovery claim is anchored to the scaling that actually
	// applied. Modifiers that changed nothing reach the copy as
	// no adjustment, so it cannot claim a modulation the
	// programme does not show. ExtendWarmup never reaches the
	// copy at all: nothing extends the warmup deterministically,
	// so an extended-warmup claim would always invent it — the
	// validation measured it with the warmup disabled. The
	// scaling percentages reach copy only through the recorded
	// readiness reason, the single source for them.
	copyHealth := health
	copyHealth.ExtendWarmup = false
	// progression claims ground on the applied change only: a
	// signal the load ignored never reaches the copy, so no
	// past-feedback claim narrates a change the program lacks.
	copyHistory := history
	copyHistory.Progressions = appliedProgressions(history.Progressions, loadResult)
	if !readinessApplied {
		copyHealth.VolumeModifier = 1
		copyHealth.IntensityModifier = 1
	} else if copyHealth.VolumeModifier >= 1 &&
		copyHealth.IntensityModifier >= 1 {
		// a readiness acceleration applied (cycle 082): the
		// modifiers carry no brake, so the copy-facing
		// intensity marks the push direction only; the exact
		// percentage reaches copy through the recorded
		// readiness reason, never through this marker.
		copyHealth.VolumeModifier = 1
		copyHealth.IntensityModifier = freshMaxFactor
	}
	p := model.LLMPrompt{
		System: prompt.NodeCreativeSystem(language),
		User: prompt.NodeCreativeUser(
			strategy, targeting, exercises, copyHistory, constraints, loadResult, copyHealth, history.RecentNames, copyFacingDerivedSummary(derivedSummary), uncoveredMuscles, cautionMovements, conditions, copyFacingWhyTrail(whyTrail), usedKnowledge,
		),
	}

	// the copy node reads the retry feedback too (cycle 023): a
	// copy-truth finding names WRITE_COPY as the responsible step,
	// and the fix must reach the node that writes the copy.
	p.User += programFacts
	p.User += retryFeedbackNote(retryFeedback)

	// title + description: deliberation buys nothing here and eats the token budget
	step, err := getLLM(StageReasoning, "").query(p,
		queryOpts{ctx: ctx, conversation: conversation, temperature: 0.8, maxTokens: 1500, topP: 0.9, effort: effortMinimal, timeout: 30 * time.Second})
	if err != nil {
		return pipeline.CreativeCopy{}, model.NewLLMStep(step), err
	}

	var result pipeline.CreativeCopy
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &result); err != nil {
		return pipeline.CreativeCopy{}, model.NewLLMStep(step), fmt.Errorf("creative unmarshal: %w", err)
	}
	return result, model.NewLLMStep(step), nil
}

// assembleTraining converts DAG node outputs into a model.Training.
func assembleTraining(load pipeline.LoadProgramming, creative pipeline.CreativeCopy, strategy pipeline.Strategy) *model.Training {
	training := &model.Training{
		Name:        creative.Name,
		Description: creative.Description,
		Methodology: strategy.Methodology,
		FactIndices: load.FactIndices,
	}

	for _, r := range load.Routines {
		routine := model.Routine{Type: r.Type, Rest: r.Rest}
		for _, b := range r.Blocks {
			block := model.Block{Repeats: b.Repeats, Rest: b.Rest}
			for _, a := range b.Activities {
				block.Activities = append(block.Activities, model.Activity{
					ExerciseID: a.ExerciseID,
					Reps:       a.Reps,
					Duration:   a.Duration,
					WeightKg:   a.WeightKg,
					Rest:       a.Rest,
					Modifiers:  a.Modifiers,
				})
			}
			routine.Blocks = append(routine.Blocks, block)
		}
		training.Routines = append(training.Routines, routine)
	}

	return training
}

// extractJSON finds the first JSON object or array in LLM output.
// handles common cases where the model wraps JSON in markdown code blocks.
func extractJSON(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)

	// strip markdown code fences
	if bytes.HasPrefix(trimmed, []byte("```")) {
		// find end of first line (```json or ```)
		if idx := bytes.IndexByte(trimmed, '\n'); idx >= 0 {
			trimmed = trimmed[idx+1:]
		}
		if idx := bytes.LastIndex(trimmed, []byte("```")); idx >= 0 {
			trimmed = trimmed[:idx]
		}
		trimmed = bytes.TrimSpace(trimmed)
	}

	// find first { or [
	start := bytes.IndexAny(trimmed, "{[")
	if start < 0 {
		return trimmed
	}

	// find matching closing bracket
	opener := trimmed[start]
	closer := byte('}')
	if opener == '[' {
		closer = ']'
	}

	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(trimmed); i++ {
		if escaped {
			escaped = false
			continue
		}
		c := trimmed[i]
		if c == '\\' && inString {
			escaped = true
			continue
		}
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if c == opener {
			depth++
		} else if c == closer {
			depth--
			if depth == 0 {
				return trimmed[start : i+1]
			}
		}
	}

	return trimmed[start:]
}

// exerciseIDPattern extracts a kebab-case exercise ID from LLM output,
// ignoring any annotations the model may have echoed.
var exerciseIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]+[a-z0-9]`)

// stripExerciseTags extracts just the exercise ID from a potentially annotated string.
func stripExerciseTags(id string) string {
	if m := exerciseIDPattern.FindString(strings.TrimSpace(id)); m != "" {
		return m
	}
	return strings.TrimSpace(id)
}
