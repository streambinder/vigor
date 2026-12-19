package model

import (
	"fmt"
	"strings"
)

// ContextClaim is one used context claim: the node that used it,
// the element it describes, the context field, and the claim text.
// A chosen element's context counts as used by choice at the
// selecting node (Q-008).
//
// codegen:skip — generation knowledge never reaches the app.
type ContextClaim struct {
	Node        string `json:"node"`
	ElementKind string `json:"element_kind"`
	ElementID   string `json:"element_id"`
	Field       string `json:"field"`
	Claim       string `json:"claim"`
}

// FactClaim is one used fact claim: the node that cited it, the
// stable fact ID, the claim text, and its reference. Only an
// explicit citation makes a fact used; injected-but-uncited facts
// never bubble up.
//
// codegen:skip — generation knowledge never reaches the app.
type FactClaim struct {
	Node      string `json:"node"`
	FactID    string `json:"fact_id"`
	Claim     string `json:"claim"`
	Reference string `json:"reference"`
}

// UsedKnowledge is the bubble-up of one generation: every context
// and fact claim a node actually used. Copy and judge receive the
// same used claims; neither sees injected-but-unused knowledge.
//
// codegen:skip — generation knowledge never reaches the app.
type UsedKnowledge struct {
	Context []ContextClaim `json:"context,omitempty"`
	Facts   []FactClaim    `json:"facts,omitempty"`
}

// NodeKnowledgeProvenance records, for one DAG node, which context
// elements and facts were injected and which were used. Element
// keys are "kind:id". InvalidCitations are fact IDs a node cited
// that were not injected at that node: recorded, never references.
//
// codegen:skip — generation knowledge never reaches the app.
type NodeKnowledgeProvenance struct {
	Node             string   `json:"node"`
	InjectedContext  []string `json:"injected_context,omitempty"`
	UsedContext      []string `json:"used_context,omitempty"`
	InjectedFacts    []string `json:"injected_facts,omitempty"`
	UsedFacts        []string `json:"used_facts,omitempty"`
	InvalidCitations []string `json:"invalid_citations,omitempty"`
}

// Render renders the used claims for copy and judge prompts.
// Context claims are deduplicated across nodes, limited to the
// fields that explain a choice (best_for, tradeoffs), and capped:
// the full expansion of every chosen element runs past a hundred
// claims and copy parrots ranges the session does not show. Facts
// are capped at maxFacts when positive. The header states the
// precedence rule so knowledge never outranks the request.
func (u UsedKnowledge) Render(maxFacts int) string {
	if len(u.Context) == 0 && len(u.Facts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("[USED KNOWLEDGE] Claims the generation actually used. " +
		"They explain choices; they never outrank the user request, " +
		"explicit elements, or recorded conflicts. Mention a claim " +
		"only when the session visibly shows it; never restate a " +
		"range or number the session does not contain.\n")
	const maxContextClaims = 24
	seen := make(map[string]bool, len(u.Context))
	rendered := 0
	for _, claim := range u.Context {
		if claim.Field != "best_for" && claim.Field != "tradeoffs" {
			continue
		}
		key := claim.ElementKind + ":" + claim.ElementID + ":" +
			claim.Field + ":" + claim.Claim
		if seen[key] {
			continue
		}
		seen[key] = true
		if rendered >= maxContextClaims {
			break
		}
		rendered++
		fmt.Fprintf(&b, "- context %s %s (%s, %s): %s\n",
			claim.ElementKind, claim.ElementID, claim.Node, claim.Field, claim.Claim)
	}
	facts := u.Facts
	if maxFacts > 0 && len(facts) > maxFacts {
		facts = facts[:maxFacts]
	}
	for _, claim := range facts {
		fmt.Fprintf(&b, "- fact %s (%s): %s\n", claim.FactID, claim.Node, claim.Claim)
	}
	return strings.TrimRight(b.String(), "\n")
}

// RenderJudge renders the used fact claims for the judge state.
// Context claim text stays out: measured on the cycle 024 grid,
// the judge read context claims as copy claims and copy-truth
// blocks tripled on circuit cells. Context provenance rides the
// trajectory records; copy still receives the used claims.
func (u UsedKnowledge) RenderJudge(maxFacts int) string {
	if len(u.Facts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("[USED FACTS] Fact IDs the generation cited, as " +
		"provenance only. They are not copy claims and never outrank " +
		"the user request, explicit elements, or recorded conflicts.\n")
	facts := u.Facts
	if maxFacts > 0 && len(facts) > maxFacts {
		facts = facts[:maxFacts]
	}
	for _, claim := range facts {
		fmt.Fprintf(&b, "- fact %s (%s)\n", claim.FactID, claim.Node)
	}
	return strings.TrimRight(b.String(), "\n")
}

// References resolves the used facts into user-facing references,
// one per fact ID, first citing node wins. Context claims carry
// no reference of their own and never become references.
func (u UsedKnowledge) References() []TrainingReference {
	seen := make(map[string]bool, len(u.Facts))
	var references []TrainingReference
	for _, claim := range u.Facts {
		if claim.FactID == "" || seen[claim.FactID] {
			continue
		}
		seen[claim.FactID] = true
		references = append(references, TrainingReference{
			Excerpt: claim.Claim,
			URL:     claim.Reference,
			FactID:  claim.FactID,
			Node:    claim.Node,
		})
	}
	return references
}
