package service

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func planTestCatalog() map[string]model.Exercise {
	return map[string]model.Exercise{
		"bench-press": {
			ID: "bench-press", Name: "Bench Press", Mechanic: "compound",
			Equipment: []string{"barbell"}, PrimaryMuscles: []string{"chest"},
			Mode: "reps", Type: "free_weights", Loadable: true,
		},
		"chest-press": {
			ID: "chest-press", Name: "Chest Press", Mechanic: "compound",
			Equipment: []string{"machine"}, PrimaryMuscles: []string{"chest"},
			Mode: "reps", Type: "machines_cables", Loadable: true,
		},
		"push-up": {
			ID: "push-up", Name: "Push-Up", Mechanic: "compound",
			PrimaryMuscles: []string{"chest"}, Mode: "reps", Type: "bodyweight",
		},
		"plank": {
			ID: "plank", Name: "Plank", Mechanic: "isolation",
			PrimaryMuscles: []string{"core"}, Mode: "duration", Type: "bodyweight",
		},
	}
}

func planTestDay() model.PlanDay {
	weight := 60.0
	return model.PlanDay{
		ID:    "day-a",
		Label: "A",
		Work: []model.PlanSection{{
			ID: "section-a",
			Blocks: []model.PlanBlock{{
				ID: "block-a", Repeats: 4,
				Slots: []model.PlanSlot{{
					ID: "slot-a",
					Alternatives: []model.PlanAlternative{
						{ExerciseID: "bench-press", Reps: 8, WeightKg: &weight},
						{ExerciseID: "chest-press", Reps: 12},
					},
				}},
			}},
		}},
	}
}

func TestResolvePlanDayAlternativeFirst(t *testing.T) {
	res := resolvePlanDay(planTestDay(), planTestCatalog(),
		nil, nil, 80, 1, nil, nil)
	if len(res.routines) != 1 || len(res.routines[0].Blocks) != 1 {
		t.Fatalf("routines: %+v", res.routines)
	}
	activity := res.routines[0].Blocks[0].Activities[0]
	if activity.ExerciseID != "bench-press" || activity.Reps != 8 {
		t.Fatalf("alternative choice: %+v", activity)
	}
	if res.routines[0].Blocks[0].Repeats != 4 {
		t.Fatalf("sets changed: %+v", res.routines[0].Blocks[0])
	}
	if len(res.choices) != 1 || res.choices[0].Reason != model.PlanChoiceFirst {
		t.Fatalf("choice reason: %+v", res.choices)
	}
}

func TestResolvePlanDayReadinessScalesLoadOnly(t *testing.T) {
	full := resolvePlanDay(planTestDay(), planTestCatalog(), nil, nil, 80, 1, nil, nil)
	scaled := resolvePlanDay(planTestDay(), planTestCatalog(), nil, nil, 80, planCautiousFactor, nil, nil)
	fullBlock := full.routines[0].Blocks[0]
	scaledBlock := scaled.routines[0].Blocks[0]
	if fullBlock.Activities[0].WeightKg != 60 {
		t.Fatalf("prescribed anchor: %+v", fullBlock.Activities[0])
	}
	if scaledBlock.Activities[0].WeightKg != 54 {
		t.Fatalf("readiness load scaling: %+v", scaledBlock.Activities[0])
	}
	if scaledBlock.Repeats != fullBlock.Repeats ||
		scaledBlock.Activities[0].Reps != fullBlock.Activities[0].Reps {
		t.Fatal("readiness changed sets or reps")
	}
}

// Cycle 082: a fresh plan score scales load by 1.05 with
// sets and reps unchanged, never above a prescribed dose,
// and records the accelerated provenance.
func TestResolvePlanDayFreshAcceleration(t *testing.T) {
	anchors := []pipeline.LoadAnchor{
		{ExerciseID: "bench-press", Performed: true, LastWeight: 60, LastReps: 8},
	}
	res := resolvePlanDay(planTestDay(), planTestCatalog(),
		anchors, nil, 80, planFreshFactor, nil, nil)
	block := res.routines[0].Blocks[0]
	activity := block.Activities[0]
	// prescribed 60kg is the ceiling: the bonus cannot pass it
	if activity.WeightKg != 60 || len(res.accelerated) != 0 {
		t.Fatalf("fresh over prescribed dose: %+v accelerated %v",
			activity, res.accelerated)
	}
	if block.Repeats != 4 || activity.Reps != 8 {
		t.Fatalf("fresh changed sets or reps: %+v", block)
	}
	// without a prescribed dose the anchored load pushes
	day := planTestDay()
	day.Work[0].Blocks[0].Slots[0].Alternatives[0].WeightKg = nil
	classes := []model.LoadClass{{
		ID: "large", Mechanic: "compound",
		PrimaryMuscles: []string{"chest"},
		StepPercentMin: 5, StepPercentMax: 7.5,
		DecreasePercent: 10, BodyweightFraction: 0.35,
		PriorFraction: 0.8, RoundingKg: 0.5,
	}}
	res = resolvePlanDay(day, planTestCatalog(),
		anchors, classes, 80, planFreshFactor, nil, nil)
	activity = res.routines[0].Blocks[0].Activities[0]
	if activity.WeightKg != 63 {
		t.Fatalf("fresh anchored load = %v, want 63", activity.WeightKg)
	}
	if len(res.accelerated) != 1 ||
		res.accelerated[0].PreScalingWeightKg != 60 ||
		res.accelerated[0].ScalingReason != "readiness acceleration" {
		t.Fatalf("accelerated provenance = %+v", res.accelerated)
	}
	if res.routines[0].Blocks[0].Repeats != 4 || activity.Reps != 8 {
		t.Fatal("fresh changed sets or reps")
	}
	// the class minimum step caps below the fresh factor,
	// and rounding never crosses the cap
	classes[0].StepPercentMin = 2.5
	res = resolvePlanDay(day, planTestCatalog(),
		anchors, classes, 80, planFreshFactor, nil, nil)
	if got := res.routines[0].Blocks[0].Activities[0].WeightKg; got != 61.5 {
		t.Fatalf("class-capped fresh load = %v, want 61.5", got)
	}
	classes[0].StepPercentMin = 5
	light := []pipeline.LoadAnchor{
		{ExerciseID: "bench-press", Performed: true, LastWeight: 29, LastReps: 8},
	}
	res = resolvePlanDay(day, planTestCatalog(),
		light, classes, 80, planFreshFactor, nil, nil)
	if got := res.routines[0].Blocks[0].Activities[0].WeightKg; got != 30 {
		t.Fatalf("rounding-capped fresh load = %v, want 30", got)
	}
	// provenance step records the accelerated targets only
	if planAccelerationTrajectory(nil) != nil {
		t.Fatal("empty acceleration recorded a trajectory")
	}
	trajectory := planAccelerationTrajectory(res.accelerated)
	if trajectory == nil || len(trajectory.Steps) != 1 ||
		trajectory.Steps[0].Step != string(pipeline.StepProgramLoad) {
		t.Fatalf("acceleration trajectory = %+v", trajectory)
	}
}

func TestResolvePlanDaySafetySubstitutionAndSkip(t *testing.T) {
	day := planTestDay()
	day.Work[0].Blocks[0].Slots[0].Alternatives = day.Work[0].Blocks[0].Slots[0].Alternatives[:1]
	res := resolvePlanDay(day, planTestCatalog(), nil, nil, 80, 1,
		map[string]bool{"chest": true}, nil)
	if len(res.routines) != 0 {
		t.Fatalf("flagged slot with no unflagged similar must skip: %+v", res.routines)
	}
	if len(res.deviations) != 1 ||
		res.deviations[0].Kind != model.PlanDeviationSkip ||
		res.deviations[0].Reason != "safety" {
		t.Fatalf("skip deviation: %+v", res.deviations)
	}
}

func TestResolvePlanDayEmptyAreasAndHistoryChoice(t *testing.T) {
	day := planTestDay()
	anchors := []pipeline.LoadAnchor{
		{ExerciseID: "chest-press", Performed: true, LastWeight: 40, LastReps: 12},
	}
	res := resolvePlanDay(day, planTestCatalog(), anchors, nil, 80, 1, nil, nil)
	if len(res.routines) != 1 || res.routines[0].Type != "work" {
		t.Fatalf("empty areas must produce no routine: %+v", res.routines)
	}
	if got := res.routines[0].Blocks[0].Activities[0].ExerciseID; got != "chest-press" {
		t.Fatalf("history choice: %q", got)
	}
	if res.choices[0].Reason != model.PlanChoiceHistory {
		t.Fatalf("history reason: %+v", res.choices)
	}
}

func TestPlanReadinessFactorAndDefaultRest(t *testing.T) {
	if planReadinessFactor(nil) != 1 {
		t.Fatal("no score must not scale")
	}
	for score, want := range map[int]float64{
		90: planFreshFactor, 85: planFreshFactor, 84: 1, 70: 1,
		60: planModerateFactor, 40: planCautiousFactor,
	} {
		if got := planReadinessFactor(&score); got != want {
			t.Fatalf("score %d factor %v want %v", score, got, want)
		}
	}
	if planDefaultRest(model.PlanAlternative{Reps: 5}) != 120 ||
		planDefaultRest(model.PlanAlternative{Reps: 8}) != 90 ||
		planDefaultRest(model.PlanAlternative{Reps: 15}) != 60 ||
		planDefaultRest(model.PlanAlternative{Duration: 45}) != 60 {
		t.Fatal("default rest bands changed")
	}
}

func planTestDays() []model.PlanDay {
	dayA := planTestDay()
	dayB := model.PlanDay{
		ID: "day-b", Label: "B",
		Work: []model.PlanSection{{
			ID: "section-b",
			Blocks: []model.PlanBlock{{
				ID: "block-b", Repeats: 3,
				Slots: []model.PlanSlot{{
					ID: "slot-b",
					Alternatives: []model.PlanAlternative{
						{ExerciseID: "plank", Duration: 45},
					},
				}},
			}},
		}},
	}
	return []model.PlanDay{dayA, dayB}
}

func TestPlanCRUDAndGeneration(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "plan@example.com", "")
	otherID := seedCoverageUser(t, db, "plan2@example.com", "")

	for _, ex := range []model.Exercise{
		{
			ID: "bench-press", Name: "Bench Press", Mechanic: "compound",
			Equipment: []string{"barbell"}, PrimaryMuscles: []string{"chest"},
			Mode: "reps", Type: "free_weights", Loadable: true,
		},
		{
			ID: "chest-press", Name: "Chest Press", Mechanic: "compound",
			Equipment: []string{"machine"}, PrimaryMuscles: []string{"chest"},
			Mode: "reps", Type: "machines_cables", Loadable: true,
		},
	} {
		if err := database.Knowledge.Create(&ex).Error; err != nil {
			t.Fatalf("seed exercise: %v", err)
		}
	}
	// the muscle catalog stays empty for this fixture
	if err := database.Knowledge.Exec("DELETE FROM muscles").Error; err != nil {
		t.Fatalf("clear muscles: %v", err)
	}

	gymID := uuid.New()
	if err := db.Exec(`INSERT INTO gyms (id, user_id, name, equipment)
		VALUES (?, ?, 'Gym', '{barbell,machine}')`,
		gymID.String(), userID.String()).Error; err != nil {
		t.Fatalf("seed gym: %v", err)
	}

	plan, err := CreatePlan(userID, "Plan", planTestDays())
	if err != nil {
		t.Fatalf("CreatePlan: %v", err)
	}
	if plan.NextDayID != "day-a" {
		t.Fatalf("first next day: %q", plan.NextDayID)
	}
	if _, err := GetPlan(otherID, plan.ID); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("foreign plan: %v", err)
	}
	plans, err := GetPlans(userID)
	if err != nil || len(plans) != 1 {
		t.Fatalf("GetPlans: %d %v", len(plans), err)
	}

	training, postpone, err := GeneratePlanTraining(userID, plan.ID, "", nil, time.UTC)
	if err != nil || postpone != nil {
		t.Fatalf("GeneratePlanTraining: %v %+v", err, postpone)
	}
	if training.PlanID == nil || *training.PlanID != plan.ID ||
		training.PlanDayID != "day-a" || training.PlanSnapshot.Data() == nil {
		t.Fatalf("training plan link: %+v", training)
	}
	if training.Routines[0].Blocks[0].Activities[0].PlanSlotID != "slot-a" {
		t.Fatalf("activity slot link: %+v", training.Routines[0].Blocks[0].Activities[0])
	}

	// generation alone does not advance the pointer
	got, err := GetPlan(userID, plan.ID)
	if err != nil || got.NextDayID != "day-a" {
		t.Fatalf("pointer after generation: %q %v", got.NextDayID, err)
	}
	// completion advances it
	now := time.Now()
	if err := db.Model(&model.Training{}).Where("id = ?", training.ID).
		Update("completed_at", now).Error; err != nil {
		t.Fatalf("complete training: %v", err)
	}
	got, err = GetPlan(userID, plan.ID)
	if err != nil || got.NextDayID != "day-b" {
		t.Fatalf("pointer after completion: %q %v", got.NextDayID, err)
	}

	// edit after generation leaves the snapshot unchanged
	days := planTestDays()
	days[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Reps = 5
	if _, err := UpdatePlan(userID, plan.ID, UpdatePlanParams{Days: &days}); err != nil {
		t.Fatalf("UpdatePlan: %v", err)
	}
	var stored model.Training
	if err := db.First(&stored, "id = ?", training.ID).Error; err != nil {
		t.Fatalf("reload training: %v", err)
	}
	snap := stored.PlanSnapshot.Data()
	if snap.Work[0].Blocks[0].Slots[0].Alternatives[0].Reps != 8 {
		t.Fatalf("snapshot rewritten by edit: %+v", snap)
	}

	// archived plans refuse generation
	archived := true
	if _, err := UpdatePlan(userID, plan.ID, UpdatePlanParams{Archived: &archived}); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if _, _, err := GeneratePlanTraining(userID, plan.ID, "", nil, time.UTC); !errors.Is(err, ErrPlanArchived) {
		t.Fatalf("archived generation: %v", err)
	}
	if _, _, err := GeneratePlanTraining(userID, uuid.New(), "", nil, time.UTC); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("missing plan generation: %v", err)
	}

	// unarchive, regenerate, swap to the other alternative
	archived = false
	name := "Plan renamed"
	if _, err := UpdatePlan(userID, plan.ID,
		UpdatePlanParams{Archived: &archived, Name: &name}); err != nil {
		t.Fatalf("unarchive: %v", err)
	}
	if _, err := GetPlan(userID, uuid.New()); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("get missing: %v", err)
	}
	second, _, err := GeneratePlanTraining(userID, plan.ID, "day-a", nil, time.UTC)
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	activity := second.Routines[0].Blocks[0].Activities[0]
	deviationsBefore := len(second.PlanDeviations.Data())
	alternative, err := RandomAlternativeFor(userID, activity.ID, "")
	if err != nil {
		t.Fatalf("RandomAlternativeFor: %v", err)
	}
	if alternative.Exercise.ID == activity.ExerciseID {
		t.Fatalf("alternative kept exercise %q", alternative.Exercise.ID)
	}
	// the query writes nothing (cycle 080): the stored
	// activity and the deviation record stand, and the
	// deviation records at feedback from the performed actual
	var after model.Training
	if err := db.First(&after, "id = ?", second.ID).Error; err != nil {
		t.Fatalf("reload training: %v", err)
	}
	if len(after.PlanDeviations.Data()) != deviationsBefore {
		t.Fatalf("deviations changed by query: %+v", after.PlanDeviations.Data())
	}
	var storedActivity model.Activity
	if err := db.First(&storedActivity, "id = ?", activity.ID).Error; err != nil {
		t.Fatal(err)
	}
	if storedActivity.ExerciseID != activity.ExerciseID {
		t.Fatalf("stored exercise changed by query: %q", storedActivity.ExerciseID)
	}
	if _, err := RandomAlternativeFor(otherID, activity.ID, ""); err == nil {
		t.Fatal("partner alternative of plan activity must fail")
	}

	catalog, err := GetExercises(userID)
	if err != nil || len(catalog) == 0 {
		t.Fatalf("catalog: %d %v", len(catalog), err)
	}

	// the plan template is owner-only: no partner, copy to
	// another user, or refine; a clone carries no plan state.
	// A plan-generated training shares and claims like a
	// custom training, with plan state stripped from the
	// public view and from the claimed copy.
	if err := AddTrainingPartner(userID, second.ID.String(),
		otherID.String()); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("partner on plan training: %v", err)
	}
	link, err := ShareTraining(userID, second.ID.String())
	if err != nil {
		t.Fatalf("share plan training: %v", err)
	}
	shared, _, err := GetSharedTraining(link.Token)
	if err != nil {
		t.Fatalf("shared plan training: %v", err)
	}
	if len(shared.Routines) == 0 ||
		len(shared.Routines[0].Blocks) == 0 ||
		len(shared.Routines[0].Blocks[0].Activities) == 0 {
		t.Fatalf("shared plan training has no activities: %+v", shared)
	}
	if shared.PlanID != nil || shared.PlanDayID != "" ||
		shared.PlanSnapshot.Data() != nil ||
		len(shared.PlanDeviations.Data()) != 0 ||
		len(shared.PlanChoices.Data()) != 0 {
		t.Fatalf("shared plan training carries plan state: %+v", shared)
	}
	for _, routine := range shared.Routines {
		for _, block := range routine.Blocks {
			for _, act := range block.Activities {
				if act.PlanSlotID != "" {
					t.Fatalf("shared activity carries slot id: %+v", act)
				}
			}
		}
	}
	claimed, err := ClaimSharedTraining(otherID, link.Token)
	if err != nil {
		t.Fatalf("claim plan training: %v", err)
	}
	if claimed.UserID != otherID || claimed.PlanID != nil ||
		claimed.PlanDayID != "" ||
		claimed.PlanSnapshot.Data() != nil ||
		len(claimed.PlanDeviations.Data()) != 0 ||
		len(claimed.PlanChoices.Data()) != 0 {
		t.Fatalf("claimed plan training carries plan state: %+v", claimed)
	}
	for _, routine := range claimed.Routines {
		for _, block := range routine.Blocks {
			for _, act := range block.Activities {
				if act.PlanSlotID != "" {
					t.Fatalf("claimed activity carries slot id: %+v", act)
				}
			}
		}
	}
	if _, err := CopyTraining(userID, second.ID.String(),
		otherID.String()); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("copy plan training: %v", err)
	}
	if _, err := RefineTraining(userID, second.ID.String(),
		"more volume", nil); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("refine plan training: %v", err)
	}
	clone := second.Clone(otherID)
	if clone.PlanID != nil || clone.PlanDayID != "" ||
		clone.PlanSnapshot.Data() != nil ||
		len(clone.PlanDeviations.Data()) != 0 ||
		len(clone.PlanChoices.Data()) != 0 {
		t.Fatalf("clone carries plan state: %+v", clone)
	}
	for _, routine := range clone.Routines {
		for _, block := range routine.Blocks {
			for _, act := range block.Activities {
				if act.PlanSlotID != "" {
					t.Fatalf("clone activity carries slot id: %+v", act)
				}
			}
		}
	}

	// the session gym is training context only: absent is
	// fine, present rides the training, unknown fails cleanly
	sessionTraining, _, err := GeneratePlanTraining(
		userID, plan.ID, "day-a", &gymID, time.UTC)
	if err != nil || sessionTraining.GymID == nil ||
		*sessionTraining.GymID != gymID {
		t.Fatalf("session gym context: %+v %v", sessionTraining, err)
	}
	badGym := uuid.New()
	if _, _, err := GeneratePlanTraining(
		userID, plan.ID, "", &badGym, time.UTC,
	); !errors.Is(err, ErrGymNotFound) {
		t.Fatalf("unknown session gym: %v", err)
	}

	// the plan template shares by link and imports as an
	// independent copy; import asks nothing about gym
	if _, err := SharePlan(otherID, plan.ID); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("non-owner share plan: %v", err)
	}
	planLink, err := SharePlan(userID, plan.ID)
	if err != nil {
		t.Fatalf("share plan: %v", err)
	}
	again, err := SharePlan(userID, plan.ID)
	if err != nil || again.Token != planLink.Token {
		t.Fatalf("share plan idempotent: %+v %v", again, err)
	}
	public, publicExercises, err := GetSharedPlan(planLink.Token)
	if err != nil {
		t.Fatalf("shared plan: %v", err)
	}
	if public.Name == "" || len(public.Days.Data()) == 0 ||
		len(publicExercises) == 0 {
		t.Fatalf("shared plan view: %+v %v", public, publicExercises)
	}
	if public.ID != uuid.Nil || public.UserID != uuid.Nil ||
		public.NextDayID != "" {
		t.Fatalf("shared plan exposes owner state: %+v", public)
	}
	imported, err := ClaimSharedPlan(otherID, planLink.Token)
	if err != nil {
		t.Fatalf("import plan: %v", err)
	}
	if imported.ID == plan.ID || imported.UserID != otherID ||
		imported.Archived ||
		imported.Name != public.Name {
		t.Fatalf("imported plan: %+v", imported)
	}
	origDay := plan.Days.Data()[0]
	copyDay := imported.Days.Data()[0]
	if copyDay.ID == origDay.ID || copyDay.ID == "" ||
		copyDay.Work[0].ID == origDay.Work[0].ID ||
		copyDay.Work[0].Blocks[0].ID == origDay.Work[0].Blocks[0].ID ||
		copyDay.Work[0].Blocks[0].Slots[0].ID ==
			origDay.Work[0].Blocks[0].Slots[0].ID {
		t.Fatalf("imported plan keeps element identities: %+v", copyDay)
	}
	// edits to the original do not reach the copy
	renamed := "Renamed after import"
	if _, err := UpdatePlan(userID, plan.ID,
		UpdatePlanParams{Name: &renamed}); err != nil {
		t.Fatalf("rename original: %v", err)
	}
	storedCopy, err := GetPlan(otherID, imported.ID)
	if err != nil || storedCopy.Name == renamed {
		t.Fatalf("copy followed original edit: %+v %v", storedCopy, err)
	}
	// an archived plan still shares; the copy starts unarchived
	archived = true
	if _, err := UpdatePlan(userID, plan.ID,
		UpdatePlanParams{Archived: &archived}); err != nil {
		t.Fatalf("archive for share: %v", err)
	}
	if _, err := SharePlan(userID, plan.ID); err != nil {
		t.Fatalf("share archived plan: %v", err)
	}
}

// Cycle 083: a plan slot the declared session gym cannot
// serve stays unchanged and bubbles up as a kept deviation
// with the missing equipment and the description sentence;
// equipment present, or an empty list, bubbles nothing.
func TestResolvePlanDayKeptEquipmentDeviation(t *testing.T) {
	res := resolvePlanDay(planTestDay(), planTestCatalog(),
		nil, nil, 80, 1, nil, []string{"dumbbell"})
	activity := res.routines[0].Blocks[0].Activities[0]
	if activity.ExerciseID != "bench-press" {
		t.Fatalf("slot changed: %+v, want bench-press kept", activity)
	}
	if len(res.deviations) != 1 {
		t.Fatalf("deviations = %+v, want one kept deviation", res.deviations)
	}
	deviation := res.deviations[0]
	if deviation.Kind != model.PlanDeviationKept || deviation.Reason != "equipment" ||
		deviation.SlotID != "slot-a" || deviation.ExerciseID != "bench-press" ||
		len(deviation.MissingEquipment) != 1 || deviation.MissingEquipment[0] != "barbell" {
		t.Errorf("deviation = %+v, want kept/equipment with barbell missing", deviation)
	}
	line := planKeptEquipmentLine(res.deviations, planTestCatalog(), "italian")
	if line != "Hai chiesto esplicitamente Bench Press: resta anche se manca barbell." {
		t.Errorf("line = %q, want the kept bubble-up sentence", line)
	}
	present := resolvePlanDay(planTestDay(), planTestCatalog(),
		nil, nil, 80, 1, nil, []string{"barbell"})
	if len(present.deviations) != 0 {
		t.Errorf("deviations = %+v, want no false bubble", present.deviations)
	}
	unrestricted := resolvePlanDay(planTestDay(), planTestCatalog(),
		nil, nil, 80, 1, nil, nil)
	if len(unrestricted.deviations) != 0 {
		t.Errorf("deviations = %+v, want unrestricted silence", unrestricted.deviations)
	}
}
