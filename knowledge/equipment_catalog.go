package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// exerciseMergeRecord is one row of features/exercise-merges.json:
// a removed duplicate id, its survivor, and every name and alias
// form the removed record carried per language. The forms let the
// bootstrap prove alias parity in build: no form a user could name
// is lost in the merge (cycle 029).
type exerciseMergeRecord struct {
	Removed  string              `json:"removed"`
	Survivor string              `json:"survivor"`
	Forms    map[string][]string `json:"forms"`
}

func loadEquipmentVocabulary() ([]model.Equipment, error) {
	raw, err := os.ReadFile(filepath.Join("features", "equipment.json"))
	if err != nil {
		return nil, err
	}
	var rows []model.Equipment
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("equipment vocabulary is empty")
	}
	return rows, nil
}

func loadExerciseMerges() ([]exerciseMergeRecord, error) {
	raw, err := os.ReadFile(filepath.Join("features", "exercise-merges.json"))
	if err != nil {
		return nil, err
	}
	var rows []exerciseMergeRecord
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// validateEquipmentCatalog is the fail-closed equipment and merge
// validation (cycle 029): unique ids, ten structured names on every
// entry, one-level generic parents, every exercise equipment
// reference in vocabulary, dedicated entries serving one movement
// (a common pattern or a common primary muscle across their
// exercises, emphasis variants included), and merge-map parity of
// every removed form per language on the survivor.
func validateEquipmentCatalog() error {
	vocabulary, err := loadEquipmentVocabulary()
	if err != nil {
		return err
	}
	byID := make(map[string]model.Equipment, len(vocabulary))
	for _, entry := range vocabulary {
		if entry.ID == "" {
			return fmt.Errorf("equipment entry with empty id")
		}
		if _, dup := byID[entry.ID]; dup {
			return fmt.Errorf("equipment id %q repeated", entry.ID)
		}
		byID[entry.ID] = entry
		for _, lang := range model.CatalogLanguages() {
			if strings.TrimSpace(entry.Names[lang]) == "" {
				return fmt.Errorf("equipment %s carries no %s name", entry.ID, lang)
			}
		}
	}
	for _, entry := range vocabulary {
		if entry.Parent == "" {
			continue
		}
		parent, ok := byID[entry.Parent]
		if !ok {
			return fmt.Errorf("equipment %s parent %q not in vocabulary", entry.ID, entry.Parent)
		}
		if entry.Parent == entry.ID {
			return fmt.Errorf("equipment %s is its own parent", entry.ID)
		}
		if parent.Dedicated {
			return fmt.Errorf("equipment %s parent %q is dedicated, want generic", entry.ID, entry.Parent)
		}
		if parent.Parent != "" {
			return fmt.Errorf("equipment %s parent %q has a parent, want one level", entry.ID, entry.Parent)
		}
	}

	bundles, err := loadExerciseCatalog(filepath.Join("features", "exercises"))
	if err != nil {
		return err
	}
	served := make(map[string][]model.Exercise)
	byExercise := make(map[string]exerciseBundle, len(bundles))
	for _, bundle := range bundles {
		byExercise[bundle.Exercise.ID] = bundle
		for _, equipment := range bundle.Exercise.Equipment {
			if _, ok := byID[equipment]; !ok {
				return fmt.Errorf("exercise %s references equipment %q outside the vocabulary",
					bundle.Exercise.ID, equipment)
			}
			served[equipment] = append(served[equipment], bundle.Exercise)
		}
	}
	for _, entry := range vocabulary {
		if !entry.Dedicated {
			continue
		}
		exercises := served[entry.ID]
		if len(exercises) == 0 {
			return fmt.Errorf("dedicated equipment %s serves no exercise", entry.ID)
		}
		if !commonPatternOrPrimary(exercises) {
			return fmt.Errorf(
				"dedicated equipment %s serves exercises with no common pattern or primary muscle",
				entry.ID)
		}
	}

	merges, err := loadExerciseMerges()
	if err != nil {
		return err
	}
	removed := make(map[string]bool, len(merges))
	for _, merge := range merges {
		if merge.Removed == "" || merge.Survivor == "" {
			return fmt.Errorf("exercise merge with empty removed or survivor")
		}
		if removed[merge.Removed] {
			return fmt.Errorf("exercise merge removed %q repeated", merge.Removed)
		}
		removed[merge.Removed] = true
		if _, present := byExercise[merge.Removed]; present {
			return fmt.Errorf("merged exercise %q still in the catalog", merge.Removed)
		}
		if _, present := byExercise[merge.Survivor]; !present {
			return fmt.Errorf("merge survivor %q not in the catalog", merge.Survivor)
		}
	}
	// No chains: a survivor that is itself removed fails the
	// present/absent checks above, so one resolution step is the
	// whole map.
	for _, merge := range merges {
		survivor := byExercise[merge.Survivor]
		for _, lang := range model.CatalogLanguages() {
			present := make(map[string]bool)
			if lang == "en" {
				present[normalizeForm(survivor.Exercise.Name)] = true
				for _, alias := range survivor.Exercise.Aliases {
					present[normalizeForm(alias)] = true
				}
			} else if overlay, ok := survivor.Overlays[lang]; ok {
				present[normalizeForm(overlay.Name)] = true
				for _, alias := range overlay.Aliases {
					present[normalizeForm(alias)] = true
				}
			}
			for _, form := range merge.Forms[lang] {
				if !present[normalizeForm(form)] {
					return fmt.Errorf(
						"merge %s -> %s loses the %s form %q",
						merge.Removed, merge.Survivor, lang, form)
				}
			}
		}
	}
	return nil
}

func normalizeForm(form string) string {
	return strings.ToLower(strings.Join(strings.Fields(form), " "))
}

// commonPatternOrPrimary reports whether every exercise shares a
// movement pattern or every exercise shares a primary muscle: the
// dedicated-machine cross-check that emphasis and apparatus
// variants of one movement pass and a generic entry fails.
func commonPatternOrPrimary(exercises []model.Exercise) bool {
	common := func(values func(model.Exercise) []string) bool {
		shared := make(map[string]bool)
		for _, value := range values(exercises[0]) {
			shared[value] = true
		}
		for _, exercise := range exercises[1:] {
			next := make(map[string]bool)
			for _, value := range values(exercise) {
				if shared[value] {
					next[value] = true
				}
			}
			shared = next
		}
		return len(shared) > 0
	}
	return common(func(ex model.Exercise) []string {
		return []string(ex.MovementPattern)
	}) || common(func(ex model.Exercise) []string {
		return []string(ex.PrimaryMuscles)
	})
}

// bootstrapExerciseMerges rebuilds the merge table whole from the
// knowledge data, so a reused database carries no stale rows.
func bootstrapExerciseMerges(gormDB *gorm.DB) error {
	merges, err := loadExerciseMerges()
	if err != nil {
		return err
	}
	if err := gormDB.Where("1 = 1").Delete(&model.ExerciseMerge{}).Error; err != nil {
		return err
	}
	rows := make([]model.ExerciseMerge, len(merges))
	for i, merge := range merges {
		rows[i] = model.ExerciseMerge{Removed: merge.Removed, Survivor: merge.Survivor}
	}
	if len(rows) == 0 {
		return nil
	}
	return gormDB.CreateInBatches(rows, 500).Error
}

// pruneCatalogResidue deletes knowledge rows whose catalog record
// is gone, so bootstrapping over a reused database leaves no
// silent residue of removed exercises or equipment (cycle 029,
// Q-011). The shipped image database is recreated; this keeps the
// reused path honest too.
func pruneCatalogResidue(gormDB *gorm.DB) error {
	bundles, err := loadExerciseCatalog(filepath.Join("features", "exercises"))
	if err != nil {
		return err
	}
	exerciseIDs := make([]string, len(bundles))
	for i, bundle := range bundles {
		exerciseIDs[i] = bundle.Exercise.ID
	}
	vocabulary, err := loadEquipmentVocabulary()
	if err != nil {
		return err
	}
	equipmentIDs := make([]string, len(vocabulary))
	for i, entry := range vocabulary {
		equipmentIDs[i] = entry.ID
	}
	steps := []struct {
		query string
		args  []any
	}{
		{
			"DELETE FROM exercise_equipment WHERE exercise_id NOT IN ? OR equipment_id NOT IN ?",
			[]any{exerciseIDs, equipmentIDs},
		},
		{"DELETE FROM exercise_translations WHERE exercise_id NOT IN ?", []any{exerciseIDs}},
		{"DELETE FROM exercise_embeddings WHERE exercise_id NOT IN ?", []any{exerciseIDs}},
		{"DELETE FROM exercises WHERE id NOT IN ?", []any{exerciseIDs}},
		{"DELETE FROM equipment_embeddings WHERE equipment_id NOT IN ?", []any{equipmentIDs}},
		{"DELETE FROM equipment WHERE id NOT IN ?", []any{equipmentIDs}},
	}
	for _, step := range steps {
		if err := gormDB.Exec(step.query, step.args...).Error; err != nil {
			return err
		}
	}
	// Stills and animations are keyed by exercise id with a variant
	// suffix on stills; prune blobs of absent exercises.
	present := make(map[string]bool, len(exerciseIDs))
	for _, id := range exerciseIDs {
		present[id] = true
	}
	var stillIDs []string
	if err := gormDB.Table("exercise_stills").Pluck("blob_id", &stillIDs).Error; err != nil {
		return err
	}
	for _, blobID := range stillIDs {
		exerciseID := strings.TrimSuffix(strings.TrimSuffix(blobID, "-female"), "-male")
		if !present[exerciseID] {
			if err := gormDB.Exec("DELETE FROM exercise_stills WHERE blob_id = ?", blobID).Error; err != nil {
				return err
			}
		}
	}
	var animationIDs []string
	if err := gormDB.Table("exercise_animations").Pluck("exercise_id", &animationIDs).Error; err != nil {
		return err
	}
	for _, exerciseID := range animationIDs {
		if !present[exerciseID] {
			if err := gormDB.Exec(
				"DELETE FROM exercise_animations WHERE exercise_id = ?", exerciseID).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// verifyBootstrapCounts checks the bootstrapped row counts against
// the catalog data and logs them: exercises, equipment, merges and
// per-language exercise embedding rows (cycle 029, Q-011).
func verifyBootstrapCounts(gormDB *gorm.DB) error {
	bundles, err := loadExerciseCatalog(filepath.Join("features", "exercises"))
	if err != nil {
		return err
	}
	vocabulary, err := loadEquipmentVocabulary()
	if err != nil {
		return err
	}
	merges, err := loadExerciseMerges()
	if err != nil {
		return err
	}
	wantEmbeddings := 0
	for _, bundle := range bundles {
		wantEmbeddings += len(exerciseEmbeddingTexts(bundle))
	}
	counts := []struct {
		table string
		want  int
	}{
		{"exercises", len(bundles)},
		{"equipment", len(vocabulary)},
		{"exercise_merges", len(merges)},
		{"exercise_embeddings", wantEmbeddings},
	}
	for _, count := range counts {
		var got int64
		if err := gormDB.Table(count.table).Count(&got).Error; err != nil {
			return err
		}
		if int(got) != count.want {
			return fmt.Errorf("%s holds %d rows, want %d from the catalog data",
				count.table, got, count.want)
		}
	}
	return nil
}
