package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrPlanNotFound    = errors.New("plan not found")
	ErrPlanArchived    = errors.New("plan is archived")
	ErrPlanDayNotFound = errors.New("plan day not found")
)

// Readiness bands for plan generation (cycle 028): readiness
// scales load only, never sets or reps. Below the postpone
// score the generator proposes to postpone the plan day and
// persists nothing; the plan is never cut in silence. A
// fresh score accelerates the load (cycle 082): when the
// user is fresh, the moment pushes.
const (
	planPostponeScore   = 35
	planCautiousScore   = 50
	planFullScore       = 70
	planFreshScore      = 85
	planCautiousFactor  = 0.9
	planModerateFactor  = 0.95
	planFreshFactor     = 1.05
	planHistoryDays     = 90
	planHistoryMaxRows  = 60
	planSectionRestSecs = 60
)

// planCatalogSets loads the catalog ID sets validation reads.
func planCatalogSets() (exercises, modifiers map[string]bool, err error) {
	var exerciseIDs []string
	if err := database.Knowledge.Model(&model.Exercise{}).Pluck("id", &exerciseIDs).Error; err != nil {
		return nil, nil, err
	}
	exercises = make(map[string]bool, len(exerciseIDs))
	for _, id := range exerciseIDs {
		exercises[id] = true
	}
	var modifierIDs []string
	if err := database.Knowledge.Model(&model.Modifier{}).Pluck("id", &modifierIDs).Error; err != nil {
		return nil, nil, err
	}
	modifiers = make(map[string]bool, len(modifierIDs)+1)
	for _, id := range modifierIDs {
		modifiers[id] = true
	}
	modifiers[WeightModifier] = true
	return exercises, modifiers, nil
}

// assignPlanIDs fills missing element identities. The builder
// sends stable IDs on edit; a missing ID is a new element.
func assignPlanIDs(days []model.PlanDay) {
	assign := func(id *string) {
		if strings.TrimSpace(*id) == "" {
			*id = uuid.NewString()
		}
	}
	for i := range days {
		assign(&days[i].ID)
		blocks := []*model.PlanBlock{}
		for j := range days[i].Warmup {
			blocks = append(blocks, &days[i].Warmup[j])
		}
		for j := range days[i].Work {
			assign(&days[i].Work[j].ID)
			for k := range days[i].Work[j].Blocks {
				blocks = append(blocks, &days[i].Work[j].Blocks[k])
			}
		}
		for j := range days[i].Cooldown {
			blocks = append(blocks, &days[i].Cooldown[j])
		}
		for _, block := range blocks {
			assign(&block.ID)
			for j := range block.Slots {
				assign(&block.Slots[j].ID)
			}
		}
	}
}

func validatePlanInput(name string, days []model.PlanDay) error {
	exercises, modifiers, err := planCatalogSets()
	if err != nil {
		return err
	}
	return model.ValidatePlan(name, days, exercises, modifiers)
}

// CreatePlan persists a new plan for its owner.
func CreatePlan(userID uuid.UUID, name string, days []model.PlanDay) (model.Plan, error) {
	assignPlanIDs(days)
	if err := validatePlanInput(name, days); err != nil {
		return model.Plan{}, err
	}
	plan := model.Plan{
		Name:   strings.TrimSpace(name),
		Days:   datatypes.NewJSONType(days),
		UserID: userID,
	}
	if err := database.DB.Create(&plan).Error; err != nil {
		return model.Plan{}, err
	}
	plan.NextDayID = model.NextPlanDayID(days, "")
	return plan, nil
}

// lastCompletedPlanDayID reads the rotation pointer: the day
// identity of the last completed training of this plan.
func lastCompletedPlanDayID(userID, planID uuid.UUID) string {
	var training model.Training
	err := database.DB.
		Select("plan_day_id").
		Where("user_id = ? AND plan_id = ? AND completed_at IS NOT NULL", userID, planID).
		Order("completed_at DESC").
		First(&training).Error
	if err != nil {
		return ""
	}
	return training.PlanDayID
}

func withNextDay(userID uuid.UUID, plan model.Plan) model.Plan {
	plan.NextDayID = model.NextPlanDayID(
		plan.Days.Data(), lastCompletedPlanDayID(userID, plan.ID))
	return plan
}

// GetPlans lists the owner's plans with the proposed next
// day each. Archived plans stay listed for the library; the
// generation selector filters them out.
func GetPlans(userID uuid.UUID) ([]model.Plan, error) {
	var plans []model.Plan
	if err := database.DB.Where("user_id = ?", userID).
		Order("created_at").Find(&plans).Error; err != nil {
		return nil, err
	}
	for i := range plans {
		plans[i] = withNextDay(userID, plans[i])
	}
	return plans, nil
}

// GetPlan reads one plan of the owner.
func GetPlan(userID, planID uuid.UUID) (model.Plan, error) {
	var plan model.Plan
	if err := database.DB.First(&plan, "id = ? AND user_id = ?", planID, userID).Error; err != nil {
		return model.Plan{}, ErrPlanNotFound
	}
	return withNextDay(userID, plan), nil
}

// UpdatePlanParams carries the editable plan fields. A nil
// field leaves the stored value untouched.
type UpdatePlanParams struct {
	Name     *string
	Archived *bool
	Days     *[]model.PlanDay
}

// UpdatePlan edits a plan in use. Edits apply to future
// generations only; generated snapshots never rewrite.
func UpdatePlan(userID, planID uuid.UUID, params UpdatePlanParams) (model.Plan, error) {
	var plan model.Plan
	if err := database.DB.First(&plan, "id = ? AND user_id = ?", planID, userID).Error; err != nil {
		return model.Plan{}, ErrPlanNotFound
	}
	name := plan.Name
	if params.Name != nil {
		name = *params.Name
	}
	days := plan.Days.Data()
	if params.Days != nil {
		days = *params.Days
		assignPlanIDs(days)
	}
	if err := validatePlanInput(name, days); err != nil {
		return model.Plan{}, err
	}
	plan.Name = strings.TrimSpace(name)
	plan.Days = datatypes.NewJSONType(days)
	if params.Archived != nil {
		plan.Archived = *params.Archived
	}
	if err := database.DB.Save(&plan).Error; err != nil {
		return model.Plan{}, err
	}
	return withNextDay(userID, plan), nil
}

// planReadinessFactor maps a readiness score to the load
// factor. No score means no scaling: absent data invents
// nothing.
func planReadinessFactor(score *int) float64 {
	if score == nil {
		return 1
	}
	switch {
	case *score >= planFreshScore:
		return planFreshFactor
	case *score >= planFullScore:
		return 1
	case *score >= planCautiousScore:
		return planModerateFactor
	default:
		return planCautiousFactor
	}
}

// planDefaultRest fills an absent rest from the dose, inside
// the rest ranges the methodology knowledge declares: heavy
// low-rep work rests longest, high-rep work shortest.
func planDefaultRest(alt model.PlanAlternative) int {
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

func planFlagged(ex model.Exercise, flagged map[string]bool) bool {
	for _, muscle := range ex.PrimaryMuscles {
		if flagged[muscle] {
			return true
		}
	}
	return false
}

// planSimilar finds an unflagged catalog exercise
// sharing a primary muscle and the mechanic of the prescribed
// one. Order is deterministic: exercise ID.
func planSimilar(
	prescribed model.Exercise,
	catalog map[string]model.Exercise,
	flagged map[string]bool,
) (model.Exercise, bool) {
	var ids []string
	for id, ex := range catalog {
		if id == prescribed.ID || ex.Mechanic != prescribed.Mechanic {
			continue
		}
		if !slices.ContainsFunc(ex.PrimaryMuscles, func(muscle string) bool {
			return slices.Contains(prescribed.PrimaryMuscles, muscle)
		}) {
			continue
		}
		if planFlagged(ex, flagged) {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return model.Exercise{}, false
	}
	sort.Strings(ids)
	return catalog[ids[0]], true
}

type planResolution struct {
	routines   []model.Routine
	choices    []model.PlanChoice
	deviations []model.PlanDeviation
	muscles    []string
	// accelerated records the readiness-accelerated targets
	// (cycle 082) with pre-scaling provenance, so the next
	// anchor caps at the pre-bonus weight.
	accelerated []pipeline.LoadTarget
}

// planMissingEquipment names the equipment an exercise needs
// that the declared session gym list does not carry (cycle
// 083). An empty list is unrestricted: nothing is missing.
func planMissingEquipment(exercise model.Exercise, declared []string) []string {
	if len(declared) == 0 {
		return nil
	}
	available := make(map[string]bool, len(declared))
	for _, id := range declared {
		available[id] = true
	}
	var missing []string
	for _, id := range exercise.Equipment {
		if !available[id] {
			missing = append(missing, id)
		}
	}
	return missing
}

// planKeptEquipmentLine renders the kept deviations as the
// deterministic description sentence (cycle 083), Italian or
// English by profile language, the conflict-sentence pattern.
func planKeptEquipmentLine(
	deviations []model.PlanDeviation,
	catalog map[string]model.Exercise,
	language string,
) string {
	italian := strings.HasPrefix(strings.ToLower(language), "it")
	var parts []string
	for _, deviation := range deviations {
		if deviation.Kind != model.PlanDeviationKept {
			continue
		}
		name := catalog[deviation.ExerciseID].Name
		if name == "" {
			name = deviation.ExerciseID
		}
		missing := strings.Join(deviation.MissingEquipment, ", ")
		if italian {
			parts = append(parts, fmt.Sprintf(
				"Hai chiesto esplicitamente %s: resta anche se manca %s.", name, missing))
		} else {
			parts = append(parts, fmt.Sprintf(
				"You explicitly asked for %s: it stays even though %s is missing here.", name, missing))
		}
	}
	return strings.Join(parts, " ")
}

// resolvePlanDay resolves one day template to training
// routines. Pure extraction over its inputs, so the targeted
// cells run without a database.
func resolvePlanDay(
	day model.PlanDay,
	catalog map[string]model.Exercise,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	bodyweightKg float64,
	readinessFactor float64,
	flagged map[string]bool,
	gymEquipment []string,
) planResolution {
	anchorByExercise := make(map[string]pipeline.LoadAnchor, len(anchors))
	for _, anchor := range anchors {
		anchorByExercise[anchor.ExerciseID] = anchor
	}
	res := planResolution{}
	muscleSeen := make(map[string]bool)

	resolveBlock := func(block model.PlanBlock) (model.Block, bool) {
		out := model.Block{Repeats: block.Repeats, Rest: planSectionRestSecs}
		if block.Rest != nil {
			out.Rest = *block.Rest
		}
		for _, slot := range block.Slots {
			activity, ok := resolvePlanSlot(
				slot, catalog, anchorByExercise,
				anchors, classes, bodyweightKg, readinessFactor,
				flagged, gymEquipment, &res)
			if ok {
				out.Activities = append(out.Activities, activity)
			}
		}
		return out, len(out.Activities) > 0
	}
	resolveArea := func(areaType string, blocks []model.PlanBlock) {
		routine := model.Routine{Type: areaType}
		for _, block := range blocks {
			if resolved, ok := resolveBlock(block); ok {
				routine.Blocks = append(routine.Blocks, resolved)
			}
		}
		if len(routine.Blocks) > 0 {
			res.routines = append(res.routines, routine)
		}
	}

	resolveArea("warmup", day.Warmup)
	for _, section := range day.Work {
		resolveArea("work", section.Blocks)
	}
	resolveArea("cooldown", day.Cooldown)

	for i := range res.routines {
		if i < len(res.routines)-1 {
			res.routines[i].Rest = planSectionRestSecs
		}
		for _, block := range res.routines[i].Blocks {
			for _, activity := range block.Activities {
				if res.routines[i].Type != "work" {
					continue
				}
				for _, muscle := range catalog[activity.ExerciseID].PrimaryMuscles {
					if !muscleSeen[muscle] {
						muscleSeen[muscle] = true
						res.muscles = append(res.muscles, muscle)
					}
				}
			}
		}
	}
	return res
}

func resolvePlanSlot(
	slot model.PlanSlot,
	catalog map[string]model.Exercise,
	anchorByExercise map[string]pipeline.LoadAnchor,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	bodyweightKg float64,
	readinessFactor float64,
	flagged map[string]bool,
	gymEquipment []string,
	res *planResolution,
) (model.Activity, bool) {
	type candidate struct {
		alt       model.PlanAlternative
		exercise  model.Exercise
		flagged   bool
		performed bool
		score     int
	}
	candidates := make([]candidate, 0, len(slot.Alternatives))
	for _, alt := range slot.Alternatives {
		ex := catalog[alt.ExerciseID]
		c := candidate{
			alt:       alt,
			exercise:  ex,
			flagged:   planFlagged(ex, flagged),
			performed: anchorByExercise[alt.ExerciseID].Performed,
		}
		if !c.flagged {
			c.score += 50
		}
		if c.performed {
			c.score += 10
		}
		candidates = append(candidates, c)
	}
	best := 0
	for i := range candidates {
		if candidates[i].score > candidates[best].score {
			best = i
		}
	}
	chosen := candidates[best]

	reason := model.PlanChoiceFirst
	switch {
	case len(candidates) == 1:
		reason = model.PlanChoiceOnlyAlternative
	case chosen.performed && slices.ContainsFunc(candidates, func(c candidate) bool { return !c.performed }):
		reason = model.PlanChoiceHistory
	}

	alt := chosen.alt
	exercise := chosen.exercise
	if chosen.flagged {
		kind := model.PlanDeviationSubstitute
		devReason := "safety"
		if similar, ok := planSimilar(exercise, catalog, flagged); ok {
			res.deviations = append(res.deviations, model.PlanDeviation{
				SlotID: slot.ID, ExerciseID: alt.ExerciseID, Kind: kind,
				Reason: devReason, ReplacementID: similar.ID,
			})
			exercise = similar
			alt.ExerciseID = similar.ID
			reason = model.PlanChoiceSimilar
		} else {
			res.deviations = append(res.deviations, model.PlanDeviation{
				SlotID: slot.ID, ExerciseID: alt.ExerciseID,
				Kind: model.PlanDeviationSkip, Reason: devReason,
			})
			return model.Activity{}, false
		}
	}
	res.choices = append(res.choices, model.PlanChoice{
		SlotID: slot.ID, ExerciseID: alt.ExerciseID, Reason: reason,
	})

	// the plan wins over equipment (cycle 083): a resolved
	// slot exercise the declared session gym cannot serve
	// stays, and the missing equipment bubbles up as a kept
	// deviation. An empty equipment list is unrestricted and
	// claims nothing.
	if missing := planMissingEquipment(exercise, gymEquipment); len(missing) > 0 {
		res.deviations = append(res.deviations, model.PlanDeviation{
			SlotID: slot.ID, ExerciseID: alt.ExerciseID,
			Kind: model.PlanDeviationKept, Reason: "equipment",
			MissingEquipment: missing,
		})
	}

	weight := planLoad(alt, exercise, anchorByExercise, anchors,
		classes, catalog, bodyweightKg)
	if readinessFactor > 1 {
		// fresh acceleration (cycle 082): load only, capped
		// by the class minimum step, never above a
		// prescribed dose, never on a flagged primary. The
		// pre-bonus weight records as provenance.
		factor := readinessFactor
		if class, matched := model.LoadClassFor(classes, exercise); matched {
			factor = min(factor, 1+class.StepPercentMin/100)
		}
		accelerated := math.Round(weight*factor*2) / 2
		if accelerated > weight*factor+0.01 {
			accelerated = math.Floor(weight*factor*2) / 2
		}
		if alt.WeightKg != nil {
			accelerated = min(accelerated, max(weight, *alt.WeightKg))
		}
		// a flagged primary never reaches here: slot
		// resolution substitutes or skips it above, so the
		// accelerated exercise is unflagged by construction.
		if accelerated > weight+0.01 {
			res.accelerated = append(res.accelerated, pipeline.LoadTarget{
				ExerciseID:         alt.ExerciseID,
				Kind:               "anchor",
				WeightKg:           weight,
				Reps:               alt.Reps,
				PreScalingWeightKg: weight,
				ScalingReason:      "readiness acceleration",
			})
		}
		weight = accelerated
	} else {
		weight = math.Round(weight*readinessFactor*2) / 2
	}

	rest := planDefaultRest(alt)
	if alt.Rest != nil {
		rest = *alt.Rest
	}
	return model.Activity{
		ExerciseID: alt.ExerciseID,
		Reps:       alt.Reps,
		Duration:   alt.Duration,
		WeightKg:   weight,
		Modifiers:  alt.Modifiers,
		Rest:       rest,
		PlanSlotID: slot.ID,
	}, true
}

// planLoad fills the load of one alternative: a prescribed
// weight anchors the first generation, then the load engine
// progresses from actuals. No anchor and no prescription read
// the load engine prior. No target leaves the load at zero:
// absent data invents nothing.
func planLoad(
	alt model.PlanAlternative,
	exercise model.Exercise,
	anchorByExercise map[string]pipeline.LoadAnchor,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	catalog map[string]model.Exercise,
	bodyweightKg float64,
) float64 {
	anchor, hasAnchor := anchorByExercise[alt.ExerciseID]
	if alt.WeightKg != nil && !(hasAnchor && anchor.Performed) {
		return *alt.WeightKg
	}
	if exercise.Loadable && alt.Reps > 0 {
		if target, ok := llm.ExtractLoadTarget(
			alt.ExerciseID, alt.Reps, catalog, anchors, classes, bodyweightKg,
		); ok {
			return target.WeightKg
		}
	}
	if alt.WeightKg != nil {
		return *alt.WeightKg
	}
	return 0
}

// planAccelerationTrajectory records the accelerated
// targets on a code load step (cycle 082), the same
// provenance channel generation writes, so the next anchor
// caps at the pre-bonus weight instead of compounding. No
// acceleration, no trajectory: a plan training invents no
// generation record it did not earn.
func planAccelerationTrajectory(
	accelerated []pipeline.LoadTarget,
) *model.Trajectory {
	if len(accelerated) == 0 {
		return nil
	}
	encoded, err := json.Marshal(pipeline.LoadProgramming{
		LoadTargets: accelerated,
	})
	if err != nil {
		return nil
	}
	step := model.NewCodeStep(model.LLMStep{Output: string(encoded)})
	step.Step = string(pipeline.StepProgramLoad)
	return &model.Trajectory{Steps: []model.ModelStep{step}}
}

// GeneratePlanTraining resolves one plan day into a
// persisted training, or returns a postpone proposal at very
// low readiness. An empty dayID proposes the next day in
// sequence; a forced day overrides without penalty.
func GeneratePlanTraining(
	userID, planID uuid.UUID,
	dayID string,
	sessionGymID *uuid.UUID,
	loc *time.Location,
) (*model.Training, *model.PlanPostpone, error) {
	plan, err := GetPlan(userID, planID)
	if err != nil {
		return nil, nil, err
	}
	if plan.Archived {
		return nil, nil, ErrPlanArchived
	}
	// Gym is not a plan property. The session gym is context
	// for the generated training only; it never filters the
	// prescribed exercises.
	var gym *model.Gym
	if sessionGymID != nil && *sessionGymID != uuid.Nil {
		found, err := GetGym(userID, *sessionGymID)
		if err != nil {
			return nil, nil, ErrGymNotFound
		}
		gym = &found
	}
	days := plan.Days.Data()
	if dayID == "" {
		dayID = plan.NextDayID
	}
	day, ok := model.FindPlanDay(days, dayID)
	if !ok {
		return nil, nil, ErrPlanDayNotFound
	}

	var profile model.Profile
	if err := database.DB.First(&profile, "user_id = ?", userID).Error; err != nil {
		return nil, nil, err
	}

	var readinessScore *int
	if resp, err := GetReadinessToday(userID, loc, false); err == nil && resp != nil {
		readinessScore = &resp.Score
	}
	if readinessScore != nil && *readinessScore < planPostponeScore {
		return nil, &model.PlanPostpone{
			ReadinessScore: *readinessScore, DayID: day.ID,
		}, nil
	}

	var catalogRows []model.Exercise
	if err := database.Knowledge.Find(&catalogRows).Error; err != nil {
		return nil, nil, err
	}
	catalog := make(map[string]model.Exercise, len(catalogRows))
	for _, ex := range catalogRows {
		catalog[ex.ID] = ex
	}

	var history []model.Training
	if err := database.DB.
		// trajectory steps carry the recorded load targets
		// with scaling provenance (cycles 080, 082), so the
		// anchor reads the brake or bonus behind a serve.
		Preload("Trajectory.Steps", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("user_id = ? AND completed_at > ?", userID,
			clock.Now().Add(-time.Hour*24*planHistoryDays)).
		Order("completed_at DESC").
		Limit(planHistoryMaxRows).
		Find(&history).Error; err != nil {
		return nil, nil, err
	}
	feedback := batchFeedback(userID, history)
	anchors := llm.CollectLoadAnchors(history, feedback)

	flagged := make(map[string]bool)
	if len(history) > 0 {
		if fb, ok := feedback[history[0].ID]; ok {
			for _, muscle := range fb.JointPain() {
				flagged[muscle] = true
			}
		}
		if history[0].CompletedAt != nil &&
			clock.Now().Sub(*history[0].CompletedAt) < 48*time.Hour {
			for _, muscle := range history[0].StillSoreMuscles.Data() {
				flagged[muscle] = true
			}
		}
	}

	var classes []model.LoadClass
	if err := database.Knowledge.Find(&classes).Error; err != nil {
		log.Warn().Err(err).Msg("plan load class resolution failed")
		classes = nil
	}

	var gymEquipment []string
	if gym != nil {
		gymEquipment = gym.Equipment
	}
	res := resolvePlanDay(day, catalog, anchors,
		classes, profile.Weight, planReadinessFactor(readinessScore), flagged, gymEquipment)
	if len(res.routines) == 0 {
		return nil, nil, ErrPlanDayNotFound
	}

	name := plan.Name
	if strings.TrimSpace(day.Label) != "" {
		name = plan.Name + " — " + day.Label
	}
	snapshot := day
	description := name
	if line := planKeptEquipmentLine(res.deviations, catalog, profile.Language); line != "" {
		description = name + ". " + line
	}
	training := &model.Training{
		Name:           name,
		Description:    description,
		Methodology:    "plan",
		Routines:       res.routines,
		Muscles:        res.muscles,
		UserID:         userID,
		Gym:            gym,
		PlanID:         &plan.ID,
		PlanDayID:      day.ID,
		PlanSnapshot:   datatypes.NewJSONType(&snapshot),
		PlanDeviations: datatypes.NewJSONType(res.deviations),
		PlanChoices:    datatypes.NewJSONType(res.choices),
	}
	if gym != nil {
		training.GymID = &gym.ID
	}
	training.Equipment = mergeSelectedExerciseEquipment(
		training, usedActivityModifiers(training))
	training.Duration = training.CalculateDuration()

	for i := range training.Routines {
		training.Routines[i].Position = i
		for j := range training.Routines[i].Blocks {
			training.Routines[i].Blocks[j].Position = j
			for k := range training.Routines[i].Blocks[j].Activities {
				training.Routines[i].Blocks[j].Activities[k].Position = k
			}
		}
	}
	var snapshotIDs []string
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				snapshotIDs = append(snapshotIDs, activity.ExerciseID)
			}
		}
	}
	localizer := newExerciseLocalizer(profile.Language, snapshotIDs)
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				activity := &training.Routines[i].Blocks[j].Activities[k]
				localized := localizer.localize(catalog[activity.ExerciseID])
				activity.Name = localized.Name
				if exerciseJSON, err := json.Marshal(localized); err == nil {
					activity.Detail = exerciseJSON
				}
			}
		}
	}

	training.Trajectory = planAccelerationTrajectory(res.accelerated)
	if err := database.DB.Create(training).Error; err != nil {
		return nil, nil, err
	}
	return training, nil, nil
}

// GetExercises lists the catalog for the plan builder
// picker, localized to the profile language. The picker searches
// client-side over name, aliases and ID.
func GetExercises(userID uuid.UUID) ([]model.Exercise, error) {
	var profile model.Profile
	if err := database.DB.First(&profile, "user_id = ?", userID).Error; err != nil {
		return nil, err
	}
	var exercises []model.Exercise
	if err := database.Knowledge.Order("id").Find(&exercises).Error; err != nil {
		return nil, err
	}
	ids := make([]string, len(exercises))
	for i, ex := range exercises {
		ids[i] = ex.ID
	}
	localizer := newExerciseLocalizer(profile.Language, ids)
	for i := range exercises {
		exercises[i] = localizer.localize(exercises[i])
	}
	return exercises, nil
}
