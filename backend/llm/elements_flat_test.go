package llm

import (
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Cycle 034: equipment is flat. Excluding an equipment id bans
// exactly the exercises that mention it; a removed generic
// category bans nothing, and cable does not ban its stations.
func TestExclusionBansExactEquipment(t *testing.T) {
	station := model.Exercise{ID: "lat-pulldown", Equipment: []string{"cable lat pulldown machine"}}
	cable := model.Exercise{ID: "cable-fly", Equipment: []string{"cable"}}
	for _, tc := range []struct {
		excluded string
		exercise model.Exercise
		want     bool
	}{
		{"cable lat pulldown machine", station, true},
		{"cable", station, false},
		{"cable", cable, true},
		{"leverage machine", station, false},
	} {
		element := pipeline.ExplicitElement{EquipmentID: tc.excluded}
		if got := exclusionBans(element, tc.exercise); got != tc.want {
			t.Errorf("exclusionBans(%q, %s) = %v, want %v",
				tc.excluded, tc.exercise.ID, got, tc.want)
		}
	}
}
