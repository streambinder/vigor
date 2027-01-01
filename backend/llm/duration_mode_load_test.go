package llm

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// durationModeFixtureEnv is the cycle 076 composition in
// miniature: a declared 6-10 rounds shape with 2-3 repeats at
// 35 minutes under a rep-range load rule, and a servable pool
// of exactly 5 loadable stations, 2 of them duration-mode, so
// the effective shape is 5-5 and every valid block holds all
// 5 stations.
func durationModeFixtureEnv(t *testing.T) *harnessEnv {
	t.Helper()
	methodology := model.Methodology{
		ID: "rounds", Name: "Rounds",
		Description: "rotate through stations in rounds",
	}
	if err := methodology.SetWork(model.MethodologyWork{
		BlockShape:         "rounds",
		ActivitiesPerBlock: model.CountRange{Min: 6, Max: 10},
		Repeats:            model.CountRange{Min: 2, Max: 3},
		SecondsPerRepeat:   60,
		SlotPace:           0.85,
		RestStepSeconds:    10,
		AllowsCardioWork:   true,
		Load: model.MethodologyLoad{
			Kind: model.LoadKindRepRange, RepRange: model.CountRange{Min: 10, Max: 20},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := methodology.SetExercisesPerHour(model.ExerciseDensity{Min: 12, Max: 20}); err != nil {
		t.Fatal(err)
	}
	station := func(id, muscle, mode string) model.Exercise {
		return model.Exercise{
			ID: id, Name: id, Mechanic: "isolation",
			MovementPattern: []string{"Isolation"},
			PrimaryMuscles:  []string{muscle}, Muscles: []string{muscle},
			Equipment: []string{"dumbbell"}, Type: "free_weights",
			Mode: mode, Loadable: true, Difficulty: 50,
		}
	}
	work := []model.Exercise{
		station("hip-extension", "glutes", "either"),
		station("press", "core", "reps"),
		station("side-bend", "core", "either"),
		station("loaded-hold", "core", "duration"),
		station("loaded-carry", "core", "duration"),
	}
	req := TrainingGenerationRequest{
		Profiles:           []model.Profile{{Language: "english", Weight: 80}},
		WorkExercises:      work,
		Methodologies:      []model.Methodology{methodology},
		Methodology:        &methodology,
		Duration:           35,
		Muscles:            []string{"glutes", "core"},
		EquipmentIDs:       []string{"dumbbell"},
		SkipWarmupCooldown: true,
		LoadClasses: []model.LoadClass{{
			ID: "isolation", Mechanic: "isolation",
			PrimaryMuscles:     []string{"glutes", "core"},
			StepPercentMin:     2.5,
			StepPercentMax:     5,
			DecreasePercent:    10,
			BodyweightFraction: 0.5,
			PriorFraction:      1,
			RoundingKg:         1,
		}},
	}
	return &harnessEnv{
		req:          req,
		health:       pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1},
		workDuration: req.Duration,
		tracker:      NewKnowledgeTracker(),
	}
}

// durationModeFixtureDraft holds all 5 pool stations in one
// block: reps stations at the priced prior, duration stations
// at the given weight with a duration dose.
func durationModeFixtureDraft(durationWeight float64) harnessDraft {
	draft := harnessDraft{
		Strategy: pipeline.Strategy{
			Methodology: "rounds", MethodologyReason: "preselected",
			VolumeTarget: "moderate", IntensityTarget: "moderate",
			Summarizable: pipeline.Summarizable{Summary: "rounds declared"},
		},
		Selection: pipeline.ExerciseSelection{
			Summarizable: pipeline.Summarizable{Summary: "fixture stations"},
		},
		Load: pipeline.LoadProgramming{
			Summarizable: pipeline.Summarizable{Summary: "fixture load"},
		},
		Copy: pipeline.CreativeCopy{Name: "Fixture Rounds", Description: "a fixture session"},
	}
	block := pipeline.ProgrammedBlock{Repeats: 3, Rest: 60}
	for _, id := range []string{
		"hip-extension", "press", "side-bend", "loaded-hold", "loaded-carry",
	} {
		draft.Selection.Exercises = append(draft.Selection.Exercises,
			pipeline.SelectedExercise{ExerciseID: id, Phase: "work", Rationale: "station"})
		activity := pipeline.ProgrammedActivity{
			ExerciseID: id, Reps: 15, WeightKg: 40, Rest: 10,
			Modifiers: []string{},
		}
		if id == "loaded-hold" || id == "loaded-carry" {
			activity.Reps, activity.Duration, activity.WeightKg = 0, 45, durationWeight
		}
		block.Activities = append(block.Activities, activity)
	}
	draft.Load.Routines = []pipeline.ProgrammedRoutine{
		{Type: "work", Blocks: []pipeline.ProgrammedBlock{block}},
	}
	return draft
}

// TestDurationModeLoadPricingRegression is the cycle 076
// single-generation regression: pool 5 under a declared 6-10
// shape, effective 5-5, 2 loadable duration-mode stations no
// draft can drop. Before the fix extraction skipped the
// duration stations under the rep-range rule, so weight 0 drew
// missing_weight and the priced weight drew invented load, and
// the loop died at the turn cap. After the fix price_load
// prices every station and the all-stations draft validates
// with zero violations and commits; weight 0 on a priced
// station still draws missing_weight.
func TestDurationModeLoadPricingRegression(t *testing.T) {
	env := durationModeFixtureEnv(t)
	methodology := &env.req.Methodologies[0]
	work, pool, capped := env.effectiveWork(methodology)
	if pool != 5 || !capped ||
		work.ActivitiesPerBlock != (model.CountRange{Min: 5, Max: 5}) ||
		work.Repeats != (model.CountRange{Min: 2, Max: 4}) {
		t.Fatalf("effective = %+v pool %d capped %v, want pool 5, 5-5, 2-4",
			work, pool, capped)
	}

	priced, err := env.priceLoad(harnessPriceArgs{
		ExerciseIDs: []string{
			"hip-extension", "press", "side-bend", "loaded-hold", "loaded-carry",
		},
		Methodology: "rounds",
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := priced.(map[string]any)
	targets := rows["targets"].([]pipeline.LoadTarget)
	if len(targets) != 5 {
		t.Fatalf("price_load targets = %+v, want 5 priced stations", targets)
	}
	for _, target := range targets {
		if target.WeightKg != 40 {
			t.Errorf("target %s weight = %g, want priced prior 40",
				target.ExerciseID, target.WeightKg)
		}
		if target.ExerciseID == "loaded-hold" || target.ExerciseID == "loaded-carry" {
			if target.Reps != 0 {
				t.Errorf("duration target %s reps = %d, want 0 (duration dose)",
					target.ExerciseID, target.Reps)
			}
		}
	}

	green := durationModeFixtureDraft(40)
	result := env.validateDraft(green)
	if !result.Valid || len(result.Violations) != 0 {
		t.Fatalf("all-stations draft violations = %v, want zero", result.Violations)
	}
	if result.Metrics["servable_pool"] != 5 ||
		result.Metrics["effective_activities_per_block"] != "5-5" {
		t.Errorf("metrics = %v, want pool 5 shape 5-5", result.Metrics)
	}
	stats := harnessStats{ToolCalls: map[string]int{}}
	state := &harnessToolState{env: env, stats: &stats}
	state.execute(ToolCall{Name: "validate", Arguments: draftJSON(t, green)})
	if _, committed := state.execute(ToolCall{Name: "commit", Arguments: "{}"}); !committed {
		t.Fatal("all-stations draft did not commit through the tool state")
	}

	unweighted := env.validateDraft(durationModeFixtureDraft(0))
	joined := strings.Join(unweighted.Violations, ";")
	if unweighted.Valid || strings.Count(joined, "missing_weight") != 2 {
		t.Errorf("weight-0 violations = %v, want 2 missing_weight", unweighted.Violations)
	}
}

// TestDurationModeLoadPricingUnits pins the extraction rules
// for a duration-mode station under a rep-range rule: unscaled
// prior, duration rating rules on an anchor, the unrated
// challenge step, and no invented target without a class or a
// bodyweight.
func TestDurationModeLoadPricingUnits(t *testing.T) {
	catalog := map[string]model.Exercise{
		"loaded-carry": {
			ID: "loaded-carry", Mechanic: "isolation",
			PrimaryMuscles: []string{"core"},
			Equipment:      []string{"dumbbell"},
			Type:           "free_weights", Loadable: true, Mode: "duration",
		},
	}
	classes := []model.LoadClass{{
		ID: "isolation", Mechanic: "isolation",
		PrimaryMuscles:     []string{"core"},
		StepPercentMin:     2.5,
		StepPercentMax:     5,
		DecreasePercent:    10,
		BodyweightFraction: 0.5,
		PriorFraction:      1,
		RoundingKg:         1,
	}}
	load := model.MethodologyLoad{
		Kind: model.LoadKindRepRange, RepRange: model.CountRange{Min: 10, Max: 20},
	}
	selected := []pipeline.SelectedExercise{{ExerciseID: "loaded-carry", Phase: "work"}}

	target := targetFor(t, extractLoadTargets(
		selected, catalog, nil, classes, load, 80, nil, nil, nil), "loaded-carry")
	if target.Kind != "prior" || target.WeightKg != 40 || target.Reps != 0 {
		t.Fatalf("prior = %+v, want prior 40kg reps 0", target)
	}

	for _, tc := range []struct {
		rating    string
		challenge map[string]int
		weight    float64
		kind      string
	}{
		{"ok", nil, 50, "anchor"},
		{"easy", nil, 50, "anchor"},
		{"too_easy", nil, 53, "increase"},
		{"too_hard", nil, 49, "decrease"},
		{"impossible", nil, 45, "recalibrate"},
		{"", map[string]int{"core": 0}, 51, "progress"},
		{"", map[string]int{"core": 2}, 50, "anchor"},
	} {
		anchor := pipeline.LoadAnchor{
			ExerciseID: "loaded-carry", Performed: true,
			LastWeight: 50, Rating: tc.rating,
		}
		target = targetFor(t, extractLoadTargets(
			selected, catalog, []pipeline.LoadAnchor{anchor},
			classes, load, 80, tc.challenge, nil, nil), "loaded-carry")
		if target.WeightKg != tc.weight || target.Kind != tc.kind || target.Reps != 0 {
			t.Errorf("rating %q challenge %v target = %+v, want %s %gkg reps 0",
				tc.rating, tc.challenge, target, tc.kind, tc.weight)
		}
	}

	if targets := extractLoadTargets(
		selected, catalog, nil, classes, load, 0, nil, nil, nil); len(targets) != 0 {
		t.Errorf("no-bodyweight targets = %+v, want none", targets)
	}
	if targets := extractLoadTargets(
		selected, catalog, nil, nil, load, 80, nil, nil, nil); len(targets) != 0 {
		t.Errorf("no-class targets = %+v, want none", targets)
	}
}
