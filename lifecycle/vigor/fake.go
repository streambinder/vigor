package vigor

import (
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"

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
	// VariantActions records every disposed generation
	// variant (cycle 089); trainings mirrors served
	// trainings by ID for copy, refine and delete proofs.
	VariantActions []actor.VariantAction
	trainings      map[string]engine.Served
	planActive     bool
	planArchived   bool
	flows          int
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
	f.trainings = map[string]engine.Served{}
	f.planActive = p.HasPlan
	f.planArchived = false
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
		Goals:    pq.StringArray(req.Goals),
	}
	if req.UsePlan {
		planID := uuid.New()
		training.PlanID = &planID
		training.Methodology = "plan"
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
	served := engine.Served{
		TrainingID:     fmt.Sprintf("fake-training-%d", f.count),
		Training:       training,
		Activities:     activities,
		TrajectoryRef:  fmt.Sprintf("fake-trajectory-%d", f.count),
		PartnerPresent: req.WithPartner,
	}
	if req.UsePlan {
		day := f.planSnapshot(activities)
		training.PlanSnapshot = datatypes.NewJSONType(&day)
		training.PlanDayID = day.ID
		served.PlanDayID = day.ID
		served.PlanNextDayID = "fake-plan-day-1"
		if req.PlanDayChoice {
			served.PlanDayID = "fake-plan-day-2"
			training.PlanDayID = served.PlanDayID
		}
	}
	if f.trainings == nil {
		f.trainings = map[string]engine.Served{}
	}
	f.trainings[served.TrainingID] = served
	return served, nil
}

// planSnapshot builds the fake plan day over the served
// work, one slot per exercise with an OR alternative and a
// slot modifier on the first slot (cycle 089).
func (f *Fake) planSnapshot(activities []athlete.Activity) model.PlanDay {
	slots := []model.PlanSlot{}
	for _, act := range activities {
		if act.Phase != "work" {
			continue
		}
		alternatives := []model.PlanAlternative{
			{ExerciseID: act.ExerciseID, Reps: act.Reps},
		}
		if len(slots) == 0 && len(f.profile.FavoriteExercises) > 0 {
			alternatives[0].Modifiers = []string{"weighted vest"}
			alternatives = append(alternatives, model.PlanAlternative{
				ExerciseID: f.profile.FavoriteExercises[0], Reps: act.Reps,
			})
		}
		slots = append(slots, model.PlanSlot{
			ID:           fmt.Sprintf("fake-slot-%d", len(slots)),
			Alternatives: alternatives,
		})
	}
	return model.PlanDay{
		ID:    "fake-plan-day-1",
		Label: "Day 1",
		Work: []model.PlanSection{{
			ID: "fake-section", Label: "Main",
			Blocks: []model.PlanBlock{{
				ID: "fake-block", Repeats: 4, Slots: slots,
			}},
		}},
	}
}

// Complete accepts the execution and records it for assertions.
func (f *Fake) Complete(served engine.Served, exec athlete.Execution, comment string, submitFeedback bool) error {
	f.LastExecution = exec
	f.LastSubmitFeedback = submitFeedback
	f.Completions++
	return nil
}

// Variant mirrors every generation variant outcome for
// hermetic proofs (cycle 089). It proves engine mechanics
// only and is labelled fake in every manifest.
func (f *Fake) Variant(req engine.VariantRequest) (engine.VariantResult, error) {
	f.VariantActions = append(f.VariantActions, actor.VariantAction{
		Kind: req.Kind, Text: req.Text, Exercise: req.ExerciseID,
		DurationMin: req.DurationMin, Muscles: req.Muscles,
	})
	if f.trainings == nil {
		f.trainings = map[string]engine.Served{}
	}
	switch req.Kind {
	case "flow":
		duration := req.DurationMin
		if duration == 0 {
			duration = 15
		}
		f.flows++
		return engine.VariantResult{
			TrainingID: fmt.Sprintf("fake-flow-%d", f.flows),
			Metrics: map[string]float64{
				"flow_duration_min": float64(duration),
				"flow_pose_count":   12,
				"flow_listed_count": 2,
				"flow_completed":    1,
				"flow_deleted":      1,
			},
			Detail: "fake flow generate/list/complete/delete/list",
		}, nil
	case "progress-read":
		return engine.VariantResult{
			Metrics: map[string]float64{
				"recommended_duration_min": 40,
				"recommended_duration_max": 60,
				"recommended_sessions_min": 3,
				"recommended_sessions_max": 4,
				"current_week_days":        2,
				"history_weeks":            4,
				"progress_trainings":       float64(len(f.trainings)),
				"progress_partnered":       1,
				"pending_feedback_count":   0,
				"history_trainings":        float64(len(f.trainings)),
			},
			Detail: "fake weekly target and progress read",
		}, nil
	case "plan-create":
		if f.planActive {
			return engine.VariantResult{}, fmt.Errorf("fake plan already active")
		}
		f.planActive, f.planArchived = true, false
		return engine.VariantResult{
			Metrics: map[string]float64{"plan_days": 3, "plan_slot_modifiers": 3},
			Detail:  "fake plan created",
		}, nil
	case "plan-edit":
		if !f.planActive {
			return engine.VariantResult{}, fmt.Errorf("fake plan missing")
		}
		return engine.VariantResult{
			Metrics: map[string]float64{"plan_days": 3},
			Detail:  "fake plan edited",
		}, nil
	case "plan-archive":
		if !f.planActive {
			return engine.VariantResult{}, fmt.Errorf("fake plan missing")
		}
		f.planArchived = true
		return engine.VariantResult{
			Metrics: map[string]float64{"archived_generate_rejected": 1},
			Detail:  "fake plan archived",
		}, nil
	case "plan-restore":
		if !f.planActive {
			return engine.VariantResult{}, fmt.Errorf("fake plan missing")
		}
		f.planArchived = false
		return engine.VariantResult{Detail: "fake plan restored"}, nil
	case "refine", "copy-training":
		source, ok := f.trainings[req.TrainingID]
		if !ok {
			return engine.VariantResult{},
				fmt.Errorf("fake %s: unknown training %s", req.Kind, req.TrainingID)
		}
		f.count++
		clone := source
		clone.TrainingID = fmt.Sprintf("fake-training-%d", f.count)
		training := *source.Training
		clone.Training = &training
		if req.Kind == "refine" {
			parent := uuid.New()
			training.ParentID = &parent
		}
		f.trainings[clone.TrainingID] = clone
		return engine.VariantResult{
			Served: &clone, TrainingID: clone.TrainingID,
			Detail: "fake " + req.Kind,
		}, nil
	case "alternative-random":
		for _, id := range f.profile.FavoriteExercises {
			if id != req.ExerciseID {
				reps, rest := 10, 60
				return engine.VariantResult{
					ExerciseID: id, Reps: &reps, RestSec: &rest,
					Detail: "fake random alternative",
				}, nil
			}
		}
		return engine.VariantResult{},
			fmt.Errorf("fake alternative: no candidate")
	case "partner-add":
		if _, ok := f.trainings[req.TrainingID]; !ok {
			return engine.VariantResult{},
				fmt.Errorf("fake partner-add: unknown training %s", req.TrainingID)
		}
		return engine.VariantResult{
			Metrics: map[string]float64{"partner_count": 1},
			Detail:  "fake partner added",
		}, nil
	case "delete-training":
		if _, ok := f.trainings[req.TrainingID]; !ok {
			return engine.VariantResult{},
				fmt.Errorf("fake delete: unknown training %s", req.TrainingID)
		}
		delete(f.trainings, req.TrainingID)
		return engine.VariantResult{
			TrainingID: req.TrainingID, Detail: "fake training deleted",
		}, nil
	default:
		return engine.VariantResult{},
			fmt.Errorf("unknown variant kind %q", req.Kind)
	}
}
