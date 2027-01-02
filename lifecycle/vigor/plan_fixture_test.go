package vigor

import (
	"errors"
	"fmt"
	"testing"

	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/service"

	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// planCatalogFixture builds a generic catalog around the profile
// favorites: one same-primary-muscle alternative per favorite and
// duration-mode warmup candidates. IDs are fixture-local.
func planCatalogFixture(p profiles.Profile) []model.Exercise {
	muscles := []string{"legs", "back", "chest"}
	catalog := []model.Exercise{}
	for i, id := range p.FavoriteExercises {
		muscle := muscles[i%len(muscles)]
		catalog = append(catalog, model.Exercise{
			ID: id, Type: "free_weights", Mode: "reps",
			PrimaryMuscles: []string{muscle}, Equipment: []string{"dumbbell"},
		})
		catalog = append(catalog, model.Exercise{
			ID: fmt.Sprintf("alt-%d", i), Type: "free_weights", Mode: "reps",
			PrimaryMuscles: []string{muscle}, Equipment: []string{"dumbbell"},
		})
	}
	for i, muscle := range muscles {
		catalog = append(catalog, model.Exercise{
			ID: fmt.Sprintf("warm-%d", i), Type: "bodyweight", Mode: "duration",
			PrimaryMuscles: []string{muscle},
		})
	}
	return catalog
}

// Cycle 070 regression (I9): the plan fixture served 10-17 minutes
// against 60-65 requested, with no warmup, cooldown or
// alternatives. The fixture day now estimates inside the profile
// duration band and carries the declared structure.
func TestPlanFixtureDurationAndStructure(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	days := planDays(profile, planCatalogFixture(profile), nil)
	if len(days) != 3 {
		t.Fatalf("plan days %d, want 3", len(days))
	}
	for _, day := range days {
		estimate := planDayEstimate(day)
		if estimate < profile.DurationMin*60 || estimate > profile.DurationMax*60 {
			t.Errorf("%s estimate %ds outside band %d-%d min",
				day.Label, estimate, profile.DurationMin, profile.DurationMax)
		}
		if len(day.Warmup) == 0 || len(day.Cooldown) == 0 {
			t.Errorf("%s warmup %d cooldown %d, want both", day.Label, len(day.Warmup), len(day.Cooldown))
		}
		if len(day.Work) < 2 {
			t.Errorf("%s work sections %d, want at least 2", day.Label, len(day.Work))
		}
		alternatives := 0
		for _, section := range day.Work {
			for _, block := range section.Blocks {
				for _, slot := range block.Slots {
					if len(slot.Alternatives) > 1 {
						alternatives++
					}
				}
			}
		}
		if alternatives == 0 {
			t.Errorf("%s has no OR alternatives", day.Label)
		}
	}
}

func TestPlanFixtureSkipWarmupCooldown(t *testing.T) {
	profile, _ := profiles.ByID("plan-user")
	profile.SkipWarmupCooldown = true
	for _, day := range planDays(profile, planCatalogFixture(profile), nil) {
		if len(day.Warmup) != 0 || len(day.Cooldown) != 0 {
			t.Errorf("%s warmup/cooldown present for skip profile", day.Label)
		}
		estimate := planDayEstimate(day)
		if estimate < profile.DurationMin*60 || estimate > profile.DurationMax*60 {
			t.Errorf("%s estimate %ds outside band without warmup/cooldown", day.Label, estimate)
		}
	}
}

// Typed availability errors map to engine sentinels, original
// error preserved, never the identical-retry class.
func TestGenerationErrorAvailabilityMapping(t *testing.T) {
	typeErr := &service.TypeUnavailableError{Requested: "bands", Available: []string{"bodyweight"}}
	if got := generationError(typeErr); !errors.Is(got, engine.ErrTypeUnavailable) ||
		!errors.Is(got, typeErr) || errors.Is(got, engine.ErrGeneration) {
		t.Errorf("type unavailable mapped to %v", got)
	}
	flagErr := &service.FlagUnavailableError{Requested: []string{"isometric"}}
	if got := generationError(flagErr); !errors.Is(got, engine.ErrFlagUnavailable) ||
		!errors.Is(got, flagErr) || errors.Is(got, engine.ErrGeneration) {
		t.Errorf("flag unavailable mapped to %v", got)
	}
	// cycle 073: pool-empty maps to its sentinel and carries the
	// binding dimensions with their servable counts and the
	// servable minimum, so the re-plan choice is measured.
	poolErr := &service.PoolEmptyError{
		Binding: []rag.PoolRelaxation{
			{Dimension: "muscles", Count: 2},
			{Dimension: "type", Count: 12},
			{Dimension: "methodology", Count: 71},
		},
		MinPool: 6,
	}
	got := generationError(poolErr)
	var poolEmpty *engine.PoolEmptyError
	if !errors.Is(got, engine.ErrPoolEmpty) || !errors.Is(got, poolErr) ||
		errors.Is(got, engine.ErrGeneration) || !errors.As(got, &poolEmpty) {
		t.Fatalf("pool empty mapped to %v", got)
	}
	want := []engine.PoolRelaxation{
		{Dimension: "muscles", Count: 2},
		{Dimension: "type", Count: 12},
		{Dimension: "methodology", Count: 71},
	}
	if poolEmpty.MinPool != 6 || len(poolEmpty.Binding) != len(want) {
		t.Fatalf("pool empty = %+v, want binding %v minimum 6", poolEmpty, want)
	}
	for i := range want {
		if poolEmpty.Binding[i] != want[i] {
			t.Errorf("binding[%d] = %+v, want %+v", i, poolEmpty.Binding[i], want[i])
		}
	}
}
