package model

import (
	"strings"
	"testing"

	"gorm.io/datatypes"
)

func fixtureContext() KnowledgeContext {
	return KnowledgeContext{
		AppliesWhen: []string{"short session time"},
		BestFor:     []string{"dense hypertrophy work"},
		AvoidWhen:   []string{"maximal strength priority"},
		Tradeoffs:   []string{"density trades peak load"},
		PairsWith:   []string{"hypertrophy", "agonist-antagonist pairing"},
		Evidence:    []ContextEvidence{{FactID: "fixture-fact"}},
	}
}

func TestKnowledgeContextValidateRenderClaims(t *testing.T) {
	ctx := fixtureContext()
	if err := ctx.Validate(ContextSmallMaxWords); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if ctx.IsEmpty() || ctx.WordCount() == 0 {
		t.Fatalf("fixture context reads empty: %+v", ctx)
	}
	if got := ctx.Compact(); !strings.Contains(got, "applies_when: short session time") ||
		strings.Contains(got, "tradeoffs") {
		t.Errorf("Compact = %q", got)
	}
	if got := ctx.TradeoffLine(); !strings.Contains(got, "tradeoffs: density trades peak load") ||
		strings.Contains(got, "best_for") {
		t.Errorf("TradeoffLine = %q", got)
	}
	if got := ctx.Render(); !strings.Contains(got, "pairs_with: hypertrophy") {
		t.Errorf("Render = %q", got)
	}
	if claims := ctx.Claims(); len(claims) != 6 || claims[0].Field != "applies_when" {
		t.Errorf("Claims = %+v", claims)
	}
	raw, err := MarshalKnowledgeContext(ctx)
	if err != nil {
		t.Fatalf("MarshalKnowledgeContext: %v", err)
	}
	if parsed := ParseKnowledgeContext(raw); parsed.BestFor[0] != ctx.BestFor[0] {
		t.Errorf("parsed context = %+v", parsed)
	}
	if parsed := ParseKnowledgeContext(nil); !parsed.IsEmpty() {
		t.Errorf("nil context = %+v, want empty", parsed)
	}
	if parsed := ParseKnowledgeContext(datatypes.JSON("{")); !parsed.IsEmpty() {
		t.Errorf("broken context = %+v, want empty", parsed)
	}
}

func TestKnowledgeContextValidateFailures(t *testing.T) {
	cases := []KnowledgeContext{
		{AppliesWhen: []string{" "}},
		{AppliesWhen: []string{"one two three four five six seven eight nine ten eleven twelve thirteen"}},
		{AppliesWhen: []string{"short"}, Evidence: []ContextEvidence{{}}},
		{AppliesWhen: []string{"short"}, Evidence: []ContextEvidence{{FactID: "x", DOI: "10.1/x"}}},
	}
	for _, ctx := range cases {
		if err := ctx.Validate(ContextSmallMaxWords); err == nil {
			t.Errorf("Validate(%+v) = nil, want error", ctx)
		}
	}
	over := KnowledgeContext{AppliesWhen: []string{
		"one two three four five six seven eight nine ten eleven twelve",
		"one two three four five six seven eight nine ten eleven twelve",
		"one two three four five six seven eight nine ten eleven twelve",
		"one two three four five six seven eight nine ten eleven twelve",
		"one two three four five six seven eight nine ten eleven twelve",
	}}
	if err := over.Validate(ContextSmallMaxWords); err == nil {
		t.Error("over-cap context must fail validation")
	}
}

func TestFactValidateAndServesNode(t *testing.T) {
	fact := Fact{
		Slug: "fixture-fact", Reference: "https://doi.org/10.1000/fixture",
		Area: AreaProgramming, Content: "Use the fixture claim.",
		PrimaryNode: "PROGRAM_LOAD", SecondaryNodes: []string{"PICK_STRATEGY"},
		EvidenceLevel: "meta_analysis", Population: "adults", Limits: "fixture only",
	}
	if err := fact.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if !fact.ServesNode("PROGRAM_LOAD") || !fact.ServesNode("PICK_STRATEGY") ||
		fact.ServesNode("SELECT_EXERCISES") {
		t.Errorf("ServesNode mapping wrong for %+v", fact)
	}
	broken := []Fact{
		{Slug: "Bad Slug"},
		{Slug: "ok-slug"},
		{Slug: "ok-slug", Reference: "r", Area: "nutrition", Content: "c", PrimaryNode: "PROGRAM_LOAD", EvidenceLevel: "review", Population: "p", Limits: "l"},
		{Slug: "ok-slug", Reference: "r", Area: AreaProgramming, Content: "c", PrimaryNode: "NOWHERE", EvidenceLevel: "review", Population: "p", Limits: "l"},
		{Slug: "ok-slug", Reference: "r", Area: AreaProgramming, Content: "c", PrimaryNode: "PROGRAM_LOAD", SecondaryNodes: []string{"NOWHERE"}, EvidenceLevel: "review", Population: "p", Limits: "l"},
		{Slug: "ok-slug", Reference: "r", Area: AreaProgramming, Content: "c", PrimaryNode: "PROGRAM_LOAD", SecondaryNodes: []string{"PROGRAM_LOAD"}, EvidenceLevel: "review", Population: "p", Limits: "l"},
		{Slug: "ok-slug", Reference: "r", Area: AreaProgramming, Content: "c", PrimaryNode: "PROGRAM_LOAD", EvidenceLevel: "guess", Population: "p", Limits: "l"},
		{Slug: "ok-slug", Reference: "r", Area: AreaProgramming, Content: "c", PrimaryNode: "PROGRAM_LOAD", EvidenceLevel: "review"},
	}
	for _, candidate := range broken {
		if err := candidate.Validate(); err == nil {
			t.Errorf("Validate(%+v) = nil, want error", candidate)
		}
	}
}

func TestUsedKnowledgeRenderAndReferences(t *testing.T) {
	used := UsedKnowledge{
		Context: []ContextClaim{{Node: "PICK_STRATEGY", ElementKind: "methodology", ElementID: "supersets", Field: "tradeoffs", Claim: "density trades peak load"}},
		Facts: []FactClaim{
			{Node: "PROGRAM_LOAD", FactID: "fact-a", Claim: "claim a", Reference: "https://doi.org/10.1000/a"},
			{Node: "SELECT_EXERCISES", FactID: "fact-a", Claim: "claim a again", Reference: "https://doi.org/10.1000/a"},
			{Node: "PROGRAM_LOAD", FactID: "fact-b", Claim: "claim b", Reference: "https://doi.org/10.1000/b"},
			{Node: "PROGRAM_LOAD", Claim: "no id", Reference: "https://doi.org/10.1000/c"},
		},
	}
	rendered := used.Render(1)
	if !strings.Contains(rendered, "[USED KNOWLEDGE]") ||
		!strings.Contains(rendered, "never outrank the user request") ||
		!strings.Contains(rendered, "fact-a") || strings.Contains(rendered, "fact-b") {
		t.Errorf("Render(1) = %q", rendered)
	}
	// Context claims deduplicate across nodes and only the
	// choice-explaining fields render.
	dup := UsedKnowledge{Context: []ContextClaim{
		{Node: "PICK_STRATEGY", ElementKind: "goal", ElementID: "hypertrophy", Field: "best_for", Claim: "muscle growth"},
		{Node: "TARGET_MUSCLES", ElementKind: "goal", ElementID: "hypertrophy", Field: "best_for", Claim: "muscle growth"},
		{Node: "TARGET_MUSCLES", ElementKind: "goal", ElementID: "hypertrophy", Field: "applies_when", Claim: "growth is the goal"},
	}}
	if got := dup.Render(3); strings.Count(got, "muscle growth") != 1 ||
		strings.Contains(got, "growth is the goal") {
		t.Errorf("dedup Render = %q", got)
	}
	if got := used.RenderJudge(2); !strings.Contains(got, "[USED FACTS]") ||
		strings.Contains(got, "density trades peak load") {
		t.Errorf("RenderJudge = %q", got)
	}
	if got := (UsedKnowledge{}).Render(3); got != "" {
		t.Errorf("empty Render = %q", got)
	}
	references := used.References()
	if len(references) != 2 || references[0].FactID != "fact-a" ||
		references[0].Node != "PROGRAM_LOAD" || references[1].FactID != "fact-b" {
		t.Errorf("References = %+v", references)
	}
}

func TestVocabularyContextAccessors(t *testing.T) {
	ctx := KnowledgeContext{BestFor: []string{"decision support"}}
	methodology := Methodology{}
	if err := methodology.SetContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got := methodology.GetContext(); len(got.BestFor) != 1 {
		t.Errorf("methodology context = %+v", got)
	}
	goal := Goal{}
	if err := goal.SetContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got := goal.GetContext(); len(got.BestFor) != 1 {
		t.Errorf("goal context = %+v", got)
	}
	typ := ExerciseType{}
	if err := typ.SetContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got := typ.GetContext(); len(got.BestFor) != 1 {
		t.Errorf("type context = %+v", got)
	}
	flag := ExerciseFlag{}
	if err := flag.SetContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got := flag.GetContext(); len(got.BestFor) != 1 {
		t.Errorf("flag context = %+v", got)
	}
	muscle := Muscle{}
	if err := muscle.SetContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got := muscle.GetContext(); len(got.BestFor) != 1 {
		t.Errorf("muscle context = %+v", got)
	}
	// Empty and broken payloads decode to the empty context.
	if got := (Goal{}).GetContext(); !got.IsEmpty() {
		t.Errorf("empty goal context = %+v", got)
	}
}

func TestUsedKnowledgeRenderJudgeCap(t *testing.T) {
	used := UsedKnowledge{Facts: []FactClaim{
		{Node: "PROGRAM_LOAD", FactID: "fact-a", Claim: "claim a"},
		{Node: "PROGRAM_LOAD", FactID: "fact-b", Claim: "claim b"},
		{Node: "PROGRAM_LOAD", FactID: "fact-c", Claim: "claim c"},
	}}
	got := used.RenderJudge(2)
	if !strings.Contains(got, "fact-a") || strings.Contains(got, "fact-c") ||
		strings.Contains(got, "claim a") {
		t.Errorf("RenderJudge(2) = %q", got)
	}
	if got := (UsedKnowledge{}).RenderJudge(2); got != "" {
		t.Errorf("empty RenderJudge = %q", got)
	}
}
