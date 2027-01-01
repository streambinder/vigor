package model

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/util"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const WeightActivityDurationPerRep = 4 // NSCA/ACSM controlled tempo (2-0-2-0)

// WeightModifierID is the canonical modifier auto-attached to
// activities with weight_kg > 0. It is not user-facing: the
// generation surfaces strip it from the selectable modifiers
// and finalization attaches it deterministically.
const WeightModifierID = "weight"

// The rest step is canonical knowledge data: each methodology
// declares it in its knowledge record (MethodologyWork), and
// the helpers below are the generic extraction logic that
// lands generated rests on the declared step. A step of zero
// declares no quantization. An explicit user program keeps
// its rests verbatim and flow pose transitions keep their
// own finer range; neither reaches these helpers.

// QuantizeRestSeconds rounds a rest to the nearest declared
// step, halves up. Zero stays zero and a negative rest stays
// negative, so validation still rejects it.
func QuantizeRestSeconds(seconds, step int) int {
	if seconds <= 0 || step <= 0 {
		return seconds
	}
	return ((seconds + step/2) / step) * step
}

// QuantizeRestSecondsUp rounds a rest up to the next declared
// step, for a floor the rounded value must still meet.
func QuantizeRestSecondsUp(seconds, step int) int {
	if seconds <= 0 || step <= 0 {
		return seconds
	}
	return ((seconds + step - 1) / step) * step
}

// QuantizeRests rounds every routine, block and activity rest
// of the training to the rest step its methodology declares.
// The caller extracts the step from the knowledge record into
// RestStepSeconds; zero leaves every rest as emitted.
func (t *Training) QuantizeRests() {
	step := t.RestStepSeconds
	for i := range t.Routines {
		t.Routines[i].Rest = QuantizeRestSeconds(t.Routines[i].Rest, step)
		for j := range t.Routines[i].Blocks {
			block := &t.Routines[i].Blocks[j]
			block.Rest = QuantizeRestSeconds(block.Rest, step)
			for k := range block.Activities {
				block.Activities[k].Rest = QuantizeRestSeconds(block.Activities[k].Rest, step)
			}
		}
	}
}

// LongDurationSeconds is the activity duration at which a block
// reads as one continuous bout rather than a timed set: duration
// scaling extends such a block's duration instead of multiplying
// it by another repeat. Short timed work below it (a plank hold,
// an interval set) keeps its repeats, which are legitimate
// programming there.
const LongDurationSeconds = 180

// max acceptable drift between generated and requested duration
const durationTolerancePct = 0.15

// ValidationError is a structured validation failure with a machine-readable code.
type ValidationError struct {
	Code    string // e.g. "empty_name", "duration_mismatch"
	Message string // human-readable description
}

func (e *ValidationError) Error() string { return e.Message }

// Reason returns the full reason string for metrics logging (validation_error:code).
func (e *ValidationError) Reason() string { return "validation_error:" + e.Code }

// Valid activity feedback values (maps to -2..+2 slider)
const (
	FeedbackImpossible = "impossible" // -2: couldn't do it, replace next time
	FeedbackTooHard    = "too_hard"   // -1: decrease intensity
	FeedbackOk         = "ok"         //  0: appropriate difficulty
	FeedbackEasy       = "easy"       // +1: somewhat easy
	FeedbackTooEasy    = "too_easy"   // +2: trivially easy, increase intensity
)

// LLMPrompt holds the system/user prompt pair sent to the LLM.
//
// codegen:skip
type LLMPrompt struct {
	System string `json:"system"`
	User   string `json:"user"`
}

// LLMUsage is the token accounting openrouter returns on every response.
// reasoning tokens are a subset of completion tokens, not additional to them.
// codegen:skip — telemetry reaches the app only as an untyped map inside LLMStep
type LLMUsage struct {
	PromptTokens     int64   `json:"prompt_tokens"`
	CachedTokens     int64   `json:"cached_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	ReasoningTokens  int64   `json:"reasoning_tokens"`
	Cost             float64 `json:"cost"`
}

// Add folds another call's usage in, for totalling a multi node run.
func (usage *LLMUsage) Add(other LLMUsage) {
	usage.PromptTokens += other.PromptTokens
	usage.CachedTokens += other.CachedTokens
	usage.CompletionTokens += other.CompletionTokens
	usage.ReasoningTokens += other.ReasoningTokens
	usage.Cost += other.Cost
}

// TrainingPrompt is the two-stage view of the LLM execution folded from
// a trajectory's steps by LegacyPrompt, kept for the generation
// telemetry events that still report reasoning and structuring models.
//
// codegen:skip — pipeline internals never reach the app.
type TrainingPrompt struct {
	Reasoning   LLMStep `json:"reasoning"`
	Structuring LLMStep `json:"structuring"`
}

// JSONSchemaFormat defines the structure for OpenRouter's structured outputs
type JSONSchemaFormat struct {
	Type       string     `json:"type"`
	JSONSchema JSONSchema `json:"json_schema"`
}

// JSONSchema defines the schema structure with strict validation
type JSONSchema struct {
	Name        string                 `json:"name"`
	Strict      bool                   `json:"strict"`
	Schema      map[string]interface{} `json:"schema"`
	Description string                 `json:"description,omitempty"`
}

// ActivityActual records what the user actually performed for one
// activity of a completed training, next to the prescription the
// training carries. A nil field leaves the prescribed value
// standing. ExerciseID is the canonical performed exercise when
// the user swapped the proposed exercise for another catalog
// exercise at feedback time (cycle 043); it is present only when
// the performed exercise differs from the proposed one, and the
// dose fields then carry the explicit performed dose. Rest is
// the performed rest in seconds when it deviates from the
// prescribed one (cycle 080). Name is a display label for this
// training only: the localized catalog snapshot beside a swap,
// or a rename stored by an earlier version. Identity is the
// ID, never the name.
type ActivityActual struct {
	Reps       *int     `json:"reps,omitempty"`
	Duration   *int     `json:"duration,omitempty"`
	WeightKg   *float64 `json:"weightKg,omitempty"`
	Rest       *int     `json:"rest,omitempty"`
	Name       string   `json:"name,omitempty"`
	Skipped    bool     `json:"skipped,omitempty"`
	ExerciseID string   `json:"exerciseId,omitempty"`
}

// Swapped reports whether the actual records a performed
// exercise different from the proposed one.
func (a ActivityActual) Swapped(proposedID string) bool {
	return a.ExerciseID != "" && a.ExerciseID != proposedID
}

// PerformedExerciseID resolves the identity the work belongs
// to: the swapped performed exercise, else the proposed one.
func (a ActivityActual) PerformedExerciseID(proposedID string) string {
	if a.Swapped(proposedID) {
		return a.ExerciseID
	}
	return proposedID
}

// TrainingFeedback captures per-user structured feedback for a completed training.
type TrainingFeedback struct {
	ID               uuid.UUID      `gorm:"type:uuid;default:uuid_generate_v4();primaryKey" json:"id"`
	TrainingID       uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex:idx_feedback_training_user" json:"trainingId"`
	UserID           uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex:idx_feedback_training_user" json:"userId"`
	Message          string         `json:"message"`
	ActivityFeedback datatypes.JSON `gorm:"type:jsonb" json:"activityFeedback"` // map[exerciseID]string
	ActivityActuals  datatypes.JSON `gorm:"type:jsonb" json:"activityActuals"`  // map[activityID]ActivityActual
	// MuscleChallenge is the per-muscle challenge score of cycle
	// 025: muscle group ID to 0 (barely challenged) or 2 (at the
	// limit). Neutral 1 is never stored, so absence reads as no
	// signal. JointPainMuscles is the exception flag: the groups
	// the user reported joint pain for after this session.
	MuscleChallenge  datatypes.JSONType[map[string]int] `gorm:"type:jsonb" json:"muscleChallenge,omitempty" dart:"Map<String, int>"`
	JointPainMuscles datatypes.JSONType[[]string]       `gorm:"type:jsonb" json:"jointPainMuscles,omitempty" dart:"List<String>"`
	CreatedAt        time.Time                          `gorm:"type:timestamptz;default:now()" json:"createdAt"`
	UpdatedAt        time.Time                          `gorm:"type:timestamptz;default:now()" json:"-"`
}

// Challenge returns the stored deviation-only challenge map, or
// nil when the feedback carries none.
func (f TrainingFeedback) Challenge() map[string]int {
	return f.MuscleChallenge.Data()
}

// JointPain returns the stored joint-pain muscle groups, or nil
// when the feedback carries none.
func (f TrainingFeedback) JointPain() []string {
	return f.JointPainMuscles.Data()
}

// Actuals returns the recorded per-activity actuals, or nil when
// the feedback carries none or the payload does not parse.
func (f TrainingFeedback) Actuals() map[string]ActivityActual {
	if len(f.ActivityActuals) == 0 {
		return nil
	}
	var actuals map[string]ActivityActual
	if err := json.Unmarshal(f.ActivityActuals, &actuals); err != nil {
		return nil
	}
	return actuals
}

// TrainingReference holds a resolved used-fact claim with its
// source URL and the node that cited it (cycle 024). Only used
// facts become references; injected-but-uncited facts never do.
type TrainingReference struct {
	Excerpt string `json:"excerpt"`
	URL     string `json:"url"`
	FactID  string `json:"fact_id,omitempty"`
	Node    string `json:"node,omitempty"`
}

// Training represents the entire training session with a UUID ID
type Training struct {
	ID uuid.UUID `gorm:"type:uuid;default:uuid_generate_v4();primaryKey" json:"id" prompt:"-"`

	Name        string         `gorm:"not null" json:"name" prompt:"3-4 word action-oriented title (see NAME rules). MUST match the output language of the reasoning — never translate to English."`
	Description string         `gorm:"not null" json:"description" prompt:"3-5 sentence description. Open with the methodology and primary focus. Then explicitly surface any progression decisions driven by past training feedback (e.g. weight bumps, rep adjustments, exercise swaps based on too_easy/too_hard signals). If health or recovery data influenced volume or intensity, state the design rationale without naming the metric (e.g. 'keeping volume conservative today to support recovery'). Close with the key exercises or structure highlights. The user must be able to infer that their feedback and biometric signals were actively considered. MUST match the output language of the reasoning — never translate to English."`
	Methodology string         `gorm:"column:methodology;not null" json:"methodology" prompt:"Methodology"`
	Duration    int            `gorm:"not null" json:"duration" prompt:"Total seconds"`
	Equipment   pq.StringArray `gorm:"type:text[]" json:"equipment" prompt:"-"`
	Goals       pq.StringArray `gorm:"type:text[]" json:"goals" prompt:"-"`
	Muscles     pq.StringArray `gorm:"type:text[]" json:"muscles" prompt:"-"`
	Request     string         `json:"request" prompt:"-"`
	// StillSoreMuscles is the still-sore declaration the user made
	// at the start of the generation that produced this training
	// (cycle 025), timestamped by CreatedAt. It informs that one
	// generation and expires with it: it never accumulates into a
	// lock on the muscle.
	StillSoreMuscles datatypes.JSONType[[]string]            `gorm:"type:jsonb" json:"still_sore_muscles,omitempty" dart:"List<String>" prompt:"-"`
	References       datatypes.JSONType[[]TrainingReference] `gorm:"type:jsonb" json:"references" prompt:"-"`
	FactIndices      []int                                   `gorm:"-" json:"fact_indices" prompt:"-"`
	// KnowledgeProvenance and UsedKnowledge are the transient
	// bubble-up of the generation that produced this training:
	// per-node injected vs used, and the used claims copy and
	// judge read. The trajectory steps carry the durable record.
	KnowledgeProvenance []NodeKnowledgeProvenance `gorm:"-" json:"-" prompt:"-"`
	UsedKnowledge       UsedKnowledge             `gorm:"-" json:"-" prompt:"-"`
	// RestStepSeconds is the rest step extracted from the
	// methodology knowledge record for this generation. It is
	// transient extraction state, never persisted: the record
	// in the knowledge base stays the canonical source.
	RestStepSeconds int `gorm:"-" json:"-" prompt:"-"`
	// MaxBlockRepeats is the repeat maximum the methodology
	// declares in its knowledge record, extracted the same way
	// as the rest step (cycle 041). Transient extraction state,
	// never persisted. Zero declares no maximum and the scaler
	// keeps its relative cap alone.
	MaxBlockRepeats int         `gorm:"-" json:"-" prompt:"-"`
	Routines        []Routine   `gorm:"foreignKey:TrainingID;constraint:OnDelete:CASCADE" json:"routines" prompt:"Training routines"`
	Trajectory      *Trajectory `gorm:"foreignKey:TrainingID;constraint:OnDelete:SET NULL" json:"trajectory" prompt:"-"`

	CompletedAt      *time.Time `gorm:"type:timestamptz" json:"completed_at" prompt:"-"`
	CompletedIn      *int       `json:"completed_in" prompt:"-"`
	HasHealthSession bool       `gorm:"-" json:"has_health_session" prompt:"-"`
	CreatedAt        time.Time  `gorm:"type:timestamptz;default:now()" json:"created_at" prompt:"-"`
	UpdatedAt        time.Time  `gorm:"type:timestamptz;default:now()" json:"-"`

	UserID   uuid.UUID  `gorm:"type:uuid;not null" json:"user_id" prompt:"-"`
	User     User       `gorm:"constraint:OnDelete:CASCADE;" json:"-"`
	ParentID *uuid.UUID `gorm:"type:uuid" json:"parent_id" prompt:"-"`
	Parent   *Training  `gorm:"constraint:OnDelete:SET NULL;foreignKey:ParentID" json:"-"`
	GymID    *uuid.UUID `gorm:"type:uuid" json:"gym_id" prompt:"-"`
	Gym      *Gym       `gorm:"constraint:OnDelete:SET NULL;" json:"gym,omitempty" prompt:"-"`
	// PlanID and PlanDayID link a plan-generated
	// training to its plan and day identity (cycle 028).
	// PlanSnapshot is the day prescription as it was at
	// generation time; later plan edits never rewrite it.
	// PlanDeviations records every departure from the
	// snapshot. All four are empty on custom generation.
	PlanID         *uuid.UUID                          `gorm:"type:uuid" json:"plan_id,omitempty" prompt:"-"`
	PlanDayID      string                              `json:"plan_day_id,omitempty" prompt:"-"`
	PlanSnapshot   datatypes.JSONType[*PlanDay]        `gorm:"type:jsonb" json:"plan_snapshot,omitempty" prompt:"-"`
	PlanDeviations datatypes.JSONType[[]PlanDeviation] `gorm:"type:jsonb" json:"plan_deviations,omitempty" prompt:"-"`
	PlanChoices    datatypes.JSONType[[]PlanChoice]    `gorm:"type:jsonb" json:"plan_choices,omitempty" prompt:"-"`
}

// Routine represents a section of the training with a UUID ID and an explicit FK
type Routine struct {
	ID         string `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id" prompt:"-"`
	TrainingID string `gorm:"index;type:uuid;not null" json:"training_id" prompt:"-"`

	Position int     `gorm:"not null;default:0" json:"-" prompt:"-"`
	Type     string  `gorm:"not null" json:"name" prompt:"Phase;enum:warmup,work,cooldown"`
	Rest     int     `gorm:"not null" json:"rest" prompt:"Rest after routine (s)"`
	Blocks   []Block `json:"blocks" gorm:"foreignKey:RoutineID;constraint:OnDelete:CASCADE" prompt:"Exercise blocks"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// Block represents a block of exercises or a rest period with an ID of type UUID and an explicit FK
type Block struct {
	ID        string `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id" prompt:"-"`
	RoutineID string `gorm:"index;type:uuid;not null" json:"routine_id" prompt:"-"`

	Position   int        `gorm:"not null;default:0" json:"-" prompt:"-"`
	Repeats    int        `gorm:"not null" json:"repeats" prompt:"Sets/rounds"`
	Rest       int        `gorm:"not null" json:"rest" prompt:"Rest between repeats (s)"`
	Activities []Activity `json:"activities" gorm:"foreignKey:BlockID;constraint:OnDelete:CASCADE"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// Activity represents a single exercise or rest period with a UUID ID and an explicit FK
type Activity struct {
	ID      string `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id" prompt:"-"`
	BlockID string `gorm:"index;type:uuid;not null" json:"block_id" prompt:"-"`

	Position   int            `gorm:"not null;default:0" json:"-" prompt:"-"`
	ExerciseID string         `gorm:"not null" json:"exercise_id" prompt:"Exercise ID from list"`
	Name       string         `gorm:"not null" json:"name" prompt:"-"`
	Duration   int            `gorm:"not null" json:"duration" prompt:"Seconds (0 if using reps, mutually exclusive with reps)"`
	Reps       int            `gorm:"not null" json:"reps" prompt:"Rep count (0 if using duration, mutually exclusive with duration)"`
	WeightKg   float64        `gorm:"not null" json:"weight_kg" prompt:"kg (0=bodyweight, >0 for weighted equipment/modifiers)"`
	Modifiers  pq.StringArray `gorm:"type:text[]" json:"modifiers" prompt:"Modifier IDs (empty if none)"`
	Rest       int            `gorm:"not null" json:"rest" prompt:"Rest after (s)"`
	Detail     datatypes.JSON `gorm:"type:jsonb,not null" json:"detail" prompt:"-"`
	// PlanSlotID links a plan-generated activity to its
	// snapshot slot (cycle 028), so an in-session swap draws
	// from the slot alternatives. Empty on custom generation.
	PlanSlotID string `json:"plan_slot_id,omitempty" prompt:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// AfterFind folds the loaded trajectory steps into the trajectory
// accounting, so readers get models and costs without a second pass.
func (t *Training) AfterFind(_ *gorm.DB) error {
	t.Trajectory.Summarize()
	return nil
}

func (t Training) DaysSince() int {
	date := t.CreatedAt
	if t.CompletedAt != nil {
		date = *t.CompletedAt
	}
	return int(clock.Now().Sub(date).Hours() / 24)
}

// Validate checks that the training has valid structure.
func (t *Training) Validate(validExerciseIDs map[string]string, exerciseModes map[string]string, validModifierIDs, validRoutineTypes map[string]bool, weightedModifierIDs map[string]bool, weightedExerciseIDs map[string]bool, requireWarmupCooldown bool) error {
	if t.Name == "" {
		return &ValidationError{"empty_name", "training name is empty"}
	}
	if len(t.Routines) == 0 {
		return &ValidationError{"no_routines", "training has no routines"}
	}

	// count routine types to enforce exactly one warmup and one cooldown when required
	routineCounts := make(map[string]int)
	for _, routine := range t.Routines {
		routineCounts[routine.Type]++
	}

	if requireWarmupCooldown {
		if routineCounts["warmup"] != 1 {
			return &ValidationError{"missing_warmup", "training must have exactly one warmup routine"}
		}
		if routineCounts["cooldown"] != 1 {
			return &ValidationError{"missing_cooldown", "training must have exactly one cooldown routine"}
		}
	}

	for i, routine := range t.Routines {
		if routine.Type == "" {
			return &ValidationError{"missing_routine_type", "routine " + strconv.Itoa(i) + " has no type"}
		}
		if !validRoutineTypes[routine.Type] {
			return &ValidationError{"invalid_routine_type", "routine " + strconv.Itoa(i) + " has invalid type: " + routine.Type}
		}
		if routine.Rest < 0 {
			return &ValidationError{"negative_routine_rest", "routine " + strconv.Itoa(i) + " has negative rest"}
		}
		if len(routine.Blocks) == 0 {
			return &ValidationError{"no_blocks", "routine " + strconv.Itoa(i) + " has no blocks"}
		}
		for j, block := range routine.Blocks {
			if len(block.Activities) == 0 {
				return &ValidationError{"no_activities", "block " + strconv.Itoa(j) + " in routine " + strconv.Itoa(i) + " has no activities"}
			}
			if block.Repeats <= 0 {
				return &ValidationError{"zero_repeats", "block " + strconv.Itoa(j) + " in routine " + strconv.Itoa(i) + " has no repeats"}
			}
			if block.Rest < 0 {
				return &ValidationError{"negative_block_rest", "block " + strconv.Itoa(j) + " in routine " + strconv.Itoa(i) + " has negative rest"}
			}
			for k, activity := range block.Activities {
				if activity.ExerciseID == "" {
					return &ValidationError{"missing_exercise", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " has no exercise ID"}
				}
				canonical, ok := validExerciseIDs[util.NormalizeExerciseID(activity.ExerciseID)]
				if !ok {
					return &ValidationError{"invalid_exercise", "activity " + strconv.Itoa(k) + " has invalid exercise: " + activity.ExerciseID}
				}
				block.Activities[k].ExerciseID = canonical
				for _, mod := range activity.Modifiers {
					if !validModifierIDs[mod] {
						return &ValidationError{"invalid_modifier", "activity " + strconv.Itoa(k) + " has invalid modifier: " + mod}
					}
				}
				// weight_kg > 0 must have a weighted modifier (auto-attach adds "weight" before this runs)
				if activity.WeightKg > 0 {
					hasWeightedMod := false
					for _, mod := range activity.Modifiers {
						if weightedModifierIDs[mod] {
							hasWeightedMod = true
							break
						}
					}
					if !hasWeightedMod {
						return &ValidationError{"missing_weight_modifier", "activity " + strconv.Itoa(k) + " has weight_kg > 0 but no weighted modifier"}
					}
				}
				// weighted exercises must have weight_kg > 0
				if activity.WeightKg == 0 && weightedExerciseIDs[canonical] {
					return &ValidationError{"missing_weight", "activity " + strconv.Itoa(k) + " uses weighted exercise " + canonical + " but has weight_kg == 0"}
				}
				if activity.Duration == 0 && activity.Reps == 0 {
					return &ValidationError{"no_duration_or_reps", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " has neither duration nor reps"}
				}
				if mode := exerciseModes[canonical]; mode == "duration" && activity.Duration == 0 {
					return &ValidationError{"mode_mismatch", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " uses timer-only exercise " + canonical + " but has reps instead of duration"}
				} else if mode == "reps" && activity.Reps == 0 {
					return &ValidationError{"mode_mismatch", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " uses rep-only exercise " + canonical + " but has duration instead of reps"}
				}
				if activity.Duration < 0 {
					return &ValidationError{"negative_duration", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " has negative duration"}
				}
				if activity.Reps < 0 {
					return &ValidationError{"negative_reps", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " has negative reps"}
				}
				if activity.Rest < 0 {
					return &ValidationError{"negative_activity_rest", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " has negative rest"}
				}
				if activity.WeightKg < 0 {
					return &ValidationError{"negative_weight", "activity " + strconv.Itoa(k) + " in block " + strconv.Itoa(j) + " has negative weight"}
				}
			}
		}
	}

	// validate methodology (CalculateDuration and SetDuration switch on it)
	validMethodologies := map[string]bool{
		"strength": true, "supersets": true, "circuit": true, "emom": true, "amrap": true,
		"hiit": true, "for_time": true, "endurance": true, "mobility": true,
	}
	if !validMethodologies[t.Methodology] {
		return &ValidationError{"invalid_methodology", "invalid methodology: " + t.Methodology}
	}

	return nil
}

// ValidateDuration checks that the generated duration is within tolerance of
// the user's request. Must be called after SetDuration has scaled block repeats.
func (t *Training) ValidateDuration(userRequestedMinutes int) error {
	if userRequestedMinutes > 0 {
		requestedSecs := float64(userRequestedMinutes * 60)
		actualSecs := float64(t.CalculateDuration())
		if actualSecs < requestedSecs*(1-durationTolerancePct) || actualSecs > requestedSecs*(1+durationTolerancePct) {
			return &ValidationError{"duration_mismatch", "generated duration " + strconv.Itoa(int(actualSecs)/60) + "m deviates too much from requested " + strconv.Itoa(userRequestedMinutes) + "m"}
		}
	}
	return nil
}

// Activities returns unique work activities for capability tracking.
func (t *Training) Activities() []*Activity {
	seen := make(map[string]bool)
	var activities []*Activity
	for i := range t.Routines {
		// only include activities from work routines
		if t.Routines[i].Type != "work" {
			continue
		}
		for j := range t.Routines[i].Blocks {
			for k := range t.Routines[i].Blocks[j].Activities {
				a := &t.Routines[i].Blocks[j].Activities[k]
				if seen[a.ExerciseID] {
					continue
				}
				seen[a.ExerciseID] = true
				activities = append(activities, a)
			}
		}
	}
	return activities
}

// Clone creates a deep copy of the training for a new user, clearing IDs and setting ParentID
func (t Training) Clone(newUserID uuid.UUID) Training {
	data, _ := json.Marshal(t)
	var clone Training
	json.Unmarshal(data, &clone)

	clone.ID = uuid.UUID{}
	clone.UserID = newUserID
	clone.ParentID = &t.ID
	// steps belong to the original generation run: the clone starts with none
	clone.Trajectory = nil
	clone.CompletedAt = nil
	clone.CompletedIn = nil
	// the still-sore declaration belongs to the user who made it
	// for the original generation, never to the clone's owner
	clone.StillSoreMuscles = datatypes.JSONType[[]string]{}
	clone.CreatedAt = time.Time{}
	clone.UpdatedAt = time.Time{}
	clone.GymID = nil // gym belongs to original user
	// plan state is owner-only and never transfers to a clone
	clone.PlanID = nil
	clone.PlanDayID = ""
	clone.PlanSnapshot = datatypes.JSONType[*PlanDay]{}
	clone.PlanDeviations = datatypes.JSONType[[]PlanDeviation]{}
	clone.PlanChoices = datatypes.JSONType[[]PlanChoice]{}

	for i := range clone.Routines {
		clone.Routines[i].ID = ""
		clone.Routines[i].TrainingID = ""
		clone.Routines[i].Position = t.Routines[i].Position
		clone.Routines[i].CreatedAt = time.Time{}
		clone.Routines[i].UpdatedAt = time.Time{}
		for j := range clone.Routines[i].Blocks {
			clone.Routines[i].Blocks[j].ID = ""
			clone.Routines[i].Blocks[j].RoutineID = ""
			clone.Routines[i].Blocks[j].Position = t.Routines[i].Blocks[j].Position
			clone.Routines[i].Blocks[j].CreatedAt = time.Time{}
			clone.Routines[i].Blocks[j].UpdatedAt = time.Time{}
			for k := range clone.Routines[i].Blocks[j].Activities {
				clone.Routines[i].Blocks[j].Activities[k].ID = ""
				clone.Routines[i].Blocks[j].Activities[k].BlockID = ""
				clone.Routines[i].Blocks[j].Activities[k].Position = t.Routines[i].Blocks[j].Activities[k].Position
				clone.Routines[i].Blocks[j].Activities[k].CreatedAt = time.Time{}
				clone.Routines[i].Blocks[j].Activities[k].UpdatedAt = time.Time{}
				clone.Routines[i].Blocks[j].Activities[k].PlanSlotID = ""
			}
		}
	}

	return clone
}

// PurgeRepsDuration enforces mutual exclusivity between reps and duration on activities.
// when both are set, durationBased (sourced from the methodology record) decides which
// one to zero out: true → keep duration, false → keep reps.
func (t *Training) PurgeRepsDuration(durationBased bool) {
	for i := range t.Routines {
		for j := range t.Routines[i].Blocks {
			for k := range t.Routines[i].Blocks[j].Activities {
				a := &t.Routines[i].Blocks[j].Activities[k]
				if a.Reps > 0 && a.Duration > 0 {
					if durationBased {
						a.Reps = 0
					} else {
						a.Duration = 0
					}
				}
			}
		}
	}
}

// ActivityWorkDuration returns the effective work duration for an
// activity, mirroring the app's IntervalController heuristic. It is
// the single source for the seconds one set takes: the duration
// builder, the rest floor and external consumers read it here.
func ActivityWorkDuration(a Activity) int {
	if a.Duration > 0 {
		return a.Duration
	}
	if a.Reps > 0 {
		return a.Reps * WeightActivityDurationPerRep
	}
	return 30
}

// EffectiveRestAfter returns the rest that follows one occurrence
// of the activity at index inside a block repeat, under the same
// interval semantics the duration builder plays: inside a repeat
// the activity rest stands; at the end of a repeat the block rest
// is preferred and the activity rest is the fallback. The two
// rests never sum. An out-of-range index rests zero. The final
// occurrence of a training plays no trailing rest; that omission
// belongs to the duration builder, not to this accessor.
func (b Block) EffectiveRestAfter(index int) int {
	if index < 0 || index >= len(b.Activities) {
		return 0
	}
	if index == len(b.Activities)-1 && b.Rest > 0 {
		return b.Rest
	}
	return b.Activities[index].Rest
}

// EffectiveInterval returns the seconds between the end of one set
// of the activity at index and the start of its next set in the
// same block rotation: its effective rest after, plus the work and
// effective rest of every other station the rotation passes. A
// straight-sets block reports its effective rest alone. The value
// describes the rotation as programmed; a block repeated once has
// no next set, and callers that floor the interval decide that
// case themselves.
func (b Block) EffectiveInterval(index int) int {
	if index < 0 || index >= len(b.Activities) {
		return 0
	}
	interval := b.EffectiveRestAfter(index)
	for k, other := range b.Activities {
		if k == index {
			continue
		}
		interval += ActivityWorkDuration(other) + b.EffectiveRestAfter(k)
	}
	return interval
}

// calcIntervalDuration computes total seconds for routines matching any of the given types,
// using the same interval-building logic as the app's IntervalController.
func (t *Training) calcIntervalDuration(routineTypes ...string) int {
	allowed := make(map[string]bool, len(routineTypes))
	for _, rt := range routineTypes {
		allowed[rt] = true
	}

	// collect matching routines preserving order
	var routines []Routine
	for _, r := range t.Routines {
		if allowed[r.Type] {
			routines = append(routines, r)
		}
	}

	type interval struct {
		isRest   bool
		duration int
	}
	var intervals []interval

	addRest := func(dur int) {
		if len(intervals) > 0 && intervals[len(intervals)-1].isRest {
			// rest merging: consecutive rests → keep longer
			if dur > intervals[len(intervals)-1].duration {
				intervals[len(intervals)-1].duration = dur
			}
		} else {
			intervals = append(intervals, interval{isRest: true, duration: dur})
		}
	}

	for ri, routine := range routines {
		for bi, block := range routine.Blocks {
			for repeat := 0; repeat < block.Repeats; repeat++ {
				for ai, activity := range block.Activities {
					isLastInRepeat := ai == len(block.Activities)-1

					intervals = append(intervals, interval{isRest: false, duration: ActivityWorkDuration(activity)})

					isLastRoutine := ri == len(routines)-1
					isLastBlock := bi == len(routine.Blocks)-1
					isLastRepeat := repeat == block.Repeats-1
					isLastOfTraining := isLastRoutine && isLastBlock && isLastRepeat && isLastInRepeat

					if !isLastOfTraining {
						if rest := block.EffectiveRestAfter(ai); rest > 0 {
							addRest(rest)
						}
					}
				}
			}
		}

		if routine.Rest > 0 && ri < len(routines)-1 {
			addRest(routine.Rest)
		}
	}

	total := 0
	for _, iv := range intervals {
		total += iv.duration
	}
	return total
}

// CalculateDuration returns total training duration in seconds, handling
// methodology-specific routing (interval, emom, amrap, for_time).
func (t *Training) CalculateDuration() int {
	switch t.Methodology {
	case "emom":
		warmup := t.calcIntervalDuration("warmup")
		cooldown := t.calcIntervalDuration("cooldown")
		work := 0
		for _, r := range t.Routines {
			if r.Type == "work" {
				for i, b := range r.Blocks {
					work += b.Repeats * 60
					// add inter-block rest (skip last block)
					if i < len(r.Blocks)-1 && b.Rest > 0 {
						work += b.Rest
					}
				}
			}
		}
		return warmup + work + cooldown

	case "amrap":
		// amrap work duration is stored in t.Duration (set by SetDuration)
		warmup := t.calcIntervalDuration("warmup")
		cooldown := t.calcIntervalDuration("cooldown")
		return warmup + t.Duration + cooldown

	default:
		// interval-based: strength, circuit, hiit, for_time, mobility, endurance
		return t.calcIntervalDuration("warmup", "work", "cooldown")
	}
}

// workBudget returns the available work seconds after subtracting warmup/cooldown
// from the user's requested duration.
func (t *Training) workBudget(userRequestedMinutes int) int {
	return userRequestedMinutes*60 - t.calcIntervalDuration("warmup") - t.calcIntervalDuration("cooldown")
}

// blockHasLongDuration reports whether a block carries a
// continuous-bout activity (see LongDurationSeconds).
func blockHasLongDuration(b *Block) bool {
	for _, activity := range b.Activities {
		if activity.Duration >= LongDurationSeconds {
			return true
		}
	}
	return false
}

// blockProtected reports whether a block carries a protected
// exercise the scaler must not move.
func blockProtected(b *Block, protected map[string]bool) bool {
	for _, activity := range b.Activities {
		if protected[activity.ExerciseID] {
			return true
		}
	}
	return false
}

// scaleRepeats iteratively adjusts the given blocks' repeats ±1 to get
// CalculateDuration() as close as possible to targetDuration seconds.
// preserves the proportional ratio between blocks as set by the LLM:
// when scaling up, prefers the block with the lowest current/original ratio;
// when scaling down, prefers the block with the highest ratio.
// Each block stays within [1, 2x its original repeats] and, when
// the methodology declares a repeat maximum, never past it
// (cycle 041): duration compliance is never bought by inflating
// a block outside its declared shape. If the structure can't
// reach the target within that, ValidateDuration will
// reject it and trigger a retry with a better structure — or, for the
// finer knobs below, scalePhaseRepeats/scaleFine take over.
func (t *Training) scaleRepeats(blocks []*Block, targetDuration int, protected map[string]bool, maxRepeats int) {
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	if len(blocks) == 0 {
		return
	}

	// snapshot LLM-assigned repeats to preserve proportional scaling
	original := make([]int, len(blocks))
	for i, b := range blocks {
		original[i] = max(b.Repeats, 1)
	}

	current := t.CalculateDuration()
	for range 500 {
		diff := targetDuration - current
		if diff == 0 {
			break
		}

		bestIdx := -1
		bestDist := abs(diff)
		bestRatio := 0.0

		if diff > 0 {
			for i, b := range blocks {
				// don't scale beyond 2× the LLM-assigned repeats — if the structure
				// can't reach the target within that, ValidateDuration will reject it
				// and trigger a retry with a better structure. A protected
				// block never moves, and a long-duration bout never gains
				// a repeat: the fine scaler extends its duration instead,
				// so one continuous bout stays one bout.
				if b.Repeats >= 2*original[i] || (maxRepeats > 0 && b.Repeats >= maxRepeats) ||
					blockProtected(b, protected) || blockHasLongDuration(b) {
					continue
				}
				b.Repeats++
				d := abs(targetDuration - t.CalculateDuration())
				b.Repeats--
				if d > bestDist {
					continue
				}
				ratio := float64(b.Repeats) / float64(original[i])
				// prefer block with lowest scale ratio (least inflated),
				// fall back to closest distance as tiebreaker
				if bestIdx < 0 || ratio < bestRatio || (ratio == bestRatio && d < bestDist) {
					bestDist = d
					bestIdx = i
					bestRatio = ratio
				}
			}
		} else {
			for i, b := range blocks {
				if b.Repeats <= 1 || blockProtected(b, protected) {
					continue
				}
				b.Repeats--
				d := abs(targetDuration - t.CalculateDuration())
				b.Repeats++
				if d > bestDist {
					continue
				}
				ratio := float64(b.Repeats) / float64(original[i])
				// prefer block with highest scale ratio (most inflated)
				if bestIdx < 0 || ratio > bestRatio || (ratio == bestRatio && d < bestDist) {
					bestDist = d
					bestIdx = i
					bestRatio = ratio
				}
			}
		}

		if bestIdx < 0 {
			break
		}
		if diff > 0 {
			blocks[bestIdx].Repeats++
		} else {
			blocks[bestIdx].Repeats--
		}
		current = t.CalculateDuration()
		log.Debug().
			Int("block", bestIdx).Int("repeats", blocks[bestIdx].Repeats).
			Int("duration", current).Int("target", targetDuration).
			Bool("increased", diff > 0).
			Msg("scaled block repeats")
	}
}

// scaleWorkRepeats iteratively adjusts work block repeats ±1 to get
// CalculateDuration() as close as possible to targetDuration seconds.
func (t *Training) scaleWorkRepeats(targetDuration int, protected map[string]bool) {
	var blocks []*Block
	for i := range t.Routines {
		if t.Routines[i].Type != "work" {
			continue
		}
		for j := range t.Routines[i].Blocks {
			blocks = append(blocks, &t.Routines[i].Blocks[j])
		}
	}
	t.scaleRepeats(blocks, targetDuration, protected, t.MaxBlockRepeats)
}

// scalePhaseRepeats is the same greedy repeat scaling over the
// warmup/cooldown blocks, which scaleWorkRepeats never touches. A
// warmup emitted with repeats=2 costs a whole extra round of
// warmup against the duration budget (observed 5/25 quantified runs,
// up to 4m30 warmup on a 25-minute request); scaling it to 1 is the
// cheapest sub-repeat correction available. Like work repeats, each
// block stays within [1, 2x its original repeats].
func (t *Training) scalePhaseRepeats(targetDuration int) {
	var blocks []*Block
	for i := range t.Routines {
		if t.Routines[i].Type == "work" {
			continue
		}
		for j := range t.Routines[i].Blocks {
			blocks = append(blocks, &t.Routines[i].Blocks[j])
		}
	}
	t.scaleRepeats(blocks, targetDuration, nil, 0)
}

// withinDurationBand reports whether the computed duration falls in
// the same ±durationTolerancePct band ValidateDuration enforces.
func (t *Training) withinDurationBand(targetDuration int) bool {
	actual := float64(t.CalculateDuration())
	low := float64(targetDuration) * (1 - durationTolerancePct)
	high := float64(targetDuration) * (1 + durationTolerancePct)
	return actual >= low && actual <= high
}

// cloneRoutines deep-copies a routine slice through JSON, so a scaler
// can restore a pristine state while evaluating candidate steps.
func cloneRoutines(routines []Routine) []Routine {
	data, _ := json.Marshal(routines)
	var out []Routine
	_ = json.Unmarshal(data, &out)
	return out
}

// scaleFine adjusts the duration with sub-repeat granularity, for the
// structures no repeat count can land in band: one repeat costs
// 6-10 minutes while the tolerance band is 4.5-7.5 minutes wide, so
// two adjacent repeat counts can straddle it (quantified run 4, 20
// min real catalog: repeats=1 -> 16.0 min, repeats=2 -> 25.1 min,
// band 17-23). Each pass applies one uniform step to every work
// activity or block — rests, then reps/durations — and keeps the step
// that lands closest to the target; it stops in band or when no step
// improves the distance. Uniform steps preserve the program's
// internal balance (no single station loses all its rest or reps).
// Bounds keep the program recognizable: activity rest never below 0
// (work block rest never below 30 s), reps never below 6 or half the
// original, durations never below 20 s or half the original, and
// nothing above twice the original (reps/durations) or the observed
// sane caps (activity rest 30 s, block rest 90 s). Activities with
// both reps and duration set are left to PurgeRepsDuration
// downstream; for emom the work knobs are no-ops by construction
// (work is repeats x 60 s) and only the phase repeats move the total.
func (t *Training) scaleFine(targetDuration int, protected map[string]bool) {
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	if t.withinDurationBand(targetDuration) {
		return
	}

	// immutable reference for the original values the bounds derive
	// from. Evaluation restores from a per-pass snapshot instead:
	// restoring to the entry state would replay the first applied
	// step forever and stall the loop.
	original := cloneRoutines(t.Routines)

	// one uniform step of a knob; over=false scales the session up.
	// Reports whether any field actually moved.
	apply := func(kind string, over bool) bool {
		moved := false
		for ri := range t.Routines {
			if t.Routines[ri].Type != "work" {
				continue
			}
			for bi := range t.Routines[ri].Blocks {
				blk := &t.Routines[ri].Blocks[bi]
				if blockProtected(blk, protected) {
					continue
				}
				origBlk := original[ri].Blocks[bi]
				switch kind {
				case "blockRest":
					if over {
						if blk.Rest > 30 {
							blk.Rest = max(blk.Rest-t.RestStepSeconds, 30)
							moved = true
						}
					} else if blk.Rest < 90 {
						blk.Rest = min(blk.Rest+t.RestStepSeconds, 90)
						moved = true
					}
				case "rest":
					for ai := range blk.Activities {
						a := &blk.Activities[ai]
						if over {
							if a.Rest > 0 {
								a.Rest = max(a.Rest-t.RestStepSeconds, 0)
								moved = true
							}
						} else if a.Rest < 30 {
							a.Rest = min(a.Rest+t.RestStepSeconds, 30)
							moved = true
						}
					}
				case "reps":
					for ai := range blk.Activities {
						a := &blk.Activities[ai]
						orig := origBlk.Activities[ai]
						if a.Duration > 0 || a.Reps == 0 {
							continue
						}
						if over {
							floor := max(6, orig.Reps/2)
							if a.Reps > floor {
								a.Reps--
								moved = true
							}
						} else if a.Reps < 2*orig.Reps {
							a.Reps++
							moved = true
						}
					}
				case "duration":
					for ai := range blk.Activities {
						a := &blk.Activities[ai]
						orig := origBlk.Activities[ai]
						if a.Reps > 0 || a.Duration == 0 {
							continue
						}
						if over {
							floor := max(20, orig.Duration/2)
							if a.Duration > floor {
								a.Duration = max(a.Duration-5, floor)
								moved = true
							}
						} else if a.Duration < 2*orig.Duration {
							a.Duration += 5
							moved = true
						}
					}
				}
			}
		}
		return moved
	}

	// knob order is the tiebreaker: rest first, the least invasive
	// change to the prescribed work.
	knobs := []string{"rest", "blockRest", "reps", "duration"}
	current := t.CalculateDuration()
	for range 100 {
		if t.withinDurationBand(targetDuration) {
			break
		}
		over := current > targetDuration
		// the pass base: candidate steps are evaluated from the
		// state this pass starts from, then reverted to it.
		base := cloneRoutines(t.Routines)
		restore := func() {
			t.Routines = cloneRoutines(base)
		}
		bestKnob := ""
		bestDist := abs(targetDuration - current)
		for _, knob := range knobs {
			if !apply(knob, over) {
				continue
			}
			if d := abs(targetDuration - t.CalculateDuration()); d < bestDist {
				bestDist = d
				bestKnob = knob
			}
			restore()
		}
		if bestKnob == "" {
			break
		}
		apply(bestKnob, over)
		current = t.CalculateDuration()
		log.Debug().
			Str("knob", bestKnob).Int("duration", current).Int("target", targetDuration).
			Bool("over", over).
			Msg("scaled training volume")
	}
}

// SetDuration computes and sets t.Duration based on methodology.
// userRequestedMinutes is the user's requested total duration in minutes.
// for non-amrap methodologies, it scales block repeats to match the target duration.
func (t *Training) SetDuration(userRequestedMinutes int) {
	t.SetDurationProtected(userRequestedMinutes, nil)
}

// SetDurationProtected is SetDuration with protected exercises the
// scaler never moves: an explicit opener pin keeps its asked
// minutes and its single repeat while the work around it scales.
// A long-duration block is never protected by identity alone —
// it only refuses repeat increments (see LongDurationSeconds);
// its duration still extends through the fine scaler.
func (t *Training) SetDurationProtected(userRequestedMinutes int, protected map[string]bool) {
	switch t.Methodology {
	case "amrap":
		work := max(t.workBudget(userRequestedMinutes), 60)
		t.Duration = work

	default:
		// interval-based + emom: iteratively adjust work block repeats,
		// then warmup/cooldown repeats, then sub-repeat volume, so a
		// structure no repeat count can land in band still gets there
		// instead of failing ValidateDuration and retrying from scratch.
		target := userRequestedMinutes * 60
		t.QuantizeRests()
		t.scaleWorkRepeats(target, protected)
		if !t.withinDurationBand(target) {
			t.scalePhaseRepeats(target)
		}
		if !t.withinDurationBand(target) {
			t.scaleFine(target, protected)
		}
		t.Duration = t.CalculateDuration()
	}
}
