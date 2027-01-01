package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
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

// TestServableDropDimension pins the cycle 077 derived drop
// choice: the first derived dimension in declared order whose
// measured relaxation reaches the servable minimum drops; a
// declared dimension and a below-minimum relaxation never do,
// and exclusions or contraindications binding alongside never
// become the drop.
func TestServableDropDimension(t *testing.T) {
	empty := func(binding ...llm.ServablePoolRelaxation) *llm.ServablePoolEmptyError {
		return &llm.ServablePoolEmptyError{Binding: binding, MinPool: 6}
	}
	cases := []struct {
		name    string
		empty   *llm.ServablePoolEmptyError
		derived map[string]bool
		want    string
	}{
		{"derived flags emptied by exclusions", empty(
			llm.ServablePoolRelaxation{Dimension: "exclusions", Count: 1},
			llm.ServablePoolRelaxation{Dimension: "flags", Count: 12},
		), map[string]bool{"flags": true}, "flags"},
		{"declared flags stand", empty(
			llm.ServablePoolRelaxation{Dimension: "exclusions", Count: 1},
			llm.ServablePoolRelaxation{Dimension: "flags", Count: 12},
		), map[string]bool{}, ""},
		{"below the minimum stands", empty(
			llm.ServablePoolRelaxation{Dimension: "flags", Count: 5},
		), map[string]bool{"flags": true}, ""},
		{"declared order wins", empty(
			llm.ServablePoolRelaxation{Dimension: "flags", Count: 12},
			llm.ServablePoolRelaxation{Dimension: "muscles", Count: 8},
		), map[string]bool{"flags": true, "muscles": true}, "muscles"},
		{"contraindications never drop", empty(
			llm.ServablePoolRelaxation{Dimension: "contraindications", Count: 20},
		), map[string]bool{"flags": true}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dimension, count := servableDropDimension(tc.empty, tc.derived)
			if dimension != tc.want {
				t.Fatalf("drop = %q (%d), want %q", dimension, count, tc.want)
			}
			if dimension != "" && count < tc.empty.MinPool {
				t.Errorf("count = %d, want at or above the minimum", count)
			}
		})
	}
}

// TestPoolDimensionLists pins the provenance capture the
// servable-pool diagnosis reads: present dimensions in
// declared order, derived only where derivation filled a
// present dimension.
func TestPoolDimensionLists(t *testing.T) {
	present, derived := poolDimensionLists(
		[]string{"glutes"}, []string{"plyometric"}, "free_weights", "circuit",
		false, true, false, true)
	if strings.Join(present, ",") != "muscles,flags,type,methodology" {
		t.Errorf("present = %v, want every dimension in declared order", present)
	}
	if strings.Join(derived, ",") != "flags,methodology" {
		t.Errorf("derived = %v, want flags and methodology", derived)
	}
	present, derived = poolDimensionLists(nil, nil, "", "", true, true, true, true)
	if len(present) != 0 || len(derived) != 0 {
		t.Errorf("empty combination = %v/%v, want no dimensions", present, derived)
	}
}

// TestBuildPoolTables checks the one builder behind the first
// retrieval and the bounded re-retrieval: validation, weighted,
// mode, muscle, and judge views all read the same pools.
func TestBuildPoolTables(t *testing.T) {
	work := []model.Exercise{
		{ID: "squat", Name: "Squat", Muscles: []string{"quads"}, Mode: "reps", Loadable: true},
		{ID: "hold", Name: "Hold", Muscles: []string{"core"}, Mode: "duration"},
	}
	warmup := []model.Exercise{{ID: "march", Name: "March", Mode: "duration"}}
	catalog := []model.Exercise{{ID: "pin", Name: "Pin", Muscles: []string{"back"}, Mode: "reps", Loadable: true}}
	tables := buildPoolTables(work, warmup, nil, catalog, nil,
		[]model.Modifier{{ID: "tempo"}, {ID: "load", IsWeighted: true}})
	if tables.validExerciseIDs["squat"] == "" || tables.validExerciseIDs["march"] == "" {
		t.Errorf("valid IDs = %v, want work and warmup stations", tables.validExerciseIDs)
	}
	// cycle 083: a pin kept despite missing equipment serves
	// from the element catalog and must validate as served.
	if tables.validExerciseIDs["pin"] == "" || !tables.weightedExerciseIDs["pin"] {
		t.Errorf("catalog pin valid/weighted = %v/%v, want both",
			tables.validExerciseIDs, tables.weightedExerciseIDs)
	}
	if !tables.weightedExerciseIDs["squat"] || tables.weightedExerciseIDs["hold"] {
		t.Errorf("weighted = %v, want only the loadable station", tables.weightedExerciseIDs)
	}
	if tables.exerciseModes["pin"] != "reps" || tables.exerciseMuscles["pin"][0] != "back" {
		t.Errorf("catalog pin mode/muscles = %q/%v, want reps/back",
			tables.exerciseModes["pin"], tables.exerciseMuscles["pin"])
	}
	if len(tables.judgeAvailable) != 2 || tables.judgeExercises["pin"].Name != "Pin" {
		t.Errorf("judge view = %v/%v, want work names and catalog pin",
			tables.judgeAvailable, tables.judgeExercises)
	}
	if !tables.validModifierIDs["tempo"] || !tables.weightedModifierIDs["load"] ||
		!tables.validModifierIDs[WeightModifier] {
		t.Errorf("modifier tables = %v/%v, want tempo, load, and the weight modifier",
			tables.validModifierIDs, tables.weightedModifierIDs)
	}
}

// TestServableDropHelpers pins the cycle 077 drop plumbing:
// each derived dimension clears from the filter state and the
// derivation, the typed error conversion keeps binding and
// minimum, the summary re-sanitizes, and the DAG request
// refresh points at the re-retrieved pool with a fresh resume.
func TestServableDropHelpers(t *testing.T) {
	for _, dimension := range []string{"muscles", "flags", "type", "methodology"} {
		state := poolDropState{
			muscles: []string{"glutes"}, flags: []string{"plyometric"},
			exerciseType: "free_weights", methodology: "circuit",
			methodologyData: &model.Methodology{ID: "circuit"},
			derivedMuscles:  true, derivedFlags: true,
			derivedType: true, derivedMethodology: true,
		}
		derivation := &promptDerivation{}
		derivation.derived.Muscles = []string{"glutes"}
		derivation.derived.Flags = []string{"plyometric"}
		derivation.derived.Type = "free_weights"
		derivation.derived.Methodology = "circuit"
		state.dropDerived(dimension, derivation)
		switch dimension {
		case "muscles":
			if state.muscles != nil || state.derivedMuscles || derivation.derived.Muscles != nil {
				t.Errorf("muscles drop state %+v derived %+v", state, derivation.derived)
			}
		case "flags":
			if state.flags != nil || state.derivedFlags || derivation.derived.Flags != nil {
				t.Errorf("flags drop state %+v derived %+v", state, derivation.derived)
			}
		case "type":
			if state.exerciseType != "" || state.derivedType || derivation.derived.Type != "" {
				t.Errorf("type drop state %+v derived %+v", state, derivation.derived)
			}
		case "methodology":
			if state.methodology != "" || state.methodologyData != nil ||
				state.derivedMethodology || derivation.derived.Methodology != "" {
				t.Errorf("methodology drop state %+v derived %+v", state, derivation.derived)
			}
		}
	}
	state := poolDropState{flags: []string{"plyometric"}, derivedFlags: true}
	state.dropDerived("flags", nil)
	if state.flags != nil || state.derivedFlags {
		t.Errorf("nil derivation drop state %+v, want flags cleared", state)
	}

	converted := poolEmptyFromServable(&llm.ServablePoolEmptyError{
		Binding: []llm.ServablePoolRelaxation{
			{Dimension: "exclusions", Count: 1},
			{Dimension: "flags", Count: 12},
		},
		MinPool: 6, Derived: []string{"flags"},
	}, "circuit", "free_weights", []string{"plyometric"}, []string{"glutes"})
	if converted.MinPool != 6 || len(converted.Binding) != 2 ||
		converted.Binding[1].Dimension != "flags" || converted.Binding[1].Count != 12 ||
		converted.Methodology != "circuit" || converted.Type != "free_weights" {
		t.Errorf("converted = %+v, want binding, minimum, and context kept", converted)
	}

	if got := sanitizeSummaryAfterDrop(nil, nil, nil, nil, "", "", nil, nil, "ask", "prompt"); got != "prompt" {
		t.Errorf("nil derivation prompt = %q, want standing prompt", got)
	}
	derivation := &promptDerivation{}
	derivation.derived.Summary = "Circuit session with plyometric work for glutes."
	got := sanitizeSummaryAfterDrop(derivation, nil, []string{"glutes"}, nil,
		"circuit", "free_weights", nil, nil, "ask", "prompt")
	if got == "" || got == "prompt" {
		t.Errorf("sanitized prompt = %q, want rebuilt retrieval prompt", got)
	}

	req := llm.TrainingGenerationRequest{Resume: &llm.TrainingDAGResume{}}
	work := []model.Exercise{{ID: "squat"}}
	refreshRequestAfterDrop(&req, work, []model.Modifier{{ID: "tempo"}},
		&model.Methodology{ID: "circuit"}, []string{"glutes"}, nil,
		"free_weights", "new prompt", []string{"muscles"}, []string{})
	if len(req.WorkExercises) != 1 || req.WorkExercises[0].ID != "squat" ||
		req.Methodology == nil || req.Methodology.ID != "circuit" ||
		req.UserPrompt != "new prompt" || req.Resume == nil ||
		len(req.PoolDimensions) != 1 || len(req.DerivedPoolDimensions) != 0 {
		t.Errorf("refreshed request = %+v, want re-retrieved pool and standing dimensions", req)
	}
}

// TestPlanServableDrop pins the drop plan decision: a derived
// dimension at the minimum plans with the state cleared, a
// declared dimension and a spent bound plan nothing, and the
// pool-derived refresh rebuilds modifiers and tables together.
func TestPlanServableDrop(t *testing.T) {
	state := poolDropState{
		muscles: []string{"glutes"}, flags: []string{"plyometric"},
		exerciseType: "free_weights", methodology: "circuit",
		derivedFlags: true,
	}
	empty := &llm.ServablePoolEmptyError{
		Binding: []llm.ServablePoolRelaxation{
			{Dimension: "exclusions", Count: 1},
			{Dimension: "flags", Count: 12},
		},
		MinPool: 6, Derived: []string{"flags"},
	}
	plan, planned := planServableDrop(empty, state, nil, nil, nil, nil, "ask", "prompt", 0)
	if !planned || plan.dimension != "flags" || plan.count != 12 ||
		plan.state.flags != nil || plan.state.derivedFlags || plan.prompt != "prompt" {
		t.Errorf("plan = %+v planned %v, want flags drop planned", plan, planned)
	}
	declared := state
	declared.derivedFlags = false
	if _, planned := planServableDrop(empty, declared, nil, nil, nil, nil, "ask", "prompt", 0); planned {
		t.Error("declared flags planned a drop, want typed error instead")
	}
	if _, planned := planServableDrop(empty, state, nil, nil, nil, nil, "ask", "prompt", 4); planned {
		t.Error("spent bound planned a drop, want typed error instead")
	}

	work := []model.Exercise{{ID: "squat", Name: "Squat", Muscles: []string{"quads"}, Mode: "reps", Loadable: true}}
	tables, modifiers, llmModifiers := refreshPoolDerived(work, nil, nil, nil, nil,
		[]model.Modifier{{ID: WeightModifier, IsWeighted: true, Patterns: []string{"squat"}}, {ID: "tempo", Patterns: []string{"squat"}}})
	if tables.validExerciseIDs["squat"] == "" || len(modifiers) == 0 {
		t.Errorf("refresh tables/modifiers = %v/%v, want squat valid with modifiers", tables, modifiers)
	}
	for _, modifier := range llmModifiers {
		if modifier.ID == WeightModifier {
			t.Error("llm modifiers carry the weight modifier, want stripped")
		}
	}
}

// TestRunServableDrop pins the applied drop: a trainable
// re-retrieval refreshes pool, tables, and request; an empty
// re-retrieval returns the typed diagnosis; retrieval and
// diagnosis failures fail loud.
func TestRunServableDrop(t *testing.T) {
	plan := servableDropPlan{
		dimension: "flags", count: 12, prompt: "new prompt",
		state: poolDropState{
			muscles: []string{"glutes"}, exerciseType: "free_weights",
			methodology: "circuit",
		},
	}
	work := []model.Exercise{{ID: "squat", Name: "Squat", Muscles: []string{"quads"}, Mode: "reps", Loadable: true}}
	req := &llm.TrainingGenerationRequest{}
	retry, poolEmpty, err := runServableDrop(plan,
		func() ([]model.Exercise, error) { return work, nil },
		func() ([]rag.PoolRelaxation, error) { return nil, nil },
		nil, nil, nil, nil, nil, nil, nil, req, 6)
	if err != nil || poolEmpty != nil {
		t.Fatalf("runServableDrop = %v/%v, want retry state", poolEmpty, err)
	}
	if len(retry.work) != 1 || retry.tables.validExerciseIDs["squat"] == "" ||
		len(req.WorkExercises) != 1 || req.UserPrompt != "new prompt" ||
		len(retry.present) != 3 || len(retry.derived) != 0 {
		t.Errorf("retry = %+v req %+v, want refreshed pool and request", retry, req)
	}

	_, poolEmpty, err = runServableDrop(plan,
		func() ([]model.Exercise, error) { return nil, nil },
		func() ([]rag.PoolRelaxation, error) {
			return []rag.PoolRelaxation{{Dimension: "muscles", Count: 41}}, nil
		},
		nil, nil, nil, nil, nil, nil, nil, &llm.TrainingGenerationRequest{}, 7)
	if err != nil || poolEmpty == nil || poolEmpty.MinPool != 7 ||
		len(poolEmpty.Binding) != 1 || poolEmpty.Binding[0].Count != 41 {
		t.Errorf("empty re-retrieval = %+v/%v, want typed diagnosis with minimum", poolEmpty, err)
	}

	if _, _, err := runServableDrop(plan,
		func() ([]model.Exercise, error) { return nil, errors.New("retrieval down") },
		func() ([]rag.PoolRelaxation, error) { return nil, nil },
		nil, nil, nil, nil, nil, nil, nil, &llm.TrainingGenerationRequest{}, 6); err == nil {
		t.Error("retrieval failure swallowed, want fail loud")
	}
	if _, _, err := runServableDrop(plan,
		func() ([]model.Exercise, error) { return nil, nil },
		func() ([]rag.PoolRelaxation, error) { return nil, errors.New("diagnosis down") },
		nil, nil, nil, nil, nil, nil, nil, &llm.TrainingGenerationRequest{}, 6); err == nil {
		t.Error("diagnosis failure swallowed, want fail loud")
	}
}

// TestServableDropDecision pins the correction choice: a
// derived dimension at the minimum plans the drop, a declared
// one returns the typed error with binding and context.
func TestServableDropDecision(t *testing.T) {
	empty := &llm.ServablePoolEmptyError{
		Binding: []llm.ServablePoolRelaxation{
			{Dimension: "exclusions", Count: 1},
			{Dimension: "flags", Count: 12},
		},
		MinPool: 6, Derived: []string{"flags"},
	}
	state := poolDropState{
		muscles: []string{"glutes"}, flags: []string{"plyometric"},
		exerciseType: "free_weights", methodology: "circuit",
		derivedFlags: true,
	}
	plan, typed := servableDropDecision(empty, state, nil, nil, nil, nil, "ask", "prompt", 0)
	if typed != nil || plan.dimension != "flags" || plan.state.flags != nil {
		t.Errorf("decision = %+v/%v, want flags drop planned", plan, typed)
	}
	state.derivedFlags = false
	plan, typed = servableDropDecision(empty, state, nil, nil, nil, nil, "ask", "prompt", 0)
	if typed == nil || plan.dimension != "" || typed.MinPool != 6 ||
		len(typed.Binding) != 2 || typed.Methodology != "circuit" ||
		typed.Type != "free_weights" || len(typed.Flags) != 1 {
		t.Errorf("decision = %+v/%+v, want typed pool-empty with context", plan, typed)
	}
}

// TestPoolCandidatesFunc checks the candidate source reads the
// live filter state: relaxing flags serves the typed pool,
// and clearing the flag variable changes the next count.
func TestPoolCandidatesFunc(t *testing.T) {
	knowledge := setupCoverageKnowledge(t)
	seedTypedExercises(t, knowledge)
	restore := database.Knowledge
	database.Knowledge = knowledge
	t.Cleanup(func() {
		database.Knowledge = restore
		if sqlDB, err := knowledge.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	var methodologyData *model.Methodology
	exerciseType := "free_weights"
	flags := []string{"plyometric"}
	var muscles, recency []string
	candidates := poolCandidatesFunc(nil, &methodologyData, &exerciseType,
		&flags, &muscles, &recency, nil, 0)
	relaxed, err := candidates("flags")
	if err != nil {
		t.Fatal(err)
	}
	if len(relaxed) != 2 {
		t.Errorf("relaxing flags candidates = %d, want the two free-weights stations", len(relaxed))
	}
	standing, err := candidates("")
	if err != nil {
		t.Fatal(err)
	}
	if len(standing) != 0 {
		t.Errorf("standing candidates = %d, want none under the flag", len(standing))
	}
	flags = nil
	methodologyData = &model.Methodology{ID: "circuit"}
	standing, err = candidates("")
	if err != nil {
		t.Fatal(err)
	}
	if len(standing) != 2 {
		t.Errorf("after clearing flags candidates = %d, want the live state read", len(standing))
	}
}

// TestPoolDropStateValues reads the filter state back after a
// planned drop, provenance included.
func TestPoolDropStateValues(t *testing.T) {
	state := poolDropState{
		muscles: []string{"glutes"}, exerciseType: "free_weights",
		methodology: "circuit", methodologyData: &model.Methodology{ID: "circuit"},
		derivedMuscles: true, derivedMethodology: true,
	}
	muscles, flags, exerciseType, methodology, data,
		derivedMuscles, derivedFlags, derivedType, derivedMethodology := state.values()
	if len(muscles) != 1 || flags != nil || exerciseType != "free_weights" ||
		methodology != "circuit" || data == nil || data.ID != "circuit" ||
		!derivedMuscles || derivedFlags || derivedType || !derivedMethodology {
		t.Errorf("values = %v %v %q %q %v %v %v %v %v, want state read back",
			muscles, flags, exerciseType, methodology, data,
			derivedMuscles, derivedFlags, derivedType, derivedMethodology)
	}
}

// TestServableDropDecisionBound pins the correction choice at
// the drop bound: a derived dimension at the minimum still
// returns the typed error once the bound is spent.
func TestServableDropDecisionBound(t *testing.T) {
	empty := &llm.ServablePoolEmptyError{
		Binding: []llm.ServablePoolRelaxation{
			{Dimension: "flags", Count: 12},
		},
		MinPool: 6,
	}
	state := poolDropState{flags: []string{"plyometric"}, derivedFlags: true}
	plan, typed := servableDropDecision(empty, state, nil, nil, nil, nil, "ask", "prompt", 4)
	if plan.dimension != "" || typed == nil || typed.MinPool != 6 {
		t.Errorf("bound decision = %+v/%+v, want typed error at the bound", plan, typed)
	}
}
