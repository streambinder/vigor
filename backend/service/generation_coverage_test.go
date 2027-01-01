package service

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// TestGenerateTrainingSuccessCoverage runs the full generation pipeline
// against the stub providers and the fake knowledge DB: the DAG runs,
// validation passes, and the training is persisted with its partners.
func TestGenerateTrainingSuccessCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "genfull@example.com", `{"goals":["build-strength"]}`)
	partnerID := seedCoverageUser(t, db, "genfull-partner@example.com", "")

	// the DAG reports progress from its parallel node goroutines:
	// the counter is atomic
	var progress atomic.Int32
	training, err := GenerateTraining(context.Background(), userID, 30, nil, "", "",
		[]string{partnerID.String()}, false, "", nil, nil, nil, "", nil, false, false,
		[]byte("raw request"), time.UTC, func(event pipeline.ProgressEvent) { progress.Add(1) })
	if err != nil {
		t.Fatalf("GenerateTraining: %v", err)
	}
	if training.ID == uuid.Nil || training.UserID != userID {
		t.Fatalf("training = %+v", training)
	}
	if len(training.Routines) != 3 {
		t.Fatalf("routines = %d", len(training.Routines))
	}
	if training.Trajectory == nil || len(training.Trajectory.Steps) == 0 {
		t.Fatal("trajectory with steps must be persisted")
	}
	var partners []model.Partner
	if err := db.Find(&partners, "training_id = ?", training.ID).Error; err != nil || len(partners) != 1 {
		t.Fatalf("partners = %v, %v", partners, err)
	}
	if progress.Load() == 0 {
		t.Fatal("progress callback never fired")
	}

	// a second generation with an explicit methodology and a gym
	useFakeKnowledgeMode(t, true)
	gymID := uuid.New()
	if err := db.Exec(`INSERT INTO gyms (id, user_id, name, equipment) VALUES (?, ?, 'HQ', '{dumbbell}')`,
		gymID.String(), userID.String()).Error; err != nil {
		t.Fatal(err)
	}
	second, err := GenerateTraining(context.Background(), userID, 30, nil, gymID.String(), "", nil, false, "strength", nil, []string{"quads"}, nil, "", nil, false, false, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining gym: %v", err)
	}
	if second.GymID == nil || *second.GymID != gymID {
		t.Fatalf("gym not attached: %+v", second.GymID)
	}
}

// TestGenerateTrainingPromptDeriveCoverage runs a prompted generation:
// the derivation runs against the decision-model stub and fills no
// parameter the user set explicitly.
func TestGenerateTrainingPromptDeriveCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	_ = seedCoverageUser(t, db, "derive@example.com", "")
	derivation, err := derivePromptParams(context.Background(), "a gentle strength session", "", nil, llm.DeclaredParams{}, nil)
	if err != nil {
		t.Fatalf("derivePromptParams: %v", err)
	}
	if len(derivation.validMuscles) != 3 || len(derivation.allGoals) != 1 {
		t.Fatalf("derivation catalogs = %d muscles, %d goals", len(derivation.validMuscles), len(derivation.allGoals))
	}
	_ = db
}

// TestGenerateFlowSuccessCoverage runs flow generation end to end.
func TestGenerateFlowSuccessCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "flow@example.com", "")
	// a recent completed training supplies the target muscles
	trainingID := seedCoverageTraining(t, db, userID, true)
	if err := db.Exec(`UPDATE trainings SET muscles = '{quads,glutes}' WHERE id = ?`, trainingID.String()).Error; err != nil {
		t.Fatal(err)
	}
	// feedback and an HR session for that training exercise the
	// history load the flow DAG receives (REVIEW_HISTORY input)
	if err := db.Exec(`INSERT INTO training_feedbacks (id, training_id, user_id) VALUES (?, ?, ?)`,
		uuid.NewString(), trainingID.String(), userID.String()).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO health_exercise_sessions
		(id, user_id, training_id, source_app, exercise_type, started_at, ended_at, avg_hr, max_hr, hc_record_id)
		VALUES (?, ?, ?, 'watch', 'strength', ?, ?, 120, 150, 'rec-1')`,
		uuid.NewString(), userID.String(), trainingID.String(),
		now.Add(-2*time.Hour), now.Add(-1*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}

	session, err := GenerateFlow(context.Background(), userID, 20, nil, "gentle mobility", []byte("req"))
	if err != nil {
		t.Fatalf("GenerateFlow: %v", err)
	}
	if session.ID == uuid.Nil || session.Name != "Stub Flow" {
		t.Fatalf("session = %+v", session)
	}
	poses, err := session.GetPoses()
	// the stub programs 16 poses at 60s/15s: 4 poses could never reach
	// a 20 min target under the DAG's 60s hold cap.
	if err != nil || len(poses) != 16 {
		t.Fatalf("poses = %v, %v", poses, err)
	}
	if session.Trajectory == nil {
		t.Fatal("flow trajectory missing")
	}

	sessions, err := GetFlowSessions(userID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("GetFlowSessions = %d, %v", len(sessions), err)
	}
	completed, err := CompleteFlowSession(userID, session.ID.String())
	if err != nil || completed.CompletedAt == nil {
		t.Fatalf("CompleteFlowSession = %+v, %v", completed, err)
	}
	if _, err := CompleteFlowSession(userID, "not-a-uuid"); !errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("complete bad id err = %v", err)
	}
	if _, err := CompleteFlowSession(userID, uuid.NewString()); !errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("complete missing err = %v", err)
	}
	if _, err := CompleteFlowSession(uuid.New(), session.ID.String()); !errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("complete foreign err = %v", err)
	}
	if err := DeleteFlowSession(userID, "not-a-uuid"); !errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("delete bad id err = %v", err)
	}
	if err := DeleteFlowSession(uuid.New(), session.ID.String()); !errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("delete foreign err = %v", err)
	}
	if err := DeleteFlowSession(userID, session.ID.String()); err != nil {
		t.Fatalf("DeleteFlowSession: %v", err)
	}
	if err := DeleteFlowSession(userID, session.ID.String()); !errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("delete twice err = %v", err)
	}
}

func TestGenerateFlowValidationCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "flowval@example.com", "")

	if _, err := GenerateFlow(context.Background(), userID, 0, nil, "", nil); !errors.Is(err, ErrDurationRequired) {
		t.Fatalf("duration err = %v", err)
	}
	if _, err := GenerateFlow(context.Background(), userID, 5, nil, "", nil); !errors.Is(err, ErrDurationOutOfRange) {
		t.Fatalf("range low err = %v", err)
	}
	if _, err := GenerateFlow(context.Background(), userID, 31, nil, "", nil); !errors.Is(err, ErrDurationOutOfRange) {
		t.Fatalf("range 31 err = %v", err)
	}
	if _, err := GenerateFlow(context.Background(), userID, 60, nil, "", nil); !errors.Is(err, ErrDurationOutOfRange) {
		t.Fatalf("range 60 err = %v", err)
	}
	if _, err := GenerateFlow(context.Background(), userID, 90, nil, "", nil); !errors.Is(err, ErrDurationOutOfRange) {
		t.Fatalf("range high err = %v", err)
	}
	longPrompt := make([]byte, maxPromptLength+1)
	for i := range longPrompt {
		longPrompt[i] = 'x'
	}
	if _, err := GenerateFlow(context.Background(), userID, 20, nil, string(longPrompt), nil); !errors.Is(err, ErrPromptTooLong) {
		t.Fatalf("prompt err = %v", err)
	}
	if _, err := GenerateFlow(context.Background(), uuid.New(), 20, nil, "", nil); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown user err = %v", err)
	}
	// explicit muscles skip auto-resolution; retrieval on the fake
	// knowledge succeeds and generation completes
	useFakeKnowledge(t)
	// 10 and 30 minutes pass the range check (unknown user fails later,
	// on lookup, not on duration)
	if _, err := GenerateFlow(context.Background(), uuid.New(), 10, nil, "", nil); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("duration 10 err = %v", err)
	}
	if _, err := GenerateFlow(context.Background(), uuid.New(), 30, nil, "", nil); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("duration 30 err = %v", err)
	}
	session, err := GenerateFlow(context.Background(), userID, 20, []string{"quads"}, "", nil)
	if err != nil || session == nil {
		t.Fatalf("GenerateFlow explicit muscles = %v, %v", session, err)
	}
	_ = db

	merged := mergeDeduplicateExercises(
		[]model.Exercise{{ID: "a"}, {ID: "b"}, {ID: "a"}},
		[]model.Exercise{{ID: "b"}, {ID: "c"}},
	)
	if len(merged) != 3 || merged[0].ID != "a" || merged[2].ID != "c" {
		t.Fatalf("mergeDeduplicateExercises = %v", merged)
	}
	if got := mergeDeduplicateExercises(nil, nil); len(got) != 0 {
		t.Fatalf("merge empty = %v", got)
	}
}

func TestRandomAlternativeCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "shuffle@example.com", "")
	strangerID := seedCoverageUser(t, db, "shuffle-stranger@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, false)

	var activity model.Activity
	if err := db.First(&activity).Error; err != nil {
		t.Fatal(err)
	}
	activityID := activity.ID

	if _, err := RandomAlternativeFor(ownerID, uuid.NewString(), ""); !errors.Is(err, ErrActivityNotFound) {
		t.Fatalf("missing activity err = %v", err)
	}
	if _, err := RandomAlternativeFor(strangerID, activityID, ""); !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("stranger err = %v", err)
	}
	// a fresh owner with no proficiency record asks ungated:
	// the seeded detail carries muscles, and the alternatives query
	// uses postgres-only array indexing, so sqlite surfaces the raw
	// error instead of any phase rejection
	if _, err := RandomAlternativeFor(ownerID, activityID, ""); err == nil {
		t.Fatal("alternatives query must fail on sqlite")
	}

	// completed trainings reject alternatives before anything else
	doneID := seedCoverageTraining(t, db, ownerID, true)
	var doneActivity model.Activity
	if err := db.Joins("JOIN blocks ON blocks.id = activities.block_id").
		Joins("JOIN routines ON routines.id = blocks.routine_id").
		Where("routines.training_id = ?", doneID).First(&doneActivity).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(ownerID, doneActivity.ID, ""); !errors.Is(err, ErrTrainingCompleted) {
		t.Fatalf("completed err = %v", err)
	}
	_ = trainingID
}

// TestRandomAlternativeErrorBranchesCoverage covers the RandomAlternativeFor
// branches the happy-path test never reaches: orphaned activity, block
// and routine rows, a partner shuffling, invalid exercise detail, and
// the partner-equipment and equipment-filter query branches.
func TestRandomAlternativeErrorBranchesCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	ownerID := seedCoverageUser(t, db, "shuffle-branches@example.com", "")
	partnerID := seedCoverageUser(t, db, "shuffle-branches-partner@example.com", "")
	trainingID := seedCoverageTraining(t, db, ownerID, false)

	var activity model.Activity
	if err := db.First(&activity).Error; err != nil {
		t.Fatal(err)
	}
	activityID := activity.ID

	// activity whose block row is missing
	orphanActivityID := uuid.NewString()
	if err := db.Exec(`INSERT INTO activities (id, block_id, position, exercise_id, name, duration, reps, weight_kg, rest, detail)
		VALUES (?, ?, 0, 'squat', 'Squat', 0, 8, 0, 0, '{"id":"squat","muscles":["quads"]}')`,
		orphanActivityID, uuid.NewString()).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(ownerID, orphanActivityID, ""); !errors.Is(err, ErrActivityNotFound) {
		t.Fatalf("missing block err = %v", err)
	}

	// block whose routine row is missing
	blockID := uuid.NewString()
	if err := db.Exec(`INSERT INTO blocks (id, routine_id, position, repeats, rest) VALUES (?, ?, 0, 1, 0)`,
		blockID, uuid.NewString()).Error; err != nil {
		t.Fatal(err)
	}
	orphanRoutineActivityID := uuid.NewString()
	if err := db.Exec(`INSERT INTO activities (id, block_id, position, exercise_id, name, duration, reps, weight_kg, rest, detail)
		VALUES (?, ?, 0, 'squat', 'Squat', 0, 8, 0, 0, '{"id":"squat","muscles":["quads"]}')`,
		orphanRoutineActivityID, blockID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(ownerID, orphanRoutineActivityID, ""); !errors.Is(err, ErrActivityNotFound) {
		t.Fatalf("missing routine err = %v", err)
	}

	// routine whose training row is missing
	routineID := uuid.NewString()
	if err := db.Exec(`INSERT INTO routines (id, training_id, position, type, rest) VALUES (?, ?, 0, 'work', 0)`,
		routineID, uuid.NewString()).Error; err != nil {
		t.Fatal(err)
	}
	blockID2 := uuid.NewString()
	if err := db.Exec(`INSERT INTO blocks (id, routine_id, position, repeats, rest) VALUES (?, ?, 0, 1, 0)`,
		blockID2, routineID).Error; err != nil {
		t.Fatal(err)
	}
	orphanTrainingActivityID := uuid.NewString()
	if err := db.Exec(`INSERT INTO activities (id, block_id, position, exercise_id, name, duration, reps, weight_kg, rest, detail)
		VALUES (?, ?, 0, 'squat', 'Squat', 0, 8, 0, 0, '{"id":"squat","muscles":["quads"]}')`,
		orphanTrainingActivityID, blockID2).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(ownerID, orphanTrainingActivityID, ""); !errors.Is(err, ErrActivityNotFound) {
		t.Fatalf("missing training err = %v", err)
	}

	// a partner may ask ungated: the partner loop marks them a
	// participant and the query reaches the alternatives,
	// which fails on sqlite for the postgres-only array indexing
	if err := db.Exec(`INSERT INTO partners (id, training_id, user_id) VALUES (?, ?, ?)`,
		uuid.NewString(), trainingID.String(), partnerID.String()).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(partnerID, activityID, ""); err == nil {
		t.Fatal("partner alternatives query must fail on sqlite")
	}

	// corrupt the exercise detail
	if err := db.Exec(`UPDATE activities SET detail = 'not json' WHERE id = ?`, activityID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(ownerID, activityID, ""); !errors.Is(err, ErrInvalidExercise) {
		t.Fatalf("bad detail err = %v", err)
	}
	if err := db.Exec(`UPDATE activities SET detail = '{"id":"squat","muscles":[]}' WHERE id = ?`, activityID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(ownerID, activityID, ""); !errors.Is(err, ErrInvalidExercise) {
		t.Fatalf("no muscles err = %v", err)
	}

	// partner equipment and the equipment filter: a second training with
	// equipment and a partner reaches the alternatives query, which
	// fails on sqlite for the postgres-only array indexing
	trainingID2 := seedCoverageTraining(t, db, ownerID, false)
	if err := db.Exec(`INSERT INTO partners (id, training_id, user_id) VALUES (?, ?, ?)`,
		uuid.NewString(), trainingID2.String(), partnerID.String()).Error; err != nil {
		t.Fatal(err)
	}
	var training2 model.Training
	if err := db.First(&training2, "id = ?", trainingID2).Error; err != nil {
		t.Fatal(err)
	}
	training2.Equipment = pq.StringArray{"dumbbell"}
	if err := db.Save(&training2).Error; err != nil {
		t.Fatal(err)
	}
	var activity2 model.Activity
	if err := db.Joins("JOIN blocks ON blocks.id = activities.block_id").
		Joins("JOIN routines ON routines.id = blocks.routine_id").
		Where("routines.training_id = ?", trainingID2).First(&activity2).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RandomAlternativeFor(ownerID, activity2.ID, ""); err == nil {
		t.Fatal("equipment query must fail on sqlite")
	}
	_ = trainingID
}

func TestGenerateFlowFailureModesCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "flowfail@example.com", "")

	for _, marker := range []string{"STUBFAIL:flow-few", "STUBFAIL:flow-under", "STUBFAIL:flow-unknown", "STUBFAIL:flow-bogus"} {
		if _, err := GenerateFlow(context.Background(), userID, 20, []string{"quads"}, marker, nil); !errors.Is(err, ErrMalformedFlow) {
			t.Fatalf("%s err = %v", marker, err)
		}
	}
	// an over-long flow is trimmed into the tolerance band and succeeds
	session, err := GenerateFlow(context.Background(), userID, 20, []string{"quads"}, "STUBFAIL:flow-over", nil)
	if err != nil || session == nil {
		t.Fatalf("flow-over = %v, %v", session, err)
	}
	if session.Duration < 900 || session.Duration > 1500 {
		t.Fatalf("trimmed duration = %d", session.Duration)
	}
	_ = db
}

func TestGenerateTrainingFailureModesCoverage(t *testing.T) {
	// both stores fake: a prompted generation reaches the DAG with
	// the marker riding the free-text prompt into the stage prompts
	useFakeDB(t)
	useFakeKnowledge(t)

	// the strategy stage answers garbage: the DAG fails on every
	// attempt and the error surfaces
	if _, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30, nil, "", "STUBFAIL:strategy-bad", nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC, nil); err == nil {
		t.Fatalf("strategy failure must surface: %v", err)
	}
	// the load stage answers a stub-sized session that cannot scale
	// to the requested duration: validation rejects every attempt
	if _, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30, nil, "", "STUBFAIL:load-short", nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC, nil); !errors.Is(err, ErrMalformedTraining) {
		t.Fatalf("load-short err = %v", err)
	}
}

// TestGenerateTrainingFailurePersistsTrajectories verifies that a
// generation attempt whose DAG fails on every retry leaves one
// persisted trajectory per attempt, each marked with the error that
// ended it, so a retry streak stays auditable instead of vanishing.
func TestGenerateTrainingFailurePersistsTrajectories(t *testing.T) {
	db := setupCoverageDB(t)
	// the prompted generation reaches the DAG with a served pool:
	// an empty muscle catalog would end it typed at retrieval
	// (cycle 073) before any DAG attempt runs
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "failtraj@example.com", "")

	// the strategy stage answers garbage: the DAG fails on every attempt
	if _, err := GenerateTraining(context.Background(), userID, 30, nil, "", "STUBFAIL:strategy-bad",
		nil, false, "", nil, nil, nil, "", nil, false, false, []byte("raw request"), time.UTC, nil); err == nil {
		t.Fatal("strategy failure must surface")
	}

	var failed []model.Trajectory
	if err := db.Preload("Steps").Where("error <> ''").Find(&failed).Error; err != nil {
		t.Fatalf("load failed trajectories: %v", err)
	}
	if len(failed) != maxGenerationRetries+1 {
		t.Fatalf("DAG-failure trajectories = %d, want %d", len(failed), maxGenerationRetries+1)
	}
	for _, trajectory := range failed {
		if trajectory.TrainingID != nil {
			t.Fatalf("failed trajectory has a training: %v", trajectory.TrainingID)
		}
		if !strings.Contains(trajectory.Error, "harness") && !strings.Contains(trajectory.Error, "targeting") {
			t.Fatalf("trajectory error = %q, want the generation failure", trajectory.Error)
		}
		if len(trajectory.Steps) == 0 {
			t.Fatal("failed trajectory must keep the steps the attempt ran")
		}
		if string(trajectory.Request) != "raw request" {
			t.Fatalf("trajectory request = %q", trajectory.Request)
		}
	}
}

// TestPersistFailedTrajectory verifies the failure record itself: the
// steps, the request and the specific validation error that ended the
// attempt are stored, with no training attached.
func TestPersistFailedTrajectory(t *testing.T) {
	db := setupCoverageDB(t)
	seedCoverageUser(t, db, "persistfail@example.com", "")

	strategyStep := model.NewLLMStep(model.LLMStep{})
	strategyStep.Step = "PICK_STRATEGY"
	loadStep := model.NewLLMStep(model.LLMStep{})
	loadStep.Step = "PROGRAM_LOAD"
	steps := []model.ModelStep{strategyStep, loadStep}
	persistFailedTrajectory([]byte("raw request"), steps,
		"validation_error:invalid_exercise: activity 3 has invalid exercise: pull-up")

	var stored []model.Trajectory
	if err := db.Preload("Steps").Where("error <> ''").Find(&stored).Error; err != nil {
		t.Fatalf("load stored trajectories: %v", err)
	}
	if len(stored) != 1 {
		t.Fatalf("stored trajectories = %d, want 1", len(stored))
	}
	trajectory := stored[0]
	if trajectory.TrainingID != nil || trajectory.FlowSessionID != nil {
		t.Fatal("failed trajectory must have no owner")
	}
	if !strings.Contains(trajectory.Error, "invalid exercise: pull-up") {
		t.Fatalf("trajectory error = %q", trajectory.Error)
	}
	if len(trajectory.Steps) != 2 {
		t.Fatalf("trajectory steps = %d, want 2", len(trajectory.Steps))
	}
	if string(trajectory.Request) != "raw request" {
		t.Fatalf("trajectory request = %q", trajectory.Request)
	}
}

// TestGenerateTrainingCancelled verifies that a caller cancelling the
// generation context gets the cancellation sentinel back instead of a
// completed generation: the request is abandoned, not finished.
func TestGenerateTrainingCancelled(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledgeMode(t, true)
	userID := seedCoverageUser(t, db, "cancelgen@example.com", "")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := GenerateTraining(ctx, userID, 30, nil, "", "",
		nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC, nil); !errors.Is(err, ErrGenerationCancelled) {
		t.Fatalf("cancelled generation err = %v, want ErrGenerationCancelled", err)
	}
}

func TestRefineWrapperCoverage(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "refinewrap@example.com", "")
	trainingID := seedCoverageTraining(t, db, userID, false)
	doneID := seedCoverageTraining(t, db, userID, true)

	if _, err := RefineTraining(userID, trainingID.String(), "", nil); !errors.Is(err, ErrCritiqueRequired) {
		t.Fatalf("empty critique err = %v", err)
	}
	if _, err := RefineTraining(userID, trainingID.String(), "   ", nil); !errors.Is(err, ErrCritiqueRequired) {
		t.Fatalf("blank critique err = %v", err)
	}
	longCritique := make([]byte, maxPromptLength+1)
	for i := range longCritique {
		longCritique[i] = 'x'
	}
	if _, err := RefineTraining(userID, trainingID.String(), string(longCritique), nil); !errors.Is(err, ErrPromptTooLong) {
		t.Fatalf("long critique err = %v", err)
	}
	if _, err := RefineTraining(userID, uuid.NewString(), "make it easier", nil); !errors.Is(err, ErrTrainingNotFound) {
		t.Fatalf("missing training err = %v", err)
	}
	if _, err := RefineTraining(userID, doneID.String(), "make it easier", nil); !errors.Is(err, ErrTrainingAlreadyCompleted) {
		t.Fatalf("completed training err = %v", err)
	}
	// a valid critique runs the whole refine chain against the stub:
	// the refined training is a new child of the original
	refined, err := RefineTraining(userID, trainingID.String(), "make it easier", nil)
	if err != nil || refined == nil {
		t.Fatalf("RefineTraining = %v, %v", refined, err)
	}
	if refined.ParentID == nil || *refined.ParentID != trainingID {
		t.Fatalf("refined parent = %v", refined.ParentID)
	}
	_ = database.DB
}

// TestGenerateTrainingJudgeBlocksAndServesBestAtCap verifies the
// adversarial final step (cycle 023): the judge blocks every
// attempt, the loop-back retries to the cap, and the best attempt
// is served with its residual violations recorded in the judge
// step of its trajectory.
func TestGenerateTrainingJudgeBlocksAndServesBestAtCap(t *testing.T) {
	// both stores fake: a prompted generation reaches the DAG and
	// the judge
	useFakeDB(t)
	useFakeKnowledge(t)
	userID := fakeDBOwnerID

	training, err := GenerateTraining(context.Background(), userID, 30, nil, "",
		"STUBJUDGE:block a gentle strength session", nil, false, "", nil, nil, nil, "", nil, false, false,
		[]byte("raw request"), time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining judge-blocked: %v", err)
	}
	if training == nil || training.Trajectory == nil {
		t.Fatal("best attempt must be served at the cap")
	}
	var gateSteps, judgeSteps int
	var residual bool
	for _, step := range training.Trajectory.Steps {
		switch step.Step {
		case string(pipeline.StepDeterministicGate):
			gateSteps++
			if step.Kind != model.StepKindCode {
				t.Errorf("gate step kind = %s, want code", step.Kind)
			}
		case string(pipeline.StepAdversarialJudge):
			judgeSteps++
			for _, note := range step.DM.Data().Notes {
				if strings.Contains(note, "residual violation served") {
					residual = true
				}
			}
		}
	}
	if gateSteps != 1 || judgeSteps != 1 {
		t.Errorf("gate/judge steps = %d/%d, want 1/1 on the served trajectory", gateSteps, judgeSteps)
	}
	if !residual {
		t.Error("served judge step must record the residual violations")
	}
}

// TestGenerateTrainingJudgeFailureFailsClosed verifies Q-005: a
// judge failure fails the generation after the retry cap, with no
// unjudged serve.
func TestGenerateTrainingJudgeFailureFailsClosed(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledge(t)
	userID := fakeDBOwnerID

	training, err := GenerateTraining(context.Background(), userID, 30, nil, "",
		"STUBJUDGE:fail a gentle strength session", nil, false, "", nil, nil, nil, "", nil, false, false,
		nil, time.UTC, nil)
	if err == nil || training != nil {
		t.Fatalf("GenerateTraining judge failure = %v, %v; want fail-closed error", training, err)
	}
	if !strings.Contains(err.Error(), "adversarial judge") {
		t.Errorf("err = %v, want the judge failure", err)
	}
}

// TestGenerateTrainingGateFailureFailsClosed verifies R2: a
// deterministic gate violation retries to the cap and then fails
// the generation; no ungated training is served.
func TestGenerateTrainingGateFailureFailsClosed(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledgeBarbellOnly(t)
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30,
		[]string{"dumbbell"}, "", "a gentle strength session",
		nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC, nil)
	if err == nil || training != nil {
		t.Fatalf("GenerateTraining gate failure = %v, %v; want fail-closed error", training, err)
	}
}

// judgeResidualNotes joins the residual-violation notes recorded
// on the served attempt's judge step.
func judgeResidualNotes(training *model.Training) string {
	var notes []string
	for _, step := range training.Trajectory.Steps {
		if step.Step != string(pipeline.StepAdversarialJudge) {
			continue
		}
		for _, note := range step.DM.Data().Notes {
			if strings.Contains(note, "residual violation served") {
				notes = append(notes, note)
			}
		}
	}
	return strings.Join(notes, "\n")
}

// countAttempts returns a progress callback counting generation
// attempts: WRITE_COPY fires once per DAG attempt, so its count
// is the attempt count the judge loop-back produced.
func countAttempts(counter *atomic.Int32) func(pipeline.ProgressEvent) {
	return func(event pipeline.ProgressEvent) {
		if event.Step == pipeline.StepWriteCopy && event.Notice == nil {
			counter.Add(1)
		}
	}
}

// TestGenerateTrainingJudgeMinorServesWithoutLoopBack arms the
// minor-severity rule: a judge round whose only finding is minor
// (session coherence) serves the first attempt at once, with the
// residual and its severity recorded in the trajectory, and no
// loop-back attempt runs. With an LLM-backed decision model a
// loop-back costs a whole attempt, so a minor finding must
// never pay for one.
func TestGenerateTrainingJudgeMinorServesWithoutLoopBack(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledge(t)

	var attempts atomic.Int32
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30, nil, "",
		"STUBJUDGE:minor a gentle strength session", nil, false, "", nil, nil, nil, "", nil, false, false,
		[]byte("raw request"), time.UTC, countAttempts(&attempts))
	if err != nil {
		t.Fatalf("GenerateTraining minor-only: %v", err)
	}
	if attempts.Load() != 1 {
		t.Errorf("attempts = %d, want 1: a minor finding must not loop back", attempts.Load())
	}
	residual := judgeResidualNotes(training)
	if !strings.Contains(residual, "session_coherence (minor") ||
		!strings.Contains(residual, "minor findings only; served without loop-back") {
		t.Errorf("residual notes = %q, want the minor coherence finding served without loop-back", residual)
	}
}

// TestGenerateTrainingJudgeBlockerLoopsBackToCap arms the blocker
// rule the minor rule must not weaken: blocker findings loop
// back to the cap (2 loop-backs, 3 attempts) and the best
// attempt is served at the cap with its residual recorded.
func TestGenerateTrainingJudgeBlockerLoopsBackToCap(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledge(t)

	var attempts atomic.Int32
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30, nil, "",
		"STUBJUDGE:block a gentle strength session", nil, false, "", nil, nil, nil, "", nil, false, false,
		[]byte("raw request"), time.UTC, countAttempts(&attempts))
	if err != nil {
		t.Fatalf("GenerateTraining blocker: %v", err)
	}
	if attempts.Load() != maxGenerationRetries+1 {
		t.Errorf("attempts = %d, want %d: blocker findings loop back to the cap",
			attempts.Load(), maxGenerationRetries+1)
	}
	residual := judgeResidualNotes(training)
	if !strings.Contains(residual, "conflict_mitigation (blocker") ||
		!strings.Contains(residual, "loop-back cap reached") {
		t.Errorf("residual notes = %q, want the blocker finding served at the cap", residual)
	}
}

// TestGenerateTrainingLoopBackBudgetServesBest arms the time
// budget: once the budget is spent, a blocker finding serves
// the best judged attempt with its residual instead of starting
// another attempt, however many loop-backs the cap still
// allows. The budget is shrunk to a nanosecond so the first
// judged attempt is already over it; the first attempt still
// runs to completion and is the one served.
func TestGenerateTrainingLoopBackBudgetServesBest(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledge(t)

	saved := loopBackBudget
	loopBackBudget = time.Nanosecond
	t.Cleanup(func() { loopBackBudget = saved })

	var attempts atomic.Int32
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30, nil, "",
		"STUBJUDGE:block a gentle strength session", nil, false, "", nil, nil, nil, "", nil, false, false,
		[]byte("raw request"), time.UTC, countAttempts(&attempts))
	if err != nil {
		t.Fatalf("GenerateTraining over budget: %v", err)
	}
	if attempts.Load() != 1 {
		t.Errorf("attempts = %d, want 1: no loop-back attempt may start over budget", attempts.Load())
	}
	residual := judgeResidualNotes(training)
	if !strings.Contains(residual, "loop-back time budget spent; best attempt served") {
		t.Errorf("residual notes = %q, want the budget serve recorded", residual)
	}
}

// TestGenerateTrainingFinalizationNoticeAndRestart arms the
// loop-back contract: a blocker rejection tells the client why
// the generation went back (criterion, severity, responsible
// step) and from which ranked node it restarts, once per
// loop-back, and the attempts still run to the cap.
func TestGenerateTrainingFinalizationNoticeAndRestart(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledge(t)

	var attempts atomic.Int32
	var notices []pipeline.FinalizationNotice
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30, nil, "",
		"STUBJUDGE:block STUBRESTART:WRITE_COPY a gentle strength session", nil, false, "", nil, nil, nil, "", nil, false, false,
		[]byte("raw request"), time.UTC, func(event pipeline.ProgressEvent) {
			if event.Step == pipeline.StepWriteCopy && event.Notice == nil {
				attempts.Add(1)
			}
			if event.Notice != nil {
				notices = append(notices, *event.Notice)
			}
		})
	if err != nil {
		t.Fatalf("GenerateTraining blocker with restart: %v", err)
	}
	if training == nil {
		t.Fatal("no training served at the cap")
	}
	if attempts.Load() != maxGenerationRetries+1 {
		t.Errorf("attempts = %d, want %d", attempts.Load(), maxGenerationRetries+1)
	}
	if len(notices) != maxGenerationRetries {
		t.Fatalf("notices = %d, want one per loop-back (%d)", len(notices), maxGenerationRetries)
	}
	for i, notice := range notices {
		if notice.Criterion != "conflict_mitigation" || notice.Severity != "blocker" ||
			notice.RestartStep != "HARNESS_LOOP" ||
			notice.Attempt != i+1 || notice.NextAttempt != i+2 {
			t.Errorf("notice %d = %+v, want blocker conflict restarting from HARNESS_LOOP", i, notice)
		}
	}
}

// TestGenerateTrainingRestartRankingFailureServesBest arms the
// harness loop-back (cycle 065): a judge-blocked standard
// attempt re-runs the loop with the precompute standing, no
// restart ranking runs, and the best judged attempt is served
// at the cap with its residual.
func TestGenerateTrainingRestartRankingFailureServesBest(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledge(t)

	var attempts atomic.Int32
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30, nil, "",
		"STUBJUDGE:block STUBRESTART:fail a gentle strength session", nil, false, "", nil, nil, nil, "", nil, false, false,
		[]byte("raw request"), time.UTC, countAttempts(&attempts))
	if err != nil {
		t.Fatalf("GenerateTraining loop-back: %v", err)
	}
	if attempts.Load() != maxGenerationRetries+1 {
		t.Errorf("attempts = %d, want %d loop attempts", attempts.Load(), maxGenerationRetries+1)
	}
	residual := judgeResidualNotes(training)
	if !strings.Contains(residual, "loop-back cap reached; best attempt served") {
		t.Errorf("residual notes = %q, want the cap residual recorded", residual)
	}
}

// TestGenerateTrainingGateNoticeAndRestart arms the harness
// gate enforcement (cycle 065): a draft the deterministic gate
// refuses never commits, so the generation fails loud inside
// the loop instead of reaching finalization.
func TestGenerateTrainingGateNoticeAndRestart(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledgeBarbellOnly(t)

	var notices []pipeline.FinalizationNotice
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30,
		[]string{"dumbbell"}, "", "STUBRESTART:PROGRAM_LOAD a gentle strength session",
		nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC,
		func(event pipeline.ProgressEvent) {
			if event.Notice != nil {
				notices = append(notices, *event.Notice)
			}
		})
	if err == nil || training != nil {
		t.Fatalf("GenerateTraining gate failure = %v, %v; want fail-closed error", training, err)
	}
	if len(notices) != 0 {
		t.Fatalf("notices = %d, want none: validate refuses the draft before finalization", len(notices))
	}
}

// TestGenerateTrainingGateRankingFailureFailsClosed arms the
// fail-closed rule on the gate path: with no judged attempt to
// serve, the generation fails instead of serving an ungated
// session.
func TestGenerateTrainingGateRankingFailureFailsClosed(t *testing.T) {
	useFakeDB(t)
	useFakeKnowledgeBarbellOnly(t)

	var attempts atomic.Int32
	training, err := GenerateTraining(context.Background(), fakeDBOwnerID, 30,
		[]string{"dumbbell"}, "", "STUBRESTART:fail a gentle strength session",
		nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC,
		countAttempts(&attempts))
	if err == nil || training != nil {
		t.Fatalf("GenerateTraining gate ranking failure = %v, %v; want fail-closed error", training, err)
	}
	if !strings.Contains(err.Error(), "malformed") {
		t.Errorf("err = %v, want the malformed failure named", err)
	}
	if attempts.Load() != 0 {
		t.Errorf("attempts = %d, want 0 completed attempts", attempts.Load())
	}
}

// Cycle 079: generation with completed history in both
// windows — a recent session inside 14 days and an older one
// only the long anchor window reads, each with feedback —
// loads both windows, merges their feedback for catalog
// resolution, and still serves a training.
func TestGenerateTrainingWithAnchorHistory(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "anchor-history@example.com", "")
	now := time.Now().UTC()
	for _, seed := range []struct {
		exerciseID  string
		name        string
		completedAt time.Time
	}{
		{"squat", "Squat", now.Add(-2 * 24 * time.Hour)},
		{"deadlift", "Deadlift", now.Add(-60 * 24 * time.Hour)},
	} {
		trainingID, routineID, blockID := uuid.New(), uuid.New(), uuid.New()
		stmts := []struct {
			sql  string
			args []any
		}{
			{
				`INSERT INTO trainings (id, name, description, methodology,
			  duration, user_id, completed_at)
			  VALUES (?, 'Seeded', 'seeded', 'strength', 1800, ?, ?)`,
				[]any{trainingID.String(), userID.String(), seed.completedAt},
			},
			{
				`INSERT INTO routines (id, training_id, position, type, rest)
			  VALUES (?, ?, 0, 'work', 0)`,
				[]any{routineID.String(), trainingID.String()},
			},
			{
				`INSERT INTO blocks (id, routine_id, position, repeats, rest)
			  VALUES (?, ?, 0, 1, 0)`,
				[]any{blockID.String(), routineID.String()},
			},
			{
				`INSERT INTO activities (id, block_id, position, exercise_id,
			  name, duration, reps, weight_kg, rest)
			  VALUES (?, ?, 0, ?, ?, 0, 8, 60, 90)`,
				[]any{
					uuid.NewString(), blockID.String(),
					seed.exerciseID, seed.name,
				},
			},
			{
				`INSERT INTO training_feedbacks (id, training_id, user_id,
			  message, muscle_challenge)
			  VALUES (?, ?, ?, 'solid', '{"quads":0}')`,
				[]any{
					uuid.NewString(), trainingID.String(),
					userID.String(),
				},
			},
		}
		for _, stmt := range stmts {
			if err := db.Exec(stmt.sql, stmt.args...).Error; err != nil {
				t.Fatal(err)
			}
		}
	}

	training, err := GenerateTraining(context.Background(), userID, 30,
		nil, "", "", nil, false, "", nil, nil, nil, "", nil, false,
		false, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining with anchor history: %v", err)
	}
	if training.ID == uuid.Nil || len(training.Routines) != 3 {
		t.Fatalf("training = %+v routines=%d",
			training.ID, len(training.Routines))
	}
}

// Cycle 079: a broken store fails generation loud at the
// window load instead of serving on an empty history.
func TestGenerateTrainingWindowLoadFailsLoud(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "anchor-broken@example.com", "")
	if err := db.Exec(`DROP TABLE routines`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateTraining(context.Background(), userID, 30,
		nil, "", "", nil, false, "", nil, nil, nil, "", nil, false,
		false, nil, time.UTC, nil); err == nil {
		t.Fatal("broken window load: want error, got nil")
	}
}
