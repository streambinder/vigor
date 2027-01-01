package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/vigor"
)

type scriptedActor struct{ plan actor.WeekPlan }

func (s scriptedActor) Name() string { return "scripted" }
func (s scriptedActor) PlanWeek(ctx context.Context, req actor.Request) (actor.WeekPlan, error) {
	return s.plan, nil
}

type failingActor struct{}

func (failingActor) Name() string { return "failing" }
func (failingActor) PlanWeek(ctx context.Context, req actor.Request) (actor.WeekPlan, error) {
	return actor.WeekPlan{}, errors.New("actor down")
}

type failingAdapter struct{ vigor.Fake }

func (f *failingAdapter) SyncHealth(day health.Day, loc *time.Location) error {
	return errors.New("sync down")
}

// explicitAdapter reports every served session as an explicit
// program (cycle 075), so the engine plumbing into the oracle
// is observable in the session evidence.
type explicitAdapter struct{ vigor.Fake }

func (a *explicitAdapter) Generate(req engine.GenerateRequest) (engine.Served, error) {
	served, err := a.Fake.Generate(req)
	served.ExplicitProgram = true
	return served, err
}

func TestRunExplicitProgramMetrics(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	plan := actor.WeekPlan{Days: []actor.DayIntention{
		{Action: "train", DurationMin: 85, Prompt: "complete program"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
	}}
	out := filepath.Join(t.TempDir(), "run")
	if _, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 9,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{plan}, Adapter: &explicitAdapter{},
		OutDir: out,
	}); err != nil {
		t.Fatal(err)
	}
	sessions, err := os.ReadFile(filepath.Join(out, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"explicit_program_count":1`, `"explicit_duration_ratio":`,
	} {
		if !strings.Contains(string(sessions), want) {
			t.Errorf("sessions evidence misses %s", want)
		}
	}
	if strings.Contains(string(sessions), "duration_out_of_band") {
		t.Error("explicit session flagged duration_out_of_band")
	}
}

func TestRunScriptedWeek(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	plan := actor.WeekPlan{Days: []actor.DayIntention{
		{Action: "train", DurationMin: 50, Prompt: "plan day"},
		{Action: "external", ExternalKind: "run"},
		{Action: "travel", Event: "travel"},
		{Action: "train", Gym: "hotel", DurationMin: 30},
		{Action: "illness", Event: "illness"},
		{Action: "pain", Event: "pain-flare"},
		{Action: "skip", Event: "schedule-disruption"},
	}}
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 9,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{plan}, Adapter: vigor.NewFake(),
		OutDir: filepath.Join(t.TempDir(), "run"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Sessions != 2 {
		t.Fatalf("sessions %d", manifest.Sessions)
	}
}

func TestRunErrorPaths(t *testing.T) {
	profile, _ := profiles.ByID("young-novice")
	base := engine.Config{
		Profile: profile, Length: "1w", Seed: 1,
		Start:  time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		OutDir: filepath.Join(t.TempDir(), "run"),
	}
	cfg := base
	cfg.Actor = failingActor{}
	cfg.Adapter = vigor.NewFake()
	if _, err := engine.Run(context.Background(), cfg); err == nil {
		t.Fatal("expected actor error")
	}
	cfg = base
	cfg.Actor = actor.NewStub(1)
	cfg.Adapter = &failingAdapter{}
	if _, err := engine.Run(context.Background(), cfg); err == nil {
		t.Fatal("expected sync error")
	}
	cfg = base
	cfg.Actor = scriptedActor{actor.WeekPlan{Days: []actor.DayIntention{
		{Action: "bogus"}, {}, {}, {}, {}, {}, {},
	}}}
	cfg.Adapter = vigor.NewFake()
	if _, err := engine.Run(context.Background(), cfg); err == nil {
		t.Fatal("expected unknown action error")
	}
	cfg = base
	cfg.Actor = scriptedActor{actor.WeekPlan{Days: []actor.DayIntention{
		{Action: "train", Gym: "nowhere"}, {}, {}, {}, {}, {}, {},
	}}}
	cfg.Adapter = vigor.NewFake()
	if _, err := engine.Run(context.Background(), cfg); err == nil {
		t.Fatal("expected unknown gym error")
	}
	cfg = base
	cfg.Actor = actor.NewStub(1)
	cfg.Adapter = vigor.NewFake()
	cfg.FeaturesDir = filepath.Join(t.TempDir(), "missing")
	if _, err := engine.Run(context.Background(), cfg); err == nil {
		t.Fatal("expected catalog error")
	}
}

func TestBudgetEventClasses(t *testing.T) {
	profile, _ := profiles.ByID("musician-neck-shoulder")
	budget := engine.NewBudget(3, 365, profile)
	events := []string{
		"poor-sleep", "stress", "schedule-disruption", "equipment-unavailable",
		"device-gap", "travel", "pain-flare", "goal-change", "gym-change",
		"major-life-change", "injury",
	}
	for i, event := range events {
		mods, _ := budget.Apply(10+i*30, actor.DayIntention{Action: "rest", Event: event})
		_ = mods
	}
	// Repeated rare events hit caps and cooldowns.
	for i := 0; i < 5; i++ {
		budget.Apply(300+i, actor.DayIntention{Action: "rest", Event: "gym-change"})
	}
	if budget.Counts()["gym-change"] > 1 {
		t.Fatalf("gym-change cap broken: %v", budget.Counts())
	}
	_ = athlete.NewState(profile)
}

// acceleratedAdapter reports a fresh bonus on the first work
// activity (cycle 082), so the engine records the fresh
// modifier and the blocked-acceleration assert.
type acceleratedAdapter struct{ vigor.Fake }

func (a *acceleratedAdapter) Generate(req engine.GenerateRequest) (engine.Served, error) {
	served, err := a.Fake.Generate(req)
	if err != nil {
		return served, err
	}
	for _, activity := range served.Activities {
		if activity.Phase == "work" {
			served.AcceleratedExerciseIDs = []string{activity.ExerciseID}
			break
		}
	}
	served.FreshModifier = 1.05
	served.AcceleratedCount = len(served.AcceleratedExerciseIDs)
	return served, nil
}

func TestRunFreshModifierMetrics(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	plan := actor.WeekPlan{Days: []actor.DayIntention{
		{Action: "train", DurationMin: 50, Prompt: "fresh day"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
	}}
	out := filepath.Join(t.TempDir(), "run")
	if _, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 9,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{plan}, Adapter: &acceleratedAdapter{},
		OutDir: out,
	}); err != nil {
		t.Fatal(err)
	}
	sessions, err := os.ReadFile(filepath.Join(out, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"fresh_modifier":1.05`, `"accelerated_count":1`,
		`"accelerated_blocked_count":0`,
	} {
		if !strings.Contains(string(sessions), want) {
			t.Errorf("sessions evidence misses %s", want)
		}
	}
}
