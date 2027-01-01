package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/prompt"
	"github.com/streambinder/vigor/model"
)

// Explicit-element extraction and correlation.
//
// The data lives in knowledge (exercise, equipment, muscle and
// methodology alias rows in every language the catalog carries);
// extraction is the LLM's (it reads the two ranked prompt parts in
// whatever language they are written and quotes verbatim mentions,
// never IDs), correlation is RAG's (alias rows embedded per area,
// top candidates by cosine score), and interpretation of an
// ambiguous correlation is the decision model's. Code owns only
// the generic gates: mention provenance, the measured score
// threshold, and the hard floors downstream. No cue word, exercise
// name or language form is written in code.

// aliasScoreGate is the cosine threshold a mention candidate must
// clear to bind, measured on the production embedding model over
// ten languages: alias rows separate positives from hard negatives
// at 0.70 for equipment and muscles, and methodology aliases land
// positives at the same place. Exercise candidates come from the
// per-language exercise embeddings (cycle 027), whose longer texts
// separate at 0.58. Below the gate the mention stays unmatched
// and the hard floor records the true reason; it is never pinned
// on a guess.
const aliasScoreGate = 0.70

const exerciseScoreGate = 0.58

func scoreGate(area string) float64 {
	if area == "exercise" {
		return exerciseScoreGate
	}
	return aliasScoreGate
}

// aliasMargin is the score gap under which the top two distinct
// candidates are ambiguous and the decision model interprets the
// mention in its part context instead of code picking the argmax.
const aliasMargin = 0.05

// maxEquipmentServed bounds the ambiguity an equipment mention may
// carry and still name the work: station-like equipment serves a
// handful of catalog exercises, so naming it names the gentlest of
// them; implement-like equipment serves hundreds, so naming it is
// an equipment signal, recorded without a pin.
const maxEquipmentServed = 3

type rawElement struct {
	Mention      string   `json:"mention"`
	Kind         string   `json:"kind"`
	Source       string   `json:"source"`
	Minutes      int      `json:"minutes"`
	WeightKg     float64  `json:"weight_kg"`
	Alternatives []string `json:"alternatives"`
	OnlyAsk      bool     `json:"only_ask"`
	Scope        string   `json:"scope"`
}

// rawCap is one numeric maximum extraction quoted (cycle
// 052): kind and maximum from the declared schema, mention
// verbatim from its part.
type rawCap struct {
	Kind    string `json:"kind"`
	Max     int    `json:"max"`
	Mention string `json:"mention"`
	Source  string `json:"source"`
}

// extractElements runs the extraction model over the two ranked
// parts and correlates every quoted mention against the knowledge
// alias rows. It runs only when at least one part is non-empty; a
// model or correlation failure fails the derivation closed, with
// no deterministic fallback.
func extractElements(ctx context.Context, freeText, gymPrompt string, correlate pipeline.MentionCorrelator) ([]pipeline.ExplicitElement, error) {
	elements, _, err := extractElementsAndConstraints(ctx, freeText, gymPrompt, correlate)
	return elements, err
}

// extractElementsAndConstraints is extractElements plus the
// structured prompt constraints (cycle 052) the same model
// call quoted: subset scope rides the muscle elements, caps
// validate by mention provenance and rank.
func extractElementsAndConstraints(ctx context.Context, freeText, gymPrompt string, correlate pipeline.MentionCorrelator) ([]pipeline.ExplicitElement, pipeline.PromptConstraints, error) {
	if strings.TrimSpace(freeText) == "" && strings.TrimSpace(gymPrompt) == "" {
		return nil, pipeline.PromptConstraints{}, nil
	}
	if correlate == nil {
		return nil, pipeline.PromptConstraints{}, fmt.Errorf("element extraction: no mention correlator configured")
	}
	p := model.LLMPrompt{
		System: prompt.NodeElementsSystem(),
		User:   prompt.NodeElementsUser(freeText, gymPrompt),
	}
	step, err := getLLM(StageReasoning, "").query(p,
		queryOpts{ctx: ctx, temperature: 0, maxTokens: 2000, effort: effortMinimal, timeout: 60 * time.Second})
	if err != nil {
		return nil, pipeline.PromptConstraints{}, fmt.Errorf("element extraction: %w", err)
	}
	var out struct {
		Elements []rawElement `json:"elements"`
		Caps     []rawCap     `json:"caps"`
	}
	if err := json.Unmarshal(extractJSON([]byte(step.Output)), &out); err != nil {
		return nil, pipeline.PromptConstraints{}, fmt.Errorf("element extraction unmarshal: %w", err)
	}
	elements := validateRawElements(out.Elements, freeText, gymPrompt)
	caps := validateRawCaps(out.Caps, freeText, gymPrompt)
	if len(elements) == 0 {
		return nil, pipeline.PromptConstraints{Caps: caps}, nil
	}
	mentions := make([]string, 0, len(elements))
	seen := make(map[string]bool)
	for _, element := range elements {
		for _, mention := range append([]string{element.Mention}, alternativeMentions(element)...) {
			if !seen[mention] {
				seen[mention] = true
				mentions = append(mentions, mention)
			}
		}
	}
	candidates, err := correlate(ctx, mentions)
	if err != nil {
		return nil, pipeline.PromptConstraints{}, fmt.Errorf("element correlation: %w", err)
	}
	parts := map[string]string{"request": freeText, "gym": gymPrompt}
	for i := range elements {
		bindElement(ctx, &elements[i], candidates, parts[elements[i].Source])
	}
	return elements, derivePromptConstraints(elements, caps), nil
}

// capKinds is the declared cap vocabulary
// (knowledge/features/prompt_constraints.json, cycle 052).
var capKinds = map[string]bool{
	"sets": true, "rounds": true, "reps": true, "exercises": true,
}

// validateRawCaps is the generic guardrail of quoted caps:
// declared kinds only, plausible maxima, mention verbatim in
// its part. One cap per kind survives: the higher rank wins,
// the tighter maximum breaks a rank tie.
func validateRawCaps(raw []rawCap, freeText, gymPrompt string) []pipeline.PromptCap {
	parts := map[string]string{"request": freeText, "gym": gymPrompt}
	ranks := map[string]int{"request": rankRequest, "gym": rankGym}
	best := make(map[string]pipeline.PromptCap)
	for _, item := range raw {
		mention := strings.TrimSpace(item.Mention)
		part, ok := parts[item.Source]
		if !ok || !capKinds[item.Kind] || mention == "" ||
			item.Max < 1 || item.Max > 100 || !mentionInPart(mention, part) {
			continue
		}
		cap := pipeline.PromptCap{
			Kind: item.Kind, Max: item.Max, Mention: mention,
			Source: item.Source, Rank: ranks[item.Source],
		}
		if existing, known := best[item.Kind]; !known ||
			cap.Rank > existing.Rank ||
			(cap.Rank == existing.Rank && cap.Max < existing.Max) {
			best[item.Kind] = cap
		}
	}
	var caps []pipeline.PromptCap
	for _, kind := range []string{"sets", "rounds", "reps", "exercises"} {
		if cap, known := best[kind]; known {
			caps = append(caps, cap)
		}
	}
	return caps
}

func alternativeMentions(element pipeline.ExplicitElement) []string {
	mentions := make([]string, 0, len(element.Alternatives))
	for _, alt := range element.Alternatives {
		mentions = append(mentions, alt.Mention)
	}
	return mentions
}

var elementKinds = map[string]bool{
	"opener": true, "finisher": true, "exercise": true,
	"muscle": true, "methodology": true, "exclusion": true,
}

// validateRawElements is the generic guardrail of the extraction
// model: known kinds and sources only, plausible minutes, every
// mention verbatim-present (normalized) in the part it claims, one
// opener per part, duplicates collapsed. A mention the part does
// not contain is an invention and drops with its element.
func validateRawElements(raw []rawElement, freeText, gymPrompt string) []pipeline.ExplicitElement {
	parts := map[string]string{"request": freeText, "gym": gymPrompt}
	ranks := map[string]int{"request": rankRequest, "gym": rankGym}
	var elements []pipeline.ExplicitElement
	seen := make(map[string]bool)
	openerTaken := make(map[string]bool)
	for _, item := range raw {
		mention := strings.TrimSpace(item.Mention)
		part, ok := parts[item.Source]
		if !ok || !elementKinds[item.Kind] || mention == "" {
			continue
		}
		if !mentionInPart(mention, part) {
			continue
		}
		if item.Minutes < 0 || item.Minutes > 120 {
			item.Minutes = 0
		}
		// a stated dose keeps the mention provenance rule
		// (cycle 080): the number itself must appear in the
		// part it claims, or the dose is an invention and
		// drops while the element stands.
		if item.WeightKg <= 0 || !doseInPart(item.WeightKg, part) {
			item.WeightKg = 0
		}
		kind := item.Kind
		if kind == "opener" {
			if openerTaken[item.Source] {
				kind = "exercise"
			}
			openerTaken[item.Source] = true
		}
		key := kind + "\x00" + item.Source + "\x00" + normalizeMention(mention)
		if seen[key] {
			continue
		}
		seen[key] = true
		scope := ""
		if kind == "muscle" {
			switch {
			case item.Scope == "exclusive" || item.OnlyAsk:
				scope = "exclusive"
			case item.Scope == "emphasis":
				scope = "emphasis"
			}
		}
		element := pipeline.ExplicitElement{
			Kind: kind, Mention: mention, Name: mention,
			Source: item.Source, Rank: ranks[item.Source],
			Minutes: item.Minutes, WeightKg: item.WeightKg,
			OnlyAsk: item.OnlyAsk,
			Scope:   scope,
		}
		altSeen := map[string]bool{normalizeMention(mention): true}
		for _, alt := range item.Alternatives {
			alt = strings.TrimSpace(alt)
			if alt == "" || altSeen[normalizeMention(alt)] || !mentionInPart(alt, part) {
				continue
			}
			altSeen[normalizeMention(alt)] = true
			element.Alternatives = append(element.Alternatives,
				pipeline.ElementAlternative{Mention: alt, Name: alt})
		}
		elements = append(elements, element)
	}
	// request part first: rank order is the resolution order.
	sort.SliceStable(elements, func(i, j int) bool {
		return elements[i].Rank > elements[j].Rank
	})
	return elements
}

// normalizeMention folds case, accents are kept, punctuation and
// whitespace collapse: the provenance comparison shape.
func normalizeMention(text string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// doseInPart reports whether the stated kilogram dose appears
// as a number in the prompt part (cycle 080): integer and
// decimal spellings with either decimal separator count, the
// same provenance the mention carries, never a unit word.
func doseInPart(weightKg float64, part string) bool {
	token := ""
	flush := func() bool {
		if token == "" {
			return false
		}
		value, err := strconv.ParseFloat(
			strings.Replace(token, ",", ".", 1), 64)
		token = ""
		return err == nil && value == weightKg
	}
	for _, r := range part {
		if unicode.IsDigit(r) || ((r == '.' || r == ',') && token != "") {
			token += string(r)
			continue
		}
		if flush() {
			return true
		}
	}
	return flush()
}

func mentionInPart(mention, part string) bool {
	needle := normalizeMention(mention)
	return needle != "" && strings.Contains(normalizeMention(part), needle)
}

// bindElement correlates one element and its alternatives: the
// candidate areas follow the kind, the score gate binds or leaves
// unmatched, and a small margin between distinct candidates goes
// to the decision model with the part as context.
func bindElement(ctx context.Context, element *pipeline.ExplicitElement, candidates map[string][]pipeline.AliasCandidate, part string) {
	bindMention(ctx, element, element.Mention, candidates[element.Mention], part)
	for i := range element.Alternatives {
		alt := &element.Alternatives[i]
		probe := pipeline.ExplicitElement{Kind: element.Kind}
		bindMention(ctx, &probe, alt.Mention, candidates[alt.Mention], part)
		alt.Name, alt.ExerciseID, alt.EquipmentID, alt.Matched =
			probe.Name, probe.ExerciseID, probe.EquipmentID, probe.Matched
		if alt.Name == "" {
			alt.Name = alt.Mention
		}
	}
}

func bindMention(ctx context.Context, element *pipeline.ExplicitElement, mention string, candidates []pipeline.AliasCandidate, part string) {
	areas := candidateAreas(element.Kind)
	var pool []pipeline.AliasCandidate
	seen := make(map[string]bool)
	for _, candidate := range candidates {
		if !areas[candidate.Area] || candidate.Score < scoreGate(candidate.Area) {
			continue
		}
		key := candidate.Area + "\x00" + candidate.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		pool = append(pool, candidate)
	}
	// candidates rank by score above their area gate: the two
	// indexes live on different scales, the excess is comparable.
	sort.SliceStable(pool, func(i, j int) bool {
		return pool[i].Score-scoreGate(pool[i].Area) > pool[j].Score-scoreGate(pool[j].Area)
	})
	if len(pool) == 0 {
		return
	}
	chosen := pool[0]
	if len(pool) > 1 &&
		(pool[0].Score-scoreGate(pool[0].Area))-(pool[1].Score-scoreGate(pool[1].Area)) < aliasMargin {
		if picked, ok := interpretMention(ctx, mention, part, pool); ok {
			chosen = picked
		}
	}
	applyCandidate(element, chosen)
}

// candidateAreas names the knowledge areas a kind correlates
// against. An exclusion may name any of them; a muscle or
// methodology ask only its own vocabulary.
func candidateAreas(kind string) map[string]bool {
	switch kind {
	case "muscle":
		return map[string]bool{"muscle": true}
	case "methodology":
		return map[string]bool{"methodology": true}
	case "exclusion":
		return map[string]bool{
			"exercise": true, "equipment": true,
			"muscle": true, "methodology": true, "pattern": true,
		}
	default:
		return map[string]bool{"exercise": true, "equipment": true}
	}
}

// applyCandidate binds a chosen candidate onto the element. An
// equipment candidate serving few exercises binds to the gentlest
// of them; serving many, it records the equipment without a pin.
func applyCandidate(element *pipeline.ExplicitElement, candidate pipeline.AliasCandidate) {
	element.Matched = true
	switch candidate.Area {
	case "exercise":
		element.ExerciseID = candidate.ID
		element.Name = candidate.Name
		if len(candidate.Equipment) > 0 {
			element.EquipmentID = candidate.Equipment[0]
		}
		if len(candidate.Patterns) > 0 {
			element.Pattern = candidate.Patterns[0]
		}
		if len(candidate.Muscles) > 0 {
			element.Muscle = candidate.Muscles[0]
		}
	case "equipment":
		element.EquipmentID = candidate.ID
		element.Name = candidate.Name
		if element.Kind != "exclusion" &&
			candidate.ServedCount > 0 && candidate.ServedCount <= maxEquipmentServed &&
			len(candidate.Served) > 0 {
			gentlest := candidate.Served[0]
			element.ExerciseID = gentlest.ID
			element.Name = gentlest.Name
			if len(gentlest.Patterns) > 0 {
				element.Pattern = gentlest.Patterns[0]
			}
			if len(gentlest.Muscles) > 0 {
				element.Muscle = gentlest.Muscles[0]
			}
		}
	case "muscle":
		element.Muscle = candidate.ID
		element.Name = candidate.ID
	case "methodology":
		element.Methodology = candidate.ID
		element.Name = candidate.ID
	case "pattern":
		element.Pattern = candidate.ID
		element.Name = candidate.ID
	}
	if element.Name == "" {
		element.Name = candidate.ID
	}
}

// interpretMention asks the decision model which candidate a
// mention means in its part context. The options carry the alias
// row that scored and the candidate identity; a decision failure
// keeps the top-scored candidate rather than failing the
// derivation over an ambiguity the gate already bounded.
func interpretMention(ctx context.Context, mention, part string, pool []pipeline.AliasCandidate) (pipeline.AliasCandidate, bool) {
	if len(pool) > 5 {
		pool = pool[:5]
	}
	options := make(map[string]string, len(pool))
	for i, candidate := range pool {
		label := candidate.Name
		if label == "" {
			label = candidate.ID
		}
		options[fmt.Sprintf("candidate_%d", i)] = fmt.Sprintf(
			"%s %q (matched alias %q, score %.2f)", candidate.Area, label, candidate.Text, candidate.Score)
	}
	state := "Prompt part: " + part + "\nMention: " + mention
	answers, _, err := decide(ctx, "", state, []dm.Question{{
		ID:           "mention",
		Kind:         dm.KindChoice,
		Instructions: "Which candidate does the mention refer to in this prompt part?",
		Options:      options,
	}})
	if err != nil {
		return pipeline.AliasCandidate{}, false
	}
	var index int
	if _, err := fmt.Sscanf(answers["mention"].Choice, "candidate_%d", &index); err != nil ||
		index < 0 || index >= len(pool) {
		return pipeline.AliasCandidate{}, false
	}
	return pool[index], true
}
