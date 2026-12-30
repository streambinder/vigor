package service

import (
	"slices"
	"testing"
)

// Cycle 064: favorites leave the recent-window retrieval
// exclusion so their progression compounds on re-exposure;
// every other recent exercise stays excluded, order intact,
// and no favorites means the list passes through unchanged.
func TestRecentExclusionsFavoriteExemption(t *testing.T) {
	recent := []string{"alpha", "favorite-pull", "beta", "favorite-push"}
	got := recentExclusions(recent,
		[]string{"favorite-pull", "favorite-push", "not-recent"})
	if !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("recentExclusions = %v, want [alpha beta]", got)
	}
	if got := recentExclusions(recent, nil); !slices.Equal(got, recent) {
		t.Fatalf("recentExclusions without favorites = %v, want %v",
			got, recent)
	}
	if got := recentExclusions(nil, []string{"favorite-pull"}); len(got) != 0 {
		t.Fatalf("recentExclusions empty = %v, want empty", got)
	}
}
