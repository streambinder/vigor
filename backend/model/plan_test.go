package model

import "testing"

func planFixtureDays() []PlanDay {
	rest := 90
	weight := 60.0
	return []PlanDay{
		{
			ID:    "day-a",
			Label: "A",
			Work: []PlanSection{{
				ID: "section-a",
				Blocks: []PlanBlock{{
					ID:      "block-a",
					Repeats: 4,
					Rest:    &rest,
					Slots: []PlanSlot{{
						ID: "slot-a",
						Alternatives: []PlanAlternative{
							{ExerciseID: "bench-press", Reps: 8, WeightKg: &weight, Rest: &rest},
							{ExerciseID: "chest-press", Reps: 12},
						},
					}},
				}},
			}},
		},
		{
			ID:    "day-b",
			Label: "B",
			Work: []PlanSection{{
				ID: "section-b",
				Blocks: []PlanBlock{{
					ID:      "block-b",
					Repeats: 3,
					Slots: []PlanSlot{{
						ID:           "slot-b",
						Alternatives: []PlanAlternative{{ExerciseID: "plank", Duration: 45}},
					}},
				}},
			}},
		},
	}
}

func TestValidatePlanAcceptsFixture(t *testing.T) {
	exercises := map[string]bool{"bench-press": true, "chest-press": true, "plank": true}
	if err := ValidatePlan("Plan", planFixtureDays(), exercises, map[string]bool{}); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
}

func TestValidatePlanRejects(t *testing.T) {
	exercises := map[string]bool{"bench-press": true, "chest-press": true, "plank": true}
	cases := []struct {
		name string
		days []PlanDay
	}{
		{"", planFixtureDays()},
		{"Plan", nil},
	}
	for _, tc := range cases {
		if err := ValidatePlan(tc.name, tc.days, exercises, nil); err == nil {
			t.Fatalf("case %q accepted", tc.name)
		}
	}

	mutate := func(fn func(days []PlanDay)) []PlanDay {
		days := planFixtureDays()
		fn(days)
		return days
	}
	rejects := [][]PlanDay{
		mutate(func(d []PlanDay) { d[0].ID = "" }),
		mutate(func(d []PlanDay) { d[1].ID = "day-a" }),
		mutate(func(d []PlanDay) { d[0].Work = nil }),
		mutate(func(d []PlanDay) { d[0].Work[0].Blocks[0].Repeats = 0 }),
		mutate(func(d []PlanDay) { d[0].Work[0].Blocks[0].Slots = nil }),
		mutate(func(d []PlanDay) { d[0].Work[0].Blocks[0].Slots[0].Alternatives = nil }),
		mutate(func(d []PlanDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].ExerciseID = "unknown-exercise"
		}),
		mutate(func(d []PlanDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Duration = 30
		}),
		mutate(func(d []PlanDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Reps = 0
		}),
		mutate(func(d []PlanDay) {
			neg := -1
			d[0].Work[0].Blocks[0].Rest = &neg
		}),
		mutate(func(d []PlanDay) {
			neg := -1.0
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].WeightKg = &neg
		}),
		mutate(func(d []PlanDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Modifiers = []string{"unknown-modifier"}
		}),
	}
	for i, days := range rejects {
		if err := ValidatePlan("Plan", days, exercises, map[string]bool{}); err == nil {
			t.Fatalf("reject case %d accepted", i)
		}
	}
}

func TestNextPlanDayID(t *testing.T) {
	days := planFixtureDays()
	if got := NextPlanDayID(days, ""); got != "day-a" {
		t.Fatalf("no completion: got %q", got)
	}
	if got := NextPlanDayID(days, "day-a"); got != "day-b" {
		t.Fatalf("after A: got %q", got)
	}
	if got := NextPlanDayID(days, "day-b"); got != "day-a" {
		t.Fatalf("after B wraps: got %q", got)
	}
	if got := NextPlanDayID(days, "deleted-day"); got != "day-a" {
		t.Fatalf("deleted last day: got %q", got)
	}
	if got := NextPlanDayID(nil, "day-a"); got != "" {
		t.Fatalf("empty days: got %q", got)
	}
}

func TestPlanExerciseIDsAndFindDay(t *testing.T) {
	days := planFixtureDays()
	ids := PlanExerciseIDs(days)
	if len(ids) != 3 || ids[0] != "bench-press" || ids[2] != "plank" {
		t.Fatalf("exercise ids: %v", ids)
	}
	day, ok := FindPlanDay(days, "day-b")
	if !ok || day.Label != "B" {
		t.Fatalf("find day: %v %v", day, ok)
	}
	if _, ok := FindPlanDay(days, "day-x"); ok {
		t.Fatal("unknown day found")
	}
}
