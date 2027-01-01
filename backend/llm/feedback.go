package llm

// Per-muscle feedback effects (cycle 025, P1f; load restraint
// cycle 031; capacity state cycle 044). The signals are
// challenge per trained primary
// muscle at completion, still-sore declared at generation start,
// the joint-pain exception flag, and the derived recent-load
// state. Every effect is deterministic code inside the fixed time
// budget: rest in targeting and reservation, emphasis as
// reservation priority, cautious load for joint pain, and
// readiness scaling post-load. No signal, no change: with no
// feedback every function here is a no-op and the generation
// behaves exactly as before the cycle.
//
// Precedence (R5): hard floors and explicit elements first,
// still-sore rest next, MAV cap and soft threshold as today,
// challenge emphasis last inside the remaining budget. Exercise
// deload, joint-pain cautious load and readiness scaling never
// stack on the same exercise: the first mechanism that scaled an
// exercise owns it.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// muscleFeedback is the derived feedback state of one
// generation: the raw signals plus the precedence-resolved
// effect sets the DAG applies.
type muscleFeedback struct {
	stillSore []string        // declared at generation start, canonical order
	rest      map[string]bool // rested muscles, still-sore and load union
	soreRest  map[string]bool // still-sore muscles that rest (no explicit override)
	loadRest  map[string]bool // load-rested muscles (no explicit override)
	override  []string        // still-sore muscles explicitly requested anyway
	// loadOverride names load-rested muscles explicitly requested
	// anyway; loadCautious names groups the load state scales
	// cautiously; loadState is the derivation reasons render from.
	loadOverride []string
	loadCautious []string
	loadState    model.LoadState
	// capacity is the per-muscle capacity state targeting
	// judges (cycle 044): weekly fractional sets plus the
	// driving recent load. Nil on the load-restraint boundary
	// (partner generation, explicit program). weeklySeries is
	// the same derivation the reservation books against.
	capacity     map[string]muscleCapacity
	weeklySeries map[string]float64
	challenge    map[string]int  // latest fresh challenge value per muscle (0 or 2)
	challengeRun map[string]int  // consecutive fresh challenge-0 count per muscle (cycle 085)
	emphasis     map[string]int  // challenge-0 muscles to emphasize: 1 single, 2 twice running
	jointPain    []string        // joint-pain groups of the latest completed session with feedback
	explicit     map[string]bool // muscles the user explicitly asked to train
	// explicitProgram marks the literal user program: absence of
	// a joint-pain muscle there is the user's schema, never an
	// avoidance effect. targeted marks a muscle-subset request:
	// a joint-pain muscle outside the subset is absent by
	// request, not avoided by the flag.
	explicitProgram bool
	targeted        bool
}

// muscleCapacity is one group's recorded state for targeting
// (cycle 044): fractional sets in the last seven days and the
// driving recent load, when one is recorded inside the load
// window. It is stimulus headroom evidence, never capability:
// proficiency stays in retrieval filtering.
type muscleCapacity struct {
	WeeklySets  float64
	HasLoad     bool
	Tier        model.LoadTier
	HoursAgo    float64
	DrivingSets float64
	Cautious    bool
	Requested   bool
}

// freshChallengeValues reads the per-muscle challenge history
// and the joint-pain groups of the recent window: sessions
// most recent first, at most five, only the latest fresh
// challenge value per muscle acts. Joint pain reads the
// latest completed session that carries feedback, and only
// that one.
func freshChallengeValues(
	recentTrainings []model.Training,
	recentFeedback map[uuid.UUID]model.TrainingFeedback,
) (map[string][]int, []string) {
	recent := append([]model.Training{}, recentTrainings...)
	sort.SliceStable(recent, func(i, j int) bool {
		return trainingTime(recent[i]).After(trainingTime(recent[j]))
	})
	if len(recent) > 5 {
		recent = recent[:5]
	}
	values := make(map[string][]int)
	var jointPain []string
	jointPainRead := false
	for _, training := range recent {
		feedback, ok := recentFeedback[training.ID]
		if !ok {
			continue
		}
		if !jointPainRead {
			jointPainRead = true
			jointPain = validMuscleList(feedback.JointPain())
		}
		for muscle, value := range feedback.Challenge() {
			if model.ValidMuscleGroup(muscle) && (value == 0 || value == 2) {
				values[muscle] = append(values[muscle], value)
			}
		}
	}
	return values, jointPain
}

// FreshChallenge returns the latest fresh challenge value per
// muscle of the recent window. The service reads it before
// retrieval for the recency exemption (cycle 079); the DAG
// derives the same values inside deriveMuscleFeedback.
func FreshChallenge(
	recentTrainings []model.Training,
	recentFeedback map[uuid.UUID]model.TrainingFeedback,
) map[string]int {
	values, _ := freshChallengeValues(recentTrainings, recentFeedback)
	challenge := make(map[string]int, len(values))
	for muscle, history := range values {
		challenge[muscle] = history[0]
	}
	return challenge
}

// deriveMuscleFeedback reads the signals from the request: the
// still-sore declaration, and the challenge and joint-pain
// values of the recent trainings and feedback already loaded
// (the 14-day, max-5 window the service owns). Only the latest
// fresh challenge value per muscle acts; two consecutive fresh
// zeroes are the stronger form. Joint pain reads the latest
// completed session that carries feedback, and only that one.
// Invalid muscle IDs are dropped here: the service rejects them
// with a 400 before the DAG, and a direct DAG caller gets the
// same closed vocabulary.
func deriveMuscleFeedback(req TrainingGenerationRequest, resolution elementResolution, explicitProgram bool) muscleFeedback {
	fb := muscleFeedback{
		rest:         make(map[string]bool),
		soreRest:     make(map[string]bool),
		loadRest:     make(map[string]bool),
		challenge:    make(map[string]int),
		challengeRun: make(map[string]int),
		emphasis:     make(map[string]int),
		explicit:     make(map[string]bool),
	}
	fb.stillSore = validMuscleList(req.StillSoreMuscles)
	fb.explicitProgram = explicitProgram
	fb.targeted = len(req.Muscles) > 0 && len(req.Muscles) < len(sevenGroups)

	// explicit muscles: the selected muscles, the muscle elements
	// of the prompt parts, and the primary muscles of pinned
	// exercises (soft pins, and the literal program's pins).
	for _, muscle := range req.Muscles {
		if model.ValidMuscleGroup(muscle) {
			fb.explicit[muscle] = true
		}
	}
	for _, element := range resolution.elements {
		if element.Kind == "muscle" && model.ValidMuscleGroup(element.Muscle) {
			fb.explicit[element.Muscle] = true
		}
	}
	for _, pin := range resolution.pins {
		for _, muscle := range primaryMusclesOf(pin.exercise) {
			fb.explicit[muscle] = true
		}
	}
	for _, pin := range req.PinnedExercises {
		for _, muscle := range primaryMusclesOf(pin) {
			fb.explicit[muscle] = true
		}
	}

	values, jointPain := freshChallengeValues(
		req.RecentTrainings, req.RecentFeedback)
	fb.jointPain = jointPain
	for muscle, history := range values {
		fb.challenge[muscle] = history[0]
		for _, value := range history {
			if value != 0 {
				break
			}
			fb.challengeRun[muscle]++
		}
	}

	// precedence resolution. An explicit program is literal: it
	// books no reservation and rests nothing by rule, so rest and
	// emphasis stay out; an override or joint-pain conflict with
	// its pins still records.
	jointPainSet := make(map[string]bool, len(fb.jointPain))
	for _, muscle := range fb.jointPain {
		jointPainSet[muscle] = true
	}
	for _, muscle := range fb.stillSore {
		if fb.explicit[muscle] {
			fb.override = append(fb.override, muscle)
		} else if !explicitProgram {
			fb.soreRest[muscle] = true
			fb.rest[muscle] = true
		}
	}
	// recent-load restraint (cycle 031): the derived state rests
	// hard-tier groups inside 48 hours through the same channel
	// as still-sore rest, and scales the lighter windows
	// cautiously. Partner generation derives no restraint, the
	// health-snapshot boundary (Q-009). An explicit program is
	// literal and restrains nothing by rule.
	if !explicitProgram && !req.PartnerGeneration {
		catalog := recentCatalogOrPool(req)
		var external []model.ExternalWorkoutSummary
		if req.HealthSnapshot != nil {
			external = req.HealthSnapshot.ExternalWorkouts
		}
		now := clock.Now()
		fb.loadState = model.DeriveLoadState(now, req.RecentTrainings,
			req.RecentFeedback, req.RecentHR, catalog, external)
		fb.weeklySeries = weeklyFractionalSeries(req.RecentTrainings,
			catalog, req.RecentFeedback, now)
		for muscle := range fb.loadState.RestGroups() {
			if fb.explicit[muscle] {
				fb.loadOverride = append(fb.loadOverride, muscle)
			} else {
				fb.loadRest[muscle] = true
				fb.rest[muscle] = true
			}
		}
		sort.Strings(fb.loadOverride)
		for muscle := range fb.loadState.CautiousGroups() {
			if !fb.rest[muscle] {
				fb.loadCautious = append(fb.loadCautious, muscle)
			}
		}
		sort.Strings(fb.loadCautious)
		cautious := make(map[string]bool, len(fb.loadCautious))
		for _, muscle := range fb.loadCautious {
			cautious[muscle] = true
		}
		fb.capacity = make(map[string]muscleCapacity, len(sevenGroups))
		for _, muscle := range sevenGroups {
			entry := muscleCapacity{
				WeeklySets: fb.weeklySeries[muscle],
				Cautious:   cautious[muscle],
				Requested:  fb.explicit[muscle],
			}
			if group, ok := fb.loadState.Group(muscle); ok {
				entry.HasLoad = true
				entry.Tier = group.Tier
				entry.HoursAgo = group.HoursAgo
				entry.DrivingSets = group.FractionalSets
			}
			fb.capacity[muscle] = entry
		}
	}
	loadCautiousSet := make(map[string]bool, len(fb.loadCautious))
	for _, muscle := range fb.loadCautious {
		loadCautiousSet[muscle] = true
	}
	if !explicitProgram {
		for muscle, value := range fb.challenge {
			// an explicitly requested muscle keeps its
			// emphasis (cycle 085): asking for the muscle and
			// reporting it barely challenged agree, so the
			// reservation no longer drops the signal. Rest,
			// joint pain, and recent-load caution still win.
			if value != 0 || fb.rest[muscle] ||
				jointPainSet[muscle] || loadCautiousSet[muscle] {
				continue
			}
			strength := 1
			if history := values[muscle]; len(history) >= 2 && history[1] == 0 {
				strength = 2
			}
			fb.emphasis[muscle] = strength
		}
	}
	return fb
}

// trainingTime is the moment a recent session counts from: its
// completion, or its creation when completion is not recorded.
func trainingTime(training model.Training) time.Time {
	if training.CompletedAt != nil {
		return *training.CompletedAt
	}
	return training.CreatedAt
}

// validMuscleList keeps the canonical groups of a muscle list,
// deduplicated in canonical order. The service rejects unknown
// groups with a 400 before the DAG; a direct DAG caller gets the
// same closed vocabulary by dropping what it cannot name.
func validMuscleList(muscles []string) []string {
	var valid []string
	for _, muscle := range muscles {
		if model.ValidMuscleGroup(muscle) {
			valid = append(valid, muscle)
		}
	}
	normalized, _ := model.NormalizeMuscleList(valid)
	return normalized
}

// explicitElementForMuscle names the explicit ask behind a
// muscle: the muscle element when the prompt named it, the pin
// that trains it, or the selected-muscles request itself.
func explicitElementForMuscle(resolution elementResolution, muscle string) pipeline.ExplicitElement {
	for _, element := range resolution.elements {
		if element.Kind == "muscle" && element.Muscle == muscle {
			return element
		}
	}
	for _, pin := range resolution.pins {
		if hasPrimaryMuscle(pin.exercise, muscle) {
			return pin.element
		}
	}
	return pipeline.ExplicitElement{
		Kind: "muscle", Name: muscle, Muscle: muscle,
		Source: "request", Rank: rankRequest,
	}
}

// feedbackConflicts records every explicit ask that meets a
// feedback opponent (R5): a still-sore muscle the user asked to
// train anyway, and a joint-pain muscle the user explicitly
// asked for. The prompt wins softly in both; the record and the
// copy line keep the win from ever being silent. This is the
// declared-pain shape of cycle 022, with the feedback signal as
// the opponent instead of the contraindication filter.
func feedbackConflicts(fb muscleFeedback, resolution elementResolution) []pipeline.ConflictRecord {
	var records []pipeline.ConflictRecord
	for _, muscle := range fb.override {
		element := explicitElementForMuscle(resolution, muscle)
		records = append(records, pipeline.ConflictRecord{
			Element: element.Name, Kind: element.Kind, Source: element.Source,
			Rank: element.Rank, Opponent: "still-sore rest", Winner: "prompt",
			Reason: "the explicit request prevails over the still-sore declaration; the muscle trains as asked",
		})
	}
	for _, muscle := range fb.loadOverride {
		element := explicitElementForMuscle(resolution, muscle)
		records = append(records, pipeline.ConflictRecord{
			Element: element.Name, Kind: element.Kind, Source: element.Source,
			Rank: element.Rank, Opponent: "recent-load rest", Winner: "prompt",
			Reason: "the explicit request prevails over the recent-load rest; the muscle trains as asked",
		})
	}
	for _, muscle := range fb.jointPain {
		if !fb.explicit[muscle] {
			continue
		}
		element := explicitElementForMuscle(resolution, muscle)
		records = append(records, pipeline.ConflictRecord{
			Element: element.Name, Kind: element.Kind, Source: element.Source,
			Rank: element.Rank, Opponent: "joint pain", Winner: "prompt",
			Reason: "the explicit request prevails over the reported joint pain; prudent load, risk named in the copy",
		})
	}
	return records
}

// jointPainAccommodations renders the joint-pain flag as
// constraint accommodations (Q-006, declared-pain shape) for
// the internal selection and load guidance: keep the flagged
// muscle's primary work prudent. The phrase is guidance, not a
// claim: copy and judge never read it as written. What reaches
// them is the anchored form copyFacingConstraints builds from
// the effect that actually applied, because the selection may
// avoid the primary work entirely — then no cautious load
// exists to declare (cycle 025 validation: copy claimed a
// prudent load on primary work the programme did not contain).
func jointPainAccommodations(fb muscleFeedback) []string {
	var phrases []string
	for _, muscle := range fb.jointPain {
		phrases = append(phrases, jointPainAccommodationPhrase(muscle, jointPainCautious))
	}
	return phrases
}

// The joint-pain effect forms, as the final programme shows
// them: primary work present and scaled (or explicitly asked
// and kept prudent), primary work avoided, or no effect at all.
const (
	jointPainCautious = "cautious"
	jointPainAvoided  = "avoided"
)

// jointPainAccommodationPhrase renders one anchored joint-pain
// accommodation: the claim matches the effect form, never a
// scaling the programme does not show.
func jointPainAccommodationPhrase(muscle, effect string) string {
	if effect == jointPainAvoided {
		return fmt.Sprintf(
			"joint pain reported for %s after the last session: no primary %s work in this session",
			muscle, muscle)
	}
	return fmt.Sprintf(
		"joint pain reported for %s after the last session: cautious, prudent load on %s-primary work",
		muscle, muscle)
}

// jointPainEffects classifies each joint-pain muscle by the
// effect the final programme actually shows. Scaled primary
// work is the cautious form; an explicit ask kept in the
// session is the same form, its conflict already recorded.
// No primary work is the avoided form — the selection steered
// away from the flagged muscle, which is an effect to record
// truthfully, not a cautious load to invent — unless the
// absence is explained without the flag: a still-sore rest
// (its own reason owns the line), an explicit ask the
// programme dropped, a literal explicit program, or a targeted
// request that never asked for the muscle. Primary work
// present but unscaled earns no form: no effect, no line.
func jointPainEffects(
	fb muscleFeedback,
	load pipeline.LoadProgramming,
	poolByID map[string]model.Exercise,
	cautiousApplied []string,
) map[string]string {
	covered := loadPrimaryMuscles(load, poolByID)
	cautious := make(map[string]bool, len(cautiousApplied))
	for _, muscle := range cautiousApplied {
		cautious[muscle] = true
	}
	effects := make(map[string]string, len(fb.jointPain))
	for _, muscle := range fb.jointPain {
		switch {
		case cautious[muscle] || (fb.explicit[muscle] && covered[muscle]):
			effects[muscle] = jointPainCautious
		case !covered[muscle] && !fb.rest[muscle] && !fb.explicit[muscle] &&
			!fb.explicitProgram && !fb.targeted:
			effects[muscle] = jointPainAvoided
		}
	}
	return effects
}

// copyFacingConstraints anchors the joint-pain accommodations
// the copy and the why-trail read to the applied effect: the
// internal guidance phrases come out, one anchored phrase per
// applied effect goes in, and a muscle with no effect declares
// nothing. Every other accommodation passes through untouched.
func copyFacingConstraints(
	constraints pipeline.ConstraintExtraction,
	fb muscleFeedback,
	load pipeline.LoadProgramming,
	poolByID map[string]model.Exercise,
	cautiousApplied []string,
) pipeline.ConstraintExtraction {
	if len(fb.jointPain) == 0 {
		return constraints
	}
	guidance := make(map[string]bool, len(fb.jointPain))
	for _, phrase := range jointPainAccommodations(fb) {
		guidance[phrase] = true
	}
	kept := make([]string, 0, len(constraints.Accommodations))
	for _, phrase := range constraints.Accommodations {
		if !guidance[phrase] {
			kept = append(kept, phrase)
		}
	}
	effects := jointPainEffects(fb, load, poolByID, cautiousApplied)
	for _, muscle := range fb.jointPain {
		if effect, applied := effects[muscle]; applied {
			kept = append(kept, jointPainAccommodationPhrase(muscle, effect))
		}
	}
	constraints.Accommodations = kept
	constraints.Summary = constraintSummary(constraints)
	return constraints
}

// feedbackPromptNote renders the feedback constraints for the
// selection and load nodes: the rested muscles take no primary
// work, the joint-pain muscles stay prudent, and a barely
// challenged muscle progresses instead of repeating
// (cycle 053). The deterministic filters behind the prompts
// enforce the rest; the note keeps the model from programming
// against any of it in the first place.
func feedbackPromptNote(fb muscleFeedback) string {
	var lines []string
	if len(fb.soreRest) > 0 {
		lines = append(lines, fmt.Sprintf(
			"\nStill-sore rest (the user declared these muscles still sore): no primary work for %s in this session.",
			strings.Join(sortedMuscles(fb.soreRest), ", ")))
	}
	if len(fb.loadRest) > 0 {
		lines = append(lines, fmt.Sprintf(
			"\nRecent-load rest (these muscles trained hard inside the last 48 hours): no primary work for %s in this session.",
			strings.Join(sortedMuscles(fb.loadRest), ", ")))
	}
	for _, muscle := range fb.loadCautious {
		lines = append(lines, fmt.Sprintf(
			"\nRecent load for %s: keep %s-primary work at a prudent, moderate load (never maximal).",
			muscle, muscle))
	}
	for _, muscle := range fb.jointPain {
		lines = append(lines, fmt.Sprintf(
			"\nJoint pain reported for %s after the last session: keep %s-primary work at a prudent, moderate load (never maximal).",
			muscle, muscle))
	}
	jointPain := make(map[string]bool, len(fb.jointPain))
	for _, muscle := range fb.jointPain {
		jointPain[muscle] = true
	}
	for _, muscle := range model.MuscleGroups {
		value, recorded := fb.challenge[muscle]
		if !recorded || value != 0 || fb.rest[muscle] || jointPain[muscle] {
			continue
		}
		lines = append(lines, fmt.Sprintf(
			"\nBarely challenged: %s was barely challenged in the last session; progress %s-primary work instead of repeating the last dose.",
			muscle, muscle))
	}
	return strings.Join(lines, "")
}

// sortedMuscles returns a muscle set in canonical group order.
func sortedMuscles(set map[string]bool) []string {
	var out []string
	for _, muscle := range model.MuscleGroups {
		if set[muscle] {
			out = append(out, muscle)
		}
	}
	return out
}

// reconcileFeedbackTargeting settles the targeting result
// against the feedback effects after the node ran: a rested
// muscle is never primary or secondary (the node already caps
// its score and rests it; this is the deterministic guard), and
// an emphasized muscle leaves the avoid set — the challenge
// signal outranks the Jev rest vote, below still-sore rest,
// joint pain and explicit asks, which emphasis already excludes.
func reconcileFeedbackTargeting(targeting pipeline.MuscleTargeting, fb muscleFeedback) pipeline.MuscleTargeting {
	if len(fb.rest) == 0 && len(fb.emphasis) == 0 {
		return targeting
	}
	keep := func(list []string, drop func(string) bool) []string {
		var out []string
		for _, muscle := range list {
			if !drop(muscle) {
				out = append(out, muscle)
			}
		}
		return out
	}
	targeting.PrimaryMuscles = keep(targeting.PrimaryMuscles, func(m string) bool { return fb.rest[m] })
	targeting.SecondaryMuscles = keep(targeting.SecondaryMuscles, func(m string) bool { return fb.rest[m] })
	targeting.AvoidMuscles = keep(targeting.AvoidMuscles, func(m string) bool {
		_, emphasized := fb.emphasis[m]
		return emphasized
	})
	for _, muscle := range sortedMuscles(fb.rest) {
		found := false
		for _, avoid := range targeting.AvoidMuscles {
			if avoid == muscle {
				found = true
			}
		}
		if !found {
			targeting.AvoidMuscles = append(targeting.AvoidMuscles, muscle)
		}
	}
	targeting.Rationale = targetingRationale(targeting)
	targeting.Summary = targetingSummary(targeting)
	return targeting
}

// filterRestedSelection drops selected work exercises whose
// primary muscle rests. Soft pins survive: an explicit element
// outranks rest, and the override conflict already recorded it.
// Warmup and cooldown stay: rest is a work-budget rule, and
// mobility work for a sore muscle is not the load being rested.
func filterRestedSelection(
	selection pipeline.ExerciseSelection,
	rest map[string]bool,
	keepIDs map[string]bool,
	pool []model.Exercise,
) pipeline.ExerciseSelection {
	if len(rest) == 0 {
		return selection
	}
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	kept := selection.Exercises[:0]
	for _, sel := range selection.Exercises {
		if sel.Phase == "work" && !keepIDs[sel.ExerciseID] {
			if ex, ok := byID[sel.ExerciseID]; ok && trainsRestedPrimary(ex, rest) {
				continue
			}
		}
		kept = append(kept, sel)
	}
	selection.Exercises = kept
	return selection
}

// filterRestedLoad is the load-side twin of
// filterRestedSelection: the load node output is what gets
// persisted, so a rested primary activity never survives it.
func filterRestedLoad(
	load pipeline.LoadProgramming,
	rest map[string]bool,
	keepIDs map[string]bool,
	pool []model.Exercise,
) pipeline.LoadProgramming {
	if len(rest) == 0 {
		return load
	}
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			acts := load.Routines[i].Blocks[j].Activities[:0]
			for _, act := range load.Routines[i].Blocks[j].Activities {
				if !keepIDs[act.ExerciseID] {
					if ex, ok := byID[act.ExerciseID]; ok && trainsRestedPrimary(ex, rest) {
						continue
					}
				}
				acts = append(acts, act)
			}
			load.Routines[i].Blocks[j].Activities = acts
		}
	}
	return load
}

// trainsRestedPrimary reports whether an exercise trains a
// rested muscle as primary. Secondary overlap stays: compounds
// cover resting groups secondarily in every session shape, and
// rest means no primary work, stated as such in the reason.
func trainsRestedPrimary(ex model.Exercise, rest map[string]bool) bool {
	for _, muscle := range primaryMusclesOf(ex) {
		if rest[muscle] {
			return true
		}
	}
	return false
}

// cautiousLoadFactor is the joint-pain prudent-load cut: the
// same 10% the exercise deload applies, on the primary work of
// the flagged muscle alone.
const cautiousLoadFactor = 0.9

// applyCautiousLoad scales the primary work of joint-pain
// muscles down prudently (Q-006): weight by the cautious
// factor, or reps/duration when the work is bodyweight, with
// the saved work seconds returned as rest so the session length
// holds. Exercises in skip (already deloaded) are left alone:
// two mechanisms never scale the same work. It returns the
// muscles whose load actually changed and the scaled exercise
// IDs, so readiness scaling can skip them in turn.
func applyCautiousLoad(
	load pipeline.LoadProgramming,
	jointPain []string,
	poolByID map[string]model.Exercise,
	skip map[string]bool,
	restStepSeconds int,
) (pipeline.LoadProgramming, []string, map[string]bool) {
	scaled := make(map[string]bool)
	if len(jointPain) == 0 {
		return load, nil, scaled
	}
	flagged := make(map[string]bool, len(jointPain))
	for _, muscle := range jointPain {
		flagged[muscle] = true
	}
	applied := make(map[string]bool)
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			for k := range load.Routines[i].Blocks[j].Activities {
				activity := &load.Routines[i].Blocks[j].Activities[k]
				if skip[activity.ExerciseID] || scaled[activity.ExerciseID] {
					continue
				}
				ex, ok := poolByID[activity.ExerciseID]
				if !ok {
					continue
				}
				muscle := ""
				for _, primary := range primaryMusclesOf(ex) {
					if flagged[primary] {
						muscle = primary
						break
					}
				}
				if muscle == "" {
					continue
				}
				if scaleActivity(activity, cautiousLoadFactor, cautiousLoadFactor, restStepSeconds) {
					scaled[activity.ExerciseID] = true
					applied[muscle] = true
				}
			}
		}
	}
	var muscles []string
	for _, muscle := range model.MuscleGroups {
		if applied[muscle] {
			muscles = append(muscles, muscle)
		}
	}
	return load, muscles, scaled
}

// scaleActivity applies a volume factor to reps or duration and
// an intensity factor to weight, returning whether anything
// actually changed. The work seconds the volume cut saves come
// back as activity rest on the rest step, so the programmed
// duration holds and the duration scaler does not undo the
// cut by adding repeats:
// less work, longer rests, same session length. Floors keep the
// work recognizable: reps never below half the original (and
// never below 1), duration never below half or 15 seconds,
// weight rounded to the half kilo the deload uses.
func scaleActivity(activity *pipeline.ProgrammedActivity, volume, intensity float64, restStepSeconds int) bool {
	changed := false
	savedSeconds := 0
	if volume < 1 {
		switch {
		case activity.Reps > 0:
			floor := max(1, (activity.Reps+1)/2)
			scaled := max(floor, int(math.Round(float64(activity.Reps)*volume)))
			if scaled < activity.Reps {
				savedSeconds = (activity.Reps - scaled) * model.WeightActivityDurationPerRep
				activity.Reps = scaled
				changed = true
			}
		case activity.Duration > 0:
			floor := max(15, activity.Duration/2)
			scaled := max(floor, int(math.Round(float64(activity.Duration)*volume/5))*5)
			if scaled < activity.Duration {
				savedSeconds = activity.Duration - scaled
				activity.Duration = scaled
				changed = true
			}
		}
	}
	if intensity < 1 && activity.WeightKg > 0 {
		scaled := math.Round(activity.WeightKg*intensity*2) / 2
		if scaled < activity.WeightKg {
			activity.WeightKg = scaled
			changed = true
		}
	}
	if changed && savedSeconds > 0 {
		activity.Rest = model.QuantizeRestSeconds(min(activity.Rest+savedSeconds, 180), restStepSeconds)
	}
	return changed
}

// applyReadinessScaling grounds the ANALYZE_RECOVERY modifiers
// in the programme (Q-008): when they indicate low recovery,
// the work load scales deterministically post-load, deload
// style — reps and duration by the volume modifier, weight by
// the intensity modifier, saved seconds returned as rest so the
// duration tolerance holds. Exercises in skip (deloaded or
// joint-pain cautious) are left alone. It reports the reason
// detail and whether any activity actually changed: no change,
// no reason, and the copy must not claim a modulation.
func applyReadinessScaling(
	load pipeline.LoadProgramming,
	health pipeline.HealthAssessment,
	skip map[string]bool,
	restStepSeconds int,
) (pipeline.LoadProgramming, string, bool) {
	if health.VolumeModifier >= 1 && health.IntensityModifier >= 1 {
		return load, "", false
	}
	changed := false
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			for k := range load.Routines[i].Blocks[j].Activities {
				activity := &load.Routines[i].Blocks[j].Activities[k]
				if skip[activity.ExerciseID] {
					continue
				}
				if scaleActivity(activity, health.VolumeModifier, health.IntensityModifier, restStepSeconds) {
					changed = true
				}
			}
		}
	}
	if !changed {
		return load, "", false
	}
	detail := fmt.Sprintf(
		"load scaled for recovery: volume at %.0f%% and intensity at %.0f%%, "+
			"with longer rests keeping the session length",
		health.VolumeModifier*100, health.IntensityModifier*100)
	return load, detail, true
}

// Readiness acceleration (cycle 082): when the user is
// fresh, the load pushes instead of only braking. The
// rubric scores fully recovered at 0 and the absence of
// negative signals also lands near 0, so the score alone
// never accelerates: the gate requires positive evidence.
const (
	// freshGateScore bounds the recovery score that can
	// accelerate; the gradient runs from factor 1 at the
	// gate to freshMaxFactor at score 0.
	freshGateScore = 0.25
	freshMaxFactor = 1.05
	// freshMinSignals is the positive-evidence count the
	// gate requires beside the score.
	freshMinSignals = 2
	// readinessAccelerationReason is the scaling provenance
	// an accelerated serve records on its load target.
	readinessAccelerationReason = "readiness acceleration"
)

// freshReadinessFactor judges the fresh gate (cycle 082):
// a present snapshot with a reported metric, a recovery
// score at most the gate, and at least two positive
// signals — sleep at or above baseline, HRV z-score at or
// above 0, resting heart rate at or below baseline, no
// moderate or hard load in the last 48 hours. It returns
// the intensity factor, linear from 1 at the gate score to
// the maximum at score 0, and the signal count. A failed
// gate returns factor 1: absent data invents no bonus.
func freshReadinessFactor(
	health pipeline.HealthAssessment,
	snapshot *model.HealthSnapshot,
	loadState model.LoadState,
) (float64, int) {
	if snapshot == nil || !snapshot.HasRecoverySignal() ||
		health.RecoveryScore == nil ||
		*health.RecoveryScore > freshGateScore {
		return 1, 0
	}
	signals := 0
	if snapshot.SleepPresent && snapshot.SleepBaseline > 0 &&
		snapshot.SleepHours >= snapshot.SleepBaseline {
		signals++
	}
	if snapshot.HRVPresent && snapshot.HRVHasZScore &&
		snapshot.HRVZScore >= 0 {
		signals++
	}
	if snapshot.RHRPresent && snapshot.RHRBaseline > 0 &&
		float64(snapshot.RestingHR) <= snapshot.RHRBaseline {
		signals++
	}
	if !recentModerateLoad(loadState) {
		signals++
	}
	if signals < freshMinSignals {
		return 1, signals
	}
	score := max(*health.RecoveryScore, 0)
	factor := 1 + (freshMaxFactor-1)*(freshGateScore-score)/freshGateScore
	return factor, signals
}

// recentModerateLoad reports a moderate or hard load inside
// 48 hours: a session whose fractional sets on any group
// reach the moderate tier threshold. The tier classification
// caps a barely-challenged session at moderate, never below
// it at that dose, so the dose alone decides here.
func recentModerateLoad(loadState model.LoadState) bool {
	for _, session := range loadState.Sessions {
		if session.HoursAgo >= model.LoadRestWindowHours {
			continue
		}
		for _, sets := range session.FractionalSets {
			if sets >= model.LoadModerateSets {
				return true
			}
		}
	}
	return false
}

// applyReadiness is the one readiness step of finalization
// (cycle 082): a passed fresh gate accelerates eligible
// priced work, load only, volume unchanged, replacing the
// small volume brake the rubric table applies at low
// scores; otherwise the brake scaling stands as before. It
// returns the reason detail, whether any weight moved, and
// the accelerated exercise IDs for scaling provenance.
func applyReadiness(
	load pipeline.LoadProgramming,
	health pipeline.HealthAssessment,
	snapshot *model.HealthSnapshot,
	feedback muscleFeedback,
	skip map[string]bool,
	targets []pipeline.LoadTarget,
	classes []model.LoadClass,
	poolByID map[string]model.Exercise,
	patterns []string,
	restStepSeconds int,
) (pipeline.LoadProgramming, string, bool, map[string]bool) {
	factor, _ := freshReadinessFactor(health, snapshot, feedback.loadState)
	if factor > 1 {
		return applyReadinessAcceleration(load, factor, feedback,
			skip, targets, classes, poolByID, patterns)
	}
	scaled, detail, applied := applyReadinessScaling(
		load, health, skip, restStepSeconds)
	return scaled, detail, applied, nil
}

// applyReadinessAcceleration raises the load of eligible
// priced work by the fresh factor (cycle 082), capped at
// +5 percent and at the load class minimum step, rounded
// to the class rounding unit without crossing the cap.
// Sets, reps, and duration never move. An exercise a brake
// owns, the opener pin, a contraindicated pattern, a
// primary muscle under still-sore, joint pain, or
// recent-load caution, and an explicit stated dose never
// accelerate: the stated kilograms are a ceiling. A serve
// already above its priced target never accelerates. It
// reports the reason detail, whether any weight moved, and
// the accelerated IDs: no move, no reason, no claim.
func applyReadinessAcceleration(
	load pipeline.LoadProgramming,
	factor float64,
	feedback muscleFeedback,
	skip map[string]bool,
	targets []pipeline.LoadTarget,
	classes []model.LoadClass,
	poolByID map[string]model.Exercise,
	patterns []string,
) (pipeline.LoadProgramming, string, bool, map[string]bool) {
	accelerated := make(map[string]bool)
	targetByID := make(map[string]pipeline.LoadTarget, len(targets))
	for _, target := range targets {
		targetByID[target.ExerciseID] = target
	}
	classByID := make(map[string]model.LoadClass, len(classes))
	for _, class := range classes {
		classByID[class.ID] = class
	}
	blocked := make(map[string]bool)
	for _, muscle := range feedback.stillSore {
		blocked[muscle] = true
	}
	for _, muscle := range feedback.jointPain {
		blocked[muscle] = true
	}
	for _, muscle := range feedback.loadCautious {
		blocked[muscle] = true
	}
	maxRatio := 1.0
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			for k := range load.Routines[i].Blocks[j].Activities {
				activity := &load.Routines[i].Blocks[j].Activities[k]
				if skip[activity.ExerciseID] || activity.WeightKg <= 0 {
					continue
				}
				target, priced := targetByID[activity.ExerciseID]
				if !priced || target.WeightKg <= 0 ||
					target.Kind == "explicit" ||
					activity.WeightKg > target.WeightKg+0.01 {
					continue
				}
				ex, known := poolByID[activity.ExerciseID]
				if !known || matchesContraindicatedPattern(ex, patterns) ||
					trainsRestedPrimary(ex, blocked) {
					continue
				}
				capFactor := min(factor, freshMaxFactor)
				rounding := 0.5
				if class, matched := classByID[target.ClassID]; matched {
					capFactor = min(capFactor, 1+class.StepPercentMin/100)
					if class.RoundingKg > 0 {
						rounding = class.RoundingKg
					}
				}
				desired := roundLoad(activity.WeightKg*capFactor, rounding)
				if desired > activity.WeightKg*capFactor+0.01 {
					desired = math.Floor(
						activity.WeightKg*capFactor/rounding) * rounding
					desired = math.Round(desired*1000) / 1000
				}
				if desired <= activity.WeightKg+0.01 {
					continue
				}
				maxRatio = max(maxRatio, desired/activity.WeightKg)
				activity.WeightKg = desired
				accelerated[activity.ExerciseID] = true
			}
		}
	}
	if len(accelerated) == 0 {
		return load, "", false, accelerated
	}
	detail := fmt.Sprintf(
		"load accelerated for fresh recovery: intensity at %.0f%% "+
			"on eligible work, volume unchanged", maxRatio*100)
	return load, detail, true, accelerated
}

// loadPrimaryMuscles returns the muscle groups the programmed
// work load trains as primary.
func loadPrimaryMuscles(load pipeline.LoadProgramming, poolByID map[string]model.Exercise) map[string]bool {
	covered := make(map[string]bool)
	for _, routine := range load.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if ex, ok := poolByID[activity.ExerciseID]; ok {
					for _, muscle := range primaryMusclesOf(ex) {
						covered[muscle] = true
					}
				}
			}
		}
	}
	return covered
}

// loadPrimaryExerciseCount counts the distinct work exercises
// of the programmed load training muscle as primary.
func loadPrimaryExerciseCount(load pipeline.LoadProgramming, poolByID map[string]model.Exercise, muscle string) int {
	seen := make(map[string]bool)
	count := 0
	for _, routine := range load.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if seen[activity.ExerciseID] {
					continue
				}
				seen[activity.ExerciseID] = true
				if ex, ok := poolByID[activity.ExerciseID]; ok && hasPrimaryMuscle(ex, muscle) {
					count++
				}
			}
		}
	}
	return count
}

// emphasisProtectedIDs returns the selected primary exercises
// of every filled extra emphasis slot: the pair the slot
// guarantees, protected from later selection repairs.
func emphasisProtectedIDs(
	selection pipeline.ExerciseSelection,
	reservations []pipeline.ReservationRecord,
	poolByID map[string]model.Exercise,
) map[string]bool {
	protected := make(map[string]bool)
	for _, record := range reservations {
		if !record.Extra || !record.Filled {
			continue
		}
		count := 0
		for _, sel := range selection.Exercises {
			if sel.Phase != "work" || count >= 2 {
				continue
			}
			if ex, ok := poolByID[sel.ExerciseID]; ok && hasPrimaryMuscle(ex, record.Muscle) {
				protected[sel.ExerciseID] = true
				count++
			}
		}
	}
	return protected
}

// enforceEmphasisLoad keeps an extra emphasis slot's second
// primary exercise alive through load programming (cycle 025):
// the load node may drop a selected exercise, and a dropped
// second exercise would silently undo the reallocation. A
// missing selected primary exercise returns as a one-repeat
// block, the same survival shape as the coverage enforcement.
// Only filled extra slots act; everything else is untouched.
func enforceEmphasisLoad(
	load pipeline.LoadProgramming,
	reservations []pipeline.ReservationRecord,
	selection pipeline.ExerciseSelection,
	poolByID map[string]model.Exercise,
	modes map[string]string,
	guard survivalGuard,
) (pipeline.LoadProgramming, []pipeline.SurvivalRecord) {
	var records []pipeline.SurvivalRecord
	for _, record := range reservations {
		recordMuscle := record.Muscle
		if !record.Extra || !record.Filled {
			continue
		}
		var selected []string
		seen := make(map[string]bool)
		for _, sel := range selection.Exercises {
			if sel.Phase != "work" || seen[sel.ExerciseID] {
				continue
			}
			seen[sel.ExerciseID] = true
			if ex, ok := poolByID[sel.ExerciseID]; ok && hasPrimaryMuscle(ex, record.Muscle) {
				selected = append(selected, sel.ExerciseID)
			}
		}
		for _, exerciseID := range selected {
			if loadPrimaryExerciseCount(load, poolByID, record.Muscle) >= 2 {
				break
			}
			present := false
			for _, routine := range load.Routines {
				if routine.Type != "work" {
					continue
				}
				for _, block := range routine.Blocks {
					for _, activity := range block.Activities {
						if activity.ExerciseID == exerciseID {
							present = true
						}
					}
				}
			}
			if present {
				continue
			}
			ex, ok := poolByID[exerciseID]
			if !ok {
				ex = model.Exercise{ID: exerciseID, Name: exerciseID}
			}
			var survival pipeline.SurvivalRecord
			load, survival = appendSurvivalBlock(load, recordMuscle, ex, modes[exerciseID], 1, guard)
			records = append(records, survival)
		}
	}
	return load, records
}

// feedbackEffectReasons builds the deterministic decision
// reasons of the feedback effects that actually applied (R6):
// one line per effect, the same record for copy and judge. An
// effect that did not land in the final programme — an unfilled
// emphasis slot, a joint-pain muscle the session does not
// train, a readiness modifier that changed nothing — earns no
// line, so the copy never claims a change that did not happen.
func feedbackEffectReasons(
	fb muscleFeedback,
	reservations []pipeline.ReservationRecord,
	load pipeline.LoadProgramming,
	poolByID map[string]model.Exercise,
	cautiousApplied []string,
	loadCautiousApplied []string,
	deloadNotes []string,
	readinessDetail string,
) []pipeline.DecisionReason {
	covered := loadPrimaryMuscles(load, poolByID)
	var reasons []pipeline.DecisionReason
	for _, muscle := range sortedMuscles(fb.rest) {
		if covered[muscle] {
			continue
		}
		if fb.soreRest[muscle] {
			reasons = append(reasons, pipeline.DecisionReason{
				Decision: "feedback-rest",
				Subject:  muscle,
				Factor:   "still-sore",
				Detail:   muscle + " rested: still sore, so no primary " + muscle + " work in this session",
			})
		}
		if fb.loadRest[muscle] {
			reasons = append(reasons, pipeline.DecisionReason{
				Decision: "feedback-load-rest",
				Subject:  muscle,
				Factor:   "recent-load",
				Detail:   loadRestDetail(fb, muscle),
			})
		}
	}
	for _, muscle := range fb.override {
		if !covered[muscle] {
			continue
		}
		reasons = append(reasons, pipeline.DecisionReason{
			Decision: "feedback-override",
			Subject:  muscle,
			Factor:   "explicit-request",
			Detail:   muscle + " trained as explicitly requested despite the still-sore declaration",
		})
	}
	for _, muscle := range fb.loadOverride {
		if !covered[muscle] {
			continue
		}
		reasons = append(reasons, pipeline.DecisionReason{
			Decision: "feedback-load-override",
			Subject:  muscle,
			Factor:   "explicit-request",
			Detail: muscle + " trained as explicitly requested despite the recent-load rest (" +
				loadGroupSummary(fb, muscle) + ")",
		})
	}
	filled := make(map[string]pipeline.ReservationRecord)
	for _, record := range reservations {
		if record.Filled && (record.Reason == "challenge-emphasis" || record.Reason == "challenge-primary") {
			filled[record.Muscle] = record
		}
	}
	for _, muscle := range model.MuscleGroups {
		strength, emphasized := fb.emphasis[muscle]
		record, booked := filled[muscle]
		if !emphasized || !booked || !covered[muscle] {
			continue
		}
		// an extra slot earns its line only when the final
		// programme really trains the muscle with a second
		// distinct primary exercise: the first slot's coverage
		// alone is the no-op the validation measured.
		if record.Extra && loadPrimaryExerciseCount(load, poolByID, muscle) < 2 {
			continue
		}
		reason := pipeline.DecisionReason{
			Decision: "feedback-emphasis",
			Subject:  muscle,
			Factor:   "challenge-0",
			Detail: muscle + " emphasized: barely challenged last time, so its " +
				"reservation priority rose inside the same time budget",
		}
		if record.Extra {
			reason.Detail = muscle + " emphasized: barely challenged last time, so an extra " +
				"primary " + muscle + " slot displaced lower-priority coverage " +
				"inside the same time budget"
		}
		if strength >= 2 {
			reason.Factor = "challenge-0-twice"
			reason.Detail = muscle + " emphasized: barely challenged two sessions running, " +
				"so a primary slot was guaranteed inside the same time budget"
			if record.Extra {
				reason.Detail = muscle + " emphasized: barely challenged two sessions running, " +
					"so an extra primary " + muscle + " slot was guaranteed " +
					"inside the same time budget"
			}
		}
		reasons = append(reasons, reason)
	}
	effects := jointPainEffects(fb, load, poolByID, cautiousApplied)
	for _, muscle := range fb.jointPain {
		effect, applied := effects[muscle]
		if !applied {
			continue
		}
		detail := muscle + " load kept cautious: joint pain was reported " +
			"after the last session"
		if effect == jointPainAvoided {
			detail = muscle + " primary work avoided: joint pain was reported " +
				"after the last session, so no primary " + muscle +
				" work in this session"
		}
		reasons = append(reasons, pipeline.DecisionReason{
			Decision: "feedback-joint-pain",
			Subject:  muscle,
			Factor:   "joint-pain",
			Detail:   detail,
		})
	}
	for _, muscle := range loadCautiousApplied {
		reasons = append(reasons, pipeline.DecisionReason{
			Decision: "feedback-load-cautious",
			Subject:  muscle,
			Factor:   "recent-load",
			Detail: muscle + " load kept cautious: recent load (" +
				loadGroupSummary(fb, muscle) + "), so primary " + muscle +
				" work is lightened",
		})
	}
	for _, note := range deloadNotes {
		reasons = append(reasons, pipeline.DecisionReason{
			Decision: "feedback-deload",
			Subject:  "exercise load",
			Factor:   "stalled-progression",
			Detail:   note + ": progression stalled, so this exercise is lightened alone",
		})
	}
	if readinessDetail != "" {
		reasons = append(reasons, pipeline.DecisionReason{
			Decision: "feedback-readiness",
			Subject:  "session load",
			Factor:   "recovery-scaling",
			Detail:   readinessDetail,
		})
	}
	return reasons
}

// loadGroupSummary renders the recorded derivation behind a load
// restraint: tier, hours since completion, fractional sets, and
// challenge where recorded. Reasons and conflicts read the same
// numbers the derivation recorded.
func loadGroupSummary(fb muscleFeedback, muscle string) string {
	group, ok := fb.loadState.Group(muscle)
	if !ok {
		return "recent hard work"
	}
	summary := fmt.Sprintf("%s load %.0f hours ago, %.1f fractional sets",
		group.Tier, group.HoursAgo, group.FractionalSets)
	if group.Challenge != nil {
		summary += fmt.Sprintf(", challenge %d", *group.Challenge)
	}
	return summary
}

// loadRestDetail is the applied load-rest reason line.
func loadRestDetail(fb muscleFeedback, muscle string) string {
	return muscle + " rested: " + loadGroupSummary(fb, muscle) +
		", so no primary " + muscle + " work in this session"
}

// recentCatalogOrPool resolves recent-session exercises against
// the catalog the service loaded, falling back to the generation
// pool for direct DAG callers that resolved none.
func recentCatalogOrPool(req TrainingGenerationRequest) []model.Exercise {
	if len(req.RecentCatalog) > 0 {
		return req.RecentCatalog
	}
	return append(append(append([]model.Exercise{},
		req.WorkExercises...), req.WarmupExercises...), req.CooldownExercises...)
}
