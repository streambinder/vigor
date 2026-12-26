package service

import (
	"errors"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

var (
	ErrGymAlreadyExists = errors.New("gym already exists")
	ErrGymNotFound      = errors.New("gym not found")
	ErrGymPromptTooLong = errors.New("gym prompt exceeds maximum length")
)

// MaxGymPromptLength caps the stored per-gym prompt in runes
// (cycle 022, Q-003), like the sticky profile prompt. With the
// request part capped at 1000, the composed total stays at or
// below 1500 by construction; nothing truncates silently.
const MaxGymPromptLength = 500

// validateGymPrompt rejects a gym prompt over the cap on save.
func validateGymPrompt(prompt string) error {
	if utf8.RuneCountInString(prompt) > MaxGymPromptLength {
		return ErrGymPromptTooLong
	}
	return nil
}

// PartnerEquipment is dynamically added for trainings with 2+ participants and should not be user-registered
const PartnerEquipment = "partner"

// stripPartnerEquipment removes the "partner" equipment from a slice since it's dynamically added
func stripPartnerEquipment(equipment []string) []string {
	result := make([]string, 0, len(equipment))
	for _, e := range equipment {
		if e != PartnerEquipment {
			result = append(result, e)
		}
	}
	return result
}

// CreateGym creates a new gym for a user.
func CreateGym(userID uuid.UUID, name string, equipment []string, modifierVariants map[string][]float64, prompt string) (model.Gym, error) {
	if err := validateGymPrompt(prompt); err != nil {
		return model.Gym{}, err
	}
	if err := ValidateEquipmentIDs(stripPartnerEquipment(equipment)); err != nil {
		return model.Gym{}, err
	}
	if err := database.DB.First(&model.Gym{}, "user_id = ? AND name = ?", userID, name).Error; err == nil {
		return model.Gym{}, ErrGymAlreadyExists
	}

	gym := model.Gym{
		Name:      name,
		Equipment: stripPartnerEquipment(equipment),
		Prompt:    prompt,
		UserID:    userID,
	}
	if modifierVariants != nil {
		gym.ModifierVariants = datatypes.NewJSONType(modifierVariants)
	}
	if err := database.DB.Create(&gym).Error; err != nil {
		return model.Gym{}, err
	}
	return gym, nil
}

// GetGyms retrieves all gyms for a user.
func GetGyms(userID uuid.UUID) ([]model.Gym, error) {
	var gyms []model.Gym
	err := database.DB.Find(&gyms, "user_id = ?", userID).Error
	return gyms, err
}

// GetGym retrieves a specific gym by ID for a user.
func GetGym(userID, gymID uuid.UUID) (model.Gym, error) {
	var gym model.Gym
	if err := database.DB.First(&gym, "id = ? AND user_id = ?", gymID, userID).Error; err != nil {
		return model.Gym{}, ErrGymNotFound
	}
	return gym, nil
}

// UpdateGymParams contains fields that can be updated on a gym.
type UpdateGymParams struct {
	Name             *string
	Equipment        *[]string
	ModifierVariants *map[string][]float64
	Prompt           *string
}

// UpdateGym updates a gym's details.
func UpdateGym(userID, gymID uuid.UUID, params UpdateGymParams) (model.Gym, error) {
	if params.Equipment != nil {
		if err := ValidateEquipmentIDs(stripPartnerEquipment(*params.Equipment)); err != nil {
			return model.Gym{}, err
		}
	}
	var gym model.Gym
	if err := database.DB.First(&gym, "id = ? AND user_id = ?", gymID, userID).Error; err != nil {
		return model.Gym{}, ErrGymNotFound
	}

	if params.Name != nil {
		if *params.Name != gym.Name {
			var existingGym model.Gym
			if err := database.DB.First(&existingGym, "user_id = ? AND name = ?", userID, *params.Name).Error; err == nil {
				return model.Gym{}, ErrGymAlreadyExists
			}
		}
		gym.Name = *params.Name
	}
	if params.Equipment != nil {
		gym.Equipment = stripPartnerEquipment(*params.Equipment)
	}
	if params.ModifierVariants != nil {
		gym.ModifierVariants = datatypes.NewJSONType(*params.ModifierVariants)
	}
	if params.Prompt != nil {
		if err := validateGymPrompt(*params.Prompt); err != nil {
			return model.Gym{}, err
		}
		gym.Prompt = *params.Prompt
	}

	if err := database.DB.Save(&gym).Error; err != nil {
		return model.Gym{}, err
	}
	return gym, nil
}

// DeleteGym deletes a gym.
func DeleteGym(userID, gymID uuid.UUID) error {
	var gym model.Gym
	if err := database.DB.First(&gym, "id = ? AND user_id = ?", gymID, userID).Error; err != nil {
		return ErrGymNotFound
	}
	return database.DB.Delete(&gym).Error
}
