package prompt

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

func TestHarnessMethodologies(t *testing.T) {
	strength := model.Methodology{ID: "strength", Description: "progressive overload"}
	circuit := model.Methodology{ID: "circuit", Description: "rounds"}
	list := HarnessMethodologies(nil, []model.Methodology{strength, circuit},
		map[string]int{"strength": 12, "circuit": 8})
	for _, want := range []string{"strength", "12 compatible", "circuit", "8 compatible"} {
		if !strings.Contains(list, want) {
			t.Errorf("methodology list misses %q: %s", want, list)
		}
	}
	preselected := HarnessMethodologies(&strength, nil, nil)
	if !strings.Contains(preselected, "preselected: strength") {
		t.Errorf("preselected = %s", preselected)
	}
}

func TestHarnessSystemUserContinuation(t *testing.T) {
	system := HarnessSystem("METHODOLOGIES")
	for _, want := range []string{"search_exercises", "price_load", "validate", "commit", "METHODOLOGIES"} {
		if !strings.Contains(system, want) {
			t.Errorf("system misses %q", want)
		}
	}
	if strings.Contains(system, "Output a JSON object") {
		t.Error("system carries a JSON output instruction")
	}
	user := HarnessUser(45, 35, true, "Type: strength", "- goal", "request",
		"derived", "notes", "feedback", "precompute", "rules", "modifiers",
		"facts", "italian")
	for _, want := range []string{
		"45 minutes", "work budget 35", "Skip warmup/cooldown: true",
		"Type: strength", "request", "derived", "notes",
		"Previous attempt rejected: feedback", "precompute", "rules",
		"modifiers", "facts", "italian",
	} {
		if !strings.Contains(user, want) {
			t.Errorf("user misses %q:\n%s", want, user)
		}
	}
	empty := HarnessUser(30, 30, false, "", "", "request", "", "", "",
		"precompute", "rules", "- none: emit []", "", "English")
	if strings.Contains(empty, "Previous attempt rejected") {
		t.Errorf("empty retry section rendered:\n%s", empty)
	}
	if !strings.Contains(empty, "[MODIFIERS]") ||
		!strings.Contains(empty, "emit []") {
		t.Errorf("modifiers section must always render, empty vocabulary declared:\n%s", empty)
	}
	if !strings.Contains(HarnessContinuation(), "no tool call") {
		t.Error("continuation must name the missing tool call")
	}
}
