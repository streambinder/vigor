package vigor

import (
	"testing"
	"time"

	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Cycle 089: the fake mirrors every variant outcome.
func TestFakeVariants(t *testing.T) {
	profile, _ := profiles.ByID("woman-returning")
	fake := NewFake()
	start := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	if err := fake.Setup(profile, start); err != nil {
		t.Fatal(err)
	}
	served, err := fake.Generate(engine.GenerateRequest{
		DurationMin: 40, Equipment: profiles.Bundles["home-dumbbells-bands"],
		Goals: []string{"endurance"}, WithPartner: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(served.Training.Goals) != 1 || !served.PartnerPresent {
		t.Errorf("fake goals/partner: %+v", served.Training.Goals)
	}
	for _, kind := range []string{
		"flow", "progress-read", "plan-create", "plan-edit",
		"plan-archive", "plan-restore", "partner-add",
	} {
		result, err := fake.Variant(engine.VariantRequest{
			Kind: kind, TrainingID: served.TrainingID, Profile: profile,
		})
		if err != nil {
			t.Errorf("fake %s: %v", kind, err)
		}
		_ = result
	}
	if _, err := fake.Variant(engine.VariantRequest{
		Kind: "plan-create", Profile: profile,
	}); err == nil {
		t.Error("fake second plan-create accepted")
	}
	refined, err := fake.Variant(engine.VariantRequest{
		Kind: "refine", TrainingID: served.TrainingID, Text: "easier",
	})
	if err != nil || refined.Served == nil ||
		refined.Served.TrainingID == served.TrainingID {
		t.Fatalf("fake refine %+v err %v", refined, err)
	}
	clone, err := fake.Variant(engine.VariantRequest{
		Kind: "copy-training", TrainingID: served.TrainingID,
	})
	if err != nil || clone.Served == nil {
		t.Fatalf("fake copy %+v err %v", clone, err)
	}
	alternative, err := fake.Variant(engine.VariantRequest{
		Kind: "alternative-random", ExerciseID: "not-a-favorite",
	})
	if err != nil || alternative.ExerciseID == "" {
		t.Fatalf("fake alternative %+v err %v", alternative, err)
	}
	if _, err := fake.Variant(engine.VariantRequest{
		Kind: "delete-training", TrainingID: clone.TrainingID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fake.Variant(engine.VariantRequest{
		Kind: "delete-training", TrainingID: clone.TrainingID,
	}); err == nil {
		t.Error("fake second delete accepted")
	}
	if _, err := fake.Variant(engine.VariantRequest{
		Kind: "teleport",
	}); err == nil {
		t.Error("fake unknown variant accepted")
	}
	plan, err := fake.Generate(engine.GenerateRequest{
		DurationMin: 40, UsePlan: true, PlanDayChoice: true,
		Equipment: profiles.Bundles["home-dumbbells-bands"],
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Training.PlanID == nil || plan.PlanDayID == plan.PlanNextDayID {
		t.Errorf("fake plan day choice %+v", plan)
	}
	if plan.Training.PlanSnapshot.Data() == nil {
		t.Error("fake plan snapshot missing")
	}
}

// Cycle 089: real variant paths on sqlite: partner add,
// copy, delete, plan edit/archive/restore, progress read,
// plan day choice, edit-override actuals persistence.
func TestRealVariantsOnSQLite(t *testing.T) {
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
	if real.partnerID.String() == "00000000-0000-0000-0000-000000000000" {
		t.Fatal("social seed partner missing")
	}
	served, err := real.Generate(engine.GenerateRequest{
		Date: start, GymBundle: "full-gym",
		Equipment:   profiles.Bundles["full-gym"],
		DurationMin: 50, UsePlan: true, PlanDayChoice: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if served.PlanDayID == "" || served.PlanDayID == served.PlanNextDayID {
		t.Errorf("plan day choice day=%s next=%s",
			served.PlanDayID, served.PlanNextDayID)
	}
	// A travel bundle with no seeded gym still generates
	// the plan session, with no session gym context.
	if _, err := real.Generate(engine.GenerateRequest{
		Date: start, GymBundle: "hotel",
		Equipment:   profiles.Bundles["hotel"],
		DurationMin: 50, UsePlan: true,
	}); err != nil {
		t.Fatalf("plan generate without seeded gym: %v", err)
	}
	// Partner add is a custom-training surface: the backend
	// rejects it on a plan training, and the engine
	// generates custom for that session.
	if _, err := real.Variant(engine.VariantRequest{
		Kind: "partner-add", TrainingID: served.TrainingID,
	}); err == nil {
		t.Fatal("partner-add on plan training accepted")
	}
	clone, err := real.Variant(engine.VariantRequest{
		Kind: "copy-training", TrainingID: served.TrainingID,
	})
	if err != nil || clone.Served == nil || len(clone.Served.Activities) == 0 {
		t.Fatalf("copy %+v err %v", clone, err)
	}
	if _, err := real.Variant(engine.VariantRequest{
		Kind: "delete-training", TrainingID: clone.TrainingID,
	}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"plan-edit", "plan-archive", "plan-restore"} {
		if _, err := real.Variant(engine.VariantRequest{
			Kind: kind, Text: "Lifecycle plan (edited)", Profile: profile,
		}); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
	progress, err := real.Variant(engine.VariantRequest{Kind: "progress-read"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := progress.Metrics["pending_feedback_count"]; !ok {
		t.Errorf("progress metrics %v", progress.Metrics)
	}
	// Edit-override actuals: swapped exercise, rest and
	// skipped persist through completion.
	work := served.Activities[0]
	for _, act := range served.Activities {
		if act.Phase == "work" {
			work = act
			break
		}
	}
	reps, rest := 8, 45
	swap := profile.FavoriteExercises[0]
	if swap == work.ExerciseID && len(profile.FavoriteExercises) > 1 {
		swap = profile.FavoriteExercises[1]
	}
	exec := athlete.Execution{
		Actuals: map[string]athlete.Actual{
			work.ID: {ExerciseID: swap, Reps: &reps, RestSec: &rest},
		},
		Quality: true, CompletedInMin: 48,
	}
	for _, act := range served.Activities {
		if act.Phase == "work" && act.ID != work.ID {
			exec.Actuals[act.ID] = athlete.Actual{Skipped: true}
			break
		}
	}
	if err := real.Complete(served, exec, "", true); err != nil {
		t.Fatal(err)
	}
	var feedback model.TrainingFeedback
	if err := database.DB.First(&feedback).Error; err != nil {
		t.Fatal(err)
	}
	actuals := feedback.Actuals()
	got, ok := actuals[work.ID]
	if !ok || got.ExerciseID != swap || got.Rest == nil || *got.Rest != rest {
		t.Errorf("persisted override actuals %v", actuals)
	}
	if _, err := real.Variant(engine.VariantRequest{Kind: "teleport"}); err == nil {
		t.Error("unknown variant accepted")
	}
}

// Cycle 089: plan fixture slot modifiers come from the
// knowledge modifier vocabulary by pattern match.
func TestPlanFixtureSlotModifiers(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	modifiers := []model.Modifier{
		{ID: "weight", Patterns: []string{".*"}},
		{
			ID: "weighted vest", Patterns: []string{".*"},
			Antipatterns: []string{"^barbell"},
		},
	}
	days := planDays(profile, planCatalogFixture(profile), modifiers)
	if count := planSlotModifierCount(days); count == 0 {
		t.Error("plan fixture carries no slot modifiers")
	}
	for _, day := range days {
		for _, section := range day.Work {
			for _, block := range section.Blocks {
				for _, slot := range block.Slots {
					for _, alt := range slot.Alternatives {
						for _, modifier := range alt.Modifiers {
							if modifier == "weight" {
								t.Error("weight modifier prescribed in plan")
							}
						}
					}
				}
			}
		}
	}
}

// Cycle 089: real dispatch error paths, plan create after
// the seed plan, flow list helper, deviation actual folds.
func TestRealVariantErrorPaths(t *testing.T) {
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
	for _, req := range []engine.VariantRequest{
		{Kind: "refine", TrainingID: "missing", Text: "easier"},
		{Kind: "copy-training", TrainingID: "missing"},
		{Kind: "alternative-random", ActivityID: "missing"},
		{Kind: "partner-add", TrainingID: "missing"},
		{Kind: "delete-training", TrainingID: "missing"},
		{Kind: "plan-create", Profile: profile},
	} {
		if _, err := real.Variant(req); err == nil {
			t.Errorf("%s on missing target accepted", req.Kind)
		}
	}
	real.planID = [16]byte{}
	created, err := real.Variant(engine.VariantRequest{
		Kind: "plan-create", Text: "Lifecycle plan", Profile: profile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Metrics["plan_days"] != 3 {
		t.Errorf("created plan metrics %v", created.Metrics)
	}
	if flowListed(nil, real.planID) {
		t.Error("flowListed on empty list")
	}
	if !flowListed([]model.FlowSession{{ID: real.planID}}, real.planID) {
		t.Error("flowListed missed the session")
	}
	act := athlete.Activity{
		ExerciseID: "push-up", Reps: 10, DurationSec: 0,
		WeightKG: 20, RestAfterSec: 60,
	}
	if _, ok := deviationActual(act, athlete.Actual{}); ok {
		t.Error("untouched actual recorded")
	}
	reps := 10
	swap, ok := deviationActual(act, athlete.Actual{
		ExerciseID: "goblet-squat", Reps: &reps,
	})
	if !ok || swap.ExerciseID != "goblet-squat" || swap.Reps == nil {
		t.Errorf("swap actual %+v ok=%v", swap, ok)
	}
	swap, ok = deviationActual(act, athlete.Actual{ExerciseID: "goblet-squat"})
	if !ok || swap.Reps == nil || *swap.Reps != 10 {
		t.Errorf("swap dose fill %+v ok=%v", swap, ok)
	}
	rest := 90
	weight := 22.5
	folded, ok := deviationActual(act, athlete.Actual{
		RestSec: &rest, WeightKG: &weight,
	})
	if !ok || folded.Rest == nil || folded.WeightKg == nil {
		t.Errorf("rest/weight actual %+v ok=%v", folded, ok)
	}
	if _, ok := deviationActual(act, athlete.Actual{Skipped: true}); !ok {
		t.Error("skipped actual dropped")
	}
}

// Cycle 089: the flow sequence order on sqlite, with the
// generate step inserting the session a model would serve.
func TestFlowSequenceOnSQLite(t *testing.T) {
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
	generate := func() (*model.FlowSession, error) {
		session := &model.FlowSession{
			Name: "flow", Description: "gentle", Duration: 900,
			UserID: real.userID,
		}
		if err := session.SetPoses([]model.FlowPose{
			{ExerciseID: "cat-cow", Name: "Cat cow", Duration: 45, Rest: 10},
		}); err != nil {
			return nil, err
		}
		if err := database.DB.Create(session).Error; err != nil {
			return nil, err
		}
		return session, nil
	}
	result, err := real.flowSequence(15, generate)
	if err != nil {
		t.Fatal(err)
	}
	if result.Metrics["flow_completed"] != 1 ||
		result.Metrics["flow_deleted"] != 1 ||
		result.Metrics["flow_pose_count"] != 1 ||
		result.Metrics["flow_duration_min"] != 15 {
		t.Errorf("flow metrics %v", result.Metrics)
	}
	if _, err := real.flowSequence(15, func() (*model.FlowSession, error) {
		return nil, errFlowStub
	}); err == nil {
		t.Error("flow generate failure accepted")
	}
}

var errFlowStub = errorString("flow stub failure")

// Cycle 089: partner-add success on a custom training,
// random alternative inside a plan slot, flow dispatch
// failure without a provider, modifier vocabulary load.
func TestRealVariantSuccessPaths(t *testing.T) {
	setupSQLite(t)
	profile, _ := profiles.ByID("plan-user")
	start := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	real := NewReal()
	real.fake = clock.NewFake(start)
	restore := clock.Install(real.fake.Now)
	defer restore()
	loc, _ := time.LoadLocation(profile.Timezone)
	real.loc = loc
	for _, id := range []string{"alt-row", "alt-press", "alt-pull"} {
		if err := database.Knowledge.Create(&model.Exercise{
			ID: id, Name: id, Type: "free_weights", Mechanic: "compound",
			Mode: "reps", Difficulty: 50, Equipment: []string{"dumbbell"},
			Muscles: []string{"back"}, PrimaryMuscles: []string{"back"},
			MovementPattern: []string{"Pull"},
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := real.seed(profile, start); err != nil {
		t.Fatal(err)
	}
	custom := model.Training{
		Name: "custom", Description: "custom", Methodology: "strength",
		UserID: real.userID,
	}
	if err := database.DB.Create(&custom).Error; err != nil {
		t.Fatal(err)
	}
	added, err := real.Variant(engine.VariantRequest{
		Kind: "partner-add", TrainingID: custom.ID.String(),
	})
	if err != nil || added.Metrics["partner_count"] != 1 {
		t.Fatalf("partner-add %+v err %v", added, err)
	}
	if _, err := real.Variant(engine.VariantRequest{
		Kind: "partner-add", TrainingID: custom.ID.String(),
	}); err == nil {
		t.Error("duplicate partner-add accepted")
	}
	served, err := real.Generate(engine.GenerateRequest{
		Date: start, GymBundle: "full-gym",
		Equipment:   profiles.Bundles["full-gym"],
		DurationMin: 50, UsePlan: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	alternativeOK := false
	for _, act := range served.Activities {
		if act.Phase != "work" {
			continue
		}
		alternative, err := real.Variant(engine.VariantRequest{
			Kind: "alternative-random", TrainingID: served.TrainingID,
			ActivityID: act.ID, ExerciseID: act.ExerciseID,
		})
		if err == nil && alternative.ExerciseID != "" &&
			alternative.ExerciseID != act.ExerciseID {
			alternativeOK = true
			break
		}
	}
	if !alternativeOK {
		t.Error("no plan-slot random alternative served")
	}
	if _, err := real.Variant(engine.VariantRequest{
		Kind: "flow", DurationMin: 15, Text: "gentle flow",
	}); err == nil {
		t.Error("flow without a provider accepted")
	}
	if err := database.Knowledge.Create(&model.Modifier{
		ID: "weighted vest", Patterns: []string{".*"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if got := real.modifiers(); len(got) != 1 || got[0].ID != "weighted vest" {
		t.Errorf("modifiers load %v", got)
	}
	knowledge := database.Knowledge
	database.Knowledge = nil
	if got := real.modifiers(); got != nil {
		t.Errorf("modifiers without knowledge %v", got)
	}
	database.Knowledge = knowledge
	real.planID = [16]byte{}
	if _, err := real.Variant(engine.VariantRequest{
		Kind: "plan-archive",
	}); err == nil {
		t.Error("archive without plan accepted")
	}
	if _, err := real.Variant(engine.VariantRequest{
		Kind: "plan-edit", Profile: profile,
	}); err == nil {
		t.Error("edit without plan accepted")
	}
}

// Cycle 089: flow sequence failure branches.
func TestFlowSequenceFailures(t *testing.T) {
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
	ghost := &model.FlowSession{
		Name: "ghost", Description: "ghost", Duration: 15,
		UserID: real.userID,
	}
	ghost.ID = real.planID
	if _, err := real.flowSequence(15, func() (*model.FlowSession, error) {
		return ghost, nil
	}); err == nil {
		t.Error("unlisted flow session accepted")
	}
	calls := 0
	generate := func() (*model.FlowSession, error) {
		calls++
		if calls > 1 {
			return nil, errFlowStub
		}
		session := &model.FlowSession{
			Name: "flow", Description: "gentle", Duration: 900,
			UserID: real.userID,
		}
		if err := database.DB.Create(session).Error; err != nil {
			return nil, err
		}
		return session, nil
	}
	if _, err := real.flowSequence(15, generate); err == nil {
		t.Error("second flow generation failure accepted")
	}
}

// Cycle 089: fake variant error branches.
func TestFakeVariantErrorsAndCustomAlternative(t *testing.T) {
	profile, _ := profiles.ByID("woman-returning")
	fake := NewFake()
	start := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	if err := fake.Setup(profile, start); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{
		"plan-edit", "plan-archive", "plan-restore",
		"refine", "copy-training", "partner-add", "delete-training",
	} {
		if _, err := fake.Variant(engine.VariantRequest{
			Kind: kind, TrainingID: "missing", Profile: profile,
		}); err == nil {
			t.Errorf("fake %s without target accepted", kind)
		}
	}
	flow, err := fake.Variant(engine.VariantRequest{Kind: "flow"})
	if err != nil || flow.Metrics["flow_duration_min"] != 15 {
		t.Errorf("fake flow default %+v err %v", flow, err)
	}
	empty := profile
	empty.FavoriteExercises = nil
	fake.profile = empty
	if _, err := fake.Variant(engine.VariantRequest{
		Kind: "alternative-random", ExerciseID: "push-up",
	}); err == nil {
		t.Error("fake alternative without candidates accepted")
	}
}
