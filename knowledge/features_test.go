package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/streambinder/vigor/dm/prompt"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/util"
)

// featureEntry is the identifier-bearing shape shared by the knowledge
// feature catalogs. Files whose entries carry no id (facts) are skipped.
type featureEntry struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases"`
	Patterns []string `json:"patterns"`
}

func loadFeatureEntries(t *testing.T, path string) []featureEntry {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var entries []featureEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	return entries
}

// loadCatalogBundles reads the per-exercise folder catalog
// through the production loader, so the feature guards below run
// on exactly what the bootstrap ships, overlays included.
func loadCatalogBundles(t *testing.T) []exerciseBundle {
	t.Helper()
	bundles, err := loadExerciseCatalog(filepath.Join("features", "exercises"))
	if err != nil {
		t.Fatalf("load exercise catalog: %v", err)
	}
	return bundles
}

// loadCatalogExercises is the canonical records of the folder
// catalog, in folder order.
func loadCatalogExercises(t *testing.T) []model.Exercise {
	t.Helper()
	bundles := loadCatalogBundles(t)
	exercises := make([]model.Exercise, 0, len(bundles))
	for _, bundle := range bundles {
		exercises = append(exercises, bundle.Exercise)
	}
	return exercises
}

// TestFeatureIdentifiersUnique guards the contract that semantic matching
// relies on: within every feature catalog, ids are unique and every alias
// identifies exactly one entry, the same way ids do. An alias may repeat
// its own entry's id or name, but never another entry's.
func TestFeatureIdentifiersUnique(t *testing.T) {
	files, err := filepath.Glob("features/*.json")
	if err != nil {
		t.Fatalf("glob features: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no feature files found")
	}
	for _, file := range files {
		if filepath.Base(file) == "exercises-provenance.json" {
			continue // audit trail keyed by exercise id, not a feature catalog
		}
		entries := loadFeatureEntries(t, file)
		applicable := false
		for _, entry := range entries {
			if entry.ID != "" {
				applicable = true
				break
			}
		}
		if !applicable {
			continue
		}
		t.Run(filepath.Base(file), func(t *testing.T) {
			ids := make(map[string]string, len(entries))
			identifiers := make(map[string]string, len(entries))
			for _, entry := range entries {
				if entry.ID == "" {
					t.Errorf("entry without id in %s", file)
					continue
				}
				if previous, dup := ids[entry.ID]; dup {
					t.Errorf("id %q repeated in %s (entries %q and %q)", entry.ID, file, previous, entry.Name)
				}
				ids[entry.ID] = entry.Name
				identifiers[util.NormalizeIDText(entry.ID)] = entry.ID
				if name := util.NormalizeIDText(entry.Name); name != "" {
					identifiers[name] = entry.ID
				}
			}
			owners := make(map[string]string)
			for _, entry := range entries {
				seen := make(map[string]struct{}, len(entry.Aliases))
				for _, alias := range entry.Aliases {
					normalized := util.NormalizeIDText(alias)
					if normalized == "" {
						t.Errorf("entry %s in %s carries an empty alias %q", entry.ID, file, alias)
						continue
					}
					if _, dup := seen[normalized]; dup {
						t.Errorf("entry %s in %s repeats alias %q", entry.ID, file, alias)
					}
					seen[normalized] = struct{}{}
					if owner, taken := identifiers[normalized]; taken && owner != entry.ID {
						t.Errorf("alias %q of entry %s in %s shadows identifier of entry %s", alias, entry.ID, file, owner)
					}
					if owner, taken := owners[normalized]; taken && owner != entry.ID {
						t.Errorf("alias %q in %s is shared by entries %s and %s", alias, file, owner, entry.ID)
					}
					owners[normalized] = entry.ID
				}
			}
		})
	}
}

// constraintRule is one entry of features/constraints.json: a
// contraindicated pattern slug, the phrase the constraint node
// reports for it, the declared family scope, and the minimum
// number of catalog exercises that carry the tag (cycle 048).
type constraintRule struct {
	ID        string `json:"id"`
	Phrase    string `json:"phrase"`
	Scope     string `json:"scope"`
	MinTagged int    `json:"min_tagged"`
}

// TestExercisePatternVocabulary guards the pattern tags the contraindication
// matcher relies on: a tag outside the canonical pattern vocabulary never
// matches a constraint and silently disables the safety net for that
// exercise. A declared family with no tagged exercise disables it for the
// whole family, so the declaration in features/constraints.json must cover
// the canonical vocabulary exactly and every family must stay tagged.
func TestExercisePatternVocabulary(t *testing.T) {
	canonical := map[string]string{}
	for _, line := range strings.Split(prompt.ConstraintContraindicatedVocabulary(), "\n") {
		parts := strings.Split(line, " | ")
		if len(parts) != 3 {
			t.Fatalf("malformed constraint vocabulary line %q", line)
		}
		canonical[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
	}
	raw, err := os.ReadFile(filepath.Join("features", "constraints.json"))
	if err != nil {
		t.Fatalf("read constraint rules: %v", err)
	}
	var rules []constraintRule
	if err := json.Unmarshal(raw, &rules); err != nil {
		t.Fatalf("unmarshal constraint rules: %v", err)
	}
	declared := map[string]constraintRule{}
	for _, rule := range rules {
		if _, dup := declared[rule.ID]; dup {
			t.Errorf("constraint %s declared twice", rule.ID)
		}
		declared[rule.ID] = rule
		phrase, ok := canonical[rule.ID]
		if !ok {
			t.Errorf("constraint %s is not in the canonical vocabulary", rule.ID)
			continue
		}
		if rule.Phrase != phrase {
			t.Errorf("constraint %s phrase %q, want canonical %q", rule.ID, rule.Phrase, phrase)
		}
		if rule.Scope == "" {
			t.Errorf("constraint %s declares no scope", rule.ID)
		}
		if rule.MinTagged < 1 {
			t.Errorf("constraint %s min_tagged %d, want at least 1", rule.ID, rule.MinTagged)
		}
	}
	for slug := range canonical {
		if _, ok := declared[slug]; !ok {
			t.Errorf("canonical constraint %s is not declared in constraints.json", slug)
		}
	}
	entries := loadCatalogExercises(t)
	tagged := 0
	families := map[string]int{}
	for _, entry := range entries {
		for _, p := range entry.Patterns {
			if _, ok := declared[p]; !ok {
				t.Errorf("exercise %s carries undeclared pattern %q", entry.ID, p)
			}
			families[p]++
		}
		if len(entry.Patterns) > 0 {
			tagged++
		}
	}
	if tagged == 0 {
		t.Error("no exercise carries pattern tags, want the curated families tagged")
	}
	// Every declared family carries its tag in the data: exercise
	// names alone do not match most contraindicated phrases, so an
	// untagged family passes the deterministic filter and only the
	// judge can catch it, unreliably. A family below its declared
	// floor fails loud instead of shrinking in silence.
	for _, rule := range rules {
		if families[rule.ID] < rule.MinTagged {
			t.Errorf("constraint %s tagged on %d exercises, want at least %d",
				rule.ID, families[rule.ID], rule.MinTagged)
		}
	}
}

// TestPromptConstraintSchema guards the declared prompt
// constraint schema (cycle 052): the subset modes and cap
// kinds extraction may emit, each with its scope, and the
// precedence order. Code validates extraction against this
// vocabulary; a mode or kind dropped here would silently
// disable the constraint it names.
func TestPromptConstraintSchema(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("features", "prompt_constraints.json"))
	if err != nil {
		t.Fatalf("read prompt constraint schema: %v", err)
	}
	var entries []struct {
		ID         string   `json:"id"`
		Kind       string   `json:"kind"`
		Mode       string   `json:"mode"`
		CapKind    string   `json:"cap_kind"`
		Unit       string   `json:"unit"`
		Scope      string   `json:"scope"`
		Precedence []string `json:"precedence"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("unmarshal prompt constraint schema: %v", err)
	}
	modes := make(map[string]bool)
	kinds := make(map[string]bool)
	var precedence []string
	for _, entry := range entries {
		switch entry.Kind {
		case "subset_mode":
			if modes[entry.Mode] || entry.Scope == "" {
				t.Errorf("subset mode %q duplicated or scopeless", entry.Mode)
			}
			modes[entry.Mode] = true
		case "cap":
			if kinds[entry.CapKind] || entry.Unit == "" || entry.Scope == "" {
				t.Errorf("cap kind %q duplicated or incomplete", entry.CapKind)
			}
			kinds[entry.CapKind] = true
		case "precedence":
			precedence = entry.Precedence
		default:
			t.Errorf("entry %s has undeclared kind %q", entry.ID, entry.Kind)
		}
	}
	for _, want := range []string{"exclusive", "emphasis"} {
		if !modes[want] {
			t.Errorf("subset mode %s not declared", want)
		}
	}
	for _, want := range []string{"sets", "rounds", "reps", "exercises"} {
		if !kinds[want] {
			t.Errorf("cap kind %s not declared", want)
		}
	}
	wantPrecedence := []string{
		"contraindications", "explicit prompt", "gym prompt",
		"methodology", "capacity headroom",
	}
	if strings.Join(precedence, ",") != strings.Join(wantPrecedence, ",") {
		t.Errorf("precedence %v, want %v", precedence, wantPrecedence)
	}
}

// TestStretchPatternDeclaresMobility guards the single eligibility
// truth for stretch work (cycle 042): every Stretch-pattern record
// declares is_mobility, so no stretch is selectable as work in a
// methodology that does not admit mobility work. Cycle 049 adds
// the dynamic class: a Mobility-pattern record with no loadable
// equipment and no Cardio pattern is an unloaded drill and
// declares the flag too; loaded dynamic mobility and cardio
// agility keep work eligibility.
func TestStretchPatternDeclaresMobility(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("features", "equipment.json"))
	if err != nil {
		t.Fatalf("read equipment: %v", err)
	}
	var equipment []struct {
		ID       string `json:"id"`
		Loadable bool   `json:"loadable"`
	}
	if err := json.Unmarshal(raw, &equipment); err != nil {
		t.Fatalf("unmarshal equipment: %v", err)
	}
	loadable := make(map[string]bool, len(equipment))
	for _, entry := range equipment {
		loadable[entry.ID] = entry.Loadable
	}
	stretch := 0
	for _, entry := range loadCatalogExercises(t) {
		patterns := make(map[string]bool, len(entry.MovementPattern))
		for _, pattern := range entry.MovementPattern {
			patterns[pattern] = true
		}
		if patterns["Stretch"] {
			stretch++
			if !entry.IsMobility {
				t.Errorf("exercise %s is Stretch-pattern but is_mobility is false", entry.ID)
			}
		}
		if patterns["Mobility"] && !patterns["Cardio"] && !entry.IsMobility {
			loaded := false
			for _, id := range entry.Equipment {
				if loadable[id] {
					loaded = true
				}
			}
			if !loaded {
				t.Errorf("exercise %s is an unloaded Mobility-pattern drill but is_mobility is false", entry.ID)
			}
		}
	}
	if stretch == 0 {
		t.Error("no Stretch-pattern exercise in catalog, want the stretch family present")
	}
}

// difficultyRule is one entry of features/difficulty.json: the
// scale declaration, a class cap, a curated anchor, or an
// ordering pair (cycle 047). The catalog values are authored
// data; this guard keeps them inside the declared scale.
type difficultyRule struct {
	ID            string  `json:"id"`
	Min           int     `json:"min"`
	Max           int     `json:"max"`
	Step          int     `json:"step"`
	MaxValueShare float64 `json:"max_value_share"`
	Cap           int     `json:"cap"`
	Floor         int     `json:"floor"`
	Exercise      string  `json:"exercise"`
	Difficulty    int     `json:"difficulty"`
	Easier        string  `json:"easier"`
	Harder        string  `json:"harder"`
	Match         *struct {
		Mobility   bool   `json:"mobility"`
		Unilateral bool   `json:"unilateral"`
		Type       string `json:"type"`
		Mechanic   string `json:"mechanic"`
		IDContains string `json:"id_contains"`
	} `json:"match"`
}

func difficultyCapMatches(rule difficultyRule, entry model.Exercise) bool {
	if rule.Match == nil {
		return false
	}
	if rule.Match.Mobility {
		mobility := entry.IsMobility
		for _, pattern := range entry.MovementPattern {
			if pattern == "Stretch" || pattern == "Mobility" {
				mobility = true
			}
		}
		if !mobility {
			return false
		}
	}
	if rule.Match.Unilateral {
		unilateral := false
		for _, flag := range entry.Flags {
			if flag == "unilateral" {
				unilateral = true
			}
		}
		if !unilateral {
			return false
		}
	}
	if rule.Match.Type != "" && entry.Type != rule.Match.Type {
		return false
	}
	if rule.Match.Mechanic != "" && entry.Mechanic != rule.Match.Mechanic {
		return false
	}
	if rule.Match.IDContains != "" && !strings.Contains(entry.ID, rule.Match.IDContains) {
		return false
	}
	return true
}

// TestDifficultyScale guards the recalibrated difficulty scale
// (cycle 047): every value sits on the declared scale, no single
// value holds more than the declared share of the catalog (the
// former default bucket held over a third), class caps bound the
// loadable and mobility classes, curated anchors keep their
// values, and the known ordering pairs stay ordered. Anchors are
// exempt from caps: they are the declared exceptions.
func TestDifficultyScale(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("features", "difficulty.json"))
	if err != nil {
		t.Fatalf("read difficulty rules: %v", err)
	}
	var rules []difficultyRule
	if err := json.Unmarshal(raw, &rules); err != nil {
		t.Fatalf("unmarshal difficulty rules: %v", err)
	}
	var scale difficultyRule
	var caps []difficultyRule
	anchors := map[string]int{}
	for _, rule := range rules {
		switch {
		case rule.MaxValueShare > 0:
			scale = rule
		case rule.Match != nil:
			caps = append(caps, rule)
		case rule.Exercise != "":
			anchors[rule.Exercise] = rule.Difficulty
		}
	}
	if scale.Step == 0 || len(caps) == 0 || len(anchors) == 0 {
		t.Fatalf("difficulty rules incomplete: scale %+v, %d caps, %d anchors", scale, len(caps), len(anchors))
	}
	entries := loadCatalogExercises(t)
	byID := make(map[string]model.Exercise, len(entries))
	counts := map[int]int{}
	for _, entry := range entries {
		byID[entry.ID] = entry
		counts[entry.Difficulty]++
		if entry.Difficulty < scale.Min || entry.Difficulty > scale.Max || entry.Difficulty%scale.Step != 0 {
			t.Errorf("exercise %s difficulty %d outside scale %d-%d step %d", entry.ID, entry.Difficulty, scale.Min, scale.Max, scale.Step)
		}
		if anchor, ok := anchors[entry.ID]; ok {
			if entry.Difficulty != anchor {
				t.Errorf("anchor exercise %s difficulty %d, want %d", entry.ID, entry.Difficulty, anchor)
			}
			continue
		}
		for _, rule := range caps {
			if !difficultyCapMatches(rule, entry) {
				continue
			}
			if entry.Difficulty > rule.Cap {
				t.Errorf("exercise %s difficulty %d above cap %d of %s", entry.ID, entry.Difficulty, rule.Cap, rule.ID)
			}
			if rule.Floor > 0 && entry.Difficulty < rule.Floor {
				t.Errorf("exercise %s difficulty %d below floor %d of %s", entry.ID, entry.Difficulty, rule.Floor, rule.ID)
			}
			break
		}
	}
	for value, count := range counts {
		if share := float64(count) / float64(len(entries)); share > scale.MaxValueShare {
			t.Errorf("difficulty %d holds %.1f%% of the catalog, want at most %.1f%%", value, share*100, scale.MaxValueShare*100)
		}
	}
	for _, rule := range rules {
		if rule.Easier == "" {
			continue
		}
		easier, okEasier := byID[rule.Easier]
		harder, okHarder := byID[rule.Harder]
		if !okEasier || !okHarder {
			t.Errorf("ordering %s references unknown exercise %q or %q", rule.ID, rule.Easier, rule.Harder)
			continue
		}
		if easier.Difficulty >= harder.Difficulty {
			t.Errorf("ordering %s: %s difficulty %d not below %s difficulty %d", rule.ID, rule.Easier, easier.Difficulty, rule.Harder, harder.Difficulty)
		}
	}
	// Every primary muscle keeps a work pool at and above the
	// strictest methodology floor, so the recalibration cannot
	// starve a group out of strength work.
	pool := map[string]int{}
	for _, entry := range entries {
		if entry.IsMobility || len(entry.PrimaryMuscles) == 0 {
			continue
		}
		if entry.Difficulty >= 25 {
			pool[entry.PrimaryMuscles[0]]++
		}
	}
	for _, muscle := range []string{"arms", "back", "chest", "core", "glutes", "legs", "shoulders"} {
		if pool[muscle] < 40 {
			t.Errorf("muscle %s work pool at difficulty >= 25 is %d, want at least 40", muscle, pool[muscle])
		}
	}
}

// TestMethodologyWorkRules guards the work rules the deterministic
// program layer reads from the methodology record: which
// methodologies admit cardio as work, and the compound rest floor
// the strength record declares. A record that loses either field
// silently re-admits unrequested cardio work or drops the floor.
func TestMethodologyWorkRules(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("features", "methodologies.json"))
	if err != nil {
		t.Fatalf("read methodologies: %v", err)
	}
	var entries []struct {
		ID            string                `json:"id"`
		Description   string                `json:"description"`
		DurationBased bool                  `json:"duration_based"`
		Work          model.MethodologyWork `json:"work"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("unmarshal methodologies: %v", err)
	}
	byID := make(map[string]model.MethodologyWork, len(entries))
	for _, entry := range entries {
		byID[entry.ID] = entry.Work
	}
	for _, id := range []string{"circuit", "emom", "hiit", "endurance"} {
		if !byID[id].AllowsCardioWork {
			t.Errorf("methodology %s does not admit cardio work", id)
		}
	}
	for _, id := range []string{"strength", "supersets", "amrap", "for_time", "mobility"} {
		if byID[id].AllowsCardioWork {
			t.Errorf("methodology %s admits cardio work against its description", id)
		}
	}
	// cycle 049: loaded mobility work is declared by strength
	// and supersets only; a record that loses or gains the
	// field silently changes the admitted class.
	for _, id := range []string{"strength", "supersets"} {
		if !byID[id].AllowsLoadedMobilityWork {
			t.Errorf("methodology %s does not admit loaded mobility work", id)
		}
	}
	for _, id := range []string{"circuit", "emom", "amrap", "hiit", "for_time", "endurance", "mobility"} {
		if byID[id].AllowsLoadedMobilityWork {
			t.Errorf("methodology %s admits loaded mobility work against the declaration set", id)
		}
	}
	if !byID["mobility"].MobilityOnly {
		t.Error("mobility methodology does not declare mobility_only")
	}
	if byID["strength"].MinCompoundRestSeconds <= 0 {
		t.Error("strength declares no compound rest floor")
	}
	// cycle 035: every methodology description states the
	// feedback semantics the load prompt injects, so a rating
	// is never read against the performed dose.
	for _, entry := range entries {
		if !strings.Contains(entry.Description, "FEEDBACK SEMANTICS") ||
			!strings.Contains(entry.Description,
				"rates the proposed dose, never the performed dose") {
			t.Errorf("methodology %s lacks the feedback semantics", entry.ID)
		}
	}
	// cycle 054: every methodology declares a load kind, and
	// the kind agrees with duration_based. A rep_range rule
	// declares a sane range and increments; a duration rule
	// declares a prior fraction in (0, 1] and no rep range.
	// Every description states the load rules its kind runs,
	// so a weighted station never takes an invented load.
	for _, entry := range entries {
		load := entry.Work.Load
		switch load.Kind {
		case model.LoadKindRepRange:
			if entry.DurationBased {
				t.Errorf("methodology %s is duration_based with a rep_range load rule", entry.ID)
			}
			if load.RepRange.Min <= 0 ||
				load.RepRange.Min > load.RepRange.Max ||
				load.OKRepIncrement <= 0 ||
				load.EasyRepIncrement <= load.OKRepIncrement {
				t.Errorf("methodology %s rep_range load rule = %+v", entry.ID, load)
			}
		case model.LoadKindDuration:
			if !entry.DurationBased {
				t.Errorf("methodology %s declares a duration load rule without duration_based", entry.ID)
			}
			if load.PriorFraction <= 0 || load.PriorFraction > 1 {
				t.Errorf("methodology %s duration prior fraction = %v, want in (0, 1]",
					entry.ID, load.PriorFraction)
			}
			if load.RepRange.Max > 0 {
				t.Errorf("methodology %s duration load rule declares a rep range %+v",
					entry.ID, load.RepRange)
			}
		default:
			t.Errorf("methodology %s declares load kind %q, want rep_range or duration",
				entry.ID, load.Kind)
		}
		if !strings.Contains(entry.Description, "LOAD RULES:") ||
			!strings.Contains(entry.Description, "[LOAD TARGETS]") {
			t.Errorf("methodology %s description does not state load rules", entry.ID)
		}
	}
}

// TestExerciseTypeVocabulary guards the Type and Flags tags the
// retrieval filter and the derivation rely on: every exercise
// carries exactly one Type from the vocabulary in types.json and
// only Flags from the vocabulary in flags.json. It also guards
// the split decision: the special bucket stays small enough that
// no split is needed.
func TestExerciseTypeVocabulary(t *testing.T) {
	type vocabEntry struct {
		ID string `json:"id"`
	}
	loadVocab := func(path string) map[string]vocabEntry {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var entries []vocabEntry
		if err := json.Unmarshal(raw, &entries); err != nil {
			t.Fatalf("unmarshal %s: %v", path, err)
		}
		vocab := make(map[string]vocabEntry, len(entries))
		for _, entry := range entries {
			vocab[entry.ID] = entry
		}
		return vocab
	}
	types := loadVocab("features/types.json")
	flags := loadVocab("features/flags.json")

	exercises := loadCatalogExercises(t)
	if len(exercises) == 0 {
		t.Fatal("exercises catalog is empty")
	}
	special := 0
	for _, exercise := range exercises {
		if _, ok := types[exercise.Type]; !ok {
			t.Errorf("exercise %s carries unknown type %q", exercise.ID, exercise.Type)
		}
		if exercise.Type == "special" {
			special++
		}
		for _, flag := range exercise.Flags {
			if _, ok := flags[flag]; !ok {
				t.Errorf("exercise %s carries unknown flag %q", exercise.ID, flag)
			}
		}
	}
	if share := float64(special) / float64(len(exercises)); share >= 0.10 {
		t.Errorf("special exercises are %.0f%% of the catalog, want under 10%%", share*100)
	}
}

// TestMachineCardioAtAnytimeGym guards the cycle 020 cardio fix:
// the six machine-cardio exercises the Anytime Fitness Terni gym has
// (treadmill walk and run, stationary bike, elliptical, rowing
// machine, stepmill) are all servable with that gym's equipment, and
// the two corrected exercises claim only their exact equipment. The
// gym list is the equipment of
// ~/workspace/anytime-gym/gym-anytime-fitness-terni.json, copied here
// because the repo cannot read it. Servable means the production
// predicate in llm/rag servableWith: no equipment, or every piece
// in the gym list.
func TestMachineCardioAtAnytimeGym(t *testing.T) {
	anytimeEquipment := map[string]bool{
		"treadmill": true, "stationary bike": true,
		"elliptical machine": true, "stepmill machine": true,
		"rowing machine": true, "cable": true,
		"smith machine": true,
		"dip station":   true, "pull-up bar": true, "dumbbell": true,
		"bench": true, "barbell": true, "ez barbell": true,
		"olympic barbell": true, "power rack": true,
		"stability ball": true, "roller": true, "kettlebell": true,
		"bosu ball": true, "rope": true, "box": true,
		"medicine ball": true,
	}
	exercises := loadCatalogExercises(t)
	byID := make(map[string]model.Exercise, len(exercises))
	for _, exercise := range exercises {
		byID[exercise.ID] = exercise
	}
	servable := func(exercise model.Exercise) bool {
		for _, equipment := range exercise.Equipment {
			if !anytimeEquipment[equipment] {
				return false
			}
		}
		return true
	}
	cardio := []string{
		"walking-on-incline-treadmill", "running-on-treadmill",
		"stationary-bike-walk", "elliptical-trainer",
		"rowing-machine", "stepmill",
	}
	for _, id := range cardio {
		exercise, ok := byID[id]
		if !ok {
			t.Errorf("machine-cardio exercise %s is missing from the catalog", id)
			continue
		}
		if !servable(exercise) {
			t.Errorf("machine-cardio exercise %s needs equipment %v, not all in the Anytime gym list", id, exercise.Equipment)
		}
		if exercise.Type == "" || exercise.Mode == "" || len(exercise.Muscles) == 0 || len(exercise.Instructions) == 0 {
			t.Errorf("machine-cardio exercise %s is incomplete (type/mode/muscles/instructions)", id)
		}
	}
	for _, id := range []string{"walking-on-incline-treadmill", "stationary-bike-walk"} {
		for _, equipment := range byID[id].Equipment {
			if equipment == "leverage machine" {
				t.Errorf("exercise %s still claims leverage machine", id)
			}
		}
	}
	// air-bike is a floor abdominal exercise (bicycle crunch), not
	// the Assault Bike machine: it correctly carries no equipment.
	// See the ratification record in the cycle 020 plan.
	if len(byID["air-bike"].Equipment) != 0 {
		t.Errorf("air-bike carries equipment %v, want none (floor exercise)", byID["air-bike"].Equipment)
	}
}

// TestExerciseCatalogFields guards the cycle 020 catalog fields:
// every exercise carries movementPattern (a non-empty list of
// MoveKit's 14 labels), mechanic (compound or isolation), force
// (push, pull or static), and the primary/secondary muscle split
// over Vigor's 7 groups with no overlap. A future catalog addition
// without the fields fails this test, so the catalog cannot regress
// silently; the loader enforces the same rules at reseed time.
func TestExerciseCatalogFields(t *testing.T) {
	patterns := make(map[string]bool, len(model.MovementPatternLabels))
	for _, pattern := range model.MovementPatternLabels {
		patterns[pattern] = true
	}
	mechanics := map[string]bool{"compound": true, "isolation": true}
	forces := map[string]bool{"push": true, "pull": true, "static": true}
	groups := map[string]bool{
		"chest": true, "back": true, "shoulders": true, "arms": true,
		"core": true, "glutes": true, "legs": true,
	}
	exercises := loadCatalogExercises(t)
	if len(exercises) == 0 {
		t.Fatal("exercises catalog is empty")
	}
	for _, exercise := range exercises {
		if len(exercise.MovementPattern) == 0 {
			t.Errorf("exercise %s carries no movementPattern", exercise.ID)
		}
		for _, pattern := range exercise.MovementPattern {
			if !patterns[pattern] {
				t.Errorf("exercise %s carries unknown movement pattern %q", exercise.ID, pattern)
			}
		}
		if !mechanics[exercise.Mechanic] {
			t.Errorf("exercise %s carries unknown or missing mechanic %q", exercise.ID, exercise.Mechanic)
		}
		if !forces[exercise.Force] {
			t.Errorf("exercise %s carries unknown or missing force %q", exercise.ID, exercise.Force)
		}
		if len(exercise.PrimaryMuscles) == 0 {
			t.Errorf("exercise %s carries no primaryMuscles", exercise.ID)
		}
		primary := make(map[string]bool, len(exercise.PrimaryMuscles))
		for _, muscle := range exercise.PrimaryMuscles {
			if !groups[muscle] {
				t.Errorf("exercise %s carries unknown primary muscle %q", exercise.ID, muscle)
			}
			primary[muscle] = true
		}
		for _, muscle := range exercise.SecondaryMuscles {
			if !groups[muscle] {
				t.Errorf("exercise %s carries unknown secondary muscle %q", exercise.ID, muscle)
			}
			if primary[muscle] {
				t.Errorf("exercise %s lists muscle %q as both primary and secondary", exercise.ID, muscle)
			}
		}
	}
}

// TestExerciseAliasCoverage keeps every exercise reachable by
// name through the derived aliases column: the English name is
// always in the union, and overlay names and per-language
// aliases join it as translations land. Missing overlays warn on
// coverage elsewhere and never block here (cycle 027, US5), so
// the guard is reachability, not a translation quota.
func TestExerciseAliasCoverage(t *testing.T) {
	bundles := loadCatalogBundles(t)
	if len(bundles) == 0 {
		t.Fatal("exercises catalog is empty")
	}
	for _, bundle := range bundles {
		aliases := derivedAliases(bundle)
		found := false
		for _, alias := range aliases {
			if alias == bundle.Exercise.Name {
				found = true
			}
		}
		if !found {
			t.Errorf("exercise %s derived aliases %v miss its English name", bundle.Exercise.ID, aliases)
		}
	}
}

// TestMappedKnowledgeCore guards the cycle 024 audit outcome: the
// mapped core size, no nutrition area, the ratified additions, the
// 38 authored contexts, and the 353-entry audit ledger.
func TestMappedKnowledgeCore(t *testing.T) {
	raw, err := os.ReadFile("features/facts.json")
	if err != nil {
		t.Fatal(err)
	}
	var facts []model.Fact
	if err := json.Unmarshal(raw, &facts); err != nil {
		t.Fatal(err)
	}
	if len(facts) < 120 || len(facts) > 160 {
		t.Errorf("mapped core has %d facts, want 120-160", len(facts))
	}
	byID := make(map[string]model.Fact, len(facts))
	for _, fact := range facts {
		if string(fact.Area) == "nutrition" {
			t.Errorf("fact %s carries the removed nutrition area", fact.Slug)
		}
		if err := fact.Validate(); err != nil {
			t.Error(err)
		}
		byID[fact.Slug] = fact
	}
	for _, id := range []string{
		"rest-over-sixty-seconds-hypertrophy",
		"minimum-effective-dose-strength",
		"exercise-order-priority-first",
		"per-session-volume-detectable-ceiling",
		"weekly-volume-dose-response-fractional",
		"superset-pairing-subgroup-effects",
		"static-stretching-acute-performance",
		"work-tier-coherence",
	} {
		if _, ok := byID[id]; !ok {
			t.Errorf("ratified fact %s missing from the mapped core", id)
		}
	}
	if got := byID["static-stretching-acute-performance"].Reference; got != "https://doi.org/10.1111/j.1600-0838.2012.01444.x" {
		t.Errorf("Simic reference = %q", got)
	}
	// Cycle 042: the tier-coherence rule is pinned at selection,
	// so it injects unconditionally inside the selection cap.
	if coherence := byID["work-tier-coherence"]; !coherence.Pinned ||
		coherence.PrimaryNode != "SELECT_EXERCISES" {
		t.Errorf("work-tier-coherence = pinned %v primary %q, want pinned SELECT_EXERCISES",
			coherence.Pinned, coherence.PrimaryNode)
	}
	// Cycle 064: the continuity rule is pinned at selection, so
	// re-exposure guidance injects unconditionally inside the
	// selection cap.
	if variation := byID["exercise-variation-not-superior"]; !variation.Pinned ||
		variation.PrimaryNode != "SELECT_EXERCISES" ||
		!strings.Contains(variation.Content, "Progression compounds on re-exposure") {
		t.Errorf("exercise-variation-not-superior = pinned %v primary %q content %q, want pinned SELECT_EXERCISES continuity rule",
			variation.Pinned, variation.PrimaryNode, variation.Content)
	}

	contexts := 0
	for _, file := range []string{"methodologies.json", "goals.json", "types.json", "flags.json", "muscles.json"} {
		raw, err := os.ReadFile(filepath.Join("features", file))
		if err != nil {
			t.Fatal(err)
		}
		var rows []struct {
			ID      string                 `json:"id"`
			Context model.KnowledgeContext `json:"context"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.Context.IsEmpty() {
				t.Errorf("%s %s carries no context", file, row.ID)
			}
			contexts++
		}
	}
	if contexts != 38 {
		t.Errorf("authored contexts = %d, want 38", contexts)
	}

	raw, err = os.ReadFile(filepath.Join("..", ".github", "specs",
		"024-p1e-context-facts", "facts-audit-ledger.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ledger struct {
		OriginalFactCount int `json:"original_fact_count"`
		Entries           []struct {
			OriginalIndex int    `json:"original_index"`
			Disposition   string `json:"disposition"`
			FactID        string `json:"fact_id"`
		} `json:"entries"`
		AddedFacts []struct {
			FactID string `json:"fact_id"`
		} `json:"added_facts"`
	}
	if err := json.Unmarshal(raw, &ledger); err != nil {
		t.Fatal(err)
	}
	if ledger.OriginalFactCount != 353 || len(ledger.Entries) != 353 {
		t.Fatalf("ledger covers %d/%d original facts, want 353/353",
			len(ledger.Entries), ledger.OriginalFactCount)
	}
	seen := make(map[int]bool, len(ledger.Entries))
	accounted := make(map[string]bool)
	for _, entry := range ledger.Entries {
		if seen[entry.OriginalIndex] {
			t.Errorf("ledger repeats original index %d", entry.OriginalIndex)
		}
		seen[entry.OriginalIndex] = true
		if entry.FactID != "" {
			accounted[entry.FactID] = true
			if _, ok := byID[entry.FactID]; !ok {
				t.Errorf("ledger fact_id %s does not resolve", entry.FactID)
			}
		}
	}
	for _, added := range ledger.AddedFacts {
		accounted[added.FactID] = true
	}
	for id := range byID {
		if !accounted[id] {
			t.Errorf("mapped fact %s is not accounted in the ledger", id)
		}
	}
}

// exerciseCatalogViolations checks the raw catalog records for the
// cycle 026 single-field contract. It reads raw JSON maps on
// purpose: struct decoding silently drops unknown keys, so only
// the raw records prove no leftover cues key ships.
func exerciseCatalogViolations(raw []byte) ([]string, error) {
	var records []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, err
	}
	var violations []string
	for i, record := range records {
		id := fmt.Sprintf("record %d", i)
		var rawID string
		if err := json.Unmarshal(record["id"], &rawID); err == nil && rawID != "" {
			id = rawID
		}
		if _, ok := record["cues"]; ok {
			violations = append(violations,
				fmt.Sprintf("exercise %s still carries a cues key", id))
		}
		rawInstructions, ok := record["instructions"]
		if !ok {
			violations = append(violations,
				fmt.Sprintf("exercise %s carries no instructions key", id))
			continue
		}
		var instructions []string
		if err := json.Unmarshal(rawInstructions, &instructions); err != nil {
			violations = append(violations,
				fmt.Sprintf("exercise %s instructions do not decode: %v", id, err))
			continue
		}
		if len(instructions) == 0 {
			violations = append(violations,
				fmt.Sprintf("exercise %s carries empty instructions", id))
		}
		for step, instruction := range instructions {
			if strings.TrimSpace(instruction) == "" {
				violations = append(violations, fmt.Sprintf(
					"exercise %s instruction step %d is blank", id, step+1))
			}
		}
	}
	return violations, nil
}

// TestExerciseCatalogSingleInstructionField guards cycle 026 (R6):
// every one of the 1,411 catalog records carries non-empty
// instructions and no cues key. The merged instruction text is the
// only exercise guidance field.
func TestExerciseCatalogSingleInstructionField(t *testing.T) {
	bundles := loadCatalogBundles(t)
	if len(bundles) != 1411 {
		t.Errorf("catalog carries %d exercises, want 1411", len(bundles))
	}
	records := make([]json.RawMessage, 0, len(bundles))
	for _, bundle := range bundles {
		raw, err := os.ReadFile(filepath.Join(
			"features", "exercises", bundle.Exercise.ID, "en.json"))
		if err != nil {
			t.Fatalf("read en.json for %s: %v", bundle.Exercise.ID, err)
		}
		records = append(records, raw)
	}
	raw, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	violations, err := exerciseCatalogViolations(raw)
	if err != nil {
		t.Fatalf("check exercise catalog: %v", err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

// TestExerciseCatalogGuardRejectsLeftoverCues proves the guard
// above fails on the records it exists to catch: a leftover cues
// key, missing or empty instructions, and a blank step. A clean
// record passes.
func TestExerciseCatalogGuardRejectsLeftoverCues(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "leftover cues key",
			raw:  `[{"id":"fake-press","instructions":["press up"],"cues":["brace"]}]`,
			want: "still carries a cues key",
		},
		{
			name: "empty cues key still counts",
			raw:  `[{"id":"fake-press","instructions":["press up"],"cues":[]}]`,
			want: "still carries a cues key",
		},
		{
			name: "missing instructions",
			raw:  `[{"id":"fake-press"}]`,
			want: "carries no instructions key",
		},
		{
			name: "empty instructions",
			raw:  `[{"id":"fake-press","instructions":[]}]`,
			want: "carries empty instructions",
		},
		{
			name: "blank instruction step",
			raw:  `[{"id":"fake-press","instructions":["press up","  "]}]`,
			want: "instruction step 2 is blank",
		},
		{
			name: "clean record",
			raw:  `[{"id":"fake-press","instructions":["brace, then press up"]}]`,
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			violations, err := exerciseCatalogViolations([]byte(tc.raw))
			if err != nil {
				t.Fatalf("check fixture: %v", err)
			}
			if tc.want == "" {
				if len(violations) != 0 {
					t.Errorf("clean record flagged: %v", violations)
				}
				return
			}
			if len(violations) != 1 || !strings.Contains(violations[0], tc.want) {
				t.Errorf("violations = %v, want one containing %q", violations, tc.want)
			}
		})
	}
}

// TestDedicatedMachineCatalogComplete guards the cycle 038 audit
// outcome: every exercise whose equipment carries the dedicated
// flag in the equipment data ships both still variants and
// complete instruction overlays. The scope derives from the
// canonical equipment data; the test names no exercise and no
// language.
func TestDedicatedMachineCatalogComplete(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("features", "equipment.json"))
	if err != nil {
		t.Fatalf("read equipment data: %v", err)
	}
	var equipment []model.Equipment
	if err := json.Unmarshal(raw, &equipment); err != nil {
		t.Fatalf("unmarshal equipment data: %v", err)
	}
	dedicated := make(map[string]bool, len(equipment))
	for _, entry := range equipment {
		if entry.Dedicated {
			dedicated[entry.ID] = true
		}
	}
	if len(dedicated) == 0 {
		t.Fatal("equipment data carries no dedicated entries")
	}
	checked := 0
	for _, bundle := range loadCatalogBundles(t) {
		isDedicated := false
		for _, id := range bundle.Exercise.Equipment {
			if dedicated[id] {
				isDedicated = true
			}
		}
		if !isDedicated {
			continue
		}
		checked++
		for _, variant := range []string{"female", "male"} {
			path := filepath.Join("features", "exercises", bundle.Exercise.ID, "still", variant+".webp")
			if _, err := os.Stat(path); err != nil {
				t.Errorf("dedicated exercise %s misses still %s: %v", bundle.Exercise.ID, path, err)
			}
		}
		for lang, overlay := range bundle.Overlays {
			if len(overlay.Instructions) != len(bundle.Exercise.Instructions) {
				t.Errorf("dedicated exercise %s overlay %s instructions incomplete: %d steps, want %d",
					bundle.Exercise.ID, lang, len(overlay.Instructions), len(bundle.Exercise.Instructions))
			}
		}
	}
	if checked == 0 {
		t.Fatal("no dedicated-machine exercises checked")
	}
}
