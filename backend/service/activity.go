package service

import (
	"encoding/json"
	"errors"
	"slices"
	"sort"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrActivityNotFound   = errors.New("activity not found")
	ErrTrainingCompleted  = errors.New("cannot shuffle exercises in completed training")
	ErrNoAlternativeFound = errors.New("no alternative exercise found")
	ErrInvalidExercise    = errors.New("activity has no valid exercise")
	ErrNotParticipant     = errors.New("only training participants can shuffle exercises")
	ErrUnknownExercise    = errors.New("unknown exercise")
	ErrMobilityInWork     = errors.New("mobility exercise cannot enter a work routine")
)

// activityContext is the loaded training tree around one
// activity, shared by shuffle and swap authorization.
type activityContext struct {
	activity model.Activity
	routine  model.Routine
	training model.Training
	partners []model.Partner
}

// loadActivityContext loads the activity, its routine and
// training, and authorizes the caller as owner or partner on
// a training that is not completed yet.
func loadActivityContext(userID uuid.UUID, activityID string) (activityContext, error) {
	var ctx activityContext
	if err := database.DB.First(&ctx.activity, "id = ?", activityID).Error; err != nil {
		return ctx, ErrActivityNotFound
	}

	var block model.Block
	if err := database.DB.First(&block, "id = ?", ctx.activity.BlockID).Error; err != nil {
		return ctx, ErrActivityNotFound
	}

	if err := database.DB.First(&ctx.routine, "id = ?", block.RoutineID).Error; err != nil {
		return ctx, ErrActivityNotFound
	}

	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		First(&ctx.training, "id = ?", ctx.routine.TrainingID).Error; err != nil {
		return ctx, ErrActivityNotFound
	}

	database.DB.Where("training_id = ?", ctx.training.ID).Find(&ctx.partners)

	isParticipant := ctx.training.UserID == userID
	for _, partner := range ctx.partners {
		if partner.UserID == userID {
			isParticipant = true
			break
		}
	}
	if !isParticipant {
		return ctx, ErrNotParticipant
	}

	if ctx.training.CompletedAt != nil {
		return ctx, ErrTrainingCompleted
	}
	return ctx, nil
}

// shuffleMaxDifficulty prices the shuffle ceiling the way
// retrieval does (cycle 044): a muscle with no proficiency
// baseline carries no ceiling, because the ceiling prices
// demonstrated capability and an undemonstrated muscle has
// none on record. Reading the absent baseline as zero capped
// shuffle alternatives at the bare margin.
func shuffleMaxDifficulty(proficiencies map[string]float64, primaryMuscle string, margin float64) (float64, bool) {
	baseline, ok := proficiencies[primaryMuscle]
	if !ok {
		return 0, false
	}
	return baseline + margin, true
}

// ShuffleActivity replaces an activity's exercise with a random alternative.
// Training owner or partners can shuffle; alternatives are filtered by average proficiency.
func ShuffleActivity(userID uuid.UUID, activityID string) (model.Activity, error) {
	ctx, err := loadActivityContext(userID, activityID)
	if err != nil {
		return model.Activity{}, err
	}
	activity, training, partners := ctx.activity, ctx.training, ctx.partners

	// a plan training swaps inside the slot alternatives of
	// its generation-time snapshot (cycle 028), owner only: the
	// plan is never shared, and the swap records a deviation.
	if training.PlanID != nil {
		if training.UserID != userID {
			return model.Activity{}, ErrNotParticipant
		}
		return shufflePlanActivity(training, activity)
	}

	allUserIDs := []uuid.UUID{training.UserID}
	for _, p := range partners {
		allUserIDs = append(allUserIDs, p.UserID)
	}

	var currentExercise struct {
		ID         string   `json:"id"`
		Muscles    []string `json:"muscles"`
		IsMobility bool     `json:"is_mobility"`
	}
	if err := json.Unmarshal(activity.Detail, &currentExercise); err != nil {
		return model.Activity{}, ErrInvalidExercise
	}

	// find primary muscle (first listed)
	if len(currentExercise.Muscles) == 0 {
		return model.Activity{}, ErrInvalidExercise
	}
	primaryMuscle := currentExercise.Muscles[0]

	// use average proficiency across owner + partners
	proficiencies, err := GetAverageProficiencies(allUserIDs)
	if err != nil {
		return model.Activity{}, err
	}
	trainingsComplete, err := GetTrainingsCompleteCount(userID)
	if err != nil {
		return model.Activity{}, err
	}
	margin := ProgressiveMargin(trainingsComplete) * 1.5 // wider margin for shuffle: user explicitly wants alternatives

	// calculate max allowed difficulty based on primary muscle proficiency
	maxAllowed, capped := shuffleMaxDifficulty(proficiencies, primaryMuscle, margin)

	// collect all exercise IDs from other activities in training
	var excludeIDs []string
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				a := &training.Routines[i].Blocks[j].Activities[k]
				var ex struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal(a.Detail, &ex); err == nil && ex.ID != "" {
					excludeIDs = append(excludeIDs, ex.ID)
				}
			}
		}
	}

	// Historical ids in the current training exclude their
	// survivors too (cycle 029 merge map).
	excludeIDs = database.ResolveExerciseIDs(excludeIDs)

	// build equipment list, dynamically adding partner equipment if training has partners
	equipment := []string(training.Equipment)
	if len(partners) > 0 {
		hasPartner := slices.Contains(equipment, PartnerEquipment)
		if !hasPartner {
			equipment = append(equipment, PartnerEquipment)
		}
	}

	// build base query matching by primary muscle with proficiency-based upper bound.
	// Alternatives respect the routine phase (cycle 049): work
	// shuffles to training work or the loaded mobility class,
	// mobility work and warmup/cooldown shuffle inside the
	// flagged pool.
	baseQuery := func() *gorm.DB {
		q := database.Knowledge.
			Model(&model.Exercise{}).
			Where("exercises.muscles[1] = ?", primaryMuscle)
		if ctx.routine.Type != "work" || currentExercise.IsMobility {
			q = q.Where("exercises.is_mobility = ?", true)
		} else {
			q = q.Where("(exercises.is_mobility = ? OR exercises.loadable = ?)", false, true)
		}
		if capped {
			q = q.Where("exercises.difficulty <= ?", maxAllowed)
		}
		if len(excludeIDs) > 0 {
			q = q.Where("id NOT IN ?", excludeIDs)
		}
		if len(equipment) > 0 {
			q = q.Where(`(
				NOT EXISTS (SELECT 1 FROM exercise_equipment WHERE exercise_equipment.exercise_id = exercises.id)
				OR
				NOT EXISTS (
					SELECT 1 FROM exercise_equipment ee
					WHERE ee.exercise_id = exercises.id
					AND ee.equipment_id NOT IN ?
				)
			)`, equipment)
		} else {
			q = q.Where(`NOT EXISTS (
				SELECT 1 FROM exercise_equipment WHERE exercise_equipment.exercise_id = exercises.id
			)`)
		}
		return q
	}

	orderClause := "RANDOM()"

	var newExercise model.Exercise

	if err := baseQuery().Order(orderClause).First(&newExercise).Error; err != nil {
		return model.Activity{}, ErrNoAlternativeFound
	}

	var actorProfile model.Profile
	_ = database.DB.First(&actorProfile, "user_id = ?", userID).Error
	snapshot := newExerciseLocalizer(actorProfile.Language,
		[]string{newExercise.ID}).localize(newExercise)
	exerciseJSON, err := json.Marshal(snapshot)
	if err != nil {
		return model.Activity{}, err
	}

	activity.ExerciseID = newExercise.ID
	activity.Name = snapshot.Name
	activity.Detail = exerciseJSON
	if err := database.DB.Save(&activity).Error; err != nil {
		return model.Activity{}, err
	}

	return activity, nil
}

// SwapActivity replaces an activity's exercise with the exact
// catalog exercise the user picked in the workout view (cycle
// 045). The proposal changes before completion, mirroring
// shuffle: owner or partners may swap, a plan training swaps
// owner-only and records the deviation, and the rating later
// anchors the swapped exercise as the new proposal. The
// explicit pick is not filtered by equipment, difficulty, or
// generation exclusions; the catalog must know it, and an
// unloaded mobility exercise cannot enter ordinary work
// (cycles 042 and 049). A loaded mobility pick enters work,
// and flagged picks enter work that is itself mobility work.
func SwapActivity(userID uuid.UUID, activityID, exerciseID string) (model.Activity, error) {
	ctx, err := loadActivityContext(userID, activityID)
	if err != nil {
		return model.Activity{}, err
	}
	activity, training := ctx.activity, ctx.training

	if training.PlanID != nil && training.UserID != userID {
		return model.Activity{}, ErrNotParticipant
	}
	if exerciseID == activity.ExerciseID {
		return activity, nil
	}

	var exercise model.Exercise
	if err := database.Knowledge.First(&exercise, "id = ?", exerciseID).Error; err != nil {
		return model.Activity{}, ErrUnknownExercise
	}
	if exercise.IsMobility && !exercise.Loadable && ctx.routine.Type == "work" {
		var current struct {
			IsMobility bool `json:"is_mobility"`
		}
		_ = json.Unmarshal(activity.Detail, &current)
		if !current.IsMobility {
			return model.Activity{}, ErrMobilityInWork
		}
	}

	var actorProfile model.Profile
	_ = database.DB.First(&actorProfile, "user_id = ?", userID).Error
	snapshot := newExerciseLocalizer(actorProfile.Language,
		[]string{exercise.ID}).localize(exercise)
	exerciseJSON, err := json.Marshal(snapshot)
	if err != nil {
		return model.Activity{}, err
	}

	// the dose survives, adapted to the dimension the chosen
	// mode declares; modifiers belonged to the replaced
	// exercise, and weight survives only where loadable
	switch exercise.Mode {
	case "reps":
		if activity.Reps == 0 {
			activity.Reps = 10
		}
		activity.Duration = 0
	case "duration":
		if activity.Duration == 0 {
			activity.Duration = 30
		}
		activity.Reps = 0
	}
	if !exercise.Loadable {
		activity.WeightKg = 0
	}
	activity.Modifiers = nil
	activity.ExerciseID = exercise.ID
	activity.Name = snapshot.Name
	activity.Detail = exerciseJSON
	if err := database.DB.Save(&activity).Error; err != nil {
		return model.Activity{}, err
	}

	// impacted-muscle labels describe the served program
	// (cycle 041), so a swap recomputes them from the work
	// activities as they now stand
	exerciseMuscles := make(map[string][]string)
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				standing := &training.Routines[i].Blocks[j].Activities[k]
				if standing.ID == activity.ID {
					standing.ExerciseID = exercise.ID
					exerciseMuscles[exercise.ID] = exercise.Muscles
					continue
				}
				var detail struct {
					Muscles []string `json:"muscles"`
				}
				if err := json.Unmarshal(standing.Detail, &detail); err == nil {
					exerciseMuscles[standing.ExerciseID] = detail.Muscles
				}
			}
		}
	}
	muscles := servedMuscles(&training, exerciseMuscles)
	sort.Strings(muscles)
	if err := database.DB.Model(&model.Training{}).
		Where("id = ?", training.ID).
		Update("muscles", pq.Array(muscles)).Error; err != nil {
		return model.Activity{}, err
	}

	if training.PlanID != nil && activity.PlanSlotID != "" {
		deviations := make([]model.PlanDeviation, 0, len(training.PlanDeviations.Data())+1)
		replacedID := ctx.activity.ExerciseID
		for _, deviation := range training.PlanDeviations.Data() {
			if deviation.SlotID != activity.PlanSlotID {
				deviations = append(deviations, deviation)
			} else {
				replacedID = deviation.ExerciseID
			}
		}
		deviations = append(deviations, model.PlanDeviation{
			SlotID: activity.PlanSlotID, ExerciseID: replacedID,
			Kind: model.PlanDeviationSwap, Reason: "user",
			ReplacementID: exercise.ID,
		})
		if err := database.DB.Model(&model.Training{}).
			Where("id = ?", training.ID).
			Update("plan_deviations", datatypes.NewJSONType(deviations)).Error; err != nil {
			return model.Activity{}, err
		}
	}
	return activity, nil
}

// shufflePlanActivity swaps one activity to the next
// alternative of its snapshot slot and records the deviation.
func shufflePlanActivity(training model.Training, activity model.Activity) (model.Activity, error) {
	snapshot := training.PlanSnapshot.Data()
	if snapshot == nil || activity.PlanSlotID == "" {
		return model.Activity{}, ErrNoAlternativeFound
	}
	var slot *model.PlanSlot
	blocks := append([]model.PlanBlock{}, snapshot.Warmup...)
	for _, section := range snapshot.Work {
		blocks = append(blocks, section.Blocks...)
	}
	blocks = append(blocks, snapshot.Cooldown...)
	for i := range blocks {
		for j := range blocks[i].Slots {
			if blocks[i].Slots[j].ID == activity.PlanSlotID {
				slot = &blocks[i].Slots[j]
			}
		}
	}
	if slot == nil {
		return model.Activity{}, ErrNoAlternativeFound
	}
	current := -1
	for i, alt := range slot.Alternatives {
		if alt.ExerciseID == activity.ExerciseID {
			current = i
		}
	}
	for step := 1; step <= len(slot.Alternatives); step++ {
		alt := slot.Alternatives[(current+step)%len(slot.Alternatives)]
		if alt.ExerciseID == activity.ExerciseID {
			continue
		}
		var exercise model.Exercise
		if err := database.Knowledge.First(&exercise, "id = ?", alt.ExerciseID).Error; err != nil {
			continue
		}
		var profile model.Profile
		_ = database.DB.First(&profile, "user_id = ?", training.UserID).Error
		localized := newExerciseLocalizer(profile.Language,
			[]string{exercise.ID}).localize(exercise)
		exerciseJSON, err := json.Marshal(localized)
		if err != nil {
			return model.Activity{}, err
		}
		deviations := append(training.PlanDeviations.Data(), model.PlanDeviation{
			SlotID: slot.ID, ExerciseID: activity.ExerciseID,
			Kind: model.PlanDeviationSwap, Reason: "user",
			ReplacementID: alt.ExerciseID,
		})
		activity.ExerciseID = alt.ExerciseID
		activity.Name = localized.Name
		activity.Detail = exerciseJSON
		activity.Reps = alt.Reps
		activity.Duration = alt.Duration
		activity.Modifiers = alt.Modifiers
		if alt.Rest != nil {
			activity.Rest = *alt.Rest
		}
		if alt.WeightKg != nil {
			activity.WeightKg = *alt.WeightKg
		} else if !exercise.Loadable {
			activity.WeightKg = 0
		}
		if err := database.DB.Save(&activity).Error; err != nil {
			return model.Activity{}, err
		}
		if err := database.DB.Model(&model.Training{}).
			Where("id = ?", training.ID).
			Update("plan_deviations", datatypes.NewJSONType(deviations)).Error; err != nil {
			return model.Activity{}, err
		}
		return activity, nil
	}
	return model.Activity{}, ErrNoAlternativeFound
}
