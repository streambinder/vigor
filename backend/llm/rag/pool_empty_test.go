package rag

import (
	"testing"

	"github.com/streambinder/vigor/model"
)

// TestDiagnosePoolEmpty counts, per binding dimension, the
// trainable exercises one relaxation would serve (cycle 073):
// the filters the type and flag pre-checks do not count
// (primary muscle, recency, proficiency difficulty) bind the
// pool exactly like the counted ones.
func TestDiagnosePoolEmpty(t *testing.T) {
	db := sqliteKnowledge(t)
	useKnowledge(t, db)
	if err := db.Create(&model.Equipment{ID: "band"}).Error; err != nil {
		t.Fatalf("seed equipment: %v", err)
	}
	exercises := []model.Exercise{
		{ID: "squat", Name: "Squat", Muscles: []string{"quads"}, Type: "free_weights", Mode: "reps", Difficulty: 50},
		{ID: "push-up", Name: "Push Up", Muscles: []string{"chest"}, Type: "bodyweight", Mode: "reps", Difficulty: 30, Flags: []string{"isometric"}},
		{ID: "hip-stretch", Name: "Hip Stretch", Muscles: []string{"glutes"}, Type: "bodyweight", Mode: "duration", Difficulty: 10, IsMobility: true},
		{ID: "band-row", Name: "Band Row", Muscles: []string{"back"}, Type: "bands", Mode: "reps", Difficulty: 40, EquipmentList: []model.Equipment{{ID: "band"}}},
		{ID: "muscleless", Name: "Muscleless", Type: "bodyweight", Mode: "reps", Difficulty: 5},
	}
	for _, ex := range exercises {
		if err := db.Create(&ex).Error; err != nil {
			t.Fatalf("seed %s: %v", ex.ID, err)
		}
	}

	cases := []struct {
		name    string
		filters PoolFilters
		want    []PoolRelaxation
	}{
		{
			name:    "declared muscles bind",
			filters: PoolFilters{Muscles: []string{"shoulders"}},
			want:    []PoolRelaxation{{Dimension: "muscles", Count: 2}},
		},
		{
			name:    "declared flags bind",
			filters: PoolFilters{Muscles: []string{"chest"}, Flags: []string{"plyometric"}},
			want:    []PoolRelaxation{{Dimension: "flags", Count: 1}},
		},
		{
			name:    "equipment binds",
			filters: PoolFilters{Muscles: []string{"back"}, Type: "bands"},
			want:    []PoolRelaxation{{Dimension: "equipment", Count: 1}},
		},
		{
			name: "recency binds first",
			filters: PoolFilters{
				ExcludeIDs: []string{"squat", "push-up", "hip-stretch", "band-row"},
			},
			want: []PoolRelaxation{{Dimension: "recency", Count: 2}},
		},
		{
			name: "methodology scope and muscles bind",
			filters: PoolFilters{
				Work:    model.MethodologyWork{MobilityOnly: true},
				Muscles: []string{"chest"},
			},
			want: []PoolRelaxation{
				{Dimension: "muscles", Count: 1},
				{Dimension: "methodology", Count: 1},
			},
		},
		{
			name: "proficiency cap binds",
			filters: PoolFilters{
				Muscles:       []string{"quads"},
				Proficiencies: map[string]float64{"quads": 0},
			},
			want: []PoolRelaxation{
				{Dimension: "muscles", Count: 1},
				{Dimension: "proficiency", Count: 1},
			},
		},
		{
			name: "methodology maximum difficulty binds",
			filters: PoolFilters{
				Work:    model.MethodologyWork{MaxDifficulty: 20},
				Muscles: []string{"quads"},
			},
			want: []PoolRelaxation{{Dimension: "methodology", Count: 1}},
		},
		{
			name:    "type and muscles bind",
			filters: PoolFilters{Equipment: []string{"band"}, Type: "bands", Muscles: []string{"chest"}},
			want: []PoolRelaxation{
				{Dimension: "muscles", Count: 1},
				{Dimension: "type", Count: 1},
			},
		},
		{
			name:    "no single relaxation serves",
			filters: PoolFilters{Muscles: []string{"shoulders"}, Type: "bands"},
			want:    nil,
		},
		{
			name:    "predicates serve, nothing binds",
			filters: PoolFilters{Muscles: []string{"quads"}},
			want:    nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DiagnosePoolEmpty(tc.filters)
			if err != nil {
				t.Fatalf("DiagnosePoolEmpty: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("position %d: got %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}
