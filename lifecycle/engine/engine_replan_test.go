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
// type; partner reaches the request through the social seed
// partner every profile carries (cycle 089).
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
	if !adapter.requests[0].WithPartner {
		t.Error("partner did not reach request through the social seed")
	}
	second := adapter.requests[1]
	if len(second.Flags) != 0 || second.Type != "machines_cables" {
		t.Errorf("re-planned request %+v, want flags dropped, type kept", second)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(events), "partner-unavailable") {
		t.Errorf("partner-unavailable event in %s", events)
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

// Cycle 073 regression (I13): the declared combination retrieves
// an empty pool with muscles binding; the re-plan drops the
// binding dimension, keeps type and methodology, and the
// session serves. The correction lands in events and diary.
func TestPoolEmptyReplanDropsBindingMuscles(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 1,
		err: fmt.Errorf("%w: no trainable exercise in the exercise pool",
			&engine.PoolEmptyError{Binding: []engine.PoolRelaxation{{Dimension: "muscles", Count: 12}, {Dimension: "methodology", Count: 71}}, MinPool: 6}),
	}
	var diaries [][]string
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1m", Seed: 5,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: diaryActor{plan: replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 45, Type: "bands",
			Methodology: "mobility", Muscles: []string{"shoulders"},
			Event: "none",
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
	second := adapter.requests[1]
	if len(second.Muscles) != 0 || second.Type != "bands" ||
		second.Methodology != "mobility" {
		t.Errorf("re-planned request %+v, want muscles dropped, type and methodology kept", second)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), `"kind":"re-plan"`) ||
		!strings.Contains(string(events), "empty the exercise pool") {
		t.Errorf("re-plan event missing in %s", events)
	}
	seen := false
	for _, diary := range diaries[1:] {
		for _, entry := range diary {
			if strings.Contains(entry, "re-plan") &&
				strings.Contains(entry, "muscles") {
				seen = true
			}
		}
	}
	if !seen {
		t.Errorf("diary never carried the pool-empty correction: %v", diaries)
	}
}

// Pool-empty re-plans are bounded like availability re-plans:
// binding muscles, then binding methodology, then fail loud
// with the typed error.
func TestPoolEmptyReplanExhausted(t *testing.T) {
	profile, _ := profiles.ByID("young-novice")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 99,
		err:      &engine.PoolEmptyError{Binding: []engine.PoolRelaxation{{Dimension: "muscles", Count: 12}, {Dimension: "methodology", Count: 71}}, MinPool: 6},
	}
	_, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 5,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 45, Methodology: "mobility",
			Muscles: []string{"shoulders"}, Event: "none",
		})},
		Adapter: adapter,
		OutDir:  filepath.Join(t.TempDir(), "run"),
	})
	if err == nil || !errors.Is(err, engine.ErrPoolEmpty) {
		t.Fatalf("expected pool-empty failure, got %v", err)
	}
	if len(adapter.requests) != 3 {
		t.Fatalf("requests %d, want initial plus two re-plans", len(adapter.requests))
	}
	if len(adapter.requests[1].Muscles) != 0 ||
		adapter.requests[1].Methodology != "mobility" {
		t.Errorf("first re-plan %+v", adapter.requests[1])
	}
	if adapter.requests[2].Methodology != "" {
		t.Errorf("second re-plan %+v", adapter.requests[2])
	}
}

// Every binding dimension relaxes its declared counterpart
// (cycle 073): flags, type, and proficiency through the
// methodology; equipment has no request dimension and falls
// through to the declared order.
func TestPoolEmptyReplanBindingDimensions(t *testing.T) {
	cases := []struct {
		name    string
		binding []engine.PoolRelaxation
		check   func(t *testing.T, req engine.GenerateRequest)
	}{
		{"flags", []engine.PoolRelaxation{{Dimension: "flags", Count: 12}}, func(t *testing.T, req engine.GenerateRequest) {
			if len(req.Flags) != 0 || req.Type != "bands" || len(req.Muscles) == 0 {
				t.Errorf("re-planned %+v, want flags dropped only", req)
			}
		}},
		{"type", []engine.PoolRelaxation{{Dimension: "type", Count: 12}}, func(t *testing.T, req engine.GenerateRequest) {
			if req.Type != "" || req.Methodology != "mobility" || len(req.Flags) == 0 {
				t.Errorf("re-planned %+v, want type dropped only", req)
			}
		}},
		{"proficiency", []engine.PoolRelaxation{{Dimension: "proficiency", Count: 12}}, func(t *testing.T, req engine.GenerateRequest) {
			if req.Methodology != "" || req.Type != "bands" {
				t.Errorf("re-planned %+v, want methodology dropped only", req)
			}
		}},
		{"equipment falls through", []engine.PoolRelaxation{{Dimension: "equipment", Count: 12}}, func(t *testing.T, req engine.GenerateRequest) {
			if req.Type != "" || req.Methodology != "mobility" {
				t.Errorf("re-planned %+v, want declared-order type drop", req)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile, _ := profiles.ByID("young-novice")
			adapter := &availabilityAdapter{
				Fake:     vigor.NewFake(),
				failures: 1,
				err:      &engine.PoolEmptyError{Binding: tc.binding, MinPool: 6},
			}
			manifest, err := engine.Run(context.Background(), engine.Config{
				Profile: profile, Length: "1w", Seed: 5,
				Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
				Actor: scriptedActor{replanPlan(actor.DayIntention{
					Action: "train", DurationMin: 45, Type: "bands",
					Methodology: "mobility", Flags: []string{"isometric"},
					Muscles: []string{"shoulders"}, Event: "none",
				})},
				Adapter: adapter,
				OutDir:  filepath.Join(t.TempDir(), "run"),
			})
			if err != nil {
				t.Fatal(err)
			}
			if manifest.Sessions != 1 || len(adapter.requests) != 2 {
				t.Fatalf("sessions %d requests %d", manifest.Sessions, len(adapter.requests))
			}
			tc.check(t, adapter.requests[1])
		})
	}
}

// Cycle 073 residual regression (I13 rerun, musician day 14):
// relaxing the declared muscles serves 2, the type 12, and the
// methodology 71, against a servable minimum of 6. The re-plan
// must not drop the muscles into a pool of 2 that cannot fill
// the session shape; it drops the first sufficient dimension
// in the declared order, the type, and keeps muscles and
// methodology. The session serves.
func TestPoolEmptyReplanSkipsInsufficientMuscles(t *testing.T) {
	profile, _ := profiles.ByID("musician-neck-shoulder")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 1,
		err: &engine.PoolEmptyError{
			Binding: []engine.PoolRelaxation{
				{Dimension: "muscles", Count: 2},
				{Dimension: "type", Count: 12},
				{Dimension: "methodology", Count: 71},
			},
			MinPool: 6,
		},
	}
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 42,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 30, Type: "machines_cables",
			Methodology: "mobility", Muscles: []string{"back", "core"},
			Event: "none",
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
	second := adapter.requests[1]
	if second.Type != "" || second.Methodology != "mobility" ||
		len(second.Muscles) != 2 {
		t.Errorf("re-planned request %+v, want type dropped, muscles and methodology kept", second)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), "relaxing type serves 12") {
		t.Errorf("re-plan event does not name the servable count: %s", events)
	}
}

// When the type relaxation is also below the servable minimum,
// the methodology relaxation is the first sufficient one.
func TestPoolEmptyReplanFallsToMethodology(t *testing.T) {
	profile, _ := profiles.ByID("musician-neck-shoulder")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 1,
		err: &engine.PoolEmptyError{
			Binding: []engine.PoolRelaxation{
				{Dimension: "muscles", Count: 2},
				{Dimension: "type", Count: 4},
				{Dimension: "methodology", Count: 71},
			},
			MinPool: 6,
		},
	}
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 42,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 30, Type: "machines_cables",
			Methodology: "mobility", Muscles: []string{"back", "core"},
			Event: "none",
		})},
		Adapter: adapter,
		OutDir:  filepath.Join(t.TempDir(), "run"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Sessions != 1 || len(adapter.requests) != 2 {
		t.Fatalf("sessions %d requests %d", manifest.Sessions, len(adapter.requests))
	}
	second := adapter.requests[1]
	if second.Methodology != "" || second.Type != "machines_cables" ||
		len(second.Muscles) != 2 {
		t.Errorf("re-planned request %+v, want methodology dropped, muscles and type kept", second)
	}
}

// No sufficient relaxation fails loud with the typed error: the
// engine never re-plans into a pool below the servable minimum.
func TestPoolEmptyReplanNoneSufficientFailsLoud(t *testing.T) {
	profile, _ := profiles.ByID("musician-neck-shoulder")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 99,
		err: &engine.PoolEmptyError{
			Binding: []engine.PoolRelaxation{
				{Dimension: "muscles", Count: 2},
				{Dimension: "type", Count: 4},
				{Dimension: "methodology", Count: 5},
			},
			MinPool: 6,
		},
	}
	out := filepath.Join(t.TempDir(), "run")
	_, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1w", Seed: 42,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 30, Type: "machines_cables",
			Methodology: "mobility", Muscles: []string{"back", "core"},
			Event: "none",
		})},
		Adapter: adapter,
		OutDir:  out,
	})
	if err == nil || !errors.Is(err, engine.ErrPoolEmpty) {
		t.Fatalf("expected pool-empty failure, got %v", err)
	}
	if len(adapter.requests) != 1 {
		t.Fatalf("requests %d, want no re-plan into an insufficient pool", len(adapter.requests))
	}
	events, readErr := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if strings.Contains(string(events), `"kind":"re-plan"`) {
		t.Errorf("re-plan event present on insufficient relaxations: %s", events)
	}
}

// Cycle 077: a servable pool emptied after retrieval binds the
// exclusion and the declared flags together; the re-plan drops
// the declared flags, never the exclusion, and keeps type and
// methodology.
func TestServablePoolEmptyReplanDropsDeclaredFlags(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	adapter := &availabilityAdapter{
		Fake:     vigor.NewFake(),
		failures: 1,
		err: fmt.Errorf("%w: no servable exercise in the work pool",
			&engine.PoolEmptyError{Binding: []engine.PoolRelaxation{
				{Dimension: "exclusions", Count: 1},
				{Dimension: "flags", Count: 12},
			}, MinPool: 6}),
	}
	out := filepath.Join(t.TempDir(), "run")
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: "1m", Seed: 5,
		Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC),
		Actor: scriptedActor{replanPlan(actor.DayIntention{
			Action: "train", DurationMin: 45, Type: "free_weights",
			Methodology: "circuit", Flags: []string{"plyometric"},
			Event: "none",
		})},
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
	second := adapter.requests[1]
	if len(second.Flags) != 0 || second.Type != "free_weights" ||
		second.Methodology != "circuit" {
		t.Errorf("re-planned request %+v, want flags dropped, type and methodology kept", second)
	}
	events, err := os.ReadFile(filepath.Join(out, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), "relaxing flags serves 12") {
		t.Errorf("re-plan event missing the measured count in %s", events)
	}
}
