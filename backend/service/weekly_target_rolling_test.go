package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// Cycle 040: the week rolls. The window is the last 7 calendar
// days, today included, and the history is the 4 preceding
// contiguous windows. Monday 2026-12-28 is the reference day:
// the counter must not reset on Monday morning.

func TestComputeCurrentWeek_MondayDoesNotReset(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	// Tuesday 22/12 is the first day of the window; Monday 21/12
	// belongs to the previous window; Tuesday 29/12 is future.
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC))
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC))
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC))
	insertWeeklyExternal(t, db, userID, "RUNNING",
		time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC), 30, nil)
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC))

	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	week := computeCurrentWeek(userID, time.UTC, now)
	if !week.WeekStart.Equal(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("weekStart = %v, want Tuesday 22/12", week.WeekStart)
	}
	if week.DaysCompleted != 3 {
		t.Fatalf("daysCompleted = %d, want 3 (Tuesday, Saturday, Sunday)", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 3 || got[0] != 1 || got[1] != 5 || got[2] != 6 {
		t.Fatalf("completedDays = %v, want [1 5 6]", week.CompletedDays)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 1 || got[0] != 6 {
		t.Fatalf("externalDays = %v, want [6] (Sunday)", week.ExternalDays)
	}
	if week.DaysRemaining != 0 {
		t.Fatalf("daysRemaining = %d, want 0 (rolling window)", week.DaysRemaining)
	}

	history := computeHistory(userID, 1, time.UTC, now)
	if len(history) != weeklyTargetHistoryWeeks {
		t.Fatalf("history weeks = %d, want %d", len(history), weeklyTargetHistoryWeeks)
	}
	if history[0].DaysCompleted != 1 {
		t.Fatalf("history[0] days = %d, want 1 (Monday 21/12)", history[0].DaysCompleted)
	}
	wantStarts := []time.Time{
		time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC),
	}
	for i, want := range wantStarts {
		if !history[i].WeekStart.Equal(want) {
			t.Errorf("history[%d] start = %v, want %v", i, history[i].WeekStart, want)
		}
	}
}

func TestComputeCurrentWeek_WindowSlidesOneDay(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC))
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC))
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC))
	insertWeeklyExternal(t, db, userID, "RUNNING",
		time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC), 30, nil)
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC))

	// one day later the window is Wednesday 23/12 to Tuesday
	// 29/12: Tuesday 22/12 drops out, today counts.
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) // Tuesday
	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 3 {
		t.Fatalf("daysCompleted = %d, want 3 (Saturday, Sunday, Tuesday)", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 3 || got[0] != 1 || got[1] != 5 || got[2] != 6 {
		t.Fatalf("completedDays = %v, want [1 5 6]", week.CompletedDays)
	}
	history := computeHistory(userID, 1, time.UTC, now)
	if history[0].DaysCompleted != 2 {
		t.Fatalf("history[0] days = %d, want 2 (Monday 21/12, Tuesday 22/12)", history[0].DaysCompleted)
	}
}
