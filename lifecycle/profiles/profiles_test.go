package profiles

import (
	"os"
	"path/filepath"
	"testing"
)

func catalog(t *testing.T) Catalog {
	t.Helper()
	cat, err := LoadCatalog(filepath.Join("..", "..", "knowledge", "features"))
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	return cat
}

func TestAllSixteenInDraftOrder(t *testing.T) {
	want := []string{
		"experienced-hypertrophy-posture", "young-novice", "woman-returning",
		"obese-beginner", "older-maintenance", "advanced-strength-plateau",
		"endurance-runner", "shift-worker-nurse", "new-parent-short-session",
		"desk-worker-back-pain", "plan-user", "no-health-calisthenics",
		"postpartum-returning", "manual-worker", "musician-neck-shoulder",
		"menopause-bone-strength",
	}
	all := All()
	if len(all) != len(want) {
		t.Fatalf("All() = %d profiles, want %d", len(all), len(want))
	}
	for i, id := range want {
		if all[i].ID != id {
			t.Errorf("All()[%d].ID = %q, want %q", i, all[i].ID, id)
		}
	}
}

func TestAllValidateAgainstCatalog(t *testing.T) {
	cat := catalog(t)
	if len(cat.Goals) != 8 || len(cat.Equipment) != 83 || len(cat.Exercises) < 1000 {
		t.Fatalf("catalog sizes: goals %d equipment %d exercises %d",
			len(cat.Goals), len(cat.Equipment), len(cat.Exercises))
	}
	for _, p := range All() {
		if err := Validate(p, cat); err != nil {
			t.Errorf("Validate(%s): %v", p.ID, err)
		}
	}
}

func TestBundlesKnownEquipment(t *testing.T) {
	cat := catalog(t)
	wantSizes := map[string]int{
		"full-gym": 44, "home-bar": 6, "home-dumbbells-bands": 5,
		"hotel": 6, "bodyweight": 2,
	}
	if len(Bundles) != len(wantSizes) {
		t.Fatalf("Bundles = %d, want %d", len(Bundles), len(wantSizes))
	}
	for name, size := range wantSizes {
		equipment, ok := Bundles[name]
		if !ok {
			t.Errorf("missing bundle %q", name)
			continue
		}
		if len(equipment) != size {
			t.Errorf("bundle %s has %d items, want %d", name, len(equipment), size)
		}
		for _, id := range equipment {
			if !cat.Equipment[id] {
				t.Errorf("bundle %s: unknown equipment %q", name, id)
			}
		}
	}
	if len(Muscles) != 7 || len(LoadClasses) != 5 {
		t.Errorf("Muscles %d LoadClasses %d", len(Muscles), len(LoadClasses))
	}
}

func TestByIDAndDeepCopy(t *testing.T) {
	p, ok := ByID("experienced-hypertrophy-posture")
	if !ok {
		t.Fatal("ByID miss")
	}
	if p.Name != "Marco" || p.Capacity[1] != 62 ||
		!p.SkipWarmupCooldown || p.Gyms[0].Prompt == "" {
		t.Errorf("unexpected profile: %+v", p)
	}
	p.Goals[0] = "mutated"
	p.Gyms[0].Bundle = "mutated"
	again, _ := ByID("experienced-hypertrophy-posture")
	if again.Goals[0] == "mutated" ||
		again.Gyms[0].Bundle == "mutated" {
		t.Error("ByID does not return a deep copy")
	}
	if _, ok := ByID("nope"); ok {
		t.Error("ByID found unknown ID")
	}
}

func TestSpotValues(t *testing.T) {
	jonas, _ := ByID("advanced-strength-plateau")
	if jonas.LoadAnchors != [5]float64{12, 20, 36, 110, 95} ||
		jonas.Bodyweight != [4]float64{45, 16, 80, 120} {
		t.Errorf("jonas anchors/bodyweight: %v %v", jonas.LoadAnchors, jonas.Bodyweight)
	}
	noah, _ := ByID("no-health-calisthenics")
	if noah.HealthMode != "disconnected" || noah.MissingProb != 1 ||
		noah.SleepMean != 7.1 || noah.StepsMean != 10500 {
		t.Errorf("noah health: %+v", noah)
	}
	giulia, _ := ByID("plan-user")
	if !giulia.HasPlan || !giulia.PartnerAvailable {
		t.Error("plan-user must have plan and partner")
	}
	paolo, _ := ByID("obese-beginner")
	margaret, _ := ByID("older-maintenance")
	if paolo.JointSensitivity != 1.4 || margaret.JointSensitivity != 1.3 {
		t.Errorf("joint sensitivity: %v %v", paolo.JointSensitivity, margaret.JointSensitivity)
	}
	for _, p := range All() {
		if p.ID != "obese-beginner" && p.ID != "older-maintenance" &&
			p.JointSensitivity != 1.0 {
			t.Errorf("%s joint sensitivity %v, want default 1.0", p.ID, p.JointSensitivity)
		}
	}
	henrik, _ := ByID("desk-worker-back-pain")
	if henrik.HRVMean != 0 || henrik.HealthMode != "sleep-only" {
		t.Errorf("henrik HRV/mode: %v %q", henrik.HRVMean, henrik.HealthMode)
	}
	carlos, _ := ByID("manual-worker")
	if carlos.HealthMode != "phone-only" || carlos.IntendedPerWeek != 2.5 {
		t.Errorf("carlos mode/intended: %q %v", carlos.HealthMode, carlos.IntendedPerWeek)
	}
}

func TestValidateRejects(t *testing.T) {
	cat := catalog(t)
	base, _ := ByID("young-novice")
	cases := []struct {
		name   string
		mutate func(*Profile)
	}{
		{"empty ID", func(p *Profile) { p.ID = "" }},
		{"age", func(p *Profile) { p.Age = 3 }},
		{"height", func(p *Profile) { p.HeightCM = 0 }},
		{"unknown goal", func(p *Profile) { p.Goals = []string{"nope"} }},
		{"unknown exercise", func(p *Profile) { p.FavoriteExercises = []string{"nope"} }},
		{"unknown equipment", func(p *Profile) { p.FavoriteEquipment = []string{"nope"} }},
		{"unknown type", func(p *Profile) { p.TypeAffinity = []string{"nope"} }},
		{"unknown methodology", func(p *Profile) { p.MethodologyAffinity = []string{"nope"} }},
		{"unknown flag", func(p *Profile) { p.FlagAffinity = []string{"nope"} }},
		{"no gyms", func(p *Profile) { p.Gyms = nil }},
		{"unknown bundle", func(p *Profile) { p.Gyms = []Gym{{Bundle: "nope"}} }},
		{"default gym", func(p *Profile) { p.DefaultGym = 5 }},
		{"duration inverted", func(p *Profile) { p.DurationMin, p.DurationMax = 60, 30 }},
		{"duration zero", func(p *Profile) { p.DurationMin = 0 }},
		{"intended", func(p *Profile) { p.IntendedPerWeek = 8 }},
		{"health mode", func(p *Profile) { p.HealthMode = "nope" }},
		{"capacity", func(p *Profile) { p.Capacity[0] = 101 }},
		{"anchor", func(p *Profile) { p.LoadAnchors[0] = -1 }},
		{"bodyweight", func(p *Profile) { p.Bodyweight[0] = -1 }},
		{"trait", func(p *Profile) { p.Adherence = 1.5 }},
		{"missing prob", func(p *Profile) { p.MissingProb = -0.1 }},
		{"event", func(p *Profile) { p.EventIllness = -1 }},
		{"half life", func(p *Profile) { p.FatigueHalfLifeH = 0 }},
		{"sync delay", func(p *Profile) { p.SyncDelayMin, p.SyncDelayMax = 3, 1 }},
		{"injury", func(p *Profile) { p.Injuries = []Injury{{YearsAgo: 1}} }},
	}
	for _, tc := range cases {
		p := clone(base)
		tc.mutate(&p)
		if err := Validate(p, cat); err == nil {
			t.Errorf("%s: Validate accepted", tc.name)
		}
	}
	// Bundle equipment check fires with a catalog missing the equipment.
	thin := cat
	thin.Equipment = map[string]bool{"dumbbell": true, "barbell": true}
	if err := Validate(base, thin); err == nil {
		t.Error("Validate accepted bundle equipment missing from catalog")
	}
	// Empty catalog skips known-ID checks but keeps range checks.
	if err := Validate(base, Catalog{}); err != nil {
		t.Errorf("Validate with empty catalog: %v", err)
	}
}

func TestLoadCatalogErrors(t *testing.T) {
	if _, err := LoadCatalog(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("LoadCatalog accepted missing dir")
	}
	dir := t.TempDir()
	names := []string{"goals", "equipment", "types", "methodologies", "flags", "patterns"}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range names {
		write(name, `[{"id":"x"}]`)
	}
	write("modifiers", `[{"id":"vest","is_weighted":true},{"id":"weight","is_weighted":true},{"id":"bars"}]`)
	// Missing exercises dir.
	if _, err := LoadCatalog(dir); err == nil {
		t.Error("LoadCatalog accepted missing exercises dir")
	}
	if err := os.MkdirAll(filepath.Join(dir, "exercises", "push-up"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "exercises", "README.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := LoadCatalog(dir)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	if !cat.Exercises["push-up"] || cat.Exercises["README.md"] || !cat.Goals["x"] ||
		!cat.Modifiers["vest"] || !cat.Modifiers["bars"] || cat.Modifiers["weight"] ||
		!cat.WeightedModifiers["vest"] || cat.WeightedModifiers["bars"] {
		t.Errorf("catalog: %+v", cat)
	}
	// Malformed JSON and entry without id, each file position.
	for _, name := range names {
		write(name, `{not json`)
		if _, err := LoadCatalog(dir); err == nil {
			t.Errorf("LoadCatalog accepted malformed %s.json", name)
		}
		write(name, `[{"name":"x"}]`)
		if _, err := LoadCatalog(dir); err == nil {
			t.Errorf("LoadCatalog accepted id-less %s.json", name)
		}
		write(name, `[{"id":"x"}]`)
	}
	write("modifiers", `{not json`)
	if _, err := LoadCatalog(dir); err == nil {
		t.Error("LoadCatalog accepted malformed modifiers.json")
	}
	write("modifiers", `[{"name":"x"}]`)
	if _, err := LoadCatalog(dir); err == nil {
		t.Error("LoadCatalog accepted id-less modifiers.json")
	}
}
