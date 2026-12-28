package service

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
)

// Recent-load derivation inputs (cycle 031). The derivation
// itself is pure model code; this file loads its recorded inputs:
// completed sessions with routines, per-session feedback, linked
// heart-rate aggregates, and catalog exercises resolved by ID so
// a session counts the same work whatever pool generation later
// retrieves.

// catalogExercisesFor resolves every exercise ID the trainings
// reference against the knowledge catalog, proposed and swapped
// performed alike (cycle 043): the muscle accounting follows
// the performed identity, so its catalog record must resolve.
// Unknown IDs stay absent and count zero in the derivation,
// never an error.
func catalogExercisesFor(
	trainings []model.Training,
	feedback map[uuid.UUID]model.TrainingFeedback,
) ([]model.Exercise, error) {
	seen := make(map[string]bool)
	var ids []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, training := range trainings {
		for _, routine := range training.Routines {
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					add(activity.ExerciseID)
				}
			}
		}
		for _, actual := range feedback[training.ID].Actuals() {
			add(actual.ExerciseID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var exercises []model.Exercise
	if err := database.Knowledge.Where("id IN ?", ids).Find(&exercises).Error; err != nil {
		return nil, fmt.Errorf("load catalog exercises: %w", err)
	}
	return exercises, nil
}

// batchFeedback loads per-session feedback for the trainings.
func batchFeedback(userID uuid.UUID, trainings []model.Training) map[uuid.UUID]model.TrainingFeedback {
	feedback := make(map[uuid.UUID]model.TrainingFeedback)
	if len(trainings) == 0 {
		return feedback
	}
	ids := make([]uuid.UUID, len(trainings))
	for i, training := range trainings {
		ids[i] = training.ID
	}
	var rows []model.TrainingFeedback
	database.DB.Where("user_id = ? AND training_id IN ?", userID, ids).Find(&rows)
	for _, row := range rows {
		feedback[row.TrainingID] = row
	}
	return feedback
}

// batchHeartRate loads linked heart-rate aggregates for the
// trainings.
func batchHeartRate(userID uuid.UUID, trainings []model.Training) map[uuid.UUID]*model.HealthExerciseSession {
	heartRate := make(map[uuid.UUID]*model.HealthExerciseSession)
	if len(trainings) == 0 {
		return heartRate
	}
	ids := make([]uuid.UUID, len(trainings))
	for i, training := range trainings {
		ids[i] = training.ID
	}
	var sessions []model.HealthExerciseSession
	database.DB.Select("training_id, avg_hr, max_hr").
		Where("user_id = ? AND training_id IN ?", userID, ids).
		Find(&sessions)
	for i := range sessions {
		if sessions[i].TrainingID != nil {
			heartRate[*sessions[i].TrainingID] = &sessions[i]
		}
	}
	return heartRate
}

// loadRecentLoadState derives the homepage load state: completed
// sessions inside the 72-hour window with routines preloaded,
// feedback and linked heart rate batch-loaded, catalog resolved
// by ID, external sessions from the health snapshot.
func loadRecentLoadState(
	userID uuid.UUID,
	snapshot *model.HealthSnapshot,
	now time.Time,
) (model.LoadState, error) {
	var trainings []model.Training
	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("user_id = ? AND completed_at IS NOT NULL AND completed_at > ?",
			userID, now.Add(-time.Duration(model.LoadWindowHours)*time.Hour)).
		Order("completed_at DESC").
		Limit(20).
		Find(&trainings).Error; err != nil {
		return model.LoadState{}, fmt.Errorf("readiness trainings: %w", err)
	}
	feedback := batchFeedback(userID, trainings)
	catalog, err := catalogExercisesFor(trainings, feedback)
	if err != nil {
		return model.LoadState{}, err
	}
	var external []model.ExternalWorkoutSummary
	if snapshot != nil {
		external = snapshot.ExternalWorkouts
	}
	return model.DeriveLoadState(now, trainings,
		feedback,
		batchHeartRate(userID, trainings),
		catalog, external), nil
}
