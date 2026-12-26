package database

import "github.com/streambinder/vigor/model"

// ExerciseMerges reads the deduplication map from the knowledge
// database: removed exercise id to survivor id (cycle 029).
func ExerciseMerges() (map[string]string, error) {
	var merges []model.ExerciseMerge
	if err := Knowledge.Find(&merges).Error; err != nil {
		return nil, err
	}
	return model.MergeMap(merges), nil
}

// ResolveExerciseID maps a possibly historical exercise id to its
// catalog survivor. A knowledge read failure resolves to the id
// itself: history stays readable, never blocked on the map.
func ResolveExerciseID(id string) string {
	merges, err := ExerciseMerges()
	if err != nil {
		return id
	}
	return model.ResolveMergedID(id, merges)
}

// ResolveExerciseIDs maps a list of possibly historical ids to
// survivors, deduplicated in order.
func ResolveExerciseIDs(ids []string) []string {
	merges, err := ExerciseMerges()
	if err != nil {
		return ids
	}
	return model.ResolveMergedIDs(ids, merges)
}

// EquipmentCatalog reads the equipment vocabulary with its traits.
func EquipmentCatalog() ([]model.Equipment, error) {
	var catalog []model.Equipment
	if err := Knowledge.Find(&catalog).Error; err != nil {
		return nil, err
	}
	return catalog, nil
}
