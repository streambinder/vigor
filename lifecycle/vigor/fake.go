package vigor

import (
	"fmt"
	"sort"
	"time"

	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/actor"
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
	// LastExecution and LastSubmitFeedback record the most recent
	// completion, so engine proofs can assert the feedback shape.
	LastExecution      athlete.Execution
	LastSubmitFeedback bool
	Completions        int
	// StateActions records every disposed state action, and
	// Gyms mirrors gym names to equipment, so engine proofs
	// assert the state the next generation reads.
	StateActions []actor.StateAction
	Gyms         map[string][]string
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
	f.Gyms = map[string][]string{}
	for _, gym := range p.Gyms {
		equipment := gym.Equipment
		if len(equipment) == 0 {
			equipment = profiles.Bundles[gym.Bundle]
		}
		f.Gyms[gym.Bundle] = append([]string(nil), equipment...)
	}
	return nil
}

// MaxGoals mirrors the backend profile goal cap for hermetic
// proofs; the real adapter reads the service constant.
func (f *Fake) MaxGoals() int { return 2 }

// ApplyState records the action and mirrors gyms and the
// visible profile, so the next fake generation serves the
// edited favorites at the edited gym.
func (f *Fake) ApplyState(action actor.StateAction, profile profiles.Profile) error {
	f.StateActions = append(f.StateActions, action)
	f.profile = profile
	if f.Gyms == nil {
		f.Gyms = map[string][]string{}
	}
	switch action.Kind {
	case "gym-create", "custom-location", "gym-equipment":
		f.Gyms[action.Gym] = append([]string(nil), action.Equipment...)
	case "gym-delete":
		delete(f.Gyms, action.Gym)
	case "gym-modifier-variants":
		for modifier := range action.ModifierVariants {
			found := false
			for _, item := range f.Gyms[action.Gym] {
				if item == modifier {
					found = true
				}
			}
			if !found {
				f.Gyms[action.Gym] = append(f.Gyms[action.Gym], modifier)
			}
		}
		sort.Strings(f.Gyms[action.Gym])
	}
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
// The structure is a real backend training: straight-set work
// blocks carry their rest on the block, and every derived value
// comes from the backend accessors, exactly as the real adapter
// serves it.
func (f *Fake) Generate(req engine.GenerateRequest) (engine.Served, error) {
	f.count++
	workType := req.Type
	if workType == "" && len(f.profile.TypeAffinity) > 0 {
		workType = f.profile.TypeAffinity[0]
	}
	if workType == "" {
		workType = "bodyweight"
	}
	methodology := req.Methodology
	if methodology == "" {
		methodology = "strength"
	}
	training := &model.Training{
		Name: "fake", Methodology: methodology,
		Duration: req.DurationMin * 60,
	}
	activities := []athlete.Activity{}
	add := func(id, phase string, difficulty int, primary []string, equipment []string) {
		weight := 0.0
		if phase == "work" && workType != "bodyweight" && workType != "bands" {
			weight = f.profile.LoadAnchors[2]
		}
		activity := model.Activity{
			ID:         fmt.Sprintf("fake-%d-%d", f.count, len(activities)),
			ExerciseID: id, Name: id, Reps: 12, WeightKg: weight,
		}
		block := model.Block{Repeats: 4, Rest: 120, Activities: []model.Activity{activity}}
		routine := model.Routine{Type: phase, Blocks: []model.Block{block}}
		training.Routines = append(training.Routines, routine)
		activities = append(activities, athlete.Activity{
			ID: activity.ID, ExerciseID: id, Name: id, Type: workType,
			Mechanic: "compound", Mode: "reps", Phase: phase,
			PrimaryMuscles: primary, Patterns: []string{"Push"}, Flags: req.Flags,
			Equipment: equipment, Difficulty: difficulty, Sets: block.Repeats,
			Reps: activity.Reps, WorkSec: model.ActivityWorkDuration(activity),
			RestAfterSec: block.EffectiveRestAfter(0),
			RestSec:      block.EffectiveInterval(0),
			WeightKG:     weight, LoadClass: profiles.LoadClasses[4],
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
	if len(req.ModifierVariants) > 0 {
		modifiers := make([]string, 0, len(req.ModifierVariants))
		for modifier := range req.ModifierVariants {
			modifiers = append(modifiers, modifier)
		}
		sort.Strings(modifiers)
		for i := range activities {
			if activities[i].Phase == "work" {
				activities[i].Modifiers = []string{modifiers[0]}
				activities[i].WeightKG = req.ModifierVariants[modifiers[0]][0]
				break
			}
		}
	}
	training.Duration = training.CalculateDuration()
	return engine.Served{
		TrainingID:     fmt.Sprintf("fake-training-%d", f.count),
		Training:       training,
		Activities:     activities,
		TrajectoryRef:  fmt.Sprintf("fake-trajectory-%d", f.count),
		PartnerPresent: req.WithPartner,
	}, nil
}

// Complete accepts the execution and records it for assertions.
func (f *Fake) Complete(served engine.Served, exec athlete.Execution, comment string, submitFeedback bool) error {
	f.LastExecution = exec
	f.LastSubmitFeedback = submitFeedback
	f.Completions++
	return nil
}
