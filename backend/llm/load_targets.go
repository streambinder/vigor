package llm

import (
	"math"
	"slices"
	"sort"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// loadClassFor extracts the declared load class matching one
// exercise over its canonical traits: mechanic, primary
// muscles, and equipment resistance source. A type-specific
// class wins over a generic one; ties break by fewer primary
// muscles, then class ID, so the result never depends on row
// order. No match declares no target for the exercise.
func loadClassFor(
	classes []model.LoadClass, ex model.Exercise,
) (model.LoadClass, bool) {
	var best model.LoadClass
	found := false
	for _, class := range classes {
		if class.Mechanic != ex.Mechanic {
			continue
		}
		if !slices.ContainsFunc(ex.PrimaryMuscles, func(muscle string) bool {
			return slices.Contains(class.PrimaryMuscles, muscle)
		}) {
			continue
		}
		if len(class.ExerciseTypes) > 0 &&
			!slices.Contains(class.ExerciseTypes, ex.Type) {
			continue
		}
		if !found || classMoreSpecific(class, best) {
			best, found = class, true
		}
	}
	return best, found
}

// classMoreSpecific orders matching classes: a declared
// exercise type beats the generic class, then the narrower
// muscle list, then the class ID.
func classMoreSpecific(a, b model.LoadClass) bool {
	if (len(a.ExerciseTypes) > 0) != (len(b.ExerciseTypes) > 0) {
		return len(a.ExerciseTypes) > 0
	}
	if len(a.PrimaryMuscles) != len(b.PrimaryMuscles) {
		return len(a.PrimaryMuscles) < len(b.PrimaryMuscles)
	}
	return a.ID < b.ID
}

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

// similarPriorWeight extracts a new-exercise prior from the
// performed anchors: a similar exercise shares a primary
// muscle and the mechanic; same equipment ranks first, then
// same exercise type, then the heaviest anchor. The prior is
// the similar load scaled by the declared prior fraction.
func similarPriorWeight(
	ex model.Exercise,
	anchors map[string]pipeline.LoadAnchor,
	catalog map[string]model.Exercise,
	class model.LoadClass,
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
	return roundLoad(candidates[0].weight*class.PriorFraction,
		class.RoundingKg), true
}

// extractLoadTargets computes one exact target per selected
// weighted work exercise from the anchor facts and the
// declared knowledge rules (cycle 037). Extraction only: the
// class, step, decrease, fractions, rounding, and rep range
// are knowledge data; the rating IDs are the canonical
// feedback vocabulary. Exercises without a class, a declared
// rep range, or any prior anchor receive no target.
func extractLoadTargets(
	selected []pipeline.SelectedExercise,
	catalog map[string]model.Exercise,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	load model.MethodologyLoad,
	bodyweightKg float64,
) []pipeline.LoadTarget {
	if load.RepRange.Max <= 0 || len(classes) == 0 {
		return nil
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
		if !known || !ex.Loadable || ex.Mode == "duration" {
			continue
		}
		class, matched := loadClassFor(classes, ex)
		if !matched {
			continue
		}
		target := pipeline.LoadTarget{
			ExerciseID: sel.ExerciseID,
			ClassID:    class.ID,
			Reps:       load.RepRange.Min,
		}
		anchor, hasAnchor := byExercise[sel.ExerciseID]
		switch {
		case hasAnchor && anchor.Performed && anchor.LastWeight > 0:
			target.WeightKg, target.Reps, target.Kind = anchoredTarget(anchor, load, class)
		case hasAnchor && anchor.Rating == "impossible" &&
			anchor.ProposedWeight > 0:
			// skipped at an impossible proposal: recalibrate
			// from the proposed dose, the only dose known.
			target.Kind = "recalibrate"
			target.WeightKg = steppedLoad(anchor.ProposedWeight,
				-class.DecreasePercent, class.RoundingKg)
		default:
			// new exercise: prior from a similar performed
			// exercise, else the declared bodyweight fraction;
			// either way a calibration session.
			target.Kind = "calibration"
			if prior, ok := similarPriorWeight(
				ex, byExercise, catalog, class); ok {
				target.WeightKg = prior
			} else if bodyweightKg > 0 {
				target.WeightKg = roundLoad(
					bodyweightKg*class.BodyweightFraction,
					class.RoundingKg)
			} else {
				continue
			}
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
// steps the load; too hard and a first impossible drop it.
func anchoredTarget(
	anchor pipeline.LoadAnchor,
	load model.MethodologyLoad,
	class model.LoadClass,
) (float64, int, string) {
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
	case "quality_bad":
		return anchor.LastWeight,
			max(load.RepRange.Min, reps-load.EasyRepIncrement),
			"decrease"
	default:
		// unrated performed history still anchors the load:
		// the next proposal repeats the performed dose.
		return anchor.LastWeight, reps, "anchor"
	}
}

// loadTargetsFor extracts the load targets for one generation:
// none for an explicit program (the program is the spec),
// else one per selected weighted work exercise from the
// history anchors, the declared classes, and the methodology
// load rules. The catalog merges the retrieved pools with the
// recent catalog so similar-exercise priors resolve. The
// bodyweight prior reads the lightest declared profile
// weight, the conservative prior for a partner session.
func loadTargetsFor(
	req TrainingGenerationRequest,
	selection pipeline.ExerciseSelection,
	history pipeline.HistoryAnalysis,
	methodology *model.Methodology,
	poolByID map[string]model.Exercise,
	explicitProgram bool,
) []pipeline.LoadTarget {
	if explicitProgram || methodology == nil {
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
		methodology.GetWork().Load, bodyweight)
}
