package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/llm"
)

// The per-gym prompt (cycle 022, R1/R7): stored on create, editable
// and deletable on update, rejected over the 500-rune cap on save.
func TestGymPromptSaveValidation(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "gym-prompt@example.com", "")

	gymID := uuid.New()
	if err := db.Exec(`INSERT INTO gyms (id, user_id, name, equipment, prompt) VALUES (?, ?, 'Prompt Gym', '{dumbbell}', '')`,
		gymID.String(), userID.String()).Error; err != nil {
		t.Fatalf("seed gym: %v", err)
	}

	prompt := "Start every workout with 5 minutes on the treadmill."
	updated, err := UpdateGym(userID, gymID, UpdateGymParams{Prompt: &prompt})
	if err != nil || updated.Prompt != prompt {
		t.Fatalf("UpdateGym prompt = %+v, %v", updated, err)
	}
	got, err := GetGym(userID, gymID)
	if err != nil || got.Prompt != prompt {
		t.Fatalf("GetGym prompt = %q, %v", got.Prompt, err)
	}

	empty := ""
	updated, err = UpdateGym(userID, gymID, UpdateGymParams{Prompt: &empty})
	if err != nil || updated.Prompt != "" {
		t.Fatalf("UpdateGym delete prompt = %+v, %v", updated, err)
	}

	overCap := strings.Repeat("à", MaxGymPromptLength+1)
	if _, err := UpdateGym(userID, gymID, UpdateGymParams{Prompt: &overCap}); !errors.Is(err, ErrGymPromptTooLong) {
		t.Fatalf("UpdateGym over-cap err = %v, want ErrGymPromptTooLong", err)
	}
	if _, err := CreateGym(userID, "Over Cap", nil, nil, overCap); !errors.Is(err, ErrGymPromptTooLong) {
		t.Fatalf("CreateGym over-cap err = %v, want ErrGymPromptTooLong", err)
	}
	atCap := strings.Repeat("à", MaxGymPromptLength)
	if err := validateGymPrompt(atCap); err != nil {
		t.Fatalf("validateGymPrompt at cap = %v", err)
	}
}

// Composition (cycle 022, R2): a gym-only prompt still derives and
// generates; the per-generation opt-out suppresses the gym part.
func TestGenerateTrainingGymPromptComposition(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledgeMode(t, true)
	userID := seedCoverageUser(t, db, "gym-compose@example.com", "")
	gymID := uuid.New()
	if err := db.Exec(`INSERT INTO gyms (id, user_id, name, equipment, prompt) VALUES (?, ?, 'HQ', '{dumbbell}', 'start with 5 minutes on the treadmill')`,
		gymID.String(), userID.String()).Error; err != nil {
		t.Fatal(err)
	}
	training, err := GenerateTraining(context.Background(), userID, 30, nil, gymID.String(), "",
		nil, false, "strength", nil, []string{"quads"}, nil, "", nil, false, false, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining gym prompt: %v", err)
	}
	if training.GymID == nil || *training.GymID != gymID {
		t.Fatalf("gym not attached: %+v", training.GymID)
	}
	// a named exercise in the request resolves against the catalog
	// and joins the work pool when servable
	named, err := GenerateTraining(context.Background(), userID, 30, nil, gymID.String(),
		"include squat and deadlift today",
		nil, false, "strength", nil, []string{"quads"}, nil, "", nil, false, false, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining named exercise: %v", err)
	}
	if named.ID == uuid.Nil {
		t.Fatal("named-exercise generation returned no training")
	}
	optedOut, err := GenerateTraining(context.Background(), userID, 30, nil, gymID.String(), "",
		nil, false, "strength", nil, []string{"quads"}, nil, "", nil, true, false, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining opt-out: %v", err)
	}
	if optedOut.ID == uuid.Nil {
		t.Fatal("opt-out generation returned no training")
	}
}

func TestGymPromptDerivationAndGuards(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "gym-derive@example.com", "")

	derivation, err := derivePromptParams(context.Background(), "",
		"start with 5 minutes on the treadmill", nil, llm.DeclaredParams{}, nil)
	if err != nil {
		t.Fatalf("derivePromptParams gym only: %v", err)
	}
	if derivation == nil {
		t.Fatal("gym-only derivation returned nothing")
	}

	if _, err := GenerateTraining(context.Background(), userID, 30, nil, "not-a-uuid", "",
		nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC, nil); err == nil {
		t.Fatal("invalid gym ID must fail")
	}
	if _, err := GenerateTraining(context.Background(), userID, 30, nil, uuid.NewString(), "",
		nil, false, "", nil, nil, nil, "", nil, false, false, nil, time.UTC, nil); err == nil {
		t.Fatal("unknown gym must fail")
	}
}

// TestGenerateTrainingStickyPromptComposition arms the sticky
// check: the stored default prompt composes server-side into
// the request part ahead of today's custom prompt, the opt-out
// excludes it for one generation, and an empty custom prompt
// still carries the sticky part alone.
func TestGenerateTrainingStickyPromptComposition(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledgeMode(t, true)
	userID := seedCoverageUser(t, db, "sticky-compose@example.com", "")
	if err := db.Exec(`UPDATE profiles SET prompt = ? WHERE user_id = ?`,
		"avoid high-impact jumps", userID.String()).Error; err != nil {
		t.Fatal(err)
	}

	training, err := GenerateTraining(context.Background(), userID, 30, nil, "",
		"focus on legs", nil, false, "strength", nil, []string{"quads"}, nil, "", nil, false, false, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining sticky on: %v", err)
	}
	if training.Request != "avoid high-impact jumps\n\nfocus on legs" {
		t.Errorf("request = %q, want the sticky part ahead of the custom prompt", training.Request)
	}

	optedOut, err := GenerateTraining(context.Background(), userID, 30, nil, "",
		"focus on legs", nil, false, "strength", nil, []string{"quads"}, nil, "", nil, false, true, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining sticky opt-out: %v", err)
	}
	if optedOut.Request != "focus on legs" {
		t.Errorf("opt-out request = %q, want the custom prompt alone", optedOut.Request)
	}

	stickyOnly, err := GenerateTraining(context.Background(), userID, 30, nil, "",
		"", nil, false, "strength", nil, []string{"quads"}, nil, "", nil, false, false, nil, time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining sticky only: %v", err)
	}
	if stickyOnly.Request != "avoid high-impact jumps" {
		t.Errorf("sticky-only request = %q, want the stored prompt alone", stickyOnly.Request)
	}
}

// TestComposeStickyPrompt pins the composition the modal
// pre-fill used to produce, part by part.
func TestComposeStickyPrompt(t *testing.T) {
	cases := []struct{ sticky, custom, want string }{
		{"", "", ""},
		{"sticky", "", "sticky"},
		{"", "custom", "custom"},
		{" sticky ", " custom ", "sticky\n\ncustom"},
	}
	for _, tc := range cases {
		if got := composeStickyPrompt(tc.sticky, tc.custom); got != tc.want {
			t.Errorf("composeStickyPrompt(%q, %q) = %q, want %q", tc.sticky, tc.custom, got, tc.want)
		}
	}
}
