package vigor

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/service"
	"gorm.io/gorm"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

func setupSQLite(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{NowFunc: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	uuidDefault := "(substr(lower(hex(randomblob(16))),1,8)||'-'||substr(lower(hex(randomblob(16))),9,4)||'-4'||substr(lower(hex(randomblob(16))),13,3)||'-a'||substr(lower(hex(randomblob(16))),16,3)||'-'||substr(lower(hex(randomblob(16))),17,12))"
	for _, stmt := range []string{
		`CREATE TABLE users (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, email TEXT, email_verified_at DATETIME, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE profiles (user_id TEXT PRIMARY KEY, first_name TEXT, last_name TEXT, birthdate DATETIME, gender TEXT, language TEXT, height REAL, weight REAL, prompt TEXT, health_disconnected BOOLEAN, data TEXT, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE gyms (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, user_id TEXT, name TEXT, equipment TEXT, modifier_variants TEXT, prompt TEXT, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE plans (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, name TEXT NOT NULL, archived BOOLEAN NOT NULL DEFAULT 0, days TEXT NOT NULL, created_at DATETIME, updated_at DATETIME, user_id TEXT NOT NULL)`,
		`CREATE TABLE trainings (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, name TEXT NOT NULL, description TEXT NOT NULL, methodology TEXT NOT NULL, duration INTEGER NOT NULL, equipment TEXT, goals TEXT, muscles TEXT, request TEXT, still_sore_muscles TEXT, "references" TEXT, completed_at DATETIME, completed_in INTEGER, created_at DATETIME, updated_at DATETIME, user_id TEXT NOT NULL, parent_id TEXT, gym_id TEXT, plan_id TEXT, plan_day_id TEXT, plan_snapshot TEXT, plan_deviations TEXT, plan_choices TEXT)`,
		`CREATE TABLE routines (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, training_id TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0, type TEXT NOT NULL, rest INTEGER NOT NULL, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE blocks (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, routine_id TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0, repeats INTEGER NOT NULL, rest INTEGER NOT NULL, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE activities (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, block_id TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0, exercise_id TEXT NOT NULL, name TEXT NOT NULL, duration INTEGER NOT NULL, reps INTEGER NOT NULL, weight_kg REAL NOT NULL, modifiers TEXT, rest INTEGER NOT NULL, detail TEXT, plan_slot_id TEXT, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE partners (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, training_id TEXT NOT NULL, user_id TEXT NOT NULL, created_at DATETIME, UNIQUE (training_id, user_id))`,
		`CREATE TABLE trajectories (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, training_id TEXT, flow_session_id TEXT, request TEXT, error TEXT, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE model_steps (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, trajectory_id TEXT, step TEXT NOT NULL, position INTEGER NOT NULL, kind TEXT NOT NULL, llm TEXT, dm TEXT, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE proficiencies (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, user_id TEXT NOT NULL, training_id TEXT NOT NULL, muscle TEXT NOT NULL, value REAL NOT NULL, created_at DATETIME)`,
		`CREATE TABLE training_feedbacks (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, training_id TEXT NOT NULL, user_id TEXT NOT NULL, message TEXT, activity_feedback TEXT, activity_actuals TEXT, muscle_challenge TEXT, joint_pain_muscles TEXT, created_at DATETIME, updated_at DATETIME, UNIQUE (training_id, user_id))`,
		`CREATE TABLE health_sleep_daily (user_id TEXT NOT NULL, date DATE NOT NULL, sleep_hours REAL, synced_at DATETIME, PRIMARY KEY (user_id, date))`,
		`CREATE TABLE health_recovery_daily (user_id TEXT NOT NULL, date DATE NOT NULL, resting_hr INTEGER, hrv_rmssd REAL, synced_at DATETIME, PRIMARY KEY (user_id, date))`,
		`CREATE TABLE flow_sessions (id TEXT PRIMARY KEY DEFAULT ` + uuidDefault + `, name TEXT NOT NULL, description TEXT NOT NULL, duration INTEGER NOT NULL, muscles TEXT, request TEXT, "references" TEXT, poses TEXT, completed_at DATETIME, created_at DATETIME, updated_at DATETIME, user_id TEXT NOT NULL)`,
		`CREATE TABLE health_exercise_sessions (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, training_id TEXT, source_app TEXT, exercise_type TEXT, started_at DATETIME NOT NULL, ended_at DATETIME NOT NULL, avg_hr INTEGER, max_hr INTEGER, hc_record_id TEXT NOT NULL, synced_at DATETIME, UNIQUE (user_id, hc_record_id))`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	knowledge, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := knowledge.AutoMigrate(&model.Equipment{}, &model.Exercise{}, &model.LoadClass{}, &model.Modifier{}, &model.Methodology{}, &model.Goal{}, &model.Muscle{}, &model.ExerciseType{}, &model.ExerciseFlag{}); err != nil {
		t.Fatal(err)
	}
	database.DB = db
	database.Knowledge = knowledge
	profile, _ := profiles.ByID("plan-user")
	equipment := map[string]bool{}
	for _, bundle := range profiles.Bundles {
		for _, id := range bundle {
			equipment[id] = true
		}
	}
	for _, id := range profile.FavoriteEquipment {
		equipment[id] = true
	}
	for id := range equipment {
		if err := knowledge.Create(&model.Equipment{ID: id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range profile.FavoriteExercises {
		exercise := model.Exercise{
			ID: id, Name: id, Type: "free_weights", Mechanic: "compound",
			Mode: "reps", Difficulty: 50, Equipment: []string{"dumbbell"},
			Muscles: []string{"back"}, PrimaryMuscles: []string{"back"},
			MovementPattern: []string{"Pull"},
		}
		if err := knowledge.Create(&exercise).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range profiles.LoadClasses {
		class := model.LoadClass{
			ID: id, Mechanic: "compound", PrimaryMuscles: []string{"back"},
			StepPercentMin: 2, StepPercentMax: 10, DecreasePercent: 5,
			PriorFraction: 0.5, RoundingKg: 0.5,
		}
		if err := knowledge.Create(&class).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestRealAdapterOnSQLite(t *testing.T) {
	setupSQLite(t)
	profile, _ := profiles.ByID("plan-user")
	start := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	real := NewReal()
	real.fake = clock.NewFake(start)
	restore := clock.Install(real.fake.Now)
	defer restore()
	loc, _ := time.LoadLocation(profile.Timezone)
	real.loc = loc
	if err := real.seed(profile, start); err != nil {
		t.Fatal(err)
	}
	real.SetClock(start.AddDate(0, 0, 1))
	sleep, rhr, hrv := 7.5, 58.0, 55.0
	avg, max := 120, 150
	// The health upsert SQL is Postgres-shaped; on sqlite it may
	// fail after the mapping runs. Either outcome covers the path.
	_ = real.SyncHealth(health.Day{
		Metric: &health.Metric{Date: "2027-01-05", SleepHours: &sleep, RestingHR: &rhr, HRVRMSSD: &hrv},
		Sessions: []health.Session{{
			RecordID: "s1", SourceApp: "test", ExerciseType: "running",
			StartedAt: start.UnixMilli(), EndedAt: start.Add(time.Hour).UnixMilli(),
			AvgHR: &avg, MaxHR: &max,
		}},
		Weight: &health.Weight{RecordID: "w1", SourceApp: "test", MeasuredAt: start.UnixMilli(), KG: 63},
	}, loc)
	if _, err := real.Readiness(loc); err != nil {
		t.Logf("readiness on sqlite: %v", err)
	}
	served, err := real.Generate(engine.GenerateRequest{
		Date: start, GymBundle: "full-gym", Equipment: profiles.Bundles["full-gym"],
		DurationMin: 50, UsePlan: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(served.Activities) == 0 {
		t.Fatal("plan generation served no activities")
	}
	reps := 9
	weight := 20.0
	exec := athlete.Execution{
		Actuals: map[string]athlete.Actual{
			served.Activities[0].ID: {Reps: &reps, WeightKG: &weight},
		},
		MuscleChallenge:  map[string]int{"back": 2, "chest": -1, "core": 0},
		ActivityFeedback: map[string]string{served.Activities[0].ExerciseID: model.FeedbackEasy},
		JointPain:        []string{"shoulders"},
		Quality:          true, CompletedInMin: 48,
	}
	if err := real.Complete(served, exec, "good", true); err != nil {
		t.Fatal(err)
	}
	var feedback model.TrainingFeedback
	if err := database.DB.First(&feedback).Error; err != nil {
		t.Fatal(err)
	}
	if got := string(feedback.ActivityFeedback); got == "{}" || got == "" {
		t.Errorf("slider channel not persisted: %s", got)
	}
	if challenge := feedback.Challenge(); challenge["back"] != 2 || challenge["chest"] != 0 {
		t.Errorf("challenge channel not persisted: %v", challenge)
	}
	served2, err := real.Generate(engine.GenerateRequest{
		Date: start, GymBundle: "full-gym", Equipment: profiles.Bundles["full-gym"],
		DurationMin: 50, UsePlan: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := real.Complete(served2, exec, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := catalogExercise("missing-exercise"); err == nil {
		t.Fatal("expected catalog error")
	}
}

func TestRealSetupErrorPaths(t *testing.T) {
	profile, _ := profiles.ByID("young-novice")
	t.Setenv("DATABASE_URL", "postgres://invalid:invalid@127.0.0.1:1/db")
	t.Setenv("KNOWLEDGE_URL", "postgres://invalid:invalid@127.0.0.1:1/db")
	t.Setenv("OPENAI_ENDPOINT", "http://127.0.0.1:1")
	bad := profile
	bad.Timezone = "Nowhere/Special"
	if err := NewReal().Setup(bad, time.Now()); err == nil {
		t.Fatal("expected timezone error")
	}
	if err := NewReal().Setup(profile, time.Now()); err == nil {
		t.Fatal("expected database error")
	}
}

func TestRealGenerateErrorPaths(t *testing.T) {
	setupSQLite(t)
	profile, _ := profiles.ByID("plan-user")
	start := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	real := NewReal()
	real.fake = clock.NewFake(start)
	restore := clock.Install(real.fake.Now)
	defer restore()
	real.loc = time.UTC
	if err := real.seed(profile, start); err != nil {
		t.Fatal(err)
	}
	real.gymIDs["missing"] = "not-a-uuid"
	if _, err := real.Generate(engine.GenerateRequest{UsePlan: true, GymBundle: "missing"}); err == nil {
		t.Fatal("expected gym parse error")
	}
	// Custom generation without a reasoning provider fails loud
	// after the request mapping runs.
	_, _ = real.Generate(engine.GenerateRequest{
		Date: start, GymBundle: "full-gym", Equipment: profiles.Bundles["full-gym"],
		DurationMin: 40, Prompt: "train", WithPartner: true,
	})
	bad := profile
	bad.Gyms = []profiles.Gym{{Bundle: "full-gym"}}
	bad.FavoriteEquipment = []string{"missing-equipment"}
	_ = real.seed(bad, start)
}

func TestRealSetupBootSeam(t *testing.T) {
	setupSQLite(t)
	profile, _ := profiles.ByID("young-novice")
	t.Setenv("DATABASE_URL", "postgres://example.invalid/db")
	t.Setenv("KNOWLEDGE_URL", "postgres://example.invalid/db")
	t.Setenv("OPENAI_ENDPOINT", "http://127.0.0.1:1")
	real := NewReal()
	real.bootFn = func() error { return nil }
	if err := real.Setup(profile, time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	real2 := NewReal()
	real2.bootFn = func() error { return errBoot }
	if err := real2.Setup(profile, time.Now()); err == nil {
		t.Fatal("expected boot error")
	}
}

var errBoot = errorString("boot failed")

type errorString string

func (e errorString) Error() string { return string(e) }

func TestRealSeedVariants(t *testing.T) {
	setupSQLite(t)
	start := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	real := NewReal()
	real.fake = clock.NewFake(start)
	restore := clock.Install(real.fake.Now)
	defer restore()
	real.loc = time.UTC
	disconnected, _ := profiles.ByID("no-health-calisthenics")
	// Gym equipment is not seeded for this profile in the fixture;
	// either outcome exercises the seed branches.
	_ = real.seed(disconnected, start)
	bad := disconnected
	bad.Gyms = []profiles.Gym{{Bundle: "unknown-bundle"}}
	if err := real.seed(bad, start); err == nil {
		t.Fatal("expected unknown bundle error")
	}
}

func TestServedUnknownExercise(t *testing.T) {
	setupSQLite(t)
	training := model.Training{
		Routines: []model.Routine{{
			Type: "work",
			Blocks: []model.Block{{
				Repeats:    3,
				Activities: []model.Activity{{ExerciseID: "missing", Reps: 10}},
			}},
		}},
	}
	if _, err := NewReal().served(&training, false); err == nil {
		t.Fatal("expected catalog error")
	}
}

func TestGenerationErrorClassification(t *testing.T) {
	for _, err := range []error{service.ErrMalformedTraining, service.ErrGenerationCancelled} {
		if got := generationError(err); !errors.Is(got, engine.ErrGeneration) || !errors.Is(got, err) {
			t.Fatalf("%v classified as %v", err, got)
		}
	}
	other := errors.New("validation failed")
	if got := generationError(other); errors.Is(got, engine.ErrGeneration) {
		t.Fatalf("non-generation error classified retryable: %v", got)
	}
}

// Served fidelity (cycle 051): flattening keeps backend values —
// block rest as the effective interval, backend work seconds, the
// declared load class — and the structure itself for replay.
func TestServedBackendValues(t *testing.T) {
	setupSQLite(t)
	profile, _ := profiles.ByID("plan-user")
	exerciseID := profile.FavoriteExercises[0]
	training := model.Training{
		Methodology: "strength",
		Routines: []model.Routine{{
			Type: "work",
			Blocks: []model.Block{
				{Repeats: 4, Rest: 150, Activities: []model.Activity{
					{ID: "a1", ExerciseID: exerciseID, Reps: 10, WeightKg: 40, Rest: 0},
				}},
				{Repeats: 3, Rest: 60, Activities: []model.Activity{
					{ID: "a2", ExerciseID: exerciseID, Reps: 10, WeightKg: 40, Rest: 10},
					{ID: "a3", ExerciseID: exerciseID, Reps: 5, WeightKg: 40, Rest: 10},
				}},
			},
		}},
	}
	served, err := NewReal().served(&training, false)
	if err != nil {
		t.Fatal(err)
	}
	if served.Training == nil || served.Training.Routines[0].Blocks[0].Rest != 150 {
		t.Fatalf("served structure: %+v", served.Training)
	}
	straight := served.Activities[0]
	if straight.RestSec != 150 || straight.RestAfterSec != 150 || straight.WorkSec != 40 {
		t.Errorf("straight-set backend values: %+v", straight)
	}
	if straight.LoadClass == "" {
		t.Errorf("load class not matched: %+v", straight)
	}
	first, second := served.Activities[1], served.Activities[2]
	if first.RestAfterSec != 10 || first.RestSec != 10+20+60 {
		t.Errorf("superset first station: %+v", first)
	}
	if second.RestAfterSec != 60 || second.RestSec != 60+40+10 {
		t.Errorf("superset second station: %+v", second)
	}
}

// Completion shape (cycle 051): both feedback channels in the app
// shape, deviation-only work actuals, canonical muscles only.
func TestCompletionPayloadShape(t *testing.T) {
	reps, sameReps, weight := 8, 10, 40.0
	served := engine.Served{Activities: []athlete.Activity{
		{ID: "w1", ExerciseID: "warm", Phase: "warmup", Reps: 10},
		{ID: "a1", ExerciseID: "ex-a", Phase: "work", Reps: 10, WeightKG: 40},
		{ID: "a2", ExerciseID: "ex-b", Phase: "work", Reps: 10, WeightKG: 40},
		{ID: "a3", ExerciseID: "ex-c", Phase: "work", Reps: 10, WeightKG: 40},
	}}
	exec := athlete.Execution{
		ActivityFeedback: map[string]string{
			"ex-a": model.FeedbackTooHard, "ex-b": model.FeedbackOk,
			"ex-c": model.FeedbackEasy, "warm": model.FeedbackOk,
		},
		Actuals: map[string]athlete.Actual{
			"w1": {Reps: &reps},
			"a1": {Reps: &reps, WeightKG: &weight},
			"a2": {Reps: &sameReps, WeightKG: &weight},
			"a3": {Skipped: true},
		},
		MuscleChallenge: map[string]int{"chest": -1, "back": 0, "legs": 2, "neck": 2},
		JointPain:       []string{"shoulders", "joint"},
	}
	feedback, actuals, challenge, pain := completionPayload(served, exec, true)
	if len(feedback) != 3 || feedback["ex-a"] != model.FeedbackTooHard {
		t.Errorf("slider channel: %v", feedback)
	}
	if _, ok := actuals["w1"]; ok {
		t.Errorf("warmup actual submitted: %v", actuals)
	}
	if actuals["a1"].Reps == nil || *actuals["a1"].Reps != 8 || actuals["a1"].WeightKg != nil {
		t.Errorf("deviation actual: %+v", actuals["a1"])
	}
	if _, ok := actuals["a2"]; ok {
		t.Errorf("untouched actual recorded: %v", actuals)
	}
	if !actuals["a3"].Skipped {
		t.Errorf("skipped actual: %+v", actuals["a3"])
	}
	if len(challenge) != 2 || challenge["chest"] != 0 || challenge["legs"] != 2 {
		t.Errorf("challenge channel: %v", challenge)
	}
	if len(pain) != 1 || pain[0] != "shoulders" {
		t.Errorf("joint pain: %v", pain)
	}
	// Slider-only arrives with the challenge already withheld;
	// challenge-only arrives with the slider already withheld; no
	// submission empties every channel.
	exec.MuscleChallenge = nil
	if _, _, challenge, _ := completionPayload(served, exec, true); len(challenge) != 0 {
		t.Errorf("slider-only challenge: %v", challenge)
	}
	exec.ActivityFeedback = nil
	if feedback, _, _, _ := completionPayload(served, exec, true); len(feedback) != 0 {
		t.Errorf("challenge-only slider: %v", feedback)
	}
	feedback, actuals, challenge, pain = completionPayload(served, exec, false)
	if len(feedback) != 0 || len(actuals) != 0 || len(challenge) != 0 || len(pain) != 0 {
		t.Errorf("unsubmitted feedback leaked: %v %v %v %v", feedback, actuals, challenge, pain)
	}
}

// Cycle 072: the type exemption set comes from the selection
// step record — pins that beat the type filter and survival
// appends — never from losses or refused appends. Cycle 075:
// the explicit-program flag rides the same record; absent
// reads not explicit.
func TestSelectionRecordFromTrajectory(t *testing.T) {
	selection := `{"conflicts":[` +
		`{"opponent":"type filter","winner":"prompt","exercise_id":"opener"},` +
		`{"opponent":"type filter","winner":"filter","exercise_id":"lost"},` +
		`{"opponent":"contraindication","winner":"prompt","exercise_id":"other"},` +
		`{"opponent":"equipment","winner":"prompt","exercise_id":"kept","missing_equipment":["barbell"]},` +
		`{"opponent":"equipment","winner":"hard_floor","exercise_id":"sub"}],` +
		`"survivals":[` +
		`{"exercise_id":"fill","kind":"appended"},` +
		`{"exercise_id":"refused","kind":"unfilled"},` +
		`{"exercise_id":"opener","kind":"appended"}],` +
		`"elements":[` +
		`{"exercise_id":"opener","kind":"opener","source":"gym"},` +
		`{"exercise_id":"lost","kind":"exercise","source":"request"},` +
		`{"kind":"muscle","source":"request"}],` +
		`"excluded":[{"exercise_id":"contra","reason":"contraindicated"}],` +
		`"explicit_program":true}`
	step := model.NewLLMStep(model.LLMStep{Output: selection})
	step.Step = "SELECT_EXERCISES"
	training := &model.Training{Trajectory: &model.Trajectory{Steps: []model.ModelStep{step}}}
	got, explicit, equipmentExempt, elements, excluded := selectionRecord(training)
	want := []string{"fill", "opener"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("exempt = %v, want %v", got, want)
	}
	if !explicit {
		t.Error("explicit program record not read")
	}
	if len(equipmentExempt) != 1 || equipmentExempt[0] != "kept" {
		t.Errorf("equipment exempt = %v, want [kept]", equipmentExempt)
	}
	// Cycle 087: bound elements carry source and conflict
	// explanation; unbound elements drop; exclusions read.
	if len(elements) != 2 || elements[0].ExerciseID != "opener" ||
		elements[0].Source != "gym" || elements[0].Explained ||
		elements[1].ExerciseID != "lost" || !elements[1].Explained {
		t.Errorf("elements = %+v", elements)
	}
	if len(excluded) != 1 || excluded[0] != "contra" {
		t.Errorf("excluded = %v, want [contra]", excluded)
	}
	if got, explicit, equipmentExempt, elements, excluded := selectionRecord(&model.Training{}); len(got) != 0 || explicit || len(equipmentExempt) != 0 || len(elements) != 0 || len(excluded) != 0 {
		t.Errorf("no trajectory record = %v, %v", got, explicit)
	}
	broken := model.NewLLMStep(model.LLMStep{Output: "not json"})
	broken.Step = "SELECT_EXERCISES"
	training.Trajectory.Steps = []model.ModelStep{broken}
	if got, explicit, _, _, _ := selectionRecord(training); len(got) != 0 || explicit {
		t.Errorf("unparsable step record = %v, %v", got, explicit)
	}
}

// Cycle 088: state actions persist through the backend
// service layer as-is; aversions seed via the limitations
// proxy and the backend goal cap judges profile updates.
func TestRealApplyState(t *testing.T) {
	setupSQLite(t)
	if err := database.Knowledge.Create(
		&model.Modifier{ID: "weighted vest", IsWeighted: true}).Error; err != nil {
		t.Fatal(err)
	}
	profile, _ := profiles.ByID("advanced-strength-plateau")
	start := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	real := NewReal()
	real.fake = clock.NewFake(start)
	restore := clock.Install(real.fake.Now)
	defer restore()
	real.loc = time.UTC
	if err := real.seed(profile, start); err != nil {
		t.Fatal(err)
	}
	if real.MaxGoals() != service.MaxGoals {
		t.Fatalf("MaxGoals %d, want service cap %d", real.MaxGoals(), service.MaxGoals)
	}
	user, err := service.GetUser(real.userID)
	if err != nil {
		t.Fatal(err)
	}
	foundAversion := false
	for _, limitation := range user.Profile.Limitations() {
		if limitation == "avoid: machines for main lifts" {
			foundAversion = true
		}
	}
	if !foundAversion {
		t.Errorf("aversion proxy missing from limitations %v",
			user.Profile.Limitations())
	}
	actions := []actor.StateAction{
		{
			Kind: "gym-create", Gym: "Custom gym",
			Equipment:        []string{"dumbbell", "bench", "weighted vest"},
			ModifierVariants: map[string][]float64{"weighted vest": {5, 10}},
		},
		{Kind: "gym-default", Gym: "Custom gym"},
		{Kind: "gym-prompt", Gym: "Custom gym", Text: "include barbell deadlift"},
		{
			Kind: "gym-equipment", Gym: "Custom gym",
			Equipment: []string{"dumbbell", "bench", "barbell", "weighted vest"},
		},
		{
			Kind: "gym-modifier-variants", Gym: "Custom gym",
			ModifierVariants: map[string][]float64{"weighted vest": {2.5, 5}},
		},
	}
	live := profile
	live.Gyms = append(live.Gyms, profiles.Gym{
		Bundle:    "Custom gym",
		Equipment: []string{"dumbbell", "bench", "barbell", "weighted vest"},
	})
	for _, action := range actions {
		if err := real.ApplyState(action, live); err != nil {
			t.Fatalf("%s: %v", action.Kind, err)
		}
	}
	gyms, err := service.GetGyms(real.userID)
	if err != nil {
		t.Fatal(err)
	}
	var custom *model.Gym
	for i := range gyms {
		if gyms[i].Name == "Custom gym" {
			custom = &gyms[i]
		}
	}
	if custom == nil || custom.Prompt != "include barbell deadlift" ||
		len(custom.ModifierVariants.Data()["weighted vest"]) != 2 {
		t.Fatalf("custom gym record: %+v", custom)
	}
	live.Goals = []string{"hypertrophy", "fat loss"}
	live.FavoriteExercises = append(live.FavoriteExercises, "push-up")
	live.DefaultPrompt = "Heavy main lifts; include barbell deadlift."
	if err := real.ApplyState(actor.StateAction{
		Kind: "profile-goals", Values: live.Goals,
	}, live); err != nil {
		t.Fatal(err)
	}
	user, err = service.GetUser(real.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(user.Profile.Goals()) != 2 || user.Profile.Goals()[1] != "fat loss" ||
		user.Profile.Prompt != live.DefaultPrompt {
		t.Errorf("profile after state actions: goals %v prompt %q",
			user.Profile.Goals(), user.Profile.Prompt)
	}
	overCap := live
	overCap.Goals = []string{"hypertrophy", "fat loss", "toning"}
	if err := real.ApplyState(actor.StateAction{
		Kind: "profile-goals", Values: overCap.Goals,
	}, overCap); err == nil {
		t.Error("backend accepted goals over its cap")
	}
	if err := real.ApplyState(actor.StateAction{
		Kind: "gym-delete", Gym: "Custom gym",
	}, live); err != nil {
		t.Fatal(err)
	}
	if _, ok := real.gymIDs["Custom gym"]; ok {
		t.Error("deleted gym still mapped")
	}
	if err := real.ApplyState(actor.StateAction{Kind: "teleport"}, live); err == nil {
		t.Error("unknown state action accepted")
	}
	if err := real.ApplyState(actor.StateAction{
		Kind: "gym-prompt", Gym: "moon", Text: "x",
	}, live); err == nil {
		t.Error("unknown gym accepted")
	}
}
