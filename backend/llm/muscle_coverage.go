package llm

import (
	"sort"

	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// jevPrimaryThreshold is the Jev emphasis score at or above which a muscle
// is a primary of the session: the same threshold runMuscleTargetingNode
// applies and the integration trajectories assert on (M1).
const jevPrimaryThreshold = 1.5

// ensureJevPrimaryCoverage deterministically guarantees that every Jev
// primary muscle (score >= 1.5) leaves the selection with a primary work
// exercise. The selection LLM judges exercises by name and rationale —
// "primary vertical pulling for back" for an exercise the catalog files
// under arms — so a primary can end up trained only secondarily: 8 M1
// failures in 70 scenario-runs before this fix, always one muscle, back
// in 7 cases (real catalog), legs in 1. A muscle trained only secondarily
// is trained for coverage, but it records no proficiency (proficiency
// reads primary work alone), so the targeting emphasis is not honored.
//
// For each missing primary, in score order (highest first, muscle name
// breaking ties): when the work selection is below the density-band cap,
// append the first pool candidate with that primary muscle that is not
// already selected, not recently used, not on the avoid-list and not
// contraindicated — the same filters that guard the selection itself.
// At the cap, swap instead of appending: the cap exists to keep the
// load's single work block inside the duration budget, so growing past
// it would trade the M1 fix for the duration overshoot the cap closed.
// The swap replaces the first selected work exercise whose removal loses
// no any-position coverage (every muscle it lists stays covered by the
// remaining selection or by the replacement) and no Jev-primary coverage
// (its primary muscle, when itself a Jev primary, stays primary-covered
// by another selected exercise). A non-Jev primary muscle may drop to
// secondary coverage in the swap: the Jev primary outranks it by the
// targeting node's own scores, and it stays trained. The selection's own
// exclusion list is an LLM opinion and cannot veto the compensation.
// Explicit programs are left
// untouched: they must transcribe their source schema faithfully. When
// no candidate passes the filters, or no exercise can be swapped, the
// muscle stays unserved.
//
// protectedIDs are never swapped out: a filled extra emphasis
// slot's primary exercises (cycle 025) survive the repair, or
// the repair would undo the reallocation it just made.
//
// It returns the updated selection plus the injected muscle -> exercise
// ID map. The map is for the selection node only: it must not reach
// the copy node as forced work, and it needs no load-time
// enforcement — the selection-to-load drop stays its own metric.
func ensureJevPrimaryCoverage(
	selection pipeline.ExerciseSelection,
	scores map[string]float64,
	candidates []model.Exercise,
	recentExerciseIDs []string,
	explicitProgram bool,
	contraindicatedPatterns []string,
	avoidExercises []string,
	maxWorkExercises int,
	protectedIDs map[string]bool,
	deprioritized map[string]bool,
	restMuscles map[string]bool,
) (pipeline.ExerciseSelection, map[string]string) {
	injected := make(map[string]string)
	if explicitProgram || len(scores) == 0 || len(candidates) == 0 {
		return selection, injected
	}

	var primaries []string
	for muscle, score := range scores {
		if score >= jevPrimaryThreshold {
			primaries = append(primaries, muscle)
		}
	}
	if len(primaries) == 0 {
		return selection, injected
	}
	sort.Slice(primaries, func(i, j int) bool {
		if scores[primaries[i]] != scores[primaries[j]] {
			return scores[primaries[i]] > scores[primaries[j]]
		}
		return primaries[i] < primaries[j]
	})
	primarySet := make(map[string]bool, len(primaries))
	for _, muscle := range primaries {
		primarySet[muscle] = true
	}

	byID := make(map[string]model.Exercise, len(candidates))
	for _, ex := range candidates {
		byID[ex.ID] = ex
	}
	excluded := make(map[string]bool, len(avoidExercises))
	for _, id := range avoidExercises {
		excluded[id] = true
	}
	recent := make(map[string]bool, len(recentExerciseIDs))
	for _, id := range recentExerciseIDs {
		recent[id] = true
	}

	// coverage state, recomputed from the selection after every swap:
	// selections are tiny, and a recompute cannot drift from the
	// swap's own bookkeeping.
	var selected map[string]bool
	var primaryCovered, coveredAny map[string]bool
	var workCount int
	recompute := func() {
		selected = make(map[string]bool)
		primaryCovered = make(map[string]bool)
		coveredAny = make(map[string]bool)
		workCount = 0
		for _, s := range selection.Exercises {
			selected[s.ExerciseID] = true
			if s.Phase != "work" {
				continue
			}
			workCount++
			if ex, ok := byID[s.ExerciseID]; ok {
				for _, muscle := range anyMusclesOf(ex) {
					coveredAny[muscle] = true
				}
				for _, muscle := range primaryMusclesOf(ex) {
					primaryCovered[muscle] = true
				}
			}
		}
	}
	recompute()

	pick := func(muscle string) (model.Exercise, bool) {
		// an unchosen alternative reading serves only when no
		// other candidate can: second pass, last resort. Inside
		// each pass a favorite wins the tie for this muscle
		// (cycle 084) and is exempt from recency; excluded,
		// contraindicated, and rested still win.
		for _, allowDeprioritized := range []bool{false, true} {
			for _, favoriteOnly := range []bool{true, false} {
				for _, ex := range candidates {
					if !hasPrimaryMuscle(ex, muscle) {
						continue
					}
					if favoriteOnly && !ex.Favorite {
						continue
					}
					if selected[ex.ID] || excluded[ex.ID] || (recent[ex.ID] && !ex.Favorite) {
						continue
					}
					if !allowDeprioritized && deprioritized[ex.ID] {
						continue
					}
					if matchesContraindicatedPattern(ex, contraindicatedPatterns) {
						continue
					}
					if trainsRestedPrimary(ex, restMuscles) {
						continue
					}
					return ex, true
				}
			}
		}
		return model.Exercise{}, false
	}

	for _, muscle := range primaries {
		if primaryCovered[muscle] {
			continue
		}
		replacement, ok := pick(muscle)
		if !ok {
			log.Debug().Str("muscle", muscle).Msg("jev primary has no safe primary candidate")
			continue
		}
		if maxWorkExercises <= 0 || workCount < maxWorkExercises {
			selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{
				ExerciseID: replacement.ID,
				Rationale:  "deterministic primary coverage for " + muscle,
				Phase:      "work",
			})
			injected[muscle] = replacement.ID
			log.Debug().Str("muscle", muscle).Str("exercise_id", replacement.ID).Msg("injected jev primary coverage exercise")
			recompute()
			continue
		}
		idx := swappableWorkIndex(selection, byID, primarySet, replacement, protectedIDs)
		if idx < 0 {
			log.Debug().Str("muscle", muscle).Msg("jev primary cannot be served within the density band")
			continue
		}
		replaced := selection.Exercises[idx]
		selection.Exercises[idx] = pipeline.SelectedExercise{
			ExerciseID: replacement.ID,
			Rationale:  "deterministic primary coverage for " + muscle + " (replaces " + replaced.ExerciseID + ")",
			Phase:      "work",
		}
		injected[muscle] = replacement.ID
		log.Debug().Str("muscle", muscle).Str("exercise_id", replacement.ID).Str("replaces", replaced.ExerciseID).Msg("swapped in jev primary coverage exercise")
		recompute()
	}
	return selection, injected
}

// swappableWorkIndex returns the index of the first selected work exercise
// whose replacement by replacement loses no coverage the session needs:
// every muscle the exercise lists stays covered in any position by the
// remaining work selection or by the replacement, and its primary muscle,
// when itself a Jev primary, stays primary-covered by another selected
// work exercise. -1 when no exercise can be swapped.
func swappableWorkIndex(
	selection pipeline.ExerciseSelection,
	byID map[string]model.Exercise,
	jevPrimaries map[string]bool,
	replacement model.Exercise,
	protectedIDs map[string]bool,
) int {
	for i, s := range selection.Exercises {
		if s.Phase != "work" || protectedIDs[s.ExerciseID] {
			continue
		}
		ex, ok := byID[s.ExerciseID]
		if !ok || len(anyMusclesOf(ex)) == 0 {
			continue
		}
		anyCovered, primaryCovered := coverageWithout(selection, byID, replacement, i)
		losesPrimary := false
		for _, muscle := range primaryMusclesOf(ex) {
			if jevPrimaries[muscle] && !primaryCovered[muscle] {
				losesPrimary = true
			}
		}
		if losesPrimary {
			continue
		}
		kept := true
		for _, muscle := range anyMusclesOf(ex) {
			if !anyCovered[muscle] {
				kept = false
				break
			}
		}
		if !kept {
			continue
		}
		return i
	}
	return -1
}

// coverageWithout reports the work-selection coverage with the exercise at
// skip removed and replacement added: any-position coverage and primary
// coverage over the remaining work exercises plus the replacement.
func coverageWithout(
	selection pipeline.ExerciseSelection,
	byID map[string]model.Exercise,
	replacement model.Exercise,
	skip int,
) (anyCovered, primaryCovered map[string]bool) {
	anyCovered = make(map[string]bool)
	primaryCovered = make(map[string]bool)
	for j, s := range selection.Exercises {
		if j == skip || s.Phase != "work" {
			continue
		}
		if ex, ok := byID[s.ExerciseID]; ok {
			for _, muscle := range anyMusclesOf(ex) {
				anyCovered[muscle] = true
			}
			for _, muscle := range primaryMusclesOf(ex) {
				primaryCovered[muscle] = true
			}
		}
	}
	for _, muscle := range anyMusclesOf(replacement) {
		anyCovered[muscle] = true
	}
	for _, muscle := range primaryMusclesOf(replacement) {
		primaryCovered[muscle] = true
	}
	return anyCovered, primaryCovered
}

// ensureMuscleCoverage deterministically appends one pool exercise per
// gap muscle the LLM's work selection does not already cover as
// primary. It picks the first pool candidate with that primary
// muscle, skipping already-selected, recently used and
// deterministically excluded exercises: the selection's own exclusion
// list is an LLM opinion and cannot veto a coverage requirement,
// while the same contraindicated-pattern and avoid-list filters that
// guard the selection itself always apply. Only work-phase
// selections count as coverage. Explicit programs are left
// untouched: they must transcribe their source schema faithfully.
//
// It returns the updated selection plus the injected muscle -> exercise ID map,
// used downstream to enforce that the injected exercises survive program load.
func ensureMuscleCoverage(
	selection pipeline.ExerciseSelection,
	gaps map[string]int,
	candidates []model.Exercise,
	recentExerciseIDs []string,
	explicitProgram bool,
	contraindicatedPatterns []string,
	avoidExercises []string,
	deprioritized map[string]bool,
	restMuscles map[string]bool,
) (pipeline.ExerciseSelection, map[string]string) {
	injected := make(map[string]string)
	if explicitProgram || len(gaps) == 0 || len(candidates) == 0 {
		return selection, injected
	}

	byID := make(map[string]model.Exercise, len(candidates))
	for _, ex := range candidates {
		byID[ex.ID] = ex
	}

	selected := make(map[string]bool, len(selection.Exercises))
	covered := make(map[string]bool)
	for _, s := range selection.Exercises {
		selected[s.ExerciseID] = true
		// warmup/cooldown selections train nothing as primary work,
		// so they cannot close a coverage gap.
		if s.Phase != "work" {
			continue
		}
		if ex, ok := byID[s.ExerciseID]; ok {
			for _, muscle := range primaryMusclesOf(ex) {
				covered[muscle] = true
			}
		}
	}

	excluded := make(map[string]bool, len(avoidExercises))
	for _, id := range avoidExercises {
		excluded[id] = true
	}
	recent := make(map[string]bool, len(recentExerciseIDs))
	for _, id := range recentExerciseIDs {
		recent[id] = true
	}

	// lowest-priority-value uncovered muscles first; muscle id breaks
	// ties so the choice is deterministic across runs.
	var uncovered []string
	for muscle := range gaps {
		if !covered[muscle] {
			uncovered = append(uncovered, muscle)
		}
	}
	sort.Slice(uncovered, func(i, j int) bool {
		if gaps[uncovered[i]] != gaps[uncovered[j]] {
			return gaps[uncovered[i]] < gaps[uncovered[j]]
		}
		return uncovered[i] < uncovered[j]
	})

	for _, muscle := range uncovered {
		// an unchosen alternative reading serves only when no
		// other candidate can: second pass, last resort. Inside
		// each pass a favorite wins the tie for this muscle
		// (cycle 084) and is exempt from recency.
		for _, allowDeprioritized := range []bool{false, true} {
			if covered[muscle] {
				break
			}
			for _, favoriteOnly := range []bool{true, false} {
				injectedMuscle := false
				for _, ex := range candidates {
					if !hasPrimaryMuscle(ex, muscle) {
						continue
					}
					if favoriteOnly && !ex.Favorite {
						continue
					}
					if selected[ex.ID] || excluded[ex.ID] || (recent[ex.ID] && !ex.Favorite) {
						continue
					}
					if !allowDeprioritized && deprioritized[ex.ID] {
						continue
					}
					if matchesContraindicatedPattern(ex, contraindicatedPatterns) {
						continue
					}
					if trainsRestedPrimary(ex, restMuscles) {
						continue
					}
					selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{
						ExerciseID: ex.ID,
						Rationale:  "deterministic coverage for " + muscle,
						Phase:      "work",
					})
					selected[ex.ID] = true
					covered[muscle] = true
					injected[muscle] = ex.ID
					injectedMuscle = true
					log.Debug().Str("muscle", muscle).Str("exercise_id", ex.ID).Msg("injected coverage exercise")
					break
				}
				if injectedMuscle {
					break
				}
			}
		}
	}
	return selection, injected
}

// ensureTargetedMuscleCoverage extends the coverage guarantee to the
// muscles the user requested and the targeting node made primary. The
// contraindication filter that guards the selection can only remove
// exercises: when it removes every exercise for a requested primary
// muscle, the session silently collapses onto the surviving muscles
// (a push-only session for a chest-and-back request). This appends one
// substitute per such muscle from the work pool, under the same rules
// as gap coverage: first pool candidate with that primary
// muscle that is not already selected, not recently used, not on the
// avoid-list and not contraindicated. When no candidate passes, the
// muscle stays uncovered and uncoveredPrimaryMuscles reports it to the
// copy node, as before. Explicit programs are left untouched: they must
// transcribe their source schema faithfully.
//
// Coverage here counts a muscle in ANY position of a selected work
// exercise, aligned with the coverage metric the trajectories assert
// (analyzeSelection counts any position): a muscle trained secondarily
// is trained, so it needs no substitute. The injection is a safety net
// against total loss after the contraindication filter, not a
// primary-service guarantee — serving a Jev primary with a primary
// exercise (M1) stays the selection node's responsibility.
//
// The injection also respects the duration budget: maxWorkExercises is
// the selection density band's cap for this duration (<= 0: uncapped),
// and injections stop once the work selection reaches it. Before this
// cap the injection pushed 15-minute selections from 5 to 6-7 work
// exercises — above the band max of 5 — and each injected exercise
// added ~2-4 minutes to the single work block the load multiplies by
// repeats. A muscle the cap blocks stays uncovered and is reported
// downstream, as a muscle with no safe candidate is.
func ensureTargetedMuscleCoverage(
	selection pipeline.ExerciseSelection,
	targeting pipeline.MuscleTargeting,
	requestedMuscles []string,
	candidates []model.Exercise,
	recentExerciseIDs []string,
	explicitProgram bool,
	contraindicatedPatterns []string,
	avoidExercises []string,
	maxWorkExercises int,
	deprioritized map[string]bool,
	restMuscles map[string]bool,
) (pipeline.ExerciseSelection, map[string]string) {
	injected := make(map[string]string)
	if explicitProgram || len(requestedMuscles) == 0 || len(candidates) == 0 {
		return selection, injected
	}

	byID := make(map[string]model.Exercise, len(candidates))
	for _, ex := range candidates {
		byID[ex.ID] = ex
	}

	// any-position coverage over the work selection: the muscle is
	// trained unless no selected work exercise lists it at all.
	coveredAny := make(map[string]bool)
	workCount := 0
	for _, s := range selection.Exercises {
		if s.Phase != "work" {
			continue
		}
		workCount++
		if ex, ok := byID[s.ExerciseID]; ok {
			for _, muscle := range anyMusclesOf(ex) {
				coveredAny[muscle] = true
			}
		}
	}

	requested := make(map[string]bool, len(requestedMuscles))
	for _, muscle := range requestedMuscles {
		requested[muscle] = true
	}
	// targeting order is the priority: the map value orders the
	// injection.
	gaps := make(map[string]int)
	for i, muscle := range targeting.PrimaryMuscles {
		if requested[muscle] && !coveredAny[muscle] {
			gaps[muscle] = i
		}
	}
	if len(gaps) == 0 {
		return selection, injected
	}

	// duration budget: keep the work selection within the density
	// band, dropping the lowest-priority gaps first.
	if maxWorkExercises > 0 {
		room := maxWorkExercises - workCount
		if room <= 0 {
			return selection, injected
		}
		if len(gaps) > room {
			ordered := make([]string, 0, len(gaps))
			for muscle := range gaps {
				ordered = append(ordered, muscle)
			}
			sort.Slice(ordered, func(i, j int) bool { return gaps[ordered[i]] < gaps[ordered[j]] })
			for _, muscle := range ordered[room:] {
				delete(gaps, muscle)
			}
		}
	}

	selection, injected = ensureMuscleCoverage(
		selection, gaps, candidates, recentExerciseIDs,
		explicitProgram, contraindicatedPatterns, avoidExercises, deprioritized, restMuscles,
	)
	for muscle, exerciseID := range injected {
		for i := range selection.Exercises {
			if selection.Exercises[i].ExerciseID == exerciseID {
				selection.Exercises[i].Rationale = "deterministic coverage for requested muscle " + muscle
			}
		}
	}
	return selection, injected
}

// uncoveredPrimaryMuscles returns the targeted primary muscles that no
// programmed work activity covers as a primary muscle, in targeting order.
// A targeted muscle ends up uncovered when every exercise for it is
// contraindicated or unavailable with the gym equipment. The copy node
// receives the list so the session copy never claims a focus the final
// program does not deliver.
func uncoveredPrimaryMuscles(
	targeting pipeline.MuscleTargeting,
	load pipeline.LoadProgramming,
	workByID map[string]model.Exercise,
) []string {
	covered := make(map[string]bool)
	for _, r := range load.Routines {
		if r.Type != "work" {
			continue
		}
		for _, b := range r.Blocks {
			for _, a := range b.Activities {
				if ex, ok := workByID[a.ExerciseID]; ok {
					for _, muscle := range primaryMusclesOf(ex) {
						covered[muscle] = true
					}
				}
			}
		}
	}
	var out []string
	for _, m := range targeting.PrimaryMuscles {
		if !covered[m] {
			out = append(out, m)
		}
	}
	return out
}

// reconcileSelectionForCopy returns the copy-facing view of the exercise
// selection: exclusions that contradict what the program actually does
// are dropped, so the creative node cannot weave them into the copy.
// An exercise the deterministic coverage injected is in the program, so
// it was not set aside — the same contradiction enforceExplicitPins
// already removes for restored pins. An exclusion whose exercise trains
// a coverage-injected muscle in ANY position necessarily repeats the
// stale rest claim the targeting node made before the injection ("back
// muscles must rest"): the primary-only version of this rule still let
// the active-hang through — shoulders-primary, back-secondary — and the
// copy narrated leaving it out "because it utilizes the back muscles
// currently resting". Exclusions for genuinely resting muscles, and for
// exercises outside the pools (whose muscles cannot be proven), are
// kept. The persisted selection is left untouched; only the creative
// node sees the reconciled view — the same split
// reconcileTargetingForCopy makes for AvoidMuscles.
func reconcileSelectionForCopy(
	selection pipeline.ExerciseSelection,
	injected map[string]string,
	byID map[string]model.Exercise,
) pipeline.ExerciseSelection {
	if len(selection.Excluded) == 0 {
		return selection
	}
	selected := make(map[string]bool, len(selection.Exercises))
	for _, s := range selection.Exercises {
		selected[s.ExerciseID] = true
	}
	kept := make([]pipeline.ExcludedExercise, 0, len(selection.Excluded))
	for _, ex := range selection.Excluded {
		if selected[ex.ExerciseID] {
			continue
		}
		if poolEx, ok := byID[ex.ExerciseID]; ok {
			contradicts := false
			for _, muscle := range anyMusclesOf(poolEx) {
				if _, forced := injected[muscle]; forced {
					contradicts = true
					break
				}
			}
			if contradicts {
				continue
			}
		}
		kept = append(kept, ex)
	}
	reconciled := selection
	reconciled.Excluded = kept
	return reconciled
}

// survivalGuard carries the constraints and the dose source a
// load-time survival append must honor (cycle 050). The append
// restores a booked exercise the load node dropped. It must serve
// the same validity as a selected exercise: no contraindicated,
// avoided or rested exercise, and a load target weight for every
// loadable exercise. KeepIDs are the soft-pin exemption: the
// explicit element wins over the contraindication, recorded
// upstream, but dose validity still applies.
type survivalGuard struct {
	patterns []string
	avoid    map[string]bool
	rest     map[string]bool
	targets  map[string]pipeline.LoadTarget
	keepIDs  map[string]bool
}

// appendSurvivalBlock appends one survival block for ex, or
// refuses with a named record. A refusal serves no invalid
// activity: the coverage loss is recorded, never silent, and the
// muscle joins the uncovered report downstream. The dose comes
// from the load target extracted for the selection; a loadable
// exercise without a target weight is refused instead of
// inventing a load. Duration and reps defaults stay the mode
// defaults when no target prices the exercise.
func appendSurvivalBlock(
	load pipeline.LoadProgramming,
	muscle string,
	ex model.Exercise,
	mode string,
	repeats int,
	guard survivalGuard,
) (pipeline.LoadProgramming, pipeline.SurvivalRecord) {
	record := pipeline.SurvivalRecord{Muscle: muscle, ExerciseID: ex.ID}
	refuse := func(reason string) (pipeline.LoadProgramming, pipeline.SurvivalRecord) {
		record.Kind = "unfilled"
		record.Note = reason
		log.Debug().Str("muscle", muscle).Str("exercise_id", ex.ID).Str("reason", reason).
			Msg("survival append refused")
		return load, record
	}
	if !guard.keepIDs[ex.ID] {
		switch {
		case matchesContraindicatedPattern(ex, guard.patterns):
			return refuse("contraindicated exercise")
		case guard.avoid[ex.ID]:
			return refuse("avoid-listed exercise")
		case trainsRestedPrimary(ex, guard.rest):
			return refuse("rested muscle")
		}
	}
	target, hasTarget := guard.targets[ex.ID]
	if ex.Loadable && (!hasTarget || target.WeightKg <= 0) {
		return refuse("no load target for loadable exercise")
	}
	activity := pipeline.ProgrammedActivity{ExerciseID: ex.ID, Rest: 60}
	if mode == "duration" {
		activity.Duration = 60
	} else {
		activity.Reps = 10
	}
	if hasTarget {
		activity.WeightKg = target.WeightKg
		if mode != "duration" && target.Reps > 0 {
			activity.Reps = target.Reps
		}
		record.Note = "load target " + target.Kind
	}
	block := pipeline.ProgrammedBlock{
		Activities: []pipeline.ProgrammedActivity{activity},
		Repeats:    repeats,
		Rest:       60,
	}
	appended := false
	for i := range load.Routines {
		if load.Routines[i].Type == "work" {
			load.Routines[i].Blocks = append(load.Routines[i].Blocks, block)
			appended = true
			break
		}
	}
	if !appended {
		load.Routines = append(load.Routines, pipeline.ProgrammedRoutine{
			Type:   "work",
			Blocks: []pipeline.ProgrammedBlock{block},
		})
	}
	record.Kind = "appended"
	log.Debug().Str("muscle", muscle).Str("exercise_id", ex.ID).Msg("enforced coverage work block")
	return load, record
}

// enforceMuscleCoverage deterministically guarantees that every gap muscle
// injected at selection time survives program load. The load node is an
// LLM and may drop exercises when building routines; any injected muscle left
// without a work activity in the final program gets its injected exercise
// appended as a standalone work block with a valid dose (cycle 050), so
// coverage completes by construction where a valid append exists. A
// refused append is recorded and the muscle stays uncovered. Muscles the
// load node already covers with a different work exercise are left alone.
// byID resolves exercise primary muscles; modes maps exercise IDs to their
// mode ("duration" or "reps").
func enforceMuscleCoverage(
	load pipeline.LoadProgramming,
	injected map[string]string,
	byID map[string]model.Exercise,
	modes map[string]string,
	guard survivalGuard,
) (pipeline.LoadProgramming, []pipeline.SurvivalRecord) {
	if len(injected) == 0 {
		return load, nil
	}

	covered := make(map[string]bool)
	for _, r := range load.Routines {
		if r.Type != "work" {
			continue
		}
		for _, b := range r.Blocks {
			for _, a := range b.Activities {
				if ex, ok := byID[a.ExerciseID]; ok {
					for _, muscle := range primaryMusclesOf(ex) {
						covered[muscle] = true
					}
				}
			}
		}
	}

	var missing []string
	for muscle := range injected {
		if !covered[muscle] {
			missing = append(missing, muscle)
		}
	}
	if len(missing) == 0 {
		return load, nil
	}
	sort.Strings(missing)

	var records []pipeline.SurvivalRecord
	for _, muscle := range missing {
		exerciseID := injected[muscle]
		ex, ok := byID[exerciseID]
		if !ok {
			ex = model.Exercise{ID: exerciseID, Name: exerciseID}
		}
		var record pipeline.SurvivalRecord
		load, record = appendSurvivalBlock(load, muscle, ex, modes[exerciseID], 1, guard)
		records = append(records, record)
	}
	return load, records
}

// filterSelectionToLoadForCopy returns the copy-facing selection
// holding only exercises the final program contains (cycle
// 039): a selected exercise the load dropped narrates nothing,
// because its rationale would claim work the session does not
// deliver. The persisted selection keeps the original.
func filterSelectionToLoadForCopy(
	selection pipeline.ExerciseSelection,
	load pipeline.LoadProgramming,
) pipeline.ExerciseSelection {
	programmed := make(map[string]bool)
	for _, routine := range load.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				programmed[activity.ExerciseID] = true
			}
		}
	}
	kept := make([]pipeline.SelectedExercise, 0, len(selection.Exercises))
	for _, sel := range selection.Exercises {
		if programmed[sel.ExerciseID] {
			kept = append(kept, sel)
		}
	}
	reconciled := selection
	reconciled.Exercises = kept
	return reconciled
}
