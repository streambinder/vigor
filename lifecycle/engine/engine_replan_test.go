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

// availabilityAdapter fails Generate with a typed availability
// error a fixed number of times, records every request, then
// serves through the fake adapter.
type availabilityAdapter struct {
	*vigor.Fake
	failures int
	err      error
	requests []engine.GenerateRequest
}

func (a *availabilityAdapter) Generate(req engine.GenerateRequest) (engine.Served, error) {
	a.requests = append(a.requests, req)
	if len(a.requests) <= a.failures {
		return engine.Served{}, a.err
	}
	return a.Fake.Generate(req)
}

// diaryActor records the diary each week so the test can prove a
// re-plan correction reaches the actor in later weeks.
type diaryActor struct {
	plan    actor.WeekPlan
	diaries *[][]string
}

func (a diaryActor) Name() string { return "diary" }
func (a diaryActor) PlanWeek(_ context.Context, req actor.Request) (actor.WeekPlan, error) {
	*a.diaries = append(*a.diaries, append([]string(nil), req.Diary...))
	return a.plan, nil
}

func replanPlan(day actor.DayIntention) actor.WeekPlan {
	plan := actor.WeekPlan{Days: make([]actor.DayIntention, 7)}
	for i := range plan.Days {
		plan.Days[i] = actor.DayIntention{Action: "rest", Event: "none"}
	}
	plan.Days[0] = day
	return plan
}

// Cycle 070 regression (I3/I10): type bands under methodology
// mobility at home equipment is unavailable; the product error is
// correct, the simulated user corrects it. The second request
// drops the type, keeps the methodology, and the session serves.
func TestAvailabilityReplanDropsType(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 1,
		err:      fmt.Errorf("%w: training type bands unavailable", engine.ErrTypeUnavailable),
	}
	var diaries [][]string
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1m", Seed: 5,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: diaryActor{plan: replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 60, Type: "bands",
			Methodology: "mobility", Flags: []string{"isometric"},
			WithPartner: true, DisableDefault: true, Event: "none",
		}), diaries: &diaries},
		Adapter: adapter,
		OutDir:  out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Outcome != "complete" || manifest.Sessions == 0 {
		t.Fatalf("manifest %+v", manifest)
	}
	if len(adapter.requests) < 2 {
		t.Fatalf("requests %d, want re-plan retry", len(adapter.requests))
	}
	first, second := adapter.requests[0], adapter.requests[1]
	if first.Type != "bands" || !first.WithPartner || !first.DisableDefault {
		t.Errorf("first request %+v, want intention fields passed through", first)
	}
	if second.Type != "" || second.Methodology != "mobility" ||
		len(second.Flags) != 1 || second.Flags[0] != "isometric" {
		t.Errorf("re-planned request %+v, want type dropped, methodology and flags kept", second)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), `"kind":"re-plan"`) {
		t.Errorf("re-plan event missing in %s", events)
	}
	seen := false
	for _, diary := range diaries[1:] {
		for _, entry := range diary {
			if strings.Contains(entry, "re-plan") {
				seen = true
			}
		}
	}
	if !seen {
		t.Errorf("diary never carried the re-plan correction: %v", diaries)
	}
}

// A flag-unavailable error drops the flags first and keeps the
// type; partner asked without an available partner is recorded
// and never reaches the request.
func TestAvailabilityReplanDropsFlags(t *testing.T) {
	profile, _ := profiles.ByID("young-novice")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 1,
		err:      fmt.Errorf("%w: declared flags unavailable", engine.ErrFlagUnavailable),
	}
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 5,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 45, Type: "machines_cables",
			Flags: []string{"isometric"}, WithPartner: true, Event: "none",
		})},
		Adapter: adapter,
		OutDir:  out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Sessions != 1 || len(adapter.requests) != 2 {
		t.Fatalf("sessions %d requests %d", manifest.Sessions, len(adapter.requests))
	}
	if adapter.requests[0].WithPartner {
		t.Error("partner reached request without an available partner")
	}
	second := adapter.requests[1]
	if len(second.Flags) != 0 || second.Type != "machines_cables" {
		t.Errorf("re-planned request %+v, want flags dropped, type kept", second)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), "partner-unavailable") {
		t.Errorf("partner-unavailable event missing in %s", events)
	}
}

// Re-plans are bounded: type, then methodology, then fatal.
func TestAvailabilityReplanExhausted(t *testing.T) {
	profile, _ := profiles.ByID("young-novice")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 99,
		err:      fmt.Errorf("%w: unavailable", engine.ErrTypeUnavailable),
	}
	_, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 5,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 45, Type: "bands",
			Methodology: "mobility", Event: "none",
		})},
		Adapter: adapter,
		OutDir:  filepath.Join(t.TempDir(), "run"),
	})
	if err == nil || !errors.Is(err, engine.ErrTypeUnavailable) {
		t.Fatalf("expected type-unavailable failure, got %v", err)
	}
	if len(adapter.requests) != 3 {
		t.Fatalf("requests %d, want initial plus two re-plans", len(adapter.requests))
	}
	if adapter.requests[1].Type != "" || adapter.requests[1].Methodology != "mobility" {
		t.Errorf("first re-plan %+v", adapter.requests[1])
	}
	if adapter.requests[2].Type != "" || adapter.requests[2].Methodology != "" {
		t.Errorf("second re-plan %+v", adapter.requests[2])
	}
}
