package llm

// Cycle 021 (P1b): the deterministic mechanical fixes. The budget,
// the reservation, the compensation, the targeting fallback, the
// deload and the cleanup live here as pure functions over the DAG's
// intermediate values, so each one is unit-testable without a model
// call. Every intervention records what it did in the step that
// applied it: a fallback is recorded, never silent.

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// ErrDegenerateGeneration marks the loud failures of cycle 021
// (R6): cleanup left no usable work exercises. The service maps
// it to its malformed-training error after the retry budget.
var ErrDegenerateGeneration = errors.New("no usable work exercises after cleanup")

// primaryMusclesOf returns the groups an exercise trains as primary:
// the catalog field from cycle 020 when present, the legacy first
// muscle otherwise. Muscles[0] is not primary-first in the catalog
// (the 020 sweep found the swaps), so the field wins when it exists.
func primaryMusclesOf(ex model.Exercise) []string {
	if len(ex.PrimaryMuscles) > 0 {
		return []string(ex.PrimaryMuscles)
	}
	if len(ex.Muscles) > 0 {
		return []string{ex.Muscles[0]}
	}
	return nil
}

// anyMusclesOf returns every group an exercise trains, primary and
// secondary, deduplicated in catalog order.
func anyMusclesOf(ex model.Exercise) []string {
	seen := make(map[string]bool)
	var out []string
	for _, muscle := range append(append([]string{}, ex.PrimaryMuscles...), ex.SecondaryMuscles...) {
		if !seen[muscle] {
			seen[muscle] = true
			out = append(out, muscle)
		}
	}
	if len(out) > 0 {
		return out
	}
	return []string(ex.Muscles)
}

func hasPrimaryMuscle(ex model.Exercise, muscle string) bool {
	for _, m := range primaryMusclesOf(ex) {
		if m == muscle {
			return true
		}
	}
	return false
}

// truePatternsOf returns the exercise's movement patterns that count
// as true movement patterns (the 9 of cycle 020).
func truePatternsOf(ex model.Exercise) []string {
	trueSet := make(map[string]bool, len(model.TrueMovementPatterns))
	for _, p := range model.TrueMovementPatterns {
		trueSet[p] = true
	}
	var out []string
	for _, p := range ex.MovementPattern {
		if trueSet[p] {
			out = append(out, p)
		}
	}
	return out
}

// --- R1: priced-slot budget -------------------------------------------

// slotBudget is the duration converted to priced slots before any
// exercise is chosen (Fitbod model, Q-001): slot prices in minutes
// by position, and the margin held back from the budget.
type slotBudget struct {
	Slots  []float64
	Margin int
}

// count is the number of work exercises the budget buys.
func (b slotBudget) count() int { return len(b.Slots) }

// fitbodSlotPrices are Fitbod's slot prices by position: first slot
// ~15 min, then 12, 10, 7 from the fourth on, core 5. Vigor adapts
// them to its density bands (Q-001): the prices scale by the
// methodology pace and by a global factor, because a Vigor work
// exercise costs roughly a third of a Fitbod slot at the same
// position (superset and circuit rounds, shorter rests, the load
// scaler behind them). The shape — decreasing prices, a margin, a
// cheaper core slot — is Fitbod's; the level is Vigor's.
var fitbodSlotPrices = []float64{15, 12, 10, 7}

const (
	slotPriceScale  = 0.30 // Vigor adaptation of the Fitbod level
	slotCorePrice   = 5.0  // Fitbod core slot, before scaling
	slotFloor       = 3    // density band sanity floor (Q-001)
	slotCap         = 8    // seven groups plus one emphasis slot
	slotCoreReserve = 1    // one slot is priced as core work
)

// methodologyPace scales slot prices by methodology: strength work
// costs more minutes per exercise than circuit work.
func methodologyPace(methodologyID string) float64 {
	switch methodologyID {
	case "strength":
		return 1.1
	case "endurance":
		return 1.4
	case "supersets":
		return 0.95
	case "circuit":
		return 0.85
	case "emom", "amrap", "hiit", "for_time":
		return 0.9
	case "mobility":
		return 0.6
	default:
		return 1.0
	}
}

// pricedSlotBudget converts a duration to priced slots. The margin
// is Fitbod's: 4 minutes under 31, 2 minutes from 31 on. Slots fill
// the remaining budget in price order; one slot is priced as core
// work. The count never drops below the sanity floor of 3 work
// exercises and never exceeds the cap of 8. A non-positive duration
// buys no budget: the caller falls back to the density band.
func pricedSlotBudget(durationMinutes int, methodologyID string) slotBudget {
	if durationMinutes <= 0 {
		return slotBudget{}
	}
	margin := 2
	if durationMinutes < 31 {
		margin = 4
	}
	budget := float64(durationMinutes - margin)
	pace := methodologyPace(methodologyID)
	price := func(position int) float64 {
		base := fitbodSlotPrices[len(fitbodSlotPrices)-1]
		if position < len(fitbodSlotPrices) {
			base = fitbodSlotPrices[position]
		}
		return base * slotPriceScale * pace
	}
	var slots []float64
	spent := 0.0
	// Fitbod starts every workout from 2 non-core + 2 core slots:
	// the floor is 4 from 15 minutes on, 3 below it.
	floor := slotFloor
	if durationMinutes >= 15 {
		floor = 4
	}
	for len(slots) < slotCap {
		p := price(len(slots))
		if spent+p > budget && len(slots) >= floor {
			break
		}
		slots = append(slots, round1(p))
		spent += p
	}
	// the last slot is priced as core work when core is not already
	// the cheapest thing on the table.
	if len(slots) > slotCoreReserve {
		core := round1(slotCorePrice * slotPriceScale * pace)
		if core < slots[len(slots)-1] {
			slots[len(slots)-1] = core
		}
	}
	return slotBudget{Slots: slots, Margin: margin}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// describe renders the budget for the strategy and selection prompts:
// the methodology is chosen against slots, not free minutes.
func (b slotBudget) describe(durationMinutes int) string {
	if b.count() == 0 {
		return ""
	}
	prices := make([]string, len(b.Slots))
	for i, s := range b.Slots {
		prices[i] = fmt.Sprintf("%.1f", s)
	}
	return fmt.Sprintf(
		"Duration budget: %d minutes buy %d priced work slots (%s minutes, %d held back as margin). "+
			"Choose a methodology that fits %d work exercises in the time: at short durations prefer "+
			"compound work in superset or circuit over long-rest strength, and cut exercises, not sets, "+
			"when time is short.",
		durationMinutes, b.count(), strings.Join(prices, ", "), b.Margin, b.count())
}

// --- R9: soft threshold ------------------------------------------------

// softThresholdGroups is the ratified soft coverage threshold: at
// least 5 groups of 7 at 20 minutes or less, 6 of 7 above 20 up to
// 40, no threshold above 40, and none on explicit targeted work.
// It is met by reserving slots, never by rejecting a session.
func softThresholdGroups(durationMinutes int, targeted bool) int {
	if targeted || durationMinutes <= 0 {
		return 0
	}
	switch {
	case durationMinutes <= 20:
		return 5
	case durationMinutes <= 40:
		return 6
	default:
		return 0
	}
}

// --- R4: targeting fallback ---------------------------------------------

// targetingFallback fixes the primaries when Jev returned none
// (Q-003): the user's requested muscles outrank the scores;
// otherwise the top-scored muscle becomes primary, plus every
// muscle within 0.15 of the top score. The 1.5 bar stays (Q-004):
// this covers Jev answering without primaries, never Jev failing.
// It returns the primaries in score order and the rule applied, or
// nil primaries when there is nothing to fall back on.
func targetingFallback(userMuscles []string, scores map[string]float64) ([]string, string) {
	if len(userMuscles) > 0 {
		return append([]string{}, userMuscles...), "user-muscles"
	}
	if len(scores) == 0 {
		return nil, ""
	}
	top := math.Inf(-1)
	for _, score := range scores {
		if score > top {
			top = score
		}
	}
	var primaries []string
	for muscle, score := range scores {
		if score >= top-0.15 {
			primaries = append(primaries, muscle)
		}
	}
	sort.Slice(primaries, func(i, j int) bool {
		if scores[primaries[i]] != scores[primaries[j]] {
			return scores[primaries[i]] > scores[primaries[j]]
		}
		return primaries[i] < primaries[j]
	})
	return primaries, "top-score-within-0.15"
}

// recordStepNote appends a deterministic-decision note to a decision
// step, so the fallback stays reviewable in the trajectory.
func recordStepNote(step *model.ModelStep, note string) {
	payload := step.DM.Data()
	payload.Notes = append(payload.Notes, note)
	step.DM = datatypes.NewJSONType(payload)
}

// --- R2/R9: coverage reservation -----------------------------------------

// reservationInput carries everything the reservation books against.
type reservationInput struct {
	targeting       pipeline.MuscleTargeting
	userMuscles     []string
	calibrationGaps map[string]int
	durationMinutes int
	targeted        bool
	slotCount       int
	weeklySeries    map[string]float64 // fractional series, last 7 days
}

// weeklyMAVCap is the weekly fractional-series cap per group
// (Q-005/Q-009): the reservation does not book coverage slots for a
// group already at its cap. Jev primaries and user muscles are not
// coverage: emphasis outranks the cap.
const weeklyMAVCap = 20.0

// planReservation books the slots in fill order (Q-002): Jev
// primaries first, then user muscles, calibration gaps, coverage to
// the soft threshold, and pattern slots last (at least 3 true
// patterns at 20 minutes or less). Resting muscles are never
// booked. The plan is the booking; applyReservation fills it.
func planReservation(in reservationInput) []pipeline.ReservationRecord {
	avoid := make(map[string]bool, len(in.targeting.AvoidMuscles))
	for _, muscle := range in.targeting.AvoidMuscles {
		avoid[muscle] = true
	}
	booked := make(map[string]bool)
	var plan []pipeline.ReservationRecord
	book := func(muscle, reason string) {
		if muscle == "" || avoid[muscle] || booked[muscle] {
			return
		}
		booked[muscle] = true
		plan = append(plan, pipeline.ReservationRecord{Muscle: muscle, Reason: reason})
	}

	// Jev primaries, highest score first.
	primaries := append([]string{}, in.targeting.PrimaryMuscles...)
	sort.SliceStable(primaries, func(i, j int) bool {
		return in.targeting.Scores[primaries[i]] > in.targeting.Scores[primaries[j]]
	})
	for _, muscle := range primaries {
		book(muscle, "jev-primary")
	}
	for _, muscle := range in.userMuscles {
		book(muscle, "user-muscle")
	}
	// calibration gaps, least calibrated first.
	gaps := make([]string, 0, len(in.calibrationGaps))
	for muscle := range in.calibrationGaps {
		gaps = append(gaps, muscle)
	}
	sort.Slice(gaps, func(i, j int) bool {
		if in.calibrationGaps[gaps[i]] != in.calibrationGaps[gaps[j]] {
			return in.calibrationGaps[gaps[i]] < in.calibrationGaps[gaps[j]]
		}
		return gaps[i] < gaps[j]
	})
	for _, muscle := range gaps {
		book(muscle, "calibration")
	}
	// coverage to the soft threshold: surviving groups by Jev score,
	// honoring the weekly MAV cap. The threshold counts groups the
	// session trains in any position; the booking is conservative
	// and books a primary slot per group until the threshold count
	// of booked groups is reached — compounds cover more in
	// practice, never less.
	if threshold := softThresholdGroups(in.durationMinutes, in.targeted); threshold > 0 {
		var rest []string
		for _, muscle := range sevenGroups {
			if !booked[muscle] && !avoid[muscle] && in.weeklySeries[muscle] < weeklyMAVCap {
				rest = append(rest, muscle)
			}
		}
		sort.Slice(rest, func(i, j int) bool {
			if in.targeting.Scores[rest[i]] != in.targeting.Scores[rest[j]] {
				return in.targeting.Scores[rest[i]] > in.targeting.Scores[rest[j]]
			}
			return rest[i] < rest[j]
		})
		for _, muscle := range rest {
			if len(booked) >= threshold {
				break
			}
			book(muscle, "coverage")
		}
	}
	// pattern slots: at least 3 true patterns at short durations.
	// The pattern itself is chosen at fill time, against what the
	// selection already covers; the booking only reserves the count.
	if in.durationMinutes > 0 && in.durationMinutes <= 20 && !in.targeted {
		for i := 0; i < 3; i++ {
			plan = append(plan, pipeline.ReservationRecord{Reason: "pattern"})
		}
	}
	return plan
}

// sevenGroups is the canonical muscle vocabulary.
var sevenGroups = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}

// candidateFilter is the shared guard every deterministic pick
// passes: not selected, not recent, not on the avoid-list, not
// contraindicated — the same filters that guard the selection.
type candidateFilter struct {
	selected map[string]bool
	recent   map[string]bool
	avoid    map[string]bool
	patterns []string
}

func newCandidateFilter(selection pipeline.ExerciseSelection, recent, avoid, patterns []string) candidateFilter {
	f := candidateFilter{
		selected: make(map[string]bool),
		recent:   make(map[string]bool, len(recent)),
		avoid:    make(map[string]bool, len(avoid)),
		patterns: patterns,
	}
	for _, s := range selection.Exercises {
		f.selected[s.ExerciseID] = true
	}
	for _, id := range recent {
		f.recent[id] = true
	}
	for _, id := range avoid {
		f.avoid[id] = true
	}
	return f
}

func (f candidateFilter) ok(ex model.Exercise) bool {
	return !f.selected[ex.ID] && !f.recent[ex.ID] && !f.avoid[ex.ID] &&
		!matchesContraindicatedPattern(ex, f.patterns)
}

// pickPrimary returns the first pool candidate training muscle as
// primary that passes the filter, preferring compound mechanic:
// short sessions cover more per slot with multi-joint work.
func pickPrimary(candidates []model.Exercise, muscle string, f candidateFilter) (model.Exercise, bool) {
	var fallback model.Exercise
	found := false
	for _, ex := range candidates {
		if !hasPrimaryMuscle(ex, muscle) || !f.ok(ex) {
			continue
		}
		if ex.Mechanic == "compound" {
			return ex, true
		}
		if !found {
			fallback, found = ex, true
		}
	}
	return fallback, found
}

// selectionCoverage recomputes the work-selection coverage state:
// primary-covered groups, any-position groups, true patterns, and
// the work count.
func selectionCoverage(selection pipeline.ExerciseSelection, byID map[string]model.Exercise) (primary, anyPos, patterns map[string]bool, workCount int) {
	primary = make(map[string]bool)
	anyPos = make(map[string]bool)
	patterns = make(map[string]bool)
	for _, s := range selection.Exercises {
		if s.Phase != "work" {
			continue
		}
		workCount++
		ex, ok := byID[s.ExerciseID]
		if !ok {
			continue
		}
		for _, muscle := range primaryMusclesOf(ex) {
			primary[muscle] = true
		}
		for _, muscle := range anyMusclesOf(ex) {
			anyPos[muscle] = true
		}
		for _, pattern := range truePatternsOf(ex) {
			patterns[pattern] = true
		}
	}
	return primary, anyPos, patterns, workCount
}

// applyReservation fills the booked slots against the model's
// selection. A muscle slot is filled when a selected work exercise
// trains the muscle as primary; otherwise the first safe candidate
// is appended while the slot budget has room, or swapped in for a
// selected exercise whose removal loses no booked coverage. The
// slot budget cannot block a reserved slot (Q-002): at the cap the
// swap path runs, and only an unswappable selection leaves the slot
// unfilled — reported in the record, never silent. Pattern slots
// fill the same way against uncovered true patterns.
//
// It returns the updated selection, the filled records, and the
// injected muscle -> exercise map for load-time enforcement.
func applyReservation(
	selection pipeline.ExerciseSelection,
	plan []pipeline.ReservationRecord,
	candidates []model.Exercise,
	recent, avoid, patterns []string,
	slotCount int,
) (pipeline.ExerciseSelection, []pipeline.ReservationRecord, map[string]string) {
	injected := make(map[string]string)
	if len(plan) == 0 || len(candidates) == 0 {
		return selection, plan, injected
	}
	byID := make(map[string]model.Exercise, len(candidates))
	for _, ex := range candidates {
		byID[ex.ID] = ex
	}
	// bookedMuscles marks priority slots (Jev primaries and user
	// muscles): their primary coverage outranks coverage booked
	// for the soft threshold when the slot budget binds.
	bookedMuscles := make(map[string]bool)
	for _, slot := range plan {
		if slot.Muscle != "" {
			priority := slot.Reason == "jev-primary" || slot.Reason == "user"
			bookedMuscles[slot.Muscle] = bookedMuscles[slot.Muscle] || priority
		}
	}

	records := make([]pipeline.ReservationRecord, len(plan))
	copy(records, plan)
	for i := range records {
		slot := &records[i]
		primary, anyPos, coveredPatterns, workCount := selectionCoverage(selection, byID)
		filter := newCandidateFilter(selection, recent, avoid, patterns)

		var candidate model.Exercise
		var ok bool
		switch {
		case slot.Muscle != "" && primary[slot.Muscle]:
			slot.Filled = true
			slot.Note = "covered by the selection"
			continue
		case slot.Muscle != "":
			candidate, ok = pickPrimary(candidates, slot.Muscle, filter)
			if !ok {
				slot.Note = "no safe primary candidate in the pool"
				log.Debug().Str("muscle", slot.Muscle).Msg("reserved slot has no safe candidate")
				continue
			}
		default: // pattern slot
			if len(coveredPatterns) >= 3 {
				slot.Filled = true
				slot.Note = "patterns covered by the selection"
				continue
			}
			candidate, slot.Pattern, ok = pickPattern(candidates, coveredPatterns, filter)
			if !ok {
				slot.Note = "no safe candidate for an uncovered pattern"
				continue
			}
		}

		rationale := "deterministic reservation for " + slotLabel(*slot)
		if slotCount <= 0 || workCount < slotCount {
			selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{
				ExerciseID: candidate.ID, Rationale: rationale, Phase: "work",
			})
		} else {
			// a Jev primary (or a user muscle) outranks any-position
			// coverage of an unbooked group: the swap may lose the
			// latter, never a booked muscle's primary coverage.
			relax := slot.Reason == "jev-primary" || slot.Reason == "user"
			idx := reservationSwapIndex(selection, byID, bookedMuscles, anyPos, candidate, relax)
			if idx < 0 {
				slot.Note = "slot budget full and nothing swappable"
				log.Debug().Str("slot", slotLabel(*slot)).Msg("reserved slot cannot be served within the slot budget")
				continue
			}
			replaced := selection.Exercises[idx]
			selection.Exercises[idx] = pipeline.SelectedExercise{
				ExerciseID: candidate.ID,
				Rationale:  rationale + " (replaces " + replaced.ExerciseID + ")",
				Phase:      "work",
			}
		}
		slot.Filled = true
		slot.ExerciseID = candidate.ID
		if slot.Muscle != "" {
			injected[slot.Muscle] = candidate.ID
		}
		log.Debug().Str("slot", slotLabel(*slot)).Str("exercise_id", candidate.ID).Msg("filled reserved slot")
	}
	return selection, records, injected
}

func slotLabel(slot pipeline.ReservationRecord) string {
	if slot.Muscle != "" {
		return slot.Muscle
	}
	return "pattern " + slot.Pattern
}

// pickPattern returns a candidate carrying a true pattern the
// selection does not cover yet, preferring compound work.
func pickPattern(candidates []model.Exercise, covered map[string]bool, f candidateFilter) (model.Exercise, string, bool) {
	var fallback model.Exercise
	var fallbackPattern string
	found := false
	for _, ex := range candidates {
		if !f.ok(ex) {
			continue
		}
		for _, pattern := range truePatternsOf(ex) {
			if covered[pattern] {
				continue
			}
			if ex.Mechanic == "compound" {
				return ex, pattern, true
			}
			if !found {
				fallback, fallbackPattern, found = ex, pattern, true
			}
		}
	}
	return fallback, fallbackPattern, found
}

// reservationSwapIndex returns the first selected work exercise
// whose replacement by candidate loses no booked muscle's primary
// coverage and no any-position group coverage.
func reservationSwapIndex(
	selection pipeline.ExerciseSelection,
	byID map[string]model.Exercise,
	bookedMuscles, anyPos map[string]bool,
	candidate model.Exercise,
	relaxAnyPos bool,
) int {
	for i, s := range selection.Exercises {
		if s.Phase != "work" {
			continue
		}
		if _, ok := byID[s.ExerciseID]; !ok {
			continue
		}
		// coverage without i, plus the candidate.
		primaryAfter := make(map[string]bool)
		anyAfter := make(map[string]bool)
		for j, other := range selection.Exercises {
			if j == i || other.Phase != "work" {
				continue
			}
			if oex, ok := byID[other.ExerciseID]; ok {
				for _, m := range primaryMusclesOf(oex) {
					primaryAfter[m] = true
				}
				for _, m := range anyMusclesOf(oex) {
					anyAfter[m] = true
				}
			}
		}
		for _, m := range primaryMusclesOf(candidate) {
			primaryAfter[m] = true
		}
		for _, m := range anyMusclesOf(candidate) {
			anyAfter[m] = true
		}
		kept := true
		for muscle, priority := range bookedMuscles {
			if relaxAnyPos && !priority {
				continue
			}
			// a booked muscle already primary-covered must stay so.
			coveredBefore := false
			for _, sel := range selection.Exercises {
				if sel.Phase != "work" {
					continue
				}
				if sex, ok := byID[sel.ExerciseID]; ok && hasPrimaryMuscle(sex, muscle) {
					coveredBefore = true
					break
				}
			}
			if coveredBefore && !primaryAfter[muscle] {
				kept = false
				break
			}
		}
		if !kept {
			continue
		}
		if !relaxAnyPos {
			for muscle := range anyPos {
				if !anyAfter[muscle] {
					kept = false
					break
				}
			}
		}
		if kept {
			return i
		}
	}
	return -1
}

// weeklyFractionalSeries counts the last 7 days of fractional
// series per group from the recent trainings: 1.0 primary, 0.5
// secondary (Q-005). Exercises outside the pool count nothing.
func weeklyFractionalSeries(trainings []model.Training, pool []model.Exercise, now time.Time) map[string]float64 {
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	series := make(map[string]float64, len(sevenGroups))
	cutoff := now.AddDate(0, 0, -7)
	for _, training := range trainings {
		if training.CreatedAt.Before(cutoff) {
			continue
		}
		for _, routine := range training.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					ex, ok := byID[activity.ExerciseID]
					if !ok {
						continue
					}
					sets := float64(block.Repeats)
					if sets <= 0 {
						sets = 1
					}
					for _, muscle := range primaryMusclesOf(ex) {
						series[muscle] += sets
					}
					for _, muscle := range ex.SecondaryMuscles {
						series[muscle] += sets * 0.5
					}
				}
			}
		}
	}
	return series
}

// --- R3: pattern-preserving compensation ---------------------------------

// patternFamily groups the true patterns for compensation tolerance
// (Q-005): Push and Pull share a family; Squat, Hinge and Lunge
// share one; the rest stand alone.
func patternFamily(pattern string) string {
	switch pattern {
	case "Push", "Pull":
		return "upper"
	case "Squat", "Hinge", "Lunge":
		return "lower"
	default:
		return pattern
	}
}

// compensateConstraints repairs the selection after the
// contraindication filter removed work exercises (M4). A removed
// exercise whose muscle may still train gets a substitute: same
// primary muscle, exact movement pattern first, then the pattern
// family, then any pattern. A removed exercise whose muscle must
// rest gets no substitute for that muscle: the freed slot is
// reallocated to the surviving groups in Jev score order, one slot
// per group round-robin. Every repair is recorded; a slot that
// cannot be repaired is recorded unfilled, never silent.
//
// removed carries the work exercises the filter dropped, in
// selection order. The slot budget caps the total work count.
func compensateConstraints(
	selection pipeline.ExerciseSelection,
	removed []model.Exercise,
	targeting pipeline.MuscleTargeting,
	candidates []model.Exercise,
	recent, avoid, patterns []string,
	slotCount int,
) (pipeline.ExerciseSelection, []pipeline.CompensationRecord, map[string]string) {
	injected := make(map[string]string)
	if len(removed) == 0 || len(candidates) == 0 {
		return selection, nil, injected
	}
	resting := make(map[string]bool, len(targeting.AvoidMuscles))
	for _, muscle := range targeting.AvoidMuscles {
		resting[muscle] = true
	}
	byID := make(map[string]model.Exercise, len(candidates))
	for _, ex := range candidates {
		byID[ex.ID] = ex
	}
	// surviving groups in Jev score order, for round-robin
	// reallocation.
	var survivors []string
	for _, muscle := range sevenGroups {
		if !resting[muscle] {
			survivors = append(survivors, muscle)
		}
	}
	sort.Slice(survivors, func(i, j int) bool {
		if targeting.Scores[survivors[i]] != targeting.Scores[survivors[j]] {
			return targeting.Scores[survivors[i]] > targeting.Scores[survivors[j]]
		}
		return survivors[i] < survivors[j]
	})

	var records []pipeline.CompensationRecord
	reallocated := 0
	for _, gone := range removed {
		primaries := primaryMusclesOf(gone)
		muscle := ""
		if len(primaries) > 0 {
			muscle = primaries[0]
		}
		record := pipeline.CompensationRecord{RemovedExerciseID: gone.ID, Muscle: muscle}
		_, _, _, workCount := selectionCoverage(selection, byID)
		if slotCount > 0 && workCount >= slotCount {
			record.Kind = "unfilled"
			record.Note = "slot budget full"
			records = append(records, record)
			continue
		}
		filter := newCandidateFilter(selection, recent, avoid, patterns)
		// the removed exercise never substitutes for itself.
		filter.selected[gone.ID] = true
		var candidate model.Exercise
		var ok bool
		if muscle != "" && !resting[muscle] {
			candidate, record.Pattern, ok = pickSubstitute(candidates, gone, muscle, filter)
			record.Kind = "substitute"
		}
		if !ok {
			// the muscle must rest, or no substitute exists: the
			// freed slot goes to the surviving groups round-robin.
			record.Kind = "reallocation"
			for tries := 0; tries < len(survivors) && !ok; tries++ {
				group := survivors[(reallocated+tries)%len(survivors)]
				candidate, ok = pickPrimary(candidates, group, filter)
				if ok {
					record.Muscle = group
					reallocated += tries + 1
				}
			}
		}
		if !ok {
			record.Kind = "unfilled"
			record.Note = "no safe candidate in the pool"
			records = append(records, record)
			continue
		}
		selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{
			ExerciseID: candidate.ID,
			Rationale:  "deterministic compensation for " + gone.ID,
			Phase:      "work",
		})
		record.ExerciseID = candidate.ID
		if record.Muscle != "" {
			injected[record.Muscle] = candidate.ID
		}
		records = append(records, record)
		log.Debug().Str("removed", gone.ID).Str("exercise_id", candidate.ID).
			Str("kind", record.Kind).Msg("compensated constrained exercise")
	}
	return selection, records, injected
}

// pickSubstitute finds a same-primary-muscle substitute for a
// removed exercise: exact movement pattern first, then the pattern
// family, then any pattern (Q-005). Compound work wins ties.
func pickSubstitute(candidates []model.Exercise, gone model.Exercise, muscle string, f candidateFilter) (model.Exercise, string, bool) {
	// exact matching reads every label, buckets included: an
	// isolation fly substitutes with isolation work before a
	// compound press. Family matching reads true patterns only.
	gonePatterns := []string(gone.MovementPattern)
	for _, tier := range []int{0, 1, 2} {
		var fallback model.Exercise
		var fallbackPattern string
		found := false
		for _, ex := range candidates {
			if !hasPrimaryMuscle(ex, muscle) || !f.ok(ex) {
				continue
			}
			pattern := ""
			for _, p := range ex.MovementPattern {
				for _, gp := range gonePatterns {
					if tier == 0 && p == gp {
						pattern = p
					}
					if tier == 1 && patternFamily(p) == patternFamily(gp) {
						pattern = p
					}
				}
			}
			if tier == 2 && len(truePatternsOf(ex)) > 0 {
				pattern = truePatternsOf(ex)[0]
			}
			if pattern == "" && tier < 2 {
				continue
			}
			if ex.Mechanic == "compound" {
				return ex, pattern, true
			}
			if !found {
				fallback, fallbackPattern, found = ex, pattern, true
			}
		}
		if found {
			return fallback, fallbackPattern, true
		}
	}
	return model.Exercise{}, "", false
}

// removedWorkExercises diffs the selection before and after the
// contraindication filter: the work exercises the filter dropped,
// resolved against the pool, in selection order.
func removedWorkExercises(before, after pipeline.ExerciseSelection, pool []model.Exercise) []model.Exercise {
	byID := make(map[string]model.Exercise, len(pool))
	for _, ex := range pool {
		byID[ex.ID] = ex
	}
	kept := make(map[string]bool)
	for _, s := range after.Exercises {
		kept[s.ExerciseID] = true
	}
	var removed []model.Exercise
	seen := make(map[string]bool)
	for _, s := range before.Exercises {
		if s.Phase != "work" || kept[s.ExerciseID] || seen[s.ExerciseID] {
			continue
		}
		seen[s.ExerciseID] = true
		if ex, ok := byID[s.ExerciseID]; ok {
			removed = append(removed, ex)
		}
	}
	return removed
}

// --- R6: deterministic cleanup + loud failure ----------------------------

// cleanupSelection removes invented and duplicated selections: an
// exercise ID outside its phase pool, or the same exercise twice in
// one phase. It records every removal.
func cleanupSelection(selection pipeline.ExerciseSelection, work, warmup, cooldown []model.Exercise) (pipeline.ExerciseSelection, []string) {
	pools := map[string]map[string]bool{
		"work":     poolIDSet(work),
		"warmup":   poolIDSet(warmup),
		"cooldown": poolIDSet(cooldown),
	}
	seen := make(map[string]bool)
	kept := selection.Exercises[:0]
	var notes []string
	for _, s := range selection.Exercises {
		pool, knownPhase := pools[s.Phase]
		switch {
		case knownPhase && len(pool) > 0 && !pool[s.ExerciseID]:
			notes = append(notes, "removed invented selection "+s.ExerciseID)
		case !knownPhase:
			notes = append(notes, "removed invented selection "+s.ExerciseID)
		case seen[s.Phase+":"+s.ExerciseID]:
			notes = append(notes, "removed duplicate selection "+s.ExerciseID)
		default:
			seen[s.Phase+":"+s.ExerciseID] = true
			kept = append(kept, s)
		}
	}
	selection.Exercises = kept
	return selection, notes
}

func poolIDSet(pool []model.Exercise) map[string]bool {
	set := make(map[string]bool, len(pool))
	for _, ex := range pool {
		set[ex.ID] = true
	}
	return set
}

// cleanupLoad removes invented and duplicated activities from the
// load and drops blocks and routines left empty. An activity with
// no dose (no reps and no duration) is unusable and goes too. It
// records every removal and returns the usable work count: zero
// usable work exercises is a loud failure, never a degraded
// session returned in silence.
func cleanupLoad(load pipeline.LoadProgramming, pools ...[]model.Exercise) (pipeline.LoadProgramming, []string, int) {
	known := make(map[string]bool)
	for _, pool := range pools {
		for _, ex := range pool {
			known[ex.ID] = true
		}
	}
	var notes []string
	workCount := 0
	routines := load.Routines[:0]
	for _, routine := range load.Routines {
		blocks := routine.Blocks[:0]
		for _, block := range routine.Blocks {
			seen := make(map[string]bool)
			activities := block.Activities[:0]
			for _, activity := range block.Activities {
				switch {
				case len(known) > 0 && !known[activity.ExerciseID]:
					notes = append(notes, "removed invented activity "+activity.ExerciseID)
				case seen[activity.ExerciseID]:
					notes = append(notes, "removed duplicate activity "+activity.ExerciseID)
				case activity.Reps <= 0 && activity.Duration <= 0:
					notes = append(notes, "removed unusable activity "+activity.ExerciseID)
				default:
					seen[activity.ExerciseID] = true
					activities = append(activities, activity)
					if routine.Type == "work" {
						workCount++
					}
				}
			}
			block.Activities = activities
			if len(activities) > 0 {
				if block.Repeats <= 0 {
					block.Repeats = 1
				}
				blocks = append(blocks, block)
			}
		}
		routine.Blocks = blocks
		if len(blocks) > 0 {
			routines = append(routines, routine)
		}
	}
	load.Routines = routines
	return load, notes, workCount
}

// --- R5: single-exercise deload -------------------------------------------

// performedLoad is one session's top load for an exercise.
type performedLoad struct {
	weight float64
	reps   int
}

// estimated1RM is the Epley estimate; bodyweight work compares reps.
func estimated1RM(load performedLoad) float64 {
	if load.weight <= 0 {
		return float64(load.reps)
	}
	return load.weight * (1 + float64(load.reps)/30)
}

// deloadSignal reports whether an exercise stalled: the last two
// performed sessions show no progression in estimated 1RM (Q-006).
// Sessions arrive most recent first. A single session, or a latest
// session that progressed, never deloads.
func deloadSignal(sessions []performedLoad) bool {
	if len(sessions) < 2 {
		return false
	}
	latest, previous := estimated1RM(sessions[0]), estimated1RM(sessions[1])
	if latest <= 0 || previous <= 0 {
		return false
	}
	return latest <= previous
}

// applyDeload halves the sets and cuts the load by 10% on the
// deloaded exercises alone (Dr. Muscle numbers, Q-006). Sets halve
// through the block repeats when the block holds only that
// exercise; in a shared block the load cut still applies and the
// set count is the load node's to honor from the progression
// signal. It records what it changed.
func applyDeload(load pipeline.LoadProgramming, deloaded map[string]bool) (pipeline.LoadProgramming, []string) {
	if len(deloaded) == 0 {
		return load, nil
	}
	var notes []string
	seen := make(map[string]bool)
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			block := &load.Routines[i].Blocks[j]
			for k := range block.Activities {
				activity := &block.Activities[k]
				if !deloaded[activity.ExerciseID] {
					continue
				}
				if activity.WeightKg > 0 {
					activity.WeightKg = math.Round(activity.WeightKg*0.9*2) / 2
				}
				if !seen[activity.ExerciseID] {
					seen[activity.ExerciseID] = true
					notes = append(notes, "deloaded "+activity.ExerciseID+" (-50% sets, -10% load)")
				}
			}
			if len(block.Activities) == 1 && deloaded[block.Activities[0].ExerciseID] && block.Repeats > 1 {
				block.Repeats = (block.Repeats + 1) / 2
			}
		}
	}
	sort.Strings(notes)
	return load, notes
}
