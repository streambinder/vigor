package service

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

var (
	ErrActivityNotFound   = errors.New("activity not found")
	ErrTrainingCompleted  = errors.New("cannot change exercises in completed training")
	ErrNoAlternativeFound = errors.New("no alternative exercise found")
	ErrInvalidExercise    = errors.New("activity has no valid exercise")
	ErrNotParticipant     = errors.New("only training participants can change exercises")
)

// activityContext is the loaded training tree around one
// activity, for the random alternative authorization.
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

// alternativeMaxDifficulty prices the alternative ceiling
// the way retrieval does (cycle 044): a muscle with no
// proficiency baseline carries no ceiling, because the
// ceiling prices demonstrated capability and an
// undemonstrated muscle has none on record. Reading the
// absent baseline as zero capped alternatives at the bare
// margin.
func alternativeMaxDifficulty(proficiencies map[string]float64, primaryMuscle string, margin float64) (float64, bool) {
	baseline, ok := proficiencies[primaryMuscle]
	if !ok {
		return 0, false
	}
	return baseline + margin, true
}

// RandomAlternative is one proposed substitute for an
// activity (cycle 080): the localized catalog exercise and,
// on a plan training, the slot dose it carries. It is a
// proposal only; the client records it as an override, so
// nothing here writes the stored program.
type RandomAlternative struct {
	Exercise model.Exercise
	Reps     *int
	Duration *int
	Rest     *int
	WeightKg *float64
}

// RandomAlternativeFor proposes a random alternative exercise
// for one activity. Training owner or partners may ask;
// alternatives are filtered by average proficiency. The
// excluded exercise is the performed one standing in the
// edit modal, so asking again moves on from it.
func RandomAlternativeFor(userID uuid.UUID, activityID, excludeID string) (RandomAlternative, error) {
	ctx, err := loadActivityContext(userID, activityID)
	if err != nil {
		return RandomAlternative{}, err
	}
	activity, training, partners := ctx.activity, ctx.training, ctx.partners

	// a plan training proposes inside the slot alternatives
	// of its generation-time snapshot (cycle 028), owner only:
	// the plan is never shared.
	if training.PlanID != nil {
		if training.UserID != userID {
			return RandomAlternative{}, ErrNotParticipant
		}
		return planAlternative(training, activity, excludeID)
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
		return RandomAlternative{}, ErrInvalidExercise
	}

	// find primary muscle (first listed)
	if len(currentExercise.Muscles) == 0 {
		return RandomAlternative{}, ErrInvalidExercise
	}
	primaryMuscle := currentExercise.Muscles[0]

	// use average proficiency across owner + partners
	proficiencies, err := GetAverageProficiencies(allUserIDs)
	if err != nil {
		return RandomAlternative{}, err
	}
	trainingsComplete, err := GetTrainingsCompleteCount(userID)
	if err != nil {
		return RandomAlternative{}, err
	}
	margin := ProgressiveMargin(trainingsComplete) * 1.5 // wider margin: user explicitly wants alternatives

	// calculate max allowed difficulty based on primary muscle proficiency
	maxAllowed, capped := alternativeMaxDifficulty(proficiencies, primaryMuscle, margin)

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

	if excludeID != "" {
		excludeIDs = append(excludeIDs, excludeID)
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
	// proposes training work or the loaded mobility class,
	// mobility work and warmup/cooldown propose inside the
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
		return RandomAlternative{}, ErrNoAlternativeFound
	}

	var actorProfile model.Profile
	_ = database.DB.First(&actorProfile, "user_id = ?", userID).Error
	localized := newExerciseLocalizer(actorProfile.Language,
		[]string{newExercise.ID}).localize(newExercise)

	return RandomAlternative{Exercise: localized}, nil
}

// planAlternative proposes the next alternative of the
// activity snapshot slot, advancing from the excluded
// exercise when it stands in the slot, else from the
// proposed one. It writes nothing; the deviation records at
// feedback from the performed actual.
func planAlternative(training model.Training, activity model.Activity, excludeID string) (RandomAlternative, error) {
	snapshot := training.PlanSnapshot.Data()
	if snapshot == nil || activity.PlanSlotID == "" {
		return RandomAlternative{}, ErrNoAlternativeFound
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
		return RandomAlternative{}, ErrNoAlternativeFound
	}
	standing := activity.ExerciseID
	for _, alt := range slot.Alternatives {
		if alt.ExerciseID == excludeID {
			standing = excludeID
		}
	}
	current := -1
	for i, alt := range slot.Alternatives {
		if alt.ExerciseID == standing {
			current = i
		}
	}
	for step := 1; step <= len(slot.Alternatives); step++ {
		alt := slot.Alternatives[(current+step)%len(slot.Alternatives)]
		if alt.ExerciseID == standing || alt.ExerciseID == excludeID {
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
		reps, duration := alt.Reps, alt.Duration
		return RandomAlternative{
			Exercise: localized,
			Reps:     &reps,
			Duration: &duration,
			Rest:     alt.Rest,
			WeightKg: alt.WeightKg,
		}, nil
	}
	return RandomAlternative{}, ErrNoAlternativeFound
}
