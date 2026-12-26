package model

import (
	"slices"
	"testing"
)

// Cycle 034: equipment is flat. There is no expansion helper and no
// parent map; traits read from the catalog data only.
func TestEquipmentTraitsFromData(t *testing.T) {
	catalog := []Equipment{
		{ID: "alpha machine", Dedicated: true, Loadable: true},
		{ID: "beta machine", Dedicated: true},
		{ID: "barbell", Loadable: true},
	}
	loadable := LoadableEquipmentIDs(catalog)
	if !loadable["alpha machine"] || !loadable["barbell"] || loadable["beta machine"] {
		t.Errorf("loadable = %v", loadable)
	}
	if langs := CatalogLanguages(); len(langs) != 10 || langs[0] != "en" {
		t.Errorf("catalog languages = %v, want ten with en first", langs)
	}
}

func TestResolveMergedIDs(t *testing.T) {
	merges := MergeMap([]ExerciseMerge{
		{Removed: "old-alpha", Survivor: "alpha"},
		{Removed: "old-beta", Survivor: "beta"},
	})
	if got := ResolveMergedID("old-alpha", merges); got != "alpha" {
		t.Errorf("removed id resolved to %q, want alpha", got)
	}
	if got := ResolveMergedID("alpha", merges); got != "alpha" {
		t.Errorf("survivor id resolved to %q, want itself", got)
	}
	if got := ResolveMergedID("unknown", merges); got != "unknown" {
		t.Errorf("unknown id resolved to %q, want itself", got)
	}
	got := ResolveMergedIDs([]string{"old-alpha", "alpha", "old-beta", ""}, merges)
	if !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Errorf("resolved list = %v, want [alpha beta]", got)
	}
}
