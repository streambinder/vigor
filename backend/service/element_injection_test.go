package service

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// The explicit-element injection (cycle 022, R4): a matched element
// exercise the retrieval pool missed joins the pool when the gym
// equipment can serve it; one it cannot serve stays out of the pool
// and remains in the element catalog, so the DAG hard floor records
// the equipment reason instead of a catalog claim.
func TestInjectElementExercises(t *testing.T) {
	pool := []model.Exercise{
		{ID: "adductor-machine", Name: "Adductor Machine", Equipment: []string{"adductor machine"}},
	}
	catalog := []model.Exercise{
		{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Equipment: []string{"treadmill"}},
		{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Equipment: []string{"stationary bike"}},
		{ID: "adductor-machine", Name: "Adductor Machine", Equipment: []string{"adductor machine"}},
	}

	// The gym serves the treadmill, not the stationary bike.
	got := injectElementExercises(pool, catalog, []string{"adductor machine", "treadmill"})
	ids := make(map[string]bool, len(got))
	for _, ex := range got {
		ids[ex.ID] = true
	}
	if len(got) != 2 || !ids["adductor-machine"] || !ids["walking-on-incline-treadmill"] {
		t.Errorf("pool = %+v, want the servable opener injected once, no duplicate", got)
	}
	if ids["stationary-bike-walk"] {
		t.Errorf("pool = %+v, want the unservable bike kept out", got)
	}
	// The catalog slice itself is untouched: both element exercises
	// stay available to the DAG as ElementCatalog.
	if len(catalog) != 3 {
		t.Errorf("catalog = %+v, want it unchanged", catalog)
	}

	// An empty equipment list serves everything.
	got = injectElementExercises(pool, catalog, nil)
	if len(got) != 3 {
		t.Errorf("pool = %+v, want every catalog exercise injected", got)
	}

	// Cycle 049: a loaded mobility pin joins the pool, an
	// unloaded mobility pin stays out and substitutes.
	mobilityCatalog := []model.Exercise{
		{ID: "windmill", Name: "Windmill", IsMobility: true, Loadable: true},
		{ID: "hip-stretch", Name: "Hip Stretch", IsMobility: true},
	}
	got = injectElementExercises(nil, mobilityCatalog, nil)
	if len(got) != 1 || got[0].ID != "windmill" {
		t.Errorf("pool = %+v, want only the loaded mobility pin injected", got)
	}
}

// The element catalog loads by correlated exercise ID, alternatives
// included: the injection query never matches on names.
func TestElementExerciseIDs(t *testing.T) {
	element := pipeline.ExplicitElement{
		Kind: "opener", Mention: "tapis roulant", Matched: true,
		ExerciseID: "walking-on-incline-treadmill",
		Alternatives: []pipeline.ElementAlternative{
			{Mention: "cyclette", Matched: true, ExerciseID: "stationary-bike-walk"},
			{Mention: "sauna", Matched: false},
		},
	}
	ids := elementExerciseIDs(element)
	if len(ids) != 2 || ids[0] != "walking-on-incline-treadmill" || ids[1] != "stationary-bike-walk" {
		t.Errorf("ids = %v, want the opener and its matched alternative", ids)
	}
	unmatched := pipeline.ExplicitElement{Kind: "exercise", Mention: "panca quantica"}
	if ids := elementExerciseIDs(unmatched); len(ids) != 0 {
		t.Errorf("ids = %v, want none for an unmatched element", ids)
	}
}

// The explicit-program movement candidates load name and derived
// aliases from the catalog rows.
func TestLoadMovementCandidates(t *testing.T) {
	setupCoverageDB(t)
	knowledge := database.Knowledge
	if err := knowledge.Create(&model.Exercise{
		ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill",
		Aliases: []string{"Walking On Incline Treadmill", "Camminata su Tapis Roulant"},
	}).Error; err != nil {
		t.Fatalf("seed exercise: %v", err)
	}
	candidates, err := loadMovementCandidates()
	if err != nil {
		t.Fatalf("loadMovementCandidates: %v", err)
	}
	found := false
	for _, candidate := range candidates {
		if candidate.Name == "Walking On Incline Treadmill" {
			found = true
			if !strings.Contains(strings.Join(candidate.Aliases, ","), "Camminata") {
				t.Errorf("candidate = %+v, want the derived aliases", candidate)
			}
		}
	}
	if !found {
		t.Errorf("candidates = %+v, want the seeded exercise", candidates)
	}
}
