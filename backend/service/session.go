package service

import (
	"errors"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/token"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

// RefreshTokens refreshes the access and refresh tokens.
func RefreshTokens(refreshTokenStr string) (accessToken, refreshToken string, err error) {
	return token.RefreshTokens(database.DB, refreshTokenStr)
}

// Logout revokes the refresh token.
func Logout(refreshTokenStr string) error {
	return token.RevokeToken(database.DB, refreshTokenStr)
}

// Unregister deletes a user account and all related data.
func Unregister(userID uuid.UUID) error {
	var account model.User
	_ = database.DB.First(&account, "id = ?", userID).Error

	// delete training child tables first
	var trainingIDs []uuid.UUID
	database.DB.Model(&model.Training{}).Where("user_id = ?", userID).Pluck("id", &trainingIDs)

	if len(trainingIDs) > 0 {
		var routineIDs []string
		database.DB.Table("routines").Where("training_id IN ?", trainingIDs).Pluck("id", &routineIDs)

		if len(routineIDs) > 0 {
			var blockIDs []string
			database.DB.Table("blocks").Where("routine_id IN ?", routineIDs).Pluck("id", &blockIDs)

			if len(blockIDs) > 0 {
				database.DB.Where("block_id IN ?", blockIDs).Delete(&model.Activity{})
			}
			database.DB.Where("routine_id IN ?", routineIDs).Delete(&model.Block{})
		}
		database.DB.Where("training_id IN ?", trainingIDs).Delete(&model.Routine{})
	}

	deletions := []struct {
		model any
	}{
		{&model.TrainingFeedback{}},
		{&model.Proficiency{}},
		{&model.Report{}},
		{&model.Avatar{}},
		{&model.HealthSleepDaily{}},
		{&model.HealthRecoveryDaily{}},
		{&model.HealthExerciseSession{}},
		{&model.Partner{}},
		{&model.Training{}},
		{&model.Gym{}},
		{&model.Identity{}},
		{&model.EmailToken{}},
		{&model.RefreshToken{}},
		{&model.Profile{}},
	}

	for _, d := range deletions {
		if err := database.DB.Where("user_id = ?", userID).Delete(d.model).Error; err != nil {
			return err
		}
	}

	if account.Email != "" {
		email := NormalizeEmail(account.Email)
		// The send ledger and suppressions keep only hashed
		// addresses, so caps survive a delete-and-register loop.
		if err := database.DB.Where("email = ?", email).
			Delete(&model.PendingRegistration{}).Error; err != nil {
			return err
		}
		if err := database.DB.Where("address_key = ?", addressKey(email)).
			Delete(&model.EmailToken{}).Error; err != nil {
			return err
		}
	}

	return database.DB.Where("id = ?", userID).Delete(&model.User{}).Error
}
