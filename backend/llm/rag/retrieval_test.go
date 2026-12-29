package rag

import (
	"testing"

	"github.com/streambinder/vigor/model"
)

func TestFilterByProficiencyPerMuscle(t *testing.T) {
	exercises := []model.Exercise{
		{ID: "easy", Muscles: []string{"core"}, Difficulty: 10},
		{ID: "medium", Muscles: []string{"core"}, Difficulty: 30},
		{ID: "hard", Muscles: []string{"core"}, Difficulty: 50},
		{ID: "multi", Muscles: []string{"core", "chest"}, Difficulty: 40},
	}

	t.Run("new user with no baseline carries no ceiling", func(t *testing.T) {
		profs := map[string]float64{}
		filtered := filterByProficiencyPerMuscle(exercises, profs, model.MethodologyWork{}, 45.0)
		// no demonstrated capability on record: no ceiling prices
		// the muscle, so hard(50) passes with the rest
		if len(filtered) != 4 {
			t.Errorf("got %d exercises, want 4", len(filtered))
		}
	})

	t.Run("experienced user with margin 15 no methodology", func(t *testing.T) {
		profs := map[string]float64{"core": 30}
		filtered := filterByProficiencyPerMuscle(exercises, profs, model.MethodologyWork{}, 15.0)
		// core max: 45 → easy(10)✓, medium(30)✓, multi(40)✓, hard(50>45)✗
		if len(filtered) != 3 {
			t.Errorf("got %d exercises, want 3", len(filtered))
		}
	})

	t.Run("only primary muscle is checked", func(t *testing.T) {
		// multi's primary muscle is core; chest proficiency is irrelevant
		profs := map[string]float64{"core": 30, "chest": 0}
		filtered := filterByProficiencyPerMuscle(
			[]model.Exercise{{ID: "multi", Muscles: []string{"core", "chest"}, Difficulty: 40}},
			profs, model.MethodologyWork{}, 15.0)
		// core max: 45 → multi(40)✓ despite chest proficiency 0
		if len(filtered) != 1 {
			t.Errorf("got %d exercises, want 1", len(filtered))
		}
	})

	t.Run("strict margin triggers degradation", func(t *testing.T) {
		// only 1 exercise passes with margin 5, degradation expands margin
		profs := map[string]float64{"core": 5}
		filtered := filterByProficiencyPerMuscle(exercises, profs, model.MethodologyWork{}, 5.0)
		// margin 5: max=10 → only easy(10) passes → 1 < MinPerMuscleExercises(2)
		// margin 35: max=40 → easy(10), medium(30), multi(40) pass → 3 >= 2, done
		if len(filtered) < MinPerMuscleExercises {
			t.Errorf("degradation should ensure >= %d exercises, got %d", MinPerMuscleExercises, len(filtered))
		}
	})

	t.Run("methodology min filters low-difficulty exercises", func(t *testing.T) {
		work := model.MethodologyWork{MinDifficulty: 35}
		profs := map[string]float64{"core": 60}
		filtered := filterByProficiencyPerMuscle(exercises, profs, work, 15.0)
		// min 35, max 75 → medium(30)✗, hard(50)✓, multi(40)✓, easy(10)✗
		if len(filtered) != 2 {
			t.Errorf("got %d exercises, want 2", len(filtered))
		}
		for _, ex := range filtered {
			if ex.Difficulty < 35 {
				t.Errorf("exercise %s with difficulty %d should have been filtered by min 35", ex.ID, ex.Difficulty)
			}
		}
	})

	t.Run("methodology max caps difficulty", func(t *testing.T) {
		work := model.MethodologyWork{MaxDifficulty: 40}
		profs := map[string]float64{"core": 60}
		filtered := filterByProficiencyPerMuscle(exercises, profs, work, 15.0)
		// max 40 (proficiency) and 40 (methodology) → hard(50)✗, rest pass
		if len(filtered) != 3 {
			t.Errorf("got %d exercises, want 3", len(filtered))
		}
	})

	t.Run("graceful degradation drops methodology min", func(t *testing.T) {
		// all exercises below min → first pass yields 0, degradation drops min
		testExercises := []model.Exercise{
			{ID: "a", Muscles: []string{"core"}, Difficulty: 10},
			{ID: "b", Muscles: []string{"core"}, Difficulty: 20},
			{ID: "c", Muscles: []string{"core"}, Difficulty: 30},
		}
		work := model.MethodologyWork{MinDifficulty: 50}
		profs := map[string]float64{"core": 30}
		filtered := filterByProficiencyPerMuscle(testExercises, profs, work, 15.0)
		// with min 50 and max 45: empty → drop min → max 45: a(10)✓, b(20)✓, c(30)✓
		if len(filtered) < MinPerMuscleExercises {
			t.Errorf("graceful degradation should have kicked in, got %d exercises", len(filtered))
		}
	})

	t.Run("muscle without baseline bypasses proficiency cap", func(t *testing.T) {
		// a veteran whose record covers other groups but never
		// trained core as primary: core has no baseline, so the
		// bare margin (15) must not cap it — hard(50) passes
		profs := map[string]float64{"chest": 60, "back": 55}
		filtered := filterByProficiencyPerMuscle(exercises, profs, model.MethodologyWork{}, 15.0)
		if len(filtered) != 4 {
			t.Errorf("baseline-less muscle should bypass proficiency cap, got %d exercises, want 4", len(filtered))
		}
		// the same pool with a core baseline keeps the ceiling:
		// core max 45 rejects hard(50)
		profs["core"] = 30
		filtered = filterByProficiencyPerMuscle(exercises, profs, model.MethodologyWork{}, 15.0)
		if len(filtered) != 3 {
			t.Errorf("baselined muscle keeps its ceiling, got %d exercises, want 3", len(filtered))
		}
	})
}

func TestInterleaveBuckets(t *testing.T) {
	mk := func(muscle string, n int) []model.Exercise {
		out := make([]model.Exercise, n)
		for i := range out {
			out[i] = model.Exercise{ID: muscle + string(rune('a'+i)), Muscles: []string{muscle}}
		}
		return out
	}
	primaryCounts := func(exs []model.Exercise) map[string]int {
		counts := make(map[string]int)
		for _, ex := range exs {
			counts[ex.Muscles[0]]++
		}
		return counts
	}

	t.Run("trailing bucket survives trim", func(t *testing.T) {
		// 7 buckets of 5 like the balanced pool; maxWork 20 must not wipe
		// out the trailing muscles the way a plain head trim did.
		var buckets [][]model.Exercise
		for _, m := range []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"} {
			buckets = append(buckets, mk(m, 5))
		}
		got := interleaveBuckets(buckets, 20)
		if len(got) != 20 {
			t.Fatalf("got %d exercises, want 20", len(got))
		}
		counts := primaryCounts(got)
		for _, m := range []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"} {
			if counts[m] < 2 {
				t.Errorf("muscle %s has %d exercises, want at least 2", m, counts[m])
			}
		}
	})

	t.Run("short buckets are skipped in later rounds", func(t *testing.T) {
		buckets := [][]model.Exercise{mk("chest", 3), mk("back", 1), mk("legs", 2)}
		got := interleaveBuckets(buckets, 10)
		if len(got) != 6 {
			t.Fatalf("got %d exercises, want 6", len(got))
		}
		// round-robin order: chest-a, back-a, legs-a, chest-b, legs-b, chest-c
		wantIDs := []string{"chesta", "backa", "legsa", "chestb", "legsb", "chestc"}
		for i, want := range wantIDs {
			if got[i].ID != want {
				t.Errorf("position %d: got %s, want %s", i, got[i].ID, want)
			}
		}
	})

	t.Run("no trim when under maxWork", func(t *testing.T) {
		buckets := [][]model.Exercise{mk("chest", 2), mk("legs", 2)}
		got := interleaveBuckets(buckets, 10)
		if len(got) != 4 {
			t.Fatalf("got %d exercises, want 4", len(got))
		}
	})
}

func TestPinProgramMovements(t *testing.T) {
	catalog := []model.Exercise{
		{ID: "pull-up", Name: "Pull Up"},
		{ID: "bodyweight-squat", Name: "Bodyweight Squat"},
		{ID: "diamond-push-up", Name: "Diamond Push-Up"},
	}

	t.Run("exact ID and display name matches", func(t *testing.T) {
		pins := pinProgramMovements([]string{"pull-up", "Bodyweight Squat"}, catalog)
		if len(pins) != 2 || pins[0].ID != "pull-up" || pins[1].ID != "bodyweight-squat" {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})

	t.Run("fuzzy and empty matches are handled", func(t *testing.T) {
		pins := pinProgramMovements([]string{"diamond pushup", "jetpack fly"}, catalog)
		if len(pins) != 1 || pins[0].ID != "diamond-push-up" {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})

	t.Run("same exercise pinned once", func(t *testing.T) {
		pins := pinProgramMovements([]string{"pull-up", "Pull Up"}, catalog)
		if len(pins) != 1 {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})

	t.Run("plainest token match wins over assisted variants", func(t *testing.T) {
		catalog := []model.Exercise{
			{ID: "assisted-chest-dip-kneeling", Name: "Assisted Chest Dip (Kneeling)", Equipment: []string{"assisted dip machine"}},
			{ID: "chest-dip", Name: "Chest Dip", Equipment: []string{"dip station"}},
			{ID: "triceps-dip", Name: "Triceps Dip", Equipment: []string{"dip station"}},
		}
		pins := pinProgramMovements([]string{"dip"}, catalog)
		if len(pins) != 1 || pins[0].ID != "chest-dip" {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})

	t.Run("plainest match prefers no equipment on ties", func(t *testing.T) {
		catalog := []model.Exercise{
			{ID: "assisted-sit-up", Name: "Assisted Sit-Up", Equipment: []string{"partner"}},
			{ID: "34-sit-up", Name: "3/4 Sit-Up"},
			{ID: "sit-up-with-arms-on-chest", Name: "Sit-Up With Arms On Chest"},
		}
		pins := pinProgramMovements([]string{"sit-up"}, catalog)
		if len(pins) != 1 || pins[0].ID != "34-sit-up" {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})

	t.Run("muscle qualifier beats equipment-free variation", func(t *testing.T) {
		catalog := []model.Exercise{
			{ID: "reverse-dip", Name: "Reverse Dip", Muscles: []string{"arms", "chest", "shoulders"}},
			{ID: "chest-dip", Name: "Chest Dip", Muscles: []string{"arms", "chest", "shoulders"}, Equipment: []string{"dip station"}},
			{ID: "triceps-dip", Name: "Triceps Dip", Muscles: []string{"arms", "chest", "shoulders"}, Equipment: []string{"dip station"}},
		}
		pins := pinProgramMovements([]string{"dip"}, catalog)
		if len(pins) != 1 || pins[0].ID != "chest-dip" {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})

	t.Run("italian movement names pin their english exercises", func(t *testing.T) {
		catalog := []model.Exercise{
			{ID: "pull-up", Name: "Pull Up", Aliases: []string{"trazioni", "trazioni alla sbarra"}},
			{ID: "trx-inverted-row", Name: "TRX Inverted Row"},
			{ID: "push-up", Name: "Push Up"},
			{ID: "air-squat", Name: "Air Squat"},
		}
		pins := pinProgramMovements([]string{"trazioni", "push-up", "air squat"}, catalog)
		if len(pins) != 3 || pins[0].ID != "pull-up" || pins[1].ID != "push-up" || pins[2].ID != "air-squat" {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})

	t.Run("multilingual aliases pin across languages", func(t *testing.T) {
		catalog := []model.Exercise{
			{ID: "pull-up", Name: "Pull Up", Aliases: []string{"dominadas"}},
			{ID: "push-up", Name: "Push Up", Aliases: []string{"pompes"}},
			{ID: "bodyweight-squat", Name: "Bodyweight Squat", Aliases: []string{"Kniebeugen"}},
			{ID: "chest-dip", Name: "Chest Dip", Equipment: []string{"dip station"}, Aliases: []string{"parallele"}},
		}
		pins := pinProgramMovements([]string{"dominadas", "pompes", "kniebeugen", "parallele"}, catalog)
		want := []string{"pull-up", "push-up", "bodyweight-squat", "chest-dip"}
		if len(pins) != len(want) {
			t.Fatalf("unexpected pins: %+v", pins)
		}
		for i, id := range want {
			if pins[i].ID != id {
				t.Fatalf("unexpected pins: %+v", pins)
			}
		}
	})

	t.Run("alias inside a longer movement name still pins", func(t *testing.T) {
		catalog := []model.Exercise{
			{ID: "pull-up", Name: "Pull Up", Aliases: []string{"trazioni alla sbarra"}},
			{ID: "trx-inverted-row", Name: "TRX Inverted Row"},
		}
		pins := pinProgramMovements([]string{"trazioni alla sbarra con presa larga"}, catalog)
		if len(pins) != 1 || pins[0].ID != "pull-up" {
			t.Fatalf("unexpected pins: %+v", pins)
		}
	})
}
