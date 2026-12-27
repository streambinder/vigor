package service

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"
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
	ErrCalibrating        = errors.New("shuffle disabled during calibration")
)

// ShuffleActivity replaces an activity's exercise with a random alternative.
// Training owner or partners can shuffle; alternatives are filtered by average proficiency.
func ShuffleActivity(userID uuid.UUID, activityID string) (model.Activity, error) {
	var activity model.Activity
	if err := database.DB.First(&activity, "id = ?", activityID).Error; err != nil {
		return model.Activity{}, ErrActivityNotFound
	}

	var block model.Block
	if err := database.DB.First(&block, "id = ?", activity.BlockID).Error; err != nil {
		return model.Activity{}, ErrActivityNotFound
	}

	var routine model.Routine
	if err := database.DB.First(&routine, "id = ?", block.RoutineID).Error; err != nil {
		return model.Activity{}, ErrActivityNotFound
	}

	var training model.Training
	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		First(&training, "id = ?", routine.TrainingID).Error; err != nil {
		return model.Activity{}, ErrActivityNotFound
	}

	// get partners for authorization and proficiency calculation
	var partners []model.Partner
	database.DB.Where("training_id = ?", training.ID).Find(&partners)

	// check if user is owner or partner
	isParticipant := training.UserID == userID
	for _, p := range partners {
		if p.UserID == userID {
			isParticipant = true
			break
		}
	}
	if !isParticipant {
		return model.Activity{}, ErrNotParticipant
	}

	if training.CompletedAt != nil {
		return model.Activity{}, ErrTrainingCompleted
	}

	// a scheda training swaps inside the slot alternatives of
	// its generation-time snapshot (cycle 028), owner only: the
	// scheda is never shared, and the swap records a deviation.
	if training.SchedaID != nil {
		if training.UserID != userID {
			return model.Activity{}, ErrNotParticipant
		}
		return shuffleSchedaActivity(training, activity)
	}

	// reject shuffle when any participant has uncalibrated muscles: shuffling
	// undermines calibration-driven muscle coverage by swapping a deliberately
	// selected gap-filling exercise for an unconstrained alternative.
	allUserIDs := []uuid.UUID{training.UserID}
	for _, p := range partners {
		allUserIDs = append(allUserIDs, p.UserID)
	}
	for _, uid := range allUserIDs {
		calibration, err := GetProficiencyCalibration(uid)
		if err != nil {
			return model.Activity{}, err
		}
		var allMuscles []model.Muscle
		if err := database.Knowledge.Find(&allMuscles).Error; err != nil {
			return model.Activity{}, err
		}
		for _, muscle := range allMuscles {
			if calibration[muscle.ID] < CalibrationThreshold {
				return model.Activity{}, ErrCalibrating
			}
		}
	}

	var currentExercise struct {
		ID      string   `json:"id"`
		Muscles []string `json:"muscles"`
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
	maxAllowed := proficiencies[primaryMuscle] + margin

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

	// build base query matching by primary muscle with proficiency-based upper bound
	baseQuery := func() *gorm.DB {
		q := database.Knowledge.
			Model(&model.Exercise{}).
			Where("exercises.muscles[1] = ?", primaryMuscle).
			Where("exercises.difficulty <= ?", maxAllowed)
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

// shuffleSchedaActivity swaps one activity to the next servable
// alternative of its snapshot slot and records the deviation.
func shuffleSchedaActivity(training model.Training, activity model.Activity) (model.Activity, error) {
	snapshot := training.SchedaSnapshot.Data()
	if snapshot == nil || activity.SchedaSlotID == "" {
		return model.Activity{}, ErrNoAlternativeFound
	}
	var slot *model.SchedaSlot
	blocks := append([]model.SchedaBlock{}, snapshot.Warmup...)
	for _, section := range snapshot.Work {
		blocks = append(blocks, section.Blocks...)
	}
	blocks = append(blocks, snapshot.Cooldown...)
	for i := range blocks {
		for j := range blocks[i].Slots {
			if blocks[i].Slots[j].ID == activity.SchedaSlotID {
				slot = &blocks[i].Slots[j]
			}
		}
	}
	if slot == nil {
		return model.Activity{}, ErrNoAlternativeFound
	}
	gymEquipment := make(map[string]bool)
	if training.GymID != nil {
		if gym, err := GetGym(training.UserID, *training.GymID); err == nil {
			for _, equipment := range gym.Equipment {
				gymEquipment[equipment] = true
			}
		}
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
		if !schedaServable(exercise, gymEquipment) {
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
		deviations := append(training.SchedaDeviations.Data(), model.SchedaDeviation{
			SlotID: slot.ID, ExerciseID: activity.ExerciseID,
			Kind: model.SchedaDeviationSwap, Reason: "user",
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
			Update("scheda_deviations", datatypes.NewJSONType(deviations)).Error; err != nil {
			return model.Activity{}, err
		}
		return activity, nil
	}
	return model.Activity{}, ErrNoAlternativeFound
}
