package service

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

func swapSeedActivity(t *testing.T, db *gorm.DB, trainingID uuid.UUID) model.Activity {
	t.Helper()
	var activity model.Activity
	if err := db.Joins("JOIN blocks ON blocks.id = activities.block_id").
		Joins("JOIN routines ON routines.id = blocks.routine_id").
		Where("routines.training_id = ?", trainingID).First(&activity).Error; err != nil {
		t.Fatal(err)
	}
	return activity
}

// TestSwapActivityWorkoutView covers cycle 045: the proposal
// changes before completion, dose adapts to the chosen mode,
// and the hard rules fail loud.
func TestSwapActivityWorkoutView(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "swap@example.com", "")
	partnerID := seedCoverageUser(t, db, "swap-partner@example.com", "")
	strangerID := seedCoverageUser(t, db, "swap-stranger@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, false)
	activity := swapSeedActivity(t, db, trainingID)
	if err := db.Exec(`UPDATE activities SET weight_kg = 40 WHERE id = ?`, activity.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO partners (id, training_id, user_id) VALUES (?, ?, ?)`,
		uuid.NewString(), trainingID.String(), partnerID.String()).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := SwapActivity(ownerID, uuid.NewString(), "deadlift"); !errors.Is(err, ErrActivityNotFound) {
		t.Fatalf("missing activity err = %v", err)
	}
	if _, err := SwapActivity(strangerID, activity.ID, "deadlift"); !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("stranger err = %v", err)
	}
	if _, err := SwapActivity(ownerID, activity.ID, "no-such-exercise"); !errors.Is(err, ErrUnknownExercise) {
		t.Fatalf("unknown exercise err = %v", err)
	}
	if _, err := SwapActivity(ownerID, activity.ID, "hip-stretch"); !errors.Is(err, ErrMobilityInWork) {
		t.Fatalf("mobility in work err = %v", err)
	}

	// cycle 049: a loaded mobility pick enters work, and
	// mobility work swaps inside the flagged pool
	loaded, err := SwapActivity(ownerID, activity.ID, "windmill")
	if err != nil || loaded.ExerciseID != "windmill" {
		t.Fatalf("loaded mobility swap = %+v, %v", loaded, err)
	}
	loaded, err = SwapActivity(ownerID, activity.ID, "hip-stretch")
	if err != nil || loaded.ExerciseID != "hip-stretch" {
		t.Fatalf("mobility-session swap = %+v, %v", loaded, err)
	}
	if _, err := SwapActivity(ownerID, activity.ID, "squat"); err != nil {
		t.Fatalf("swap back to squat: %v", err)
	}

	// same exercise is a no-op
	same, err := SwapActivity(ownerID, activity.ID, "squat")
	if err != nil || same.ExerciseID != "squat" || same.Reps != 10 {
		t.Fatalf("no-op swap = %+v, %v", same, err)
	}

	// partner swaps to a duration exercise: reps clear, the
	// duration default lands, weight zeroes (not loadable)
	swapped, err := SwapActivity(partnerID, activity.ID, "plank")
	if err != nil {
		t.Fatalf("partner swap: %v", err)
	}
	if swapped.ExerciseID != "plank" || swapped.Reps != 0 || swapped.Duration != 30 || swapped.WeightKg != 0 {
		t.Fatalf("duration swap = %+v", swapped)
	}
	if len(swapped.Detail) == 0 || swapped.Name == "" {
		t.Fatal("swapped activity must carry the new exercise detail")
	}

	// back to a reps exercise: duration clears, reps default
	swapped, err = SwapActivity(ownerID, activity.ID, "deadlift")
	if err != nil {
		t.Fatalf("owner swap: %v", err)
	}
	if swapped.ExerciseID != "deadlift" || swapped.Reps != 10 || swapped.Duration != 0 {
		t.Fatalf("reps swap = %+v", swapped)
	}

	// impacted-muscle labels follow the swapped program
	var relabeled model.Training
	if err := db.First(&relabeled, "id = ?", trainingID).Error; err != nil {
		t.Fatal(err)
	}
	if len(relabeled.Muscles) != 2 || relabeled.Muscles[0] != "back" || relabeled.Muscles[1] != "glutes" {
		t.Fatalf("training muscles = %v, want [back glutes]", relabeled.Muscles)
	}

	// completed trainings reject swaps
	doneID := seedCoverageTraining(t, db, ownerID, true)
	doneActivity := swapSeedActivity(t, db, doneID)
	if _, err := SwapActivity(ownerID, doneActivity.ID, "deadlift"); !errors.Is(err, ErrTrainingCompleted) {
		t.Fatalf("completed err = %v", err)
	}
}

// TestSwapActivityPlanDeviation covers the plan branch: owner
// only, deviation recorded and replaced on re-swap.
func TestSwapActivityPlanDeviation(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "swap-plan@example.com", "")
	partnerID := seedCoverageUser(t, db, "swap-plan-partner@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, false)
	activity := swapSeedActivity(t, db, trainingID)
	planID := uuid.NewString()
	if err := db.Exec(`UPDATE trainings SET plan_id = ? WHERE id = ?`, planID, trainingID.String()).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE activities SET plan_slot_id = 'slot-1' WHERE id = ?`, activity.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO partners (id, training_id, user_id) VALUES (?, ?, ?)`,
		uuid.NewString(), trainingID.String(), partnerID.String()).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := SwapActivity(partnerID, activity.ID, "deadlift"); !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("partner plan swap err = %v", err)
	}
	if _, err := SwapActivity(ownerID, activity.ID, "deadlift"); err != nil {
		t.Fatalf("owner plan swap: %v", err)
	}
	if _, err := SwapActivity(ownerID, activity.ID, "push-up"); err != nil {
		t.Fatalf("owner plan re-swap: %v", err)
	}

	var training model.Training
	if err := db.First(&training, "id = ?", trainingID).Error; err != nil {
		t.Fatal(err)
	}
	deviations := training.PlanDeviations.Data()
	if len(deviations) != 1 {
		t.Fatalf("deviations = %+v, want one replaced deviation", deviations)
	}
	deviation := deviations[0]
	if deviation.SlotID != "slot-1" || deviation.ExerciseID != "squat" ||
		deviation.ReplacementID != "push-up" || deviation.Kind != model.PlanDeviationSwap ||
		deviation.Reason != "user" {
		t.Fatalf("deviation = %+v", deviation)
	}
}
