package prompt

import (
	"fmt"
	"strings"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// loadableEquipment is the set of equipment IDs that require selecting a specific weight.
// apparatus/cardio equipment (pull-up bar, bench, rings, trx, treadmill, etc.) is excluded.
var loadableEquipment = map[string]bool{
	"barbell": true, "cable": true, "dumbbell": true, "ez barbell": true,
	"hammer": true, "kettlebell": true, "leverage machine": true, "medicine ball": true,
	"olympic barbell": true, "smith machine": true, "sled machine": true, "trap bar": true,
}

// hasLoadableEquipment returns true if the exercise uses any equipment that requires weight selection.
func hasLoadableEquipment(exercise model.Exercise) bool {
	for _, eq := range exercise.Equipment {
		if loadableEquipment[eq] {
			return true
		}
	}
	return false
}

// IsLoadableEquipment returns true if the given equipment ID requires weight selection.
func IsLoadableEquipment(eq string) bool {
	return loadableEquipment[eq]
}

// primaryMuscleOf returns the exercise's primary muscle group: the
// catalog field from cycle 020 when present, the legacy first
// muscle otherwise. Muscles[0] is not primary-first in the catalog.
func primaryMuscleOf(ex model.Exercise) string {
	if len(ex.PrimaryMuscles) > 0 {
		return ex.PrimaryMuscles[0]
	}
	if len(ex.Muscles) > 0 {
		return ex.Muscles[0]
	}
	return "other"
}

// groupExercisesByMuscle groups exercises by their primary muscle for structured [WORK] prompt output.
func groupExercisesByMuscle(exercises []model.Exercise) map[string][]model.Exercise {
	groups := make(map[string][]model.Exercise)
	for _, ex := range exercises {
		muscle := primaryMuscleOf(ex)
		groups[muscle] = append(groups[muscle], ex)
	}
	return groups
}

// workExerciseMuscleOrder returns muscle keys in the order they first appear in the exercise list,
// preserving the priority sort (favorites first) from retrieval.
func workExerciseMuscleOrder(exercises []model.Exercise) []string {
	seen := make(map[string]bool)
	var order []string
	for _, ex := range exercises {
		muscle := primaryMuscleOf(ex)
		if !seen[muscle] {
			seen[muscle] = true
			order = append(order, muscle)
		}
	}
	return order
}

func formatNumber(n int) string {
	if n < 0 {
		return "-" + formatNumber(-n)
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	// insert commas from the right
	result := make([]byte, 0, len(s)+(len(s)-1)/3)
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}

// workStructureFacts derives the ground-truth work counts the copy node must
// respect: work blocks, total rounds counting block repeats, and distinct work
// movements. Blocks and rounds come from the load programming so the numbers
// describe the session actually built; movements come from the selection's
// work phase (falling back to the load activities when the selection is
// empty) so a ladder's five movements are never mistaken for five rounds.
func workStructureFacts(load pipeline.LoadProgramming, exercises pipeline.ExerciseSelection) (blocks, rounds, movements int) {
	for _, r := range load.Routines {
		if r.Type != "work" {
			continue
		}
		for _, b := range r.Blocks {
			blocks++
			if b.Repeats > 0 {
				rounds += b.Repeats
			} else {
				rounds++
			}
		}
	}
	seen := make(map[string]bool)
	for _, ex := range exercises.Exercises {
		if ex.Phase == "work" && !seen[ex.ExerciseID] {
			seen[ex.ExerciseID] = true
			movements++
		}
	}
	if movements == 0 {
		for _, r := range load.Routines {
			if r.Type != "work" {
				continue
			}
			for _, b := range r.Blocks {
				for _, a := range b.Activities {
					if !seen[a.ExerciseID] {
						seen[a.ExerciseID] = true
						movements++
					}
				}
			}
		}
	}
	return blocks, rounds, movements
}

// exerciseParens builds the parenthetical metadata printed after a pool
// candidate ID: the lead part (the annotations for a work candidate, the
// primary muscle for a warmup or cooldown candidate), then the difficulty
// marker, the equipment list, and the form cues, joined by a middle dot.
// A difficulty of zero is the unrated default and renders no marker. The
// result is empty when no part has anything to show.
func exerciseParens(ex model.Exercise, lead string) string {
	var parts []string
	if lead != "" {
		parts = append(parts, lead)
	}
	if ex.Difficulty > 0 {
		parts = append(parts, fmt.Sprintf("d%d", ex.Difficulty))
	}
	if len(ex.Equipment) > 0 {
		parts = append(parts, strings.Join(ex.Equipment, ", "))
	}
	if len(ex.Cues) > 0 {
		parts = append(parts, "cues: "+strings.Join(ex.Cues, "; "))
	}
	return strings.Join(parts, " · ")
}

// exerciseAnnotations builds a comma-separated annotation string for an exercise
// (e.g. "weighted, timer-only, recent") for human-readable prompt output.
func exerciseAnnotations(ex model.Exercise, recentSet map[string]bool) string {
	var parts []string
	if hasLoadableEquipment(ex) {
		parts = append(parts, "weighted")
	}
	if ex.Mode == "duration" {
		parts = append(parts, "timer-only")
	} else if ex.Mode == "reps" {
		parts = append(parts, "reps-only")
	}
	if ex.Type != "" {
		parts = append(parts, "type:"+ex.Type)
	}
	// derived shortlist context (cycle 024, Q-001): catalog
	// fields only, no authored claim.
	if ex.Mechanic != "" {
		parts = append(parts, ex.Mechanic)
	}
	if ex.Force != "" {
		parts = append(parts, ex.Force)
	}
	if len(ex.MovementPattern) > 0 {
		parts = append(parts, strings.Join(ex.MovementPattern, "/"))
	}
	if len(ex.PrimaryMuscles) > 0 {
		parts = append(parts, "primary "+strings.Join(ex.PrimaryMuscles, "/"))
	}
	if len(ex.SecondaryMuscles) > 0 {
		parts = append(parts, "secondary "+strings.Join(ex.SecondaryMuscles, "/"))
	}
	parts = append(parts, ex.Flags...)
	if recentSet[ex.ID] {
		parts = append(parts, "recent")
	}
	return strings.Join(parts, ", ")
}
