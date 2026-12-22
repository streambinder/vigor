package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

// writeCatalogFixture builds a scratch exercise catalog from
// folder name → file name → content and returns its directory.
func writeCatalogFixture(t *testing.T, folders map[string]map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for folder, files := range folders {
		for name, content := range files {
			path := filepath.Join(dir, folder, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

const fakeOverlayIT = `{
  "name": "Spinta Finta",
  "instructions": ["stabilizza", "spingi in alto"],
  "aliases": ["spinta", "Fake Press"],
  "sourceHash": {"name": "abc", "instructions": "def"}
}`

func TestLoadExerciseCatalogZeroAndPartialOverlays(t *testing.T) {
	dir := writeCatalogFixture(t, map[string]map[string]string{
		"fake-press": {"en.json": fakeExerciseJSON},
		"README.md":  {},
	})
	// a top-level file beside the folders is not an exercise
	if err := os.WriteFile(filepath.Join(dir, "still-master-male.png"),
		[]byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	bundles, err := loadExerciseCatalog(dir)
	if err != nil {
		t.Fatalf("zero overlays: %v", err)
	}
	if len(bundles) != 1 || len(bundles[0].Overlays) != 0 {
		t.Fatalf("zero overlays bundles = %+v", bundles)
	}

	dir = writeCatalogFixture(t, map[string]map[string]string{
		"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": fakeOverlayIT,
			"ja.json": `{"name": "偽プレス", "sourceHash": "abc"}`,
		},
	})
	bundles, err = loadExerciseCatalog(dir)
	if err != nil {
		t.Fatalf("partial overlays: %v", err)
	}
	if len(bundles) != 1 || len(bundles[0].Overlays) != 2 {
		t.Fatalf("partial overlays bundles = %+v", bundles)
	}
	italian := bundles[0].Overlays["it"]
	if italian.Name != "Spinta Finta" ||
		!slices.Equal(italian.Instructions, []string{"stabilizza", "spingi in alto"}) ||
		!slices.Equal(italian.Aliases, []string{"spinta", "Fake Press"}) {
		t.Errorf("italian overlay = %+v", italian)
	}
	if bundles[0].Overlays["ja"].Name != "偽プレス" {
		t.Errorf("japanese overlay = %+v", bundles[0].Overlays["ja"])
	}
}

// TestLoadExerciseCatalogRejection guards the fail-closed loader:
// a structural field or any unknown key in an overlay, a record
// id that differs from its folder, an unknown overlay file, a
// missing en.json and malformed shapes all fail the bootstrap.
func TestLoadExerciseCatalogRejection(t *testing.T) {
	cases := map[string]map[string]map[string]string{
		"unknown overlay key": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `{"name": "Spinta", "note": "extra"}`,
		}},
		"structural overlay key": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `{"name": "Spinta", "type": "bodyweight"}`,
		}},
		"overlay id key": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `{"id": "fake-press", "name": "Spinta"}`,
		}},
		"id mismatch": {"other-press": {
			"en.json": fakeExerciseJSON,
		}},
		"unknown overlay file": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"xx.json": `{"name": "Spinta"}`,
		}},
		"missing en.json": {"fake-press": {
			"it.json": `{"name": "Spinta"}`,
		}},
		"unknown en key": {"fake-press": {
			"en.json": strings.Replace(fakeExerciseJSON,
				`"mode": "reps"`, `"mode": "reps", "cues": ["brace"]`, 1),
		}},
		"overlay name not a string": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `{"name": 42}`,
		}},
		"overlay instructions not a list": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `{"instructions": "spingi"}`,
		}},
		"overlay aliases not a list": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `{"aliases": "spinta"}`,
		}},
		"overlay sourceHash wrong shape": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `{"name": "Spinta", "sourceHash": 42}`,
		}},
		"overlay not an object": {"fake-press": {
			"en.json": fakeExerciseJSON,
			"it.json": `["Spinta"]`,
		}},
		"en not an object": {"fake-press": {
			"en.json": `["Fake Press"]`,
		}},
	}
	for name, folders := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := loadExerciseCatalog(writeCatalogFixture(t, folders)); err == nil {
				t.Fatalf("loadExerciseCatalog must fail on %s", name)
			}
		})
	}
	if _, err := loadExerciseCatalog(t.TempDir()); err == nil {
		t.Fatal("loadExerciseCatalog must fail on an empty catalog")
	}
	if _, err := loadExerciseCatalog(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("loadExerciseCatalog must fail on a missing catalog directory")
	}
}

// TestParseExerciseOverlayFallbackPerField: a blank name, a step
// count that differs from English and a blank step each drop
// only their own field; the other field still applies.
func TestParseExerciseOverlayFallbackPerField(t *testing.T) {
	canonical := model.Exercise{
		ID:           "fake-press",
		Name:         "Fake Press",
		Instructions: []string{"brace", "press up"},
	}
	cases := map[string]struct {
		raw              string
		wantName         string
		wantInstructions []string
	}{
		"full": {
			raw:              `{"name": "Spinta", "instructions": ["stabilizza", "spingi"]}`,
			wantName:         "Spinta",
			wantInstructions: []string{"stabilizza", "spingi"},
		},
		"blank name keeps instructions": {
			raw:              `{"name": "  ", "instructions": ["stabilizza", "spingi"]}`,
			wantInstructions: []string{"stabilizza", "spingi"},
		},
		"step mismatch keeps name": {
			raw:      `{"name": "Spinta", "instructions": ["solo"]}`,
			wantName: "Spinta",
		},
		"blank step keeps name": {
			raw:      `{"name": "Spinta", "instructions": ["stabilizza", " "]}`,
			wantName: "Spinta",
		},
		"aliases only": {
			raw: `{"aliases": ["spinta", " ", "pressa"]}`,
		},
		"sourceHash string": {
			raw:      `{"name": "Spinta", "sourceHash": "abc"}`,
			wantName: "Spinta",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			overlay, err := parseExerciseOverlay("fake-press", "it", []byte(tc.raw), canonical)
			if err != nil {
				t.Fatalf("parseExerciseOverlay: %v", err)
			}
			if overlay.Name != tc.wantName {
				t.Errorf("name = %q, want %q", overlay.Name, tc.wantName)
			}
			if !slices.Equal(overlay.Instructions, tc.wantInstructions) {
				t.Errorf("instructions = %v, want %v", overlay.Instructions, tc.wantInstructions)
			}
		})
	}
	overlay, err := parseExerciseOverlay("fake-press", "it",
		[]byte(`{"aliases": ["spinta", " ", "pressa"]}`), canonical)
	if err != nil || !slices.Equal(overlay.Aliases, []string{"spinta", "pressa"}) {
		t.Errorf("aliases = %v, %v, want blanks dropped", overlay.Aliases, err)
	}
}

// TestDerivedAliasesUnion: the column is the deduplicated union
// of the English name and aliases with overlay names and
// per-language aliases, in fixed language order.
func TestDerivedAliasesUnion(t *testing.T) {
	bundle := exerciseBundle{
		Exercise: model.Exercise{
			ID:      "fake-press",
			Name:    "Fake Press",
			Aliases: []string{"fake pressing", "Fake Press"},
		},
		Overlays: map[string]exerciseOverlay{
			"ja": {Name: "偽プレス", Aliases: []string{"プレス"}},
			"it": {Name: "Spinta Finta", Aliases: []string{"spinta", "Fake Press"}},
			"es": {Aliases: []string{"empuje inventado"}},
		},
	}
	want := []string{
		"Fake Press", "fake pressing",
		"Spinta Finta", "spinta",
		"empuje inventado",
		"偽プレス", "プレス",
	}
	if got := derivedAliases(bundle); !slices.Equal(got, want) {
		t.Errorf("derivedAliases = %v, want %v", got, want)
	}
}

// TestExerciseEmbeddingTextsPerLanguage: one row per language
// present, localized fields over English structural labels, and
// per-field English fallback inside the text.
func TestExerciseEmbeddingTextsPerLanguage(t *testing.T) {
	bundle := exerciseBundle{
		Exercise: model.Exercise{
			ID:           "fake-press",
			Name:         "Fake Press",
			Type:         "bodyweight",
			Muscles:      []string{"chest"},
			Instructions: []string{"brace", "press up"},
		},
		Overlays: map[string]exerciseOverlay{
			"it": {
				Name:         "Spinta Finta",
				Instructions: []string{"stabilizza", "spingi in alto"},
			},
			"ja": {Name: "偽プレス"},
			"es": {Aliases: []string{"empuje inventado"}},
		},
	}
	texts := exerciseEmbeddingTexts(bundle)
	if len(texts) != 3 {
		t.Fatalf("texts = %+v, want en, it and ja rows", texts)
	}
	byLang := map[string]string{}
	for _, entry := range texts {
		byLang[entry.lang] = entry.text
		if entry.exerciseID != "fake-press" {
			t.Errorf("entry exercise = %q", entry.exerciseID)
		}
	}
	if !strings.Contains(byLang["en"], "Fake Press.") ||
		!strings.Contains(byLang["en"], "1. brace") {
		t.Errorf("english text = %q", byLang["en"])
	}
	if !strings.Contains(byLang["it"], "Spinta Finta.") ||
		!strings.Contains(byLang["it"], "Type: bodyweight.") ||
		!strings.Contains(byLang["it"], "1. stabilizza") ||
		!strings.Contains(byLang["it"], "2. spingi in alto") {
		t.Errorf("italian text = %q", byLang["it"])
	}
	if !strings.Contains(byLang["ja"], "偽プレス.") ||
		!strings.Contains(byLang["ja"], "1. brace") {
		t.Errorf("japanese text = %q, want English instruction fallback", byLang["ja"])
	}
}

// TestBootstrapExercisesWithOverlays runs the bootstrap over a
// fake folder catalog with overlays: translation rows and
// per-language embedding rows are written.
func TestBootstrapExercisesWithOverlays(t *testing.T) {
	db, server := openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{
		"types.json":                   "",
		"flags.json":                   "",
		"muscles.json":                 "",
		"equipment.json":               fakeEquipmentJSON,
		"exercises/fake-press/en.json": fakeExerciseJSON,
		"exercises/fake-press/it.json": fakeOverlayIT,
		"exercises/fake-press/ja.json": `{"name": "偽プレス"}`,
	})
	if err := boostrapExercises(db); err != nil {
		t.Fatalf("boostrapExercises with overlays: %v", err)
	}
	for _, table := range []string{
		"exercises", "exercise_translations", "exercise_embeddings",
	} {
		if !server.saw(`insert into "` + table + `"`) {
			t.Errorf("no insert into %s recorded", table)
		}
	}
}
