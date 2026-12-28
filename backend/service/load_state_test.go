package service

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
)

// Empty inputs derive an empty load state without touching the
// feedback, heart-rate, or catalog tables.
func TestLoadRecentLoadStateEmpty(t *testing.T) {
	setupReadinessDB(t)
	userID := uuid.New()
	now := time.Now().UTC()

	if got := batchFeedback(userID, nil); len(got) != 0 {
		t.Fatalf("batchFeedback empty = %v", got)
	}
	if got := batchHeartRate(userID, nil); len(got) != 0 {
		t.Fatalf("batchHeartRate empty = %v", got)
	}
	if got, err := catalogExercisesFor(nil, nil); err != nil || got != nil {
		t.Fatalf("catalogExercisesFor empty = %v, %v", got, err)
	}

	state, err := loadRecentLoadState(userID, nil, now)
	if err != nil {
		t.Fatalf("loadRecentLoadState: %v", err)
	}
	if len(state.Sessions) != 0 {
		t.Fatalf("sessions = %v, want none", state.Sessions)
	}

	snapshot := &model.HealthSnapshot{ExternalWorkouts: []model.ExternalWorkoutSummary{
		{DaysAgo: 1, HoursAgo: 20, ExerciseType: "STRENGTH_TRAINING", DurationMins: 45},
	}}
	state, err = loadRecentLoadState(userID, snapshot, now)
	if err != nil {
		t.Fatalf("loadRecentLoadState external: %v", err)
	}
	if len(state.External) != 1 {
		t.Fatalf("external = %v, want the snapshot session", state.External)
	}
}

// Batch loaders key feedback and linked heart rate by training;
// an unlinked health session never lands in the map.
func TestLoadStateBatchLoaders(t *testing.T) {
	setupReadinessDB(t)
	if err := database.DB.Exec(`CREATE TABLE training_feedbacks (
		id TEXT PRIMARY KEY, training_id TEXT, user_id TEXT,
		quality BOOLEAN, quality_reason TEXT, message TEXT,
		activity_feedback TEXT, activity_actuals TEXT,
		muscle_challenge TEXT, joint_pain_muscles TEXT,
		created_at DATETIME, updated_at DATETIME
	)`).Error; err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	training := model.Training{ID: uuid.New(), UserID: userID}
	other := model.Training{ID: uuid.New(), UserID: userID}
	now := time.Now().UTC()

	if err := database.DB.Exec(
		`INSERT INTO training_feedbacks (id, training_id, user_id, message)
		 VALUES (?, ?, ?, 'solid')`,
		uuid.New().String(), training.ID.String(), userID.String(),
	).Error; err != nil {
		t.Fatal(err)
	}
	feedback := batchFeedback(userID, []model.Training{training, other})
	if len(feedback) != 1 || feedback[training.ID].Message != "solid" {
		t.Fatalf("feedback = %v", feedback)
	}

	for _, row := range []struct {
		trainingID any
		avgHR      int
	}{
		{training.ID.String(), 130},
		{nil, 90},
	} {
		if err := database.DB.Exec(
			`INSERT INTO health_exercise_sessions
			 (id, user_id, training_id, started_at, ended_at, avg_hr, max_hr)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			uuid.New().String(), userID.String(), row.trainingID,
			now.Add(-time.Hour), now, row.avgHR, row.avgHR+20,
		).Error; err != nil {
			t.Fatal(err)
		}
	}
	heartRate := batchHeartRate(userID, []model.Training{training, other})
	if len(heartRate) != 1 || heartRate[training.ID] == nil ||
		heartRate[training.ID].AvgHR == nil || *heartRate[training.ID].AvgHR != 130 {
		t.Fatalf("heartRate = %v", heartRate)
	}
}
