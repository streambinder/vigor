// Package actor defines the weekly intention schema and the two actors
// that produce it: the provider LLM client and a deterministic stub. The
// actor sees only user-visible information: visible profile fields, the
// persona brief, diary, sensations, readiness and circumstances. It never
// sees latent capacity, traits, event priors or health generator values.
package actor

import (
	"context"
	"fmt"
	"strings"

	"github.com/streambinder/vigor/lifecycle/profiles"
)

// DayIntention is one day of a proposed week. Action is one of train,
// rest, external, travel, illness, pain, skip. Event is one of the
// canonical event names or empty. Flags are exercise flags from the
// knowledge vocabulary only; partner and the prompt switches are
// booleans, never flags. DurationMin agrees with Prompt: when the
// prompt writes a complete program, the duration is the estimate of
// that program's length, not the usual session length (cycle 075).
type DayIntention struct {
	Action         string   `json:"action"`
	Gym            string   `json:"gym,omitempty"`
	DurationMin    int      `json:"duration_min,omitempty"`
	Prompt         string   `json:"prompt,omitempty"`
	Type           string   `json:"type,omitempty"`
	Methodology    string   `json:"methodology,omitempty"`
	Flags          []string `json:"flags,omitempty"`
	Muscles        []string `json:"muscles,omitempty"`
	WithPartner    bool     `json:"with_partner,omitempty"`
	DisableDefault bool     `json:"disable_default,omitempty"`
	DisableGym     bool     `json:"disable_gym,omitempty"`
	// SkipWarmup is the per-session skip warmup/cooldown
	// toggle (cycle 088): nil keeps the profile preference,
	// a value overrides it for this session only.
	SkipWarmup   *bool         `json:"skip_warmup,omitempty"`
	StateActions []StateAction `json:"state_actions,omitempty"`
	// Goals is the session goals override (cycle 089): the
	// goals this session generates for, replacing the
	// profile goals for one generation. Empty keeps them.
	Goals []string `json:"goals,omitempty"`
	// VariantActions are the generation-variant edits the
	// actor proposes for the day (cycle 089).
	VariantActions []VariantAction `json:"variant_actions,omitempty"`
	ExternalKind   string          `json:"external_kind,omitempty"`
	Event          string          `json:"event,omitempty"`
	Comment        string          `json:"comment,omitempty"`
}

// StateAction is one closed-schema state edit the actor
// proposes for a day (cycle 088): gym create, equipment edit,
// delete and default switch, gym prompt and modifier variant
// edits, sticky prompt edit, favorite exercise and equipment
// add/remove, profile goals, limitations, conditions and
// injury edits, and an ad hoc custom location create. The
// engine disposes each action against the live state and the
// backend service layer; the actor never writes state itself.
// Fields are kind-scoped: Gym names the target or new gym,
// Equipment the new equipment set or the favorite equipment
// item, Exercise the favorite exercise, Values the new
// profile list, Text the prompt, limitation, condition or
// injury description, ModifierVariants the selectable weights
// per modifier ID.
type StateAction struct {
	Kind             string               `json:"kind"`
	Gym              string               `json:"gym,omitempty"`
	Equipment        []string             `json:"equipment,omitempty"`
	Exercise         string               `json:"exercise,omitempty"`
	Values           []string             `json:"values,omitempty"`
	Text             string               `json:"text,omitempty"`
	ModifierVariants map[string][]float64 `json:"modifier_variants,omitempty"`
}

// StateActionKinds lists the accepted StateAction kinds.
var StateActionKinds = []string{
	"gym-create", "gym-equipment", "gym-delete", "gym-default",
	"gym-prompt", "gym-modifier-variants", "sticky-prompt",
	"favorite-exercise-add", "favorite-exercise-remove",
	"favorite-equipment-add", "favorite-equipment-remove",
	"profile-goals", "profile-limitations", "profile-conditions",
	"profile-injury", "custom-location",
}

// VariantAction is one closed-schema generation variant
// the actor proposes for a day (cycle 089): flow session,
// refine with critique, alternative random or catalog swap,
// edit override, copy of an own training, partner add after
// generation, delete training, plan create, edit, archive
// and restore, plan day choice, progress read. The engine
// disposes each action through the backend service layer;
// the actor never writes state itself. Fields are
// kind-scoped: Text the critique, flow prompt or plan name,
// Exercise the catalog swap target, DurationMin the flow
// length, Muscles the flow target muscles.
type VariantAction struct {
	Kind        string   `json:"kind"`
	Text        string   `json:"text,omitempty"`
	Exercise    string   `json:"exercise,omitempty"`
	DurationMin int      `json:"duration_min,omitempty"`
	Muscles     []string `json:"muscles,omitempty"`
}

// VariantActionKinds lists the accepted VariantAction kinds.
var VariantActionKinds = []string{
	"flow", "refine", "alternative-random", "alternative-catalog",
	"edit-override", "copy-training", "partner-add",
	"delete-training", "plan-create", "plan-edit",
	"plan-archive", "plan-restore", "plan-day", "progress-read",
}

// Vocabulary is the closed type, methodology and flag ID sets from
// knowledge/features, loaded by the engine and carried on the
// request, plus the goal, equipment, modifier and exercise ID
// sets state actions choose from and the live gym names. No list
// is hardcoded here. An empty list leaves that dimension
// unchecked: the declared fallback for a run without a features
// directory.
type Vocabulary struct {
	Types         []string
	Methodologies []string
	Flags         []string
	Goals         []string
	Equipment     []string
	Modifiers     []string
	Exercises     []string
	Gyms          []string
}

// WeekPlan is exactly seven day intentions, Monday first.
type WeekPlan struct {
	Days []DayIntention `json:"days"`
}

// Request is everything an actor may see for one week. Profile carries
// latent fields for the engine's convenience; prompt construction reads
// visible fields and the brief only.
type Request struct {
	Profile       profiles.Profile
	WeekStart     string
	Diary         []string
	Sensations    []string
	Readiness     *int
	Circumstances []string
	Vocabulary    Vocabulary
}

// Actor plans one week of intentions.
type Actor interface {
	PlanWeek(ctx context.Context, req Request) (WeekPlan, error)
	Name() string
}

// Actions lists the accepted DayIntention actions.
var Actions = []string{"train", "rest", "external", "travel", "illness", "pain", "skip"}

// Events lists the accepted DayIntention events.
var Events = []string{
	"poor-sleep", "stress", "schedule-disruption", "equipment-unavailable",
	"device-gap", "travel", "pain-flare", "illness", "injury", "goal-change",
	"gym-change", "major-life-change", "none",
}

// Validate checks a week plan against the intention schema and,
// when the vocabulary carries them, the closed type, methodology
// and flag ID sets. Errors name the valid set so the provider
// correction loop can repair the reply.
func Validate(plan WeekPlan, vocab Vocabulary) error {
	if len(plan.Days) != 7 {
		return fmt.Errorf("week plan has %d days, want exactly 7", len(plan.Days))
	}
	for i, day := range plan.Days {
		if !contains(Actions, day.Action) {
			return fmt.Errorf("day %d: unknown action %q", i, day.Action)
		}
		if day.Event != "" && !contains(Events, day.Event) {
			return fmt.Errorf("day %d: unknown event %q", i, day.Event)
		}
		if day.Gym != "" {
			// Live gym names plus the travel bundles the
			// system prompt allows while travelling.
			_, bundle := profiles.Bundles[day.Gym]
			known := contains(vocab.Gyms, day.Gym) || bundle
			if !known {
				return fmt.Errorf("day %d: unknown gym %q", i, day.Gym)
			}
		}
		for _, action := range day.StateActions {
			if err := validateStateAction(action, vocab); err != nil {
				return fmt.Errorf("day %d: %w", i, err)
			}
		}
		for _, goal := range day.Goals {
			if len(vocab.Goals) > 0 && !contains(vocab.Goals, goal) {
				return fmt.Errorf("day %d: unknown session goal %q (valid: %s)",
					i, goal, strings.Join(vocab.Goals, ", "))
			}
		}
		for _, action := range day.VariantActions {
			if err := validateVariantAction(action, vocab); err != nil {
				return fmt.Errorf("day %d: %w", i, err)
			}
		}
		if day.DurationMin < 0 || day.DurationMin > 240 {
			return fmt.Errorf("day %d: duration %d out of range 0-240", i, day.DurationMin)
		}
		if day.Action == "train" && day.DurationMin == 0 {
			return fmt.Errorf("day %d: train day without duration", i)
		}
		for _, muscle := range day.Muscles {
			if !contains(profiles.Muscles, muscle) {
				return fmt.Errorf("day %d: unknown muscle %q", i, muscle)
			}
		}
		if day.Type != "" && len(vocab.Types) > 0 && !contains(vocab.Types, day.Type) {
			return fmt.Errorf("day %d: unknown type %q (valid: %s)",
				i, day.Type, strings.Join(vocab.Types, ", "))
		}
		if day.Methodology != "" && len(vocab.Methodologies) > 0 &&
			!contains(vocab.Methodologies, day.Methodology) {
			return fmt.Errorf("day %d: unknown methodology %q (valid: %s)",
				i, day.Methodology, strings.Join(vocab.Methodologies, ", "))
		}
		for _, flag := range day.Flags {
			if len(vocab.Flags) > 0 && !contains(vocab.Flags, flag) {
				return fmt.Errorf("day %d: unknown flag %q (valid exercise flags: %s; "+
					"partner and prompt switches are the with_partner, disable_default "+
					"and disable_gym booleans, never flags)",
					i, flag, strings.Join(vocab.Flags, ", "))
			}
		}
	}
	return nil
}

// validateStateAction checks one state action against the
// closed kind set and, when loaded, the knowledge vocabulary.
// Errors name the valid set so the provider correction loop can
// repair the reply. Live-state rules (the gym exists, the
// favorite is present) are the engine disposition, not schema.
func validateStateAction(action StateAction, vocab Vocabulary) error {
	if !contains(StateActionKinds, action.Kind) {
		return fmt.Errorf("unknown state action kind %q (valid: %s)",
			action.Kind, strings.Join(StateActionKinds, ", "))
	}
	needGym := map[string]bool{
		"gym-create": true, "gym-equipment": true, "gym-delete": true,
		"gym-default": true, "gym-prompt": true,
		"gym-modifier-variants": true, "custom-location": true,
	}
	if needGym[action.Kind] && action.Gym == "" {
		return fmt.Errorf("state action %s without gym name", action.Kind)
	}
	switch action.Kind {
	case "gym-create", "gym-equipment", "custom-location":
		if len(action.Equipment) == 0 {
			return fmt.Errorf("state action %s without equipment", action.Kind)
		}
	case "favorite-exercise-add", "favorite-exercise-remove":
		if action.Exercise == "" {
			return fmt.Errorf("state action %s without exercise", action.Kind)
		}
		if len(vocab.Exercises) > 0 && !contains(vocab.Exercises, action.Exercise) {
			return fmt.Errorf("state action %s: unknown exercise %q",
				action.Kind, action.Exercise)
		}
	case "favorite-equipment-add", "favorite-equipment-remove":
		if len(action.Equipment) != 1 {
			return fmt.Errorf("state action %s wants exactly one equipment item",
				action.Kind)
		}
	case "profile-goals", "profile-limitations", "profile-conditions":
		if len(action.Values) == 0 {
			return fmt.Errorf("state action %s without values", action.Kind)
		}
	case "sticky-prompt", "profile-injury":
		if action.Text == "" {
			return fmt.Errorf("state action %s without text", action.Kind)
		}
	case "gym-modifier-variants":
		if len(action.ModifierVariants) == 0 {
			return fmt.Errorf("state action %s without modifier variants",
				action.Kind)
		}
	}
	for _, equipment := range action.Equipment {
		if len(vocab.Equipment) > 0 && !contains(vocab.Equipment, equipment) &&
			!contains(vocab.Modifiers, equipment) {
			return fmt.Errorf("state action %s: unknown equipment %q",
				action.Kind, equipment)
		}
	}
	if action.Kind == "profile-goals" {
		for _, goal := range action.Values {
			if len(vocab.Goals) > 0 && !contains(vocab.Goals, goal) {
				return fmt.Errorf("state action profile-goals: unknown goal %q (valid: %s)",
					goal, strings.Join(vocab.Goals, ", "))
			}
		}
	}
	for modifier, weights := range action.ModifierVariants {
		if len(vocab.Modifiers) > 0 && !contains(vocab.Modifiers, modifier) {
			return fmt.Errorf("state action %s: unknown modifier %q (valid: %s)",
				action.Kind, modifier, strings.Join(vocab.Modifiers, ", "))
		}
		if len(weights) == 0 {
			return fmt.Errorf("state action %s: modifier %q without weights",
				action.Kind, modifier)
		}
		for _, weight := range weights {
			if weight <= 0 {
				return fmt.Errorf("state action %s: modifier %q weight %v not positive",
					action.Kind, modifier, weight)
			}
		}
	}
	return nil
}

// validateVariantAction checks one variant action against
// the closed kind set and, when loaded, the knowledge
// vocabulary. Live-state rules (a training exists to refine,
// a plan exists to archive) are the engine disposition, not
// schema.
func validateVariantAction(action VariantAction, vocab Vocabulary) error {
	if !contains(VariantActionKinds, action.Kind) {
		return fmt.Errorf("unknown variant action kind %q (valid: %s)",
			action.Kind, strings.Join(VariantActionKinds, ", "))
	}
	switch action.Kind {
	case "refine":
		if action.Text == "" {
			return fmt.Errorf("variant action refine without critique text")
		}
	case "alternative-catalog":
		if action.Exercise == "" {
			return fmt.Errorf("variant action alternative-catalog without exercise")
		}
		if len(vocab.Exercises) > 0 && !contains(vocab.Exercises, action.Exercise) {
			return fmt.Errorf("variant action alternative-catalog: unknown exercise %q",
				action.Exercise)
		}
	case "flow":
		if action.DurationMin != 0 &&
			(action.DurationMin < 10 || action.DurationMin > 30) {
			return fmt.Errorf("variant action flow duration %d out of range 10-30",
				action.DurationMin)
		}
	}
	for _, muscle := range action.Muscles {
		if !contains(profiles.Muscles, muscle) {
			return fmt.Errorf("variant action %s: unknown muscle %q",
				action.Kind, muscle)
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

// systemPrompt renders the actor instructions with the closed
// vocabulary enumerated from knowledge, so the model chooses from
// the same ID sets Validate enforces. Without a vocabulary the
// dimensions stay affinity-only, the declared fallback.
func systemPrompt(vocab Vocabulary) string {
	var b strings.Builder
	b.WriteString(`You are the simulated user of a training app, planning one week.
Reply with a single JSON object and nothing else:
{"days":[{"action":"train","gym":"full-gym","duration_min":45,"prompt":"...","type":"free_weights","methodology":"strength","flags":[],"muscles":["chest"],"with_partner":false,"disable_default":false,"disable_gym":false,"event":"none","comment":"..."}, ...]}
Exactly 7 days, Monday first.
action is one of: train, rest, external, travel, illness, pain, skip.
event is one of: poor-sleep, stress, schedule-disruption, equipment-unavailable, device-gap, travel, pain-flare, illness, injury, goal-change, gym-change, major-life-change, none.
gym is a gym name from the profile gyms listed below, or hotel/bodyweight while travelling.
skip_warmup is optional: set true or false to override the warmup/cooldown preference for that session only, omit to keep it.
goals is optional: session goals for that day only, replacing your profile goals for one generation.
variant_actions is optional: a list of app generation variants you use that day, each {"kind": "...", "text": "...", "exercise": "...", "duration_min": 15, "muscles": [...]}. kind is one of: flow, refine, alternative-random, alternative-catalog, edit-override, copy-training, partner-add, delete-training, plan-create, plan-edit, plan-archive, plan-restore, plan-day, progress-read. refine carries your critique in text, alternative-catalog the catalog exercise id in exercise, flow a 10-30 minute duration. Use them when you would really use that app surface; most days have none.
state_actions is optional: a list of app state edits you make that day, each {"kind": "...", "gym": "...", "equipment": [...], "exercise": "...", "values": [...], "text": "...", "modifier_variants": {"modifier id": [weights]}}. kind is one of: gym-create, gym-equipment, gym-delete, gym-default, gym-prompt, gym-modifier-variants, sticky-prompt, favorite-exercise-add, favorite-exercise-remove, favorite-equipment-add, favorite-equipment-remove, profile-goals, profile-limitations, profile-conditions, profile-injury, custom-location. Use them when life changes your gym, equipment, prompts, favorites or profile; most days have none.
muscles values come from: chest, back, shoulders, arms, core, glutes, legs.
with_partner, disable_default and disable_gym are booleans: set with_partner when a partner joins, disable_default to skip the default prompt that day, disable_gym to skip the gym prompt that day. They are never flags.
external_kind names the outside activity on external days.
duration_min and prompt must agree: if prompt writes a complete program, exercises with sets and reps or durations for the whole session, duration_min is your estimate of that program's length, not your usual session length. If you want the full usual duration, leave part of the session unspecified in prompt.
`)
	if len(vocab.Types) > 0 {
		fmt.Fprintf(&b, "type is empty or one of: %s.\n", strings.Join(vocab.Types, ", "))
	}
	if len(vocab.Methodologies) > 0 {
		fmt.Fprintf(&b, "methodology is empty or one of: %s.\n",
			strings.Join(vocab.Methodologies, ", "))
	}
	if len(vocab.Flags) > 0 {
		fmt.Fprintf(&b, "flags holds exercise flags only, each one of: %s.\n",
			strings.Join(vocab.Flags, ", "))
	}
	if len(vocab.Goals) > 0 {
		fmt.Fprintf(&b, "profile-goals values come from: %s.\n",
			strings.Join(vocab.Goals, ", "))
	}
	if len(vocab.Modifiers) > 0 {
		fmt.Fprintf(&b, "modifier_variants keys and gym equipment may include modifiers: %s.\n",
			strings.Join(vocab.Modifiers, ", "))
	}
	b.WriteString("Be a plausible non-ideal user: follow the brief, the diary and the circumstances, not an optimal plan.")
	return b.String()
}

// buildPrompt renders the user message from visible profile fields and
// the brief only. Latent values never enter the prompt.
func buildPrompt(req Request) string {
	p := req.Profile
	var b strings.Builder
	fmt.Fprintf(&b, "Plan the week starting %s for this user.\n\n", req.WeekStart)
	fmt.Fprintf(&b, "Name: %s, %s, age %d, %.0f cm, %.0f kg.\n",
		p.Name, p.Gender, p.Age, p.HeightCM, p.WeightKG)
	fmt.Fprintf(&b, "Language: %s. Timezone: %s.\n", p.Language, p.Timezone)
	fmt.Fprintf(&b, "Goals: %s.\n", strings.Join(p.Goals, ", "))
	if len(p.Conditions) > 0 {
		fmt.Fprintf(&b, "Conditions: %s.\n", strings.Join(p.Conditions, "; "))
	}
	for _, injury := range p.Injuries {
		if injury.YearsAgo > 0 {
			fmt.Fprintf(&b, "Injury: %s, %d years ago.\n", injury.Description, injury.YearsAgo)
		} else {
			fmt.Fprintf(&b, "Injury: %s.\n", injury.Description)
		}
	}
	if len(p.Limitations) > 0 {
		fmt.Fprintf(&b, "Limitations: %s.\n", strings.Join(p.Limitations, "; "))
	}
	if len(p.FavoriteExercises) > 0 {
		fmt.Fprintf(&b, "Favorite exercises: %s.\n", strings.Join(p.FavoriteExercises, ", "))
	}
	if len(p.FavoriteEquipment) > 0 {
		fmt.Fprintf(&b, "Favorite equipment: %s.\n", strings.Join(p.FavoriteEquipment, ", "))
	}
	if len(p.Aversions) > 0 {
		fmt.Fprintf(&b, "Aversions: %s.\n", strings.Join(p.Aversions, "; "))
	}
	for i, gym := range p.Gyms {
		marker := ""
		if i == p.DefaultGym {
			marker = " (default)"
		}
		fmt.Fprintf(&b, "Gym: %s%s.", gym.Bundle, marker)
		if len(gym.Equipment) > 0 {
			fmt.Fprintf(&b, " Equipment: %s.", strings.Join(gym.Equipment, ", "))
		}
		if gym.Prompt != "" {
			fmt.Fprintf(&b, " Gym prompt: %s", gym.Prompt)
		}
		b.WriteString("\n")
	}
	if p.DefaultPrompt != "" {
		fmt.Fprintf(&b, "Default prompt: %s\n", p.DefaultPrompt)
	}
	if p.SkipWarmupCooldown {
		b.WriteString("Warmup/cooldown: skipped by default.\n")
	} else {
		b.WriteString("Warmup/cooldown: included by default.\n")
	}
	fmt.Fprintf(&b, "Intended frequency: %g sessions/week, usually %d-%d minutes.\n",
		p.IntendedPerWeek, p.DurationMin, p.DurationMax)
	fmt.Fprintf(&b, "Occupation: %s.\n", p.Occupation)
	fmt.Fprintf(&b, "Training age: %g years.\n", p.TrainingAgeYears)
	if len(p.TypeAffinity) > 0 {
		fmt.Fprintf(&b, "Type affinity: %s.\n", strings.Join(p.TypeAffinity, ", "))
	}
	if len(p.MethodologyAffinity) > 0 {
		fmt.Fprintf(&b, "Methodology affinity: %s.\n", strings.Join(p.MethodologyAffinity, ", "))
	}
	if len(p.FlagAffinity) > 0 {
		fmt.Fprintf(&b, "Flag affinity: %s.\n", strings.Join(p.FlagAffinity, ", "))
	}
	fmt.Fprintf(&b, "Health device mode: %s.\n", p.HealthMode)
	if p.HasPlan {
		b.WriteString("Has a trainer plan.\n")
	}
	if p.PartnerAvailable {
		b.WriteString("A training partner joins sometimes.\n")
	}
	fmt.Fprintf(&b, "\nBrief: %s\n", p.Brief)
	if len(req.Diary) > 0 {
		fmt.Fprintf(&b, "\nRecent diary:\n- %s\n", strings.Join(req.Diary, "\n- "))
	}
	if len(req.Sensations) > 0 {
		fmt.Fprintf(&b, "\nReported sensations:\n- %s\n", strings.Join(req.Sensations, "\n- "))
	}
	if req.Readiness != nil {
		fmt.Fprintf(&b, "\nReadiness today: %d/100.\n", *req.Readiness)
	}
	if len(req.Circumstances) > 0 {
		fmt.Fprintf(&b, "\nCircumstances this week:\n- %s\n", strings.Join(req.Circumstances, "\n- "))
	}
	return b.String()
}
