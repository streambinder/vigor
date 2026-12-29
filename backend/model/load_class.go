package model

import (
	"fmt"
	"slices"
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

// LoadClassFor extracts the declared load class matching one
// exercise over its canonical traits: mechanic, primary muscles,
// and equipment resistance source. A type-specific class wins over
// a generic one; ties break by fewer primary muscles, then class
// ID, so the result never depends on row order. No match declares
// no class for the exercise. It is the single matching rule:
// generation load targets and external consumers read it here.
func LoadClassFor(classes []LoadClass, ex Exercise) (LoadClass, bool) {
	var best LoadClass
	found := false
	for _, class := range classes {
		if class.Mechanic != ex.Mechanic {
			continue
		}
		if !slices.ContainsFunc(ex.PrimaryMuscles, func(muscle string) bool {
			return slices.Contains(class.PrimaryMuscles, muscle)
		}) {
			continue
		}
		if len(class.ExerciseTypes) > 0 &&
			!slices.Contains(class.ExerciseTypes, ex.Type) {
			continue
		}
		if !found || loadClassMoreSpecific(class, best) {
			best, found = class, true
		}
	}
	return best, found
}

// loadClassMoreSpecific orders matching classes: a declared
// exercise type beats the generic class, then the narrower muscle
// list, then the class ID.
func loadClassMoreSpecific(a, b LoadClass) bool {
	if (len(a.ExerciseTypes) > 0) != (len(b.ExerciseTypes) > 0) {
		return len(a.ExerciseTypes) > 0
	}
	if len(a.PrimaryMuscles) != len(b.PrimaryMuscles) {
		return len(a.PrimaryMuscles) < len(b.PrimaryMuscles)
	}
	return a.ID < b.ID
}
