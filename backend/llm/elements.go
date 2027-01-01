package llm

import (
	"fmt"
	"strings"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Explicit elements and soft pins (cycle 022, R3-R5).
//
// The composed prompt carries two ranked parts: the request part
// (rank 2, the sticky prompt lives inside it per spec 014) and the
// gym part (rank 1, composed server-side). Extraction and
// correlation run once, in the derivation (elements_extract.go):
// the LLM quotes verbatim mentions, RAG correlates them against
// the knowledge alias rows, the decision model interprets the
// ambiguous ones. The DAG resolves the derived elements as they
// stand; it never re-extracts, so a derived summary can never
// manufacture phantom elements. An explicit program outranks both
// parts (rank 3) and keeps its literal pins. A resolved opener or
// named exercise becomes a soft pin that survives the Type pool
// filter, selection, the contraindication filter and the
// reservation, with every opponent it meets recorded as a
// conflict. Today's explicit ask wins over equipment (cycle
// 083): a request-source pin and an explicit program pin stay
// even when the gym does not declare their equipment, recorded
// as an equipment conflict the prompt won. Hard floors stay
// code for the rest: a gym-source element whose exercise is
// not in the servable pool (equipment absent) substitutes
// same-pattern work, an unmatched element is recorded with the
// true reason, and neither ever appears in the session. Placement
// stays the LLM's choice; the deterministic repair below only
// restores a pin the model dropped or displaced, the same
// precedent as explicit-program pin enforcement.

const (
	rankGym     = 1
	rankRequest = 2
)

// softPin is a resolved exercise element: the element plus the pool
// exercise it pins. elementIndex is the source element's position
// in the resolution element list: resolution may rewrite the pin
// kind (a substitute, a demoted opener), and the recorded element
// binds its pinned identity by index, never by matching fields
// across that rewrite (cycle 059).
type softPin struct {
	element      pipeline.ExplicitElement
	exercise     model.Exercise
	elementIndex int
}

// unchosenAlternative is one reading of an "a or b" element that
// resolution did not pin: the element asked for one of its
// readings, another reading holds the slot, and this one is not a
// free work exercise. It stays in the pool and interpretable — a
// separate explicit element on the same exercise protects it, and
// the prompt may justify it — but every downstream reader sees it
// marked unchosen instead of meeting it as ordinary work.
type unchosenAlternative struct {
	element  pipeline.ExplicitElement
	chosenID string
	mention  string
	name     string
	exercise model.Exercise
}

// elementResolution is the outcome of resolving the explicit
// elements of one generation: the elements, the soft pins they
// produced, the alternative readings no element chose, the
// conflict records so far, and the exercise IDs a higher-rank
// exclusion bans from the session.
type elementResolution struct {
	elements        []pipeline.ExplicitElement
	pins            []softPin
	unchosen        []unchosenAlternative
	conflicts       []pipeline.ConflictRecord
	exclusions      []pipeline.ExplicitElement
	excludedID      map[string]bool
	excludedMuscles map[string]bool
	poolByID        map[string]model.Exercise
}

// excludedExercise reports whether an exercise is banned by an
// explicit exclusion: by ID, or because a primary muscle it trains
// is excluded (a gym muscle rule, V4: legs-primary share is zero).
func (r *elementResolution) excludedExercise(exerciseID string) bool {
	if r.excludedID[exerciseID] {
		return true
	}
	if len(r.excludedMuscles) == 0 {
		return false
	}
	ex, ok := r.poolByID[exerciseID]
	if !ok || len(ex.PrimaryMuscles) == 0 {
		return false
	}
	for _, muscle := range ex.PrimaryMuscles {
		if r.excludedMuscles[muscle] {
			return true
		}
	}
	return false
}

// excludedStation reports whether a matched exclusion element
// bans one exercise, wherever the exercise came from: the
// retrieved pool, a warmup or cooldown pool, or the catalog
// candidates a pool diagnosis counts (cycle 077). The ban reads
// the element identity directly, so a station retrieval never
// returned bans exactly as a retrieved one does.
func (r *elementResolution) excludedStation(ex model.Exercise) bool {
	if r.excludedID[ex.ID] {
		return true
	}
	for _, muscle := range ex.PrimaryMuscles {
		if r.excludedMuscles[muscle] {
			return true
		}
	}
	for _, element := range r.exclusions {
		if element.Matched && exclusionBans(element, ex) {
			return true
		}
	}
	return false
}

func (r *elementResolution) pinIDs() map[string]bool {
	ids := make(map[string]bool, len(r.pins))
	for _, pin := range r.pins {
		ids[pin.exercise.ID] = true
	}
	return ids
}

// unchosenIDs is the set of pool exercises that are only an
// unchosen alternative reading of some element: deterministic
// picks deprioritize them to last resort, so compensation and
// coverage never silently re-inject what the element did not ask
// for while another candidate can serve.
func (r *elementResolution) unchosenIDs() map[string]bool {
	if len(r.unchosen) == 0 {
		return nil
	}
	ids := make(map[string]bool, len(r.unchosen))
	for _, alt := range r.unchosen {
		if alt.exercise.ID != "" {
			ids[alt.exercise.ID] = true
		}
	}
	return ids
}

// openerPinIDs is the set of exercises an opener pin holds: the
// asked opener minutes are explicit, so readiness scaling moves
// the work around them, never the opener itself.
func (r *elementResolution) openerPinIDs() map[string]bool {
	ids := make(map[string]bool)
	for _, pin := range r.pins {
		if pin.element.Kind == "opener" {
			ids[pin.exercise.ID] = true
		}
	}
	return ids
}

// explicitDoses returns the stated kilogram dose per pinned
// exercise (cycle 085), request rank first so today's dose
// wins a standing one. A pin meeting a contraindicated
// pattern prices no dose: the exercise stays at a prudent
// load and the conflict record names the withheld dose, so
// the health bound wins over the stated kilograms, never
// silently.
func (r *elementResolution) explicitDoses(patterns []string) map[string]float64 {
	doses := make(map[string]float64)
	for _, pin := range r.pins {
		if pin.element.WeightKg <= 0 {
			continue
		}
		if _, taken := doses[pin.exercise.ID]; taken {
			continue
		}
		if matchesContraindicatedPattern(pin.exercise, patterns) {
			continue
		}
		doses[pin.exercise.ID] = pin.element.WeightKg
	}
	return doses
}

func (r *elementResolution) openerMinutes() int {
	for _, pin := range r.pins {
		if pin.element.Kind == "opener" {
			return pin.element.Minutes
		}
	}
	return 0
}

// derivedElements returns the elements the derivation extracted
// and correlated, request part first. The derivation's muscle and
// methodology results join as request-part elements when the
// extraction did not already name them, so their wins are recorded
// instead of incidental (Q-010). Without a derivation there are no
// elements: extraction never runs on composed or summary text.
func derivedElements(req TrainingGenerationRequest) []pipeline.ExplicitElement {
	if req.Derived == nil {
		return nil
	}
	elements := append([]pipeline.ExplicitElement{}, req.Derived.Elements...)
	// a derived muscle the user excluded as a muscle never
	// joins as an ask (cycle 041): the derivation battery can
	// name a muscle from its exclusion context, and joining it
	// records a presence claim for work the user banned. A
	// named-exercise exclusion bans the exercise, not its
	// muscle, so only muscle-only exclusions contradict.
	excludedMuscles := make(map[string]bool)
	for _, element := range elements {
		if element.Kind == "exclusion" && element.ExerciseID == "" &&
			element.EquipmentID == "" && element.Pattern == "" && element.Muscle != "" {
			excludedMuscles[element.Muscle] = true
		}
	}
	have := make(map[string]bool, len(elements))
	for _, element := range elements {
		have[element.Kind+":"+element.Name+":"+element.Source] = true
	}
	for _, muscle := range req.Derived.Muscles {
		if excludedMuscles[muscle] {
			continue
		}
		if !have["muscle:"+muscle+":request"] {
			elements = append(elements, pipeline.ExplicitElement{
				Kind: "muscle", Name: muscle, Muscle: muscle, Source: "request", Rank: rankRequest,
			})
		}
	}
	if req.Derived.Methodology != "" && !have["methodology:"+req.Derived.Methodology+":request"] {
		elements = append(elements, pipeline.ExplicitElement{
			Kind: "methodology", Name: req.Derived.Methodology,
			Methodology: req.Derived.Methodology, Source: "request", Rank: rankRequest,
		})
	}
	return elements
}

// exclusionBans reports whether an exclusion element bans a pool
// exercise: by exercise ID, by the equipment it needs, by its
// movement pattern, or by an excluded primary muscle. Correlation
// bound the exclusion to exactly one of those identities, so a
// named exercise never bans its whole pattern and a generic
// category never bans by name.
func exclusionBans(element pipeline.ExplicitElement, ex model.Exercise) bool {
	switch {
	case element.ExerciseID != "":
		return element.ExerciseID == ex.ID
	case element.EquipmentID != "":
		// Equipment is flat (cycle 034): excluding an equipment
		// id bans exactly the exercises that mention it.
		for _, equipment := range ex.Equipment {
			if equipment == element.EquipmentID {
				return true
			}
		}
		return false
	case element.Pattern != "":
		for _, pattern := range ex.MovementPattern {
			if pattern == element.Pattern {
				return true
			}
		}
		return false
	case element.Muscle != "":
		for _, muscle := range ex.PrimaryMuscles {
			if muscle == element.Muscle {
				return true
			}
		}
		return false
	}
	return false
}

// missingEquipment names the equipment an exercise needs that
// the declared list does not carry (cycle 083). An empty
// declared list is unrestricted: it claims nothing missing.
func missingEquipment(exercise model.Exercise, declared []string) []string {
	if len(declared) == 0 {
		return nil
	}
	available := make(map[string]bool, len(declared))
	for _, id := range declared {
		available[id] = true
	}
	var missing []string
	for _, id := range exercise.Equipment {
		if !available[id] {
			missing = append(missing, id)
		}
	}
	return missing
}

// resolveElements turns derived elements into soft pins against
// the servable pool, applying rank and the hard floors. An element
// the pool cannot serve substitutes same-pattern, same-muscle work
// when the catalog knows it; an unmatched element records the
// correlation hard floor with its true reason. Alternatives pin
// the first servable one in mention order; the unchosen readings
// are recorded as unchosen alternatives, never as conflicts, so
// selection, compensation, coverage and the judge all see that
// the element asked for one reading, not for every reading.
// Every loss records its conflict. contraindicatedPatterns are
// the patterns the constraint node extracted: a substitute the
// code chooses never matches one (cycle 059), because the
// soft-pin precedence over the contraindication filter protects
// an exercise the prompt named, not a stand-in resolution picked.
// A directly named servable pin keeps that precedence unchanged.
func resolveElements(elements []pipeline.ExplicitElement, req TrainingGenerationRequest, explicitProgram bool, contraindicatedPatterns []string) elementResolution {
	resolution := elementResolution{
		elements: elements, excludedID: make(map[string]bool),
		excludedMuscles: make(map[string]bool),
		poolByID:        make(map[string]model.Exercise, len(req.WorkExercises)),
	}
	for _, ex := range req.WorkExercises {
		resolution.poolByID[ex.ID] = ex
	}
	catalogByID := make(map[string]model.Exercise, len(req.ElementCatalog))
	for _, ex := range req.ElementCatalog {
		catalogByID[ex.ID] = ex
	}
	if explicitProgram {
		// the program is literal and immune to equipment
		// (cycle 083): a pin the gym cannot serve stays, and
		// the missing equipment bubbles up as a recorded
		// explicit choice, never a silent serve.
		seenPin := make(map[string]bool, len(req.PinnedExercises))
		for _, pin := range req.PinnedExercises {
			if seenPin[pin.ID] {
				continue
			}
			seenPin[pin.ID] = true
			if missing := missingEquipment(pin, req.EquipmentIDs); len(missing) > 0 {
				resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
					Element: pin.Name, Kind: "exercise", Source: "request",
					Rank: 3, Opponent: "equipment", Winner: "prompt",
					Reason:           "the explicit program prevails over the missing equipment",
					ExerciseID:       pin.ID,
					MissingEquipment: missing,
				})
			}
		}
	}
	// exclusions first: a higher-rank exclusion bans its exercise,
	// equipment, pattern or muscle before pins resolve.
	var exclusions []pipeline.ExplicitElement
	for _, element := range elements {
		if element.Kind != "exclusion" {
			continue
		}
		exclusions = append(exclusions, element)
		if !element.Matched {
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "catalog", Winner: "hard_floor",
				Reason: "not in the catalog, blocked by the hard floor",
			})
			continue
		}
		for _, ex := range req.WorkExercises {
			if exclusionBans(element, ex) {
				resolution.excludedID[ex.ID] = true
			}
		}
		if element.ExerciseID == "" && element.EquipmentID == "" &&
			element.Pattern == "" && element.Muscle != "" {
			resolution.excludedMuscles[element.Muscle] = true
		}
	}
	resolution.exclusions = exclusions
	pinned := make(map[string]bool)
	openerPinned := false
	openerRank := 0
	openerExerciseID := ""
	absorbedOpeners := make(map[string]bool)
	for elementIndex, element := range elements {
		if element.Kind != "opener" && element.Kind != "exercise" && element.Kind != "finisher" {
			continue
		}
		if explicitProgram {
			// the program is literal and outranks every element:
			// a gym element that is not a program movement loses,
			// recorded.
			if element.Source == "gym" {
				resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
					Element: element.Name, Kind: element.Kind, Source: element.Source,
					Rank: element.Rank, Opponent: "explicit-program", Winner: "filter",
					Reason: "the explicit program outranks the gym prompt",
				})
			}
			continue
		}
		// the mention and its alternatives, in mention order: the
		// first servable, unbanned reading pins.
		type reading struct {
			mention, name, exerciseID, equipmentID string
			matched                                bool
		}
		readings := []reading{{
			mention: element.Mention, name: element.Name,
			exerciseID: element.ExerciseID, equipmentID: element.EquipmentID,
			matched: element.Matched,
		}}
		for _, alt := range element.Alternatives {
			readings = append(readings, reading{
				mention: alt.Mention, name: alt.Name,
				exerciseID: alt.ExerciseID, equipmentID: alt.EquipmentID,
				matched: alt.Matched,
			})
		}
		var chosen *reading
		var bannedBy *pipeline.ExplicitElement
		anyMatched := false
		for i := range readings {
			r := &readings[i]
			if !r.matched || r.exerciseID == "" {
				continue
			}
			anyMatched = true
			exercise, inPool := resolution.poolByID[r.exerciseID]
			banned := false
			for j := range exclusions {
				exclusion := &exclusions[j]
				// an exclusion of the same rank bans the pin
				// (cycle 041): today's explicit exclusion beats
				// today's ask, the same semantics the gate
				// already enforces. Only a higher-rank pin
				// outranks a lower-rank exclusion.
				if exclusion.Rank < element.Rank || !exclusion.Matched {
					continue
				}
				probe := exercise
				if !inPool {
					probe = catalogByID[r.exerciseID]
				}
				if exclusionBans(*exclusion, probe) ||
					(exclusion.ExerciseID != "" && exclusion.ExerciseID == r.exerciseID) {
					banned = true
					bannedBy = exclusion
					break
				}
			}
			if banned {
				continue
			}
			if inPool && !pinned[r.exerciseID] {
				chosen = r
				break
			}
			if inPool && pinned[r.exerciseID] {
				chosen = r
				break
			}
		}
		servable := false
		for _, r := range readings {
			if r.matched && r.exerciseID != "" {
				if _, ok := resolution.poolByID[r.exerciseID]; ok {
					servable = true
				}
			}
		}
		// An equipment mention serving many catalog exercises
		// registers the equipment without a pin: there is no
		// single exercise to open with, and the ambiguity is
		// recorded instead of guessed.
		if chosen == nil && element.Matched && element.ExerciseID == "" &&
			element.EquipmentID != "" && len(element.Alternatives) == 0 {
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "equipment", Winner: "hard_floor",
				Reason: "the equipment mention serves many exercises, no single exercise to pin",
			})
			continue
		}
		if chosen == nil && bannedBy != nil && servable {
			// every servable reading was banned by an exclusion:
			// the rank record stands, and the banned exercises stay
			// out of the session.
			for _, r := range readings {
				if r.exerciseID != "" {
					if _, inPool := resolution.poolByID[r.exerciseID]; inPool {
						resolution.excludedID[r.exerciseID] = true
					}
				}
			}
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "higher-rank element", Winner: bannedBy.Source,
				Reason:     fmt.Sprintf("the %s part outranks the %s part", bannedBy.Source, element.Source),
				ExerciseID: element.ExerciseID,
			})
			continue
		}
		if chosen == nil && bannedBy == nil && element.Rank >= rankRequest {
			// today's explicit ask wins over equipment
			// (cycle 083): a request-source pin the pool
			// cannot serve for missing equipment pins the
			// catalog exercise anyway, recorded. A
			// gym-source standing instruction keeps the
			// hard floor below. No missing equipment, no
			// claim: pool absence for another reason keeps
			// the hard floor and its true reason.
			for i := range readings {
				r := &readings[i]
				if !r.matched || r.exerciseID == "" {
					continue
				}
				catalogExercise, inCatalog := catalogByID[r.exerciseID]
				if !inCatalog {
					continue
				}
				missing := missingEquipment(catalogExercise, req.EquipmentIDs)
				if len(missing) == 0 {
					continue
				}
				chosen = r
				resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
					Element: element.Name, Mention: element.Mention,
					Kind: element.Kind, Source: element.Source,
					Rank: element.Rank, Opponent: "equipment", Winner: "prompt",
					Reason:           "today's explicit ask prevails over the missing equipment",
					ExerciseID:       catalogExercise.ID,
					MissingEquipment: missing,
				})
				break
			}
		}
		if chosen == nil {
			// hard floor. The reason names only what was checked:
			// an unmatched mention correlated with nothing in the
			// catalog; a matched exercise the catalog slice carries
			// is blocked by its equipment; a matched exercise
			// without a catalog slice is honestly not in the
			// servable pool. Substitution runs on the first
			// catalog reading, never on a zero value.
			reason := "not in the catalog, blocked by the hard floor"
			opponent := "catalog"
			var substitute model.Exercise
			var missing []string
			found := false
			blockedByContraindication := false
			if anyMatched {
				reason = "not in the servable pool, blocked by the hard floor"
				opponent = "equipment"
				for _, r := range readings {
					catalogExercise, inCatalog := catalogByID[r.exerciseID]
					if !inCatalog {
						continue
					}
					reason = "not available with this equipment, blocked by the hard floor"
					missing = missingEquipment(catalogExercise, req.EquipmentIDs)
					substitute, found, blockedByContraindication = substitutionFor(
						catalogExercise, req.WorkExercises, pinned, contraindicatedPatterns)
					break
				}
			}
			if found {
				reason += "; substituted with " + substitute.Name
			} else if blockedByContraindication {
				reason += "; no safe substitute under the contraindicated patterns"
			}
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: opponent, Winner: "hard_floor",
				Reason: reason, ExerciseID: substitute.ID,
				MissingEquipment: missing,
				ReplacementID:    substitute.ID,
				ReplacementName:  substitute.Name,
			})
			if found && !pinned[substitute.ID] {
				pinned[substitute.ID] = true
				sub := element
				sub.Kind = "exercise"
				sub.Name = substitute.Name
				sub.ExerciseID = substitute.ID
				resolution.pins = append(resolution.pins, softPin{
					element: sub, exercise: substitute, elementIndex: elementIndex,
				})
			}
			continue
		}
		exercise, inPool := resolution.poolByID[chosen.exerciseID]
		if !inPool {
			// a request pin kept despite missing equipment
			// (cycle 083) pins the catalog exercise.
			exercise = catalogByID[chosen.exerciseID]
		}
		// the readings this element did not choose stay visible
		// as unchosen alternatives, never as free work: the
		// element asked for one of them and this slot is taken.
		// A separate explicit element pinning the same exercise
		// protects it; that filter runs once every pin is known.
		for _, r := range readings {
			if !r.matched || r.exerciseID == chosen.exerciseID {
				continue
			}
			alt := unchosenAlternative{
				element: element, chosenID: chosen.exerciseID,
				mention: r.mention, name: r.name,
			}
			if r.exerciseID != "" {
				poolExercise, inPool := resolution.poolByID[r.exerciseID]
				if !inPool {
					continue
				}
				alt.exercise = poolExercise
				if alt.name == "" {
					alt.name = poolExercise.Name
				}
			}
			if alt.name == "" {
				alt.name = alt.mention
			}
			resolution.unchosen = append(resolution.unchosen, alt)
		}
		if pinned[exercise.ID] {
			continue
		}
		element.Name = chosen.name
		element.ExerciseID = chosen.exerciseID
		element.EquipmentID = chosen.equipmentID
		if element.Kind == "opener" && openerPinned && element.Rank < openerRank {
			// a lower-rank opener (the gym prompt's standing
			// opener) is satisfied by the higher-rank opener
			// choice (cycle 041): today's explicit machine pick
			// fills the slot the gym rule asks for, so the gym
			// reading is absorbed, never demoted into the
			// session as a second cardio exercise. Its chosen
			// reading stays marked unchosen, not free work.
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Mention: element.Mention,
				Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "higher-rank element", Winner: "request",
				Reason:     "today's opener choice satisfies the gym opener",
				ExerciseID: exercise.ID,
			})
			resolution.unchosen = append(resolution.unchosen, unchosenAlternative{
				element: element, chosenID: openerExerciseID,
				mention: element.Mention, name: element.Name, exercise: exercise,
			})
			absorbedOpeners[element.Source+":"+element.Mention] = true
			continue
		}
		if element.Kind == "opener" && openerPinned {
			// two openers compete for the first slot: the first
			// (highest rank, earliest mention) keeps it, the
			// other stays as a named exercise, recorded.
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "higher-rank element", Winner: "filter",
				Reason:     "another opener holds the first slot; kept as a named exercise",
				ExerciseID: exercise.ID,
			})
			element.Kind = "exercise"
		}
		if element.Kind == "opener" {
			openerPinned = true
			openerRank = element.Rank
			openerExerciseID = exercise.ID
			// minutes stay as extracted (cycle 069): zero
			// means no duration was asked, an opener
			// position at its programmed dose, never an
			// invented bout. The recorded element, the
			// pin, the gate, and the service prepare all
			// read the same value.
		}
		pinned[exercise.ID] = true
		resolution.pins = append(resolution.pins, softPin{
			element: element, exercise: exercise, elementIndex: elementIndex,
		})
	}
	// an unchosen reading a separate explicit element pinned is
	// chosen after all, by that element: the separate ask
	// protects it and it leaves the unchosen set. Duplicates of
	// the same reading under one element collapse to one record.
	if len(resolution.unchosen) > 0 {
		seen := make(map[string]bool, len(resolution.unchosen))
		kept := resolution.unchosen[:0]
		for _, alt := range resolution.unchosen {
			if alt.exercise.ID != "" && pinned[alt.exercise.ID] {
				continue
			}
			key := alt.element.Kind + ":" + alt.element.Mention + ":" +
				alt.element.Source + ":" + alt.exercise.ID + ":" + alt.mention
			if seen[key] {
				continue
			}
			seen[key] = true
			kept = append(kept, alt)
		}
		resolution.unchosen = kept
	}
	// the resolved element list carries the exercise IDs the pins
	// bound, so the trajectory reads element -> exercise directly
	// and the gate reads the same pin set the DAG enforced. The
	// binding is by source index: a substitute or demoted pin
	// carries a rewritten kind, and matching mention, source and
	// kind across that rewrite lost the identity (cycle 059).
	for i := range resolution.elements {
		if absorbedOpeners[resolution.elements[i].Source+":"+resolution.elements[i].Mention] {
			// absorbed by the higher-rank opener choice: no
			// pin identity survives for the gate to demand.
			resolution.elements[i].ExerciseID = ""
		}
	}
	for _, pin := range resolution.pins {
		if pin.elementIndex < 0 || pin.elementIndex >= len(resolution.elements) {
			continue
		}
		resolution.elements[pin.elementIndex].ExerciseID = pin.exercise.ID
		resolution.elements[pin.elementIndex].Name = pin.element.Name
	}
	return resolution
}

// substitutionFor picks the closest servable substitute for an
// exercise the pool cannot serve: same primary muscle first, same
// movement pattern preferred, never an already pinned exercise,
// and never an exercise matching a contraindicated pattern
// (cycle 059): the substitute is code-chosen, so it earns no
// soft-pin override. blocked reports that a contraindicated
// candidate was otherwise eligible, so the hard-floor record can
// name the contraindication when no safe substitute stands.
func substitutionFor(wanted model.Exercise, pool []model.Exercise, pinned map[string]bool, contraindicatedPatterns []string) (substitute model.Exercise, found, blocked bool) {
	if len(wanted.PrimaryMuscles) == 0 && len(wanted.Muscles) == 0 {
		return model.Exercise{}, false, false
	}
	primary := make(map[string]bool)
	for _, muscle := range wanted.PrimaryMuscles {
		primary[muscle] = true
	}
	if len(primary) == 0 {
		for _, muscle := range wanted.Muscles {
			primary[muscle] = true
		}
	}
	patterns := make(map[string]bool)
	for _, pattern := range wanted.MovementPattern {
		patterns[pattern] = true
	}
	var fallback *model.Exercise
	for i := range pool {
		ex := pool[i]
		if pinned[ex.ID] {
			continue
		}
		sharesMuscle := false
		for _, muscle := range ex.PrimaryMuscles {
			if primary[muscle] {
				sharesMuscle = true
			}
		}
		if !sharesMuscle {
			continue
		}
		if matchesContraindicatedPattern(ex, contraindicatedPatterns) {
			blocked = true
			continue
		}
		for _, pattern := range ex.MovementPattern {
			if patterns[pattern] {
				return ex, true, blocked
			}
		}
		if fallback == nil {
			fallback = &pool[i]
		}
	}
	if fallback != nil {
		return *fallback, true, blocked
	}
	return model.Exercise{}, false, blocked
}

// elementPromptNote renders the explicit elements for the selection
// and load nodes: the pins the model must place, the exclusions it
// must honor, and the prudent-load instruction for a pin that meets
// a contraindication. Placement stays the model's choice.
func elementPromptNote(resolution elementResolution, patterns []string) string {
	if len(resolution.pins) == 0 && len(resolution.unchosen) == 0 &&
		len(resolution.excludedID) == 0 && len(resolution.excludedMuscles) == 0 &&
		len(patterns) == 0 {
		return ""
	}
	var lines []string
	if len(resolution.pins) > 0 || len(resolution.unchosen) > 0 ||
		len(resolution.excludedID) > 0 || len(resolution.excludedMuscles) > 0 {
		lines = append(lines, "\nExplicit user elements (the user prompt wins over guidelines and constraints; place them as asked):")
	} else {
		lines = append(lines, "")
	}
	for _, pin := range resolution.pins {
		switch pin.element.Kind {
		case "opener":
			if pin.element.Minutes > 0 && pin.exercise.Mode != "reps" {
				lines = append(lines, fmt.Sprintf(
					"- Opener: %s (%s) first, %d minutes, alone in its own block, outside the work-exercise budget and outside the declared block shape. Never pair it with a work exercise to fill a block. It must be in the session.",
					pin.exercise.Name, pin.exercise.ID, pin.element.Minutes))
			} else {
				// no asked duration, or a reps exercise
				// asked minutes cannot convert (cycle
				// 069): the opener is a position at its
				// programmed dose in its own mode.
				lines = append(lines, fmt.Sprintf(
					"- Opener: %s (%s) first, alone in its own block, outside the work-exercise budget and outside the declared block shape, programmed at its normal dose in its own mode. Never pair it with a work exercise to fill a block. It must be in the session.",
					pin.exercise.Name, pin.exercise.ID))
			}
		case "finisher":
			lines = append(lines, fmt.Sprintf(
				"- Finisher: %s (%s) last. It must be in the session.",
				pin.exercise.Name, pin.exercise.ID))
		default:
			lines = append(lines, fmt.Sprintf(
				"- Named exercise: %s (%s) must be in the session.",
				pin.exercise.Name, pin.exercise.ID))
		}
		if pin.element.WeightKg > 0 {
			lines = append(lines, fmt.Sprintf(
				"  The user stated %gkg for %s: that dose is its priced load target, program exactly it.",
				pin.element.WeightKg, pin.exercise.Name))
		}
		if matchesContraindicatedPattern(pin.exercise, patterns) {
			lines = append(lines, fmt.Sprintf(
				"  %s touches a contraindicated pattern the user explicitly overrode: keep it, program a prudent, moderate load (never maximal), and name the risk in the copy.",
				pin.exercise.Name))
			if pin.element.WeightKg > 0 {
				lines = append(lines, fmt.Sprintf(
					"  The stated %gkg dose for %s is withheld under the contraindication: program the prudent load instead and name the withheld dose in the copy.",
					pin.element.WeightKg, pin.exercise.Name))
			}
		}
	}
	for _, alt := range resolution.unchosen {
		chosenName := alt.chosenID
		if chosen, ok := resolution.poolByID[alt.chosenID]; ok {
			chosenName = chosen.Name + " (" + chosen.ID + ")"
		}
		label := alt.name
		if alt.exercise.ID != "" {
			label += " (" + alt.exercise.ID + ")"
		}
		lines = append(lines, fmt.Sprintf(
			"- Alternative not chosen: %s was offered as an alternative to the %s %s, and %s holds that slot. The element asked for one of them, so %s is not a free work exercise: do not add it as work or as a finisher unless the request itself separately asks for it in addition.",
			label, alt.element.Kind, chosenName, chosenName, label))
	}
	for id := range resolution.excludedID {
		lines = append(lines, fmt.Sprintf("- Excluded by a higher-rank request: %s must not be in the session and must not be mentioned in the summary or copy as part of it.", id))
	}
	for muscle := range resolution.excludedMuscles {
		lines = append(lines, fmt.Sprintf("- Excluded muscle: no %s work in this session.", muscle))
	}
	if len(patterns) > 0 {
		// the duplicate-heavy-pattern drop (cycle 056): stated
		// where selection and load can honor it, instead of
		// removing the second station after programming and
		// leaving its partner alone in a broken block.
		lines = append(lines, "- A contraindicated pattern is in force: "+
			"never place two compound weighted exercises that share a "+
			"movement pattern in the same work block. A pinned heavy "+
			"station counts as the first of its pattern, and the "+
			"non-pin second station is removed deterministically, "+
			"leaving its partner alone in a block outside the "+
			"effective shape. Pair each heavy compound station with "+
			"a partner of a different movement pattern, an isolation "+
			"exercise, or an unweighted exercise, and select enough "+
			"such partners for every block.")
	}
	return strings.Join(lines, "\n") + "\n"
}

// enforceSoftPinSelection restores pins the selection node dropped:
// an opener takes the first work slot (outside the slot budget), a
// named exercise takes a slot inside it, replacing the last
// non-pin work exercise at the cap. Every repair records the
// selection as the opponent the prompt beat.
func enforceSoftPinSelection(selection *pipeline.ExerciseSelection, resolution elementResolution, slotCount int) []pipeline.ConflictRecord {
	if selection == nil || (len(resolution.pins) == 0 && len(resolution.excludedID) == 0 && len(resolution.excludedMuscles) == 0) {
		return nil
	}
	pinIDs := resolution.pinIDs()
	selected := make(map[string]bool, len(selection.Exercises))
	workCount := 0
	for _, sel := range selection.Exercises {
		selected[sel.ExerciseID] = true
		if sel.Phase == "work" {
			workCount++
		}
	}
	var records []pipeline.ConflictRecord
	for _, pin := range resolution.pins {
		if selected[pin.exercise.ID] {
			continue
		}
		entry := pipeline.SelectedExercise{
			ExerciseID: pin.exercise.ID,
			Rationale:  "explicit element from the " + pin.element.Source + " prompt",
			Phase:      "work",
		}
		if pin.element.Kind == "opener" {
			// first work slot, ahead of the selected work.
			at := len(selection.Exercises)
			for i, sel := range selection.Exercises {
				if sel.Phase == "work" {
					at = i
					break
				}
			}
			selection.Exercises = append(selection.Exercises, pipeline.SelectedExercise{})
			copy(selection.Exercises[at+1:], selection.Exercises[at:])
			selection.Exercises[at] = entry
			workCount++
		} else if slotCount > 0 && workCount >= slotCount {
			replaced := false
			for i := len(selection.Exercises) - 1; i >= 0; i-- {
				sel := selection.Exercises[i]
				if sel.Phase == "work" && !pinIDs[sel.ExerciseID] {
					selection.Exercises[i] = entry
					replaced = true
					break
				}
			}
			if !replaced {
				selection.Exercises = append(selection.Exercises, entry)
				workCount++
			}
		} else {
			selection.Exercises = append(selection.Exercises, entry)
			workCount++
		}
		selected[pin.exercise.ID] = true
		records = append(records, pipeline.ConflictRecord{
			Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
			Rank: pin.element.Rank, Opponent: "selection", Winner: "prompt",
			Reason:     "the selection left the explicit element out; the prompt wins",
			ExerciseID: pin.exercise.ID,
		})
	}
	// a restored pin is selected by definition; its exclusion entry
	// goes, and an excluded exercise never stays selected.
	kept := selection.Excluded[:0]
	for _, excluded := range selection.Excluded {
		if pinIDs[excluded.ExerciseID] && selected[excluded.ExerciseID] {
			continue
		}
		kept = append(kept, excluded)
	}
	selection.Excluded = kept
	if len(resolution.excludedID) > 0 || len(resolution.excludedMuscles) > 0 {
		keptExercises := selection.Exercises[:0]
		for _, sel := range selection.Exercises {
			if sel.Phase == "work" && resolution.excludedExercise(sel.ExerciseID) && !pinIDs[sel.ExerciseID] {
				continue
			}
			keptExercises = append(keptExercises, sel)
		}
		selection.Exercises = keptExercises
	}
	return records
}

// contraindicationConflicts records every pin that meets a
// contraindicated pattern or the avoid-list: the filter yields to
// the explicit element, and the yield is never silent.
func contraindicationConflicts(resolution elementResolution, patterns, avoid []string) []pipeline.ConflictRecord {
	avoidSet := make(map[string]bool, len(avoid))
	for _, id := range avoid {
		avoidSet[id] = true
	}
	var records []pipeline.ConflictRecord
	for _, pin := range resolution.pins {
		if matchesContraindicatedPattern(pin.exercise, patterns) || avoidSet[pin.exercise.ID] {
			reason := "explicit request prevails over the contraindication; prudent load, risk named in the copy"
			if pin.element.WeightKg > 0 &&
				matchesContraindicatedPattern(pin.exercise, patterns) {
				// the stated dose is withheld, not forced
				// (cycle 085): the bubble names both halves.
				reason = fmt.Sprintf(
					"explicit request prevails over the contraindication; the stated %gkg dose is withheld for a prudent load, risk named in the copy",
					pin.element.WeightKg)
			}
			records = append(records, pipeline.ConflictRecord{
				Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
				Rank: pin.element.Rank, Opponent: "contraindication filter", Winner: "prompt",
				Reason:     reason,
				ExerciseID: pin.exercise.ID,
			})
		}
	}
	return records
}

// typeFilterConflicts records every pin whose Type the pick-type
// step did not choose: the pin survived the pool filter, recorded.
func typeFilterConflicts(resolution elementResolution, chosenType string) []pipeline.ConflictRecord {
	if chosenType == "" {
		return nil
	}
	var records []pipeline.ConflictRecord
	for _, pin := range resolution.pins {
		if pin.exercise.Type != "" && pin.exercise.Type != chosenType {
			records = append(records, pipeline.ConflictRecord{
				Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
				Rank: pin.element.Rank, Opponent: "type filter", Winner: "prompt",
				Reason:     "the explicit element survives the Type pool filter",
				ExerciseID: pin.exercise.ID,
			})
		}
	}
	return records
}

// enforceSoftPinLoad guarantees the pins in the programmed load: an
// opener opens the work routine as its own block at the asked
// minutes, a named exercise the load dropped is re-added. The
// model placed the session; this repair only restores what the
// prompt explicitly asked for.
func enforceSoftPinLoad(load *pipeline.LoadProgramming, resolution elementResolution, guard survivalGuard) ([]pipeline.ConflictRecord, []pipeline.SurvivalRecord) {
	if load == nil || (len(resolution.pins) == 0 && len(resolution.excludedID) == 0 && len(resolution.excludedMuscles) == 0) {
		return nil, nil
	}
	var records []pipeline.ConflictRecord
	var survivals []pipeline.SurvivalRecord
	for _, pin := range resolution.pins {
		if pin.element.Kind == "opener" {
			if openerPreservesDose(pin) && !loadHasExercise(load, pin.exercise.ID) {
				// the load dropped a no-minutes or reps
				// opener (cycle 069): survival restores
				// it at a priced dose under the guard,
				// as a named pin, then placement moves
				// it first. A loadable opener without a
				// target is refused and recorded, never
				// appended weightless or as an invented
				// duration bout.
				var survival pipeline.SurvivalRecord
				*load, survival = appendSurvivalBlock(*load, "", pin.exercise, pin.exercise.Mode, 2, guard)
				survivals = append(survivals, survival)
				if survival.Kind != "appended" {
					records = append(records, pipeline.ConflictRecord{
						Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
						Rank: pin.element.Rank, Opponent: "load", Winner: "load",
						Reason:     "the explicit element could not be restored with a valid dose: " + survival.Note,
						ExerciseID: pin.exercise.ID,
					})
					continue
				}
				placeOpener(load, pin)
				records = append(records, pipeline.ConflictRecord{
					Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
					Rank: pin.element.Rank, Opponent: "load", Winner: "prompt",
					Reason:     "the load dropped the explicit element; the prompt wins",
					ExerciseID: pin.exercise.ID,
				})
				continue
			}
			if placeOpener(load, pin) {
				records = append(records, pipeline.ConflictRecord{
					Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
					Rank: pin.element.Rank, Opponent: "load", Winner: "prompt",
					Reason:     "the load displaced the opener; the prompt wins",
					ExerciseID: pin.exercise.ID,
				})
			}
			continue
		}
		if loadHasExercise(load, pin.exercise.ID) {
			continue
		}
		repeats := 2
		mode := pin.exercise.Mode
		if pin.element.Minutes > 0 {
			// the asked minutes are one continuous bout, never
			// a short duration multiplied by repeats.
			mode = "duration"
			repeats = 1
		}
		// the pin wins over the contraindication (keepIDs), but
		// dose validity still applies (cycle 050): a loadable pin
		// without a load target is refused and recorded, never
		// appended weightless.
		var survival pipeline.SurvivalRecord
		*load, survival = appendSurvivalBlock(*load, "", pin.exercise, mode, repeats, guard)
		if survival.Kind == "appended" && mode == "duration" {
			for i := range load.Routines {
				if load.Routines[i].Type != "work" || len(load.Routines[i].Blocks) == 0 {
					continue
				}
				last := &load.Routines[i].Blocks[len(load.Routines[i].Blocks)-1]
				if len(last.Activities) > 0 && last.Activities[0].ExerciseID == pin.exercise.ID {
					if pin.element.Minutes > 0 {
						last.Activities[0].Duration = pin.element.Minutes * 60
					} else {
						last.Activities[0].Duration = 40
					}
				}
			}
		}
		survivals = append(survivals, survival)
		if survival.Kind != "appended" {
			records = append(records, pipeline.ConflictRecord{
				Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
				Rank: pin.element.Rank, Opponent: "load", Winner: "load",
				Reason:     "the explicit element could not be restored with a valid dose: " + survival.Note,
				ExerciseID: pin.exercise.ID,
			})
			continue
		}
		records = append(records, pipeline.ConflictRecord{
			Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
			Rank: pin.element.Rank, Opponent: "load", Winner: "prompt",
			Reason:     "the load dropped the explicit element; the prompt wins",
			ExerciseID: pin.exercise.ID,
		})
	}
	// an excluded exercise never survives the load either.
	if len(resolution.excludedID) > 0 || len(resolution.excludedMuscles) > 0 {
		pinIDs := resolution.pinIDs()
		for i := range load.Routines {
			if load.Routines[i].Type != "work" {
				continue
			}
			for j := range load.Routines[i].Blocks {
				acts := load.Routines[i].Blocks[j].Activities[:0]
				for _, act := range load.Routines[i].Blocks[j].Activities {
					if resolution.excludedExercise(act.ExerciseID) && !pinIDs[act.ExerciseID] {
						continue
					}
					acts = append(acts, act)
				}
				load.Routines[i].Blocks[j].Activities = acts
			}
		}
	}
	return records, survivals
}

func loadHasExercise(load *pipeline.LoadProgramming, exerciseID string) bool {
	for _, routine := range load.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, act := range block.Activities {
				if act.ExerciseID == exerciseID {
					return true
				}
			}
		}
	}
	return false
}

func appendWorkBlock(load *pipeline.LoadProgramming, block pipeline.ProgrammedBlock) {
	for i := range load.Routines {
		if load.Routines[i].Type == "work" {
			load.Routines[i].Blocks = append(load.Routines[i].Blocks, block)
			return
		}
	}
	load.Routines = append(load.Routines, pipeline.ProgrammedRoutine{
		Type: "work", Blocks: []pipeline.ProgrammedBlock{block},
	})
}

// openerPreservesDose reports whether the opener keeps its
// programmed dose instead of becoming a duration bout: no
// minutes were asked, or the exercise is reps-mode and asked
// minutes cannot convert it (cycle 069). Asked minutes on a
// duration or either-mode exercise are the continuous bout.
func openerPreservesDose(pin softPin) bool {
	return pin.element.Minutes <= 0 || pin.exercise.Mode == "reps"
}

// placeOpener puts the opener first in the work routine as its own
// block, extracting it from wherever the load put it. Asked
// minutes on a non-reps exercise place one continuous bout; a
// preserved opener moves with its programmed activity, repeats,
// and block rest unchanged. It reports whether a repair was
// needed.
func placeOpener(load *pipeline.LoadProgramming, pin softPin) bool {
	preserved := openerPreservesDose(pin)
	seconds := pin.element.Minutes * 60
	// already first and alone, at the asked duration for a
	// bout: nothing to do.
	for _, routine := range load.Routines {
		if routine.Type != "work" || len(routine.Blocks) == 0 {
			continue
		}
		first := routine.Blocks[0]
		if len(first.Activities) == 1 &&
			first.Activities[0].ExerciseID == pin.exercise.ID &&
			(preserved || (first.Repeats == 1 && first.Activities[0].Duration == seconds)) {
			return false
		}
		break
	}
	var extracted *pipeline.ProgrammedBlock
	for i := range load.Routines {
		for j := range load.Routines[i].Blocks {
			block := load.Routines[i].Blocks[j]
			acts := block.Activities[:0]
			for _, act := range block.Activities {
				if act.ExerciseID != pin.exercise.ID {
					acts = append(acts, act)
					continue
				}
				if extracted == nil && load.Routines[i].Type == "work" {
					// the first work occurrence carries
					// the programmed dose and repeats.
					extracted = &pipeline.ProgrammedBlock{
						Activities: []pipeline.ProgrammedActivity{act},
						Repeats:    block.Repeats,
						Rest:       block.Rest,
					}
				}
			}
			load.Routines[i].Blocks[j].Activities = acts
		}
		blocks := load.Routines[i].Blocks[:0]
		for _, block := range load.Routines[i].Blocks {
			if len(block.Activities) > 0 {
				blocks = append(blocks, block)
			}
		}
		load.Routines[i].Blocks = blocks
	}
	opener := pipeline.ProgrammedBlock{
		Activities: []pipeline.ProgrammedActivity{{
			ExerciseID: pin.exercise.ID, Duration: seconds,
		}},
		Repeats: 1,
	}
	if preserved && extracted != nil {
		opener = *extracted
	}
	for i := range load.Routines {
		if load.Routines[i].Type == "work" {
			load.Routines[i].Blocks = append([]pipeline.ProgrammedBlock{opener}, load.Routines[i].Blocks...)
			return true
		}
	}
	load.Routines = append([]pipeline.ProgrammedRoutine{{
		Type: "work", Blocks: []pipeline.ProgrammedBlock{opener},
	}}, load.Routines...)
	return true
}

// restoreOpenerDuration re-pins the opener block after the duration
// scaler ran: the opener minutes are the user's explicit ask, so
// the scaler moves the work around them, never the opener itself.
// The remaining blocks rebalance toward the target. The shared
// parameterized form is restoreOpenerArtifact (finalize.go).
func restoreOpenerDuration(training *model.Training, resolution elementResolution, targetMinutes int) {
	openerMinutes := make(map[string]int)
	openerModes := make(map[string]string)
	for _, pin := range resolution.pins {
		if pin.element.Kind == "opener" {
			openerMinutes[pin.exercise.ID] = pin.element.Minutes
			openerModes[pin.exercise.ID] = pin.exercise.Mode
		}
	}
	restoreOpenerArtifact(training, openerMinutes, openerModes, resolution.pinIDs(), targetMinutes)
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// conflictCopyLine renders the conflict records as the one
// why-trail line the copy carries (R5): every element that met an
// opponent is named with who won and why, so no win is silent. The
// creative node receives it as a decision reason; the DAG also
// appends it deterministically when the model's copy omitted the
// element, the same guarantee explicit-program cautions rely on.
func conflictCopyLine(records []pipeline.ConflictRecord, language string) string {
	if len(records) == 0 {
		return ""
	}
	seen := make(map[string]bool)
	var parts []string
	for _, record := range records {
		key := record.Element + "|" + record.Opponent + "|" + record.Winner
		if seen[key] {
			continue
		}
		seen[key] = true
		parts = append(parts, conflictSentence(record, language))
	}
	return strings.Join(parts, " ")
}

// conflictDisplayName renders the element in the user's own
// words when extraction quoted them (cycle 041); the canonical
// catalog name is the fallback, never the first choice in copy
// written in another language.
func conflictDisplayName(record pipeline.ConflictRecord) string {
	if record.Mention != "" {
		return record.Mention
	}
	return record.Element
}

// conflictSentence renders one record for the copy. Dispatch is
// on kind and winner before opponent (cycle 041): an exclusion
// stays out, a filter win stays out, and the internal Reason
// never reaches the user — it is trajectory and judge data, in
// internal English, whatever the copy language.
func conflictSentence(record pipeline.ConflictRecord, language string) string {
	italian := strings.HasPrefix(strings.ToLower(language), "it")
	name := conflictDisplayName(record)
	switch {
	case record.Kind == "cap":
		if italian {
			return fmt.Sprintf("Il massimo che hai chiesto (%s) prevale sulla metodologia.", name)
		}
		return fmt.Sprintf("The maximum you asked for (%s) prevails over the methodology.", name)
	case record.Kind == "exclusion":
		if italian {
			return fmt.Sprintf("%s resta fuori come hai chiesto.", name)
		}
		return fmt.Sprintf("%s stays out as you asked.", name)
	case record.Opponent == "equipment" && record.Winner == "prompt":
		// kept despite missing equipment (cycle 083): the
		// explicit choice bubbles up with the missing items
		// named, attributed to the user's ask.
		missing := strings.Join(record.MissingEquipment, ", ")
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s: resta anche se manca %s.", name, missing)
		}
		return fmt.Sprintf("You explicitly asked for %s: it stays even though %s is missing here.", name, missing)
	case record.Winner == "hard_floor" && record.Opponent == "equipment" &&
		len(record.MissingEquipment) > 0 && record.ReplacementName != "":
		// substituted for missing equipment (cycle 083):
		// the missing items and the replacement are named,
		// and the choice is the engine's on the gym
		// prompt's standing instruction, never today's ask.
		missing := strings.Join(record.MissingEquipment, ", ")
		if italian {
			return fmt.Sprintf("%s non è disponibile qui (manca %s): sostituito con %s, scelta dell'engine su indicazione della palestra.", name, missing, record.ReplacementName)
		}
		return fmt.Sprintf("%s is not available here (%s missing): replaced by %s, an engine choice on the gym prompt's standing instruction.", name, missing, record.ReplacementName)
	case record.Winner == "hard_floor":
		if italian {
			return fmt.Sprintf("%s non è disponibile qui.", name)
		}
		return fmt.Sprintf("%s is not available here.", name)
	case record.Opponent == "higher-rank element" && record.Winner == "filter":
		// a demoted second opener: it lost the first slot and
		// stays in the session as a named exercise.
		if italian {
			return fmt.Sprintf("%s resta in sessione come esercizio, non in apertura.", name)
		}
		return fmt.Sprintf("%s stays in the session as an exercise, not as the opener.", name)
	case record.Winner == "filter" || record.Opponent == "higher-rank element":
		if italian {
			return fmt.Sprintf("%s resta fuori: la richiesta di oggi prevale sull'indicazione della palestra.", name)
		}
		return fmt.Sprintf("%s stays out: today's request outranks the gym prompt.", name)
	case record.Opponent == "contraindication filter":
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s nonostante la controindicazione: resta in sessione con carico prudente e moderato, con cautela.", name)
		}
		return fmt.Sprintf("You explicitly asked for %s despite the contraindication and the declared pain risk: it stays in the session with a prudent, moderate load, approached with care.", name)
	case record.Opponent == "still-sore rest":
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s nonostante la dichiarazione di indolenzimento: resta in sessione come hai chiesto.", name)
		}
		return fmt.Sprintf("You explicitly asked for %s despite declaring it still sore: it stays in the session as you asked.", name)
	case record.Opponent == "recent-load rest":
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s nonostante il carico recente: resta in sessione come hai chiesto.", name)
		}
		return fmt.Sprintf("You explicitly asked for %s despite the recent load: it stays in the session as you asked.", name)
	case record.Opponent == "joint pain":
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s nonostante il dolore articolare segnalato: resta in sessione con carico prudente e moderato, con cautela.", name)
		}
		return fmt.Sprintf("You explicitly asked for %s despite the reported joint pain: it stays in the session with a prudent, moderate load, approached with care.", name)
	default:
		if italian {
			// the opponent renders in the copy language, never
			// as the raw internal label.
			opponent := map[string]string{
				"recovery":             "il recupero",
				"coverage threshold":   "la soglia di copertura",
				"methodology":          "la metodologia",
				"exclusive subset":     "il sottoinsieme esclusivo",
				"duration budget":      "il budget di durata",
				"coverage reservation": "la prenotazione di copertura",
				"type filter":          "il filtro sul tipo",
				"equipment":            "l'attrezzatura disponibile",
				"selection":            "la selezione",
				"load":                 "la programmazione",
			}[record.Opponent]
			if opponent == "" {
				return fmt.Sprintf("%s resta in sessione come hai chiesto.", name)
			}
			return fmt.Sprintf("%s resta in sessione come hai chiesto, nonostante %s.", name, opponent)
		}
		return fmt.Sprintf("%s stays in the session as you asked, despite the %s.", name, record.Opponent)
	}
}

// enrichConflictRecords fills the mention and muscle identity
// of every record from the element it names (cycle 041), so
// copy renders the user's words and reconciliation can verify
// muscle claims. Records that already carry them stand.
func enrichConflictRecords(records []pipeline.ConflictRecord, elements []pipeline.ExplicitElement) []pipeline.ConflictRecord {
	byKey := make(map[string]pipeline.ExplicitElement, len(elements))
	for _, element := range elements {
		byKey[element.Kind+":"+element.Name] = element
	}
	for i := range records {
		element, known := byKey[records[i].Kind+":"+records[i].Element]
		if !known {
			continue
		}
		if records[i].Mention == "" {
			records[i].Mention = element.Mention
		}
		if records[i].Muscle == "" {
			records[i].Muscle = element.Muscle
		}
	}
	return records
}

// reconcileConflictsForCopy drops presence records the final
// program does not contain (cycle 041): records are created
// before the program exists, and a claim the load, the filters,
// or cleanup removed must not narrate as present. Absence
// records (exclusions, hard floors, filter wins) stand: they
// claim the element is out, which the program confirms.
// Extraction over canonical IDs and muscles only, the same
// precedent as applied-progressions.
func reconcileConflictsForCopy(
	records []pipeline.ConflictRecord,
	load pipeline.LoadProgramming,
	byID map[string]model.Exercise,
	methodologyID string,
) []pipeline.ConflictRecord {
	programmed := make(map[string]bool)
	coveredMuscles := make(map[string]bool)
	for _, routine := range load.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				programmed[activity.ExerciseID] = true
				if ex, known := byID[activity.ExerciseID]; known {
					for _, muscle := range primaryMusclesOf(ex) {
						coveredMuscles[muscle] = true
					}
				}
			}
		}
	}
	kept := records[:0]
	for _, record := range records {
		if record.Kind == "exclusion" || record.Winner == "hard_floor" ||
			record.Winner == "filter" || record.Opponent == "higher-rank element" {
			kept = append(kept, record)
			continue
		}
		switch {
		case record.Kind == "cap":
			// a cap conflict claims the asked maximum stands
			// (cycle 052); the gate verified it against the
			// final program, so the declaration stands.
			kept = append(kept, record)
		case record.ExerciseID != "":
			if programmed[record.ExerciseID] {
				kept = append(kept, record)
			}
		case record.Kind == "muscle":
			muscle := record.Muscle
			if muscle == "" {
				muscle = record.Element
			}
			if coveredMuscles[muscle] {
				kept = append(kept, record)
			}
		case record.Kind == "methodology":
			if record.Element == methodologyID {
				kept = append(kept, record)
			}
		default:
			// an unverifiable presence claim does not reach
			// the copy: silence over invention.
		}
	}
	return kept
}

// elementContextConflicts records the opponents muscle and
// methodology elements meet outside the exercise filters: the
// coverage threshold a muscle-only ask deactivates, the duration
// budget a strength ask spends on rests, the recovery a recently
// trained muscle would claim, and the reservation a never-muscle
// exclusion overrules. The prompt wins each, recorded.
func elementContextConflicts(req TrainingGenerationRequest, resolution elementResolution) []pipeline.ConflictRecord {
	recentMuscles := make(map[string]bool)
	poolByID := make(map[string]model.Exercise, len(req.WorkExercises))
	for _, ex := range req.WorkExercises {
		poolByID[ex.ID] = ex
	}
	for _, training := range req.RecentTrainings {
		for _, routine := range training.Routines {
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					if ex, ok := poolByID[activity.ExerciseID]; ok {
						for _, muscle := range ex.PrimaryMuscles {
							recentMuscles[muscle] = true
						}
						if len(ex.PrimaryMuscles) == 0 && len(ex.Muscles) > 0 {
							recentMuscles[ex.Muscles[0]] = true
						}
					}
				}
			}
		}
	}
	var records []pipeline.ConflictRecord
	for _, element := range resolution.elements {
		switch {
		case element.Kind == "muscle" && element.OnlyAsk:
			records = append(records, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "coverage threshold", Winner: "prompt",
				Reason: "the explicit muscle focus deactivates the soft coverage threshold",
			})
		case element.Kind == "muscle" && recentMuscles[element.Muscle]:
			records = append(records, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "recovery", Winner: "prompt",
				Reason: "the explicit muscle ask prevails over recent training of the same muscle",
			})
		case element.Kind == "exclusion" && element.Muscle != "" &&
			element.ExerciseID == "" && element.EquipmentID == "" && element.Pattern == "":
			// muscle-only exclusions only (cycle 041): a named
			// exercise exclusion carries its primary muscle as
			// correlation data, and recording it here rendered
			// the banned exercise as present in the copy.
			records = append(records, pipeline.ConflictRecord{
				Element: element.Name, Mention: element.Mention, Muscle: element.Muscle,
				Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "coverage reservation", Winner: "prompt",
				Reason: "the explicit exclusion overrules the coverage reservation",
			})
		case element.Kind == "methodology" && element.Methodology == "strength" && req.Duration > 0 && req.Duration <= 20:
			records = append(records, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "duration budget", Winner: "prompt",
				Reason: "strength with long rests in a short session: fewer sets, the trade-off is recorded",
			})
		}
	}
	return records
}

// openerSlot is 1 when an opener pin holds a slot outside the
// priced-slot budget, else 0.
func openerSlot(resolution elementResolution) int {
	for _, pin := range resolution.pins {
		if pin.element.Kind == "opener" {
			return 1
		}
	}
	return 0
}
