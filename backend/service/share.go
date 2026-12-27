package service

import (
	"errors"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/token"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var ErrSharedLinkNotFound = errors.New("shared link not found")

// ShareTraining creates (or returns existing) share link for a training.
// Both owners and partners can share.
func ShareTraining(userID uuid.UUID, trainingID string) (*model.SharedLink, error) {
	var training model.Training
	if err := database.DB.First(&training, "id = ?", trainingID).Error; err != nil {
		return nil, ErrTrainingNotFound
	}

	// owner or partner check
	canAccess := training.UserID == userID
	if !canAccess {
		var partner model.Partner
		canAccess = database.DB.First(&partner, "training_id = ? AND user_id = ?", trainingID, userID).Error == nil
	}
	if !canAccess {
		return nil, ErrAccessDenied
	}

	// idempotent: return existing link if one exists
	var existing model.SharedLink
	if err := database.DB.First(&existing, "training_id = ?", training.ID).Error; err == nil {
		return &existing, nil
	}

	link := model.SharedLink{
		Token:      token.GenerateRandomString(22),
		TrainingID: training.ID,
	}
	if err := database.DB.Create(&link).Error; err != nil {
		return nil, err
	}

	return &link, nil
}

// GetSharedTraining loads a training by share token (public, no auth).
// Strips sensitive fields before returning.
func GetSharedTraining(tokenStr string) (*model.Training, *model.Profile, error) {
	var link model.SharedLink
	if err := database.DB.First(&link, "token = ?", tokenStr).Error; err != nil {
		return nil, nil, ErrSharedLinkNotFound
	}

	var training model.Training
	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		First(&training, "id = ?", link.TrainingID).Error; err != nil {
		return nil, nil, ErrTrainingNotFound
	}

	var profile model.Profile
	if err := database.DB.First(&profile, "user_id = ?", training.UserID).Error; err != nil {
		return nil, nil, ErrUserNotFound
	}

	// strip sensitive fields
	training.Request = ""
	training.Trajectory = nil
	training.PlanID = nil
	training.PlanDayID = ""
	training.PlanSnapshot = datatypes.JSONType[*model.PlanDay]{}
	training.PlanDeviations = datatypes.JSONType[[]model.PlanDeviation]{}
	training.PlanChoices = datatypes.JSONType[[]model.PlanChoice]{}
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				training.Routines[i].Blocks[j].Activities[k].PlanSlotID = ""
			}
		}
	}

	return &training, &profile, nil
}

// ClaimSharedTraining clones a shared training to the claiming user.
func ClaimSharedTraining(userID uuid.UUID, tokenStr string) (*model.Training, error) {
	var link model.SharedLink
	if err := database.DB.First(&link, "token = ?", tokenStr).Error; err != nil {
		return nil, ErrSharedLinkNotFound
	}

	var training model.Training
	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		First(&training, "id = ?", link.TrainingID).Error; err != nil {
		return nil, ErrTrainingNotFound
	}

	if training.UserID == userID {
		return nil, ErrAccessDenied
	}

	clone := training.Clone(userID)
	if err := database.DB.Create(&clone).Error; err != nil {
		return nil, err
	}

	return &clone, nil
}

// SharePlan creates (or returns existing) share link for a
// plan template. Owner only. An archived plan shares too: it
// is a template.
func SharePlan(userID, planID uuid.UUID) (*model.SharedPlanLink, error) {
	var plan model.Plan
	if err := database.DB.First(&plan,
		"id = ? AND user_id = ?", planID, userID).Error; err != nil {
		return nil, ErrPlanNotFound
	}
	var existing model.SharedPlanLink
	if err := database.DB.First(&existing,
		"plan_id = ?", plan.ID).Error; err == nil {
		return &existing, nil
	}
	link := model.SharedPlanLink{
		Token:  token.GenerateRandomString(22),
		PlanID: plan.ID,
	}
	if err := database.DB.Create(&link).Error; err != nil {
		return nil, err
	}
	return &link, nil
}

// GetSharedPlan loads a plan template by share token (public,
// no auth). It returns name, days and the referenced catalog
// exercises only: no owner, no history state.
func GetSharedPlan(
	tokenStr string,
) (model.Plan, []model.Exercise, error) {
	var link model.SharedPlanLink
	if err := database.DB.First(&link,
		"token = ?", tokenStr).Error; err != nil {
		return model.Plan{}, nil, ErrSharedLinkNotFound
	}
	var plan model.Plan
	if err := database.DB.First(&plan,
		"id = ?", link.PlanID).Error; err != nil {
		return model.Plan{}, nil, ErrPlanNotFound
	}
	ids := model.PlanExerciseIDs(plan.Days.Data())
	var exercises []model.Exercise
	if len(ids) > 0 {
		if err := database.Knowledge.
			Where("id IN ?", ids).Order("id").
			Find(&exercises).Error; err != nil {
			return model.Plan{}, nil, err
		}
	}
	plan.ID = uuid.Nil
	plan.UserID = uuid.Nil
	plan.Archived = false
	plan.NextDayID = ""
	return plan, exercises, nil
}

// ClaimSharedPlan imports a shared plan template as an
// independent copy owned by the claiming user. Element
// identities regenerate; the copy starts unarchived and
// unlinked.
func ClaimSharedPlan(
	userID uuid.UUID, tokenStr string,
) (model.Plan, error) {
	var link model.SharedPlanLink
	if err := database.DB.First(&link,
		"token = ?", tokenStr).Error; err != nil {
		return model.Plan{}, ErrSharedLinkNotFound
	}
	var plan model.Plan
	if err := database.DB.First(&plan,
		"id = ?", link.PlanID).Error; err != nil {
		return model.Plan{}, ErrPlanNotFound
	}
	if plan.UserID == userID {
		return model.Plan{}, ErrAccessDenied
	}
	days := plan.Days.Data()
	for i := range days {
		days[i].ID = ""
		for j := range days[i].Warmup {
			clearPlanBlockIDs(&days[i].Warmup[j])
		}
		for j := range days[i].Work {
			days[i].Work[j].ID = ""
			for k := range days[i].Work[j].Blocks {
				clearPlanBlockIDs(&days[i].Work[j].Blocks[k])
			}
		}
		for j := range days[i].Cooldown {
			clearPlanBlockIDs(&days[i].Cooldown[j])
		}
	}
	return CreatePlan(userID, plan.Name, days)
}

func clearPlanBlockIDs(block *model.PlanBlock) {
	block.ID = ""
	for i := range block.Slots {
		block.Slots[i].ID = ""
	}
}
