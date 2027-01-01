package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/prompt"
	"github.com/streambinder/vigor/model"
)

// The agentic harness drives standard training generation with
// one tool loop on the production model, replacing the strategy,
// selection, load, and creative LLM nodes. The decision-model
// precompute, deterministic repairs, gate, and judge around it
// are the production paths. The loop is provider-agnostic: it
// runs through the backend provider client and names no
// provider. Cycle 062 measured the loop superior with a strong
// model and collapsed with a lite one; decision 0015 records
// the conditional adoption.

// ErrHarnessNoCommit marks a loop that never committed inside
// its declared caps: a malformed generation, not a transport
// failure.
var ErrHarnessNoCommit = errors.New("harness loop did not commit")

const (
	harnessMaxTurns         = 12
	harnessMaxContinuations = 2
	harnessLoopTimeout      = 240 * time.Second
	harnessTurnTimeout      = 90 * time.Second
	harnessTemperature      = 0.3
	harnessMaxTokens        = 5000
)

// harnessDraft is the complete session the model builds through
// tools, composed of the pipeline node result types so the
// deterministic downstream reads it exactly as it reads node
// outputs.
type harnessDraft struct {
	Strategy  pipeline.Strategy          `json:"strategy"`
	Selection pipeline.ExerciseSelection `json:"selection"`
	Load      pipeline.LoadProgramming   `json:"load"`
	Copy      pipeline.CreativeCopy      `json:"copy"`
}

// harnessEnv is the loop environment: the request and the
// decision-model precompute, identical to what the DAG nodes
// read.
type harnessEnv struct {
	req               TrainingGenerationRequest
	health            pipeline.HealthAssessment
	history           pipeline.HistoryAnalysis
	constraints       pipeline.ConstraintExtraction
	targeting         pipeline.MuscleTargeting
	resolution        elementResolution
	feedback          muscleFeedback
	promptConstraints pipeline.PromptConstraints
	conflicts         []pipeline.ConflictRecord
	workDuration      int
	openerMinutes     int
	derivedSummary    string
	effectivePatterns []string
	requestedMuscles  []string
	inferredMuscles   []string
	tracker           *KnowledgeTracker
}

// harnessTraceEntry is one recorded tool exchange of the loop,
// persisted on the harness step so the trajectory shows what
// the model searched, priced, validated, and committed.
type harnessTraceEntry struct {
	Turn      int    `json:"turn"`
	Tool      string `json:"tool"`
	Arguments string `json:"arguments,omitempty"`
	Result    string `json:"result,omitempty"`
}

// harnessStats is the loop telemetry one attempt reports.
type harnessStats struct {
	Model         string
	Turns         int
	Continuations int
	ToolCalls     map[string]int
	ValidateCalls int
	Violations    int
	ToolErrors    int
	Committed     bool
	Usage         model.LLMUsage
	LatencyMs     int64
	Trace         []harnessTraceEntry
}

// harnessResult is one committed loop outcome.
type harnessResult struct {
	Draft  harnessDraft
	System string
	User   string
	Stats  harnessStats
}

func (env *harnessEnv) methodologyByID(id string) *model.Methodology {
	for i := range env.req.Methodologies {
		if env.req.Methodologies[i].ID == id {
			return &env.req.Methodologies[i]
		}
	}
	if env.req.Methodology != nil && env.req.Methodology.ID == id {
		return env.req.Methodology
	}
	return nil
}

func (env *harnessEnv) exercisesByID() map[string]model.Exercise {
	byID := map[string]model.Exercise{}
	for _, pool := range [][]model.Exercise{
		env.req.WorkExercises, env.req.WarmupExercises, env.req.CooldownExercises,
		env.req.ElementCatalog, env.req.PinnedExercises,
	} {
		for _, ex := range pool {
			if _, known := byID[ex.ID]; !known {
				byID[ex.ID] = ex
			}
		}
	}
	return byID
}

// slotPlan mirrors the post-strategy budget computation for one
// methodology candidate: priced slots, targeted flag, shape
// rounding, reservation plan. Validate reads it; the downstream
// recomputes it identically after commit.
func (env *harnessEnv) slotPlan(methodology *model.Methodology) (int, []pipeline.ReservationRecord, bool) {
	selectionBudget := pricedSlotBudget(env.workDuration, methodology.GetWork().SlotPace)
	slotCount := selectionBudget.count()
	if slotCount == 0 {
		_, slotCount = exerciseCountBand(methodology, env.workDuration)
	}
	targeted := len(env.req.Muscles) > 0 && len(env.req.Muscles) < len(sevenGroups)
	switch env.promptConstraints.SubsetMode {
	case "exclusive":
		targeted = true
	case "emphasis":
		targeted = false
	}
	if cap := env.promptConstraints.Cap("exercises"); cap > 0 && cap < slotCount {
		slotCount = cap
	}
	// the budget never prices more distinct stations than the
	// servable pool holds (cycle 071), and when the feasible
	// block falls below the declared minimum the session is
	// one feasible block repeated, so the budget caps there
	// instead of pricing stations no valid block can hold
	// (cycle 074). The cap lands before whole-block rounding
	// on the effective shape, and the opener pin rides
	// outside both.
	effective, pool, _ := env.effectiveWork(methodology)
	_, feasible := env.shapePool(methodology)
	capValue := pool
	if feasible > 0 && feasible < capValue {
		capValue = feasible
	}
	if capValue > 0 && capValue < methodology.GetWork().ActivitiesPerBlock.Min {
		if slotCount > capValue {
			slotCount = capValue
		}
	} else if pool > 0 && slotCount > pool {
		slotCount = pool
	}
	slotCount = shapeSlotCount(slotCount, effective)
	weeklySeries := env.feedback.weeklySeries
	if weeklySeries == nil {
		weeklySeries = weeklyFractionalSeries(env.req.RecentTrainings,
			recentCatalogOrPool(env.req), env.req.RecentFeedback, clock.Now())
	}
	reservationPlan := planReservation(reservationInput{
		targeting:        env.targeting,
		userMuscles:      env.req.Muscles,
		requestedMuscles: env.requestedMuscles,
		inferredMuscles:  env.inferredMuscles,
		durationMinutes:  env.workDuration,
		targeted:         targeted,
		slotCount:        slotCount,
		weeklySeries:     weeklySeries,
		restMuscles:      env.feedback.rest,
		emphasis:         env.feedback.emphasis,
		subset:           env.promptConstraints.ExclusiveSubset(),
	})
	return slotCount, reservationPlan, targeted
}

func (env *harnessEnv) loadTargets(selection pipeline.ExerciseSelection, methodology *model.Methodology) []pipeline.LoadTarget {
	return loadTargetsFor(env.req, selection, env.history, methodology, env.exercisesByID(), env.feedback, env.resolution, env.effectivePatterns)
}

// targetDeviationReason names the declared brake covering an
// exercise (cycle 085), empty when none covers it: joint
// pain or recent-load caution on a primary muscle, a deload
// progression, or a health intensity modifier below 1. The
// reason downgrades a target deviation to a warning; without
// one the deviation violates.
func (env *harnessEnv) targetDeviationReason(ex model.Exercise) string {
	for _, muscle := range primaryMusclesOf(ex) {
		for _, pain := range env.feedback.jointPain {
			if pain == muscle {
				return "joint pain caution"
			}
		}
		for _, cautious := range env.feedback.loadCautious {
			if cautious == muscle {
				return "recent-load caution"
			}
		}
	}
	for _, progression := range env.history.Progressions {
		if progression.ExerciseID == ex.ID && progression.Action == "deload" {
			return "deload progression"
		}
	}
	if env.health.IntensityModifier > 0 && env.health.IntensityModifier < 1 {
		return "health intensity modifier"
	}
	return ""
}

type harnessValidateResult struct {
	Valid      bool           `json:"valid"`
	Violations []string       `json:"violations,omitempty"`
	Warnings   []string       `json:"warnings,omitempty"`
	Metrics    map[string]any `json:"metrics,omitempty"`
}

// validateDraft enforces the draft tool-side: pool membership,
// pins, contraindications, block shape, rests, prompt caps,
// priced loads, and scaled duration through the deterministic
// gate. Warnings inform; violations block commit.
func (env *harnessEnv) validateDraft(draft harnessDraft) harnessValidateResult {
	result := harnessValidateResult{Metrics: map[string]any{}}
	violate := func(format string, args ...any) {
		result.Violations = append(result.Violations, fmt.Sprintf(format, args...))
	}
	warn := func(format string, args ...any) {
		result.Warnings = append(result.Warnings, fmt.Sprintf(format, args...))
	}
	methodology := env.methodologyByID(draft.Strategy.Methodology)
	if methodology == nil {
		violate("unknown methodology %q", draft.Strategy.Methodology)
		result.Valid = false
		return result
	}
	if env.req.Methodology != nil && draft.Strategy.Methodology != env.req.Methodology.ID {
		violate("methodology is preselected as %s, draft chose %s", env.req.Methodology.ID, draft.Strategy.Methodology)
	}
	for _, target := range []struct{ name, value string }{
		{"volume_target", draft.Strategy.VolumeTarget},
		{"intensity_target", draft.Strategy.IntensityTarget},
	} {
		if target.value != "low" && target.value != "moderate" && target.value != "high" {
			violate("strategy %s %q is not low, moderate, or high", target.name, target.value)
		}
	}
	if strings.TrimSpace(draft.Strategy.Summary) == "" ||
		strings.TrimSpace(draft.Selection.Summary) == "" ||
		strings.TrimSpace(draft.Load.Summary) == "" {
		violate("strategy, selection, and load summaries are required")
	}
	byID := env.exercisesByID()
	phasePool := map[string]map[string]bool{"work": {}, "warmup": {}, "cooldown": {}}
	for _, ex := range env.req.WorkExercises {
		phasePool["work"][ex.ID] = true
	}
	for _, ex := range env.req.WarmupExercises {
		phasePool["warmup"][ex.ID] = true
	}
	for _, ex := range env.req.CooldownExercises {
		phasePool["cooldown"][ex.ID] = true
	}
	selected := map[string]string{}
	workSelected := 0
	for _, sel := range draft.Selection.Exercises {
		if _, dup := selected[sel.ExerciseID]; dup {
			violate("duplicate selection %s", sel.ExerciseID)
		}
		selected[sel.ExerciseID] = sel.Phase
		pool, knownPhase := phasePool[sel.Phase]
		if !knownPhase {
			violate("selection %s has unknown phase %q", sel.ExerciseID, sel.Phase)
			continue
		}
		if !pool[sel.ExerciseID] {
			if _, known := byID[sel.ExerciseID]; known {
				violate("selection %s is not in the %s pool", sel.ExerciseID, sel.Phase)
			} else {
				violate("unknown exercise id %s", sel.ExerciseID)
			}
		}
		if sel.Phase == "work" {
			workSelected++
		}
		if env.req.SkipWarmupCooldown && sel.Phase != "work" {
			violate("warmup/cooldown disabled but selection %s is %s", sel.ExerciseID, sel.Phase)
		}
	}
	if workSelected == 0 {
		violate("no work exercises selected")
	}
	slotCount, reservationPlan, _ := env.slotPlan(methodology)
	result.Metrics["slot_count"] = slotCount
	result.Metrics["work_selected"] = workSelected
	if slotCount > 0 && workSelected != slotCount && workSelected != slotCount+openerSlot(env.resolution) {
		warn("work selection holds %d exercises, priced slot budget is %d (opener pin rides outside)", workSelected, slotCount)
	}
	var reservedUncovered []string
	for _, slot := range reservationPlan {
		if slot.Muscle == "" {
			continue
		}
		covered := false
		for _, sel := range draft.Selection.Exercises {
			if sel.Phase != "work" {
				continue
			}
			if ex, known := byID[sel.ExerciseID]; known {
				for _, muscle := range primaryMusclesOf(ex) {
					if muscle == slot.Muscle {
						covered = true
					}
				}
			}
		}
		if !covered {
			reservedUncovered = append(reservedUncovered, slot.Muscle+" ("+slot.Reason+")")
		}
	}
	if len(reservedUncovered) > 0 {
		result.Metrics["reserved_uncovered"] = reservedUncovered
		warn("reserved coverage slots uncovered: %s; finalization injects a fill for each, so select a primary exercise for every reserved muscle and program it in a valid block", strings.Join(reservedUncovered, ", "))
	}
	var primariesUncovered []string
	for _, muscle := range env.targeting.PrimaryMuscles {
		covered := false
		for _, sel := range draft.Selection.Exercises {
			if sel.Phase != "work" {
				continue
			}
			if ex, known := byID[sel.ExerciseID]; known {
				for _, primary := range primaryMusclesOf(ex) {
					if primary == muscle {
						covered = true
					}
				}
			}
		}
		if !covered {
			primariesUncovered = append(primariesUncovered, muscle)
		}
	}
	if len(primariesUncovered) > 0 {
		result.Metrics["primaries_uncovered"] = primariesUncovered
	}

	targets := env.loadTargets(draft.Selection, methodology)
	targetByID := map[string]pipeline.LoadTarget{}
	for _, target := range targets {
		targetByID[target.ExerciseID] = target
	}
	validModifiers := map[string]bool{}
	var validModifierIDs []string
	for _, mod := range env.req.Modifiers {
		if !validModifiers[mod.ID] {
			validModifiers[mod.ID] = true
			validModifierIDs = append(validModifierIDs, mod.ID)
		}
	}
	// stations validate already flagged for a dose-mode fact:
	// the gate report of the same fact is suppressed below, so
	// one fact draws one violation (cycle 074).
	modeFlagged := map[string]bool{}
	workInRoutines := map[string]bool{}
	programmed := map[string]bool{}
	for _, routine := range draft.Load.Routines {
		if routine.Type != "work" && routine.Type != "warmup" && routine.Type != "cooldown" {
			violate("unknown routine type %q", routine.Type)
		}
		if env.req.SkipWarmupCooldown && routine.Type != "work" {
			violate("warmup/cooldown disabled but routine %s present", routine.Type)
		}
		if routine.Rest < 0 {
			violate("routine %s carries a negative rest", routine.Type)
		}
		for _, block := range routine.Blocks {
			if block.Repeats < 1 {
				violate("block in %s repeats %d times", routine.Type, block.Repeats)
			}
			if block.Rest < 0 {
				violate("block in %s carries a negative rest", routine.Type)
			}
			if len(block.Activities) == 0 {
				violate("block in %s holds no activities", routine.Type)
			}
			for _, activity := range block.Activities {
				ex, known := byID[activity.ExerciseID]
				if !known {
					violate("unknown exercise id %s in load", activity.ExerciseID)
					continue
				}
				if programmed[activity.ExerciseID] {
					violate("duplicate load activity %s", activity.ExerciseID)
				}
				programmed[activity.ExerciseID] = true
				if phase, isSelected := selected[activity.ExerciseID]; !isSelected {
					violate("load activity %s was not selected", activity.ExerciseID)
				} else if phase != routine.Type {
					violate("load activity %s selected as %s but programmed in %s", activity.ExerciseID, phase, routine.Type)
				}
				if routine.Type == "work" {
					workInRoutines[activity.ExerciseID] = true
				}
				if activity.Reps < 0 || activity.Duration < 0 || activity.WeightKg < 0 || activity.Rest < 0 {
					violate("activity %s carries a negative dose, load, or rest", activity.ExerciseID)
				}
				if (activity.Reps > 0) == (activity.Duration > 0) {
					violate("activity %s must carry exactly one of reps or duration", activity.ExerciseID)
				}
				switch ex.Mode {
				case "reps":
					if activity.Duration > 0 {
						modeFlagged[activity.ExerciseID] = true
						violate("activity %s is reps-only but programmed with duration", activity.ExerciseID)
					}
				case "duration":
					if activity.Reps > 0 {
						modeFlagged[activity.ExerciseID] = true
						violate("activity %s is timer-only but programmed with reps", activity.ExerciseID)
					}
				}
				for _, modifier := range activity.Modifiers {
					if !validModifiers[modifier] {
						if len(validModifierIDs) == 0 {
							violate("activity %s carries unknown modifier %q: "+
								"no modifier IDs are valid for this session, emit []",
								activity.ExerciseID, modifier)
						} else {
							violate("activity %s carries unknown modifier %q: "+
								"valid modifiers: %s",
								activity.ExerciseID, modifier,
								strings.Join(validModifierIDs, ", "))
						}
					}
				}
				if target, priced := targetByID[activity.ExerciseID]; priced && routine.Type == "work" {
					// the priced target binds (cycle 085): a
					// draft off target beyond half the class
					// rounding unit violates, so the model
					// corrects through validate feedback
					// instead of serving a silent deviation.
					// A declared brake reason covering the
					// exercise warns only: joint pain,
					// recent-load caution, a deload
					// progression, or a health intensity
					// modifier below 1.
					tolerance := 0.01
					for _, class := range env.req.LoadClasses {
						if class.ID == target.ClassID && class.RoundingKg > 0 {
							tolerance = class.RoundingKg/2 + 0.01
						}
					}
					if target.WeightKg > 0 &&
						math.Abs(activity.WeightKg-target.WeightKg) > tolerance {
						if reason := env.targetDeviationReason(ex); reason != "" {
							warn("activity %s weight %gkg differs from priced target %gkg (%s)", activity.ExerciseID, activity.WeightKg, target.WeightKg, reason)
						} else {
							violate("activity %s weight %gkg differs from priced target %gkg: program the priced target exactly, or declare the brake reason in the load summary", activity.ExerciseID, activity.WeightKg, target.WeightKg)
						}
					}
					if target.WeightKg == 0 && target.Reps > 0 &&
						activity.Reps > 0 && activity.Reps < target.Reps {
						if reason := env.targetDeviationReason(ex); reason != "" {
							warn("activity %s reps %d below priced target %d reps (%s)", activity.ExerciseID, activity.Reps, target.Reps, reason)
						} else {
							violate("activity %s reps %d below priced target %d reps: program the priced target exactly", activity.ExerciseID, activity.Reps, target.Reps)
						}
					}
				} else if activity.WeightKg > 0 && !env.resolution.pinIDs()[activity.ExerciseID] {
					violate("invented load: activity %s carries %gkg with no priced load target; call price_load or emit weight_kg 0", activity.ExerciseID, activity.WeightKg)
				}
			}
		}
	}
	if len(workInRoutines) == 0 {
		violate("no work activities programmed")
	}
	if strings.TrimSpace(draft.Copy.Name) == "" || strings.TrimSpace(draft.Copy.Description) == "" {
		violate("copy name and description are required")
	}

	// the deterministic gate on the finalized artifact: the
	// same shared finalization production runs after commit
	// (reservation fills, survival, filters, scaling, service
	// normalization), so a violation finalization creates --
	// a survival block outside the declared repeats, say --
	// surfaces here, where the model can still fix the draft
	// by covering the reserved muscle itself.
	finalized, finalizeErr := env.finalizeDraft(draft)
	if finalizeErr != nil {
		violate("finalization: %s", finalizeErr.Error())
	} else {
		// the gate judges the effective shape (cycle 071):
		// the declared range capped at the servable pool,
		// repeats widened when the pool fell below the
		// declared minimum, prompt caps intersected after.
		work, pool, _ := env.effectiveWork(methodology)
		_, feasible := env.shapePool(methodology)
		result.Metrics["servable_pool"] = pool
		result.Metrics["feasible_block"] = feasible
		result.Metrics["effective_activities_per_block"] = fmt.Sprintf(
			"%d-%d", work.ActivitiesPerBlock.Min, work.ActivitiesPerBlock.Max)
		result.Metrics["effective_repeats"] = fmt.Sprintf(
			"%d-%d", work.Repeats.Min, work.Repeats.Max)
		available := make([]string, 0, len(env.req.WorkExercises))
		for _, ex := range env.req.WorkExercises {
			available = append(available, ex.Name)
		}
		gate := DeterministicGate(JudgeInput{
			Request:                 env.req.UserPrompt,
			GymPrompt:               env.req.GymPrompt,
			Conditions:              ConditionsText(env.req.Profiles),
			DurationMinutes:         env.req.Duration,
			Training:                finalized.Training,
			Exercises:               byID,
			EquipmentIDs:            env.req.EquipmentIDs,
			Elements:                finalized.Selection.Elements,
			Conflicts:               finalized.Conflicts,
			Constraints:             env.promptConstraints,
			DecisionReasons:         finalized.FeedbackReasons,
			ContraindicatedPatterns: env.effectivePatterns,
			Accommodations:          env.constraints.Accommodations,
			CardioWorkAllowed:       work.AllowsCardioWork,
			MobilityOnly:            work.MobilityOnly,
			LoadedMobilityAllowed:   work.AllowsLoadedMobilityWork,
			LoadKind:                work.Load.Kind,
			LoadTargets:             finalized.LoadTargets,
			MinCompoundRestSeconds:  work.MinCompoundRestSeconds,
			RestStepSeconds:         work.RestStepSeconds,
			ActivitiesPerBlock:      work.ActivitiesPerBlock,
			BlockRepeats:            intersectedBlockRepeats(work, env.promptConstraints),
			SelectionSummary:        finalized.Selection.Summary,
			Available:               available,
		})
		for _, violation := range gate.Violations {
			// dose-mode dedupe (cycle 074): a gate mode
			// mismatch on a station validate already flagged
			// locally is the same fact reported twice; a
			// mismatch finalization created has no local flag
			// and still surfaces.
			if strings.HasPrefix(violation, "mode_mismatch: exercise ") {
				rest := strings.TrimPrefix(violation, "mode_mismatch: exercise ")
				if id, _, found := strings.Cut(rest, " "); found && modeFlagged[id] {
					continue
				}
			}
			result.Violations = append(result.Violations, violation)
		}
		result.Metrics["coverage_groups"] = gate.CoverageGroups
		result.Metrics["coverage_fractional"] = gate.CoverageFractional
		result.Metrics["finalized_slot_count"] = finalized.SlotCount
		durationSeconds := finalized.Training.CalculateDuration()
		result.Metrics["duration_seconds_scaled"] = durationSeconds
		result.Metrics["requested_minutes"] = env.req.Duration
		if env.req.Duration > 0 {
			deviation := math.Abs(float64(durationSeconds)-float64(env.req.Duration*60)) / float64(env.req.Duration*60)
			result.Metrics["duration_deviation"] = deviation
			if deviation > 0.15 {
				violate("duration %ds after finalization deviates %.0f%% from requested %d minutes (tolerance 15%%)", durationSeconds, deviation*100, env.req.Duration)
			}
		}
	}
	sort.Strings(result.Violations)
	result.Violations = dedupeStrings(result.Violations)
	result.Valid = len(result.Violations) == 0
	return result
}

func intersectedBlockRepeats(work model.MethodologyWork, constraints pipeline.PromptConstraints) model.CountRange {
	repeats, _ := intersectRepeatsRange(work.Repeats, constraints)
	return repeats
}

type harnessSearchArgs struct {
	Muscle      string `json:"muscle"`
	Phase       string `json:"phase"`
	Methodology string `json:"methodology"`
	Limit       int    `json:"limit"`
}

type harnessSearchRow struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Primary    []string `json:"primary,omitempty"`
	Secondary  []string `json:"secondary,omitempty"`
	Equipment  []string `json:"equipment,omitempty"`
	Mode       string   `json:"mode,omitempty"`
	Type       string   `json:"type,omitempty"`
	Pattern    []string `json:"pattern,omitempty"`
	Difficulty int      `json:"difficulty"`
	Loadable   bool     `json:"loadable,omitempty"`
	Pin        bool     `json:"pin,omitempty"`
	Favorite   bool     `json:"favorite,omitempty"`
	Recent     bool     `json:"recent,omitempty"`
}

// servableWorkPool is the one servable work pool of the loop
// (cycle 071): methodology cardio and mobility admission, the
// prompt subset, the avoid list, exclusions, contraindicated
// patterns, and rested primaries filtered out, pins always
// admitted. Search reads it for the work phase and the
// effective block shape caps on it, so the pool the model
// sees and the pool the shape reads are the same set by
// construction, never two definitions. A nil methodology
// applies no admission filter, as a methodology-less search
// does.
func (env *harnessEnv) servableWorkPool(methodology *model.Methodology) []model.Exercise {
	return env.servablePool(methodology, env.req.WorkExercises, "")
}

// servablePool is servableWorkPool over one candidate pool with
// one dimension relaxed (cycle 077): the pool-empty diagnosis
// counts every relaxation through the identical predicates
// search and shape read, over the retrieved pool for the
// servable dimensions and over catalog candidates for the
// retrieval dimensions. An empty relax dimension applies
// every predicate.
func (env *harnessEnv) servablePool(methodology *model.Methodology, pool []model.Exercise, relax string) []model.Exercise {
	pins := env.resolution.pinIDs()
	if methodology != nil && relax != "methodology" {
		pool = filterUnrequestedCardioWork(pool, methodology, false, pins)
		pool = filterMobilityWorkPool(pool, methodology, false, pins)
	}
	if relax != "subset" {
		pool = filterWorkPoolToSubset(pool, env.promptConstraints, pins)
	}
	avoid := make(map[string]bool, len(env.history.AvoidExercises))
	for _, id := range env.history.AvoidExercises {
		avoid[id] = true
	}
	servable := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if !pins[ex.ID] && ((relax != "avoid" && avoid[ex.ID]) ||
			(relax != "exclusions" && env.resolution.excludedStation(ex)) ||
			(relax != "contraindications" && matchesContraindicatedPattern(ex, env.effectivePatterns)) ||
			(relax != "rested" && trainsRestedPrimary(ex, env.feedback.rest))) {
			continue
		}
		servable = append(servable, ex)
	}
	return servable
}

// shapePoolSize counts the distinct servable work stations
// the block shape caps on (cycle 071): a pinned opener sits
// outside the shape in its own block, so it never counts;
// non-opener pins count, admitted by search even when
// contraindicated. Favorites outside the work pool never
// count: validate admits only pool selections, so a favorite
// the pool does not carry can never become a station.
func (env *harnessEnv) shapePoolSize(methodology *model.Methodology) int {
	pool, _ := env.shapePool(methodology)
	return pool
}

// shapePool counts the distinct servable work stations the
// block shape caps on and the largest block the pattern rules
// admit from them (cycle 074): a pinned opener sits outside
// the shape in its own block, so it never counts; non-opener
// pins count, admitted by search even when contraindicated,
// and a pinned compound station counts as the first of its
// pattern in the feasible size.
func (env *harnessEnv) shapePool(methodology *model.Methodology) (int, int) {
	opener := env.resolution.openerPinIDs()
	seen := map[string]bool{}
	var stations []model.Exercise
	for _, ex := range env.servableWorkPool(methodology) {
		if !opener[ex.ID] && !seen[ex.ID] {
			seen[ex.ID] = true
			stations = append(stations, ex)
		}
	}
	feasible := feasibleBlockSize(stations,
		len(env.effectivePatterns) > 0, env.resolution.pinIDs())
	return len(stations), feasible
}

// effectiveWork pairs the declared work record with the
// shape pool: the effective shape every surface reads, capped
// on the smaller of the pool size and the feasible block
// size (cycle 074), the pool size, and whether it capped.
func (env *harnessEnv) effectiveWork(methodology *model.Methodology) (model.MethodologyWork, int, bool) {
	if methodology == nil {
		return model.MethodologyWork{}, 0, false
	}
	pool, feasible := env.shapePool(methodology)
	capValue := pool
	if feasible > 0 && feasible < capValue {
		capValue = feasible
	}
	work, capped := effectiveBlockShape(methodology.GetWork(), capValue)
	return work, pool, capped
}

// searchExercises returns only the servable pool: methodology
// admission, prompt subset, avoid list, exclusions,
// contraindications, and rested primaries filtered out, pins
// always admitted. The model can only select what search
// returns and validate re-checks membership.
func (env *harnessEnv) searchExercises(args harnessSearchArgs) (any, error) {
	phase := args.Phase
	if phase == "" {
		phase = "work"
	}
	if phase != "work" && phase != "warmup" && phase != "cooldown" {
		return nil, fmt.Errorf("unknown phase %q", args.Phase)
	}
	if args.Limit < 0 || args.Limit > 80 {
		return nil, fmt.Errorf("limit %d out of range 1-80", args.Limit)
	}
	pins := env.resolution.pinIDs()
	var pool []model.Exercise
	if phase == "work" {
		var methodology *model.Methodology
		if args.Methodology != "" {
			methodology = env.methodologyByID(args.Methodology)
			if methodology == nil {
				return nil, fmt.Errorf("unknown methodology %q", args.Methodology)
			}
		}
		pool = env.servableWorkPool(methodology)
	} else {
		if phase == "warmup" {
			pool = env.req.WarmupExercises
		} else {
			pool = env.req.CooldownExercises
		}
		avoid := make(map[string]bool, len(env.history.AvoidExercises))
		for _, id := range env.history.AvoidExercises {
			avoid[id] = true
		}
		servable := make([]model.Exercise, 0, len(pool))
		for _, ex := range pool {
			if !pins[ex.ID] && (avoid[ex.ID] || env.resolution.excludedStation(ex) ||
				matchesContraindicatedPattern(ex, env.effectivePatterns)) {
				continue
			}
			servable = append(servable, ex)
		}
		pool = servable
	}
	favorites := map[string]bool{}
	for _, ex := range env.req.FavoriteExercises {
		favorites[ex.ID] = true
	}
	recent := map[string]bool{}
	for _, id := range env.req.RecentExerciseIDs {
		recent[id] = true
	}
	rows := []harnessSearchRow{}
	for _, ex := range pool {
		if args.Muscle != "" {
			match := false
			for _, muscle := range ex.Muscles {
				if muscle == args.Muscle {
					match = true
				}
			}
			if !match {
				continue
			}
		}
		rows = append(rows, harnessSearchRow{
			ID: ex.ID, Name: ex.Name,
			Primary: primaryMusclesOf(ex), Secondary: secondaryMusclesOf(ex),
			Equipment: ex.Equipment, Mode: ex.Mode, Type: ex.Type,
			Pattern: ex.MovementPattern, Difficulty: ex.Difficulty,
			Loadable: ex.Loadable, Pin: pins[ex.ID],
			Favorite: favorites[ex.ID], Recent: recent[ex.ID],
		})
	}
	// favorite-first inside the muscle filter (cycle 084), so
	// truncation never cuts a servable favorite behind equal
	// alternatives; pins stay ahead, the explicit ask outranks
	// the standing preference. Stable: pool order stands
	// inside each tier.
	sort.SliceStable(rows, func(i, j int) bool {
		rank := func(row harnessSearchRow) int {
			switch {
			case row.Pin:
				return 0
			case row.Favorite:
				return 1
			default:
				return 2
			}
		}
		return rank(rows[i]) < rank(rows[j])
	})
	limit := args.Limit
	if limit <= 0 {
		limit = 60
	}
	servable := len(rows)
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return map[string]any{
		"phase": phase, "servable": servable, "returned": len(rows), "exercises": rows,
	}, nil
}

func secondaryMusclesOf(ex model.Exercise) []string {
	return []string(ex.SecondaryMuscles)
}

type harnessPriceArgs struct {
	ExerciseIDs []string `json:"exercise_ids"`
	Methodology string   `json:"methodology"`
}

// priceLoad returns the exact load targets for the named
// exercises; unpriced exercises carry the rule, never an
// invented number.
func (env *harnessEnv) priceLoad(args harnessPriceArgs) (any, error) {
	methodology := env.methodologyByID(args.Methodology)
	if methodology == nil {
		return nil, fmt.Errorf("unknown methodology %q", args.Methodology)
	}
	byID := env.exercisesByID()
	seen := map[string]bool{}
	var ids []string
	for _, id := range args.ExerciseIDs {
		if _, known := byID[id]; !known {
			return nil, fmt.Errorf("unknown exercise id %s", id)
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	selection := pipeline.ExerciseSelection{}
	for _, id := range ids {
		selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{ExerciseID: id, Phase: "work"})
	}
	targets := env.loadTargets(selection, methodology)
	priced := map[string]bool{}
	for _, target := range targets {
		priced[target.ExerciseID] = true
	}
	type unpricedRow struct {
		ExerciseID string `json:"exercise_id"`
		Loadable   bool   `json:"loadable"`
		Mode       string `json:"mode"`
		Rule       string `json:"rule"`
	}
	unpriced := []unpricedRow{}
	for _, id := range ids {
		if !priced[id] {
			ex := byID[id]
			unpriced = append(unpriced, unpricedRow{
				ExerciseID: id, Loadable: ex.Loadable, Mode: ex.Mode,
				Rule: "no priced target: emit weight_kg 0 (self-selected load, never invent kilograms)",
			})
		}
	}
	return map[string]any{
		"methodology": methodology.ID,
		"load_kind":   methodology.GetWork().Load.Kind,
		"targets":     targets,
		"unpriced":    unpriced,
	}, nil
}

// harnessToolDefinitions declares the four generic tools. The
// draft schema mirrors the pipeline node result types; the
// server decodes strictly and validate enforces semantics.
// The modifier vocabulary is closed in the schema (cycle
// 074): the valid IDs the request carries, retrieved from
// knowledge and equipment data, are the enum; an empty
// vocabulary closes the array at zero items, because an
// empty JSON Schema enum is not a valid schema and the
// closed meaning is the same: emit [].
func harnessToolDefinitions(modifiers []model.Modifier) []ToolDefinition {
	str := map[string]any{"type": "string"}
	strArr := map[string]any{"type": "array", "items": str}
	var modifierIDs []string
	seenModifier := map[string]bool{}
	for _, mod := range modifiers {
		if !seenModifier[mod.ID] {
			seenModifier[mod.ID] = true
			modifierIDs = append(modifierIDs, mod.ID)
		}
	}
	modifierSchema := map[string]any{
		"type":        "array",
		"description": "no modifier IDs are valid for this session: emit []",
		"maxItems":    0,
		"items":       str,
	}
	if len(modifierIDs) > 0 {
		modifierSchema = map[string]any{
			"type":        "array",
			"description": "only these modifier IDs, usually []",
			"items":       map[string]any{"type": "string", "enum": modifierIDs},
		}
	}
	obj := func(props map[string]any, required ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema
	}
	activity := obj(map[string]any{
		"exercise_id": str,
		"reps":        map[string]any{"type": "integer"},
		"duration":    map[string]any{"type": "integer", "description": "seconds"},
		"weight_kg":   map[string]any{"type": "number"},
		"rest":        map[string]any{"type": "integer", "description": "seconds"},
		"modifiers":   modifierSchema,
	}, "exercise_id", "reps", "duration", "weight_kg", "rest", "modifiers")
	draft := obj(map[string]any{
		"strategy": obj(map[string]any{
			"methodology":        str,
			"methodology_reason": str,
			"volume_target":      map[string]any{"type": "string", "enum": []string{"low", "moderate", "high"}},
			"intensity_target":   map[string]any{"type": "string", "enum": []string{"low", "moderate", "high"}},
			"summary":            str,
		}, "methodology", "volume_target", "intensity_target", "summary"),
		"selection": obj(map[string]any{
			"exercises": map[string]any{"type": "array", "items": obj(map[string]any{
				"exercise_id": str, "rationale": str,
				"phase": map[string]any{"type": "string", "enum": []string{"warmup", "work", "cooldown"}},
			}, "exercise_id", "phase")},
			"excluded": map[string]any{"type": "array", "items": obj(map[string]any{
				"exercise_id": str, "reason": str,
			}, "exercise_id", "reason")},
			"summary": str,
		}, "exercises", "summary"),
		"load": obj(map[string]any{
			"routines": map[string]any{"type": "array", "items": obj(map[string]any{
				"type": map[string]any{"type": "string", "enum": []string{"warmup", "work", "cooldown"}},
				"rest": map[string]any{"type": "integer"},
				"blocks": map[string]any{"type": "array", "items": obj(map[string]any{
					"activities": map[string]any{"type": "array", "items": activity},
					"repeats":    map[string]any{"type": "integer"},
					"rest":       map[string]any{"type": "integer"},
				}, "activities", "repeats", "rest")},
			}, "type", "blocks", "rest")},
			"summary": str,
		}, "routines", "summary"),
		"copy": obj(map[string]any{"name": str, "description": str}, "name", "description"),
	}, "strategy", "selection", "load", "copy")
	return []ToolDefinition{
		{
			Name:        "search_exercises",
			Description: "Search the servable exercise pool for one phase. Only returned ids may be selected. Filter by muscle and methodology; limit defaults to 60, max 80.",
			Parameters: obj(map[string]any{
				"muscle":      str,
				"phase":       map[string]any{"type": "string", "enum": []string{"work", "warmup", "cooldown"}},
				"methodology": str,
				"limit":       map[string]any{"type": "integer"},
			}),
		},
		{
			Name:        "price_load",
			Description: "Price exact load targets for exercise ids under one methodology. Unpriced exercises must carry weight_kg 0.",
			Parameters: obj(map[string]any{
				"exercise_ids": strArr,
				"methodology":  str,
			}, "exercise_ids", "methodology"),
		},
		{
			Name:        "validate",
			Description: "Validate a complete draft against the deterministic gate. Returns violations to fix and warnings. Only a zero-violation draft can commit.",
			Parameters:  obj(map[string]any{"draft": draft}, "draft"),
		},
		{
			Name:        "commit",
			Description: "Commit the last validated zero-violation draft and finish.",
			Parameters:  obj(map[string]any{}),
		},
	}
}

// harnessToolState is the server-side draft state of one loop.
type harnessToolState struct {
	env         *harnessEnv
	stored      *harnessDraft
	storedValid bool
	stats       *harnessStats
}

func decodeToolArgs(raw string, target any) error {
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

// execute runs one tool call and renders its result. Tool
// errors return as results so the model can correct itself
// inside the turn cap; commit reports through committed.
func (state *harnessToolState) execute(call ToolCall) (string, bool) {
	state.stats.ToolCalls[call.Name]++
	fail := func(err error) (string, bool) {
		state.stats.ToolErrors++
		return mustToolJSON(map[string]any{"error": err.Error()}), false
	}
	switch call.Name {
	case "search_exercises":
		var args harnessSearchArgs
		if err := decodeToolArgs(call.Arguments, &args); err != nil {
			return fail(err)
		}
		result, err := state.env.searchExercises(args)
		if err != nil {
			return fail(err)
		}
		return mustToolJSON(result), false
	case "price_load":
		var args harnessPriceArgs
		if err := decodeToolArgs(call.Arguments, &args); err != nil {
			return fail(err)
		}
		result, err := state.env.priceLoad(args)
		if err != nil {
			return fail(err)
		}
		return mustToolJSON(result), false
	case "validate":
		var args struct {
			Draft harnessDraft `json:"draft"`
		}
		if err := decodeToolArgs(call.Arguments, &args); err != nil {
			return fail(err)
		}
		result := state.env.validateDraft(args.Draft)
		state.stats.ValidateCalls++
		state.stats.Violations += len(result.Violations)
		draft := args.Draft
		state.stored = &draft
		state.storedValid = result.Valid
		return mustToolJSON(result), false
	case "commit":
		var args struct{}
		if err := decodeToolArgs(call.Arguments, &args); err != nil {
			return fail(err)
		}
		if state.stored == nil {
			return fail(fmt.Errorf("no validated draft stored: call validate first"))
		}
		if !state.storedValid {
			return fail(fmt.Errorf("last validated draft has violations: fix them and validate again"))
		}
		state.stats.Committed = true
		return mustToolJSON(map[string]any{"committed": true}), true
	default:
		return fail(fmt.Errorf("unknown tool %q", call.Name))
	}
}

func mustToolJSON(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `{"error":"tool result encoding failed"}`
	}
	return string(encoded)
}

// traceResult compacts a tool result for the trajectory: the
// validate verdict whole, search and price as counts.
func traceResult(tool, result string) string {
	switch tool {
	case "search_exercises":
		var parsed struct {
			Phase    string `json:"phase"`
			Servable int    `json:"servable"`
			Returned int    `json:"returned"`
		}
		if json.Unmarshal([]byte(result), &parsed) == nil && parsed.Phase != "" {
			return fmt.Sprintf("phase=%s servable=%d returned=%d", parsed.Phase, parsed.Servable, parsed.Returned)
		}
	case "price_load":
		var parsed struct {
			Targets  []json.RawMessage `json:"targets"`
			Unpriced []json.RawMessage `json:"unpriced"`
		}
		if json.Unmarshal([]byte(result), &parsed) == nil {
			return fmt.Sprintf("targets=%d unpriced=%d", len(parsed.Targets), len(parsed.Unpriced))
		}
	}
	return truncateText(result, 4000)
}

// contextPrompt renders the loop system and user prompts from
// the dedicated qtpl template; the data sections are the
// decision-model precompute and knowledge rules, rendered from
// the same objects the tools enforce.
func (env *harnessEnv) contextPrompt() (string, string) {
	req := env.req
	system := prompt.HarnessSystem(prompt.HarnessMethodologies(
		req.Methodology, req.Methodologies, methodologyCoverage(req.WorkExercises, req.Methodologies)))

	var typeLine strings.Builder
	if req.Type != "" {
		fmt.Fprintf(&typeLine, "Type: %s", req.Type)
		if len(req.Flags) > 0 {
			fmt.Fprintf(&typeLine, " flags: %s", strings.Join(req.Flags, ", "))
		}
	}
	var goals strings.Builder
	for _, goal := range req.Goals {
		fmt.Fprintf(&goals, "- %s: %s\n", goal.ID, goal.Description)
	}
	var notes strings.Builder
	for _, note := range []string{
		elementPromptNote(env.resolution, env.effectivePatterns),
		promptConstraintNote(env.promptConstraints),
		feedbackPromptNote(env.feedback),
		staleAnchorNote(env.history),
	} {
		if note != "" {
			notes.WriteString(note)
			notes.WriteString("\n")
		}
	}

	var precompute strings.Builder
	fmt.Fprintf(&precompute, "Health: volume modifier %.2f, intensity modifier %.2f. %s %s\n",
		env.health.VolumeModifier, env.health.IntensityModifier, env.health.Summary, env.health.Rationale)
	fmt.Fprintf(&precompute, "History: %s Facts: %s Avoid exercises: %s Recent session names (do not reuse): %s\n",
		env.history.Summary, historyFacts(env.history),
		strings.Join(env.history.AvoidExercises, ", "), strings.Join(env.history.RecentNames, "; "))
	fmt.Fprintf(&precompute, "Constraints: %s Contraindicated patterns: %s Accommodations: %s\n",
		env.constraints.Summary, strings.Join(env.effectivePatterns, ", "),
		strings.Join(env.constraints.Accommodations, "; "))
	fmt.Fprintf(&precompute, "Muscle targeting: primary %s; secondary %s; rest %s. %s %s\n",
		strings.Join(env.targeting.PrimaryMuscles, ", "),
		strings.Join(env.targeting.SecondaryMuscles, ", "),
		strings.Join(env.targeting.AvoidMuscles, ", "),
		env.targeting.Summary, env.targeting.Rationale)
	if len(env.targeting.Scores) > 0 {
		scores := make([]string, 0, len(env.targeting.Scores))
		for muscle, score := range env.targeting.Scores {
			scores = append(scores, fmt.Sprintf("%s=%.2f", muscle, score))
		}
		sort.Strings(scores)
		fmt.Fprintf(&precompute, "Targeting scores: %s\n", strings.Join(scores, ", "))
	}
	if len(req.Muscles) > 0 {
		fmt.Fprintf(&precompute, "User-selected muscles: %s\n", strings.Join(req.Muscles, ", "))
	}
	if len(req.FavoriteExercises) > 0 {
		names := make([]string, 0, len(req.FavoriteExercises))
		for _, ex := range req.FavoriteExercises {
			names = append(names, ex.Name+" ("+ex.ID+")")
		}
		fmt.Fprintf(&precompute, "Favorite exercises: %s\n", strings.Join(names, ", "))
	}
	if conditions := userConditionsText(req.Profiles); conditions != "" {
		fmt.Fprintf(&precompute, "Profile conditions: %s\n", conditions)
	}

	candidates := req.Methodologies
	if req.Methodology != nil {
		candidates = []model.Methodology{*req.Methodology}
	}
	var rules strings.Builder
	for i := range candidates {
		methodology := &candidates[i]
		declared := methodology.GetWork()
		work, pool, capped := env.effectiveWork(methodology)
		_, feasible := env.shapePool(methodology)
		slotCount, _, _ := env.slotPlan(methodology)
		fmt.Fprintf(&rules, "- %s: exercises_per_hour=%d-%d slot_count=%d block_shape=%v activities_per_block=%d-%d repeats=%d-%d servable_pool=%d feasible_block=%d rest_step_seconds=%d min_compound_rest_seconds=%d load_kind=%s rep_range=%d-%d difficulty=%d-%d cardio_work=%v mobility_only=%v loaded_mobility=%v",
			methodology.ID, methodology.GetExercisesPerHour().Min, methodology.GetExercisesPerHour().Max, slotCount,
			work.BlockShape, work.ActivitiesPerBlock.Min, work.ActivitiesPerBlock.Max,
			work.Repeats.Min, work.Repeats.Max, pool, feasible, work.RestStepSeconds, work.MinCompoundRestSeconds,
			work.Load.Kind, work.Load.RepRange.Min, work.Load.RepRange.Max,
			work.MinDifficulty, work.MaxDifficulty,
			work.AllowsCardioWork, work.MobilityOnly, work.AllowsLoadedMobilityWork)
		if capped {
			fmt.Fprintf(&rules, " declared_activities_per_block=%d-%d declared_repeats=%d-%d",
				declared.ActivitiesPerBlock.Min, declared.ActivitiesPerBlock.Max,
				declared.Repeats.Min, declared.Repeats.Max)
		}
		rules.WriteString("\n")
		if note := blockShapeSelectionNote(methodology, false, pool, feasible); note != "" {
			fmt.Fprintf(&rules, "  %s\n", note)
		}
	}

	var modifiers strings.Builder
	for _, mod := range req.Modifiers {
		fmt.Fprintf(&modifiers, "- %s patterns=%v antipatterns=%v\n",
			mod.ID, mod.Patterns, mod.Antipatterns)
	}
	if len(req.Modifiers) == 0 {
		// the empty vocabulary is declared, never omitted
		// (cycle 074): an absent section read as a free
		// vocabulary and the model invented modifier IDs.
		modifiers.WriteString("- none: no modifier IDs are valid " +
			"for this session; emit [] on every activity\n")
	}

	facts := req.Knowledge.FactsFor(pipeline.StepSelectExercises)
	if env.tracker != nil {
		env.tracker.injectFacts(pipeline.StepSelectExercises, facts)
	}
	language := "English"
	if len(req.Profiles) > 0 && req.Profiles[0].Language != "" {
		language = req.Profiles[0].Language
	}
	user := prompt.HarnessUser(req.Duration, env.workDuration, req.SkipWarmupCooldown,
		typeLine.String(), strings.TrimRight(goals.String(), "\n"), req.UserPrompt,
		env.derivedSummary, strings.TrimRight(notes.String(), "\n"), req.RetryFeedback,
		strings.TrimRight(precompute.String(), "\n"), strings.TrimRight(rules.String(), "\n"),
		strings.TrimRight(modifiers.String(), "\n"), RenderFacts(facts), language)
	return system, user
}

// runHarnessLoop drives one attempt: model turns through the
// provider tool session until commit, the turn cap, the
// continuation cap, or the loop timeout. Text is never a
// commit: a text turn earns a bounded continuation inside the
// same attempt. Every cap fails loud with a named error; there
// is no fallback to the DAG.
func runHarnessLoop(ctx context.Context, env *harnessEnv) (*harnessResult, error) {
	provider := getLLM(StageReasoning, "")
	tools, capable := provider.(toolCapable)
	if !capable {
		return nil, fmt.Errorf("harness: reasoning provider does not support function tools")
	}
	system, user := env.contextPrompt()
	session := tools.newToolSession(system, harnessToolDefinitions(env.req.Modifiers), queryOpts{
		temperature:  harnessTemperature,
		maxTokens:    harnessMaxTokens,
		timeout:      harnessTurnTimeout,
		conversation: env.req.Conversation,
	})
	stats := harnessStats{ToolCalls: map[string]int{}}
	state := &harnessToolState{env: env, stats: &stats}
	loopCtx, cancel := context.WithTimeout(ctx, harnessLoopTimeout)
	defer cancel()
	started := clock.Now()
	partial := func() *harnessResult {
		stats.LatencyMs = clock.Now().Sub(started).Milliseconds()
		return &harnessResult{System: system, User: user, Stats: stats}
	}
	var results []ToolResult
	continuation := ""
	for turn := 1; turn <= harnessMaxTurns; turn++ {
		if err := loopCtx.Err(); err != nil {
			return partial(), fmt.Errorf("harness: loop timeout %s before turn %d: %w", harnessLoopTimeout, turn, err)
		}
		turnUser := ""
		if turn == 1 {
			turnUser = user
		} else if continuation != "" {
			turnUser = continuation
			continuation = ""
		}
		turnResult, err := session.send(loopCtx, turnUser, results)
		results = nil
		if err != nil {
			if loopCtx.Err() != nil && ctx.Err() == nil {
				return partial(), fmt.Errorf("harness: loop timeout %s at turn %d: %w", harnessLoopTimeout, turn, err)
			}
			return partial(), fmt.Errorf("harness: turn %d: %w", turn, err)
		}
		stats.Turns++
		stats.Model = turnResult.Step.Model
		stats.Usage.Add(turnResult.Step.Usage)
		stats.LatencyMs += turnResult.Step.LatencyMs
		if len(turnResult.Calls) == 0 {
			stats.Continuations++
			stats.Trace = append(stats.Trace, harnessTraceEntry{
				Turn: turn, Tool: "text", Result: truncateText(turnResult.Text, 300),
			})
			if stats.Continuations > harnessMaxContinuations {
				return partial(), fmt.Errorf("harness: model answered with text %d times without a tool call (continuation cap %d): %s: %w",
					stats.Continuations, harnessMaxContinuations, truncateText(turnResult.Text, 300), ErrHarnessNoCommit)
			}
			continuation = prompt.HarnessContinuation()
			continue
		}
		for _, call := range turnResult.Calls {
			output, committed := state.execute(call)
			stats.Trace = append(stats.Trace, harnessTraceEntry{
				Turn: turn, Tool: call.Name,
				Arguments: truncateText(call.Arguments, 4000),
				Result:    traceResult(call.Name, output),
			})
			results = append(results, ToolResult{CallID: call.ID, Output: output})
			if committed {
				stats.LatencyMs = clock.Now().Sub(started).Milliseconds()
				return &harnessResult{Draft: *state.stored, System: system, User: user, Stats: stats}, nil
			}
		}
	}
	return partial(), fmt.Errorf("harness: turn cap %d reached without commit: %w", harnessMaxTurns, ErrHarnessNoCommit)
}

// harnessStep records the loop on the trajectory: prompt,
// usage, latency, and the full tool trace as output.
func harnessStep(result *harnessResult) model.ModelStep {
	trace, _ := json.Marshal(map[string]any{
		"turns":         result.Stats.Turns,
		"continuations": result.Stats.Continuations,
		"tool_calls":    result.Stats.ToolCalls,
		"validate":      result.Stats.ValidateCalls,
		"violations":    result.Stats.Violations,
		"tool_errors":   result.Stats.ToolErrors,
		"committed":     result.Stats.Committed,
		"trace":         result.Stats.Trace,
	})
	return model.NewLLMStep(model.LLMStep{
		Model:     result.Stats.Model,
		Prompt:    model.LLMPrompt{System: result.System, User: result.User},
		Output:    string(trace),
		Usage:     result.Stats.Usage,
		LatencyMs: result.Stats.LatencyMs,
	})
}

// harnessPartStep records one committed draft part on its
// pipeline step, so judge context, load targets, scorer, and
// why-trail keep reading the recorded steps. Usage and latency
// ride the harness step alone.
func harnessPartStep(result *harnessResult, part any) model.ModelStep {
	output, _ := json.Marshal(part)
	return model.NewLLMStep(model.LLMStep{
		Model:  result.Stats.Model,
		Output: string(output),
	})
}
