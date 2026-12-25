package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// Cycle 019, R6/R7: the denylist applies to the generation snapshot and,
// through it, to the readiness load. A recorded walk stops appearing in
// the snapshot and stops counting as load.

type snapshotSeedSession struct {
	record  string
	typ     string
	daysAgo int
	mins    int
}

func seedSnapshotUser(t *testing.T, db *gorm.DB, sessions ...snapshotSeedSession) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	if err := db.Exec(
		`INSERT INTO health_sleep_daily (user_id, date, sleep_hours) VALUES (?, ?, 7.5)`,
		userID.String(), today,
	).Error; err != nil {
		t.Fatalf("insert sleep: %v", err)
	}
	if err := db.Exec(
		`INSERT INTO health_recovery_daily (user_id, date, resting_hr, hrv_rmssd) VALUES (?, ?, 55, 45)`,
		userID.String(), today,
	).Error; err != nil {
		t.Fatalf("insert recovery: %v", err)
	}
	for _, s := range sessions {
		insertRetentionSession(t, db, userID, s.record, s.typ, now.AddDate(0, 0, -s.daysAgo), s.mins, nil)
	}
	return userID
}

func TestGetHealthSnapshot_WalkExcludedValidKept(t *testing.T) {
	db := setupRetentionDB(t)
	userID := seedSnapshotUser(t, db,
		snapshotSeedSession{"walk-1d", "WALKING", 1, 40},
		snapshotSeedSession{"run-2d", "RUNNING", 2, 30},
		snapshotSeedSession{"other-1d", "OTHER", 1, 30},
	)

	snapshot, err := GetHealthSnapshot(userID, time.UTC)
	if err != nil {
		t.Fatalf("GetHealthSnapshot: %v", err)
	}
	if snapshot == nil {
		t.Fatal("expected non-nil snapshot (sleep is recent)")
	}
	if len(snapshot.ExternalWorkouts) != 2 {
		t.Fatalf("external workouts = %d, want 2 (the valid RUNNING and OTHER)", len(snapshot.ExternalWorkouts))
	}
	types := map[string]bool{}
	for _, w := range snapshot.ExternalWorkouts {
		types[w.ExerciseType] = true
	}
	if !types["RUNNING"] || !types["OTHER"] {
		t.Fatalf("external workout types = %v, want RUNNING and OTHER", types)
	}
	if snapshot.ExternalWorkouts[0].DurationMins != 30 && snapshot.ExternalWorkouts[1].DurationMins != 30 {
		t.Fatalf("external workout durations = %d/%d, want 30 each",
			snapshot.ExternalWorkouts[0].DurationMins, snapshot.ExternalWorkouts[1].DurationMins)
	}
}

func TestReadinessLoad_WalkOnlyEqualsEmpty(t *testing.T) {
	db := setupRetentionDB(t)
	walkOnlyID := seedSnapshotUser(t, db, snapshotSeedSession{"walk-1d", "WALKING", 1, 40})
	emptyID := seedSnapshotUser(t, db)
	validID := seedSnapshotUser(t, db, snapshotSeedSession{"run-1d", "RUNNING", 1, 30})

	walkSnapshot, err := GetHealthSnapshot(walkOnlyID, time.UTC)
	if err != nil || walkSnapshot == nil {
		t.Fatalf("walk snapshot: %+v, %v", walkSnapshot, err)
	}
	emptySnapshot, err := GetHealthSnapshot(emptyID, time.UTC)
	if err != nil || emptySnapshot == nil {
		t.Fatalf("empty snapshot: %+v, %v", emptySnapshot, err)
	}
	validSnapshot, err := GetHealthSnapshot(validID, time.UTC)
	if err != nil || validSnapshot == nil {
		t.Fatalf("valid snapshot: %+v, %v", validSnapshot, err)
	}

	walkLoad := readinessMetrics(walkSnapshot, model.LoadState{})
	emptyLoad := readinessMetrics(emptySnapshot, model.LoadState{})
	validLoad := readinessMetrics(validSnapshot, model.LoadState{})

	// a week with only a recorded walk has the same load as a week with nothing
	if (walkLoad == nil) != (emptyLoad == nil) {
		t.Fatalf("walk-only load nil = %v, empty load nil = %v, want equal", walkLoad == nil, emptyLoad == nil)
	}
	if walkLoad != nil && walkLoad.Load != nil {
		t.Fatalf("walk-only load = %+v, want nil (walk stops counting)", walkLoad.Load)
	}
	// a week with a valid external session keeps its load
	if validLoad == nil || validLoad.Load == nil {
		t.Fatal("valid external session must produce a load metric")
	}
	if validLoad.Load.ExternalWorkouts != 1 || validLoad.Load.ExternalMinutes != 30 {
		t.Fatalf("valid load = %+v, want 1 workout / 30 minutes", validLoad.Load)
	}
}
