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
		context.Background(), "", []model.Training{training}, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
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
		context.Background(), "", trainings, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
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
		context.Background(), "", []model.Training{training}, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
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
		context.Background(), "", []model.Training{training}, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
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
		context.Background(), "", impossibleTrainings, impossibleFeedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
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
		context.Background(), "", trainings, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 1 ||
		result.AvoidExercises[0] != "bench-press" {
		t.Fatalf("avoid = %v, want [bench-press]", result.AvoidExercises)
	}
}

// Cycle 043: a swap splits the identities. The performed
// exercise learns the performed dose as an anchor with no
// rating; the proposed exercise keeps the rating, unmitigated,
// because it was not performed below the proposal, it was
// replaced.
func TestCollectExerciseSignalsSwapSplit(t *testing.T) {
	training := actualsTraining()
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"impossible"}`),
			ActivityActuals: datatypes.JSON(
				`{"act-bench":{"exerciseId":"dumbbell-press","reps":10,"weightKg":20}}`),
		},
	}
	signals := collectExerciseSignals([]model.Training{training}, feedback)

	performed := signals["dumbbell-press"]
	if performed == nil || !performed.performed ||
		performed.lastWeight != 20 || performed.lastReps != 10 {
		t.Fatalf("performed signal = %+v, want anchor 20kgx10", performed)
	}
	if performed.latest != "" {
		t.Fatalf("rating transferred to performed: %+v", performed)
	}
	if len(performed.sessions) != 1 {
		t.Fatalf("performed sessions = %+v, want one deload entry", performed.sessions)
	}

	proposed := signals["bench-press"]
	if proposed == nil || proposed.latest != "impossible" ||
		proposed.latestReduced || !proposed.latestSwapped ||
		proposed.impossibleCount != 1 {
		t.Fatalf("proposed signal = %+v, want unmitigated impossible", proposed)
	}
	if proposed.performed {
		t.Fatalf("proposed credited with performed load: %+v", proposed)
	}
	if proposed.latestProposed.WeightKg != 40 ||
		!proposed.latestActual.IsZero() {
		t.Fatalf("proposed doses = %+v/%+v, want 40 and absent",
			proposed.latestProposed, proposed.latestActual)
	}

	// the anchor facts carry the same split for plan resolution
	anchors := CollectLoadAnchors([]model.Training{training}, feedback)
	byID := make(map[string]bool)
	for _, anchor := range anchors {
		byID[anchor.ExerciseID] = anchor.Performed
		if anchor.ExerciseID == "dumbbell-press" &&
			(anchor.LastWeight != 20 || anchor.Rating != "") {
			t.Fatalf("performed anchor = %+v", anchor)
		}
		if anchor.ExerciseID == "bench-press" &&
			(anchor.Performed || anchor.Rating != "impossible" ||
				anchor.ProposedWeight != 40 || anchor.Reduced) {
			t.Fatalf("proposed anchor = %+v", anchor)
		}
	}
	if !byID["dumbbell-press"] {
		t.Fatalf("anchors = %+v, want performed dumbbell-press", anchors)
	}
}

// Cycle 043: impossible with a swap counts toward the avoid
// fold like an unmitigated impossible; twice swapped away and
// rated impossible, the proposed exercise leaves the pool. An
// easy rating with a swap progresses the proposed exercise
// from the proposed dose.
func TestHistoryNodeSwapRatings(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	var trainings []model.Training
	feedback := map[uuid.UUID]model.TrainingFeedback{}
	for range 2 {
		session := actualsTraining()
		trainings = append(trainings, session)
		feedback[session.ID] = model.TrainingFeedback{
			ActivityFeedback: datatypes.JSON(`{"bench-press":"impossible"}`),
			ActivityActuals: datatypes.JSON(
				`{"act-bench":{"exerciseId":"push-up","reps":12}}`),
		}
	}
	result, _, err := runHistoryNode(
		context.Background(), "", trainings, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(result.AvoidExercises) != 1 ||
		result.AvoidExercises[0] != "bench-press" {
		t.Fatalf("avoid = %v, want [bench-press]", result.AvoidExercises)
	}

	training := actualsTraining()
	feedback = map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"easy"}`),
			ActivityActuals: datatypes.JSON(
				`{"act-bench":{"exerciseId":"push-up","reps":12}}`),
		},
	}
	result, step, err := runHistoryNode(
		context.Background(), "", []model.Training{training}, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	found := false
	for _, p := range result.Progressions {
		if p.ExerciseID == "bench-press" {
			found = true
			if p.Action != "progress" || float64(p.FromWeight) != 40 ||
				p.FromReps != 8 {
				t.Fatalf("progression = %+v, want progress from proposed 40kgx8", p)
			}
		}
	}
	if !found {
		t.Fatalf("progressions = %+v, want bench-press", result.Progressions)
	}
	state := step.DM.Data().State
	if !strings.Contains(state,
		"bench-press: proposed 40kg×8, performed push-up instead 12 reps, "+
			"rating easy (rates the proposed dose)") {
		t.Fatalf("history state missing proposed swap line: %q", state)
	}
	if !strings.Contains(state, "push-up: performed 12 reps (substitute)") {
		t.Fatalf("history state missing performed line: %q", state)
	}
}

// Cycle 043: an exercise also performed unswapped in the
// session stands as performed; a swapped sibling instance
// does not unmitigate its rating.
func TestCollectExerciseSignalsSwapSiblingPerformed(t *testing.T) {
	training := actualsTraining()
	training.Routines[0].Blocks[0].Activities = append(
		training.Routines[0].Blocks[0].Activities,
		model.Activity{
			ID: "act-bench-2", ExerciseID: "bench-press",
			Name: "Bench Press", Reps: 8, WeightKg: 40,
		})
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"impossible"}`),
			ActivityActuals: datatypes.JSON(
				`{"act-bench":{"exerciseId":"push-up","reps":12},` +
					`"act-bench-2":{"weightKg":30}}`),
		},
	}
	sig := collectExerciseSignals([]model.Training{training}, feedback)["bench-press"]
	if sig == nil || !sig.latestReduced || sig.latestSwapped ||
		sig.impossibleCount != 0 {
		t.Fatalf("sibling signal = %+v, want mitigated performed", sig)
	}
	if !sig.performed || sig.lastWeight != 30 {
		t.Fatalf("sibling performed = %+v, want 30kg anchor", sig)
	}
}

// Cycle 053: the stalled deload stays off for an unrated
// exercise executed at the proposed dose across two flat
// sessions, and still fires when the executed dose is below
// the proposal or a rating records the stall.
func TestHistoryNodeUnratedDeloadGuard(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	run := func(feedback map[uuid.UUID]model.TrainingFeedback,
		trainings []model.Training,
	) []string {
		result, _, err := runHistoryNode(context.Background(), "",
			trainings, feedback, nil, nil, nil, nil, NewKnowledgeTracker())
		if err != nil {
			t.Fatalf("runHistoryNode: %v", err)
		}
		var actions []string
		for _, p := range result.Progressions {
			actions = append(actions, p.ExerciseID+":"+p.Action)
		}
		return actions
	}
	twoSessions := func() []model.Training {
		return []model.Training{actualsTraining(), actualsTraining()}
	}

	// unrated, executed exactly as proposed in both sessions:
	// no deload for either exercise
	actions := run(map[uuid.UUID]model.TrainingFeedback{}, twoSessions())
	for _, action := range actions {
		if strings.HasSuffix(action, ":deload") {
			t.Fatalf("unrated executed proposal deloaded: %v", actions)
		}
	}

	// unrated, executed below the proposal in the latest
	// session: the stall still deloads
	trainings := twoSessions()
	feedback := map[uuid.UUID]model.TrainingFeedback{
		trainings[0].ID: {
			ActivityActuals: datatypes.JSON(`{"act-bench":{"weightKg":30}}`),
		},
	}
	actions = run(feedback, trainings)
	found := false
	for _, action := range actions {
		if action == "bench-press:deload" {
			found = true
		}
		if action == "squat:deload" {
			t.Fatalf("squat executed as proposed deloaded: %v", actions)
		}
	}
	if !found {
		t.Fatalf("unrated below proposal did not deload: %v", actions)
	}

	// rated ok at a flat dose: the rated stall still deloads
	trainings = twoSessions()
	feedback = map[uuid.UUID]model.TrainingFeedback{
		trainings[0].ID: {
			ActivityFeedback: datatypes.JSON(`{"bench-press":"ok"}`),
		},
	}
	actions = run(feedback, trainings)
	found = false
	for _, action := range actions {
		if action == "bench-press:deload" {
			found = true
		}
	}
	if !found {
		t.Fatalf("rated stall did not deload: %v", actions)
	}
}

// Cycle 064: a performed bodyweight dose anchors at its
// repetitions with weight zero, so the no-load channel has an
// executed dose to progress from. A skipped bodyweight dose
// records no anchor.
func TestCollectExerciseSignalsBodyweightAnchor(t *testing.T) {
	training := model.Training{
		ID:   uuid.New(),
		Name: "Session",
		Routines: []model.Routine{{
			Type: "work",
			Blocks: []model.Block{{
				Repeats: 3,
				Activities: []model.Activity{
					{ID: "act-pull", ExerciseID: "bodyweight-pull", Reps: 6},
					{ID: "act-push", ExerciseID: "bodyweight-push", Reps: 10},
				},
			}},
		}},
	}
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityActuals: datatypes.JSON(
				`{"act-pull":{"reps":5},"act-push":{"skipped":true}}`),
		},
	}
	signals := collectExerciseSignals([]model.Training{training}, feedback)
	sig := signals["bodyweight-pull"]
	if sig == nil || !sig.performed || sig.lastWeight != 0 ||
		sig.lastReps != 5 {
		t.Fatalf("bodyweight signal = %+v, want performed x5 at weight 0", sig)
	}
	if sig := signals["bodyweight-push"]; sig != nil && sig.performed {
		t.Fatalf("skipped bodyweight signal must not be performed: %+v", sig)
	}
	anchors := CollectLoadAnchors([]model.Training{training}, feedback)
	found := false
	for _, anchor := range anchors {
		if anchor.ExerciseID == "bodyweight-pull" {
			found = anchor.Performed && anchor.LastReps == 5 &&
				anchor.LastWeight == 0
		}
	}
	if !found {
		t.Fatalf("bodyweight anchor missing from %+v", anchors)
	}
}
