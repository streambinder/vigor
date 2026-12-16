//go:build integration

package llm

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Helpers for the short-duration and real-catalog trajectories in
// TestGenTrainingDAGTrajectories. They measure coverage on the
// SELECT_EXERCISES output — the first moment the selection exists —
// instead of on the loaded training, so a coverage failure points at
// the selection itself and the selection-to-load drop stays a separate
// metric (Q-003, ratified by Davide).

// sevenMuscleGroups is the canonical muscle vocabulary the coverage
// metrics count over.
var sevenMuscleGroups = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}

// catalogEquipment is the equipment slice a real-catalog subset may
// draw from: bodyweight (no equipment) plus dumbbell, bench and
// pull-up bar. Anything else (barbell, cable, machines, bands, ...)
// is out, so the subset stays servable in a home gym.
var catalogEquipment = map[string]bool{"dumbbell": true, "bench": true, "pull-up bar": true}

// loadRealCatalog reads the production exercise catalog
// (knowledge/features/exercises.json, 1489 exercises) and maps it
// straight onto model.Exercise: the catalog fields carry the same
// JSON tags as the model, so no translation layer exists to drift.
// The path is relative to the package directory, where go test runs.
func loadRealCatalog(t *testing.T) []model.Exercise {
	t.Helper()
	raw, err := os.ReadFile("../../knowledge/features/exercises.json")
	if err != nil {
		t.Fatalf("real catalog: %v", err)
	}
	var catalog []model.Exercise
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("real catalog unmarshal: %v", err)
	}
	if len(catalog) < 1000 {
		t.Fatalf("real catalog has %d exercises, want the full catalog (>= 1000)", len(catalog))
	}
	byID := poolByID(catalog)
	if _, ok := byID["pull-up"]; !ok {
		t.Fatal("real catalog is missing the known exercise pull-up")
	}
	return catalog
}

// realCatalogSubset builds a deterministic ~60-exercise work pool from
// the real catalog: exercises sorted by ID, equipment within
// catalogEquipment, primary muscle in the seven groups, at least 3 per
// (type, primary) cell before filling to the cap of 60 (max 8 per
// cell). Both Types the slice serves — bodyweight and free_weights —
// cover all seven groups, so the auto pick-type node can filter to
// either one without making a group unservable. One cell is thin by
// catalog construction, not by sampling: free_weights/glutes has a
// single exercise in the allowed-equipment slice, so a free_weights
// session has exactly one glutes-primary candidate. Warmup and
// cooldown come from the catalog mobility exercises with the same
// equipment filter, first 10 and next 10 by ID.
func realCatalogSubset(t *testing.T) (work, warmup, cooldown []model.Exercise) {
	t.Helper()
	catalog := loadRealCatalog(t)
	sorted := append([]model.Exercise{}, catalog...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	seven := make(map[string]bool, len(sevenMuscleGroups))
	for _, muscle := range sevenMuscleGroups {
		seven[muscle] = true
	}
	allowed := func(ex model.Exercise) bool {
		for _, equipment := range ex.Equipment {
			if !catalogEquipment[equipment] {
				return false
			}
		}
		return true
	}
	primary := func(ex model.Exercise) string {
		if len(ex.Muscles) == 0 {
			return ""
		}
		return ex.Muscles[0]
	}

	const (
		subsetCap  = 60
		cellMin    = 3
		cellMax    = 8
		phaseCount = 10
	)
	counts := map[[2]string]int{}
	seen := map[string]bool{}
	take := func(ex model.Exercise, cap int) bool {
		if len(work) >= subsetCap || seen[ex.ID] {
			return false
		}
		cell := [2]string{ex.Type, primary(ex)}
		if counts[cell] >= cap {
			return false
		}
		work = append(work, ex)
		seen[ex.ID] = true
		counts[cell]++
		return true
	}
	for _, ex := range sorted {
		if ex.IsMobility || !allowed(ex) || !seven[primary(ex)] {
			continue
		}
		take(ex, cellMin)
	}
	for _, ex := range sorted {
		if len(work) >= subsetCap {
			break
		}
		if ex.IsMobility || !allowed(ex) || !seven[primary(ex)] {
			continue
		}
		take(ex, cellMax)
	}
	if len(work) != subsetCap {
		t.Fatalf("real catalog subset has %d work exercises, want %d", len(work), subsetCap)
	}
	for _, typ := range []string{"bodyweight", "free_weights"} {
		for _, muscle := range sevenMuscleGroups {
			if counts[[2]string{typ, muscle}] == 0 {
				t.Fatalf("real catalog subset: type %s cannot serve primary muscle %s", typ, muscle)
			}
		}
	}

	var mobility []model.Exercise
	for _, ex := range sorted {
		if ex.IsMobility && allowed(ex) {
			mobility = append(mobility, ex)
		}
	}
	if len(mobility) < 2*phaseCount {
		t.Fatalf("real catalog subset: %d mobility exercises, want at least %d", len(mobility), 2*phaseCount)
	}
	return work, mobility[:phaseCount], mobility[phaseCount : 2*phaseCount]
}

// selectionFromSteps parses the SELECT_EXERCISES step output back into
// the structured selection, with the same extractJSON parsing the node
// itself uses.
func selectionFromSteps(t *testing.T, steps []model.ModelStep) pipeline.ExerciseSelection {
	t.Helper()
	for _, step := range steps {
		if step.Step != string(pipeline.StepSelectExercises) {
			continue
		}
		var selection pipeline.ExerciseSelection
		if err := json.Unmarshal(extractJSON([]byte(step.LLM.Data().Output)), &selection); err != nil {
			t.Fatalf("selection step unmarshal: %v", err)
		}
		return selection
	}
	t.Fatal("no SELECT_EXERCISES step in the trajectory")
	return pipeline.ExerciseSelection{}
}

// jevPrimaryMuscles reads the Jev scores out of the TARGET_MUSCLES
// decision step: a muscle is primary at score >= 1.5, the same
// threshold runMuscleTargetingNode applies. The map carries every
// scored muscle for logging; the slice carries the primaries only.
func jevPrimaryMuscles(steps []model.ModelStep) (primaries []string, scores map[string]float64) {
	scores = map[string]float64{}
	for _, step := range steps {
		if step.Step != string(pipeline.StepTargetMuscles) {
			continue
		}
		for _, answer := range step.DM.Data().Answers {
			muscle, ok := strings.CutPrefix(answer.ID, "muscle:")
			if !ok {
				continue
			}
			scores[muscle] = answer.Score
			if answer.Score >= 1.5 {
				primaries = append(primaries, muscle)
			}
		}
	}
	sort.Strings(primaries)
	return primaries, scores
}

// selectionAnalysis is the selection-side measurement of one finished
// trajectory: coverage on the work selection, Jev primaries, and the
// selection-to-load drop (M2), each reported separately.
type selectionAnalysis struct {
	selectedWork   []string
	covered        map[string]bool // any muscle position in the selection
	primaryCovered map[string]bool // Muscles[0] in the selection
	primaries      []string
	scores         map[string]float64
	loadedWork     map[string]bool
	dropped        []string // selected for work, absent from the loaded training
}

func analyzeSelection(t *testing.T, training *model.Training, steps []model.ModelStep, pool []model.Exercise) selectionAnalysis {
	t.Helper()
	selection := selectionFromSteps(t, steps)
	byID := poolByID(pool)
	analysis := selectionAnalysis{
		covered:        map[string]bool{},
		primaryCovered: map[string]bool{},
		loadedWork:     workExerciseIDs(training),
	}
	analysis.primaries, analysis.scores = jevPrimaryMuscles(steps)
	for _, selected := range selection.Exercises {
		if selected.Phase != "work" {
			continue
		}
		analysis.selectedWork = append(analysis.selectedWork, selected.ExerciseID)
		ex, ok := byID[selected.ExerciseID]
		if !ok {
			t.Errorf("selected work exercise %q is not in the pool", selected.ExerciseID)
			continue
		}
		for _, muscle := range ex.Muscles {
			analysis.covered[muscle] = true
		}
		if len(ex.Muscles) > 0 {
			analysis.primaryCovered[ex.Muscles[0]] = true
		}
		if !analysis.loadedWork[selected.ExerciseID] {
			analysis.dropped = append(analysis.dropped, selected.ExerciseID)
		}
	}
	sort.Strings(analysis.selectedWork)
	sort.Strings(analysis.dropped)
	return analysis
}

func (a selectionAnalysis) coverageCount() int {
	count := 0
	for _, muscle := range sevenMuscleGroups {
		if a.covered[muscle] {
			count++
		}
	}
	return count
}

func (a selectionAnalysis) missingGroups() []string {
	var missing []string
	for _, muscle := range sevenMuscleGroups {
		if !a.covered[muscle] {
			missing = append(missing, muscle)
		}
	}
	return missing
}

// assertFullBodySelection checks the invariants of a full-body
// short-duration scenario against the selection, not the load: the
// ratified soft coverage threshold (minCoverage of 7 groups), every
// Jev primary served by a primary exercise in the selection (M1), and
// the generated duration within the production ±15% tolerance. The
// selection-to-load drop (M2) is measured and logged, not asserted:
// it is a separate metric from selection coverage.
func assertFullBodySelection(t *testing.T, training *model.Training, steps []model.ModelStep, req TrainingGenerationRequest, minCoverage int) {
	t.Helper()
	analysis := analyzeSelection(t, training, steps, append(append([]model.Exercise{}, req.WorkExercises...), append(req.WarmupExercises, req.CooldownExercises...)...))
	t.Logf("selection coverage %d/7 (missing: %v); selected work=%d dropped to load=%d %v; Jev primaries=%v scores=%v; generated duration %dmin vs requested %dmin",
		analysis.coverageCount(), analysis.missingGroups(), len(analysis.selectedWork), len(analysis.dropped), analysis.dropped,
		analysis.primaries, analysis.scores, training.CalculateDuration()/60, req.Duration)

	if got := analysis.coverageCount(); got < minCoverage {
		t.Errorf("selection coverage = %d/7, want at least %d/7 (missing: %v)", got, minCoverage, analysis.missingGroups())
	}
	// M5: with no Jev primary the selection has no anchor at all.
	if len(analysis.primaries) == 0 {
		t.Error("TARGET_MUSCLES produced no primary muscle (no Jev score >= 1.5): the selection has no anchor (M5)")
	}
	// M1: a Jev primary with no primary exercise in the selection is
	// uncovered even when the group appears as a secondary muscle.
	for _, primary := range analysis.primaries {
		if !analysis.primaryCovered[primary] {
			t.Errorf("Jev primary %q (score %.2f) has no primary exercise in the selection (M1)", primary, analysis.scores[primary])
		}
	}
	if err := training.ValidateDuration(req.Duration); err != nil {
		t.Errorf("generated duration %dmin vs requested %dmin: %v", training.CalculateDuration()/60, req.Duration, err)
	}
}
