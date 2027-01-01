package llm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Cycle 084 regression cells, single generation: a favorite
// wins the tie against an equal alternative for the same
// muscle, recency does not bar it, and the hard rules
// (contraindication, rest, avoid, coverage of another muscle)
// still win over it. No quota: a favorite for a muscle the
// session does not book never displaces booked coverage.

func favoritePool() []model.Exercise {
	return []model.Exercise{
		{
			ID: "alt-press", Name: "Alt Press", Mechanic: "compound",
			Muscles: []string{"chest"}, PrimaryMuscles: []string{"chest"},
			MovementPattern: []string{"Push"},
		},
		{
			ID: "fav-press", Name: "Fav Press", Mechanic: "compound",
			Muscles: []string{"chest"}, PrimaryMuscles: []string{"chest"},
			MovementPattern: []string{"Push"}, Favorite: true,
		},
		{
			ID: "alt-row", Name: "Alt Row", Mechanic: "compound",
			Muscles: []string{"back"}, PrimaryMuscles: []string{"back"},
			MovementPattern: []string{"Pull"},
		},
	}
}

func TestFavoriteTieBreakReservation(t *testing.T) {
	pool := favoritePool()
	plan := []pipeline.ReservationRecord{
		{Muscle: "chest", Reason: "coverage"},
		{Muscle: "back", Reason: "coverage"},
	}
	// the favorite is recent: recency must not bar it, and the
	// back slot must still fill (coverage of another muscle is
	// never sacrificed for the favorite).
	got, records, injected := applyReservation(
		pipeline.ExerciseSelection{}, plan, pool,
		[]string{"fav-press"}, nil, nil, 2, 0, nil, nil)
	if injected["chest"] != "fav-press" || injected["back"] != "alt-row" {
		t.Fatalf("injected = %v, want fav-press chest and alt-row back", injected)
	}
	for _, record := range records {
		if !record.Filled {
			t.Errorf("record %+v unfilled", record)
		}
	}
	if len(got.Exercises) != 2 {
		t.Errorf("selection = %+v, want 2 exercises", got.Exercises)
	}
}

func TestFavoriteHardRulesWin(t *testing.T) {
	pool := favoritePool()
	pool[1].Patterns = []string{"overhead-press"}
	filter := newCandidateFilter(pipeline.ExerciseSelection{}, nil, nil,
		[]string{"overhead-press"})
	if ex, ok := pickPrimary(pool, "chest", filter); !ok || ex.ID != "alt-press" {
		t.Errorf("contraindicated favorite pick = %v %v, want alt-press", ex.ID, ok)
	}
	pool = favoritePool()
	filter = newCandidateFilter(pipeline.ExerciseSelection{}, nil,
		[]string{"fav-press"}, nil)
	if ex, ok := pickPrimary(pool, "chest", filter); !ok || ex.ID != "alt-press" {
		t.Errorf("avoided favorite pick = %v %v, want alt-press", ex.ID, ok)
	}
	filter = newCandidateFilter(pipeline.ExerciseSelection{}, nil, nil, nil)
	filter.restMuscles = map[string]bool{"chest": true}
	if _, ok := pickPrimary(pool, "chest", filter); ok {
		t.Error("rested chest picked a candidate, want none")
	}
	// a non-favorite recent exercise stays barred.
	filter = newCandidateFilter(pipeline.ExerciseSelection{},
		[]string{"alt-press", "fav-press"}, nil, nil)
	if ex, ok := pickPrimary(pool, "chest", filter); !ok || ex.ID != "fav-press" {
		t.Errorf("recent pick = %v %v, want recent favorite exempt", ex.ID, ok)
	}
}

func TestFavoriteCoveragePick(t *testing.T) {
	pool := favoritePool()
	got, injected := ensureMuscleCoverage(
		pipeline.ExerciseSelection{},
		map[string]int{"chest": 0, "back": 1},
		pool, []string{"fav-press"}, false, nil, nil, nil, nil)
	if injected["chest"] != "fav-press" || injected["back"] != "alt-row" {
		t.Fatalf("injected = %v, want fav-press and alt-row", injected)
	}
	if len(got.Exercises) != 2 {
		t.Errorf("selection = %+v, want 2 exercises", got.Exercises)
	}
}

func TestFavoriteSearchFirstAndPrompt(t *testing.T) {
	pool := favoritePool()
	env := &harnessEnv{
		req: TrainingGenerationRequest{
			WorkExercises:     pool,
			FavoriteExercises: []model.Exercise{pool[1]},
		},
		tracker: NewKnowledgeTracker(),
	}
	result, err := env.searchExercises(
		harnessSearchArgs{Phase: "work", Muscle: "chest", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	if !strings.Contains(string(encoded), `"fav-press"`) ||
		strings.Contains(string(encoded), `"alt-press"`) {
		t.Errorf("search limit 1 = %s, want favorite first", encoded)
	}
	// a contraindicated favorite leaves the servable pool: the
	// search serves the alternative, never forces the favorite.
	env.req.WorkExercises[1].Patterns = []string{"overhead-press"}
	env.effectivePatterns = []string{"overhead-press"}
	result, err = env.searchExercises(
		harnessSearchArgs{Phase: "work", Muscle: "chest"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ = json.Marshal(result)
	if strings.Contains(string(encoded), `"fav-press"`) {
		t.Errorf("contraindicated favorite served: %s", encoded)
	}
	// a rested favorite leaves the servable pool too.
	env.effectivePatterns = nil
	env.req.WorkExercises[1].Patterns = nil
	env.feedback.rest = map[string]bool{"chest": true}
	result, err = env.searchExercises(
		harnessSearchArgs{Phase: "work", Muscle: "chest"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ = json.Marshal(result)
	if strings.Contains(string(encoded), `"fav-press"`) {
		t.Errorf("rested favorite served: %s", encoded)
	}
	env.feedback.rest = nil
	system, user := env.contextPrompt()
	if !strings.Contains(system, "prefer a favorite over an equivalent alternative") ||
		!strings.Contains(system, "never a quota") {
		t.Errorf("harness system misses the preference line:\n%s", system)
	}
	if !strings.Contains(user, "Favorite exercises: Fav Press (fav-press)") {
		t.Errorf("harness user misses the favorites line:\n%s", user)
	}
}

func TestMarkFavorites(t *testing.T) {
	req := TrainingGenerationRequest{
		WorkExercises: favoritePool(),
		FavoriteExercises: []model.Exercise{
			{ID: "alt-row"}, {ID: "ghost"},
		},
	}
	req.WorkExercises[1].Favorite = false
	markFavorites(&req)
	if !req.WorkExercises[2].Favorite {
		t.Error("alt-row not stamped favorite")
	}
	if req.WorkExercises[0].Favorite {
		t.Error("alt-press stamped favorite, want untouched")
	}
	empty := TrainingGenerationRequest{WorkExercises: favoritePool()}
	markFavorites(&empty)
}
