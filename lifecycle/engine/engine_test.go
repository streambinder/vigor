package engine_test

import (
	"context"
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

// Feedback variants (cycles 051/053): both channels by default,
// the explicit slider-only variant withholds the muscle challenge,
// the explicit challenge-only variant withholds the per-exercise
// slider, and sessions evidence persists the served structure.
func TestRunFeedbackVariants(t *testing.T) {
	profile, _ := profiles.ByID("experienced-hypertrophy-posture")
	profile.FeedbackCompleteness = 1
	run := func(feedback string) (*vigor.Fake, string, error) {
		fake := vigor.NewFake()
		out := filepath.Join(t.TempDir(), "run")
		manifest, err := engine.Run(context.Background(), engine.Config{
			Profile: profile, Length: "1w", Seed: 42,
			Start:    time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
			Actor:    actor.NewStub(42),
			Adapter:  fake,
			OutDir:   out,
			Feedback: feedback,
		})
		if err == nil && manifest.Feedback != feedback {
			t.Fatalf("manifest feedback = %q, want %q", manifest.Feedback, feedback)
		}
		return fake, out, err
	}
	fake, out, err := run(engine.FeedbackBoth)
	if err != nil {
		t.Fatal(err)
	}
	if fake.Completions == 0 || len(fake.LastExecution.ActivityFeedback) == 0 {
		t.Fatalf("both channels: completions %d slider %v", fake.Completions, fake.LastExecution.ActivityFeedback)
	}
	if len(fake.LastExecution.MuscleChallenge) == 0 {
		t.Errorf("both channels: muscle challenge withheld: %+v", fake.LastExecution)
	}
	raw, err := os.ReadFile(filepath.Join(out, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"training"`) || !strings.Contains(string(raw), `"routines"`) {
		t.Errorf("sessions evidence lacks served structure")
	}

	fake, _, err = run(engine.FeedbackSliderOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.LastExecution.ActivityFeedback) == 0 {
		t.Errorf("slider-only: slider withheld")
	}
	if fake.LastExecution.MuscleChallenge != nil {
		t.Errorf("slider-only: challenge submitted: %v", fake.LastExecution.MuscleChallenge)
	}
	fake, _, err = run(engine.FeedbackChallengeOnly)
	if err != nil {
		t.Fatal(err)
	}
	if fake.LastExecution.ActivityFeedback != nil {
		t.Errorf("challenge-only: slider submitted: %v", fake.LastExecution.ActivityFeedback)
	}
	if len(fake.LastExecution.MuscleChallenge) == 0 {
		t.Errorf("challenge-only: muscle challenge withheld")
	}
	if _, _, err := run("bogus"); err == nil {
		t.Fatal("expected unknown feedback variant error")
	}
}

// Cycle 064: every session record carries the latent
// adaptation and soreness snapshot; a training day also
// carries the per-muscle challenge values.
func TestRunPersistsSessionEvidence(t *testing.T) {
	profile, ok := profiles.ByID("experienced-hypertrophy-posture")
	if !ok {
		t.Fatal("profile missing")
	}
	out := filepath.Join(t.TempDir(), "run")
	if _, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 42,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: actor.NewStub(42), Adapter: vigor.NewFake(),
		OutDir: out, FeaturesDir: filepath.Join("..", "..", "knowledge", "features"),
		Feedback: engine.FeedbackChallengeOnly,
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	trained := 0
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		for _, key := range []string{
			`"capacity"`, `"load_anchors"`, `"soreness"`,
		} {
			if !strings.Contains(line, key) {
				t.Fatalf("session record misses %s: %s", key, line)
			}
		}
		if strings.Contains(line, `"action":"train"`) {
			trained++
			if !strings.Contains(line, `"muscle_challenge"`) {
				t.Fatalf("training record misses muscle_challenge: %s", line)
			}
		}
	}
	if trained == 0 {
		t.Fatal("stub week served no training day")
	}
}
