package llm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// Shared finalization (cycle 065 gate fix): the harness validate
// tool and harness production run the exact same deterministic
// path from a committed draft to the training the gate judges.
// Before this, validate judged the raw draft while production
// transformed it after commit (reservation fills, survival
// blocks, filters, scaling, service normalization), so a draft
// validate called valid could fail the post-commit gate with a
// violation the model could not reproduce or fix.

// FinalizeArtifactOptions carries the declared normalization
// inputs of one generated training: the methodology rest step
// and repeat maximum from its knowledge record, the
// reps/duration mode, the work-only strip, the duration policy,
// the weight modifier auto-attach, and the opener protection.
// Every value is caller-extracted data; nothing here names an
// exercise, muscle, methodology, or language.
type FinalizeArtifactOptions struct {
	RestStepSeconds     int
	MaxBlockRepeats     int
	DurationBased       bool
	StripNonWork        bool
	TargetMinutes       int
	EnforceDuration     bool
	AmrapCap            bool
	WeightedModifierIDs map[string]bool
	WeightModifier      string
	// OpenerMinutes maps a protected opener exercise to the
	// minutes the user asked for it, zero when no duration
	// was asked; OpenerModes carries each opener exercise
	// mode, so asked minutes never convert a reps exercise.
	// PinIDs is every soft pin the duration rebalance must
	// not move. All empty on the refine path, which keeps
	// its current behavior.
	OpenerMinutes map[string]int
	OpenerModes   map[string]string
	PinIDs        map[string]bool
	// Validate, when set, runs the structural validation
	// after normalization and before the duration policy: a
	// failing training keeps its computed length and is not
	// scaled, exactly as the service prepare behaved.
	Validate func() error
}

// FinalizeTrainingArtifact is the one normalization a generated
// training receives, shared by harness finalization and the
// service prepare: modifier IDs canonicalize, the weight
// modifier auto-attaches to loaded activities, rests quantize
// to the declared step, reps/duration purge per the methodology
// mode, non-work routines strip on a work-only generation,
// routines reorder warmup/work/cooldown, and the duration
// policy scales repeats with the opener protected and restored.
// It is idempotent on its own output: preparing a finalized
// artifact changes nothing.
func FinalizeTrainingArtifact(training *model.Training, opts FinalizeArtifactOptions) error {
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				activity := &training.Routines[i].Blocks[j].Activities[k]
				for m := range activity.Modifiers {
					activity.Modifiers[m] = strings.ToLower(strings.ReplaceAll(
						strings.ReplaceAll(activity.Modifiers[m], "_", " "), "-", " "))
				}
			}
		}
	}
	if opts.WeightModifier != "" {
		for i := range training.Routines {
			for j := range training.Routines[i].Blocks {
				for k := range training.Routines[i].Blocks[j].Activities {
					activity := &training.Routines[i].Blocks[j].Activities[k]
					if activity.WeightKg <= 0 {
						continue
					}
					hasWeighted := false
					for _, modifier := range activity.Modifiers {
						if opts.WeightedModifierIDs[modifier] {
							hasWeighted = true
							break
						}
					}
					if !hasWeighted {
						activity.Modifiers = append(activity.Modifiers, opts.WeightModifier)
					}
				}
			}
		}
	}

	training.RestStepSeconds = opts.RestStepSeconds
	training.MaxBlockRepeats = opts.MaxBlockRepeats
	training.QuantizeRests()
	training.PurgeRepsDuration(opts.DurationBased)

	if opts.StripNonWork {
		workOnly := training.Routines[:0]
		for _, routine := range training.Routines {
			if routine.Type == "work" {
				workOnly = append(workOnly, routine)
			}
		}
		training.Routines = workOnly
	}
	training.Routines = reorderRoutines(training.Routines)

	if opts.Validate != nil {
		if err := opts.Validate(); err != nil {
			training.Duration = training.CalculateDuration()
			return err
		}
	}

	switch {
	case opts.EnforceDuration:
		protected := make(map[string]bool, len(opts.OpenerMinutes))
		for id := range opts.OpenerMinutes {
			protected[id] = true
		}
		training.SetDurationProtected(opts.TargetMinutes, protected)
		restoreOpenerArtifact(training, opts.OpenerMinutes, opts.OpenerModes, opts.PinIDs, opts.TargetMinutes)
		if training.Methodology == "amrap" {
			// an AMRAP length is a work time cap stored in
			// Duration, not a sum of activities: the restore
			// rebalance above reads the computed total, then
			// the cap is written back so CalculateDuration
			// counts warmup and cooldown once.
			training.SetDurationProtected(opts.TargetMinutes, protected)
		} else {
			training.Duration = training.CalculateDuration()
		}
	case training.Methodology == "amrap" && opts.AmrapCap:
		// the program sets its own round scheme; the requested
		// duration is still the deterministic cap. No opener
		// restore here: an unenforced length (explicit
		// program, refine) keeps its structure as emitted.
		training.SetDurationProtected(opts.TargetMinutes, nil)
	default:
		training.Duration = training.CalculateDuration()
	}
	return nil
}

// reorderRoutines ensures warmup is first, cooldown is last,
// and work routines keep their relative order in between.
func reorderRoutines(routines []model.Routine) []model.Routine {
	var warmup, work, cooldown []model.Routine
	for _, routine := range routines {
		switch routine.Type {
		case "warmup":
			warmup = append(warmup, routine)
		case "cooldown":
			cooldown = append(cooldown, routine)
		default:
			work = append(work, routine)
		}
	}
	result := make([]model.Routine, 0, len(routines))
	result = append(result, warmup...)
	result = append(result, work...)
	result = append(result, cooldown...)
	return result
}

// restoreOpenerArtifact re-pins the opener blocks after the
// duration scaler ran and rebalances the remaining work toward
// the target: repeats for ordinary work, duration for a long
// continuous bout, which never gains a repeat here either. Pin
// blocks never move. An opener with no asked minutes, or on a
// reps exercise, keeps its programmed dose, repeats, and rest
// untouched (cycle 069): the scaler protection and the pin
// exclusion already hold it fixed. This is the parameterized
// form of restoreOpenerDuration, shared with the service
// prepare.
func restoreOpenerArtifact(training *model.Training, openerMinutes map[string]int, openerModes map[string]string, pinIDs map[string]bool, targetMinutes int) {
	openerIDs := make([]string, 0, len(openerMinutes))
	for id := range openerMinutes {
		openerIDs = append(openerIDs, id)
	}
	sort.Strings(openerIDs)
	for _, id := range openerIDs {
		if openerMinutes[id] <= 0 || openerModes[id] == "reps" {
			continue
		}
		seconds := openerMinutes[id] * 60
		for i := range training.Routines {
			if training.Routines[i].Type != "work" {
				continue
			}
			for j := range training.Routines[i].Blocks {
				block := &training.Routines[i].Blocks[j]
				if len(block.Activities) == 1 && block.Activities[0].ExerciseID == id {
					block.Repeats = 1
					block.Rest = 0
					block.Activities[0].Duration = seconds
					block.Activities[0].Reps = 0
					block.Activities[0].Rest = 0
				}
			}
		}
	}
	if targetMinutes <= 0 {
		return
	}
	target := targetMinutes * 60
	type activityKey struct{ routine, block, activity int }
	entryDuration := make(map[activityKey]int)
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				entryDuration[activityKey{i, j, k}] = training.Routines[i].Blocks[j].Activities[k].Duration
			}
		}
	}
	for range 200 {
		current := training.CalculateDuration()
		if current == target {
			break
		}
		bestDistance := absInt(target - current)
		var best func()
		consider := func(apply, revert func()) {
			apply()
			distance := absInt(target - training.CalculateDuration())
			revert()
			if distance < bestDistance {
				bestDistance = distance
				best = apply
			}
		}
		for i := range training.Routines {
			if training.Routines[i].Type != "work" {
				continue
			}
			for j := range training.Routines[i].Blocks {
				block := &training.Routines[i].Blocks[j]
				if len(block.Activities) == 1 && pinIDs[block.Activities[0].ExerciseID] {
					continue
				}
				longBout := false
				for k := range block.Activities {
					if block.Activities[k].Duration >= model.LongDurationSeconds {
						longBout = true
					}
				}
				for _, step := range []int{1, -1} {
					if block.Repeats+step < 1 || (step > 0 && longBout) ||
						(step > 0 && training.MaxBlockRepeats > 0 && block.Repeats >= training.MaxBlockRepeats) {
						continue
					}
					step := step
					consider(
						func() { block.Repeats += step },
						func() { block.Repeats -= step },
					)
				}
				for k := range block.Activities {
					activity := &block.Activities[k]
					entry := entryDuration[activityKey{i, j, k}]
					if entry < model.LongDurationSeconds {
						continue
					}
					for _, step := range []int{30, -30} {
						next := activity.Duration + step
						if next < max(model.LongDurationSeconds, entry/2) ||
							next > 2*entry {
							continue
						}
						step := step
						consider(
							func() { activity.Duration += step },
							func() { activity.Duration -= step },
						)
					}
				}
			}
		}
		if best == nil {
			break
		}
		best()
	}
	training.Duration = training.CalculateDuration()
}

// finalizedDraft is the post-commit artifact of one harness
// draft: the training the gate judges plus the finalized
// strategy, selection, load, and copy the trajectory records,
// and the gate inputs finalization derived.
type finalizedDraft struct {
	Strategy        pipeline.Strategy
	Selection       pipeline.ExerciseSelection
	Load            pipeline.LoadProgramming
	Copy            pipeline.CreativeCopy
	Training        *model.Training
	Methodology     *model.Methodology
	LoadTargets     []pipeline.LoadTarget
	Conflicts       []pipeline.ConflictRecord
	FeedbackReasons []pipeline.DecisionReason
	SlotCount       int
	ReservationPlan []pipeline.ReservationRecord
	Targeted        bool
}

// clone deep-copies the mutable environment state finalization
// writes to, so a validate dry-run never mutates the loop
// environment and repeated validates read identical state.
func (env *harnessEnv) clone() *harnessEnv {
	cloned := *env
	cloned.req.WorkExercises = append([]model.Exercise{}, env.req.WorkExercises...)
	cloned.req.WarmupExercises = append([]model.Exercise{}, env.req.WarmupExercises...)
	cloned.req.CooldownExercises = append([]model.Exercise{}, env.req.CooldownExercises...)
	cloned.req.Muscles = append([]string{}, env.req.Muscles...)
	if env.req.Derived != nil {
		derived := *env.req.Derived
		derived.Elements = append([]pipeline.ExplicitElement{}, env.req.Derived.Elements...)
		cloned.req.Derived = &derived
	}
	cloned.health = cloneNodeResult(env.health)
	cloned.history = cloneNodeResult(env.history)
	cloned.constraints = cloneNodeResult(env.constraints)
	cloned.targeting = cloneTargeting(env.targeting)
	cloned.promptConstraints = cloneNodeResult(env.promptConstraints)
	cloned.conflicts = append([]pipeline.ConflictRecord{}, env.conflicts...)
	cloned.effectivePatterns = append([]string{}, env.effectivePatterns...)
	cloned.requestedMuscles = append([]string{}, env.requestedMuscles...)
	cloned.inferredMuscles = append([]string{}, env.inferredMuscles...)

	resolution := env.resolution
	resolution.elements = append([]pipeline.ExplicitElement{}, env.resolution.elements...)
	resolution.pins = append([]softPin{}, env.resolution.pins...)
	resolution.unchosen = append([]unchosenAlternative{}, env.resolution.unchosen...)
	resolution.conflicts = append([]pipeline.ConflictRecord{}, env.resolution.conflicts...)
	resolution.excludedID = cloneBoolMap(env.resolution.excludedID)
	resolution.excludedMuscles = cloneBoolMap(env.resolution.excludedMuscles)
	if env.resolution.poolByID != nil {
		resolution.poolByID = make(map[string]model.Exercise, len(env.resolution.poolByID))
		for id, exercise := range env.resolution.poolByID {
			resolution.poolByID[id] = exercise
		}
	}
	cloned.resolution = resolution

	feedback := env.feedback
	feedback.stillSore = append([]string{}, env.feedback.stillSore...)
	feedback.rest = cloneBoolMap(env.feedback.rest)
	feedback.soreRest = cloneBoolMap(env.feedback.soreRest)
	feedback.loadRest = cloneBoolMap(env.feedback.loadRest)
	feedback.override = append([]string{}, env.feedback.override...)
	feedback.loadOverride = append([]string{}, env.feedback.loadOverride...)
	feedback.loadCautious = append([]string{}, env.feedback.loadCautious...)
	feedback.jointPain = append([]string{}, env.feedback.jointPain...)
	feedback.explicit = cloneBoolMap(env.feedback.explicit)
	if env.feedback.capacity != nil {
		feedback.capacity = make(map[string]muscleCapacity, len(env.feedback.capacity))
		for muscle, entry := range env.feedback.capacity {
			feedback.capacity[muscle] = entry
		}
	}
	if env.feedback.weeklySeries != nil {
		feedback.weeklySeries = make(map[string]float64, len(env.feedback.weeklySeries))
		for muscle, series := range env.feedback.weeklySeries {
			feedback.weeklySeries[muscle] = series
		}
	}
	if env.feedback.challenge != nil {
		feedback.challenge = make(map[string]int, len(env.feedback.challenge))
		for muscle, value := range env.feedback.challenge {
			feedback.challenge[muscle] = value
		}
	}
	if env.feedback.challengeRun != nil {
		feedback.challengeRun = make(map[string]int, len(env.feedback.challengeRun))
		for muscle, value := range env.feedback.challengeRun {
			feedback.challengeRun[muscle] = value
		}
	}
	if env.feedback.emphasis != nil {
		feedback.emphasis = make(map[string]int, len(env.feedback.emphasis))
		for muscle, value := range env.feedback.emphasis {
			feedback.emphasis[muscle] = value
		}
	}
	cloned.feedback = feedback
	return &cloned
}

func cloneBoolMap(source map[string]bool) map[string]bool {
	if source == nil {
		return nil
	}
	cloned := make(map[string]bool, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

// finalizeDraft runs every deterministic post-commit
// transformation of standard generation on one harness draft,
// in production order, and returns the artifact the gate
// judges. Validate and production both call it; neither runs a
// second, divergent transform chain. The draft and the
// environment are cloned first, so the caller's state stands.
func (env *harnessEnv) finalizeDraft(draft harnessDraft) (*finalizedDraft, error) {
	env = env.clone()
	req := env.req
	resolution := env.resolution
	feedback := env.feedback
	promptConstraints := env.promptConstraints
	conflicts := env.conflicts
	targetingResult := env.targeting
	historyResult := env.history
	healthResult := env.health
	effectivePatterns := env.effectivePatterns
	workDuration := env.workDuration

	strategyResult := cloneNodeResult(draft.Strategy)
	if req.Methodology != nil {
		strategyResult.Methodology = req.Methodology.ID
	}
	resolvedMethodology := req.Methodology
	if resolvedMethodology == nil || resolvedMethodology.ID != strategyResult.Methodology {
		for i := range req.Methodologies {
			if req.Methodologies[i].ID == strategyResult.Methodology {
				resolvedMethodology = &req.Methodologies[i]
				break
			}
		}
	}
	if resolvedMethodology == nil || resolvedMethodology.ID != strategyResult.Methodology {
		return nil, fmt.Errorf("strategy picked unknown methodology: %s", strategyResult.Methodology)
	}
	// the effective shape finalization judges and records
	// (cycle 071): the declared range capped at the servable
	// pool the search tool serves, computed on the
	// unfiltered request pool through the same servable-pool
	// definition, so validate and production read one range.
	effectiveWork, shapePool, _ := env.effectiveWork(resolvedMethodology)
	_, feasibleBlock := env.shapePool(resolvedMethodology)

	// pool filtering by methodology admission and prompt
	// subset, before selection transforms read the pool.
	req.WorkExercises = filterUnrequestedCardioWork(
		req.WorkExercises, resolvedMethodology, false, resolution.pinIDs())
	req.WorkExercises = filterMobilityWorkPool(
		req.WorkExercises, resolvedMethodology, false, resolution.pinIDs())
	req.WorkExercises = filterWorkPoolToSubset(
		req.WorkExercises, promptConstraints, resolution.pinIDs())
	conflicts = append(conflicts, promptConstraintConflicts(
		promptConstraints, resolvedMethodology.GetWork().Repeats, resolution)...)

	slotCount, reservationPlan, targeted := env.slotPlan(resolvedMethodology)

	// an exclusive subset masks targeting scores outside it, so
	// no downstream reader books or injects outside work.
	if subset := promptConstraints.ExclusiveSubset(); subset != nil {
		for muscle := range targetingResult.Scores {
			if !subset[muscle] {
				delete(targetingResult.Scores, muscle)
			}
		}
	}

	// selection transforms: sanitize, cleanup, reservation,
	// decision-model primary coverage.
	exerciseResult := cloneNodeResult(draft.Selection)
	sanitizeSelection(&exerciseResult)
	if req.SkipWarmupCooldown {
		workOnly := exerciseResult.Exercises[:0]
		for _, exercise := range exerciseResult.Exercises {
			if exercise.Phase == "work" {
				workOnly = append(workOnly, exercise)
			}
		}
		exerciseResult.Exercises = workOnly
	}
	var cleanupNotes []string
	exerciseResult, cleanupNotes = cleanupSelection(exerciseResult,
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
	exerciseResult.Cleanup = cleanupNotes
	if len(reservationPlan) > 0 {
		var records []pipeline.ReservationRecord
		exerciseResult, records, _ = applyReservation(exerciseResult, reservationPlan,
			req.WorkExercises, req.RecentExerciseIDs, historyResult.AvoidExercises,
			effectivePatterns, slotCount+openerSlot(resolution),
			reservationSoftFloor(workDuration, targeted, feedback.rest),
			feedback.rest, resolution.unchosenIDs())
		exerciseResult.Reservations = records
	}
	workByID := make(map[string]model.Exercise, len(req.WorkExercises))
	for _, exercise := range req.WorkExercises {
		workByID[exercise.ID] = exercise
	}
	_, maxExercises := exerciseCountBand(resolvedMethodology, workDuration)
	exerciseResult, _ = ensureJevPrimaryCoverage(exerciseResult, targetingResult.Scores,
		req.WorkExercises, req.RecentExerciseIDs, false,
		effectivePatterns, historyResult.AvoidExercises,
		max(maxExercises, slotCount+openerSlot(resolution)),
		emphasisProtectedIDs(exerciseResult, exerciseResult.Reservations, workByID),
		resolution.unchosenIDs(), feedback.rest)

	// contraindication and rested filters, compensation, soft
	// pins, targeted coverage.
	selectionBeforeFilter := exerciseResult
	exerciseResult = filterContraindicatedExercisesKeep(exerciseResult,
		effectivePatterns, historyResult.AvoidExercises, resolution.pinIDs(),
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
	exerciseResult = filterRestedSelection(exerciseResult, feedback.rest,
		resolution.pinIDs(), req.WorkExercises)
	conflicts = append(conflicts, typeFilterConflicts(resolution, req.Type)...)
	conflicts = append(conflicts, contraindicationConflicts(resolution, effectivePatterns, historyResult.AvoidExercises)...)

	var injectedCompensation map[string]string
	var compensations []pipeline.CompensationRecord
	exerciseResult, compensations, injectedCompensation = compensateConstraints(
		exerciseResult,
		removedWorkExercises(selectionBeforeFilter, exerciseResult, req.WorkExercises),
		targetingResult, req.WorkExercises,
		req.RecentExerciseIDs, historyResult.AvoidExercises,
		effectivePatterns, slotCount, feedback.rest, resolution.unchosenIDs(),
	)
	exerciseResult.Compensations = compensations

	conflicts = append(conflicts, enforceSoftPinSelection(&exerciseResult, resolution, slotCount+openerSlot(resolution))...)

	exerciseResult, injectedTargeted := ensureTargetedMuscleCoverage(
		exerciseResult,
		targetingResult,
		req.Muscles,
		req.WorkExercises,
		req.RecentExerciseIDs,
		false,
		effectivePatterns,
		historyResult.AvoidExercises,
		slotCount+openerSlot(resolution), resolution.unchosenIDs(), feedback.rest,
	)
	exerciseResult.Elements = resolution.elements
	exerciseResult.Conflicts = conflicts

	workSelected := 0
	for _, selected := range exerciseResult.Exercises {
		if selected.Phase == "work" {
			workSelected++
		}
	}
	if workSelected == 0 {
		return nil, fmt.Errorf("exercises node: %w", ErrDegenerateGeneration)
	}

	// exercise metadata for load pricing and survival.
	exerciseModes := make(map[string]string)
	exercisesByID := make(map[string]model.Exercise, len(req.WorkExercises)+len(req.WarmupExercises)+len(req.CooldownExercises))
	for _, pool := range [][]model.Exercise{
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises,
		req.ElementCatalog, req.PinnedExercises,
	} {
		for _, exercise := range pool {
			if _, known := exercisesByID[exercise.ID]; known {
				continue
			}
			exerciseModes[exercise.ID] = exercise.Mode
			exercisesByID[exercise.ID] = exercise
		}
	}
	// work modes win over a catalog entry of the same exercise,
	// as the production metadata build ordered the pools.
	for _, exercise := range req.WorkExercises {
		exerciseModes[exercise.ID] = exercise.Mode
	}

	// load targets price the finalized selection; the draft
	// load then takes cleanup and survival.
	loadTargets := loadTargetsFor(req, exerciseResult, historyResult,
		resolvedMethodology, exercisesByID, feedback, resolution, effectivePatterns)
	loadResult := cloneNodeResult(draft.Load)
	loadResult.LoadTargets = loadTargets

	loadResult, _, rawUsableWork := cleanupLoad(loadResult, exerciseResult,
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises, req.ElementCatalog, req.PinnedExercises)
	if rawUsableWork == 0 {
		return nil, fmt.Errorf("program load node: %w", ErrDegenerateGeneration)
	}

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
	injectedBooked := bookedSurvivalExercises(
		exerciseResult.Reservations, exerciseResult, injectedCompensation, workByID)
	loadResult, survivalRecords = enforceMuscleCoverage(loadResult, injectedBooked, workByID, exerciseModes, guard)
	survivals = append(survivals, survivalRecords...)
	loadResult, survivalRecords = enforceEmphasisLoad(loadResult, exerciseResult.Reservations,
		exerciseResult, workByID, exerciseModes, guard)
	survivals = append(survivals, survivalRecords...)

	records, pinSurvivals := enforceSoftPinLoad(&loadResult, resolution, guard)
	survivals = append(survivals, pinSurvivals...)
	if len(records) > 0 || len(survivals) > 0 {
		conflicts = append(conflicts, records...)
		exerciseResult.Conflicts = conflicts
		exerciseResult.Survivals = survivals
	}

	// activity filters, duplicate heavy pattern, deload,
	// cautious and readiness scaling, final cleanup.
	loadResult = filterContraindicatedActivitiesKeep(loadResult,
		effectivePatterns, historyResult.AvoidExercises, resolution.pinIDs(),
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
	loadResult = filterRestedLoad(loadResult, feedback.rest,
		resolution.pinIDs(), req.WorkExercises)
	loadResult = dropDuplicateHeavyPatternActivities(loadResult,
		len(effectivePatterns) > 0, resolution.pinIDs(), exercisesByID)

	deloaded := make(map[string]bool)
	for _, progression := range historyResult.Progressions {
		if progression.Action == "deload" {
			deloaded[progression.ExerciseID] = true
		}
	}
	var deloadNotes []string
	loadResult, deloadNotes = applyDeload(loadResult, deloaded)

	var cautiousApplied []string
	var loadCautiousApplied []string
	var readinessDetail string
	var cautiousScaled map[string]bool
	loadResult, cautiousApplied, cautiousScaled = applyCautiousLoad(
		loadResult, feedback.jointPain, workByID, deloaded,
		resolvedMethodology.GetWork().RestStepSeconds)
	skipCautious := make(map[string]bool, len(deloaded)+len(cautiousScaled))
	for id := range deloaded {
		skipCautious[id] = true
	}
	for id := range cautiousScaled {
		skipCautious[id] = true
	}
	var loadCautiousScaled map[string]bool
	loadResult, loadCautiousApplied, loadCautiousScaled = applyCautiousLoad(
		loadResult, feedback.loadCautious, workByID, skipCautious,
		resolvedMethodology.GetWork().RestStepSeconds)
	skipScaling := make(map[string]bool,
		len(deloaded)+len(cautiousScaled)+len(loadCautiousScaled))
	for id := range skipCautious {
		skipScaling[id] = true
	}
	for id := range loadCautiousScaled {
		skipScaling[id] = true
	}
	for id := range resolution.openerPinIDs() {
		skipScaling[id] = true
	}
	var readinessApplied bool
	var accelerated map[string]bool
	loadResult, readinessDetail, readinessApplied, accelerated = applyReadiness(
		loadResult, healthResult, req.HealthSnapshot, feedback,
		skipScaling, loadTargets, req.LoadClasses,
		workByID, effectivePatterns,
		resolvedMethodology.GetWork().RestStepSeconds)
	if !readinessApplied {
		readinessDetail = ""
	}

	loadResult, _, usableWork := cleanupLoad(loadResult, exerciseResult,
		req.WorkExercises, req.WarmupExercises, req.CooldownExercises, req.ElementCatalog, req.PinnedExercises)
	if usableWork == 0 {
		return nil, fmt.Errorf("program load node: %w", ErrDegenerateGeneration)
	}
	// cleanup keeps the recorded targets on the load step.
	loadResult.LoadTargets = loadTargets

	work := effectiveWork
	loadResult = quantizeLoadRests(loadResult, work.RestStepSeconds)
	loadResult = enforceCompoundRestFloor(loadResult,
		work.MinCompoundRestSeconds, work.RestStepSeconds, exercisesByID)

	// feedback reasons, enriched conflicts, and the conflict
	// line guaranteed in the copy.
	feedbackReasons := feedbackEffectReasons(feedback, exerciseResult.Reservations,
		loadResult, workByID, cautiousApplied, loadCautiousApplied,
		deloadNotes, readinessDetail)
	exerciseResult.FeedbackReasons = feedbackReasons
	conflicts = enrichConflictRecords(conflicts, resolution.elements)
	exerciseResult.Conflicts = conflicts
	exerciseResult.Constraints = promptConstraints
	// the effective shape rides the selection step
	// (cycle 071), code-written over whatever the draft
	// carried: the service gate extraction reads the record,
	// so service and validate judge the identical range.
	// The recorded repeats are the effective range before
	// the prompt cap narrows it downstream. No declared
	// shape or an empty pool records nothing and the
	// declared extraction stands.
	exerciseResult.EffectiveBlockShape = nil
	// a harness session is never an explicit program
	// (cycle 075): the record clears over whatever the
	// draft carried, beside the effective shape record.
	exerciseResult.ExplicitProgram = false
	if effectiveWork.ActivitiesPerBlock.Max > 0 && shapePool > 0 {
		exerciseResult.EffectiveBlockShape = &pipeline.BlockShapeRecord{
			ActivitiesMin: effectiveWork.ActivitiesPerBlock.Min,
			ActivitiesMax: effectiveWork.ActivitiesPerBlock.Max,
			RepeatsMin:    effectiveWork.Repeats.Min,
			RepeatsMax:    effectiveWork.Repeats.Max,
			ServablePool:  shapePool,
			FeasibleBlock: feasibleBlock,
		}
	}

	language := "English"
	if len(req.Profiles) > 0 && req.Profiles[0].Language != "" {
		language = req.Profiles[0].Language
	}
	copyConflicts := reconcileConflictsForCopy(
		append([]pipeline.ConflictRecord{}, conflicts...),
		loadResult, exercisesByID, strategyResult.Methodology)
	conflictLine := conflictCopyLine(copyConflicts, language)
	creativeResult := cloneNodeResult(draft.Copy)
	if conflictLine != "" && !copyAlreadyWeavesConflicts(
		creativeResult.Description, copyConflicts, req.Knowledge.Muscles) {
		creativeResult.Description = strings.TrimSpace(creativeResult.Description + " " + conflictLine)
	}

	training := assembleTraining(loadResult, creativeResult, strategyResult)
	repeats := intersectedBlockRepeats(work, promptConstraints)
	if len(feedback.stillSore) > 0 {
		training.StillSoreMuscles = datatypes.NewJSONType(feedback.stillSore)
	}

	weightedModifierIDs := map[string]bool{model.WeightModifierID: true}
	for _, modifier := range req.Modifiers {
		if modifier.IsWeighted {
			weightedModifierIDs[modifier.ID] = true
		}
	}
	openerMinutes := make(map[string]int)
	openerModes := make(map[string]string)
	for _, pin := range resolution.pins {
		if pin.element.Kind == "opener" {
			openerMinutes[pin.exercise.ID] = pin.element.Minutes
			openerModes[pin.exercise.ID] = pin.exercise.Mode
		}
	}
	if err := FinalizeTrainingArtifact(training, FinalizeArtifactOptions{ //nolint:revive
		RestStepSeconds:     work.RestStepSeconds,
		MaxBlockRepeats:     repeats.Max,
		DurationBased:       resolvedMethodology.DurationBased,
		StripNonWork:        req.SkipWarmupCooldown,
		TargetMinutes:       req.Duration,
		EnforceDuration:     req.Duration > 0,
		AmrapCap:            req.Duration > 0,
		WeightedModifierIDs: weightedModifierIDs,
		WeightModifier:      model.WeightModifierID,
		OpenerMinutes:       openerMinutes,
		OpenerModes:         openerModes,
		PinIDs:              resolution.pinIDs(),
	}); err != nil {
		return nil, err
	}

	// the recorded load is the judged program: artifact
	// normalization (modifier attach, dose purge, routine
	// reorder, duration scaling) already moved the training,
	// so the load step mirrors it instead of the pre-scale
	// program.
	loadResult.Routines = loadRoutinesFromTraining(training)
	// scaling provenance rides the recorded targets (cycle
	// 085): a braked serve records its pre-scaling weight
	// and brake, so the next anchor does not ratchet down.
	loadTargets = annotateScaledTargets(loadTargets, loadResult,
		scalingReasons(loadTargets, deloaded, cautiousScaled,
			loadCautiousScaled, skipScaling, readinessApplied,
			accelerated))
	loadResult.LoadTargets = loadTargets

	return &finalizedDraft{
		Strategy:        strategyResult,
		Selection:       exerciseResult,
		Load:            loadResult,
		Copy:            creativeResult,
		Training:        training,
		Methodology:     resolvedMethodology,
		LoadTargets:     loadTargets,
		Conflicts:       conflicts,
		FeedbackReasons: feedbackReasons,
		SlotCount:       slotCount,
		ReservationPlan: reservationPlan,
		Targeted:        targeted,
	}, nil
}

// loadRoutinesFromTraining renders the finalized training
// routines back in load-programming shape for the recorded
// load step.
func loadRoutinesFromTraining(training *model.Training) []pipeline.ProgrammedRoutine {
	routines := make([]pipeline.ProgrammedRoutine, 0, len(training.Routines))
	for _, routine := range training.Routines {
		programmed := pipeline.ProgrammedRoutine{Type: routine.Type, Rest: routine.Rest}
		for _, block := range routine.Blocks {
			programmedBlock := pipeline.ProgrammedBlock{Repeats: block.Repeats, Rest: block.Rest}
			for _, activity := range block.Activities {
				programmedBlock.Activities = append(programmedBlock.Activities, pipeline.ProgrammedActivity{
					ExerciseID: activity.ExerciseID,
					Reps:       activity.Reps,
					Duration:   activity.Duration,
					WeightKg:   activity.WeightKg,
					Rest:       activity.Rest,
					Modifiers:  append([]string{}, activity.Modifiers...),
				})
			}
			programmed.Blocks = append(programmed.Blocks, programmedBlock)
		}
		routines = append(routines, programmed)
	}
	return routines
}

// dedupeStrings drops duplicate lines from a sorted slice.
func dedupeStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	result := values[:1]
	for _, value := range values[1:] {
		if value != result[len(result)-1] {
			result = append(result, value)
		}
	}
	return result
}

// cloneTargeting deep-copies a targeting result including its
// in-memory scores (json:"-"), which a JSON clone drops: the
// reservation and primary coverage read the scores, so a
// scoreless clone would book a different plan than production.
func cloneTargeting(targeting pipeline.MuscleTargeting) pipeline.MuscleTargeting {
	cloned := cloneNodeResult(targeting)
	if targeting.Scores != nil {
		cloned.Scores = make(map[string]float64, len(targeting.Scores))
		for muscle, score := range targeting.Scores {
			cloned.Scores[muscle] = score
		}
	}
	return cloned
}
