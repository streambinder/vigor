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

	"github.com/google/uuid"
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

// pricedSlotBudget converts a duration to priced slots at the
// pace the methodology declares in knowledge (cycle 036: the
// pace is canonical data, not a per-ID table in code; a zero
// pace is neutral). The margin is Fitbod's: 4 minutes under
// 31, 2 minutes from 31 on. Slots fill the remaining budget in
// price order; one slot is priced as core work. The count
// never drops below the sanity floor of 3 work exercises and
// never exceeds the cap of 8. A non-positive duration buys no
// budget: the caller falls back to the density band.
func pricedSlotBudget(durationMinutes int, pace float64) slotBudget {
	if durationMinutes <= 0 {
		return slotBudget{}
	}
	margin := 2
	if durationMinutes < 31 {
		margin = 4
	}
	budget := float64(durationMinutes - margin)
	if pace <= 0 {
		pace = 1.0
	}
	price := func(position int) float64 {
		base := fitbodSlotPrices[len(fitbodSlotPrices)-1]
		if position < len(fitbodSlotPrices) {
			base = fitbodSlotPrices[position]
		}
		return base * slotPriceScale * pace
	}
	var slots []float64
	spent := 0.0
	floor := pricedSlotFloor(durationMinutes)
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

// pricedSlotFloor is the minimum work-exercise count the priced
// budget ever buys: Fitbod starts every workout from 2 non-core
// plus 2 core slots, so the floor is 4 from 15 minutes on and
// the sanity floor of 3 below it.
func pricedSlotFloor(durationMinutes int) int {
	if durationMinutes >= 15 {
		return 4
	}
	return slotFloor
}

// ServablePoolMinimum is the smallest distinct work pool that
// can fill the minimum session shape for a methodology and
// duration (cycle 073): the largest of the density band minimum
// the methodology declares in knowledge, the priced-slot floor,
// and one whole declared block. A relaxation serving fewer
// exercises than this minimum cannot fill the shape with
// distinct stations, so the pool-empty correction never chooses
// it while a sufficient relaxation exists, and fails loud when
// none does. A nil methodology reads the fallback density band.
func ServablePoolMinimum(methodology *model.Methodology, durationMinutes int) int {
	if methodology == nil {
		methodology = &model.Methodology{}
	}
	bandMin, _ := exerciseCountBand(methodology, durationMinutes)
	minimum := max(bandMin, pricedSlotFloor(durationMinutes))
	if blockMin := methodology.GetWork().ActivitiesPerBlock.Min; blockMin > minimum {
		minimum = blockMin
	}
	return minimum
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

// shapeSlotCount rounds a work-exercise budget down to whole
// blocks when the methodology declares a fixed block size above
// one (cycle 056): a budget of five cannot fill blocks of two,
// so selection would hand the load node an exercise count the
// declared shape cannot hold, and every repair downstream
// breaks a block instead. A budget below one whole block stands:
// the prompt cap or the duration that priced it wins, recorded
// upstream, and the gate keeps the final word.
func shapeSlotCount(slotCount int, work model.MethodologyWork) int {
	shape := work.ActivitiesPerBlock
	if shape.Min > 1 && shape.Min == shape.Max && slotCount >= shape.Min {
		return slotCount - slotCount%shape.Min
	}
	return slotCount
}

// effectiveBlockShape caps the declared block shape at the
// servable distinct work pool (cycle 071): a declared minimum
// above the pool is a shape no draft can fill without
// duplicates, so the effective range is the declared range
// intersected with the pool size, and the repeats maximum
// widens by the station-visit ratio when the pool falls below
// the declared minimum, so duration stays reachable inside
// the declared dose range. The repeats minimum never moves
// and a repeats range fixed at one never widens. An
// undeclared shape and an empty pool change nothing: an empty
// pool already fails loud as degenerate. It returns the
// effective work record and whether the pool capped the
// declared activities range.
func effectiveBlockShape(work model.MethodologyWork, pool int) (model.MethodologyWork, bool) {
	shape := work.ActivitiesPerBlock
	if pool <= 0 || shape.Max <= 0 || pool >= shape.Max {
		return work, false
	}
	work.ActivitiesPerBlock = model.CountRange{
		Min: min(shape.Min, pool),
		Max: min(shape.Max, pool),
	}
	if pool < shape.Min && work.Repeats.Max > 1 {
		work.Repeats.Max = (work.Repeats.Max*shape.Min + pool - 1) / pool
	}
	return work, true
}

// distinctPoolSize counts the distinct exercises of a pool:
// the shape caps on stations that exist, and a duplicated
// pool entry is one station, never two.
func distinctPoolSize(pool []model.Exercise) int {
	seen := make(map[string]bool, len(pool))
	for _, ex := range pool {
		seen[ex.ID] = true
	}
	return len(seen)
}

// feasibleBlockSize is the largest work block the pattern
// rules admit from a pool (cycle 074): under a contraindicated
// pattern a block holds at most one compound weighted station
// per true movement pattern, and weight zero on a loadable
// station or a duration dose on a reps-only station are
// violations of their own, so only compound loadable reps-only
// stations are constrained. Every other station is free, and
// the constrained stations contribute the largest set whose
// true patterns are pairwise disjoint. A pinned constrained
// station counts as the first of its patterns, exactly as the
// gate and the deterministic drop read it, and pinned stations
// never duplicate each other. Without the constraint the
// feasible size is the distinct pool size, and cycle 071
// behavior stands. Mechanic, loadable, mode, and movement
// patterns are catalog data; nothing here names an exercise,
// a methodology, or a language.
func feasibleBlockSize(pool []model.Exercise, constrained bool, pinIDs map[string]bool) int {
	seen := make(map[string]bool, len(pool))
	distinct := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if !seen[ex.ID] {
			seen[ex.ID] = true
			distinct = append(distinct, ex)
		}
	}
	if !constrained {
		return len(distinct)
	}
	patternIndex := make(map[string]int, len(model.TrueMovementPatterns))
	for i, pattern := range model.TrueMovementPatterns {
		patternIndex[pattern] = i
	}
	free := 0
	pinned := 0
	pinMask := 0
	var masks []int
	for _, ex := range distinct {
		if ex.Mechanic != "compound" || !ex.Loadable || ex.Mode != "reps" {
			free++
			continue
		}
		mask := 0
		for _, pattern := range truePatternsOfExercise(ex) {
			mask |= 1 << patternIndex[pattern]
		}
		if mask == 0 {
			free++
			continue
		}
		if pinIDs[ex.ID] {
			pinned++
			pinMask |= mask
			continue
		}
		masks = append(masks, mask)
	}
	// the largest pattern-disjoint set of non-pin constrained
	// stations avoiding the pinned patterns, by mask DP over
	// the nine true patterns.
	best := map[int]int{0: 0}
	for _, mask := range masks {
		if mask&pinMask != 0 {
			continue
		}
		next := make(map[int]int, len(best))
		for used, count := range best {
			if count > next[used] {
				next[used] = count
			}
			if used&mask == 0 && count+1 > next[used|mask] {
				next[used|mask] = count + 1
			}
		}
		best = next
	}
	largest := 0
	for _, count := range best {
		if count > largest {
			largest = count
		}
	}
	return free + pinned + largest
}

// blockShapeSelectionNote renders the methodology record for the
// selection node (cycle 056): the knowledge description that
// states how block partners relate, and the block shape the
// selected count must fill, effective over the servable pool
// the caller counted (cycle 071) and the largest block the
// pattern rules admit from it (cycle 074). Selection chooses
// the exercises the load node later groups; without the record
// it picks a composition no grouping can save, and a load-only
// retry reuses that composition unchanged. When the cap binds
// the note states the effective shape, which cap bound it, and
// that no larger block exists to search for, with repeats as
// the volume lever. An explicit program is literal and a
// methodology with no declared shape checks nothing here.
func blockShapeSelectionNote(methodology *model.Methodology, explicitProgram bool, pool, feasible int) string {
	if explicitProgram || methodology == nil {
		return ""
	}
	declared := methodology.GetWork()
	if declared.ActivitiesPerBlock.Max <= 0 {
		return ""
	}
	capValue := pool
	if feasible > 0 && feasible < capValue {
		capValue = feasible
	}
	work, capped := effectiveBlockShape(declared, capValue)
	shape := work.ActivitiesPerBlock
	var b strings.Builder
	fmt.Fprintf(&b, "\nMethodology rules (knowledge record): %s\n", methodology.Description)
	if capped {
		fmt.Fprintf(&b, "Effective block shape: every work block holds %d-%d activities",
			shape.Min, shape.Max)
		if work.Repeats.Max > 0 {
			fmt.Fprintf(&b, " and repeats %d-%d times", work.Repeats.Min, work.Repeats.Max)
		}
		if feasible > 0 && feasible < pool {
			fmt.Fprintf(&b, ". The servable work pool holds %d distinct exercises, "+
				"but under the contraindicated pattern in force a work block can "+
				"hold at most %d stations without two compound weighted exercises "+
				"sharing a movement pattern, below the declared %d-%d, so no "+
				"larger block exists to search for: fill whole blocks inside the "+
				"feasible shape and use repeats as the volume lever.",
				pool, feasible,
				declared.ActivitiesPerBlock.Min, declared.ActivitiesPerBlock.Max)
		} else {
			fmt.Fprintf(&b, ". The servable work pool holds only %d distinct exercises, "+
				"below the declared maximum of %d activities per block (declared %d-%d), "+
				"so no further stations exist to search for: fill whole blocks from "+
				"the pool and use repeats as the volume lever.",
				pool, declared.ActivitiesPerBlock.Max,
				declared.ActivitiesPerBlock.Min, declared.ActivitiesPerBlock.Max)
		}
	} else {
		fmt.Fprintf(&b, "Declared block shape: every work block holds %d-%d activities",
			shape.Min, shape.Max)
		if work.Repeats.Max > 0 {
			fmt.Fprintf(&b, " and repeats %d-%d times", work.Repeats.Min, work.Repeats.Max)
		}
		b.WriteString(".")
	}
	b.WriteString(" Select work exercises that fill whole blocks inside " +
		"this shape, with block partners that satisfy the methodology " +
		"rules above. A pinned opener sits outside the " +
		"work-exercise count in its own block: it is additional to " +
		"the count, never one of the counted work exercises.\n")
	return b.String()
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

// reservationSoftFloor is the any-position coverage floor an
// extra emphasis swap may not drop below: the soft threshold,
// discounted by the still-sore rested groups, which count as
// rested toward it instead of penalizing it (cycle 025, R3).
func reservationSoftFloor(durationMinutes int, targeted bool, restMuscles map[string]bool) int {
	floor := softThresholdGroups(durationMinutes, targeted)
	for range restMuscles {
		if floor > 0 {
			floor--
		}
	}
	return floor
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
	targeting   pipeline.MuscleTargeting
	userMuscles []string
	// requestedMuscles and inferredMuscles split userMuscles by
	// provenance (cycle 060), so a primary books under its true
	// tier. A caller without the split leaves both empty and
	// userMuscles read as requested, as before.
	requestedMuscles []string
	inferredMuscles  []string
	durationMinutes  int
	targeted         bool
	slotCount        int
	weeklySeries     map[string]float64 // fractional series, last 7 days
	// restMuscles are the still-sore muscles resting by rule
	// (cycle 025): never booked, exempt from coverage, and
	// counted as rested by the soft threshold. emphasis carries
	// the challenge-0 muscles and their strength (1 single, 2
	// twice running).
	restMuscles map[string]bool
	emphasis    map[string]int
	// subset scopes every tier inside an exclusive prompt
	// subset (cycle 052): nothing books outside it and the
	// soft threshold counts subset groups only. Nil books
	// globally, as before.
	subset map[string]bool
}

// weeklyMAVCap is the weekly fractional-series cap per group
// (Q-005/Q-009): the reservation does not book coverage slots for a
// group already at its cap. Jev primaries and user muscles are not
// coverage: emphasis outranks the cap.
const weeklyMAVCap = 20.0

// planReservation books the slots in fill order (Q-002): Jev
// primaries first, then user muscles, challenge emphasis (cycle
// 025: twice-running zeroes in the primary tier, a single zero
// with raised priority), coverage to the soft
// threshold, and pattern slots last (at least 3 true patterns at
// 20 minutes or less). Resting muscles are never booked; a
// still-sore rested muscle counts as rested toward the soft
// threshold instead of penalizing it. Emphasis honors the weekly
// MAV cap and counts toward the threshold like any booked group,
// so it reallocates inside the budget and never breaks either
// bound. An emphasized muscle another tier already booked (a Jev
// primary above all) books an extra slot on top of the first: the
// emphasis must reallocate measurably even when the muscle is
// already primary, and a deduplicated booking was a measured
// no-op (cycle 025 validation). The extra slot adds no group to
// the threshold count; applyReservation fills it with a second
// distinct primary exercise, displacing lower-priority coverage
// at a full budget. The plan is the booking; applyReservation
// fills it.
func planReservation(in reservationInput) []pipeline.ReservationRecord {
	avoid := make(map[string]bool, len(in.targeting.AvoidMuscles)+len(in.restMuscles))
	for _, muscle := range in.targeting.AvoidMuscles {
		avoid[muscle] = true
	}
	// a still-sore rested muscle is unbookable by rule, even if a
	// caller hands the reservation a targeting result that does
	// not list it as avoid yet
	for muscle := range in.restMuscles {
		avoid[muscle] = true
	}
	booked := make(map[string]bool)
	var plan []pipeline.ReservationRecord
	book := func(muscle, reason string) {
		if muscle == "" || avoid[muscle] || booked[muscle] {
			return
		}
		if in.subset != nil && !in.subset[muscle] {
			return
		}
		booked[muscle] = true
		plan = append(plan, pipeline.ReservationRecord{Muscle: muscle, Reason: reason})
	}

	// Primaries first, highest score first, each under its true
	// tier (cycle 060): a requested muscle, a derived muscle, or
	// a decision-model primary. The booking order is unchanged.
	requested := make(map[string]bool, len(in.requestedMuscles))
	for _, muscle := range in.requestedMuscles {
		requested[muscle] = true
	}
	inferred := make(map[string]bool, len(in.inferredMuscles))
	for _, muscle := range in.inferredMuscles {
		inferred[muscle] = true
	}
	if len(requested) == 0 && len(inferred) == 0 {
		for _, muscle := range in.userMuscles {
			requested[muscle] = true
		}
	}
	primaries := append([]string{}, in.targeting.PrimaryMuscles...)
	sort.SliceStable(primaries, func(i, j int) bool {
		return in.targeting.Scores[primaries[i]] > in.targeting.Scores[primaries[j]]
	})
	for _, muscle := range primaries {
		reason := "jev-primary"
		switch {
		case requested[muscle]:
			reason = "user-muscle"
		case inferred[muscle]:
			reason = "derived-muscle"
		}
		book(muscle, reason)
	}
	for _, muscle := range in.userMuscles {
		reason := "user-muscle"
		if inferred[muscle] {
			reason = "derived-muscle"
		}
		book(muscle, reason)
	}
	// challenge emphasis (cycle 025, Q-007): a muscle barely
	// challenged twice running is guaranteed a primary-tier slot;
	// a single fresh zero books ahead of coverage.
	// A muscle an earlier tier already booked books an extra slot
	// instead of deduplicating into silence. The MAV cap gates
	// both forms: emphasis never books a group already at its
	// weekly cap, and a rested or avoided muscle books nothing.
	for _, strength := range []int{2, 1} {
		reason := "challenge-emphasis"
		if strength == 2 {
			reason = "challenge-primary"
		}
		for _, muscle := range sevenGroups {
			if in.emphasis[muscle] != strength || avoid[muscle] ||
				in.weeklySeries[muscle] >= weeklyMAVCap ||
				(in.subset != nil && !in.subset[muscle]) {
				continue
			}
			if booked[muscle] {
				plan = append(plan, pipeline.ReservationRecord{
					Muscle: muscle, Reason: reason, Extra: true,
				})
				continue
			}
			book(muscle, reason)
		}
	}
	// coverage to the soft threshold: surviving groups by Jev score,
	// honoring the weekly MAV cap. The threshold counts groups the
	// session trains in any position; the booking is conservative
	// and books a primary slot per group until the threshold count
	// of booked groups is reached — compounds cover more in
	// practice, never less.
	threshold := softThresholdGroups(in.durationMinutes, in.targeted)
	// an exclusive subset scopes the threshold inside it
	// (cycle 052): targeted switches the global threshold
	// off, the subset threshold counts subset groups only.
	if in.subset != nil {
		threshold = softThresholdGroups(in.durationMinutes, false)
		if threshold > len(in.subset) {
			threshold = len(in.subset)
		}
	}
	// a still-sore rested group counts as rested toward the
	// threshold (cycle 025, R3): the booking target drops by the
	// rested count instead of forcing coverage onto other groups
	// to compensate for a deliberate rest.
	for muscle := range in.restMuscles {
		if threshold > 0 && !booked[muscle] {
			threshold--
		}
	}
	if threshold > 0 {
		var rest []string
		for _, muscle := range sevenGroups {
			if !booked[muscle] && !avoid[muscle] && in.weeklySeries[muscle] < weeklyMAVCap &&
				(in.subset == nil || in.subset[muscle]) {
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

// sevenGroups is the canonical muscle vocabulary, owned by the
// model so validation and generation read the same list.
var sevenGroups = model.MuscleGroups

// candidateFilter is the shared guard every deterministic pick
// passes: not selected, not recent, not on the avoid-list, not
// contraindicated — the same filters that guard the selection.
type candidateFilter struct {
	selected map[string]bool
	recent   map[string]bool
	avoid    map[string]bool
	patterns []string
	// restMuscles are the still-sore rested groups (cycle 025): a
	// deterministic pick never trains one as primary, even as the
	// second primary of a compound booked for another group.
	restMuscles map[string]bool
	// deprioritized are the unchosen alternative readings of an
	// explicit element: the element asked for one reading, so a
	// deterministic pick takes one only when no other candidate
	// can serve (allowDeprioritized, the second pass of every
	// pick), never as ordinary free work.
	deprioritized      map[string]bool
	allowDeprioritized bool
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
	// a favorite is exempt from the recency exclusion (cycle
	// 084), as it already is at retrieval: avoid, contraindicated
	// patterns, and rested primaries still win.
	return !f.selected[ex.ID] && (!f.recent[ex.ID] || ex.Favorite) && !f.avoid[ex.ID] &&
		!matchesContraindicatedPattern(ex, f.patterns) &&
		!trainsRestedPrimary(ex, f.restMuscles) &&
		(f.allowDeprioritized || !f.deprioritized[ex.ID])
}

// withDeprioritized is the second-pass filter that admits the
// deprioritized candidates as a last resort.
func (f candidateFilter) withDeprioritized() candidateFilter {
	f.allowDeprioritized = true
	return f
}

// pickPrimary returns the first pool candidate training muscle as
// primary that passes the filter, preferring compound mechanic:
// short sessions cover more per slot with multi-joint work. A
// favorite wins the tie inside its mechanic class (cycle 084):
// soft bias only, never a quota and never over coverage of
// another muscle, because the pick already serves this muscle.
func pickPrimary(candidates []model.Exercise, muscle string, f candidateFilter) (model.Exercise, bool) {
	if ex, ok := pickPrimaryPass(candidates, muscle, f); ok {
		return ex, true
	}
	return pickPrimaryPass(candidates, muscle, f.withDeprioritized())
}

func pickPrimaryPass(candidates []model.Exercise, muscle string, f candidateFilter) (model.Exercise, bool) {
	var compound, favorite, fallback model.Exercise
	compoundFound, favoriteFound, found := false, false, false
	for _, ex := range candidates {
		if !hasPrimaryMuscle(ex, muscle) || !f.ok(ex) {
			continue
		}
		if ex.Mechanic == "compound" && ex.Favorite {
			return ex, true
		}
		if ex.Mechanic == "compound" && !compoundFound {
			compound, compoundFound = ex, true
		}
		if ex.Favorite && !favoriteFound {
			favorite, favoriteFound = ex, true
		}
		if !found {
			fallback, found = ex, true
		}
	}
	if compoundFound {
		return compound, true
	}
	if favoriteFound {
		return favorite, true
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
// An extra challenge-emphasis slot (cycle 025) is stricter: the
// coverage the muscle's first slot already had never fills it.
// Only a second distinct primary exercise fills it, appended
// while the budget has room or swapped in for the lowest-priority
// coverage at the cap, never below the soft coverage floor
// softThreshold (any-position groups, rested groups already
// discounted by the caller). A single fresh zero displaces
// duplicate, unbooked or coverage work; two zeroes
// running may also displace a Jev primary's sole exercise, the
// stronger guarantee. A user muscle's sole exercise and the
// emphasized muscle's own primary work are never displaced.
//
// It returns the updated selection, the filled records, and the
// injected muscle -> exercise map for load-time enforcement.
func applyReservation(
	selection pipeline.ExerciseSelection,
	plan []pipeline.ReservationRecord,
	candidates []model.Exercise,
	recent, avoid, patterns []string,
	slotCount int,
	softThreshold int,
	restMuscles map[string]bool,
	deprioritized map[string]bool,
) (pipeline.ExerciseSelection, []pipeline.ReservationRecord, map[string]string) {
	injected := make(map[string]string)
	if len(plan) == 0 || len(candidates) == 0 {
		return selection, plan, injected
	}
	byID := make(map[string]model.Exercise, len(candidates))
	for _, ex := range candidates {
		byID[ex.ID] = ex
	}
	// bookedMuscles marks priority slots (Jev primaries, user
	// muscles and challenge emphasis): their primary coverage
	// outranks coverage booked for the soft threshold when the
	// slot budget binds.
	bookedMuscles := make(map[string]bool)
	for _, slot := range plan {
		if slot.Muscle != "" {
			priority := slot.Reason == "jev-primary" || slot.Reason == "user-muscle" ||
				slot.Reason == "derived-muscle" ||
				slot.Reason == "challenge-primary" || slot.Reason == "challenge-emphasis"
			bookedMuscles[slot.Muscle] = bookedMuscles[slot.Muscle] || priority
		}
	}

	records := make([]pipeline.ReservationRecord, len(plan))
	copy(records, plan)
	// extra emphasis slots fill last, whatever their booking
	// position: emphasis is the last tier inside the remaining
	// budget (R5), and a coverage or pattern slot filling after
	// it could swap the extra exercise back out and undo the
	// reallocation it just made.
	order := make([]int, 0, len(records))
	for i := range records {
		if !records[i].Extra {
			order = append(order, i)
		}
	}
	for i := range records {
		if records[i].Extra {
			order = append(order, i)
		}
	}
	for _, i := range order {
		slot := &records[i]
		primary, anyPos, coveredPatterns, workCount := selectionCoverage(selection, byID)
		filter := newCandidateFilter(selection, recent, avoid, patterns)
		filter.restMuscles = restMuscles
		filter.deprioritized = deprioritized

		var candidate model.Exercise
		var ok bool
		switch {
		case slot.Extra && primaryExerciseCount(selection, byID, slot.Muscle) >= 2:
			slot.Filled = true
			slot.Note = "extra slot covered by the selection"
			continue
		case slot.Extra:
			candidate, ok = pickEmphasisCandidate(candidates, slot.Muscle, filter)
			if !ok {
				slot.Note = "no safe primary candidate in the pool"
				log.Debug().Str("muscle", slot.Muscle).Msg("extra emphasis slot has no safe candidate")
				continue
			}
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
			var idx int
			if slot.Extra {
				idx = emphasisSwapIndex(selection, byID, plan, candidate, *slot, softThreshold)
			} else {
				// a Jev primary (or a user muscle) outranks any-position
				// coverage of an unbooked group: the swap may lose the
				// latter, never a booked muscle's primary coverage.
				relax := slot.Reason == "jev-primary" || slot.Reason == "user-muscle" ||
					slot.Reason == "derived-muscle"
				idx = reservationSwapIndex(selection, byID, bookedMuscles, anyPos, candidate, relax)
			}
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

// primaryExerciseCount counts the distinct selected work
// exercises training muscle as primary.
func primaryExerciseCount(selection pipeline.ExerciseSelection, byID map[string]model.Exercise, muscle string) int {
	seen := make(map[string]bool)
	count := 0
	for _, sel := range selection.Exercises {
		if sel.Phase != "work" || seen[sel.ExerciseID] {
			continue
		}
		seen[sel.ExerciseID] = true
		if ex, ok := byID[sel.ExerciseID]; ok && hasPrimaryMuscle(ex, muscle) {
			count++
		}
	}
	return count
}

// pickEmphasisCandidate picks the second primary exercise of an
// extra emphasis slot: compound work first, and among compounds
// the exercise whose first-listed muscle is the emphasized one —
// the fractional-series convention counts that position at full
// weight, so the reallocation is the largest the pool offers.
func pickEmphasisCandidate(candidates []model.Exercise, muscle string, f candidateFilter) (model.Exercise, bool) {
	if ex, ok := pickEmphasisCandidatePass(candidates, muscle, f); ok {
		return ex, true
	}
	return pickEmphasisCandidatePass(candidates, muscle, f.withDeprioritized())
}

func pickEmphasisCandidatePass(candidates []model.Exercise, muscle string, f candidateFilter) (model.Exercise, bool) {
	// ranking tiers, favorite winning inside each tier (cycle
	// 084): compound led by the muscle, compound, favorite,
	// first candidate. The first-led compound favorite returns
	// at once; the rest rank after the scan.
	var led, compoundFavorite, compound, favorite, fallback model.Exercise
	ledFound, compoundFavoriteFound, compoundFound, favoriteFound, found := false, false, false, false, false
	for _, ex := range candidates {
		if !hasPrimaryMuscle(ex, muscle) || !f.ok(ex) {
			continue
		}
		if ex.Mechanic == "compound" && len(ex.Muscles) > 0 && ex.Muscles[0] == muscle {
			if ex.Favorite {
				return ex, true
			}
			if !ledFound {
				led, ledFound = ex, true
			}
		}
		if ex.Mechanic == "compound" && ex.Favorite && !compoundFavoriteFound {
			compoundFavorite, compoundFavoriteFound = ex, true
		}
		if ex.Mechanic == "compound" && !compoundFound {
			compound, compoundFound = ex, true
		}
		if ex.Favorite && !favoriteFound {
			favorite, favoriteFound = ex, true
		}
		if !found {
			fallback, found = ex, true
		}
	}
	if ledFound {
		return led, true
	}
	if compoundFavoriteFound {
		return compoundFavorite, true
	}
	if compoundFound {
		return compound, true
	}
	if favoriteFound {
		return favorite, true
	}
	return fallback, found
}

// emphasisSwapIndex returns the selected work exercise an extra
// emphasis slot displaces at a full budget, or -1 when nothing
// may move. Victims rank by what the swap loses: duplicate
// primary coverage first, then an unbooked group, then the
// lowest-priority coverage booking; two zeroes
// running may also displace a Jev primary's sole exercise. A
// user muscle's sole exercise, another emphasis booking's sole
// exercise and the emphasized muscle's own primary work never
// move, and the swap never drops any-position coverage below
// the soft floor.
func emphasisSwapIndex(
	selection pipeline.ExerciseSelection,
	byID map[string]model.Exercise,
	plan []pipeline.ReservationRecord,
	candidate model.Exercise,
	slot pipeline.ReservationRecord,
	softThreshold int,
) int {
	// the booking that owns each muscle: the strongest tier that
	// booked it, extra slots aside, and its plan position (a
	// later booking is lower priority within its tier).
	bookingReason := make(map[string]string)
	bookingIndex := make(map[string]int)
	tierOf := func(reason string) int {
		switch reason {
		case "user-muscle":
			return 0
		case "jev-primary", "derived-muscle":
			return 1
		case "challenge-primary", "challenge-emphasis":
			return 2
		default: // coverage
			return 3
		}
	}
	for i, booked := range plan {
		if booked.Muscle == "" || booked.Extra {
			continue
		}
		if current, ok := bookingReason[booked.Muscle]; !ok || tierOf(booked.Reason) < tierOf(current) {
			bookingReason[booked.Muscle] = booked.Reason
			bookingIndex[booked.Muscle] = i
		}
	}

	best, bestTier, bestPriority := -1, 0, 0
	for i, sel := range selection.Exercises {
		if sel.Phase != "work" {
			continue
		}
		ex, ok := byID[sel.ExerciseID]
		if !ok || hasPrimaryMuscle(ex, slot.Muscle) {
			continue
		}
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
		if softThreshold > 0 && len(anyAfter) < softThreshold {
			continue
		}
		// victim tier by the primary coverage the swap loses.
		tier := 0
		priority := 0
		eligible := true
		for _, muscle := range primaryMusclesOf(ex) {
			if index, booked := bookingIndex[muscle]; booked && index > priority {
				priority = index
			}
			if primaryAfter[muscle] {
				continue
			}
			switch bookingReason[muscle] {
			case "":
				tier = max(tier, 1)
				priority = len(plan)
			case "coverage":
				tier = max(tier, 2)
			case "jev-primary", "derived-muscle":
				if slot.Reason != "challenge-primary" {
					eligible = false
				}
				tier = max(tier, 3)
			default: // user-muscle and emphasis bookings never move
				eligible = false
			}
		}
		if !eligible {
			continue
		}
		if best < 0 || tier < bestTier || (tier == bestTier && priority > bestPriority) {
			best, bestTier, bestPriority = i, tier, priority
		}
	}
	return best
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
	if ex, pattern, ok := pickPatternPass(candidates, covered, f); ok {
		return ex, pattern, true
	}
	return pickPatternPass(candidates, covered, f.withDeprioritized())
}

func pickPatternPass(candidates []model.Exercise, covered map[string]bool, f candidateFilter) (model.Exercise, string, bool) {
	var compound, favorite, fallback model.Exercise
	var compoundPattern, favoritePattern, fallbackPattern string
	compoundFound, favoriteFound, found := false, false, false
	for _, ex := range candidates {
		if !f.ok(ex) {
			continue
		}
		for _, pattern := range truePatternsOf(ex) {
			if covered[pattern] {
				continue
			}
			if ex.Mechanic == "compound" && ex.Favorite {
				return ex, pattern, true
			}
			if ex.Mechanic == "compound" && !compoundFound {
				compound, compoundPattern, compoundFound = ex, pattern, true
			}
			if ex.Favorite && !favoriteFound {
				favorite, favoritePattern, favoriteFound = ex, pattern, true
			}
			if !found {
				fallback, fallbackPattern, found = ex, pattern, true
			}
		}
	}
	if compoundFound {
		return compound, compoundPattern, true
	}
	if favoriteFound {
		return favorite, favoritePattern, true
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
// series per group from the recent trainings. It shares the
// load-state counting core (cycle 031): catalog resolution by
// ID, completion time, skipped actuals excluded, 1.0 primary
// and 0.5 secondary. The catalog falls back to the generation
// pool when the service resolved none.
func weeklyFractionalSeries(
	trainings []model.Training,
	catalog []model.Exercise,
	feedback map[uuid.UUID]model.TrainingFeedback,
	now time.Time,
) map[string]float64 {
	byID := make(map[string]model.Exercise, len(catalog))
	for _, ex := range catalog {
		byID[ex.ID] = ex
	}
	series := make(map[string]float64, len(sevenGroups))
	cutoff := now.AddDate(0, 0, -7)
	for _, training := range trainings {
		if trainingTime(training).Before(cutoff) {
			continue
		}
		for muscle, sets := range model.FractionalSetsOf(training, feedback[training.ID], byID) {
			series[muscle] += sets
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
	restMuscles map[string]bool,
	deprioritized map[string]bool,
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
		filter.restMuscles = restMuscles
		filter.deprioritized = deprioritized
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
	if ex, pattern, ok := pickSubstitutePass(candidates, gone, muscle, f); ok {
		return ex, pattern, true
	}
	return pickSubstitutePass(candidates, gone, muscle, f.withDeprioritized())
}

func pickSubstitutePass(candidates []model.Exercise, gone model.Exercise, muscle string, f candidateFilter) (model.Exercise, string, bool) {
	// exact matching reads every label, buckets included: an
	// isolation fly substitutes with isolation work before a
	// compound press. Family matching reads true patterns only.
	gonePatterns := []string(gone.MovementPattern)
	for _, tier := range []int{0, 1, 2} {
		var compound, favorite, fallback model.Exercise
		var compoundPattern, favoritePattern, fallbackPattern string
		compoundFound, favoriteFound, found := false, false, false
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
			if ex.Mechanic == "compound" && ex.Favorite {
				return ex, pattern, true
			}
			if ex.Mechanic == "compound" && !compoundFound {
				compound, compoundPattern, compoundFound = ex, pattern, true
			}
			if ex.Favorite && !favoriteFound {
				favorite, favoritePattern, favoriteFound = ex, pattern, true
			}
			if !found {
				fallback, fallbackPattern, found = ex, pattern, true
			}
		}
		if compoundFound {
			return compound, compoundPattern, true
		}
		if favoriteFound {
			return favorite, favoritePattern, true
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

// cleanupLoad removes invented, phase-migrated, and duplicated
// activities from the load and drops blocks and routines left
// empty. Invented means outside every pool. Phase migration is
// the mobility leak: a mobility exercise the selection did not
// place in work can never serve inside a work block, however
// the load node re-emits it, while mobility work the selection
// did place (mobility methodology, explicit program) stands.
// An activity with no dose (no reps and no duration) is
// unusable and goes too. It records every removal and returns
// the usable work count: zero usable work exercises is a loud
// failure, never a degraded session returned in silence.
func cleanupLoad(load pipeline.LoadProgramming, selection pipeline.ExerciseSelection, pools ...[]model.Exercise) (pipeline.LoadProgramming, []string, int) {
	known := make(map[string]bool)
	mobility := make(map[string]bool)
	for _, pool := range pools {
		for _, ex := range pool {
			known[ex.ID] = true
			if ex.IsMobility {
				mobility[ex.ID] = true
			}
		}
	}
	selectedWork := make(map[string]bool)
	for _, selected := range selection.Exercises {
		if selected.Phase == "work" {
			selectedWork[selected.ExerciseID] = true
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
				case routine.Type == "work" && mobility[activity.ExerciseID] && !selectedWork[activity.ExerciseID]:
					notes = append(notes, "removed phase-migrated activity "+activity.ExerciseID)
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
	// Notes record only what actually changed (cycle 031
	// bubble-up): a shared block keeps its repeats, bodyweight
	// work has no load to cut, and an unchanged exercise earns
	// no line.
	changed := make(map[string][]string)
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
					scaled := math.Round(activity.WeightKg*0.9*2) / 2
					if scaled < activity.WeightKg {
						activity.WeightKg = scaled
						changed[activity.ExerciseID] = appendUnique(changed[activity.ExerciseID], "-10% load")
					}
				}
			}
			if len(block.Activities) == 1 && deloaded[block.Activities[0].ExerciseID] && block.Repeats > 1 {
				block.Repeats = (block.Repeats + 1) / 2
				id := block.Activities[0].ExerciseID
				changed[id] = appendUnique(changed[id], "-50% sets")
			}
		}
	}
	var notes []string
	for id, parts := range changed {
		sort.Strings(parts)
		notes = append(notes, "deloaded "+id+" ("+strings.Join(parts, ", ")+")")
	}
	sort.Strings(notes)
	return load, notes
}

// bookedSurvivalExercises resolves every filled reservation
// slot to the exercise that must survive the load node (cycle
// 039): a deterministically injected fill carries its exercise
// ID, a slot the selection already covered carries none and
// resolves through the covering selected primary exercise.
// Compensation substitutes join last, as before. Without the
// selection lookup, booked coverage the load dropped stayed
// dropped and the session collapsed onto whatever survived.
func bookedSurvivalExercises(
	reservations []pipeline.ReservationRecord,
	selection pipeline.ExerciseSelection,
	compensation map[string]string,
	workByID map[string]model.Exercise,
) map[string]string {
	booked := make(map[string]string)
	for _, record := range reservations {
		if record.Filled && record.Muscle != "" && record.ExerciseID != "" {
			booked[record.Muscle] = record.ExerciseID
		}
	}
	for muscle, exerciseID := range compensation {
		booked[muscle] = exerciseID
	}
	for _, record := range reservations {
		if !record.Filled || record.ExerciseID != "" || record.Muscle == "" {
			continue
		}
		if _, already := booked[record.Muscle]; already {
			continue
		}
		for _, sel := range selection.Exercises {
			if sel.Phase != "work" {
				continue
			}
			if ex, ok := workByID[sel.ExerciseID]; ok && hasPrimaryMuscle(ex, record.Muscle) {
				booked[record.Muscle] = sel.ExerciseID
				break
			}
		}
	}
	return booked
}
