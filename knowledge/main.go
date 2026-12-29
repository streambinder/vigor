package main

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"github.com/streambinder/vigor/llm/embedding"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL environment variable is required. Example: DATABASE_URL=postgres://user:password@localhost:5432/dbname")
	}

	gormDB, err := gorm.Open(postgres.Open(url), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		log.Fatalf("Failed to open database: %s", err)
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		log.Fatalf("Failed to get database instance: %s", err)
	}
	defer sqlDB.Close()
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)

	if err := gormDB.AutoMigrate(
		&model.Equipment{},
		&model.EquipmentEmbedding{},
		&model.Exercise{},
		&model.ExerciseTranslation{},
		&model.ExerciseEmbedding{},
		&model.ExerciseType{},
		&model.ExerciseFlag{},
		&exerciseAnimation{},
		&exerciseModel{},
		&exerciseStill{},
		&model.Goal{},
		&model.GoalEmbedding{},
		&model.Modifier{},
		&model.ModifierEmbedding{},
		&model.Fact{},
		&model.FactEmbedding{},
		&model.Methodology{},
		&model.Muscle{},
		&model.LoadClass{},
		&model.AliasEmbedding{},
		&model.ExerciseMerge{},
	); err != nil {
		log.Fatalf("Failed to migrate database: %s", err)
	}

	if err := validateAliasCoverage(); err != nil {
		log.Fatalf("Alias coverage validation failed: %s", err)
	}
	if err := validateKnowledgeFiles(); err != nil {
		log.Fatalf("Knowledge validation failed: %s", err)
	}
	if err := validateEquipmentCatalog(); err != nil {
		log.Fatalf("Equipment catalog validation failed: %s", err)
	}

	if err := pruneCatalogResidue(gormDB); err != nil {
		log.Fatalf("Catalog residue prune failed: %s", err)
	}
	if err := createVectorIndexes(gormDB); err != nil {
		log.Fatalf("Failed to create vector indexes: %s", err)
	}

	if err := bootstrapMethodologies(gormDB); err != nil {
		log.Fatalf("Failed to inject methodologies: %s", err)
	}

	if err := bootstrapGoals(gormDB); err != nil {
		log.Fatalf("Failed to inject goals: %s", err)
	}

	if err := bootstrapMuscles(gormDB); err != nil {
		log.Fatalf("Failed to inject muscles: %s", err)
	}

	if err := bootstrapLoadClasses(gormDB); err != nil {
		log.Fatalf("Failed to inject load classes: %s", err)
	}

	if err := bootstrapEquipment(gormDB); err != nil {
		log.Fatalf("Failed to inject equipment: %s", err)
	}
	if err := bootstrapExerciseTypes(gormDB); err != nil {
		log.Fatalf("Failed to inject exercise types: %s", err)
	}
	if err := bootstrapExerciseFlags(gormDB); err != nil {
		log.Fatalf("Failed to inject exercise flags: %s", err)
	}
	if err := boostrapExercises(gormDB); err != nil {
		log.Fatalf("Failed to inject exercises: %s", err)
	}
	if err := bootstrapAnimations(gormDB); err != nil {
		log.Fatalf("Failed to inject animations: %s", err)
	}
	if err := bootstrapModels(gormDB); err != nil {
		log.Fatalf("Failed to inject models: %s", err)
	}
	if err := bootstrapStills(gormDB); err != nil {
		log.Fatalf("Failed to inject stills: %s", err)
	}
	if err := bootstrapModifiers(gormDB); err != nil {
		log.Fatalf("Failed to inject modifiers: %s", err)
	}
	if err := boostrapFacts(gormDB); err != nil {
		log.Fatalf("Failed to inject facts: %s", err)
	}
	if err := bootstrapAliasEmbeddings(gormDB); err != nil {
		log.Fatalf("Failed to inject alias embeddings: %s", err)
	}
	if err := bootstrapExerciseMerges(gormDB); err != nil {
		log.Fatalf("Failed to inject exercise merges: %s", err)
	}
	if err := verifyBootstrapCounts(gormDB); err != nil {
		log.Fatalf("Bootstrap count verification failed: %s", err)
	}
}

// exerciseOverlay is one language overlay of an exercise folder,
// after validation and per-field sanitization against the
// canonical record: a blank name and instructions whose step
// count differs from English (or that carry a blank step) are
// dropped here, so every consumer falls back to English per field
// and never sees a partial field.
type exerciseOverlay struct {
	Name         string
	Instructions []string
	Aliases      []string
}

// exerciseBundle is one exercise folder: the canonical English
// record plus the overlays present, keyed by language code. A
// missing overlay is a normal state (a new exercise ships
// English-only), never a bootstrap failure.
type exerciseBundle struct {
	Exercise model.Exercise
	Overlays map[string]exerciseOverlay
}

// nonExerciseDirs are the local stills working directories the
// exercises README names; they are not tracked and carry no
// en.json, so the loader skips them instead of failing on them.
var nonExerciseDirs = map[string]bool{
	"samples": true, "samples-render": true,
	"templates": true, "worklist": true,
}

// canonicalExerciseKeys is the raw-JSON guard for en.json: struct
// decoding silently drops unknown keys, so only the raw record
// proves no leftover or misspelled key ships (cycle 026 lesson).
var canonicalExerciseKeys = map[string]bool{
	"id": true, "name": true, "aliases": true, "equipment": true,
	"muscles": true, "instructions": true, "patterns": true,
	"movementPattern": true, "mechanic": true, "force": true,
	"primaryMuscles": true, "secondaryMuscles": true,
	"difficulty": true, "is_mobility": true, "mode": true,
	"type": true, "flags": true,
}

// overlayKeys is the raw-JSON guard for a language overlay: only
// the translatable fields, the per-language aliases and the
// English source hash may appear. A structural field in an
// overlay is an unknown key and fails the bootstrap.
var overlayKeys = map[string]bool{
	"name": true, "instructions": true,
	"aliases": true, "sourceHash": true,
}

// parseExerciseOverlay validates one overlay file fail-closed:
// unknown keys and wrong field shapes are errors. The source hash
// is provenance for the staleness report, a string or a per-field
// object of strings; it is validated for shape, not stored.
func parseExerciseOverlay(id, lang string, raw []byte, canonical model.Exercise) (exerciseOverlay, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return exerciseOverlay{}, fmt.Errorf("exercise %s overlay %s: %w", id, lang, err)
	}
	for key := range fields {
		if !overlayKeys[key] {
			return exerciseOverlay{}, fmt.Errorf(
				"exercise %s overlay %s carries key %q, want only name, instructions, aliases, sourceHash",
				id, lang, key)
		}
	}
	var overlay exerciseOverlay
	if rawName, ok := fields["name"]; ok {
		if err := json.Unmarshal(rawName, &overlay.Name); err != nil {
			return exerciseOverlay{}, fmt.Errorf("exercise %s overlay %s name: %w", id, lang, err)
		}
		if strings.TrimSpace(overlay.Name) == "" {
			overlay.Name = ""
		}
	}
	if rawInstructions, ok := fields["instructions"]; ok {
		var instructions []string
		if err := json.Unmarshal(rawInstructions, &instructions); err != nil {
			return exerciseOverlay{}, fmt.Errorf("exercise %s overlay %s instructions: %w", id, lang, err)
		}
		complete := len(instructions) == len(canonical.Instructions) && len(instructions) > 0
		for _, step := range instructions {
			if strings.TrimSpace(step) == "" {
				complete = false
			}
		}
		if complete {
			overlay.Instructions = instructions
		}
	}
	if rawAliases, ok := fields["aliases"]; ok {
		var aliases []string
		if err := json.Unmarshal(rawAliases, &aliases); err != nil {
			return exerciseOverlay{}, fmt.Errorf("exercise %s overlay %s aliases: %w", id, lang, err)
		}
		for _, alias := range aliases {
			if trimmed := strings.TrimSpace(alias); trimmed != "" {
				overlay.Aliases = append(overlay.Aliases, trimmed)
			}
		}
	}
	if rawHash, ok := fields["sourceHash"]; ok && string(rawHash) != "null" {
		var single string
		var perField map[string]string
		if err := json.Unmarshal(rawHash, &single); err != nil {
			if err := json.Unmarshal(rawHash, &perField); err != nil {
				return exerciseOverlay{}, fmt.Errorf(
					"exercise %s overlay %s sourceHash is neither a string nor a per-field object", id, lang)
			}
		}
	}
	return overlay, nil
}

// loadExerciseCatalog walks the per-exercise folders: en.json is
// the canonical record, its id must equal the folder name, and
// each <lang>.json overlay present is validated. A folder without
// en.json, an unknown JSON file in a folder, or an empty catalog
// fails the bootstrap instead of shipping a partial catalog.
func loadExerciseCatalog(dir string) ([]exerciseBundle, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var bundles []exerciseBundle
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || nonExerciseDirs[entry.Name()] {
			continue
		}
		id := entry.Name()
		folder := filepath.Join(dir, id)
		raw, err := os.ReadFile(filepath.Join(folder, "en.json"))
		if err != nil {
			return nil, fmt.Errorf("exercise folder %s: %w", id, err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("exercise %s en.json: %w", id, err)
		}
		for key := range fields {
			if !canonicalExerciseKeys[key] {
				return nil, fmt.Errorf("exercise %s en.json carries unknown key %q", id, key)
			}
		}
		var exercise model.Exercise
		if err := json.Unmarshal(raw, &exercise); err != nil {
			return nil, fmt.Errorf("exercise %s en.json: %w", id, err)
		}
		if exercise.ID != id {
			return nil, fmt.Errorf("exercise folder %s carries record id %q", id, exercise.ID)
		}
		bundle := exerciseBundle{Exercise: exercise, Overlays: map[string]exerciseOverlay{}}
		files, err := os.ReadDir(folder)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if file.IsDir() || filepath.Ext(file.Name()) != ".json" || file.Name() == "en.json" {
				continue
			}
			lang := strings.TrimSuffix(file.Name(), ".json")
			known := false
			for _, overlayLang := range model.OverlayLanguages {
				if lang == overlayLang {
					known = true
				}
			}
			if !known {
				return nil, fmt.Errorf("exercise %s carries unknown overlay file %s", id, file.Name())
			}
			overlayRaw, err := os.ReadFile(filepath.Join(folder, file.Name()))
			if err != nil {
				return nil, err
			}
			overlay, err := parseExerciseOverlay(id, lang, overlayRaw, exercise)
			if err != nil {
				return nil, err
			}
			bundle.Overlays[lang] = overlay
		}
		bundles = append(bundles, bundle)
	}
	if len(bundles) == 0 {
		return nil, fmt.Errorf("exercise catalog in %s is empty", dir)
	}
	return bundles, nil
}

// derivedAliases is the bootstrap-derived aliases column: the
// union of the English name and aliases with every overlay name
// and its per-language aliases, deduplicated in a fixed order.
// The translations are the vocabulary; the matching consumers
// read the same column as before (cycle 027, R6).
func derivedAliases(bundle exerciseBundle) []string {
	seen := make(map[string]bool)
	var aliases []string
	add := func(forms ...string) {
		for _, form := range forms {
			if trimmed := strings.TrimSpace(form); trimmed != "" && !seen[trimmed] {
				seen[trimmed] = true
				aliases = append(aliases, trimmed)
			}
		}
	}
	add(bundle.Exercise.Name)
	add(bundle.Exercise.Aliases...)
	for _, lang := range model.OverlayLanguages {
		if overlay, ok := bundle.Overlays[lang]; ok {
			add(overlay.Name)
			add(overlay.Aliases...)
		}
	}
	return aliases
}

// exerciseEmbeddingText is one text to embed: an exercise in one
// language, in the same shape for every language.
type exerciseEmbeddingText struct {
	exerciseID string
	lang       string
	text       string
}

// exerciseEmbeddingTexts builds the English text plus one text
// per overlay that carries a name or instructions, with the
// localized fields over the English structural labels. A field
// the overlay lacks falls back to English inside the text, so
// every row is a complete exercise description.
func exerciseEmbeddingTexts(bundle exerciseBundle) []exerciseEmbeddingText {
	texts := []exerciseEmbeddingText{{
		exerciseID: bundle.Exercise.ID,
		lang:       "en",
		text:       rag.GenExercise(bundle.Exercise),
	}}
	for _, lang := range model.OverlayLanguages {
		overlay, ok := bundle.Overlays[lang]
		if !ok || (overlay.Name == "" && len(overlay.Instructions) == 0) {
			continue
		}
		localized := bundle.Exercise.Localized(&model.ExerciseTranslation{
			ExerciseID:   bundle.Exercise.ID,
			Lang:         lang,
			Name:         overlay.Name,
			Instructions: overlay.Instructions,
		})
		// The overlay aliases are the removed descriptive names
		// and synonyms of this language (cycle 029): they ride
		// the embedding text so a mention by a removed name
		// still correlates to the survivor.
		localized.Aliases = overlay.Aliases
		texts = append(texts, exerciseEmbeddingText{
			exerciseID: bundle.Exercise.ID,
			lang:       lang,
			text:       rag.GenExercise(localized),
		})
	}
	return texts
}

// validateDifficulty guards the declared scale of
// features/difficulty.json (cycle 047): every catalog exercise
// carries a difficulty inside the scale on the declared step, so
// a missing or off-scale value fails the bootstrap instead of
// silently shipping as unrated.
func validateDifficulty(row model.Exercise) error {
	if row.Difficulty < 5 || row.Difficulty > 100 || row.Difficulty%5 != 0 {
		return fmt.Errorf("exercise %s carries difficulty %d, want 5-100 in steps of 5", row.ID, row.Difficulty)
	}
	return nil
}

func boostrapExercises(gormDB *gorm.DB) error {
	bundles, err := loadExerciseCatalog(filepath.Join("features", "exercises"))
	if err != nil {
		return err
	}
	vocabulary, err := loadEquipmentVocabulary()
	if err != nil {
		return err
	}
	equipmentVocabulary := make(map[string]model.Equipment, len(vocabulary))
	for _, entry := range vocabulary {
		equipmentVocabulary[entry.ID] = entry
	}

	// The Type and Flags vocabularies are files, like the catalog:
	// a row carrying an unknown or missing Type, or an unknown
	// Flag, fails the bootstrap instead of shipping an
	// unclassifiable exercise. The database seed of the same files
	// runs before this step in main; the check here guards the
	// catalog at its source.
	type vocabEntry struct {
		ID string `json:"id"`
	}
	loadVocab := func(name string) (map[string]vocabEntry, error) {
		raw, err := os.ReadFile(filepath.Join("features", name))
		if err != nil {
			return nil, err
		}
		var entries []vocabEntry
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, err
		}
		vocab := make(map[string]vocabEntry, len(entries))
		for _, entry := range entries {
			vocab[entry.ID] = entry
		}
		return vocab, nil
	}
	types, err := loadVocab("types.json")
	if err != nil {
		return err
	}
	flags, err := loadVocab("flags.json")
	if err != nil {
		return err
	}
	muscles, err := loadVocab("muscles.json")
	if err != nil {
		return err
	}
	validTypes := make(map[string]bool, len(types))
	for _, t := range types {
		validTypes[t.ID] = true
	}
	validFlags := make(map[string]bool, len(flags))
	for _, f := range flags {
		validFlags[f.ID] = true
	}
	validMuscles := make(map[string]bool, len(muscles))
	for _, m := range muscles {
		validMuscles[m.ID] = true
	}
	validPatterns := make(map[string]bool, len(model.MovementPatternLabels))
	for _, p := range model.MovementPatternLabels {
		validPatterns[p] = true
	}
	validMechanics := make(map[string]bool, len(model.Mechanics))
	for _, m := range model.Mechanics {
		validMechanics[m] = true
	}
	validForces := make(map[string]bool, len(model.Forces))
	for _, f := range model.Forces {
		validForces[f] = true
	}

	// first pass: insert all rows, collect texts for embedding
	var entries []exerciseEmbeddingText
	var texts []string

	for _, bundle := range bundles {
		row := bundle.Exercise
		if !validTypes[row.Type] {
			return fmt.Errorf("exercise %s carries unknown or missing type %q", row.ID, row.Type)
		}
		for _, flag := range row.Flags {
			if !validFlags[flag] {
				return fmt.Errorf("exercise %s carries unknown flag %q", row.ID, flag)
			}
		}
		// Cycle 020: the catalog fields fail the bootstrap when
		// missing or out of vocabulary, so the catalog cannot
		// regress silently. MovementPattern is a list of MoveKit's
		// 14 labels; mechanic and force are single values; the
		// muscle split uses the 7 groups and never overlaps.
		if len(row.MovementPattern) == 0 {
			return fmt.Errorf("exercise %s carries no movementPattern", row.ID)
		}
		for _, pattern := range row.MovementPattern {
			if !validPatterns[pattern] {
				return fmt.Errorf("exercise %s carries unknown movement pattern %q", row.ID, pattern)
			}
		}
		if !validMechanics[row.Mechanic] {
			return fmt.Errorf("exercise %s carries unknown or missing mechanic %q", row.ID, row.Mechanic)
		}
		if !validForces[row.Force] {
			return fmt.Errorf("exercise %s carries unknown or missing force %q", row.ID, row.Force)
		}
		if err := validateDifficulty(row); err != nil {
			return err
		}
		if len(row.PrimaryMuscles) == 0 {
			return fmt.Errorf("exercise %s carries no primaryMuscles", row.ID)
		}
		primary := make(map[string]bool, len(row.PrimaryMuscles))
		for _, muscle := range row.PrimaryMuscles {
			if !validMuscles[muscle] {
				return fmt.Errorf("exercise %s carries unknown primary muscle %q", row.ID, muscle)
			}
			primary[muscle] = true
		}
		for _, muscle := range row.SecondaryMuscles {
			if !validMuscles[muscle] {
				return fmt.Errorf("exercise %s carries unknown secondary muscle %q", row.ID, muscle)
			}
			if primary[muscle] {
				return fmt.Errorf("exercise %s lists muscle %q as both primary and secondary", row.ID, muscle)
			}
		}
		row.Aliases = derivedAliases(bundle)
		// Loadable derives from the equipment traits; validation
		// already proved every reference is in vocabulary.
		row.Loadable = false
		for _, equipment := range row.Equipment {
			if equipmentVocabulary[equipment].Loadable {
				row.Loadable = true
			}
		}
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}

		var equipmentList []model.Equipment
		if len(row.Equipment) > 0 {
			if err := gormDB.Where("id IN ?", []string(row.Equipment)).Find(&equipmentList).Error; err != nil {
				return err
			}
		}
		if err := gormDB.Model(&row).Association("EquipmentList").Replace(&equipmentList); err != nil {
			return err
		}

		// translations are image-owned and bootstrap is the only
		// writer: replace the exercise rows with the overlays
		// present, so a removed overlay leaves no stale row.
		if err := gormDB.Where("exercise_id = ?", row.ID).
			Delete(&model.ExerciseTranslation{}).Error; err != nil {
			return err
		}
		for _, lang := range model.OverlayLanguages {
			overlay, ok := bundle.Overlays[lang]
			if !ok || (overlay.Name == "" && len(overlay.Instructions) == 0) {
				continue
			}
			translation := model.ExerciseTranslation{
				ExerciseID:   row.ID,
				Lang:         lang,
				Name:         overlay.Name,
				Instructions: overlay.Instructions,
			}
			if err := gormDB.Create(&translation).Error; err != nil {
				return err
			}
		}

		for _, entry := range exerciseEmbeddingTexts(bundle) {
			entries = append(entries, entry)
			texts = append(texts, entry.text)
		}
	}

	// batch embed all texts
	vectors, err := embedding.GenVectors(texts)
	if err != nil {
		return err
	}

	// second pass: replace the embedding rows, one per
	// exercise-language present
	deleted := make(map[string]bool)
	for i, entry := range entries {
		if !deleted[entry.exerciseID] {
			deleted[entry.exerciseID] = true
			if err := gormDB.Where("exercise_id = ?", entry.exerciseID).
				Delete(&model.ExerciseEmbedding{}).Error; err != nil {
				return err
			}
		}
		if err := gormDB.Create(&model.ExerciseEmbedding{
			ExerciseID: entry.exerciseID,
			Lang:       entry.lang,
			Text:       entry.text,
			Embedding:  pgvector.NewVector(vectors[i]),
		}).Error; err != nil {
			return err
		}
	}

	return nil
}

// exerciseAnimation is one generated exercise animation, keyed by
// the catalog exercise it illustrates. The payload is the minified
// animation document the image build generates from the recipes in
// knowledge/features/animations, so the catalog and its animations
// are baked into the same image and versioned together.
type exerciseAnimation struct {
	ExerciseID string `gorm:"primaryKey"`
	Animation  string `gorm:"type:text;not null"`
}

// bootstrapAnimations injects the generated animations held in the
// animations directory, one JSON document per catalog exercise,
// named after the exercise identifier. The directory is a build
// artifact: when it is absent the catalog ships without animations
// and the step is skipped. A document that does not parse fails
// the bootstrap instead of shipping a broken animation.
func bootstrapAnimations(gormDB *gorm.DB) error {
	entries, err := os.ReadDir("animations")
	if err != nil {
		if os.IsNotExist(err) {
			log.Print("animations directory not found, skipping animations")
			return nil
		}
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		bytes, err := os.ReadFile(filepath.Join("animations", entry.Name()))
		if err != nil {
			return err
		}
		if !json.Valid(bytes) {
			return fmt.Errorf("animations/%s is not valid JSON", entry.Name())
		}
		row := exerciseAnimation{
			ExerciseID: strings.TrimSuffix(entry.Name(), ".json"),
			Animation:  string(bytes),
		}
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}
	}

	return nil
}

// exerciseModel is one renderable model, keyed by its identifier.
// The bytes are the GLB file itself, so the model travels with the
// same image versioning as the animations it poses. The licence
// text lives in the repository next to the GLB; the row records
// the licence name, not the text.
type exerciseModel struct {
	ModelID     string `gorm:"primaryKey;column:model_id"`
	DisplayName string `gorm:"column:display_name;not null"`
	Model       []byte `gorm:"column:model;type:bytea;not null"`
	Licence     string `gorm:"column:licence;not null"`
	Source      string `gorm:"column:source;not null"`
	MD5         string `gorm:"column:md5;not null"`
}

// modelManifestEntry is one entry of features/models/manifest.json.
type modelManifestEntry struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Licence     string `json:"licence"`
	Source      string `json:"source"`
	File        string `json:"file"`
	LicenceFile string `json:"licenceFile"`
}

// modelManifest is the models catalog: one entry per GLB file.
type modelManifest struct {
	Models []modelManifestEntry `json:"models"`
}

// requiredJoints is the vrmc-core-22 compatible joint set every
// model must carry, in Quaternius node names. A model missing one
// cannot be posed by the animation documents and fails bootstrap.
var requiredJoints = []string{
	"pelvis", "spine_01", "spine_02", "spine_03", "neck_01", "Head",
	"clavicle_l", "clavicle_r", "upperarm_l", "upperarm_r",
	"lowerarm_l", "lowerarm_r", "hand_l", "hand_r",
	"thigh_l", "thigh_r", "calf_l", "calf_r",
	"foot_l", "foot_r", "ball_l", "ball_r",
}

// glbNodeNames reads the node names out of a GLB file's JSON chunk.
// Only the skeleton is ever read: bootstrap never touches the mesh.
func glbNodeNames(data []byte) ([]string, error) {
	if len(data) < 20 || string(data[0:4]) != "glTF" {
		return nil, fmt.Errorf("not a GLB file")
	}
	chunkLen := binary.LittleEndian.Uint32(data[12:16])
	chunkType := binary.LittleEndian.Uint32(data[16:20])
	if chunkType != 0x4E4F534A {
		return nil, fmt.Errorf("GLB JSON chunk not first")
	}
	if uint64(20)+uint64(chunkLen) > uint64(len(data)) {
		return nil, fmt.Errorf("GLB JSON chunk overruns file")
	}
	var doc struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(data[20:20+chunkLen], &doc); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(doc.Nodes))
	for _, node := range doc.Nodes {
		names = append(names, node.Name)
	}
	return names, nil
}

// bootstrapModels injects the models listed in the manifest, one
// row per GLB file. A missing manifest skips the step, mirroring
// the animations step; a listed file that cannot be read, a GLB
// without a required joint, or a missing licence file fails the
// bootstrap instead of shipping an unposable model.
func bootstrapModels(gormDB *gorm.DB) error {
	dir := filepath.Join("features", "models")
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		if os.IsNotExist(err) {
			log.Print("models manifest not found, skipping models")
			return nil
		}
		return err
	}
	var manifest modelManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return err
	}
	for _, entry := range manifest.Models {
		if entry.ID == "" || entry.File == "" {
			return fmt.Errorf("models manifest entry missing id or file")
		}
		if entry.LicenceFile != "" {
			if _, err := os.Stat(filepath.Join(dir, entry.LicenceFile)); err != nil {
				return fmt.Errorf("model %s licence file %s not found: %w", entry.ID, entry.LicenceFile, err)
			}
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.File))
		if err != nil {
			return err
		}
		names, err := glbNodeNames(data)
		if err != nil {
			return fmt.Errorf("model %s: %w", entry.ID, err)
		}
		present := make(map[string]bool, len(names))
		for _, name := range names {
			present[name] = true
		}
		for _, joint := range requiredJoints {
			if !present[joint] {
				return fmt.Errorf("model %s missing required joint %s", entry.ID, joint)
			}
		}
		row := exerciseModel{
			ModelID:     entry.ID,
			DisplayName: entry.DisplayName,
			Model:       data,
			Licence:     entry.Licence,
			Source:      entry.Source,
			MD5:         fmt.Sprintf("%x", md5.Sum(data)),
		}
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

// exerciseStill is one WebP still blob, keyed by the catalog file
// stem: <exercise-id>-female or <exercise-id>-male. The bytes are
// the catalog WebP file; the hash is its SHA-256, so a
// re-injection that changes the bytes is visible in the row. The
// exercise id is the reference: the backend loads both variants
// from it, no separate reference table or column.
type exerciseStill struct {
	BlobID string `gorm:"primaryKey;column:blob_id"`
	Bytes  []byte `gorm:"column:bytes;type:bytea;not null"`
	Hash   string `gorm:"column:hash;type:text;not null"`
}

func (exerciseStill) TableName() string { return "exercise_stills" }

// webpDimensions checks the RIFF/WEBP magic and reads the canvas
// dimensions from the first chunk header: VP8X (extended), VP8
// (lossy) or VP8L (lossless). It fails on a short file, wrong
// magic, a truncated chunk, an unknown chunk, or dimensions that
// do not decode.
func webpDimensions(data []byte) (int, int, error) {
	if len(data) < 20 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, fmt.Errorf("not a WebP file: bad RIFF/WEBP magic")
	}
	if riffSize := int(binary.LittleEndian.Uint32(data[4:8])) + 8; riffSize > len(data) {
		return 0, 0, fmt.Errorf("not a WebP file: truncated RIFF chunk")
	}
	switch chunk := string(data[12:16]); chunk {
	case "VP8X":
		if len(data) < 30 {
			return 0, 0, fmt.Errorf("not a WebP file: truncated VP8X header")
		}
		width := int(data[24]) | int(data[25])<<8 | int(data[26])<<16
		height := int(data[27]) | int(data[28])<<8 | int(data[29])<<16
		return width + 1, height + 1, nil
	case "VP8 ":
		if len(data) < 30 || data[23] != 0x9d || data[24] != 0x01 || data[25] != 0x2a {
			return 0, 0, fmt.Errorf("not a WebP file: bad VP8 frame header")
		}
		width := int(binary.LittleEndian.Uint16(data[26:28])) & 0x3fff
		height := int(binary.LittleEndian.Uint16(data[28:30])) & 0x3fff
		if width == 0 || height == 0 {
			return 0, 0, fmt.Errorf("not a WebP file: zero VP8 dimensions")
		}
		return width, height, nil
	case "VP8L":
		if len(data) < 25 || data[20] != 0x2f {
			return 0, 0, fmt.Errorf("not a WebP file: bad VP8L header")
		}
		packed := binary.LittleEndian.Uint32(data[21:25])
		width := int(packed&0x3fff) + 1
		height := int((packed>>14)&0x3fff) + 1
		return width, height, nil
	default:
		return 0, 0, fmt.Errorf("not a WebP file: unknown chunk %q", chunk)
	}
}

// bootstrapStills injects the catalog stills held in each
// exercise folder, at still/female.webp and still/male.webp
// (cycle 027 co-location). The blob ID stays
// <exercise-id>-female / <exercise-id>-male, so backend and app
// are unchanged. A missing exercises directory skips the step,
// mirroring the animations step; an exercise without a still
// directory simply has no blobs. A WebP that is not a catalog
// variant, or that does not decode, fails the bootstrap instead
// of shipping a broken thumbnail.
func bootstrapStills(gormDB *gorm.DB) error {
	dir := filepath.Join("features", "exercises")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			log.Print("exercises directory not found, skipping stills")
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || nonExerciseDirs[entry.Name()] {
			continue
		}
		stillDir := filepath.Join(dir, entry.Name(), "still")
		stills, err := os.ReadDir(stillDir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		for _, still := range stills {
			if still.IsDir() || filepath.Ext(still.Name()) != ".webp" {
				continue
			}
			variant := strings.TrimSuffix(still.Name(), ".webp")
			if variant != "female" && variant != "male" {
				return fmt.Errorf("exercise %s still/%s is not female.webp or male.webp",
					entry.Name(), still.Name())
			}
			bytes, err := os.ReadFile(filepath.Join(stillDir, still.Name()))
			if err != nil {
				return err
			}
			if _, _, err := webpDimensions(bytes); err != nil {
				return fmt.Errorf("exercise %s still/%s: %w", entry.Name(), still.Name(), err)
			}
			blob := exerciseStill{
				BlobID: entry.Name() + "-" + variant,
				Bytes:  bytes,
				Hash:   fmt.Sprintf("%x", sha256.Sum256(bytes)),
			}
			if err := gormDB.Save(&blob).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func bootstrapEquipment(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "equipment.json"))
	if err != nil {
		return err
	}

	var rows []model.Equipment
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	// first pass: insert all rows, collect alias texts
	type embeddingEntry struct {
		equipmentID string
		text        string
	}
	var entries []embeddingEntry
	var texts []string

	for _, row := range rows {
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}

		gormDB.Where("equipment_id = ?", row.ID).Delete(&model.EquipmentEmbedding{})

		// The structured ten-language names are embedding forms
		// beside the id and aliases (cycle 029), so a machine
		// mention in any language correlates to its entry.
		aliases := []string{row.ID}
		for _, lang := range model.CatalogLanguages() {
			if name := row.Names[lang]; name != "" {
				aliases = append(aliases, name)
			}
		}
		aliases = append(aliases, row.Aliases...)
		seen := make(map[string]bool, len(aliases))
		unique := aliases[:0]
		for _, alias := range aliases {
			key := strings.ToLower(strings.TrimSpace(alias))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			unique = append(unique, alias)
		}
		aliases = unique

		for _, alias := range aliases {
			entries = append(entries, embeddingEntry{equipmentID: row.ID, text: alias})
			texts = append(texts, alias)
		}
	}

	// batch embed all texts
	vectors, err := embedding.GenVectors(texts)
	if err != nil {
		return err
	}

	// second pass: insert embeddings
	for i, entry := range entries {
		if err := gormDB.Create(&model.EquipmentEmbedding{
			EquipmentID: entry.equipmentID,
			Text:        entry.text,
			Embedding:   pgvector.NewVector(vectors[i]),
		}).Error; err != nil {
			return err
		}
	}

	return nil
}

func bootstrapGoals(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "goals.json"))
	if err != nil {
		return err
	}

	var rows []model.Goal
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	// first pass: insert all rows, collect texts
	type embeddingEntry struct {
		goalID string
		text   string
	}
	var entries []embeddingEntry
	var texts []string

	for _, row := range rows {
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}

		gormDB.Where("goal_id = ?", row.ID).Delete(&model.GoalEmbedding{})

		if row.Description != "" {
			entries = append(entries, embeddingEntry{goalID: row.ID, text: row.Description})
			texts = append(texts, row.Description)
		}

		aliases := row.Aliases
		if len(aliases) == 0 {
			aliases = []string{row.ID}
		}

		for _, alias := range aliases {
			entries = append(entries, embeddingEntry{goalID: row.ID, text: alias})
			texts = append(texts, alias)
		}
	}

	// batch embed all texts
	vectors, err := embedding.GenVectors(texts)
	if err != nil {
		return err
	}

	// second pass: insert embeddings
	for i, entry := range entries {
		if err := gormDB.Create(&model.GoalEmbedding{
			GoalID:    entry.goalID,
			Text:      entry.text,
			Embedding: pgvector.NewVector(vectors[i]),
		}).Error; err != nil {
			return err
		}
	}

	return nil
}

func bootstrapModifiers(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "modifiers.json"))
	if err != nil {
		return err
	}

	var rows []model.Modifier
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	// first pass: insert all rows, collect alias texts
	type embeddingEntry struct {
		modifierID string
		text       string
	}
	var entries []embeddingEntry
	var texts []string

	for _, row := range rows {
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}

		gormDB.Where("modifier_id = ?", row.ID).Delete(&model.ModifierEmbedding{})

		aliases := row.Aliases
		if len(aliases) == 0 {
			aliases = []string{row.ID}
		}

		for _, alias := range aliases {
			entries = append(entries, embeddingEntry{modifierID: row.ID, text: alias})
			texts = append(texts, alias)
		}
	}

	// batch embed all texts
	vectors, err := embedding.GenVectors(texts)
	if err != nil {
		return err
	}

	// second pass: insert embeddings
	for i, entry := range entries {
		if err := gormDB.Create(&model.ModifierEmbedding{
			ModifierID: entry.modifierID,
			Text:       entry.text,
			Embedding:  pgvector.NewVector(vectors[i]),
		}).Error; err != nil {
			return err
		}
	}

	return nil
}

func boostrapFacts(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "facts.json"))
	if err != nil {
		return err
	}

	var rows []model.Fact
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	// first pass: insert all rows, collect texts
	type embeddingEntry struct {
		factID uuid.UUID
		text   string
	}
	var entries []embeddingEntry
	var texts []string

	for i := range rows {
		row := &rows[i]
		// upsert by stable slug: the shipped JSON is canonical
		// for the pre-bootstrapped image database; removed facts
		// are never deleted here (no live purge, Q-011).
		var existing model.Fact
		err := gormDB.Where("slug = ?", row.Slug).First(&existing).Error
		switch {
		case err == nil:
			row.ID = existing.ID
			if err := gormDB.Save(row).Error; err != nil {
				return err
			}
		case err == gorm.ErrRecordNotFound:
			if err := gormDB.Create(row).Error; err != nil {
				return err
			}
		default:
			return err
		}

		text := rag.GenFact(*row)
		entries = append(entries, embeddingEntry{factID: row.ID, text: text})
		texts = append(texts, text)
	}

	// batch embed all texts
	vectors, err := embedding.GenVectors(texts)
	if err != nil {
		return err
	}

	// second pass: insert embeddings
	for i, entry := range entries {
		gormDB.Where("fact_id = ?", entry.factID).Delete(&model.FactEmbedding{})
		if err := gormDB.Create(&model.FactEmbedding{
			FactID:    entry.factID,
			Text:      entry.text,
			Embedding: pgvector.NewVector(vectors[i]),
		}).Error; err != nil {
			return err
		}
	}

	return nil
}

// methodologyJSON mirrors the JSON structure for unmarshaling work constraints directly.
type methodologyJSON struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Aliases          []string               `json:"aliases"`
	Description      string                 `json:"description"`
	DurationBased    bool                   `json:"duration_based"`
	ExercisesPerHour model.ExerciseDensity  `json:"exercises_per_hour"`
	Work             model.MethodologyWork  `json:"work"`
	Context          model.KnowledgeContext `json:"context"`
}

func bootstrapMethodologies(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "methodologies.json"))
	if err != nil {
		return err
	}

	var rows []methodologyJSON
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	for _, row := range rows {
		methodology := model.Methodology{
			ID:            row.ID,
			Name:          row.Name,
			Aliases:       row.Aliases,
			Description:   row.Description,
			DurationBased: row.DurationBased,
		}
		if err := methodology.SetWork(row.Work); err != nil {
			return err
		}
		if err := methodology.SetExercisesPerHour(row.ExercisesPerHour); err != nil {
			return err
		}
		if err := methodology.SetContext(row.Context); err != nil {
			return err
		}
		if err := gormDB.Save(&methodology).Error; err != nil {
			return err
		}
	}

	return nil
}

func bootstrapExerciseTypes(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "types.json"))
	if err != nil {
		return err
	}

	var rows []model.ExerciseType
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	for _, row := range rows {
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}
	}

	return nil
}

func bootstrapExerciseFlags(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "flags.json"))
	if err != nil {
		return err
	}

	var rows []model.ExerciseFlag
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	for _, row := range rows {
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}
	}

	return nil
}

// loadLoadClasses reads and validates the declared load
// classes (cycle 037): unique canonical IDs, every row valid
// against the model rules. A failure fails the image build,
// never production.
func loadLoadClasses() ([]model.LoadClass, error) {
	bytes, err := os.ReadFile(filepath.Join("features", "load_classes.json"))
	if err != nil {
		return nil, err
	}

	var rows []model.LoadClass
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("load_classes.json declares no classes")
	}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if err := row.Validate(); err != nil {
			return nil, err
		}
		if seen[row.ID] {
			return nil, fmt.Errorf("duplicate load class %s", row.ID)
		}
		seen[row.ID] = true
	}
	return rows, nil
}

// bootstrapLoadClasses seeds the declared load classes as
// canonical rows, replacing the previous set so a removed
// class leaves no residue in a reused database.
func bootstrapLoadClasses(gormDB *gorm.DB) error {
	rows, err := loadLoadClasses()
	if err != nil {
		return err
	}
	if err := gormDB.Where("1 = 1").Delete(&model.LoadClass{}).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func bootstrapMuscles(gormDB *gorm.DB) error {
	bytes, err := os.ReadFile(filepath.Join("features", "muscles.json"))
	if err != nil {
		return err
	}

	var rows []model.Muscle
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return err
	}

	for _, row := range rows {
		if err := gormDB.Save(&row).Error; err != nil {
			return err
		}
	}

	return nil
}

// createVectorIndexes creates HNSW indexes on embedding columns for efficient similarity search.
// Uses vector_cosine_ops since retrieval.go uses cosine distance (<=>).
func createVectorIndexes(gormDB *gorm.DB) error {
	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_exercise_embedding_hnsw ON exercise_embeddings USING hnsw (embedding vector_cosine_ops)",
		"CREATE INDEX IF NOT EXISTS idx_fact_embedding_hnsw ON fact_embeddings USING hnsw (embedding vector_cosine_ops)",
		"CREATE INDEX IF NOT EXISTS idx_goal_embedding_hnsw ON goal_embeddings USING hnsw (embedding vector_cosine_ops)",
		"CREATE INDEX IF NOT EXISTS idx_equipment_embedding_hnsw ON equipment_embeddings USING hnsw (embedding vector_cosine_ops)",
		"CREATE INDEX IF NOT EXISTS idx_modifier_embedding_hnsw ON modifier_embeddings USING hnsw (embedding vector_cosine_ops)",
		"CREATE INDEX IF NOT EXISTS idx_alias_embedding_hnsw ON alias_embeddings USING hnsw (embedding vector_cosine_ops)",
	}

	for _, idx := range indexes {
		if err := gormDB.Exec(idx).Error; err != nil {
			return err
		}
	}

	return nil
}

// nutritionAdviceTerms are supplement and nutrition advice markers
// that must not appear in the mapped core in any area (Q-004).
var nutritionAdviceTerms = []string{
	"creatine", "caffeine", "whey", "supplementation", "supplements", "beta-alanine",
	"citrulline", "collagen peptide", "protein intake",
	"grams of protein", "hydration strategy", "sodium intake",
	"vitamin d", "omega-3", "nitrate supplementation",
}

// validateKnowledgeFiles checks the mapped core and the authored
// context before any row ships (cycle 024): fact shape and
// vocabularies, unique slugs and claims, no nutrition or
// supplement advice, context word caps, evidence fact IDs that
// resolve, and pairs_with naming an element or a movement
// relation. A failure fails the image build, never production.
func validateKnowledgeFiles() error {
	factsRaw, err := os.ReadFile(filepath.Join("features", "facts.json"))
	if err != nil {
		return err
	}
	var facts []model.Fact
	if err := json.Unmarshal(factsRaw, &facts); err != nil {
		return err
	}
	if len(facts) < 100 || len(facts) > 180 {
		return fmt.Errorf("mapped fact core has %d facts, want about 120-160", len(facts))
	}
	factIDs := make(map[string]bool, len(facts))
	claims := make(map[string]string, len(facts))
	pinnedByNode := make(map[string]int)
	for _, fact := range facts {
		if err := fact.Validate(); err != nil {
			return err
		}
		if factIDs[fact.Slug] {
			return fmt.Errorf("duplicate fact id %s", fact.Slug)
		}
		factIDs[fact.Slug] = true
		normalized := strings.ToLower(strings.Join(strings.Fields(fact.Content), " "))
		if other, dup := claims[normalized]; dup {
			return fmt.Errorf("facts %s and %s carry the same claim", other, fact.Slug)
		}
		claims[normalized] = fact.Slug
		if fact.Pinned {
			pinnedByNode[fact.PrimaryNode]++
		}
		haystack := strings.ToLower(fact.Content + " " + strings.Join(fact.Tags, " "))
		for _, term := range nutritionAdviceTerms {
			if strings.Contains(haystack, term) {
				return fmt.Errorf("fact %s carries nutrition or supplement advice (%s)", fact.Slug, term)
			}
		}
	}

	for node, pinned := range pinnedByNode {
		cap := pipeline.NodeFactCaps[pipeline.GenerationStep(node)]
		if pinned >= cap {
			return fmt.Errorf("node %s pins %d facts at cap %d, leaving no semantic slot", node, pinned, cap)
		}
	}

	type vocabFile struct {
		name     string
		kind     string
		maxWords int
	}
	files := []vocabFile{
		{"methodologies.json", "methodology", model.ContextMethodologyMaxWords},
		{"goals.json", "goal", model.ContextGoalMaxWords},
		{"types.json", "type", model.ContextSmallMaxWords},
		{"flags.json", "flag", model.ContextSmallMaxWords},
		{"muscles.json", "muscle", model.ContextSmallMaxWords},
	}
	elementIDs := make(map[string]bool)
	type pendingContext struct {
		kind string
		id   string
		ctx  model.KnowledgeContext
	}
	var pending []pendingContext
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join("features", file.name))
		if err != nil {
			return err
		}
		var rows []struct {
			ID      string                 `json:"id"`
			Context model.KnowledgeContext `json:"context"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			elementIDs[row.ID] = true
			if row.Context.IsEmpty() {
				return fmt.Errorf("%s %s carries no context", file.kind, row.ID)
			}
			if err := row.Context.Validate(file.maxWords); err != nil {
				return fmt.Errorf("%s %s: %w", file.kind, row.ID, err)
			}
			pending = append(pending, pendingContext{file.kind, row.ID, row.Context})
		}
	}
	if len(pending) != 38 {
		return fmt.Errorf("authored context covers %d elements, want 38", len(pending))
	}
	for _, item := range pending {
		for _, evidence := range item.ctx.Evidence {
			if evidence.FactID != "" && !factIDs[evidence.FactID] {
				return fmt.Errorf("%s %s evidence fact_id %s does not resolve",
					item.kind, item.id, evidence.FactID)
			}
		}
		for _, pair := range item.ctx.PairsWith {
			if elementIDs[pair] || len(strings.Fields(pair)) >= 2 {
				continue
			}
			return fmt.Errorf("%s %s pairs_with %q is neither an element nor a movement relation",
				item.kind, item.id, pair)
		}
	}
	return nil
}

// aliasArea is one knowledge vocabulary whose alias rows feed
// mention correlation: the file its rows live in and the forms
// each row contributes (its name or ID plus its aliases).
type aliasArea struct {
	area string
	file string
}

var aliasAreas = []aliasArea{
	{"equipment", "equipment.json"},
	{"muscle", "muscles.json"},
	{"methodology", "methodologies.json"},
	{"pattern", "patterns.json"},
}

// aliasRows reads one area file into entity ID to surface forms.
func aliasRows(area aliasArea) (map[string][]string, error) {
	bytes, err := os.ReadFile(filepath.Join("features", area.file))
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID      string            `json:"id"`
		Name    string            `json:"name"`
		Names   map[string]string `json:"names"`
		Aliases []string          `json:"aliases"`
	}
	if err := json.Unmarshal(bytes, &rows); err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(rows))
	for _, row := range rows {
		forms := []string{row.ID}
		if row.Name != "" {
			forms = append(forms, row.Name)
		}
		for _, lang := range model.CatalogLanguages() {
			if name := row.Names[lang]; name != "" {
				forms = append(forms, name)
			}
		}
		forms = append(forms, row.Aliases...)
		seen := make(map[string]bool, len(forms))
		unique := forms[:0]
		for _, form := range forms {
			form = strings.TrimSpace(form)
			key := strings.ToLower(form)
			if form == "" || seen[key] {
				continue
			}
			seen[key] = true
			unique = append(unique, form)
		}
		out[row.ID] = unique
	}
	return out, nil
}

// bootstrapAliasEmbeddings embeds every alias row of every
// vocabulary area into the generic alias table mention correlation
// queries. The shipped JSON is canonical: the table is rebuilt
// whole, like the other embedding tables of the pre-bootstrapped
// image database.
func bootstrapAliasEmbeddings(gormDB *gorm.DB) error {
	type entry struct {
		area, entityID, text string
	}
	var entries []entry
	var texts []string
	for _, area := range aliasAreas {
		rows, err := aliasRows(area)
		if err != nil {
			return err
		}
		for entityID, forms := range rows {
			for _, form := range forms {
				entries = append(entries, entry{area.area, entityID, form})
				texts = append(texts, form)
			}
		}
	}
	vectors, err := embedding.GenVectors(texts)
	if err != nil {
		return err
	}
	if err := gormDB.Where("1 = 1").Delete(&model.AliasEmbedding{}).Error; err != nil {
		return err
	}
	rows := make([]model.AliasEmbedding, len(entries))
	for i, e := range entries {
		rows[i] = model.AliasEmbedding{
			Area: e.area, EntityID: e.entityID, Text: e.text,
			Embedding: pgvector.NewVector(vectors[i]),
		}
	}
	return gormDB.CreateInBatches(rows, 500).Error
}

// validateAliasCoverage guards the ten-language alias coverage of
// the small vocabularies: every equipment, muscle, methodology and
// pattern row carries at least ten alias forms, including forms in
// the CJK scripts, so correlation never silently loses a language
// the catalog claims to carry.
func validateAliasCoverage() error {
	for _, area := range aliasAreas {
		if area.area == "exercise" {
			continue
		}
		rows, err := aliasRows(area)
		if err != nil {
			return err
		}
		for entityID, forms := range rows {
			// forms include the entity ID, the English form
			if len(forms) < 10 {
				return fmt.Errorf("%s %s carries %d alias forms, want ten-language coverage", area.area, entityID, len(forms))
			}
			scripts := map[string]bool{}
			for _, form := range forms {
				for _, r := range form {
					switch {
					case r >= 0x4E00 && r <= 0x9FFF:
						// kanji and hanzi share the CJK block: one
						// form can serve both languages
						scripts["zh"] = true
						scripts["ja"] = true
					case r >= 0x3040 && r <= 0x30FF:
						scripts["ja"] = true
					case r >= 0xAC00 && r <= 0xD7AF:
						scripts["ko"] = true
					case r >= 0x0400 && r <= 0x04FF:
						scripts["ru"] = true
					}
				}
			}
			for _, script := range []string{"zh", "ja", "ko", "ru"} {
				if !scripts[script] {
					return fmt.Errorf("%s %s carries no %s alias form", area.area, entityID, script)
				}
			}
		}
	}
	return nil
}
