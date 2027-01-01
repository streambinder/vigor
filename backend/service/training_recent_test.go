package service

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/streambinder/vigor/database"
)

// Cycle 064: favorites leave the recent-window retrieval
// exclusion so their progression compounds on re-exposure;
// every other recent exercise stays excluded, order intact,
// and no favorites means the list passes through unchanged.
func TestRecentExclusionsFavoriteExemption(t *testing.T) {
	recent := []string{"alpha", "favorite-pull", "beta", "favorite-push"}
	got := recentExclusions(recent,
		[]string{"favorite-pull", "favorite-push", "not-recent"})
	if !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("recentExclusions = %v, want [alpha beta]", got)
	}
	if got := recentExclusions(recent, nil); !slices.Equal(got, recent) {
		t.Fatalf("recentExclusions without favorites = %v, want %v",
			got, recent)
	}
	if got := recentExclusions(nil, []string{"favorite-pull"}); len(got) != 0 {
		t.Fatalf("recentExclusions empty = %v, want empty", got)
	}
}

// Cycle 079: the long anchor window reads the latest
// completed sessions with no age limit, most recent first,
// capped by the limit, routines and activities preloaded;
// the recent window bounds by age. Incomplete sessions and
// other users never enter either window, and a broken store
// fails loud.
func TestLoadCompletedTrainingsWindows(t *testing.T) {
	setupReadinessDB(t)
	userID := uuid.New()
	now := time.Now().UTC()
	recentID, oldID, olderID := uuid.New(), uuid.New(), uuid.New()
	seed := []struct {
		id          uuid.UUID
		userID      uuid.UUID
		completedAt any
	}{
		{recentID, userID, now.Add(-24 * time.Hour)},
		{oldID, userID, now.Add(-90 * 24 * time.Hour)},
		{olderID, userID, now.Add(-200 * 24 * time.Hour)},
		{uuid.New(), userID, nil},
		{uuid.New(), uuid.New(), now.Add(-time.Hour)},
	}
	for _, row := range seed {
		if err := database.DB.Exec(
			`INSERT INTO trainings (id, user_id, name, duration,
			 created_at, completed_at) VALUES (?, ?, 'seed', 60, ?, ?)`,
			row.id.String(), row.userID.String(), now, row.completedAt,
		).Error; err != nil {
			t.Fatal(err)
		}
	}
	routineID, blockID := uuid.New(), uuid.New()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{
			`INSERT INTO routines (id, training_id, position, type)
		  VALUES (?, ?, 0, 'work')`,
			[]any{routineID.String(), oldID.String()},
		},
		{
			`INSERT INTO blocks (id, routine_id, position)
		  VALUES (?, ?, 0)`,
			[]any{blockID.String(), routineID.String()},
		},
		{
			`INSERT INTO activities (id, block_id, position, name)
		  VALUES (?, ?, 0, 'seed-press')`,
			[]any{uuid.NewString(), blockID.String()},
		},
	} {
		if err := database.DB.Exec(stmt.sql, stmt.args...).Error; err != nil {
			t.Fatal(err)
		}
	}

	ids := func(limit int, since time.Time) []uuid.UUID {
		t.Helper()
		trainings, err := loadCompletedTrainings(userID, since, limit)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]uuid.UUID, len(trainings))
		for i, training := range trainings {
			got[i] = training.ID
		}
		return got
	}
	if got := ids(anchorTrainingMaxResults, time.Time{}); !slices.Equal(
		got, []uuid.UUID{recentID, oldID, olderID}) {
		t.Fatalf("long window = %v, want recent, old, older", got)
	}
	if got := ids(2, time.Time{}); !slices.Equal(
		got, []uuid.UUID{recentID, oldID}) {
		t.Fatalf("long window limit 2 = %v, want recent, old", got)
	}
	since := now.Add(-recentTrainingDays * 24 * time.Hour)
	if got := ids(recentTrainingMaxResults, since); !slices.Equal(
		got, []uuid.UUID{recentID}) {
		t.Fatalf("recent window = %v, want recent only", got)
	}

	long, err := loadCompletedTrainings(
		userID, time.Time{}, anchorTrainingMaxResults)
	if err != nil {
		t.Fatal(err)
	}
	activities := long[1].Routines[0].Blocks[0].Activities
	if len(activities) != 1 || activities[0].Name != "seed-press" {
		t.Fatalf("preloaded activities = %v, want seed-press", activities)
	}

	if err := database.DB.Exec(`DROP TABLE trainings`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := loadCompletedTrainings(
		userID, time.Time{}, anchorTrainingMaxResults); err == nil {
		t.Fatal("broken store: want error, got nil")
	}
}
