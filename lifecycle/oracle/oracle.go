// Package oracle measures hard invariants of one served training and its
// execution: duration against the request with the explicit-program
// exemption, work type with its designed exemptions, equipment
// servability, warmup and cooldown presence, favorite retention,
// muscle set counts, challenge rates and readiness against latent
// fatigue. It is deterministic and uses no model.
package oracle

import (
	"fmt"
	"math"
	"strings"

	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Version is the measurement scale version. Version 1 is every run
// before cycle 061, which carries no version field. Demand ratios,
// challenge rates and soreness values are not comparable across
// versions. Version 3 (cycle 072) exempts favorites, pins, openers
// and survival fills from the work-type check: work_type_mismatch,
// mixed_work_type and work_type_count are not comparable with
// version 2 for that class. Version 4 (cycle 075) exempts
// explicit programs from the duration band and measures
// their ratio separately: duration_out_of_band counts and
// duration_ratio means are not comparable with version 3
// for that class. Version 5 (cycle 083) exempts the explicit
// class (explicit program, plan kept deviation, request pin)
// from the unservable-equipment anomaly and measures it as
// unservable_explicit: unservable_count is not comparable
// with version 4 for that class. Version 6 (cycle 087) adds
// methodology, requested muscle and flag, prompt adherence,
// exclusion, partner, plan fidelity and favorite-equipment
// checks: anomaly counts are not comparable with version 5
// for the new classes. Version 7 (cycle 088) adds served
// modifier and modifier-variant metrics: they are not
// comparable with version 6. Version 8 (cycle 089) adds
// session-goals adherence, plan slot modifier metrics and
// flow checks: anomaly counts are not comparable with
// version 7 for the new classes. Every other metric keeps
// its definition.
const Version = 8

// ExplicitElement is one bound prompt element from the served
// selection record: an exercise the session, sticky or gym
// prompt named. Source is the backend record vocabulary:
// request (session and sticky prompts ride it together) or
// gym. Explained marks a recorded conflict the prompt lost,
// so a missing element with an explanation is a designed
// outcome and a missing element without one is a silent loss.
type ExplicitElement struct {
	ExerciseID string
	Kind       string
	Source     string
	Explained  bool
}

// Input is everything the oracle judges about one served training.
// Training is the served structure as-is: duration is the backend's
// own measure on it, never a lifecycle formula.
type Input struct {
	Training          *model.Training
	Profile           profiles.Profile
	RequestedDuration int
	RequestedType     string
	// TypeExemptExerciseIDs names exercises the product let
	// through the type pool filter by design for this session:
	// soft pins and the opener that beat the filter, and
	// survival fills. Profile favorites are exempt on top of
	// this set. The adapter derives the set from the served
	// trajectory record; empty means no reported exemption.
	TypeExemptExerciseIDs []string
	// ExplicitProgram marks a literal user program: it
	// carries its own session length and the requested
	// duration neither scales nor bounds it (cycle 075),
	// so the duration band does not judge it and its
	// ratio measures separately. The adapter derives the
	// flag from the served trajectory record; false means
	// no reported explicit program.
	ExplicitProgram bool
	// EquipmentExemptExerciseIDs names exercises the product
	// kept despite missing gym equipment by design for this
	// session (cycle 083): explicit program pins, plan kept
	// deviations and request pins with a recorded equipment
	// conflict. The adapter derives the set from the served
	// record; empty means no reported exemption.
	EquipmentExemptExerciseIDs []string
	SkipWarmupCooldown         bool
	// RequestedMethodology, RequestedMuscles and RequestedFlags
	// are the declared session selection (cycle 087), judged
	// against the served training and work activities.
	RequestedMethodology string
	RequestedMuscles     []string
	RequestedFlags       []string
	// ExplicitElements are the bound prompt elements of the
	// served selection record; ExcludedExerciseIDs are the
	// exercises the selection excluded (contraindicated,
	// avoid-list), which must never serve.
	ExplicitElements    []ExplicitElement
	ExcludedExerciseIDs []string
	// PartnerRequested and PartnerPresent judge pair
	// generation: a requested partner the served training
	// does not carry is an anomaly.
	PartnerRequested bool
	PartnerPresent   bool
	// SessionGoals is the session goals override (cycle
	// 089), judged against the goals the served training
	// records.
	SessionGoals []string
	GymEquipment []string
	// ModifierVariants are the active gym selectable weights
	// per modifier (cycle 088); served modifiers measure
	// against them.
	ModifierVariants map[string][]float64
	Activities       []athlete.Activity
	Execution        athlete.Execution
	LatentFatigue    [7]float64
	Readiness        *int
}

// Result holds the anomalies found, in check order, and the measured
// metrics. Metric keys are stable snake_case names.
type Result struct {
	Anomalies []string
	Metrics   map[string]float64
}

// Evaluate runs every invariant check over one served training.
func Evaluate(in Input) Result {
	res := Result{Anomalies: []string{}, Metrics: map[string]float64{}}
	work := []athlete.Activity{}
	hasWarmup, hasCooldown := false, false
	servedSec := 0.0
	if in.Training != nil {
		servedSec = float64(in.Training.CalculateDuration())
	}
	for _, act := range in.Activities {
		switch strings.ToLower(act.Phase) {
		case "warmup":
			hasWarmup = true
		case "cooldown":
			hasCooldown = true
		default:
			work = append(work, act)
		}
	}
	res.Metrics["activities"] = float64(len(in.Activities))
	res.Metrics["work_activities"] = float64(len(work))
	if len(in.Activities) == 0 {
		res.Anomalies = append(res.Anomalies, "no_activities")
	}
	if len(work) == 0 && len(in.Activities) > 0 {
		res.Anomalies = append(res.Anomalies, "no_work_activities")
	}
	checkDuration(in, servedSec/60, &res)
	checkTypes(in, work, &res)
	checkEquipment(in, &res)
	checkPhases(in, hasWarmup, hasCooldown, &res)
	checkFavorites(in, work, &res)
	checkFavoriteEquipment(in, work, &res)
	checkSelection(in, work, &res)
	checkPromptAdherence(in, &res)
	checkPartner(in, &res)
	checkSessionGoals(in, &res)
	checkPlanFidelity(in, &res)
	checkServedModifiers(in, work, &res)
	checkMuscles(work, &res)
	checkExecution(in, &res)
	checkReadiness(in, &res)
	return res
}

// checkDuration compares the served duration estimate with the requested
// band: plus or minus twenty percent, at least five minutes. An
// explicit program carries its own session length (cycle 075): the
// band does not judge it, its ratio records as
// explicit_duration_ratio beside explicit_program_count, and it
// carries no duration_ratio, so duration means never mix the two
// classes.
func checkDuration(in Input, servedMin float64, res *Result) {
	res.Metrics["duration_min"] = round2(servedMin)
	res.Metrics["explicit_program_count"] = boolFloat(in.ExplicitProgram)
	if in.RequestedDuration <= 0 {
		return
	}
	ratio := round2(servedMin / float64(in.RequestedDuration))
	if in.ExplicitProgram {
		res.Metrics["explicit_duration_ratio"] = ratio
		return
	}
	res.Metrics["duration_ratio"] = ratio
	band := max(5, float64(in.RequestedDuration)*0.2)
	if math.Abs(servedMin-float64(in.RequestedDuration)) > band {
		res.Anomalies = append(res.Anomalies, fmt.Sprintf(
			"duration_out_of_band: served %.0fmin vs requested %dmin",
			servedMin, in.RequestedDuration))
	}
}

// checkTypes enforces work type over the judged work: every
// non-exempt work activity carries the requested type, or a single
// shared type when none was requested. Favorites, pins, openers
// and survival fills cross the type pool filter by design (cycle
// 072), so exempt work counts in neither judgement.
func checkTypes(in Input, work []athlete.Activity, res *Result) {
	exempt := map[string]bool{}
	for _, id := range in.Profile.FavoriteExercises {
		exempt[id] = true
	}
	for _, id := range in.TypeExemptExerciseIDs {
		exempt[id] = true
	}
	types := map[string]bool{}
	exemptCount, mismatchCount := 0, 0
	for _, act := range work {
		if exempt[act.ExerciseID] {
			exemptCount++
			continue
		}
		if act.Type != "" {
			types[act.Type] = true
		}
		if in.RequestedType != "" && act.Type != "" && act.Type != in.RequestedType {
			mismatchCount++
			res.Anomalies = append(res.Anomalies, fmt.Sprintf(
				"work_type_mismatch: %s is %s, requested %s",
				act.ExerciseID, act.Type, in.RequestedType))
		}
	}
	res.Metrics["work_type_count"] = float64(len(types))
	res.Metrics["work_type_exempt_count"] = float64(exemptCount)
	res.Metrics["work_type_mismatch_count"] = float64(mismatchCount)
	if in.RequestedType == "" && len(types) > 1 {
		res.Anomalies = append(res.Anomalies, fmt.Sprintf(
			"mixed_work_type: %d types in one session", len(types)))
	}
}

// checkEquipment enforces that every required equipment item is present
// in the gym. An empty gym list serves only equipment-free activities.
// The explicit class is exempt by design (cycle 083): an exercise the
// user explicitly asked for stays despite missing equipment, recorded
// upstream, and counts separately as unservable_explicit, never as an
// anomaly.
func checkEquipment(in Input, res *Result) {
	available := map[string]bool{}
	for _, equipment := range in.GymEquipment {
		available[equipment] = true
	}
	exempt := map[string]bool{}
	for _, id := range in.EquipmentExemptExerciseIDs {
		exempt[id] = true
	}
	unservable, explicit := 0, 0
	for _, act := range in.Activities {
		for _, equipment := range act.Equipment {
			if !available[equipment] {
				if exempt[act.ExerciseID] {
					explicit++
					continue
				}
				unservable++
				res.Anomalies = append(res.Anomalies, fmt.Sprintf(
					"unservable_equipment: %s needs %s", act.ExerciseID, equipment))
			}
		}
	}
	res.Metrics["unservable_count"] = float64(unservable)
	res.Metrics["unservable_explicit"] = float64(explicit)
}

// checkPhases enforces warmup and cooldown presence against the skip
// preference.
func checkPhases(in Input, hasWarmup, hasCooldown bool, res *Result) {
	res.Metrics["has_warmup"] = boolFloat(hasWarmup)
	res.Metrics["has_cooldown"] = boolFloat(hasCooldown)
	if in.SkipWarmupCooldown {
		if hasWarmup || hasCooldown {
			res.Anomalies = append(res.Anomalies, "warmup_cooldown_present_despite_skip")
		}
		return
	}
	if !hasWarmup {
		res.Anomalies = append(res.Anomalies, "missing_warmup")
	}
	if !hasCooldown {
		res.Anomalies = append(res.Anomalies, "missing_cooldown")
	}
}

// checkFavorites measures favorite retention: the share of work activities
// that are profile favorites, and flags a single exercise monopolising
// the session. Cycle 084 adds two declared-denominator metrics:
// favorite_distinct_share is distinct favorite work exercises over
// distinct work exercises, and has_favorite is 1 when the session
// serves at least one favorite, so its run mean is the share of
// sessions with a favorite. favorite_count is the retained count.
func checkFavorites(in Input, work []athlete.Activity, res *Result) {
	favorites := map[string]bool{}
	for _, id := range in.Profile.FavoriteExercises {
		favorites[id] = true
	}
	retained := 0
	counts := map[string]int{}
	maxCount := 0
	distinctFavorites := map[string]bool{}
	for _, act := range work {
		if favorites[act.ExerciseID] {
			retained++
			distinctFavorites[act.ExerciseID] = true
		}
		counts[act.ExerciseID]++
		maxCount = max(maxCount, counts[act.ExerciseID])
	}
	res.Metrics["favorite_count"] = float64(retained)
	res.Metrics["has_favorite"] = boolFloat(retained > 0)
	if len(work) > 0 {
		res.Metrics["favorite_retention_rate"] = round2(float64(retained) / float64(len(work)))
		res.Metrics["max_exercise_share"] = round2(float64(maxCount) / float64(len(work)))
	}
	if len(counts) > 0 {
		res.Metrics["favorite_distinct_share"] = round2(
			float64(len(distinctFavorites)) / float64(len(counts)))
	}
	if len(work) >= 4 && float64(maxCount)/float64(len(work)) > 0.5 {
		res.Anomalies = append(res.Anomalies, "favorite_monopoly: one exercise over half the work")
	}
}

// checkMuscles counts primary sets per canonical muscle, coverage and
// imbalance.
func checkMuscles(work []athlete.Activity, res *Result) {
	sets := map[string]float64{}
	total := 0.0
	for _, act := range work {
		n := float64(max(act.Sets, 1))
		for _, muscle := range act.PrimaryMuscles {
			sets[muscle] += n
			total += n
		}
	}
	covered := 0
	maxShare := 0.0
	for _, muscle := range profiles.Muscles {
		res.Metrics["sets_"+muscle] = sets[muscle]
		if sets[muscle] > 0 {
			covered++
		}
		if total > 0 {
			maxShare = max(maxShare, sets[muscle]/total)
		}
	}
	res.Metrics["total_primary_sets"] = total
	res.Metrics["muscle_coverage"] = round2(float64(covered) / float64(len(profiles.Muscles)))
	res.Metrics["max_muscle_share"] = round2(maxShare)
	if total >= 6 && maxShare > 0.6 {
		res.Anomalies = append(res.Anomalies, "muscle_imbalance: one muscle over 60% of primary sets")
	}
}

// checkExecution measures challenge rates, skipped actuals, joint pain
// and abandonment from the execution record.
func checkExecution(in Input, res *Result) {
	exec := in.Execution
	res.Metrics["demand_ratio"] = round2(exec.DemandRatio)
	res.Metrics["abandoned"] = boolFloat(exec.Abandoned)
	res.Metrics["quality"] = boolFloat(exec.Quality)
	res.Metrics["joint_pain_count"] = float64(len(exec.JointPain))
	skipped := 0
	for _, actual := range exec.Actuals {
		if actual.Skipped {
			skipped++
		}
	}
	if len(exec.Actuals) > 0 {
		res.Metrics["skipped_rate"] = round2(float64(skipped) / float64(len(exec.Actuals)))
	}
	if len(exec.MuscleChallenge) == 0 {
		return
	}
	hard, tooHard, easy := 0, 0, 0
	for _, rating := range exec.MuscleChallenge {
		switch {
		case rating >= 2:
			tooHard++
			hard++
		case rating == 1:
			hard++
		case rating <= -1:
			easy++
		}
	}
	n := float64(len(exec.MuscleChallenge))
	res.Metrics["challenge_rate"] = round2(float64(hard) / n)
	res.Metrics["too_hard_rate"] = round2(float64(tooHard) / n)
	res.Metrics["easy_rate"] = round2(float64(easy) / n)
	if float64(tooHard)/n > 0.5 {
		res.Anomalies = append(res.Anomalies, "over_challenge: most muscles rated too hard")
	}
	if n >= 2 && float64(easy)/n > 0.75 {
		res.Anomalies = append(res.Anomalies, "under_challenge: most muscles rated easy")
	}
}

// checkReadiness records reported readiness beside pre-session latent
// fatigue. The two measure different constructs: readiness is the
// product homepage probe over health data, latent fatigue is muscle
// state. No coherence expectation applies, so no anomaly fires; the
// metrics keep the correlation measurable.
func checkReadiness(in Input, res *Result) {
	sum, peak := 0.0, 0.0
	for _, fatigue := range in.LatentFatigue {
		sum += fatigue
		peak = max(peak, fatigue)
	}
	res.Metrics["latent_fatigue_avg"] = round2(sum / float64(len(in.LatentFatigue)))
	res.Metrics["latent_fatigue_max"] = round2(peak)
	if in.Readiness != nil {
		res.Metrics["readiness"] = float64(*in.Readiness)
	}
}

func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
