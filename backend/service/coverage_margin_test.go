package service

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// dropMarginTable removes one table from a fixture database so the
// next query against it surfaces a store error.
func dropMarginTable(t *testing.T, db *gorm.DB, table string) {
	t.Helper()
	if err := db.Exec("DROP TABLE " + table).Error; err != nil {
		t.Fatalf("drop %s: %v", table, err)
	}
}

// abortMarginWrites installs a trigger that rejects every write of
// the given kind on a table, so reads keep working while the write
// under test fails the way a store failure would surface.
func abortMarginWrites(t *testing.T, db *gorm.DB, table, verb string) {
	t.Helper()
	stmt := "CREATE TRIGGER margin_abort BEFORE " + verb + " ON " + table +
		" BEGIN SELECT RAISE(ABORT, 'margin abort'); END"
	if err := db.Exec(stmt).Error; err != nil {
		t.Fatalf("abort trigger on %s: %v", table, err)
	}
}

// TestStoreErrorsSurface checks that read paths propagate store
// failures instead of masking them as empty results: on a bare
// store every domain table is missing, so each call must fail.
func TestStoreErrorsSurface(t *testing.T) {
	bareDB(t)
	bareKnowledge(t)
	userID := uuid.New()

	if _, err := GetAvatar(userID); err == nil {
		t.Fatal("GetAvatar on a bare store must fail")
	}
	if _, err := GetUsers(userID); err == nil {
		t.Fatal("GetUsers on a bare store must fail")
	}
	if _, err := GetHealthManifest(userID); err == nil {
		t.Fatal("GetHealthManifest on a bare store must fail")
	}
	if _, err := GetHealthSnapshot(userID, time.UTC); err == nil {
		t.Fatal("GetHealthSnapshot on a bare store must fail")
	}
	if _, err := GetExerciseSessionForTraining(uuid.New(), userID); err == nil {
		t.Fatal("GetExerciseSessionForTraining on a bare store must fail")
	}
	if _, err := GetHealthDaily(userID, time.UTC); err == nil {
		t.Fatal("GetHealthDaily on a bare store must fail")
	}
	if err := DeleteFlowSession(userID, uuid.NewString()); err == nil || errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("DeleteFlowSession on a bare store = %v, want a store error", err)
	}
	if _, err := CompleteFlowSession(userID, uuid.NewString()); err == nil || errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("CompleteFlowSession on a bare store = %v, want a store error", err)
	}
	if _, err := GetWeeklyTarget(userID, time.UTC); err == nil {
		t.Fatal("GetWeeklyTarget on a bare store must fail")
	}
	if _, err := GetProgress(userID); err == nil {
		t.Fatal("GetProgress on a bare store must fail")
	}
	if _, err := GetTrainings(userID); err == nil {
		t.Fatal("GetTrainings on a bare store must fail")
	}
	if _, err := CreateGym(userID, "Margin Gym", nil, nil, ""); err == nil {
		t.Fatal("CreateGym on a bare store must fail at insert")
	}
	if _, err := loadRecentLoadState(userID, nil, time.Now()); err == nil {
		t.Fatal("loadRecentLoadState on a bare store must fail")
	}
	if err := Unregister(userID); err == nil {
		t.Fatal("Unregister on a bare store must fail")
	}

	// the external-session reader degrades to no sessions instead
	// of failing the weekly counter
	now := time.Now()
	if got := validExternalSessions(userID, now.AddDate(0, 0, -7), now); got != nil {
		t.Fatalf("validExternalSessions on a bare store = %v, want nil", got)
	}

	// catalog validation propagates knowledge store failures
	if err := validateExerciseType("strength"); err == nil {
		t.Fatal("validateExerciseType without a catalog must fail")
	}
	if err := validateExerciseFlags([]string{"bodyweight"}); err == nil {
		t.Fatal("validateExerciseFlags without a catalog must fail")
	}

	// equipment merging keeps the declared list when the selected
	// exercises cannot be loaded
	training := &model.Training{Routines: []model.Routine{
		{Blocks: []model.Block{
			{Activities: []model.Activity{{ExerciseID: "squat"}}},
		}},
	}}
	if got := mergeSelectedExerciseEquipment(training, []string{"mat"}); len(got) != 1 || got[0] != "mat" {
		t.Fatalf("mergeSelectedExerciseEquipment without a catalog = %v", got)
	}

	// proficiency recording propagates catalog failures
	if err := recordUserProficiencies(training, userID, nil, nil); err == nil {
		t.Fatal("recordUserProficiencies without a catalog must fail")
	}
	bareKnowledge(t, &model.Exercise{})
	if err := recordUserProficiencies(training, userID, nil, nil); err == nil {
		t.Fatal("recordUserProficiencies without modifiers must fail")
	}
}

// TestHealthStoreErrorsSurface drops one health table at a time:
// each reader must surface the failure of the table it reads, and
// disconnect must fail at the first table it cannot delete from.
func TestHealthStoreErrorsSurface(t *testing.T) {
	cases := []struct {
		name  string
		table string
		call  func(userID uuid.UUID) error
	}{
		{"manifest recovery", "health_recovery_daily", func(userID uuid.UUID) error {
			_, err := GetHealthManifest(userID)
			return err
		}},
		{"snapshot recovery", "health_recovery_daily", func(userID uuid.UUID) error {
			_, err := GetHealthSnapshot(userID, time.UTC)
			return err
		}},
		{"daily recovery", "health_recovery_daily", func(userID uuid.UUID) error {
			_, err := GetHealthDaily(userID, time.UTC)
			return err
		}},
		{"daily sessions", "health_exercise_sessions", func(userID uuid.UUID) error {
			_, err := GetHealthDaily(userID, time.UTC)
			return err
		}},
		{"disconnect sessions", "health_exercise_sessions", DisconnectHealth},
		{"disconnect recovery", "health_recovery_daily", DisconnectHealth},
		{"complete count partners", "partners", func(userID uuid.UUID) error {
			_, err := GetTrainingsCompleteCount(userID)
			return err
		}},
		{"complete count external", "health_exercise_sessions", func(userID uuid.UUID) error {
			_, err := GetTrainingsCompleteCount(userID)
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupCoverageDB(t)
			userID := seedCoverageUser(t, db, "margin@example.com", "")
			dropMarginTable(t, db, tc.table)
			if err := tc.call(userID); err == nil {
				t.Fatalf("%s without %s must fail", tc.name, tc.table)
			}
		})
	}

	// the partnered count fails on its second query when the
	// partners table has no user column to join on
	t.Run("partnered count join", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		dropMarginTable(t, db, "partners")
		if err := db.Exec(`CREATE TABLE partners (training_id TEXT)`).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := GetPartneredTrainingsCount(userID); err == nil {
			t.Fatal("partnered count without partners.user_id must fail")
		}
	})
}

// TestSyncRecoveryOnlyMetricWindow syncs a metric older than the
// sleep window but inside the recovery window: only the recovery
// upsert runs, and its PostgreSQL-only GREATEST expression is the
// error sqlite surfaces, like the in-window sleep upsert.
func TestSyncRecoveryOnlyMetricWindow(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "margin@example.com", "")
	day := time.Now().UTC().AddDate(0, 0, -45).Format("2006-01-02")
	if _, err := SyncHealthData(userID, model.HealthSyncRequest{
		Metrics: []model.HealthSyncMetric{
			{Date: day, SleepHours: 7, RestingHR: 52, HRVRMSSD: 44},
		},
	}, time.UTC); err == nil {
		t.Fatal("recovery-only sync must reach the recovery upsert")
	}
}

// TestCountHealthDaysRecoveryDominates checks the metric-day total
// follows the larger of the sleep and recovery tables.
func TestCountHealthDaysRecoveryDominates(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "margin@example.com", "")
	for _, day := range []string{"2026-10-08", "2026-10-09"} {
		if err := db.Exec(`INSERT INTO health_recovery_daily (user_id, date, resting_hr, hrv_rmssd)
			VALUES (?, ?, 52, 44)`, userID.String(), day).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec(`INSERT INTO health_sleep_daily (user_id, date, sleep_hours)
		VALUES (?, '2026-10-09', 7.5)`, userID.String()).Error; err != nil {
		t.Fatal(err)
	}
	stats, err := GetHealthStats(userID)
	if err != nil {
		t.Fatalf("GetHealthStats: %v", err)
	}
	if stats.TotalMetrics != 2 {
		t.Fatalf("total metrics = %d, want the 2 recovery days", stats.TotalMetrics)
	}
}

// TestWeeklyExternalNegativeDuration counts an external session
// whose end precedes its start as a completed day with zero
// duration instead of dragging the average negative.
func TestWeeklyExternalNegativeDuration(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "margin@example.com", "")
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	started := rollingWeekStart(now).AddDate(0, 0, 2).Add(10 * time.Hour)
	if err := db.Exec(`INSERT INTO health_exercise_sessions
		(id, user_id, exercise_type, started_at, ended_at, hc_record_id)
		VALUES (?, ?, 'RUNNING', ?, ?, 'margin-run')`,
		uuid.NewString(), userID.String(), started, started.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	week := computeCurrentWeek(userID, time.UTC, now)
	if week.DaysCompleted != 1 || week.AvgDurationMins != 0 {
		t.Fatalf("week = %+v, want one day at zero minutes", week)
	}
}

// TestProgressStoreErrorsSurface stages the progress readers so
// each one fails in turn.
func TestProgressStoreErrorsSurface(t *testing.T) {
	t.Run("complete count", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		dropMarginTable(t, db, "trainings")
		if _, err := GetProgress(userID); err == nil {
			t.Fatal("progress without trainings must fail")
		}
	})
}

// TestShareDanglingLinks checks share readers against links whose
// training or owner profile is gone, and write failures on share
// creation and claim.
func TestShareDanglingLinks(t *testing.T) {
	t.Run("missing training", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		if err := db.Exec(`INSERT INTO shared_links (token, training_id)
			VALUES ('margin-token', ?)`, uuid.NewString()).Error; err != nil {
			t.Fatal(err)
		}
		if _, _, err := GetSharedTraining("margin-token"); !errors.Is(err, ErrTrainingNotFound) {
			t.Fatalf("GetSharedTraining dangling = %v", err)
		}
		if _, err := ClaimSharedTraining(userID, "margin-token"); !errors.Is(err, ErrTrainingNotFound) {
			t.Fatalf("ClaimSharedTraining dangling = %v", err)
		}
	})

	t.Run("missing profile", func(t *testing.T) {
		db := setupCoverageDB(t)
		ownerID := uuid.New()
		trainingID := seedCoverageTraining(t, db, ownerID, false)
		if err := db.Exec(`INSERT INTO shared_links (token, training_id)
			VALUES ('margin-token', ?)`, trainingID.String()).Error; err != nil {
			t.Fatal(err)
		}
		if _, _, err := GetSharedTraining("margin-token"); !errors.Is(err, ErrUserNotFound) {
			t.Fatalf("GetSharedTraining without profile = %v", err)
		}
	})

	t.Run("create failure", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		trainingID := seedCoverageTraining(t, db, userID, false)
		dropMarginTable(t, db, "shared_links")
		if _, err := ShareTraining(userID, trainingID.String()); err == nil {
			t.Fatal("ShareTraining without the links table must fail")
		}
	})

	t.Run("claim failure", func(t *testing.T) {
		db := setupCoverageDB(t)
		ownerID := seedCoverageUser(t, db, "owner@example.com", "")
		claimerID := seedCoverageUser(t, db, "claimer@example.com", "")
		trainingID := seedCoverageTraining(t, db, ownerID, false)
		if err := db.Exec(`INSERT INTO shared_links (token, training_id)
			VALUES ('margin-token', ?)`, trainingID.String()).Error; err != nil {
			t.Fatal(err)
		}
		abortMarginWrites(t, db, "trainings", "INSERT")
		if _, err := ClaimSharedTraining(claimerID, "margin-token"); err == nil {
			t.Fatal("ClaimSharedTraining with a failing clone insert must fail")
		}
	})
}

// TestUnregisterEmailCleanupErrors fails the account cleanup at
// the pending-registration and email-token deletes: both run only
// for accounts that carry an email address.
func TestUnregisterEmailCleanupErrors(t *testing.T) {
	t.Run("pending registrations", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		dropMarginTable(t, db, "pending_registrations")
		if err := Unregister(userID); err == nil {
			t.Fatal("Unregister without pending_registrations must fail")
		}
	})

	t.Run("email tokens", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		// email_tokens without address_key: the per-user delete
		// in the main loop still works, the hashed-address
		// delete cannot
		dropMarginTable(t, db, "email_tokens")
		if err := db.Exec(`CREATE TABLE email_tokens (user_id TEXT)`).Error; err != nil {
			t.Fatal(err)
		}
		if err := Unregister(userID); err == nil {
			t.Fatal("Unregister without email_tokens.address_key must fail")
		}
	})
}

// TestProfileAndGymWriteErrors covers profile updates that only
// touch the last name, unmarshalable profile data, and store
// failures on profile, gym and report writes.
func TestProfileAndGymWriteErrors(t *testing.T) {
	t.Run("last name only", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		profile, err := UpdateProfile(userID, UpdateProfileParams{LastName: "Margin"})
		if err != nil {
			t.Fatalf("UpdateProfile: %v", err)
		}
		if profile.FirstName != "Test" || profile.LastName != "Margin" {
			t.Fatalf("profile = %+v", profile)
		}
	})

	t.Run("unmarshalable data", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		if _, err := UpdateProfile(userID, UpdateProfileParams{
			Data: map[string]any{"channel": make(chan int)},
		}); err == nil {
			t.Fatal("UpdateProfile with unmarshalable data must fail")
		}
	})

	t.Run("profile save failure", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		abortMarginWrites(t, db, "profiles", "UPDATE")
		if _, err := UpdateProfile(userID, UpdateProfileParams{FirstName: "Margin"}); err == nil {
			t.Fatal("UpdateProfile with a failing save must fail")
		}
	})

	t.Run("gym save failure", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		gym, err := CreateGym(userID, "Margin Gym", nil, nil, "")
		if err != nil {
			t.Fatalf("CreateGym: %v", err)
		}
		abortMarginWrites(t, db, "gyms", "UPDATE")
		name := "Renamed Gym"
		if _, err := UpdateGym(userID, gym.ID, UpdateGymParams{Name: &name}); err == nil {
			t.Fatal("UpdateGym with a failing save must fail")
		}
	})

	t.Run("report create failure", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		trainingID := seedCoverageTraining(t, db, userID, false)
		dropMarginTable(t, db, "reports")
		if _, err := CreateReport(userID, trainingID.String(), "margin report"); err == nil {
			t.Fatal("CreateReport without the reports table must fail")
		}
	})

	t.Run("flow complete save failure", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		session := model.FlowSession{UserID: userID, Name: "Margin Flow"}
		if err := db.Create(&session).Error; err != nil {
			t.Fatalf("seed flow session: %v", err)
		}
		abortMarginWrites(t, db, "flow_sessions", "UPDATE")
		if _, err := CompleteFlowSession(userID, session.ID.String()); err == nil {
			t.Fatal("CompleteFlowSession with a failing save must fail")
		}
	})
}

// TestTrainingWriteErrors fails training writes at the store:
// owner and partner deletes, completion and feedback updates, and
// the copy clone insert.
func TestTrainingWriteErrors(t *testing.T) {
	t.Run("owner delete", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		trainingID := seedCoverageTraining(t, db, userID, false)
		abortMarginWrites(t, db, "trainings", "DELETE")
		owner, err := DeleteTraining(userID, trainingID.String())
		if err == nil || !owner {
			t.Fatalf("DeleteTraining owner = %v, %v", owner, err)
		}
	})

	t.Run("partner delete", func(t *testing.T) {
		db := setupCoverageDB(t)
		ownerID := seedCoverageUser(t, db, "owner@example.com", "")
		partnerID := seedCoverageUser(t, db, "partner@example.com", "")
		trainingID := seedCoverageTraining(t, db, ownerID, false)
		dropMarginTable(t, db, "partners")
		owner, err := DeleteTraining(partnerID, trainingID.String())
		if err == nil || owner {
			t.Fatalf("DeleteTraining partner = %v, %v", owner, err)
		}
	})

	t.Run("complete save", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		trainingID := seedCoverageTraining(t, db, userID, false)
		abortMarginWrites(t, db, "trainings", "UPDATE")
		if _, err := CompleteTraining(userID, trainingID.String(), "", nil, nil, nil, nil, nil, nil); err == nil {
			t.Fatal("CompleteTraining with a failing save must fail")
		}
	})

	t.Run("feedback duration update", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		trainingID := seedCoverageTraining(t, db, userID, true)
		abortMarginWrites(t, db, "trainings", "UPDATE")
		completedIn := 1800
		if _, err := UpdateTrainingFeedback(userID, trainingID.String(), "", nil, nil, &completedIn, nil, nil); err == nil {
			t.Fatal("UpdateTrainingFeedback with a failing duration update must fail")
		}
	})

	t.Run("copy clone insert", func(t *testing.T) {
		db := setupCoverageDB(t)
		ownerID := seedCoverageUser(t, db, "owner@example.com", "")
		targetID := seedCoverageUser(t, db, "target@example.com", "")
		trainingID := seedCoverageTraining(t, db, ownerID, false)
		abortMarginWrites(t, db, "trainings", "INSERT")
		if _, err := CopyTraining(ownerID, trainingID.String(), targetID.String()); err == nil {
			t.Fatal("CopyTraining with a failing clone insert must fail")
		}
	})

	t.Run("failed trajectory persist", func(t *testing.T) {
		db := setupCoverageDB(t)
		dropMarginTable(t, db, "trajectories")
		// best-effort: a persistence failure is logged, never
		// propagated over the generation error
		persistFailedTrajectory([]byte(`{"margin":true}`), nil, "margin failure")
	})
}

// TestFeedbackValidationErrors rejects invalid muscle feedback
// before any store write, and negative recorded actuals.
func TestFeedbackValidationErrors(t *testing.T) {
	userID, trainingID := uuid.New(), uuid.New()
	if err := upsertTrainingFeedback(userID, trainingID, "",
		nil, nil, map[string]int{"not-a-muscle": 2}, nil); !errors.Is(err, ErrInvalidMuscleFeedback) {
		t.Fatalf("upsertTrainingFeedback challenge = %v", err)
	}
	if err := upsertTrainingFeedback(userID, trainingID, "",
		nil, nil, nil, []string{"not-a-muscle"}); !errors.Is(err, ErrInvalidMuscleFeedback) {
		t.Fatalf("upsertTrainingFeedback joint pain = %v", err)
	}

	negative := -1.0
	training := &model.Training{Routines: []model.Routine{
		{Blocks: []model.Block{
			{Activities: []model.Activity{{ID: "activity-1"}}},
		}},
	}}
	actuals := map[string]model.ActivityActual{
		"activity-1": {WeightKg: &negative},
	}
	if _, err := validateActivityActuals(training, actuals); !errors.Is(err, ErrInvalidActivityActuals) {
		t.Fatalf("validateActivityActuals negative weight = %v", err)
	}
}

// TestApplyLatestWeightSkipsFuture ignores weights measured in
// the future and surfaces a missing profile for a valid weight.
func TestApplyLatestWeightSkipsFuture(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "margin@example.com", "")
	now := time.Now().UTC()
	weights := []model.HealthSyncWeight{
		{HCRecordID: "future", Weight: 70, MeasuredAt: now.Add(time.Hour).UnixMilli()},
		{HCRecordID: "current", Weight: 80, MeasuredAt: now.Add(-time.Hour).UnixMilli()},
	}
	if err := applyLatestWeight(db, userID, weights, now); err != nil {
		t.Fatalf("applyLatestWeight: %v", err)
	}
	var profile model.Profile
	if err := db.First(&profile, "user_id = ?", userID).Error; err != nil {
		t.Fatal(err)
	}
	if profile.Weight != 80 {
		t.Fatalf("profile weight = %v, want the current 80", profile.Weight)
	}
	if err := applyLatestWeight(db, uuid.New(), weights[1:], now); err == nil {
		t.Fatal("applyLatestWeight without a profile must fail")
	}
}

// TestReadinessMetricStatuses grades sleep, HRV and resting heart
// rate at the caution, good and poor thresholds.
func TestReadinessMetricStatuses(t *testing.T) {
	caution := readinessMetrics(&model.HealthSnapshot{
		SleepPresent: true, SleepHours: 6.5,
		HRVPresent: true, HRVRMSSD: 40, HRVBaseline: 50,
		HRVHasZScore: true, HRVZScore: -0.7,
		RHRPresent: true, RestingHR: 60, RHRBaseline: 52, RHRDeviationBpm: 8,
	}, model.LoadState{})
	if caution.Sleep.Status != "caution" {
		t.Fatalf("sleep status = %q, want caution", caution.Sleep.Status)
	}
	if caution.HRV.Status != "caution" {
		t.Fatalf("hrv status = %q, want caution", caution.HRV.Status)
	}
	if caution.RestingHR.Status != "poor" {
		t.Fatalf("rhr status = %q, want poor", caution.RestingHR.Status)
	}

	good := readinessMetrics(&model.HealthSnapshot{
		HRVPresent: true, HRVRMSSD: 55, HRVBaseline: 50,
		HRVHasZScore: true, HRVZScore: 0.4,
	}, model.LoadState{})
	if good.HRV.Status != "good" {
		t.Fatalf("hrv status = %q, want good", good.HRV.Status)
	}
}

// TestNodeKnowledgeStoreErrors drops one vocabulary table at a
// time from the knowledge store: assembly must fail on the first
// unreadable vocabulary.
func TestNodeKnowledgeStoreErrors(t *testing.T) {
	for _, table := range []string{"exercise_types", "exercise_flags", "muscles"} {
		t.Run(table, func(t *testing.T) {
			setupCoverageDB(t)
			dropMarginTable(t, database.Knowledge, table)
			if _, err := loadNodeKnowledge(nil, nil, "margin prompt"); err == nil {
				t.Fatalf("loadNodeKnowledge without %s must fail", table)
			}
		})
	}
}

// TestExerciseMapWithMerges resolves removed exercise ids to
// their survivor and ignores merges whose survivor is unknown.
func TestExerciseMapWithMerges(t *testing.T) {
	setupCoverageDB(t)
	if err := database.Knowledge.Exec(`CREATE TABLE exercise_merges
		(removed TEXT PRIMARY KEY, survivor TEXT NOT NULL,
		created_at DATETIME, updated_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	for removed, survivor := range map[string]string{
		"old-squat": "squat",
		"ghost":     "missing-exercise",
	} {
		if err := database.Knowledge.Exec(`INSERT INTO exercise_merges (removed, survivor)
			VALUES (?, ?)`, removed, survivor).Error; err != nil {
			t.Fatal(err)
		}
	}
	exercises := []model.Exercise{{ID: "squat", Name: "Squat"}}
	byID := exerciseMapWithMerges(exercises)
	if byID["old-squat"] == nil || byID["old-squat"].ID != "squat" {
		t.Fatalf("merged id resolves to %+v, want squat", byID["old-squat"])
	}
	if _, ok := byID["ghost"]; ok {
		t.Fatal("merge with an unknown survivor must stay absent")
	}
}

// TestLoadRecentLoadStateWithSession derives the load state from
// a completed session inside the window, and propagates catalog
// failures while resolving its exercises.
func TestLoadRecentLoadStateWithSession(t *testing.T) {
	t.Run("completed session", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		seedCoverageTraining(t, db, userID, true)
		state, err := loadRecentLoadState(userID, nil, time.Now())
		if err != nil {
			t.Fatalf("loadRecentLoadState: %v", err)
		}
		if len(state.Sessions) != 1 {
			t.Fatalf("load sessions = %d, want 1", len(state.Sessions))
		}
	})

	t.Run("catalog failure", func(t *testing.T) {
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "margin@example.com", "")
		seedCoverageTraining(t, db, userID, true)
		dropMarginTable(t, database.Knowledge, "exercises")
		if _, err := loadRecentLoadState(userID, nil, time.Now()); err == nil {
			t.Fatal("loadRecentLoadState without the catalog must fail")
		}
	})
}

// TestAppendResidualNotesSkipsLaterSteps records residual judge
// findings on the judge step even when later steps follow it.
func TestAppendResidualNotesSkipsLaterSteps(t *testing.T) {
	steps := []model.ModelStep{
		{Step: string(pipeline.StepAdversarialJudge)},
		{Step: "COPYWRITER"},
	}
	appendResidualNotes(steps, []pipeline.JudgeFinding{
		{Criterion: pipeline.CriterionSessionCoherence, Severity: "minor", Residual: true},
	})
	if notes := steps[0].DM.Data().Notes; len(notes) == 0 {
		t.Fatal("judge step must carry the residual note")
	}
	if notes := steps[1].DM.Data().Notes; len(notes) != 0 {
		t.Fatalf("later step notes = %v, want none", notes)
	}
}

// Cycle 085: the completed-training loader preloads the
// trajectory steps, so anchor extraction reads the recorded
// load targets with their scaling provenance.
func TestLoadCompletedTrainingsPreloadsTrajectorySteps(t *testing.T) {
	db := setupCoverageDB(t)
	userID := uuid.New()
	seedCoverageTraining(t, db, userID, true)
	seedCoverageTraining(t, db, userID, false)

	trainings, err := loadCompletedTrainings(userID, time.Time{}, 24)
	if err != nil {
		t.Fatalf("loadCompletedTrainings: %v", err)
	}
	if len(trainings) != 1 {
		t.Fatalf("trainings = %d, want the completed one", len(trainings))
	}
	if trainings[0].Trajectory == nil ||
		len(trainings[0].Trajectory.Steps) != 1 {
		t.Fatalf("trajectory = %+v, want steps preloaded",
			trainings[0].Trajectory)
	}
	recent, err := loadCompletedTrainings(
		userID, time.Now().Add(-time.Hour), 24)
	if err != nil {
		t.Fatalf("loadCompletedTrainings recent: %v", err)
	}
	if len(recent) != 1 {
		t.Fatalf("recent = %d, want 1 inside the window", len(recent))
	}
	none, err := loadCompletedTrainings(
		userID, time.Now().Add(time.Hour), 24)
	if err != nil {
		t.Fatalf("loadCompletedTrainings future: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("future window = %d, want none", len(none))
	}
}

// The loader surfaces a store failure instead of masking it
// as an empty anchor window.
func TestLoadCompletedTrainingsStoreError(t *testing.T) {
	bareDB(t)
	if _, err := loadCompletedTrainings(
		uuid.New(), time.Time{}, 24); err == nil {
		t.Fatal("loadCompletedTrainings on a bare store must fail")
	}
}

// The anchor-window helpers keep their empty-input shapes:
// no favorites excludes every recent ID, no trainings loads
// no feedback and resolves no catalog exercise.
func TestAnchorWindowHelpersEmptyInputs(t *testing.T) {
	if got := recentExclusions([]string{"a", "b"}, nil); len(got) != 2 {
		t.Fatalf("recentExclusions no favorites = %v", got)
	}
	if got := recentExclusions(
		[]string{"a", "b"}, []string{"a"}); len(got) != 1 || got[0] != "b" {
		t.Fatalf("recentExclusions favorite exempt = %v", got)
	}
	if got := batchFeedback(uuid.New(), nil); len(got) != 0 {
		t.Fatalf("batchFeedback empty = %v", got)
	}
	if got := batchHeartRate(uuid.New(), nil); len(got) != 0 {
		t.Fatalf("batchHeartRate empty = %v", got)
	}
	exercises, err := catalogExercisesFor(nil, nil)
	if err != nil || exercises != nil {
		t.Fatalf("catalogExercisesFor empty = %v, %v", exercises, err)
	}
}

// A non-string favorite equipment entry is an unknown
// equipment error, never a silent skip.
func TestValidateFavoriteEquipmentNonString(t *testing.T) {
	err := validateFavoriteEquipment(map[string]any{
		"preferences": map[string]any{
			"equipment": []any{42},
		},
	})
	if err == nil {
		t.Fatal("non-string equipment must fail")
	}
	if err := validateFavoriteEquipment(
		map[string]any{}); err != nil {
		t.Fatalf("no preferences = %v, want nil", err)
	}
}
