package engine

import (
	"errors"
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

type stateAdapter struct{ fail bool }

func (a *stateAdapter) Name() string                            { return "state" }
func (a *stateAdapter) Setup(profiles.Profile, time.Time) error { return nil }
func (a *stateAdapter) SyncHealth(health.Day, *time.Location) error {
	return nil
}
func (a *stateAdapter) Readiness(*time.Location) (*int, error) { return nil, nil }
func (a *stateAdapter) Generate(GenerateRequest) (Served, error) {
	return Served{}, nil
}

func (a *stateAdapter) Complete(Served, athlete.Execution, string, bool) error {
	return nil
}

func (a *stateAdapter) ApplyState(actor.StateAction, profiles.Profile) error {
	if a.fail {
		return errors.New("persist failed")
	}
	return nil
}

func (a *stateAdapter) Variant(VariantRequest) (VariantResult, error) {
	return VariantResult{}, nil
}
func (a *stateAdapter) MaxGoals() int      { return 2 }
func (a *stateAdapter) SetClock(time.Time) {}

func testLive(t *testing.T) *liveState {
	t.Helper()
	profile, ok := profiles.ByID("woman-returning")
	if !ok {
		t.Fatal("profile missing")
	}
	vocab := actor.Vocabulary{
		Goals:     []string{"fat loss", "flexibility", "hypertrophy", "posture", "toning"},
		Modifiers: []string{"weighted vest"},
	}
	return newLiveState(profile, 2, vocab, []string{"weighted vest"})
}

// Cycle 088: the actor sees only the goals the backend
// received; the third declared goal never reaches the actor.
func TestLiveStateCapsActorGoals(t *testing.T) {
	live := testLive(t)
	if len(live.profile.Goals) != 2 {
		t.Fatalf("live goals %v, want backend cap 2", live.profile.Goals)
	}
	if got := live.actorProfile().Goals; len(got) != 2 {
		t.Fatalf("actor goals %v, want 2", got)
	}
	goals := live.rotatedGoals()
	if len(goals) != 2 || goals[0] != live.profile.Goals[0] ||
		goals[1] == live.profile.Goals[1] {
		t.Fatalf("rotated goals %v from %v", goals, live.profile.Goals)
	}
}

// Guarantee slots build every 088 exercise from live state,
// and event actions are real state effects, never no-ops.
func TestGuaranteeAndEventActions(t *testing.T) {
	live := testLive(t)
	if actions := live.guaranteeActions(2, 7); actions != nil {
		t.Fatalf("short run guarantee actions %v, want none", actions)
	}
	kinds := map[string]bool{}
	for day := 0; day < 30; day++ {
		for _, action := range live.guaranteeActions(day, 30) {
			kinds[action.Kind] = true
			// Apply live-only: mutate is the disposition half
			// the adapter persistence mirrors.
			if !live.mutate(action, day/7*7) {
				t.Errorf("day %d guarantee %s did not apply", day, action.Kind)
			}
		}
	}
	for _, kind := range []string{
		"gym-create", "gym-default", "gym-equipment", "gym-prompt",
		"sticky-prompt", "favorite-equipment-add",
		"favorite-equipment-remove", "profile-goals",
		"profile-limitations", "profile-conditions", "profile-injury",
		"gym-delete", "custom-location",
	} {
		if !kinds[kind] {
			t.Errorf("guarantee slots miss %s", kind)
		}
	}
	// Favorite exercise add needs a served exercise first.
	live.noteServed([]string{"dead-bug", "goblet-squat"})
	add := live.guaranteeActions(11, 30)
	found := false
	for _, action := range add {
		if action.Kind == "favorite-exercise-add" && action.Exercise == "goblet-squat" {
			found = true
		}
	}
	if !found {
		t.Errorf("favorite exercise guarantee: %v", add)
	}
	for _, event := range []string{"goal-change", "gym-change", "equipment-unavailable"} {
		if actions := live.eventActions(event); len(actions) == 0 {
			t.Errorf("event %s has no state effect", event)
		}
	}
	if actions := live.eventActions("poor-sleep"); actions != nil {
		t.Errorf("poor-sleep state actions %v, want none", actions)
	}
}

// Rejected proposals apply nothing; adapter errors roll back.
func TestLiveApplyRejectionAndRollback(t *testing.T) {
	live := testLive(t)
	adapter := &stateAdapter{}
	applied, err := live.apply(actor.StateAction{
		Kind: "gym-delete", Gym: "moon",
	}, adapter, 0)
	if err != nil || applied {
		t.Fatalf("rejected apply = %v, %v", applied, err)
	}
	adapter.fail = true
	before := len(live.gyms)
	applied, err = live.apply(actor.StateAction{
		Kind: "gym-create", Gym: "Custom gym",
		Equipment: []string{"dumbbell"},
	}, adapter, 0)
	if err == nil || applied {
		t.Fatalf("failing apply = %v, %v", applied, err)
	}
	if len(live.gyms) != before || live.gym("Custom gym") != nil {
		t.Fatal("adapter error did not roll back live state")
	}
}

// Every mutate branch: valid edits apply, invalid proposals
// reject without touching live state.
func TestMutateAllKinds(t *testing.T) {
	live := testLive(t)
	valid := []actor.StateAction{
		{
			Kind: "gym-create", Gym: "Custom gym",
			Equipment:        []string{"dumbbell", "bench"},
			ModifierVariants: map[string][]float64{"weighted vest": {5}},
		},
		{
			Kind: "gym-modifier-variants", Gym: "Custom gym",
			ModifierVariants: map[string][]float64{"weighted vest": {2.5, 5}},
		},
		{
			Kind: "gym-equipment", Gym: "Custom gym",
			Equipment: []string{"dumbbell", "bench", "box"},
		},
		{Kind: "gym-prompt", Gym: "Custom gym", Text: "include dead bug"},
		{Kind: "gym-default", Gym: "Custom gym"},
		{Kind: "sticky-prompt", Text: "new sticky"},
		{Kind: "favorite-exercise-add", Exercise: "goblet-squat"},
		{Kind: "favorite-exercise-remove", Exercise: "goblet-squat"},
		{Kind: "favorite-equipment-add", Equipment: []string{"box"}},
		{Kind: "favorite-equipment-remove", Equipment: []string{"box"}},
		{Kind: "profile-goals", Values: []string{"toning", "fat loss"}},
		{Kind: "profile-limitations", Values: []string{"protect the wrist"}},
		{Kind: "profile-conditions", Values: []string{"recovering"}},
		{Kind: "profile-injury", Text: "wrist strain"},
		{
			Kind: "custom-location", Gym: "Ad hoc location",
			Equipment: []string{"bench"},
		},
		{Kind: "gym-delete", Gym: "Ad hoc location"},
		{Kind: "gym-delete", Gym: "Custom gym"},
	}
	for _, action := range valid {
		if !live.mutate(action, 0) {
			t.Errorf("valid %s rejected", action.Kind)
		}
	}
	if live.defaultGym == "Custom gym" {
		t.Error("default gym not repaired after delete")
	}
	invalid := []actor.StateAction{
		{Kind: "gym-create", Gym: live.defaultGym, Equipment: []string{"bench"}},
		{Kind: "gym-create", Gym: "X"},
		{Kind: "gym-equipment", Gym: "moon", Equipment: []string{"bench"}},
		{Kind: "gym-equipment", Gym: live.defaultGym},
		{Kind: "gym-delete", Gym: "moon"},
		{Kind: "gym-default", Gym: "moon"},
		{Kind: "gym-default", Gym: live.defaultGym},
		{Kind: "gym-prompt", Gym: "moon", Text: "x"},
		{
			Kind: "gym-modifier-variants", Gym: "moon",
			ModifierVariants: map[string][]float64{"weighted vest": {5}},
		},
		{Kind: "gym-modifier-variants", Gym: live.defaultGym},
		{Kind: "sticky-prompt"},
		{Kind: "sticky-prompt", Text: live.profile.DefaultPrompt},
		{Kind: "favorite-exercise-add"},
		{Kind: "favorite-exercise-add", Exercise: live.profile.FavoriteExercises[0]},
		{Kind: "favorite-exercise-remove", Exercise: "moon-lift"},
		{Kind: "favorite-equipment-add", Equipment: []string{"bench", "box"}},
		{
			Kind:      "favorite-equipment-add",
			Equipment: []string{live.profile.FavoriteEquipment[0]},
		},
		{Kind: "favorite-equipment-remove", Equipment: []string{"moon"}},
		{Kind: "profile-goals", Values: []string{"a", "b", "c"}},
		{Kind: "profile-goals", Values: live.profile.Goals},
		{Kind: "profile-limitations", Values: live.profile.Limitations},
		{Kind: "profile-conditions", Values: live.profile.Conditions},
		{Kind: "profile-injury"},
		{Kind: "profile-injury", Text: "wrist strain"},
		{Kind: "teleport"},
	}
	for _, action := range invalid {
		if live.mutate(action, 0) {
			t.Errorf("invalid %s applied: %+v", action.Kind, action)
		}
	}
	// Helpers on edge states.
	empty := testLive(t)
	empty.profile.FavoriteExercises = nil
	if empty.favoriteSentence() == "" {
		t.Error("empty favorite sentence")
	}
	if appendPrompt("x", "x") == "x" || appendPrompt("", "y") != "y" {
		t.Error("appendPrompt edges")
	}
	if got := appendUnique([]string{"a"}, "a"); len(got) != 2 {
		t.Errorf("appendUnique duplicate: %v", got)
	}
	if empty.newFavoriteExercise() == "" {
		// Vocabulary exercises are empty in this fixture and
		// nothing served: no candidate is the honest result.
		empty.vocab.Exercises = []string{"push-up"}
		if empty.newFavoriteExercise() != "push-up" {
			t.Error("vocabulary favorite candidate")
		}
	}
	single := testLive(t)
	single.gyms = single.gyms[:1]
	single.defaultGym = single.gyms[0].name
	if single.mutate(actor.StateAction{
		Kind: "gym-delete", Gym: single.defaultGym,
	}, 0) {
		t.Error("deleted the last gym")
	}
	if actions := single.eventActions("gym-change"); len(actions) != 2 {
		t.Errorf("single-gym gym-change: %v", actions)
	}
	if equipment := single.editedEquipment(); equipment != nil {
		t.Errorf("edited equipment without custom gym: %v", equipment)
	}
}
