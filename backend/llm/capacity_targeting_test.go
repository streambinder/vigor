package llm

import (
	"context"
	"strings"
	"testing"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Cycle 044: the capacity state derives from recorded work on
// the load-restraint boundary. A hard chest session yesterday
// loads chest weekly and recent; back stays untouched at zero;
// an explicit chest ask annotates requested without resting.
func TestCapacityDerivation(t *testing.T) {
	fb := deriveMuscleFeedback(recentLoadRequest(20, 8, nil), elementResolution{}, false)
	chest := fb.capacity["chest"]
	if chest.WeeklySets != 8 || !chest.HasLoad || chest.Tier != model.LoadTierHard {
		t.Fatalf("chest capacity = %+v, want 8 weekly sets, hard load", chest)
	}
	if chest.HoursAgo < 19 || chest.HoursAgo > 21 || chest.DrivingSets != 8 {
		t.Fatalf("chest driving load = %+v, want about 20h ago, 8 sets", chest)
	}
	back := fb.capacity["back"]
	if back.WeeklySets != 0 || back.HasLoad {
		t.Fatalf("back capacity = %+v, want untouched zero", back)
	}
	if fb.weeklySeries["chest"] != 8 || fb.weeklySeries["arms"] != 4 {
		t.Fatalf("weekly series = %v, want chest 8, arms 4 secondary", fb.weeklySeries)
	}

	// Moderate recent load marks cautious, never rest.
	fb = deriveMuscleFeedback(recentLoadRequest(10, 3, nil), elementResolution{}, false)
	if !fb.capacity["chest"].Cautious || fb.rest["chest"] {
		t.Fatalf("moderate capacity = %+v rest %v, want cautious only",
			fb.capacity["chest"], fb.rest)
	}

	// Explicit ask annotates requested and beats the rest.
	req := recentLoadRequest(20, 8, nil)
	req.Muscles = []string{"chest"}
	fb = deriveMuscleFeedback(req, elementResolution{}, false)
	if !fb.capacity["chest"].Requested || fb.rest["chest"] {
		t.Fatalf("requested capacity = %+v rest %v", fb.capacity["chest"], fb.rest)
	}

	// Partner generation and explicit programs derive no
	// capacity state, on the load-restraint boundary.
	req = recentLoadRequest(20, 8, nil)
	req.PartnerGeneration = true
	if fb = deriveMuscleFeedback(req, elementResolution{}, false); fb.capacity != nil {
		t.Fatalf("partner capacity = %v, want nil", fb.capacity)
	}
	req = recentLoadRequest(20, 8, nil)
	if fb = deriveMuscleFeedback(req, elementResolution{}, true); fb.capacity != nil {
		t.Fatalf("explicit program capacity = %v, want nil", fb.capacity)
	}
}

// The rendered state carries zeros, the overlap warning rides
// the template header, and annotations name cautious and
// requested groups. Empty capacity renders no section.
func TestRenderMuscleCapacity(t *testing.T) {
	capacity := map[string]muscleCapacity{
		"chest": {
			WeeklySets: 14.5, HasLoad: true, Tier: model.LoadTierHard,
			HoursAgo: 30, DrivingSets: 7,
		},
		"back": {Cautious: true},
		"arms": {Requested: true},
	}
	rendered := renderMuscleCapacity([]string{"chest", "back", "arms"}, capacity)
	for _, part := range []string{
		"chest: 14.5 fractional sets in the last 7 days; hard load 30h ago (7.0 fractional sets)",
		"back: 0.0 fractional sets in the last 7 days; no recorded load in the last 72h; cautious",
		"arms: 0.0 fractional sets in the last 7 days; no recorded load in the last 72h; explicitly requested",
	} {
		if !strings.Contains(rendered, part) {
			t.Errorf("rendered capacity missing %q:\n%s", part, rendered)
		}
	}
	if got := renderMuscleCapacity([]string{"chest"}, nil); got != "" {
		t.Errorf("empty capacity rendered %q, want empty", got)
	}

	state := muscleTargetingState(nil, nil, nil, []string{"chest", "back"},
		map[string]int{"chest": 5, "back": 5}, pipeline.ConstraintExtraction{},
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		pipeline.HistoryAnalysis{}, rendered, "", "", "")
	if !strings.Contains(state, "Per-muscle capacity state") ||
		!strings.Contains(state, "never add them") {
		t.Errorf("targeting state misses the capacity section:\n%s", state)
	}
}

// The why factor exists only when a group carries a signal, so
// an all-zero state never offers capacity as the driver.
func TestCapacityWhyFactor(t *testing.T) {
	if detail := capacityWhyDetail(map[string]muscleCapacity{"chest": {}}); detail != "" {
		t.Fatalf("all-zero why detail = %q, want empty", detail)
	}
	capacity := map[string]muscleCapacity{
		"chest": {WeeklySets: 14.5, HasLoad: true, Tier: model.LoadTierHard, HoursAgo: 30},
		"back":  {WeeklySets: 2},
	}
	options := targetingWhyOptions(nil, nil, nil,
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		pipeline.HistoryAnalysis{}, pipeline.ConstraintExtraction{}, capacity)
	detail, ok := options["capacity"]
	if !ok || !strings.Contains(detail, "chest 14.5") ||
		!strings.Contains(detail, "hard load 30h ago") ||
		!strings.Contains(detail, "back 2.0") {
		t.Fatalf("capacity why option = %q, %v", detail, ok)
	}
}

// The targeting node judges against the capacity lines and
// offers the capacity why factor beside the other factors.
func TestMuscleTargetingNodeCapacityState(t *testing.T) {
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"muscle:back":   {Score: 1.9},
		"muscle:chest":  {Score: 0.8},
		"targeting:why": {Choice: "capacity"},
	}}
	installFakeDecisionClient(t, fake)
	capacity := map[string]muscleCapacity{
		"chest": {
			WeeklySets: 18, HasLoad: true, Tier: model.LoadTierHard,
			HoursAgo: 50, DrivingSets: 8, Cautious: true,
		},
		"back": {},
	}
	_, step, err := runMuscleTargetingNode(context.Background(), "",
		nil, nil, nil, []model.Goal{{ID: "hypertrophy", Description: "muscle mass"}},
		map[string]int{"back": 12, "chest": 10},
		pipeline.ConstraintExtraction{},
		pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		pipeline.HistoryAnalysis{}, "", false, NodeKnowledge{},
		NewKnowledgeTracker(), nil, capacity,
	)
	if err != nil {
		t.Fatalf("runMuscleTargetingNode: %v", err)
	}
	joined := strings.Join(fake.lastStates, "\n")
	if !strings.Contains(joined, "chest: 18.0 fractional sets") ||
		!strings.Contains(joined, "back: 0.0 fractional sets") {
		t.Fatalf("targeting state misses capacity lines:\n%s", joined)
	}
	q, ok := whyQuestionsOf(t, fake)["targeting:why"]
	if !ok {
		t.Fatal("targeting:why was not asked")
	}
	if _, ok := q.Options["capacity"]; !ok {
		t.Fatalf("why options = %v, missing capacity", q.Options)
	}
	answers := map[string]string{}
	for _, a := range step.DM.Data().Answers {
		answers[a.ID] = a.Choice
	}
	if answers["targeting:why"] != "capacity" {
		t.Fatalf("why answer = %q, want capacity recorded", answers["targeting:why"])
	}
}
