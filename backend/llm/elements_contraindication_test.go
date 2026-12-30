package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Cycle 059 fixtures, in the day-13 shape: the element correlated
// to a catalog exercise the servable pool does not carry, and the
// first same-muscle pool candidate carries the contraindicated
// tag. Names are fixtures; the tag is canonical data.
func contraindicationSubstituteFixture() (wanted, tagged, safe model.Exercise) {
	wanted = model.Exercise{
		ID: "wanted-core", Name: "Wanted Core",
		MovementPattern: []string{"Core"}, PrimaryMuscles: []string{"core"},
		Muscles: []string{"core"}, Mode: "reps",
	}
	tagged = model.Exercise{
		ID: "tagged-crunch", Name: "Tagged Crunch",
		MovementPattern: []string{"Core"}, PrimaryMuscles: []string{"core"},
		Muscles: []string{"core"}, Mode: "reps",
		Patterns: []string{"deep-spinal-flexion"},
	}
	safe = model.Exercise{
		ID: "safe-core", Name: "Safe Core",
		MovementPattern: []string{"Core"}, PrimaryMuscles: []string{"core"},
		Muscles: []string{"core"}, Mode: "reps",
	}
	return wanted, tagged, safe
}

func substituteElement(kind string) pipeline.ExplicitElement {
	return pipeline.ExplicitElement{
		Kind: kind, Mention: "light core work", Name: "Wanted Core",
		ExerciseID: "wanted-core", Source: "request", Rank: rankRequest,
		Matched: true,
	}
}

// A finisher substitute never matches a contraindicated pattern,
// and the recorded element carries the substitute identity the
// gate reads. Before cycle 059 the tagged candidate pinned, the
// finisher kind rewrite lost the identity in the recorded
// elements, and the gate rejected the restored pin on every
// retry.
func TestSubstitutePinSkipsContraindicatedAndBindsIdentity(t *testing.T) {
	wanted, tagged, safe := contraindicationSubstituteFixture()
	patterns := []string{"deep spinal flexion", "neck loading", "spinal extension"}
	for _, kind := range []string{"finisher", "exercise", "opener"} {
		req := TrainingGenerationRequest{
			WorkExercises:  []model.Exercise{tagged, safe},
			ElementCatalog: []model.Exercise{wanted, tagged, safe},
		}
		resolution := resolveElements(
			[]pipeline.ExplicitElement{substituteElement(kind)}, req, false, patterns)
		if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != safe.ID {
			t.Fatalf("%s pins = %+v, want the safe substitute", kind, resolution.pins)
		}
		if len(resolution.elements) != 1 ||
			resolution.elements[0].ExerciseID != safe.ID {
			t.Fatalf("%s elements = %+v, want the substitute identity bound",
				kind, resolution.elements)
		}
		// the gate reads the recorded elements: the bound pin is
		// exempt, and no contraindicated exercise is served. An
		// opener substitute opens alone at the asked minutes.
		activity := model.Activity{ExerciseID: safe.ID, Reps: 10}
		repeats := 3
		if kind == "opener" {
			activity = model.Activity{ExerciseID: safe.ID, Duration: 300}
			repeats = 1
		}
		gate := DeterministicGate(JudgeInput{
			Training: &model.Training{Routines: []model.Routine{{
				Type: "work",
				Blocks: []model.Block{{
					Repeats:    repeats,
					Activities: []model.Activity{activity},
				}},
			}}},
			Exercises:               map[string]model.Exercise{safe.ID: safe, tagged.ID: tagged},
			Elements:                resolution.elements,
			ContraindicatedPatterns: patterns,
		})
		if !gate.Passed {
			t.Errorf("%s gate = %+v, want pass", kind, gate)
		}
	}
}

// With no safe substitute the element degrades on the record:
// no pin, and the hard-floor reason names the contraindication.
func TestSubstitutePinNoSafeCandidateDegradesOnRecord(t *testing.T) {
	wanted, tagged, _ := contraindicationSubstituteFixture()
	req := TrainingGenerationRequest{
		WorkExercises:  []model.Exercise{tagged},
		ElementCatalog: []model.Exercise{wanted, tagged},
	}
	resolution := resolveElements(
		[]pipeline.ExplicitElement{substituteElement("finisher")}, req, false,
		[]string{"deep spinal flexion"})
	if len(resolution.pins) != 0 {
		t.Fatalf("pins = %+v, want none without a safe substitute", resolution.pins)
	}
	if len(resolution.conflicts) != 1 ||
		!strings.Contains(resolution.conflicts[0].Reason,
			"no safe substitute under the contraindicated patterns") {
		t.Errorf("conflicts = %+v, want the contraindication named", resolution.conflicts)
	}
}

// Without patterns in force substitution is unchanged: the first
// same-muscle, same-pattern candidate pins.
func TestSubstitutePinWithoutPatternsUnchanged(t *testing.T) {
	wanted, tagged, safe := contraindicationSubstituteFixture()
	req := TrainingGenerationRequest{
		WorkExercises:  []model.Exercise{tagged, safe},
		ElementCatalog: []model.Exercise{wanted, tagged, safe},
	}
	resolution := resolveElements(
		[]pipeline.ExplicitElement{substituteElement("finisher")}, req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != tagged.ID {
		t.Errorf("pins = %+v, want the first candidate without patterns", resolution.pins)
	}
	if resolution.elements[0].ExerciseID != tagged.ID {
		t.Errorf("elements = %+v, want the substitute identity bound", resolution.elements)
	}
}

// A directly named servable exercise keeps its precedence over
// the contraindication filter, identity bound, gate exempt. Only
// the code-chosen substitute loses the override.
func TestNamedContraindicatedPinKeepsPrecedence(t *testing.T) {
	_, tagged, _ := contraindicationSubstituteFixture()
	patterns := []string{"deep spinal flexion"}
	element := pipeline.ExplicitElement{
		Kind: "exercise", Mention: "tagged crunch", Name: tagged.Name,
		ExerciseID: tagged.ID, Source: "request", Rank: rankRequest, Matched: true,
	}
	req := TrainingGenerationRequest{
		WorkExercises:  []model.Exercise{tagged},
		ElementCatalog: []model.Exercise{tagged},
	}
	resolution := resolveElements(
		[]pipeline.ExplicitElement{element}, req, false, patterns)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != tagged.ID {
		t.Fatalf("pins = %+v, want the named pin to stand", resolution.pins)
	}
	if resolution.elements[0].ExerciseID != tagged.ID {
		t.Fatalf("elements = %+v, want the named identity bound", resolution.elements)
	}
	gate := DeterministicGate(JudgeInput{
		Training: &model.Training{Routines: []model.Routine{{
			Type: "work",
			Blocks: []model.Block{{
				Repeats:    3,
				Activities: []model.Activity{{ExerciseID: tagged.ID, Reps: 10}},
			}},
		}}},
		Exercises:               map[string]model.Exercise{tagged.ID: tagged},
		Elements:                resolution.elements,
		ContraindicatedPatterns: patterns,
	})
	if !gate.Passed {
		t.Errorf("gate = %+v, want the named pin exempt", gate)
	}
}

// A demoted second opener carries a rewritten kind; its recorded
// element still binds the pinned identity by index.
func TestDemotedOpenerBindsIdentity(t *testing.T) {
	first := model.Exercise{
		ID: "opener-a", Name: "Opener A", MovementPattern: []string{"Cardio"},
		PrimaryMuscles: []string{"legs"}, Muscles: []string{"legs"}, Mode: "duration",
	}
	second := model.Exercise{
		ID: "opener-b", Name: "Opener B", MovementPattern: []string{"Cardio"},
		PrimaryMuscles: []string{"legs"}, Muscles: []string{"legs"}, Mode: "duration",
	}
	elements := []pipeline.ExplicitElement{
		{
			Kind: "opener", Mention: "machine a", Name: first.Name,
			ExerciseID: first.ID, Source: "request", Rank: rankRequest,
			Minutes: 5, Matched: true,
		},
		{
			Kind: "opener", Mention: "machine b", Name: second.Name,
			ExerciseID: second.ID, Source: "request", Rank: rankRequest,
			Minutes: 5, Matched: true,
		},
	}
	req := TrainingGenerationRequest{
		WorkExercises:  []model.Exercise{first, second},
		ElementCatalog: []model.Exercise{first, second},
	}
	resolution := resolveElements(elements, req, false, nil)
	if len(resolution.pins) != 2 {
		t.Fatalf("pins = %+v, want opener and demoted opener", resolution.pins)
	}
	if resolution.elements[0].ExerciseID != first.ID ||
		resolution.elements[1].ExerciseID != second.ID {
		t.Errorf("elements = %+v, want both identities bound", resolution.elements)
	}
}
