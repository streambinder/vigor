package model

import (
	"time"

	"github.com/google/uuid"
)

// Identity represents an authentication method for a user.
// A user can have multiple identities (local password, Google OAuth, Apple OAuth, etc.)
type Identity struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID         uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_identity_user_provider" json:"user_id"`
	Provider       string    `gorm:"not null;uniqueIndex:idx_identity_user_provider;uniqueIndex:idx_identity_provider_subject,where:provider_user_id <> ''" json:"provider"` // local, google
	ProviderUserID string    `gorm:"uniqueIndex:idx_identity_provider_subject,where:provider_user_id <> ''" json:"-"`                                                        // Subject from the OAuth provider, empty for local
	PasswordHash   string    `gorm:"" json:"-"`                                                                                                                              // Password hash for local auth, empty for OAuth
	// EmailVerifiedAt records when this identity proved the address.
	EmailVerifiedAt *time.Time `json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	User User `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:UserID;references:ID" json:"-"`
}
