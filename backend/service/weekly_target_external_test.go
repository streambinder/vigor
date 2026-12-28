package service

import (
	"sort"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"gorm.io/gorm"
)

// setupWeeklyTargetDB creates an in-memory DB with the minimal trainings,
// partners and health_exercise_sessions tables and swaps it into the
// global database.DB. It is the seeded mini-eval dataset of cycle 019:
// the "before" is the same dataset on the pre-cycle code, which counts
// only Vigor trainings.
func setupWeeklyTargetDB(t *testing.T) *gorm.DB {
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
			methodology TEXT NOT NULL,
			duration INTEGER NOT NULL,
			completed_at DATETIME
		)`,
		`CREATE TABLE partners (
			training_id TEXT NOT NULL,
			user_id TEXT NOT NULL
		)`,
		`CREATE TABLE health_exercise_sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			training_id TEXT NULL,
			exercise_type TEXT NOT NULL,
			started_at DATETIME NOT NULL,
			ended_at DATETIME NOT NULL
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

func insertWeeklyTraining(t *testing.T, db *gorm.DB, userID uuid.UUID, methodology string, durationSec int, completedAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if err := db.Exec(
		`INSERT INTO trainings (id, user_id, methodology, duration, completed_at) VALUES (?, ?, ?, ?, ?)`,
		id.String(), userID.String(), methodology, durationSec, completedAt,
	).Error; err != nil {
		t.Fatalf("insert training: %v", err)
	}
	return id
}

func insertWeeklyExternal(t *testing.T, db *gorm.DB, userID uuid.UUID, exerciseType string, startedAt time.Time, durationMins int, trainingID *uuid.UUID) {
	t.Helper()
	var trainingIDArg any
	if trainingID != nil {
		trainingIDArg = trainingID.String()
	}
	if err := db.Exec(
		`INSERT INTO health_exercise_sessions (id, user_id, training_id, exercise_type, started_at, ended_at) VALUES (?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), userID.String(), trainingIDArg, exerciseType,
		startedAt, startedAt.Add(time.Duration(durationMins)*time.Minute),
	).Error; err != nil {
		t.Fatalf("insert external session: %v", err)
	}
}

func sortedInts(in []int) []int {
	out := append([]int(nil), in...)
	sort.Ints(out)
	return out
}

func TestComputeCurrentWeek_MondayExternalCase(t *testing.T) {
	// The Monday acceptance case: an external STRENGTH_TRAINING
	// on Monday, no Vigor training that day. The day counts and
	// is marked external.
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	monday := now.Add(-time.Hour)

	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", monday, 45, nil)

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 1 || got[0] != 0 {
		t.Fatalf("completedDays = %v, want [0] (Monday)", week.CompletedDays)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 1 || got[0] != 0 {
		t.Fatalf("externalDays = %v, want [0] (Monday)", week.ExternalDays)
	}
	if week.AvgDurationMins != 45 {
		t.Fatalf("avgDurationMins = %d, want 45", week.AvgDurationMins)
	}
	if len(week.MethodologiesUsed) != 0 {
		t.Fatalf("methodologiesUsed = %v, want empty (Vigor-only)", week.MethodologiesUsed)
	}
}

func TestComputeCurrentWeek_ExternalOnlyWeek(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12

	insertWeeklyExternal(t, db, userID, "RUNNING", weekStart.Add(8*time.Hour), 30, nil)
	insertWeeklyExternal(t, db, userID, "SWIMMING", weekStart.AddDate(0, 0, 2).Add(18*time.Hour), 60, nil)

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 2 {
		t.Fatalf("daysCompleted = %d, want 2", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("completedDays = %v, want [1 3] (Tuesday, Thursday)", week.CompletedDays)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("externalDays = %v, want [1 3]", week.ExternalDays)
	}
	if week.AvgDurationMins != 45 {
		t.Fatalf("avgDurationMins = %d, want 45", week.AvgDurationMins)
	}
}

func TestComputeCurrentWeek_MixedWeek(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12

	insertWeeklyTraining(t, db, userID, "strength", 1800, weekStart.AddDate(0, 0, 1).Add(18*time.Hour))
	insertWeeklyTraining(t, db, userID, "endurance", 1800, weekStart.AddDate(0, 0, 3).Add(18*time.Hour))
	insertWeeklyExternal(t, db, userID, "RUNNING", weekStart.AddDate(0, 0, 4).Add(8*time.Hour), 30, nil)

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 3 {
		t.Fatalf("daysCompleted = %d, want 3", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 3 || got[0] != 2 || got[1] != 4 || got[2] != 5 {
		t.Fatalf("completedDays = %v, want [2 4 5]", week.CompletedDays)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 1 || got[0] != 5 {
		t.Fatalf("externalDays = %v, want [5]", week.ExternalDays)
	}
	if week.AvgDurationMins != 30 {
		t.Fatalf("avgDurationMins = %d, want 30", week.AvgDurationMins)
	}
	// methodologies stay Vigor-only: the external RUNNING adds none
	gotMethods := append([]string(nil), week.MethodologiesUsed...)
	sort.Strings(gotMethods)
	if len(gotMethods) != 2 || gotMethods[0] != "endurance" || gotMethods[1] != "strength" {
		t.Fatalf("methodologiesUsed = %v, want [endurance strength]", week.MethodologiesUsed)
	}
}

func TestComputeCurrentWeek_RecordedWalkCountsZero(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12

	insertWeeklyExternal(t, db, userID, "WALKING", weekStart.Add(9*time.Hour), 40, nil)
	insertWeeklyExternal(t, db, userID, "WALKING_TREADMILL", weekStart.AddDate(0, 0, 1).Add(9*time.Hour), 30, nil)

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 0 {
		t.Fatalf("daysCompleted = %d, want 0 (walks never count)", week.DaysCompleted)
	}
	if len(week.CompletedDays) != 0 {
		t.Fatalf("completedDays = %v, want empty", week.CompletedDays)
	}
	if len(week.ExternalDays) != 0 {
		t.Fatalf("externalDays = %v, want empty", week.ExternalDays)
	}
	if week.AvgDurationMins != 0 {
		t.Fatalf("avgDurationMins = %d, want 0", week.AvgDurationMins)
	}
	if total, err := GetTrainingsCompleteCount(userID); err != nil || total != 0 {
		t.Fatalf("GetTrainingsCompleteCount = %d, %v, want 0", total, err)
	}
}

func TestComputeCurrentWeek_LinkedSessionNotCounted(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	monday := now.Add(-time.Hour)

	trainingID := insertWeeklyTraining(t, db, userID, "strength", 2700, monday)
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", monday, 45, &trainingID)

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1 (linked session counts once, as Vigor)", week.DaysCompleted)
	}
	if len(week.ExternalDays) != 0 {
		t.Fatalf("externalDays = %v, want empty (linked session is not external)", week.ExternalDays)
	}
}

func TestComputeHistory_TwentyDayOldSession(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12
	// 19 days before today: inside the third history window.
	sessionAt := weekStart.AddDate(0, 0, -21).AddDate(0, 0, 2).Add(8 * time.Hour)
	insertWeeklyExternal(t, db, userID, "RUNNING", sessionAt, 30, nil)

	history := computeHistory(userID, 1, time.UTC, now)
	if len(history) != weeklyTargetHistoryWeeks {
		t.Fatalf("history weeks = %d, want %d", len(history), weeklyTargetHistoryWeeks)
	}
	if history[2].DaysCompleted != 1 {
		t.Fatalf("history[2] days = %d, want 1 (20-day-old session counts)", history[2].DaysCompleted)
	}
	if !history[2].OnTarget {
		t.Error("history[2] onTarget = false, want true (1 >= minTarget 1)")
	}
	for i, h := range history {
		if i != 2 && h.DaysCompleted != 0 {
			t.Errorf("history[%d] days = %d, want 0", i, h.DaysCompleted)
		}
	}
}

func TestGetTrainingsCompleteCount_IncludesExternal(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12
	monday := now.Add(-time.Hour)

	trainingID := insertWeeklyTraining(t, db, userID, "strength", 2700, monday)
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", monday, 45, &trainingID)
	insertWeeklyExternal(t, db, userID, "RUNNING", weekStart.AddDate(0, 0, 1).Add(8*time.Hour), 30, nil)
	insertWeeklyExternal(t, db, userID, "WALKING", weekStart.AddDate(0, 0, 2).Add(8*time.Hour), 30, nil)

	total, err := GetTrainingsCompleteCount(userID)
	if err != nil {
		t.Fatalf("GetTrainingsCompleteCount: %v", err)
	}
	// 1 Vigor training + 1 valid unlinked external; the linked session and
	// the walk add nothing.
	if total != 2 {
		t.Fatalf("total = %d, want 2", total)
	}
}
