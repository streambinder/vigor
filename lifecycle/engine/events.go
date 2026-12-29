package engine

import (
	"math"
	"math/rand"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// eventClass is one budgeted life-event class.
type eventClass struct {
	name     string
	base30   float64
	cooldown int
	maxCount int
}

// eventClasses are the ratified base rates per 30 simulated days.
var eventClasses = []eventClass{
	{"poor-sleep", 4.0, 0, 0},
	{"stress", 2.0, 7, 0},
	{"schedule-disruption", 2.0, 0, 0},
	{"equipment-unavailable", 1.0, 0, 0},
	{"device-gap", 1.0, 14, 0},
	{"travel", 0.5, 14, 0},
	{"pain-flare", 0.5, 21, 0},
	{"illness", 0.35, 30, 0},
	{"injury", 0.08, 182, 2},
	{"goal-change", 0.05, 182, 2},
	{"gym-change", 0.03, 365, 1},
	{"major-life-change", 0.02, 365, 1},
}

// Budget tracks seeded event allowances, cooldowns, and coverage
// floors for one run. The actor never sees it.
type Budget struct {
	seed     int64
	days     int
	profile  profiles.Profile
	counts   map[string]int
	lastDay  map[string]int
	coverage map[string]int // event class -> seeded due day
	placed   map[string]bool
}

// NewBudget seeds allowances and coverage windows for the length.
func NewBudget(seed int64, days int, p profiles.Profile) *Budget {
	b := &Budget{
		seed: seed, days: days, profile: p,
		counts: map[string]int{}, lastDay: map[string]int{},
		coverage: map[string]int{}, placed: map[string]bool{},
	}
	for _, class := range eventClasses {
		b.lastDay[class.name] = -10000
	}
	rng := stream(seed, "coverage", 0)
	place := func(class string, from, to int) {
		if to > days {
			to = days
		}
		if from < to {
			b.coverage[class] = from + rng.Intn(to-from)
		}
	}
	if days >= 30 {
		place("poor-sleep", 3, 28)
		place("schedule-disruption", 3, 28)
		place([]string{"travel", "equipment-unavailable"}[rng.Intn(2)], 7, 28)
	}
	if days >= 182 {
		place([]string{"illness", "pain-flare"}[rng.Intn(2)], 30, 170)
		place("travel", 30, 170)
	}
	if days >= 365 {
		place([]string{"injury", "goal-change", "gym-change", "major-life-change"}[rng.Intn(4)], 90, 350)
	}
	return b
}

func (b *Budget) multiplier(class string) float64 {
	switch class {
	case "illness":
		return b.profile.EventIllness
	case "travel":
		return b.profile.EventTravel
	case "stress", "schedule-disruption":
		return b.profile.EventStress
	case "injury", "pain-flare":
		return b.profile.EventInjury
	default:
		return 1
	}
}

func (b *Budget) allowance(class eventClass) float64 {
	return class.base30 * b.multiplier(class.name) * float64(b.days) / 30
}

// Circumstances returns coverage events due in the coming week, as
// life circumstances the actor reacts to. Budgets stay hidden.
func (b *Budget) Circumstances(weekStart int) []string {
	out := []string{}
	for class, due := range b.coverage {
		if !b.placed[class] && due >= weekStart && due < weekStart+7 {
			out = append(out, class)
		}
	}
	return out
}

// Apply validates one day intention against budgets and returns the
// health modifiers the engine quantifies from it.
func (b *Budget) Apply(day int, intention actor.DayIntention) (health.Modifiers, bool) {
	mods := health.Modifiers{}
	event := intention.Event
	if intention.Action == "travel" && (event == "" || event == "none") {
		event = "travel"
	}
	if intention.Action == "illness" && (event == "" || event == "none") {
		event = "illness"
	}
	if intention.Action == "pain" && (event == "" || event == "none") {
		event = "pain-flare"
	}
	if event == "" || event == "none" {
		// Seeded background variation: poor sleep and stress can
		// arrive without an actor proposal.
		rng := stream(b.seed, "events", day)
		if rng.Float64() < 4.0/30 {
			mods.PoorSleep = true
			b.counts["poor-sleep"]++
		}
		if rng.Float64() < 2.0/30*b.profile.EventStress && day-b.lastDay["stress"] >= 7 {
			mods.Stress = true
			b.counts["stress"]++
			b.lastDay["stress"] = day
		}
		return mods, true
	}
	class, known := findClass(event)
	if !known {
		return mods, false
	}
	due, isCoverage := b.coverage[event]
	coverageDue := isCoverage && !b.placed[event] && day >= due-3 && day <= due+6
	if day-b.lastDay[event] < class.cooldown && !coverageDue {
		return mods, false
	}
	if class.maxCount > 0 && b.counts[event] >= class.maxCount {
		return mods, false
	}
	// Poisson-style acceptance: expected count over the run bounds
	// how often the actor can invoke the class.
	rng := stream(b.seed, "event-accept", day)
	expected := b.allowance(class)
	if !coverageDue && float64(b.counts[event]) >= math.Ceil(expected)+1 && rng.Float64() < 0.8 {
		return mods, false
	}
	b.counts[event]++
	b.lastDay[event] = day
	if isCoverage {
		b.placed[event] = true
	}
	switch event {
	case "poor-sleep":
		mods.PoorSleep = true
	case "stress", "schedule-disruption", "major-life-change":
		mods.Stress = true
	case "travel":
		mods.Travel = true
		mods.PoorSleep = rng.Float64() < 0.5
	case "illness", "injury":
		mods.Illness = true
		mods.PoorSleep = true
	case "pain-flare":
		mods.Stress = true
	case "device-gap":
		mods.DeviceGap = true
	}
	return mods, true
}

func findClass(name string) (eventClass, bool) {
	for _, class := range eventClasses {
		if class.name == name {
			return class, true
		}
	}
	return eventClass{}, false
}

// Counts exposes placed event counts for tests and the report.
func (b *Budget) Counts() map[string]int {
	out := map[string]int{}
	for k, v := range b.counts {
		out[k] = v
	}
	return out
}

var _ = rand.New
