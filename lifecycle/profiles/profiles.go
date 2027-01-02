// Package profiles holds the sixteen deterministic seed profiles for the
// lifecycle simulation. Each profile declares the data Vigor receives, the
// actor brief, the latent body, the health generator parameters and the
// event priors. Archetypes are generic and carry no personal data. Latent
// capacity and recovery are explicit parameters; nothing derives them from
// gender, age or body-composition labels.
package profiles

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/streambinder/vigor/model"
)

// Injury is a recorded past injury. YearsAgo is 0 when the draft does not
// date the injury.
type Injury struct {
	Description string
	YearsAgo    int
}

// Gym is one training place: a named equipment bundle plus the prompt the
// user attached to that gym, when any. Equipment and
// ModifierVariants carry the live gym record when the engine
// shows current state to the actor (cycle 088); seed profiles
// leave them empty and the bundle names the equipment.
type Gym struct {
	Bundle           string
	Prompt           string
	Equipment        []string
	ModifierVariants map[string][]float64
}

// Profile is one seed user. Visible fields are what Vigor and the actor
// receive; latent fields (capacity, skill, anchors, recovery, traits,
// event priors, health generator) stay with the engine.
type Profile struct {
	ID       string
	Name     string
	Gender   string
	Age      int
	HeightCM float64
	WeightKG float64
	Language string
	Timezone string
	Goals    []string
	// Conditions and Limitations are free text, as a user would declare
	// them. Aversions are free text too.
	Conditions          []string
	Limitations         []string
	FavoriteExercises   []string
	FavoriteEquipment   []string
	Aversions           []string
	Injuries            []Injury
	Gyms                []Gym
	DefaultGym          int
	DefaultPrompt       string
	SkipWarmupCooldown  bool
	IntendedPerWeek     float64
	DurationMin         int
	DurationMax         int
	Occupation          string
	Brief               string
	TrainingAgeYears    float64
	TypeAffinity        []string
	MethodologyAffinity []string
	FlagAffinity        []string
	// HealthMode is one of rich, sparse, sleep-only, phone-only,
	// disconnected.
	HealthMode       string
	HasPlan          bool
	PartnerAvailable bool

	// Capacity is latent effective capacity per muscle, in Muscles
	// order, on the catalog difficulty scale: difficulty prices
	// demand at a reference dose for a trained reference user, and
	// that reference user sits near 50. Values before cycle 061
	// are on the old scale and are not comparable.
	Capacity [7]float64
	// LoadAnchors is kg for a hard but completable set of about 8-12
	// repetitions, in LoadClasses order.
	LoadAnchors [5]float64
	// Bodyweight is declared maximum push reps, pull reps, squat
	// reps and core hold seconds. The reference dose is 0.65 of
	// the maximum.
	Bodyweight          [4]float64
	FatigueHalfLifeH    float64
	SorenessSensitivity float64
	AdaptationPctWeek   float64
	DetrainingPctWeek   float64
	InjuryMultiplier    float64
	JointSensitivity    float64

	SleepMean          float64
	SleepSD            float64
	HRVMean            float64
	HRVCV              float64
	RestingHRMean      float64
	RestingHRSD        float64
	StepsMean          float64
	MissingProb        float64
	SyncDelayMin       int // days
	SyncDelayMax       int // days
	HealthPreRollDays  int
	WeightTrendKGMonth float64

	Adherence            float64
	ReadinessObedience   float64
	PromptSpecificity    float64
	FeedbackCompleteness float64
	FeedbackHonesty      float64
	NoveltySeeking       float64
	FavoriteFixation     float64
	RiskTolerance        float64
	SwapPropensity       float64
	RefinePropensity     float64
	AbandonPropensity    float64

	EventIllness  float64
	EventTravel   float64
	EventStress   float64
	EventInjury   float64
	EventExternal float64
}

// Muscles is the canonical muscle order used by Profile.Capacity:
// the backend vocabulary itself, never a copy.
var Muscles = model.MuscleGroups

// LoadClasses is the canonical load-class order used by Profile.LoadAnchors.
var LoadClasses = []string{
	"small_isolation", "medium_isolation", "medium_compound",
	"large_compound_machine", "large_compound",
}

// Bundles maps a bundle name to its exact equipment IDs.
var Bundles = map[string][]string{
	"full-gym": {
		"ab crunch machine", "abductor machine", "adductor machine",
		"assisted dip machine", "assisted pull-up machine",
		"back extension machine", "barbell", "bench", "biceps curl machine",
		"box", "cable", "calf press machine", "chest press machine",
		"chest-supported row machine", "dip station", "dumbbell",
		"elliptical machine", "ez barbell", "glute drive machine",
		"hack squat machine", "high row machine", "kettlebell",
		"lat pulldown machine", "lateral raise machine",
		"leg extension machine", "low row machine",
		"lying leg curl machine", "pec deck machine", "power rack",
		"preacher curl machine", "pull-up bar", "rear delt machine",
		"resistance band", "rowing machine", "seated cable row machine",
		"seated leg curl machine", "seated row machine",
		"shoulder press machine", "smith machine",
		"standing calf raise machine", "stationary bike", "treadmill",
		"triceps extension machine", "trx",
	},
	"home-bar": {
		"pull-up bar", "dip station", "dumbbell", "bench",
		"resistance band", "box",
	},
	"home-dumbbells-bands": {"dumbbell", "resistance band", "bench", "trx", "box"},
	"hotel": {
		"dumbbell", "bench", "cable", "stationary bike", "treadmill",
		"elliptical machine",
	},
	"bodyweight": {"bench", "box"},
}

// HealthModes lists the accepted HealthMode values.
var HealthModes = []string{"rich", "sparse", "sleep-only", "phone-only", "disconnected"}

// All returns the sixteen seed profiles in draft order. The returned
// profiles are deep copies; callers may mutate them.
func All() []Profile {
	out := make([]Profile, len(seedProfiles))
	for i, p := range seedProfiles {
		out[i] = clone(p)
	}
	return out
}

// ByID returns the seed profile with the given ID, as a deep copy.
func ByID(id string) (Profile, bool) {
	for _, p := range seedProfiles {
		if p.ID == id {
			return clone(p), true
		}
	}
	return Profile{}, false
}

func clone(p Profile) Profile {
	cp := p
	cp.Goals = append([]string(nil), p.Goals...)
	cp.Conditions = append([]string(nil), p.Conditions...)
	cp.Limitations = append([]string(nil), p.Limitations...)
	cp.FavoriteExercises = append([]string(nil), p.FavoriteExercises...)
	cp.FavoriteEquipment = append([]string(nil), p.FavoriteEquipment...)
	cp.Aversions = append([]string(nil), p.Aversions...)
	cp.Injuries = append([]Injury(nil), p.Injuries...)
	cp.Gyms = make([]Gym, len(p.Gyms))
	for i, gym := range p.Gyms {
		cp.Gyms[i] = gym
		cp.Gyms[i].Equipment = append([]string(nil), gym.Equipment...)
		if gym.ModifierVariants != nil {
			variants := make(map[string][]float64, len(gym.ModifierVariants))
			for id, weights := range gym.ModifierVariants {
				variants[id] = append([]float64(nil), weights...)
			}
			cp.Gyms[i].ModifierVariants = variants
		}
	}
	cp.TypeAffinity = append([]string(nil), p.TypeAffinity...)
	cp.MethodologyAffinity = append([]string(nil), p.MethodologyAffinity...)
	cp.FlagAffinity = append([]string(nil), p.FlagAffinity...)
	return cp
}

// Catalog holds the canonical ID sets a profile validates against.
type Catalog struct {
	Goals         map[string]bool
	Equipment     map[string]bool
	Exercises     map[string]bool
	Types         map[string]bool
	Methodologies map[string]bool
	Flags         map[string]bool
	Patterns      map[string]bool
	// Modifiers are the selectable modifier IDs (the weight
	// modifier is auto-attached and not user-declarable);
	// WeightedModifiers are the selectable weighted subset a
	// gym declares weight variants for.
	Modifiers         map[string]bool
	WeightedModifiers map[string]bool
}

// LoadCatalog reads the canonical ID sets from a knowledge/features
// directory: goals, equipment, types, methodologies, flags and patterns
// JSON files, plus the exercise folder names under exercises/.
func LoadCatalog(featuresDir string) (Catalog, error) {
	var cat Catalog
	var err error
	if cat.Goals, err = loadIDs(filepath.Join(featuresDir, "goals.json")); err != nil {
		return Catalog{}, err
	}
	if cat.Equipment, err = loadIDs(filepath.Join(featuresDir, "equipment.json")); err != nil {
		return Catalog{}, err
	}
	if cat.Types, err = loadIDs(filepath.Join(featuresDir, "types.json")); err != nil {
		return Catalog{}, err
	}
	if cat.Methodologies, err = loadIDs(filepath.Join(featuresDir, "methodologies.json")); err != nil {
		return Catalog{}, err
	}
	if cat.Flags, err = loadIDs(filepath.Join(featuresDir, "flags.json")); err != nil {
		return Catalog{}, err
	}
	if cat.Patterns, err = loadIDs(filepath.Join(featuresDir, "patterns.json")); err != nil {
		return Catalog{}, err
	}
	if cat.Modifiers, cat.WeightedModifiers, err = loadModifiers(
		filepath.Join(featuresDir, "modifiers.json")); err != nil {
		return Catalog{}, err
	}
	exDir := filepath.Join(featuresDir, "exercises")
	entries, err := os.ReadDir(exDir)
	if err != nil {
		return Catalog{}, fmt.Errorf("read exercises dir: %w", err)
	}
	cat.Exercises = make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			cat.Exercises[e.Name()] = true
		}
	}
	return cat, nil
}

// loadModifiers reads the modifier vocabulary: every modifier
// except the auto-attached weight modifier is selectable, and
// the weighted subset carries gym weight variants.
func loadModifiers(path string) (map[string]bool, map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	var items []struct {
		ID         string `json:"id"`
		IsWeighted bool   `json:"is_weighted"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	selectable := map[string]bool{}
	weighted := map[string]bool{}
	for _, item := range items {
		if item.ID == "" {
			return nil, nil, fmt.Errorf("parse %s: entry without id", path)
		}
		if item.ID == model.WeightModifierID {
			continue
		}
		selectable[item.ID] = true
		if item.IsWeighted {
			weighted[item.ID] = true
		}
	}
	return selectable, weighted, nil
}

func loadIDs(path string) (map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var items []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	ids := make(map[string]bool, len(items))
	for _, item := range items {
		if item.ID == "" {
			return nil, fmt.Errorf("parse %s: entry without id", path)
		}
		ids[item.ID] = true
	}
	return ids, nil
}

// Validate checks one profile against the catalog and the value ranges.
// A nil or empty catalog set skips the known-ID check for that set, so
// range validation still runs with a partial catalog.
func Validate(p Profile, cat Catalog) error {
	if p.ID == "" {
		return fmt.Errorf("profile: empty ID")
	}
	if p.Age < 10 || p.Age > 110 {
		return fmt.Errorf("profile %s: age %d out of range", p.ID, p.Age)
	}
	if p.HeightCM <= 0 || p.WeightKG <= 0 {
		return fmt.Errorf("profile %s: height and weight must be positive", p.ID)
	}
	if err := knownIDs(p.ID, "goal", p.Goals, cat.Goals); err != nil {
		return err
	}
	if err := knownIDs(p.ID, "favorite exercise", p.FavoriteExercises, cat.Exercises); err != nil {
		return err
	}
	if err := knownIDs(p.ID, "favorite equipment", p.FavoriteEquipment, cat.Equipment); err != nil {
		return err
	}
	if err := knownIDs(p.ID, "type affinity", p.TypeAffinity, cat.Types); err != nil {
		return err
	}
	if err := knownIDs(p.ID, "methodology affinity", p.MethodologyAffinity, cat.Methodologies); err != nil {
		return err
	}
	if err := knownIDs(p.ID, "flag affinity", p.FlagAffinity, cat.Flags); err != nil {
		return err
	}
	if len(p.Gyms) == 0 {
		return fmt.Errorf("profile %s: no gyms", p.ID)
	}
	for _, g := range p.Gyms {
		equipment, ok := Bundles[g.Bundle]
		if !ok {
			return fmt.Errorf("profile %s: unknown gym bundle %q", p.ID, g.Bundle)
		}
		if err := knownIDs(p.ID, "bundle equipment", equipment, cat.Equipment); err != nil {
			return err
		}
		if err := knownIDs(p.ID, "gym equipment", g.Equipment, cat.Equipment); err != nil {
			return err
		}
	}
	if p.DefaultGym < 0 || p.DefaultGym >= len(p.Gyms) {
		return fmt.Errorf("profile %s: default gym %d out of range", p.ID, p.DefaultGym)
	}
	if p.DurationMin <= 0 || p.DurationMax < p.DurationMin || p.DurationMax > 240 {
		return fmt.Errorf("profile %s: duration range %d-%d not sane", p.ID, p.DurationMin, p.DurationMax)
	}
	if p.IntendedPerWeek < 0 || p.IntendedPerWeek > 7 {
		return fmt.Errorf("profile %s: intended per week %v out of range 0-7", p.ID, p.IntendedPerWeek)
	}
	if !contains(HealthModes, p.HealthMode) {
		return fmt.Errorf("profile %s: unknown health mode %q", p.ID, p.HealthMode)
	}
	for i, c := range p.Capacity {
		if c < 0 || c > 100 {
			return fmt.Errorf("profile %s: capacity %s %v out of range 0-100", p.ID, Muscles[i], c)
		}
	}
	for i, a := range p.LoadAnchors {
		if a < 0 {
			return fmt.Errorf("profile %s: load anchor %s %v negative", p.ID, LoadClasses[i], a)
		}
	}
	for _, b := range p.Bodyweight {
		if b < 0 {
			return fmt.Errorf("profile %s: bodyweight reference %v negative", p.ID, b)
		}
	}
	traits := map[string]float64{
		"adherence": p.Adherence, "readiness obedience": p.ReadinessObedience,
		"prompt specificity":    p.PromptSpecificity,
		"feedback completeness": p.FeedbackCompleteness,
		"feedback honesty":      p.FeedbackHonesty, "novelty seeking": p.NoveltySeeking,
		"favorite fixation": p.FavoriteFixation, "risk tolerance": p.RiskTolerance,
		"swap propensity": p.SwapPropensity, "refine propensity": p.RefinePropensity,
		"abandon propensity": p.AbandonPropensity, "missing probability": p.MissingProb,
	}
	names := make([]string, 0, len(traits))
	for name := range traits {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if v := traits[name]; v < 0 || v > 1 {
			return fmt.Errorf("profile %s: %s %v out of range 0-1", p.ID, name, v)
		}
	}
	events := map[string]float64{
		"illness": p.EventIllness, "travel": p.EventTravel,
		"stress": p.EventStress, "injury": p.EventInjury,
		"external": p.EventExternal,
	}
	for name, v := range events {
		if v < 0 {
			return fmt.Errorf("profile %s: event multiplier %s %v negative", p.ID, name, v)
		}
	}
	if p.FatigueHalfLifeH <= 0 || p.SorenessSensitivity < 0 ||
		p.AdaptationPctWeek < 0 || p.DetrainingPctWeek < 0 ||
		p.InjuryMultiplier < 0 || p.JointSensitivity < 0 {
		return fmt.Errorf("profile %s: recovery parameters must be non-negative, half-life positive", p.ID)
	}
	if p.SyncDelayMin < 0 || p.SyncDelayMax < p.SyncDelayMin || p.HealthPreRollDays < 0 {
		return fmt.Errorf("profile %s: sync delay or pre-roll not sane", p.ID)
	}
	for _, injury := range p.Injuries {
		if injury.Description == "" || injury.YearsAgo < 0 {
			return fmt.Errorf("profile %s: injury without description or negative years", p.ID)
		}
	}
	return nil
}

func knownIDs(profileID, kind string, ids []string, known map[string]bool) error {
	if len(known) == 0 {
		return nil
	}
	for _, id := range ids {
		if !known[id] {
			return fmt.Errorf("profile %s: unknown %s %q", profileID, kind, id)
		}
	}
	return nil
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
