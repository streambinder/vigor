// Package athlete is the latent body model of the lifecycle simulation:
// capacity, skill, fatigue and soreness per canonical muscle group, load
// anchors per canonical load class, and the deterministic execution of a
// served training against that state. Exercise demand comes only from
// canonical metadata and the served dose; no exercise, muscle or language
// is special-cased.
package athlete

import (
	"math"
	"math/rand"
	"strings"

	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Activity is one served exercise dose, flattened from a training. Phase is
// warmup, work or cooldown; an empty phase counts as work.
type Activity struct {
	ID, ExerciseID, Name, Type, Mechanic, Mode, Phase string
	Flags, PrimaryMuscles, SecondaryMuscles, Patterns []string
	Equipment                                         []string
	Difficulty                                        int
	Sets, Reps, DurationSec, RestSec                  int
	WeightKG                                          float64
}

// State is the latent body state. Capacity, Fatigue and Soreness are 0-100
// in profiles.Muscles order; Skill is 0-100 per movement pattern;
// LoadAnchors is kg in profiles.LoadClasses order. SeedCapacity is the
// capacity the profile started with: adaptation ceilings and the detraining
// floor derive from it.
type State struct {
	Capacity          [7]float64
	SeedCapacity      [7]float64
	Skill             map[string]float64
	Fatigue, Soreness [7]float64
	LoadAnchors       [5]float64
	WeightKG          float64
	DaysSinceTraining int
}

// NewState seeds the latent state from a profile: full capacity, no
// fatigue, no soreness, skill base plus pattern overrides.
func NewState(p profiles.Profile) State {
	s := State{
		Skill:       make(map[string]float64, len(p.SkillOverrides)),
		LoadAnchors: p.LoadAnchors,
		WeightKG:    p.WeightKG,
	}
	for i, c := range p.Capacity {
		s.Capacity[i] = clamp(c, 0, 100)
		s.SeedCapacity[i] = s.Capacity[i]
	}
	for pattern, skill := range p.SkillOverrides {
		s.Skill[pattern] = clamp(skill, 0, 100)
	}
	return s
}

// DecayDay applies one day of recovery. Fatigue decays with the profile
// half-life, shortened by good sleep and lengthened by stress; both inputs
// are 0-1. Soreness decays on a longer half-life and peaks the day after
// training. Body weight follows the profile trend. DaysSinceTraining is
// the caller's bookkeeping and is not touched.
func (s *State) DecayDay(p profiles.Profile, sleepQuality, stress float64) {
	halfLife := p.FatigueHalfLifeH
	if halfLife <= 0 {
		halfLife = 36
	}
	effective := halfLife * (1.3 - 0.6*clamp01(sleepQuality)) * (1 + 0.5*clamp01(stress))
	fatigueFactor := math.Pow(0.5, 24/effective)
	sorenessFactor := math.Pow(0.5, 24/(effective*1.8))
	for i := range s.Fatigue {
		s.Fatigue[i] = clamp(s.Fatigue[i]*fatigueFactor, 0, 100)
		soreness := s.Soreness[i] * sorenessFactor
		if s.DaysSinceTraining == 1 {
			// Soreness peaks later than fatigue: the day after a
			// session it rises before it falls.
			soreness = s.Soreness[i] * 1.1
		}
		s.Soreness[i] = clamp(soreness, 0, 100)
	}
	if s.WeightKG > 0 {
		s.WeightKG = max(30, s.WeightKG+p.WeightTrendKGMonth/30)
	}
}

// DetrainWeek applies one week without training: capacity decays toward a
// floor of 60% of seed capacity at the profile detraining rate, skill
// decays toward the profile base at half that rate, and load anchors decay
// at the same rate.
func (s *State) DetrainWeek(p profiles.Profile) {
	rate := clamp(p.DetrainingPctWeek, 0, 100) / 100
	for i := range s.Capacity {
		floor := 0.6 * s.SeedCapacity[i]
		if s.Capacity[i] > floor {
			s.Capacity[i] -= (s.Capacity[i] - floor) * rate
		}
	}
	for pattern, skill := range s.Skill {
		s.Skill[pattern] = skill + (clamp(p.SkillBase, 0, 100)-skill)*rate/2
	}
	for i := range s.LoadAnchors {
		s.LoadAnchors[i] *= 1 - rate
	}
}

// Actual is the performed dose of one activity. A nil field means the dose
// dimension does not apply or was not recorded.
type Actual struct {
	Reps        *int
	DurationSec *int
	WeightKG    *float64
	Skipped     bool
}

// Execution is the outcome of one served training. MuscleChallenge rates
// each reported muscle on a five-step scale: -2 too easy, -1 easy, 0 ok,
// 1 hard, 2 too hard. DemandRatio is the dose-weighted mean
// demand/effective-capacity ratio of the work activities: about 1 is a
// correctly calibrated session.
type Execution struct {
	Actuals         map[string]Actual
	MuscleChallenge map[string]int
	JointPain       []string
	Quality         bool
	CompletedInMin  int
	Abandoned       bool
	DemandRatio     float64
}

// Execute runs a served training against the latent state and updates it:
// fatigue and soreness rise with the performed dose, capacity and load
// anchors adapt toward their ceilings under recoverable stimulus, and
// skill grows with successful exposures. All draws come from rng; a nil
// rng uses a fixed seed so the call stays deterministic.
func Execute(p profiles.Profile, s *State, acts []Activity, methodology string, rng *rand.Rand) Execution {
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	exec := Execution{
		Actuals:         make(map[string]Actual, len(acts)),
		MuscleChallenge: map[string]int{},
		JointPain:       []string{},
	}
	if len(acts) == 0 {
		return exec
	}
	ratios := make([]float64, len(acts))
	workSets, weighted := 0.0, 0.0
	for i, act := range acts {
		ratios[i] = demandRatio(p, s, act, methodology)
		if isWork(act) {
			sets := float64(max(act.Sets, 1))
			workSets += sets
			weighted += ratios[i] * sets
		}
	}
	if workSets > 0 {
		exec.DemandRatio = weighted / workSets
	} else {
		sum := 0.0
		for _, r := range ratios {
			sum += r
		}
		exec.DemandRatio = sum / float64(len(ratios))
	}
	// Abandonment samples once, from the session-level overload.
	if exec.DemandRatio > 1.3 {
		prob := min(0.8, (exec.DemandRatio-1.3)*0.9) * (0.5 + clamp01(p.AbandonPropensity))
		exec.Abandoned = rng.Float64() < prob
	}
	abandonFrom := len(acts)
	if exec.Abandoned {
		abandonFrom = len(acts) / 2
	}
	completionSum, workCount := 0.0, 0
	performedSec := 0.0
	challengeRatio := map[string]float64{}
	painSeen := map[string]bool{}
	for i, act := range acts {
		key := act.ID
		if key == "" {
			key = act.ExerciseID
		}
		planned := activitySeconds(act)
		completion := completionFraction(ratios[i], rng)
		skipped := i >= abandonFrom || completion < 0.28
		if skipped {
			completion = 0
		}
		performedSec += planned * completion
		exec.Actuals[key] = actualFor(p, act, completion, skipped, rng)
		if !isWork(act) {
			continue
		}
		workCount++
		completionSum += completion
		for _, muscle := range act.PrimaryMuscles {
			if ratios[i] > challengeRatio[muscle] {
				challengeRatio[muscle] = ratios[i]
			}
		}
		if !skipped {
			applyDose(p, s, act, ratios[i], completion)
			if site, ok := sampleJointPain(p, act, ratios[i], rng); ok && !painSeen[site] {
				painSeen[site] = true
				exec.JointPain = append(exec.JointPain, site)
			}
		}
	}
	for _, muscle := range profiles.Muscles {
		ratio, ok := challengeRatio[muscle]
		if !ok {
			continue
		}
		if rng.Float64() >= clamp01(p.FeedbackCompleteness) {
			continue
		}
		rating := challengeRating(ratio)
		if rating != 0 && rng.Float64() >= clamp01(p.FeedbackHonesty) {
			// Dishonest feedback softens the report toward ok.
			rating -= sign(rating)
		}
		exec.MuscleChallenge[muscle] = rating
	}
	avgCompletion := 0.0
	if workCount > 0 {
		avgCompletion = completionSum / float64(workCount)
	}
	exec.Quality = !exec.Abandoned && workCount > 0 && avgCompletion >= 0.75
	exec.CompletedInMin = int(math.Round(performedSec / 60))
	if exec.CompletedInMin == 0 && performedSec > 0 {
		exec.CompletedInMin = 1
	}
	if workCount > 0 && !exec.Abandoned {
		s.DaysSinceTraining = 0
	}
	return exec
}

// demandRatio is the demand/effective-capacity ratio of one activity.
// Demand combines difficulty against fatigue- and skill-adjusted capacity
// with dose intensity: sets, repetitions or duration against the profile
// reference, prescribed load against the load-class anchor, rest density
// and methodology density.
func demandRatio(p profiles.Profile, s *State, act Activity, methodology string) float64 {
	capacity, fatigue := muscleAverages(s, act.PrimaryMuscles)
	skill := skillFor(p, s, act.Patterns)
	effective := capacity * (1 - 0.5*fatigue/100) * (1 + (skill-50)/200)
	effective = max(effective, 5)
	difficulty := float64(act.Difficulty)
	if difficulty <= 0 {
		difficulty = 40
	}
	ratio := difficulty / effective
	ratio *= math.Sqrt(float64(max(act.Sets, 1)) / 3)
	ratio *= doseFactor(p, act)
	ratio *= loadFactor(s, act)
	ratio *= restFactor(act)
	ratio *= methodologyFactor(methodology)
	if !isWork(act) {
		ratio *= 0.5
	}
	return clamp(ratio, 0.05, 3)
}

// doseFactor scales demand by repetitions or duration against the profile
// reference. Bodyweight work references the declared bodyweight
// performance for its pattern class; loaded work references a hard set of
// about ten repetitions.
func doseFactor(p profiles.Profile, act Activity) float64 {
	if act.DurationSec > 0 {
		ref := 60.0
		if act.Type == "bodyweight" {
			if hold := bodyweightRef(p, act.Patterns); hold > 0 {
				ref = hold
			}
		}
		return clamp(math.Sqrt(float64(act.DurationSec)/ref), 0.5, 2)
	}
	if act.Reps > 0 {
		ref := 10.0
		if act.Type == "bodyweight" || act.WeightKG <= 0 {
			if reps := bodyweightRef(p, act.Patterns); reps > 0 {
				ref = reps
			}
		}
		return clamp(math.Sqrt(float64(act.Reps)/ref), 0.5, 2)
	}
	return 1
}

// bodyweightRef returns the profile bodyweight reference for a pattern
// class: push, pull, squat and lunge repetitions, core hold seconds.
// Patterns without a declared reference return 0.
func bodyweightRef(p profiles.Profile, patterns []string) float64 {
	for _, pattern := range patterns {
		switch strings.ToLower(pattern) {
		case "push":
			return p.Bodyweight[0]
		case "pull":
			return p.Bodyweight[1]
		case "squat", "lunge":
			return p.Bodyweight[2]
		case "core":
			return p.Bodyweight[3]
		}
	}
	return 0
}

// loadFactor scales demand by prescribed load against the anchor of the
// activity load class. Unloaded work is neutral: its dose reference
// already carries the intensity.
func loadFactor(s *State, act Activity) float64 {
	if act.WeightKG <= 0 {
		return 1
	}
	anchor := s.LoadAnchors[loadClass(act)]
	if anchor <= 0 {
		return 1
	}
	return clamp(0.6+0.4*act.WeightKG/anchor, 0.6, 1.8)
}

// loadClass derives the canonical load-class index from mechanic, primary
// muscles and type, mirroring the declared classes: isolation or compound
// crossed with small (shoulders, arms, core) or large primary muscles,
// with machine compound work in its own class.
func loadClass(act Activity) int {
	small := true
	for _, muscle := range act.PrimaryMuscles {
		switch muscle {
		case "chest", "back", "glutes", "legs":
			small = false
		}
	}
	if strings.EqualFold(act.Mechanic, "isolation") {
		if small {
			return 0
		}
		return 1
	}
	if small {
		return 2
	}
	if act.Type == "machines_cables" {
		return 3
	}
	return 4
}

// restFactor scales demand by rest density: short rests raise demand.
func restFactor(act Activity) float64 {
	if act.RestSec <= 0 {
		return 1.1
	}
	return clamp(120/float64(act.RestSec+30), 0.7, 1.4)
}

// methodologyFactor scales demand by the density class of the methodology:
// timed and rotating formats compress rest, mobility work is light.
func methodologyFactor(methodology string) float64 {
	switch strings.ToLower(methodology) {
	case "hiit", "emom", "amrap", "for_time":
		return 1.2
	case "circuit":
		return 1.12
	case "supersets":
		return 1.06
	case "endurance":
		return 0.95
	case "mobility":
		return 0.8
	default:
		return 1
	}
}

// completionFraction maps a demand ratio to the performed fraction of the
// prescribed dose, with seeded noise. Very easy work over-performs.
func completionFraction(ratio float64, rng *rand.Rand) float64 {
	var f float64
	switch {
	case ratio <= 0.6:
		f = 1.15
	case ratio <= 0.85:
		f = 1.05
	case ratio <= 1.0:
		f = 1
	case ratio <= 1.3:
		f = 1 - (ratio-1)*1.2
	default:
		f = max(0.3, 0.64-(ratio-1.3)*0.5)
	}
	return clamp(f+(rng.Float64()-0.5)*0.1, 0, 1.3)
}

// actualFor builds the recorded actuals of one activity. Dishonest
// feedback inflates a shortfall toward the prescribed dose.
func actualFor(p profiles.Profile, act Activity, completion float64, skipped bool, rng *rand.Rand) Actual {
	actual := Actual{Skipped: skipped}
	if skipped {
		return actual
	}
	recorded := completion
	if completion < 1 && rng.Float64() >= clamp01(p.FeedbackHonesty) {
		recorded = completion + (1-completion)*0.5
	}
	if act.Reps > 0 {
		reps := max(1, int(math.Round(float64(act.Reps)*recorded)))
		actual.Reps = &reps
	}
	if act.DurationSec > 0 {
		sec := max(1, int(math.Round(float64(act.DurationSec)*recorded)))
		actual.DurationSec = &sec
	}
	if act.WeightKG > 0 {
		weight := act.WeightKG
		if completion < 0.7 {
			weight = math.Round(act.WeightKG*0.9*2) / 2
		}
		actual.WeightKG = &weight
	}
	return actual
}

// applyDose updates fatigue, soreness, adaptation and skill for one
// performed work activity.
func applyDose(p profiles.Profile, s *State, act Activity, ratio, completion float64) {
	sets := float64(max(act.Sets, 1))
	sorenessSensitivity := p.SorenessSensitivity
	if sorenessSensitivity <= 0 {
		sorenessSensitivity = 1
	}
	adapt := func(idx int, share float64) {
		fatigue := ratio * sets * 4 * completion * share
		s.Fatigue[idx] = clamp(s.Fatigue[idx]+fatigue, 0, 100)
		if ratio > 0.7 {
			sore := ratio * ratio * sets * 3 * completion * share * sorenessSensitivity
			s.Soreness[idx] = clamp(s.Soreness[idx]+sore, 0, 100)
		}
		// Adaptation needs a sufficient and recoverable stimulus;
		// excessive dose yields fatigue without extra adaptation.
		if ratio >= 0.7 && ratio <= 1.25 {
			ceiling := min(100, s.SeedCapacity[idx]*1.25)
			if s.Capacity[idx] < ceiling {
				gain := (ceiling - s.Capacity[idx]) * clamp(p.AdaptationPctWeek, 0, 100) / 100 / 3
				s.Capacity[idx] = clamp(s.Capacity[idx]+gain*share*completion, 0, 100)
			}
		}
	}
	for _, muscle := range act.PrimaryMuscles {
		if idx := muscleIndex(muscle); idx >= 0 {
			adapt(idx, 1)
		}
	}
	for _, muscle := range act.SecondaryMuscles {
		if idx := muscleIndex(muscle); idx >= 0 {
			adapt(idx, 0.4)
		}
	}
	if act.WeightKG > 0 && ratio >= 0.7 && ratio <= 1.25 {
		class := loadClass(act)
		s.LoadAnchors[class] *= 1 + clamp(p.AdaptationPctWeek, 0, 100)/100/3*0.5*completion
	}
	if s.Skill == nil {
		s.Skill = map[string]float64{}
	}
	for _, pattern := range act.Patterns {
		skill := skillFor(p, s, []string{pattern})
		if ratio >= 0.6 {
			s.Skill[pattern] = clamp(skill+(100-skill)*0.02*completion, 0, 100)
		}
	}
}

// sampleJointPain draws joint pain from impact and instability flags,
// difficulty against joint sensitivity, and overload. The reported site is
// the first primary muscle; reporting follows feedback completeness.
func sampleJointPain(p profiles.Profile, act Activity, ratio float64, rng *rand.Rand) (string, bool) {
	stress := 0.0
	for _, flag := range act.Flags {
		switch {
		case strings.Contains(flag, "plyometric"):
			stress += 0.25
		case strings.Contains(flag, "ballistic"):
			stress += 0.2
		case strings.Contains(flag, "unstable"):
			stress += 0.15
		}
	}
	sensitivity := p.JointSensitivity
	if sensitivity <= 0 {
		sensitivity = 1
	}
	injury := p.InjuryMultiplier
	if injury <= 0 {
		injury = 1
	}
	prob := (stress + float64(act.Difficulty)/100*sensitivity*0.15 + max(0, ratio-1)*0.3) * injury
	if rng.Float64() >= min(prob, 0.9) {
		return "", false
	}
	if rng.Float64() >= clamp01(p.FeedbackCompleteness) {
		return "", false
	}
	if len(act.PrimaryMuscles) > 0 {
		return act.PrimaryMuscles[0], true
	}
	return "joint", true
}

// challengeRating maps a muscle demand ratio to the five-step scale.
func challengeRating(ratio float64) int {
	switch {
	case ratio < 0.6:
		return -2
	case ratio < 0.85:
		return -1
	case ratio <= 1.1:
		return 0
	case ratio <= 1.35:
		return 1
	default:
		return 2
	}
}

// activitySeconds estimates the planned duration of one activity: sets of
// work plus rests, repetitions at three seconds each.
func activitySeconds(act Activity) float64 {
	work := float64(act.DurationSec)
	if work <= 0 {
		work = float64(max(act.Reps, 1)) * 3
	}
	return float64(max(act.Sets, 1)) * (work + float64(max(act.RestSec, 0)))
}

func muscleAverages(s *State, muscles []string) (capacity, fatigue float64) {
	n := 0
	for _, muscle := range muscles {
		if idx := muscleIndex(muscle); idx >= 0 {
			capacity += s.Capacity[idx]
			fatigue += s.Fatigue[idx]
			n++
		}
	}
	if n == 0 {
		for i := range s.Capacity {
			capacity += s.Capacity[i]
			fatigue += s.Fatigue[i]
		}
		n = len(s.Capacity)
	}
	return capacity / float64(n), fatigue / float64(n)
}

func skillFor(p profiles.Profile, s *State, patterns []string) float64 {
	for _, pattern := range patterns {
		if skill, ok := s.Skill[pattern]; ok {
			return skill
		}
	}
	return clamp(p.SkillBase, 0, 100)
}

func muscleIndex(muscle string) int {
	for i, m := range profiles.Muscles {
		if m == muscle {
			return i
		}
	}
	return -1
}

func isWork(act Activity) bool {
	return act.Phase == "" || strings.EqualFold(act.Phase, "work")
}

func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

func clamp01(v float64) float64 { return clamp(v, 0, 1) }

func sign(v int) int {
	if v > 0 {
		return 1
	}
	return -1
}
