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
