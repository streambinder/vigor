package vigor

import (
	"encoding/json"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/lifecycle/athlete"
)

// Cycle 085: the served-to-target ratio reads the recorded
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

// Cycle 082: accelerated targets record the fresh modifier
// and their exercise IDs for the blocked-muscle assert.
func TestAcceleratedTargetsFreshModifier(t *testing.T) {
	load := pipeline.LoadProgramming{LoadTargets: []pipeline.LoadTarget{
		{
			ExerciseID: "press", Kind: "anchor", WeightKg: 100,
			PreScalingWeightKg: 100, ScalingReason: "readiness acceleration",
		},
		{
			ExerciseID: "row", Kind: "anchor", WeightKg: 80,
			PreScalingWeightKg: 80, ScalingReason: "joint-pain caution",
		},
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
	modifier, ids := acceleratedTargets(training, []athlete.Activity{
		{ExerciseID: "press", Phase: "work", WeightKG: 105},
		{ExerciseID: "row", Phase: "work", WeightKG: 72},
	})
	if modifier != 1.05 || len(ids) != 1 || ids[0] != "press" {
		t.Fatalf("modifier %v ids %v, want 1.05/[press]", modifier, ids)
	}
	if modifier, ids := acceleratedTargets(&model.Training{}, nil); modifier != 0 || ids != nil {
		t.Fatalf("no trajectory = %v/%v, want none", modifier, ids)
	}
}
