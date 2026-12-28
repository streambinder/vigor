package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// The weekly counters count training days: a day with one or more
// sessions counts once, whatever the session source.

func TestComputeCurrentWeek_TwoSessionsSameDayCountOneDay(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12

	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(9*time.Hour))
	insertWeeklyTraining(t, db, userID, "strength", 2700, weekStart.Add(19*time.Hour))

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1 (two sessions, one day)", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 1 || got[0] != 1 {
		t.Fatalf("completedDays = %v, want [1] (Tuesday)", week.CompletedDays)
	}
	// the average duration stays per session: (60 + 45) / 2 = 52
	if week.AvgDurationMins != 52 {
		t.Fatalf("avgDurationMins = %d, want 52 (per session)", week.AvgDurationMins)
	}
	// the lifetime total still counts every session
	if total, err := GetTrainingsCompleteCount(userID); err != nil || total != 2 {
		t.Fatalf("GetTrainingsCompleteCount = %d, %v, want 2 sessions", total, err)
	}
}

func TestComputeCurrentWeek_SessionsOnDifferentDaysCountEachDay(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12

	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(9*time.Hour))
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.AddDate(0, 0, 2).Add(9*time.Hour))
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.AddDate(0, 0, 2).Add(19*time.Hour))

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 2 {
		t.Fatalf("daysCompleted = %d, want 2 (Tuesday and Thursday)", week.DaysCompleted)
	}
}

func TestComputeCurrentWeek_HealthAndVigorSameDayCountOneDay(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12

	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	insertWeeklyExternal(t, db, userID, "RUNNING", weekStart.Add(7*time.Hour), 45, nil)
	insertWeeklyExternal(t, db, userID, "SWIMMING", weekStart.AddDate(0, 0, 1).Add(7*time.Hour), 45, nil)

	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 2 {
		t.Fatalf("daysCompleted = %d, want 2 (Tuesday shared, Wednesday external)", week.DaysCompleted)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("externalDays = %v, want [1 2]", week.ExternalDays)
	}
}

func TestComputeHistory_TwoSessionsSameDayCountOneDay(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) // Monday
	weekStart := rollingWeekStart(now)                    // Tuesday 22/12
	lastWeek := weekStart.AddDate(0, 0, -7)

	insertWeeklyTraining(t, db, userID, "strength", 3600, lastWeek.Add(9*time.Hour))
	insertWeeklyTraining(t, db, userID, "strength", 3600, lastWeek.Add(19*time.Hour))
	insertWeeklyExternal(t, db, userID, "RUNNING", lastWeek.AddDate(0, 0, 3).Add(7*time.Hour), 45, nil)

	history := computeHistory(userID, 3, time.UTC, now)
	if history[0].DaysCompleted != 2 {
		t.Fatalf("history[0] days = %d, want 2 (Tuesday twice, Friday once)", history[0].DaysCompleted)
	}
	if history[0].OnTarget {
		t.Error("history[0] onTarget = true, want false (2 days < minTarget 3)")
	}
}

func TestComputeCurrentWeek_SameLocalDayAcrossUTCDaysCountsOnce(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	// Monday 14/12 23:30 UTC is Tuesday 00:30 in Rome; Tuesday 10:00 UTC
	// is Tuesday 11:00 in Rome: two UTC days, one Rome day.
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC))
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
	nowRome := time.Date(2026, 12, 16, 10, 0, 0, 0, rome)

	week := computeCurrentWeek(userID, rome, nowRome)
	if week.DaysCompleted != 1 {
		t.Fatalf("Rome daysCompleted = %d, want 1 (both sessions Tuesday in Rome)", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 1 || got[0] != 1 {
		t.Fatalf("Rome completedDays = %v, want [1] (Tuesday)", week.CompletedDays)
	}
}

func TestComputeCurrentWeek_WindowBoundaryDaysCountInTheirWindows(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	// Now is Monday 14/12 in Rome, so the window is Tuesday 08/12
	// to Monday 14/12. Monday 07/12 22:30 UTC is Monday 23:30 in
	// Rome (previous window); Monday 23:30 UTC is Tuesday 08/12
	// 00:30 in Rome (first day of the window).
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 7, 22, 30, 0, 0, time.UTC))
	insertWeeklyTraining(t, db, userID, "strength", 3600,
		time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC))
	nowRome := time.Date(2026, 12, 14, 10, 0, 0, 0, rome)

	week := computeCurrentWeek(userID, rome, nowRome)
	if week.DaysCompleted != 1 {
		t.Fatalf("current window days = %d, want 1 (Tuesday in Rome)", week.DaysCompleted)
	}
	if got := sortedInts(week.CompletedDays); len(got) != 1 || got[0] != 1 {
		t.Fatalf("completedDays = %v, want [1] (Tuesday)", week.CompletedDays)
	}
	history := computeHistory(userID, 1, rome, nowRome)
	if history[0].DaysCompleted != 1 {
		t.Fatalf("history[0] days = %d, want 1 (Monday in Rome)", history[0].DaysCompleted)
	}
}
