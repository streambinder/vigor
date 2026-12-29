package model

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

func loadCatalog() []Exercise {
	return []Exercise{
		{ID: "press", PrimaryMuscles: []string{"chest"}, SecondaryMuscles: []string{"arms"}},
		{ID: "row", PrimaryMuscles: []string{"back"}, SecondaryMuscles: []string{"arms"}},
		{ID: "squat", Muscles: []string{"legs", "glutes"}},
	}
}

func loadTraining(now time.Time, hoursAgo float64, exerciseID string, repeats int) Training {
	completed := now.Add(-time.Duration(hoursAgo * float64(time.Hour)))
	return Training{
		ID:          uuid.New(),
		CreatedAt:   completed.Add(-2 * time.Hour),
		CompletedAt: &completed,
		Duration:    2700,
		Routines: []Routine{{Type: "work", Blocks: []Block{
			{Repeats: repeats, Activities: []Activity{{ID: "a1", ExerciseID: exerciseID}}},
		}}},
	}
}

func TestDeriveLoadStateTiersAndWindows(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		hoursAgo   float64
		repeats    int
		challenge  *int
		wantRest   bool
		wantCaut   bool
		wantTier   LoadTier
		wantStatus string
	}{
		{"hard inside 24 rests poor", 12, 6, nil, true, false, LoadTierHard, "poor"},
		{"hard 36 rests caution", 36, 6, nil, true, false, LoadTierHard, "caution"},
		{"hard at 48 cautious", 48, 6, nil, false, true, LoadTierHard, "caution"},
		{"hard 60 cautious", 60, 8, nil, false, true, LoadTierHard, "caution"},
		{"moderate inside 24 cautious", 12, 3, nil, false, true, LoadTierModerate, "caution"},
		{"moderate at 24 no restraint", 24, 3, nil, false, false, LoadTierModerate, "good"},
		{"light no restraint", 12, 2, nil, false, false, LoadTierNone, "good"},
		{"challenge 2 moderate dose hard", 36, 3, intPtr(2), true, false, LoadTierHard, "poor"},
		{"challenge 2 light dose no hard", 12, 2, intPtr(2), false, false, LoadTierNone, "good"},
		// Cycle 053: challenge 0 caps the tier at moderate, so a
		// hard-volume barely-challenged session is cautious
		// inside 24 hours and restrains nothing after that. The
		// case this replaces encoded the challenge-blind tier.
		{"challenge 0 hard dose capped cautious", 12, 6, intPtr(0), false, true, LoadTierModerate, "caution"},
		{"challenge 0 hard dose capped at 36", 36, 6, intPtr(0), false, false, LoadTierModerate, "good"},
		{"challenge 0 hard dose capped at 48", 48, 6, intPtr(0), false, false, LoadTierModerate, "good"},
		{"challenge 0 light dose none", 12, 2, intPtr(0), false, false, LoadTierNone, "good"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			training := loadTraining(now, tc.hoursAgo, "press", tc.repeats)
			feedback := map[uuid.UUID]TrainingFeedback{}
			if tc.challenge != nil {
				feedback[training.ID] = TrainingFeedback{
					MuscleChallenge: datatypes.NewJSONType(map[string]int{"chest": *tc.challenge}),
				}
			}
			state := DeriveLoadState(now, []Training{training}, feedback, nil, loadCatalog(), nil)
			group, ok := state.Group("chest")
			if !ok {
				t.Fatalf("chest group missing: %+v", state)
			}
			if group.Rest != tc.wantRest || group.Cautious != tc.wantCaut || group.Tier != tc.wantTier {
				t.Fatalf("group = %+v, want rest %v cautious %v tier %v",
					group, tc.wantRest, tc.wantCaut, tc.wantTier)
			}
			if state.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", state.Status, tc.wantStatus)
			}
			if group.HoursAgo != tc.hoursAgo {
				t.Fatalf("hours ago = %v, want completion-based %v", group.HoursAgo, tc.hoursAgo)
			}
		})
	}
}

func intPtr(value int) *int { return &value }

func TestDeriveLoadStateFractionalSkippedUnknown(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	training := loadTraining(now, 10, "press", 4)
	training.Routines[0].Blocks = append(training.Routines[0].Blocks,
		Block{Repeats: 4, Activities: []Activity{{ID: "a2", ExerciseID: "row"}}},
		Block{Repeats: 5, Activities: []Activity{{ID: "a3", ExerciseID: "unknown"}}},
		Block{Repeats: 0, Activities: []Activity{{ID: "a4", ExerciseID: "squat"}}},
	)
	training.Routines = append(training.Routines, Routine{Type: "warmup", Blocks: []Block{
		{Repeats: 9, Activities: []Activity{{ID: "a5", ExerciseID: "press"}}},
	}})
	feedback := map[uuid.UUID]TrainingFeedback{
		training.ID: {ActivityActuals: datatypes.JSON(`{"a2":{"skipped":true}}`)},
	}
	avg, max := 141, 172
	hr := map[uuid.UUID]*HealthExerciseSession{
		training.ID: {AvgHR: &avg, MaxHR: &max},
	}
	state := DeriveLoadState(now, []Training{training}, feedback, hr, loadCatalog(), nil)
	if len(state.Sessions) != 1 {
		t.Fatalf("sessions = %+v", state.Sessions)
	}
	session := state.Sessions[0]
	if session.FractionalSets["chest"] != 4 || session.FractionalSets["arms"] != 2 ||
		session.FractionalSets["back"] != 0 || session.FractionalSets["legs"] != 1 {
		t.Fatalf("fractional sets = %v", session.FractionalSets)
	}
	if session.AvgHR == nil || *session.AvgHR != 141 || session.MaxHR == nil || *session.MaxHR != 172 {
		t.Fatalf("heart rate not carried: %+v", session)
	}
	if session.Challenge != nil {
		t.Fatalf("absent challenge invented: %v", session.Challenge)
	}
	// Chest moderate inside 24h is cautious; arms secondary 2 is light.
	if !state.CautiousGroups()["chest"] || state.RestGroups()["chest"] {
		t.Fatalf("rest/cautious = %v/%v", state.RestGroups(), state.CautiousGroups())
	}
}

func TestDeriveLoadStateWindowEdgesAndAggregates(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	recent := loadTraining(now, 20, "press", 3)
	older := loadTraining(now, 60, "press", 6)
	outside := loadTraining(now, 73, "press", 9)
	future := loadTraining(now, -1, "press", 9)
	state := DeriveLoadState(now,
		[]Training{older, outside, recent, future}, nil, nil, loadCatalog(),
		[]ExternalWorkoutSummary{{ExerciseType: "run", HoursAgo: 5, DurationMins: 40}})
	if len(state.Sessions) != 2 || state.Sessions[0].HoursAgo != 20 {
		t.Fatalf("sessions = %+v, want recent first inside 72h only", state.Sessions)
	}
	group, _ := state.Group("chest")
	if group.Sets24 != 3 || group.Sets48 != 3 || group.Sets72 != 9 {
		t.Fatalf("aggregates = %+v, want 3/3/9", group)
	}
	// The hard 60h session drives cautious over the moderate 20h one
	// only at equal rank; both are cautious, most recent wins.
	if !group.Cautious || group.Rest || group.HoursAgo != 20 {
		t.Fatalf("driving group = %+v", group)
	}
	if len(state.External) != 1 || state.External[0].AvgHR != nil {
		t.Fatalf("external passthrough = %+v", state.External)
	}
	empty := DeriveLoadState(now, nil, nil, nil, loadCatalog(), state.External)
	if empty.Status != "" || len(empty.Sessions) != 0 {
		t.Fatalf("external-only state = %+v, want no status", empty)
	}
}

func TestLoadTierString(t *testing.T) {
	if LoadTierHard.String() != "hard" || LoadTierModerate.String() != "moderate" ||
		LoadTierNone.String() != "light" {
		t.Fatal("tier strings changed")
	}
}

// Cycle 043: fractional sets follow the performed exercise. A
// press swapped for a row counts back, not chest.
func TestFractionalSetsOfSwappedMuscles(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	training := loadTraining(now, 10, "press", 4)
	byID := make(map[string]Exercise)
	for _, ex := range loadCatalog() {
		byID[ex.ID] = ex
	}
	feedback := TrainingFeedback{
		ActivityActuals: datatypes.JSON(
			`{"a1":{"exerciseId":"row","reps":10}}`),
	}
	sets := FractionalSetsOf(training, feedback, byID)
	if sets["back"] != 4 || sets["arms"] != 2 || sets["chest"] != 0 {
		t.Fatalf("swapped fractional sets = %v, want back 4 arms 2", sets)
	}
}
