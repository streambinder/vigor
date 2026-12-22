package model

import (
	"time"

	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
)

type Exercise struct {
	ID           string         `gorm:"type:varchar(255);primaryKey" json:"id"`
	Name         string         `gorm:"not null;uniqueIndex:idx_exercise_name" json:"name"`
	Aliases      pq.StringArray `gorm:"type:text[]" json:"aliases,omitempty"`
	Equipment    pq.StringArray `gorm:"type:text[]" json:"equipment"`
	Muscles      pq.StringArray `gorm:"type:text[]" json:"muscles"`
	Instructions pq.StringArray `gorm:"type:text[]" json:"instructions"`

	// Patterns lists the contraindication pattern slugs that cover this
	// exercise even when its ID and name do not reveal them (e.g. a
	// scapular pull-up is an overhead hang, a pike push-up is an overhead
	// press). Slugs come from the constraint pattern table in the llm
	// package. The contraindication matcher consults them with the ID
	// and the name.
	Patterns pq.StringArray `gorm:"type:text[]" json:"patterns,omitempty"`

	// MovementPattern lists the movement-pattern labels of the
	// exercise (MoveKit's 14 labels verbatim, see
	// MovementPatternLabels). An exercise may carry more than one.
	// This is NOT Patterns above: that field holds contraindication
	// slugs, this one holds movement patterns. The eval scorer
	// counts only TrueMovementPatterns (the 9 true movement
	// patterns) in its coverage metric; the other 5 labels stay
	// stored but do not count.
	MovementPattern pq.StringArray `gorm:"type:text[]" json:"movementPattern"`

	// Mechanic is compound (multi-joint) or isolation (single-joint).
	Mechanic string `gorm:"type:varchar(16);not null;default:''" json:"mechanic"`

	// Force is push, pull or static.
	Force string `gorm:"type:varchar(16);not null;default:''" json:"force"`

	// PrimaryMuscles and SecondaryMuscles split Muscles into the
	// groups that do the main work and the groups that assist.
	// Values are Vigor's 7 muscle groups; the two lists never
	// overlap.
	PrimaryMuscles   pq.StringArray `gorm:"type:text[]" json:"primaryMuscles"`
	SecondaryMuscles pq.StringArray `gorm:"type:text[]" json:"secondaryMuscles"`

	// Difficulty is the exercise difficulty on a 0-100 scale.
	// Higher values indicate more advanced exercises.
	Difficulty int `gorm:"not null;default:0" json:"difficulty"`

	// IsMobility marks mobility-only exercises (stretches). They are excluded
	// from the work pool of non-mobility methodologies and form the pool of
	// the mobility methodology.
	IsMobility bool `gorm:"not null;default:false" json:"is_mobility"`

	// Mode declares how the exercise is measured.
	// "duration": timer-only (holds, stretches, isometrics, cardio bouts) — activity must set duration > 0
	// "reps": rep-only (most strength) — activity must set reps > 0
	// "either": works either way (e.g. squats prescribed as reps or as time-under-tension) — default
	Mode string `gorm:"type:varchar(16);not null;default:'either'" json:"mode"`

	// Type is the exercise modality: the resistance source the
	// exercise trains with (free_weights, machines_cables,
	// bodyweight, bands, special). Every catalog exercise carries
	// exactly one of the five Types.
	Type string `gorm:"type:varchar(32);not null" json:"type"`

	// Flags are the transversal traits of the exercise (plyometric,
	// ballistic, isometric, ...). Zero or more; the vocabulary lives
	// in knowledge/features/flags.json.
	Flags pq.StringArray `gorm:"type:text[]" json:"flags"`

	// Loadable reports whether any equipment the exercise needs
	// carries the loadable trait in the equipment catalog (cycle
	// 029). The knowledge bootstrap derives it from the equipment
	// data; it is never authored on the exercise record.
	Loadable bool `gorm:"not null;default:false" json:"loadable,omitempty"`

	// EquipmentParents lists the generic parents of the dedicated
	// equipment the exercise needs, derived by the knowledge
	// bootstrap from the equipment data. Excluding a generic
	// parent bans the exercise through this list; the exercise's
	// own Equipment list stays as authored.
	EquipmentParents pq.StringArray `gorm:"type:text[]" json:"equipmentParents,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	EquipmentList []Equipment `gorm:"many2many:exercise_equipment;" json:"-"`
}

// MovementPatternLabels is the movement-pattern vocabulary: MoveKit's
// 14 labels verbatim (cycle 020, Q-002 ratified). The knowledge
// loader rejects any other label.
var MovementPatternLabels = []string{
	"Cardio", "Carry", "Core", "Hinge", "Hip Abduction", "Isolation",
	"Lunge", "Mobility", "Plyometric", "Pull", "Push", "Rotation",
	"Squat", "Stretch",
}

// TrueMovementPatterns are the 9 labels of MovementPatternLabels
// that count as movement patterns in the eval coverage metric:
// Isolation is a mechanic, Cardio, Core, Mobility and Stretch are
// buckets, not movement patterns.
var TrueMovementPatterns = []string{
	"Squat", "Hinge", "Push", "Pull", "Lunge", "Carry", "Rotation",
	"Hip Abduction", "Plyometric",
}

// Mechanics is the mechanic vocabulary (Free Exercise DB vocabulary).
var Mechanics = []string{"compound", "isolation"}

// Forces is the force vocabulary (Free Exercise DB vocabulary).
var Forces = []string{"push", "pull", "static"}

// ExerciseEmbedding is one embedded exercise text in one language
// (cycle 027): the canonical English row plus one row per overlay
// present, each with the localized name and instructions and the
// English structural labels, in the same text shape. Retrieval
// deduplicates to the best row per exercise.
type ExerciseEmbedding struct {
	ID        uint            `gorm:"primaryKey" json:"id"`
	Text      string          `gorm:"type:text;not null" json:"text"`
	Embedding pgvector.Vector `gorm:"type:vector(768)" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	ExerciseID string   `gorm:"type:varchar(255);not null;uniqueIndex:idx_exercise_embedding" json:"exercise_id"`
	Lang       string   `gorm:"type:varchar(8);not null;default:'en';uniqueIndex:idx_exercise_embedding" json:"lang"`
	Exercise   Exercise `gorm:"foreignKey:ExerciseID;references:ID" json:"exercise"`
}
