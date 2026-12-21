package service

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

func useTranslationKnowledge(t *testing.T, migrate bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if migrate {
		if err := db.AutoMigrate(&model.ExerciseTranslation{}); err != nil {
			t.Fatalf("migrate translations: %v", err)
		}
	}
	saved := database.Knowledge
	database.Knowledge = db
	t.Cleanup(func() {
		database.Knowledge = saved
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// TestExerciseLocalizerSnapshot proves the snapshot border: the
// profile language localizes name and instructions, a partial
// overlay falls back per field, and the Detail JSON shape the app
// parses is unchanged.
func TestExerciseLocalizerSnapshot(t *testing.T) {
	db := useTranslationKnowledge(t, true)
	rows := []model.ExerciseTranslation{
		{
			ExerciseID:   "fake-press",
			Lang:         "it",
			Name:         "Spinta Finta",
			Instructions: []string{"stabilizza", "spingi in alto"},
		},
		{
			ExerciseID: "fake-press",
			Lang:       "ja",
			Name:       "偽プレス",
		},
	}
	for i := range rows {
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatalf("seed translation: %v", err)
		}
	}
	exercise := model.Exercise{
		ID:           "fake-press",
		Name:         "Fake Press",
		Instructions: []string{"brace", "press up"},
	}

	italian := newExerciseLocalizer("italiano", []string{"fake-press"}).localize(exercise)
	if italian.Name != "Spinta Finta" ||
		!slices.Equal([]string(italian.Instructions), []string{"stabilizza", "spingi in alto"}) {
		t.Errorf("italian snapshot = %+v", italian)
	}
	detail, err := json.Marshal(italian)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(detail, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["id"] != "fake-press" || parsed["name"] != "Spinta Finta" {
		t.Errorf("detail shape changed: %s", detail)
	}

	japanese := newExerciseLocalizer("日本語", []string{"fake-press"}).localize(exercise)
	if japanese.Name != "偽プレス" ||
		!slices.Equal([]string(japanese.Instructions), []string{"brace", "press up"}) {
		t.Errorf("japanese snapshot = %+v, want English instructions fallback", japanese)
	}

	missing := newExerciseLocalizer("italiano", []string{"absent"}).localize(
		model.Exercise{ID: "absent", Name: "Absent", Instructions: []string{"step"}})
	if missing.Name != "Absent" {
		t.Errorf("missing overlay snapshot = %+v, want English", missing)
	}

	english := newExerciseLocalizer("english", []string{"fake-press"}).localize(exercise)
	if english.Name != "Fake Press" {
		t.Errorf("english snapshot = %+v", english)
	}
	if exercise.Name != "Fake Press" {
		t.Errorf("localize mutated the pool exercise: %+v", exercise)
	}
}

// A knowledge image without the translations table (or any read
// failure) must not fail snapshot creation: English serves.
func TestExerciseLocalizerUnreadableFallsBack(t *testing.T) {
	useTranslationKnowledge(t, false)
	exercise := model.Exercise{ID: "fake-press", Name: "Fake Press"}
	got := newExerciseLocalizer("italiano", []string{"fake-press"}).localize(exercise)
	if got.Name != "Fake Press" {
		t.Errorf("unreadable translations snapshot = %+v, want English", got)
	}
	var nilLocalizer *exerciseLocalizer
	if got := nilLocalizer.localize(exercise); got.Name != "Fake Press" {
		t.Errorf("nil localizer = %+v", got)
	}
}
