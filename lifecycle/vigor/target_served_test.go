package vigor

import (
	"encoding/json"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/lifecycle/athlete"
)

// Cycle 080: the served-to-target ratio reads the recorded
// load targets, explicit doses counted apart.
func TestTargetServedRatio(t *testing.T) {
	load := pipeline.LoadProgramming{LoadTargets: []pipeline.LoadTarget{
		{ExerciseID: "squat", Kind: "explicit", WeightKg: 140},
		{ExerciseID: "press", Kind: "prior", WeightKg: 50},
		{ExerciseID: "row", Kind: "anchor", WeightKg: 80},
	}}
	raw, err := json.Marshal(load)
	if err != nil {
		t.Fatal(err)
	}
	training := &model.Training{Trajectory: &model.Trajectory{
		Steps: []model.ModelStep{{
			Step: string(pipeline.StepProgramLoad),
			LLM:  datatypes.NewJSONType(model.LLMStep{Output: string(raw)}),
		}},
	}}
	ratio, count, explicit := targetServed(training, []athlete.Activity{
		{ExerciseID: "squat", Phase: "work", WeightKG: 140},
		{ExerciseID: "press", Phase: "work", WeightKG: 25},
		{ExerciseID: "row", Phase: "warmup", WeightKG: 80},
	})
	if count != 2 || explicit != 1 || ratio != 0.75 {
		t.Fatalf("ratio %v count %d explicit %d, want 0.75/2/1",
			ratio, count, explicit)
	}
	if ratio, count, _ := targetServed(&model.Training{}, nil); ratio != 0 || count != 0 {
		t.Fatalf("no trajectory = %v/%d, want none", ratio, count)
	}
}
