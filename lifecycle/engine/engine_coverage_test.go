package engine_test

import (
	"context"
	"encoding/json"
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

// recordingActor captures the readiness the engine shows it.
type recordingActor struct {
	inner     actor.Actor
	readiness []*int
}

func (a *recordingActor) Name() string { return a.inner.Name() }

func (a *recordingActor) PlanWeek(ctx context.Context, req actor.Request) (actor.WeekPlan, error) {
	a.readiness = append(a.readiness, req.Readiness)
	return a.inner.PlanWeek(ctx, req)
}

// lowReadinessAdapter serves the fake with a readiness below
// the product plan-postpone score.
type lowReadinessAdapter struct{ *vigor.Fake }

func (lowReadinessAdapter) Readiness(*time.Location) (*int, error) {
	score := 20
	return &score, nil
}

// Cycle 087: the actor sees readiness, obedience rests the
// first train day at low readiness, the intention persists in
// sessions.jsonl, and the manifest carries feature counters.
func TestRunReadinessObedienceAndIntention(t *testing.T) {
	profile, ok := profiles.ByID("experienced-hypertrophy-posture")
	if !ok {
		t.Fatal("profile missing")
	}
	profile.ReadinessObedience = 1
	rec := &recordingActor{inner: actor.NewStub(42)}
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 42,
		Start:   time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor:   rec,
		Adapter: lowReadinessAdapter{vigor.NewFake()},
		OutDir:  out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.readiness) != 1 || rec.readiness[0] == nil || *rec.readiness[0] != 20 {
		t.Fatalf("actor readiness: %v", rec.readiness)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), "readiness-obedience") {
		t.Errorf("obedience event missing:\n%s", events)
	}
	raw, err := os.ReadFile(filepath.Join(out, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var sessions []report.SessionRecord
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var session report.SessionRecord
		if err := json.Unmarshal([]byte(line), &session); err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, session)
	}
	trained := 0
	for _, session := range sessions {
		if session.Intention == nil {
			t.Fatalf("day %d without persisted intention", session.Day)
		}
		if session.Action == "train" {
			trained++
			if session.Intention.Methodology == "" && session.Intention.Type == "" {
				t.Errorf("train intention without selection: %+v", session.Intention)
			}
		}
	}
	if trained == 0 || trained != manifest.Sessions {
		t.Errorf("trained %d manifest sessions %d", trained, manifest.Sessions)
	}
	if manifest.FeatureCounters["standard-generation"] != trained ||
		manifest.FeatureCounters["readiness"] != trained {
		t.Errorf("feature counters: %v", manifest.FeatureCounters)
	}
	if manifest.OracleVersion != 7 {
		t.Errorf("oracle version %d, want 7", manifest.OracleVersion)
	}
}

// A disobedient profile trains through low readiness.
func TestRunReadinessDisobedience(t *testing.T) {
	profile, _ := profiles.ByID("experienced-hypertrophy-posture")
	profile.ReadinessObedience = 0
	out := filepath.Join(t.TempDir(), "run")
	if _, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 42,
		Start:   time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor:   actor.NewStub(42),
		Adapter: lowReadinessAdapter{vigor.NewFake()},
		OutDir:  out,
	}); err != nil {
		t.Fatal(err)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(events), "readiness-obedience") {
		t.Errorf("disobedient profile rested:\n%s", events)
	}
}

// Cycle 088: seeded guarantee slots exercise the actor state
// actions in a 1m stub/fake run; counters derive from the
// persisted evidence and served equipment stays inside the
// active gym.
func TestRunStateActionGuaranteeSlots(t *testing.T) {
	profile, ok := profiles.ByID("advanced-strength-plateau")
	if !ok {
		t.Fatal("profile missing")
	}
	fake := vigor.NewFake()
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1m", Seed: 42,
		Start:       time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor:       actor.NewStub(42),
		Adapter:     fake,
		OutDir:      out,
		FeaturesDir: filepath.Join("..", "..", "knowledge", "features"),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"custom-gym", "gym-edit", "gym-prompt", "modifier-variants",
		"sticky-prompt", "custom-equipment-location",
		"skip-warmup-cooldown", "profile-fields", "aversions",
	} {
		if manifest.FeatureCounters[id] == 0 {
			t.Errorf("counter %s = 0 in %v", id, manifest.FeatureCounters)
		}
	}
	if len(manifest.CoverageMissing) != 0 {
		t.Errorf("coverage missing %v", manifest.CoverageMissing)
	}
	raw, err := os.ReadFile(filepath.Join(out, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	customSessions, adhocSessions, skipToggles := 0, 0, 0
	favoriteCounts := map[float64]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var session report.SessionRecord
		if err := json.Unmarshal([]byte(line), &session); err != nil {
			t.Fatal(err)
		}
		for _, action := range session.StateActions {
			kinds[action.Kind]++
		}
		if session.Gym == "Custom gym" {
			customSessions++
		}
		if session.Gym == "Ad hoc location" {
			adhocSessions++
		}
		if session.Intention != nil && session.Intention.SkipWarmup != nil {
			skipToggles++
			if session.Metrics["has_warmup"] != 0 && *session.Intention.SkipWarmup {
				t.Errorf("day %d warmup served despite skip toggle", session.Day)
			}
		}
		if count, ok := session.Metrics["favorite_exercise_count"]; ok {
			favoriteCounts[count] = true
		}
		if session.Metrics["unservable_count"] > 0 {
			t.Errorf("day %d unservable equipment at %s: %v",
				session.Day, session.Gym, session.Anomalies)
		}
	}
	for _, kind := range []string{
		"gym-create", "gym-default", "gym-equipment", "gym-prompt",
		"sticky-prompt", "favorite-exercise-add",
		"favorite-exercise-remove", "favorite-equipment-add",
		"favorite-equipment-remove", "profile-goals",
		"profile-limitations", "profile-conditions", "profile-injury",
		"gym-delete", "custom-location",
	} {
		if kinds[kind] == 0 {
			t.Errorf("state action %s never applied: %v", kind, kinds)
		}
	}
	if customSessions == 0 || adhocSessions == 0 || skipToggles != 1 {
		t.Errorf("custom %d adhoc %d skip toggles %d",
			customSessions, adhocSessions, skipToggles)
	}
	if len(fake.StateActions) == 0 {
		t.Error("fake adapter recorded no state actions")
	}
	if _, ok := fake.Gyms["Custom gym"]; ok {
		t.Error("custom gym still mirrored after delete")
	}
}
