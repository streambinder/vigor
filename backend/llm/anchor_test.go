package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// anchorNow is the fixed domain now of the cycle 079 fixtures.
var anchorNow = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func installAnchorClock(t *testing.T) {
	t.Helper()
	restore := clock.Install(clock.NewFake(anchorNow).Now)
	t.Cleanup(restore)
}

// anchorSession builds one completed session daysAgo before the
// fixed now, one work activity at the given dose.
func anchorSession(
	exerciseID string,
	weight float64,
	reps int,
	daysAgo int,
) model.Training {
	completed := anchorNow.Add(-time.Duration(daysAgo) * 24 * time.Hour)
	return model.Training{
		ID:          uuid.New(),
		Name:        fmt.Sprintf("Session %d days ago", daysAgo),
		CompletedAt: &completed,
		Routines: []model.Routine{{
			Type: "work",
			Blocks: []model.Block{{
				Repeats: 3,
				Activities: []model.Activity{{
					ID: "act-1", ExerciseID: exerciseID,
					Reps: reps, WeightKg: weight,
				}},
			}},
		}},
	}
}

func anchorFeedback(
	trainings []model.Training,
	rating string,
	challenge map[string]int,
) map[uuid.UUID]model.TrainingFeedback {
	feedback := make(map[uuid.UUID]model.TrainingFeedback)
	for _, training := range trainings {
		fb := model.TrainingFeedback{}
		if rating != "" {
			exerciseID := training.Routines[0].Blocks[0].
				Activities[0].ExerciseID
			fb.ActivityFeedback = datatypes.JSON(
				fmt.Sprintf(`{%q:%q}`, exerciseID, rating))
		}
		if challenge != nil {
			fb.MuscleChallenge = datatypes.NewJSONType(challenge)
		}
		feedback[training.ID] = fb
	}
	return feedback
}

func anchorOf(
	t *testing.T,
	history pipeline.HistoryAnalysis,
	exerciseID string,
) pipeline.LoadAnchor {
	t.Helper()
	for _, anchor := range history.Anchors {
		if anchor.ExerciseID == exerciseID {
			return anchor
		}
	}
	t.Fatalf("no anchor for %s in %+v", exerciseID, history.Anchors)
	return pipeline.LoadAnchor{}
}

// The decay curve of cycle 079 at its declared reference
// points, floor included.
func TestAnchorDecayCurve(t *testing.T) {
	for age, want := range map[int]float64{
		0: 1, 14: 0.98, 28: 0.96, 90: 0.88, 180: 0.77,
		300: 0.65, 400: 0.65,
	} {
		if got := anchorDecayFactor(age); math.Abs(got-want) > 0.01 {
			t.Errorf("decay at %d days = %.3f, want about %.2f",
				age, got, want)
		}
	}
}

// Cycle 079 single-generation regression: the last session 60
// days ago anchored at 100 kg prices about 92 kg with age
// provenance, kind anchor, never prior. The recent window is
// empty: names and progressions stay empty, the anchor alone
// carries the clue.
func TestAnchorLongWindowReturnAfter60Days(t *testing.T) {
	installAnchorClock(t)
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	older := anchorSession("machine-press", 95, 8, 67)
	latest := anchorSession("machine-press", 100, 8, 60)
	anchorTrainings := []model.Training{latest, older}
	history, _, err := runHistoryNode(
		context.Background(), "", nil, nil,
		anchorTrainings, anchorFeedback(anchorTrainings, "", nil),
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	if len(history.RecentNames) != 0 || len(history.Progressions) != 0 {
		t.Fatalf("recent state leaked: names %v progressions %+v",
			history.RecentNames, history.Progressions)
	}
	anchor := anchorOf(t, history, "machine-press")
	if !anchor.Performed || anchor.LastWeight != 100 ||
		anchor.AgeDays != 60 {
		t.Fatalf("anchor = %+v, want performed 100kg age 60", anchor)
	}
	targets := extractLoadTargets(
		[]pipeline.SelectedExercise{
			{ExerciseID: "machine-press", Phase: "work"},
		},
		loadFixtureCatalog(), history.Anchors,
		shippedLoadClasses(t), strengthLoadRules(), 80, nil, nil, nil)
	target := targetFor(t, targets, "machine-press")
	if target.Kind != "anchor" || target.WeightKg != 92 ||
		target.PreDecayWeightKg != 100 ||
		target.AnchorAgeDays != 60 ||
		math.Abs(target.DecayFactor-0.918) > 0.01 {
		t.Fatalf("target = %+v, want anchor 92kg pre-decay 100 age 60",
			target)
	}
}

// A recent anchor prices unchanged within class rounding: the
// decay of three days rounds away at the class granularity.
func TestAnchorRecentPricesUnchanged(t *testing.T) {
	installAnchorClock(t)
	session := anchorSession("machine-press", 100, 8, 3)
	anchors := CollectLoadAnchors(
		[]model.Training{session},
		anchorFeedback([]model.Training{session}, "", nil))
	targets := extractLoadTargets(
		[]pipeline.SelectedExercise{
			{ExerciseID: "machine-press", Phase: "work"},
		},
		loadFixtureCatalog(), anchors,
		shippedLoadClasses(t), strengthLoadRules(), 80, nil, nil, nil)
	target := targetFor(t, targets, "machine-press")
	if target.Kind != "anchor" || target.WeightKg != 100 {
		t.Fatalf("target = %+v, want anchor 100kg", target)
	}
}

// An avoid older than 90 days expires and its rating degrades
// to unrated; the same ratings inside 90 days still avoid.
func TestAnchorAvoidAndRatingExpireAt90Days(t *testing.T) {
	installAnchorClock(t)
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	stale := []model.Training{
		anchorSession("machine-press", 100, 8, 100),
		anchorSession("machine-press", 100, 8, 110),
	}
	history, _, err := runHistoryNode(
		context.Background(), "", nil, nil,
		stale, anchorFeedback(stale, "impossible", nil),
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode stale: %v", err)
	}
	if len(history.AvoidExercises) != 0 {
		t.Fatalf("avoid = %v, want expired", history.AvoidExercises)
	}
	anchor := anchorOf(t, history, "machine-press")
	if anchor.Rating != "" || anchor.ImpossibleCount != 0 {
		t.Fatalf("anchor = %+v, want unrated, zero impossible", anchor)
	}

	fresh := []model.Training{
		anchorSession("machine-press", 100, 8, 30),
		anchorSession("machine-press", 100, 8, 40),
	}
	history, _, err = runHistoryNode(
		context.Background(), "", nil, nil,
		fresh, anchorFeedback(fresh, "impossible", nil),
		nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode fresh: %v", err)
	}
	if len(history.AvoidExercises) != 1 ||
		history.AvoidExercises[0] != "machine-press" {
		t.Fatalf("avoid = %v, want machine-press", history.AvoidExercises)
	}
}

// A stale easy rating degrades to unrated: the decayed anchor
// holds instead of progressing on an outdated clue.
func TestAnchorStaleRatingDegradesToUnrated(t *testing.T) {
	installAnchorClock(t)
	session := anchorSession("machine-press", 100, 8, 100)
	anchors := CollectLoadAnchors(
		[]model.Training{session},
		anchorFeedback([]model.Training{session}, "easy", nil))
	if anchors[0].Rating != "" {
		t.Fatalf("rating = %q, want unrated", anchors[0].Rating)
	}
	targets := extractLoadTargets(
		[]pipeline.SelectedExercise{
			{ExerciseID: "machine-press", Phase: "work"},
		},
		loadFixtureCatalog(), anchors,
		shippedLoadClasses(t), strengthLoadRules(), 80, nil, nil, nil)
	target := targetFor(t, targets, "machine-press")
	if target.Kind != "anchor" || target.WeightKg != 87 ||
		target.Reps != 8 {
		t.Fatalf("target = %+v, want anchor 87kg x8", target)
	}
}

// Bodyweight repetitions decay floored at the rep-range
// minimum, with provenance on the target.
func TestAnchorBodyweightRepsDecay(t *testing.T) {
	catalog := loadFixtureCatalog()
	catalog["bodyweight-pull"] = model.Exercise{
		ID: "bodyweight-pull", Mechanic: "compound",
		PrimaryMuscles: []string{"back"}, Mode: "reps",
	}
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "bodyweight-pull", Phase: "work"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "bodyweight-pull", Performed: true,
		LastReps: 12, AgeDays: 60,
		DecayFactor: anchorDecayFactor(60),
	}
	targets := extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, shippedLoadClasses(t),
		strengthLoadRules(), 80, nil, nil, nil)
	target := targetFor(t, targets, "bodyweight-pull")
	if target.Kind != "anchor" || target.Reps != 11 ||
		target.AnchorAgeDays != 60 {
		t.Fatalf("target = %+v, want anchor 11 reps age 60", target)
	}
	anchor.LastReps = 8
	anchor.AgeDays = 400
	anchor.DecayFactor = anchorDecayFactor(400)
	targets = extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, shippedLoadClasses(t),
		strengthLoadRules(), 80, nil, nil, nil)
	target = targetFor(t, targets, "bodyweight-pull")
	if target.Reps != strengthLoadRules().RepRange.Min {
		t.Fatalf("target = %+v, want rep-range floor", target)
	}
}

// The recency exemption admits a performed anchor under a
// fresh challenge 0 and refuses a contraindicated, avoided,
// or at-the-limit exercise.
func TestAnchorRecencyExemption(t *testing.T) {
	installAnchorClock(t)
	catalog := make([]model.Exercise, 0)
	for _, ex := range loadFixtureCatalog() {
		catalog = append(catalog, ex)
	}
	session := anchorSession("machine-press", 100, 8, 3)
	trainings := []model.Training{session}
	feedback := anchorFeedback(trainings, "",
		map[string]int{"chest": 0})
	challenge := FreshChallenge(trainings, feedback)
	if challenge["chest"] != 0 {
		t.Fatalf("challenge = %v, want chest 0", challenge)
	}
	exempt := AnchorRecencyExemptions(
		trainings, feedback, catalog, challenge, nil)
	if len(exempt) != 1 || exempt[0] != "machine-press" {
		t.Fatalf("exempt = %v, want machine-press", exempt)
	}
	if exempt := AnchorRecencyExemptions(
		trainings, feedback, catalog, challenge,
		[]string{"machine-press"}); len(exempt) != 0 {
		t.Fatalf("contraindicated exempt = %v, want none", exempt)
	}
	feedback = anchorFeedback(trainings, "",
		map[string]int{"chest": 2})
	if exempt := AnchorRecencyExemptions(
		trainings, feedback, catalog,
		FreshChallenge(trainings, feedback), nil); len(exempt) != 0 {
		t.Fatalf("at-the-limit exempt = %v, want none", exempt)
	}
	avoided := []model.Training{
		anchorSession("machine-press", 100, 8, 3),
		anchorSession("machine-press", 100, 8, 10),
	}
	feedback = anchorFeedback(avoided, "impossible",
		map[string]int{"chest": 0})
	if exempt := AnchorRecencyExemptions(
		avoided, feedback, catalog,
		FreshChallenge(avoided, feedback), nil); len(exempt) != 0 {
		t.Fatalf("avoided exempt = %v, want none", exempt)
	}
}

// The stale note names age and decay past the recent window;
// the copy fact names decay only when material.
func TestAnchorStaleNoteAndMaterialFact(t *testing.T) {
	history := pipeline.HistoryAnalysis{Anchors: []pipeline.LoadAnchor{{
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 100, AgeDays: 60,
		DecayFactor: anchorDecayFactor(60),
	}}}
	note := staleAnchorNote(history)
	if !strings.Contains(note, "anchor from 60 days ago, decayed to 92%") {
		t.Fatalf("note = %q", note)
	}
	if fact := materialDecayFact(history); !strings.Contains(
		fact, "returning after a break") {
		t.Fatalf("fact = %q", fact)
	}
	history.Anchors[0].AgeDays = 10
	history.Anchors[0].DecayFactor = anchorDecayFactor(10)
	if note := staleAnchorNote(history); note != "" {
		t.Fatalf("fresh note = %q, want empty", note)
	}
	history.Anchors[0].AgeDays = 20
	history.Anchors[0].DecayFactor = anchorDecayFactor(20)
	if fact := materialDecayFact(history); fact != "" {
		t.Fatalf("immaterial fact = %q, want empty", fact)
	}
}

// price_load returns the anchor provenance: kind, age, decay,
// and the pre-decay weight ride the priced target.
func TestAnchorPriceLoadProvenance(t *testing.T) {
	methodology := model.Methodology{ID: "strength", Name: "Strength"}
	work := model.MethodologyWork{Load: strengthLoadRules()}
	if err := methodology.SetWork(work); err != nil {
		t.Fatal(err)
	}
	catalog := loadFixtureCatalog()
	env := &harnessEnv{
		req: TrainingGenerationRequest{
			WorkExercises: []model.Exercise{catalog["machine-press"]},
			Methodologies: []model.Methodology{methodology},
			LoadClasses:   shippedLoadClasses(t),
			Profiles:      []model.Profile{{Weight: 80}},
		},
		history: pipeline.HistoryAnalysis{
			Anchors: []pipeline.LoadAnchor{{
				ExerciseID: "machine-press", Performed: true,
				LastWeight: 100, LastReps: 8, AgeDays: 60,
				DecayFactor: anchorDecayFactor(60),
			}},
		},
		tracker: NewKnowledgeTracker(),
	}
	result, err := env.priceLoad(harnessPriceArgs{
		ExerciseIDs: []string{"machine-press"},
		Methodology: "strength",
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	for _, want := range []string{
		`"kind":"anchor"`, `"weight_kg":92`,
		`"anchor_age_days":60`, `"pre_decay_weight_kg":100`,
		`"decay_factor":0.91`,
	} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("price_load misses %s: %s", want, encoded)
		}
	}
	if note := staleAnchorNote(env.history); !strings.Contains(
		note, "60 days ago") {
		t.Errorf("harness stale note = %q", note)
	}
}
