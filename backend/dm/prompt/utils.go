// Package prompt renders the decision-model prompt templates: the
// textual state and the question instructions, options and rubrics
// the decision model (Jev) judges, never text the LLM generates.
// Templates consumed by query() live in llm/prompt instead.
package prompt

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/streambinder/vigor/model"
)

// doseText renders one extracted dose: weight and reps,
// duration, or the dimensions present.
func doseText(dose model.Dose) string {
	var parts []string
	if dose.WeightKg > 0 {
		parts = append(parts, formatWeight(dose.WeightKg))
	}
	if dose.Reps > 0 {
		if dose.WeightKg > 0 {
			parts[len(parts)-1] += fmt.Sprintf("×%d", dose.Reps)
		} else {
			parts = append(parts, fmt.Sprintf("%d reps", dose.Reps))
		}
	}
	if dose.Duration > 0 {
		parts = append(parts, fmt.Sprintf("%ds", dose.Duration))
	}
	return strings.Join(parts, " ")
}

// historyExerciseLines extracts one line per exercise of a
// recent session: proposed dose, performed dose when it
// differs or was skipped, and the rating labeled as rating
// the proposed dose (cycle 035). The three values stay
// separate so no reader folds the rating onto the performed
// dose. A swapped actual names both identities (cycle 043):
// the proposed line records the swap and keeps the rating,
// and the performed exercise gets its own line with the
// performed dose and no rating. Lines sort by exercise ID.
func historyExerciseLines(
	training model.Training,
	feedback model.TrainingFeedback,
) []string {
	type entry struct {
		proposed    model.Dose
		actual      model.Dose
		performed   bool
		performedID string
	}
	actuals := feedback.Actuals()
	entries := make(map[string]entry)
	performedEntries := make(map[string]model.Dose)
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				actual, recorded := actuals[activity.ID]
				performedDose, performed := activity.ActualDose(actual, recorded)
				proposed := activity.ProposedDose()
				swapped := recorded && actual.Swapped(activity.ExerciseID)
				if current, ok := entries[activity.ExerciseID]; !ok ||
					proposed.Above(current.proposed) {
					e := entry{
						proposed:  proposed,
						actual:    performedDose,
						performed: performed,
					}
					if swapped {
						e.actual = model.Dose{}
						e.performed = false
						e.performedID = actual.ExerciseID
					}
					entries[activity.ExerciseID] = e
				}
				if swapped && performed {
					if current, ok := performedEntries[actual.ExerciseID]; !ok ||
						performedDose.Above(current) {
						performedEntries[actual.ExerciseID] = performedDose
					}
				}
			}
		}
	}
	// an exercise also performed unswapped stands as performed
	// on its own line, whatever a swapped sibling instance did
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				actual, recorded := actuals[activity.ID]
				if recorded && actual.Swapped(activity.ExerciseID) {
					continue
				}
				performedDose, performed := activity.ActualDose(actual, recorded)
				if !performed {
					continue
				}
				if e, ok := entries[activity.ExerciseID]; ok && e.performedID != "" {
					e.actual = performedDose
					e.performed = true
					e.performedID = ""
					entries[activity.ExerciseID] = e
				}
			}
		}
	}
	var ratings map[string]string
	_ = json.Unmarshal(feedback.ActivityFeedback, &ratings)
	ids := make(map[string]bool)
	for id, e := range entries {
		if !e.proposed.IsZero() {
			ids[id] = true
		}
	}
	for id := range performedEntries {
		ids[id] = true
	}
	for id, rating := range ratings {
		if rating != "" {
			ids[id] = true
		}
	}
	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	lines := make([]string, 0, len(sorted))
	for _, id := range sorted {
		e := entries[id]
		line := id + ":"
		if !e.proposed.IsZero() {
			line += " proposed " + doseText(e.proposed)
			switch {
			case e.performedID != "":
				line += ", performed " + e.performedID + " instead"
				if dose, ok := performedEntries[e.performedID]; ok &&
					!dose.IsZero() {
					line += " " + doseText(dose)
				}
			case !e.performed:
				line += ", performed skipped"
			case e.actual != e.proposed:
				line += ", performed " + doseText(e.actual)
			}
		} else if dose, ok := performedEntries[id]; ok && !dose.IsZero() {
			// performed by swap, never proposed in this session:
			// its dose stands alone, no rating rates it
			line += " performed " + doseText(dose) + " (substitute)"
		}
		if rating := ratings[id]; rating != "" {
			if !e.proposed.IsZero() {
				line += ","
			}
			line += " rating " + rating + " (rates the proposed dose)"
		}
		lines = append(lines, line)
	}
	return lines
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

// sessionLoadLine renders one derived session load (cycle 031):
// hours since completion, duration, fractional sets per group in
// canonical order, challenge and heart rate only where recorded.
func sessionLoadLine(session model.SessionLoad) string {
	line := fmt.Sprintf("%.0f hours ago, %dmin", session.HoursAgo, session.DurationMins)
	for _, muscle := range model.MuscleGroups {
		sets := session.FractionalSets[muscle]
		if sets <= 0 {
			continue
		}
		line += fmt.Sprintf(", %s %.1f sets", muscle, sets)
		if challenge, recorded := session.Challenge[muscle]; recorded {
			line += fmt.Sprintf(" (challenge %d)", challenge)
		}
	}
	if session.AvgHR != nil {
		line += fmt.Sprintf(", avg HR %d", *session.AvgHR)
	}
	if session.MaxHR != nil {
		line += fmt.Sprintf(", max HR %d", *session.MaxHR)
	}
	return line
}

// externalWorkoutLine renders one external session (cycle 031):
// hours since end, type as data, duration, heart rate only where
// recorded. Absent heart rate renders as absent, never as light.
func externalWorkoutLine(workout model.ExternalWorkoutSummary) string {
	line := fmt.Sprintf("%.0f hours ago: %s, %dmin",
		workout.HoursAgo, workout.ExerciseType, workout.DurationMins)
	if workout.AvgHR != nil {
		line += fmt.Sprintf(", avg HR %d", *workout.AvgHR)
	}
	if workout.MaxHR != nil {
		line += fmt.Sprintf(", max HR %d", *workout.MaxHR)
	}
	return line
}
