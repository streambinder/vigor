package model

import (
	"slices"
	"testing"
)

// Cycle 029 footprint: parent expansion is the only semantics.
func TestExpandEquipmentFootprint(t *testing.T) {
	catalog := []Equipment{
		{ID: "generic machine"},
		{ID: "alpha machine", Parent: "generic machine", Dedicated: true, Loadable: true},
		{ID: "beta machine", Parent: "generic machine", Dedicated: true},
		{ID: "barbell", Loadable: true},
	}
	// Case 1: declaring the generic parent serves its children.
	got := ExpandEquipment([]string{"generic machine"}, catalog)
	for _, want := range []string{"generic machine", "alpha machine", "beta machine"} {
		if !slices.Contains(got, want) {
			t.Errorf("parent declaration missing %q in %v", want, got)
		}
	}
	// Case 2: declaring one dedicated machine serves only it,
	// never the parent or its siblings.
	got = ExpandEquipment([]string{"alpha machine"}, catalog)
	if len(got) != 1 || got[0] != "alpha machine" {
		t.Errorf("dedicated declaration = %v, want only itself", got)
	}
	// Case 3: unrelated generic equipment passes through untouched.
	got = ExpandEquipment([]string{"barbell"}, catalog)
	if len(got) != 1 || got[0] != "barbell" {
		t.Errorf("generic declaration = %v, want [barbell]", got)
	}
	// Case 4: empty declaration stays empty (bodyweight only).
	if got = ExpandEquipment(nil, catalog); len(got) != 0 {
		t.Errorf("empty declaration = %v, want empty", got)
	}
	// Duplicates and blanks collapse, order is preserved.
	got = ExpandEquipment([]string{"barbell", "", "barbell"}, catalog)
	if len(got) != 1 {
		t.Errorf("duplicate declaration = %v, want one barbell", got)
	}
}

func TestEquipmentTraitsFromData(t *testing.T) {
	catalog := []Equipment{
		{ID: "alpha machine", Parent: "generic machine", Dedicated: true, Loadable: true},
		{ID: "beta machine", Parent: "generic machine", Dedicated: true},
		{ID: "barbell", Loadable: true},
	}
	parents := EquipmentParents(catalog)
	if parents["alpha machine"] != "generic machine" || len(parents) != 2 {
		t.Errorf("parents = %v", parents)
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
