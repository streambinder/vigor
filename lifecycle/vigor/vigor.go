// Package vigor adapts the engine to Vigor service paths, plus an
// explicit fake adapter for hermetic tests and engine proofs.
package vigor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/service"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Real drives Vigor in-process through the service layer. It needs
// an isolated user database: fake-time partition maintenance drops
// partitions older than fake today minus retention.
type Real struct {
	fake      *clock.Fake
	userID    uuid.UUID
	partnerID uuid.UUID
	gymIDs    map[string]string
	planID    uuid.UUID
	loc       *time.Location
	bootFn    func() error
}

// NewReal returns the real adapter. Setup validates environment.
func NewReal() *Real { return &Real{gymIDs: map[string]string{}} }

// Name identifies the adapter in the manifest.
func (r *Real) Name() string { return "real" }

// SetClock advances the domain clock to the simulated instant.
func (r *Real) SetClock(t time.Time) {
	if r.fake != nil {
		r.fake.Set(t)
	}
}

// Setup validates environment, installs the fake clock before
// database boot, and seeds user, profile, gyms, partner, and plan
// through service paths. Derived state is never seeded.
func (r *Real) Setup(p profiles.Profile, start time.Time) error {
	var missing []string
	for _, name := range []string{"DATABASE_URL", "KNOWLEDGE_URL"} {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if os.Getenv("OPENAI_ENDPOINT") == "" && os.Getenv("OPENROUTER_MODELS") == "" {
		missing = append(missing, "OPENAI_ENDPOINT or OPENROUTER_MODELS")
	}
	if len(missing) > 0 {
		return fmt.Errorf("real adapter environment missing: %s", strings.Join(missing, ", "))
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		return err
	}
	r.loc = loc
	r.fake = clock.NewFake(start)
	clock.Install(r.fake.Now)
	if r.bootFn != nil {
		if err := r.bootFn(); err != nil {
			return err
		}
	} else {
		if err := database.Init(); err != nil {
			return err
		}
		if err := llm.ValidateInferenceStrategy(); err != nil {
			return err
		}
		if err := llm.ValidateProviders(); err != nil {
			return err
		}
	}
	return r.seed(p, start)
}

// seed creates user, profile, gyms, partner, and plan. Split from
// Setup so hermetic tests can drive it on sqlite.
func (r *Real) seed(p profiles.Profile, start time.Time) error {
	user, err := createUser(p, start)
	if err != nil {
		return err
	}
	r.userID = user
	for _, gym := range p.Gyms {
		equipment, ok := profiles.Bundles[gym.Bundle]
		if !ok {
			return fmt.Errorf("unknown gym bundle %s", gym.Bundle)
		}
		created, err := service.CreateGym(user, gym.Bundle, equipment, nil, gym.Prompt)
		if err != nil {
			return fmt.Errorf("create gym %s: %w", gym.Bundle, err)
		}
		r.gymIDs[gym.Bundle] = created.ID.String()
	}
	if p.PartnerAvailable {
		partner := p
		partner.Name = "Partner"
		partnerID, err := createUser(partner, start)
		if err != nil {
			return err
		}
		r.partnerID = partnerID
	}
	if p.HasPlan {
		plan, err := service.CreatePlan(user, "Lifecycle plan", planDays(p))
		if err != nil {
			return fmt.Errorf("create plan: %w", err)
		}
		r.planID = plan.ID
	}
	return nil
}

func createUser(p profiles.Profile, start time.Time) (uuid.UUID, error) {
	user := model.User{
		ID:    uuid.New(),
		Email: fmt.Sprintf("lifecycle-%s-%s@example.invalid", p.ID, uuid.NewString()[:8]),
		Profile: model.Profile{
			Data:               datatypes.JSON("{}"),
			HealthDisconnected: p.HealthMode == "disconnected",
		},
	}
	if err := database.DB.Create(&user).Error; err != nil {
		return uuid.Nil, err
	}
	goals := p.Goals
	if len(goals) > service.MaxGoals {
		goals = goals[:service.MaxGoals]
	}
	injuries := []map[string]any{}
	for _, injury := range p.Injuries {
		injuries = append(injuries, map[string]any{
			"description": injury.Description, "year": start.Year() - injury.YearsAgo,
		})
	}
	data := map[string]any{
		"goals": goals, "injuries": injuries,
		"limitations": p.Limitations, "conditions": p.Conditions,
		"preferences": map[string]any{
			"exercises": p.FavoriteExercises, "equipment": p.FavoriteEquipment,
		},
	}
	prompt := p.DefaultPrompt
	_, err := service.UpdateProfile(user.ID, service.UpdateProfileParams{
		FirstName: p.Name, LastName: "Lifecycle",
		Birthdate: start.AddDate(-p.Age, 0, 0).Format("2006-01-02"),
		Gender:    p.Gender, Language: p.Language,
		Height: p.HeightCM, Weight: p.WeightKG,
		Prompt: &prompt, Data: data,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("update profile: %w", err)
	}
	return user.ID, nil
}

func planDays(p profiles.Profile) []model.PlanDay {
	days := []model.PlanDay{}
	for d := 0; d < 3; d++ {
		slots := []model.PlanSlot{}
		for _, exerciseID := range p.FavoriteExercises {
			slots = append(slots, model.PlanSlot{Alternatives: []model.PlanAlternative{
				{ExerciseID: exerciseID, Reps: 10},
			}})
		}
		days = append(days, model.PlanDay{
			Label: fmt.Sprintf("Day %d", d+1),
			Work: []model.PlanSection{{Blocks: []model.PlanBlock{
				{Repeats: 3, Slots: slots},
			}}},
		})
	}
	return days
}

// SyncHealth pushes one simulated health day through the sync path.
func (r *Real) SyncHealth(day health.Day, loc *time.Location) error {
	req := model.HealthSyncRequest{}
	if day.Metric != nil {
		metric := model.HealthSyncMetric{Date: day.Metric.Date}
		if day.Metric.SleepHours != nil {
			metric.SleepHours = *day.Metric.SleepHours
		}
		if day.Metric.RestingHR != nil {
			metric.RestingHR = int(*day.Metric.RestingHR)
		}
		if day.Metric.HRVRMSSD != nil {
			metric.HRVRMSSD = *day.Metric.HRVRMSSD
		}
		req.Metrics = append(req.Metrics, metric)
	}
	for _, session := range day.Sessions {
		req.Sessions = append(req.Sessions, model.HealthSyncSession{
			HCRecordID: session.RecordID, SourceApp: session.SourceApp,
			ExerciseType: session.ExerciseType, StartedAt: session.StartedAt,
			EndedAt: session.EndedAt, AvgHR: session.AvgHR, MaxHR: session.MaxHR,
		})
	}
	if day.Weight != nil {
		req.Weights = append(req.Weights, model.HealthSyncWeight{
			HCRecordID: day.Weight.RecordID, SourceApp: day.Weight.SourceApp,
			MeasuredAt: day.Weight.MeasuredAt, Weight: day.Weight.KG,
		})
	}
	_, err := service.SyncHealthData(r.userID, req, loc)
	return err
}

// Readiness returns today's score, or nil when Vigor has no signal.
func (r *Real) Readiness(loc *time.Location) (*int, error) {
	resp, err := service.GetReadinessToday(r.userID, loc, false)
	if err != nil || resp == nil {
		return nil, err
	}
	return &resp.Score, nil
}

// generationError classifies a Vigor generation failure for the
// engine retry: malformed or cancelled generation and a postponed
// plan session are retryable with the identical request; validation
// and configuration errors are not.
func generationError(err error) error {
	if errors.Is(err, service.ErrMalformedTraining) ||
		errors.Is(err, service.ErrGenerationCancelled) {
		return fmt.Errorf("%w: %w", engine.ErrGeneration, err)
	}
	return err
}

// Generate requests one training through plan or custom generation.
func (r *Real) Generate(req engine.GenerateRequest) (engine.Served, error) {
	var training *model.Training
	if req.UsePlan && r.planID != uuid.Nil {
		gymID, err := uuid.Parse(r.gymIDs[req.GymBundle])
		if err != nil {
			return engine.Served{}, err
		}
		generated, postpone, err := service.GeneratePlanTraining(r.userID, r.planID, "", &gymID, r.loc)
		if err != nil {
			return engine.Served{}, generationError(err)
		}
		if postpone != nil {
			return engine.Served{}, fmt.Errorf("%w: plan generation postponed at low readiness", engine.ErrGeneration)
		}
		training = generated
	} else {
		partners := []string{}
		if req.WithPartner && r.partnerID != uuid.Nil {
			partners = append(partners, r.partnerID.String())
		}
		requestJSON, _ := json.Marshal(map[string]any{"lifecycle": true, "gym": req.GymBundle})
		generated, err := service.GenerateTraining(
			context.Background(), r.userID, req.DurationMin, req.Equipment,
			r.gymIDs[req.GymBundle], req.Prompt, partners, req.SkipWarmup,
			req.Methodology, nil, req.Muscles, req.StillSore, req.Type,
			req.Flags, req.DisableGym, req.DisableDefault, requestJSON, r.loc, nil,
		)
		if err != nil {
			return engine.Served{}, generationError(err)
		}
		training = generated
	}
	return r.served(training)
}

func (r *Real) served(training *model.Training) (engine.Served, error) {
	activities := []athlete.Activity{}
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				meta, err := catalogExercise(activity.ExerciseID)
				if err != nil {
					return engine.Served{}, err
				}
				activities = append(activities, athlete.Activity{
					ID: activity.ID, ExerciseID: activity.ExerciseID, Name: activity.Name,
					Type: meta.Type, Mechanic: meta.Mechanic, Mode: meta.Mode, Phase: routine.Type,
					Flags: meta.Flags, PrimaryMuscles: meta.PrimaryMuscles,
					SecondaryMuscles: meta.SecondaryMuscles, Patterns: meta.MovementPattern,
					Equipment: meta.Equipment, Difficulty: meta.Difficulty,
					Sets: block.Repeats, Reps: activity.Reps, DurationSec: activity.Duration,
					RestSec: activity.Rest, WeightKG: activity.WeightKg,
				})
			}
		}
	}
	ref := ""
	if training.Trajectory != nil {
		ref = "trajectory:" + training.ID.String()
	}
	return engine.Served{TrainingID: training.ID.String(), Activities: activities, TrajectoryRef: ref}, nil
}

func catalogExercise(id string) (model.Exercise, error) {
	var exercise model.Exercise
	err := database.Knowledge.First(&exercise, "id = ?", id).Error
	if err != nil {
		return exercise, fmt.Errorf("catalog exercise %s: %w", id, err)
	}
	return exercise, nil
}

// Complete submits execution feedback through the completion path.
func (r *Real) Complete(served engine.Served, exec athlete.Execution, comment string, submitFeedback bool) error {
	actuals := map[string]model.ActivityActual{}
	challenge := map[string]int{}
	var jointPain []string
	quality := exec.Quality
	message := comment
	if submitFeedback {
		for id, actual := range exec.Actuals {
			actuals[id] = model.ActivityActual{
				Reps: actual.Reps, Duration: actual.DurationSec,
				WeightKg: actual.WeightKG, Skipped: actual.Skipped,
			}
		}
		// Athlete challenge is -2..2; Vigor stores 0 barely
		// challenged, 2 at the limit, neutral omitted.
		for muscle, rating := range exec.MuscleChallenge {
			switch {
			case rating <= -1:
				challenge[muscle] = 0
			case rating >= 1:
				challenge[muscle] = 2
			}
		}
		jointPain = exec.JointPain
	} else {
		message = ""
	}
	completedIn := exec.CompletedInMin * 60
	_, err := service.CompleteTraining(
		r.userID, served.TrainingID, &quality, "", message,
		map[string]string{}, actuals, nil, &completedIn, challenge, jointPain,
	)
	return err
}
