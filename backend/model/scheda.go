package model

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// Scheda is a trainer scheda held in the app (cycle 028): a
// user-owned template of days in sequence. The template stores
// canonical catalog IDs and prescription data only. Exercise
// names and knowledge stay in the knowledge base; a free-text
// exercise never persists.
type Scheda struct {
	ID       uuid.UUID `gorm:"type:uuid;default:uuid_generate_v4();primaryKey" json:"id"`
	Name     string    `gorm:"not null" json:"name"`
	Archived bool      `gorm:"not null;default:false" json:"archived"`
	// Days is the ordered day template. Day identity is the
	// stable ID inside each day: rotation follows it across
	// edits and reorders.
	Days datatypes.JSONType[[]SchedaDay] `gorm:"type:jsonb;not null" json:"days"`

	// NextDayID is the proposed next day, derived at read time
	// from the last completed scheda training. It never
	// persists: the pointer is the completion record itself.
	NextDayID string `gorm:"-" json:"next_day_id,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	UserID uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`
	User   User      `gorm:"constraint:OnDelete:CASCADE;" json:"-"`
	GymID  uuid.UUID `gorm:"type:uuid;not null" json:"gym_id"`
	Gym    Gym       `gorm:"constraint:OnDelete:CASCADE;" json:"-"`
}

// TableName pins the Italian plural: the default English
// pluralization would name the table schedas.
func (Scheda) TableName() string { return "schede" }

// SchedaDay is one day of the scheda: a trainer label and the
// three fixed areas in order. Warmup and cooldown are one area
// each; work splits into sections. An empty area produces no
// routine at generation.
type SchedaDay struct {
	ID       string          `json:"id"`
	Label    string          `json:"label"`
	Warmup   []SchedaBlock   `json:"warmup"`
	Work     []SchedaSection `json:"work"`
	Cooldown []SchedaBlock   `json:"cooldown"`
}

// SchedaSection is one addable work area of a day.
type SchedaSection struct {
	ID     string        `json:"id"`
	Label  string        `json:"label,omitempty"`
	Blocks []SchedaBlock `json:"blocks"`
}

// SchedaBlock mirrors the training block: slots repeated, with
// a rest between repeats. The repeat count is the set count.
// A nil rest is absent prescription; generation fills it.
type SchedaBlock struct {
	ID      string       `json:"id"`
	Repeats int          `json:"repeats"`
	Rest    *int         `json:"rest,omitempty"`
	Slots   []SchedaSlot `json:"slots"`
}

// SchedaSlot is one prescription position: one or more
// alternatives in disjunction. The generator chooses one.
type SchedaSlot struct {
	ID           string              `json:"id"`
	Alternatives []SchedaAlternative `json:"alternatives"`
}

// SchedaAlternative is one activity template of a slot: a
// catalog exercise with its dose. Dose can differ per
// alternative. A nil weight is absent prescription; the load
// engine fills it. A nil rest is absent prescription;
// generation fills it.
type SchedaAlternative struct {
	ExerciseID string   `json:"exercise_id"`
	Reps       int      `json:"reps"`
	Duration   int      `json:"duration"`
	WeightKg   *float64 `json:"weight_kg,omitempty"`
	Rest       *int     `json:"rest,omitempty"`
	Modifiers  []string `json:"modifiers,omitempty"`
}

// SchedaDeviation records one departure from the snapshot at
// generation or in session: a safety substitution or skip, an
// impossible exercise, an alternative swap. Deviations are
// recorded, never absorbed.
type SchedaDeviation struct {
	SlotID        string `json:"slot_id"`
	ExerciseID    string `json:"exercise_id"`
	Kind          string `json:"kind"`
	Reason        string `json:"reason"`
	ReplacementID string `json:"replacement_id,omitempty"`
}

// SchedaPostpone is the very-low-readiness outcome: no
// training persists, the rotation pointer does not advance,
// and the app proposes custom generation or mobility instead.
type SchedaPostpone struct {
	ReadinessScore int    `json:"readiness_score"`
	DayID          string `json:"day_id"`
}

// Deviation kinds, canonical vocabulary.
const (
	SchedaDeviationSubstitute = "substitute"
	SchedaDeviationSkip       = "skip"
	SchedaDeviationSwap       = "swap"
)

// SchedaChoice declares why the generator chose one
// alternative of a slot, so the choice surfaces instead of
// disappearing into the resolved training.
type SchedaChoice struct {
	SlotID     string `json:"slot_id"`
	ExerciseID string `json:"exercise_id"`
	Reason     string `json:"reason"`
}

// Choice reasons, canonical vocabulary.
const (
	SchedaChoiceOnlyAlternative = "only_alternative"
	SchedaChoiceEquipment       = "equipment"
	SchedaChoiceHistory         = "history"
	SchedaChoiceFirst           = "first"
	SchedaChoiceSimilar         = "similar"
)

// ValidateScheda checks the template shape and every catalog
// reference. validExerciseIDs and validModifierIDs are the
// catalog sets; an unknown ID fails loud, never persists.
func ValidateScheda(name string, days []SchedaDay, validExerciseIDs, validModifierIDs map[string]bool) error {
	if strings.TrimSpace(name) == "" {
		return &ValidationError{Code: "scheda_name_empty", Message: "scheda name is empty"}
	}
	if len(days) == 0 {
		return &ValidationError{Code: "scheda_days_empty", Message: "scheda has no days"}
	}
	seen := make(map[string]bool)
	for _, day := range days {
		if err := validateSchedaDay(day, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	return nil
}

func validateSchedaDay(day SchedaDay, seen map[string]bool, validExerciseIDs, validModifierIDs map[string]bool) error {
	if err := claimSchedaID(day.ID, seen); err != nil {
		return err
	}
	blocks := 0
	for _, block := range day.Warmup {
		blocks++
		if err := validateSchedaBlock(block, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	for _, section := range day.Work {
		if err := claimSchedaID(section.ID, seen); err != nil {
			return err
		}
		for _, block := range section.Blocks {
			blocks++
			if err := validateSchedaBlock(block, seen, validExerciseIDs, validModifierIDs); err != nil {
				return err
			}
		}
	}
	for _, block := range day.Cooldown {
		blocks++
		if err := validateSchedaBlock(block, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	if blocks == 0 {
		return &ValidationError{Code: "scheda_day_empty", Message: "scheda day has no blocks"}
	}
	return nil
}

func claimSchedaID(id string, seen map[string]bool) error {
	if strings.TrimSpace(id) == "" {
		return &ValidationError{Code: "scheda_id_empty", Message: "scheda element id is empty"}
	}
	if seen[id] {
		return &ValidationError{Code: "scheda_id_duplicate", Message: "scheda element id is duplicated"}
	}
	seen[id] = true
	return nil
}

func validateSchedaBlock(block SchedaBlock, seen map[string]bool, validExerciseIDs, validModifierIDs map[string]bool) error {
	if err := claimSchedaID(block.ID, seen); err != nil {
		return err
	}
	if block.Repeats < 1 {
		return &ValidationError{Code: "scheda_repeats_invalid", Message: "scheda block repeats must be at least 1"}
	}
	if block.Rest != nil && *block.Rest < 0 {
		return &ValidationError{Code: "scheda_rest_invalid", Message: "scheda block rest is negative"}
	}
	if len(block.Slots) == 0 {
		return &ValidationError{Code: "scheda_block_empty", Message: "scheda block has no slots"}
	}
	for _, slot := range block.Slots {
		if err := validateSchedaSlot(slot, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	return nil
}

func validateSchedaSlot(slot SchedaSlot, seen map[string]bool, validExerciseIDs, validModifierIDs map[string]bool) error {
	if err := claimSchedaID(slot.ID, seen); err != nil {
		return err
	}
	if len(slot.Alternatives) == 0 {
		return &ValidationError{Code: "scheda_slot_empty", Message: "scheda slot has no alternatives"}
	}
	for _, alt := range slot.Alternatives {
		if err := validateSchedaAlternative(alt, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	return nil
}

func validateSchedaAlternative(alt SchedaAlternative, validExerciseIDs, validModifierIDs map[string]bool) error {
	if !validExerciseIDs[alt.ExerciseID] {
		return &ValidationError{Code: "scheda_exercise_unknown", Message: "scheda exercise is not in the catalog"}
	}
	if (alt.Reps > 0) == (alt.Duration > 0) {
		return &ValidationError{Code: "scheda_dose_invalid", Message: "scheda dose needs reps or duration, not both"}
	}
	if alt.Reps < 0 || alt.Duration < 0 {
		return &ValidationError{Code: "scheda_dose_invalid", Message: "scheda dose is negative"}
	}
	if alt.WeightKg != nil && *alt.WeightKg < 0 {
		return &ValidationError{Code: "scheda_weight_invalid", Message: "scheda weight is negative"}
	}
	if alt.Rest != nil && *alt.Rest < 0 {
		return &ValidationError{Code: "scheda_rest_invalid", Message: "scheda rest is negative"}
	}
	for _, modifier := range alt.Modifiers {
		if !validModifierIDs[modifier] {
			return &ValidationError{Code: "scheda_modifier_unknown", Message: "scheda modifier is not in the catalog"}
		}
	}
	return nil
}

// SchedaExerciseIDs collects every catalog exercise ID the
// template references, in first-seen order.
func SchedaExerciseIDs(days []SchedaDay) []string {
	var ids []string
	seen := make(map[string]bool)
	for _, day := range days {
		for _, block := range schedaDayBlocks(day) {
			for _, slot := range block.Slots {
				for _, alt := range slot.Alternatives {
					if !seen[alt.ExerciseID] {
						seen[alt.ExerciseID] = true
						ids = append(ids, alt.ExerciseID)
					}
				}
			}
		}
	}
	return ids
}

// schedaDayBlocks flattens a day in execution order: warmup,
// work sections in order, cooldown.
func schedaDayBlocks(day SchedaDay) []SchedaBlock {
	var blocks []SchedaBlock
	blocks = append(blocks, day.Warmup...)
	for _, section := range day.Work {
		blocks = append(blocks, section.Blocks...)
	}
	blocks = append(blocks, day.Cooldown...)
	return blocks
}

// NextSchedaDayID derives the proposed next day from the last
// completed day identity. No completion proposes the first
// day. A deleted last day proposes the first day. The day
// after the last completed wraps to the first.
func NextSchedaDayID(days []SchedaDay, lastCompletedDayID string) string {
	if len(days) == 0 {
		return ""
	}
	for i, day := range days {
		if day.ID == lastCompletedDayID {
			return days[(i+1)%len(days)].ID
		}
	}
	return days[0].ID
}

// FindSchedaDay returns the day with the given identity.
func FindSchedaDay(days []SchedaDay, dayID string) (SchedaDay, bool) {
	for _, day := range days {
		if day.ID == dayID {
			return day, true
		}
	}
	return SchedaDay{}, false
}
