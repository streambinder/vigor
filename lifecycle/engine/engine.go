// Package engine runs a simulated user life: actor intentions in,
// deterministic body, health, events, Vigor calls, and evidence out.
package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/coverage"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/oracle"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/report"
)

// LengthDays maps a length input to simulated days.
func LengthDays(length string) (int, error) {
	switch length {
	case "1w":
		return 7, nil
	case "1m":
		return 30, nil
	case "6m":
		return 182, nil
	case "1y":
		return 365, nil
	default:
		return 0, fmt.Errorf("unknown length %q: use 1w, 1m, 6m, or 1y", length)
	}
}

// GenerateRequest is one training request to Vigor.
type GenerateRequest struct {
	Date        time.Time
	GymBundle   string
	Equipment   []string
	DurationMin int
	Prompt      string
	Type        string
	Methodology string
	Flags       []string
	Muscles     []string
	StillSore   []string
	SkipWarmup  bool
	// ModifierVariants are the active gym selectable weights
	// per modifier (cycle 088), for the oracle metrics.
	ModifierVariants map[string][]float64
	DisableDefault   bool
	DisableGym       bool
	UsePlan          bool
	WithPartner      bool
}

// Served is one training Vigor returned. Training is the served
// structure as-is; Activities is its flattened view with
// backend-derived work, rest and load-class values.
// TypeExemptExerciseIDs names exercises the product let through
// the type pool filter by design (pins, opener, survival fills);
// the oracle exempts them from the work-type check (cycle 072).
// ExplicitProgram marks a literal user program, which carries
// its own session length; the oracle exempts it from the
// duration band and measures its ratio separately (cycle 075).
type Served struct {
	TrainingID            string
	Training              *model.Training
	Activities            []athlete.Activity
	TrajectoryRef         string
	TypeExemptExerciseIDs []string
	ExplicitProgram       bool
	// EquipmentExemptExerciseIDs names exercises kept
	// despite missing gym equipment by design (cycle 083);
	// the oracle measures them as unservable_explicit.
	EquipmentExemptExerciseIDs []string
	// TargetServedRatio is the mean served-to-target weight
	// ratio over priced work targets (cycle 085), and
	// TargetCount their count; ExplicitTargetCount counts
	// the stated-dose targets among them. Zero count means
	// the load step recorded no priced target.
	TargetServedRatio   float64
	TargetCount         int
	ExplicitTargetCount int
	// FreshModifier is the largest served-to-target ratio
	// among readiness-accelerated targets (cycle 082), and
	// AcceleratedCount their count. Zero count means no
	// bonus landed; the modifier then records nothing.
	FreshModifier    float64
	AcceleratedCount int
	// AcceleratedExerciseIDs names the accelerated work, so
	// the engine asserts none of it trains a blocked muscle.
	AcceleratedExerciseIDs []string
	// ExplicitElements are the bound prompt elements of the
	// served selection record and ExcludedExerciseIDs the
	// exercises it excluded (cycle 087); the oracle judges
	// prompt adherence and exclusion breaches from them.
	ExplicitElements    []oracle.ExplicitElement
	ExcludedExerciseIDs []string
	// PartnerPresent reports a partner on the served
	// training, read back through the service path.
	PartnerPresent bool
}

// Feedback variants a run can submit. Both channels is the app
// behaviour and the default; slider-only withholds the per-muscle
// challenge and submits the per-exercise slider alone;
// challenge-only withholds the per-exercise slider and submits
// the per-muscle challenge alone.
const (
	FeedbackBoth          = "both"
	FeedbackSliderOnly    = "slider-only"
	FeedbackChallengeOnly = "challenge-only"
)

// ErrGeneration marks a retryable generation failure: Vigor could
// not serve a training for this request. Adapters wrap such errors;
// every other error fails the run immediately.
var ErrGeneration = errors.New("generation failed")

// ErrTypeUnavailable and ErrFlagUnavailable mark the declared
// type or flags having no servable exercise for the equipment and
// methodology scope. The product error is correct; a real user
// corrects the combination, so the engine re-plans with one
// dimension relaxed instead of failing the run. Adapters map the
// typed service errors onto these sentinels.
var (
	ErrTypeUnavailable = errors.New("training type unavailable")
	ErrFlagUnavailable = errors.New("training flag unavailable")
	ErrPoolEmpty       = errors.New("exercise pool empty")
)

// PoolRelaxation is one binding dimension of a pool-empty
// diagnosis and the exercises relaxing it alone would serve.
type PoolRelaxation struct {
	Dimension string
	Count     int
}

// PoolEmptyError marks a generation whose declared combination
// retrieved no trainable exercise (cycle 073). Binding names
// the dimensions whose single relaxation would serve
// exercises, with their counts, and MinPool is the servable
// minimum a relaxation must reach to fill the session shape,
// so the re-plan relaxes the first sufficient declared
// dimension instead of guessing the declared order or dropping
// into a pool below the minimum. Adapters map the typed
// service error onto this type wrapping ErrPoolEmpty.
type PoolEmptyError struct {
	Binding []PoolRelaxation
	MinPool int
}

func (e *PoolEmptyError) Error() string {
	parts := make([]string, 0, len(e.Binding))
	for _, relaxation := range e.Binding {
		parts = append(parts, fmt.Sprintf("%s (%d)",
			relaxation.Dimension, relaxation.Count))
	}
	msg := fmt.Sprintf("%s: no single relaxation serves any", ErrPoolEmpty)
	if len(parts) > 0 {
		msg = fmt.Sprintf("%s: binding dimensions %s",
			ErrPoolEmpty, strings.Join(parts, ", "))
	}
	if e.MinPool > 0 {
		msg += fmt.Sprintf("; servable minimum %d", e.MinPool)
	}
	return msg
}

func (e *PoolEmptyError) Unwrap() error { return ErrPoolEmpty }

// maxReplans bounds availability re-plans per session: relax one
// declared dimension at a time, then fail as before.
const maxReplans = 2

// generationAttempts bounds session-level generation retries: the
// first attempt plus two retries with the identical request.
const generationAttempts = 3

// generationStats counts generation attempts and failures so the
// defect signal survives in the manifest and report.
type generationStats struct {
	attempts int
	failures int
	// prevJointPain is the joint pain submitted after the
	// latest completed session (cycle 082): the blocked set
	// the acceleration assert judges against, beside the
	// still-sore declaration of the day.
	prevJointPain []string
}

// Adapter is the Vigor surface the engine drives.
type Adapter interface {
	Name() string
	Setup(p profiles.Profile, start time.Time) error
	SyncHealth(day health.Day, loc *time.Location) error
	Readiness(loc *time.Location) (*int, error)
	Generate(req GenerateRequest) (Served, error)
	Complete(served Served, exec athlete.Execution, comment string, submitFeedback bool) error
	// ApplyState persists one disposed state action through
	// the backend service layer as-is; profile is the live
	// visible profile after the action (cycle 088).
	ApplyState(action actor.StateAction, profile profiles.Profile) error
	// MaxGoals is the backend profile goal cap, read from
	// the service layer on the real path.
	MaxGoals() int
	SetClock(t time.Time)
}

// Config is one lifecycle run.
type Config struct {
	Profile     profiles.Profile
	Length      string
	Seed        int64
	Start       time.Time
	Actor       actor.Actor
	Adapter     Adapter
	OutDir      string
	CodeSHA     string
	FeaturesDir string
	// Feedback selects the feedback variant: FeedbackBoth (the
	// default when empty), FeedbackSliderOnly, or
	// FeedbackChallengeOnly.
	Feedback string
}

// stream returns a seeded RNG stream per subsystem and day, so
// divergence in one subsystem does not reshuffle unrelated draws.
func stream(seed int64, subsystem string, day int) *rand.Rand {
	h := seed*1000003 + int64(day)*97
	for _, c := range subsystem {
		h = h*31 + int64(c)
	}
	return rand.New(rand.NewSource(h))
}

// Run executes the simulated life and writes the report evidence.
func Run(ctx context.Context, cfg Config) (report.Manifest, error) {
	days, err := LengthDays(cfg.Length)
	if err != nil {
		return report.Manifest{}, err
	}
	if cfg.Actor == nil || cfg.Adapter == nil {
		return report.Manifest{}, fmt.Errorf("actor and adapter are required")
	}
	if cfg.Feedback == "" {
		cfg.Feedback = FeedbackBoth
	}
	if cfg.Feedback != FeedbackBoth && cfg.Feedback != FeedbackSliderOnly && cfg.Feedback != FeedbackChallengeOnly {
		return report.Manifest{}, fmt.Errorf("unknown feedback variant %q: use both, slider-only, or challenge-only", cfg.Feedback)
	}
	loc, err := time.LoadLocation(cfg.Profile.Timezone)
	if err != nil {
		return report.Manifest{}, fmt.Errorf("profile timezone: %w", err)
	}
	var vocab actor.Vocabulary
	var weightedModifiers []string
	if cfg.FeaturesDir != "" {
		cat, err := profiles.LoadCatalog(cfg.FeaturesDir)
		if err != nil {
			return report.Manifest{}, err
		}
		if err := profiles.Validate(cfg.Profile, cat); err != nil {
			return report.Manifest{}, err
		}
		vocab = actor.Vocabulary{
			Types:         sortedIDs(cat.Types),
			Methodologies: sortedIDs(cat.Methodologies),
			Flags:         sortedIDs(cat.Flags),
			Goals:         sortedIDs(cat.Goals),
			Equipment:     sortedIDs(cat.Equipment),
			Modifiers:     sortedIDs(cat.Modifiers),
			Exercises:     sortedIDs(cat.Exercises),
		}
		weightedModifiers = sortedIDs(cat.WeightedModifiers)
	}
	start := time.Date(cfg.Start.Year(), cfg.Start.Month(), cfg.Start.Day(), 8, 0, 0, 0, loc)
	started := time.Now()
	out := cfg.OutDir
	if out == "" {
		out = filepath.Join("runs", fmt.Sprintf("%s-%s-%d", cfg.Profile.ID, cfg.Length, cfg.Seed))
	}
	var events []report.Event
	var sessions []report.SessionRecord
	trained := 0
	anomalies := 0
	gen := &generationStats{}
	manifest := func(outcome string) report.Manifest {
		counters := coverage.Count(sessions)
		missing, _ := coverage.Gate(counters)
		missingIDs := make([]string, 0, len(missing))
		for _, feature := range missing {
			missingIDs = append(missingIDs, feature.ID)
		}
		return report.Manifest{
			FeatureCounters: counters, CoverageMissing: missingIDs,
			Profile: cfg.Profile.ID, Length: cfg.Length, Actor: cfg.Actor.Name(),
			Vigor: cfg.Adapter.Name(), Feedback: cfg.Feedback, Seed: cfg.Seed, StartDate: start.Format("2006-01-02"),
			Days: days, Sessions: trained, CodeSHA: cfg.CodeSHA,
			OracleVersion: oracle.Version,
			StartedAt:     started.Format(time.RFC3339), FinishedAt: time.Now().Format(time.RFC3339),
			RuntimeSeconds: time.Since(started).Seconds(), Anomalies: anomalies,
			GenerationAttempts: gen.attempts, GenerationFailures: gen.failures,
			Outcome: outcome,
		}
	}
	// fail writes the partial evidence before returning the error, so
	// a failed run still leaves its manifest, events and sessions.
	fail := func(err error) (report.Manifest, error) {
		events = append(events, report.Event{
			Day: len(sessions), Date: start.AddDate(0, 0, len(sessions)).Format("2006-01-02"),
			Kind: "run-failed", Detail: err.Error(),
		})
		m := manifest("failed")
		if werr := report.Write(out, m, events, sessions); werr != nil {
			return m, fmt.Errorf("%w (also writing partial evidence: %v)", err, werr)
		}
		return m, err
	}
	if err := cfg.Adapter.Setup(cfg.Profile, start); err != nil {
		return fail(fmt.Errorf("adapter setup: %w", err))
	}
	state := athlete.NewState(cfg.Profile)
	live := newLiveState(cfg.Profile, cfg.Adapter.MaxGoals(), vocab, weightedModifiers)
	budget := NewBudget(cfg.Seed, days, cfg.Profile)
	record := func(day int, date time.Time, kind, detail string) {
		events = append(events, report.Event{Day: day, Date: date.Format("2006-01-02"), Kind: kind, Detail: detail})
	}
	// Health pre-roll establishes a baseline before day zero.
	for i := cfg.Profile.HealthPreRollDays; i > 0; i-- {
		date := start.AddDate(0, 0, -i)
		cfg.Adapter.SetClock(date)
		day := health.Generate(cfg.Profile, date, health.Modifiers{}, stream(cfg.Seed, "health", -i))
		if err := cfg.Adapter.SyncHealth(day, loc); err != nil {
			return fail(fmt.Errorf("health pre-roll sync: %w", err))
		}
	}
	diary := []string{}
	gymBundle := cfg.Profile.Gyms[cfg.Profile.DefaultGym].Bundle
	for weekStart := 0; weekStart < days; weekStart += 7 {
		weekDate := start.AddDate(0, 0, weekStart)
		circumstances := budget.Circumstances(weekStart)
		sensations := sensations(cfg.Profile, &state)
		cfg.Adapter.SetClock(weekDate)
		weekReadiness, err := cfg.Adapter.Readiness(loc)
		if err != nil {
			return fail(fmt.Errorf("readiness week %d: %w", weekStart/7, err))
		}
		weekVocab := vocab
		weekVocab.Gyms = nil
		for _, gym := range live.gyms {
			weekVocab.Gyms = append(weekVocab.Gyms, gym.name)
		}
		plan, err := cfg.Actor.PlanWeek(ctx, actor.Request{
			Profile: live.actorProfile(), WeekStart: weekDate.Format("2006-01-02"),
			Diary: diary, Sensations: sensations, Circumstances: circumstances,
			Readiness: weekReadiness, Vocabulary: weekVocab,
		})
		if err != nil {
			return fail(fmt.Errorf("actor week %d: %w", weekStart/7, err))
		}
		record(weekStart, weekDate, "actor-plan", fmt.Sprintf("%d intentions, circumstances %v", len(plan.Days), circumstances))
		if obeyReadiness(cfg, &plan, weekReadiness, weekStart) {
			record(weekStart, weekDate, "readiness-obedience",
				fmt.Sprintf("readiness %d below postpone score, first train day rested", *weekReadiness))
			diary = appendDiary(diary, fmt.Sprintf("%s rested at low readiness %d",
				weekDate.Format("2006-01-02"), *weekReadiness))
		}
		for offset, intention := range plan.Days {
			dayIndex := weekStart + offset
			if dayIndex >= days {
				break
			}
			date := start.AddDate(0, 0, dayIndex)
			cfg.Adapter.SetClock(date)
			mods, accepted := budget.Apply(dayIndex, intention)
			if intention.Event != "" && intention.Event != "none" {
				record(dayIndex, date, "event", fmt.Sprintf("%s accepted=%v", intention.Event, accepted))
			}
			if mods.Travel {
				gymBundle = "hotel"
			}
			sleepQuality := 0.8
			hday := health.Generate(cfg.Profile, date, mods, stream(cfg.Seed, "health", dayIndex))
			sleepQuality = hday.SleepQuality
			if err := cfg.Adapter.SyncHealth(hday, loc); err != nil {
				return fail(fmt.Errorf("health sync day %d: %w", dayIndex, err))
			}
			stress := 0.0
			if mods.Stress {
				stress = 0.6
			}
			state.DecayDay(cfg.Profile, sleepQuality, stress)
			proposed := intention
			rec := report.SessionRecord{Day: dayIndex, Date: date.Format("2006-01-02"), Action: intention.Action, Intention: &proposed, Metrics: map[string]float64{}}
			if dayIndex == 0 && len(cfg.Profile.Aversions) > 0 {
				rec.Metrics["aversions_seeded"] = float64(len(cfg.Profile.Aversions))
			}
			dayActions := []actor.StateAction{}
			if live.deleteNext != "" {
				dayActions = append(dayActions, actor.StateAction{
					Kind: "gym-delete", Gym: live.deleteNext,
				})
				live.deleteNext = ""
			}
			dayActions = append(dayActions, intention.StateActions...)
			guarantee := live.guaranteeActions(dayIndex, days)
			dayActions = append(dayActions, guarantee...)
			if accepted {
				for _, action := range live.eventActions(intention.Event) {
					covered := false
					for _, planned := range guarantee {
						if planned.Kind == action.Kind {
							covered = true
						}
					}
					if !covered {
						dayActions = append(dayActions, action)
					}
				}
			}
			for _, action := range dayActions {
				applied, err := live.apply(action, cfg.Adapter, weekStart)
				if err != nil {
					return fail(fmt.Errorf("state action day %d: %w", dayIndex, err))
				}
				record(dayIndex, date, "state-action",
					fmt.Sprintf("%s %s applied=%v", action.Kind, action.Gym, applied))
				if applied {
					rec.StateActions = append(rec.StateActions, action)
					diary = appendDiary(diary, fmt.Sprintf("%s %s %s",
						rec.Date, action.Kind, action.Gym))
				}
			}
			if len(rec.StateActions) > 0 {
				rec.Metrics["state_action_count"] = float64(len(rec.StateActions))
				rec.Metrics["favorite_exercise_count"] = float64(len(live.profile.FavoriteExercises))
				rec.Metrics["favorite_equipment_declared"] = float64(len(live.profile.FavoriteEquipment))
			}
			switch intention.Action {
			case "train":
				n, notes, err := trainDay(cfg, &state, live, intention, date, gymBundle, loc, &rec, record, dayIndex, weekStart, days, gen)
				if err != nil {
					return fail(err)
				}
				trained += n
				anomalies += len(rec.Anomalies)
				for _, note := range notes {
					diary = appendDiary(diary, note)
				}
			case "external":
				applyExternal(&state, intention.ExternalKind)
				rec.Metrics["external"] = 1
			case "travel":
				gymBundle = "hotel"
			case "illness", "pain", "rest", "skip":
				// Recovery only; decay above already applied.
			default:
				return fail(fmt.Errorf("actor day %d: unknown action %q", dayIndex, intention.Action))
			}
			if intention.Action != "train" && intention.Action != "external" {
				state.DaysSinceTraining++
				if state.DaysSinceTraining%7 == 0 {
					state.DetrainWeek(cfg.Profile)
				}
			}
			snapshotState(&rec, &state)
			sessions = append(sessions, rec)
			diary = appendDiary(diary, fmt.Sprintf("%s %s", rec.Date, rec.Action))
		}
	}
	m := manifest("complete")
	record(days, start.AddDate(0, 0, days), "run-complete", out)
	if err := report.Write(out, m, events, sessions); err != nil {
		return report.Manifest{}, err
	}
	return m, nil
}

func trainDay(cfg Config, state *athlete.State, live *liveState, intention actor.DayIntention, date time.Time, gymBundle string, loc *time.Location, rec *report.SessionRecord, record func(int, time.Time, string, string), dayIndex, weekStart, days int, gen *generationStats) (int, []string, error) {
	readiness, err := cfg.Adapter.Readiness(loc)
	if err != nil {
		return 0, nil, fmt.Errorf("readiness day %d: %w", dayIndex, err)
	}
	// Travel keeps the hotel bundle unless a live gym or a
	// pending ad hoc location governs the day.
	travelIntention := intention
	if gymBundle == "hotel" && intention.Gym == "" && live.adhoc == "" {
		travelIntention.Gym = "hotel"
	}
	bundle, equipment, variants := live.resolveGym(travelIntention, weekStart)
	if equipment == nil {
		return 0, nil, fmt.Errorf("actor day %d: unknown gym %q", dayIndex, bundle)
	}
	adhocUsed := live.adhoc != "" && bundle == live.adhoc
	// Seeded skip-toggle slot (cycle 088): the first train
	// day from day 6 flips the profile preference once.
	skipWarmup := cfg.Profile.SkipWarmupCooldown
	if intention.SkipWarmup != nil {
		skipWarmup = *intention.SkipWarmup
	} else if days >= 30 && dayIndex >= 6 && !live.skipToggled &&
		!(cfg.Profile.HasPlan && dayIndex%7 < 3) {
		skipWarmup = !skipWarmup
		live.skipToggled = true
		flipped := skipWarmup
		if rec.Intention != nil {
			rec.Intention.SkipWarmup = &flipped
		}
		record(dayIndex, date, "skip-warmup-toggle",
			fmt.Sprintf("skip_warmup=%v for this session", skipWarmup))
	}
	duration := intention.DurationMin
	if duration <= 0 {
		duration = (cfg.Profile.DurationMin + cfg.Profile.DurationMax) / 2
	}
	stillSore := stillSoreMuscles(cfg.Profile, state, stream(cfg.Seed, "sore", dayIndex))
	req := GenerateRequest{
		Date: date, GymBundle: bundle, Equipment: equipment, DurationMin: duration,
		Prompt: intention.Prompt, Type: intention.Type, Methodology: intention.Methodology,
		Flags: intention.Flags, Muscles: intention.Muscles, StillSore: stillSore,
		SkipWarmup:       skipWarmup,
		ModifierVariants: variants,
		DisableDefault:   intention.DisableDefault,
		DisableGym:       intention.DisableGym,
		UsePlan:          cfg.Profile.HasPlan && dayIndex%7 < 3,
		WithPartner:      intention.WithPartner && cfg.Profile.PartnerAvailable,
	}
	if intention.WithPartner && !cfg.Profile.PartnerAvailable {
		record(dayIndex, date, "partner-unavailable",
			"actor asked with_partner but the profile has no partner")
	}
	// Bounded session-level retry with the identical request for
	// generation failures, and bounded re-plan for availability
	// failures: the declared combination has no servable exercise,
	// so the simulated user relaxes one dimension, as the app user
	// would, and the correction lands in events and diary. Neither
	// path draws RNG, so the planned life and every seeded stream
	// stay unchanged. Failures stay in the evidence.
	var served Served
	var notes []string
	identical, replans := 0, 0
	for attempt := 1; ; attempt++ {
		gen.attempts++
		var err error
		served, err = cfg.Adapter.Generate(req)
		if err == nil {
			break
		}
		gen.failures++
		record(dayIndex, date, "generation-failed",
			fmt.Sprintf("attempt %d/%d: %v", attempt, generationAttempts, err))
		switch {
		case errors.Is(err, ErrGeneration) && identical < generationAttempts-1:
			identical++
		case (errors.Is(err, ErrTypeUnavailable) || errors.Is(err, ErrFlagUnavailable) ||
			errors.Is(err, ErrPoolEmpty)) && replans < maxReplans:
			detail, ok := relaxAvailability(&req, err)
			if !ok {
				return 0, notes, fmt.Errorf("generate day %d: %w", dayIndex, err)
			}
			replans++
			record(dayIndex, date, "re-plan", detail)
			notes = append(notes, fmt.Sprintf("%s re-plan: %s",
				date.Format("2006-01-02"), detail))
		default:
			return 0, notes, fmt.Errorf("generate day %d: %w", dayIndex, err)
		}
	}
	// Pre-session fatigue: readiness judges the morning state, so
	// the oracle receives fatigue before execution mutates it.
	preFatigue := state.Fatigue
	exec := athlete.Execute(cfg.Profile, state, served.Activities, stream(cfg.Seed, "execute", dayIndex))
	submit := stream(cfg.Seed, "feedback", dayIndex).Float64() < cfg.Profile.FeedbackCompleteness
	submitted := exec
	if cfg.Feedback == FeedbackSliderOnly {
		// The explicit variant: the slider rides, the muscle
		// challenge stays home. The oracle still measures the
		// latent challenge the athlete felt.
		submitted.MuscleChallenge = nil
	}
	if cfg.Feedback == FeedbackChallengeOnly {
		// The explicit variant: the muscle challenge rides, the
		// per-exercise slider stays home, so served work stays
		// unrated. The oracle still measures the latent slider
		// the athlete felt.
		submitted.ActivityFeedback = nil
	}
	if err := cfg.Adapter.Complete(served, submitted, intention.Comment, submit); err != nil {
		return 0, notes, fmt.Errorf("complete day %d: %w", dayIndex, err)
	}
	result := oracle.Evaluate(oracle.Input{
		Training: served.Training,
		Profile:  live.profile, RequestedDuration: duration, RequestedType: req.Type,
		TypeExemptExerciseIDs:      served.TypeExemptExerciseIDs,
		ExplicitProgram:            served.ExplicitProgram,
		EquipmentExemptExerciseIDs: served.EquipmentExemptExerciseIDs,
		SkipWarmupCooldown:         req.SkipWarmup,
		RequestedMethodology:       req.Methodology,
		RequestedMuscles:           req.Muscles,
		RequestedFlags:             req.Flags,
		ExplicitElements:           served.ExplicitElements,
		ExcludedExerciseIDs:        served.ExcludedExerciseIDs,
		PartnerRequested:           req.WithPartner,
		PartnerPresent:             served.PartnerPresent,
		GymEquipment:               equipment,
		ModifierVariants:           variants,
		Activities:                 served.Activities, Execution: exec,
		LatentFatigue: preFatigue, Readiness: readiness,
	})
	rec.StillSore = stillSore
	if len(exec.MuscleChallenge) > 0 {
		rec.MuscleChallenge = exec.MuscleChallenge
	}
	rec.TrainingID = served.TrainingID
	rec.Training = served.Training
	rec.DurationMin = duration
	quality := exec.Quality
	rec.Quality = &quality
	rec.Anomalies = result.Anomalies
	for k, v := range result.Metrics {
		rec.Metrics[k] = v
	}
	if served.TargetCount > 0 {
		rec.Metrics["target_served_ratio"] = served.TargetServedRatio
		rec.Metrics["target_count"] = float64(served.TargetCount)
		rec.Metrics["explicit_target_count"] = float64(served.ExplicitTargetCount)
	}
	if served.AcceleratedCount > 0 {
		rec.Metrics["fresh_modifier"] = served.FreshModifier
		rec.Metrics["accelerated_count"] = float64(served.AcceleratedCount)
		blocked := make(map[string]bool)
		for _, muscle := range stillSore {
			blocked[muscle] = true
		}
		for _, muscle := range gen.prevJointPain {
			blocked[muscle] = true
		}
		accelerated := make(map[string]bool, len(served.AcceleratedExerciseIDs))
		for _, id := range served.AcceleratedExerciseIDs {
			accelerated[id] = true
		}
		blockedCount := 0
		for _, activity := range served.Activities {
			if activity.Phase != "work" || !accelerated[activity.ExerciseID] {
				continue
			}
			for _, muscle := range activity.PrimaryMuscles {
				if blocked[muscle] {
					blockedCount++
					break
				}
			}
		}
		rec.Metrics["accelerated_blocked_count"] = float64(blockedCount)
	}
	// every completion writes a feedback row, and the
	// backend reads joint pain from the latest one alone:
	// a session without submitted joint pain clears it.
	if submit {
		gen.prevJointPain = append([]string{}, exec.JointPain...)
	} else {
		gen.prevJointPain = nil
	}
	if served.TrajectoryRef != "" {
		rec.Metrics["trajectory"] = 1
		record(dayIndex, date, "trajectory", served.TrajectoryRef)
	}
	rec.Gym = bundle
	rec.GymEquipment = equipment
	servedIDs := make([]string, 0, len(served.Activities))
	for _, activity := range served.Activities {
		if activity.Phase == "" || activity.Phase == "work" {
			servedIDs = append(servedIDs, activity.ExerciseID)
		}
	}
	live.noteServed(servedIDs)
	if adhocUsed {
		live.deleteNext = live.adhoc
		live.adhoc = ""
	}
	state.DaysSinceTraining = 0
	return 1, notes, nil
}

func sensations(p profiles.Profile, s *athlete.State) []string {
	out := []string{}
	for i, muscle := range profiles.Muscles {
		if s.Soreness[i] > 55 {
			out = append(out, muscle+" still sore")
		} else if s.Fatigue[i] > 40 {
			out = append(out, muscle+" fatigued")
		}
	}
	if len(out) == 0 {
		out = append(out, "feeling normal")
	}
	return out
}

func stillSoreMuscles(p profiles.Profile, s *athlete.State, rng *rand.Rand) []string {
	out := []string{}
	for i, muscle := range profiles.Muscles {
		if s.Soreness[i] > 55 && rng.Float64() < p.FeedbackCompleteness {
			out = append(out, muscle)
		}
	}
	return out
}

func applyExternal(s *athlete.State, kind string) {
	// Generic external load: legs and core fatigue, scaled by kind class.
	load := 18.0
	switch kind {
	case "run", "football", "sport":
		load = 34
	case "yoga", "mobility":
		load = 8
	case "walk":
		load = 6
	}
	for i, muscle := range profiles.Muscles {
		if muscle == "legs" || muscle == "glutes" || muscle == "core" {
			s.Fatigue[i] = min(100, s.Fatigue[i]+load)
		}
	}
	s.DaysSinceTraining = 0
}

func appendDiary(diary []string, entry string) []string {
	diary = append(diary, entry)
	if len(diary) > 14 {
		diary = diary[len(diary)-14:]
	}
	return diary
}

// snapshotState persists the end-of-day latent state into the
// session record (cycle 064): adaptation as capacity per
// canonical muscle and load anchors per canonical class, and
// soreness per muscle. Values round to two decimals, the
// evidence precision the oracle metrics already use. The
// snapshot reads state only; it never feeds the backend.
func snapshotState(rec *report.SessionRecord, state *athlete.State) {
	round := func(value float64) float64 {
		return math.Round(value*100) / 100
	}
	rec.Capacity = make(map[string]float64, len(profiles.Muscles))
	rec.Soreness = make(map[string]float64, len(profiles.Muscles))
	for i, muscle := range profiles.Muscles {
		rec.Capacity[muscle] = round(state.Capacity[i])
		rec.Soreness[muscle] = round(state.Soreness[i])
	}
	rec.LoadAnchors = make(map[string]float64, len(profiles.LoadClasses))
	for i, class := range profiles.LoadClasses {
		rec.LoadAnchors[class] = round(state.LoadAnchors[i])
	}
}

// poolRelaxationNote names the measured servable count behind
// a pool-empty re-plan choice, and the minimum it had to reach.
func poolRelaxationNote(dimension string, count, minPool int) string {
	if minPool > 0 {
		return fmt.Sprintf("relaxing %s serves %d (servable minimum %d)",
			dimension, count, minPool)
	}
	return fmt.Sprintf("relaxing %s serves %d", dimension, count)
}

// relaxAvailability drops one declared dimension from the request
// after an availability error, in the declared order. A type error
// drops the type first, keeping the methodology, then the
// methodology. A flag error drops the flags first, then the type,
// then the methodology. A pool-empty error drops the first
// binding declared dimension, in the declared order muscles,
// flags, type, methodology, whose measured relaxation reaches
// the servable minimum (cycle 073; proficiency binds through
// the methodology, whose relaxation serves at least the
// proficiency count, and equipment and recency have no request
// dimension). A measured relaxation below the minimum never
// drops: when every measured declared relaxation is below it,
// the re-plan fails loud instead of generating on a pool that
// cannot fill the session shape. Only a binding with no
// measured declared dimension falls through to the declared
// order. It reports the correction for the event and diary
// record, or false when nothing is left to relax.
func relaxAvailability(req *GenerateRequest, err error) (string, bool) {
	var poolEmpty *PoolEmptyError
	if errors.As(err, &poolEmpty) {
		counts := make(map[string]int, len(poolEmpty.Binding))
		for _, relaxation := range poolEmpty.Binding {
			if relaxation.Count > counts[relaxation.Dimension] {
				counts[relaxation.Dimension] = relaxation.Count
			}
		}
		measured := false
		for _, dimension := range []string{"muscles", "flags", "type", "methodology"} {
			count, ok := counts[dimension]
			label := dimension
			if dimension == "methodology" && !ok {
				count, ok = counts["proficiency"]
				label = "proficiency"
			}
			if !ok {
				continue
			}
			present := (dimension == "muscles" && len(req.Muscles) > 0) ||
				(dimension == "flags" && len(req.Flags) > 0) ||
				(dimension == "type" && req.Type != "") ||
				(dimension == "methodology" && req.Methodology != "")
			if !present {
				continue
			}
			measured = true
			if count < poolEmpty.MinPool {
				continue
			}
			note := poolRelaxationNote(label, count, poolEmpty.MinPool)
			switch dimension {
			case "muscles":
				detail := fmt.Sprintf("declared muscles %s empty the exercise pool, dropped; %s; type %q and methodology %q kept",
					strings.Join(req.Muscles, ", "), note, req.Type, req.Methodology)
				req.Muscles = nil
				return detail, true
			case "flags":
				detail := fmt.Sprintf("declared flags %s empty the exercise pool, dropped; %s; type %q and methodology %q kept",
					strings.Join(req.Flags, ", "), note, req.Type, req.Methodology)
				req.Flags = nil
				return detail, true
			case "type":
				detail := fmt.Sprintf("declared type %q empties the exercise pool, dropped; %s; muscles %s and methodology %q kept",
					req.Type, note, strings.Join(req.Muscles, ", "), req.Methodology)
				req.Type = ""
				return detail, true
			case "methodology":
				detail := fmt.Sprintf("declared methodology %q empties the exercise pool, dropped; %s; muscles %s and type %q kept",
					req.Methodology, note, strings.Join(req.Muscles, ", "), req.Type)
				req.Methodology = ""
				return detail, true
			}
		}
		if measured {
			return "", false
		}
	}
	if errors.Is(err, ErrFlagUnavailable) && len(req.Flags) > 0 {
		detail := fmt.Sprintf("declared flags %s unavailable, dropped; type %q and methodology %q kept",
			strings.Join(req.Flags, ", "), req.Type, req.Methodology)
		req.Flags = nil
		return detail, true
	}
	if req.Type != "" {
		detail := fmt.Sprintf("declared type %q unavailable, dropped; methodology %q kept",
			req.Type, req.Methodology)
		req.Type = ""
		return detail, true
	}
	if req.Methodology != "" {
		detail := fmt.Sprintf("declared methodology %q unavailable, dropped", req.Methodology)
		req.Methodology = ""
		return detail, true
	}
	if len(req.Flags) > 0 {
		detail := fmt.Sprintf("declared flags %s unavailable, dropped",
			strings.Join(req.Flags, ", "))
		req.Flags = nil
		return detail, true
	}
	if len(req.Muscles) > 0 {
		detail := fmt.Sprintf("declared muscles %s unavailable, dropped",
			strings.Join(req.Muscles, ", "))
		req.Muscles = nil
		return detail, true
	}
	return "", false
}

// sortedIDs renders a catalog ID set in deterministic order for
// the actor vocabulary.
func sortedIDs(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// readinessPostponeScore mirrors the product plan-postpone
// score: below it the app proposes postponing, so an obedient
// simulated user rests instead of training (cycle 087).
const readinessPostponeScore = 35

// obeyReadiness disposes the readiness-obedience trait: at a
// readiness below the postpone score, a seeded draw under the
// profile obedience rests the first planned train day of the
// week. The actor already saw the readiness; this is the
// deterministic disposition, recorded by the caller.
func obeyReadiness(cfg Config, plan *actor.WeekPlan, readiness *int, weekStart int) bool {
	if readiness == nil || *readiness >= readinessPostponeScore {
		return false
	}
	if stream(cfg.Seed, "readiness", weekStart).Float64() >= cfg.Profile.ReadinessObedience {
		return false
	}
	for i := range plan.Days {
		if plan.Days[i].Action == "train" {
			plan.Days[i].Action = "rest"
			return true
		}
	}
	return false
}
