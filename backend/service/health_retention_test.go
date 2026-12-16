package service

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// setupRetentionDB creates an in-memory DB with the tables SyncHealthData
// and GetHealthDaily touch, and swaps it into the global database.DB.
func setupRetentionDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	for _, stmt := range []string{
		`CREATE TABLE trainings (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			duration INTEGER NOT NULL,
			completed_in INTEGER,
			completed_at DATETIME
		)`,
		`CREATE TABLE partners (
			training_id TEXT NOT NULL,
			user_id TEXT NOT NULL
		)`,
		`CREATE TABLE health_sleep_daily (
			user_id TEXT NOT NULL,
			date DATE NOT NULL,
			sleep_hours REAL,
			synced_at DATETIME,
			PRIMARY KEY (user_id, date)
		)`,
		`CREATE TABLE health_recovery_daily (
			user_id TEXT NOT NULL,
			date DATE NOT NULL,
			resting_hr INTEGER,
			hrv_rmssd REAL,
			synced_at DATETIME,
			PRIMARY KEY (user_id, date)
		)`,
		`CREATE TABLE health_exercise_sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			training_id TEXT NULL,
			source_app TEXT,
			exercise_type TEXT NOT NULL,
			started_at DATETIME NOT NULL,
			ended_at DATETIME NOT NULL,
			avg_hr INTEGER,
			max_hr INTEGER,
			hc_record_id TEXT NOT NULL,
			synced_at DATETIME,
			UNIQUE (user_id, hc_record_id)
		)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("create schema: %v", err)
		}
	}
	restore := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = restore })
	return db
}

func insertRetentionSession(t *testing.T, db *gorm.DB, userID uuid.UUID, recordID, exerciseType string, startedAt time.Time, durationMins int, trainingID *uuid.UUID) {
	t.Helper()
	var trainingIDArg any
	if trainingID != nil {
		trainingIDArg = trainingID.String()
	}
	if err := db.Exec(
		`INSERT INTO health_exercise_sessions (id, user_id, training_id, exercise_type, started_at, ended_at, hc_record_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), userID.String(), trainingIDArg, exerciseType,
		startedAt, startedAt.Add(time.Duration(durationMins)*time.Minute), recordID,
	).Error; err != nil {
		t.Fatalf("insert session: %v", err)
	}
}

func countRetentionSessions(t *testing.T, db *gorm.DB, userID uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := db.Model(&model.HealthExerciseSession{}).Where("user_id = ?", userID).Count(&n).Error; err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	return n
}

func TestSyncHealthData_Retention35Days(t *testing.T) {
	db := setupRetentionDB(t)
	userID := uuid.New()
	now := time.Now().UTC()

	// 20 and 28 days old: inside the 35-day retention, outside the old 10-day rule
	insertRetentionSession(t, db, userID, "run-20d", "RUNNING", now.AddDate(0, 0, -20), 30, nil)
	insertRetentionSession(t, db, userID, "swim-28d", "SWIMMING", now.AddDate(0, 0, -28), 45, nil)
	// 40 days old: past retention, must be deleted
	insertRetentionSession(t, db, userID, "run-40d", "RUNNING", now.AddDate(0, 0, -40), 30, nil)
	// linked sessions stay with the training whatever their age
	linkedID := uuid.New()
	insertRetentionSession(t, db, userID, "linked-40d", "STRENGTH_TRAINING", now.AddDate(0, 0, -40), 60, &linkedID)

	if _, err := SyncHealthData(userID, model.HealthSyncRequest{}, time.UTC); err != nil {
		t.Fatalf("SyncHealthData: %v", err)
	}

	if n := countRetentionSessions(t, db, userID); n != 3 {
		t.Fatalf("sessions after sync = %d, want 3 (20d, 28d and linked 40d survive)", n)
	}
	var ids []string
	if err := db.Model(&model.HealthExerciseSession{}).Where("user_id = ?", userID).
		Pluck("hc_record_id", &ids).Error; err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	for _, want := range []string{"run-20d", "swim-28d", "linked-40d"} {
		found := false
		for _, id := range ids {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Errorf("session %q missing after sync, want it kept", want)
		}
	}

	// the survivors still count: 2 valid unlinked sessions in the total
	total, err := GetTrainingsCompleteCount(userID)
	if err != nil {
		t.Fatalf("GetTrainingsCompleteCount: %v", err)
	}
	if total != 2 {
		t.Fatalf("total = %d, want 2 (20d RUNNING + 28d SWIMMING)", total)
	}
}

func TestSyncHealthData_IngestCutoff35Days(t *testing.T) {
	db := setupRetentionDB(t)
	userID := uuid.New()
	now := time.Now().UTC()

	// a session 20 days old is accepted; one 40 days old is skipped
	if _, err := SyncHealthData(userID, model.HealthSyncRequest{
		Sessions: []model.HealthSyncSession{
			{
				HCRecordID: "run-20d", ExerciseType: "RUNNING",
				StartedAt: now.AddDate(0, 0, -20).UnixMilli(),
				EndedAt:   now.AddDate(0, 0, -20).Add(30 * time.Minute).UnixMilli(),
			},
			{
				HCRecordID: "run-40d", ExerciseType: "RUNNING",
				StartedAt: now.AddDate(0, 0, -40).UnixMilli(),
				EndedAt:   now.AddDate(0, 0, -40).Add(30 * time.Minute).UnixMilli(),
			},
		},
	}, time.UTC); err != nil {
		t.Fatalf("SyncHealthData: %v", err)
	}

	if n := countRetentionSessions(t, db, userID); n != 1 {
		t.Fatalf("sessions after sync = %d, want 1 (only the 20-day-old ingest)", n)
	}
}

func TestGetHealthDaily_ListWindowStill10Days(t *testing.T) {
	db := setupRetentionDB(t)
	userID := uuid.New()
	now := time.Now().UTC()

	// the list stays a 10-day register (Q-011): an 11-day-old session is
	// stored and counted, but does not appear in the daily list
	insertRetentionSession(t, db, userID, "run-2d", "RUNNING", now.AddDate(0, 0, -2), 30, nil)
	insertRetentionSession(t, db, userID, "walk-1d", "WALKING", now.AddDate(0, 0, -1), 30, nil)
	insertRetentionSession(t, db, userID, "run-11d", "RUNNING", now.AddDate(0, 0, -11), 30, nil)

	daily, err := GetHealthDaily(userID, time.UTC)
	if err != nil {
		t.Fatalf("GetHealthDaily: %v", err)
	}
	if len(daily.Sessions) != 2 {
		t.Fatalf("daily sessions = %d, want 2 (2d and 1d only)", len(daily.Sessions))
	}
	for _, s := range daily.Sessions {
		if s.HCRecordID == "run-11d" {
			t.Error("11-day-old session appears in the daily list, want it outside the 10-day window")
		}
	}
}
