package llm

// The long anchor window (cycle 079): anchor, rating, and
// avoid extraction reads the last 24 completed sessions with
// no age limit, beside the recent window that history state,
// challenge, joint pain, and load state keep. An outdated
// clue prices with time decay instead of dying at 14 days:
// the recency exclusion and the old anchor window were the
// same 14 days, so a non-favorite exercise re-entered the
// pool exactly when its anchor died and restarted from a
// discounted similar prior.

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

const (
	// anchorDecayTauDays and anchorDecayFloor declare the
	// decay curve: max(floor, exp(-age/tau)). At 14 days the
	// factor is 0.98, at 90 days 0.88, at 180 days 0.77, and
	// the floor holds from about 300 days.
	anchorDecayTauDays = 700.0
	anchorDecayFloor   = 0.65
	// anchorRatingMaxAgeDays bounds a rating and the avoid
	// counts: older ratings degrade to unrated and the avoid
	// list expires.
	anchorRatingMaxAgeDays = 90
	// anchorStaleNoteDays bounds the prompt note: an anchor
	// older than the recent window is named with its age.
	anchorStaleNoteDays = 14
	// anchorMaterialDecay bounds the copy fact: decay over
	// five percent is material and may reach the user copy.
	anchorMaterialDecay = 0.95
)

// anchorDecayFactor returns the time decay of an anchor age
// in whole days.
func anchorDecayFactor(ageDays int) float64 {
	if ageDays <= 0 {
		return 1
	}
	return math.Max(anchorDecayFloor,
		math.Exp(-float64(ageDays)/anchorDecayTauDays))
}

// anchorAgeDays returns the whole days from a session time to
// the domain now. A missing timestamp proves no staleness and
// ages zero; a future timestamp ages zero.
func anchorAgeDays(at time.Time) int {
	if at.IsZero() {
		return 0
	}
	days := int(clock.Now().Sub(at).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

// anchorDecay reads the decay factor an anchor prices with.
// Zero means the anchor predates the field and prices
// undecayed.
func anchorDecay(anchor pipeline.LoadAnchor) float64 {
	if anchor.DecayFactor <= 0 {
		return 1
	}
	return anchor.DecayFactor
}

// loadAnchorFromSignal builds the anchor facts of one
// exercise from its extracted signal, age and decay included.
func loadAnchorFromSignal(
	exerciseID string,
	sig *exerciseSignal,
) pipeline.LoadAnchor {
	age := sig.seenAgeDays
	if sig.latest != "" {
		age = sig.ratingAgeDays
	}
	if sig.performed {
		age = sig.performedAgeDays
	}
	return pipeline.LoadAnchor{
		ExerciseID:       exerciseID,
		Performed:        sig.performed,
		LastWeight:       sig.lastWeight,
		LastReps:         sig.lastReps,
		Rating:           sig.latest,
		ProposedWeight:   sig.latestProposed.WeightKg,
		ProposedReps:     sig.latestProposed.Reps,
		ActualWeight:     sig.latestActual.WeightKg,
		ActualReps:       sig.latestActual.Reps,
		Reduced:          sig.latestReduced,
		ImpossibleCount:  sig.impossibleCount,
		AgeDays:          age,
		DecayFactor:      anchorDecayFactor(age),
		CapacityWeightKg: sig.capacityWeight,
	}
}

// anchorAvoided reports whether the avoid rules hold for one
// signal: impossible again after a recalibration, or
// consistently too hard, inside the rating age bound the
// counts already enforce. A mitigated latest rating stands
// instead: the correction was already performed (cycle 035).
func anchorAvoided(sig *exerciseSignal) bool {
	if sig.latestReduced &&
		(sig.latest == "impossible" || sig.latest == "too_hard") {
		return false
	}
	if sig.latest == "impossible" {
		return sig.impossibleCount >= 2
	}
	return sig.unmitigatedTooHard >= 2
}

// AnchorRecencyExemptions returns the exercises the recency
// exclusion must not hold (cycle 079): a performed anchor
// under a fresh challenge 0 on a primary muscle, so a barely
// challenged muscle can repeat the anchored exercise and
// progress it instead of rotating to a novel prior. Avoided
// and contraindicated exercises never exempt; rest and the
// other downstream filters keep their say. The catalog
// resolves primary muscles and contraindication matching;
// an exercise the catalog does not carry never exempts.
func AnchorRecencyExemptions(
	trainings []model.Training,
	feedback map[uuid.UUID]model.TrainingFeedback,
	catalog []model.Exercise,
	challenge map[string]int,
	contraindicatedPatterns []string,
) []string {
	if len(challenge) == 0 {
		return nil
	}
	byID := make(map[string]model.Exercise, len(catalog))
	for _, ex := range catalog {
		byID[ex.ID] = ex
	}
	signals := collectExerciseSignals(trainings, feedback)
	var exempt []string
	for exerciseID, sig := range signals {
		if !sig.performed || anchorAvoided(sig) {
			continue
		}
		ex, known := byID[exerciseID]
		if !known || matchesContraindicatedPattern(
			ex, contraindicatedPatterns) {
			continue
		}
		if challengeSignal(ex, challenge) != 0 {
			continue
		}
		exempt = append(exempt, exerciseID)
	}
	sort.Strings(exempt)
	return exempt
}

// staleAnchorNote renders the prompt lines of anchors older
// than the recent window: the exercise, the age, and the
// decay already priced into its target. A stale clue never
// presents as fresh; the note informs judgment and the exact
// target stays the priced one.
func staleAnchorNote(history pipeline.HistoryAnalysis) string {
	anchors := append([]pipeline.LoadAnchor{}, history.Anchors...)
	sort.Slice(anchors, func(i, j int) bool {
		return anchors[i].ExerciseID < anchors[j].ExerciseID
	})
	var lines []string
	for _, anchor := range anchors {
		if !anchor.Performed || anchor.AgeDays <= anchorStaleNoteDays {
			continue
		}
		lines = append(lines, fmt.Sprintf(
			"\nStale anchor: %s anchor from %d days ago, decayed to %.0f%% in its priced target; the clue is outdated, not a fresh dose.",
			anchor.ExerciseID, anchor.AgeDays,
			anchorDecay(anchor)*100))
	}
	return strings.Join(lines, "")
}

// materialDecayFact renders the copy fact of anchors whose
// decay is material: the only decay the user copy may name.
// Immaterial decay stays silent.
func materialDecayFact(history pipeline.HistoryAnalysis) string {
	anchors := append([]pipeline.LoadAnchor{}, history.Anchors...)
	sort.Slice(anchors, func(i, j int) bool {
		return anchors[i].ExerciseID < anchors[j].ExerciseID
	})
	var parts []string
	for _, anchor := range anchors {
		if !anchor.Performed ||
			anchorDecay(anchor) >= anchorMaterialDecay {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%d days ago)",
			anchor.ExerciseID, anchor.AgeDays))
	}
	if len(parts) == 0 {
		return ""
	}
	return "returning after a break, loads eased for " +
		strings.Join(parts, ", ")
}
