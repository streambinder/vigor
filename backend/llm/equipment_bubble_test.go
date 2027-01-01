package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Cycle 083 regression cells, single generation each: the
// explicit choice wins over equipment and bubbles up; the
// gym-source standing instruction substitutes with the missing
// equipment and the replacement named; equipment present
// bubbles nothing.

func bubbleCatalog() (pool, catalog []model.Exercise) {
	barbellPress := model.Exercise{
		ID: "barbell-press", Name: "Barbell Press", Equipment: []string{"barbell"},
		Type: "free_weights", MovementPattern: []string{"Push"},
		PrimaryMuscles: []string{"shoulders"}, Mode: "reps",
	}
	dumbbellPress := model.Exercise{
		ID: "dumbbell-press", Name: "Dumbbell Press", Equipment: []string{"dumbbell"},
		Type: "free_weights", MovementPattern: []string{"Push"},
		PrimaryMuscles: []string{"shoulders"}, Mode: "reps",
	}
	return []model.Exercise{dumbbellPress}, []model.Exercise{barbellPress, dumbbellPress}
}

func TestRequestPinKeptDespiteMissingEquipment(t *testing.T) {
	pool, catalog := bubbleCatalog()
	req := TrainingGenerationRequest{
		WorkExercises: pool, ElementCatalog: catalog,
		EquipmentIDs: []string{"dumbbell"},
	}
	element := pipeline.ExplicitElement{
		Kind: "exercise", Mention: "barbell press", Name: "Barbell Press",
		ExerciseID: "barbell-press", Source: "request", Rank: rankRequest, Matched: true,
	}
	resolution := resolveElements([]pipeline.ExplicitElement{element}, req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != "barbell-press" {
		t.Fatalf("pins = %+v, want the asked exercise kept", resolution.pins)
	}
	if len(resolution.conflicts) != 1 {
		t.Fatalf("conflicts = %+v, want one equipment record", resolution.conflicts)
	}
	record := resolution.conflicts[0]
	if record.Opponent != "equipment" || record.Winner != "prompt" ||
		record.Source != "request" || record.Rank != rankRequest ||
		len(record.MissingEquipment) != 1 || record.MissingEquipment[0] != "barbell" {
		t.Errorf("record = %+v, want equipment/prompt with barbell missing", record)
	}
	line := conflictCopyLine(resolution.conflicts, "italian")
	if !strings.Contains(line, "Hai chiesto esplicitamente barbell press") ||
		!strings.Contains(line, "resta anche se manca barbell") {
		t.Errorf("line = %q, want the kept bubble-up sentence", line)
	}
	english := conflictCopyLine(resolution.conflicts, "english")
	if !strings.Contains(english, "it stays even though barbell is missing") {
		t.Errorf("english line = %q", english)
	}
}

func TestExplicitProgramPinKeptBubble(t *testing.T) {
	pool, catalog := bubbleCatalog()
	req := TrainingGenerationRequest{
		WorkExercises: pool, ElementCatalog: catalog,
		PinnedExercises: []model.Exercise{catalog[0]},
		EquipmentIDs:    []string{"dumbbell"},
	}
	resolution := resolveElements(nil, req, true, nil)
	if len(resolution.conflicts) != 1 {
		t.Fatalf("conflicts = %+v, want one equipment record", resolution.conflicts)
	}
	record := resolution.conflicts[0]
	if record.Opponent != "equipment" || record.Winner != "prompt" ||
		record.Rank != 3 || record.ExerciseID != "barbell-press" ||
		len(record.MissingEquipment) != 1 {
		t.Errorf("record = %+v, want rank-3 kept record", record)
	}
	line := conflictCopyLine(resolution.conflicts, "italian")
	if !strings.Contains(line, "Barbell Press") || !strings.Contains(line, "manca barbell") {
		t.Errorf("line = %q, want the kept bubble-up sentence", line)
	}
}

func TestGymPinSubstitutedNamed(t *testing.T) {
	pool, catalog := bubbleCatalog()
	req := TrainingGenerationRequest{
		WorkExercises: pool, ElementCatalog: catalog,
		EquipmentIDs: []string{"dumbbell"},
	}
	element := pipeline.ExplicitElement{
		Kind: "exercise", Mention: "barbell press", Name: "Barbell Press",
		ExerciseID: "barbell-press", Source: "gym", Rank: rankGym, Matched: true,
	}
	resolution := resolveElements([]pipeline.ExplicitElement{element}, req, false, nil)
	if len(resolution.pins) != 1 || resolution.pins[0].exercise.ID != "dumbbell-press" {
		t.Fatalf("pins = %+v, want the substitute pinned", resolution.pins)
	}
	if len(resolution.conflicts) != 1 {
		t.Fatalf("conflicts = %+v, want one hard-floor record", resolution.conflicts)
	}
	record := resolution.conflicts[0]
	if record.Winner != "hard_floor" || record.ReplacementID != "dumbbell-press" ||
		record.ReplacementName != "Dumbbell Press" ||
		len(record.MissingEquipment) != 1 || record.MissingEquipment[0] != "barbell" {
		t.Errorf("record = %+v, want enriched substitution record", record)
	}
	line := conflictCopyLine(resolution.conflicts, "italian")
	if !strings.Contains(line, "manca barbell") ||
		!strings.Contains(line, "sostituito con Dumbbell Press") ||
		!strings.Contains(line, "scelta dell'engine su indicazione della palestra") {
		t.Errorf("line = %q, want named substitution with engine attribution", line)
	}
}

func TestEquipmentPresentNoBubble(t *testing.T) {
	pool, catalog := bubbleCatalog()
	pool = catalog
	req := TrainingGenerationRequest{
		WorkExercises: pool, ElementCatalog: catalog,
		PinnedExercises: []model.Exercise{catalog[0]},
		EquipmentIDs:    []string{"barbell", "dumbbell"},
	}
	element := pipeline.ExplicitElement{
		Kind: "exercise", Mention: "barbell press", Name: "Barbell Press",
		ExerciseID: "barbell-press", Source: "request", Rank: rankRequest, Matched: true,
	}
	resolution := resolveElements([]pipeline.ExplicitElement{element}, req, false, nil)
	if len(resolution.conflicts) != 0 {
		t.Errorf("conflicts = %+v, want no false bubble", resolution.conflicts)
	}
	explicit := resolveElements(nil, req, true, nil)
	if len(explicit.conflicts) != 0 {
		t.Errorf("explicit conflicts = %+v, want no false bubble", explicit.conflicts)
	}
	// an empty declared list is unrestricted: no claim.
	req.EquipmentIDs = nil
	req.WorkExercises = pool[:1]
	unrestricted := resolveElements([]pipeline.ExplicitElement{element}, req, false, nil)
	for _, record := range unrestricted.conflicts {
		if record.Opponent == "equipment" && record.Winner == "prompt" {
			t.Errorf("unrestricted record = %+v, want no missing claim", record)
		}
	}
}

// The gate exempts a request-rank pin from the equipment
// check (cycle 083); a gym-rank pin keeps the check.
func TestGateRequestPinEquipmentExemption(t *testing.T) {
	in := judgeFixtureInput()
	in.EquipmentIDs = []string{"dumbbell"}
	in.Elements = []pipeline.ExplicitElement{{
		Kind: "exercise", Name: "Barbell Deadlift", ExerciseID: "barbell-deadlift",
		Source: "request", Rank: rankRequest, Matched: true,
	}}
	if gate := DeterministicGate(in); !gate.Passed {
		t.Errorf("request pin gate = %+v, want pass", gate)
	}
	in.Elements[0].Source = "gym"
	in.Elements[0].Rank = rankGym
	if gate := DeterministicGate(in); gate.Passed {
		t.Errorf("gym pin gate = %+v, want equipment violation", gate)
	}
}
