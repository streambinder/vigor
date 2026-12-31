package actor

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"strings"
)

// Stub is a deterministic actor for unit tests and for proving the engine
// without the provisioned model. It is explicit in the manifest and is
// never a fallback.
type Stub struct {
	seed int64
}

// NewStub returns a stub actor with the given seed.
func NewStub(seed int64) *Stub { return &Stub{seed: seed} }

// Name returns the actor name for the run manifest.
func (s *Stub) Name() string { return "stub" }

// PlanWeek trains on the profile intended frequency, spread over the
// week, at the default gym, and rests otherwise. Circumstances naming
// illness or injury rest part of the week.
func (s *Stub) PlanWeek(_ context.Context, req Request) (WeekPlan, error) {
	p := req.Profile
	if len(p.Gyms) == 0 || p.DefaultGym < 0 || p.DefaultGym >= len(p.Gyms) {
		return WeekPlan{}, fmt.Errorf("stub: profile %s has no default gym", p.ID)
	}
	rng := rand.New(rand.NewSource(s.seed ^ weekHash(req.WeekStart)))
	sessions := int(math.Round(p.IntendedPerWeek))
	if sessions < 0 {
		sessions = 0
	}
	if sessions > 7 {
		sessions = 7
	}
	train := make([]bool, 7)
	for i := 0; i < sessions; i++ {
		train[i*7/sessions] = true
	}
	restAction, restEvent := disruption(req.Circumstances)
	converted := make([]bool, 7)
	if restAction != "" {
		// Rest half the planned sessions, rounding up.
		toRest := (sessions + 1) / 2
		for day := 0; day < 7 && toRest > 0; day++ {
			if train[day] {
				train[day] = false
				converted[day] = true
				toRest--
			}
		}
	}
	plan := WeekPlan{Days: make([]DayIntention, 7)}
	for day := 0; day < 7; day++ {
		if !train[day] {
			plan.Days[day] = DayIntention{Action: "rest", Event: "none"}
			if converted[day] {
				plan.Days[day] = DayIntention{Action: restAction, Event: restEvent}
			}
			continue
		}
		duration := p.DurationMin
		if p.DurationMax > p.DurationMin {
			duration += rng.Intn(p.DurationMax - p.DurationMin + 1)
		}
		intention := DayIntention{
			Action:      "train",
			Gym:         p.Gyms[p.DefaultGym].Bundle,
			DurationMin: duration,
			Prompt:      stubPrompt(req),
			Event:       "none",
		}
		if len(p.TypeAffinity) > 0 {
			intention.Type = p.TypeAffinity[0]
		}
		if len(p.MethodologyAffinity) > 0 {
			intention.Methodology = p.MethodologyAffinity[0]
		}
		if len(p.FlagAffinity) > 0 {
			intention.Flags = append([]string(nil), p.FlagAffinity...)
		}
		plan.Days[day] = intention
	}
	if p.PartnerAvailable {
		// One partner session a week: the first train day from
		// Saturday on, else the last train day.
		partnerDay := -1
		for day := 0; day < 7; day++ {
			if plan.Days[day].Action != "train" {
				continue
			}
			partnerDay = day
			if day >= 5 {
				break
			}
		}
		if partnerDay >= 0 {
			plan.Days[partnerDay].WithPartner = true
		}
	}
	if err := Validate(plan, req.Vocabulary); err != nil {
		return WeekPlan{}, fmt.Errorf("stub produced invalid plan: %w", err)
	}
	return plan, nil
}

// disruption maps circumstances to a partial-rest action and event.
// Illness wins over injury when both appear.
func disruption(circumstances []string) (action, event string) {
	joined := strings.ToLower(strings.Join(circumstances, " "))
	if strings.Contains(joined, "illness") || strings.Contains(joined, "sick") ||
		strings.Contains(joined, "flu") || strings.Contains(joined, "fever") {
		return "illness", "illness"
	}
	if strings.Contains(joined, "injury") || strings.Contains(joined, "injured") ||
		strings.Contains(joined, "pain") {
		return "pain", "injury"
	}
	return "", ""
}

// stubPrompt composes a session prompt from the default prompt, the
// affinities and the brief keywords (goals and favorites).
func stubPrompt(req Request) string {
	p := req.Profile
	var parts []string
	if p.DefaultPrompt != "" {
		parts = append(parts, p.DefaultPrompt)
	}
	if len(p.Goals) > 0 {
		parts = append(parts, "Goals: "+strings.Join(p.Goals, ", ")+".")
	}
	if len(p.TypeAffinity) > 0 {
		parts = append(parts, "Prefer "+strings.Join(p.TypeAffinity, " and ")+".")
	}
	if len(p.FavoriteExercises) > 0 {
		parts = append(parts, "Favorites: "+strings.Join(p.FavoriteExercises, ", ")+".")
	}
	return strings.Join(parts, " ")
}

func weekHash(weekStart string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(weekStart))
	return int64(h.Sum64())
}
