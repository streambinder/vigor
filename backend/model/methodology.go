package model

import (
	"encoding/json"
	"time"

	"github.com/lib/pq"

	"gorm.io/datatypes"
)

// MethodologyWork defines the difficulty constraints for the work pool of a methodology.
type MethodologyWork struct {
	MinDifficulty int `json:"min_difficulty"`
	// MaxDifficulty caps the work pool difficulty, 0 = no upper limit.
	MaxDifficulty int `json:"max_difficulty,omitempty"`
	// MobilityOnly restricts the work pool to mobility exercises.
	MobilityOnly bool `json:"mobility_only,omitempty"`
	// AllowsCardioWork admits cardio-pattern exercises as work
	// stations of the methodology. Absent, cardio reaches the
	// session only as an asked opener or finisher pin, never as
	// unrequested work filling a coverage slot.
	AllowsCardioWork bool `json:"allows_cardio_work,omitempty"`
	// AllowsLoadedMobilityWork admits loaded mobility exercises
	// (mobility flag plus loadable equipment, cycle 049) as
	// work stations of the methodology. Absent, flagged
	// mobility reaches work only in a mobility-only
	// methodology, as an explicit program, or as a pin.
	AllowsLoadedMobilityWork bool `json:"allows_loaded_mobility_work,omitempty"`
	// MinCompoundRestSeconds is the shortest interval before a
	// compound weighted exercise repeats a set, rotation through
	// other stations included. Zero declares no floor.
	MinCompoundRestSeconds int `json:"min_compound_rest_seconds,omitempty"`
	// RestStepSeconds is the rest step the methodology declares
	// in its knowledge record: generated rests land on multiples
	// of it. Zero declares no step, and rests stand as emitted.
	RestStepSeconds int `json:"rest_step_seconds,omitempty"`
	// BlockShape is the canonical block structure the
	// methodology declares in knowledge: straight_sets,
	// antagonist_pairs, rounds, or sustained. The description
	// injected into the load prompt states the same shape in
	// words; code only extracts the declared fields below.
	BlockShape string `json:"block_shape,omitempty"`
	// ActivitiesPerBlock is the declared activity count range
	// of one work block. Zero declares no fixed count.
	ActivitiesPerBlock CountRange `json:"activities_per_block,omitempty"`
	// Repeats is the declared repeat range of one work block:
	// sets for straight sets and pairs, rounds for rounds.
	// Zero declares no repeat guidance.
	Repeats CountRange `json:"repeats,omitempty"`
	// SecondsPerRepeat is the declared cost of one repeat of
	// one work activity, work plus its rest or transition.
	// Zero declares no estimate.
	SecondsPerRepeat int `json:"seconds_per_repeat,omitempty"`
	// SlotPace scales priced-slot prices: a methodology whose
	// exercise costs more minutes declares a higher pace.
	// Zero declares the neutral pace.
	SlotPace float64 `json:"slot_pace,omitempty"`
	// Load declares the load progression rules of the
	// methodology (cycle 037). A zero rep range declares no
	// load targets: duration work programs without them.
	Load MethodologyLoad `json:"load,omitempty"`
}

// AdmitsWorkExercise reports whether the declared work rules
// admit the exercise into the work pool: a mobility-only
// methodology admits the flagged pool, every other methodology
// admits unflagged work plus the loaded mobility class when it
// declares it (cycle 049).
func (work MethodologyWork) AdmitsWorkExercise(ex Exercise) bool {
	if work.MobilityOnly {
		return ex.IsMobility
	}
	return !ex.IsMobility || (work.AllowsLoadedMobilityWork && ex.Loadable)
}

// MethodologyLoad is the declared double-progression rule of
// one methodology: reps rise inside RepRange first, then load
// steps by the exercise load class percent and reps reset to
// the range floor. The increments are the reps an ok and an
// easy rating add before the load steps.
type MethodologyLoad struct {
	RepRange         CountRange `json:"rep_range,omitempty"`
	OKRepIncrement   int        `json:"ok_rep_increment,omitempty"`
	EasyRepIncrement int        `json:"easy_rep_increment,omitempty"`
}

// CountRange is a declared min/max count in knowledge data.
type CountRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// ExerciseDensity is the target count of distinct work exercises per hour of session,
// used to derive the exercise-selection band per methodology instead of a hardcoded
// duration ladder. min/max span the acceptable range.
type ExerciseDensity struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// Methodology defines a training methodology with difficulty constraints for its work pool.
type Methodology struct {
	ID   string `gorm:"type:varchar(64);primaryKey" json:"id"`
	Name string `gorm:"type:varchar(128);not null" json:"name"`
	// Aliases are the multilingual forms users name the methodology
	// by, one or more per language the catalog carries; correlation
	// embeds them like every other vocabulary area.
	Aliases     pq.StringArray `gorm:"type:text[]" json:"aliases,omitempty"`
	Description string         `gorm:"type:text;not null" json:"description"`
	Work        datatypes.JSON `gorm:"type:jsonb;column:work;not null" json:"-"`
	// DurationBased selects reps-vs-duration mode: true → activities use duration,
	// false → reps. Sourced from each methodology's "Activities MUST use reps/duration"
	// rule instead of a hardcoded Go map.
	DurationBased bool `gorm:"column:duration_based;not null;default:false" json:"-"`
	// ExercisesPerHour is the target distinct-exercise density (JSONB {min,max}).
	ExercisesPerHour datatypes.JSON `gorm:"type:jsonb;column:exercises_per_hour" json:"-"`
	// Context is the structured decision context (cycle 024),
	// injected only at the selecting node.
	Context datatypes.JSON `gorm:"type:jsonb;column:context" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// GetWork returns the work constraints from JSONB field.
func (m *Methodology) GetWork() MethodologyWork {
	var work MethodologyWork
	if err := json.Unmarshal(m.Work, &work); err != nil {
		return MethodologyWork{}
	}
	return work
}

// SetWork serializes the work constraints to JSONB for storage.
func (m *Methodology) SetWork(work MethodologyWork) error {
	data, err := json.Marshal(work)
	if err != nil {
		return err
	}
	m.Work = datatypes.JSON(data)
	return nil
}

// GetExercisesPerHour returns the exercise density from the JSONB field.
// falls back to a conservative default when unset so a missing seed value can't
// collapse selection to zero.
func (m *Methodology) GetExercisesPerHour() ExerciseDensity {
	var density ExerciseDensity
	if err := json.Unmarshal(m.ExercisesPerHour, &density); err != nil || density.Max <= 0 {
		return ExerciseDensity{Min: 4, Max: 8}
	}
	return density
}

// SetExercisesPerHour serializes the density to JSONB for storage.
func (m *Methodology) SetExercisesPerHour(density ExerciseDensity) error {
	data, err := json.Marshal(density)
	if err != nil {
		return err
	}
	m.ExercisesPerHour = datatypes.JSON(data)
	return nil
}

// GetContext decodes the structured decision context.
func (m Methodology) GetContext() KnowledgeContext {
	return ParseKnowledgeContext(m.Context)
}

// SetContext encodes the structured decision context.
func (m *Methodology) SetContext(ctx KnowledgeContext) error {
	data, err := MarshalKnowledgeContext(ctx)
	if err != nil {
		return err
	}
	m.Context = data
	return nil
}
