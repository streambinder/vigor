package llm

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

func actualsTraining() model.Training {
	return model.Training{
		ID:   uuid.New(),
		Name: "Session",
		Routines: []model.Routine{{
			Type: "work",
			Blocks: []model.Block{{
				Repeats: 3,
				Activities: []model.Activity{
					{ID: "act-bench", ExerciseID: "bench-press", Name: "Bench Press", Reps: 8, WeightKg: 40},
					{ID: "act-squat", ExerciseID: "squat", Name: "Squat", Reps: 8, WeightKg: 60},
				},
			}},
		}},
	}
}

// The rating rates the proposed dose: signals extract proposed
// and actual separately, and the performed load reads the
// actual. A skipped exercise reports no performed load.
func TestCollectExerciseSignalsDoses(t *testing.T) {
	training := actualsTraining()
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"impossible"}`),
			ActivityActuals: datatypes.JSON(
				`{"act-bench":{"weightKg":30},"act-squat":{"skipped":true}}`),
		},
	}

	signals := collectExerciseSignals([]model.Training{training}, feedback)
	sig := signals["bench-press"]
	if sig == nil || sig.latest != "impossible" || !sig.latestReduced {
		t.Fatalf("bench signal = %+v", sig)
	}
	if sig.latestProposed.WeightKg != 40 || sig.latestActual.WeightKg != 30 {
		t.Fatalf("bench doses proposed %+v actual %+v",
			sig.latestProposed, sig.latestActual)
	}
	if !sig.performed || sig.lastWeight != 30 || sig.lastReps != 8 {
		t.Fatalf("bench performed = %+v", sig)
	}
	if sig := signals["squat"]; sig != nil && sig.performed {
		t.Fatalf("squat signal must not be performed: %+v", sig)
	}
	if training.Routines[0].Blocks[0].Activities[0].WeightKg != 40 {
		t.Fatal("proposal mutated")
	}
}

func TestCollectExerciseSignalsWithoutFeedback(t *testing.T) {
	training := actualsTraining()
	signals := collectExerciseSignals(
		[]model.Training{training}, map[uuid.UUID]model.TrainingFeedback{})
	sig := signals["bench-press"]
	if sig == nil || !sig.performed || sig.lastWeight != 40 || sig.latest != "" {
		t.Fatalf("bench signal = %+v", sig)
	}
}

// Cycle 035 regression: impossible on the proposed 40kg with
// 30kg performed neither avoids nor replaces the exercise. The
// progression records the recalibration already performed.
func TestHistoryNodeImpossibleWithReducedActual(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	training := actualsTraining()
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"impossible"}`),
			ActivityActuals:  datatypes.JSON(`{"act-bench":{"weightKg":30}}`),
		},
	}
	result, _, err := runHistoryNode(
		context.Background(), []model.Training{training}, feedback,
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 0 {
		t.Fatalf("avoid = %v, want none", result.AvoidExercises)
	}
	if len(result.Progressions) != 1 {
		t.Fatalf("progressions = %+v", result.Progressions)
	}
	p := result.Progressions[0]
	if p.Action != "decrease_weight" || p.Signal != "impossible" ||
		float64(p.FromWeight) != 40 || float64(p.ToWeight) != 30 {
		t.Fatalf("progression = %+v, want decrease 40 to 30", p)
	}
}

// Too hard with a reduced actual does not decrease further and
// does not count toward the two-strike avoid, across sessions.
func TestHistoryNodeTooHardWithReducedActual(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	var trainings []model.Training
	feedback := map[uuid.UUID]model.TrainingFeedback{}
	for range 2 {
		training := actualsTraining()
		trainings = append(trainings, training)
		feedback[training.ID] = model.TrainingFeedback{
			ActivityFeedback: datatypes.JSON(`{"bench-press":"too_hard"}`),
			ActivityActuals:  datatypes.JSON(`{"act-bench":{"weightKg":30}}`),
		}
	}
	result, _, err := runHistoryNode(
		context.Background(), trainings, feedback,
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 0 {
		t.Fatalf("avoid = %v, want none", result.AvoidExercises)
	}
	bench := result.Progressions[0]
	if bench.ExerciseID != "bench-press" ||
		bench.Action != "decrease_weight" ||
		float64(bench.ToWeight) != 30 {
		t.Fatalf("progressions = %+v", result.Progressions)
	}
}

// A reps-only correction recalibrates reps, and the history
// state the decision model reads names proposed, performed,
// and the rating anchor.
func TestHistoryNodeReducedRepsAndState(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	training := actualsTraining()
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"too_hard"}`),
			ActivityActuals:  datatypes.JSON(`{"act-bench":{"reps":5}}`),
		},
	}
	result, step, err := runHistoryNode(
		context.Background(), []model.Training{training}, feedback,
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.Progressions) != 1 ||
		result.Progressions[0].Action != "decrease_reps" ||
		result.Progressions[0].FromReps != 8 ||
		result.Progressions[0].ToReps != 5 {
		t.Fatalf("progressions = %+v", result.Progressions)
	}
	if !strings.Contains(step.DM.Data().State,
		"bench-press: proposed 40kg×8, performed 40kg×5, "+
			"rating too_hard (rates the proposed dose)") {
		t.Fatalf("history state = %q", step.DM.Data().State)
	}
}

// Unmitigated ratings: a first impossible at the proposed
// dose recalibrates and keeps the exercise (cycle 037), a
// repeated impossible avoids and replaces, two too-hard
// sessions at the proposed dose avoid.
func TestHistoryNodeUnmitigatedRatings(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	training := actualsTraining()
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"impossible"}`),
		},
	}
	result, _, err := runHistoryNode(
		context.Background(), []model.Training{training}, feedback,
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 0 ||
		len(result.Progressions) != 1 ||
		result.Progressions[0].Action != "decrease_weight" ||
		result.Progressions[0].Signal != "impossible" ||
		float64(result.Progressions[0].FromWeight) != 40 {
		t.Fatalf("first impossible = %+v, want recalibrate, no avoid", result)
	}

	// the same impossible rating again after recalibration
	// avoids and replaces
	var impossibleTrainings []model.Training
	impossibleFeedback := map[uuid.UUID]model.TrainingFeedback{}
	for range 2 {
		session := actualsTraining()
		impossibleTrainings = append(impossibleTrainings, session)
		impossibleFeedback[session.ID] = model.TrainingFeedback{
			ActivityFeedback: datatypes.JSON(`{"bench-press":"impossible"}`),
		}
	}
	result, _, err = runHistoryNode(
		context.Background(), impossibleTrainings, impossibleFeedback,
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 1 ||
		result.AvoidExercises[0] != "bench-press" ||
		len(result.Progressions) == 0 ||
		result.Progressions[0].Action != "replace" {
		t.Fatalf("repeated impossible = %+v, want avoid and replace", result)
	}

	var trainings []model.Training
	feedback = map[uuid.UUID]model.TrainingFeedback{}
	for range 2 {
		session := actualsTraining()
		trainings = append(trainings, session)
		feedback[session.ID] = model.TrainingFeedback{
			ActivityFeedback: datatypes.JSON(`{"bench-press":"too_hard"}`),
		}
	}
	result, _, err = runHistoryNode(
		context.Background(), trainings, feedback,
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 1 ||
		result.AvoidExercises[0] != "bench-press" {
		t.Fatalf("avoid = %v, want [bench-press]", result.AvoidExercises)
	}
}
