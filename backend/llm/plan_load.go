package llm

import (
	"sort"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// CollectLoadAnchors extracts the per-exercise anchor facts of
// cycle 037 from completed trainings and their feedback. The
// plan resolution of cycle 028 reads the same anchors the
// custom generation reads, so progression semantics stay one.
func CollectLoadAnchors(
	trainings []model.Training,
	feedback map[uuid.UUID]model.TrainingFeedback,
) []pipeline.LoadAnchor {
	signals := collectExerciseSignals(trainings, feedback)
	exerciseIDs := make([]string, 0, len(signals))
	for exerciseID := range signals {
		exerciseIDs = append(exerciseIDs, exerciseID)
	}
	sort.Strings(exerciseIDs)
	anchors := make([]pipeline.LoadAnchor, 0, len(exerciseIDs))
	for _, exerciseID := range exerciseIDs {
		sig := signals[exerciseID]
		anchors = append(anchors, pipeline.LoadAnchor{
			ExerciseID:      exerciseID,
			Performed:       sig.performed,
			LastWeight:      sig.lastWeight,
			LastReps:        sig.lastReps,
			Rating:          sig.latest,
			ProposedWeight:  sig.latestProposed.WeightKg,
			ProposedReps:    sig.latestProposed.Reps,
			ActualWeight:    sig.latestActual.WeightKg,
			ActualReps:      sig.latestActual.Reps,
			Reduced:         sig.latestReduced,
			ImpossibleCount: sig.impossibleCount,
		})
	}
	return anchors
}

// ExtractLoadTarget computes the exact load target of one
// exercise at one prescribed rep count, through the declared
// class rules of cycle 037. The rep range collapses to the
// prescription: the plan dose is fixed, so progression moves
// the load and never the reps.
func ExtractLoadTarget(
	exerciseID string,
	prescribedReps int,
	catalog map[string]model.Exercise,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	bodyweightKg float64,
) (pipeline.LoadTarget, bool) {
	if prescribedReps <= 0 {
		return pipeline.LoadTarget{}, false
	}
	load := model.MethodologyLoad{
		Kind:             model.LoadKindRepRange,
		RepRange:         model.CountRange{Min: prescribedReps, Max: prescribedReps},
		OKRepIncrement:   1,
		EasyRepIncrement: 1,
	}
	// the plan path carries no challenge context (cycle 053
	// boundary): its targets keep the rated and prior rules.
	targets := extractLoadTargets(
		[]pipeline.SelectedExercise{{ExerciseID: exerciseID, Phase: "work"}},
		catalog, anchors, classes, load, bodyweightKg, nil,
	)
	if len(targets) == 0 {
		return pipeline.LoadTarget{}, false
	}
	return targets[0], true
}
