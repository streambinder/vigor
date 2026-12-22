package main

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

// Cycle 029 armed guards on the shipped catalog data: the equipment
// and merge validation passes, the anti-duplicate form cells hold,
// every dedicated
// loadable machine's exercises derive a load, and alias parity of
// removed records holds in all ten languages.
func TestEquipmentCatalogValidation(t *testing.T) {
	if err := validateEquipmentCatalog(); err != nil {
		t.Fatalf("equipment catalog validation: %v", err)
	}
}

// TestCatalogAntiDuplicateForms is the cycle 029 anti-duplicate
// cell on the shipped data: no two exercises claim the same
// English name, no two dedicated-machine exercises claim the same
// name in any of the ten languages (zero residual duplicates in
// the machine block), and no alias shadows another exercise's
// name in any language. Overlay name collisions between
// legitimate variants outside the machine block are translation
// artifacts, adjudicated in the cycle evidence, not duplicates.
func TestCatalogAntiDuplicateForms(t *testing.T) {
	vocabulary, err := loadEquipmentVocabulary()
	if err != nil {
		t.Fatal(err)
	}
	dedicated := make(map[string]bool)
	for _, entry := range vocabulary {
		if entry.Dedicated {
			dedicated[entry.ID] = true
		}
	}
	bundles := loadCatalogBundles(t)
	machine := func(bundle exerciseBundle) bool {
		for _, equipment := range bundle.Exercise.Equipment {
			if dedicated[equipment] {
				return true
			}
		}
		return false
	}
	forms := func(bundle exerciseBundle, lang string) (string, []string) {
		if lang == "en" {
			return bundle.Exercise.Name, bundle.Exercise.Aliases
		}
		if overlay, ok := bundle.Overlays[lang]; ok {
			return overlay.Name, overlay.Aliases
		}
		return "", nil
	}
	for _, lang := range model.CatalogLanguages() {
		names := make(map[string]string)
		for _, bundle := range bundles {
			name, _ := forms(bundle, lang)
			if name == "" {
				continue
			}
			key := normalizeForm(name)
			if other, dup := names[key]; dup && other != bundle.Exercise.ID &&
				(lang == "en" || (machine(bundle) &&
					machine(bundleByID(bundles, other)))) {
				t.Errorf("%s name %q claimed by %s and %s",
					lang, name, other, bundle.Exercise.ID)
			}
			if _, ok := names[key]; !ok {
				names[key] = bundle.Exercise.ID
			}
		}
		for _, bundle := range bundles {
			name, aliases := forms(bundle, lang)
			for _, alias := range aliases {
				aliasKey := normalizeForm(alias)
				if aliasKey == normalizeForm(name) {
					continue
				}
				if other, dup := names[aliasKey]; dup &&
					other != bundle.Exercise.ID {
					t.Errorf("%s alias %q of %s shadows the name of %s",
						lang, alias, bundle.Exercise.ID, other)
				}
			}
		}
	}
}

func bundleByID(bundles []exerciseBundle, id string) exerciseBundle {
	for _, bundle := range bundles {
		if bundle.Exercise.ID == id {
			return bundle
		}
	}
	return exerciseBundle{}
}

func TestDedicatedLoadableDerivation(t *testing.T) {
	vocabulary, err := loadEquipmentVocabulary()
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]model.Equipment, len(vocabulary))
	for _, entry := range vocabulary {
		byID[entry.ID] = entry
	}
	bundles := loadCatalogBundles(t)
	served := make(map[string]int)
	for _, bundle := range bundles {
		loadable := false
		for _, equipment := range bundle.Exercise.Equipment {
			entry := byID[equipment]
			served[equipment]++
			if entry.Loadable {
				loadable = true
			}
		}
		// An exercise on a dedicated loadable machine must derive
		// the load trait, or its load node would skip the weight.
		for _, equipment := range bundle.Exercise.Equipment {
			entry := byID[equipment]
			if entry.Dedicated && entry.Loadable && !loadable {
				t.Errorf("exercise %s on %s derives no load",
					bundle.Exercise.ID, equipment)
			}
		}
	}
	for _, entry := range vocabulary {
		if entry.Dedicated && served[entry.ID] == 0 {
			t.Errorf("dedicated equipment %s serves no exercise", entry.ID)
		}
		for _, lang := range model.CatalogLanguages() {
			if strings.TrimSpace(entry.Names[lang]) == "" {
				t.Errorf("equipment %s has no %s name", entry.ID, lang)
			}
		}
	}
}

func TestMergeMapParity(t *testing.T) {
	merges, err := loadExerciseMerges()
	if err != nil {
		t.Fatal(err)
	}
	if len(merges) == 0 {
		t.Fatal("merge map is empty")
	}
	bundles := loadCatalogBundles(t)
	present := make(map[string]bool, len(bundles))
	for _, bundle := range bundles {
		present[bundle.Exercise.ID] = true
	}
	for _, merge := range merges {
		if present[merge.Removed] {
			t.Errorf("removed exercise %s still in catalog", merge.Removed)
		}
		if !present[merge.Survivor] {
			t.Errorf("survivor %s missing from catalog", merge.Survivor)
		}
		for _, lang := range model.CatalogLanguages() {
			if len(merge.Forms[lang]) == 0 {
				t.Errorf("merge %s carries no %s forms", merge.Removed, lang)
			}
		}
	}
}
