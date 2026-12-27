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

func schedaTestCatalog() map[string]model.Exercise {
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

func schedaTestDay() model.SchedaDay {
	weight := 60.0
	return model.SchedaDay{
		ID:    "day-a",
		Label: "A",
		Work: []model.SchedaSection{{
			ID: "section-a",
			Blocks: []model.SchedaBlock{{
				ID: "block-a", Repeats: 4,
				Slots: []model.SchedaSlot{{
					ID: "slot-a",
					Alternatives: []model.SchedaAlternative{
						{ExerciseID: "bench-press", Reps: 8, WeightKg: &weight},
						{ExerciseID: "chest-press", Reps: 12},
					},
				}},
			}},
		}},
	}
}

func TestResolveSchedaDayAlternativeEquipment(t *testing.T) {
	res := resolveSchedaDay(schedaTestDay(),
		map[string]bool{"machine": true}, schedaTestCatalog(),
		nil, nil, 80, 1, nil)
	if len(res.routines) != 1 || len(res.routines[0].Blocks) != 1 {
		t.Fatalf("routines: %+v", res.routines)
	}
	activity := res.routines[0].Blocks[0].Activities[0]
	if activity.ExerciseID != "chest-press" || activity.Reps != 12 {
		t.Fatalf("alternative choice: %+v", activity)
	}
	if res.routines[0].Blocks[0].Repeats != 4 {
		t.Fatalf("sets changed: %+v", res.routines[0].Blocks[0])
	}
	if len(res.choices) != 1 || res.choices[0].Reason != model.SchedaChoiceEquipment {
		t.Fatalf("choice reason: %+v", res.choices)
	}
}

func TestResolveSchedaDayReadinessScalesLoadOnly(t *testing.T) {
	full := resolveSchedaDay(schedaTestDay(),
		map[string]bool{"barbell": true, "machine": true},
		schedaTestCatalog(), nil, nil, 80, 1, nil)
	scaled := resolveSchedaDay(schedaTestDay(),
		map[string]bool{"barbell": true, "machine": true},
		schedaTestCatalog(), nil, nil, 80, schedaCautiousFactor, nil)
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

func TestResolveSchedaDaySafetySubstitutionAndSkip(t *testing.T) {
	day := schedaTestDay()
	day.Work[0].Blocks[0].Slots[0].Alternatives = day.Work[0].Blocks[0].Slots[0].Alternatives[:1]
	res := resolveSchedaDay(day,
		map[string]bool{"barbell": true, "machine": true},
		schedaTestCatalog(), nil, nil, 80, 1,
		map[string]bool{"chest": true})
	if len(res.routines) != 0 {
		t.Fatalf("flagged slot with no unflagged similar must skip: %+v", res.routines)
	}
	if len(res.deviations) != 1 ||
		res.deviations[0].Kind != model.SchedaDeviationSkip ||
		res.deviations[0].Reason != "safety" {
		t.Fatalf("skip deviation: %+v", res.deviations)
	}

	res = resolveSchedaDay(day,
		map[string]bool{},
		schedaTestCatalog(), nil, nil, 80, 1, nil)
	activity := res.routines[0].Blocks[0].Activities[0]
	if activity.ExerciseID != "push-up" {
		t.Fatalf("equipment substitution: %+v", activity)
	}
	if len(res.deviations) != 1 ||
		res.deviations[0].Kind != model.SchedaDeviationSubstitute ||
		res.deviations[0].ReplacementID != "push-up" {
		t.Fatalf("substitute deviation: %+v", res.deviations)
	}
}

func TestResolveSchedaDayEmptyAreasAndHistoryChoice(t *testing.T) {
	day := schedaTestDay()
	anchors := []pipeline.LoadAnchor{
		{ExerciseID: "chest-press", Performed: true, LastWeight: 40, LastReps: 12},
	}
	res := resolveSchedaDay(day,
		map[string]bool{"barbell": true, "machine": true},
		schedaTestCatalog(), anchors, nil, 80, 1, nil)
	if len(res.routines) != 1 || res.routines[0].Type != "work" {
		t.Fatalf("empty areas must produce no routine: %+v", res.routines)
	}
	if got := res.routines[0].Blocks[0].Activities[0].ExerciseID; got != "chest-press" {
		t.Fatalf("history choice: %q", got)
	}
	if res.choices[0].Reason != model.SchedaChoiceHistory {
		t.Fatalf("history reason: %+v", res.choices)
	}
}

func TestSchedaReadinessFactorAndDefaultRest(t *testing.T) {
	if schedaReadinessFactor(nil) != 1 {
		t.Fatal("no score must not scale")
	}
	for score, want := range map[int]float64{
		90: 1, 60: schedaModerateFactor, 40: schedaCautiousFactor,
	} {
		if got := schedaReadinessFactor(&score); got != want {
			t.Fatalf("score %d factor %v want %v", score, got, want)
		}
	}
	if schedaDefaultRest(model.SchedaAlternative{Reps: 5}) != 120 ||
		schedaDefaultRest(model.SchedaAlternative{Reps: 8}) != 90 ||
		schedaDefaultRest(model.SchedaAlternative{Reps: 15}) != 60 ||
		schedaDefaultRest(model.SchedaAlternative{Duration: 45}) != 60 {
		t.Fatal("default rest bands changed")
	}
}

func schedaTestDays() []model.SchedaDay {
	dayA := schedaTestDay()
	dayB := model.SchedaDay{
		ID: "day-b", Label: "B",
		Work: []model.SchedaSection{{
			ID: "section-b",
			Blocks: []model.SchedaBlock{{
				ID: "block-b", Repeats: 3,
				Slots: []model.SchedaSlot{{
					ID: "slot-b",
					Alternatives: []model.SchedaAlternative{
						{ExerciseID: "plank", Duration: 45},
					},
				}},
			}},
		}},
	}
	return []model.SchedaDay{dayA, dayB}
}

func TestSchedaCRUDAndGeneration(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "scheda@example.com", "")
	otherID := seedCoverageUser(t, db, "scheda2@example.com", "")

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
	// no muscle catalog rows reads as calibrated
	if err := database.Knowledge.Exec("DELETE FROM muscles").Error; err != nil {
		t.Fatalf("clear muscles: %v", err)
	}

	gymID := uuid.New()
	if err := db.Exec(`INSERT INTO gyms (id, user_id, name, equipment)
		VALUES (?, ?, 'Gym', '{barbell,machine}')`,
		gymID.String(), userID.String()).Error; err != nil {
		t.Fatalf("seed gym: %v", err)
	}

	if _, err := CreateScheda(userID, "Scheda", uuid.Nil, schedaTestDays()); !errors.Is(err, ErrSchedaGymNotFound) {
		t.Fatalf("gym mandatory: %v", err)
	}
	scheda, err := CreateScheda(userID, "Scheda", gymID, schedaTestDays())
	if err != nil {
		t.Fatalf("CreateScheda: %v", err)
	}
	if scheda.NextDayID != "day-a" {
		t.Fatalf("first next day: %q", scheda.NextDayID)
	}
	if _, err := GetScheda(otherID, scheda.ID); !errors.Is(err, ErrSchedaNotFound) {
		t.Fatalf("foreign scheda: %v", err)
	}
	schede, err := GetSchede(userID)
	if err != nil || len(schede) != 1 {
		t.Fatalf("GetSchede: %d %v", len(schede), err)
	}

	training, postpone, err := GenerateSchedaTraining(userID, scheda.ID, "", time.UTC)
	if err != nil || postpone != nil {
		t.Fatalf("GenerateSchedaTraining: %v %+v", err, postpone)
	}
	if training.SchedaID == nil || *training.SchedaID != scheda.ID ||
		training.SchedaDayID != "day-a" || training.SchedaSnapshot.Data() == nil {
		t.Fatalf("training scheda link: %+v", training)
	}
	if training.Routines[0].Blocks[0].Activities[0].SchedaSlotID != "slot-a" {
		t.Fatalf("activity slot link: %+v", training.Routines[0].Blocks[0].Activities[0])
	}

	// generation alone does not advance the pointer
	got, err := GetScheda(userID, scheda.ID)
	if err != nil || got.NextDayID != "day-a" {
		t.Fatalf("pointer after generation: %q %v", got.NextDayID, err)
	}
	// completion advances it
	now := time.Now()
	if err := db.Model(&model.Training{}).Where("id = ?", training.ID).
		Update("completed_at", now).Error; err != nil {
		t.Fatalf("complete training: %v", err)
	}
	got, err = GetScheda(userID, scheda.ID)
	if err != nil || got.NextDayID != "day-b" {
		t.Fatalf("pointer after completion: %q %v", got.NextDayID, err)
	}

	// edit after generation leaves the snapshot unchanged
	days := schedaTestDays()
	days[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Reps = 5
	if _, err := UpdateScheda(userID, scheda.ID, UpdateSchedaParams{Days: &days}); err != nil {
		t.Fatalf("UpdateScheda: %v", err)
	}
	var stored model.Training
	if err := db.First(&stored, "id = ?", training.ID).Error; err != nil {
		t.Fatalf("reload training: %v", err)
	}
	snap := stored.SchedaSnapshot.Data()
	if snap.Work[0].Blocks[0].Slots[0].Alternatives[0].Reps != 8 {
		t.Fatalf("snapshot rewritten by edit: %+v", snap)
	}

	// archived schede refuse generation
	archived := true
	if _, err := UpdateScheda(userID, scheda.ID, UpdateSchedaParams{Archived: &archived}); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if _, _, err := GenerateSchedaTraining(userID, scheda.ID, "", time.UTC); !errors.Is(err, ErrSchedaArchived) {
		t.Fatalf("archived generation: %v", err)
	}
	if _, _, err := GenerateSchedaTraining(userID, uuid.New(), "", time.UTC); !errors.Is(err, ErrSchedaNotFound) {
		t.Fatalf("missing scheda generation: %v", err)
	}

	// unarchive, regenerate, swap to the other alternative
	archived = false
	name := "Scheda renamed"
	if _, err := UpdateScheda(userID, scheda.ID,
		UpdateSchedaParams{Archived: &archived, Name: &name}); err != nil {
		t.Fatalf("unarchive: %v", err)
	}
	badGym := uuid.New()
	if _, err := UpdateScheda(userID, scheda.ID,
		UpdateSchedaParams{GymID: &badGym}); !errors.Is(err, ErrSchedaGymNotFound) {
		t.Fatalf("update bad gym: %v", err)
	}
	if _, err := GetScheda(userID, uuid.New()); !errors.Is(err, ErrSchedaNotFound) {
		t.Fatalf("get missing: %v", err)
	}
	second, _, err := GenerateSchedaTraining(userID, scheda.ID, "day-a", time.UTC)
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	activity := second.Routines[0].Blocks[0].Activities[0]
	swapped, err := ShuffleActivity(userID, activity.ID)
	if err != nil {
		t.Fatalf("ShuffleActivity: %v", err)
	}
	if swapped.ExerciseID == activity.ExerciseID {
		t.Fatalf("swap kept exercise %q", swapped.ExerciseID)
	}
	var after model.Training
	if err := db.First(&after, "id = ?", second.ID).Error; err != nil {
		t.Fatalf("reload swapped training: %v", err)
	}
	found := false
	for _, deviation := range after.SchedaDeviations.Data() {
		if deviation.Kind == model.SchedaDeviationSwap {
			found = true
		}
	}
	if !found {
		t.Fatalf("swap deviation missing: %+v", after.SchedaDeviations.Data())
	}
	if _, err := ShuffleActivity(otherID, activity.ID); err == nil {
		t.Fatal("partner shuffle of scheda activity must fail")
	}

	catalog, err := GetExerciseCatalog(userID)
	if err != nil || len(catalog) == 0 {
		t.Fatalf("catalog: %d %v", len(catalog), err)
	}

	// scheda state is owner-only: no partner, share, copy to
	// another user, or refine; a clone carries no scheda state
	if err := AddTrainingPartner(userID, second.ID.String(),
		otherID.String()); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("partner on scheda training: %v", err)
	}
	if _, err := ShareTraining(userID, second.ID.String()); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("share scheda training: %v", err)
	}
	if _, err := CopyTraining(userID, second.ID.String(),
		otherID.String()); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("copy scheda training: %v", err)
	}
	if _, err := RefineTraining(userID, second.ID.String(),
		"more volume", nil); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("refine scheda training: %v", err)
	}
	clone := second.Clone(otherID)
	if clone.SchedaID != nil || clone.SchedaDayID != "" ||
		clone.SchedaSnapshot.Data() != nil ||
		len(clone.SchedaDeviations.Data()) != 0 ||
		len(clone.SchedaChoices.Data()) != 0 {
		t.Fatalf("clone carries scheda state: %+v", clone)
	}
	for _, routine := range clone.Routines {
		for _, block := range routine.Blocks {
			for _, act := range block.Activities {
				if act.SchedaSlotID != "" {
					t.Fatalf("clone activity carries slot id: %+v", act)
				}
			}
		}
	}
}
