package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/prompt"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// flow DAG bounds: the pose count the DAG enforces deterministically
// (the service validation gate re-checks them downstream), and the
// hold/rest ranges of the flow design rules.
const (
	minFlowPoses = 4
	maxFlowPoses = 40

	minFlowHoldSeconds = 10
	maxFlowHoldSeconds = 60
	minFlowRestSeconds = 5
	maxFlowRestSeconds = 15
)

// flowDurationTolerance mirrors the service validation gate
// (service/flow.go): a generated flow totals within ±25% of the target.
const flowDurationTolerance = 0.25

// flowSecondsPerPose is the nominal seconds one pose fills (hold plus
// its transition rest), measured on the 018 eval grid: the program node
// emits about 74s per pose at any duration, so the pose count — not the
// hold length — decides whether the total reaches the target. The
// nominal 70s sits slightly below the measured 74s, so the count comes
// out slightly high and an under-duration program, the failure mode of
// the 018 eval, is the rarer miss: the assembly trim handles the
// over-duration side.
const flowSecondsPerPose = 70

// flowTargetPoses returns how many poses a flow of durationMinutes
// needs at the nominal per-pose budget, clamped to the enforced
// 4–40 range. With fewer poses the target is unreachable by
// construction: 18 poses max out at 18×60s holds + 17×15s rests =
// 1335s, below even the low band of a 30-minute target.
func flowTargetPoses(durationMinutes int) int {
	n := (durationMinutes*60 + flowSecondsPerPose - 1) / flowSecondsPerPose
	if n < minFlowPoses {
		return minFlowPoses
	}
	if n > maxFlowPoses {
		return maxFlowPoses
	}
	return n
}

// flowStepOrder is the canonical flow DAG round order used to flatten
// node results into steps: position is assigned compactly across the
// executed nodes only, so the first executed node always sits at
// position zero. It shares the flattening helper with the training DAG
// (orderedStepsIn) but not the order: the flow has no DERIVE_PARAMS,
// PICK_TYPE, PICK_STRATEGY, SELECT_EXERCISES or PROGRAM_LOAD nodes.
var flowStepOrder = []pipeline.GenerationStep{
	pipeline.StepAnalyzeRecovery,
	pipeline.StepReviewHistory,
	pipeline.StepCheckConstraints,
	pipeline.StepTargetMuscles,
	pipeline.StepSelectPoses,
	pipeline.StepProgramFlow,
	pipeline.StepWriteCopy,
	pipeline.StepStructure,
}

// FailedFlowNode names the DAG node a GenFlowDAG error came from, from
// the node prefix the error carries, so the service retry can address
// its CorrectionHint to that node only. Assembly failures map to the
// emit node, whose output they reject; errors without a node prefix
// (context cancellation) map to no node, so the hint goes to the
// nodes that can act on it.
func FailedFlowNode(err error) pipeline.GenerationStep {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "select poses node"):
		return pipeline.StepSelectPoses
	case strings.Contains(msg, "program flow node"):
		return pipeline.StepProgramFlow
	case strings.Contains(msg, "copy node"):
		return pipeline.StepWriteCopy
	case strings.Contains(msg, "assemble flow"):
		return pipeline.StepProgramFlow
	case strings.Contains(msg, "health node"):
		return pipeline.StepAnalyzeRecovery
	case strings.Contains(msg, "history node"):
		return pipeline.StepReviewHistory
	case strings.Contains(msg, "constraints node"):
		return pipeline.StepCheckConstraints
	case strings.Contains(msg, "muscle targeting node"):
		return pipeline.StepTargetMuscles
	default:
		return ""
	}
}

// FlowDAGResume carries the completed node results of a GenFlowDAG
// attempt, so the next attempt resumes instead of restarting
// (FR-006). Selection is the pose selection after the deterministic
// contraindication filter, which re-runs idempotently on resume;
// the copy result is never resumed, since the copy node only runs
// after the program node and its inputs change on any resume that
// reaches it. Steps is the recorded trajectory of the completed
// nodes, the source of truth for which nodes completed.
type FlowDAGResume struct {
	Health      pipeline.HealthAssessment
	History     pipeline.HistoryAnalysis
	Constraints pipeline.ConstraintExtraction
	Targeting   pipeline.MuscleTargeting
	Selection   pipeline.PoseSelection
	Program     flowLLMOutput
	Steps       []model.ModelStep
	Tracker     *KnowledgeTracker
}

// flowResumeFrom is the position in flowStepOrder from which an
// attempt with a resume re-runs: the addressed node and everything
// downstream of it. -1 means no resume: no CorrectionNode (first
// attempt, or a failure with no named node), an unknown node, or a
// nil resume all re-run the whole DAG.
func flowResumeFrom(req FlowGenerationRequest) int {
	if req.Resume == nil || req.CorrectionNode == "" {
		return -1
	}
	for i, step := range flowStepOrder {
		if step == req.CorrectionNode {
			return i
		}
	}
	return -1
}

// flowStepIndex is the position of a node in flowStepOrder, or -1
// when the node is not part of the flow DAG.
func flowStepIndex(step pipeline.GenerationStep) int {
	for i, s := range flowStepOrder {
		if s == step {
			return i
		}
	}
	return -1
}

// GenFlowDAG generates a flow/yoga session using a multi-node DAG in the
// shape of the training DAG: Jev nodes for recovery, history,
// constraints and muscle targeting, then three LLM nodes (pose
// selection, flow programming with the strict FlowSessionSchema, copy)
// and deterministic assembly. onProgress is called after each node
// completes (may be nil). The context carries the caller's
// cancellation: it is checked between layers and threaded into every
// model call, so a cancelled generation abandons its in-flight work
// instead of running to completion.
func GenFlowDAG(ctx context.Context, req FlowGenerationRequest, onProgress DAGProgressFunc) (*model.FlowSession, []model.ModelStep, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	progress := func(step pipeline.GenerationStep) {
		if onProgress != nil {
			onProgress(pipeline.ProgressEvent{Step: step})
		}
	}

	nodes := make(map[pipeline.GenerationStep]model.ModelStep)
	tracker := NewKnowledgeTracker()
	if req.Resume != nil && req.Resume.Tracker != nil {
		tracker = req.Resume.Tracker
	}

	// targeted retry (FR-006): a resume reuses the completed nodes
	// of the previous attempt. A node re-runs when it sits at or
	// after the resume point (the failed node and everything
	// downstream, whose inputs changed) or when it never completed;
	// nodes before the resume point are reused, so Jev nodes and
	// completed LLM nodes never re-execute on an LLM-node failure.
	resume := req.Resume
	resumeFrom := flowResumeFrom(req)
	completed := make(map[pipeline.GenerationStep]bool)
	if resume != nil {
		for _, s := range resume.Steps {
			nodes[pipeline.GenerationStep(s.Step)] = s
			completed[pipeline.GenerationStep(s.Step)] = true
		}
	}
	runNode := func(step pipeline.GenerationStep) bool {
		if resumeFrom < 0 {
			return true
		}
		return flowStepIndex(step) >= resumeFrom || !completed[step]
	}
	// snapshot records the trajectory so far into the resume, so a
	// later attempt resumes from exactly the nodes completed here.
	snapshot := func() {
		if resume != nil {
			resume.Steps = orderedStepsIn(flowStepOrder, nodes)
		}
	}

	// layer 0: parallel fan-out — health, history, constraints are independent
	var (
		healthResult                            pipeline.HealthAssessment
		historyResult                           pipeline.HistoryAnalysis
		constraintResult                        pipeline.ConstraintExtraction
		healthErr, historyErr, constraintErr    error
		healthStep, historyStep, constraintStep model.ModelStep
	)
	if resume != nil {
		healthResult, historyResult, constraintResult = resume.Health, resume.History, resume.Constraints
	}

	var wg sync.WaitGroup

	if runNode(pipeline.StepAnalyzeRecovery) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			healthResult, healthStep, healthErr = runHealthNode(ctx, req.Conversation.ID(), req.HealthSnapshot, req.Knowledge.FactsFor(pipeline.StepAnalyzeRecovery), tracker)
			progress(pipeline.StepAnalyzeRecovery)
		}()
	} else {
		healthStep = nodes[pipeline.StepAnalyzeRecovery]
	}

	if runNode(pipeline.StepReviewHistory) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			historyResult, historyStep, historyErr = runHistoryNode(ctx, req.Conversation.ID(), req.RecentTrainings, req.RecentFeedback, nil, nil, req.RecentHR, req.Knowledge.FactsFor(pipeline.StepReviewHistory), tracker)
			progress(pipeline.StepReviewHistory)
		}()
	} else {
		historyStep = nodes[pipeline.StepReviewHistory]
	}

	if runNode(pipeline.StepCheckConstraints) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			constraintResult, constraintStep, constraintErr = runConstraintsNode(ctx, req.Conversation.ID(), []model.Profile{req.Profile}, req.Knowledge.FactsFor(pipeline.StepCheckConstraints), tracker)
			progress(pipeline.StepCheckConstraints)
		}()
	} else {
		constraintStep = nodes[pipeline.StepCheckConstraints]
	}

	wg.Wait()

	nodes[pipeline.StepAnalyzeRecovery] = healthStep
	nodes[pipeline.StepReviewHistory] = historyStep
	nodes[pipeline.StepCheckConstraints] = constraintStep
	if resume != nil {
		resume.Health, resume.History, resume.Constraints = healthResult, historyResult, constraintResult
	}
	snapshot()

	if healthErr != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("health node: %w", healthErr)
	}
	if historyErr != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("history node: %w", historyErr)
	}
	if constraintErr != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("constraints node: %w", constraintErr)
	}
	if err := ctx.Err(); err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), err
	}

	// muscle targeting: the user-selected muscles keep their deterministic
	// priority (resolvePrimaryMuscles), the Jev scores shape the rest.
	var (
		targetingResult pipeline.MuscleTargeting
		targetingStep   model.ModelStep
		err             error
	)
	runTargeting := runNode(pipeline.StepTargetMuscles)
	if runTargeting {
		tracker.resetNode(pipeline.StepTargetMuscles)
		targetingResult, targetingStep, err = runMuscleTargetingNode(
			ctx, req.Conversation.ID(), req.Muscles, req.Muscles, nil, nil,
			muscleCoverage(req.Exercises),
			constraintResult, healthResult, historyResult, req.UserPrompt, false,
			req.Knowledge, tracker, nil, nil,
		)
	} else {
		targetingResult, targetingStep = resume.Targeting, nodes[pipeline.StepTargetMuscles]
	}
	nodes[pipeline.StepTargetMuscles] = targetingStep
	if resume != nil {
		resume.Targeting = targetingResult
	}
	snapshot()
	if err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("muscle targeting node: %w", err)
	}
	if runTargeting {
		progress(pipeline.StepTargetMuscles)
	}
	if err := ctx.Err(); err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), err
	}

	// pose selection, in flow sequence order
	var (
		selectionResult pipeline.PoseSelection
		selectionStep   model.ModelStep
	)
	runSelection := runNode(pipeline.StepSelectPoses)
	if runSelection {
		tracker.resetNode(pipeline.StepSelectPoses)
		selectionResult, selectionStep, err = runSelectPosesNode(ctx, req, targetingResult, constraintResult, historyResult, tracker)
	} else {
		selectionResult, selectionStep = resume.Selection, nodes[pipeline.StepSelectPoses]
	}
	nodes[pipeline.StepSelectPoses] = selectionStep
	snapshot()
	if err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("select poses node: %w", err)
	}
	if runSelection {
		progress(pipeline.StepSelectPoses)
	}

	// deterministic safety net: the selection LLM can still leak a
	// contraindicated or avoided pose into the flow, so drop any such
	// pose before programming. A selection that collapses below the
	// minimum fails loudly instead of returning an empty or violating flow.
	selectionResult = filterContraindicatedPoses(selectionResult,
		constraintResult.ContraindicatedPatterns, historyResult.AvoidExercises, req.Exercises)
	if len(selectionResult.Poses) < minFlowPoses {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("select poses node: contraindication filter left %d poses, need at least %d", len(selectionResult.Poses), minFlowPoses)
	}
	if len(selectionResult.Poses) > maxFlowPoses {
		log.Info().Int("poses", len(selectionResult.Poses)).Msg("select poses node: truncated selection to the 40-pose maximum")
		selectionResult.Poses = selectionResult.Poses[:maxFlowPoses]
	}
	// the resume keeps the filtered selection: the filter compacts
	// in place, so storing the raw selection would alias a slice the
	// filter rewrites, and the filter is idempotent on resume.
	if resume != nil {
		resume.Selection = selectionResult
	}
	if err := ctx.Err(); err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), err
	}

	// flow programming: durations and rest per pose, plus fact indices.
	// this is the call that emits the final JSON, under the strict schema.
	var (
		programResult flowLLMOutput
		programStep   model.ModelStep
	)
	runProgram := runNode(pipeline.StepProgramFlow)
	if runProgram {
		tracker.resetNode(pipeline.StepProgramFlow)
		programResult, programStep, err = runProgramFlowNode(ctx, req, selectionResult, targetingResult, constraintResult, tracker)
	} else {
		programResult, programStep = resume.Program, nodes[pipeline.StepProgramFlow]
	}
	nodes[pipeline.StepProgramFlow] = programStep
	if resume != nil {
		resume.Program = programResult
	}
	snapshot()
	if err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("program flow node: %w", err)
	}
	if runProgram {
		progress(pipeline.StepProgramFlow)
	}
	if err := ctx.Err(); err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), err
	}

	// creative copy (language-native)
	language := "English"
	if req.Profile.Language != "" {
		language = req.Profile.Language
	}
	var recentNames []string
	for _, training := range req.RecentTrainings {
		recentNames = append(recentNames, training.Name)
	}
	for _, flow := range req.RecentFlows {
		recentNames = append(recentNames, flow.Name)
	}
	// the copy node never resumes: it runs only after the program
	// node, and any resume that reaches it changed the program
	// input, so a stored copy would be stale by construction.
	// the why-trail carries every influencing step's reason to the
	// creative node: it is read out of the recorded trajectory steps,
	// never recomputed.
	// recovery load reduction (cycle 031 bubble-up): pose holds scale
	// deterministically by the recovery volume modifier before
	// copy, saved seconds return as rest where the rest range
	// allows, and the applied line is the only recovery claim the
	// summary may make. Neutral modifiers change nothing.
	var recoveryDetail string
	programResult.Poses, recoveryDetail = scaleFlowRecovery(programResult.Poses, healthResult)
	whyTrail := buildFlowWhyTrail(flowWhyTrailInput{
		profile:        req.Profile,
		muscles:        req.Muscles,
		health:         healthResult,
		healthStep:     nodes[pipeline.StepAnalyzeRecovery],
		healthSnapshot: req.HealthSnapshot,
		history:        historyResult,
		constraints:    constraintResult,
		constraintStep: nodes[pipeline.StepCheckConstraints],
		targetingStep:  nodes[pipeline.StepTargetMuscles],
		recoveryDetail: recoveryDetail,
	})
	copyResult, copyStep, err := runFlowCopyNode(
		ctx, req.Conversation, language, targetingResult, selectionResult, programResult,
		constraintResult, historyResult, healthResult, recentNames,
		req.CorrectionHint, req.CorrectionNode, whyTrail,
		tracker.usedKnowledge().Render(NodeFactCaps[pipeline.StepWriteCopy]),
	)
	nodes[pipeline.StepWriteCopy] = copyStep
	snapshot()
	if err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("copy node: %w", err)
	}
	progress(pipeline.StepWriteCopy)

	// assemble the session from program + copy; the assembly re-applies
	// the contraindication filter and the duration trim, so a pose the
	// program node reintroduced past the selection filter never persists.
	session, err := assembleFlow(programResult, copyResult,
		constraintResult.ContraindicatedPatterns, historyResult.AvoidExercises,
		req.Exercises, req.Duration, recoveryDetail != "")
	if err != nil {
		return nil, orderedStepsIn(flowStepOrder, nodes), fmt.Errorf("assemble flow: %w", err)
	}

	// structure is a progress-only stage: the program node already emits structured
	// output, so no dedicated step row is persisted for it
	progress(pipeline.StepStructure)

	for node, step := range nodes {
		if rec, ok := tracker.RecordFor(node); ok {
			nodes[node] = annotateStepKnowledge(step, rec)
		}
	}
	session.KnowledgeProvenance = tracker.provenance()
	session.UsedKnowledge = tracker.usedKnowledge()
	session.FactIndices = nil
	if resume != nil {
		resume.Tracker = tracker
		resume.Steps = orderedStepsIn(flowStepOrder, nodes)
	}

	return session, orderedStepsIn(flowStepOrder, nodes), nil
}

// runSelectPosesNode executes the pose selection node: which poses, in
// which order, from the filtered pool, for the targeted muscles.
func runSelectPosesNode(
	ctx context.Context,
	req FlowGenerationRequest,
	targeting pipeline.MuscleTargeting,
	constraints pipeline.ConstraintExtraction,
	history pipeline.HistoryAnalysis,
	tracker *KnowledgeTracker,
) (pipeline.PoseSelection, model.ModelStep, error) {
	facts := req.Knowledge.FactsFor(pipeline.StepSelectPoses)
	note := mobilityKnowledgeNote(req, tracker, pipeline.StepSelectPoses)
	p := model.LLMPrompt{
		System: prompt.FlowSelectPosesSystem(targeting, constraints, history, req.Duration, flowTargetPoses(req.Duration)),
		User: prompt.GenFlowSelectPoses(
			req.Profile, req.Muscles, req.MusclesFromRecent,
			req.Exercises, RenderFacts(facts), note, req.UserPrompt, req.Duration, flowTargetPoses(req.Duration),
		),
	}
	// the correction hint goes to this node only when the service
	// retry addresses it here (or to no node in particular); a hint
	// for another node never reaches the selection prompt.
	if req.CorrectionNode == "" || req.CorrectionNode == pipeline.StepSelectPoses {
		p.User += retryFeedbackNote(req.CorrectionHint)
	}

	// the hard one: satisfy muscle coverage, sequence order and avoid-lists at once
	step, err := getLLM(StageReasoning, req.LastReasoningModel).query(p,
		queryOpts{ctx: ctx, conversation: req.Conversation, temperature: 0.5, maxTokens: 4000, topP: 0.9, effort: effortLow, timeout: 90 * time.Second})
	if err != nil {
		return pipeline.PoseSelection{}, model.NewLLMStep(step), err
	}

	var result pipeline.PoseSelection
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &result); err != nil {
		return pipeline.PoseSelection{}, model.NewLLMStep(step), fmt.Errorf("select poses unmarshal: %w", err)
	}

	sanitizePoseSelection(&result)
	result.FactIDs = tracker.citeFacts(pipeline.StepSelectPoses, facts, result.FactIDs)
	if out, err := json.Marshal(result); err == nil {
		step.Output = string(out)
	}
	return result, model.NewLLMStep(step), nil
}

// sanitizePoseSelection strips annotations the LLM may have echoed into exercise IDs,
// in both the selected and the excluded lists.
func sanitizePoseSelection(selection *pipeline.PoseSelection) {
	for i := range selection.Poses {
		selection.Poses[i].ExerciseID = stripExerciseTags(selection.Poses[i].ExerciseID)
	}
	for i := range selection.Excluded {
		selection.Excluded[i].ExerciseID = stripExerciseTags(selection.Excluded[i].ExerciseID)
	}
}

// filterContraindicatedPoses deterministically drops any selected pose
// that is on the history avoid-list or whose pool exercise matches a
// contraindicated pattern. It is the safety net behind the selection
// prompt: the LLM may still leak a contraindicated pose into the flow,
// so the drop happens here regardless of position in the sequence.
// Unknown exercise IDs are matched by ID text alone.
func filterContraindicatedPoses(
	selection pipeline.PoseSelection,
	contraindicatedPatterns []string,
	avoidExercises []string,
	pool []model.Exercise,
) pipeline.PoseSelection {
	if len(contraindicatedPatterns) == 0 && len(avoidExercises) == 0 {
		return selection
	}
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	avoid := make(map[string]bool, len(avoidExercises))
	for _, id := range avoidExercises {
		avoid[id] = true
	}
	kept := selection.Poses[:0]
	for _, pose := range selection.Poses {
		if avoid[pose.ExerciseID] {
			log.Debug().Str("exercise", pose.ExerciseID).
				Msg("select poses node: dropped avoid-listed pose")
			continue
		}
		ex, ok := byID[pose.ExerciseID]
		if !ok {
			ex = model.Exercise{ID: pose.ExerciseID, Name: pose.ExerciseID}
		}
		if matchesContraindicatedPattern(ex, contraindicatedPatterns) {
			log.Debug().Str("exercise", pose.ExerciseID).
				Msg("select poses node: dropped contraindicated pose")
			continue
		}
		kept = append(kept, pose)
	}
	selection.Poses = kept
	return selection
}

// runProgramFlowNode executes the flow programming node: hold durations
// and rests per selected pose, plus fact indices. This is the call that
// emits the final JSON, under the strict FlowSessionSchema moved here
// from the deleted structuring stage.
func runProgramFlowNode(
	ctx context.Context,
	req FlowGenerationRequest,
	selection pipeline.PoseSelection,
	targeting pipeline.MuscleTargeting,
	constraints pipeline.ConstraintExtraction,
	tracker *KnowledgeTracker,
) (flowLLMOutput, model.ModelStep, error) {
	facts := req.Knowledge.FactsFor(pipeline.StepProgramFlow)
	note := mobilityKnowledgeNote(req, tracker, pipeline.StepProgramFlow)
	p := model.LLMPrompt{
		System: prompt.FlowProgramFlowSystem(),
		User: prompt.GenFlowProgramFlow(
			selection, targeting, constraints,
			req.Profile, RenderFacts(facts), note, req.UserPrompt, req.Duration,
		),
	}
	// the correction hint goes to this node only when the service
	// retry addresses it here (or to no node in particular); a hint
	// for another node never reaches the programming prompt.
	if req.CorrectionNode == "" || req.CorrectionNode == pipeline.StepProgramFlow {
		p.User += retryFeedbackNote(req.CorrectionHint)
	}

	step, err := getLLM(StageReasoning, req.LastReasoningModel).query(p,
		queryOpts{ctx: ctx, conversation: req.Conversation, temperature: 0.2, maxTokens: 6000, effort: effortMedium, schema: &model.FlowSessionSchema, timeout: 90 * time.Second})
	if err != nil {
		return flowLLMOutput{}, model.NewLLMStep(step), err
	}

	var result flowLLMOutput
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &result); err != nil {
		return flowLLMOutput{}, model.NewLLMStep(step), fmt.Errorf("program flow unmarshal: %w", err)
	}
	cited := result.FactIDs
	for _, idx := range result.FactIndices {
		if idx >= 0 && idx < len(facts) {
			cited = append(cited, facts[idx].Slug)
		} else {
			cited = append(cited, fmt.Sprintf("index:%d", idx))
		}
	}
	result.FactIDs = tracker.citeFacts(pipeline.StepProgramFlow, facts, cited)
	result.FactIndices = nil
	if out, err := json.Marshal(result); err == nil {
		step.Output = string(out)
	}
	return result, model.NewLLMStep(step), nil
}

// runFlowCopyNode executes the creative copy (title + description) node
// for the flow.
func runFlowCopyNode(
	ctx context.Context,
	conversation *GenerationConversation,
	language string,
	targeting pipeline.MuscleTargeting,
	selection pipeline.PoseSelection,
	program flowLLMOutput,
	constraints pipeline.ConstraintExtraction,
	history pipeline.HistoryAnalysis,
	health pipeline.HealthAssessment,
	recentNames []string,
	correctionHint string,
	correctionNode pipeline.GenerationStep,
	whyTrail []pipeline.DecisionReason,
	usedKnowledge string,
) (pipeline.CreativeCopy, model.ModelStep, error) {
	p := model.LLMPrompt{
		System: prompt.FlowWriteCopySystem(language),
		User: prompt.GenFlowWriteCopy(
			targeting, selection, program.Poses, constraints, history, health, recentNames, whyTrail, usedKnowledge,
		),
	}
	// the correction hint goes to this node only when the service
	// retry addresses it here (or to no node in particular); a hint
	// for another node never reaches the copy prompt.
	if correctionNode == "" || correctionNode == pipeline.StepWriteCopy {
		p.User += retryFeedbackNote(correctionHint)
	}

	// title + description: deliberation buys nothing here and eats the token budget
	step, err := getLLM(StageReasoning, "").query(p,
		queryOpts{ctx: ctx, conversation: conversation, temperature: 0.8, maxTokens: 1500, topP: 0.9, effort: effortMinimal, timeout: 30 * time.Second})
	if err != nil {
		return pipeline.CreativeCopy{}, model.NewLLMStep(step), err
	}

	var result pipeline.CreativeCopy
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &result); err != nil {
		return pipeline.CreativeCopy{}, model.NewLLMStep(step), fmt.Errorf("copy unmarshal: %w", err)
	}
	return result, model.NewLLMStep(step), nil
}

// assembleFlow converts the program and copy node outputs into a
// model.FlowSession. It applies the deterministic safety nets the
// program node cannot guarantee: contraindicated and avoid-listed poses
// are dropped again (the program node can reintroduce one past the
// selection filter), holds and rests are clamped to the allowed ranges,
// the pose count is enforced at 4–40, and an over-duration program is
// trimmed proportionally, mirroring the service validation gate.
func assembleFlow(
	program flowLLMOutput,
	copy pipeline.CreativeCopy,
	contraindicatedPatterns []string,
	avoidExercises []string,
	pool []model.Exercise,
	durationMinutes int,
	recoveryScaled bool,
) (*model.FlowSession, error) {
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	avoid := make(map[string]bool, len(avoidExercises))
	for _, id := range avoidExercises {
		avoid[id] = true
	}

	poses := make([]model.FlowPose, 0, len(program.Poses))
	for _, pose := range program.Poses {
		if avoid[pose.ExerciseID] {
			log.Info().Str("exercise", pose.ExerciseID).
				Msg("assemble flow: dropped avoid-listed pose")
			continue
		}
		ex, ok := byID[pose.ExerciseID]
		if !ok {
			ex = model.Exercise{ID: pose.ExerciseID, Name: pose.ExerciseID}
		}
		if matchesContraindicatedPattern(ex, contraindicatedPatterns) {
			log.Info().Str("exercise", pose.ExerciseID).
				Msg("assemble flow: dropped contraindicated pose")
			continue
		}
		if pose.Duration < minFlowHoldSeconds {
			pose.Duration = minFlowHoldSeconds
		}
		if pose.Duration > maxFlowHoldSeconds {
			pose.Duration = maxFlowHoldSeconds
		}
		if pose.Rest < minFlowRestSeconds {
			pose.Rest = minFlowRestSeconds
		}
		if pose.Rest > maxFlowRestSeconds {
			pose.Rest = maxFlowRestSeconds
		}
		poses = append(poses, pose)
	}

	if len(poses) < minFlowPoses {
		return nil, fmt.Errorf("only %d poses survived the contraindication filter, need at least %d", len(poses), minFlowPoses)
	}
	if len(poses) > maxFlowPoses {
		log.Info().Int("poses", len(poses)).Msg("assemble flow: truncated poses to the 40-pose maximum")
		poses = poses[:maxFlowPoses]
	}

	// duration trim, mirroring service/flow.go: proportional reduction of
	// the holds, clamped to the 10s minimum; fail only if still over.
	if durationMinutes > 0 {
		totalSec := flowTotalSeconds(poses)
		targetSec := durationMinutes * 60
		high := int(float64(targetSec) * (1 + flowDurationTolerance))
		if totalSec > high {
			holdSec, restSec := flowHoldRestSeconds(poses)
			targetHoldSec := targetSec - restSec
			if targetHoldSec < len(poses)*minFlowHoldSeconds {
				targetHoldSec = len(poses) * minFlowHoldSeconds
			}
			scale := float64(targetHoldSec) / float64(max(holdSec, 1))
			for i := range poses {
				tuned := int(float64(poses[i].Duration) * scale)
				if tuned < minFlowHoldSeconds {
					tuned = minFlowHoldSeconds
				}
				poses[i].Duration = tuned
			}
			if totalSec = flowTotalSeconds(poses); totalSec > high {
				return nil, fmt.Errorf("flow duration still %ds after trimming, target %ds", totalSec, targetSec)
			}
		}

		// duration stretch, the mirror of the trim: a program that
		// lands short is not saved by the pose count alone when the
		// model emits short holds, so lengthen the holds toward the
		// 60s maximum first, then the rests toward 15s; fail only if
		// the target stays unreachable even maxed out.
		low := int(float64(targetSec) * (1 - flowDurationTolerance))
		if totalSec < low && !recoveryScaled {
			holdSec, restSec := flowHoldRestSeconds(poses)
			targetHoldSec := targetSec - restSec
			if targetHoldSec > len(poses)*maxFlowHoldSeconds {
				targetHoldSec = len(poses) * maxFlowHoldSeconds
			}
			scale := float64(targetHoldSec) / float64(max(holdSec, 1))
			for i := range poses {
				tuned := int(float64(poses[i].Duration) * scale)
				if tuned > maxFlowHoldSeconds {
					tuned = maxFlowHoldSeconds
				}
				poses[i].Duration = tuned
			}
			if totalSec = flowTotalSeconds(poses); totalSec < low {
				holdSec, restSec = flowHoldRestSeconds(poses)
				targetRestSec := targetSec - holdSec
				if targetRestSec > (len(poses)-1)*maxFlowRestSeconds {
					targetRestSec = (len(poses) - 1) * maxFlowRestSeconds
				}
				restScale := float64(targetRestSec) / float64(max(restSec, 1))
				for i := range poses[:max(len(poses)-1, 0)] {
					tuned := int(float64(poses[i].Rest) * restScale)
					if tuned > maxFlowRestSeconds {
						tuned = maxFlowRestSeconds
					}
					poses[i].Rest = tuned
				}
			}
			if totalSec = flowTotalSeconds(poses); totalSec < low {
				return nil, fmt.Errorf("flow duration still %ds after stretching, target %ds", totalSec, targetSec)
			}
		}
	}

	posesJSON, err := json.Marshal(poses)
	if err != nil {
		return nil, fmt.Errorf("marshaling poses: %w", err)
	}

	session := &model.FlowSession{
		Name:        copy.Name,
		Description: copy.Description,
		FactIndices: program.FactIndices,
		Poses:       datatypes.JSON(posesJSON),
		Duration:    flowTotalSeconds(poses),
	}
	return session, nil
}

// flowTotalSeconds sums hold durations plus the rests between poses
// (the last pose needs no rest), the same total the service validation
// measures.
func flowTotalSeconds(poses []model.FlowPose) int {
	total := 0
	for i, pose := range poses {
		total += pose.Duration
		if i < len(poses)-1 {
			total += pose.Rest
		}
	}
	return total
}

// flowHoldRestSeconds splits the total into hold and rest seconds.
func flowHoldRestSeconds(poses []model.FlowPose) (hold, rest int) {
	for i, pose := range poses {
		hold += pose.Duration
		if i < len(poses)-1 {
			rest += pose.Rest
		}
	}
	return hold, rest
}

// scaleFlowRecovery lightens pose holds by the recovery volume
// modifier (cycle 031): holds scale toward the 10s floor, saved
// seconds return as rest up to the 15s cap, and the returned
// detail is the single percentage source the copy may declare.
// Neutral or raising modifiers, and holds already at the floor,
// change nothing and return no detail.
func scaleFlowRecovery(poses []model.FlowPose, health pipeline.HealthAssessment) ([]model.FlowPose, string) {
	modifier := health.VolumeModifier
	if modifier <= 0 || modifier >= 1 {
		return poses, ""
	}
	scaled := make([]model.FlowPose, len(poses))
	copy(scaled, poses)
	applied := false
	for i := range scaled {
		hold := int(float64(scaled[i].Duration)*modifier + 0.5)
		if hold < minFlowHoldSeconds {
			hold = minFlowHoldSeconds
		}
		if hold >= scaled[i].Duration {
			continue
		}
		saved := scaled[i].Duration - hold
		scaled[i].Duration = hold
		if scaled[i].Rest < maxFlowRestSeconds {
			scaled[i].Rest += saved
			if scaled[i].Rest > maxFlowRestSeconds {
				scaled[i].Rest = maxFlowRestSeconds
			}
		}
		applied = true
	}
	if !applied {
		return poses, ""
	}
	return scaled, fmt.Sprintf(
		"pose holds lightened to %d%% for recovery, saved seconds returned as rest",
		int(modifier*100+0.5))
}
