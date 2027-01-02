package actor

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/streambinder/vigor/lifecycle/profiles"
)

// knowledgeVocabulary loads the closed vocabulary from the real
// knowledge features, the same source the engine passes at run
// time. No list is copied into the test.
func knowledgeVocabulary(t *testing.T) Vocabulary {
	t.Helper()
	cat, err := profiles.LoadCatalog(filepath.Join("..", "..", "knowledge", "features"))
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	sorted := func(set map[string]bool) []string {
		out := make([]string, 0, len(set))
		for id := range set {
			out = append(out, id)
		}
		sort.Strings(out)
		return out
	}
	return Vocabulary{
		Types:         sorted(cat.Types),
		Methodologies: sorted(cat.Methodologies),
		Flags:         sorted(cat.Flags),
		Goals:         sorted(cat.Goals),
		Equipment:     sorted(cat.Equipment),
		Modifiers:     sorted(cat.Modifiers),
		Exercises:     sorted(cat.Exercises),
	}
}

// Cycle 070 regression (I9): the actor invented flags=[partner]
// and the run died on the backend unknown-flag error. Partner and
// the prompt switches are booleans; flags are exercise flags from
// the knowledge vocabulary only.
func TestValidateVocabularyPartnerFlag(t *testing.T) {
	vocab := knowledgeVocabulary(t)
	for _, flag := range []string{"partner", "default-prompt-disabled"} {
		plan := validPlan()
		plan.Days[0].Flags = []string{flag}
		if err := Validate(plan, vocab); err == nil {
			t.Errorf("flag %q accepted, want vocabulary rejection", flag)
		}
	}
	plan := validPlan()
	plan.Days[0].Type = "partner"
	if err := Validate(plan, vocab); err == nil {
		t.Error("unknown type accepted")
	}
	plan = validPlan()
	plan.Days[0].Methodology = "partner"
	if err := Validate(plan, vocab); err == nil {
		t.Error("unknown methodology accepted")
	}
	// The same intent in the declared shape: booleans for partner
	// and prompt switches, a vocabulary flag, type and methodology.
	plan = validPlan()
	plan.Days[0].WithPartner = true
	plan.Days[0].DisableDefault = true
	plan.Days[0].DisableGym = true
	plan.Days[0].Type = vocab.Types[0]
	plan.Days[0].Methodology = vocab.Methodologies[0]
	plan.Days[0].Flags = []string{vocab.Flags[0]}
	if err := Validate(plan, vocab); err != nil {
		t.Errorf("declared shape rejected: %v", err)
	}
	// Empty vocabulary is the declared fallback: dimensions go
	// unchecked when no features directory was loaded.
	plan.Days[0].Flags = []string{"partner"}
	if err := Validate(plan, Vocabulary{}); err != nil {
		t.Errorf("empty vocabulary should skip dimension checks: %v", err)
	}
}

func TestSystemPromptEnumeratesVocabulary(t *testing.T) {
	vocab := knowledgeVocabulary(t)
	prompt := systemPrompt(vocab)
	for _, list := range [][]string{vocab.Types, vocab.Methodologies, vocab.Flags} {
		for _, id := range list {
			if !strings.Contains(prompt, id) {
				t.Errorf("system prompt misses vocabulary id %q", id)
			}
		}
	}
	for _, field := range []string{"with_partner", "disable_default", "disable_gym"} {
		if !strings.Contains(prompt, field) {
			t.Errorf("system prompt misses boolean field %q", field)
		}
	}
	// Cycle 075: a complete written program and duration_min
	// must agree, or the session serves at the program's own
	// length far under the declared duration.
	for _, fragment := range []string{
		"duration_min and prompt must agree",
		"complete program",
		"estimate of that program's length",
		"leave part of the session unspecified",
	} {
		if !strings.Contains(prompt, fragment) {
			t.Errorf("system prompt misses duration coherence %q", fragment)
		}
	}
}

func TestStubPartnerDay(t *testing.T) {
	p := profile(t, "plan-user")
	plan, err := NewStub(42).PlanWeek(context.Background(), Request{
		Profile: p, WeekStart: "2027-01-04", Vocabulary: knowledgeVocabulary(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	partnerDays := 0
	for _, day := range plan.Days {
		if day.WithPartner {
			partnerDays++
			if day.Action != "train" {
				t.Errorf("partner on %q day", day.Action)
			}
		}
	}
	if partnerDays != 1 {
		t.Errorf("stub partner days %d, want exactly 1", partnerDays)
	}
}
