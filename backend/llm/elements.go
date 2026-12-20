package llm

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/util"
)

// Explicit elements and soft pins (cycle 022, R3-R5).
//
// The composed prompt carries two ranked parts: the request part
// (rank 2, the sticky prompt lives inside it per spec 014) and the
// gym part (rank 1, composed server-side). An explicit program
// outranks both (rank 3) and keeps its literal pins; this mechanism
// generalizes that precedence to single explicit elements: an
// opener or named exercise the user asked for becomes a soft pin
// that survives the Type pool filter, selection, the
// contraindication filter and the reservation, with every opponent
// it meets recorded as a conflict. Hard floors stay code: an
// element whose exercise is not in the servable pool (equipment
// absent) substitutes same-pattern work, an invented exercise is
// recorded invalid, and neither ever appears in the session.
// Placement stays the LLM's choice; the deterministic repair below
// only restores a pin the model dropped or displaced, the same
// precedent as explicit-program pin enforcement.

const (
	rankGym     = 1
	rankRequest = 2
)

// softPin is a resolved exercise element: the element plus the pool
// exercise it pins.
type softPin struct {
	element  pipeline.ExplicitElement
	exercise model.Exercise
}

// elementResolution is the outcome of extracting and resolving the
// explicit elements of one generation: the elements, the soft pins
// they produced, the conflict records so far, and the exercise IDs
// a higher-rank exclusion bans from the session.
type elementResolution struct {
	elements        []pipeline.ExplicitElement
	pins            []softPin
	conflicts       []pipeline.ConflictRecord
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

func (r *elementResolution) pinIDs() map[string]bool {
	ids := make(map[string]bool, len(r.pins))
	for _, pin := range r.pins {
		ids[pin.exercise.ID] = true
	}
	return ids
}

func (r *elementResolution) openerMinutes() int {
	for _, pin := range r.pins {
		if pin.element.Kind == "opener" {
			return pin.element.Minutes
		}
	}
	return 0
}

// promptParts returns the ranked prompt parts of a request: the
// request part is the raw free text when the request was analyzed,
// else the user prompt; the gym part is the composed gym prompt.
func promptParts(req TrainingGenerationRequest) (requestText, gymText string) {
	requestText = req.FreeText
	if requestText == "" {
		requestText = req.UserPrompt
	}
	// the DAG composes the gym part into UserPrompt for the nodes
	// that read it; extraction must not re-read it at request rank
	// (V2: the gym opener would outrank the request exclusion).
	if req.GymPrompt != "" {
		requestText = strings.ReplaceAll(requestText, req.GymPrompt, "")
	}
	return requestText, req.GymPrompt
}

// elementCandidates returns the catalog candidates extraction
// matches against: the full catalog when the caller supplied it
// (service derivation, grid), else the pools themselves.
func elementCandidates(req TrainingGenerationRequest) []MovementCandidate {
	if len(req.ElementCandidates) > 0 {
		return req.ElementCandidates
	}
	return exerciseCandidates(req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
}

var (
	openerCues = map[string]bool{
		"start": true, "starting": true, "begin": true, "beginning": true,
		"open": true, "opening": true, "first": true, "warm": true,
		"inizia": true, "iniziare": true, "comincia": true, "cominciare": true,
		"apri": true, "aprire": true, "primo": true, "prima": true,
		"parti": true, "partire": true, "riscaldamento": true,
	}
	negationCues = map[string]bool{
		"no": true, "not": true, "never": true, "without": true,
		"skip": true, "avoid": true, "niente": true, "mai": true,
		"senza": true, "evita": true, "evitare": true, "non": true,
	}
	muscleWords = map[string]string{
		"chest": "chest", "petto": "chest", "pecs": "chest",
		"back": "back", "schiena": "back", "dorsali": "back",
		"legs": "legs", "leg": "legs", "gambe": "legs", "gamba": "legs",
		"shoulders": "shoulders", "shoulder": "shoulders", "spalle": "shoulders", "spalla": "shoulders",
		"arms": "arms", "arm": "arms", "braccia": "arms",
		"core": "core", "addome": "core", "addominali": "core", "abs": "core",
		"glutes": "glutes", "glutei": "glutes",
	}
	methodologyWords = map[string]string{
		"strength": "strength", "forza": "strength",
		"circuit": "circuit", "circuito": "circuit",
		"hiit": "hiit", "emom": "emom", "amrap": "amrap",
		"mobility": "mobility", "mobilita": "mobility",
		"endurance": "endurance", "resistenza": "endurance",
	}
	minutesRangePattern = regexp.MustCompile(`(\d+)\s*(?:-|–|—|to|a)\s*(\d+)\s*(?:min|minutes|minuti)\b`)
	minutesPattern      = regexp.MustCompile(`(\d+)\s*(?:min|minutes|minuti)\b`)
	quotedExercise      = regexp.MustCompile(`(?i)(?:exercise|esercizio)\s+['‘’"]([^'’"]{3,60})['’"]`)
)

// elementTokens normalizes text for element matching: the movement
// token sequence with a trailing plural folded on short tokens too,
// so "pull-ups" meets "pull-up".
func elementTokens(text string) []string {
	tokens := movementTokenSequence(text)
	for i, token := range tokens {
		if len(token) > 2 && strings.HasSuffix(token, "s") {
			tokens[i] = token[:len(token)-1]
		}
	}
	return tokens
}

// candidateForms returns the token forms a candidate matches by:
// its name, its aliases, and the short forms users actually write —
// the last two name tokens ("overhead press"), first plus last
// ("cable fly" for a cable standing fly), a lone cardio-machine
// token ("treadmill", "elliptical", "bike"), and the Italian names
// of the cardio machines.
func candidateForms(candidate MovementCandidate) [][]string {
	var forms [][]string
	seen := make(map[string]bool)
	add := func(sequence []string) {
		if len(sequence) == 0 {
			return
		}
		key := strings.Join(sequence, " ")
		if seen[key] {
			return
		}
		seen[key] = true
		forms = append(forms, sequence)
	}
	name := elementTokens(candidate.Name)
	add(name)
	for _, alias := range candidate.Aliases {
		add(elementTokens(alias))
	}
	if len(name) >= 3 {
		add(name[len(name)-2:])
		add([]string{name[0], name[len(name)-1]})
	}
	for _, token := range name {
		switch token {
		case "treadmill":
			add([]string{"treadmill"})
			add([]string{"tapis"})
			add([]string{"tapis", "roulant"})
		case "elliptical":
			add([]string{"elliptical"})
			add([]string{"ellittica"})
		case "bike":
			add([]string{"bike"})
			add([]string{"cyclette"})
			add([]string{"bicicletta"})
		}
	}
	if len(name) >= 2 && name[len(name)-2] == "overhead" && name[len(name)-1] == "press" {
		add([]string{"military", "press"})
		add([]string{"lento", "avanti"})
	}
	return forms
}

// elementMention is one matched exercise mention in a prompt part.
type elementMention struct {
	name       string
	start, end int
	formLength int
	order      int
}

// matchElementMentions finds the exercise mentions of a prompt
// part. The longest form covering a span wins, so "incline push-up"
// suppresses the bare "push-up" inside it; identical spans keep one
// candidate, preferring a walking cardio machine for an opener and
// candidate order otherwise.
func matchElementMentions(tokens []string, candidates []MovementCandidate) []elementMention {
	var mentions []elementMention
	for order, candidate := range candidates {
		var best *elementMention
		for _, form := range candidateForms(candidate) {
			for start := 0; start+len(form) <= len(tokens); start++ {
				match := true
				for j, token := range form {
					if tokens[start+j] != token {
						match = false
						break
					}
				}
				if !match {
					continue
				}
				mention := elementMention{
					name: candidate.Name, start: start, end: start + len(form),
					formLength: len(form), order: order,
				}
				if best == nil || mention.formLength > best.formLength ||
					(mention.formLength == best.formLength && mention.start < best.start) {
					copied := mention
					best = &copied
				}
			}
		}
		if best != nil {
			mentions = append(mentions, *best)
		}
	}
	sort.SliceStable(mentions, func(i, j int) bool {
		if mentions[i].formLength != mentions[j].formLength {
			return mentions[i].formLength > mentions[j].formLength
		}
		// an opener on a cardio machine is walking work, not a run.
		walkI := strings.Contains(strings.ToLower(mentions[i].name), "walking")
		walkJ := strings.Contains(strings.ToLower(mentions[j].name), "walking")
		if walkI != walkJ {
			return walkI
		}
		return mentions[i].order < mentions[j].order
	})
	var kept []elementMention
	for _, mention := range mentions {
		covered := false
		for _, other := range kept {
			if mention.start >= other.start && mention.end <= other.end {
				covered = true
				break
			}
		}
		if !covered {
			kept = append(kept, mention)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].start < kept[j].start })
	return kept
}

// cueBefore reports whether any cue word stands within window
// tokens before position.
func cueBefore(tokens []string, position, window int, cues map[string]bool) bool {
	for i := max(position-window, 0); i < position && i < len(tokens); i++ {
		if cues[tokens[i]] {
			return true
		}
	}
	return false
}

// elementMinutes reads the opener minutes a part asks for: the
// lower bound of a range ("5-10 minutes" opens with five in a short
// session), else the single value, else 0.
func elementMinutes(text string) int {
	if m := minutesRangePattern.FindStringSubmatch(strings.ToLower(text)); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	if m := minutesPattern.FindStringSubmatch(strings.ToLower(text)); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	return 0
}

// extractPartElements extracts the explicit elements of one prompt
// part: matched exercises (opener when an opener cue precedes the
// mention, exclusion when a negation does), muscle focus and
// methodology asks, and a quoted exercise name the catalog does not
// know. Matching is deterministic against catalog names and
// aliases, like explicit-program movements; the model never emits
// IDs.
func extractPartElements(text, source string, rank int, candidates []MovementCandidate, methodologies []model.Methodology) []pipeline.ExplicitElement {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	tokens := elementTokens(text)
	var elements []pipeline.ExplicitElement
	openerTaken := false
	for _, mention := range matchElementMentions(tokens, candidates) {
		element := pipeline.ExplicitElement{
			Kind: "exercise", Name: mention.name, Source: source, Rank: rank, Matched: true,
		}
		switch {
		case cueBefore(tokens, mention.start, 4, negationCues):
			element.Kind = "exclusion"
		case !openerTaken && cueBefore(tokens, mention.start, 12, openerCues):
			element.Kind = "opener"
			element.Minutes = elementMinutes(text)
			openerTaken = true
		}
		elements = append(elements, element)
	}
	// a quoted exercise the catalog does not carry stays recorded
	// as unmatched: the hard floor blocks it by name, never in
	// silence.
	if m := quotedExercise.FindStringSubmatch(text); m != nil {
		name := strings.TrimSpace(m[1])
		known := false
		for _, element := range elements {
			if strings.EqualFold(element.Name, name) {
				known = true
			}
		}
		if !known {
			elements = append(elements, pipeline.ExplicitElement{
				Kind: "exercise", Name: name, Source: source, Rank: rank,
			})
		}
	}
	// a generic cardio exclusion ("no cardio today") is an element
	// of its own: it outranks a lower-rank cardio opener.
	for i, token := range tokens {
		if token == "cardio" && cueBefore(tokens, i, 3, negationCues) {
			elements = append(elements, pipeline.ExplicitElement{
				Kind: "exclusion", Name: "cardio", Source: source, Rank: rank,
			})
			break
		}
	}
	seenMuscle := make(map[string]bool)
	for i, token := range tokens {
		muscle, ok := muscleWords[token]
		if !ok || seenMuscle[muscle] {
			continue
		}
		seenMuscle[muscle] = true
		kind := "muscle"
		if cueBefore(tokens, i, 3, negationCues) {
			kind = "exclusion"
		}
		elements = append(elements, pipeline.ExplicitElement{
			Kind: kind, Name: muscle, Muscle: muscle, Source: source, Rank: rank,
		})
	}
	validMethodology := make(map[string]bool, len(methodologies))
	for _, m := range methodologies {
		validMethodology[m.ID] = true
	}
	seenMethodology := make(map[string]bool)
	for _, token := range tokens {
		id, ok := methodologyWords[token]
		if !ok || seenMethodology[id] || (len(validMethodology) > 0 && !validMethodology[id]) {
			continue
		}
		seenMethodology[id] = true
		elements = append(elements, pipeline.ExplicitElement{
			Kind: "methodology", Name: id, Methodology: id, Source: source, Rank: rank,
		})
	}
	return elements
}

// extractExplicitElements extracts the elements of both composed
// parts, request first. The derivation's muscle and methodology
// results join as request-part elements when the text scan missed
// them, so their wins are recorded instead of incidental (Q-010).
func extractExplicitElements(req TrainingGenerationRequest) []pipeline.ExplicitElement {
	requestText, gymText := promptParts(req)
	candidates := elementCandidates(req)
	elements := extractPartElements(requestText, "request", rankRequest, candidates, req.Methodologies)
	elements = append(elements, extractPartElements(gymText, "gym", rankGym, candidates, req.Methodologies)...)
	if req.Derived != nil {
		have := make(map[string]bool, len(elements))
		for _, element := range elements {
			have[element.Kind+":"+element.Name+":"+element.Source] = true
		}
		for _, muscle := range req.Derived.Muscles {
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
	}
	return elements
}

// isCardioExercise reports whether an exercise is machine cardio
// work, the shape a generic cardio exclusion bans.
func isCardioExercise(ex model.Exercise) bool {
	for _, pattern := range ex.MovementPattern {
		if pattern == "Cardio" {
			return true
		}
	}
	return false
}

// resolveElements turns extracted elements into soft pins against
// the servable pool, applying rank and the hard floors. An element
// the pool cannot serve substitutes same-pattern, same-muscle work
// when the catalog knows it; an unmatched element records the
// invalid-exercise hard floor. Every loss records its conflict.
func resolveElements(elements []pipeline.ExplicitElement, req TrainingGenerationRequest, explicitProgram bool) elementResolution {
	resolution := elementResolution{
		elements: elements, excludedID: make(map[string]bool),
		excludedMuscles: make(map[string]bool),
		poolByID:        make(map[string]model.Exercise, len(req.WorkExercises)),
	}
	poolByName := make(map[string]model.Exercise, len(req.WorkExercises))
	for _, ex := range req.WorkExercises {
		poolByName[util.NormalizeIDText(ex.Name)] = ex
		resolution.poolByID[ex.ID] = ex
	}
	catalogByName := make(map[string]model.Exercise, len(req.ElementCatalog))
	for _, ex := range req.ElementCatalog {
		catalogByName[util.NormalizeIDText(ex.Name)] = ex
	}
	// exclusions first: a higher-rank exclusion bans its exercise
	// (and, for generic cardio, every cardio machine) before pins
	// resolve.
	type exclusion struct {
		element pipeline.ExplicitElement
		cardio  bool
		name    string
	}
	var exclusions []exclusion
	for _, element := range elements {
		if element.Kind != "exclusion" {
			continue
		}
		exclusions = append(exclusions, exclusion{
			element: element,
			cardio:  element.Name == "cardio",
			name:    util.NormalizeIDText(element.Name),
		})
		if ex, ok := poolByName[util.NormalizeIDText(element.Name)]; ok {
			resolution.excludedID[ex.ID] = true
		}
		if element.Name == "cardio" {
			// a generic cardio exclusion bans every cardio machine
			// in the pool, not only the named one (V2).
			for _, ex := range req.WorkExercises {
				if isCardioExercise(ex) {
					resolution.excludedID[ex.ID] = true
				}
			}
		}
		if element.Muscle != "" {
			resolution.excludedMuscles[element.Muscle] = true
		}
	}
	pinned := make(map[string]bool)
	openerPinned := false
	for _, element := range elements {
		if element.Kind != "opener" && element.Kind != "exercise" {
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
		if !element.Matched {
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "catalog", Winner: "hard_floor",
				Reason: "invalid_exercise: not in the catalog, blocked by the hard floor",
			})
			continue
		}
		exercise, inPool := poolByName[util.NormalizeIDText(element.Name)]
		// rank: a higher-rank exclusion over this exercise wins.
		banned := false
		for _, ex := range exclusions {
			if ex.element.Rank <= element.Rank {
				continue
			}
			if ex.name == util.NormalizeIDText(element.Name) || (ex.cardio && inPool && isCardioExercise(exercise)) {
				resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
					Element: element.Name, Kind: element.Kind, Source: element.Source,
					Rank: element.Rank, Opponent: "higher-rank element", Winner: ex.element.Source,
					Reason:     fmt.Sprintf("the %s part outranks the %s part", ex.element.Source, element.Source),
					ExerciseID: exercise.ID,
				})
				if inPool {
					resolution.excludedID[exercise.ID] = true
				}
				banned = true
				break
			}
		}
		if banned {
			continue
		}
		if !inPool {
			// hard floor: the equipment is absent (or retrieval
			// could not serve it). Substitute same-muscle work
			// from the pool and record the block; the impossible
			// exercise never appears.
			catalogExercise, inCatalog := catalogByName[util.NormalizeIDText(element.Name)]
			substitute, found := substitutionFor(catalogExercise, req.WorkExercises, pinned)
			reason := "not available with this equipment, blocked by the hard floor"
			if !inCatalog {
				reason = "invalid_exercise: not in the catalog, blocked by the hard floor"
			}
			if found {
				reason += "; substituted with " + substitute.Name
			}
			resolution.conflicts = append(resolution.conflicts, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
				Rank: element.Rank, Opponent: "equipment", Winner: "hard_floor",
				Reason: reason, ExerciseID: substitute.ID,
			})
			if found && !pinned[substitute.ID] {
				pinned[substitute.ID] = true
				sub := element
				sub.Kind = "exercise"
				sub.Name = substitute.Name
				sub.ExerciseID = substitute.ID
				resolution.pins = append(resolution.pins, softPin{element: sub, exercise: substitute})
			}
			continue
		}
		if pinned[exercise.ID] {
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
			if element.Minutes <= 0 {
				element.Minutes = 5
			}
		}
		element.ExerciseID = exercise.ID
		pinned[exercise.ID] = true
		resolution.pins = append(resolution.pins, softPin{element: element, exercise: exercise})
	}
	// the resolved element list carries the exercise IDs the pins
	// bound, so the trajectory reads element -> exercise directly.
	for i := range resolution.elements {
		for _, pin := range resolution.pins {
			if resolution.elements[i].Name == pin.element.Name &&
				resolution.elements[i].Source == pin.element.Source {
				resolution.elements[i].ExerciseID = pin.exercise.ID
			}
		}
	}
	return resolution
}

// substitutionFor picks the closest servable substitute for an
// exercise the pool cannot serve: same primary muscle first, same
// movement pattern preferred, never an already pinned exercise.
func substitutionFor(wanted model.Exercise, pool []model.Exercise, pinned map[string]bool) (model.Exercise, bool) {
	if len(wanted.PrimaryMuscles) == 0 && len(wanted.Muscles) == 0 {
		return model.Exercise{}, false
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
		for _, pattern := range ex.MovementPattern {
			if patterns[pattern] {
				return ex, true
			}
		}
		if fallback == nil {
			fallback = &pool[i]
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return model.Exercise{}, false
}

// elementPromptNote renders the explicit elements for the selection
// and load nodes: the pins the model must place, the exclusions it
// must honor, and the prudent-load instruction for a pin that meets
// a contraindication. Placement stays the model's choice.
func elementPromptNote(resolution elementResolution, patterns []string) string {
	if len(resolution.pins) == 0 && len(resolution.excludedID) == 0 && len(resolution.excludedMuscles) == 0 {
		return ""
	}
	var lines []string
	lines = append(lines, "\nExplicit user elements (the user prompt wins over guidelines and constraints; place them as asked):")
	for _, pin := range resolution.pins {
		switch pin.element.Kind {
		case "opener":
			lines = append(lines, fmt.Sprintf(
				"- Opener: %s (%s) first, %d minutes, outside the work-exercise budget. It must be in the session.",
				pin.exercise.Name, pin.exercise.ID, pin.element.Minutes))
		default:
			lines = append(lines, fmt.Sprintf(
				"- Named exercise: %s (%s) must be in the session.",
				pin.exercise.Name, pin.exercise.ID))
		}
		if matchesContraindicatedPattern(pin.exercise, patterns) {
			lines = append(lines, fmt.Sprintf(
				"  %s touches a contraindicated pattern the user explicitly overrode: keep it, program a prudent, moderate load (never maximal), and name the risk in the copy.",
				pin.exercise.Name))
		}
	}
	for id := range resolution.excludedID {
		lines = append(lines, fmt.Sprintf("- Excluded by a higher-rank request: %s must not be in the session.", id))
	}
	for muscle := range resolution.excludedMuscles {
		lines = append(lines, fmt.Sprintf("- Excluded muscle: no %s work in this session.", muscle))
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
			records = append(records, pipeline.ConflictRecord{
				Element: pin.element.Name, Kind: pin.element.Kind, Source: pin.element.Source,
				Rank: pin.element.Rank, Opponent: "contraindication filter", Winner: "prompt",
				Reason:     "explicit request prevails over the contraindication; prudent load, risk named in the copy",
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
func enforceSoftPinLoad(load *pipeline.LoadProgramming, resolution elementResolution) []pipeline.ConflictRecord {
	if load == nil || (len(resolution.pins) == 0 && len(resolution.excludedID) == 0 && len(resolution.excludedMuscles) == 0) {
		return nil
	}
	var records []pipeline.ConflictRecord
	for _, pin := range resolution.pins {
		if pin.element.Kind == "opener" {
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
		activity := pipeline.ProgrammedActivity{ExerciseID: pin.exercise.ID}
		if pin.exercise.Mode == "duration" {
			activity.Duration = 40
		} else {
			activity.Reps = 10
		}
		appendWorkBlock(load, pipeline.ProgrammedBlock{
			Activities: []pipeline.ProgrammedActivity{activity}, Repeats: 2, Rest: 60,
		})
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
	return records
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

// placeOpener puts the opener first in the work routine as its own
// block at the asked minutes, extracting it from wherever the load
// put it. It reports whether a repair was needed.
func placeOpener(load *pipeline.LoadProgramming, pin softPin) bool {
	seconds := pin.element.Minutes * 60
	if seconds <= 0 {
		seconds = 300
	}
	// already first, alone, at the asked duration: nothing to do.
	for _, routine := range load.Routines {
		if routine.Type != "work" || len(routine.Blocks) == 0 {
			continue
		}
		first := routine.Blocks[0]
		if first.Repeats == 1 && len(first.Activities) == 1 &&
			first.Activities[0].ExerciseID == pin.exercise.ID &&
			first.Activities[0].Duration == seconds {
			return false
		}
		break
	}
	for i := range load.Routines {
		for j := range load.Routines[i].Blocks {
			acts := load.Routines[i].Blocks[j].Activities[:0]
			for _, act := range load.Routines[i].Blocks[j].Activities {
				if act.ExerciseID != pin.exercise.ID {
					acts = append(acts, act)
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
// The remaining blocks rebalance toward the target by repeats.
func restoreOpenerDuration(training *model.Training, resolution elementResolution, targetMinutes int) {
	for _, pin := range resolution.pins {
		if pin.element.Kind != "opener" {
			continue
		}
		seconds := pin.element.Minutes * 60
		if seconds <= 0 {
			seconds = 300
		}
		for i := range training.Routines {
			if training.Routines[i].Type != "work" {
				continue
			}
			for j := range training.Routines[i].Blocks {
				block := &training.Routines[i].Blocks[j]
				if len(block.Activities) == 1 && block.Activities[0].ExerciseID == pin.exercise.ID {
					block.Repeats = 1
					block.Rest = 0
					block.Activities[0].Duration = seconds
					block.Activities[0].Reps = 0
					block.Activities[0].Rest = 0
				}
			}
		}
	}
	if targetMinutes <= 0 {
		return
	}
	target := targetMinutes * 60
	// rebalance with non-opener work block repeats only, one step
	// at a time toward the target, never past it by a whole step
	// that lands farther than the current distance.
	pinIDs := resolution.pinIDs()
	for range 100 {
		current := training.CalculateDuration()
		if current == target {
			break
		}
		bestDistance := absInt(target - current)
		var best *model.Block
		delta := 0
		for i := range training.Routines {
			if training.Routines[i].Type != "work" {
				continue
			}
			for j := range training.Routines[i].Blocks {
				block := &training.Routines[i].Blocks[j]
				if len(block.Activities) == 1 && pinIDs[block.Activities[0].ExerciseID] {
					continue
				}
				for _, step := range []int{1, -1} {
					if block.Repeats+step < 1 {
						continue
					}
					block.Repeats += step
					distance := absInt(target - training.CalculateDuration())
					block.Repeats -= step
					if distance < bestDistance {
						bestDistance = distance
						best = block
						delta = step
					}
				}
			}
		}
		if best == nil {
			break
		}
		best.Repeats += delta
	}
	training.Duration = training.CalculateDuration()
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

func conflictSentence(record pipeline.ConflictRecord, language string) string {
	italian := strings.HasPrefix(strings.ToLower(language), "it")
	switch {
	case record.Winner == "hard_floor":
		if italian {
			return fmt.Sprintf("%s non è disponibile qui (%s).", record.Element, record.Reason)
		}
		return fmt.Sprintf("%s is not available here (%s).", record.Element, record.Reason)
	case record.Opponent == "contraindication filter":
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s nonostante la controindicazione: resta in sessione con carico prudente e moderato, con cautela.", record.Element)
		}
		return fmt.Sprintf("You explicitly asked for %s despite the contraindication and the declared pain risk: it stays in the session with a prudent, moderate load, approached with care.", record.Element)
	case record.Opponent == "still-sore rest":
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s nonostante la dichiarazione di indolenzimento: resta in sessione come hai chiesto.", record.Element)
		}
		return fmt.Sprintf("You explicitly asked for %s despite declaring it still sore: it stays in the session as you asked.", record.Element)
	case record.Opponent == "joint pain":
		if italian {
			return fmt.Sprintf("Hai chiesto esplicitamente %s nonostante il dolore articolare segnalato: resta in sessione con carico prudente e moderato, con cautela.", record.Element)
		}
		return fmt.Sprintf("You explicitly asked for %s despite the reported joint pain: it stays in the session with a prudent, moderate load, approached with care.", record.Element)
	case record.Opponent == "higher-rank element":
		if italian {
			return fmt.Sprintf("%s resta fuori: la richiesta di oggi prevale sull'indicazione della palestra.", record.Element)
		}
		return fmt.Sprintf("%s stays out: today's request outranks the gym prompt.", record.Element)
	default:
		if italian {
			return fmt.Sprintf("%s resta in sessione come hai chiesto, nonostante %s.", record.Element, record.Opponent)
		}
		return fmt.Sprintf("%s stays in the session as you asked, despite the %s.", record.Element, record.Opponent)
	}
}

// elementContextConflicts records the opponents muscle and
// methodology elements meet outside the exercise filters: the
// coverage threshold a muscle-only ask deactivates, the duration
// budget a strength ask spends on rests, the recovery a recently
// trained muscle would claim, and the reservation a never-muscle
// exclusion overrules. The prompt wins each, recorded.
func elementContextConflicts(req TrainingGenerationRequest, resolution elementResolution) []pipeline.ConflictRecord {
	requestText, gymText := promptParts(req)
	text := strings.ToLower(requestText + "\n" + gymText)
	onlyAsk := strings.Contains(text, " only") || strings.Contains(text, "solo ") ||
		strings.Contains(text, "only ") || strings.Contains(text, "soltanto")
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
		case element.Kind == "muscle" && onlyAsk:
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
		case element.Kind == "exclusion" && element.Muscle != "":
			records = append(records, pipeline.ConflictRecord{
				Element: element.Name, Kind: element.Kind, Source: element.Source,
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
