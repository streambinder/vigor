package model

import "errors"

// MuscleGroups is the canonical muscle-group vocabulary (cycle
// 025): the seven groups per-muscle feedback is keyed by. The
// order is the canonical order every normalized list follows.
var MuscleGroups = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}

// ErrInvalidMuscleFeedback marks a per-muscle feedback payload
// naming a muscle outside MuscleGroups or a challenge value
// outside 0..2. The handler maps it to a 400.
var ErrInvalidMuscleFeedback = errors.New("invalid muscle feedback")

// ValidMuscleGroup reports whether id is one of the seven
// canonical muscle groups.
func ValidMuscleGroup(id string) bool {
	for _, group := range MuscleGroups {
		if group == id {
			return true
		}
	}
	return false
}

// NormalizeMuscleChallenge validates a challenge map (muscle ID
// to 0, 1 or 2; 1 is neutral) and returns the deviation-only
// form stored on the feedback row: neutral entries drop out, so
// an unmoved slider costs no storage and reads as no signal. A
// nil map stays nil: the conditional upsert reads nil as "leave
// the stored value untouched", an empty non-nil map as "clear".
func NormalizeMuscleChallenge(challenge map[string]int) (map[string]int, error) {
	if challenge == nil {
		return nil, nil
	}
	normalized := make(map[string]int, len(challenge))
	for muscle, value := range challenge {
		if !ValidMuscleGroup(muscle) || value < 0 || value > 2 {
			return nil, ErrInvalidMuscleFeedback
		}
		if value != 1 {
			normalized[muscle] = value
		}
	}
	return normalized, nil
}

// NormalizeMuscleList validates a muscle-group list (still-sore,
// joint pain), deduplicates it and returns it in canonical
// group order. A nil list stays nil, with the same conditional
// upsert meaning as NormalizeMuscleChallenge.
func NormalizeMuscleList(muscles []string) ([]string, error) {
	if muscles == nil {
		return nil, nil
	}
	seen := make(map[string]bool, len(muscles))
	for _, muscle := range muscles {
		if !ValidMuscleGroup(muscle) {
			return nil, ErrInvalidMuscleFeedback
		}
		seen[muscle] = true
	}
	normalized := make([]string, 0, len(seen))
	for _, group := range MuscleGroups {
		if seen[group] {
			normalized = append(normalized, group)
		}
	}
	return normalized, nil
}
