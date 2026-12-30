package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func knowledgeFixtureContext() model.KnowledgeContext {
	return model.KnowledgeContext{
		AppliesWhen: []string{"short session"},
		BestFor:     []string{"dense work"},
		AvoidWhen:   []string{"maximal load"},
		Tradeoffs:   []string{"density trades peak load"},
		Evidence:    []model.ContextEvidence{{ProductRule: "fixture rule"}},
	}
}

func knowledgeFixtureFact(slug, node string) model.Fact {
	return model.Fact{
		Slug: slug, Reference: "https://doi.org/10.1000/" + slug,
		Area: model.AreaProgramming, Content: "Claim " + slug + ".",
		PrimaryNode: node, Applicability: []string{"fixture sessions"},
		EvidenceLevel: "review", Population: "adults", Limits: "fixture only",
	}
}

func TestKnowledgeTrackerInjectedVersusUsed(t *testing.T) {
	tracker := NewKnowledgeTracker()
	ctx := knowledgeFixtureContext()
	tracker.injectContext(pipeline.StepPickStrategy, "methodology", "circuit", ctx)
	tracker.injectContext(pipeline.StepPickStrategy, "methodology", "empty", model.KnowledgeContext{})
	tracker.useContext(pipeline.StepPickStrategy, "methodology", "supersets", ctx)
	tracker.useContext(pipeline.StepPickStrategy, "methodology", "supersets", ctx)

	facts := []model.Fact{
		knowledgeFixtureFact("fact-a", "PROGRAM_LOAD"),
		knowledgeFixtureFact("fact-b", "PROGRAM_LOAD"),
	}
	tracker.injectFacts(pipeline.StepProgramLoad, facts)
	valid := tracker.citeFacts(pipeline.StepProgramLoad, facts,
		[]string{"fact-a", "fact-a", "invented-fact"})
	if len(valid) != 1 || valid[0] != "fact-a" {
		t.Fatalf("valid citations = %v", valid)
	}
	used := tracker.Used()
	if len(used.Context) != 4 {
		t.Errorf("used context claims = %d, want 4 expanded once", len(used.Context))
	}
	if len(used.Facts) != 1 || used.Facts[0].FactID != "fact-a" {
		t.Errorf("used facts = %+v, injected-but-uncited must not bubble up", used.Facts)
	}
	if references := used.References(); len(references) != 1 || references[0].FactID != "fact-a" {
		t.Errorf("references = %+v, invalid citation must never reference", references)
	}
	record, ok := tracker.RecordFor(pipeline.StepProgramLoad)
	if !ok || len(record.InjectedFacts) != 2 || len(record.UsedFacts) != 1 ||
		len(record.InvalidCitations) != 1 {
		t.Errorf("load record = %+v, %v", record, ok)
	}
	if _, ok := tracker.RecordFor(pipeline.StepWriteCopy); ok {
		t.Error("unrecorded node must have no provenance record")
	}
	provenance := tracker.Provenance()
	if len(provenance) != 2 || provenance[0].Node != "PICK_STRATEGY" {
		t.Errorf("provenance order = %+v", provenance)
	}
}

func TestKnowledgeTrackerResetAndSeed(t *testing.T) {
	tracker := NewKnowledgeTracker()
	ctx := knowledgeFixtureContext()
	tracker.useContext(pipeline.StepDeriveParams, "goal", "hypertrophy", ctx)
	facts := []model.Fact{knowledgeFixtureFact("fact-a", "PROGRAM_LOAD")}
	tracker.citeFacts(pipeline.StepProgramLoad, facts, []string{"fact-a"})
	tracker.resetExcept(pipeline.StepDeriveParams)
	if used := tracker.Used(); len(used.Facts) != 0 || len(used.Context) == 0 {
		t.Fatalf("resetExcept kept wrong claims: %+v", used)
	}
	tracker.seedUsed(model.UsedKnowledge{Facts: []model.FactClaim{
		{Node: "PROGRAM_LOAD", FactID: "original-fact", Claim: "original", Reference: "ref"},
	}})
	tracker.resetNode(pipeline.StepProgramLoad)
	if used := tracker.Used(); len(used.Facts) != 0 {
		t.Errorf("resetNode left stale facts: %+v", used.Facts)
	}
}

func TestRenderFactsAndDerivedExerciseContext(t *testing.T) {
	if got := RenderFacts(nil); got != "" {
		t.Errorf("RenderFacts(nil) = %q", got)
	}
	rendered := RenderFacts([]model.Fact{knowledgeFixtureFact("fact-a", "PROGRAM_LOAD")})
	for _, want := range []string{
		"[FACTS]", "- [fact-a] Claim fact-a.",
		"applies: fixture sessions", "population: adults", "limits: fixture only",
		"never outrank the user request",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("RenderFacts missing %q in %q", want, rendered)
		}
	}
	exercise := model.Exercise{
		ID: "fixture-press", Mechanic: "compound", Force: "push",
		MovementPattern: []string{"Push"}, PrimaryMuscles: []string{"chest"},
		SecondaryMuscles: []string{"arms"}, Equipment: []string{"dumbbell"},
		Difficulty: 42, Type: "free_weights", Flags: []string{"unilateral"},
	}
	derived := DerivedExerciseContext(exercise)
	for _, want := range []string{
		"compound", "push", "Push", "primary chest",
		"secondary arms", "dumbbell", "d42", "type:free_weights", "unilateral",
	} {
		if !strings.Contains(derived, want) {
			t.Errorf("DerivedExerciseContext missing %q in %q", want, derived)
		}
	}
	if got := DerivedExerciseContext(model.Exercise{Muscles: []string{"core"}}); got != "primary core" {
		t.Errorf("derived fallback = %q", got)
	}
}

func TestNodeKnowledgeCapsAndChosenNote(t *testing.T) {
	var facts []model.Fact
	for _, slug := range []string{"a", "b", "c", "d", "e", "f"} {
		facts = append(facts, knowledgeFixtureFact("fact-"+slug, "SELECT_EXERCISES"))
	}
	knowledge := NodeKnowledge{
		FactsByNode: map[pipeline.GenerationStep][]model.Fact{
			pipeline.StepSelectExercises: facts,
		},
		Types:   []model.ExerciseType{{ID: "free_weights"}},
		Flags:   []model.ExerciseFlag{{ID: "unilateral"}},
		Muscles: []model.Muscle{{ID: "chest"}},
	}
	if err := knowledge.Types[0].SetContext(knowledgeFixtureContext()); err != nil {
		t.Fatal(err)
	}
	if err := knowledge.Flags[0].SetContext(knowledgeFixtureContext()); err != nil {
		t.Fatal(err)
	}
	if err := knowledge.Muscles[0].SetContext(knowledgeFixtureContext()); err != nil {
		t.Fatal(err)
	}
	if got := knowledge.FactsFor(pipeline.StepSelectExercises); len(got) != 5 {
		t.Errorf("selection facts = %d, want cap 5", len(got))
	}
	if got := knowledge.FactsFor(pipeline.StepProgramLoad); len(got) != 0 {
		t.Errorf("load facts = %v, want no generic fallback", got)
	}
	if _, ok := knowledge.TypeContext("free_weights"); !ok {
		t.Error("type context not resolved")
	}
	if _, ok := knowledge.FlagContext("missing"); ok {
		t.Error("missing flag context resolved")
	}
	if _, ok := knowledge.MuscleContext("chest"); !ok {
		t.Error("muscle context not resolved")
	}
	methodology := &model.Methodology{ID: "supersets"}
	if err := methodology.SetContext(knowledgeFixtureContext()); err != nil {
		t.Fatal(err)
	}
	note := chosenKnowledgeNote(methodology, knowledge, []string{"unilateral", "missing"})
	if !strings.Contains(note, "[CHOSEN METHODOLOGY CONTEXT] supersets: avoid_when:") ||
		!strings.Contains(note, "[FLAG CONTEXT] unilateral:") ||
		strings.Contains(note, "best_for: dense work | avoid_when: maximal load | tradeoffs") {
		t.Errorf("chosen note = %q", note)
	}
	if got := chosenKnowledgeNote(nil, NodeKnowledge{}, nil); got != "" {
		t.Errorf("empty chosen note = %q", got)
	}
}

func TestMobilityKnowledgeNoteAndStepAnnotation(t *testing.T) {
	tracker := NewKnowledgeTracker()
	ctx := knowledgeFixtureContext()
	req := FlowGenerationRequest{MobilityContext: &ctx}
	note := mobilityKnowledgeNote(req, tracker, pipeline.StepSelectPoses)
	if !strings.Contains(note, "[MOBILITY CONTEXT]") {
		t.Errorf("mobility note = %q", note)
	}
	if used := tracker.Used(); len(used.Context) != 4 {
		t.Errorf("mobility used claims = %+v", used.Context)
	}
	if got := mobilityKnowledgeNote(FlowGenerationRequest{}, tracker, pipeline.StepProgramFlow); got != "" {
		t.Errorf("empty mobility note = %q", got)
	}
	record, _ := tracker.RecordFor(pipeline.StepSelectPoses)
	step := annotateStepKnowledge(model.NewDMStep(model.DMStep{}), record)
	if notes := step.DM.Data().Notes; len(notes) != 1 ||
		!strings.Contains(notes[0], "knowledge SELECT_POSES:") ||
		!strings.Contains(notes[0], "used_context=[methodology:mobility]") {
		t.Errorf("annotated DM step notes = %v", notes)
	}
	llmStep := annotateStepKnowledge(model.NewLLMStep(model.LLMStep{}), record)
	if notes := llmStep.LLM.Data().Notes; len(notes) != 1 {
		t.Errorf("annotated LLM step notes = %v", notes)
	}
	if got := knowledgeProvenanceLine(model.NodeKnowledgeProvenance{Node: "X"}); got != "" {
		t.Errorf("empty provenance line = %q", got)
	}
}
