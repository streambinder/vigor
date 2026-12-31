package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
)

// TestGenerateTrainingPoolEmptyDeclaredMuscles is the cycle 073
// single-generation regression, the I13 shape: the declared
// muscles have no servable primary exercise while the type and
// flag pre-checks pass, so retrieval empties the pool. Before
// the fix the generation died in the targeting node with the
// opaque no-trainable-muscles error after identical retries;
// now it fails once, before the DAG, with the typed error
// naming muscles as the binding dimension and its servable
// count. Declared muscles never drop silently.
func TestGenerateTrainingPoolEmptyDeclaredMuscles(t *testing.T) {
	userID := setupTypeGeneration(t)
	_, err := GenerateTraining(context.Background(), userID, 30, nil, "", "", nil, false, "", nil, []string{"shoulders"}, nil, "", nil, false, false, []byte("req"), time.UTC, nil)
	var poolEmpty *PoolEmptyError
	if !errors.As(err, &poolEmpty) {
		t.Fatalf("GenerateTraining(shoulders) = %v, want PoolEmptyError", err)
	}
	if len(poolEmpty.Muscles) != 1 || poolEmpty.Muscles[0] != "shoulders" {
		t.Errorf("Muscles = %v, want [shoulders]", poolEmpty.Muscles)
	}
	found := false
	for _, relaxation := range poolEmpty.Binding {
		if relaxation.Dimension == "muscles" && relaxation.Count > 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("Binding = %v, want muscles binding with a servable count", poolEmpty.Binding)
	}
	if poolEmpty.MinPool != 4 {
		t.Errorf("MinPool = %d, want 4 (priced-slot floor at 30 minutes, fallback density band)", poolEmpty.MinPool)
	}
	if !strings.Contains(poolEmpty.Error(), "relaxing muscles serves") {
		t.Errorf("Error() = %q, want the binding dimension named", poolEmpty.Error())
	}
	if strings.Contains(err.Error(), "muscle targeting node") {
		t.Errorf("err = %v, want no opaque targeting failure", err)
	}
}

// TestGenerateTrainingPoolEmptyRecencyDropThreshold checks the
// internal dimension against the servable minimum (cycle 073
// residual): a recent session excludes the only servable
// primary for the declared muscles, so recency binds, but
// relaxing it serves 1 against a minimum of 4, so the exclusion
// does not drop into a pool that cannot fill the shape and the
// typed error names recency with its count. With three more
// servable primaries behind the same exclusion, relaxing
// recency serves 4, the exclusion drops without asking the
// user, and the successor diagnosis no longer names recency.
// The sqlite fixture cannot serve the similarity query, so the
// pool stays empty and the generation ends typed either way.
func TestGenerateTrainingPoolEmptyRecencyDropThreshold(t *testing.T) {
	setup := func(t *testing.T, extraQuads int) uuid.UUID {
		t.Helper()
		db := setupCoverageDB(t)
		userID := seedCoverageUser(t, db, "pool-recency@example.com", "")
		seedCoverageTraining(t, db, userID, true)
		knowledge := setupCoverageKnowledge(t)
		seedTypeVocabulary(t, knowledge)
		seedTypedExercises(t, knowledge)
		var blockID string
		if err := db.Raw(`SELECT id FROM blocks LIMIT 1`).Scan(&blockID).Error; err != nil {
			t.Fatalf("seeded block: %v", err)
		}
		for i := 0; i < extraQuads; i++ {
			exercise := model.Exercise{
				ID:      "quad-extra-" + string(rune('a'+i)),
				Name:    "Quad Extra " + string(rune('A'+i)),
				Muscles: []string{"quads"}, Mode: "reps", Difficulty: 40,
			}
			if err := knowledge.Create(&exercise).Error; err != nil {
				t.Fatalf("seed extra quads exercise: %v", err)
			}
			// the extra primaries sit behind the same recency
			// exclusion as the seeded squat, so recency is the
			// binding dimension at the higher count too
			if err := db.Exec(`INSERT INTO activities (id, block_id, position, exercise_id, name, duration, reps, weight_kg, rest, detail)
				VALUES (?, ?, ?, ?, 'Quad Extra', 0, 8, 0, 0, '{"id":"quad-extra","muscles":["quads"]}')`,
				uuid.NewString(), blockID, i+1, exercise.ID).Error; err != nil {
				t.Fatalf("seed extra recent activity: %v", err)
			}
		}
		if err := knowledge.Where("1 = 1").Delete(&model.Muscle{}).Error; err != nil {
			t.Fatalf("clear muscles: %v", err)
		}
		restore := database.Knowledge
		database.Knowledge = knowledge
		t.Cleanup(func() {
			database.Knowledge = restore
			if sqlDB, err := knowledge.DB(); err == nil {
				_ = sqlDB.Close()
			}
		})
		return userID
	}
	generate := func(t *testing.T, userID uuid.UUID) *PoolEmptyError {
		t.Helper()
		_, err := GenerateTraining(context.Background(), userID, 30, nil, "", "", nil, false, "", nil, []string{"quads"}, nil, "", nil, false, false, []byte("req"), time.UTC, nil)
		var poolEmpty *PoolEmptyError
		if !errors.As(err, &poolEmpty) {
			t.Fatalf("GenerateTraining(quads) = %v, want PoolEmptyError", err)
		}
		if poolEmpty.MinPool != 4 {
			t.Errorf("MinPool = %d, want 4", poolEmpty.MinPool)
		}
		return poolEmpty
	}
	t.Run("below the minimum the exclusion stands", func(t *testing.T) {
		poolEmpty := generate(t, setup(t, 0))
		found := false
		for _, relaxation := range poolEmpty.Binding {
			if relaxation.Dimension == "recency" && relaxation.Count == 1 {
				found = true
			}
		}
		if !found {
			t.Errorf("Binding = %v, want recency binding serving 1 below the minimum", poolEmpty.Binding)
		}
	})
	t.Run("at the minimum the exclusion drops", func(t *testing.T) {
		poolEmpty := generate(t, setup(t, 3))
		for _, relaxation := range poolEmpty.Binding {
			if relaxation.Dimension == "recency" {
				t.Errorf("Binding = %v, want recency already dropped", poolEmpty.Binding)
			}
		}
	})
}

// TestPoolEmptyErrorMessage checks the typed error carries the
// binding dimensions with counts, and states the
// no-single-relaxation case plainly.
func TestPoolEmptyErrorMessage(t *testing.T) {
	err := &PoolEmptyError{
		Binding: []rag.PoolRelaxation{
			{Dimension: "muscles", Count: 2},
			{Dimension: "type", Count: 12},
			{Dimension: "methodology", Count: 71},
		},
		MinPool: 6,
	}
	msg := err.Error()
	if !strings.Contains(msg, "relaxing muscles serves 2") ||
		!strings.Contains(msg, "relaxing type serves 12") ||
		!strings.Contains(msg, "relaxing methodology serves 71") ||
		!strings.Contains(msg, "servable minimum 6") {
		t.Errorf("Error() = %q, want binding dimensions with counts and the minimum", msg)
	}
	empty := &PoolEmptyError{}
	if !strings.Contains(empty.Error(), "no single relaxation") {
		t.Errorf("Error() = %q, want the no-relaxation case stated", empty.Error())
	}
	var target *PoolEmptyError
	if !errors.As(err, &target) || len(target.Binding) != 3 {
		t.Errorf("errors.As = %v, want the typed error with its binding", target)
	}
}

// TestTrainablePool checks the targeting precondition: a pool
// of muscle-less exercises is as empty as no pool.
func TestTrainablePool(t *testing.T) {
	if trainablePool(nil) {
		t.Error("trainablePool(nil) = true, want false")
	}
	if trainablePool([]model.Exercise{{ID: "muscleless"}}) {
		t.Error("trainablePool(muscleless) = true, want false")
	}
	if !trainablePool([]model.Exercise{{ID: "squat", Muscles: []string{"quads"}}}) {
		t.Error("trainablePool(squat) = false, want true")
	}
}

// TestPoolDropStateDrop pins the internal and derived drop
// choice (cycle 073 residual): the first binding dimension in
// diagnosis order whose count reaches the servable minimum
// drops, a below-minimum relaxation never does, and a
// declared dimension is not droppable inside the service.
func TestPoolDropStateDrop(t *testing.T) {
	full := func() poolDropState {
		return poolDropState{
			exclusions: []string{"squat"}, muscles: []string{"back"},
			flags: []string{"isometric"}, exerciseType: "bands",
			methodology: "mobility", methodologyData: &model.Methodology{},
			derivedMuscles: true, derivedFlags: true,
			derivedType: true, derivedMethodology: true,
		}
	}
	cases := []struct {
		name    string
		binding []rag.PoolRelaxation
		mutate  func(*poolDropState)
		want    string
		check   func(t *testing.T, s poolDropState)
	}{
		{"recency first", []rag.PoolRelaxation{
			{Dimension: "recency", Count: 12}, {Dimension: "muscles", Count: 71},
		}, nil, "recency", func(t *testing.T, s poolDropState) {
			if s.exclusions != nil || len(s.muscles) == 0 {
				t.Errorf("state %+v, want exclusions dropped, muscles kept", s)
			}
		}},
		{"derived muscles", []rag.PoolRelaxation{
			{Dimension: "muscles", Count: 12},
		}, nil, "muscles", func(t *testing.T, s poolDropState) {
			if s.muscles != nil || s.derivedMuscles {
				t.Errorf("state %+v, want derived muscles dropped", s)
			}
		}},
		{"derived flags", []rag.PoolRelaxation{
			{Dimension: "flags", Count: 12},
		}, nil, "flags", func(t *testing.T, s poolDropState) {
			if s.flags != nil || s.derivedFlags {
				t.Errorf("state %+v, want derived flags dropped", s)
			}
		}},
		{"derived type", []rag.PoolRelaxation{
			{Dimension: "type", Count: 12},
		}, nil, "type", func(t *testing.T, s poolDropState) {
			if s.exerciseType != "" || s.derivedType {
				t.Errorf("state %+v, want derived type dropped", s)
			}
		}},
		{"derived methodology", []rag.PoolRelaxation{
			{Dimension: "methodology", Count: 71},
		}, nil, "methodology", func(t *testing.T, s poolDropState) {
			if s.methodology != "" || s.methodologyData != nil || s.derivedMethodology {
				t.Errorf("state %+v, want derived methodology dropped", s)
			}
		}},
		{"below minimum skipped for sufficient", []rag.PoolRelaxation{
			{Dimension: "muscles", Count: 2}, {Dimension: "type", Count: 12},
		}, nil, "type", func(t *testing.T, s poolDropState) {
			if len(s.muscles) == 0 || s.exerciseType != "" {
				t.Errorf("state %+v, want muscles kept, type dropped", s)
			}
		}},
		{"all below minimum", []rag.PoolRelaxation{
			{Dimension: "muscles", Count: 2}, {Dimension: "type", Count: 4},
		}, nil, "", func(t *testing.T, s poolDropState) {
			if len(s.muscles) == 0 || s.exerciseType == "" {
				t.Errorf("state %+v, want nothing dropped", s)
			}
		}},
		{"declared muscles not droppable", []rag.PoolRelaxation{
			{Dimension: "muscles", Count: 71},
		}, func(s *poolDropState) { s.derivedMuscles = false }, "", func(t *testing.T, s poolDropState) {
			if len(s.muscles) == 0 {
				t.Errorf("state %+v, want declared muscles kept", s)
			}
		}},
		{"equipment not droppable", []rag.PoolRelaxation{
			{Dimension: "equipment", Count: 71},
		}, nil, "", func(t *testing.T, s poolDropState) {
			if len(s.muscles) == 0 || s.exerciseType == "" {
				t.Errorf("state %+v, want nothing dropped", s)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := full()
			if tc.mutate != nil {
				tc.mutate(&state)
			}
			dropped, count := state.drop(tc.binding, 6)
			if dropped != tc.want {
				t.Fatalf("drop = %q (%d), want %q", dropped, count, tc.want)
			}
			if tc.want != "" && count < 6 {
				t.Errorf("count = %d, want at or above the minimum", count)
			}
			tc.check(t, state)
		})
	}
}
