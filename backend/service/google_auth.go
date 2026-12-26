package service

import (
	"errors"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// GoogleSignIn resolves a verified Google identity to a user,
// linking or creating under the verified-email rule. An
// unverified Google email never links and never signs in.
// Closed registrations refuse only the creation of a fully
// new account; existing identities and accounts sign in.
func GoogleSignIn(subject, email string, emailVerified bool) (model.User, error) {
	email = NormalizeEmail(email)
	if subject == "" || !validEmail(email) {
		return model.User{}, ErrInvalidCredentials
	}
	if !emailVerified {
		log.Warn().Str("class", "google_email_unverified").
			Msg("google sign-in refused for unverified email")
		return model.User{}, ErrGoogleEmailUnverified
	}

	var user model.User
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		user, err = googleSignInOnce(subject, email)
		if err == nil || !isUniqueViolation(err) {
			return user, err
		}
		// A parallel sign-in won a race. Re-read the winning
		// row and continue as a normal sign-in.
	}
	return user, err
}

func googleSignInOnce(subject, email string) (model.User, error) {
	now := nowFunc()
	var user model.User
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		lockTx(tx, "google-subject:"+subject)
		lockTx(tx, "google-email:"+email)

		var identity model.Identity
		err := tx.Where("provider = ? AND provider_user_id = ?", "google", subject).
			First(&identity).Error
		if err == nil {
			// Subject wins over email. A changed Google email
			// never moves the account address in this cycle.
			if err := tx.First(&user, "id = ?", identity.UserID).Error; err != nil {
				return err
			}
			if identity.EmailVerifiedAt == nil {
				_ = tx.Model(&model.Identity{}).Where("id = ?", identity.ID).
					Update("email_verified_at", now).Error
			}
			if user.EmailVerifiedAt == nil && NormalizeEmail(user.Email) == email {
				// First verification of a legacy account: a
				// local password from before verification may
				// be planted, so it retires with the claim.
				if err := retireLocalPassword(tx, user.ID); err != nil {
					return err
				}
				if err := tx.Model(&model.User{}).Where("id = ?", user.ID).
					Update("email_verified_at", now).Error; err != nil {
					return err
				}
				user.EmailVerifiedAt = &now
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		existing, found, ambiguous, err := findUserByEmail(tx, email)
		if err != nil {
			return err
		}
		if ambiguous {
			log.Error().Str("class", "mixed_case_duplicate").
				Msg("google sign-in refused for ambiguous address")
			return ErrAccountConflict
		}
		if found {
			user = existing
			linked := model.Identity{
				UserID:          user.ID,
				Provider:        "google",
				ProviderUserID:  subject,
				EmailVerifiedAt: &now,
			}
			if err := tx.Create(&linked).Error; err != nil {
				return err
			}
			if user.EmailVerifiedAt == nil {
				// Legacy unverified local account: the mailbox
				// owner claims it. The local password may be an
				// attacker password, so it retires here. The
				// account and its data survive.
				if err := retireLocalPassword(tx, user.ID); err != nil {
					return err
				}
				if err := tx.Model(&model.User{}).Where("id = ?", user.ID).
					Update("email_verified_at", now).Error; err != nil {
					return err
				}
				user.EmailVerifiedAt = &now
			}
			return nil
		}

		// Creation is the one Google path closed
		// registrations refuse. An existing identity and an
		// existing account resolved above; nothing is
		// written for a fully new account.
		if !RegistrationsEnabled() {
			return ErrRegistrationsDisabled
		}

		user = model.User{
			Email:           email,
			EmailVerifiedAt: &now,
			Profile: model.Profile{
				Data: datatypes.JSON([]byte("{}")),
			},
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return tx.Create(&model.Identity{
			UserID:          user.ID,
			Provider:        "google",
			ProviderUserID:  subject,
			EmailVerifiedAt: &now,
		}).Error
	})
	return user, err
}

// LinkGoogle links a verified Google identity to the signed-in
// user. A different Google address needs explicit confirmation.
// A subject or address owned by another account fails closed.
func LinkGoogle(userID uuid.UUID, subject, email string, emailVerified, confirmDifferent bool) error {
	email = NormalizeEmail(email)
	if subject == "" || !validEmail(email) {
		return ErrInvalidCredentials
	}
	if !emailVerified {
		return ErrGoogleEmailUnverified
	}
	now := nowFunc()

	return database.DB.Transaction(func(tx *gorm.DB) error {
		lockTx(tx, "google-subject:"+subject)

		var user model.User
		if err := tx.First(&user, "id = ?", userID).Error; err != nil {
			return ErrInvalidCredentials
		}

		var identity model.Identity
		err := tx.Where("provider = ? AND provider_user_id = ?", "google", subject).
			First(&identity).Error
		if err == nil {
			if identity.UserID != userID {
				return ErrLinkConflict
			}
			if identity.EmailVerifiedAt == nil {
				_ = tx.Model(&model.Identity{}).Where("id = ?", identity.ID).
					Update("email_verified_at", now).Error
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// One Google identity per account in this cycle.
		var own int64
		if err := tx.Model(&model.Identity{}).
			Where("user_id = ? AND provider = ?", userID, "google").
			Count(&own).Error; err != nil {
			return err
		}
		if own > 0 {
			return ErrLinkConflict
		}

		if NormalizeEmail(user.Email) != email {
			other, found, ambiguous, err := findUserByEmail(tx, email)
			if err != nil {
				return err
			}
			if ambiguous || (found && other.ID != userID) {
				return ErrLinkConflict
			}
			if !confirmDifferent {
				return ErrLinkConfirmationRequired
			}
		}

		if err := tx.Create(&model.Identity{
			UserID:          userID,
			Provider:        "google",
			ProviderUserID:  subject,
			EmailVerifiedAt: &now,
		}).Error; err != nil {
			if isUniqueViolation(err) {
				return ErrLinkConflict
			}
			return err
		}
		if user.EmailVerifiedAt == nil && NormalizeEmail(user.Email) == email {
			// Same legacy claim rule as Google sign-in: the
			// pre-verification local password retires.
			if err := retireLocalPassword(tx, userID); err != nil {
				return err
			}
			return tx.Model(&model.User{}).Where("id = ?", userID).
				Update("email_verified_at", now).Error
		}
		return nil
	})
}

// retireLocalPassword deletes the local identity. Used when a
// verified Google claim first verifies a legacy account: the
// password set before verification cannot be trusted.
func retireLocalPassword(tx *gorm.DB, userID uuid.UUID) error {
	return tx.Where("user_id = ? AND provider = ?", userID, "local").
		Delete(&model.Identity{}).Error
}
