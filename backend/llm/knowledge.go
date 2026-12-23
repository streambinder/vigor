package llm

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// NodeFactCaps aliases the pipeline caps for callers in this package.
var NodeFactCaps = pipeline.NodeFactCaps

// JudgeUsedFactCap caps the used fact claims in the judge state.
const JudgeUsedFactCap = 5

// NodeKnowledge carries the mapped knowledge of one generation:
// facts already filtered and capped per node, plus the small
// vocabularies whose context the selecting nodes inject. Goals
// and methodologies ride the request itself.
type NodeKnowledge struct {
	FactsByNode map[pipeline.GenerationStep][]model.Fact
	Types       []model.ExerciseType
	Flags       []model.ExerciseFlag
	Muscles     []model.Muscle
}

// FactsFor returns the facts mapped to one node, capped. A fact
// mapped elsewhere never leaks in: no generic fallback.
func (k NodeKnowledge) FactsFor(node pipeline.GenerationStep) []model.Fact {
	facts := k.FactsByNode[node]
	cap := NodeFactCaps[node]
	if cap >= 0 && len(facts) > cap {
		facts = facts[:cap]
	}
	return facts
}

// TypeContext resolves one type's context by ID.
func (k NodeKnowledge) TypeContext(id string) (model.KnowledgeContext, bool) {
	for _, typ := range k.Types {
		if typ.ID == id {
			return typ.GetContext(), true
		}
	}
	return model.KnowledgeContext{}, false
}

// FlagContext resolves one flag's context by ID.
func (k NodeKnowledge) FlagContext(id string) (model.KnowledgeContext, bool) {
	for _, flag := range k.Flags {
		if flag.ID == id {
			return flag.GetContext(), true
		}
	}
	return model.KnowledgeContext{}, false
}

// MuscleContext resolves one muscle's context by ID.
func (k NodeKnowledge) MuscleContext(id string) (model.KnowledgeContext, bool) {
	for _, muscle := range k.Muscles {
		if muscle.ID == id {
			return muscle.GetContext(), true
		}
	}
	return model.KnowledgeContext{}, false
}

// RenderFacts renders injected facts for a node prompt: stable ID
// first so the node can cite it, then the claim with its
// applicability, population and limits, so a narrow claim is never
// read as a universal one.
func RenderFacts(facts []model.Fact) string {
	if len(facts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("[FACTS] Mapped knowledge for this step. Apply a fact only " +
		"when its applicability matches; cite the facts you use by ID. " +
		"Facts never outrank the user request, explicit elements, hard " +
		"floors, reservations, or recorded conflicts.\n")
	for _, fact := range facts {
		fmt.Fprintf(&b, "- [%s] %s", fact.Slug, fact.Content)
		var bounds []string
		if len(fact.Applicability) > 0 {
			bounds = append(bounds, "applies: "+strings.Join(fact.Applicability, "; "))
		}
		if fact.Population != "" {
			bounds = append(bounds, "population: "+fact.Population)
		}
		if fact.Limits != "" {
			bounds = append(bounds, "limits: "+fact.Limits)
		}
		if len(bounds) > 0 {
			fmt.Fprintf(&b, " (%s)", strings.Join(bounds, " | "))
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// DerivedExerciseContext renders the deterministic context of one
// shortlist exercise from catalog fields only (Q-001): mechanic,
// force, movement pattern, primary and secondary muscles,
// equipment, difficulty, type and flags. No authored claim.
func DerivedExerciseContext(ex model.Exercise) string {
	var parts []string
	if ex.Mechanic != "" {
		parts = append(parts, ex.Mechanic)
	}
	if ex.Force != "" {
		parts = append(parts, ex.Force)
	}
	if len(ex.MovementPattern) > 0 {
		parts = append(parts, strings.Join(ex.MovementPattern, "/"))
	}
	primary := ex.PrimaryMuscles
	if len(primary) == 0 {
		primary = ex.Muscles
	}
	if len(primary) > 0 {
		parts = append(parts, "primary "+strings.Join(primary, "/"))
	}
	if len(ex.SecondaryMuscles) > 0 {
		parts = append(parts, "secondary "+strings.Join(ex.SecondaryMuscles, "/"))
	}
	if len(ex.Equipment) > 0 {
		parts = append(parts, strings.Join(ex.Equipment, ", "))
	}
	if ex.Difficulty > 0 {
		parts = append(parts, fmt.Sprintf("d%d", ex.Difficulty))
	}
	if ex.Type != "" {
		parts = append(parts, "type:"+ex.Type)
	}
	parts = append(parts, ex.Flags...)
	return strings.Join(parts, " · ")
}

// KnowledgeTracker accumulates injected vs used provenance across
// the DAG. Parallel layers write concurrently, so every method
// locks. Used context expands to claims at use time; used facts
// require an explicit citation resolved against the injected set.
type KnowledgeTracker struct {
	mu      sync.Mutex
	records map[pipeline.GenerationStep]*model.NodeKnowledgeProvenance
	used    model.UsedKnowledge
}

func NewKnowledgeTracker() *KnowledgeTracker {
	return &KnowledgeTracker{
		records: make(map[pipeline.GenerationStep]*model.NodeKnowledgeProvenance),
	}
}

func (t *KnowledgeTracker) record(node pipeline.GenerationStep) *model.NodeKnowledgeProvenance {
	rec, ok := t.records[node]
	if !ok {
		rec = &model.NodeKnowledgeProvenance{Node: string(node)}
		t.records[node] = rec
	}
	return rec
}

func appendUnique(list []string, values ...string) []string {
	seen := make(map[string]bool, len(list))
	for _, value := range list {
		seen[value] = true
	}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		list = append(list, value)
	}
	return list
}

// injectContext records one element's context as injected at a
// node. Empty context injects nothing.
func (t *KnowledgeTracker) injectContext(node pipeline.GenerationStep, kind, id string, ctx model.KnowledgeContext) {
	if ctx.IsEmpty() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rec := t.record(node)
	rec.InjectedContext = appendUnique(rec.InjectedContext, kind+":"+id)
}

// useContext records a chosen element's context as used by choice
// and expands its claims into the bubble-up, once per element and
// node.
func (t *KnowledgeTracker) useContext(node pipeline.GenerationStep, kind, id string, ctx model.KnowledgeContext) {
	if ctx.IsEmpty() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rec := t.record(node)
	key := kind + ":" + id
	if containsString(rec.UsedContext, key) {
		return
	}
	rec.InjectedContext = appendUnique(rec.InjectedContext, key)
	rec.UsedContext = appendUnique(rec.UsedContext, key)
	for _, claim := range ctx.Claims() {
		t.used.Context = append(t.used.Context, model.ContextClaim{
			Node: string(node), ElementKind: kind, ElementID: id,
			Field: claim.Field, Claim: claim.Claim,
		})
	}
}

// injectFacts records the facts injected at a node.
func (t *KnowledgeTracker) injectFacts(node pipeline.GenerationStep, facts []model.Fact) {
	if len(facts) == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rec := t.record(node)
	for _, fact := range facts {
		rec.InjectedFacts = appendUnique(rec.InjectedFacts, fact.Slug)
	}
}

// citeFacts resolves a node's citations against its injected set:
// valid citations become used claims, the rest are recorded as
// invalid and never become references. It returns the valid IDs.
func (t *KnowledgeTracker) citeFacts(node pipeline.GenerationStep, facts []model.Fact, cited []string) []string {
	bySlug := make(map[string]model.Fact, len(facts))
	for _, fact := range facts {
		bySlug[fact.Slug] = fact
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rec := t.record(node)
	for _, fact := range facts {
		rec.InjectedFacts = appendUnique(rec.InjectedFacts, fact.Slug)
	}
	var valid []string
	for _, id := range cited {
		fact, ok := bySlug[id]
		if !ok {
			rec.InvalidCitations = appendUnique(rec.InvalidCitations, id)
			continue
		}
		if containsString(rec.UsedFacts, id) {
			continue
		}
		rec.UsedFacts = appendUnique(rec.UsedFacts, id)
		valid = append(valid, id)
		t.used.Facts = append(t.used.Facts, model.FactClaim{
			Node: string(node), FactID: fact.Slug,
			Claim: fact.Content, Reference: fact.Reference,
		})
	}
	return valid
}

// seedUsed preloads original used claims (refine provenance).
func (t *KnowledgeTracker) seedUsed(used model.UsedKnowledge) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.used.Context = append(t.used.Context, used.Context...)
	t.used.Facts = append(t.used.Facts, used.Facts...)
}

// provenance returns the per-node records in DAG order.
func (t *KnowledgeTracker) provenance() []model.NodeKnowledgeProvenance {
	t.mu.Lock()
	defer t.mu.Unlock()
	order := []pipeline.GenerationStep{
		pipeline.StepDeriveParams, pipeline.StepAnalyzeRecovery,
		pipeline.StepReviewHistory, pipeline.StepCheckConstraints,
		pipeline.StepPickType, pipeline.StepPickStrategy,
		pipeline.StepTargetMuscles, pipeline.StepSelectExercises,
		pipeline.StepProgramLoad, pipeline.StepSelectPoses,
		pipeline.StepProgramFlow, pipeline.StepWriteCopy,
		pipeline.StepRefineTraining,
	}
	var out []model.NodeKnowledgeProvenance
	seen := make(map[pipeline.GenerationStep]bool)
	for _, node := range order {
		if rec, ok := t.records[node]; ok {
			out = append(out, *rec)
			seen[node] = true
		}
	}
	var extra []string
	for node := range t.records {
		if !seen[node] {
			extra = append(extra, string(node))
		}
	}
	sort.Strings(extra)
	for _, node := range extra {
		out = append(out, *t.records[pipeline.GenerationStep(node)])
	}
	return out
}

// usedKnowledge returns the bubble-up claims.
func (t *KnowledgeTracker) usedKnowledge() model.UsedKnowledge {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.used
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// annotateStepKnowledge appends the node's provenance record to
// its trajectory step notes, so the durable record shows injected
// vs used without recomputation. DM steps carry notes natively;
// LLM steps record it in the output envelope notes field when the
// payload has one, else as a trailing provenance line is skipped
// and the training bubble-up carries it.
func annotateStepKnowledge(step model.ModelStep, rec model.NodeKnowledgeProvenance) model.ModelStep {
	line := knowledgeProvenanceLine(rec)
	if line == "" {
		return step
	}
	switch step.Kind {
	case model.StepKindDM:
		payload := step.DM.Data()
		payload.Notes = append(payload.Notes, line)
		step.DM = datatypes.NewJSONType(payload)
	case model.StepKindLLM, model.StepKindCode:
		payload := step.LLM.Data()
		payload.Notes = append(payload.Notes, line)
		step.LLM = datatypes.NewJSONType(payload)
	}
	return step
}

func knowledgeProvenanceLine(rec model.NodeKnowledgeProvenance) string {
	if len(rec.InjectedContext) == 0 && len(rec.UsedContext) == 0 &&
		len(rec.InjectedFacts) == 0 && len(rec.UsedFacts) == 0 &&
		len(rec.InvalidCitations) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"knowledge %s: injected_context=[%s] used_context=[%s] injected_facts=[%s] used_facts=[%s] invalid_citations=[%s]",
		rec.Node,
		strings.Join(rec.InjectedContext, ","),
		strings.Join(rec.UsedContext, ","),
		strings.Join(rec.InjectedFacts, ","),
		strings.Join(rec.UsedFacts, ","),
		strings.Join(rec.InvalidCitations, ","),
	)
}

// Provenance returns the per-node injected vs used records.
func (t *KnowledgeTracker) Provenance() []model.NodeKnowledgeProvenance {
	return t.provenance()
}

// Used returns the used-claims bubble-up.
func (t *KnowledgeTracker) Used() model.UsedKnowledge {
	return t.usedKnowledge()
}

// RecordFor returns one node's provenance record, if any.
func (t *KnowledgeTracker) RecordFor(node pipeline.GenerationStep) (model.NodeKnowledgeProvenance, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, ok := t.records[node]
	if !ok {
		return model.NodeKnowledgeProvenance{}, false
	}
	return *rec, true
}

// chosenKnowledgeNote renders the slice selection and load
// receive (Q-007): the chosen methodology's trade-offs and the
// requested flags' context. Nothing else of the vocabularies
// reaches those nodes.
func chosenKnowledgeNote(methodology *model.Methodology, knowledge NodeKnowledge, flags []string) string {
	var lines []string
	if methodology != nil {
		if line := methodology.GetContext().TradeoffLine(); line != "" {
			lines = append(lines, "[CHOSEN METHODOLOGY CONTEXT] "+methodology.ID+": "+line)
		}
	}
	for _, flag := range flags {
		if ctx, ok := knowledge.FlagContext(flag); ok && !ctx.IsEmpty() {
			lines = append(lines, "[FLAG CONTEXT] "+flag+": "+ctx.Compact())
		}
	}
	return strings.Join(lines, "\n")
}

// resetNode drops one node's record and its used claims, so a
// re-run node (retry, flow resume) never carries stale citations
// from the attempt it replaces.
func (t *KnowledgeTracker) resetNode(node pipeline.GenerationStep) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.records, node)
	context := t.used.Context[:0]
	for _, claim := range t.used.Context {
		if claim.Node != string(node) {
			context = append(context, claim)
		}
	}
	t.used.Context = context
	facts := t.used.Facts[:0]
	for _, claim := range t.used.Facts {
		if claim.Node != string(node) {
			facts = append(facts, claim)
		}
	}
	t.used.Facts = facts
}

// resetExcept drops every record except the kept node's: a DAG
// retry keeps the derive provenance and re-earns the rest.
func (t *KnowledgeTracker) resetExcept(keep pipeline.GenerationStep) {
	t.mu.Lock()
	nodes := make([]pipeline.GenerationStep, 0, len(t.records))
	for node := range t.records {
		if node != keep {
			nodes = append(nodes, node)
		}
	}
	t.mu.Unlock()
	for _, node := range nodes {
		t.resetNode(node)
	}
}

// resetFrom drops the records of the nodes at or after position
// from in order: a resumed attempt keeps the provenance of the
// nodes it reuses and re-earns the rest.
func (t *KnowledgeTracker) resetFrom(order []pipeline.GenerationStep, from int) {
	for i, node := range order {
		if i >= from {
			t.resetNode(node)
		}
	}
}

// mobilityKnowledgeNote renders the shared mobility context for
// a flow node and records it injected and used by choice: the
// flow session is a mobility session by construction (Q-010).
func mobilityKnowledgeNote(req FlowGenerationRequest, tracker *KnowledgeTracker, node pipeline.GenerationStep) string {
	if req.MobilityContext == nil || req.MobilityContext.IsEmpty() {
		return ""
	}
	tracker.useContext(node, "methodology", "mobility", *req.MobilityContext)
	return "[MOBILITY CONTEXT] " + req.MobilityContext.Render()
}
