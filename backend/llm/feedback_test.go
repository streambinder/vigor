package llm

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func feedbackSession(daysAgo int, challenge map[string]int, jointPain []string) (model.Training, model.TrainingFeedback) {
	completed := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC).AddDate(0, 0, -daysAgo)
	training := model.Training{ID: uuid.New(), CreatedAt: completed.Add(-time.Hour), CompletedAt: &completed}
	feedback := model.TrainingFeedback{TrainingID: training.ID}
	if challenge != nil {
		feedback.MuscleChallenge = datatypes.NewJSONType(challenge)
	}
	if jointPain != nil {
		feedback.JointPainMuscles = datatypes.NewJSONType(jointPain)
	}
	return training, feedback
}

func feedbackRequest(sessions ...struct {
	training model.Training
	feedback model.TrainingFeedback
},
) TrainingGenerationRequest {
	req := TrainingGenerationRequest{RecentFeedback: map[uuid.UUID]model.TrainingFeedback{}}
	for _, session := range sessions {
		req.RecentTrainings = append(req.RecentTrainings, session.training)
		req.RecentFeedback[session.training.ID] = session.feedback
	}
	return req
}

func sessionPair(training model.Training, feedback model.TrainingFeedback) struct {
	training model.Training
	feedback model.TrainingFeedback
} {
	return struct {
		training model.Training
		feedback model.TrainingFeedback
	}{training, feedback}
}

func TestDeriveMuscleFeedbackSignals(t *testing.T) {
	latestTraining, latestFeedback := feedbackSession(1,
		map[string]int{"chest": 0, "back": 2, "arms": 0, "core": 0},
		[]string{"shoulders", "shoulders"})
	previousTraining, previousFeedback := feedbackSession(3,
		map[string]int{"chest": 0, "back": 0, "arms": 2, "core": 0},
		[]string{"legs"})
	req := feedbackRequest(
		sessionPair(previousTraining, previousFeedback),
		sessionPair(latestTraining, latestFeedback),
	)
	req.StillSoreMuscles = []string{"legs", "legs", "unknown"}

	fb := deriveMuscleFeedback(req, elementResolution{}, false)
	if fb.challenge["chest"] != 0 || fb.challenge["back"] != 2 {
		t.Fatalf("latest challenge = %v", fb.challenge)
	}
	if fb.emphasis["chest"] != 2 || fb.emphasis["arms"] != 1 {
		t.Fatalf("emphasis strengths = %v, want chest=2 arms=1", fb.emphasis)
	}
	if _, ok := fb.emphasis["back"]; ok {
		t.Fatalf("challenge 2 emphasized back: %v", fb.emphasis)
	}
	if !reflect.DeepEqual(fb.jointPain, []string{"shoulders"}) {
		t.Fatalf("joint pain = %v, want latest session only", fb.jointPain)
	}
	if !reflect.DeepEqual(fb.stillSore, []string{"legs"}) || !fb.rest["legs"] {
		t.Fatalf("still-sore/rest = %v/%v", fb.stillSore, fb.rest)
	}
	if _, ok := fb.emphasis["core"]; !ok {
		t.Fatalf("core emphasis missing: %v", fb.emphasis)
	}

	// The latest feedback row owns joint pain even when it reports
	// none: an older flag does not keep acting.
	latestTraining, latestFeedback = feedbackSession(1, nil, []string{})
	previousTraining, previousFeedback = feedbackSession(2, nil, []string{"legs"})
	fb = deriveMuscleFeedback(feedbackRequest(
		sessionPair(previousTraining, previousFeedback),
		sessionPair(latestTraining, latestFeedback),
	), elementResolution{}, false)
	if len(fb.jointPain) != 0 {
		t.Fatalf("stale joint pain acted: %v", fb.jointPain)
	}

	// A latest training without feedback does not hide the latest
	// completed session that carries feedback.
	noFeedbackTraining, _ := feedbackSession(0, nil, nil)
	feedbackTraining, feedback := feedbackSession(1, map[string]int{"chest": 0}, []string{"arms"})
	req = feedbackRequest(sessionPair(feedbackTraining, feedback))
	req.RecentTrainings = append(req.RecentTrainings, noFeedbackTraining)
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if fb.emphasis["chest"] != 1 || !reflect.DeepEqual(fb.jointPain, []string{"arms"}) {
		t.Fatalf("latest feedback ignored: %+v", fb)
	}

	// The defensive five-session cap drops the sixth session.
	req = TrainingGenerationRequest{RecentFeedback: map[uuid.UUID]model.TrainingFeedback{}}
	for daysAgo := 0; daysAgo < 6; daysAgo++ {
		challenge := map[string]int{"back": 2}
		if daysAgo == 5 {
			challenge = map[string]int{"chest": 0}
		}
		training, feedback := feedbackSession(daysAgo, challenge, nil)
		req.RecentTrainings = append(req.RecentTrainings, training)
		req.RecentFeedback[training.ID] = feedback
	}
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if _, ok := fb.challenge["chest"]; ok {
		t.Fatalf("sixth session challenge acted: %v", fb.challenge)
	}
}

func TestDeriveMuscleFeedbackPrecedence(t *testing.T) {
	training, feedback := feedbackSession(1,
		map[string]int{"chest": 0, "back": 0, "legs": 0, "shoulders": 0},
		[]string{"shoulders"})
	req := feedbackRequest(sessionPair(training, feedback))
	req.Muscles = []string{"chest"}
	req.StillSoreMuscles = []string{"chest", "back", "legs"}
	resolution := elementResolution{
		elements: []pipeline.ExplicitElement{
			{Kind: "muscle", Name: "back", Muscle: "back", Source: "request", Rank: rankRequest},
		},
		pins: []softPin{{
			element:  pipeline.ExplicitElement{Kind: "exercise", Name: "Squat", ExerciseID: "squat", Source: "request", Rank: rankRequest},
			exercise: mechExercise("squat", "legs", "Squat", "compound", "glutes"),
		}},
	}

	fb := deriveMuscleFeedback(req, resolution, false)
	if len(fb.rest) != 0 {
		t.Fatalf("explicit asks did not override rest: %v", fb.rest)
	}
	if !reflect.DeepEqual(fb.override, []string{"chest", "back", "legs"}) {
		t.Fatalf("override = %v", fb.override)
	}
	// cycle 080: an explicitly requested muscle keeps its
	// challenge-0 emphasis; the joint-pain muscle stays out.
	if len(fb.emphasis) != 3 || fb.emphasis["chest"] != 1 ||
		fb.emphasis["back"] != 1 || fb.emphasis["legs"] != 1 {
		t.Fatalf("emphasis = %v, want explicit chest/back/legs only", fb.emphasis)
	}
	conflicts := feedbackConflicts(fb, resolution)
	if len(conflicts) != 3 {
		t.Fatalf("feedback conflicts = %+v, want three still-sore overrides", conflicts)
	}
	for _, conflict := range conflicts {
		if conflict.Opponent != "still-sore rest" || conflict.Winner != "prompt" {
			t.Errorf("conflict = %+v", conflict)
		}
	}

	// Rest outranks emphasis when there is no explicit ask.
	req.Muscles = nil
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if !fb.rest["chest"] || !fb.rest["back"] || !fb.rest["legs"] {
		t.Fatalf("rest set = %v", fb.rest)
	}
	if len(fb.emphasis) != 0 {
		t.Fatalf("rested/joint-pain muscles emphasized: %v", fb.emphasis)
	}
	note := feedbackPromptNote(fb)
	for _, want := range []string{"Still-sore rest", "chest, back, legs", "Joint pain reported for shoulders"} {
		if !strings.Contains(note, want) {
			t.Errorf("prompt note %q misses %q", note, want)
		}
	}
	accommodations := jointPainAccommodations(fb)
	if len(accommodations) != 1 || !strings.Contains(accommodations[0], "cautious, prudent load") {
		t.Fatalf("joint-pain accommodations = %v", accommodations)
	}

	// An explicit joint-pain ask wins softly and records the
	// declared-pain-shaped conflict.
	req.StillSoreMuscles = nil
	req.Muscles = []string{"shoulders"}
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	conflicts = feedbackConflicts(fb, elementResolution{})
	if len(conflicts) != 1 || conflicts[0].Opponent != "joint pain" || conflicts[0].Winner != "prompt" {
		t.Fatalf("joint-pain conflict = %+v", conflicts)
	}
	if sentence := conflictSentence(conflicts[0], "English"); !strings.Contains(sentence, "shoulders") ||
		!strings.Contains(sentence, "prudent, moderate load") {
		t.Fatalf("joint-pain copy = %q", sentence)
	}
	if sentence := conflictSentence(pipeline.ConflictRecord{
		Element: "legs", Opponent: "still-sore rest", Winner: "prompt",
	}, "Italiano"); !strings.Contains(sentence, "legs") || !strings.Contains(sentence, "indolenzimento") {
		t.Fatalf("still-sore copy = %q", sentence)
	}

	// An explicit program is literal: no rest or emphasis reshapes
	// it, while the override still records.
	req.Muscles = nil
	req.StillSoreMuscles = []string{"legs"}
	req.PinnedExercises = []model.Exercise{mechExercise("squat", "legs", "Squat", "compound")}
	fb = deriveMuscleFeedback(req, elementResolution{}, true)
	if len(fb.rest) != 0 || len(fb.emphasis) != 0 || !reflect.DeepEqual(fb.override, []string{"legs"}) {
		t.Fatalf("explicit-program feedback = %+v", fb)
	}

	// No signal is a complete no-op.
	fb = deriveMuscleFeedback(TrainingGenerationRequest{}, elementResolution{}, false)
	if len(fb.stillSore) != 0 || len(fb.rest) != 0 || len(fb.override) != 0 ||
		len(fb.challenge) != 0 || len(fb.emphasis) != 0 || len(fb.jointPain) != 0 {
		t.Fatalf("no-feedback derivation = %+v", fb)
	}
	if feedbackPromptNote(fb) != "" || len(feedbackConflicts(fb, elementResolution{})) != 0 {
		t.Fatal("no-feedback prompt/conflicts are not empty")
	}
}

func TestMuscleTargetingStillSoreRest(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"muscle:chest": {Score: 0.2},
		"muscle:back":  {Score: 0.3},
		"muscle:core":  {Score: 0.1},
		"muscle:legs":  {Score: 2.0},
	}}
	installFakeDecisionClient(t, fake)
	result, step, err := runMuscleTargetingNode(context.Background(), "",
		nil, nil, nil, nil, map[string]int{"chest": 2, "back": 2, "core": 2, "legs": 2},
		pipeline.ConstraintExtraction{}, pipeline.HealthAssessment{}, pipeline.HistoryAnalysis{},
		"", false, NodeKnowledge{}, NewKnowledgeTracker(), map[string]bool{"legs": true}, nil,
	)
	if err != nil {
		t.Fatalf("runMuscleTargetingNode: %v", err)
	}
	if result.Scores["legs"] != 0 {
		t.Fatalf("rested score = %v, want capped 0", result.Scores["legs"])
	}
	if !containsString(result.AvoidMuscles, "legs") || containsString(result.PrimaryMuscles, "legs") {
		t.Fatalf("targeting = %+v, want legs avoided and not primary", result)
	}
	for _, call := range fake.calls {
		for _, question := range call {
			if question.ID == "muscle:legs" {
				t.Fatal("rested muscle received a Jev vote")
			}
		}
	}
	if notes := strings.Join(step.DM.Data().Notes, " "); !strings.Contains(notes, "still-sore rest: legs") {
		t.Fatalf("targeting notes = %q", notes)
	}

	// A rested group absent from the pool coverage still records
	// as avoid, with no question asked for it.
	result, _, err = runMuscleTargetingNode(context.Background(), "",
		nil, nil, nil, nil, map[string]int{"chest": 2, "back": 2},
		pipeline.ConstraintExtraction{}, pipeline.HealthAssessment{}, pipeline.HistoryAnalysis{},
		"", false, NodeKnowledge{}, NewKnowledgeTracker(), map[string]bool{"legs": true}, nil,
	)
	if err != nil || !containsString(result.AvoidMuscles, "legs") {
		t.Fatalf("absent rested targeting = %+v, %v", result, err)
	}
}

func TestReconcileFeedbackTargeting(t *testing.T) {
	targeting := pipeline.MuscleTargeting{
		PrimaryMuscles:   []string{"legs", "chest"},
		SecondaryMuscles: []string{"legs", "core"},
		AvoidMuscles:     []string{"back"},
		Scores:           map[string]float64{"legs": 0, "chest": 1.8, "back": 0.2},
	}
	fb := muscleFeedback{
		rest:     map[string]bool{"legs": true},
		emphasis: map[string]int{"back": 1},
	}
	got := reconcileFeedbackTargeting(targeting, fb)
	if containsString(got.PrimaryMuscles, "legs") || containsString(got.SecondaryMuscles, "legs") ||
		!containsString(got.AvoidMuscles, "legs") {
		t.Fatalf("rested targeting = %+v", got)
	}
	if containsString(got.AvoidMuscles, "back") {
		t.Fatalf("emphasized muscle stayed avoid: %+v", got)
	}
	if unchanged := reconcileFeedbackTargeting(targeting, muscleFeedback{}); !reflect.DeepEqual(unchanged, targeting) {
		t.Fatalf("no-feedback reconcile changed targeting: %+v", unchanged)
	}
}

func reservationReasons(plan []pipeline.ReservationRecord) []string {
	reasons := make([]string, 0, len(plan))
	for _, slot := range plan {
		reasons = append(reasons, slot.Reason+":"+slot.Muscle)
	}
	return reasons
}

func TestPlanReservationFeedback(t *testing.T) {
	base := reservationInput{
		targeting: pipeline.MuscleTargeting{
			PrimaryMuscles: []string{"chest"},
			AvoidMuscles:   []string{"shoulders"},
			Scores: map[string]float64{
				"chest": 1.8, "back": 1.2, "core": 1.1, "glutes": 1.0, "arms": 0.9, "legs": 0.8,
			},
		},
		durationMinutes: 20,
		slotCount:       6,
	}

	single := base
	single.emphasis = map[string]int{"legs": 1}
	plan := planReservation(single)
	reasons := reservationReasons(plan)
	joined := strings.Join(reasons, " ")
	for _, want := range []string{"jev-primary:chest", "challenge-emphasis:legs", "coverage:back", "coverage:core", "coverage:glutes"} {
		if !strings.Contains(joined, want) {
			t.Errorf("single-emphasis plan %q misses %q", joined, want)
		}
	}
	if strings.Contains(joined, "coverage:arms") {
		t.Errorf("emphasis did not displace coverage inside threshold: %q", joined)
	}
	if indexOf(reasons, "challenge-emphasis:legs") > indexOf(reasons, "coverage:back") {
		t.Errorf("single emphasis did not outrank coverage: %v", reasons)
	}

	double := base
	double.emphasis = map[string]int{"legs": 2, "back": 1}
	reasons = reservationReasons(planReservation(double))
	if indexOf(reasons, "challenge-primary:legs") < 0 ||
		indexOf(reasons, "challenge-primary:legs") > indexOf(reasons, "challenge-emphasis:back") {
		t.Errorf("double-zero primary tier order = %v", reasons)
	}

	atCap := base
	atCap.emphasis = map[string]int{"legs": 2}
	atCap.weeklySeries = map[string]float64{"legs": weeklyMAVCap}
	if joined := strings.Join(reservationReasons(planReservation(atCap)), " "); strings.Contains(joined, ":legs") {
		t.Errorf("emphasis booked at MAV cap: %q", joined)
	}
	belowCap := atCap
	belowCap.weeklySeries = map[string]float64{"legs": weeklyMAVCap - 0.1}
	if joined := strings.Join(reservationReasons(planReservation(belowCap)), " "); !strings.Contains(joined, "challenge-primary:legs") {
		t.Errorf("emphasis below MAV cap not booked: %q", joined)
	}

	rested := base
	rested.targeting.AvoidMuscles = []string{"shoulders", "legs", "glutes"}
	rested.restMuscles = map[string]bool{"legs": true, "glutes": true}
	plan = planReservation(rested)
	reasons = reservationReasons(plan)
	joined = strings.Join(reasons, " ")
	if strings.Contains(joined, ":legs") || strings.Contains(joined, ":glutes") {
		t.Errorf("rested muscle booked: %q", joined)
	}
	muscleSlots := 0
	for _, slot := range plan {
		if slot.Muscle != "" {
			muscleSlots++
		}
	}
	// Threshold 5 minus two rested groups books three groups:
	// chest primary plus back/core coverage, not arms to compensate.
	if muscleSlots != 3 || strings.Contains(joined, "coverage:arms") {
		t.Errorf("rested threshold plan = %v, want three muscle slots", reasons)
	}
}

func indexOf(list []string, want string) int {
	for i, item := range list {
		if item == want {
			return i
		}
	}
	return -1
}

func TestFeedbackReservationAndCompensationFilters(t *testing.T) {
	compound := mechExercise("compound-press", "chest", "Push", "compound", "arms")
	compound.PrimaryMuscles = []string{"chest", "legs"}
	compound.Muscles = []string{"chest", "legs", "arms"}
	pool := []model.Exercise{
		compound,
		mechExercise("chest-fly", "chest", "Push", "isolation"),
		mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
	}
	selection, records, _ := applyReservation(
		pipeline.ExerciseSelection{},
		[]pipeline.ReservationRecord{{Muscle: "chest", Reason: "coverage"}},
		pool, nil, nil, nil, 1, 0, map[string]bool{"legs": true},
		nil)
	if len(selection.Exercises) != 1 || selection.Exercises[0].ExerciseID != "chest-fly" || !records[0].Filled {
		t.Fatalf("rest-filtered reservation = %+v records %+v", selection, records)
	}

	// Emphasis at the slot cap does not swap away any-position
	// coverage: the slot reports unfilled instead.
	selection = pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "chest-fly", Phase: "work"},
		{ExerciseID: "pull-up", Phase: "work"},
		{ExerciseID: "crunch", Phase: "work"},
	}}
	emphasisPool := []model.Exercise{
		mechExercise("chest-fly", "chest", "Push", "isolation"),
		mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		mechExercise("crunch", "core", "Core", "isolation"),
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
	}
	got, records, _ := applyReservation(
		selection,
		[]pipeline.ReservationRecord{{Muscle: "legs", Reason: "challenge-emphasis"}},
		emphasisPool, nil, nil, nil, 3, 0, nil,
		nil)
	if records[0].Filled || len(got.Exercises) != 3 || got.Exercises[2].ExerciseID != "crunch" {
		t.Fatalf("emphasis broke coverage at cap: selection %+v records %+v", got, records)
	}

	// Compensation for a rest-removed exercise reallocates to a
	// surviving group and never picks a rested primary.
	selection = pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "chest-fly", Phase: "work"},
	}}
	removed := []model.Exercise{mechExercise("air-squat", "legs", "Squat", "compound", "glutes")}
	targeting := pipeline.MuscleTargeting{
		AvoidMuscles: []string{"legs"},
		Scores:       map[string]float64{"back": 1.2, "chest": 1.0, "core": 0.9},
	}
	got, compensations, injected := compensateConstraints(
		selection, removed, targeting, pool, nil, nil, nil, 2, map[string]bool{"legs": true},
		nil)
	if len(compensations) != 1 || compensations[0].Kind != "reallocation" ||
		compensations[0].Muscle != "back" || injected["back"] != "pull-up" {
		t.Fatalf("rest compensation = %+v injected %v selection %+v", compensations, injected, got)
	}
}

func TestFilterRestedSelectionAndLoad(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
		mechExercise("push-up", "chest", "Push", "compound", "legs"),
		mechExercise("pinned-lunge", "legs", "Lunge", "compound", "glutes"),
	}
	rest := map[string]bool{"legs": true}
	keep := map[string]bool{"pinned-lunge": true}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "air-squat", Phase: "warmup"},
		{ExerciseID: "air-squat", Phase: "work"},
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "pinned-lunge", Phase: "work"},
		{ExerciseID: "air-squat", Phase: "cooldown"},
	}}
	got := filterRestedSelection(selection, rest, keep, pool)
	var phases []string
	for _, sel := range got.Exercises {
		phases = append(phases, sel.Phase+":"+sel.ExerciseID)
	}
	want := []string{"warmup:air-squat", "work:push-up", "work:pinned-lunge", "cooldown:air-squat"}
	if !reflect.DeepEqual(phases, want) {
		t.Fatalf("rested selection = %v, want %v", phases, want)
	}

	load := pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{{Activities: []pipeline.ProgrammedActivity{{ExerciseID: "air-squat"}}}}},
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{{Activities: []pipeline.ProgrammedActivity{
			{ExerciseID: "air-squat"}, {ExerciseID: "push-up"}, {ExerciseID: "pinned-lunge"},
		}}}},
		{Type: "cooldown", Blocks: []pipeline.ProgrammedBlock{{Activities: []pipeline.ProgrammedActivity{{ExerciseID: "air-squat"}}}}},
	}}
	gotLoad := filterRestedLoad(load, rest, keep, pool)
	work := gotLoad.Routines[1].Blocks[0].Activities
	if len(work) != 2 || work[0].ExerciseID != "push-up" || work[1].ExerciseID != "pinned-lunge" {
		t.Fatalf("rested work load = %+v", work)
	}
	if len(gotLoad.Routines[0].Blocks[0].Activities) != 1 ||
		len(gotLoad.Routines[2].Blocks[0].Activities) != 1 {
		t.Fatalf("warmup/cooldown changed: %+v", gotLoad.Routines)
	}
	if unchanged := filterRestedLoad(load, nil, nil, pool); !reflect.DeepEqual(unchanged, load) {
		t.Fatal("no-rest load filter changed the load")
	}
}

func feedbackLoad(activities ...pipeline.ProgrammedActivity) pipeline.LoadProgramming {
	return pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
		{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{{Activities: []pipeline.ProgrammedActivity{
			{ExerciseID: "warmup-move", Duration: 60},
		}}}},
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{{Repeats: 2, Activities: activities}}},
	}}
}

func TestCautiousAndReadinessScaling(t *testing.T) {
	poolByID := map[string]model.Exercise{
		"bench-press":   mechExercise("bench-press", "chest", "Push", "compound", "arms"),
		"shoulder-hold": mechExercise("shoulder-hold", "shoulders", "Push", "isolation"),
		"pull-up":       mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		"warmup-move":   mechExercise("warmup-move", "core", "Core", "isolation"),
	}
	load := feedbackLoad(
		pipeline.ProgrammedActivity{ExerciseID: "bench-press", Reps: 10, WeightKg: 100, Rest: 30},
		pipeline.ProgrammedActivity{ExerciseID: "shoulder-hold", Duration: 60, Rest: 20},
		pipeline.ProgrammedActivity{ExerciseID: "pull-up", Reps: 10, WeightKg: 20, Rest: 30},
	)
	scaled, applied, cautiousScaled := applyCautiousLoad(
		load, []string{"chest", "shoulders"}, poolByID, map[string]bool{"bench-press": true}, 10,
	)
	work := scaled.Routines[1].Blocks[0].Activities
	if work[0].Reps != 10 || work[0].WeightKg != 100 {
		t.Fatalf("deloaded exercise double-scaled: %+v", work[0])
	}
	if work[1].Duration != 55 || work[1].Rest != 30 {
		t.Fatalf("cautious bodyweight activity = %+v, want 55s and rest returned", work[1])
	}
	if work[2].Reps != 10 || work[2].WeightKg != 20 {
		t.Fatalf("unflagged exercise cautious-scaled: %+v", work[2])
	}
	if !reflect.DeepEqual(applied, []string{"shoulders"}) || !cautiousScaled["shoulder-hold"] {
		t.Fatalf("cautious applied/scaled = %v/%v", applied, cautiousScaled)
	}

	// Readiness scales the remaining work, skips cautious work,
	// and leaves warmup alone.
	skip := map[string]bool{"shoulder-hold": true}
	scaled, detail, ok := applyReadinessScaling(scaled, pipeline.HealthAssessment{
		VolumeModifier: 0.85, IntensityModifier: 0.9,
	}, skip, 10)
	work = scaled.Routines[1].Blocks[0].Activities
	if !ok || !strings.Contains(detail, "volume at 85%") || !strings.Contains(detail, "intensity at 90%") {
		t.Fatalf("readiness detail = %q applied %v", detail, ok)
	}
	// the saved rep seconds return as rest on the declared
	// step: 30 + 4 quantizes back to 30.
	if work[0].Reps != 9 || work[0].WeightKg != 90 || work[0].Rest != 30 {
		t.Fatalf("readiness-scaled bench = %+v", work[0])
	}
	if work[1].Duration != 55 {
		t.Fatalf("cautious exercise readiness-scaled again: %+v", work[1])
	}
	if scaled.Routines[0].Blocks[0].Activities[0].Duration != 60 {
		t.Fatal("warmup readiness-scaled")
	}

	unchanged := feedbackLoad(pipeline.ProgrammedActivity{ExerciseID: "pull-up", Reps: 10, WeightKg: 20})
	got, detail, ok := applyReadinessScaling(unchanged, pipeline.HealthAssessment{
		VolumeModifier: 1, IntensityModifier: 1,
	}, nil, 10)
	if ok || detail != "" || !reflect.DeepEqual(got, unchanged) {
		t.Fatalf("neutral readiness = %+v %q %v", got, detail, ok)
	}
	got, detail, ok = applyReadinessScaling(unchanged, pipeline.HealthAssessment{
		VolumeModifier: 0.99, IntensityModifier: 0.99,
	}, nil, 10)
	if ok || detail != "" || !reflect.DeepEqual(got, unchanged) {
		t.Fatalf("rounding-only readiness claimed scaling: %+v %q %v", got, detail, ok)
	}

	activity := pipeline.ProgrammedActivity{Reps: 2, Rest: 179}
	if !scaleActivity(&activity, 0.1, 1, 10) || activity.Reps != 1 || activity.Rest != 180 {
		t.Fatalf("rep floor/rest cap = %+v", activity)
	}
	activity = pipeline.ProgrammedActivity{Duration: 20}
	if !scaleActivity(&activity, 0.1, 1, 10) || activity.Duration != 15 || activity.Rest != 10 {
		t.Fatalf("duration floor = %+v", activity)
	}
	activity = pipeline.ProgrammedActivity{WeightKg: 0.5}
	if scaleActivity(&activity, 1, 0.9, 10) || activity.WeightKg != 0.5 {
		t.Fatalf("light weight rounding = %+v", activity)
	}
}

func TestFeedbackEffectReasons(t *testing.T) {
	poolByID := map[string]model.Exercise{
		"push-up":       mechExercise("push-up", "chest", "Push", "compound", "arms"),
		"pull-up":       mechExercise("pull-up", "back", "Pull", "compound", "arms"),
		"shoulder-hold": mechExercise("shoulder-hold", "shoulders", "Push", "isolation"),
		"air-squat":     mechExercise("air-squat", "legs", "Squat", "compound", "glutes"),
	}
	fb := muscleFeedback{
		rest:      map[string]bool{"legs": true},
		soreRest:  map[string]bool{"legs": true},
		override:  []string{"chest"},
		emphasis:  map[string]int{"back": 2},
		jointPain: []string{"shoulders"},
		explicit:  map[string]bool{"chest": true},
	}
	load := feedbackLoad(
		pipeline.ProgrammedActivity{ExerciseID: "push-up", Reps: 8},
		pipeline.ProgrammedActivity{ExerciseID: "pull-up", Reps: 8},
		pipeline.ProgrammedActivity{ExerciseID: "shoulder-hold", Duration: 40},
	)
	reasons := feedbackEffectReasons(fb,
		[]pipeline.ReservationRecord{{Muscle: "back", Reason: "challenge-primary", Filled: true}},
		load, poolByID, []string{"shoulders"}, nil, nil, "load scaled for recovery: volume at 85% and intensity at 90%")
	var decisions []string
	for _, reason := range reasons {
		decisions = append(decisions, reason.Decision+":"+reason.Factor)
		if reason.Detail == "" {
			t.Errorf("empty reason detail: %+v", reason)
		}
	}
	want := []string{
		"feedback-rest:still-sore",
		"feedback-override:explicit-request",
		"feedback-emphasis:challenge-0-twice",
		"feedback-joint-pain:joint-pain",
		"feedback-readiness:recovery-scaling",
	}
	if !reflect.DeepEqual(decisions, want) {
		t.Fatalf("reasons = %v, want %v", decisions, want)
	}

	// Effects that did not land earn no line. The joint-pain
	// muscle absent from the programme is the one exception: the
	// avoided primary work is itself the applied effect.
	load = feedbackLoad(pipeline.ProgrammedActivity{ExerciseID: "air-squat", Reps: 8})
	reasons = feedbackEffectReasons(fb,
		[]pipeline.ReservationRecord{{Muscle: "back", Reason: "challenge-primary", Filled: false}},
		load, poolByID, nil, nil, nil, "")
	if len(reasons) != 1 || reasons[0].Decision != "feedback-joint-pain" ||
		!strings.Contains(reasons[0].Detail, "primary work avoided") {
		t.Fatalf("unapplied effects earned reasons: %+v", reasons)
	}
}

func TestFeedbackWhyTrailAndJudgeGrounding(t *testing.T) {
	feedbackReason := pipeline.DecisionReason{
		Decision: "feedback-readiness", Subject: "session load",
		Factor: "recovery-scaling", Detail: "load scaled for recovery: volume at 85% and intensity at 90%",
	}
	healthStep := dmStepWith("health state",
		[]model.DMQuestion{
			{ID: "recovery", Kind: "score", Levels: recoveryLevels},
			{ID: "recovery:why", Kind: "choice", Options: map[string]string{"sleep": "sleep last night: 5.5h"}},
		},
		[]model.DMAnswer{
			{ID: "recovery", Kind: "score", Score: 2},
			whyChoice("recovery:why", "sleep"),
		},
	)
	input := whyTrailInput{
		req:             &TrainingGenerationRequest{},
		health:          pipeline.HealthAssessment{VolumeModifier: 0.85, IntensityModifier: 0.9, ExtendWarmup: true},
		healthStep:      healthStep,
		feedbackReasons: []pipeline.DecisionReason{feedbackReason},
	}
	trail := buildWhyTrail(input)
	if len(trail) != 1 || trail[0].Decision != "feedback-readiness" {
		t.Fatalf("unapplied readiness trail = %+v, want feedback line only", trail)
	}
	input.readinessApplied = true
	trail = buildWhyTrail(input)
	foundRecovery := false
	for _, reason := range trail {
		if reason.Decision == "recovery" && reason.Factor == "sleep" {
			foundRecovery = true
		}
	}
	if !foundRecovery {
		t.Fatalf("applied readiness trail misses recovery line: %+v", trail)
	}

	selection := pipeline.ExerciseSelection{FeedbackReasons: []pipeline.DecisionReason{feedbackReason}}
	raw, err := json.Marshal(selection)
	if err != nil {
		t.Fatal(err)
	}
	step := model.NewLLMStep(model.LLMStep{Output: string(raw)})
	step.Step = string(pipeline.StepSelectExercises)
	_, _, _, _, _, reasons := JudgeContextFromSteps([]model.ModelStep{step})
	if !reflect.DeepEqual(reasons, []pipeline.DecisionReason{feedbackReason}) {
		t.Fatalf("judge reasons from steps = %+v", reasons)
	}
	state := judgeState(JudgeInput{DecisionReasons: reasons})
	if !strings.Contains(state, "DECISION REASONS") || !strings.Contains(state, feedbackReason.Detail) {
		t.Fatalf("judge state misses decision reasons:\n%s", state)
	}
}

// Cycle 025 validation defect 1: challenge emphasis on a muscle
// Jev already made primary deduplicated into a no-op. The extra
// slot must book, fill with a second distinct primary exercise
// displacing lower-priority coverage inside the same budget, and
// earn its reason only when the final programme shows it.
func TestEmphasisExtraSlotOnJevPrimary(t *testing.T) {
	base := reservationInput{
		targeting: pipeline.MuscleTargeting{
			PrimaryMuscles: []string{"chest", "legs"},
			Scores: map[string]float64{
				"chest": 1.8, "legs": 1.7, "back": 1.2, "core": 1.1,
				"glutes": 1.0, "arms": 0.9, "shoulders": 0.8,
			},
		},
		durationMinutes: 30,
		slotCount:       8,
	}
	// No signal, no extra slot.
	for _, slot := range planReservation(base) {
		if slot.Extra || strings.HasPrefix(slot.Reason, "challenge-") {
			t.Fatalf("no-feedback plan booked emphasis: %+v", slot)
		}
	}
	single := base
	single.emphasis = map[string]int{"chest": 1}
	plan := planReservation(single)
	var extra *pipeline.ReservationRecord
	distinct := map[string]bool{}
	for i := range plan {
		if plan[i].Muscle != "" {
			distinct[plan[i].Muscle] = true
		}
		if plan[i].Extra {
			extra = &plan[i]
		}
	}
	if extra == nil || extra.Muscle != "chest" || extra.Reason != "challenge-emphasis" {
		t.Fatalf("single-zero plan = %+v, want extra chest slot", plan)
	}
	if len(distinct) != 6 {
		t.Fatalf("booked groups = %v, want soft threshold 6 (extra adds no group)", distinct)
	}
	double := base
	double.emphasis = map[string]int{"chest": 2}
	foundDouble := false
	for _, slot := range planReservation(double) {
		if slot.Extra && slot.Muscle == "chest" && slot.Reason == "challenge-primary" {
			foundDouble = true
		}
	}
	if !foundDouble {
		t.Fatal("double-zero plan misses the extra challenge-primary slot")
	}

	// The full-body 30-minute shape: eight selected exercises, one
	// chest-primary, duplicate back coverage. The extra slot swaps
	// in a second chest-primary exercise at the same work count
	// and never drops any-position coverage below the floor of 6.
	pool := []model.Exercise{
		mechExercise("bench-press", "chest", "Push", "compound", "shoulders"),
		mechExercise("close-grip-press", "chest", "Push", "compound", "shoulders"),
		mechExercise("bench-squat", "legs", "Squat", "compound", "glutes"),
		mechExercise("bent-row", "back", "Pull", "compound", "arms"),
		mechExercise("supported-row", "back", "Pull", "compound"),
		mechExercise("curl", "arms", "Isolation", "isolation"),
		mechExercise("arnold-press", "shoulders", "Push", "compound", "arms"),
		mechExercise("crunch", "core", "Core", "isolation"),
		mechExercise("lying-femoral", "glutes", "Hinge", "isolation", "legs"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "bench-press", Phase: "work"},
		{ExerciseID: "bench-squat", Phase: "work"},
		{ExerciseID: "bent-row", Phase: "work"},
		{ExerciseID: "supported-row", Phase: "work"},
		{ExerciseID: "curl", Phase: "work"},
		{ExerciseID: "arnold-press", Phase: "work"},
		{ExerciseID: "crunch", Phase: "work"},
		{ExerciseID: "lying-femoral", Phase: "work"},
	}}
	got, records, _ := applyReservation(selection, plan, pool, nil, nil, nil, 8, 6, nil, nil)
	byID := map[string]model.Exercise{}
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	if count := primaryExerciseCount(got, byID, "chest"); count != 2 {
		t.Fatalf("chest primary exercises = %d, want 2 (selection %+v)", count, got.Exercises)
	}
	work := 0
	for _, sel := range got.Exercises {
		if sel.Phase == "work" {
			work++
		}
	}
	if work != 8 {
		t.Fatalf("work count = %d, want the same budget of 8", work)
	}
	_, anyPos, _, _ := selectionCoverage(got, byID)
	if len(anyPos) < 6 {
		t.Fatalf("any-position coverage = %v, below the soft floor of 6", anyPos)
	}
	var extraRecord pipeline.ReservationRecord
	for _, record := range records {
		if record.Extra {
			extraRecord = record
		}
	}
	if !extraRecord.Filled || extraRecord.ExerciseID != "close-grip-press" {
		t.Fatalf("extra record = %+v, want filled with close-grip-press", extraRecord)
	}

	// A selection already carrying two chest-primary exercises
	// fills the extra slot by coverage, with no swap.
	got, records, _ = applyReservation(got, plan, pool, nil, nil, nil, 8, 6, nil, nil)
	for _, record := range records {
		if record.Extra && (!record.Filled || record.Note != "extra slot covered by the selection") {
			t.Fatalf("covered extra record = %+v", record)
		}
	}

	// The reason follows the final programme: one chest-primary
	// exercise in the load earns no line, two earn the extra-slot
	// line.
	fb := muscleFeedback{emphasis: map[string]int{"chest": 1}}
	oneChest := feedbackLoad(pipeline.ProgrammedActivity{ExerciseID: "bench-press", Reps: 10})
	if reasons := feedbackEffectReasons(fb, records, oneChest, byID, nil, nil, nil, ""); len(reasons) != 0 {
		t.Fatalf("extra emphasis with one primary exercise earned a reason: %+v", reasons)
	}
	twoChest := feedbackLoad(
		pipeline.ProgrammedActivity{ExerciseID: "bench-press", Reps: 10},
		pipeline.ProgrammedActivity{ExerciseID: "close-grip-press", Reps: 10},
	)
	reasons := feedbackEffectReasons(fb, records, twoChest, byID, nil, nil, nil, "")
	if len(reasons) != 1 || reasons[0].Decision != "feedback-emphasis" ||
		!strings.Contains(reasons[0].Detail, "extra primary chest slot") {
		t.Fatalf("extra emphasis reasons = %+v", reasons)
	}
	// No signal earns no line even with the programme in place.
	if reasons := feedbackEffectReasons(muscleFeedback{}, records, twoChest, byID, nil, nil, nil, ""); len(reasons) != 0 {
		t.Fatalf("no-signal reasons = %+v", reasons)
	}

	// Load survival: a dropped second exercise returns; a load
	// already carrying both is untouched.
	dropped, _ := enforceEmphasisLoad(oneChest, records, got, byID, map[string]string{}, survivalGuard{})
	if count := loadPrimaryExerciseCount(dropped, byID, "chest"); count != 2 {
		t.Fatalf("enforced load chest exercises = %d, want 2", count)
	}
	kept, _ := enforceEmphasisLoad(twoChest, records, got, byID, map[string]string{}, survivalGuard{})
	if !reflect.DeepEqual(kept, twoChest) {
		t.Fatalf("enforceEmphasisLoad changed a complete load: %+v", kept)
	}
}

// Two zeroes running guarantee the extra slot where a single zero
// only nudges: when the only displaceable exercise is a Jev
// primary's sole exercise, the single form stays unfilled (and
// reasonless) while the double form displaces it above the floor.
func TestEmphasisExtraSlotDoubleStrongerThanSingle(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("bench-press", "chest", "Push", "compound", "shoulders"),
		mechExercise("close-grip-press", "chest", "Push", "compound", "shoulders"),
		mechExercise("bench-squat", "legs", "Squat", "compound", "glutes"),
		mechExercise("curl", "arms", "Isolation", "isolation"),
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "bench-press", Phase: "work"},
		{ExerciseID: "bench-squat", Phase: "work"},
		{ExerciseID: "curl", Phase: "work"},
	}}
	planFor := func(reason string) []pipeline.ReservationRecord {
		return []pipeline.ReservationRecord{
			{Muscle: "chest", Reason: "jev-primary"},
			{Muscle: "legs", Reason: "jev-primary"},
			{Muscle: "arms", Reason: "user-muscle"},
			{Muscle: "chest", Reason: reason, Extra: true},
		}
	}
	_, records, _ := applyReservation(selection, planFor("challenge-emphasis"),
		pool, nil, nil, nil, 3, 3, nil, nil)
	if records[3].Filled {
		t.Fatalf("single zero displaced a Jev primary: %+v", records[3])
	}
	got, records, _ := applyReservation(selection, planFor("challenge-primary"),
		pool, nil, nil, nil, 3, 3, nil, nil)
	if !records[3].Filled || records[3].ExerciseID != "close-grip-press" {
		t.Fatalf("double zero extra slot = %+v, want guaranteed fill", records[3])
	}
	ids := map[string]bool{}
	for _, sel := range got.Exercises {
		ids[sel.ExerciseID] = true
	}
	if ids["bench-squat"] || !ids["curl"] || !ids["bench-press"] {
		t.Fatalf("double-zero selection = %v, want legs displaced, user arms kept", ids)
	}
}

// Cycle 025 validation defect 2: the joint-pain accommodation
// reached copy unconditionally while the reason was gated on
// scaled load, so copy declared a cautious load on primary work
// the selection had avoided. Both forms now anchor to the
// applied effect, and no effect declares nothing.
func TestJointPainAnchoredEffectForms(t *testing.T) {
	poolByID := map[string]model.Exercise{
		"bench-squat": mechExercise("bench-squat", "legs", "Squat", "compound", "glutes"),
		"push-up":     mechExercise("push-up", "chest", "Push", "compound", "arms"),
	}
	fb := muscleFeedback{jointPain: []string{"legs"}}
	constraints := pipeline.ConstraintExtraction{
		Accommodations: append([]string{"use a chair"}, jointPainAccommodations(fb)...),
	}

	// Avoided form: no primary legs work, nothing to scale. The
	// reason and the copy-facing accommodation say avoided, and
	// neither declares a cautious load.
	avoidedLoad := feedbackLoad(pipeline.ProgrammedActivity{ExerciseID: "push-up", Reps: 10})
	reasons := feedbackEffectReasons(fb, nil, avoidedLoad, poolByID, nil, nil, nil, "")
	if len(reasons) != 1 || !strings.Contains(reasons[0].Detail, "legs primary work avoided") ||
		strings.Contains(reasons[0].Detail, "cautious") {
		t.Fatalf("avoided joint-pain reasons = %+v", reasons)
	}
	copyConstraints := copyFacingConstraints(constraints, fb, avoidedLoad, poolByID, nil)
	joined := strings.Join(copyConstraints.Accommodations, "; ")
	if !strings.Contains(joined, "no primary legs work in this session") ||
		strings.Contains(joined, "cautious, prudent load") ||
		!strings.Contains(joined, "use a chair") {
		t.Fatalf("avoided copy-facing accommodations = %q", joined)
	}
	if strings.Contains(copyConstraints.Summary, "cautious, prudent load") {
		t.Fatalf("avoided constraint summary claims cautious load: %q", copyConstraints.Summary)
	}

	// Scaled form: primary legs work present and scaled. The
	// cautious claim stands, in reason and accommodation alike.
	scaledLoad := feedbackLoad(pipeline.ProgrammedActivity{ExerciseID: "bench-squat", Reps: 10})
	reasons = feedbackEffectReasons(fb, nil, scaledLoad, poolByID, []string{"legs"}, nil, nil, "")
	if len(reasons) != 1 || !strings.Contains(reasons[0].Detail, "legs load kept cautious") {
		t.Fatalf("scaled joint-pain reasons = %+v", reasons)
	}
	copyConstraints = copyFacingConstraints(constraints, fb, scaledLoad, poolByID, []string{"legs"})
	joined = strings.Join(copyConstraints.Accommodations, "; ")
	if !strings.Contains(joined, "cautious, prudent load on legs-primary work") {
		t.Fatalf("scaled copy-facing accommodations = %q", joined)
	}

	// No effect: primary work present but unscaled, no explicit
	// ask. No reason, and the guidance phrase never reaches copy.
	reasons = feedbackEffectReasons(fb, nil, scaledLoad, poolByID, nil, nil, nil, "")
	if len(reasons) != 0 {
		t.Fatalf("unscaled joint pain earned a reason: %+v", reasons)
	}
	copyConstraints = copyFacingConstraints(constraints, fb, scaledLoad, poolByID, nil)
	joined = strings.Join(copyConstraints.Accommodations, "; ")
	if strings.Contains(joined, "joint pain") || !strings.Contains(joined, "use a chair") {
		t.Fatalf("no-effect copy-facing accommodations = %q", joined)
	}

	// The explicit form keeps its reason: asked for, kept in the
	// session, conflict recorded upstream.
	explicitFB := muscleFeedback{
		jointPain: []string{"legs"},
		explicit:  map[string]bool{"legs": true},
	}
	reasons = feedbackEffectReasons(explicitFB, nil, scaledLoad, poolByID, nil, nil, nil, "")
	if len(reasons) != 1 || !strings.Contains(reasons[0].Detail, "load kept cautious") {
		t.Fatalf("explicit joint-pain reasons = %+v", reasons)
	}
	// An explicit ask the programme dropped is not avoidance.
	if reasons := feedbackEffectReasons(explicitFB, nil, avoidedLoad, poolByID, nil, nil, nil, ""); len(reasons) != 0 {
		t.Fatalf("dropped explicit joint pain earned a reason: %+v", reasons)
	}

	// Absence explained without the flag earns no avoided line:
	// still-sore rest owns it, a literal program is the user's
	// schema, and a targeted request never asked for the muscle.
	for name, variant := range map[string]muscleFeedback{
		"rested": {
			jointPain: []string{"legs"}, rest: map[string]bool{"legs": true},
			soreRest: map[string]bool{"legs": true},
		},
		"explicit-program": {jointPain: []string{"legs"}, explicitProgram: true},
		"targeted":         {jointPain: []string{"legs"}, targeted: true},
	} {
		if reasons := feedbackEffectReasons(variant, nil, avoidedLoad, poolByID, nil, nil, nil, ""); name != "rested" && len(reasons) != 0 {
			t.Fatalf("%s joint pain earned an avoided reason: %+v", name, reasons)
		} else if name == "rested" && (len(reasons) != 1 || reasons[0].Decision != "feedback-rest") {
			t.Fatalf("rested joint pain reasons = %+v, want the rest line only", reasons)
		}
	}
}

// Cycle 025 validation defect 3: readiness copy declared an
// extended warmup that never happened and two percentage pairs
// one point apart, from the recovery text and from the scaling
// reason. The copy-facing record carries percentages only in
// the readiness reason, and no warmup claim at all.
func TestReadinessCopyRecordSinglePercentageSource(t *testing.T) {
	rationale := "recovery rated \"fatigued\" (score 1.60 of 4): volume at 59%, intensity at 72%"
	healthStep := dmStepWith("health state",
		[]model.DMQuestion{
			{ID: "recovery", Kind: "score", Levels: recoveryLevels},
			{ID: "recovery:why", Kind: "choice", Options: map[string]string{"hrv": "HRV 30ms (baseline 45ms)"}},
		},
		[]model.DMAnswer{
			{ID: "recovery", Kind: "score", Score: 1.6},
			whyChoice("recovery:why", "hrv"),
		},
	)
	pickStep := dmStepWith("pick state",
		[]model.DMQuestion{
			{ID: "type", Kind: "choice", Options: map[string]string{"free_weights": "free weights"}},
			{ID: "type:why", Kind: "choice", Options: map[string]string{"recovery": rationale}},
		},
		[]model.DMAnswer{
			{ID: "type", Kind: "choice", Choice: "free_weights"},
			whyChoice("type:why", "recovery"),
		},
	)
	targetingStep := dmStepWith("targeting state",
		[]model.DMQuestion{
			{ID: "targeting:why", Kind: "choice", Options: map[string]string{"recovery": rationale}},
		},
		[]model.DMAnswer{whyChoice("targeting:why", "recovery")},
	)
	readinessReason := pipeline.DecisionReason{
		Decision: "feedback-readiness", Subject: "session load",
		Factor: "recovery-scaling",
		Detail: "load scaled for recovery: volume at 59% and intensity at 72%, " +
			"with longer rests keeping the session length",
	}
	trail := buildWhyTrail(whyTrailInput{
		req: &TrainingGenerationRequest{Type: "free_weights"},
		health: pipeline.HealthAssessment{
			VolumeModifier: 0.585, IntensityModifier: 0.715,
			ExtendWarmup: true, Rationale: rationale,
		},
		healthStep:       healthStep,
		pickStep:         pickStep,
		targetingStep:    targetingStep,
		feedbackReasons:  []pipeline.DecisionReason{readinessReason},
		readinessApplied: true,
	})
	percentageLines := 0
	for _, line := range trail {
		if strings.Contains(strings.ToLower(line.Detail), "warmup") {
			t.Fatalf("why-trail claims a warmup change: %+v", line)
		}
		if strings.Contains(line.Detail, "%") {
			percentageLines++
			if line.Decision != "feedback-readiness" {
				t.Fatalf("percentages outside the readiness reason: %+v", line)
			}
		}
	}
	if percentageLines != 1 {
		t.Fatalf("percentage lines = %d, want the readiness reason only (trail %+v)", percentageLines, trail)
	}
}

// A filled extra emphasis slot survives the Jev-primary repair:
// two zeroes running may displace a Jev primary's sole exercise,
// and the repair must not swap the extra exercise back out.
func TestEmphasisProtectedFromPrimaryRepair(t *testing.T) {
	pool := []model.Exercise{
		mechExercise("bench-press", "chest", "Push", "compound", "shoulders"),
		mechExercise("close-grip-press", "chest", "Push", "compound", "shoulders"),
		mechExercise("bench-squat", "legs", "Squat", "compound", "glutes"),
		mechExercise("curl", "arms", "Isolation", "isolation"),
	}
	byID := map[string]model.Exercise{}
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "bench-press", Phase: "work"},
		{ExerciseID: "close-grip-press", Phase: "work"},
		{ExerciseID: "curl", Phase: "work"},
	}}
	reservations := []pipeline.ReservationRecord{
		{Muscle: "chest", Reason: "challenge-primary", Extra: true, Filled: true},
	}
	protected := emphasisProtectedIDs(selection, reservations, byID)
	if !protected["bench-press"] || !protected["close-grip-press"] || protected["curl"] {
		t.Fatalf("protected = %v, want the chest pair only", protected)
	}
	got, _ := ensureJevPrimaryCoverage(selection,
		map[string]float64{"chest": 1.8, "legs": 1.7},
		pool, nil, false, nil, nil, 3, protected, nil, nil)
	if count := primaryExerciseCount(got, byID, "chest"); count != 2 {
		t.Fatalf("chest primary exercises after repair = %d, want 2 (%+v)", count, got.Exercises)
	}
	// Without protection the repair swaps one chest exercise out
	// for the legs primary and undoes the extra slot.
	unprotected, _ := ensureJevPrimaryCoverage(selection,
		map[string]float64{"chest": 1.8, "legs": 1.7},
		pool, nil, false, nil, nil, 3, nil, nil, nil)
	if count := primaryExerciseCount(unprotected, byID, "chest"); count != 1 {
		t.Fatalf("unprotected chest exercises = %d, want 1 (repair undoes the slot)", count)
	}
}

// Rest step regression: the saved rep seconds the readiness
// and cautious scalers return as rest used to land precise to
// the second (a stepped rest plus four seconds per cut rep).
// The returned rest now quantizes to the step.
func TestScaleActivityRestQuantizes(t *testing.T) {
	// 10 reps cut to 9 saves 4 seconds: 150 + 4 = 154 -> 150.
	activity := pipeline.ProgrammedActivity{Reps: 10, Rest: 150}
	if !scaleActivity(&activity, 0.85, 1, 10) || activity.Reps != 9 ||
		activity.Rest != 150 {
		t.Errorf("readiness-scaled activity = %+v, want 9 reps and 150s rest",
			activity)
	}
	// 12 reps cut to 10 saves 8 seconds: 45 + 8 = 53 -> 50.
	activity = pipeline.ProgrammedActivity{Reps: 12, Rest: 45}
	if !scaleActivity(&activity, 0.85, 1, 10) || activity.Rest != 50 {
		t.Errorf("readiness-scaled activity = %+v, want 50s rest", activity)
	}
}

// Cycle 053: the prompt note names a barely challenged muscle
// and excludes rested and joint-pain muscles from that line.
func TestFeedbackPromptNoteBarelyChallenged(t *testing.T) {
	training, feedback := feedbackSession(1,
		map[string]int{"chest": 0, "back": 0, "legs": 0, "arms": 2},
		[]string{"legs"})
	req := feedbackRequest(sessionPair(training, feedback))
	req.StillSoreMuscles = []string{"back"}
	fb := deriveMuscleFeedback(req, elementResolution{}, false)
	note := feedbackPromptNote(fb)
	if !strings.Contains(note, "Barely challenged: chest") {
		t.Fatalf("prompt note misses barely challenged chest: %q", note)
	}
	if strings.Contains(note, "Barely challenged: back") ||
		strings.Contains(note, "Barely challenged: legs") ||
		strings.Contains(note, "Barely challenged: arms") {
		t.Fatalf("prompt note names an excluded muscle: %q", note)
	}
}
