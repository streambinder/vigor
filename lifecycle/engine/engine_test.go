package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/vigor"
)

func TestLengthDays(t *testing.T) {
	for length, want := range map[string]int{"1w": 7, "1m": 30, "6m": 182, "1y": 365} {
		got, err := engine.LengthDays(length)
		if err != nil || got != want {
			t.Fatalf("%s: got %d err %v", length, got, err)
		}
	}
	if _, err := engine.LengthDays("2w"); err == nil {
		t.Fatal("expected error for unknown length")
	}
}

func TestRunStubMonth(t *testing.T) {
	profile, ok := profiles.ByID("experienced-hypertrophy-posture")
	if !ok {
		t.Fatal("profile missing")
	}
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1m", Seed: 42,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: actor.NewStub(42), Adapter: vigor.NewFake(),
		OutDir: out, FeaturesDir: filepath.Join("..", "..", "knowledge", "features"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Days != 30 || manifest.Sessions == 0 {
		t.Fatalf("manifest %+v", manifest)
	}
	if manifest.Actor != "stub" || manifest.Vigor != "fake" {
		t.Fatalf("manifest labels %+v", manifest)
	}
	for _, name := range []string{"manifest.json", "events.jsonl", "sessions.jsonl", "report.md"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestRunRejectsBadInputs(t *testing.T) {
	profile, _ := profiles.ByID("young-novice")
	if _, err := engine.Run(context.Background(), engine.Config{Profile: profile, Length: "9y"}); err == nil {
		t.Fatal("expected length error")
	}
	if _, err := engine.Run(context.Background(), engine.Config{Profile: profile, Length: "1w"}); err == nil {
		t.Fatal("expected actor/adapter error")
	}
	bad := profile
	bad.Timezone = "Nowhere/Special"
	_, err := engine.Run(context.Background(), engine.Config{
		Profile: bad, Length: "1w", Actor: actor.NewStub(1), Adapter: vigor.NewFake(),
	})
	if err == nil {
		t.Fatal("expected timezone error")
	}
}

func TestBudgetCoverageAndCooldown(t *testing.T) {
	profile, _ := profiles.ByID("experienced-hypertrophy-posture")
	budget := engine.NewBudget(7, 365, profile)
	found := false
	for week := 0; week < 365; week += 7 {
		if len(budget.Circumstances(week)) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("expected coverage circumstances in a year")
	}
	_, accepted := budget.Apply(10, actor.DayIntention{Action: "illness", Event: "illness"})
	if !accepted {
		t.Fatal("first illness should be accepted")
	}
	_, accepted = budget.Apply(12, actor.DayIntention{Action: "illness", Event: "illness"})
	if accepted {
		t.Fatal("illness inside cooldown should be rejected")
	}
	if _, accepted := budget.Apply(20, actor.DayIntention{Action: "rest", Event: "bogus"}); accepted {
		t.Fatal("unknown event should be rejected")
	}
	mods, accepted := budget.Apply(21, actor.DayIntention{Action: "rest"})
	if !accepted {
		t.Fatal("plain rest should be accepted")
	}
	_ = mods
	if budget.Counts()["illness"] != 1 {
		t.Fatalf("counts %v", budget.Counts())
	}
}
