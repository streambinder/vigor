package llm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// shippedLoadClasses reads the declared classes from the
// knowledge features, so regressions run on the shipped data.
func shippedLoadClasses(t *testing.T) []model.LoadClass {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "knowledge", "features", "load_classes.json"))
	if err != nil {
		t.Fatalf("read load classes: %v", err)
	}
	var classes []model.LoadClass
	if err := json.Unmarshal(raw, &classes); err != nil {
		t.Fatalf("unmarshal load classes: %v", err)
	}
	return classes
}

func strengthLoadRules() model.MethodologyLoad {
	return model.MethodologyLoad{
		Kind:             model.LoadKindRepRange,
		RepRange:         model.CountRange{Min: 6, Max: 12},
		OKRepIncrement:   1,
		EasyRepIncrement: 2,
	}
}

func loadFixtureCatalog() map[string]model.Exercise {
	return map[string]model.Exercise{
		"machine-press": {
			ID: "machine-press", Mechanic: "compound",
			PrimaryMuscles: []string{"chest"},
			Equipment:      []string{"chest press machine"},
			Type:           "machines_cables", Loadable: true, Mode: "reps",
		},
		"barbell-press": {
			ID: "barbell-press", Mechanic: "compound",
			PrimaryMuscles: []string{"chest"},
			Equipment:      []string{"barbell"},
			Type:           "free_weights", Loadable: true, Mode: "reps",
		},
		"machine-fly": {
			ID: "machine-fly", Mechanic: "isolation",
			PrimaryMuscles: []string{"chest"},
			Equipment:      []string{"pec deck machine"},
			Type:           "machines_cables", Loadable: true, Mode: "reps",
		},
		"dumbbell-curl": {
			ID: "dumbbell-curl", Mechanic: "isolation",
			PrimaryMuscles: []string{"arms"},
			Equipment:      []string{"dumbbell"},
			Type:           "free_weights", Loadable: true, Mode: "reps",
		},
		"machine-row": {
			ID: "machine-row", Mechanic: "compound",
			PrimaryMuscles: []string{"back"},
			Equipment:      []string{"chest press machine"},
			Type:           "machines_cables", Loadable: true, Mode: "reps",
		},
	}
}

func targetFor(
	t *testing.T, targets []pipeline.LoadTarget, exerciseID string,
) pipeline.LoadTarget {
	t.Helper()
	for _, target := range targets {
		if target.ExerciseID == exerciseID {
			return target
		}
	}
	t.Fatalf("no target for %s in %+v", exerciseID, targets)
	return pipeline.LoadTarget{}
}

// Cycle 037 shipped knowledge: every mechanic and muscle
// combination matches a declared class, steps are the
// ratified 2.5, 5, and 5-7.5 percent, and every methodology
// declares a load kind with the load text (cycle 054):
// rep_range rules carry range and increments, duration
// rules carry a prior fraction and no rep range.
func TestShippedLoadKnowledge(t *testing.T) {
	classes := shippedLoadClasses(t)
	for _, class := range classes {
		if err := class.Validate(); err != nil {
			t.Errorf("shipped class invalid: %v", err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "knowledge", "features", "muscles.json"))
	if err != nil {
		t.Fatalf("read muscles: %v", err)
	}
	var muscles []model.Muscle
	if err := json.Unmarshal(raw, &muscles); err != nil {
		t.Fatalf("unmarshal muscles: %v", err)
	}
	for _, mechanic := range model.Mechanics {
		for _, muscle := range muscles {
			ex := model.Exercise{
				Mechanic: mechanic, PrimaryMuscles: []string{muscle.ID},
				Type: "free_weights",
			}
			if _, ok := model.LoadClassFor(classes, ex); !ok {
				t.Errorf("no load class for %s %s", mechanic, muscle.ID)
			}
		}
	}
	steps := make(map[[2]float64]bool)
	for _, class := range classes {
		steps[[2]float64{class.StepPercentMin, class.StepPercentMax}] = true
	}
	for _, want := range [][2]float64{{2.5, 2.5}, {5, 5}, {5, 7.5}} {
		if !steps[want] {
			t.Errorf("ratified step %v not declared in %+v", want, classes)
		}
	}

	raw, err = os.ReadFile(filepath.Join(
		"..", "..", "knowledge", "features", "methodologies.json"))
	if err != nil {
		t.Fatalf("read methodologies: %v", err)
	}
	var rows []struct {
		ID          string                `json:"id"`
		Description string                `json:"description"`
		Work        model.MethodologyWork `json:"work"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("unmarshal methodologies: %v", err)
	}
	for _, row := range rows {
		load := row.Work.Load
		switch load.Kind {
		case model.LoadKindRepRange:
			if load.RepRange.Min <= 0 ||
				load.RepRange.Min > load.RepRange.Max ||
				load.OKRepIncrement <= 0 ||
				load.EasyRepIncrement <= load.OKRepIncrement {
				t.Errorf("%s load rules = %+v", row.ID, load)
			}
		case model.LoadKindDuration:
			if load.PriorFraction <= 0 || load.PriorFraction > 1 ||
				load.RepRange.Max > 0 {
				t.Errorf("%s duration load rules = %+v", row.ID, load)
			}
		default:
			t.Errorf("%s declares load kind %q", row.ID, load.Kind)
		}
		if !strings.Contains(row.Description, "LOAD RULES:") ||
			!strings.Contains(row.Description, "[LOAD TARGETS]") ||
			!strings.Contains(row.Description, "prior target") {
			t.Errorf("%s description does not state load rules", row.ID)
		}
	}
}

// Ok anchors the last performed load and double progression
// moves reps first; at the rep range top the load steps by
// the class percent and reps reset to the floor.
func TestLoadTargetOKAnchorsDoubleProgression(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 47, LastReps: 8, Rating: "ok",
	}
	targets := extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil)
	target := targetFor(t, targets, "machine-press")
	if target.Kind != "anchor" || target.WeightKg != 47 ||
		target.Reps != 9 {
		t.Fatalf("ok target = %+v, want anchor 47kg x9", target)
	}

	anchor.LastReps = 12
	targets = extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil)
	target = targetFor(t, targets, "machine-press")
	// large compound machine: +5 percent, 1kg rounding
	if target.WeightKg != 49 || target.Reps != 6 {
		t.Fatalf("ok at rep top = %+v, want 49kg x6", target)
	}
}

// Easy progresses faster than ok, too easy steps the load at
// the top of the class percent range. Easy is never ignored.
func TestLoadTargetEasyProgresses(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "dumbbell-curl", Phase: "work"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "dumbbell-curl", Performed: true,
		LastWeight: 10, LastReps: 8, Rating: "easy",
	}
	target := targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil),
		"dumbbell-curl")
	if target.Kind != "progress" || target.WeightKg != 10 ||
		target.Reps != 10 {
		t.Fatalf("easy target = %+v, want progress 10kg x10", target)
	}

	anchor.Rating = "too_easy"
	anchor.LastWeight = 20
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil),
		"dumbbell-curl")
	// small isolation: +2.5 percent, 0.25kg rounding
	if target.Kind != "increase" || target.WeightKg != 20.5 ||
		target.Reps != 6 {
		t.Fatalf("too easy target = %+v, want increase 20.5kg x6", target)
	}
}

// A first impossible rating recalibrates and keeps the
// exercise; the target drops by the declared decrease
// percent. A mitigated rating anchors at the performed dose
// with no second penalty.
func TestLoadTargetImpossibleRecalibrates(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 50, LastReps: 6, Rating: "impossible",
		ProposedWeight: 50, ProposedReps: 6, ImpossibleCount: 1,
	}
	target := targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil),
		"machine-press")
	if target.Kind != "recalibrate" || target.WeightKg != 45 ||
		target.Reps != 6 {
		t.Fatalf("impossible target = %+v, want recalibrate 45kg x6", target)
	}

	anchor.Reduced = true
	anchor.LastWeight = 40
	anchor.ImpossibleCount = 0
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil),
		"machine-press")
	if target.Kind != "anchor" || target.WeightKg != 40 {
		t.Fatalf("mitigated target = %+v, want anchor 40kg", target)
	}

	// skipped at an impossible proposal recalibrates from it
	anchor = pipeline.LoadAnchor{
		ExerciseID: "machine-press", Rating: "impossible",
		ProposedWeight: 50, ProposedReps: 6, ImpossibleCount: 1,
	}
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil),
		"machine-press")
	if target.Kind != "recalibrate" || target.WeightKg != 45 {
		t.Fatalf("skipped impossible = %+v, want recalibrate 45kg", target)
	}
}

// Percent steps under 25 kg stay inside the 10 percent
// ceiling, rounding included: no kilogram floor inflates the
// step on light loads.
func TestLoadStepPercentUnder25Kg(t *testing.T) {
	for _, class := range shippedLoadClasses(t) {
		for _, anchor := range []float64{5, 10, 15, 20, 24} {
			for _, percent := range []float64{
				class.StepPercentMin, class.StepPercentMax,
			} {
				target := steppedLoad(anchor, percent, class.RoundingKg)
				if target > anchor*1.10+1e-9 {
					t.Errorf("%s anchor %g step %g%% = %g, over ceiling",
						class.ID, anchor, percent, target)
				}
				if target < anchor {
					t.Errorf("%s anchor %g step %g%% = %g, went down",
						class.ID, anchor, percent, target)
				}
			}
		}
	}
}

// A new exercise gets a first-session prior: from a similar
// performed exercise scaled by the declared fraction, else a
// declared fraction of bodyweight by class. Without either,
// no target is invented.
func TestLoadTargetNewExercisePrior(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-row", Phase: "work"},
		{ExerciseID: "dumbbell-curl", Phase: "work"},
	}
	anchors := []pipeline.LoadAnchor{{
		// same equipment as machine-row, different muscle:
		// similarity needs the primary muscle too, so this
		// anchor must not price the row
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 50, LastReps: 8, Rating: "ok",
	}, {
		ExerciseID: "barbell-press", Performed: true,
		LastWeight: 60, LastReps: 8, Rating: "ok",
	}}
	// machine-row shares no primary muscle with the anchors:
	// bodyweight prior, large compound fraction of 80kg
	targets := extractLoadTargets(selected, catalog, anchors,
		classes, strengthLoadRules(), 80, nil, nil, nil)
	row := targetFor(t, targets, "machine-row")
	if row.Kind != "prior" || row.WeightKg != 28 || row.Reps != 6 {
		t.Fatalf("row prior = %+v, want prior 28kg x6", row)
	}
	curl := targetFor(t, targets, "dumbbell-curl")
	if curl.Kind != "prior" || curl.WeightKg != 6.5 {
		t.Fatalf("curl prior = %+v, want prior 6.5kg", curl)
	}

	// a similar performed exercise prices the prior instead:
	// machine-fly shares chest and isolation with nothing
	// performed, barbell-press shares chest but not mechanic;
	// add a performed isolation chest anchor on the same
	// equipment family
	catalog["cable-fly"] = model.Exercise{
		ID: "cable-fly", Mechanic: "isolation",
		PrimaryMuscles: []string{"chest"},
		Equipment:      []string{"pec deck machine"},
		Type:           "machines_cables", Loadable: true, Mode: "reps",
	}
	anchors = append(anchors, pipeline.LoadAnchor{
		ExerciseID: "cable-fly", Performed: true,
		LastWeight: 25, LastReps: 10, Rating: "ok",
	})
	targets = extractLoadTargets(
		[]pipeline.SelectedExercise{{ExerciseID: "machine-fly", Phase: "work"}},
		catalog, anchors, classes, strengthLoadRules(), 80, nil, nil, nil)
	fly := targetFor(t, targets, "machine-fly")
	// medium isolation prior fraction 0.8 of 25kg
	if fly.Kind != "prior" || fly.WeightKg != 20 || fly.Reps != 6 {
		t.Fatalf("fly prior = %+v, want prior 20kg x6", fly)
	}

	// no bodyweight and no similar anchor: no invented target
	targets = extractLoadTargets(selected, catalog, nil,
		classes, strengthLoadRules(), 0, nil, nil, nil)
	if len(targets) != 0 {
		t.Fatalf("targets without prior = %+v, want none", targets)
	}
}

// Too hard decreases by the class step, unrated history
// anchors the performed dose,
// and duration or undeclared methodologies get no targets.
func TestLoadTargetOtherRatings(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "barbell-press", Phase: "work"},
		{ExerciseID: "machine-press", Phase: "warmup"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "barbell-press", Performed: true,
		LastWeight: 60, LastReps: 8, Rating: "too_hard",
	}
	targets := extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil)
	if len(targets) != 1 {
		t.Fatalf("warmup received a target: %+v", targets)
	}
	target := targets[0]
	// large compound free weights: -5 percent, 0.5kg rounding,
	// and the machine class must not win for free weights
	if target.ClassID != "large_compound" ||
		target.Kind != "decrease" || target.WeightKg != 57 ||
		target.Reps != 8 {
		t.Fatalf("too hard target = %+v, want decrease 57kg x8", target)
	}

	anchor.Rating = ""
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(), 80, nil, nil, nil),
		"barbell-press")
	if target.Kind != "anchor" || target.WeightKg != 60 ||
		target.Reps != 8 {
		t.Fatalf("unrated target = %+v, want anchor 60kg x8", target)
	}

	if got := extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes,
		model.MethodologyLoad{}, 80, nil, nil, nil); got != nil {
		t.Fatalf("undeclared load rules gave targets %+v", got)
	}
	if got := extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, nil,
		strengthLoadRules(), 80, nil, nil, nil); got != nil {
		t.Fatalf("no classes gave targets %+v", got)
	}
}

// The generation wiring (cycle 055): extraction prices the
// selected weighted work exercises from the request, explicit
// programs included; only a missing methodology yields none.
func TestLoadTargetsForGeneration(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	methodology := &model.Methodology{ID: "strength"}
	if err := methodology.SetWork(model.MethodologyWork{
		Load: strengthLoadRules(),
	}); err != nil {
		t.Fatal(err)
	}
	req := TrainingGenerationRequest{
		Profiles:    []model.Profile{{Weight: 80}},
		LoadClasses: classes,
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}}
	history := pipeline.HistoryAnalysis{Anchors: []pipeline.LoadAnchor{{
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 47, LastReps: 8, Rating: "ok",
	}}}
	targets := loadTargetsFor(req, selection, history,
		methodology, catalog, muscleFeedback{}, elementResolution{}, nil)
	if len(targets) != 1 || targets[0].WeightKg != 47 {
		t.Fatalf("guided targets = %+v", targets)
	}

	// a named program without prescribed loads prices the
	// same way: a novel small isolation exercise with no
	// similar anchor gets its bodyweight prior instead of an
	// invented load
	selection = pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "dumbbell-curl", Phase: "work"},
	}}
	targets = loadTargetsFor(req, selection,
		pipeline.HistoryAnalysis{}, methodology, catalog, muscleFeedback{}, elementResolution{}, nil)
	prior := targetFor(t, targets, "dumbbell-curl")
	if prior.Kind != "prior" || prior.WeightKg != 6.5 {
		t.Fatalf("named program prior = %+v, want prior 6.5kg", prior)
	}
	if got := loadTargetsFor(req, selection, history,
		nil, catalog, muscleFeedback{}, elementResolution{}, nil); got != nil {
		t.Fatalf("no methodology targets = %+v, want none", got)
	}
}

// History extraction arms the load rules: ok anchors, easy
// progresses, a first impossible recalibrates without
// avoiding, and the anchor facts ride the result.
func TestHistoryNodeLoadRatings(t *testing.T) {
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{},
	})
	training := actualsTraining()
	feedback := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			ActivityFeedback: datatypes.JSON(
				`{"bench-press":"easy","squat":"ok"}`),
		},
	}
	result, _, err := runHistoryNode(
		context.Background(), "", []model.Training{training}, feedback,
		nil, nil, nil, nil, NewKnowledgeTracker())
	if err != nil {
		t.Fatalf("runHistoryNode: %v", err)
	}
	byExercise := make(map[string]pipeline.ProgressionSignal)
	for _, p := range result.Progressions {
		byExercise[p.ExerciseID] = p
	}
	if p := byExercise["bench-press"]; p.Action != "progress" ||
		p.Signal != "easy" || float64(p.FromWeight) != 40 {
		t.Fatalf("easy progression = %+v", p)
	}
	if p := byExercise["squat"]; p.Action != "anchor" ||
		p.Signal != "ok" || float64(p.ToWeight) != 60 {
		t.Fatalf("ok progression = %+v", p)
	}
	if len(result.Anchors) != 2 {
		t.Fatalf("anchors = %+v, want both exercises", result.Anchors)
	}
	for _, anchor := range result.Anchors {
		if !anchor.Performed || anchor.LastWeight <= 0 {
			t.Fatalf("anchor = %+v", anchor)
		}
	}
}

// TestLoadTargetsForElementCatalog proves a selected exercise
// known only through the element catalog still prices its
// target (cycle 041) instead of leaving the load to invention.
func TestLoadTargetsForElementCatalog(t *testing.T) {
	catalog := loadFixtureCatalog()
	pinned := catalog["machine-press"]
	methodology := &model.Methodology{ID: "strength"}
	methodology.SetWork(model.MethodologyWork{Load: strengthLoadRules()})
	req := TrainingGenerationRequest{
		Profiles:       []model.Profile{{Weight: 80}},
		LoadClasses:    shippedLoadClasses(t),
		ElementCatalog: []model.Exercise{pinned},
	}
	selection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}}
	targets := loadTargetsFor(req, selection, pipeline.HistoryAnalysis{},
		methodology, map[string]model.Exercise{}, muscleFeedback{}, elementResolution{}, nil)
	target := targetFor(t, targets, "machine-press")
	if target.WeightKg <= 0 {
		t.Errorf("element catalog target = %+v, want a priced load", target)
	}
}

// Cycle 053: an unrated performed exercise under a fresh
// challenge 0 on its primary muscle progresses on the easy
// path; challenge 2 holds the executed dose and wins over a
// challenge 0 on another primary muscle; a rated exercise
// follows its rating and never the challenge.
func TestLoadTargetUnratedChallengeProgression(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 47, LastReps: 8,
	}
	target := targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(),
		80, map[string]int{"chest": 0}, nil, nil), "machine-press")
	if target.Kind != "progress" || target.WeightKg != 47 ||
		target.Reps != 10 {
		t.Fatalf("unrated challenge 0 = %+v, want progress 47kg x10", target)
	}

	// at the rep-range top the easy path steps the load by the
	// class percent and resets reps to the floor
	anchor.LastReps = 12
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(),
		80, map[string]int{"chest": 0}, nil, nil), "machine-press")
	if target.Kind != "progress" || target.WeightKg != 49 ||
		target.Reps != 6 {
		t.Fatalf("unrated challenge 0 at top = %+v, want progress 49kg x6", target)
	}
	anchor.LastReps = 8

	// challenge 2 holds the executed dose
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(),
		80, map[string]int{"chest": 2}, nil, nil), "machine-press")
	if target.Kind != "anchor" || target.WeightKg != 47 ||
		target.Reps != 8 {
		t.Fatalf("unrated challenge 2 = %+v, want anchor 47kg x8", target)
	}

	// challenge 2 on one primary muscle wins over challenge 0
	// on another
	catalog["machine-press"] = model.Exercise{
		ID: "machine-press", Mechanic: "compound",
		PrimaryMuscles: []string{"chest", "arms"},
		Equipment:      []string{"chest press machine"},
		Type:           "machines_cables", Loadable: true, Mode: "reps",
	}
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(),
		80, map[string]int{"chest": 0, "arms": 2}, nil, nil), "machine-press")
	if target.Kind != "anchor" || target.Reps != 8 {
		t.Fatalf("challenge 2 over 0 = %+v, want anchor x8", target)
	}

	// a rated exercise ignores the challenge both ways: ok
	// keeps the ok increment under challenge 0, too hard still
	// decreases under challenge 0
	anchor.Rating = "ok"
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(),
		80, map[string]int{"chest": 0}, nil, nil), "machine-press")
	if target.Kind != "anchor" || target.Reps != 9 {
		t.Fatalf("rated ok under challenge 0 = %+v, want anchor x9", target)
	}
	anchor.Rating = "too_hard"
	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, strengthLoadRules(),
		80, map[string]int{"chest": 0}, nil, nil), "machine-press")
	if target.Kind != "decrease" || target.WeightKg >= 47 {
		t.Fatalf("rated too hard under challenge 0 = %+v, want decrease", target)
	}
}

// Cycle 053: a novel exercise under a fresh challenge 0 prices
// its similar prior at the anchor load; without the signal, or
// under challenge 2, the declared prior fraction applies.
func TestLoadTargetNovelPriorChallenge(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	catalog["cable-fly"] = model.Exercise{
		ID: "cable-fly", Mechanic: "isolation",
		PrimaryMuscles: []string{"chest"},
		Equipment:      []string{"pec deck machine"},
		Type:           "machines_cables", Loadable: true, Mode: "reps",
	}
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-fly", Phase: "work"},
	}
	anchors := []pipeline.LoadAnchor{{
		ExerciseID: "cable-fly", Performed: true,
		LastWeight: 25, LastReps: 10,
	}}
	target := targetFor(t, extractLoadTargets(selected, catalog,
		anchors, classes, strengthLoadRules(), 80,
		map[string]int{"chest": 0}, nil, nil), "machine-fly")
	if target.Kind != "prior" || target.WeightKg != 25 {
		t.Fatalf("prior under challenge 0 = %+v, want prior 25kg", target)
	}
	target = targetFor(t, extractLoadTargets(selected, catalog,
		anchors, classes, strengthLoadRules(), 80, nil, nil, nil), "machine-fly")
	if target.Kind != "prior" || target.WeightKg != 20 {
		t.Fatalf("prior without signal = %+v, want prior 20kg", target)
	}
	target = targetFor(t, extractLoadTargets(selected, catalog,
		anchors, classes, strengthLoadRules(), 80,
		map[string]int{"chest": 2}, nil, nil), "machine-fly")
	if target.Kind != "prior" || target.WeightKg != 20 {
		t.Fatalf("prior under challenge 2 = %+v, want prior 20kg", target)
	}
}

// Cycle 054: a duration-kind rule prices weight only. The
// performed anchor repeats on ok, easy, and
// unrated ratings and is never scaled by the prior fraction;
// too easy, too hard, and impossible move it by the class
// step and decrease percent. Reps stay 0: the dose is
// duration.
func TestLoadTargetDurationAnchor(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	load := model.MethodologyLoad{
		Kind: model.LoadKindDuration, PriorFraction: 0.5,
	}
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}
	for _, tc := range []struct {
		rating  string
		reduced bool
		weight  float64
		kind    string
	}{
		{"ok", false, 50, "anchor"},
		{"easy", false, 50, "anchor"},
		{"", false, 50, "anchor"},
		{"too_hard", true, 50, "anchor"},
		{"impossible", true, 50, "anchor"},
		// large compound machine: +7.5 percent max step,
		// -5 percent min step, -10 percent decrease, 1kg
		// rounding
		{"too_easy", false, 54, "increase"},
		{"too_hard", false, 48, "decrease"},
		{"impossible", false, 45, "recalibrate"},
	} {
		anchor := pipeline.LoadAnchor{
			ExerciseID: "machine-press", Performed: true,
			LastWeight: 50, Rating: tc.rating, Reduced: tc.reduced,
		}
		target := targetFor(t, extractLoadTargets(selected, catalog,
			[]pipeline.LoadAnchor{anchor}, classes, load, 80, nil, nil, nil),
			"machine-press")
		if target.WeightKg != tc.weight || target.Kind != tc.kind ||
			target.Reps != 0 {
			t.Errorf("rating %q reduced %v target = %+v, want %s %gkg reps 0",
				tc.rating, tc.reduced, target, tc.kind, tc.weight)
		}
	}

	// skipped at an impossible proposal recalibrates from it,
	// unscaled by the prior fraction
	anchor := pipeline.LoadAnchor{
		ExerciseID: "machine-press", Rating: "impossible",
		ProposedWeight: 50, ImpossibleCount: 1,
	}
	target := targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, load, 80, nil, nil, nil),
		"machine-press")
	if target.Kind != "recalibrate" || target.WeightKg != 45 ||
		target.Reps != 0 {
		t.Fatalf("skipped impossible = %+v, want recalibrate 45kg reps 0", target)
	}
}

// Cycle 054: a duration-kind prior scales the class prior by
// the declared methodology fraction, duration-mode exercises
// are priced, and without a similar anchor or a bodyweight
// no target is invented.
func TestLoadTargetDurationPrior(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	catalog["loaded-carry"] = model.Exercise{
		ID: "loaded-carry", Mechanic: "compound",
		PrimaryMuscles: []string{"legs"},
		Equipment:      []string{"dumbbell"},
		Type:           "free_weights", Loadable: true, Mode: "duration",
	}
	catalog["cable-fly"] = model.Exercise{
		ID: "cable-fly", Mechanic: "isolation",
		PrimaryMuscles: []string{"chest"},
		Equipment:      []string{"pec deck machine"},
		Type:           "machines_cables", Loadable: true, Mode: "reps",
	}
	load := model.MethodologyLoad{
		Kind: model.LoadKindDuration, PriorFraction: 0.5,
	}
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "loaded-carry", Phase: "work"},
		{ExerciseID: "machine-fly", Phase: "work"},
	}
	anchors := []pipeline.LoadAnchor{{
		ExerciseID: "cable-fly", Performed: true,
		LastWeight: 25, Rating: "ok",
	}}
	targets := extractLoadTargets(selected, catalog, anchors,
		classes, load, 80, nil, nil, nil)
	// loaded-carry: large compound bodyweight fraction 0.35
	// of 80kg is 28kg, scaled by the 0.5 prior fraction
	carry := targetFor(t, targets, "loaded-carry")
	if carry.Kind != "prior" || carry.WeightKg != 14 || carry.Reps != 0 {
		t.Fatalf("carry prior = %+v, want prior 14kg reps 0", carry)
	}
	// machine-fly: similar prior 0.8 of 25kg is 20kg, scaled
	// by the 0.5 prior fraction
	fly := targetFor(t, targets, "machine-fly")
	if fly.Kind != "prior" || fly.WeightKg != 10 || fly.Reps != 0 {
		t.Fatalf("fly prior = %+v, want prior 10kg reps 0", fly)
	}

	// no bodyweight and no similar anchor: no invented target
	targets = extractLoadTargets(
		[]pipeline.SelectedExercise{
			{ExerciseID: "loaded-carry", Phase: "work"},
		}, catalog, nil, classes, load, 0, nil, nil, nil)
	if len(targets) != 0 {
		t.Fatalf("duration targets without prior = %+v, want none", targets)
	}

	// a rep_range rule prices the duration-mode exercise
	// weight only, unscaled (cycle 076): large compound
	// bodyweight fraction 0.35 of 80kg is 28kg, reps 0
	targets = extractLoadTargets(
		[]pipeline.SelectedExercise{
			{ExerciseID: "loaded-carry", Phase: "work"},
		}, catalog, nil, classes, strengthLoadRules(), 80, nil, nil, nil)
	carry = targetFor(t, targets, "loaded-carry")
	if carry.Kind != "prior" || carry.WeightKg != 28 || carry.Reps != 0 {
		t.Fatalf("rep_range carry prior = %+v, want prior 28kg reps 0", carry)
	}
}

// Cycles 053+054: an unrated duration anchor under a fresh
// challenge 0 on its primary muscle steps the load by the
// class minimum percent, mirroring the rep_range easy path;
// challenge 2 holds the performed load, and a rated anchor
// never reads the challenge.
func TestLoadTargetDurationUnratedChallenge(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := loadFixtureCatalog()
	load := model.MethodologyLoad{
		Kind: model.LoadKindDuration, PriorFraction: 0.5,
	}
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "machine-press", Phase: "work"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "machine-press", Performed: true,
		LastWeight: 50,
	}
	// large compound machine: +5 percent min step, 1kg rounding
	target := targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, load, 80,
		map[string]int{"chest": 0}, nil, nil), "machine-press")
	if target.Kind != "progress" || target.WeightKg != 53 ||
		target.Reps != 0 {
		t.Fatalf("unrated duration challenge 0 = %+v, want progress 53kg reps 0", target)
	}

	target = targetFor(t, extractLoadTargets(selected, catalog,
		[]pipeline.LoadAnchor{anchor}, classes, load, 80,
		map[string]int{"chest": 2}, nil, nil), "machine-press")
	if target.Kind != "anchor" || target.WeightKg != 50 {
		t.Fatalf("unrated duration challenge 2 = %+v, want anchor 50kg", target)
	}

	for _, rating := range []string{"ok", "easy"} {
		anchor.Rating = rating
		target = targetFor(t, extractLoadTargets(selected, catalog,
			[]pipeline.LoadAnchor{anchor}, classes, load, 80,
			map[string]int{"chest": 0}, nil, nil), "machine-press")
		if target.Kind != "anchor" || target.WeightKg != 50 {
			t.Fatalf("rated %s duration under challenge 0 = %+v, want anchor 50kg",
				rating, target)
		}
	}
}

// Cycles 064, 066: an unrated bodyweight exercise progresses
// its repetitions from the fresh challenge signal on the
// declared easy increment, capped at the declared rep-range
// ceiling; challenge 2 and no signal hold the executed
// repetitions. Rated and duration-mode exercises price no
// bodyweight target, and the target carries weight zero and
// no class.
func TestBodyweightChallengeProgression(t *testing.T) {
	classes := shippedLoadClasses(t)
	catalog := map[string]model.Exercise{
		"bodyweight-pull": {
			ID: "bodyweight-pull", Mechanic: "compound",
			PrimaryMuscles: []string{"back", "arms"},
			Type:           "bodyweight", Mode: "reps",
		},
		"bodyweight-hold": {
			ID: "bodyweight-hold", Mechanic: "isolation",
			PrimaryMuscles: []string{"core"},
			Type:           "bodyweight", Mode: "duration",
		},
	}
	selected := []pipeline.SelectedExercise{
		{ExerciseID: "bodyweight-pull", Phase: "work"},
		{ExerciseID: "bodyweight-hold", Phase: "work"},
	}
	anchor := pipeline.LoadAnchor{
		ExerciseID: "bodyweight-pull", Performed: true, LastReps: 6,
	}
	holdAnchor := pipeline.LoadAnchor{
		ExerciseID: "bodyweight-hold", Performed: true, LastReps: 6,
	}
	extract := func(
		anchors []pipeline.LoadAnchor, challenge map[string]int,
	) []pipeline.LoadTarget {
		return extractLoadTargets(selected, catalog, anchors,
			classes, strengthLoadRules(), 80, challenge, nil, nil)
	}

	target := targetFor(t, extract(
		[]pipeline.LoadAnchor{anchor, holdAnchor},
		map[string]int{"back": 0, "core": 0}), "bodyweight-pull")
	if target.Kind != "progress" || target.Reps != 8 ||
		target.WeightKg != 0 || target.ClassID != "" {
		t.Fatalf("bodyweight challenge 0 = %+v, want progress x8 at weight 0", target)
	}
	if targets := extract([]pipeline.LoadAnchor{holdAnchor},
		map[string]int{"core": 0}); len(targets) != 0 {
		t.Fatalf("duration-mode bodyweight targets = %+v, want none", targets)
	}

	// the declared ceiling caps the progression and records
	// the ceiling kind, at and past the cap alike: no reset
	for _, reps := range []int{11, 12, 14} {
		anchor.LastReps = reps
		target = targetFor(t, extract([]pipeline.LoadAnchor{anchor},
			map[string]int{"back": 0}), "bodyweight-pull")
		if target.Kind != "ceiling" || target.Reps != 12 {
			t.Fatalf("bodyweight at %d reps = %+v, want ceiling x12",
				reps, target)
		}
	}
	anchor.LastReps = 6

	// challenge 2 holds, and wins over challenge 0 on another
	// primary muscle
	target = targetFor(t, extract([]pipeline.LoadAnchor{anchor},
		map[string]int{"back": 0, "arms": 2}), "bodyweight-pull")
	if target.Kind != "anchor" || target.Reps != 6 {
		t.Fatalf("bodyweight challenge 2 = %+v, want anchor x6", target)
	}

	// rated bodyweight work prices no target
	anchor.Rating = "easy"
	if targets := extract([]pipeline.LoadAnchor{anchor},
		map[string]int{"back": 0}); len(targets) != 0 {
		t.Fatalf("rated bodyweight targets = %+v, want none", targets)
	}
	anchor.Rating = ""

	// no signal holds the executed repetitions, mirroring the
	// loaded anchor (cycle 066): the reset cases of the
	// lifecycle pilot, anchors 15, 10, and 8 with the signal
	// evaporated, plus the ceiling anchor, all repeat their
	// dose instead of resetting to invention
	for _, reps := range []int{15, 10, 8, 12} {
		anchor.LastReps = reps
		target = targetFor(t, extract(
			[]pipeline.LoadAnchor{anchor}, nil), "bodyweight-pull")
		if target.Kind != "anchor" || target.Reps != reps ||
			target.WeightKg != 0 || target.ClassID != "" {
			t.Fatalf("no-signal bodyweight at %d reps = %+v, want anchor x%d",
				reps, target, reps)
		}
	}
}

// Cycle 064: at the declared ceiling under challenge 0 the
// selection note names the exercise and its executed
// repetitions and asks for a harder same-pattern variant
// anchored to that dose. Below the ceiling, under challenge
// 2, and for a rated anchor the note stays silent.
func TestProgressionCeilingNote(t *testing.T) {
	methodology := &model.Methodology{ID: "strength"}
	if err := methodology.SetWork(model.MethodologyWork{
		Load: strengthLoadRules(),
	}); err != nil {
		t.Fatal(err)
	}
	req := TrainingGenerationRequest{
		FavoriteExercises: []model.Exercise{{
			ID: "bodyweight-pull", Mechanic: "compound",
			PrimaryMuscles: []string{"back"},
			Type:           "bodyweight", Mode: "reps",
		}},
	}
	history := pipeline.HistoryAnalysis{Anchors: []pipeline.LoadAnchor{{
		ExerciseID: "bodyweight-pull", Performed: true, LastReps: 12,
	}}}
	note := progressionCeilingNote(req, history, methodology,
		map[string]int{"back": 0})
	for _, want := range []string{
		"bodyweight-pull executed 12 reps",
		"harder same-pattern variant",
		"anchor the variant dose to the previous 12 reps",
	} {
		if !strings.Contains(note, want) {
			t.Fatalf("ceiling note misses %q: %q", want, note)
		}
	}
	if note := progressionCeilingNote(req, history, methodology,
		map[string]int{"back": 2}); note != "" {
		t.Fatalf("challenge 2 ceiling note = %q, want empty", note)
	}
	history.Anchors[0].LastReps = 10
	if note := progressionCeilingNote(req, history, methodology,
		map[string]int{"back": 0}); note != "" {
		t.Fatalf("below-ceiling note = %q, want empty", note)
	}
	history.Anchors[0].LastReps = 12
	history.Anchors[0].Rating = "easy"
	if note := progressionCeilingNote(req, history, methodology,
		map[string]int{"back": 0}); note != "" {
		t.Fatalf("rated ceiling note = %q, want empty", note)
	}
	if note := progressionCeilingNote(req, history, nil,
		map[string]int{"back": 0}); note != "" {
		t.Fatalf("no-methodology ceiling note = %q, want empty", note)
	}
}
