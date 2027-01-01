package service

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

func alternativeSeedActivity(t *testing.T, db *gorm.DB, trainingID uuid.UUID) model.Activity {
	t.Helper()
	var activity model.Activity
	if err := db.Joins("JOIN blocks ON blocks.id = activities.block_id").
		Joins("JOIN routines ON routines.id = blocks.routine_id").
		Where("routines.training_id = ?", trainingID).First(&activity).Error; err != nil {
		t.Fatal(err)
	}
	return activity
}

// TestRandomAlternativePlanSlot covers cycle 080 on a plan
// training: the query proposes the next slot alternative
// with its dose, advances from the excluded performed
// exercise, is owner-only, and writes nothing.
func TestRandomAlternativePlanSlot(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "alternative-plan@example.com", "")
	partnerID := seedCoverageUser(t, db, "alternative-plan-partner@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, false)
	activity := alternativeSeedActivity(t, db, trainingID)

	rest := 90
	weight := 40.0
	snapshot, err := json.Marshal(model.PlanDay{
		ID: "day-a",
		Work: []model.PlanSection{{
			ID: "main",
			Blocks: []model.PlanBlock{{
				ID: "block-1", Repeats: 3,
				Slots: []model.PlanSlot{{
					ID: "slot-1",
					Alternatives: []model.PlanAlternative{
						{ExerciseID: "squat", Reps: 8},
						{ExerciseID: "deadlift", Reps: 5, Rest: &rest, WeightKg: &weight},
						{ExerciseID: "push-up", Reps: 12},
					},
				}},
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE trainings SET plan_id = ?, plan_snapshot = ? WHERE id = ?`,
		uuid.NewString(), string(snapshot), trainingID.String()).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE activities SET plan_slot_id = 'slot-1' WHERE id = ?`, activity.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO partners (id, training_id, user_id) VALUES (?, ?, ?)`,
		uuid.NewString(), trainingID.String(), partnerID.String()).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := RandomAlternativeFor(partnerID, activity.ID, ""); !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("partner plan alternative err = %v", err)
	}

	alternative, err := RandomAlternativeFor(ownerID, activity.ID, "")
	if err != nil {
		t.Fatalf("owner plan alternative: %v", err)
	}
	if alternative.Exercise.ID != "deadlift" || alternative.Reps == nil || *alternative.Reps != 5 ||
		alternative.Rest == nil || *alternative.Rest != 90 ||
		alternative.WeightKg == nil || *alternative.WeightKg != 40 {
		t.Fatalf("alternative = %+v", alternative)
	}

	// asking again with the performed exercise excluded
	// advances to the following slot alternative
	next, err := RandomAlternativeFor(ownerID, activity.ID, "deadlift")
	if err != nil {
		t.Fatalf("excluded plan alternative: %v", err)
	}
	if next.Exercise.ID != "push-up" || next.Reps == nil || *next.Reps != 12 {
		t.Fatalf("next alternative = %+v", next)
	}

	// the query wrote nothing: proposal and deviations stand
	var stored model.Activity
	if err := db.First(&stored, "id = ?", activity.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.ExerciseID != "squat" {
		t.Fatalf("stored exercise = %q, want squat", stored.ExerciseID)
	}
	var training model.Training
	if err := db.First(&training, "id = ?", trainingID).Error; err != nil {
		t.Fatal(err)
	}
	if len(training.PlanDeviations.Data()) != 0 {
		t.Fatalf("deviations = %+v, want none", training.PlanDeviations.Data())
	}
}

// TestValidateActivityActualsRest covers the cycle 080 rest
// field: a negative performed rest fails loud, a deviation
// stands.
func TestValidateActivityActualsRest(t *testing.T) {
	activity := model.Activity{ID: "activity-1", ExerciseID: "squat"}
	training := &model.Training{Routines: []model.Routine{{
		Blocks: []model.Block{{Activities: []model.Activity{activity}}},
	}}}

	negative := -30
	if _, err := validateActivityActuals(training, map[string]model.ActivityActual{
		activity.ID: {Rest: &negative},
	}); !errors.Is(err, ErrInvalidActivityActuals) {
		t.Fatalf("negative rest err = %v", err)
	}

	rest := 45
	normalized, err := validateActivityActuals(training, map[string]model.ActivityActual{
		activity.ID: {Rest: &rest},
	})
	if err != nil {
		t.Fatalf("rest actual: %v", err)
	}
	if normalized[activity.ID].Rest == nil || *normalized[activity.ID].Rest != 45 {
		t.Fatalf("normalized = %+v", normalized)
	}
}
