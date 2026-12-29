package athlete

import (
	"math/rand"
	"testing"

	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/profiles"
)

func testProfile() profiles.Profile {
	return profiles.Profile{
		ID:                   "test",
		Capacity:             [7]float64{72, 78, 64, 70, 74, 62, 66},
		SkillBase:            70,
		SkillOverrides:       map[string]float64{"Pull": 86},
		LoadAnchors:          [5]float64{8, 14, 24, 70, 60},
		Bodyweight:           [4]float64{35, 12, 60, 90},
		FatigueHalfLifeH:     30,
		SorenessSensitivity:  1,
		AdaptationPctWeek:    0.7,
		DetrainingPctWeek:    1.2,
		InjuryMultiplier:     1,
		JointSensitivity:     1,
		WeightKG:             74,
		WeightTrendKGMonth:   0.3,
		FeedbackCompleteness: 1,
		FeedbackHonesty:      1,
		AbandonPropensity:    0.1,
	}
}

func workAct(id string) Activity {
	return Activity{
		ID: id, ExerciseID: id, Type: "free_weights", Mechanic: "compound",
		Phase: "work", PrimaryMuscles: []string{"chest"},
		SecondaryMuscles: []string{"arms"}, Patterns: []string{"Push"},
		Difficulty: 65, Sets: 3, Reps: 10, WorkSec: 40,
		RestAfterSec: 90, RestSec: 90, WeightKG: 48,
		LoadClass: profiles.LoadClasses[4],
	}
}

func TestNewState(t *testing.T) {
	p := testProfile()
	p.Capacity[0] = 140
	p.SkillOverrides["Push"] = -5
	s := NewState(p)
	if s.Capacity[0] != 100 || s.SeedCapacity[0] != 100 {
		t.Errorf("capacity clamp: %v %v", s.Capacity[0], s.SeedCapacity[0])
	}
	if s.Skill["Pull"] != 86 || s.Skill["Push"] != 0 {
		t.Errorf("skill seed: %v", s.Skill)
	}
	if s.WeightKG != 74 || s.LoadAnchors[4] != 60 || s.DaysSinceTraining != 0 {
		t.Errorf("state seed: %+v", s)
	}
	s.Skill["Pull"] = 1
	if p.SkillOverrides["Pull"] != 86 {
		t.Error("skill map aliases profile")
	}
}

func TestDecayDay(t *testing.T) {
	p := testProfile()
	s := NewState(p)
	s.Fatigue[0] = 80
	s.Soreness[0] = 50
	s.DaysSinceTraining = 3
	s.DecayDay(p, 1, 0)
	if s.Fatigue[0] >= 80 || s.Fatigue[0] <= 0 {
		t.Errorf("fatigue decay: %v", s.Fatigue[0])
	}
	if s.Soreness[0] >= 50 {
		t.Errorf("soreness decay: %v", s.Soreness[0])
	}
	if s.DaysSinceTraining != 3 {
		t.Error("DecayDay touched DaysSinceTraining")
	}
	if s.WeightKG <= 74 {
		t.Errorf("weight trend: %v", s.WeightKG)
	}
	// Poor sleep and stress slow recovery; soreness peaks the day after.
	slow := NewState(p)
	slow.Fatigue[0] = 80
	slow.Soreness[0] = 50
	slow.DaysSinceTraining = 1
	slow.DecayDay(p, 0, 1)
	if slow.Fatigue[0] <= s.Fatigue[0] {
		t.Errorf("stress/sleep modifier: slow %v fast %v", slow.Fatigue[0], s.Fatigue[0])
	}
	if slow.Soreness[0] < 54.9 || slow.Soreness[0] > 55.1 {
		t.Errorf("soreness peak: %v", slow.Soreness[0])
	}
	// Zero half-life falls back; zero weight stays zero.
	p.FatigueHalfLifeH = 0
	zero := State{}
	zero.Fatigue[0] = 10
	zero.DecayDay(p, 2, -1)
	if zero.Fatigue[0] >= 10 || zero.WeightKG != 0 {
		t.Errorf("fallback decay: %+v", zero)
	}
}

func TestDetrainWeek(t *testing.T) {
	p := testProfile()
	s := NewState(p)
	s.Capacity[0] = 90 // above seed: decays toward 60% of seed
	s.Capacity[1] = 40 // below floor 46.8: untouched
	s.Skill["Pull"] = 86
	anchor := s.LoadAnchors[4]
	s.DetrainWeek(p)
	if s.Capacity[0] >= 90 || s.Capacity[0] <= 0.6*s.SeedCapacity[0] {
		t.Errorf("detrain capacity: %v", s.Capacity[0])
	}
	if s.Capacity[1] != 40 {
		t.Errorf("below-floor capacity moved: %v", s.Capacity[1])
	}
	if s.Skill["Pull"] >= 86 || s.Skill["Pull"] <= p.SkillBase {
		t.Errorf("detrain skill: %v", s.Skill["Pull"])
	}
	if s.LoadAnchors[4] >= anchor {
		t.Errorf("detrain anchor: %v", s.LoadAnchors[4])
	}
}

func TestExecuteCalibrated(t *testing.T) {
	p := testProfile()
	s := NewState(p)
	acts := []Activity{
		{ID: "w", ExerciseID: "w", Phase: "warmup", PrimaryMuscles: []string{"legs"}, Difficulty: 20, Sets: 1, DurationSec: 300},
		workAct("a"),
		{
			ID: "b", ExerciseID: "b", Type: "bodyweight", Mechanic: "compound", Phase: "work",
			PrimaryMuscles: []string{"back"}, Patterns: []string{"Pull"}, Difficulty: 70, Sets: 3, Reps: 8, RestSec: 90,
		},
		{ID: "c", ExerciseID: "c", Phase: "cooldown", PrimaryMuscles: []string{"legs"}, Difficulty: 15, Sets: 1, DurationSec: 180},
	}
	exec := Execute(p, &s, acts, rand.New(rand.NewSource(42)))
	if exec.DemandRatio < 0.5 || exec.DemandRatio > 1.4 {
		t.Errorf("demand ratio: %v", exec.DemandRatio)
	}
	if exec.Abandoned || !exec.Quality {
		t.Errorf("calibrated session abandoned or low quality: %+v", exec)
	}
	if exec.Actuals["a"].Reps == nil || *exec.Actuals["a"].Reps < 8 {
		t.Errorf("actual reps: %+v", exec.Actuals["a"])
	}
	if exec.Actuals["a"].WeightKG == nil || *exec.Actuals["a"].WeightKG != 48 {
		t.Errorf("actual weight: %+v", exec.Actuals["a"])
	}
	if exec.Actuals["w"].DurationSec == nil {
		t.Errorf("warmup actual: %+v", exec.Actuals["w"])
	}
	if _, ok := exec.MuscleChallenge["chest"]; !ok {
		t.Errorf("challenge missing chest: %v", exec.MuscleChallenge)
	}
	if s.Fatigue[0] <= 0 || s.Soreness[0] <= 0 {
		t.Errorf("fatigue/soreness not applied: %v %v", s.Fatigue, s.Soreness)
	}
	if s.Capacity[0] <= p.Capacity[0] {
		t.Errorf("no adaptation: %v", s.Capacity[0])
	}
	if s.LoadAnchors[4] <= p.LoadAnchors[4] {
		t.Errorf("no anchor adaptation: %v", s.LoadAnchors)
	}
	if s.Skill["Push"] <= p.SkillBase {
		t.Errorf("no skill growth: %v", s.Skill)
	}
	if exec.CompletedInMin <= 0 {
		t.Errorf("completed minutes: %d", exec.CompletedInMin)
	}
}

func TestExecuteDeterministicAndEmpty(t *testing.T) {
	p := testProfile()
	acts := []Activity{workAct("a"), workAct("b")}
	s1, s2 := NewState(p), NewState(p)
	e1 := Execute(p, &s1, acts, rand.New(rand.NewSource(7)))
	e2 := Execute(p, &s2, acts, rand.New(rand.NewSource(7)))
	if e1.DemandRatio != e2.DemandRatio || *e1.Actuals["a"].Reps != *e2.Actuals["a"].Reps {
		t.Error("same seed diverged")
	}
	s3 := NewState(p)
	if e := Execute(p, &s3, nil, nil); len(e.Actuals) != 0 || e.DemandRatio != 0 {
		t.Errorf("empty execution: %+v", e)
	}
	s4 := NewState(p)
	if e := Execute(p, &s4, acts, nil); e.DemandRatio <= 0 {
		t.Errorf("nil rng: %+v", e)
	}
	// Warmup-only session: ratio from all activities, no quality.
	s5 := NewState(p)
	warm := []Activity{{ID: "w", Phase: "warmup", PrimaryMuscles: []string{"legs"}, Difficulty: 20, Sets: 1, DurationSec: 60}}
	if e := Execute(p, &s5, warm, rand.New(rand.NewSource(1))); e.Quality || e.DemandRatio <= 0 {
		t.Errorf("warmup only: %+v", e)
	}
}

func TestExecuteOverloadAbandonsAndPain(t *testing.T) {
	p := testProfile()
	p.Capacity = [7]float64{30, 30, 30, 30, 30, 30, 30}
	p.SkillBase = 10
	p.JointSensitivity = 2
	p.InjuryMultiplier = 2
	p.AbandonPropensity = 1
	hard := workAct("hard")
	hard.Difficulty = 100
	hard.Sets = 6
	hard.Reps = 20
	hard.RestSec = 10
	hard.WeightKG = 90
	hard.Flags = []string{"plyometric", "ballistic", "unstable_surface"}
	acts := []Activity{hard, hard, hard, hard}
	acts[1].ID, acts[2].ID, acts[3].ID = "h2", "h3", "h4"
	abandoned, pain := false, false
	for seed := int64(0); seed < 50 && !(abandoned && pain); seed++ {
		s := NewState(p)
		exec := Execute(p, &s, acts, rand.New(rand.NewSource(seed)))
		if exec.DemandRatio <= 1.3 {
			t.Fatalf("overload ratio too low: %v", exec.DemandRatio)
		}
		abandoned = abandoned || exec.Abandoned
		pain = pain || len(exec.JointPain) > 0
		if exec.Abandoned && !exec.Actuals["h4"].Skipped {
			t.Error("abandoned tail not skipped")
		}
		if exec.MuscleChallenge["chest"] != 2 {
			t.Errorf("challenge rating: %v", exec.MuscleChallenge)
		}
	}
	if !abandoned || !pain {
		t.Errorf("abandoned=%v pain=%v over 50 seeds", abandoned, pain)
	}
}

func TestExecuteEasyAndFeedbackTraits(t *testing.T) {
	p := testProfile()
	p.Capacity = [7]float64{95, 95, 95, 95, 95, 95, 95}
	easy := workAct("easy")
	easy.Difficulty = 20
	easy.WeightKG = 5
	s := NewState(p)
	exec := Execute(p, &s, []Activity{easy}, rand.New(rand.NewSource(3)))
	if exec.MuscleChallenge["chest"] != -2 {
		t.Errorf("easy rating: %v ratio %v", exec.MuscleChallenge, exec.DemandRatio)
	}
	if *exec.Actuals["easy"].Reps < 10 {
		t.Errorf("easy over-performance: %v", *exec.Actuals["easy"].Reps)
	}
	// No feedback completeness: no challenge, no pain reports.
	p.FeedbackCompleteness = 0
	p.JointSensitivity = 5
	hard := workAct("hard")
	hard.Difficulty = 100
	hard.Flags = []string{"plyometric"}
	s2 := NewState(p)
	exec2 := Execute(p, &s2, []Activity{hard}, rand.New(rand.NewSource(3)))
	if len(exec2.MuscleChallenge) != 0 || len(exec2.JointPain) != 0 {
		t.Errorf("silent feedback leaked: %+v", exec2)
	}
	// Dishonest feedback softens ratings and inflates actuals.
	p.FeedbackCompleteness = 1
	p.FeedbackHonesty = 0
	p.Capacity = [7]float64{40, 40, 40, 40, 40, 40, 40}
	s3 := NewState(p)
	exec3 := Execute(p, &s3, []Activity{hard}, rand.New(rand.NewSource(3)))
	if exec3.MuscleChallenge["chest"] > 1 {
		t.Errorf("dishonest rating not softened: %v", exec3.MuscleChallenge)
	}
}

func TestDemandBranches(t *testing.T) {
	p := testProfile()
	s := NewState(p)
	cases := []Activity{
		{ID: "iso-small", Mechanic: "isolation", PrimaryMuscles: []string{"arms"}, Difficulty: 50, Sets: 3, Reps: 12, RestSec: 60, WeightKG: 8, LoadClass: profiles.LoadClasses[0]},
		{ID: "iso-large", Mechanic: "isolation", PrimaryMuscles: []string{"legs"}, Difficulty: 50, Sets: 3, Reps: 12, RestSec: 60, WeightKG: 14, LoadClass: profiles.LoadClasses[1]},
		{ID: "machine", Type: "machines_cables", Mechanic: "compound", PrimaryMuscles: []string{"legs"}, Difficulty: 50, Sets: 3, Reps: 10, RestSec: 90, WeightKG: 70, LoadClass: profiles.LoadClasses[3]},
		{ID: "large", Type: "free_weights", Mechanic: "compound", PrimaryMuscles: []string{"back"}, Difficulty: 50, Sets: 3, Reps: 10, RestSec: 90, WeightKG: 60, LoadClass: profiles.LoadClasses[4]},
		{ID: "core-hold", Type: "bodyweight", PrimaryMuscles: []string{"core"}, Patterns: []string{"Core"}, Difficulty: 50, Sets: 3, DurationSec: 90, RestSec: 60, LoadClass: profiles.LoadClasses[2]},
		{ID: "squat-bw", Type: "bodyweight", PrimaryMuscles: []string{"legs"}, Patterns: []string{"Squat"}, Difficulty: 50, Sets: 3, Reps: 60, RestSec: 60},
		{ID: "unknown", PrimaryMuscles: []string{"neck"}, Difficulty: 0, Sets: 0},
		{ID: "timed", Type: "special", PrimaryMuscles: []string{"legs"}, Patterns: []string{"Cardio"}, Difficulty: 50, Sets: 1, DurationSec: 600},
	}
	wantClass := []int{0, 1, 3, 4, 2, -1, -1, -1}
	for i, act := range cases {
		if got := loadClassIndex(act); got != wantClass[i] {
			t.Errorf("%s load class index %d, want %d", act.ID, got, wantClass[i])
		}
		if r := demandRatio(p, &s, act); r <= 0 || r > 3 {
			t.Errorf("%s ratio %v", act.ID, r)
		}
	}
	// Zero anchor and zero bodyweight reference stay neutral, no NaN.
	s.LoadAnchors = [5]float64{}
	p.Bodyweight = [4]float64{}
	if r := demandRatio(p, &s, cases[0]); r != r || r <= 0 {
		t.Errorf("zero anchor ratio %v", r)
	}
	bw := cases[5]
	if r := demandRatio(p, &s, bw); r != r || r <= 0 {
		t.Errorf("zero bodyweight ref ratio %v", r)
	}
	// Fatigue raises demand.
	fresh := NewState(testProfile())
	tired := NewState(testProfile())
	tired.Fatigue[0] = 90
	if demandRatio(p, &tired, workAct("a")) <= demandRatio(p, &fresh, workAct("a")) {
		t.Error("fatigue did not raise demand")
	}
}

func TestChallengeRatingScale(t *testing.T) {
	for ratio, want := range map[float64]int{0.5: -2, 0.7: -1, 1: 0, 1.2: 1, 1.5: 2} {
		if got := challengeRating(ratio); got != want {
			t.Errorf("rating(%v)=%d want %d", ratio, got, want)
		}
	}
}

// Slider feedback (cycle 051): every unique work exercise rates in
// the backend vocabulary, warmup and cooldown never rate, and the
// ok default stands when the simulated user does not engage.
func TestExecuteSliderFeedback(t *testing.T) {
	p := testProfile()
	p.Capacity = [7]float64{95, 95, 95, 95, 95, 95, 95}
	easy := workAct("easy")
	easy.Difficulty = 20
	easy.WeightKG = 5
	warm := Activity{ID: "w", ExerciseID: "warm", Phase: "warmup", PrimaryMuscles: []string{"legs"}, Difficulty: 10, Sets: 1, DurationSec: 60}
	s := NewState(p)
	exec := Execute(p, &s, []Activity{warm, easy, easy}, rand.New(rand.NewSource(3)))
	if got := exec.ActivityFeedback["easy"]; got != model.FeedbackTooEasy {
		t.Errorf("easy slider = %q, want %q", got, model.FeedbackTooEasy)
	}
	if _, ok := exec.ActivityFeedback["warm"]; ok {
		t.Errorf("warmup rated: %v", exec.ActivityFeedback)
	}
	if len(exec.ActivityFeedback) != 1 {
		t.Errorf("unique work exercises only: %v", exec.ActivityFeedback)
	}

	// Hard performed work caps at too_hard; unperformed work is
	// impossible; silent feedback leaves the ok default.
	p.Capacity = [7]float64{30, 30, 30, 30, 30, 30, 30}
	hard := workAct("hard")
	hard.Difficulty = 100
	hard.RestSec = 10
	s2 := NewState(p)
	exec2 := Execute(p, &s2, []Activity{hard}, rand.New(rand.NewSource(3)))
	if got := exec2.ActivityFeedback["hard"]; got != model.FeedbackTooHard && got != model.FeedbackImpossible {
		t.Errorf("hard slider = %q", got)
	}
	p.FeedbackCompleteness = 0
	s3 := NewState(p)
	exec3 := Execute(p, &s3, []Activity{hard}, rand.New(rand.NewSource(3)))
	if got := exec3.ActivityFeedback["hard"]; got != model.FeedbackOk {
		t.Errorf("silent slider = %q, want ok default", got)
	}
	if len(exec3.MuscleChallenge) != 0 {
		t.Errorf("silent challenge leaked: %v", exec3.MuscleChallenge)
	}
	// Dishonest feedback softens the slider toward ok.
	p.FeedbackCompleteness = 1
	p.FeedbackHonesty = 0
	p.Capacity = [7]float64{95, 95, 95, 95, 95, 95, 95}
	s4 := NewState(p)
	exec4 := Execute(p, &s4, []Activity{easy}, rand.New(rand.NewSource(3)))
	if got := exec4.ActivityFeedback["easy"]; got != model.FeedbackEasy {
		t.Errorf("dishonest slider = %q, want easy", got)
	}
}

func TestSliderRatingScale(t *testing.T) {
	for _, tt := range []struct {
		ratio     float64
		performed bool
		want      string
	}{
		{0.5, true, model.FeedbackTooEasy},
		{0.7, true, model.FeedbackEasy},
		{1, true, model.FeedbackOk},
		{1.2, true, model.FeedbackTooHard},
		{1.5, true, model.FeedbackTooHard},
		{1.5, false, model.FeedbackImpossible},
		{0.5, false, model.FeedbackImpossible},
	} {
		if got := sliderRating(tt.ratio, tt.performed); got != tt.want {
			t.Errorf("sliderRating(%v,%v) = %q, want %q", tt.ratio, tt.performed, got, tt.want)
		}
	}
	for rating, want := range map[string]string{
		model.FeedbackImpossible: model.FeedbackTooHard,
		model.FeedbackTooHard:    model.FeedbackOk,
		model.FeedbackEasy:       model.FeedbackOk,
		model.FeedbackTooEasy:    model.FeedbackEasy,
	} {
		if got := softenSlider(rating); got != want {
			t.Errorf("softenSlider(%q) = %q, want %q", rating, got, want)
		}
	}
}
