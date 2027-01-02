package actor

import (
	"strings"
	"testing"
)

// Cycle 089: the variant schema is closed and validated
// against the knowledge vocabulary.
func TestValidateVariantActions(t *testing.T) {
	vocab := Vocabulary{
		Goals:     []string{"hypertrophy", "endurance"},
		Exercises: []string{"push-up", "goblet-squat"},
	}
	plan := WeekPlan{Days: make([]DayIntention, 7)}
	for i := range plan.Days {
		plan.Days[i] = DayIntention{Action: "rest", Event: "none"}
	}
	plan.Days[0] = DayIntention{
		Action: "train", DurationMin: 45, Event: "none",
		Goals: []string{"endurance"},
		VariantActions: []VariantAction{
			{Kind: "refine", Text: "easier on the joints"},
			{Kind: "alternative-catalog", Exercise: "push-up"},
			{Kind: "flow", DurationMin: 15, Muscles: []string{"core"}},
			{Kind: "plan-day"},
			{Kind: "progress-read"},
		},
	}
	if err := Validate(plan, vocab); err != nil {
		t.Fatalf("valid variant plan rejected: %v", err)
	}
	invalid := []struct {
		name   string
		mutate func(*DayIntention)
	}{
		{"unknown kind", func(d *DayIntention) {
			d.VariantActions = []VariantAction{{Kind: "teleport"}}
		}},
		{"refine without critique", func(d *DayIntention) {
			d.VariantActions = []VariantAction{{Kind: "refine"}}
		}},
		{"catalog without exercise", func(d *DayIntention) {
			d.VariantActions = []VariantAction{{Kind: "alternative-catalog"}}
		}},
		{"catalog unknown exercise", func(d *DayIntention) {
			d.VariantActions = []VariantAction{
				{Kind: "alternative-catalog", Exercise: "moon-lift"},
			}
		}},
		{"flow duration out of band", func(d *DayIntention) {
			d.VariantActions = []VariantAction{{Kind: "flow", DurationMin: 45}}
		}},
		{"flow unknown muscle", func(d *DayIntention) {
			d.VariantActions = []VariantAction{
				{Kind: "flow", DurationMin: 15, Muscles: []string{"wings"}},
			}
		}},
		{"unknown session goal", func(d *DayIntention) {
			d.Goals = []string{"teleportation"}
		}},
	}
	for _, tc := range invalid {
		day := DayIntention{Action: "train", DurationMin: 45, Event: "none"}
		tc.mutate(&day)
		bad := WeekPlan{Days: make([]DayIntention, 7)}
		for i := range bad.Days {
			bad.Days[i] = DayIntention{Action: "rest", Event: "none"}
		}
		bad.Days[0] = day
		if err := Validate(bad, vocab); err == nil {
			t.Errorf("%s accepted", tc.name)
		}
	}
	prompt := systemPrompt(vocab)
	for _, kind := range VariantActionKinds {
		if !strings.Contains(prompt, kind) {
			t.Errorf("system prompt missing variant kind %s", kind)
		}
	}
}
