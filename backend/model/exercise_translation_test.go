package model

import (
	"slices"
	"testing"
)

func TestLanguageCode(t *testing.T) {
	cases := map[string]string{
		"english":    "en",
		"italiano":   "it",
		"español":    "es",
		"français":   "fr",
		"deutsch":    "de",
		"português":  "pt",
		"русский":    "ru",
		"中文":         "zh",
		"日本語":        "ja",
		"한국어":        "ko",
		" Italiano ": "it",
		"it":         "it",
		"en":         "en",
		"":           "en",
		"klingon":    "en",
	}
	for language, want := range cases {
		if got := LanguageCode(language); got != want {
			t.Errorf("LanguageCode(%q) = %q, want %q", language, got, want)
		}
	}
	if len(OverlayLanguages) != 9 {
		t.Errorf("OverlayLanguages = %v, want the nine overlay languages", OverlayLanguages)
	}
	if got := (ExerciseTranslation{}).TableName(); got != "exercise_translations" {
		t.Errorf("TableName = %q", got)
	}
}

func TestExerciseLocalizedFallbackPerField(t *testing.T) {
	exercise := Exercise{
		ID:           "fake-press",
		Name:         "Fake Press",
		Instructions: []string{"brace", "press up"},
	}

	if got := exercise.Localized(nil); got.Name != "Fake Press" {
		t.Errorf("nil translation changed the exercise: %+v", got)
	}

	full := &ExerciseTranslation{
		ExerciseID:   "fake-press",
		Lang:         "it",
		Name:         "Spinta Finta",
		Instructions: []string{"stabilizza", "spingi in alto"},
	}
	got := exercise.Localized(full)
	if got.Name != "Spinta Finta" || !slices.Equal([]string(got.Instructions), []string{"stabilizza", "spingi in alto"}) {
		t.Errorf("full translation = %+v", got)
	}
	if exercise.Name != "Fake Press" {
		t.Errorf("Localized mutated the receiver: %+v", exercise)
	}

	nameOnly := &ExerciseTranslation{Lang: "it", Name: "Spinta Finta"}
	got = exercise.Localized(nameOnly)
	if got.Name != "Spinta Finta" || !slices.Equal([]string(got.Instructions), []string{"brace", "press up"}) {
		t.Errorf("name-only translation = %+v, want English instructions", got)
	}

	instructionsOnly := &ExerciseTranslation{
		Lang:         "ja",
		Instructions: []string{"構える", "押し上げる"},
	}
	got = exercise.Localized(instructionsOnly)
	if got.Name != "Fake Press" || len(got.Instructions) != 2 || got.Instructions[0] != "構える" {
		t.Errorf("instructions-only translation = %+v, want English name", got)
	}

	stepMismatch := &ExerciseTranslation{
		Lang:         "it",
		Name:         "Spinta Finta",
		Instructions: []string{"solo un passo"},
	}
	got = exercise.Localized(stepMismatch)
	if got.Name != "Spinta Finta" || !slices.Equal([]string(got.Instructions), []string{"brace", "press up"}) {
		t.Errorf("step-mismatched translation = %+v, want English instructions", got)
	}

	blank := &ExerciseTranslation{
		Lang:         "it",
		Name:         "  ",
		Instructions: []string{"stabilizza", " "},
	}
	got = exercise.Localized(blank)
	if got.Name != "Fake Press" || !slices.Equal([]string(got.Instructions), []string{"brace", "press up"}) {
		t.Errorf("blank translation = %+v, want full English fallback", got)
	}
}
