package service

import (
	"testing"

	"github.com/streambinder/vigor/model"
)

// Cycle 084: servable favorites join the work pool even when
// retrieval dropped them; equipment, Type, and flags still
// bar a favorite, and presence never duplicates a pool member.
func TestInjectFavoriteExercises(t *testing.T) {
	pool := []model.Exercise{
		{ID: "in-pool", Name: "In Pool", Type: "free_weights"},
	}
	favorites := []model.Exercise{
		{ID: "in-pool", Name: "In Pool", Type: "free_weights"},
		{
			ID: "servable", Name: "Servable", Type: "free_weights",
			Equipment: []string{"dumbbell"}, Flags: []string{"unilateral"},
		},
		{
			ID: "no-equipment", Name: "No Equipment", Type: "free_weights",
			Equipment: []string{"cable"},
		},
		{ID: "wrong-type", Name: "Wrong Type", Type: "bodyweight"},
		{ID: "missing-flag", Name: "Missing Flag", Type: "free_weights"},
	}
	got := injectFavoriteExercises(pool, favorites,
		[]string{"dumbbell"}, "free_weights", []string{"unilateral"})
	ids := map[string]bool{}
	for _, ex := range got {
		if ids[ex.ID] {
			t.Errorf("duplicate %s in pool", ex.ID)
		}
		ids[ex.ID] = true
		if ex.ID == "servable" && !ex.Favorite {
			t.Error("injected favorite not stamped")
		}
		if ex.ID == "in-pool" && !ex.Favorite {
			t.Error("pool favorite not stamped")
		}
	}
	if !ids["servable"] || ids["no-equipment"] || ids["wrong-type"] ||
		ids["missing-flag"] {
		t.Errorf("pool = %v, want in-pool and servable only", ids)
	}
	// an auto Type and an empty equipment list restrict
	// nothing: pick-type filters the Type later.
	got = injectFavoriteExercises(nil, favorites, nil, "", nil)
	if len(got) != len(favorites) {
		t.Errorf("unrestricted pool = %d exercises, want %d",
			len(got), len(favorites))
	}
}
