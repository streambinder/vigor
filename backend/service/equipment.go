package service

import (
	"errors"
	"fmt"

	"github.com/lib/pq"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
)

// WeightModifier is auto-attached to activities with weight_kg > 0 and should not be user-facing
const WeightModifier = model.WeightModifierID

// EquipmentItem holds an equipment/modifier ID and whether it supports weight configuration.
// Equipment entries also carry their localized names and
// dedicated trait from the catalog data, so the app labels them
// from data. Equipment is flat (cycle 034): no parent.
type EquipmentItem struct {
	ID         string
	IsWeighted bool
	Aliases    pq.StringArray
	Names      map[string]string
	Dedicated  bool
	Loadable   bool
}

// GetEquipment returns all available equipment and modifier items with metadata.
func GetEquipment() ([]EquipmentItem, error) {
	var equipment []model.Equipment
	if err := database.Knowledge.Find(&equipment).Error; err != nil {
		return nil, err
	}

	var modifiers []model.Modifier
	if err := database.Knowledge.Select("id", "is_weighted", "aliases").Find(&modifiers).Error; err != nil {
		return nil, err
	}

	items := make([]EquipmentItem, 0, len(equipment)+len(modifiers))
	for _, e := range equipment {
		if e.ID == PartnerEquipment {
			continue
		}
		items = append(items, EquipmentItem{
			ID: e.ID, IsWeighted: false, Aliases: e.Aliases,
			Names:     e.Names,
			Dedicated: e.Dedicated, Loadable: e.Loadable,
		})
	}
	for _, m := range modifiers {
		if m.ID == WeightModifier {
			continue
		}
		items = append(items, EquipmentItem{ID: m.ID, IsWeighted: m.IsWeighted, Aliases: m.Aliases})
	}

	return items, nil
}

// exerciseMapWithMerges indexes the catalog by id and adds every
// removed id as an alias of its survivor (cycle 029), so historical
// activities resolve in progress and proficiency readers. The map
// read is best-effort: without it the catalog stands alone.
func exerciseMapWithMerges(allExercises []model.Exercise) map[string]*model.Exercise {
	exerciseMap := make(map[string]*model.Exercise, len(allExercises))
	for i := range allExercises {
		exerciseMap[allExercises[i].ID] = &allExercises[i]
	}
	if merges, err := database.ExerciseMerges(); err == nil {
		for removed, survivor := range merges {
			if ex, ok := exerciseMap[survivor]; ok {
				exerciseMap[removed] = ex
			}
		}
	}
	return exerciseMap
}

// ErrUnknownEquipment rejects an equipment id outside the canonical
// knowledge vocabulary (cycle 034). Declared equipment is flat ids
// only; an unknown id is an explicit error, never silently dropped
// at generation time.
var ErrUnknownEquipment = errors.New("unknown equipment")

// ValidateEquipmentIDs checks every declared id against the
// canonical equipment and modifier vocabulary exposed by
// GetEquipment. The partner and weight system ids are not
// user-declarable and are absent from that vocabulary.
func ValidateEquipmentIDs(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	items, err := GetEquipment()
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(items))
	for _, item := range items {
		known[item.ID] = true
	}
	for _, id := range ids {
		if !known[id] {
			return fmt.Errorf("%w: %s", ErrUnknownEquipment, id)
		}
	}
	return nil
}
