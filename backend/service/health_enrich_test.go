package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
)

// Cycle 019, R5: the Vigor-to-external link uses time overlap (at least
// 50% of the shorter window) or a gap of at most 30 minutes, plus type
// plausibility for the training methodology. Seeds use the first
// day of the rolling window so the counts are deterministic.

func TestEnrichTrainings_MorningRunDoesNotLinkEveningStrength(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := rollingWeekStart(time.Now())

	// evening Vigor strength training, window 18:00-19:00
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	// morning run, hours away and the wrong family for strength
	insertWeeklyExternal(t, db, userID, "RUNNING", weekStart.Add(7*time.Hour), 45, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	// no link: the run still counts as its own external session, but
	// both sessions fall on the same day, so the counter counts one
	// training day
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1 (two sessions, one day)", week.DaysCompleted)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 1 || got[0] != mondayBasedWeekday(weekStart) {
		t.Fatalf("externalDays = %v, want [%d]", week.ExternalDays, mondayBasedWeekday(weekStart))
	}
}

func TestEnrichTrainings_ShortOverlapDoesNotLink(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := rollingWeekStart(time.Now())

	// Vigor strength training, window 18:00-19:00
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	// external strength session 18:55-19:40: only 5 minutes overlap
	// (11% of the shorter 45-minute window), so it must not link
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", weekStart.Add(18*time.Hour+55*time.Minute), 45, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	// no link on a 5-minute overlap, but same day: one training day,
	// and the unlinked session still marks the day external
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1 (two sessions, one day)", week.DaysCompleted)
	}
	if got := sortedInts(week.ExternalDays); len(got) != 1 || got[0] != mondayBasedWeekday(weekStart) {
		t.Fatalf("externalDays = %v, want [%d] (unlinked session)", week.ExternalDays, mondayBasedWeekday(weekStart))
	}
}

func TestEnrichTrainings_MidnightCrossoverLinks(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := rollingWeekStart(time.Now())

	// Vigor strength training completed 23:40, window 22:40-23:40
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(23*time.Hour+40*time.Minute))
	// its Health Connect record starts next day 00:05: a 25-minute gap,
	// across midnight, so the old same-day rule would miss it
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", weekStart.AddDate(0, 0, 1).Add(5*time.Minute), 45, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1 (midnight pair counts once)", week.DaysCompleted)
	}
	if len(week.ExternalDays) != 0 {
		t.Fatalf("externalDays = %v, want empty (session linked)", week.ExternalDays)
	}
}

func TestEnrichTrainings_TwoTrainingsOneDayCountsOneDay(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := rollingWeekStart(time.Now())

	// two Vigor strength trainings on the same day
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
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1 (two trainings, one day)", week.DaysCompleted)
	}
	if len(week.ExternalDays) != 0 {
		t.Fatalf("externalDays = %v, want empty", week.ExternalDays)
	}
}

func TestEnrichTrainings_WalkNeverLinks(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := rollingWeekStart(time.Now())

	// a recorded walk exactly over the training window must not link:
	// excluded types have no family and never count
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	insertWeeklyExternal(t, db, userID, "WALKING", weekStart.Add(18*time.Hour), 60, nil)

	if err := enrichTrainings(db, userID); err != nil {
		t.Fatalf("enrichTrainings: %v", err)
	}

	week := computeCurrentWeek(userID, time.UTC, time.Now())
	if week.DaysCompleted != 1 {
		t.Fatalf("daysCompleted = %d, want 1 (walk neither links nor counts)", week.DaysCompleted)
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

// A watch can split one workout into two external records: an excluded
// walk segment and a counted OTHER segment, both synced before the user
// completes the Vigor training. Completion itself must link the OTHER
// segment, leave the walk unlinked, and count the workout once.
func TestCompleteTraining_LinksSyncedOtherSegmentNotWalk(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "segments@example.com", "")

	training := model.Training{
		UserID: userID, Name: "Seeded", Description: "seeded",
		Methodology: "supersets", Duration: 2700,
	}
	if err := db.Create(&training).Error; err != nil {
		t.Fatalf("seed training: %v", err)
	}

	now := time.Now().UTC()
	seed := func(exerciseType, recordID string, start time.Time, mins int) uuid.UUID {
		id := uuid.New()
		if err := db.Exec(
			`INSERT INTO health_exercise_sessions
			 (id, user_id, exercise_type, started_at, ended_at, hc_record_id)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			id.String(), userID.String(), exerciseType, start,
			start.Add(time.Duration(mins)*time.Minute), recordID,
		).Error; err != nil {
			t.Fatalf("seed %s session: %v", exerciseType, err)
		}
		return id
	}
	// walk segment then OTHER segment, together inside the 45-minute
	// window the completion is about to infer
	walkID := seed("WALKING", "walk-1", now.Add(-45*time.Minute), 10)
	otherID := seed("OTHER", "other-1", now.Add(-35*time.Minute), 24)

	completedIn := 2700
	if _, err := CompleteTraining(userID, training.ID.String(), nil, "", "",
		nil, nil, nil, &completedIn, nil, nil); err != nil {
		t.Fatalf("CompleteTraining: %v", err)
	}

	linkedTo := func(id uuid.UUID) *string {
		var trainingID *string
		if err := db.Raw(
			"SELECT training_id FROM health_exercise_sessions WHERE id = ?",
			id.String(),
		).Scan(&trainingID).Error; err != nil {
			t.Fatalf("reload session: %v", err)
		}
		return trainingID
	}
	if got := linkedTo(otherID); got == nil || *got != training.ID.String() {
		t.Fatalf("OTHER segment linked to %v, want the completed training", got)
	}
	if got := linkedTo(walkID); got != nil {
		t.Fatalf("WALKING segment linked to %v, want unlinked", *got)
	}
	// no double count: no unlinked counted session remains in the window
	valid := validExternalSessions(userID, now.Add(-time.Hour), now.Add(time.Hour))
	if len(valid) != 0 {
		t.Fatalf("valid external sessions = %d, want 0 after the link", len(valid))
	}
}

// A broken health store must not block completing a training: the link
// failure is logged and the completion stands.
func TestCompleteTraining_HealthLinkFailureDoesNotBlockCompletion(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "linkfail@example.com", "")
	training := model.Training{
		UserID: userID, Name: "Seeded", Description: "seeded",
		Methodology: "strength", Duration: 1800,
	}
	if err := db.Create(&training).Error; err != nil {
		t.Fatalf("seed training: %v", err)
	}
	if err := db.Exec(`DROP TABLE health_exercise_sessions`).Error; err != nil {
		t.Fatalf("drop health sessions: %v", err)
	}
	completed, err := CompleteTraining(userID, training.ID.String(), nil, "", "",
		nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("CompleteTraining with broken health store: %v", err)
	}
	if completed.CompletedAt == nil {
		t.Fatal("training must complete despite the link failure")
	}
}

// Changing completed_in moves the inferred window, so the feedback
// update retries the link against the new window.
func TestUpdateTrainingFeedback_RelinksOnCompletedInChange(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "relink@example.com", "")
	now := time.Now().UTC()
	completedAt := now
	training := model.Training{
		UserID: userID, Name: "Seeded", Description: "seeded",
		Methodology: "supersets", Duration: 2700, CompletedAt: &completedAt,
	}
	if err := db.Create(&training).Error; err != nil {
		t.Fatalf("seed training: %v", err)
	}
	sessionID := uuid.New()
	if err := db.Exec(
		`INSERT INTO health_exercise_sessions
		 (id, user_id, exercise_type, started_at, ended_at, hc_record_id)
		 VALUES (?, ?, 'OTHER', ?, ?, 'other-1')`,
		sessionID.String(), userID.String(),
		now.Add(-35*time.Minute), now.Add(-11*time.Minute),
	).Error; err != nil {
		t.Fatalf("seed session: %v", err)
	}
	completedIn := 2700
	if _, err := UpdateTrainingFeedback(userID, training.ID.String(), nil, "", "",
		nil, nil, &completedIn, nil, nil); err != nil {
		t.Fatalf("UpdateTrainingFeedback: %v", err)
	}
	var trainingID *string
	if err := db.Raw(
		"SELECT training_id FROM health_exercise_sessions WHERE id = ?",
		sessionID.String(),
	).Scan(&trainingID).Error; err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if trainingID == nil || *trainingID != training.ID.String() {
		t.Fatalf("session linked to %v, want the training after feedback update", trainingID)
	}
}

// A failed link write surfaces as an error instead of passing silently.
func TestEnrichTrainings_LinkWriteFailureSurfaces(t *testing.T) {
	db := setupWeeklyTargetDB(t)
	userID := uuid.New()
	weekStart := rollingWeekStart(time.Now())
	insertWeeklyTraining(t, db, userID, "strength", 3600, weekStart.Add(19*time.Hour))
	insertWeeklyExternal(t, db, userID, "STRENGTH_TRAINING", weekStart.Add(18*time.Hour), 60, nil)
	if err := db.Exec(`CREATE TRIGGER fail_link
		BEFORE UPDATE ON health_exercise_sessions
		BEGIN SELECT RAISE(ABORT, 'link write blocked'); END`).Error; err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	if err := enrichTrainings(db, userID); err == nil {
		t.Fatal("enrichTrainings must surface the failed link write")
	}
}
