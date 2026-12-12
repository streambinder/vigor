package prompt

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

func TestNodeStrategySystemExplicitProgramSubordinatesRecipe(t *testing.T) {
	methodology := &model.Methodology{ID: "circuit", Description: "Create ONE block of 2-3 rounds."}
	explicit := NodeStrategySystem(methodology, nil, nil, true)
	if !strings.Contains(explicit, "background only") {
		t.Fatal("explicit strategy system prompt misses the background-only line")
	}
	if strings.Contains(explicit, "Use this methodology. Focus on volume/intensity targets.") {
		t.Fatal("explicit strategy system prompt still presents the recipe as operative")
	}

	generic := NodeStrategySystem(methodology, nil, nil, false)
	if !strings.Contains(generic, "Use this methodology. Focus on volume/intensity targets.") {
		t.Fatal("non-explicit strategy system prompt lost the operative line")
	}
}

// the methodology reason no longer comes from the strategy LLM: the
// derive methodology:why answer is the reason source (A-007), so the
// strategy prompt asks for neither methodology_reason nor a
// why-summary sentence.
func TestNodeStrategySystemNoMethodologyReason(t *testing.T) {
	methodology := &model.Methodology{ID: "strength", Description: "progressive overload"}
	for _, out := range []string{
		NodeStrategySystem(methodology, nil, nil, false),
		NodeStrategySystem(nil, []model.Methodology{{ID: "strength", Description: "d1"}}, map[string]int{"strength": 12}, false),
	} {
		if strings.Contains(out, "methodology_reason") {
			t.Fatalf("strategy prompt still asks for methodology_reason:\n%s", out)
		}
		if strings.Contains(out, "why this methodology was chosen") {
			t.Fatalf("strategy prompt still asks for a why summary:\n%s", out)
		}
		for _, want := range []string{"methodology:", "volume_target", "intensity_target"} {
			if !strings.Contains(out, want) {
				t.Fatalf("strategy prompt lost %q:\n%s", want, out)
			}
		}
	}
}
