package prompt

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

func TestNodeExercisesSystemExplicitPins(t *testing.T) {
	out := NodeExercisesSystem(false, 5, 8, true, "pyramid 10-1", "", nil)
	if !strings.Contains(out, "never swap one for a different exercise for recency or variety") {
		t.Fatalf("explicit program missing pin-mandatory rule:\n%s", out)
	}

	out = NodeExercisesSystem(false, 5, 8, false, "", "", nil)
	if strings.Contains(out, "never swap one for a different exercise") {
		t.Fatalf("explicit pin rule leaked into non-explicit prompt:\n%s", out)
	}
}

func TestNodeExercisesSystemTypeRule(t *testing.T) {
	out := NodeExercisesSystem(false, 5, 8, false, "", "free_weights", []string{"plyometric"})
	for _, want := range []string{
		"The requested training type is free_weights",
		"the work pool already contains only free_weights exercises",
		"The requested flags are plyometric",
		"the work pool already contains only exercises carrying them",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("type rule missing %q in:\n%s", want, out)
		}
	}

	out = NodeExercisesSystem(false, 5, 8, false, "", "", nil)
	if strings.Contains(out, "The requested training type is") {
		t.Errorf("empty type leaked a reinforcement line:\n%s", out)
	}
	if strings.Contains(out, "The requested flags are") {
		t.Errorf("empty flags leaked a reinforcement line:\n%s", out)
	}
}

func TestNodeExercisesSystemSkipWarmupCooldown(t *testing.T) {
	out := NodeExercisesSystem(true, 5, 8, false, "", "", nil)
	if !strings.Contains(out, `every exercise must have phase "work"`) {
		t.Fatalf("skip_warmup_cooldown missing work-only rule:\n%s", out)
	}

	out = NodeExercisesSystem(false, 5, 8, false, "", "", nil)
	if strings.Contains(out, `every exercise must have phase "work"`) {
		t.Fatalf("work-only rule leaked into warmup/cooldown prompt:\n%s", out)
	}
}

func TestNodeExercisesUserFacts(t *testing.T) {
	out := NodeExercisesUser(
		"hiit",
		[]string{"back", "core"},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		"[FACTS]\n- [push-pull] Maintain 1:1 push-to-pull ratio or favor pulling.",
		"[CHOSEN METHODOLOGY CONTEXT] hiit: tradeoffs: dense",
		true,
	)
	if !strings.Contains(out, "[FACTS]\n- [push-pull] Maintain 1:1 push-to-pull ratio or favor pulling.") {
		t.Fatalf("facts block missing from exercises user prompt: %q", out)
	}
}

func TestNodeExercisesUserCandidateMetadata(t *testing.T) {
	full := model.Exercise{
		ID: "barbell-bench-press", Muscles: []string{"chest"},
		Equipment: []string{"barbell", "bench"}, Loadable: true, Difficulty: 55,
		Instructions: []string{"lower the bar to the chest", "press up"}, Mode: "reps",
		Type: "free_weights", Flags: []string{"unilateral"},
		Mechanic: "compound", Force: "push", MovementPattern: []string{"Push"},
		PrimaryMuscles: []string{"chest"}, SecondaryMuscles: []string{"arms"},
	}
	partial := model.Exercise{ID: "push-up", Muscles: []string{"chest"}, Difficulty: 30}
	bare := model.Exercise{ID: "burpee", Muscles: []string{"full body"}}
	warmup := model.Exercise{
		ID: "arm-circles", Muscles: []string{"shoulders"}, Difficulty: 10,
		Instructions: []string{"circle the arms slowly"},
	}
	cooldown := model.Exercise{ID: "chest-stretch", Muscles: []string{"chest"}, Difficulty: 5}

	out := NodeExercisesUser(
		"strength",
		[]string{"chest"},
		nil, nil, nil, nil,
		[]model.Exercise{full, partial, bare},
		[]model.Exercise{warmup},
		[]model.Exercise{cooldown},
		nil, nil, "", "",
		false,
	)

	for _, want := range []string{
		"barbell-bench-press (weighted, reps-only, type:free_weights, compound, push, Push, primary chest, secondary arms, unilateral · d55 · barbell, bench)",
		"push-up (d30)",
		"arm-circles (shoulders · d10)",
		"chest-stretch (chest · d5)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("candidate metadata missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "burpee (") {
		t.Errorf("bare candidate gained a parenthetical:\n%s", out)
	}
	// Cycle 026 (R7): the selection parenthetical carries no form
	// guidance segment and no instruction excerpt replaces it, even
	// for candidates whose instructions are populated.
	for _, absent := range []string{
		"cues:", "lower the bar to the chest", "circle the arms slowly",
	} {
		if strings.Contains(out, absent) {
			t.Errorf("selection prompt carries removed segment %q in:\n%s", absent, out)
		}
	}
}

func TestNodeExercisesSystemMetadataRule(t *testing.T) {
	out := NodeExercisesSystem(false, 5, 8, false, "", "", nil)
	if !strings.Contains(out, "a d-prefixed difficulty (d0 easiest, d100 hardest)") {
		t.Fatalf("metadata line missing from exercises system prompt:\n%s", out)
	}
	if strings.Contains(out, "form cues") {
		t.Fatalf("removed cues segment still described in exercises system prompt:\n%s", out)
	}
	if !strings.Contains(out, "already enforced before the pool reaches you") {
		t.Fatalf("metadata role line missing from exercises system prompt:\n%s", out)
	}
}

func TestNodeExercisesSystemFactsRule(t *testing.T) {
	out := NodeExercisesSystem(false, 3, 4, false, "", "", nil)
	if !strings.Contains(out, "push-to-pull balance fact governs the mix") {
		t.Fatalf("facts rule missing from exercises system prompt: %q", out)
	}
}

// Cycle 042: difficulty governs tier fit, not a near-equal
// tie-break, and each pool binds to its phase.
func TestNodeExercisesSystemCoherenceRule(t *testing.T) {
	out := NodeExercisesSystem(false, 5, 8, false, "", "", nil)
	for _, want := range []string{
		"keep the work tier coherent",
		"near-failure inside the methodology rep range",
		"Each pool binds to its phase",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("exercises system prompt misses %q:\\n%s", want, out)
		}
	}
	if strings.Contains(out, "judge fit between near-equal options") {
		t.Fatalf("difficulty tie-breaker demotion still in exercises system prompt:\\n%s", out)
	}
}

// Cycle 064: selection continuity. A barely challenged muscle
// prefers a recent or favorite anchored exercise over a novel
// equivalent; variety governs only the other muscles.
func TestNodeExercisesSystemContinuityRule(t *testing.T) {
	out := NodeExercisesSystem(false, 5, 8, false, "", "", nil)
	for _, want := range []string{
		"Progression compounds on re-exposure",
		"when a muscle was barely challenged, prefer a recent or favorite exercise with an executed anchor over a novel equivalent",
		"prefer non-recent exercises for variety only where no barely challenged muscle is at stake",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("exercises system prompt misses %q:\n%s", want, out)
		}
	}
}
