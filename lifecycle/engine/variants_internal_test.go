package engine

import (
	"errors"
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/report"
)

type variantStubAdapter struct {
	stateAdapter
	err error
}

func (a *variantStubAdapter) Variant(VariantRequest) (VariantResult, error) {
	if a.err != nil {
		return VariantResult{}, a.err
	}
	return VariantResult{
		Metrics: map[string]float64{
			"recommended_duration_min": 40,
			"recommended_duration_max": 60,
			"flow_duration_min":        15,
			"flow_pose_count":          10,
		},
		Detail: "stub",
	}, nil
}

// Cycle 089: queue preconditions, session goals, catalog
// swap rotation and copy fidelity are deterministic.
func TestVariantHelpers(t *testing.T) {
	live := testLive(t)
	if live.nextQueueItem() != "session-goals" {
		t.Fatalf("first queue item %s", live.nextQueueItem())
	}
	for _, kind := range []string{
		"session-goals", "partner-generation", "refine",
		"alternative-edit", "partner-add",
	} {
		live.variantDone[kind] = true
	}
	live.planArchived = true
	if got := live.nextQueueItem(); got != "copy-training" &&
		got != "weekly-duration" {
		// copy needs a last training, so weekly-duration is
		// the first eligible item while the plan is archived.
		t.Fatalf("archived queue item %s", got)
	}
	if got := live.nextQueueItem(); got != "weekly-duration" {
		t.Fatalf("archived queue item %s, want weekly-duration", got)
	}
	live.lastTrainingID = "t1"
	if got := live.nextQueueItem(); got != "copy-training" {
		t.Fatalf("copy queue item %s", got)
	}
	if live.queueComplete() {
		t.Error("queue complete with pending items")
	}
	goals := live.sessionGoals()
	if len(goals) != 1 || goals[0] == live.profile.Goals[0] {
		t.Errorf("session goals %v from %v", goals, live.profile.Goals)
	}
	live.vocab.Goals = nil
	if goals := live.sessionGoals(); len(goals) != len(live.profile.Goals) {
		t.Errorf("reversed session goals %v", goals)
	}
	served := map[string]bool{}
	for _, id := range live.profile.FavoriteExercises {
		served[id] = true
	}
	live.vocab.Exercises = []string{"alpha", "beta"}
	if got := live.catalogSwapExercise(served, 1); got != "beta" {
		t.Errorf("catalog swap rotation %s", got)
	}
	live.vocab.Exercises = nil
	if got := live.catalogSwapExercise(served, 0); got != "" {
		t.Errorf("catalog swap without vocabulary %s", got)
	}
	if got := copyFidelity(nil, []string{"a"}); got != 0 {
		t.Errorf("copy fidelity empty %v", got)
	}
	if got := copyFidelity(
		[]string{"a", "a", "b"}, []string{"a", "b", "c"}); got < 0.66 || got > 0.67 {
		t.Errorf("copy fidelity %v", got)
	}
	if boolFloat64(true) != 1 || boolFloat64(false) != 0 {
		t.Error("boolFloat64")
	}
}

// Cycle 089: dispose branches: skipped preconditions,
// failure attempts fail loud at the bound, progress read
// sets the recommended duration, flow anomalies record.
func TestDisposeBranches(t *testing.T) {
	profile, _ := profiles.ByID("woman-returning")
	live := newLiveState(profile, 2, actor.Vocabulary{}, nil)
	rec := &report.SessionRecord{Metrics: map[string]float64{}}
	notes := []string{}
	vc := &variantContext{
		cfg:  Config{Adapter: &variantStubAdapter{}, Profile: profile},
		live: live, rec: rec,
		record:   func(int, time.Time, string, string) {},
		dayIndex: 4, date: time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC),
		days: 30, notes: &notes,
	}
	for _, kind := range []string{
		"plan-edit", "plan-archive", "plan-restore", "delete-training",
	} {
		done, err := vc.dispose(actor.VariantAction{Kind: kind})
		if done || err != nil {
			t.Errorf("%s without precondition: done=%v err=%v", kind, done, err)
		}
	}
	done, err := vc.dispose(actor.VariantAction{Kind: "progress-read"})
	if !done || err != nil || live.recommendedDuration != 50 {
		t.Errorf("progress dispose done=%v err=%v duration=%d",
			done, err, live.recommendedDuration)
	}
	done, err = vc.dispose(actor.VariantAction{Kind: "flow", DurationMin: 15})
	if !done || err != nil || rec.Metrics["flow_session"] != 1 {
		t.Errorf("flow dispose done=%v err=%v metrics=%v", done, err, rec.Metrics)
	}
	done, err = vc.dispose(actor.VariantAction{
		Kind: "plan-create", Text: "Lifecycle plan",
	})
	if !done || err != nil || !live.planActive || !live.planCreated {
		t.Errorf("plan-create done=%v err=%v", done, err)
	}
	done, err = vc.dispose(actor.VariantAction{Kind: "plan-create"})
	if done || err != nil {
		t.Errorf("second plan-create done=%v err=%v", done, err)
	}
	for _, kind := range []string{"plan-edit", "plan-archive", "plan-restore"} {
		done, err = vc.dispose(actor.VariantAction{Kind: kind})
		if !done || err != nil {
			t.Errorf("%s done=%v err=%v", kind, done, err)
		}
	}
	live.lastTrainingID = "t1"
	done, err = vc.dispose(actor.VariantAction{Kind: "delete-training"})
	if !done || err != nil || live.lastTrainingID != "" {
		t.Errorf("delete done=%v err=%v", done, err)
	}
	vc.cfg.Adapter = &variantStubAdapter{err: errors.New("boom")}
	for attempt := 1; attempt <= maxVariantAttempts; attempt++ {
		done, err = vc.dispose(actor.VariantAction{Kind: "flow"})
		if done {
			t.Fatal("failing variant applied")
		}
		if attempt < maxVariantAttempts && err != nil {
			t.Fatalf("attempt %d err %v", attempt, err)
		}
		if attempt == maxVariantAttempts && err == nil {
			t.Fatal("variant failure never failed loud")
		}
	}
}
