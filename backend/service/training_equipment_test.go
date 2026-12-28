package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// setupKnowledgeDB opens an in-memory DB with a minimal exercises table and
// wires it into database.Knowledge, restoring the previous value on cleanup.
func setupKnowledgeDB(t *testing.T, exercises []model.Exercise) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&model.Exercise{}); err != nil {
		t.Fatalf("migrate exercises: %v", err)
	}
	for _, ex := range exercises {
		if err := db.Create(&ex).Error; err != nil {
			t.Fatalf("seed exercise %s: %v", ex.ID, err)
		}
	}
	restore := database.Knowledge
	database.Knowledge = db
	t.Cleanup(func() {
		database.Knowledge = restore
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

func trainingWithExercises(ids ...string) *model.Training {
	training := &model.Training{}
	var routine model.Routine
	var block model.Block
	for _, id := range ids {
		block.Activities = append(block.Activities, model.Activity{ExerciseID: id})
	}
	routine.Blocks = append(routine.Blocks, block)
	training.Routines = append(training.Routines, routine)
	return training
}

func TestMergeSelectedExerciseEquipment(t *testing.T) {
	setupKnowledgeDB(t, []model.Exercise{
		{ID: "chest-dip", Name: "Chest Dip", Equipment: []string{"dip station"}},
		{ID: "trx-squat", Name: "TRX Squat", Equipment: []string{"trx"}},
		{ID: "air-squat", Name: "Air Squat"},
	})

	t.Run("merges undeclared gear", func(t *testing.T) {
		got := mergeSelectedExerciseEquipment(
			trainingWithExercises("chest-dip", "trx-squat"),
			[]string{"pull-up bar", "dip station"},
		)
		want := []string{"pull-up bar", "dip station", "trx"}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	})

	t.Run("no-op when everything declared", func(t *testing.T) {
		got := mergeSelectedExerciseEquipment(
			trainingWithExercises("air-squat"),
			[]string{"pull-up bar"},
		)
		if len(got) != 1 || got[0] != "pull-up bar" {
			t.Fatalf("got %v, want [pull-up bar]", got)
		}
	})

	t.Run("dedups repeated exercises", func(t *testing.T) {
		got := mergeSelectedExerciseEquipment(
			trainingWithExercises("trx-squat", "trx-squat"),
			nil,
		)
		if len(got) != 1 || got[0] != "trx" {
			t.Fatalf("got %v, want [trx]", got)
		}
	})
}

func TestUsedActivityModifiers(t *testing.T) {
	training := trainingWithExercises("push-up", "pull-up", "air-squat")
	training.Routines[0].Blocks[0].Activities[0].Modifiers = []string{"push up bars"}
	training.Routines[0].Blocks[0].Activities[1].Modifiers = []string{"weighted vest", "push up bars"}

	got := usedActivityModifiers(training)
	want := []string{"push up bars", "weighted vest"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	// the persisted equipment of a session is its exercises' gear plus
	// the modifiers it applies: a gym's inventory must not leak in.
	setupKnowledgeDB(t, []model.Exercise{
		{ID: "pull-up", Name: "Pull-Up", Equipment: []string{"pull-up bar"}},
		{ID: "push-up", Name: "Push-Up"},
		{ID: "air-squat", Name: "Air Squat"},
	})
	equipment := mergeSelectedExerciseEquipment(training, usedActivityModifiers(training))
	for _, id := range equipment {
		if id == "barbell" || id == "rings" {
			t.Fatalf("equipment %v carries gym inventory the session never uses", equipment)
		}
	}
	found := map[string]bool{}
	for _, id := range equipment {
		found[id] = true
	}
	for _, want := range []string{"pull-up bar", "push up bars", "weighted vest"} {
		if !found[want] {
			t.Fatalf("equipment %v misses %q the session uses", equipment, want)
		}
	}
}

// TestServedMusclesEqualsExerciseUnion pins cycle 041 label
// truth: the impacted-muscle labels are exactly the union of
// the served work exercises' catalogued muscles, third muscle
// included, with no intent leaking in and warmup work excluded.
func TestServedMusclesEqualsExerciseUnion(t *testing.T) {
	training := &model.Training{Routines: []model.Routine{
		{Type: "warmup", Blocks: []model.Block{
			{Activities: []model.Activity{{ExerciseID: "warmup-move"}}},
		}},
		{Type: "work", Blocks: []model.Block{
			{Activities: []model.Activity{
				{ExerciseID: "hinge-move"},
				{ExerciseID: "press-move"},
				{ExerciseID: "hinge-move"},
			}},
		}},
	}}
	exerciseMuscles := map[string][]string{
		"warmup-move": {"core"},
		"hinge-move":  {"glutes", "back", "legs"},
		"press-move":  {"chest", "shoulders"},
	}
	got := servedMuscles(training, exerciseMuscles)
	want := []string{"back", "chest", "glutes", "legs", "shoulders"}
	if len(got) != len(want) {
		t.Fatalf("servedMuscles = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("servedMuscles = %v, want %v", got, want)
		}
	}
}
