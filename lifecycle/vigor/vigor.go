// Package vigor adapts the engine to Vigor service paths, plus an
// explicit fake adapter for hermetic tests and engine proofs.
package vigor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/service"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/oracle"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Real drives Vigor in-process through the service layer. It needs
// an isolated user database: fake-time partition maintenance drops
// partitions older than fake today minus retention.
type Real struct {
	fake        *clock.Fake
	userID      uuid.UUID
	partnerID   uuid.UUID
	gymIDs      map[string]string
	planID      uuid.UUID
	loc         *time.Location
	bootFn      func() error
	loadClasses []model.LoadClass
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
		equipment := gym.Equipment
		if len(equipment) == 0 {
			bundle, ok := profiles.Bundles[gym.Bundle]
			if !ok {
				return fmt.Errorf("unknown gym bundle %s", gym.Bundle)
			}
			equipment = bundle
		}
		created, err := service.CreateGym(user, gym.Bundle, equipment, gym.ModifierVariants, gym.Prompt)
		if err != nil {
			return fmt.Errorf("create gym %s: %w", gym.Bundle, err)
		}
		r.gymIDs[gym.Bundle] = created.ID.String()
	}
	// Social seed partner for every profile (cycle 089,
	// declared): partner generation and partner add
	// exercise the pair paths across all profiles. The
	// partner's own life is not simulated.
	partner := p
	partner.Name = "Partner"
	partnerID, err := createUser(partner, start)
	if err != nil {
		return err
	}
	r.partnerID = partnerID
	if p.HasPlan {
		var catalog []model.Exercise
		if database.Knowledge != nil {
			if err := database.Knowledge.Find(&catalog).Error; err != nil {
				return fmt.Errorf("load plan catalog: %w", err)
			}
		}
		plan, err := service.CreatePlan(user, "Lifecycle plan",
			planDays(p, catalog, r.modifiers()))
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
	data := profileData(p, goals, injuries)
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

// profileData renders the backend profile data map. Aversions
// seed through the limitations proxy (cycle 088, declared):
// the backend profile has no aversion field, so each aversion
// rides the limitations text the conditions reader consumes.
func profileData(p profiles.Profile, goals []string, injuries []map[string]any) map[string]any {
	limitations := append([]string(nil), p.Limitations...)
	for _, aversion := range p.Aversions {
		limitations = append(limitations, "avoid: "+aversion)
	}
	// The service goal cap check reads []any; a []string
	// would slip past it, so goals render in that shape and
	// the backend cap actually judges the update.
	return map[string]any{
		"goals": anyStrings(goals), "injuries": injuries,
		"limitations": limitations, "conditions": p.Conditions,
		"preferences": map[string]any{
			"exercises": p.FavoriteExercises,
			"equipment": anyStrings(p.FavoriteEquipment),
		},
	}
}

func anyStrings(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

// MaxGoals is the backend profile goal cap, read from the
// service layer.
func (r *Real) MaxGoals() int { return service.MaxGoals }

// ApplyState persists one disposed state action through the
// backend service layer as-is (cycle 088). The default gym
// is an app-local preference with no backend record: the
// engine state is its record, and generation reads it there.
func (r *Real) ApplyState(action actor.StateAction, profile profiles.Profile) error {
	switch action.Kind {
	case "gym-create", "custom-location":
		created, err := service.CreateGym(r.userID, action.Gym,
			action.Equipment, action.ModifierVariants, action.Text)
		if err != nil {
			return err
		}
		r.gymIDs[action.Gym] = created.ID.String()
		return nil
	case "gym-equipment", "gym-prompt", "gym-modifier-variants":
		gymID, err := uuid.Parse(r.gymIDs[action.Gym])
		if err != nil {
			return fmt.Errorf("state action %s: unknown gym %q", action.Kind, action.Gym)
		}
		params := service.UpdateGymParams{}
		switch action.Kind {
		case "gym-equipment":
			params.Equipment = &action.Equipment
		case "gym-prompt":
			params.Prompt = &action.Text
		case "gym-modifier-variants":
			params.ModifierVariants = &action.ModifierVariants
			// The app records selected weighted modifiers as
			// gym equipment; mirror the live equipment set.
			for _, gym := range profile.Gyms {
				if gym.Bundle == action.Gym {
					equipment := gym.Equipment
					params.Equipment = &equipment
				}
			}
		}
		_, err = service.UpdateGym(r.userID, gymID, params)
		return err
	case "gym-delete":
		gymID, err := uuid.Parse(r.gymIDs[action.Gym])
		if err != nil {
			return fmt.Errorf("state action %s: unknown gym %q", action.Kind, action.Gym)
		}
		if err := service.DeleteGym(r.userID, gymID); err != nil {
			return err
		}
		delete(r.gymIDs, action.Gym)
		return nil
	case "gym-default":
		return nil
	case "sticky-prompt", "favorite-exercise-add", "favorite-exercise-remove",
		"favorite-equipment-add", "favorite-equipment-remove",
		"profile-goals", "profile-limitations", "profile-conditions",
		"profile-injury":
		injuries := []map[string]any{}
		for _, injury := range profile.Injuries {
			entry := map[string]any{"description": injury.Description}
			if injury.YearsAgo > 0 {
				entry["year"] = r.fake.Now().Year() - injury.YearsAgo
			}
			injuries = append(injuries, entry)
		}
		prompt := profile.DefaultPrompt
		_, err := service.UpdateProfile(r.userID, service.UpdateProfileParams{
			Prompt: &prompt,
			Data:   profileData(profile, profile.Goals, injuries),
		})
		return err
	default:
		return fmt.Errorf("unknown state action kind %q", action.Kind)
	}
}

// planDays builds the trainer-plan fixture: three days of main,
// accessory and finisher sections over the favorite exercises,
// each slot carrying a same-primary-muscle OR alternative from the
// catalog when one is servable with the profile gym equipment.
// Repeat counts scale so the estimated day duration lands closest
// to the profile duration band midpoint; warmup and cooldown
// blocks appear unless the profile skips them. Everything derives
// from profile and catalog data: no exercise is named in code.
func planDays(p profiles.Profile, catalog []model.Exercise, modifiers []model.Modifier) []model.PlanDay {
	favorites := p.FavoriteExercises
	if len(favorites) == 0 {
		return nil
	}
	target := (p.DurationMin + p.DurationMax) / 2 * 60
	if target <= 0 {
		target = 60 * 60
	}
	fixture := &planFixture{
		p: p, catalog: catalog, favorites: favorites, modifiers: modifiers,
	}
	fixture.index()
	days := make([]model.PlanDay, 0, 3)
	for d := 0; d < 3; d++ {
		best := fixture.day(d, 2)
		for repeats := 3; repeats <= 6; repeats++ {
			candidate := fixture.day(d, repeats)
			if absInt(planDayEstimate(candidate)-target) <
				absInt(planDayEstimate(best)-target) {
				best = candidate
			}
		}
		days = append(days, best)
	}
	return days
}

type planFixture struct {
	p         profiles.Profile
	catalog   []model.Exercise
	modifiers []model.Modifier
	favorites []string
	byID      map[string]model.Exercise
	equipment map[string]bool
	favorite  map[string]bool
}

func (f *planFixture) index() {
	f.byID = make(map[string]model.Exercise, len(f.catalog))
	for _, exercise := range f.catalog {
		f.byID[exercise.ID] = exercise
	}
	f.equipment = map[string]bool{}
	for _, gym := range f.p.Gyms {
		for _, id := range profiles.Bundles[gym.Bundle] {
			f.equipment[id] = true
		}
	}
	f.favorite = map[string]bool{}
	for _, id := range f.favorites {
		f.favorite[id] = true
	}
}

// servable reports whether the profile gym equipment covers the
// exercise equipment.
func (f *planFixture) servable(exercise model.Exercise) bool {
	for _, id := range exercise.Equipment {
		if !f.equipment[id] {
			return false
		}
	}
	return true
}

// slotModifier picks a knowledge modifier whose patterns
// match the exercise and whose antipatterns do not (cycle
// 089 plan slot modifiers). The auto-attached weight
// modifier never prescribes. No modifier is named in code.
func (f *planFixture) slotModifier(exerciseID string) string {
	for _, modifier := range f.modifiers {
		if modifier.ID == model.WeightModifierID {
			continue
		}
		matched := false
		for _, pattern := range modifier.Patterns {
			if ok, err := regexp.MatchString(pattern, exerciseID); err == nil && ok {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		blocked := false
		for _, pattern := range modifier.Antipatterns {
			if ok, err := regexp.MatchString(pattern, exerciseID); err == nil && ok {
				blocked = true
				break
			}
		}
		if !blocked {
			return modifier.ID
		}
	}
	return ""
}

// modifiers loads the knowledge modifier vocabulary, or
// none when the knowledge database is absent.
func (r *Real) modifiers() []model.Modifier {
	if database.Knowledge == nil {
		return nil
	}
	var modifiers []model.Modifier
	if err := database.Knowledge.Find(&modifiers).Error; err != nil {
		return nil
	}
	sort.Slice(modifiers, func(i, j int) bool {
		return modifiers[i].ID < modifiers[j].ID
	})
	return modifiers
}

// alternative picks the OR alternative for one favorite on one
// day: same primary muscle, servable equipment, reps dose,
// deterministic order rotated by day among the best candidates.
func (f *planFixture) alternative(favoriteID string, day int) string {
	favorite, ok := f.byID[favoriteID]
	if !ok {
		return ""
	}
	type candidate struct {
		id     string
		shared int
		same   bool
	}
	var candidates []candidate
	for _, exercise := range f.catalog {
		if f.favorite[exercise.ID] || exercise.Mode == "duration" ||
			!f.servable(exercise) {
			continue
		}
		shared := 0
		for _, muscle := range exercise.PrimaryMuscles {
			for _, want := range favorite.PrimaryMuscles {
				if muscle == want {
					shared++
				}
			}
		}
		if shared == 0 {
			continue
		}
		candidates = append(candidates, candidate{
			id: exercise.ID, shared: shared, same: exercise.Type == favorite.Type,
		})
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].shared != candidates[j].shared {
			return candidates[i].shared > candidates[j].shared
		}
		if candidates[i].same != candidates[j].same {
			return candidates[i].same
		}
		return candidates[i].id < candidates[j].id
	})
	top := min(3, len(candidates))
	return candidates[day%top].id
}

// rotated returns the favorites starting at the day offset, so the
// three plan days differ in order.
func (f *planFixture) rotated(day int) []string {
	out := make([]string, 0, len(f.favorites))
	for i := range f.favorites {
		out = append(out, f.favorites[(day+i)%len(f.favorites)])
	}
	return out
}

// slots builds one slot per rotated favorite at the given reps.
// With alternativeFirst the OR alternative leads the slot, as an
// accessory prescription would; the favorite stays the OR choice.
func (f *planFixture) slots(day, reps int, alternativeFirst bool) []model.PlanSlot {
	slots := []model.PlanSlot{}
	for _, favoriteID := range f.rotated(day) {
		alternatives := []model.PlanAlternative{{ExerciseID: favoriteID, Reps: reps}}
		if modifier := f.slotModifier(favoriteID); modifier != "" {
			alternatives[0].Modifiers = []string{modifier}
		}
		if alt := f.alternative(favoriteID, day); alt != "" {
			choice := model.PlanAlternative{ExerciseID: alt, Reps: reps}
			if alternativeFirst {
				alternatives = []model.PlanAlternative{choice, alternatives[0]}
			} else {
				alternatives = append(alternatives, choice)
			}
		}
		slots = append(slots, model.PlanSlot{Alternatives: alternatives})
	}
	return slots
}

// areaBlock builds a warmup or cooldown block: duration-mode
// catalog exercises sharing a primary muscle with the favorites,
// rotated by day, with a light favorite-exercise fallback when
// the catalog offers none.
func (f *planFixture) areaBlock(day, repeats, seconds int) []model.PlanBlock {
	muscles := map[string]bool{}
	for _, id := range f.favorites {
		for _, muscle := range f.byID[id].PrimaryMuscles {
			muscles[muscle] = true
		}
	}
	var candidates []string
	for _, exercise := range f.catalog {
		if f.favorite[exercise.ID] || exercise.Mode == "reps" ||
			!f.servable(exercise) {
			continue
		}
		for _, muscle := range exercise.PrimaryMuscles {
			if muscles[muscle] {
				candidates = append(candidates, exercise.ID)
				break
			}
		}
	}
	sort.Strings(candidates)
	rest := 15
	slots := []model.PlanSlot{}
	if len(candidates) > 0 {
		for i := 0; i < 2; i++ {
			id := candidates[(day*2+i)%len(candidates)]
			slots = append(slots, model.PlanSlot{Alternatives: []model.PlanAlternative{
				{ExerciseID: id, Duration: seconds, Rest: &rest},
			}})
		}
	} else {
		light := 30
		for _, id := range f.rotated(day)[:min(2, len(f.favorites))] {
			slots = append(slots, model.PlanSlot{Alternatives: []model.PlanAlternative{
				{ExerciseID: id, Reps: 8, Rest: &light},
			}})
		}
	}
	blockRest := 30
	return []model.PlanBlock{{Repeats: repeats, Rest: &blockRest, Slots: slots}}
}

func (f *planFixture) day(day, mainRepeats int) model.PlanDay {
	planDay := model.PlanDay{
		Label: fmt.Sprintf("Day %d", day+1),
		Work: []model.PlanSection{
			{Label: "Main", Blocks: []model.PlanBlock{
				{Repeats: mainRepeats, Slots: f.slots(day, 10, false)},
			}},
			{Label: "Accessory", Blocks: []model.PlanBlock{
				{Repeats: max(2, mainRepeats-1), Slots: f.slots(day, 12, true)},
			}},
			{Label: "Finisher", Blocks: []model.PlanBlock{
				{Repeats: max(2, mainRepeats-2), Slots: f.slots(day, 15, false)},
			}},
		},
	}
	if !f.p.SkipWarmupCooldown {
		planDay.Warmup = f.areaBlock(day, 2, 45)
		planDay.Cooldown = f.areaBlock(day+1, 1, 60)
	}
	return planDay
}

// planDayEstimate mirrors the backend duration semantics for a
// resolved plan day: work seconds per occurrence (duration, or
// reps at the backend per-rep tempo), activity rest inside a
// repeat, block rest at a repeat end, routine rest between
// areas, consecutive rests merged to the longer. The first
// alternative of each slot is the resolved choice estimate.
func planDayEstimate(day model.PlanDay) int {
	routines := [][]model.PlanBlock{}
	if len(day.Warmup) > 0 {
		routines = append(routines, day.Warmup)
	}
	for _, section := range day.Work {
		routines = append(routines, section.Blocks)
	}
	if len(day.Cooldown) > 0 {
		routines = append(routines, day.Cooldown)
	}
	type interval struct {
		rest    bool
		seconds int
	}
	var intervals []interval
	addRest := func(seconds int) {
		if seconds <= 0 {
			return
		}
		if n := len(intervals); n > 0 && intervals[n-1].rest {
			intervals[n-1].seconds = max(intervals[n-1].seconds, seconds)
			return
		}
		intervals = append(intervals, interval{rest: true, seconds: seconds})
	}
	for ri, blocks := range routines {
		for bi, block := range blocks {
			blockRest := 60
			if block.Rest != nil {
				blockRest = *block.Rest
			}
			for repeat := 0; repeat < block.Repeats; repeat++ {
				for si, slot := range block.Slots {
					if len(slot.Alternatives) == 0 {
						continue
					}
					alt := slot.Alternatives[0]
					work := alt.Duration
					if work == 0 && alt.Reps > 0 {
						work = alt.Reps * model.WeightActivityDurationPerRep
					}
					if work == 0 {
						work = 30
					}
					intervals = append(intervals, interval{seconds: work})
					last := ri == len(routines)-1 && bi == len(blocks)-1 &&
						repeat == block.Repeats-1 && si == len(block.Slots)-1
					if last {
						continue
					}
					if si < len(block.Slots)-1 {
						addRest(planAltRest(alt))
					} else {
						addRest(blockRest)
					}
				}
			}
		}
		if ri < len(routines)-1 {
			addRest(60)
		}
	}
	total := 0
	for _, iv := range intervals {
		total += iv.seconds
	}
	return total
}

// planAltRest mirrors the backend plan default rest for an
// alternative without a prescribed rest.
func planAltRest(alt model.PlanAlternative) int {
	if alt.Rest != nil {
		return *alt.Rest
	}
	switch {
	case alt.Duration > 0:
		return 60
	case alt.Reps < 6:
		return 120
	case alt.Reps <= 12:
		return 90
	default:
		return 60
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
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
// plan session are retryable with the identical request; typed
// availability errors map to the engine re-plan sentinels;
// validation and configuration errors are neither.
func generationError(err error) error {
	var typeUnavailable *service.TypeUnavailableError
	if errors.As(err, &typeUnavailable) {
		return fmt.Errorf("%w: %w", engine.ErrTypeUnavailable, err)
	}
	var flagUnavailable *service.FlagUnavailableError
	if errors.As(err, &flagUnavailable) {
		return fmt.Errorf("%w: %w", engine.ErrFlagUnavailable, err)
	}
	var poolEmpty *service.PoolEmptyError
	if errors.As(err, &poolEmpty) {
		binding := make([]engine.PoolRelaxation, 0, len(poolEmpty.Binding))
		for _, relaxation := range poolEmpty.Binding {
			binding = append(binding, engine.PoolRelaxation{
				Dimension: relaxation.Dimension, Count: relaxation.Count,
			})
		}
		return fmt.Errorf("%w: %w", &engine.PoolEmptyError{
			Binding: binding, MinPool: poolEmpty.MinPool,
		}, err)
	}
	if errors.Is(err, service.ErrMalformedTraining) ||
		errors.Is(err, service.ErrGenerationCancelled) {
		return fmt.Errorf("%w: %w", engine.ErrGeneration, err)
	}
	return err
}

// Generate requests one training through plan or custom generation.
func (r *Real) Generate(req engine.GenerateRequest) (engine.Served, error) {
	var training *model.Training
	partnerRequested := false
	if req.UsePlan && r.planID != uuid.Nil {
		// The session gym is context only: a bundle with no
		// seeded gym (travel hotel for a profile without one)
		// generates with no session gym, as custom generation
		// already tolerates the empty gym ID.
		var gymID *uuid.UUID
		if raw := r.gymIDs[req.GymBundle]; raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return engine.Served{}, err
			}
			gymID = &parsed
		}
		dayID := ""
		nextDayID := ""
		if plan, err := service.GetPlan(r.userID, r.planID); err == nil {
			nextDayID = plan.NextDayID
			if req.PlanDayChoice {
				for _, day := range plan.Days.Data() {
					if day.ID != "" && day.ID != nextDayID {
						dayID = day.ID
						break
					}
				}
			}
		}
		generated, postpone, err := service.GeneratePlanTraining(
			r.userID, r.planID, dayID, gymID, r.loc)
		if err != nil {
			return engine.Served{}, generationError(err)
		}
		if postpone != nil {
			return engine.Served{}, fmt.Errorf(
				"%w: readiness %d, day %s",
				engine.ErrPlanPostponed, postpone.ReadinessScore, postpone.DayID)
		}
		training = generated
		served, err := r.served(training, false)
		if err != nil {
			return engine.Served{}, err
		}
		served.PlanDayID = training.PlanDayID
		served.PlanNextDayID = nextDayID
		return served, nil
	} else {
		partners := []string{}
		if req.WithPartner && r.partnerID != uuid.Nil {
			partners = append(partners, r.partnerID.String())
			partnerRequested = true
		}
		requestJSON, _ := json.Marshal(map[string]any{"lifecycle": true, "gym": req.GymBundle})
		generated, err := service.GenerateTraining(
			context.Background(), r.userID, req.DurationMin, req.Equipment,
			r.gymIDs[req.GymBundle], req.Prompt, partners, req.SkipWarmup,
			req.Methodology, req.Goals, req.Muscles, req.StillSore, req.Type,
			req.Flags, req.DisableGym, req.DisableDefault, requestJSON, r.loc, nil,
		)
		if err != nil {
			return engine.Served{}, generationError(err)
		}
		training = generated
	}
	return r.served(training, partnerRequested)
}

// served flattens one served training for the latent model and
// keeps the structure itself as-is. Every derived value comes from
// the backend: work seconds, effective rest after the occurrence,
// effective interval before the exercise repeats, and the declared
// load class matched over canonical traits. The persisted copy
// drops the generation trajectory and user linkage; the structure
// is the replay evidence.
func (r *Real) served(training *model.Training, partnerRequested bool) (engine.Served, error) {
	classes, err := r.classes()
	if err != nil {
		return engine.Served{}, err
	}
	activities := []athlete.Activity{}
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for index, activity := range block.Activities {
				meta, err := catalogExercise(activity.ExerciseID)
				if err != nil {
					return engine.Served{}, err
				}
				loadClass := ""
				if class, ok := model.LoadClassFor(classes, meta); ok {
					loadClass = class.ID
				}
				activities = append(activities, athlete.Activity{
					ID: activity.ID, ExerciseID: activity.ExerciseID, Name: activity.Name,
					Type: meta.Type, Mechanic: meta.Mechanic, Mode: meta.Mode, Phase: routine.Type,
					Flags: meta.Flags, PrimaryMuscles: meta.PrimaryMuscles,
					SecondaryMuscles: meta.SecondaryMuscles, Patterns: meta.MovementPattern,
					Equipment: meta.Equipment, Modifiers: []string(activity.Modifiers),
					Difficulty: meta.Difficulty,
					Sets:       block.Repeats, Reps: activity.Reps, DurationSec: activity.Duration,
					WorkSec:      model.ActivityWorkDuration(activity),
					RestAfterSec: block.EffectiveRestAfter(index),
					RestSec:      block.EffectiveInterval(index),
					WeightKG:     activity.WeightKg, LoadClass: loadClass,
				})
			}
		}
	}
	ref := ""
	if training.Trajectory != nil {
		ref = "trajectory:" + training.ID.String()
	}
	replay := *training
	replay.Trajectory = nil
	replay.User = model.User{}
	replay.Gym = nil
	replay.Parent = nil
	exemptIDs, explicitProgram, equipmentExemptIDs, elements, excluded := selectionRecord(training)
	partnerPresent := false
	if partnerRequested {
		partners, err := service.GetTrainingPartners(r.userID, training.ID.String())
		if err != nil {
			return engine.Served{}, fmt.Errorf("training partners: %w", err)
		}
		partnerPresent = len(partners) > 0
	}
	ratio, targetCount, explicitCount := targetServed(training, activities)
	freshModifier, acceleratedIDs := acceleratedTargets(training, activities)
	return engine.Served{
		TrainingID: training.ID.String(), Training: &replay,
		Activities: activities, TrajectoryRef: ref,
		TypeExemptExerciseIDs:      exemptIDs,
		ExplicitProgram:            explicitProgram,
		EquipmentExemptExerciseIDs: equipmentExemptIDs,
		TargetServedRatio:          ratio,
		TargetCount:                targetCount,
		ExplicitTargetCount:        explicitCount,
		FreshModifier:              freshModifier,
		AcceleratedCount:           len(acceleratedIDs),
		AcceleratedExerciseIDs:     acceleratedIDs,
		ExplicitElements:           elements,
		ExcludedExerciseIDs:        excluded,
		PartnerPresent:             partnerPresent,
	}, nil
}

// acceleratedTargets reads the readiness-accelerated targets
// the load step recorded (cycle 082): the largest
// served-to-target ratio among them, the fresh modifier the
// demand gain is judged on, and their exercise IDs. An
// absent step contributes none.
func acceleratedTargets(
	training *model.Training,
	activities []athlete.Activity,
) (float64, []string) {
	if training.Trajectory == nil {
		return 0, nil
	}
	served := make(map[string]float64)
	for _, activity := range activities {
		if activity.Phase == "work" && activity.WeightKG > served[activity.ExerciseID] {
			served[activity.ExerciseID] = activity.WeightKG
		}
	}
	modifier := 0.0
	var ids []string
	for _, target := range llm.LoadTargetsFromSteps(training.Trajectory.Steps) {
		if target.ScalingReason != "readiness acceleration" ||
			target.WeightKg <= 0 {
			continue
		}
		weight, programmed := served[target.ExerciseID]
		if !programmed || weight <= target.WeightKg {
			continue
		}
		ids = append(ids, target.ExerciseID)
		if ratio := weight / target.WeightKg; ratio > modifier {
			modifier = ratio
		}
	}
	sort.Strings(ids)
	return modifier, ids
}

// targetServed measures the served weight against the priced
// load targets the load step recorded (cycle 085): the mean
// served-to-target ratio over priced work targets, their
// count, and the stated-dose count among them. Demand
// attribution separates a target priced low from a serve cut
// below its target. An absent step contributes none.
func targetServed(
	training *model.Training,
	activities []athlete.Activity,
) (float64, int, int) {
	if training.Trajectory == nil {
		return 0, 0, 0
	}
	served := make(map[string]float64)
	for _, activity := range activities {
		if activity.Phase == "work" && activity.WeightKG > served[activity.ExerciseID] {
			served[activity.ExerciseID] = activity.WeightKG
		}
	}
	sum, count, explicit := 0.0, 0, 0
	for _, target := range llm.LoadTargetsFromSteps(training.Trajectory.Steps) {
		weight, programmed := served[target.ExerciseID]
		if target.WeightKg <= 0 || !programmed {
			continue
		}
		sum += weight / target.WeightKg
		count++
		if target.Kind == "explicit" {
			explicit++
		}
	}
	if count == 0 {
		return 0, 0, 0
	}
	return sum / float64(count), count, explicit
}

// selectionRecord reads the code-written records the selection
// step carries: the type-filter exemptions (cycle 072), soft
// pins and the opener that beat the type pool filter and
// survival fills appended after load programming, and the
// explicit-program flag (cycle 075). The oracle exempts the
// first set from the work-type check, favorites exempt from
// the profile, and the flag from the duration band. An absent
// or unparsable step contributes none and not explicit,
// matching the backend step readers.
func selectionRecord(training *model.Training) ([]string, bool, []string, []oracle.ExplicitElement, []string) {
	equipmentExempt := map[string]bool{}
	// plan kept deviations are the plan bubble-up record
	// (cycle 083): the slot stayed despite missing equipment.
	for _, deviation := range training.PlanDeviations.Data() {
		if deviation.Kind == model.PlanDeviationKept && deviation.ExerciseID != "" {
			equipmentExempt[deviation.ExerciseID] = true
		}
	}
	if training.Trajectory == nil {
		return nil, false, sortedKeys(equipmentExempt), nil, nil
	}
	exempt := map[string]bool{}
	explicitProgram := false
	var elements []oracle.ExplicitElement
	excluded := map[string]bool{}
	for _, step := range training.Trajectory.Steps {
		if step.Step != string(pipeline.StepSelectExercises) {
			continue
		}
		output := step.LLM.Data().Output
		start := strings.Index(output, "{")
		if start < 0 {
			continue
		}
		var selection pipeline.ExerciseSelection
		decoder := json.NewDecoder(strings.NewReader(output[start:]))
		if err := decoder.Decode(&selection); err != nil {
			continue
		}
		for _, conflict := range selection.Conflicts {
			if conflict.Opponent == "type filter" && conflict.Winner == "prompt" &&
				conflict.ExerciseID != "" {
				exempt[conflict.ExerciseID] = true
			}
			// a kept explicit exercise records the equipment
			// conflict the prompt won (cycle 083).
			if conflict.Opponent == "equipment" && conflict.Winner == "prompt" &&
				conflict.ExerciseID != "" {
				equipmentExempt[conflict.ExerciseID] = true
			}
		}
		for _, survival := range selection.Survivals {
			if survival.Kind == "appended" && survival.ExerciseID != "" {
				exempt[survival.ExerciseID] = true
			}
		}
		if selection.ExplicitProgram {
			explicitProgram = true
		}
		// Bound prompt elements and exclusions (cycle 087):
		// an element the prompt lost in a recorded conflict
		// is explained; the oracle flags the silent rest.
		lost := map[string]bool{}
		for _, conflict := range selection.Conflicts {
			if conflict.Winner != "prompt" && conflict.ExerciseID != "" {
				lost[conflict.ExerciseID] = true
			}
		}
		for _, element := range selection.Elements {
			if element.ExerciseID == "" {
				continue
			}
			elements = append(elements, oracle.ExplicitElement{
				ExerciseID: element.ExerciseID, Kind: element.Kind,
				Source: element.Source, Explained: lost[element.ExerciseID],
			})
		}
		for _, exclusion := range selection.Excluded {
			if exclusion.ExerciseID != "" {
				excluded[exclusion.ExerciseID] = true
			}
		}
	}
	return sortedKeys(exempt), explicitProgram, sortedKeys(equipmentExempt),
		elements, sortedKeys(excluded)
}

func sortedKeys(set map[string]bool) []string {
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// classes loads the declared load classes from the knowledge
// database once; matching itself is the backend rule.
func (r *Real) classes() ([]model.LoadClass, error) {
	if r.loadClasses != nil {
		return r.loadClasses, nil
	}
	var classes []model.LoadClass
	if err := database.Knowledge.Find(&classes).Error; err != nil {
		return nil, fmt.Errorf("load classes: %w", err)
	}
	r.loadClasses = classes
	return classes, nil
}

func catalogExercise(id string) (model.Exercise, error) {
	var exercise model.Exercise
	err := database.Knowledge.First(&exercise, "id = ?", id).Error
	if err != nil {
		return exercise, fmt.Errorf("catalog exercise %s: %w", id, err)
	}
	return exercise, nil
}

// Complete submits execution feedback through the completion path,
// in the shape the app collects it: the per-exercise slider for
// unique work exercises, the per-muscle challenge deviations, joint
// pain in canonical groups, and work actuals carrying deviation
// fields only.
func (r *Real) Complete(served engine.Served, exec athlete.Execution, comment string, submitFeedback bool) error {
	activityFeedback, actuals, challenge, jointPain := completionPayload(served, exec, submitFeedback)
	message := comment
	if !submitFeedback {
		message = ""
	}
	completedIn := exec.CompletedInMin * 60
	_, err := service.CompleteTraining(
		r.userID, served.TrainingID, message,
		activityFeedback, actuals, &completedIn, challenge, jointPain,
	)
	return err
}

// completionPayload folds one execution into the completion shape.
// Without submitted feedback every channel is empty, as before. The
// latent muscle challenge (-2..2) translates to the app scale:
// easy reads barely challenged, hard reads at the limit, neutral
// omits. Values outside the canonical muscle vocabulary never
// reach the backend.
func completionPayload(
	served engine.Served, exec athlete.Execution, submitFeedback bool,
) (map[string]string, map[string]model.ActivityActual, map[string]int, []string) {
	activityFeedback := map[string]string{}
	actuals := map[string]model.ActivityActual{}
	challenge := map[string]int{}
	var jointPain []string
	if !submitFeedback {
		return activityFeedback, actuals, challenge, jointPain
	}
	prescribed := map[string]athlete.Activity{}
	for _, act := range served.Activities {
		if act.Phase != "" && !strings.EqualFold(act.Phase, "work") {
			continue
		}
		prescribed[act.ID] = act
		if rating, ok := exec.ActivityFeedback[act.ExerciseID]; ok {
			activityFeedback[act.ExerciseID] = rating
		}
	}
	for id, actual := range exec.Actuals {
		act, work := prescribed[id]
		if !work {
			continue
		}
		if folded, ok := deviationActual(act, actual); ok {
			actuals[id] = folded
		}
	}
	for muscle, rating := range exec.MuscleChallenge {
		if !model.ValidMuscleGroup(muscle) {
			continue
		}
		switch {
		case rating <= -1:
			challenge[muscle] = 0
		case rating >= 1:
			challenge[muscle] = 2
		}
	}
	for _, muscle := range exec.JointPain {
		if model.ValidMuscleGroup(muscle) {
			jointPain = append(jointPain, muscle)
		}
	}
	return activityFeedback, actuals, challenge, jointPain
}

// deviationActual folds one performed dose into the app actual
// shape: a skipped activity records the flag alone, and a field
// enters the record only when it deviates from the prescription.
// An untouched activity records nothing.
func deviationActual(act athlete.Activity, actual athlete.Actual) (model.ActivityActual, bool) {
	if actual.Skipped {
		return model.ActivityActual{Skipped: true}, true
	}
	folded := model.ActivityActual{}
	if actual.ExerciseID != "" && actual.ExerciseID != act.ExerciseID {
		// A swap carries its explicit performed dose: the
		// backend requires reps or duration beside it.
		folded.ExerciseID = actual.ExerciseID
		folded.Reps = actual.Reps
		folded.Duration = actual.DurationSec
		if folded.Reps == nil && folded.Duration == nil {
			if act.Reps > 0 {
				reps := act.Reps
				folded.Reps = &reps
			} else {
				duration := act.DurationSec
				folded.Duration = &duration
			}
		}
	} else {
		if actual.Reps != nil && *actual.Reps != act.Reps {
			folded.Reps = actual.Reps
		}
		if actual.DurationSec != nil && *actual.DurationSec != act.DurationSec {
			folded.Duration = actual.DurationSec
		}
	}
	if actual.WeightKG != nil && *actual.WeightKG != act.WeightKG {
		folded.WeightKg = actual.WeightKG
	}
	if actual.RestSec != nil && *actual.RestSec != act.RestAfterSec {
		folded.Rest = actual.RestSec
	}
	if folded.Reps == nil && folded.Duration == nil &&
		folded.WeightKg == nil && folded.Rest == nil &&
		folded.ExerciseID == "" {
		return folded, false
	}
	return folded, true
}
