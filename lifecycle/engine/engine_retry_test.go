package engine_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/vigor"
)

// flakyAdapter fails Generate a fixed number of times, then serves
// through the fake adapter.
type flakyAdapter struct {
	*vigor.Fake
	failures int
	err      error
	calls    int
}

func (f *flakyAdapter) Generate(req engine.GenerateRequest) (engine.Served, error) {
	f.calls++
	if f.calls <= f.failures {
		return engine.Served{}, f.err
	}
	return f.Fake.Generate(req)
}

func retryConfig(adapter engine.Adapter, out string) engine.Config {
	profile, _ := profiles.ByID("young-novice")
	plan := actor.WeekPlan{Days: []actor.DayIntention{
		{Action: "train", DurationMin: 40},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
		{Action: "rest"},
	}}
	return engine.Config{
		Profile: profile, Length: "1w", Seed: 5,
		Start:   time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor:   scriptedActor{plan},
		Adapter: adapter,
		OutDir:  out,
	}
}

func TestGenerationRetryRecovers(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run")
	adapter := &flakyAdapter{
		Fake:     vigor.NewFake(),
		failures: 2,
		err:      fmt.Errorf("%w: malformed generated training", engine.ErrGeneration),
	}
	manifest, err := engine.Run(context.Background(), retryConfig(adapter, out))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Sessions != 1 || manifest.Outcome != "complete" {
		t.Fatalf("manifest %+v", manifest)
	}
	if manifest.GenerationAttempts != 3 || manifest.GenerationFailures != 2 {
		t.Fatalf("generation counts attempts=%d failures=%d",
			manifest.GenerationAttempts, manifest.GenerationFailures)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(events), `"kind":"generation-failed"`); got != 2 {
		t.Fatalf("generation-failed events %d in %s", got, events)
	}
	if !strings.Contains(string(events), "attempt 1/3") ||
		!strings.Contains(string(events), "attempt 2/3") {
		t.Fatalf("attempt numbers missing in %s", events)
	}
	reportMD, err := os.ReadFile(filepath.Join(out, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reportMD), "Generation: 3 attempts, 2 failures.") {
		t.Fatalf("report missing generation counts:\n%s", reportMD)
	}
}

func TestGenerationRetryExhaustedWritesPartialEvidence(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run")
	adapter := &flakyAdapter{
		Fake:     vigor.NewFake(),
		failures: 99,
		err:      fmt.Errorf("%w: malformed generated training", engine.ErrGeneration),
	}
	manifest, err := engine.Run(context.Background(), retryConfig(adapter, out))
	if err == nil || !errors.Is(err, engine.ErrGeneration) {
		t.Fatalf("expected generation error, got %v", err)
	}
	if adapter.calls != 3 {
		t.Fatalf("generate calls %d, want bounded 3", adapter.calls)
	}
	if manifest.Outcome != "failed" || manifest.GenerationAttempts != 3 ||
		manifest.GenerationFailures != 3 {
		t.Fatalf("manifest %+v", manifest)
	}
	for _, name := range []string{"manifest.json", "events.jsonl", "sessions.jsonl", "report.md"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Fatalf("partial evidence %s: %v", name, err)
		}
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), `"kind":"run-failed"`) {
		t.Fatalf("run-failed event missing in %s", events)
	}
}

func TestNonGenerationErrorNotRetried(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run")
	adapter := &flakyAdapter{
		Fake:     vigor.NewFake(),
		failures: 99,
		err:      errors.New("catalog unavailable"),
	}
	manifest, err := engine.Run(context.Background(), retryConfig(adapter, out))
	if err == nil {
		t.Fatal("expected error")
	}
	if adapter.calls != 1 {
		t.Fatalf("generate calls %d, want no retry", adapter.calls)
	}
	if manifest.GenerationAttempts != 1 || manifest.GenerationFailures != 1 {
		t.Fatalf("manifest %+v", manifest)
	}
}
