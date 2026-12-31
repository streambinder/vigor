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

// TestShapeSlotCountWholeBlocks pins cycle 056: a fixed block
// size above one rounds the selection budget down to whole
// blocks, a range or a singleton shape leaves it, and a budget
// below one whole block stands for the cap that priced it.
func TestShapeSlotCountWholeBlocks(t *testing.T) {
	pairs := model.MethodologyWork{ActivitiesPerBlock: model.CountRange{Min: 2, Max: 2}}
	for slot, want := range map[int]int{8: 8, 7: 6, 5: 4, 2: 2, 1: 1, 0: 0} {
		if got := shapeSlotCount(slot, pairs); got != want {
			t.Errorf("shapeSlotCount(%d, pairs) = %d, want %d", slot, got, want)
		}
	}
	ranged := model.MethodologyWork{ActivitiesPerBlock: model.CountRange{Min: 6, Max: 10}}
	if got := shapeSlotCount(7, ranged); got != 7 {
		t.Errorf("shapeSlotCount(7, ranged) = %d, want 7", got)
	}
	single := model.MethodologyWork{ActivitiesPerBlock: model.CountRange{Min: 1, Max: 1}}
	if got := shapeSlotCount(5, single); got != 5 {
		t.Errorf("shapeSlotCount(5, single) = %d, want 5", got)
	}
	if got := shapeSlotCount(5, model.MethodologyWork{}); got != 5 {
		t.Errorf("shapeSlotCount(5, undeclared) = %d, want 5", got)
	}
}

// TestBlockShapeSelectionNote pins cycle 056: selection reads
// the methodology record and the declared shape before it picks
// the composition the load node must group, with the opener
// outside the work count. Explicit programs and undeclared
// shapes render nothing.
func TestBlockShapeSelectionNote(t *testing.T) {
	methodology := &model.Methodology{
		ID: "pairs", Description: "antagonist pairs only, never synergists",
	}
	if err := methodology.SetWork(model.MethodologyWork{
		BlockShape:         "antagonist_pairs",
		ActivitiesPerBlock: model.CountRange{Min: 2, Max: 2},
		Repeats:            model.CountRange{Min: 3, Max: 4},
	}); err != nil {
		t.Fatal(err)
	}
	note := blockShapeSelectionNote(methodology, false, 10, 10)
	for _, want := range []string{
		"antagonist pairs only, never synergists",
		"Declared block shape: every work block holds 2-2 activities and repeats 3-4 times",
		"fill whole blocks",
		"outside the work-exercise count",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("selection note misses %q: %q", want, note)
		}
	}
	if note := blockShapeSelectionNote(methodology, true, 10, 10); note != "" {
		t.Errorf("explicit selection note = %q, want empty", note)
	}
	if note := blockShapeSelectionNote(&model.Methodology{ID: "free"}, false, 10, 10); note != "" {
		t.Errorf("undeclared selection note = %q, want empty", note)
	}
	if note := blockShapeSelectionNote(nil, false, 10, 10); note != "" {
		t.Errorf("nil selection note = %q, want empty", note)
	}
}
