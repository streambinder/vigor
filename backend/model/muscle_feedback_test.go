package model

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

func TestNormalizeMuscleChallenge(t *testing.T) {
	if got, err := NormalizeMuscleChallenge(nil); got != nil || err != nil {
		t.Fatalf("nil challenge = %v, %v; want nil, nil", got, err)
	}

	got, err := NormalizeMuscleChallenge(map[string]int{
		"chest": 0,
		"back":  1,
		"legs":  2,
	})
	if err != nil {
		t.Fatalf("NormalizeMuscleChallenge: %v", err)
	}
	want := map[string]int{"chest": 0, "legs": 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("deviation-only challenge = %v, want %v", got, want)
	}

	got, err = NormalizeMuscleChallenge(map[string]int{"core": 1})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("all-neutral challenge = %v, %v; want empty non-nil map", got, err)
	}

	for name, challenge := range map[string]map[string]int{
		"unknown muscle": {"quads": 0},
		"value below":    {"chest": -1},
		"value above":    {"chest": 3},
	} {
		if _, err := NormalizeMuscleChallenge(challenge); !errors.Is(err, ErrInvalidMuscleFeedback) {
			t.Errorf("%s error = %v, want ErrInvalidMuscleFeedback", name, err)
		}
	}
}

func TestNormalizeMuscleList(t *testing.T) {
	if got, err := NormalizeMuscleList(nil); got != nil || err != nil {
		t.Fatalf("nil list = %v, %v; want nil, nil", got, err)
	}

	got, err := NormalizeMuscleList([]string{"legs", "chest", "legs", "core"})
	if err != nil {
		t.Fatalf("NormalizeMuscleList: %v", err)
	}
	want := []string{"chest", "core", "legs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized list = %v, want %v", got, want)
	}

	got, err = NormalizeMuscleList([]string{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty list = %v, %v; want empty non-nil list", got, err)
	}

	if _, err := NormalizeMuscleList([]string{"chest", "quads"}); !errors.Is(err, ErrInvalidMuscleFeedback) {
		t.Fatalf("unknown muscle error = %v, want ErrInvalidMuscleFeedback", err)
	}
	for _, muscle := range MuscleGroups {
		if !ValidMuscleGroup(muscle) {
			t.Errorf("ValidMuscleGroup(%q) = false", muscle)
		}
	}
	if ValidMuscleGroup("quads") {
		t.Error("ValidMuscleGroup(quads) = true, want false")
	}
}

func TestTrainingCloneClearsStillSoreMuscles(t *testing.T) {
	original := Training{
		ID:               uuid.New(),
		UserID:           uuid.New(),
		StillSoreMuscles: datatypes.NewJSONType([]string{"legs"}),
	}
	clone := original.Clone(uuid.New())
	if got := clone.StillSoreMuscles.Data(); len(got) != 0 {
		t.Fatalf("clone still-sore muscles = %v, want none", got)
	}
	if got := original.StillSoreMuscles.Data(); !reflect.DeepEqual(got, []string{"legs"}) {
		t.Fatalf("original still-sore muscles = %v, want [legs]", got)
	}
}

func TestTrainingFeedbackAccessors(t *testing.T) {
	feedback := TrainingFeedback{
		MuscleChallenge:  datatypes.NewJSONType(map[string]int{"chest": 0}),
		JointPainMuscles: datatypes.NewJSONType([]string{"shoulders"}),
	}
	if got := feedback.Challenge(); !reflect.DeepEqual(got, map[string]int{"chest": 0}) {
		t.Fatalf("Challenge() = %v", got)
	}
	if got := feedback.JointPain(); !reflect.DeepEqual(got, []string{"shoulders"}) {
		t.Fatalf("JointPain() = %v", got)
	}
}
