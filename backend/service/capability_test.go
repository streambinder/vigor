package service

import "testing"

func TestProgressiveMargin(t *testing.T) {
	tests := []struct {
		completed int
		expected  float64
	}{
		{0, 45.0},
		{1, 35.0},
		{2, 35.0},
		{3, 25.0},
		{4, 25.0},
		{5, 15.0},
		{10, 15.0},
		{100, 15.0},
	}

	for _, tt := range tests {
		got := ProgressiveMargin(tt.completed)
		if got != tt.expected {
			t.Errorf("ProgressiveMargin(%d) = %v, want %v", tt.completed, got, tt.expected)
		}
	}
}

func TestShuffleMaxDifficulty(t *testing.T) {
	if _, capped := alternativeMaxDifficulty(map[string]float64{}, "back", 22.5); capped {
		t.Error("no baseline capped the shuffle ceiling, want the cycle 044 bypass")
	}
	maxAllowed, capped := alternativeMaxDifficulty(map[string]float64{"back": 50}, "back", 22.5)
	if !capped || maxAllowed != 72.5 {
		t.Errorf("baseline ceiling = %v capped %v, want 72.5 capped", maxAllowed, capped)
	}
}
