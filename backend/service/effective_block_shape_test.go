package service

import (
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// TestApplyEffectiveBlockShape pins the service gate
// extraction (cycle 071): the recorded effective shape
// replaces the declared ranges and the scaler maximum, the
// prompt repeats cap then narrows and still wins, and no
// record or an explicit program leaves the declared
// extraction standing.
func TestApplyEffectiveBlockShape(t *testing.T) {
	declaredActivities := model.CountRange{Min: 6, Max: 10}
	declaredRepeats := model.CountRange{Min: 2, Max: 3}
	record := &pipeline.BlockShapeRecord{
		ActivitiesMin: 2, ActivitiesMax: 2,
		RepeatsMin: 2, RepeatsMax: 9, ServablePool: 2,
	}

	activities, repeats, maxRepeats := applyEffectiveBlockShape(
		record, false, declaredActivities, declaredRepeats, 3, 0)
	if activities != (model.CountRange{Min: 2, Max: 2}) ||
		repeats != (model.CountRange{Min: 2, Max: 9}) || maxRepeats != 9 {
		t.Errorf("recorded extraction = %v/%v max %d, want 2-2, 2-9, 9",
			activities, repeats, maxRepeats)
	}

	activities, repeats, maxRepeats = applyEffectiveBlockShape(
		record, false, declaredActivities, declaredRepeats, 3, 4)
	if activities != (model.CountRange{Min: 2, Max: 2}) ||
		repeats != (model.CountRange{Min: 2, Max: 4}) || maxRepeats != 4 {
		t.Errorf("capped extraction = %v/%v max %d, want 2-2, 2-4, 4 (prompt cap wins)",
			activities, repeats, maxRepeats)
	}

	activities, repeats, maxRepeats = applyEffectiveBlockShape(
		nil, false, declaredActivities, declaredRepeats, 3, 0)
	if activities != declaredActivities || repeats != declaredRepeats || maxRepeats != 3 {
		t.Errorf("recordless extraction = %v/%v max %d, want declared standing",
			activities, repeats, maxRepeats)
	}

	activities, repeats, maxRepeats = applyEffectiveBlockShape(
		nil, false, declaredActivities, declaredRepeats, 3, 2)
	if repeats != (model.CountRange{Min: 2, Max: 2}) || maxRepeats != 2 {
		t.Errorf("recordless capped extraction = %v max %d, want 2-2 and 2",
			repeats, maxRepeats)
	}

	activities, repeats, maxRepeats = applyEffectiveBlockShape(
		record, true, model.CountRange{}, model.CountRange{}, 0, 4)
	if activities != (model.CountRange{}) || repeats != (model.CountRange{}) || maxRepeats != 0 {
		t.Errorf("explicit extraction = %v/%v max %d, want exempt zeroes",
			activities, repeats, maxRepeats)
	}

	shapeOnly := &pipeline.BlockShapeRecord{
		ActivitiesMin: 2, ActivitiesMax: 2, ServablePool: 2,
	}
	activities, repeats, maxRepeats = applyEffectiveBlockShape(
		shapeOnly, false, declaredActivities, declaredRepeats, 3, 0)
	if activities != (model.CountRange{Min: 2, Max: 2}) ||
		repeats != declaredRepeats || maxRepeats != 3 {
		t.Errorf("repeats-less record = %v/%v max %d, want shape only",
			activities, repeats, maxRepeats)
	}
}
