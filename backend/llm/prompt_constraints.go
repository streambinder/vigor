package llm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Structured prompt constraints (cycle 052). Extraction
// quotes subset scope and numeric caps; this file derives
// the one constraint record the DAG enforces. Precedence is
// declared in knowledge/features/prompt_constraints.json:
// contraindications hard floor, explicit prompt, gym
// prompt, methodology, capacity headroom. Code is generic:
// no exercise, language or muscle is named here.

// derivePromptConstraints folds scoped muscle elements and
// validated caps into the constraint record. The higher
// rank part owns the subset: an exclusive ask at request
// rank outranks a gym emphasis, and groups join only from
// the winning rank and mode. A muscle the prompt excluded
// never joins the subset.
func derivePromptConstraints(
	elements []pipeline.ExplicitElement,
	caps []pipeline.PromptCap,
) pipeline.PromptConstraints {
	constraints := pipeline.PromptConstraints{Caps: caps}
	excluded := make(map[string]bool)
	for _, element := range elements {
		if element.Kind == "exclusion" && element.ExerciseID == "" &&
			element.EquipmentID == "" && element.Pattern == "" &&
			element.Muscle != "" {
			excluded[element.Muscle] = true
		}
	}
	bestRank := 0
	mode := ""
	for _, element := range elements {
		if element.Kind != "muscle" || element.Muscle == "" ||
			element.Scope == "" || excluded[element.Muscle] {
			continue
		}
		if element.Rank > bestRank ||
			(element.Rank == bestRank && element.Scope == "exclusive") {
			bestRank = element.Rank
			mode = element.Scope
		}
	}
	if mode == "" {
		return constraints
	}
	seen := make(map[string]bool)
	for _, element := range elements {
		if element.Kind != "muscle" || element.Muscle == "" ||
			element.Scope != mode || element.Rank != bestRank ||
			excluded[element.Muscle] || seen[element.Muscle] {
			continue
		}
		seen[element.Muscle] = true
		constraints.SubsetMuscles = append(constraints.SubsetMuscles, element.Muscle)
	}
	sort.Strings(constraints.SubsetMuscles)
	if len(constraints.SubsetMuscles) > 0 {
		constraints.SubsetMode = mode
	}
	return constraints
}

// intersectRepeatsRange narrows the declared block repeats
// range by the sets/rounds cap (cycle 052): the maximum
// narrows and never widens; a cap below the declared
// minimum collapses the range to the cap and reports the
// conflict, the prompt winning softly.
func intersectRepeatsRange(
	declared model.CountRange,
	constraints pipeline.PromptConstraints,
) (model.CountRange, bool) {
	cap := constraints.RepeatsCap()
	if cap <= 0 {
		return declared, false
	}
	out := declared
	conflict := false
	if out.Max == 0 || cap < out.Max {
		out.Max = cap
	}
	if out.Min > cap {
		out.Min = cap
		conflict = true
	}
	return out, conflict
}

// promptConstraintConflicts records the opponents the
// constraints met (cycle 052): a cap below the declared
// methodology minimum, and a named pin outside an exclusive
// subset. The prompt wins each, declared for the rationale.
func promptConstraintConflicts(
	constraints pipeline.PromptConstraints,
	declared model.CountRange,
	resolution elementResolution,
) []pipeline.ConflictRecord {
	var records []pipeline.ConflictRecord
	if _, conflict := intersectRepeatsRange(declared, constraints); conflict {
		for _, cap := range constraints.Caps {
			if cap.Kind != "sets" && cap.Kind != "rounds" {
				continue
			}
			records = append(records, pipeline.ConflictRecord{
				Element: cap.Mention, Mention: cap.Mention,
				Kind: "cap", Source: cap.Source, Rank: cap.Rank,
				Opponent: "methodology", Winner: "prompt",
				Reason: fmt.Sprintf(
					"the prompt cap of %d %s is below the declared methodology minimum of %d; the cap wins and the range collapses to it",
					cap.Max, cap.Kind, declared.Min),
			})
		}
	}
	subset := constraints.ExclusiveSubset()
	if subset != nil {
		for _, pin := range resolution.pins {
			inside := false
			for _, muscle := range primaryMusclesOf(pin.exercise) {
				if subset[muscle] {
					inside = true
				}
			}
			if inside {
				continue
			}
			records = append(records, pipeline.ConflictRecord{
				Element: pin.element.Name, Mention: pin.element.Mention,
				Kind: pin.element.Kind, Source: pin.element.Source,
				Rank: pin.element.Rank, Opponent: "exclusive subset",
				Winner: "prompt", ExerciseID: pin.exercise.ID,
				Reason: "the named exercise wins over the exclusive muscle subset and stays in the session",
			})
		}
	}
	return records
}

// filterWorkPoolToSubset narrows the work pool to subset
// primary work plus pins (cycle 052): an exclusive ask
// serves no other primary muscle, while a named pin outside
// the subset wins and stays. Emphasis and no subset leave
// the pool untouched.
func filterWorkPoolToSubset(
	pool []model.Exercise,
	constraints pipeline.PromptConstraints,
	pinIDs map[string]bool,
) []model.Exercise {
	subset := constraints.ExclusiveSubset()
	if subset == nil {
		return pool
	}
	kept := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if pinIDs[ex.ID] {
			kept = append(kept, ex)
			continue
		}
		for _, muscle := range primaryMusclesOf(ex) {
			if subset[muscle] {
				kept = append(kept, ex)
				break
			}
		}
	}
	return kept
}

// promptConstraintNote renders the constraints for the
// selection and load nodes (cycle 052), beside the element
// note. Empty constraints render nothing.
func promptConstraintNote(constraints pipeline.PromptConstraints) string {
	var lines []string
	switch constraints.SubsetMode {
	case "exclusive":
		lines = append(lines, fmt.Sprintf(
			"- Muscle subset: only %s work; coverage counts inside the subset, named exercises excepted.",
			strings.Join(constraints.SubsetMuscles, ", ")))
	case "emphasis":
		lines = append(lines, fmt.Sprintf(
			"- Muscle emphasis: focus %s; the rest of the session still covers the other groups.",
			strings.Join(constraints.SubsetMuscles, ", ")))
	}
	for _, cap := range constraints.Caps {
		lines = append(lines, fmt.Sprintf(
			"- Numeric cap: at most %d %s, as asked (%s).",
			cap.Max, cap.Kind, cap.Mention))
	}
	if len(lines) == 0 {
		return ""
	}
	return "\nPrompt constraints (the user prompt wins over guidelines):\n" +
		strings.Join(lines, "\n") + "\n"
}
