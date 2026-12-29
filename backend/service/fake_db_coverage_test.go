package service

import (
	"testing"

	"github.com/google/uuid"
)

// TestProficiencyAggregatesOnFakeDB covers the decay mapping inside
// GetProficiencies, which sqlite cannot serve: its MAX(created_at)
// aggregate has no declared column type to scan into time.Time.
func TestProficiencyAggregatesOnFakeDB(t *testing.T) {
	useFakeDB(t)

	profs, err := GetProficiencies(fakeDBOwnerID)
	if err != nil || len(profs) != 2 {
		t.Fatalf("GetProficiencies = %v, %v", profs, err)
	}
	// quads was seen yesterday at 60: light decay, still above 55
	if profs["quads"] <= 55 || profs["quads"] > 60 {
		t.Fatalf("quads decayed = %v", profs["quads"])
	}
	// chest was seen 90 days ago: retention floors at 30 percent
	if profs["chest"] != 30*MinProficiencyRetention {
		t.Fatalf("chest floored = %v", profs["chest"])
	}

	avg, err := GetAverageProficiencies([]uuid.UUID{fakeDBOwnerID, fakeDBOwnerID})
	if err != nil || avg["quads"] < profs["quads"]-0.01 || avg["quads"] > profs["quads"]+0.01 {
		t.Fatalf("GetAverageProficiencies = %v, %v", avg, err)
	}

	complete, err := GetTrainingsCompleteCount(fakeDBOwnerID)
	if err != nil || complete != 2 {
		t.Fatalf("GetTrainingsCompleteCount = %d, %v", complete, err)
	}
	partnered, err := GetPartneredTrainingsCount(fakeDBOwnerID)
	if err != nil || partnered != 2 {
		t.Fatalf("GetPartneredTrainingsCount = %d, %v", partnered, err)
	}
}

// TestProgressOnFakeDB covers the progress counts on the fake store.
func TestProgressOnFakeDB(t *testing.T) {
	db := setupCoverageDB(t)
	_ = db
	useFakeDB(t)

	progress, err := GetProgress(fakeDBOwnerID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if progress.Trainings != 2 || progress.TrainingsPartnered != 2 {
		t.Fatalf("progress counts = %d, %d", progress.Trainings, progress.TrainingsPartnered)
	}
	if _, ok := progress.Muscles["quads"]; !ok {
		t.Fatal("quads muscle impact missing")
	}
}

// TestShuffleActivitySuccessOnFakeDB runs the whole shuffle flow: the
// fake knowledge DB answers the postgres-only alternatives query.
func TestShuffleActivitySuccessOnFakeDB(t *testing.T) {
	db := setupCoverageDB(t)
	_ = db
	useFakeDB(t)
	useFakeKnowledgeQuadsOnly(t)

	activity, err := ShuffleActivity(fakeDBOwnerID, fakeDBActivityID)
	if err != nil {
		t.Fatalf("ShuffleActivity: %v", err)
	}
	if activity.ID != fakeDBActivityID || activity.ExerciseID == "" {
		t.Fatalf("shuffled activity = %+v", activity)
	}
	if len(activity.Detail) == 0 {
		t.Fatal("shuffled activity must carry the new exercise detail")
	}
}
