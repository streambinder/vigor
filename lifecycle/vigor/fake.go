package vigor

import (
	"fmt"
	"time"

	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Fake is an explicit test double. It proves engine mechanics only
// and is labelled fake in every manifest. It is never a fallback.
type Fake struct {
	profile profiles.Profile
	clock   time.Time
	count   int
	synced  int
}

// NewFake returns the fake adapter.
func NewFake() *Fake { return &Fake{} }

// Name identifies the adapter in the manifest.
func (f *Fake) Name() string { return "fake" }

// SetClock records the simulated instant.
func (f *Fake) SetClock(t time.Time) { f.clock = t }

// Setup stores the profile.
func (f *Fake) Setup(p profiles.Profile, start time.Time) error {
	f.profile = p
	f.clock = start
	return nil
}

// SyncHealth counts synced days.
func (f *Fake) SyncHealth(day health.Day, loc *time.Location) error {
	f.synced++
	return nil
}

// Readiness returns a neutral score when health is connected.
func (f *Fake) Readiness(loc *time.Location) (*int, error) {
	if f.profile.HealthMode == "disconnected" {
		return nil, nil
	}
	score := 72
	return &score, nil
}

// Generate serves a deterministic session from favorite exercises
// plus generic work across muscle groups, honoring requested type
// and duration so engine proofs measure the engine, not the fake.
func (f *Fake) Generate(req engine.GenerateRequest) (engine.Served, error) {
	f.count++
	workType := req.Type
	if workType == "" && len(f.profile.TypeAffinity) > 0 {
		workType = f.profile.TypeAffinity[0]
	}
	if workType == "" {
		workType = "bodyweight"
	}
	activities := []athlete.Activity{}
	add := func(id, phase string, difficulty int, primary []string, equipment []string) {
		weight := 0.0
		if phase == "work" && workType != "bodyweight" && workType != "bands" {
			weight = f.profile.LoadAnchors[2]
		}
		activities = append(activities, athlete.Activity{
			ID:         fmt.Sprintf("fake-%d-%d", f.count, len(activities)),
			ExerciseID: id, Name: id, Type: workType, Mechanic: "compound",
			Mode: "reps", Phase: phase, PrimaryMuscles: primary,
			Patterns: []string{"Push"}, Equipment: equipment,
			Difficulty: difficulty, Sets: 4, Reps: 12, RestSec: 120,
			WeightKG: weight,
		})
	}
	if !req.SkipWarmup {
		add("warmup-mobility", "warmup", 15, []string{"core"}, nil)
	}
	workCount := req.DurationMin / 10
	if workCount < 3 {
		workCount = 3
	}
	equipment := req.Equipment
	for i := 0; i < workCount; i++ {
		muscleIndex := i % len(profiles.Muscles)
		muscle := profiles.Muscles[muscleIndex]
		difficulty := int(f.profile.Capacity[muscleIndex])
		if i < len(f.profile.FavoriteExercises) {
			add(f.profile.FavoriteExercises[i], "work", difficulty, []string{muscle}, equipment[:min(1, len(equipment))])
		} else {
			add(fmt.Sprintf("generic-work-%d", i), "work", difficulty, []string{muscle}, nil)
		}
	}
	if !req.SkipWarmup {
		add("cooldown-stretch", "cooldown", 12, []string{"legs"}, nil)
	}
	return engine.Served{
		TrainingID:    fmt.Sprintf("fake-training-%d", f.count),
		Activities:    activities,
		TrajectoryRef: fmt.Sprintf("fake-trajectory-%d", f.count),
	}, nil
}

// Complete accepts the execution.
func (f *Fake) Complete(served engine.Served, exec athlete.Execution, comment string, submitFeedback bool) error {
	return nil
}
