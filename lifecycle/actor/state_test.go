package actor

import (
	"strings"
	"testing"
)

// Cycle 088: the state-action schema is closed; unknown kinds
// and vocabulary violations name the valid set.
func TestValidateStateActions(t *testing.T) {
	vocab := knowledgeVocabulary(t)
	plan := validPlan()
	plan.Days[0].StateActions = []StateAction{
		{
			Kind: "gym-create", Gym: "Custom gym", Equipment: []string{"dumbbell"},
			ModifierVariants: map[string][]float64{"weighted vest": {5, 10}},
		},
		{Kind: "gym-default", Gym: "Custom gym"},
		{Kind: "sticky-prompt", Text: "include push up"},
		{Kind: "profile-goals", Values: []string{"hypertrophy"}},
	}
	skip := true
	plan.Days[0].SkipWarmup = &skip
	if err := Validate(plan, vocab); err != nil {
		t.Fatalf("valid state actions rejected: %v", err)
	}
	cases := []struct {
		name   string
		action StateAction
	}{
		{"kind", StateAction{Kind: "teleport"}},
		{"gym name", StateAction{Kind: "gym-delete"}},
		{"equipment", StateAction{Kind: "gym-create", Gym: "X"}},
		{"unknown equipment", StateAction{
			Kind: "gym-create", Gym: "X",
			Equipment: []string{"moon rock"},
		}},
		{"exercise", StateAction{Kind: "favorite-exercise-add"}},
		{"unknown exercise", StateAction{
			Kind:     "favorite-exercise-add",
			Exercise: "moon-lift",
		}},
		{"favorite equipment count", StateAction{
			Kind: "favorite-equipment-add", Equipment: []string{"bench", "box"},
		}},
		{"values", StateAction{Kind: "profile-limitations"}},
		{"unknown goal", StateAction{
			Kind:   "profile-goals",
			Values: []string{"moon"},
		}},
		{"text", StateAction{Kind: "sticky-prompt"}},
		{"variants", StateAction{Kind: "gym-modifier-variants", Gym: "X"}},
		{"unknown modifier", StateAction{
			Kind: "gym-modifier-variants", Gym: "X",
			ModifierVariants: map[string][]float64{"moon": {5}},
		}},
		{"variant weights", StateAction{
			Kind: "gym-modifier-variants", Gym: "X",
			ModifierVariants: map[string][]float64{"weighted vest": {}},
		}},
		{"variant weight sign", StateAction{
			Kind: "gym-modifier-variants", Gym: "X",
			ModifierVariants: map[string][]float64{"weighted vest": {-5}},
		}},
	}
	for _, tc := range cases {
		plan := validPlan()
		plan.Days[0].StateActions = []StateAction{tc.action}
		if err := Validate(plan, vocab); err == nil {
			t.Errorf("%s: Validate accepted %+v", tc.name, tc.action)
		}
	}
	// A live gym name validates; an unknown one does not.
	plan = validPlan()
	plan.Days[0].Gym = "Custom gym"
	live := vocab
	live.Gyms = []string{"full-gym", "Custom gym"}
	if err := Validate(plan, live); err != nil {
		t.Errorf("live gym rejected: %v", err)
	}
	plan.Days[0].Gym = "moon"
	if err := Validate(plan, live); err == nil {
		t.Error("unknown live gym accepted")
	}
	// Travel bundles stay valid beside live gyms: the actor
	// prompt allows hotel/bodyweight while travelling, and a
	// plan naming the hotel gym must not die on validation.
	for _, bundle := range []string{"hotel", "bodyweight"} {
		plan.Days[0].Gym = bundle
		if err := Validate(plan, live); err != nil {
			t.Errorf("travel bundle %q rejected: %v", bundle, err)
		}
	}
	prompt := systemPrompt(vocab)
	for _, kind := range StateActionKinds {
		if !strings.Contains(prompt, kind) {
			t.Errorf("system prompt misses state action %q", kind)
		}
	}
	for _, fragment := range []string{"skip_warmup", "state_actions"} {
		if !strings.Contains(prompt, fragment) {
			t.Errorf("system prompt misses %q", fragment)
		}
	}
}
