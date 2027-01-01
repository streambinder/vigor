package llm

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// roundLoad rounds an extracted target to the declared
// granularity, never to zero for a positive load.
func roundLoad(weight, rounding float64) float64 {
	if rounding <= 0 {
		return weight
	}
	rounded := math.Round(weight/rounding) * rounding
	if rounded <= 0 && weight > 0 {
		return rounding
	}
	// trim binary noise from the granularity multiplication
	return math.Round(rounded*1000) / 1000
}

// steppedLoad applies a percent step to an anchored load with
// the declared rounding. An increase moves at least one
// rounding unit, but never past the 10 percent progression
// ceiling, rounding included: at a coarse granularity on a
// light load the ceiling wins over the move.
func steppedLoad(anchor, percent, rounding float64) float64 {
	target := roundLoad(anchor*(1+percent/100), rounding)
	if percent > 0 && target <= anchor {
		target = roundLoad(anchor+rounding, rounding)
	}
	if percent > 0 && target > anchor*1.10 {
		target = math.Floor(anchor*1.10/rounding) * rounding
		target = math.Round(target*1000) / 1000
		if target < anchor {
			target = anchor
		}
	}
	if percent < 0 && target >= anchor {
		target = roundLoad(anchor-rounding, rounding)
	}
	return target
}

// doubleProgression extracts the next dose from an anchored
// dose and a rep increment: reps rise inside the declared
// range first; at the range top the load steps by the class
// percent and reps reset to the range floor.
func doubleProgression(
	anchor pipeline.LoadAnchor, increment int,
	load model.MethodologyLoad, class model.LoadClass,
) (float64, int) {
	reps := anchor.LastReps
	if reps <= 0 {
		reps = load.RepRange.Min
	}
	if reps+increment <= load.RepRange.Max {
		return anchor.LastWeight, reps + increment
	}
	return steppedLoad(anchor.LastWeight, class.StepPercentMin,
		class.RoundingKg), load.RepRange.Min
}

// challengeSignal reads one exercise's primary muscles
// against the fresh per-muscle challenge values (cycle 053):
// 2 when any primary muscle reported at-the-limit, else 0
// when any primary muscle reported barely challenged, else
// -1 for no recorded signal. At-the-limit wins: a muscle at
// its limit holds the dose whatever another primary muscle
// reported.
func challengeSignal(ex model.Exercise, challenge map[string]int) int {
	signal := -1
	for _, muscle := range primaryMusclesOf(ex) {
		value, recorded := challenge[muscle]
		if !recorded {
			continue
		}
		if value == 2 {
			return 2
		}
		if value == 0 {
			signal = 0
		}
	}
	return signal
}

// challengeRunSignal reads the longest consecutive fresh
// challenge-0 run over an exercise's primary muscles (cycle
// 085): two running is the repeated under-challenge the load
// step answers. The run map counts only a latest value of 0,
// so a run never outlives its signal.
func challengeRunSignal(ex model.Exercise, challengeRun map[string]int) int {
	run := 0
	for _, muscle := range primaryMusclesOf(ex) {
		if challengeRun[muscle] > run {
			run = challengeRun[muscle]
		}
	}
	return run
}

// capacityAnchor returns the anchor pricing reads (cycle
// 085): a scaled serve performed as served carries its
// pre-scaling capacity, so progression prices from the
// capacity the brake hid instead of ratcheting down to the
// braked dose. A hard rating keeps the performed dose: the
// user reported the braked dose hard, so no capacity stands.
func capacityAnchor(anchor pipeline.LoadAnchor) pipeline.LoadAnchor {
	if anchor.CapacityWeightKg > anchor.LastWeight &&
		anchor.Rating != "too_hard" && anchor.Rating != "impossible" {
		anchor.LastWeight = anchor.CapacityWeightKg
	}
	return anchor
}

// similarPriorWeight extracts a new-exercise prior from the
// performed anchors: a similar exercise shares a primary
// muscle and the mechanic; same equipment ranks first, then
// same exercise type, then the heaviest anchor. The prior is
// the similar load scaled by the given fraction: the declared
// prior fraction, or 1 under a fresh challenge 0, where the
// discount would repeat the under-challenge (cycle 053).
func similarPriorWeight(
	ex model.Exercise,
	anchors map[string]pipeline.LoadAnchor,
	catalog map[string]model.Exercise,
	class model.LoadClass,
	fraction float64,
) (float64, bool) {
	type candidate struct {
		weight    float64
		equipment bool
		sameType  bool
	}
	var candidates []candidate
	for exerciseID, anchor := range anchors {
		if exerciseID == ex.ID || !anchor.Performed || anchor.LastWeight <= 0 {
			continue
		}
		similar, known := catalog[exerciseID]
		if !known || similar.Mechanic != ex.Mechanic {
			continue
		}
		if !slices.ContainsFunc(ex.PrimaryMuscles, func(muscle string) bool {
			return slices.Contains(similar.PrimaryMuscles, muscle)
		}) {
			continue
		}
		candidates = append(candidates, candidate{
			weight: anchor.LastWeight,
			equipment: slices.ContainsFunc(ex.Equipment, func(eq string) bool {
				return slices.Contains(similar.Equipment, eq)
			}),
			sameType: similar.Type == ex.Type,
		})
	}
	if len(candidates) == 0 {
		return 0, false
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.equipment != b.equipment {
			return a.equipment
		}
		if a.sameType != b.sameType {
			return a.sameType
		}
		return a.weight > b.weight
	})
	return roundLoad(candidates[0].weight*fraction,
		class.RoundingKg), true
}

// bodyweightTarget extracts the exact repetition target of an
// unrated bodyweight exercise from the fresh challenge signal
// (cycles 064, 066): the cycle 053 semantics on the no-load
// channel. Challenge 0 adds the declared easy increment toward
// the declared rep-range ceiling; reaching the ceiling records
// the ceiling kind, so the selection note can offer a harder
// variant instead of a reset. Challenge 2 and no signal hold
// the executed repetitions, as the loaded anchor does: an
// evaporated signal must not reset the dose to invention. A
// rated exercise and no performed repetition anchor price
// nothing: the rated path keeps its current behavior. Time
// decay scales the executed repetitions first (cycle 079),
// floored at the rep-range minimum and never above the
// executed dose.
func bodyweightTarget(
	anchor pipeline.LoadAnchor,
	load model.MethodologyLoad,
	signal int,
) (int, string, bool) {
	if !anchor.Performed || anchor.LastReps <= 0 ||
		anchor.Rating != "" || load.EasyRepIncrement <= 0 {
		return 0, "", false
	}
	executed := int(math.Floor(
		float64(anchor.LastReps) * anchorDecay(anchor)))
	if executed < load.RepRange.Min {
		executed = load.RepRange.Min
	}
	if executed > anchor.LastReps {
		executed = anchor.LastReps
	}
	if signal == 0 {
		next := executed + load.EasyRepIncrement
		if next >= load.RepRange.Max {
			return load.RepRange.Max, "ceiling", true
		}
		return next, "progress", true
	}
	// challenge 2 and no signal repeat the executed dose,
	// mirroring the loaded anchor (cycle 066)
	return executed, "anchor", true
}

// applyAnchorDecay scales an anchored weight target by the
// anchor time decay (cycle 079), rounded to the class
// granularity, and records the provenance: anchor age, decay
// factor, and the pre-decay weight. An undecayed anchor
// records nothing and prices exactly as before.
func applyAnchorDecay(
	target *pipeline.LoadTarget,
	anchor pipeline.LoadAnchor,
	rounding float64,
) {
	decay := anchorDecay(anchor)
	if decay >= 1 {
		return
	}
	target.PreDecayWeightKg = target.WeightKg
	target.WeightKg = roundLoad(target.WeightKg*decay, rounding)
	target.AnchorAgeDays = anchor.AgeDays
	target.DecayFactor = decay
}

// extractLoadTargets computes one exact target per selected
// weighted work exercise from the anchor facts and the
// declared knowledge rules (cycles 037, 054). Extraction
// only: the class, step, decrease, fractions, rounding, and
// rep range are knowledge data; the rating IDs are the
// canonical feedback vocabulary. A rep_range rule prices
// weight and reps for reps-mode exercises and weight only
// (Reps 0, the dose is duration) for duration-mode exercises
// (cycle 076: a loadable duration station extraction skipped
// could carry neither weight 0 nor a positive weight past
// validate); a duration rule prices weight only for every
// exercise. An undeclared kind with a
// rep range reads as rep_range: the plan prescription and
// records written before the kind existed carry no kind.
// The fresh per-muscle challenge values carry the
// slider-only progression of cycle 053: they move unrated
// anchors and novel priors, and never a rated anchor. An
// unrated bodyweight exercise prices its repetition target
// from the same signal (cycle 064), weight zero and no class.
// Anchored targets decay with anchor age (cycle 079) and
// record the provenance; prior targets do not decay.
// Exercises without a class, a declared rule, or any prior
// anchor receive no weighted target.
func extractLoadTargets(
	selected []pipeline.SelectedExercise,
	catalog map[string]model.Exercise,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	load model.MethodologyLoad,
	bodyweightKg float64,
	challenge map[string]int,
	challengeRun map[string]int,
	explicitDoses map[string]float64,
) []pipeline.LoadTarget {
	duration := load.Kind == model.LoadKindDuration
	if !duration && load.RepRange.Max <= 0 {
		return nil
	}
	// the methodology prior scale of a duration rule; the
	// knowledge suite pins the declared value in (0, 1], a
	// missing one prices the unscaled class prior.
	priorScale := load.PriorFraction
	if priorScale <= 0 {
		priorScale = 1
	}
	byExercise := make(map[string]pipeline.LoadAnchor, len(anchors))
	for _, anchor := range anchors {
		byExercise[anchor.ExerciseID] = anchor
	}
	var targets []pipeline.LoadTarget
	seen := make(map[string]bool)
	for _, sel := range selected {
		if sel.Phase != "work" || seen[sel.ExerciseID] {
			continue
		}
		seen[sel.ExerciseID] = true
		ex, known := catalog[sel.ExerciseID]
		if !known {
			continue
		}
		if !ex.Loadable {
			// the no-load channel (cycle 064): repetition-mode
			// bodyweight work under a rep-range rule prices its
			// exact repetitions from the challenge signal.
			if duration || ex.Mode == "duration" {
				continue
			}
			anchor, hasAnchor := byExercise[sel.ExerciseID]
			if !hasAnchor {
				continue
			}
			reps, kind, ok := bodyweightTarget(
				anchor, load, challengeSignal(ex, challenge))
			if !ok {
				continue
			}
			target := pipeline.LoadTarget{
				ExerciseID: sel.ExerciseID,
				Kind:       kind,
				Reps:       reps,
			}
			if decay := anchorDecay(anchor); decay < 1 {
				target.AnchorAgeDays = anchor.AgeDays
				target.DecayFactor = decay
			}
			targets = append(targets, target)
			continue
		}
		// a duration-mode station prices weight only under
		// either load kind: its dose is duration, so no rep
		// progression exists for it (cycle 076).
		durationMode := ex.Mode == "duration"
		class, matched := model.LoadClassFor(classes, ex)
		if dose := explicitDoses[sel.ExerciseID]; dose > 0 {
			// the stated dose is the target (cycle 085),
			// over anchor and prior, kind explicit so the
			// provenance never reads as an engine choice. No
			// class is required: the user stated kilograms,
			// not a class rule. A contraindicated pin never
			// reaches this map.
			target := pipeline.LoadTarget{
				ExerciseID: sel.ExerciseID,
				Kind:       "explicit",
				WeightKg:   dose,
				Reps:       load.RepRange.Min,
			}
			if matched {
				target.ClassID = class.ID
			}
			if duration || durationMode {
				target.Reps = 0
			}
			targets = append(targets, target)
			continue
		}
		if !matched {
			continue
		}
		target := pipeline.LoadTarget{
			ExerciseID: sel.ExerciseID,
			ClassID:    class.ID,
			Reps:       load.RepRange.Min,
		}
		anchor, hasAnchor := byExercise[sel.ExerciseID]
		signal := challengeSignal(ex, challenge)
		switch {
		case hasAnchor && anchor.Performed && anchor.LastWeight > 0 && (duration || durationMode):
			target.WeightKg, target.Kind = anchoredDurationTarget(anchor, class, signal, challengeRunSignal(ex, challengeRun))
			applyAnchorDecay(&target, anchor, class.RoundingKg)
		case hasAnchor && anchor.Performed && anchor.LastWeight > 0:
			target.WeightKg, target.Reps, target.Kind = anchoredTarget(anchor, load, class, signal, challengeRunSignal(ex, challengeRun))
			applyAnchorDecay(&target, anchor, class.RoundingKg)
		case hasAnchor && anchor.Rating == "impossible" &&
			anchor.ProposedWeight > 0:
			// skipped at an impossible proposal: recalibrate
			// from the proposed dose, the only dose known.
			target.Kind = "recalibrate"
			target.WeightKg = steppedLoad(anchor.ProposedWeight,
				-class.DecreasePercent, class.RoundingKg)
			applyAnchorDecay(&target, anchor, class.RoundingKg)
		default:
			// new exercise: prior from a similar performed
			// exercise, else the declared bodyweight fraction.
			// A duration rule scales the prior by its declared
			// fraction: the dose is duration at the described
			// intensity, not a rep-range load.
			target.Kind = "prior"
			fraction := class.PriorFraction
			if signal == 0 {
				// barely challenged already: the entry dose
				// prices at the anchor, no discount (cycle 053)
				fraction = 1
			}
			if prior, ok := similarPriorWeight(
				ex, byExercise, catalog, class, fraction); ok {
				target.WeightKg = prior
			} else if bodyweightKg > 0 {
				target.WeightKg = roundLoad(
					bodyweightKg*class.BodyweightFraction,
					class.RoundingKg)
			} else {
				continue
			}
			if duration {
				target.WeightKg = roundLoad(
					target.WeightKg*priorScale, class.RoundingKg)
			}
		}
		if duration || durationMode {
			target.Reps = 0
		}
		if target.WeightKg <= 0 {
			continue
		}
		targets = append(targets, target)
	}
	return targets
}

// anchoredTarget extracts the next dose for an exercise with a
// performed anchor, by its latest rating. A mitigated rating
// anchors at the performed dose with no second penalty
// (cycle 035); ok and easy run double progression; too easy
// steps the load; too hard and a first impossible drop it. An
// unrated anchor reads the fresh challenge signal instead
// (cycle 053): barely challenged takes the easy path,
// at-the-limit holds the executed dose, and no signal repeats
// it. A rated anchor never reads the signal.
func anchoredTarget(
	anchor pipeline.LoadAnchor,
	load model.MethodologyLoad,
	class model.LoadClass,
	signal int,
	challengeRun int,
) (float64, int, string) {
	anchor = capacityAnchor(anchor)
	reps := anchor.LastReps
	if reps <= 0 {
		reps = load.RepRange.Min
	}
	if anchor.Reduced &&
		(anchor.Rating == "impossible" || anchor.Rating == "too_hard") {
		return anchor.LastWeight, reps, "anchor"
	}
	switch anchor.Rating {
	case "ok":
		weight, next := doubleProgression(
			anchor, load.OKRepIncrement, load, class)
		return weight, next, "anchor"
	case "easy":
		weight, next := doubleProgression(
			anchor, load.EasyRepIncrement, load, class)
		return weight, next, "progress"
	case "too_easy":
		return steppedLoad(anchor.LastWeight, class.StepPercentMax,
			class.RoundingKg), load.RepRange.Min, "increase"
	case "too_hard":
		return steppedLoad(anchor.LastWeight, -class.StepPercentMin,
			class.RoundingKg), reps, "decrease"
	case "impossible":
		return steppedLoad(anchor.LastWeight, -class.DecreasePercent,
			class.RoundingKg), load.RepRange.Min, "recalibrate"
	default:
		// unrated performed history anchors the load. A fresh
		// challenge 0 on a primary muscle progresses it on the
		// easy path (cycle 053); challenge 2 and no signal
		// repeat the performed dose.
		if anchor.Rating == "" && signal == 0 {
			if challengeRun >= 2 {
				// barely challenged twice running (cycle
				// 085): a second rep increment at a fixed
				// weight repeats the under-challenge, so
				// the load steps by the class minimum and
				// reps reset to the range floor.
				return steppedLoad(anchor.LastWeight,
						class.StepPercentMin, class.RoundingKg),
					load.RepRange.Min, "progress"
			}
			weight, next := doubleProgression(
				anchor, load.EasyRepIncrement, load, class)
			return weight, next, "progress"
		}
		return anchor.LastWeight, reps, "anchor"
	}
}

// anchoredDurationTarget extracts the next load for a
// duration-kind exercise with a performed anchor, by its
// latest rating (cycle 054). The dose is duration, so no
// rep progression exists: too easy steps the load by the
// class maximum, too hard by the class minimum, a first
// impossible recalibrates by the decrease percent, and
// every other rating repeats the performed load. An
// unrated anchor reads the fresh challenge signal instead
// (cycle 053): barely challenged steps the load by the
// class minimum, mirroring the rep_range easy path;
// at-the-limit and no signal repeat the performed load. A
// rated anchor never reads the signal. A mitigated rating
// anchors with no second penalty (cycle 035). The
// methodology prior fraction never applies here: scaling
// an anchor each session would decay the load
// geometrically.
func anchoredDurationTarget(
	anchor pipeline.LoadAnchor,
	class model.LoadClass,
	signal int,
	challengeRun int,
) (float64, string) {
	anchor = capacityAnchor(anchor)
	if anchor.Reduced &&
		(anchor.Rating == "impossible" || anchor.Rating == "too_hard") {
		return anchor.LastWeight, "anchor"
	}
	switch anchor.Rating {
	case "too_easy":
		return steppedLoad(anchor.LastWeight, class.StepPercentMax,
			class.RoundingKg), "increase"
	case "too_hard":
		return steppedLoad(anchor.LastWeight, -class.StepPercentMin,
			class.RoundingKg), "decrease"
	case "impossible":
		return steppedLoad(anchor.LastWeight, -class.DecreasePercent,
			class.RoundingKg), "recalibrate"
	default:
		// ok and easy repeat the performed
		// load: the duration dose carries the progression,
		// the rating only moves the load at the extremes.
		// Unrated history under a fresh challenge 0 steps
		// the load instead (cycle 053).
		if anchor.Rating == "" && signal == 0 {
			step := class.StepPercentMin
			if challengeRun >= 2 {
				step = class.StepPercentMax
			}
			return steppedLoad(anchor.LastWeight,
				step, class.RoundingKg), "progress"
		}
		return anchor.LastWeight, "anchor"
	}
}

// loadTargetsFor extracts the load targets for one generation:
// one per selected weighted work exercise from the history
// anchors, the declared classes, and the methodology load
// rules. An explicit program receives targets like guided
// generation (cycle 055): the program prescribes exercises,
// reps, and structure, and a load only where it states one,
// so an unpriced weighted station would carry invented
// kilograms. The catalog merges the retrieved pools with the
// recent catalog so similar-exercise priors resolve. The
// bodyweight prior reads the lightest declared profile
// weight, the conservative prior for a partner session.
func loadTargetsFor(
	req TrainingGenerationRequest,
	selection pipeline.ExerciseSelection,
	history pipeline.HistoryAnalysis,
	methodology *model.Methodology,
	poolByID map[string]model.Exercise,
	feedback muscleFeedback,
	resolution elementResolution,
	patterns []string,
) []pipeline.LoadTarget {
	if methodology == nil {
		return nil
	}
	catalog := make(map[string]model.Exercise, len(poolByID))
	for id, ex := range poolByID {
		catalog[id] = ex
	}
	// the recent, element, and pinned catalogs complete the
	// view (cycle 041): a pinned exercise the retrieved pool
	// did not carry still prices its target instead of leaving
	// its load to invention.
	for _, pool := range [][]model.Exercise{req.RecentCatalog, req.ElementCatalog, req.PinnedExercises} {
		for _, ex := range pool {
			if _, known := catalog[ex.ID]; !known {
				catalog[ex.ID] = ex
			}
		}
	}
	bodyweight := 0.0
	for _, profile := range req.Profiles {
		if profile.Weight > 0 &&
			(bodyweight == 0 || profile.Weight < bodyweight) {
			bodyweight = profile.Weight
		}
	}
	return extractLoadTargets(selection.Exercises, catalog,
		history.Anchors, req.LoadClasses,
		methodology.GetWork().Load, bodyweight, feedback.challenge,
		feedback.challengeRun, resolution.explicitDoses(patterns))
}

// progressionCeilingNote renders the ceiling variant lines of
// cycle 064 for the selection and load notes: an unrated
// bodyweight anchor at the declared rep-range ceiling, under a
// fresh challenge 0 on a primary muscle, has no repetition
// progression left. The note names the exercise and its
// executed repetitions and asks for a harder same-pattern
// variant anchored to that dose. It informs judgment only; no
// rule swaps the exercise, and repeating it holds the ceiling
// repetitions through its target.
func progressionCeilingNote(
	req TrainingGenerationRequest,
	history pipeline.HistoryAnalysis,
	methodology *model.Methodology,
	challenge map[string]int,
) string {
	if methodology == nil {
		return ""
	}
	load := methodology.GetWork().Load
	if load.Kind == model.LoadKindDuration || load.RepRange.Max <= 0 {
		return ""
	}
	catalog := make(map[string]model.Exercise)
	for _, pool := range [][]model.Exercise{
		req.WorkExercises, req.RecentCatalog, req.ElementCatalog,
		req.FavoriteExercises, req.PinnedExercises,
	} {
		for _, ex := range pool {
			if _, known := catalog[ex.ID]; !known {
				catalog[ex.ID] = ex
			}
		}
	}
	anchors := append([]pipeline.LoadAnchor{}, history.Anchors...)
	sort.Slice(anchors, func(i, j int) bool {
		return anchors[i].ExerciseID < anchors[j].ExerciseID
	})
	var lines []string
	for _, anchor := range anchors {
		ex, known := catalog[anchor.ExerciseID]
		// a decayed anchor below the ceiling after decay has
		// repetition progression left again (cycle 079)
		decayed := int(math.Floor(
			float64(anchor.LastReps) * anchorDecay(anchor)))
		if !known || ex.Loadable || ex.Mode == "duration" ||
			!anchor.Performed || anchor.Rating != "" ||
			anchor.LastReps < load.RepRange.Max ||
			decayed+load.EasyRepIncrement < load.RepRange.Max ||
			challengeSignal(ex, challenge) != 0 {
			continue
		}
		lines = append(lines, fmt.Sprintf(
			"\nRepetition ceiling: %s executed %d reps, the declared ceiling, and its primary muscle was barely challenged; prefer a harder same-pattern variant from the pool over repeating %s, and anchor the variant dose to the previous %d reps instead of resetting it.",
			anchor.ExerciseID, anchor.LastReps,
			anchor.ExerciseID, anchor.LastReps))
	}
	return strings.Join(lines, "")
}

// annotateScaledTargets records the pre-scaling provenance
// on every target a scaling brake cut below its priced
// weight (cycle 085): the weight before the brake and the
// brake reason, so the next anchor reads the capacity the
// brake hid instead of ratcheting down to the braked serve.
// A readiness-accelerated serve above its target annotates
// the same way (cycle 082): the pre-bonus weight, so the
// bonus does not compound into permanent capacity. Reasons
// name candidate mechanisms per exercise; only an actual
// move across the target annotates.
func annotateScaledTargets(
	targets []pipeline.LoadTarget,
	load pipeline.LoadProgramming,
	reasons map[string]string,
) []pipeline.LoadTarget {
	served := make(map[string]float64)
	for _, routine := range load.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if activity.WeightKg > served[activity.ExerciseID] {
					served[activity.ExerciseID] = activity.WeightKg
				}
			}
		}
	}
	annotated := append([]pipeline.LoadTarget{}, targets...)
	for i := range annotated {
		reason := reasons[annotated[i].ExerciseID]
		weight, programmed := served[annotated[i].ExerciseID]
		if reason == "" || !programmed || annotated[i].WeightKg <= 0 ||
			weight <= 0 {
			continue
		}
		cut := weight < annotated[i].WeightKg-0.01
		bonus := reason == readinessAccelerationReason &&
			weight > annotated[i].WeightKg+0.01
		if !cut && !bonus {
			continue
		}
		annotated[i].PreScalingWeightKg = annotated[i].WeightKg
		annotated[i].ScalingReason = reason
	}
	return annotated
}

// scalingReasons builds the candidate scaling reason per
// exercise from the scaling sets finalization applied: one
// mechanism owns an exercise, in application order, and
// readiness candidates every target no earlier brake owned.
// An accelerated exercise carries the acceleration reason
// instead (cycle 082); the two readiness directions never
// share a session.
func scalingReasons(
	targets []pipeline.LoadTarget,
	deloaded, cautiousScaled, loadCautiousScaled, skipScaling map[string]bool,
	readinessApplied bool,
	accelerated map[string]bool,
) map[string]string {
	reasons := make(map[string]string)
	for id := range deloaded {
		reasons[id] = "deload"
	}
	for id := range cautiousScaled {
		reasons[id] = "joint-pain caution"
	}
	for id := range loadCautiousScaled {
		reasons[id] = "recent-load caution"
	}
	for id := range accelerated {
		reasons[id] = readinessAccelerationReason
	}
	if readinessApplied && len(accelerated) == 0 {
		for _, target := range targets {
			if _, owned := reasons[target.ExerciseID]; !owned &&
				!skipScaling[target.ExerciseID] {
				reasons[target.ExerciseID] = "readiness scaling"
			}
		}
	}
	return reasons
}
