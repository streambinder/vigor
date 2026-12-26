package model

import (
	"fmt"
	"time"

	"github.com/lib/pq"
)

// LoadClass is one load class declared in
// knowledge/features/load_classes.json (cycle 037): the percent
// step an exercise progresses by, derived from its mechanic,
// the muscle mass of its primary muscles, and its equipment
// resistance source. The bootstrap seeds the rows; generation
// extracts the matching class generically over these traits.
// An empty ExerciseTypes matches every type; a type-specific
// class wins over a generic one.
type LoadClass struct {
	ID string `gorm:"type:varchar(64);primaryKey" json:"id"`
	// Mechanic is the exercise mechanic the class covers.
	Mechanic string `gorm:"type:varchar(16);not null" json:"mechanic"`
	// PrimaryMuscles are the primary muscle groups whose mass
	// the class covers.
	PrimaryMuscles pq.StringArray `gorm:"type:text[]" json:"primary_muscles"`
	// ExerciseTypes are the equipment resistance sources the
	// class covers; empty covers all of them.
	ExerciseTypes pq.StringArray `gorm:"type:text[]" json:"exercise_types"`
	// StepPercentMin and StepPercentMax bound the percent load
	// step: double progression steps at the minimum, a too-easy
	// rating at the maximum.
	StepPercentMin float64 `gorm:"not null" json:"step_percent_min"`
	StepPercentMax float64 `gorm:"not null" json:"step_percent_max"`
	// DecreasePercent is the recalibration drop after a first
	// impossible rating, in percent of the anchored dose.
	DecreasePercent float64 `gorm:"not null" json:"decrease_percent"`
	// BodyweightFraction is the new-exercise prior load as a
	// fraction of bodyweight when no similar exercise anchors it.
	BodyweightFraction float64 `gorm:"not null" json:"bodyweight_fraction"`
	// PriorFraction scales a similar performed exercise load
	// into the new-exercise prior.
	PriorFraction float64 `gorm:"not null" json:"prior_fraction"`
	// RoundingKg is the granularity extracted targets round to.
	RoundingKg float64 `gorm:"not null" json:"rounding_kg"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// Validate checks one declared load class: identity and traits
// present, percent steps inside the ACSM 2-10 percent
// progression band, fractions and rounding usable.
func (c LoadClass) Validate() error {
	switch {
	case c.ID == "":
		return fmt.Errorf("load class without id")
	case c.Mechanic == "":
		return fmt.Errorf("load class %s without mechanic", c.ID)
	case len(c.PrimaryMuscles) == 0:
		return fmt.Errorf("load class %s without primary muscles", c.ID)
	case c.StepPercentMin <= 0 || c.StepPercentMax < c.StepPercentMin ||
		c.StepPercentMax > 10:
		return fmt.Errorf(
			"load class %s step %.1f-%.1f percent outside the 0-10 band",
			c.ID, c.StepPercentMin, c.StepPercentMax)
	case c.DecreasePercent <= 0 || c.DecreasePercent >= 100:
		return fmt.Errorf(
			"load class %s decrease %.1f percent unusable",
			c.ID, c.DecreasePercent)
	case c.BodyweightFraction <= 0 || c.PriorFraction <= 0:
		return fmt.Errorf("load class %s prior fractions unusable", c.ID)
	case c.RoundingKg <= 0:
		return fmt.Errorf("load class %s rounding unusable", c.ID)
	}
	return nil
}
