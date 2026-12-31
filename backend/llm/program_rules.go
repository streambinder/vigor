package llm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Program rules the deterministic layer owns, generic over the
// catalog data: movement patterns and mechanic come from the
// exercise record, whether a methodology admits cardio work and
// the compound rest floor it declares come from its knowledge
// record. No exercise, language or provider is named here.

// hasMovementPattern reports whether the exercise carries the
// movement-pattern label in its catalog data.
func hasMovementPattern(ex model.Exercise, label string) bool {
	for _, pattern := range ex.MovementPattern {
		if pattern == label {
			return true
		}
	}
	return false
}

// truePatternsOfExercise lists the exercise's true movement
// patterns (the buckets Cardio, Core, Isolation, Mobility and
// Stretch never count as a duplicated station).
func truePatternsOfExercise(ex model.Exercise) []string {
	var patterns []string
	for _, pattern := range ex.MovementPattern {
		for _, truePattern := range model.TrueMovementPatterns {
			if pattern == truePattern {
				patterns = append(patterns, pattern)
			}
		}
	}
	return patterns
}

// filterUnrequestedCardioWork removes cardio-pattern exercises
// from the work pool when the chosen methodology does not admit
// cardio as work in its knowledge record. A cardio bout the user
// asked for is a pin and stays; an explicit program is literal
// and keeps its pool. Without this, selection fills a coverage
// slot with an unrequested cardio finisher in a methodology whose
// work is rep-based lifting, and the unchosen-alternative marking
// cannot cover a machine nobody offered.
func filterUnrequestedCardioWork(
	pool []model.Exercise,
	methodology *model.Methodology,
	explicitProgram bool,
	keepIDs map[string]bool,
) []model.Exercise {
	if explicitProgram || methodology == nil || methodology.GetWork().AllowsCardioWork {
		return pool
	}
	filtered := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if hasMovementPattern(ex, "Cardio") && !keepIDs[ex.ID] {
			continue
		}
		filtered = append(filtered, ex)
	}
	return filtered
}

// filterMobilityWorkPool narrows the work pool to the exercises
// the methodology work declaration admits (cycle 049): flagged
// mobility only in a mobility methodology, loaded mobility only
// where declared. Retrieval already scopes the pool; this keeps
// coverage, compensation and reservation injection on the same
// contract even when a pool arrives wider. Pins stay and an
// explicit program is literal.
func filterMobilityWorkPool(
	pool []model.Exercise,
	methodology *model.Methodology,
	explicitProgram bool,
	keepIDs map[string]bool,
) []model.Exercise {
	if explicitProgram || methodology == nil {
		return pool
	}
	work := methodology.GetWork()
	filtered := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if !work.AdmitsWorkExercise(ex) && !keepIDs[ex.ID] {
			continue
		}
		filtered = append(filtered, ex)
	}
	return filtered
}

// dropDuplicateHeavyPatternActivities removes, inside one work
// block, every non-pin compound weighted activity that repeats
// a true movement pattern another compound weighted activity in
// the same block already loads. It runs only when a
// contraindicated pattern is in force: under a signalled risk,
// two heavy stations of one pattern alternating in one block
// stack the same joint load with short pattern-level recovery,
// and the judge's reading of that stack varies between
// generations. Pins stay and count as the first of their
// pattern wherever they sit in the block (cycle 074, gate
// parity): the user prompt wins for the pin itself, recorded
// as a conflict upstream, and the non-pin station of the same
// pattern is the duplicate that leaves. An explicit program is
// literal and never reaches here.
func dropDuplicateHeavyPatternActivities(
	load pipeline.LoadProgramming,
	constrained bool,
	keepIDs map[string]bool,
	byID map[string]model.Exercise,
) pipeline.LoadProgramming {
	if !constrained {
		return load
	}
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			block := &load.Routines[i].Blocks[j]
			loaded := make(map[string]bool)
			for _, activity := range block.Activities {
				ex, known := byID[activity.ExerciseID]
				if known && keepIDs[activity.ExerciseID] &&
					ex.Mechanic == "compound" && activity.WeightKg > 0 && activity.Reps > 0 {
					for _, pattern := range truePatternsOfExercise(ex) {
						loaded[pattern] = true
					}
				}
			}
			kept := block.Activities[:0]
			for _, activity := range block.Activities {
				ex, known := byID[activity.ExerciseID]
				if known && !keepIDs[activity.ExerciseID] &&
					ex.Mechanic == "compound" && activity.WeightKg > 0 && activity.Reps > 0 {
					duplicate := false
					for _, pattern := range truePatternsOfExercise(ex) {
						if loaded[pattern] {
							duplicate = true
						}
					}
					if duplicate {
						continue
					}
					for _, pattern := range truePatternsOfExercise(ex) {
						loaded[pattern] = true
					}
				}
				kept = append(kept, activity)
			}
			block.Activities = kept
		}
	}
	return load
}

// compoundRestInterval is the seconds between the end of one set
// of the activity at index and the start of its next set in the
// same block, read from the backend effective-interval accessor
// so the floor and the served duration state the same rest: the
// block rest is preferred at the end of a repeat and never sums
// with the activity rest. A block repeated once has no next set
// and reports the floor as met by returning a large interval.
func compoundRestInterval(
	activities []pipeline.ProgrammedActivity,
	index, blockRest, repeats int,
) int {
	if repeats <= 1 {
		return 1 << 30
	}
	block := model.Block{Repeats: repeats, Rest: blockRest}
	for _, activity := range activities {
		block.Activities = append(block.Activities, model.Activity{
			ExerciseID: activity.ExerciseID, Reps: activity.Reps,
			Duration: activity.Duration, WeightKg: activity.WeightKg,
			Rest: activity.Rest,
		})
	}
	return block.EffectiveInterval(index)
}

// quantizeLoadRests rounds every routine, block and activity
// rest of the programmed load to the rest step the chosen
// methodology declares in its knowledge record. The load node
// emits unconstrained rests; this generic extraction pass
// lands them on the declared step before the copy and the
// judge read the program. An explicit user program never
// reaches here: its rests stay verbatim.
func quantizeLoadRests(load pipeline.LoadProgramming, step int) pipeline.LoadProgramming {
	for i := range load.Routines {
		load.Routines[i].Rest = model.QuantizeRestSeconds(load.Routines[i].Rest, step)
		for j := range load.Routines[i].Blocks {
			block := &load.Routines[i].Blocks[j]
			block.Rest = model.QuantizeRestSeconds(block.Rest, step)
			for k := range block.Activities {
				block.Activities[k].Rest = model.QuantizeRestSeconds(block.Activities[k].Rest, step)
			}
		}
	}
	return load
}

// enforceCompoundRestFloor raises rests until every compound
// weighted activity's same-exercise interval meets the floor the
// methodology declares in its knowledge record. Rotation counts:
// a station alternating with others already rests while they
// work, so short transition rests in a rotating block stand when
// the interval meets the floor, and straight sets gain the rest
// they lack. The deficit lands on the block rest, shared by the
// rotation; in a single-station block it lands on the rest that
// is effective there, the block rest when declared, else the
// activity rest.
func enforceCompoundRestFloor(
	load pipeline.LoadProgramming,
	floorSeconds int,
	restStepSeconds int,
	byID map[string]model.Exercise,
) pipeline.LoadProgramming {
	if floorSeconds <= 0 {
		return load
	}
	for i := range load.Routines {
		if load.Routines[i].Type != "work" {
			continue
		}
		for j := range load.Routines[i].Blocks {
			block := &load.Routines[i].Blocks[j]
			deficit := 0
			for index, activity := range block.Activities {
				ex, known := byID[activity.ExerciseID]
				if !known || ex.Mechanic != "compound" ||
					activity.WeightKg <= 0 || activity.Reps <= 0 {
					continue
				}
				interval := compoundRestInterval(
					block.Activities, index, block.Rest, block.Repeats)
				if interval < floorSeconds && floorSeconds-interval > deficit {
					deficit = floorSeconds - interval
				}
			}
			if deficit == 0 {
				continue
			}
			// the raised rest rounds up to the rest step, so the
			// interval still meets the floor after quantization:
			// the deficit alone is second-precise because the
			// rotation dose it offsets is.
			if len(block.Activities) == 1 && block.Rest <= 0 {
				block.Activities[0].Rest = model.QuantizeRestSecondsUp(
					block.Activities[0].Rest+deficit, restStepSeconds)
			} else {
				block.Rest = model.QuantizeRestSecondsUp(block.Rest+deficit, restStepSeconds)
			}
		}
	}
	return load
}

// appliedProgressions keeps only the progression signals the
// programmed load visibly applies: an added modifier present on
// the activity, a weight moved in the signalled direction. The
// copy reads this list, so a past-feedback claim (made harder
// because it was too easy) can only narrate a change the program
// contains; a signal the load ignored, an opener pin included,
// never reaches the copy.
func appliedProgressions(
	progressions []pipeline.ProgressionSignal,
	load pipeline.LoadProgramming,
) []pipeline.ProgressionSignal {
	programmed := make(map[string]pipeline.ProgrammedActivity)
	for _, routine := range load.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				programmed[activity.ExerciseID] = activity
			}
		}
	}
	var kept []pipeline.ProgressionSignal
	for _, progression := range progressions {
		activity, present := programmed[progression.ExerciseID]
		if !present {
			continue
		}
		applied := false
		switch progression.Action {
		case "add_modifier":
			applied = len(activity.Modifiers) > 0
		case "increase_weight":
			applied = progression.FromWeight > 0 &&
				activity.WeightKg > float64(progression.FromWeight)
		case "decrease_weight":
			applied = progression.FromWeight > 0 &&
				activity.WeightKg > 0 &&
				activity.WeightKg < float64(progression.FromWeight)
		}
		if applied {
			kept = append(kept, progression)
		}
	}
	return kept
}

// programCopyFacts renders the deterministic program facts the
// copy must match: the equipment the work actually uses and the
// rest structure it actually runs. The session type label is a
// pool category, not a claim that every kind it names is
// present; the copy names equipment kinds from this list only,
// and describes rest density as this structure shows it.
func programCopyFacts(
	load pipeline.LoadProgramming,
	byID map[string]model.Exercise,
) string {
	equipment := make(map[string]bool)
	minRest, maxRest := -1, 0
	rotating := false
	for _, routine := range load.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			if len(block.Activities) > 1 && block.Repeats > 1 {
				rotating = true
			}
			for _, activity := range block.Activities {
				if ex, known := byID[activity.ExerciseID]; known {
					for _, eq := range ex.Equipment {
						equipment[eq] = true
					}
				}
				if activity.Reps > 0 {
					if minRest < 0 || activity.Rest < minRest {
						minRest = activity.Rest
					}
					if activity.Rest > maxRest {
						maxRest = activity.Rest
					}
				}
			}
		}
	}
	var parts []string
	if len(equipment) > 0 {
		names := make([]string, 0, len(equipment))
		for eq := range equipment {
			names = append(names, eq)
		}
		sort.Strings(names)
		parts = append(parts, "equipment actually used in the work: "+
			strings.Join(names, ", "))
	}
	if minRest >= 0 {
		rest := fmt.Sprintf("transition rests between stations: %d-%ds", minRest, maxRest)
		if rotating {
			rest += ", stations rotate in rounds so each muscle recovers while the others work"
		}
		parts = append(parts, rest)
	}
	if len(parts) == 0 {
		return ""
	}
	return "\nProgram facts the copy must match: " + strings.Join(parts, "; ") +
		". Name an equipment kind only when it is in the used list: a joined " +
		"category name claims every kind it joins, so never paraphrase a pool " +
		"category as the equipment this program uses. Describe the rest " +
		"density as this structure shows it, never as long rests the " +
		"transitions do not show.\n"
}

// copyFacingDerivedSummary removes the pool type segment from
// the derived summary the copy reads. The type id joins the
// equipment kinds the pool may draw from; the copy paraphrased
// it as equipment the program uses even when one joined kind
// never appears. Selection and load keep the full summary.
func copyFacingDerivedSummary(summary string) string {
	parts := strings.Split(summary, ". ")
	kept := parts[:0]
	for _, part := range parts {
		if strings.HasPrefix(part, "Type: ") {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, ". ")
}

// copyFacingWhyTrail drops the type decision line for the same
// reason: its subject is the pool type id, and the copy wove it
// as an equipment claim. Every other decision line stands.
func copyFacingWhyTrail(
	trail []pipeline.DecisionReason,
) []pipeline.DecisionReason {
	kept := make([]pipeline.DecisionReason, 0, len(trail))
	for _, line := range trail {
		if line.Decision == "type" {
			continue
		}
		kept = append(kept, line)
	}
	return kept
}

// opponentCopyWords are the words a copy that already wove a
// conflict uses for its opponent, in the two languages the
// conflict sentences render. The deterministic append of the
// conflict line stands down only when the copy names both the
// element (or a catalog alias of it) and the opponent: naming
// the muscle in a focus list alone never counts as weaving.
var opponentCopyWords = map[string][]string{
	"recovery":             {"recovery", "recupero", "recuperare"},
	"coverage threshold":   {"coverage", "copertura"},
	"duration budget":      {"duration", "durata", "tempo"},
	"coverage reservation": {"coverage", "copertura"},
	"still-sore rest":      {"sore", "indolenzimento", "indolenzito"},
	"joint pain":           {"joint pain", "dolore articolare"},
	"contraindication filter": {
		"contraindication", "controindicazione", "caution", "cautela",
	},
	"type filter": {"type", "tipo"},
	"equipment":   {"equipment", "attrezzatura"},
}

// copyAlreadyWeavesConflicts reports whether the description
// already names every conflict element and its opponent, in the
// copy language's own words where the catalog carries aliases.
// Appending the deterministic conflict line then would only
// duplicate the claim in raw internal labels.
func copyAlreadyWeavesConflicts(
	description string,
	conflicts []pipeline.ConflictRecord,
	muscles []model.Muscle,
) bool {
	if len(conflicts) == 0 {
		return true
	}
	text := strings.ToLower(description)
	aliases := make(map[string][]string, len(muscles))
	for _, muscle := range muscles {
		aliases[muscle.ID] = muscle.Aliases
	}
	for _, record := range conflicts {
		names := []string{strings.ToLower(record.Element)}
		if record.Kind == "muscle" {
			for _, alias := range aliases[strings.ToLower(record.Element)] {
				names = append(names, strings.ToLower(alias))
			}
		}
		named := false
		for _, name := range names {
			if name != "" && strings.Contains(text, name) {
				named = true
				break
			}
		}
		if !named {
			return false
		}
		words := opponentCopyWords[record.Opponent]
		if len(words) == 0 {
			words = []string{strings.ToLower(record.Opponent)}
		}
		woven := false
		for _, word := range words {
			if strings.Contains(text, word) {
				woven = true
				break
			}
		}
		if !woven {
			return false
		}
	}
	return true
}
