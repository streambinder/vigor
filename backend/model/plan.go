package model

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// Plan is a trainer plan held in the app (cycle 028): a
// user-owned template of days in sequence. The template stores
// canonical catalog IDs and prescription data only. Exercise
// names and knowledge stay in the knowledge base; a free-text
// exercise never persists.
type Plan struct {
	ID       uuid.UUID `gorm:"type:uuid;default:uuid_generate_v4();primaryKey" json:"id"`
	Name     string    `gorm:"not null" json:"name"`
	Archived bool      `gorm:"not null;default:false" json:"archived"`
	// Days is the ordered day template. Day identity is the
	// stable ID inside each day: rotation follows it across
	// edits and reorders.
	Days datatypes.JSONType[[]PlanDay] `gorm:"type:jsonb;not null" json:"days"`

	// NextDayID is the proposed next day, derived at read time
	// from the last completed plan training. It never
	// persists: the pointer is the completion record itself.
	NextDayID string `gorm:"-" json:"next_day_id,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	UserID uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`
	User   User      `gorm:"constraint:OnDelete:CASCADE;" json:"-"`
}

// PlanDay is one day of the plan: a trainer label and the
// three fixed areas in order. Warmup and cooldown are one area
// each; work splits into sections. An empty area produces no
// routine at generation.
type PlanDay struct {
	ID       string        `json:"id"`
	Label    string        `json:"label"`
	Warmup   []PlanBlock   `json:"warmup"`
	Work     []PlanSection `json:"work"`
	Cooldown []PlanBlock   `json:"cooldown"`
}

// PlanSection is one addable work area of a day.
type PlanSection struct {
	ID     string      `json:"id"`
	Label  string      `json:"label,omitempty"`
	Blocks []PlanBlock `json:"blocks"`
}

// PlanBlock mirrors the training block: slots repeated, with
// a rest between repeats. The repeat count is the set count.
// A nil rest is absent prescription; generation fills it.
type PlanBlock struct {
	ID      string     `json:"id"`
	Repeats int        `json:"repeats"`
	Rest    *int       `json:"rest,omitempty"`
	Slots   []PlanSlot `json:"slots"`
}

// PlanSlot is one prescription position: one or more
// alternatives in disjunction. The generator chooses one.
type PlanSlot struct {
	ID           string            `json:"id"`
	Alternatives []PlanAlternative `json:"alternatives"`
}

// PlanAlternative is one activity template of a slot: a
// catalog exercise with its dose. Dose can differ per
// alternative. A nil weight is absent prescription; the load
// engine fills it. A nil rest is absent prescription;
// generation fills it.
type PlanAlternative struct {
	ExerciseID string   `json:"exercise_id"`
	Reps       int      `json:"reps"`
	Duration   int      `json:"duration"`
	WeightKg   *float64 `json:"weight_kg,omitempty"`
	Rest       *int     `json:"rest,omitempty"`
	Modifiers  []string `json:"modifiers,omitempty"`
}

// PlanDeviation records one departure from the snapshot at
// generation or in session: a safety substitution or skip, an
// impossible exercise, an alternative swap. Deviations are
// recorded, never absorbed.
type PlanDeviation struct {
	SlotID        string `json:"slot_id"`
	ExerciseID    string `json:"exercise_id"`
	Kind          string `json:"kind"`
	Reason        string `json:"reason"`
	ReplacementID string `json:"replacement_id,omitempty"`
	// MissingEquipment names the session gym equipment a
	// kept slot exercise needs and the gym does not declare
	// (cycle 083). Additive, kept kind only.
	MissingEquipment []string `json:"missing_equipment,omitempty"`
}

// PlanPostpone is the very-low-readiness outcome: no
// training persists, the rotation pointer does not advance,
// and the app proposes custom generation or mobility instead.
type PlanPostpone struct {
	ReadinessScore int    `json:"readiness_score"`
	DayID          string `json:"day_id"`
}

// Deviation kinds, canonical vocabulary.
const (
	PlanDeviationSubstitute = "substitute"
	PlanDeviationSkip       = "skip"
	PlanDeviationSwap       = "swap"
	// PlanDeviationKept is a slot exercise kept despite
	// missing session gym equipment (cycle 083): the plan
	// wins, the absence bubbles up, the slot is unchanged.
	PlanDeviationKept = "kept"
)

// PlanChoice declares why the generator chose one
// alternative of a slot, so the choice surfaces instead of
// disappearing into the resolved training.
type PlanChoice struct {
	SlotID     string `json:"slot_id"`
	ExerciseID string `json:"exercise_id"`
	Reason     string `json:"reason"`
}

// Choice reasons, canonical vocabulary.
const (
	PlanChoiceOnlyAlternative = "only_alternative"
	PlanChoiceHistory         = "history"
	PlanChoiceFirst           = "first"
	PlanChoiceSimilar         = "similar"
)

// ValidatePlan checks the template shape and every catalog
// reference. validExerciseIDs and validModifierIDs are the
// catalog sets; an unknown ID fails loud, never persists.
func ValidatePlan(name string, days []PlanDay, validExerciseIDs, validModifierIDs map[string]bool) error {
	if strings.TrimSpace(name) == "" {
		return &ValidationError{Code: "plan_name_empty", Message: "plan name is empty"}
	}
	if len(days) == 0 {
		return &ValidationError{Code: "plan_days_empty", Message: "plan has no days"}
	}
	seen := make(map[string]bool)
	for _, day := range days {
		if err := validatePlanDay(day, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	return nil
}

func validatePlanDay(day PlanDay, seen map[string]bool, validExerciseIDs, validModifierIDs map[string]bool) error {
	if err := claimPlanID(day.ID, seen); err != nil {
		return err
	}
	blocks := 0
	for _, block := range day.Warmup {
		blocks++
		if err := validatePlanBlock(block, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	for _, section := range day.Work {
		if err := claimPlanID(section.ID, seen); err != nil {
			return err
		}
		for _, block := range section.Blocks {
			blocks++
			if err := validatePlanBlock(block, seen, validExerciseIDs, validModifierIDs); err != nil {
				return err
			}
		}
	}
	for _, block := range day.Cooldown {
		blocks++
		if err := validatePlanBlock(block, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	if blocks == 0 {
		return &ValidationError{Code: "plan_day_empty", Message: "plan day has no blocks"}
	}
	return nil
}

func claimPlanID(id string, seen map[string]bool) error {
	if strings.TrimSpace(id) == "" {
		return &ValidationError{Code: "plan_id_empty", Message: "plan element id is empty"}
	}
	if seen[id] {
		return &ValidationError{Code: "plan_id_duplicate", Message: "plan element id is duplicated"}
	}
	seen[id] = true
	return nil
}

func validatePlanBlock(block PlanBlock, seen map[string]bool, validExerciseIDs, validModifierIDs map[string]bool) error {
	if err := claimPlanID(block.ID, seen); err != nil {
		return err
	}
	if block.Repeats < 1 {
		return &ValidationError{Code: "plan_repeats_invalid", Message: "plan block repeats must be at least 1"}
	}
	if block.Rest != nil && *block.Rest < 0 {
		return &ValidationError{Code: "plan_rest_invalid", Message: "plan block rest is negative"}
	}
	if len(block.Slots) == 0 {
		return &ValidationError{Code: "plan_block_empty", Message: "plan block has no slots"}
	}
	for _, slot := range block.Slots {
		if err := validatePlanSlot(slot, seen, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	return nil
}

func validatePlanSlot(slot PlanSlot, seen map[string]bool, validExerciseIDs, validModifierIDs map[string]bool) error {
	if err := claimPlanID(slot.ID, seen); err != nil {
		return err
	}
	if len(slot.Alternatives) == 0 {
		return &ValidationError{Code: "plan_slot_empty", Message: "plan slot has no alternatives"}
	}
	for _, alt := range slot.Alternatives {
		if err := validatePlanAlternative(alt, validExerciseIDs, validModifierIDs); err != nil {
			return err
		}
	}
	return nil
}

func validatePlanAlternative(alt PlanAlternative, validExerciseIDs, validModifierIDs map[string]bool) error {
	if !validExerciseIDs[alt.ExerciseID] {
		return &ValidationError{Code: "plan_exercise_unknown", Message: "plan exercise is not in the catalog"}
	}
	if (alt.Reps > 0) == (alt.Duration > 0) {
		return &ValidationError{Code: "plan_dose_invalid", Message: "plan dose needs reps or duration, not both"}
	}
	if alt.Reps < 0 || alt.Duration < 0 {
		return &ValidationError{Code: "plan_dose_invalid", Message: "plan dose is negative"}
	}
	if alt.WeightKg != nil && *alt.WeightKg < 0 {
		return &ValidationError{Code: "plan_weight_invalid", Message: "plan weight is negative"}
	}
	if alt.Rest != nil && *alt.Rest < 0 {
		return &ValidationError{Code: "plan_rest_invalid", Message: "plan rest is negative"}
	}
	for _, modifier := range alt.Modifiers {
		if !validModifierIDs[modifier] {
			return &ValidationError{Code: "plan_modifier_unknown", Message: "plan modifier is not in the catalog"}
		}
	}
	return nil
}

// PlanExerciseIDs collects every catalog exercise ID the
// template references, in first-seen order.
func PlanExerciseIDs(days []PlanDay) []string {
	var ids []string
	seen := make(map[string]bool)
	for _, day := range days {
		for _, block := range planDayBlocks(day) {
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

// planDayBlocks flattens a day in execution order: warmup,
// work sections in order, cooldown.
func planDayBlocks(day PlanDay) []PlanBlock {
	var blocks []PlanBlock
	blocks = append(blocks, day.Warmup...)
	for _, section := range day.Work {
		blocks = append(blocks, section.Blocks...)
	}
	blocks = append(blocks, day.Cooldown...)
	return blocks
}

// NextPlanDayID derives the proposed next day from the last
// completed day identity. No completion proposes the first
// day. A deleted last day proposes the first day. The day
// after the last completed wraps to the first.
func NextPlanDayID(days []PlanDay, lastCompletedDayID string) string {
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

// FindPlanDay returns the day with the given identity.
func FindPlanDay(days []PlanDay, dayID string) (PlanDay, bool) {
	for _, day := range days {
		if day.ID == dayID {
			return day, true
		}
	}
	return PlanDay{}, false
}
