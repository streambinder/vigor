package llm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/streambinder/vigor/dm"
	dmprompt "github.com/streambinder/vigor/dm/prompt"
	"github.com/streambinder/vigor/model"
)

func TestReadinessOutputParsing(t *testing.T) {
	raw := []byte("Here is the assessment:\n{\"score\": 120, \"level\": \"purple\", \"summary\": \" rest \"}\n")
	raw = extractJSON(raw)
	if string(raw) != "{\"score\": 120, \"level\": \"purple\", \"summary\": \" rest \"}" {
		t.Fatalf("extractJSON mangled payload: %s", raw)
	}
}

func TestReadinessScore(t *testing.T) {
	cases := []struct {
		raw  float64
		want int
	}{
		{0, 0},
		{0.5, 16},
		{1, 32},
		{1.5, 44},
		{2, 56},
		{2.5, 68},
		{3, 79},
		{3.5, 87},
		{4, 94},
	}
	for _, c := range cases {
		if got := readinessScore(c.raw); got != c.want {
			t.Errorf("readinessScore(%v) = %d, want %d", c.raw, got, c.want)
		}
	}
	if got := readinessScore(0.55); got != 18 {
		t.Errorf("readinessScore(0.55) = %d, want 18", got)
	}
	if got := readinessScore(3.9); got != 93 {
		t.Errorf("readinessScore(3.9) = %d, want 93", got)
	}
}

func TestGenReadiness(t *testing.T) {
	good := &model.HealthSnapshot{
		SleepPresent: true, SleepHours: 8.0, SleepBaseline: 7.6,
		HRVPresent: true, HRVHasZScore: true, HRVZScore: 0.5,
		RHRPresent: true, RHRBaseline: 57, RHRDeviationBpm: 1,
	}
	poor := &model.HealthSnapshot{
		SleepPresent: true, SleepHours: 5.5, SleepBaseline: 7.5, SleepDeviation: -26.7,
		HRVPresent: true, HRVHasZScore: true, HRVZScore: -1.3,
		RHRPresent: true, RHRBaseline: 58, RHRDeviationBpm: 4,
	}

	t.Run("green asks one score question and returns the score only", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"readiness": {Score: 3.9},
		}}
		installFakeDecisionClient(t, fake)
		resp, step, err := GenReadiness(good, model.LoadState{})
		if err != nil {
			t.Fatalf("GenReadiness = %v", err)
		}
		if resp.Score != 93 {
			t.Errorf("GenReadiness green = %+v", resp)
		}
		if step.ModelName() != "typesafe/jev-1.13" {
			t.Errorf("step model = %q", step.ModelName())
		}
		if len(fake.calls) != 1 || len(fake.calls[0]) != 1 {
			t.Fatalf("calls = %v", fake.calls)
		}
		q := fake.calls[0][0]
		if q.ID != "readiness" || q.Kind != dm.KindScore || q.Instructions != dmprompt.ReadinessInstructions() {
			t.Errorf("question = %+v", q)
		}
		if len(q.Levels) != len(readinessLevels) {
			t.Errorf("levels = %v", q.Levels)
		}
		if len(fake.lastStates) != 1 || !strings.Contains(fake.lastStates[0], "Recovery snapshot") {
			t.Errorf("state = %q", fake.lastStates)
		}
	})

	t.Run("red returns the mapped score only", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"readiness": {Score: 0.55},
		}}
		installFakeDecisionClient(t, fake)
		resp, _, err := GenReadiness(poor, model.LoadState{})
		if err != nil {
			t.Fatalf("GenReadiness = %v", err)
		}
		if resp.Score != 18 {
			t.Errorf("GenReadiness red = %+v", resp)
		}
	})

	t.Run("missing metric still maps the score", func(t *testing.T) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{
			"readiness": {Score: 2.71},
		}}
		installFakeDecisionClient(t, fake)
		snap := &model.HealthSnapshot{SleepPresent: true, SleepHours: 5.4}
		resp, _, err := GenReadiness(snap, model.LoadState{})
		if err != nil {
			t.Fatalf("GenReadiness = %v", err)
		}
		if resp.Score != 72 {
			t.Errorf("GenReadiness sleep-only = %+v", resp)
		}
	})

	t.Run("decision client error fails the probe", func(t *testing.T) {
		fake := &fakeDecisionClient{err: errors.New("decision model down")}
		installFakeDecisionClient(t, fake)
		if _, _, err := GenReadiness(good, model.LoadState{}); err == nil {
			t.Error("decision error must fail GenReadiness")
		}
	})

	t.Run("out of range score fails the probe", func(t *testing.T) {
		for _, raw := range []float64{5.0, -0.5} {
			fake := &fakeDecisionClient{answers: map[string]dm.Answer{
				"readiness": {Score: raw},
			}}
			installFakeDecisionClient(t, fake)
			if _, _, err := GenReadiness(good, model.LoadState{}); err == nil {
				t.Errorf("raw score %v must fail GenReadiness", raw)
			}
		}
	})

	t.Run("decision client timeout fails the probe", func(t *testing.T) {
		fake := &fakeDecisionClient{err: context.DeadlineExceeded}
		installFakeDecisionClient(t, fake)
		if _, _, err := GenReadiness(good, model.LoadState{}); err == nil {
			t.Error("timeout must fail GenReadiness")
		}
	})
}
