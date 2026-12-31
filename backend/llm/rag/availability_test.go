package rag

import (
	"testing"

	"github.com/streambinder/vigor/model"
)

// TestAvailableExerciseTypes counts the servable work-pool exercises
// per Type for an equipment list: a Type is available when at least
// one exercise of that Type needs no equipment or only listed
// equipment, unloaded mobility never counts for the work pool, and
// the list comes back in vocabulary order.
func TestAvailableExerciseTypes(t *testing.T) {
	db := sqliteKnowledge(t)
	useKnowledge(t, db)
	for _, id := range []string{"barbell", "band", "leg press machine", "cable", "cable lat pulldown machine", "kettlebell"} {
		if err := db.Create(&model.Equipment{ID: id}).Error; err != nil {
			t.Fatalf("seed equipment %s: %v", id, err)
		}
	}
	exercises := []model.Exercise{
		{ID: "barbell-squat", Name: "Barbell Squat", Muscles: []string{"quads"}, Type: "free_weights", Mode: "reps", EquipmentList: []model.Equipment{{ID: "barbell"}}},
		{ID: "push-up", Name: "Push Up", Muscles: []string{"chest"}, Type: "bodyweight", Mode: "reps"},
		{ID: "band-pull-apart", Name: "Band Pull Apart", Muscles: []string{"back"}, Type: "bands", Mode: "reps", EquipmentList: []model.Equipment{{ID: "band"}}},
		{ID: "leg-press", Name: "Leg Press", Muscles: []string{"quads"}, Type: "machines_cables", Mode: "reps", EquipmentList: []model.Equipment{{ID: "leg press machine"}}},
		{ID: "cable-fly", Name: "Cable Fly", Muscles: []string{"chest"}, Type: "machines_cables", Mode: "reps", EquipmentList: []model.Equipment{{ID: "cable"}}},
		{ID: "lat-pulldown", Name: "Lat Pulldown", Muscles: []string{"back"}, Type: "machines_cables", Mode: "reps", EquipmentList: []model.Equipment{{ID: "cable lat pulldown machine"}}},
		{ID: "hip-stretch", Name: "Hip Stretch", Muscles: []string{"quads"}, Type: "bodyweight", Mode: "duration", IsMobility: true},
		{ID: "windmill", Name: "Windmill", Muscles: []string{"core"}, Type: "free_weights", Mode: "either", IsMobility: true, Loadable: true, EquipmentList: []model.Equipment{{ID: "kettlebell"}}},
	}
	for _, ex := range exercises {
		if err := db.Create(&ex).Error; err != nil {
			t.Fatalf("seed %s: %v", ex.ID, err)
		}
	}

	cases := []struct {
		name      string
		equipment []string
		work      model.MethodologyWork
		want      []TypeAvailability
	}{
		{
			name:      "barbell only",
			equipment: []string{"barbell"},
			want:      []TypeAvailability{{ID: "free_weights", Count: 1}, {ID: "bodyweight", Count: 1}},
		},
		{
			name:      "bodyweight only",
			equipment: nil,
			want:      []TypeAvailability{{ID: "bodyweight", Count: 1}},
		},
		{
			name:      "full gym",
			equipment: []string{"barbell", "band", "leg press machine", "cable", "cable lat pulldown machine"},
			want:      []TypeAvailability{{ID: "free_weights", Count: 1}, {ID: "machines_cables", Count: 3}, {ID: "bodyweight", Count: 1}, {ID: "bands", Count: 1}},
		},
		{
			// Cycle 034 flat: cable serves cable exercises only,
			// never the dedicated cable stations.
			name:      "cable exact only",
			equipment: []string{"cable"},
			want:      []TypeAvailability{{ID: "machines_cables", Count: 1}, {ID: "bodyweight", Count: 1}},
		},
		{
			name:      "cable station exact",
			equipment: []string{"cable", "cable lat pulldown machine"},
			want:      []TypeAvailability{{ID: "machines_cables", Count: 2}, {ID: "bodyweight", Count: 1}},
		},
		{
			name:      "mobility pool",
			equipment: []string{"kettlebell"},
			work:      model.MethodologyWork{MobilityOnly: true},
			want:      []TypeAvailability{{ID: "free_weights", Count: 1}, {ID: "bodyweight", Count: 1}},
		},
		{
			// Cycle 049: declared loaded mobility counts for
			// the work pool, unloaded mobility never does.
			name:      "loaded mobility admitted",
			equipment: []string{"kettlebell"},
			work:      model.MethodologyWork{AllowsLoadedMobilityWork: true},
			want:      []TypeAvailability{{ID: "free_weights", Count: 1}, {ID: "bodyweight", Count: 1}},
		},
		{
			name:      "loaded mobility undeclared",
			equipment: []string{"kettlebell"},
			want:      []TypeAvailability{{ID: "bodyweight", Count: 1}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := AvailableExerciseTypes(tc.equipment, tc.work)
			if err != nil {
				t.Fatalf("AvailableExerciseTypes: %v", err)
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

// TestServableWorkCount counts the pool the retrieval would draw
// from under type and flag filters: a flag no servable exercise
// carries counts zero, the cycle 068 pool-empty shape.
func TestServableWorkCount(t *testing.T) {
	db := sqliteKnowledge(t)
	useKnowledge(t, db)
	exercises := []model.Exercise{
		{ID: "squat", Name: "Squat", Muscles: []string{"quads"}, Type: "free_weights", Mode: "reps"},
		{ID: "jump-squat", Name: "Jump Squat", Muscles: []string{"quads"}, Type: "free_weights", Mode: "reps", Flags: []string{"plyometric"}},
		{ID: "push-up", Name: "Push Up", Muscles: []string{"chest"}, Type: "bodyweight", Mode: "reps"},
	}
	for _, ex := range exercises {
		if err := db.Create(&ex).Error; err != nil {
			t.Fatalf("seed %s: %v", ex.ID, err)
		}
	}
	cases := []struct {
		name  string
		typ   string
		flags []string
		want  int
	}{
		{"no filter", "", nil, 3},
		{"type only", "free_weights", nil, 2},
		{"flag carried", "free_weights", []string{"plyometric"}, 1},
		{"flag absent from catalog", "free_weights", []string{"variable_resistance"}, 0},
		{"flag on other type", "bodyweight", []string{"plyometric"}, 0},
	}
	for _, tc := range cases {
		got, err := ServableWorkCount(nil, model.MethodologyWork{}, tc.typ, tc.flags)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: ServableWorkCount = %d, want %d", tc.name, got, tc.want)
		}
	}
}
