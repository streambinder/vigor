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
	ExternalKind   string   `json:"external_kind,omitempty"`
	Event          string   `json:"event,omitempty"`
	Comment        string   `json:"comment,omitempty"`
}

// Vocabulary is the closed type, methodology and flag ID sets from
// knowledge/features, loaded by the engine and carried on the
// request. No list is hardcoded here. An empty list leaves that
// dimension unchecked: the declared fallback for a run without a
// features directory.
type Vocabulary struct {
	Types         []string
	Methodologies []string
	Flags         []string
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
			if _, ok := profiles.Bundles[day.Gym]; !ok {
				return fmt.Errorf("day %d: unknown gym bundle %q", i, day.Gym)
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
gym is an equipment bundle name from the profile gyms, or hotel/bodyweight while travelling.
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
