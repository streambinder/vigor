package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// The rolling window is computed in the user timezone. A session
// on Sunday night UTC is Monday in Europe/Rome; a session on
// Monday morning UTC is still Sunday in America/New_York. The
// window contains both days either way; the timezone decides
// which local day the session belongs to. Monday 2026-12-14 is
// the reference day.

func TestComputeCurrentWeek_SundayNightIsMondayInRome(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	// Sunday 13/12 23:30 UTC = Monday 14/12 00:30 in Rome
	insertWeeklyExternal(t, db, userID, "RUNNING",
		time.Date(2026, 12, 13, 23, 30, 0, 0, time.UTC), 30, nil)
	nowRome := time.Date(2026, 12, 14, 10, 0, 0, 0, rome)

	week := computeCurrentWeek(userID, rome, nowRome)
	if week.DaysCompleted != 1 {
		t.Fatalf("Rome daysCompleted = %d, want 1 (Sunday night UTC is Monday in Rome)", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 1 || got[0] != 0 {
		t.Fatalf("Rome completedDays = %v, want [0] (Monday)", week.CompletedDays)
	}

	// the same instant in UTC is Sunday, still inside the window
	weekUTC := computeCurrentWeek(userID, time.UTC, nowRome.In(time.UTC))
	if weekUTC.DaysCompleted != 1 {
		t.Fatalf("UTC daysCompleted = %d, want 1 (Sunday is in the window)", weekUTC.DaysCompleted)
	}
	if got := sortedInts(weekUTC.CompletedDays); len(got) != 1 || got[0] != 6 {
		t.Fatalf("UTC completedDays = %v, want [6] (Sunday)", weekUTC.CompletedDays)
	}
}

func TestComputeCurrentWeek_MondayMorningIsSundayInNewYork(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	// Monday 14/12 02:30 UTC = Sunday 13/12 21:30 in New York
	insertWeeklyExternal(t, db, userID, "RUNNING",
		time.Date(2026, 12, 14, 2, 30, 0, 0, time.UTC), 30, nil)
	nowNY := time.Date(2026, 12, 14, 10, 0, 0, 0, ny)

	week := computeCurrentWeek(userID, ny, nowNY)
	if week.DaysCompleted != 1 {
		t.Fatalf("New York daysCompleted = %d, want 1 (Sunday is in the window)", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 1 || got[0] != 6 {
		t.Fatalf("New York completedDays = %v, want [6] (Sunday)", week.CompletedDays)
	}

	weekUTC := computeCurrentWeek(userID, time.UTC, nowNY.In(time.UTC))
	if weekUTC.DaysCompleted != 1 {
		t.Fatalf("UTC daysCompleted = %d, want 1 (Monday morning UTC is Monday)", weekUTC.DaysCompleted)
	}
	if got := sortedInts(weekUTC.CompletedDays); len(got) != 1 || got[0] != 0 {
		t.Fatalf("UTC completedDays = %v, want [0] (Monday)", weekUTC.CompletedDays)
	}
}

func TestComputeCurrentWeek_VigorTrainingDayInUserTimezone(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	// Vigor training completed Sunday 13/12 23:30 UTC = Monday 00:30 in Rome
	insertWeeklyTraining(t, db, userID, "strength", 1800,
		time.Date(2026, 12, 13, 23, 30, 0, 0, time.UTC))
	nowRome := time.Date(2026, 12, 14, 10, 0, 0, 0, rome)

	week := computeCurrentWeek(userID, rome, nowRome)
	if week.DaysCompleted != 1 {
		t.Fatalf("Rome daysCompleted = %d, want 1", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 1 || got[0] != 0 {
		t.Fatalf("Rome completedDays = %v, want [0] (Monday)", week.CompletedDays)
	}
}

func TestComputeHistory_WeekBoundaryInUserTimezone(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	// Sunday 06/12 23:30 UTC = Monday 07/12 00:30 in Rome: the
	// last day of the previous window, not the current one
	insertWeeklyExternal(t, db, userID, "RUNNING",
		time.Date(2026, 12, 6, 23, 30, 0, 0, time.UTC), 30, nil)
	nowRome := time.Date(2026, 12, 14, 10, 0, 0, 0, rome)

	week := computeCurrentWeek(userID, rome, nowRome)
	if week.DaysCompleted != 0 {
		t.Fatalf("Rome current window days = %d, want 0", week.DaysCompleted)
	}
	history := computeHistory(userID, 1, rome, nowRome)
	if len(history) != weeklyTargetHistoryWeeks {
		t.Fatalf("history weeks = %d, want %d", len(history), weeklyTargetHistoryWeeks)
	}
	if history[0].DaysCompleted != 1 {
		t.Fatalf("history[0] days = %d, want 1 (Monday 07/12 in Rome)", history[0].DaysCompleted)
	}
}
