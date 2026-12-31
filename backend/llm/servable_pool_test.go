package llm

import (
	"errors"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// servablePoolFixtureEnv is the cycle 077 composition in
// miniature: retrieval under a derived flag returns exactly
// one station, and a higher-rank exclusion bans it, so the
// servable pool the loop would search is empty while the
// retrieved pool is trainable. The candidates relaxing the
// flag carry the banned station plus seven servable ones, the
// servable minimum of the fixture shape.
func servablePoolFixtureEnv(t *testing.T) (*harnessEnv, []model.Exercise) {
	t.Helper()
	env := durationModeFixtureEnv(t)
	plyo := model.Exercise{
		ID: "plyo-squat", Name: "plyo-squat", Mechanic: "isolation",
		MovementPattern: []string{"Plyometric"},
		PrimaryMuscles:  []string{"glutes"}, Muscles: []string{"glutes"},
		Equipment: []string{"dumbbell"}, Type: "free_weights",
		Mode: "reps", Loadable: true, Difficulty: 50,
		Flags: []string{"plyometric"},
	}
	extra := func(id, muscle string) model.Exercise {
		return model.Exercise{
			ID: id, Name: id, Mechanic: "isolation",
			MovementPattern: []string{"Isolation"},
			PrimaryMuscles:  []string{muscle}, Muscles: []string{muscle},
			Equipment: []string{"dumbbell"}, Type: "free_weights",
			Mode: "either", Loadable: true, Difficulty: 50,
		}
	}
	candidates := append([]model.Exercise{plyo}, env.req.WorkExercises...)
	candidates = append(candidates,
		extra("glute-bridge", "glutes"), extra("dead-bug", "core"))
	env.req.WorkExercises = []model.Exercise{plyo}
	env.req.Flags = []string{"plyometric"}
	env.req.PoolDimensions = []string{"flags"}
	env.req.DerivedPoolDimensions = []string{"flags"}
	env.req.PoolCandidates = func(dimension string) ([]model.Exercise, error) {
		if dimension == "flags" {
			return candidates, nil
		}
		return nil, nil
	}
	env.resolution = resolveElements([]pipeline.ExplicitElement{{
		Kind: "exclusion", Name: "no heavy plyometrics",
		Source: "request", Rank: rankRequest, Matched: true,
		Pattern: "Plyometric",
	}}, env.req, false, nil)
	return env, candidates
}

func bindingCounts(empty *ServablePoolEmptyError) map[string]int {
	counts := make(map[string]int, len(empty.Binding))
	for _, relaxation := range empty.Binding {
		counts[relaxation.Dimension] = relaxation.Count
	}
	return counts
}

// TestServablePoolEmptyRegression is the cycle 077
// single-generation regression, the observed form: servable
// pool 0 under a derived flag plus a higher-rank exclusion.
// Before the fix the loop searched the empty pool to the turn
// cap with no typed error; after, the diagnosis binds
// exclusions and flags with counts under the same servable
// predicates (the flag count excludes the banned station),
// the derived flag is the dimension that drops, and the
// re-retrieved pool serves a draft that validates and
// commits. The declared-flag form of the same shape carries
// no derived dimension to drop.
func TestServablePoolEmptyRegression(t *testing.T) {
	env, candidates := servablePoolFixtureEnv(t)
	if pool := env.shapePoolSize(env.req.Methodology); pool != 0 {
		t.Fatalf("servable pool = %d, want 0 (the observed form)", pool)
	}
	empty, err := env.servablePoolEmpty()
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil {
		t.Fatal("servablePoolEmpty = nil, want the typed diagnosis before the loop")
	}
	counts := bindingCounts(empty)
	if counts["exclusions"] != 1 || counts["flags"] != 7 || len(counts) != 2 {
		t.Errorf("binding = %v, want exclusions 1 and flags 7 (banned station not counted)", empty.Binding)
	}
	if empty.MinPool != 7 {
		t.Errorf("MinPool = %d, want 7 (density band minimum at 35 minutes)", empty.MinPool)
	}
	if len(empty.Derived) != 1 || empty.Derived[0] != "flags" {
		t.Errorf("Derived = %v, want [flags]", empty.Derived)
	}
	if !strings.Contains(empty.Error(), "relaxing flags serves 7") ||
		!strings.Contains(empty.Error(), "servable minimum 7") {
		t.Errorf("Error() = %q, want binding dimensions and minimum named", empty.Error())
	}

	// the derived drop: flags clear, retrieval returns the
	// candidate pool, the exclusion stands, and the session
	// serves from the seven unbanned stations
	env.req.WorkExercises = candidates
	env.req.Flags = nil
	env.req.PoolDimensions = []string{}
	env.req.DerivedPoolDimensions = []string{}
	if empty, err := env.servablePoolEmpty(); err != nil || empty != nil {
		t.Fatalf("after the drop servablePoolEmpty = %v, %v, want nil", empty, err)
	}
	if pool := env.shapePoolSize(env.req.Methodology); pool != 7 {
		t.Fatalf("servable pool after the drop = %d, want 7", pool)
	}
	draft := durationModeFixtureDraft(40)
	block := &draft.Load.Routines[0].Blocks[0]
	block.Repeats = 2
	for _, id := range []string{"glute-bridge", "dead-bug"} {
		draft.Selection.Exercises = append(draft.Selection.Exercises,
			pipeline.SelectedExercise{ExerciseID: id, Phase: "work", Rationale: "station"})
		block.Activities = append(block.Activities, pipeline.ProgrammedActivity{
			ExerciseID: id, Reps: 15, WeightKg: 40, Rest: 10, Modifiers: []string{},
		})
	}
	result := env.validateDraft(draft)
	if !result.Valid || len(result.Violations) != 0 {
		t.Fatalf("served draft violations = %v, want zero", result.Violations)
	}
	stats := harnessStats{ToolCalls: map[string]int{}}
	state := &harnessToolState{env: env, stats: &stats}
	state.execute(ToolCall{Name: "validate", Arguments: draftJSON(t, draft)})
	if _, committed := state.execute(ToolCall{Name: "commit", Arguments: "{}"}); !committed {
		t.Fatal("served draft did not commit through the tool state")
	}

	// the declared form: same shape, no derived dimension, so
	// nothing drops inside the service and the typed error
	// returns for the caller to correct
	declared, _ := servablePoolFixtureEnv(t)
	declared.req.DerivedPoolDimensions = []string{}
	empty, err = declared.servablePoolEmpty()
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil || len(empty.Derived) != 0 || bindingCounts(empty)["flags"] != 7 {
		t.Errorf("declared diagnosis = %+v, want flags binding 7 with no derived dimension", empty)
	}
}

// TestServablePoolEmptyDimensions pins each servable dimension
// binding in isolation, the non-empty small pool that still
// serves, and the candidate-methodology choice.
func TestServablePoolEmptyDimensions(t *testing.T) {
	station := func(env *harnessEnv) {
		env.req.WorkExercises = env.req.WorkExercises[:1]
		env.req.PoolDimensions = []string{}
		env.req.DerivedPoolDimensions = []string{}
		env.req.PoolCandidates = nil
	}
	cases := []struct {
		name  string
		apply func(env *harnessEnv)
		want  string
	}{
		{"contraindications", func(env *harnessEnv) {
			env.effectivePatterns = []string{"hip extension"}
		}, "contraindications"},
		{"avoid", func(env *harnessEnv) {
			env.history.AvoidExercises = []string{"hip-extension"}
		}, "avoid"},
		{"rested", func(env *harnessEnv) {
			env.feedback.rest = map[string]bool{"glutes": true}
		}, "rested"},
		{"subset", func(env *harnessEnv) {
			env.promptConstraints = pipeline.PromptConstraints{
				SubsetMode: "exclusive", SubsetMuscles: []string{"core"},
			}
		}, "subset"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := durationModeFixtureEnv(t)
			station(env)
			tc.apply(env)
			empty, err := env.servablePoolEmpty()
			if err != nil {
				t.Fatal(err)
			}
			if empty == nil || bindingCounts(empty)[tc.want] != 1 || len(empty.Binding) != 1 {
				t.Errorf("diagnosis = %+v, want only %s binding serving 1", empty, tc.want)
			}
		})
	}

	t.Run("small non-empty pool serves", func(t *testing.T) {
		env := durationModeFixtureEnv(t)
		station(env)
		empty, err := env.servablePoolEmpty()
		if err != nil || empty != nil {
			t.Errorf("servablePoolEmpty = %v, %v, want nil below the minimum but non-empty", empty, err)
		}
	})

	t.Run("one candidate methodology serves", func(t *testing.T) {
		env := durationModeFixtureEnv(t)
		station(env)
		mobility := env.req.Methodologies[0]
		mobility.ID = "mobility-rounds"
		work := mobility.GetWork()
		work.MobilityOnly = true
		if err := mobility.SetWork(work); err != nil {
			t.Fatal(err)
		}
		env.req.Methodology = nil
		env.req.Methodologies = []model.Methodology{mobility, env.req.Methodologies[0]}
		empty, err := env.servablePoolEmpty()
		if err != nil || empty != nil {
			t.Errorf("servablePoolEmpty = %v, %v, want nil while one candidate serves", empty, err)
		}
	})

	t.Run("methodology admission binds without candidates", func(t *testing.T) {
		env := durationModeFixtureEnv(t)
		station(env)
		work := env.req.Methodology.GetWork()
		work.MobilityOnly = true
		if err := env.req.Methodology.SetWork(work); err != nil {
			t.Fatal(err)
		}
		env.req.PoolDimensions = []string{"methodology"}
		empty, err := env.servablePoolEmpty()
		if err != nil {
			t.Fatal(err)
		}
		if empty == nil || bindingCounts(empty)["methodology"] != 1 {
			t.Errorf("diagnosis = %+v, want methodology binding serving 1", empty)
		}
	})

	t.Run("legacy dimensions read declared", func(t *testing.T) {
		env, candidates := servablePoolFixtureEnv(t)
		env.req.PoolDimensions = nil
		env.req.DerivedPoolDimensions = nil
		env.req.Methodology = nil
		_ = candidates
		empty, err := env.servablePoolEmpty()
		if err != nil {
			t.Fatal(err)
		}
		if empty == nil || len(empty.Derived) != 0 || bindingCounts(empty)["flags"] != 7 {
			t.Errorf("diagnosis = %+v, want flags binding 7, nothing derived", empty)
		}
	})

	t.Run("candidate failure fails loud", func(t *testing.T) {
		env, _ := servablePoolFixtureEnv(t)
		env.req.PoolCandidates = func(string) ([]model.Exercise, error) {
			return nil, errors.New("catalog unavailable")
		}
		if _, err := env.servablePoolEmpty(); err == nil ||
			!strings.Contains(err.Error(), "catalog unavailable") {
			t.Errorf("err = %v, want the candidate failure wrapped", err)
		}
	})

	t.Run("no single relaxation serves", func(t *testing.T) {
		env := durationModeFixtureEnv(t)
		env.req.WorkExercises = nil
		env.req.PoolDimensions = []string{}
		empty, err := env.servablePoolEmpty()
		if err != nil {
			t.Fatal(err)
		}
		if empty == nil || len(empty.Binding) != 0 ||
			!strings.Contains(empty.Error(), "no single relaxation") {
			t.Errorf("diagnosis = %+v, want the no-relaxation typed error", empty)
		}
	})
}
