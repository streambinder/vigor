package model

import (
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/datatypes"
)

// ContextEvidence is the provenance of one authored context: a
// mapped fact, a DOI, or an explicit product rule. Exactly one
// field is set. A citation is never borrowed from a nearby claim:
// a field without evidence stays empty or carries a product rule.
//
// codegen:skip — generation knowledge never reaches the app.
type ContextEvidence struct {
	FactID      string `json:"fact_id,omitempty"`
	DOI         string `json:"doi,omitempty"`
	ProductRule string `json:"product_rule,omitempty"`
}

// KnowledgeContext is the structured decision context of one small
// vocabulary element (cycle 024): when it applies, what it is best
// for, when to avoid it, its trade-offs, what it pairs with, and
// the evidence behind the claims. It is decision knowledge, not an
// execution recipe: recipes stay in descriptions. AvoidWhen is a
// trade-off signal, never a hard ban.
//
// codegen:skip — generation knowledge never reaches the app.
type KnowledgeContext struct {
	AppliesWhen []string          `json:"applies_when,omitempty"`
	BestFor     []string          `json:"best_for,omitempty"`
	AvoidWhen   []string          `json:"avoid_when,omitempty"`
	Tradeoffs   []string          `json:"tradeoffs,omitempty"`
	PairsWith   []string          `json:"pairs_with,omitempty"`
	Evidence    []ContextEvidence `json:"evidence,omitempty"`
}

// Context word caps (Q-002): one item is at most 12 words; the
// total across the five text fields is capped per element kind.
const (
	ContextItemMaxWords        = 12
	ContextMethodologyMaxWords = 80
	ContextGoalMaxWords        = 80
	ContextSmallMaxWords       = 55
)

// contextFields lists the text fields in render order.
func (c KnowledgeContext) contextFields() []struct {
	name  string
	items []string
} {
	return []struct {
		name  string
		items []string
	}{
		{"applies_when", c.AppliesWhen},
		{"best_for", c.BestFor},
		{"avoid_when", c.AvoidWhen},
		{"tradeoffs", c.Tradeoffs},
		{"pairs_with", c.PairsWith},
	}
}

// WordCount counts the words across the five text fields.
func (c KnowledgeContext) WordCount() int {
	total := 0
	for _, field := range c.contextFields() {
		for _, item := range field.items {
			total += len(strings.Fields(item))
		}
	}
	return total
}

// Validate checks the word caps and the evidence shape. Fact ID
// resolution against the fact core is the bootstrap's job, since
// only it sees both sides.
func (c KnowledgeContext) Validate(maxWords int) error {
	for _, field := range c.contextFields() {
		for _, item := range field.items {
			if strings.TrimSpace(item) == "" {
				return fmt.Errorf("context %s carries an empty item", field.name)
			}
			if words := len(strings.Fields(item)); words > ContextItemMaxWords {
				return fmt.Errorf("context %s item %q has %d words, cap is %d",
					field.name, item, words, ContextItemMaxWords)
			}
		}
	}
	if total := c.WordCount(); total > maxWords {
		return fmt.Errorf("context has %d words, cap is %d", total, maxWords)
	}
	for _, evidence := range c.Evidence {
		set := 0
		for _, value := range []string{evidence.FactID, evidence.DOI, evidence.ProductRule} {
			if strings.TrimSpace(value) != "" {
				set++
			}
		}
		if set != 1 {
			return fmt.Errorf("context evidence %+v must set exactly one of fact_id, doi, product_rule", evidence)
		}
	}
	return nil
}

// IsEmpty reports whether the context carries no claim at all.
func (c KnowledgeContext) IsEmpty() bool {
	return c.WordCount() == 0 && len(c.Evidence) == 0
}

// Render renders the named fields as compact "field: item; item"
// segments joined by " | ". Empty fields are skipped. With no
// field names, every text field renders.
func (c KnowledgeContext) Render(fields ...string) string {
	want := make(map[string]bool, len(fields))
	for _, field := range fields {
		want[field] = true
	}
	var segments []string
	for _, field := range c.contextFields() {
		if len(want) > 0 && !want[field.name] {
			continue
		}
		if len(field.items) == 0 {
			continue
		}
		segments = append(segments, field.name+": "+strings.Join(field.items, "; "))
	}
	return strings.Join(segments, " | ")
}

// Compact renders the selecting-node summary: when it applies,
// what it is best for, and when to avoid it.
func (c KnowledgeContext) Compact() string {
	return c.Render("applies_when", "best_for", "avoid_when")
}

// TradeoffLine renders only the trade-offs, the slice selection
// and load receive for the chosen element.
func (c KnowledgeContext) TradeoffLine() string {
	return c.Render("tradeoffs", "avoid_when")
}

// Claims expands the context into one claim per item, tagged with
// its field, for used-knowledge provenance.
func (c KnowledgeContext) Claims() []struct{ Field, Claim string } {
	var claims []struct{ Field, Claim string }
	for _, field := range c.contextFields() {
		for _, item := range field.items {
			claims = append(claims, struct{ Field, Claim string }{field.name, item})
		}
	}
	return claims
}

// ParseKnowledgeContext decodes a stored JSONB context. A nil or
// empty column is an empty context, not an error: vocabularies
// seeded before cycle 024 carry no context until re-bootstrapped.
func ParseKnowledgeContext(raw datatypes.JSON) KnowledgeContext {
	if len(raw) == 0 {
		return KnowledgeContext{}
	}
	var ctx KnowledgeContext
	if err := json.Unmarshal(raw, &ctx); err != nil {
		return KnowledgeContext{}
	}
	return ctx
}

// MarshalKnowledgeContext encodes a context for its JSONB column.
func MarshalKnowledgeContext(ctx KnowledgeContext) (datatypes.JSON, error) {
	data, err := json.Marshal(ctx)
	if err != nil {
		return nil, err
	}
	return datatypes.JSON(data), nil
}
