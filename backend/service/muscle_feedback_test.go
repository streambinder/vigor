package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/streambinder/vigor/model"
)

func TestMuscleFeedbackStorageAndValidation(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "muscle-feedback@example.com", "")
	trainingID := seedCoverageTraining(t, db, userID, false)

	for name, challenge := range map[string]map[string]int{
		"unknown muscle": {"quads": 0},
		"value below":    {"chest": -1},
		"value above":    {"chest": 3},
	} {
		if _, err := CompleteTraining(userID, trainingID.String(), nil, "", "", nil, nil, nil, nil, challenge, nil); !errors.Is(err, ErrInvalidMuscleFeedback) {
			t.Errorf("%s complete error = %v, want ErrInvalidMuscleFeedback", name, err)
		}
	}
	if _, err := CompleteTraining(userID, trainingID.String(), nil, "", "", nil, nil, nil, nil, nil,
		[]string{"quads"}); !errors.Is(err, ErrInvalidMuscleFeedback) {
		t.Fatalf("unknown joint-pain complete error = %v", err)
	}
	var stored model.Training
	if err := db.First(&stored, "id = ?", trainingID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.CompletedAt != nil {
		t.Fatal("invalid muscle feedback completed the training")
	}

	if _, err := CompleteTraining(userID, trainingID.String(), nil, "", "", nil, nil, nil, nil,
		map[string]int{"chest": 0, "back": 1, "legs": 2},
		[]string{"legs", "chest", "legs"}); err != nil {
		t.Fatalf("CompleteTraining with muscle feedback: %v", err)
	}
	feedback, err := GetUserFeedback(userID, trainingID.String())
	if err != nil || feedback == nil {
		t.Fatalf("GetUserFeedback = %+v, %v", feedback, err)
	}
	if got, want := feedback.Challenge(), map[string]int{"chest": 0, "legs": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stored challenge = %v, want deviation-only %v", got, want)
	}
	if got, want := feedback.JointPain(), []string{"chest", "legs"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stored joint pain = %v, want deduplicated canonical %v", got, want)
	}

	// Nil payloads leave the conditional columns untouched.
	if _, err := UpdateTrainingFeedback(userID, trainingID.String(), nil, "", "note", nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("UpdateTrainingFeedback nil muscle feedback: %v", err)
	}
	feedback, err = GetUserFeedback(userID, trainingID.String())
	if err != nil || feedback == nil || len(feedback.Challenge()) != 2 || len(feedback.JointPain()) != 2 {
		t.Fatalf("nil update changed muscle feedback: %+v, %v", feedback, err)
	}

	if _, err := UpdateTrainingFeedback(userID, trainingID.String(), nil, "", "", nil, nil, nil,
		map[string]int{"core": 3}, nil); !errors.Is(err, ErrInvalidMuscleFeedback) {
		t.Fatalf("invalid update challenge error = %v", err)
	}
	if _, err := UpdateTrainingFeedback(userID, trainingID.String(), nil, "", "", nil, nil, nil,
		nil, []string{"quads"}); !errors.Is(err, ErrInvalidMuscleFeedback) {
		t.Fatalf("invalid update joint-pain error = %v", err)
	}

	// Empty non-nil payloads clear the stored values.
	if _, err := UpdateTrainingFeedback(userID, trainingID.String(), nil, "", "", nil, nil, nil,
		map[string]int{}, []string{}); err != nil {
		t.Fatalf("UpdateTrainingFeedback clear muscle feedback: %v", err)
	}
	feedback, err = GetUserFeedback(userID, trainingID.String())
	if err != nil || feedback == nil || len(feedback.Challenge()) != 0 || len(feedback.JointPain()) != 0 {
		t.Fatalf("empty update did not clear muscle feedback: %+v, %v", feedback, err)
	}
}

func TestGenerateTrainingStillSoreValidationAndPersistence(t *testing.T) {
	db := setupCoverageDB(t)
	useFakeKnowledge(t)
	userID := seedCoverageUser(t, db, "still-sore@example.com", `{"goals":["build-strength"]}`)

	if _, err := GenerateTraining(context.Background(), userID, 30, nil, "", "", nil, false, "",
		nil, nil, []string{"quads"}, "", nil, false, false, nil, time.UTC, nil); !errors.Is(err, ErrInvalidMuscleFeedback) {
		t.Fatalf("invalid still-sore error = %v, want ErrInvalidMuscleFeedback", err)
	}

	training, err := GenerateTraining(context.Background(), userID, 30, nil, "", "", nil, false, "",
		nil, nil, []string{"legs", "chest", "legs"}, "", nil, false, false,
		[]byte("raw request"), time.UTC, nil)
	if err != nil {
		t.Fatalf("GenerateTraining with still-sore declaration: %v", err)
	}
	want := []string{"chest", "legs"}
	if got := training.StillSoreMuscles.Data(); !reflect.DeepEqual(got, want) {
		t.Fatalf("generated still-sore muscles = %v, want %v", got, want)
	}
	var stored model.Training
	if err := db.First(&stored, "id = ?", training.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := stored.StillSoreMuscles.Data(); !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted still-sore muscles = %v, want %v", got, want)
	}
}
