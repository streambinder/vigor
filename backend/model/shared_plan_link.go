package model

import (
	"time"

	"github.com/google/uuid"
)

// SharedPlanLink is the share link of a plan template. It
// follows the training share link semantics: one link per
// plan, idempotent creation, no expiry, no revocation.
type SharedPlanLink struct {
	Token     string    `gorm:"primaryKey;type:varchar(22)" json:"token"`
	PlanID    uuid.UUID `gorm:"type:uuid;not null;uniqueIndex" json:"plan_id"`
	Plan      Plan      `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	CreatedAt time.Time `json:"created_at"`
}
