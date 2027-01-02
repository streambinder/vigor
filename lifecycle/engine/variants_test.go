package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/report"
	"github.com/streambinder/vigor/lifecycle/vigor"
)

func readSessions(t *testing.T, out string) []report.SessionRecord {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(out, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []report.SessionRecord
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var row report.SessionRecord
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

// Cycle 089: a stub month exercises every guarantee variant
// and the coverage counters prove it from the evidence.
func TestVariantGuaranteeMonth(t *testing.T) {
	for _, id := range []string{"advanced-strength-plateau", "plan-user"} {
		profile, _ := profiles.ByID(id)
		out := filepath.Join(t.TempDir(), id)
		manifest, err := engine.Run(context.Background(), engine.Config{
			Profile: profile, Length: "1m", Seed: 42,
			Start:       time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
			Actor:       actor.NewStub(42),
			Adapter:     vigor.NewFake(),
			OutDir:      out,
			FeaturesDir: filepath.Join("..", "..", "knowledge", "features"),
			Feedback:    engine.FeedbackChallengeOnly,
		})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		for _, feature := range []string{
			"flow-session", "plan-generate", "plan-deviations",
			"refine", "alternative-edit", "edit-override",
			"copy-training", "partner-generation", "partner-add",
			"session-goals", "duration-target", "delete-training",
			"plan-builder", "plan-edit", "plan-slot-modifiers",
			"pending-feedback", "progress-history",
		} {
			if manifest.FeatureCounters[feature] == 0 {
				t.Errorf("%s: %s never exercised", id, feature)
			}
		}
		queue := map[string]bool{}
		for _, row := range readSessions(t, out) {
			for key := range row.Metrics {
				if strings.HasPrefix(key, "variant_queue_") {
					queue[key] = true
				}
				if strings.HasPrefix(key, "variant_failed_") {
					t.Errorf("%s day %d: %s", id, row.Day, key)
				}
			}
		}
		if len(queue) != 10 {
			t.Errorf("%s: guarantee queue %v", id, queue)
		}
	}
}

// postponeAdapter postpones the first plan generation, then
// serves through the fake.
type postponeAdapter struct {
	*vigor.Fake
	postponed bool
}

func (a *postponeAdapter) Generate(req engine.GenerateRequest) (engine.Served, error) {
	if req.UsePlan && !a.postponed {
		a.postponed = true
		return engine.Served{}, fmt.Errorf(
			"%w: readiness 20, day day-1", engine.ErrPlanPostponed)
	}
	return a.Fake.Generate(req)
}

// Cycle 089: plan postpone is an outcome day, not a
// generation failure: no retry, no failure count, the run
// completes and the counter records it.
func TestPlanPostponeIsOutcome(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	adapter := &postponeAdapter{Fake: vigor.NewFake()}
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1m", Seed: 42,
		Start:   time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor:   actor.NewStub(42),
		Adapter: adapter,
		OutDir:  out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Outcome != "complete" || manifest.GenerationFailures != 0 {
		t.Fatalf("manifest %+v", manifest)
	}
	if manifest.FeatureCounters["plan-postpone"] != 1 {
		t.Errorf("plan-postpone counter %d",
			manifest.FeatureCounters["plan-postpone"])
	}
	postponed := 0
	for _, row := range readSessions(t, out) {
		if row.Action == "postpone" {
			postponed++
			if row.TrainingID != "" || row.Metrics["plan_postponed"] != 1 {
				t.Errorf("postpone record %+v", row)
			}
		}
	}
	if postponed != 1 {
		t.Errorf("postpone days %d, want 1", postponed)
	}
}

// Cycle 089: actor-proposed standalone and session variants
// dispose on their day in a short run without guarantees.
func TestActorVariantsShortRun(t *testing.T) {
	profile, _ := profiles.ByID("young-novice")
	plan := actor.WeekPlan{Days: []actor.DayIntention{
		{
			Action: "train", DurationMin: 45, Event: "none",
			Goals: []string{"endurance"},
			VariantActions: []actor.VariantAction{
				{Kind: "flow", DurationMin: 15},
				{Kind: "progress-read"},
				{Kind: "alternative-random"},
				{Kind: "edit-override"},
			},
		},
		{Action: "rest", Event: "none", VariantActions: []actor.VariantAction{
			{Kind: "refine", Text: "easier"},
		}},
		{Action: "rest", Event: "none"},
		{Action: "rest", Event: "none"},
		{Action: "rest", Event: "none"},
		{Action: "rest", Event: "none"},
		{Action: "rest", Event: "none"},
	}}
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 5,
		Start:   time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor:   scriptedActor{plan},
		Adapter: vigor.NewFake(),
		OutDir:  out,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, feature := range []string{
		"flow-session", "progress-history", "alternative-edit",
		"edit-override", "session-goals",
	} {
		if manifest.FeatureCounters[feature] == 0 {
			t.Errorf("%s never exercised", feature)
		}
	}
	rows := readSessions(t, out)
	if rows[1].Metrics["variant_action_count"] != 0 {
		t.Errorf("session variant on rest day applied: %+v", rows[1])
	}
}
