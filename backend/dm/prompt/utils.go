// Package prompt renders the decision-model prompt templates: the
// textual state and the question instructions, options and rubrics
// the decision model (Jev) judges, never text the LLM generates.
// Templates consumed by query() live in llm/prompt instead.
package prompt

import (
	"fmt"
	"math"

	"github.com/streambinder/vigor/model"
)

// activityWeights builds a map of exerciseID → Activity for all weighted activities in a training,
// used to surface past weight_kg and reps in [HISTORY] for progression context.
func activityWeights(training model.Training) map[string]model.Activity {
	result := make(map[string]model.Activity)
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if activity.WeightKg > 0 {
					result[activity.ExerciseID] = activity
				}
			}
		}
	}
	return result
}

// formatWeight renders a weight value as "Xkg", dropping the decimal when it's a whole number.
func formatWeight(w float64) string {
	if w == math.Trunc(w) {
		return fmt.Sprintf("%dkg", int(w))
	}
	return fmt.Sprintf("%.1fkg", w)
}

// formatDeviation renders a percentage deviation with sign (e.g. "+10%", "-16%").
func formatDeviation(pct float64) string {
	if pct >= 0 {
		return fmt.Sprintf("+%.0f%%", pct)
	}
	return fmt.Sprintf("%.0f%%", pct)
}

// formatSD renders a standard-deviation deviation with sign (e.g. "-1.2").
func formatSD(sd float64) string {
	if sd >= 0 {
		return fmt.Sprintf("+%.1f", sd)
	}
	return fmt.Sprintf("%.1f", sd)
}
