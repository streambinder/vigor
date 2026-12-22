package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Cycle 029 coverage: every fail-closed branch of the equipment
// catalog validation rejects its fixture, and the merge bootstrap,
// residue prune and count verification run against the fake wire
// server.
func TestValidateEquipmentCatalogRejections(t *testing.T) {
	names := `"names": {"en": "Fake", "it": "Finto", "es": "Inventado",
		"fr": "Factice", "de": "Falsch", "pt": "Inventado",
		"ru": "Фальш", "zh": "假", "ja": "偽", "ko": "가짜"}`
	generic := `{"id": "generic", ` + names + `, "aliases": []}`
	cases := []struct {
		name      string
		equipment string
		merges    string
		want      string
	}{
		{"empty id", `[{"id": "", ` + names + `}]`, `[]`, "empty id"},
		{"repeated id", `[` + generic + `,` + generic + `]`, `[]`, "repeated"},
		{
			"missing name", `[{"id": "generic", "names": {"en": "Fake"}}]`,
			`[]`, "carries no it name",
		},
		{"parent missing", `[` + generic + `,
			{"id": "child", ` + names + `, "parent": "ghost",
			 "dedicated": true}]`, `[]`, "not in vocabulary"},
		{"own parent", `[{"id": "generic", ` + names + `,
			"parent": "generic"}]`, `[]`, "its own parent"},
		{"dedicated parent", `[
			{"id": "parent", ` + names + `, "dedicated": true},
			{"id": "child", ` + names + `, "parent": "parent",
			 "dedicated": true}]`, `[]`, "want generic"},
		{"two levels", `[` + generic + `,
			{"id": "mid", ` + names + `, "parent": "generic"},
			{"id": "child", ` + names + `, "parent": "mid",
			 "dedicated": true}]`, `[]`, "want one level"},
		{"dedicated serves none", `[` + generic + `,
			{"id": "child", ` + names + `, "parent": "generic",
			 "dedicated": true}]`, `[]`, "serves no exercise"},
		{
			"merge empty", `[` + generic + `]`,
			`[{"removed": "", "survivor": "fake-press", "forms": {}}]`,
			"empty removed or survivor",
		},
		{
			"merge repeated", `[` + generic + `]`,
			`[{"removed": "old", "survivor": "fake-press", "forms": {}},
			  {"removed": "old", "survivor": "fake-press", "forms": {}}]`,
			"repeated",
		},
		{
			"removed present", `[` + generic + `]`,
			`[{"removed": "fake-press", "survivor": "fake-press",
			   "forms": {}}]`, "still in the catalog",
		},
		{
			"survivor missing", `[` + generic + `]`,
			`[{"removed": "old", "survivor": "ghost", "forms": {}}]`,
			"not in the catalog",
		},
		{
			"form lost", `[` + generic + `]`,
			`[{"removed": "old", "survivor": "fake-press",
			   "forms": {"en": ["Lost Form"]}}]`, "loses the en form",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chdirFeatures(t, map[string]string{
				"equipment.json":               tc.equipment,
				"exercise-merges.json":         tc.merges,
				"exercises/fake-press/en.json": fakeExerciseJSON,
			})
			err := validateEquipmentCatalog()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("validateEquipmentCatalog = %v, want %q", err, tc.want)
			}
		})
	}

	// Out-of-vocabulary equipment reference on the exercise.
	chdirFeatures(t, map[string]string{
		"equipment.json":       `[` + generic + `]`,
		"exercise-merges.json": `[]`,
		"exercises/fake-press/en.json": strings.Replace(
			fakeExerciseJSON, `"equipment": []`,
			`"equipment": ["ghost"]`, 1),
	})
	if err := validateEquipmentCatalog(); err == nil ||
		!strings.Contains(err.Error(), "outside the vocabulary") {
		t.Errorf("out-of-vocabulary = %v", err)
	}

	// Dedicated entry serving exercises with no common pattern or
	// primary muscle.
	other := strings.NewReplacer(
		`"id": "fake-press"`, `"id": "fake-row"`,
		`"equipment": []`, `"equipment": ["child"]`,
		`"muscles": ["chest"]`, `"muscles": ["back"]`,
		`"movementPattern": ["Push"]`, `"movementPattern": ["Pull"]`,
		`"primaryMuscles": ["chest"]`, `"primaryMuscles": ["back"]`,
	).Replace(fakeExerciseJSON)
	press := strings.Replace(fakeExerciseJSON,
		`"equipment": []`, `"equipment": ["child"]`, 1)
	chdirFeatures(t, map[string]string{
		"equipment.json": `[` + generic + `,
			{"id": "child", ` + names + `, "parent": "generic",
			 "dedicated": true}]`,
		"exercise-merges.json":         `[]`,
		"exercises/fake-press/en.json": press,
		"exercises/fake-row/en.json":   other,
	})
	if err := validateEquipmentCatalog(); err == nil ||
		!strings.Contains(err.Error(), "no common pattern") {
		t.Errorf("dedicated cross-check = %v", err)
	}
}

func TestEquipmentCatalogLoadErrors(t *testing.T) {
	chdirFeatures(t, map[string]string{})
	if _, err := loadEquipmentVocabulary(); err == nil {
		t.Error("loadEquipmentVocabulary without file succeeded")
	}
	if _, err := loadExerciseMerges(); err == nil {
		t.Error("loadExerciseMerges without file succeeded")
	}
	if err := validateEquipmentCatalog(); err == nil {
		t.Error("validateEquipmentCatalog without files succeeded")
	}
	chdirFeatures(t, map[string]string{
		"equipment.json":       `{bad`,
		"exercise-merges.json": `{bad`,
	})
	if _, err := loadEquipmentVocabulary(); err == nil {
		t.Error("loadEquipmentVocabulary malformed succeeded")
	}
	if _, err := loadExerciseMerges(); err == nil {
		t.Error("loadExerciseMerges malformed succeeded")
	}
	chdirFeatures(t, map[string]string{"equipment.json": `[]`})
	if _, err := loadEquipmentVocabulary(); err == nil ||
		!strings.Contains(err.Error(), "empty") {
		t.Errorf("empty vocabulary = %v", err)
	}
}

func TestMergeBootstrapPruneAndCounts(t *testing.T) {
	db, server := openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{
		"equipment.json":               fakeEquipmentJSON,
		"exercise-merges.json":         `[]`,
		"exercises/fake-press/en.json": fakeExerciseJSON,
	})
	if err := bootstrapExerciseMerges(db); err != nil {
		t.Errorf("bootstrapExerciseMerges empty: %v", err)
	}
	if err := pruneCatalogResidue(db); err != nil {
		t.Errorf("pruneCatalogResidue: %v", err)
	}
	// The fake wire server stores nothing: counts read back zero
	// against a non-empty catalog and verification fails closed.
	if err := verifyBootstrapCounts(db); err == nil {
		t.Error("verifyBootstrapCounts on empty store succeeded")
	}
	_ = server

	// A non-empty merge map inserts its rows.
	dir := chdirFeatures(t, map[string]string{
		"equipment.json": fakeEquipmentJSON,
		"exercise-merges.json": `[{"removed": "old-press",
			"survivor": "fake-press", "forms": {"en": ["Old Press"]}}]`,
		"exercises/fake-press/en.json": fakeExerciseJSON,
	})
	_ = dir
	if err := bootstrapExerciseMerges(db); err != nil {
		t.Errorf("bootstrapExerciseMerges: %v", err)
	}
	if !server.saw(`insert into "exercise_merges"`) {
		t.Error("no exercise_merges insert recorded")
	}

	// Missing files fail each stage.
	chdirFeatures(t, map[string]string{})
	if err := bootstrapExerciseMerges(db); err == nil {
		t.Error("bootstrapExerciseMerges without file succeeded")
	}
	if err := pruneCatalogResidue(db); err == nil {
		t.Error("pruneCatalogResidue without catalog succeeded")
	}
	if err := verifyBootstrapCounts(db); err == nil {
		t.Error("verifyBootstrapCounts without catalog succeeded")
	}
	if err := os.Chdir(packageDir); err != nil {
		t.Fatal(err)
	}
	// Real catalog: prune and merge bootstrap run, counts fail
	// closed on the empty fake store.
	if err := bootstrapExerciseMerges(db); err != nil {
		t.Errorf("bootstrapExerciseMerges real: %v", err)
	}
	if err := pruneCatalogResidue(db); err != nil {
		t.Errorf("pruneCatalogResidue real: %v", err)
	}
	if _, err := os.Stat(filepath.Join("features", "equipment.json")); err != nil {
		t.Fatal(err)
	}
}
