package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// Cycle 019, R5: the Vigor-to-external link uses time overlap (at least
// 50% of the shorter window) or a gap of at most 30 minutes, plus type
// plausibility for the training methodology. Seeds use Monday of the
// current week so the week counts are deterministic.

func TestEnrichTrainings_MorningRunDoesNotLinkEveningStrength(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := startOfWeek(time.Now())

	// evening Vigor strength training, window 18:00-19:00
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	// morning run, hours away and the wrong family for strength
	insertWeeklyExternal(t, db, userID, "RUNNING", weekStart.Add(7*time.Hour), 45, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	// no link: the run still counts as its own external session
	if week.SessionsCompleted != 2 {
		t.Fatalf("sessionsCompleted = %d, want 2 (training + unlinked run)", week.SessionsCompleted)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 1 || got[0] != 0 {
		t.Fatalf("externalDays = %v, want [0]", week.ExternalDays)
	}
}

func TestEnrichTrainings_ShortOverlapDoesNotLink(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := startOfWeek(time.Now())

	// Vigor strength training, window 18:00-19:00
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	// external strength session 18:55-19:40: only 5 minutes overlap
	// (11% of the shorter 45-minute window), so it must not link
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", weekStart.Add(18*time.Hour+55*time.Minute), 45, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	if week.SessionsCompleted != 2 {
		t.Fatalf("sessionsCompleted = %d, want 2 (no link on a 5-minute overlap)", week.SessionsCompleted)
	}
}

func TestEnrichTrainings_MidnightCrossoverLinks(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := startOfWeek(time.Now())

	// Vigor strength training completed Monday 23:40, window 22:40-23:40
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(23*time.Hour+40*time.Minute))
	// its Health Connect record starts Tuesday 00:05: a 25-minute gap,
	// across midnight, so the old same-day rule would miss it
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", weekStart.AddDate(0, 0, 1).Add(5*time.Minute), 45, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	if week.SessionsCompleted != 1 {
		t.Fatalf("sessionsCompleted = %d, want 1 (midnight pair counts once)", week.SessionsCompleted)
	}
	if len(week.ExternalDays) != 0 {
		t.Fatalf("externalDays = %v, want empty (session linked)", week.ExternalDays)
	}
}

func TestEnrichTrainings_TwoTrainingsOneDayCountsTwo(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := startOfWeek(time.Now())

	// two Vigor strength trainings on Monday
	morningID := insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(9*time.Hour))
	insertWeeklyTraining(t, db, userID, "strength", 2700, weekStart.Add(19*time.Hour))
	// one external session overlapping the morning training only
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", weekStart.Add(8*time.Hour+10*time.Minute), 45, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	// the session must link to exactly one training (the morning one)
	var trainingID string
	if err := db.Raw("SELECT training_id FROM health_exercise_sessions").Scan(&trainingID).Error; err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if trainingID != morningID.String() {
		t.Fatalf("linked training = %s, want morning training %s", trainingID, morningID)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	if week.SessionsCompleted != 2 {
		t.Fatalf("sessionsCompleted = %d, want 2, not 3", week.SessionsCompleted)
	}
	if len(week.ExternalDays) != 0 {
		t.Fatalf("externalDays = %v, want empty", week.ExternalDays)
	}
}

func TestEnrichTrainings_WalkNeverLinks(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := startOfWeek(time.Now())

	// a recorded walk exactly over the training window must not link:
	// excluded types have no family and never count
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	insertWeeklyExternal(t, db, userID, "WALKING", weekStart.Add(18*time.Hour), 60, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	if week.SessionsCompleted != 1 {
		t.Fatalf("sessionsCompleted = %d, want 1 (walk neither links nor counts)", week.SessionsCompleted)
	}
}

func TestWindowsLinkable(t *testing.T) {
	base := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
	at := func(mins int) time.Time { return base.Add(time.Duration(mins) * time.Minute) }
	tests := []struct {
		name                 string
		trainStart, trainEnd time.Time
		sessStart, sessEnd   time.Time
		want                 bool
	}{
		{"full overlap links", at(0), at(60), at(0), at(60), true},
		{"exactly 50% overlap links", at(0), at(60), at(30), at(90), true},
		{"just under 50% overlap does not link", at(0), at(60), at(31), at(91), false},
		{"few-minutes overlap does not link", at(0), at(60), at(55), at(100), false},
		{"gap exactly 30 minutes links", at(0), at(60), at(90), at(120), true},
		{"gap 31 minutes does not link", at(0), at(60), at(91), at(120), false},
		{"gap before the training links", at(60), at(120), at(0), at(30), true},
		{"touching windows link (gap 0)", at(0), at(60), at(60), at(90), true},
		{"point training window links by gap", at(60), at(60), at(70), at(100), true},
		{"point training window too far does not link", at(60), at(60), at(100), at(130), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := windowsLinkable(tt.trainStart, tt.trainEnd, tt.sessStart, tt.sessEnd); got != tt.want {
				t.Errorf("windowsLinkable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsPlausibleForMethodology(t *testing.T) {
	tests := []struct {
		exerciseType string
		methodology  string
		want         bool
	}{
		{"STRENGTH_TRAINING", "strength", true},
		{"RUNNING", "strength", false},
		{"RUNNING", "endurance", true},
		{"STRENGTH_TRAINING", "endurance", false},
		{"YOGA", "mobility", true},
		{"YOGA", "strength", false},
		{"RUNNING", "circuit", true},
		{"STRENGTH_TRAINING", "circuit", true},
		{"YOGA", "circuit", false},
		{"SOCCER", "strength", true},   // general is plausible for any methodology
		{"SOCCER", "mobility", true},   // general is plausible for any methodology
		{"WALKING", "strength", false}, // excluded types never link
		{"WALKING", "endurance", false},
		{"FUTURE_SPORT_XYZ", "strength", true}, // unknown links as general, plausible anywhere
		{"FUTURE_SPORT_XYZ", "", true},
		{"SOCCER", "", true},
		{"RUNNING", "", false}, // empty methodology: general only
		{"RUNNING", "unknown-method", false},
	}
	for _, tt := range tests {
		t.Run(tt.exerciseType+"+"+tt.methodology, func(t *testing.T) {
			if got := isPlausibleForMethodology(tt.exerciseType, tt.methodology); got != tt.want {
				t.Errorf("isPlausibleForMethodology(%q, %q) = %v, want %v",
					tt.exerciseType, tt.methodology, got, tt.want)
			}
		})
	}
}
