package model

import "testing"

func schedaFixtureDays() []SchedaDay {
	rest := 90
	weight := 60.0
	return []SchedaDay{
		{
			ID:    "day-a",
			Label: "A",
			Work: []SchedaSection{{
				ID: "section-a",
				Blocks: []SchedaBlock{{
					ID:      "block-a",
					Repeats: 4,
					Rest:    &rest,
					Slots: []SchedaSlot{{
						ID: "slot-a",
						Alternatives: []SchedaAlternative{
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
			Work: []SchedaSection{{
				ID: "section-b",
				Blocks: []SchedaBlock{{
					ID:      "block-b",
					Repeats: 3,
					Slots: []SchedaSlot{{
						ID:           "slot-b",
						Alternatives: []SchedaAlternative{{ExerciseID: "plank", Duration: 45}},
					}},
				}},
			}},
		},
	}
}

func TestValidateSchedaAcceptsFixture(t *testing.T) {
	exercises := map[string]bool{"bench-press": true, "chest-press": true, "plank": true}
	if err := ValidateScheda("Scheda", schedaFixtureDays(), exercises, map[string]bool{}); err != nil {
		t.Fatalf("valid scheda rejected: %v", err)
	}
}

func TestValidateSchedaRejects(t *testing.T) {
	exercises := map[string]bool{"bench-press": true, "chest-press": true, "plank": true}
	cases := []struct {
		name string
		days []SchedaDay
	}{
		{"", schedaFixtureDays()},
		{"Scheda", nil},
	}
	for _, tc := range cases {
		if err := ValidateScheda(tc.name, tc.days, exercises, nil); err == nil {
			t.Fatalf("case %q accepted", tc.name)
		}
	}

	mutate := func(fn func(days []SchedaDay)) []SchedaDay {
		days := schedaFixtureDays()
		fn(days)
		return days
	}
	rejects := [][]SchedaDay{
		mutate(func(d []SchedaDay) { d[0].ID = "" }),
		mutate(func(d []SchedaDay) { d[1].ID = "day-a" }),
		mutate(func(d []SchedaDay) { d[0].Work = nil }),
		mutate(func(d []SchedaDay) { d[0].Work[0].Blocks[0].Repeats = 0 }),
		mutate(func(d []SchedaDay) { d[0].Work[0].Blocks[0].Slots = nil }),
		mutate(func(d []SchedaDay) { d[0].Work[0].Blocks[0].Slots[0].Alternatives = nil }),
		mutate(func(d []SchedaDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].ExerciseID = "unknown-exercise"
		}),
		mutate(func(d []SchedaDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Duration = 30
		}),
		mutate(func(d []SchedaDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Reps = 0
		}),
		mutate(func(d []SchedaDay) {
			neg := -1
			d[0].Work[0].Blocks[0].Rest = &neg
		}),
		mutate(func(d []SchedaDay) {
			neg := -1.0
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].WeightKg = &neg
		}),
		mutate(func(d []SchedaDay) {
			d[0].Work[0].Blocks[0].Slots[0].Alternatives[0].Modifiers = []string{"unknown-modifier"}
		}),
	}
	for i, days := range rejects {
		if err := ValidateScheda("Scheda", days, exercises, map[string]bool{}); err == nil {
			t.Fatalf("reject case %d accepted", i)
		}
	}
}

func TestNextSchedaDayID(t *testing.T) {
	days := schedaFixtureDays()
	if got := NextSchedaDayID(days, ""); got != "day-a" {
		t.Fatalf("no completion: got %q", got)
	}
	if got := NextSchedaDayID(days, "day-a"); got != "day-b" {
		t.Fatalf("after A: got %q", got)
	}
	if got := NextSchedaDayID(days, "day-b"); got != "day-a" {
		t.Fatalf("after B wraps: got %q", got)
	}
	if got := NextSchedaDayID(days, "deleted-day"); got != "day-a" {
		t.Fatalf("deleted last day: got %q", got)
	}
	if got := NextSchedaDayID(nil, "day-a"); got != "" {
		t.Fatalf("empty days: got %q", got)
	}
}

func TestSchedaExerciseIDsAndFindDay(t *testing.T) {
	days := schedaFixtureDays()
	ids := SchedaExerciseIDs(days)
	if len(ids) != 3 || ids[0] != "bench-press" || ids[2] != "plank" {
		t.Fatalf("exercise ids: %v", ids)
	}
	day, ok := FindSchedaDay(days, "day-b")
	if !ok || day.Label != "B" {
		t.Fatalf("find day: %v %v", day, ok)
	}
	if _, ok := FindSchedaDay(days, "day-x"); ok {
		t.Fatal("unknown day found")
	}
}
