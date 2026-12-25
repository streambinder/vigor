package prompt

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

func TestReadinessUserLoadState(t *testing.T) {
	avg, max := 141, 172
	load := model.LoadState{Sessions: []model.SessionLoad{{
		HoursAgo:       20,
		DurationMins:   45,
		FractionalSets: map[string]float64{"chest": 8, "arms": 4},
		Challenge:      map[string]int{"chest": 2},
		AvgHR:          &avg,
		MaxHR:          &max,
	}}}
	out := ReadinessUser(nil, load)
	for _, want := range []string{
		"20 hours ago, 45min", "chest 8.0 sets (challenge 2)",
		"arms 4.0 sets", "avg HR 141", "max HR 172",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("readiness state %q misses %q", out, want)
		}
	}
	if strings.Contains(out, "back") {
		t.Errorf("untrained group rendered: %q", out)
	}

	empty := ReadinessUser(nil, model.LoadState{})
	if !strings.Contains(empty, "No Vigor sessions in the last 72 hours.") {
		t.Errorf("empty readiness state = %q", empty)
	}
}

func TestExternalWorkoutLineAbsentHR(t *testing.T) {
	withHR := externalWorkoutLine(model.ExternalWorkoutSummary{
		HoursAgo: 5, ExerciseType: "run", DurationMins: 40,
		AvgHR: intPtr(150), MaxHR: intPtr(178),
	})
	if withHR != "5 hours ago: run, 40min, avg HR 150, max HR 178" {
		t.Fatalf("external line = %q", withHR)
	}
	without := externalWorkoutLine(model.ExternalWorkoutSummary{
		HoursAgo: 30, ExerciseType: "ride", DurationMins: 60,
	})
	if without != "30 hours ago: ride, 60min" || strings.Contains(without, "light") {
		t.Fatalf("absent HR rendered as more than absent: %q", without)
	}
}

func intPtr(value int) *int { return &value }
