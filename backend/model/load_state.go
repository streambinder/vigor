package model

import (
	"sort"
	"time"

	"github.com/google/uuid"
)

// Recent-load state (cycle 031). One deterministic derivation from
// recorded work, computed on read and never stored, shared by the
// homepage readiness probe and training generation. The tier
// thresholds are calibrated operational triggers anchored in the
// dose and recovery literature, not measured breakpoints: the
// cycle spec records the evidence audit and the calibration
// numbers. Fractional sets count 1.0 primary and 0.5 secondary,
// the stimulus-accounting convention the weekly counter uses.
//
// codegen:skip

// LoadTier is the demanding tier one session reaches for one
// muscle group.
// codegen:skip
type LoadTier int

const (
	LoadTierNone LoadTier = iota
	LoadTierModerate
	LoadTierHard
)

// String renders the tier for prompt state and reason lines.
func (t LoadTier) String() string {
	switch t {
	case LoadTierHard:
		return "hard"
	case LoadTierModerate:
		return "moderate"
	default:
		return "light"
	}
}

// Tier thresholds, in fractional sets for one group in one
// session (cycle 031, Q-002 ratified, calibrated in plan).
const (
	LoadHardSets     = 6.0
	LoadModerateSets = 3.0
)

// Restraint windows in hours since completion (Q-001 ratified).
const (
	LoadCautiousWindowHours = 24.0
	LoadRestWindowHours     = 48.0
	LoadWindowHours         = 72.0
)

// SessionLoad is one completed session inside the load window.
// codegen:skip
type SessionLoad struct {
	TrainingID     uuid.UUID
	HoursAgo       float64
	DurationMins   int
	FractionalSets map[string]float64
	Challenge      map[string]int
	AvgHR          *int
	MaxHR          *int
}

// GroupLoad aggregates the window for one muscle group. The
// recorded session is the one that drives the restraint: the
// strongest restraint first, the most recent inside it.
// codegen:skip
type GroupLoad struct {
	Muscle         string
	HoursAgo       float64
	FractionalSets float64
	Challenge      *int
	Tier           LoadTier
	Sets24         float64
	Sets48         float64
	Sets72         float64
	Rest           bool
	Cautious       bool
}

// LoadState is the derived recent-load state.
// codegen:skip
type LoadState struct {
	Sessions []SessionLoad
	Groups   []GroupLoad
	External []ExternalWorkoutSummary
	// Status is the readiness load status derived from the tiers:
	// poor, caution, or good. Empty when no Vigor session sits in
	// the window, so external-only load keeps the app fallback.
	Status string
}

// RestGroups returns the groups the load state rests.
func (s LoadState) RestGroups() map[string]bool {
	rest := make(map[string]bool)
	for _, group := range s.Groups {
		if group.Rest {
			rest[group.Muscle] = true
		}
	}
	return rest
}

// CautiousGroups returns the groups the load state scales
// cautiously. A rested group is never also cautious.
func (s LoadState) CautiousGroups() map[string]bool {
	cautious := make(map[string]bool)
	for _, group := range s.Groups {
		if group.Cautious && !group.Rest {
			cautious[group.Muscle] = true
		}
	}
	return cautious
}

// Group returns the aggregated load of one muscle group.
func (s LoadState) Group(muscle string) (GroupLoad, bool) {
	for _, group := range s.Groups {
		if group.Muscle == muscle {
			return group, true
		}
	}
	return GroupLoad{}, false
}

// loadTierOf classifies one session's load on one group.
// Challenge 2 is the recorded at-the-limit effort signal; with
// at least the moderate dose it enters the hard tier.
// Challenge 0 is the recorded barely-challenged signal; it
// caps the tier at moderate whatever the dose, so volume the
// user reported as barely challenging never rests the group
// (cycle 053). Rest, cautious scaling, capacity, and readiness
// all derive from this one classification.
func loadTierOf(sets float64, challenge *int) LoadTier {
	if challenge != nil && *challenge == 0 {
		if sets >= LoadModerateSets {
			return LoadTierModerate
		}
		return LoadTierNone
	}
	if sets >= LoadHardSets || (challenge != nil && *challenge == 2 && sets >= LoadModerateSets) {
		return LoadTierHard
	}
	if sets >= LoadModerateSets {
		return LoadTierModerate
	}
	return LoadTierNone
}

// restraintRank orders restraint strength for group aggregation.
func restraintRank(rest, cautious bool) int {
	switch {
	case rest:
		return 2
	case cautious:
		return 1
	default:
		return 0
	}
}

// DeriveLoadState computes the recent-load state from recorded
// work. Catalog exercises resolve activity exercise IDs to
// muscle groups; an unknown ID counts zero and never errors, as
// the weekly counter already behaves. Skipped actuals leave the
// count; absent actuals keep the prescription standing. Absent
// challenge and heart rate stay absent, never zero.
func DeriveLoadState(
	now time.Time,
	trainings []Training,
	feedback map[uuid.UUID]TrainingFeedback,
	heartRate map[uuid.UUID]*HealthExerciseSession,
	catalog []Exercise,
	external []ExternalWorkoutSummary,
) LoadState {
	byID := make(map[string]Exercise, len(catalog))
	for _, ex := range catalog {
		byID[ex.ID] = ex
	}

	state := LoadState{External: external}
	groups := make(map[string]*GroupLoad)

	ordered := append([]Training{}, trainings...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return trainingCompletedAt(ordered[i]).After(trainingCompletedAt(ordered[j]))
	})

	for _, training := range ordered {
		completedAt := trainingCompletedAt(training)
		hoursAgo := now.Sub(completedAt).Hours()
		if hoursAgo < 0 || hoursAgo > LoadWindowHours {
			continue
		}
		session := SessionLoad{
			TrainingID:     training.ID,
			HoursAgo:       hoursAgo,
			FractionalSets: FractionalSetsOf(training, feedback[training.ID], byID),
		}
		if training.CompletedIn != nil && *training.CompletedIn > 0 {
			session.DurationMins = *training.CompletedIn / 60
		} else {
			session.DurationMins = training.Duration / 60
		}
		if fb, ok := feedback[training.ID]; ok {
			if challenge := fb.Challenge(); len(challenge) > 0 {
				session.Challenge = make(map[string]int, len(challenge))
				for muscle, value := range challenge {
					if ValidMuscleGroup(muscle) {
						session.Challenge[muscle] = value
					}
				}
			}
		}
		if hr, ok := heartRate[training.ID]; ok && hr != nil {
			session.AvgHR = hr.AvgHR
			session.MaxHR = hr.MaxHR
		}
		state.Sessions = append(state.Sessions, session)

		for _, muscle := range MuscleGroups {
			sets := session.FractionalSets[muscle]
			if sets <= 0 {
				continue
			}
			group, ok := groups[muscle]
			if !ok {
				group = &GroupLoad{Muscle: muscle, HoursAgo: hoursAgo}
				groups[muscle] = group
			}
			if hoursAgo <= LoadCautiousWindowHours {
				group.Sets24 += sets
			}
			if hoursAgo <= LoadRestWindowHours {
				group.Sets48 += sets
			}
			group.Sets72 += sets

			var challenge *int
			if value, recorded := session.Challenge[muscle]; recorded {
				challenge = &value
			}
			tier := loadTierOf(sets, challenge)
			rest := tier == LoadTierHard && hoursAgo < LoadRestWindowHours
			cautious := !rest &&
				((tier == LoadTierModerate && hoursAgo < LoadCautiousWindowHours) ||
					(tier == LoadTierHard && hoursAgo >= LoadRestWindowHours))
			rank := restraintRank(rest, cautious)
			current := restraintRank(group.Rest, group.Cautious)
			// Sessions arrive most recent first: the first record
			// at the strongest rank is the driving session.
			if group.Tier == LoadTierNone && group.FractionalSets == 0 || rank > current {
				group.HoursAgo = hoursAgo
				group.FractionalSets = sets
				group.Challenge = challenge
				group.Tier = tier
				group.Rest = rest
				group.Cautious = cautious
			}
		}
	}

	for _, muscle := range MuscleGroups {
		if group, ok := groups[muscle]; ok {
			state.Groups = append(state.Groups, *group)
		}
	}
	state.Status = loadStatus(state)
	return state
}

// loadStatus derives the readiness load status from the tiers.
// Poor needs a hard load inside 24 hours, or a hard load with
// challenge 2 inside the rest window. Any restraint is caution.
// Sessions without restraint are good. No session, no status.
func loadStatus(state LoadState) string {
	if len(state.Sessions) == 0 {
		return ""
	}
	status := "good"
	for _, group := range state.Groups {
		switch {
		case group.Rest && (group.HoursAgo < LoadCautiousWindowHours ||
			(group.Challenge != nil && *group.Challenge == 2)):
			return "poor"
		case group.Rest || group.Cautious:
			status = "caution"
		}
	}
	return status
}

// trainingCompletedAt is the moment a session counts from: its
// completion, or its creation when completion is not recorded.
func trainingCompletedAt(training Training) time.Time {
	if training.CompletedAt != nil {
		return *training.CompletedAt
	}
	return training.CreatedAt
}

// FractionalSetsOf counts one session's fractional sets per
// muscle group from its work routines: 1.0 primary, 0.5
// secondary, block repeats as sets, skipped actuals excluded.
// A swapped actual counts the performed exercise's muscles
// (cycle 043): the accounting follows the work done. It is the
// one counting core the load derivation and the weekly
// reservation counter share (cycle 031).
func FractionalSetsOf(
	training Training,
	feedback TrainingFeedback,
	byID map[string]Exercise,
) map[string]float64 {
	actuals := feedback.Actuals()
	sets := make(map[string]float64)
	for _, routine := range training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			repeats := float64(block.Repeats)
			if repeats <= 0 {
				repeats = 1
			}
			for _, activity := range block.Activities {
				actual, recorded := actuals[activity.ID]
				if recorded && actual.Skipped {
					continue
				}
				ex, ok := byID[actual.PerformedExerciseID(activity.ExerciseID)]
				if !ok {
					continue
				}
				for _, muscle := range PrimaryMusclesOf(ex) {
					if ValidMuscleGroup(muscle) {
						sets[muscle] += repeats
					}
				}
				for _, muscle := range ex.SecondaryMuscles {
					if ValidMuscleGroup(muscle) {
						sets[muscle] += repeats * 0.5
					}
				}
			}
		}
	}
	return sets
}

// PrimaryMusclesOf returns the primary muscle groups of an
// exercise, falling back to the first listed muscle for catalog
// rows without the primary/secondary split.
func PrimaryMusclesOf(ex Exercise) []string {
	if len(ex.PrimaryMuscles) > 0 {
		return []string(ex.PrimaryMuscles)
	}
	if len(ex.Muscles) > 0 {
		return []string{ex.Muscles[0]}
	}
	return nil
}
