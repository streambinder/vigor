package llm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

// TestMethodologyBlockShapesDeclared pins cycle 036 in the
// shipped knowledge: block shape, activities per block,
// repeat range, and slot pace are canonical fields on every
// methodology record, and the injected descriptions state the
// shape without ambiguity. Strength is straight sets, pairs
// are antagonist only, rounds exist only where declared.
func TestMethodologyBlockShapesDeclared(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "knowledge", "features", "methodologies.json"))
	if err != nil {
		t.Fatalf("read methodologies: %v", err)
	}
	var rows []struct {
		ID          string                `json:"id"`
		Description string                `json:"description"`
		Work        model.MethodologyWork `json:"work"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("unmarshal methodologies: %v", err)
	}
	byID := make(map[string]model.MethodologyWork, len(rows))
	desc := make(map[string]string, len(rows))
	for _, row := range rows {
		byID[row.ID] = row.Work
		desc[row.ID] = row.Description
		if row.Work.BlockShape == "" {
			t.Errorf("%s declares no block_shape", row.ID)
		}
		if row.Work.SlotPace <= 0 {
			t.Errorf("%s declares no slot_pace", row.ID)
		}
	}

	strength := byID["strength"]
	if strength.BlockShape != "straight_sets" ||
		strength.ActivitiesPerBlock != (model.CountRange{Min: 1, Max: 1}) ||
		strength.Repeats != (model.CountRange{Min: 3, Max: 4}) {
		t.Errorf("strength work = %+v, want straight sets, one activity, 3-4 sets", strength)
	}
	if !strings.Contains(desc["strength"], "exactly ONE exercise") ||
		!strings.Contains(desc["strength"], "NEVER rotate stations") {
		t.Errorf("strength description does not state straight sets unambiguously")
	}
	// the real slot price: 30 minutes buys four straight-set
	// exercises, so sets fit instead of exercises crowding out
	if got := pricedSlotBudget(30, strength.SlotPace).count(); got != 4 {
		t.Errorf("strength 30m slots = %d, want 4", got)
	}

	pairs := byID["supersets"]
	if pairs.BlockShape != "antagonist_pairs" ||
		pairs.ActivitiesPerBlock != (model.CountRange{Min: 2, Max: 2}) {
		t.Errorf("supersets work = %+v, want antagonist pairs of two", pairs)
	}
	if !strings.Contains(desc["supersets"], "antagonist pairs only") ||
		!strings.Contains(desc["supersets"], "never synergists") {
		t.Errorf("supersets description does not state antagonist pairs unambiguously")
	}

	for _, id := range []string{"circuit", "hiit"} {
		if byID[id].BlockShape != "rounds" {
			t.Errorf("%s block_shape = %q, want rounds", id, byID[id].BlockShape)
		}
	}
	for id, work := range byID {
		if work.BlockShape == "rounds" && id != "circuit" && id != "hiit" &&
			id != "amrap" && id != "for_time" {
			t.Errorf("%s declares rounds outside the round methodologies", id)
		}
	}
}
