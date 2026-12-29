package model

import "testing"

func TestLoadClassValidate(t *testing.T) {
	valid := LoadClass{
		ID: "fixture", Mechanic: "compound",
		PrimaryMuscles:     []string{"chest"},
		StepPercentMin:     5,
		StepPercentMax:     7.5,
		DecreasePercent:    10,
		BodyweightFraction: 0.35,
		PriorFraction:      0.8,
		RoundingKg:         0.5,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid class rejected: %v", err)
	}
	cases := map[string]func(*LoadClass){
		"no id":          func(c *LoadClass) { c.ID = "" },
		"no mechanic":    func(c *LoadClass) { c.Mechanic = "" },
		"no muscles":     func(c *LoadClass) { c.PrimaryMuscles = nil },
		"step over band": func(c *LoadClass) { c.StepPercentMax = 12 },
		"step inverted":  func(c *LoadClass) { c.StepPercentMin = 9 },
		"decrease unusable": func(c *LoadClass) {
			c.DecreasePercent = 100
		},
		"prior unusable": func(c *LoadClass) { c.PriorFraction = 0 },
		"rounding unusable": func(c *LoadClass) {
			c.RoundingKg = 0
		},
	}
	for name, mutate := range cases {
		class := valid
		mutate(&class)
		if err := class.Validate(); err == nil {
			t.Errorf("%s accepted, want error", name)
		}
	}
}

func TestLoadClassFor(t *testing.T) {
	classes := []LoadClass{
		{ID: "generic", Mechanic: "compound", PrimaryMuscles: []string{"chest", "back"}},
		{ID: "typed", Mechanic: "compound", PrimaryMuscles: []string{"chest", "back"}, ExerciseTypes: []string{"machines_cables"}},
		{ID: "narrow", Mechanic: "compound", PrimaryMuscles: []string{"chest"}},
		{ID: "isolation", Mechanic: "isolation", PrimaryMuscles: []string{"chest"}},
	}
	ex := Exercise{Mechanic: "compound", PrimaryMuscles: []string{"chest"}, Type: "free_weights"}
	if got, ok := LoadClassFor(classes, ex); !ok || got.ID != "narrow" {
		t.Errorf("narrow generic wins: %v %v", got.ID, ok)
	}
	ex.Type = "machines_cables"
	if got, ok := LoadClassFor(classes, ex); !ok || got.ID != "typed" {
		t.Errorf("typed wins: %v %v", got.ID, ok)
	}
	ex = Exercise{Mechanic: "compound", PrimaryMuscles: []string{"legs"}, Type: "free_weights"}
	if _, ok := LoadClassFor(classes, ex); ok {
		t.Error("no match must report no class")
	}
	// Row order never decides: equal specificity breaks by ID.
	tied := []LoadClass{
		{ID: "b-class", Mechanic: "compound", PrimaryMuscles: []string{"chest"}},
		{ID: "a-class", Mechanic: "compound", PrimaryMuscles: []string{"chest"}},
	}
	ex = Exercise{Mechanic: "compound", PrimaryMuscles: []string{"chest"}}
	if got, _ := LoadClassFor(tied, ex); got.ID != "a-class" {
		t.Errorf("tie breaks by ID: %v", got.ID)
	}
}
