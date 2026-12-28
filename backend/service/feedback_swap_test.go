package service

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
)

// Cycle 043: a swapped actual validates against the knowledge
// catalog. Unknown ID, swap with skipped, and a swap without
// an explicit performed dose fail loud; a swap to the proposed
// exercise normalizes away; a valid swap stores as sent.
func TestFeedbackSwapValidation(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "swap-validation@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, true)
	activityID := seededActivityID(t, db, trainingID)
	reps := 10

	cases := map[string]model.ActivityActual{
		"unknown exercise":  {ExerciseID: "no-such-exercise", Reps: &reps},
		"swap and skipped":  {ExerciseID: "push-up", Reps: &reps, Skipped: true},
		"swap without dose": {ExerciseID: "push-up"},
	}
	for name, actual := range cases {
		actuals := map[string]model.ActivityActual{activityID: actual}
		if _, err := UpdateTrainingFeedback(ownerID, trainingID.String(),
			nil, "", "", nil, actuals, nil, nil, nil,
		); !errors.Is(err, ErrInvalidActivityActuals) {
			t.Fatalf("%s: err = %v, want ErrInvalidActivityActuals", name, err)
		}
	}

	// swap to the proposed exercise itself is no swap
	same := map[string]model.ActivityActual{
		activityID: {ExerciseID: "squat", Reps: &reps},
	}
	if _, err := UpdateTrainingFeedback(ownerID, trainingID.String(),
		nil, "", "", nil, same, nil, nil, nil); err != nil {
		t.Fatalf("swap to proposed: %v", err)
	}
	fb, err := GetUserFeedback(ownerID, trainingID.String())
	if err != nil || fb == nil {
		t.Fatalf("GetUserFeedback = %+v, %v", fb, err)
	}
	if got := fb.Actuals()[activityID]; got.ExerciseID != "" ||
		got.Reps == nil || *got.Reps != reps {
		t.Fatalf("normalized actual = %+v, want reps only", got)
	}

	// a valid swap stores identity, name snapshot, and dose
	swapped := map[string]model.ActivityActual{
		activityID: {ExerciseID: "push-up", Name: "Push-Up", Reps: &reps},
	}
	if _, err := UpdateTrainingFeedback(ownerID, trainingID.String(),
		nil, "", "", nil, swapped, nil, nil, nil); err != nil {
		t.Fatalf("valid swap: %v", err)
	}
	fb, err = GetUserFeedback(ownerID, trainingID.String())
	if err != nil || fb == nil {
		t.Fatalf("GetUserFeedback = %+v, %v", fb, err)
	}
	if got := fb.Actuals()[activityID]; got.ExerciseID != "push-up" ||
		got.Name != "Push-Up" || got.Reps == nil || *got.Reps != reps {
		t.Fatalf("stored swap = %+v", got)
	}
}

// Cycle 043: a plan training derives the swap deviation from
// the owner's feedback on each save. Re-saving never
// duplicates it, removing the swap removes it, and a partner's
// feedback never writes deviations.
func TestFeedbackSwapPlanDeviationIdempotent(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "swap-plan@example.com", "")
	partnerID := seedCoverageUser(t, db, "swap-partner@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, false)
	activityID := seededActivityID(t, db, trainingID)
	planID := uuid.New()
	if err := db.Exec(`UPDATE trainings SET plan_id = ? WHERE id = ?`,
		planID.String(), trainingID.String()).Error; err != nil {
		t.Fatalf("mark plan training: %v", err)
	}
	if err := db.Exec(`UPDATE activities SET plan_slot_id = 'slot-1'
		WHERE id = ?`, activityID).Error; err != nil {
		t.Fatalf("mark plan slot: %v", err)
	}
	if err := db.Exec(`INSERT INTO partners (id, training_id, user_id)
		VALUES (?, ?, ?)`, uuid.NewString(), trainingID.String(),
		partnerID.String()).Error; err != nil {
		t.Fatalf("seed partner: %v", err)
	}

	reps := 10
	swapped := map[string]model.ActivityActual{
		activityID: {ExerciseID: "push-up", Name: "Push-Up", Reps: &reps},
	}
	training, err := CompleteTraining(ownerID, trainingID.String(),
		nil, "", "", nil, swapped, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("CompleteTraining with swap: %v", err)
	}
	deviations := training.PlanDeviations.Data()
	if len(deviations) != 1 || deviations[0].Kind != model.PlanDeviationSwap ||
		deviations[0].SlotID != "slot-1" ||
		deviations[0].ExerciseID != "squat" ||
		deviations[0].ReplacementID != "push-up" ||
		deviations[0].Reason != feedbackSwapReason {
		t.Fatalf("deviations = %+v, want one feedback swap", deviations)
	}

	// re-saving the same feedback derives the same single record
	for range 2 {
		training, err = UpdateTrainingFeedback(ownerID, trainingID.String(),
			nil, "", "", nil, swapped, nil, nil, nil)
		if err != nil {
			t.Fatalf("UpdateTrainingFeedback re-save: %v", err)
		}
		if got := training.PlanDeviations.Data(); len(got) != 1 {
			t.Fatalf("deviations after re-save = %+v, want one", got)
		}
	}

	// a partner's different swap never rewrites the record
	partnerSwap := map[string]model.ActivityActual{
		activityID: {ExerciseID: "deadlift", Name: "Deadlift", Reps: &reps},
	}
	training, err = UpdateTrainingFeedback(partnerID, trainingID.String(),
		nil, "", "", nil, partnerSwap, nil, nil, nil)
	if err != nil {
		t.Fatalf("partner feedback: %v", err)
	}
	if got := training.PlanDeviations.Data(); len(got) != 1 ||
		got[0].ReplacementID != "push-up" {
		t.Fatalf("deviations after partner feedback = %+v", got)
	}

	// removing the swap removes the derived deviation
	training, err = UpdateTrainingFeedback(ownerID, trainingID.String(),
		nil, "", "", nil, map[string]model.ActivityActual{},
		nil, nil, nil)
	if err != nil {
		t.Fatalf("UpdateTrainingFeedback clear: %v", err)
	}
	if got := training.PlanDeviations.Data(); len(got) != 0 {
		t.Fatalf("deviations after clearing swap = %+v, want none", got)
	}
}

// Cycle 043: proficiency follows the performed identity at the
// actual weight, proposed modifiers drop for a swap, skipped
// records nothing, and two swaps to one exercise deduplicate.
func TestRecordProficienciesSwappedAndSkipped(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "swap-proficiency@example.com", "")
	trainingID := uuid.New()
	exerciseMap := map[string]*model.Exercise{
		"squat":   {ID: "squat", Muscles: []string{"quads"}, Difficulty: 50},
		"push-up": {ID: "push-up", Muscles: []string{"chest"}, Difficulty: 30},
		"plank":   {ID: "plank", Muscles: []string{"core"}, Difficulty: 20},
	}
	modifierMap := map[string]*model.Modifier{
		"weight": {ID: "weight", IsWeighted: true, ProgressionImpact: 0.5},
	}
	activities := []*model.Activity{
		{ID: "a1", ExerciseID: "squat", Modifiers: []string{"weight"}, WeightKg: 60},
		{ID: "a2", ExerciseID: "plank"},
		{ID: "a3", ExerciseID: "plank"},
	}
	reps := 12
	weight := 10.0
	actuals := map[string]model.ActivityActual{
		"a1": {ExerciseID: "push-up", Reps: &reps, WeightKg: &weight},
		"a2": {Skipped: true},
		"a3": {ExerciseID: "push-up", Reps: &reps},
	}
	feedback := map[string]string{"squat": "ok", "plank": "ok"}
	if err := RecordProficiencies(userID, trainingID, activities,
		feedback, actuals, exerciseMap, modifierMap); err != nil {
		t.Fatalf("RecordProficiencies: %v", err)
	}
	var rows []model.Proficiency
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Muscle != "chest" || rows[0].Value != 30 {
		t.Fatalf("proficiency rows = %+v, want chest 30 only", rows)
	}
}

// Cycle 043: muscle impact heats the performed muscles and a
// skipped activity heats nothing.
func TestCalculateMuscleImpactSwappedAndSkipped(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "swap-impact@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, true)
	activityID := seededActivityID(t, db, trainingID)
	reps := 10
	swapped := map[string]model.ActivityActual{
		activityID: {ExerciseID: "push-up", Name: "Push-Up", Reps: &reps},
	}
	if _, err := UpdateTrainingFeedback(ownerID, trainingID.String(),
		nil, "", "", nil, swapped, nil, nil, nil); err != nil {
		t.Fatalf("swap feedback: %v", err)
	}
	exercises := map[string]*model.Exercise{
		"squat":   {ID: "squat", Muscles: []string{"quads", "glutes"}},
		"push-up": {ID: "push-up", Muscles: []string{"chest", "arms"}},
	}
	allMuscles := map[string]bool{
		"quads": true, "glutes": true, "chest": true, "arms": true,
	}
	impact := CalculateMuscleImpact(ownerID, exercises, allMuscles)
	if impact["chest"].Heat <= 0 || impact["arms"].Heat <= 0 {
		t.Fatalf("performed impact = %+v, want chest and arms heated", impact)
	}
	if impact["quads"].Heat != 0 || impact["glutes"].Heat != 0 {
		t.Fatalf("proposed impact = %+v, want quads and glutes cold", impact)
	}

	skipped := map[string]model.ActivityActual{
		activityID: {Skipped: true},
	}
	if _, err := UpdateTrainingFeedback(ownerID, trainingID.String(),
		nil, "", "", nil, skipped, nil, nil, nil); err != nil {
		t.Fatalf("skip feedback: %v", err)
	}
	impact = CalculateMuscleImpact(ownerID, exercises, allMuscles)
	for muscle, value := range impact {
		if value.Heat != 0 {
			t.Fatalf("skipped impact %s = %+v, want cold", muscle, value)
		}
	}
}

// Cycle 043: performed IDs join the recent exclusion list and
// the catalog resolution the load accounting reads.
func TestRecentPerformedAndCatalogResolution(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "swap-recent@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, true)
	activityID := seededActivityID(t, db, trainingID)
	reps := 10
	swapped := map[string]model.ActivityActual{
		activityID: {ExerciseID: "push-up", Name: "Push-Up", Reps: &reps},
	}
	if _, err := UpdateTrainingFeedback(ownerID, trainingID.String(),
		nil, "", "", nil, swapped, nil, nil, nil); err != nil {
		t.Fatalf("swap feedback: %v", err)
	}

	ids := recentPerformedExerciseIDs(ownerID, time.Now().Add(-24*time.Hour))
	if len(ids) != 1 || ids[0] != "push-up" {
		t.Fatalf("recent performed IDs = %v, want [push-up]", ids)
	}
	if got := recentPerformedExerciseIDs(uuid.New(),
		time.Now().Add(-24*time.Hour)); len(got) != 0 {
		t.Fatalf("other user recent performed IDs = %v, want none", got)
	}

	training := model.Training{
		ID: trainingID,
		Routines: []model.Routine{{Type: "work", Blocks: []model.Block{
			{Repeats: 1, Activities: []model.Activity{
				{ID: activityID, ExerciseID: "squat"},
			}},
		}}},
	}
	feedback := batchFeedback(ownerID, []model.Training{training})
	catalog, err := catalogExercisesFor([]model.Training{training}, feedback)
	if err != nil {
		t.Fatalf("catalogExercisesFor: %v", err)
	}
	found := make(map[string]bool)
	for _, ex := range catalog {
		found[ex.ID] = true
	}
	if !found["squat"] || !found["push-up"] {
		t.Fatalf("catalog = %v, want proposed and performed", found)
	}
}
