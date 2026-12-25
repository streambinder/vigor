package model

import (
	"time"

	"github.com/google/uuid"
)

// User represents a system user with authentication credentials and profile.
type User struct {
	ID    uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Email string    `gorm:"uniqueIndex;not null" json:"email"`
	// EmailVerifiedAt is null until the address is verified.
	EmailVerifiedAt *time.Time `json:"-"`

	CreatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"-"`
	UpdatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"-"`

	Profile    Profile    `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:UserID;references:ID" json:"profile"`
	Identities []Identity `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:UserID;references:ID" json:"-"`
}
