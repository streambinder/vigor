package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/datatypes"
)

// Gym represents a user's training location with available equipment.
type Gym struct {
	ID               uuid.UUID                                `gorm:"type:uuid;default:uuid_generate_v4();primaryKey" json:"id"`
	Name             string                                   `gorm:"not null;uniqueIndex:idx_user_gym_name" json:"name"`
	Equipment        pq.StringArray                           `gorm:"type:text[]" json:"equipment"`
	ModifierVariants datatypes.JSONType[map[string][]float64] `gorm:"type:jsonb" json:"modifier_variants,omitempty"`
	// Prompt is the per-gym free prompt (cycle 022, R1): persistent,
	// visible, editable, deletable; composed server-side into every
	// generation at this gym unless opted out. Empty means none.
	Prompt string `json:"prompt"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	UserID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_user_gym_name" json:"-"`
	User   User      `gorm:"constraint:OnDelete:CASCADE;" json:"-"`
}
