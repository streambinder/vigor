package oracle

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Cycle 089: session goals judge against the served record,
// plan slot modifiers measure, flow checks band duration
// and poses, oracle version 8.
func TestVariantChecks(t *testing.T) {
	if Version != 8 {
		t.Fatalf("oracle version %d, want 8", Version)
	}
	profile, _ := profiles.ByID("young-novice")
	planID := uuid.New()
	day := model.PlanDay{
		ID: "day-1",
		Work: []model.PlanSection{{
			Blocks: []model.PlanBlock{{
				Repeats: 3,
				Slots: []model.PlanSlot{{
					ID: "slot-1",
					Alternatives: []model.PlanAlternative{{
						ExerciseID: "push-up", Reps: 10,
						Modifiers: []string{"weighted vest"},
					}},
				}},
			}},
		}},
	}
	res := Evaluate(Input{
		Training: &model.Training{
			Methodology: "plan", PlanID: &planID,
			Goals:        pq.StringArray{"endurance"},
			PlanSnapshot: datatypes.NewJSONType(&day),
		},
		Profile:           profile,
		RequestedDuration: 45,
		SessionGoals:      []string{"endurance", "hypertrophy"},
		Activities: []athlete.Activity{{
			ExerciseID: "push-up", Phase: "work", Sets: 3,
			Modifiers:      []string{"weighted vest"},
			PrimaryMuscles: []string{"chest"},
		}},
	})
	if res.Metrics["session_goal_count"] != 2 ||
		res.Metrics["session_goal_hit_rate"] != 0.5 {
		t.Errorf("session goal metrics %v", res.Metrics)
	}
	found := false
	for _, anomaly := range res.Anomalies {
		if strings.HasPrefix(anomaly, "session_goals_mismatch") {
			found = true
		}
	}
	if !found {
		t.Errorf("session goals mismatch missing: %v", res.Anomalies)
	}
	if res.Metrics["plan_slot_modifier_count"] != 1 ||
		res.Metrics["plan_slot_modifier_served_count"] != 1 {
		t.Errorf("slot modifier metrics %v", res.Metrics)
	}
	flow := EvaluateFlow(15, 12)
	if len(flow.Anomalies) != 0 || flow.Metrics["flow_pose_count"] != 12 {
		t.Errorf("flow ok judged wrong: %+v", flow)
	}
	flow = EvaluateFlow(45, 0)
	if len(flow.Anomalies) != 2 {
		t.Errorf("flow band anomalies %v", flow.Anomalies)
	}
}
