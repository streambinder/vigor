//go:build integration

package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/util"
	"gorm.io/datatypes"
)

// Integration trajectories for GenTrainingDAG, run against the real LLM.
//
// These tests are deliberately excluded from CI: they sit behind the
// integration build tag, so the plain go test ./... run (and push.yml)
// never sees them. They exist so that any change touching the generation
// pipeline can be validated end-to-end before a PR is published: the DAG
// runs with the production provider configuration and the resulting
// trajectory is checked for the invariants of each scenario, not just for
// the absence of errors.
//
// Run them with a reasoning provider configured, for example:
//
//	OPENROUTER_API_KEY=... OPENROUTER_MODELS=... \
//	  go test -tags=integration -run TestGenTrainingDAGTrajectories \
//	  -timeout 30m -v ./llm/
//
// A local OpenAI-compatible pool works too (OPENAI_ENDPOINT
// with OPENAI_MODEL). Without any
// reasoning provider the test skips instead of failing. Each scenario
// costs real tokens and takes minutes: run the suite deliberately, not
// on every save.

// linkedArticleURL is a fake placeholder URL: the free-text scenario
// carries a link in the prompt, but the retrieval of the page is mocked
// with linkedArticleText below, so the test never touches the network
// and the fake host guarantees it cannot resolve to the real article.
const linkedArticleURL = "https://example.com/fitness/bodyweight-ladder"

// linkedArticleText mocks the output of util.FetchResource on the
// linked page, distilled from a real bodyweight ladder article and
// reduced to the training specification only: the ladder's five
// movements, the rep progression to the peak and back down, the
// execution standards and the recovery rule. Everything else in the
// article is dropped.
const linkedArticleText = `Allenamento a corpo libero: metodo Ladder (piramidale).
Cinque movimenti a corpo libero, solo sbarra per le trazioni: trazioni alla sbarra,
dip, push-up, addominali (sit-up) e squat a corpo libero.
Round 1: 1 trazione, 2 dip, 3 push-up, 4 sit-up, 5 squat.
Le ripetizioni salgono a ogni round fino al picco del Round 10:
10 trazioni, 20 dip, 30 push-up, 40 sit-up, 50 squat. Poi la scala
ridiscende round dopo round fino a tornare al Round 1.
Esecuzione: trazioni da braccia distese con mento oltre la sbarra;
dip da braccia distese rompendo il parallelo; push-up da braccia distese
con petto che sfiora il pavimento; squat almeno al parallelo.
Recuperi liberi a sensazione, oppure fissi tra i round per aumentare
la densità.`

// noisyArticleText mocks a real linked article that carries two full
// programs plus scaling and personalization asides around them: a
// 20-minute AMRAP circuit of three movements and a five-movement
// ladder that climbs to a peak and comes back down. The page is named
// after a film character whose name collides with catalog exercises,
// and the asides name variations and gear the programs never use. The
// text is shaped the way the article extractor returns it: a title
// line, one heading per program, and full-sentence lines. The
// derivation must segment the two programs, choose one, and pin only
// that program's movements, never the noise and never a blend.
const noisyArticleText = `L'allenamento a corpo libero di Spider-Man (Tom Holland).
Due schemi diversi per allenarsi senza attrezzi: un circuito a tempo e una scala di ripetizioni, entrambi costruiti sui movimenti base del calisthenics.
L'allenamento a corpo libero di Spider-Man: il Cindy
Timer di 20 minuti, più round possibili di 5 trazioni, 10 piegamenti e 15 squat a corpo libero; in inglese 5 pull up, 10 push up e 15 air squat, restando sempre vicino alla sbarra per non perdere tempo negli spostamenti. Record citato: 27 round. Varianti facilitate: trazioni orizzontali al TRX, piegamenti sulle ginocchia, squat box con una panca dietro.
L'allenamento a corpo libero di Spider-Man: il Ladder
1 trazione alla sbarra, 2 dip, 3 push-up, 4 addominali e 5 squat; si sale round dopo round fino a 10 trazioni, 20 dip, 30 push-up, 40 addominali e 50 squat, poi si ridiscende fino a 1. Tempo stimato: circa un'ora. Esecuzione: 1 trazione alla sbarra con mento oltre la sbarra, 2 dip rompendo il parallelo, 3 piegamenti con petto a terra, 4 sit-up da sdraiato a pancia in su, 5 squat almeno al parallelo. Scalare il Ladder: dip facilitati su panca o box, crunch a terra, box squat con supporto dietro.
Personalizzare il percorso
Elastici per facilitare le trazioni, esercizi monoarto come one arm push up e one arm pull up, manubri tra le gambe come zavorra per trazioni e dip, lavoro agli anelli e tanta costanza settimanale.`

func requireReasoningProvider(t *testing.T) {
	t.Helper()
	if len(reasoningProviders) == 0 {
		t.Skip("no reasoning LLM provider configured: set OPENROUTER_API_KEY and " +
			"OPENROUTER_MODELS (or OPENAI_ENDPOINT) to run integration trajectories")
	}
}

func integrationMethodology(t *testing.T, id, description string, density model.ExerciseDensity) model.Methodology {
	t.Helper()
	m := model.Methodology{ID: id, Name: id, Description: description}
	if err := m.SetWork(model.MethodologyWork{}); err != nil {
		t.Fatalf("methodology %s work: %v", id, err)
	}
	if err := m.SetExercisesPerHour(density); err != nil {
		t.Fatalf("methodology %s density: %v", id, err)
	}
	return m
}

func integrationProfile(t *testing.T, limitations, injuries []string) model.Profile {
	t.Helper()
	type injury struct {
		Description string `json:"description"`
		Year        int    `json:"year"`
	}
	data := struct {
		Goals       []string `json:"goals"`
		Injuries    []injury `json:"injuries"`
		Limitations []string `json:"limitations"`
		Conditions  []string `json:"conditions"`
	}{Goals: []string{"hypertrophy"}, Limitations: limitations, Conditions: []string{}}
	for _, description := range injuries {
		data.Injuries = append(data.Injuries, injury{Description: description, Year: 2024})
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("profile data: %v", err)
	}
	return model.Profile{FirstName: "Integration", LastName: "Athlete", Language: "english", Data: raw}
}

// integrationPool is a small catalog with the real exercise IDs of the
// knowledge base, spanning the muscles, equipment and modes the DAG
// scenarios need to discriminate between.
func integrationPool() (work, warmup, cooldown []model.Exercise) {
	work = []model.Exercise{
		{ID: "pull-up", Name: "Pull-Up", Muscles: []string{"back", "arms"}, Equipment: []string{"pull-up bar"}, Mode: "reps", Difficulty: 50, Aliases: []string{"trazioni", "trazioni alla sbarra", "dominadas"}},
		{ID: "inverted-row", Name: "Inverted Row", Muscles: []string{"back", "arms"}, Equipment: []string{"pull-up bar"}, Mode: "reps", Difficulty: 40},
		{ID: "push-up", Name: "Push-Up", Muscles: []string{"chest", "arms"}, Mode: "reps", Difficulty: 45, Aliases: []string{"piegamenti", "flessioni", "flexiones"}},
		{ID: "chest-dip", Name: "Chest Dip", Muscles: []string{"arms", "chest", "shoulders"}, Equipment: []string{"dip station"}, Mode: "reps", Difficulty: 45, Aliases: []string{"dip", "parallele", "fondos", "petto dip"}},
		{ID: "bench-dip-on-floor", Name: "Bench Dip On Floor", Muscles: []string{"arms", "chest", "shoulders"}, Equipment: []string{"bench"}, Mode: "reps", Difficulty: 45},
		{ID: "34-sit-up", Name: "3/4 Sit-Up", Muscles: []string{"core", "back"}, Mode: "reps", Difficulty: 45, Aliases: []string{"addominali", "abdominales"}},
		{ID: "bicycle-crunch", Name: "Bicycle Crunch", Muscles: []string{"core"}, Mode: "reps", Difficulty: 40},
		{ID: "air-squat", Name: "Air Squat", Muscles: []string{"legs", "glutes"}, Mode: "reps", Difficulty: 25, Aliases: []string{"squat a corpo libero", "sentadillas"}},
		{ID: "burpee", Name: "Burpee", Muscles: []string{"legs", "chest"}, Mode: "reps", Difficulty: 50},
		{ID: "front-plank-with-twist", Name: "Front Plank With Twist", Muscles: []string{"core", "shoulders"}, Mode: "duration", Difficulty: 45},
		{ID: "barbell-standing-overhead-press", Name: "Barbell Standing Overhead Press", Muscles: []string{"shoulders"}, Equipment: []string{"barbell"}, Mode: "reps", Difficulty: 60},
		{ID: "barbell-bent-over-row", Name: "Barbell Bent Over Row", Muscles: []string{"back", "arms"}, Equipment: []string{"barbell"}, Mode: "reps", Difficulty: 45},
		{ID: "barbell-deadlift", Name: "Barbell Deadlift", Muscles: []string{"back", "glutes", "legs"}, Equipment: []string{"barbell"}, Mode: "reps", Difficulty: 45},
		{ID: "dumbbell-bench-press", Name: "Dumbbell Bench Press", Muscles: []string{"shoulders", "chest"}, Equipment: []string{"bench", "dumbbell"}, Mode: "reps", Difficulty: 45},
		{ID: "dumbbell-lunge", Name: "Dumbbell Lunge", Muscles: []string{"legs", "glutes"}, Equipment: []string{"dumbbell"}, Mode: "reps", Difficulty: 45},
	}
	warmup = []model.Exercise{
		{ID: "arm-circles", Name: "Arm Circles", Muscles: []string{"shoulders"}, Mode: "duration", Difficulty: 10, IsMobility: true},
		{ID: "active-hang", Name: "Active Hang", Muscles: []string{"shoulders", "back"}, Equipment: []string{"pull-up bar"}, Mode: "duration", Difficulty: 20, IsMobility: true},
	}
	cooldown = []model.Exercise{
		{ID: "90-90-hip-stretch", Name: "90/90 Hip Stretch", Muscles: []string{"glutes", "legs"}, Mode: "duration", Difficulty: 10, IsMobility: true},
		{ID: "all-fours-squad-stretch", Name: "All Fours Squad Stretch", Muscles: []string{"glutes", "legs"}, Mode: "duration", Difficulty: 10, IsMobility: true},
	}
	return work, warmup, cooldown
}

func poolByID(pools ...[]model.Exercise) map[string]model.Exercise {
	byID := make(map[string]model.Exercise)
	for _, pool := range pools {
		for _, ex := range pool {
			byID[ex.ID] = ex
		}
	}
	return byID
}

// integrationTypePool is the integration work pool with the production
// Type and Flags attached to every exercise, plus the movements the
// Type trajectories need that the base pool lacks: machines and cables,
// bands, partner-assisted (special) and plyometric exercises. The base
// pool is untouched so the pre-Type trajectories keep their exact
// candidate set.
func integrationTypePool(t *testing.T) []model.Exercise {
	t.Helper()
	work, _, _ := integrationPool()
	types := map[string]string{
		"pull-up":                         "bodyweight",
		"inverted-row":                    "bodyweight",
		"push-up":                         "bodyweight",
		"chest-dip":                       "bodyweight",
		"bench-dip-on-floor":              "bodyweight",
		"34-sit-up":                       "bodyweight",
		"bicycle-crunch":                  "bodyweight",
		"air-squat":                       "bodyweight",
		"burpee":                          "bodyweight",
		"front-plank-with-twist":          "bodyweight",
		"barbell-standing-overhead-press": "free_weights",
		"barbell-bent-over-row":           "free_weights",
		"barbell-deadlift":                "free_weights",
		"dumbbell-bench-press":            "free_weights",
		"dumbbell-lunge":                  "free_weights",
	}
	// Movement patterns (cycle 020): the grid scorer reports real
	// pattern coverage on selections, so the synthetic pool carries
	// the field the real catalog carries after the mapping. The
	// labels follow the same vocabulary (MoveKit's 14); single-joint
	// work reads Isolation, core work reads Core.
	patterns := map[string][]string{
		"pull-up":                         {"Pull"},
		"inverted-row":                    {"Pull"},
		"push-up":                         {"Push"},
		"chest-dip":                       {"Push"},
		"bench-dip-on-floor":              {"Push"},
		"34-sit-up":                       {"Core"},
		"bicycle-crunch":                  {"Core"},
		"air-squat":                       {"Squat"},
		"burpee":                          {"Plyometric"},
		"front-plank-with-twist":          {"Rotation"},
		"barbell-standing-overhead-press": {"Push"},
		"barbell-bent-over-row":           {"Pull"},
		"barbell-deadlift":                {"Hinge"},
		"dumbbell-bench-press":            {"Push"},
		"dumbbell-lunge":                  {"Lunge"},
	}
	flags := map[string][]string{
		"dumbbell-lunge": {"unilateral"},
	}
	for i := range work {
		typ, ok := types[work[i].ID]
		if !ok || typ == "" {
			t.Fatalf("integration type pool: no production type for %q", work[i].ID)
		}
		work[i].Type = typ
		work[i].Flags = flags[work[i].ID]
		pattern, ok := patterns[work[i].ID]
		if !ok {
			t.Fatalf("integration type pool: no movement pattern for %q", work[i].ID)
		}
		work[i].MovementPattern = pattern
	}
	pool := append(work,
		// machines and cables
		model.Exercise{ID: "alternate-lateral-pulldown", Name: "Alternate Lateral Pulldown", Muscles: []string{"back", "arms"}, Equipment: []string{"cable"}, Mode: "reps", Difficulty: 45, Type: "machines_cables", MovementPattern: []string{"Pull"}},
		model.Exercise{ID: "assisted-dip-machine", Name: "Assisted Dip Machine", Muscles: []string{"chest", "arms"}, Equipment: []string{"leverage machine"}, Mode: "reps", Difficulty: 35, Type: "machines_cables", MovementPattern: []string{"Push"}},
		model.Exercise{ID: "ab-crunch-machine", Name: "Ab Crunch Machine", Muscles: []string{"core"}, Equipment: []string{"leverage machine"}, Mode: "reps", Difficulty: 30, Type: "machines_cables", MovementPattern: []string{"Core"}},
		model.Exercise{ID: "adductor-machine", Name: "Adductor Machine", Muscles: []string{"legs"}, Equipment: []string{"leverage machine"}, Mode: "either", Difficulty: 25, Type: "machines_cables", MovementPattern: []string{"Hip Abduction"}},
		model.Exercise{ID: "assisted-pull-up-machine", Name: "Assisted Pull Up Machine", Muscles: []string{"back"}, Equipment: []string{"leverage machine"}, Mode: "reps", Difficulty: 35, Type: "machines_cables", MovementPattern: []string{"Pull"}},
		// bands
		model.Exercise{ID: "band-bench-press", Name: "Band Bench Press", Muscles: []string{"shoulders", "chest"}, Equipment: []string{"band"}, Mode: "reps", Difficulty: 45, Type: "bands", MovementPattern: []string{"Push"}},
		model.Exercise{ID: "band-bent-over-row", Name: "Band Bent Over Row", Muscles: []string{"back"}, Equipment: []string{"band"}, Mode: "reps", Difficulty: 35, Type: "bands", MovementPattern: []string{"Pull"}},
		model.Exercise{ID: "band-chest-fly", Name: "Band Chest Fly", Muscles: []string{"chest"}, Equipment: []string{"band"}, Mode: "reps", Difficulty: 35, Type: "bands", MovementPattern: []string{"Isolation"}},
		model.Exercise{ID: "band-bent-over-hip-extension", Name: "Band Bent-Over Hip Extension", Muscles: []string{"glutes", "legs"}, Equipment: []string{"band"}, Mode: "reps", Difficulty: 45, Type: "bands", MovementPattern: []string{"Hinge"}},
		model.Exercise{ID: "band-alternating-biceps-curl", Name: "Band Alternating Biceps Curl", Muscles: []string{"arms"}, Equipment: []string{"band"}, Mode: "reps", Difficulty: 35, Type: "bands", MovementPattern: []string{"Isolation"}},
		// partner-assisted (special)
		model.Exercise{ID: "assisted-sit-up", Name: "Assisted Sit-Up", Muscles: []string{"core"}, Equipment: []string{"partner"}, Mode: "reps", Difficulty: 25, Type: "special", MovementPattern: []string{"Core"}},
		model.Exercise{ID: "assisted-standing-triceps-extension-with-towel", Name: "Assisted Standing Triceps Extension (With Towel)", Muscles: []string{"arms"}, Equipment: []string{"partner"}, Mode: "reps", Difficulty: 25, Type: "special", MovementPattern: []string{"Isolation"}},
		model.Exercise{ID: "behind-head-chest-stretch", Name: "Behind Head Chest Stretch", Muscles: []string{"shoulders", "chest"}, Equipment: []string{"partner"}, Mode: "duration", Difficulty: 30, Type: "special", MovementPattern: []string{"Stretch"}},
		model.Exercise{ID: "assisted-lying-calf-stretch", Name: "Assisted Lying Calf Stretch", Muscles: []string{"legs"}, Equipment: []string{"partner"}, Mode: "duration", Difficulty: 5, Type: "special", MovementPattern: []string{"Stretch"}},
		model.Exercise{ID: "assisted-prone-hamstring", Name: "Assisted Prone Hamstring", Muscles: []string{"glutes", "legs"}, Equipment: []string{"partner"}, Mode: "either", Difficulty: 40, Type: "special", MovementPattern: []string{"Stretch"}},
		model.Exercise{ID: "assisted-lying-glutes-stretch", Name: "Assisted Lying Glutes Stretch", Muscles: []string{"glutes", "legs"}, Equipment: []string{"partner"}, Mode: "duration", Difficulty: 5, Type: "special", MovementPattern: []string{"Stretch"}},
		// plyometric (bodyweight)
		model.Exercise{ID: "180-jump", Name: "180 Jump", Muscles: []string{"legs"}, Mode: "reps", Difficulty: 50, Type: "bodyweight", Flags: []string{"plyometric"}, MovementPattern: []string{"Plyometric"}},
		model.Exercise{ID: "360-jump", Name: "360 Jump", Muscles: []string{"legs", "core"}, Mode: "reps", Difficulty: 55, Type: "bodyweight", Flags: []string{"plyometric"}, MovementPattern: []string{"Plyometric"}},
		model.Exercise{ID: "broad-jump", Name: "Broad Jump", Muscles: []string{"legs", "glutes"}, Mode: "reps", Difficulty: 55, Type: "bodyweight", Flags: []string{"plyometric"}, MovementPattern: []string{"Plyometric"}},
		model.Exercise{ID: "bodyweight-drop-jump-squat", Name: "Bodyweight Drop Jump Squat", Muscles: []string{"legs", "glutes"}, Mode: "reps", Difficulty: 45, Type: "bodyweight", Flags: []string{"plyometric"}, MovementPattern: []string{"Plyometric"}},
		model.Exercise{ID: "a-skip", Name: "A-Skip", Muscles: []string{"legs", "core"}, Mode: "either", Difficulty: 45, Type: "bodyweight", Flags: []string{"plyometric"}, MovementPattern: []string{"Plyometric"}},
		// cycle 021 fixture enrichment (R7): one primary exercise per
		// muscle group per Type, so the M1 guarantee is measurable on
		// the grid instead of failing on a thin synthetic pool. The
		// special Type keeps its real-catalog gap (no back or chest
		// primary exists there): the reservation records it.
		model.Exercise{ID: "pike-push-up", Name: "Pike Push Up", Muscles: []string{"shoulders"}, Mode: "reps", Difficulty: 50, Type: "bodyweight", MovementPattern: []string{"Push"}},
		model.Exercise{ID: "donkey-kick", Name: "Donkey Kick", Muscles: []string{"glutes"}, Mode: "reps", Difficulty: 20, Type: "bodyweight", MovementPattern: []string{"Isolation"}},
		model.Exercise{ID: "barbell-hip-thrust", Name: "Barbell Hip Thrust", Muscles: []string{"glutes"}, Equipment: []string{"barbell", "bench"}, Mode: "reps", Difficulty: 55, Type: "free_weights", MovementPattern: []string{"Hinge", "Isolation"}},
		model.Exercise{ID: "dumbbell-biceps-curl", Name: "Dumbbell Biceps Curl", Muscles: []string{"arms"}, Equipment: []string{"dumbbell"}, Mode: "reps", Difficulty: 35, Type: "free_weights", MovementPattern: []string{"Isolation"}},
		model.Exercise{ID: "barbell-press-sit-up", Name: "Barbell Press Sit-Up", Muscles: []string{"core"}, Equipment: []string{"barbell"}, Mode: "reps", Difficulty: 45, Type: "free_weights", MovementPattern: []string{"Core"}},
		model.Exercise{ID: "cable-lateral-raise", Name: "Cable Lateral Raise", Muscles: []string{"shoulders"}, Equipment: []string{"cable"}, Mode: "reps", Difficulty: 45, Type: "machines_cables", MovementPattern: []string{"Isolation"}},
		model.Exercise{ID: "cable-curl", Name: "Cable Curl", Muscles: []string{"arms"}, Equipment: []string{"cable"}, Mode: "reps", Difficulty: 45, Type: "machines_cables", MovementPattern: []string{"Isolation"}},
		model.Exercise{ID: "cable-kickback", Name: "Cable Kickback", Muscles: []string{"glutes"}, Equipment: []string{"cable"}, Mode: "either", Difficulty: 45, Type: "machines_cables", MovementPattern: []string{"Isolation"}},
		model.Exercise{ID: "band-squat", Name: "Band Squat", Muscles: []string{"legs", "glutes"}, Equipment: []string{"band"}, Mode: "reps", Difficulty: 45, Type: "bands", MovementPattern: []string{"Squat"}},
		model.Exercise{ID: "band-bicycle-crunch", Name: "Band Bicycle Crunch", Muscles: []string{"core"}, Equipment: []string{"band"}, Mode: "reps", Difficulty: 45, Type: "bands", MovementPattern: []string{"Core", "Rotation"}},
	)
	applyCatalogFields(t, pool)
	return pool
}

// applyCatalogFields stamps the cycle 020 catalog fields
// (primary/secondary muscles, mechanic, force) onto the synthetic
// pool, with the real catalog values, and aligns Muscles to
// primary-first order. The grid scorer and the deterministic
// guarantees then read the same primary notion the real catalog
// carries (R7).
func applyCatalogFields(t *testing.T, pool []model.Exercise) {
	t.Helper()
	type fields struct {
		primary, secondary []string
		mechanic, force    string
	}
	catalog := map[string]fields{
		"pull-up":                         {primary: []string{"back"}, secondary: []string{"arms"}, mechanic: "compound", force: "pull"},
		"inverted-row":                    {primary: []string{"back"}, secondary: []string{}, mechanic: "compound", force: "pull"},
		"push-up":                         {primary: []string{"chest"}, secondary: []string{"shoulders", "arms"}, mechanic: "compound", force: "push"},
		"chest-dip":                       {primary: []string{"chest"}, secondary: []string{"arms", "shoulders"}, mechanic: "compound", force: "push"},
		"bench-dip-on-floor":              {primary: []string{"arms"}, secondary: []string{"chest", "shoulders"}, mechanic: "compound", force: "push"},
		"34-sit-up":                       {primary: []string{"core"}, secondary: []string{}, mechanic: "compound", force: "pull"},
		"bicycle-crunch":                  {primary: []string{"core"}, secondary: []string{}, mechanic: "isolation", force: "pull"},
		"air-squat":                       {primary: []string{"glutes", "legs"}, secondary: []string{}, mechanic: "compound", force: "push"},
		"burpee":                          {primary: []string{"core", "chest"}, secondary: []string{"legs"}, mechanic: "compound", force: "push"},
		"front-plank-with-twist":          {primary: []string{"core"}, secondary: []string{"shoulders"}, mechanic: "isolation", force: "static"},
		"barbell-standing-overhead-press": {primary: []string{"shoulders"}, secondary: []string{}, mechanic: "compound", force: "push"},
		"barbell-bent-over-row":           {primary: []string{"back"}, secondary: []string{"arms"}, mechanic: "compound", force: "pull"},
		"barbell-deadlift":                {primary: []string{"back"}, secondary: []string{"legs", "arms", "glutes"}, mechanic: "compound", force: "pull"},
		"dumbbell-bench-press":            {primary: []string{"chest"}, secondary: []string{"shoulders", "arms"}, mechanic: "compound", force: "push"},
		"dumbbell-lunge":                  {primary: []string{"legs"}, secondary: []string{"glutes"}, mechanic: "compound", force: "push"},
		"alternate-lateral-pulldown":      {primary: []string{"back"}, secondary: []string{"arms"}, mechanic: "compound", force: "pull"},
		"assisted-dip-machine":            {primary: []string{"chest"}, secondary: []string{"arms"}, mechanic: "compound", force: "push"},
		"ab-crunch-machine":               {primary: []string{"core"}, secondary: []string{}, mechanic: "isolation", force: "pull"},
		"adductor-machine":                {primary: []string{"legs"}, secondary: []string{}, mechanic: "isolation", force: "static"},
		"assisted-pull-up-machine":        {primary: []string{"back"}, secondary: []string{"arms", "shoulders"}, mechanic: "compound", force: "pull"},
		"band-bench-press":                {primary: []string{"chest"}, secondary: []string{"shoulders"}, mechanic: "compound", force: "push"},
		"band-bent-over-row":              {primary: []string{"back"}, secondary: []string{}, mechanic: "compound", force: "pull"},
		"band-chest-fly":                  {primary: []string{"chest"}, secondary: []string{}, mechanic: "isolation", force: "push"},
		"band-bent-over-hip-extension":    {primary: []string{"glutes"}, secondary: []string{"legs"}, mechanic: "compound", force: "push"},
		"band-alternating-biceps-curl":    {primary: []string{"arms"}, secondary: []string{}, mechanic: "isolation", force: "pull"},
		"assisted-sit-up":                 {primary: []string{"core"}, secondary: []string{}, mechanic: "compound", force: "pull"},
		"assisted-standing-triceps-extension-with-towel": {primary: []string{"arms"}, secondary: []string{}, mechanic: "isolation", force: "push"},
		"behind-head-chest-stretch":                      {primary: []string{"chest"}, secondary: []string{"shoulders"}, mechanic: "isolation", force: "static"},
		"assisted-lying-calf-stretch":                    {primary: []string{"legs"}, secondary: []string{}, mechanic: "isolation", force: "static"},
		"assisted-prone-hamstring":                       {primary: []string{"glutes"}, secondary: []string{"legs"}, mechanic: "isolation", force: "static"},
		"assisted-lying-glutes-stretch":                  {primary: []string{"glutes"}, secondary: []string{"legs"}, mechanic: "isolation", force: "static"},
		"180-jump":                                       {primary: []string{"legs"}, secondary: []string{}, mechanic: "compound", force: "push"},
		"360-jump":                                       {primary: []string{"legs"}, secondary: []string{"core"}, mechanic: "compound", force: "push"},
		"broad-jump":                                     {primary: []string{"legs"}, secondary: []string{"glutes", "core"}, mechanic: "compound", force: "push"},
		"bodyweight-drop-jump-squat":                     {primary: []string{"legs"}, secondary: []string{"glutes"}, mechanic: "compound", force: "push"},
		"a-skip":                                         {primary: []string{"legs"}, secondary: []string{"core"}, mechanic: "compound", force: "push"},
		"cable-crossover":                                {primary: []string{"chest"}, secondary: []string{"shoulders"}, mechanic: "isolation", force: "push"},
		"pike-push-up":                                   {primary: []string{"shoulders"}, secondary: []string{"chest", "arms", "core"}, mechanic: "compound", force: "push"},
		"donkey-kick":                                    {primary: []string{"glutes"}, secondary: []string{"legs", "core", "back"}, mechanic: "isolation", force: "push"},
		"barbell-hip-thrust":                             {primary: []string{"glutes"}, secondary: []string{"legs"}, mechanic: "compound", force: "push"},
		"dumbbell-biceps-curl":                           {primary: []string{"arms"}, secondary: []string{}, mechanic: "isolation", force: "pull"},
		"barbell-press-sit-up":                           {primary: []string{"core"}, secondary: []string{"chest"}, mechanic: "compound", force: "pull"},
		"cable-lateral-raise":                            {primary: []string{"shoulders"}, secondary: []string{"back", "core"}, mechanic: "isolation", force: "push"},
		"cable-curl":                                     {primary: []string{"arms"}, secondary: []string{}, mechanic: "isolation", force: "pull"},
		"cable-kickback":                                 {primary: []string{"glutes"}, secondary: []string{"legs"}, mechanic: "isolation", force: "push"},
		"band-squat":                                     {primary: []string{"legs", "glutes"}, secondary: []string{"core"}, mechanic: "compound", force: "push"},
		"band-bicycle-crunch":                            {primary: []string{"core"}, secondary: []string{}, mechanic: "compound", force: "pull"},
	}
	for i := range pool {
		f, ok := catalog[pool[i].ID]
		if !ok {
			t.Fatalf("integration type pool: no catalog fields for %q", pool[i].ID)
		}
		pool[i].PrimaryMuscles = f.primary
		pool[i].SecondaryMuscles = f.secondary
		pool[i].Mechanic = f.mechanic
		pool[i].Force = f.force
		muscles := append([]string{}, f.primary...)
		for _, muscle := range f.secondary {
			found := false
			for _, m := range muscles {
				if m == muscle {
					found = true
				}
			}
			if !found {
				muscles = append(muscles, muscle)
			}
		}
		pool[i].Muscles = muscles
	}
	stampEquipmentTraits(t, pool)
}

// stampEquipmentTraits stamps the cycle 029 equipment traits
// (loadable, parent) from the equipment catalog data, exactly as
// the knowledge bootstrap derives them.
func stampEquipmentTraits(t *testing.T, pool []model.Exercise) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "knowledge",
		"features", "equipment.json"))
	if err != nil {
		t.Fatalf("read equipment catalog: %v", err)
	}
	var vocabulary []model.Equipment
	if err := json.Unmarshal(raw, &vocabulary); err != nil {
		t.Fatalf("parse equipment catalog: %v", err)
	}
	loadable := model.LoadableEquipmentIDs(vocabulary)
	parents := model.EquipmentParents(vocabulary)
	for i := range pool {
		for _, equipment := range pool[i].Equipment {
			if loadable[equipment] {
				pool[i].Loadable = true
			}
			if parent, ok := parents[equipment]; ok {
				pool[i].EquipmentParents = append(
					pool[i].EquipmentParents, parent)
			}
		}
	}
}

func exercisesByID(pool []model.Exercise, ids ...string) []model.Exercise {
	byID := poolByID(pool)
	var out []model.Exercise
	for _, id := range ids {
		if ex, ok := byID[id]; ok {
			out = append(out, ex)
		}
	}
	return out
}

// dumpTrajectory logs the full trajectory of a finished DAG run so a
// human or agent reviewer can evaluate the whole generation pipeline,
// not just the final training: every persisted step in order with its
// model, token/cost usage and complete output (the intermediate
// decisions of each DAG node), followed by the assembled training
// (copy, methodology and the full routine/block/activity tree with
// doses). Visible with -v; it is the first thing to read both when a
// scenario assertion fails and when reviewing a passing trajectory
// for regressions the invariants cannot catch.
func dumpTrajectory(t *testing.T, training *model.Training, steps []model.ModelStep) {
	t.Helper()
	var stepNames []string
	for _, step := range steps {
		stepNames = append(stepNames, fmt.Sprintf("%s(%s)", step.Step, step.ModelName()))
	}
	t.Logf("steps: %s", strings.Join(stepNames, " -> "))
	for _, step := range steps {
		if step.Kind == model.StepKindDM {
			payload := step.DM.Data()
			t.Logf("step [%d] %s kind=dm model=%s latency=%dms input_tokens=%d cost=%.6f request=%s",
				step.Position, step.Step, payload.Model, payload.LatencyMs, payload.Usage.InputTokens, payload.Usage.Cost, payload.RequestID)
			for _, answer := range payload.Answers {
				t.Logf("step [%d] answer %s kind=%s noul=%.3f choice=%q score=%.3f confidence=%.3f probabilities=%v",
					step.Position, answer.ID, answer.Kind, answer.Noul, answer.Choice, answer.Score, answer.Confidence, answer.Probabilities)
			}
			continue
		}
		payload := step.LLM.Data()
		usage := payload.Usage
		t.Logf("step [%d] %s kind=llm model=%s prompt_tokens=%d completion_tokens=%d reasoning_tokens=%d cost=%.6f",
			step.Position, step.Step, payload.Model, usage.PromptTokens, usage.CompletionTokens, usage.ReasoningTokens, usage.Cost)
		if output := strings.TrimSpace(payload.Output); output != "" {
			t.Logf("step [%d] %s output:\n%s", step.Position, step.Step, output)
		}
	}
	if training == nil {
		t.Logf("training: <nil>")
		return
	}
	var ids []string
	for _, activity := range training.Activities() {
		ids = append(ids, activity.ExerciseID)
	}
	t.Logf("training %q methodology=%s work exercises=%v", training.Name, training.Methodology, ids)
	t.Logf("training description: %s", training.Description)
	for _, routine := range training.Routines {
		t.Logf("routine %s rest=%ds blocks=%d", routine.Type, routine.Rest, len(routine.Blocks))
		for _, block := range routine.Blocks {
			t.Logf("  block repeats=%d rest=%ds activities=%d", block.Repeats, block.Rest, len(block.Activities))
			for _, activity := range block.Activities {
				t.Logf("    %s reps=%d duration=%ds weight=%.1fkg rest=%ds modifiers=%v",
					activity.ExerciseID, activity.Reps, activity.Duration, activity.WeightKg, activity.Rest, []string(activity.Modifiers))
			}
		}
	}
}

// assertTrajectory checks the invariants every DAG run must hold,
// whatever the scenario: the generation succeeded structurally, the
// steps are the canonical rounds in compact order, and every programmed
// activity is grounded in the pool and carries a dose.
func assertTrajectory(t *testing.T, req TrainingGenerationRequest, training *model.Training, steps []model.ModelStep) {
	t.Helper()
	if training == nil {
		t.Fatal("training is nil")
	}
	if strings.TrimSpace(training.Name) == "" {
		t.Error("training name is empty")
	}
	if strings.TrimSpace(training.Description) == "" {
		t.Error("training description is empty")
	}
	knownMethodology := false
	for _, m := range req.Methodologies {
		if m.ID == training.Methodology {
			knownMethodology = true
		}
	}
	if !knownMethodology {
		t.Errorf("training methodology %q is not one of the request methodologies", training.Methodology)
	}
	if len(training.Routines) == 0 {
		t.Fatal("training has no routines")
	}
	activities := training.Activities()
	if len(activities) == 0 {
		t.Fatal("training has no work activities")
	}
	byID := poolByID(req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
	for _, activity := range activities {
		if _, ok := byID[activity.ExerciseID]; !ok {
			t.Errorf("work activity %q is not grounded in the exercise pool", activity.ExerciseID)
		}
		if activity.Reps <= 0 && activity.Duration <= 0 {
			t.Errorf("work activity %q carries neither reps nor duration", activity.ExerciseID)
		}
	}

	wantSteps := []pipeline.GenerationStep{
		pipeline.StepAnalyzeRecovery, pipeline.StepReviewHistory, pipeline.StepCheckConstraints,
		pipeline.StepPickType, pipeline.StepPickStrategy, pipeline.StepTargetMuscles, pipeline.StepSelectExercises,
		pipeline.StepProgramLoad, pipeline.StepWriteCopy,
	}
	if req.FreeText != "" {
		wantSteps = append([]pipeline.GenerationStep{pipeline.StepDeriveParams}, wantSteps...)
	}
	if len(steps) != len(wantSteps) {
		t.Fatalf("got %d steps, want %d (%v)", len(steps), len(wantSteps), wantSteps)
	}
	for i, want := range wantSteps {
		if steps[i].Step != string(want) {
			t.Errorf("steps[%d] = %q, want %q", i, steps[i].Step, want)
		}
		if steps[i].Position != i {
			t.Errorf("steps[%d].Position = %d, want %d", i, steps[i].Position, i)
		}
	}

	// the migrated nodes must record decision steps, the creative and
	// combinatorial nodes language steps.
	decisionSteps := map[pipeline.GenerationStep]bool{
		pipeline.StepDeriveParams:     true,
		pipeline.StepAnalyzeRecovery:  true,
		pipeline.StepReviewHistory:    true,
		pipeline.StepCheckConstraints: true,
		pipeline.StepPickType:         true,
		pipeline.StepTargetMuscles:    true,
	}
	for i, want := range wantSteps {
		if decisionSteps[want] && steps[i].Kind != model.StepKindDM {
			t.Errorf("steps[%d] %s kind = %q, want dm", i, want, steps[i].Kind)
		}
		if !decisionSteps[want] && steps[i].Kind != model.StepKindLLM {
			t.Errorf("steps[%d] %s kind = %q, want llm", i, want, steps[i].Kind)
		}
	}
}

func workExerciseIDs(training *model.Training) map[string]bool {
	ids := make(map[string]bool)
	for _, activity := range training.Activities() {
		ids[activity.ExerciseID] = true
	}
	return ids
}

// assertWorkExercises checks that every work exercise of the generated
// training satisfies the predicate, looked up in the pool the request
// was built from. It is the Type/Flags counterpart of the grounding
// check in assertTrajectory.
func assertWorkExercises(t *testing.T, training *model.Training, pool []model.Exercise, want func(model.Exercise) bool, what string) {
	t.Helper()
	byID := poolByID(pool)
	ids := workExerciseIDs(training)
	if len(ids) == 0 {
		t.Fatal("training has no work exercises")
	}
	for id := range ids {
		ex, ok := byID[id]
		if !ok {
			t.Errorf("work exercise %q is not in the typed pool", id)
			continue
		}
		if !want(ex) {
			t.Errorf("work exercise %q does not match the requested %s (type=%q flags=%v)", id, what, ex.Type, ex.Flags)
		}
	}
}

func hasFlag(ex model.Exercise, flag string) bool {
	for _, f := range ex.Flags {
		if f == flag {
			return true
		}
	}
	return false
}

// filterTypePool applies the production retrieval filter to the typed
// pool: keep only exercises of the requested Type (empty means no
// type constraint) carrying every requested flag. The DAG in
// production only ever sees this filtered pool, so the Type
// trajectories hand it the same pool instead of the full one: the
// SQL filter is the enforcement, and it is covered by the rag and
// service unit tests. What these trajectories prove is that the
// Type and Flags fields flow through the DAG end to end and the DAG
// still builds a valid training from the restricted pool, including
// the five- and six-candidate pools, without hallucinating exercises
// outside the candidate list (assertWorkExercises catches those).
func filterTypePool(pool []model.Exercise, typ string, flags []string) []model.Exercise {
	filtered := make([]model.Exercise, 0, len(pool))
	for _, ex := range pool {
		if typ != "" && ex.Type != typ {
			continue
		}
		matched := true
		for _, flag := range flags {
			if !hasFlag(ex, flag) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		filtered = append(filtered, ex)
	}
	return filtered
}

// descriptionRestSentence returns the first sentence of the description
// that claims the given muscle is resting, if any. A sentence claims rest
// when it names the muscle together with rest/recover wording; an explicit
// negation ("not a rest day") is not a rest claim.
func descriptionRestSentence(description, muscle string) (string, bool) {
	sentences := strings.FieldsFunc(description, func(r rune) bool {
		return r == '.' || r == '!' || r == '?'
	})
	restWords := []string{"rest", "recover"}
	for _, sentence := range sentences {
		lower := strings.ToLower(sentence)
		if !strings.Contains(lower, muscle) {
			continue
		}
		if strings.Contains(lower, "not a rest") || strings.Contains(lower, "rather than rest") ||
			strings.Contains(lower, "instead of rest") || strings.Contains(lower, "not resting") {
			continue
		}
		// a sentence that puts the muscle to calibration work describes
		// training, not rest, even when resting muscles share the sentence.
		if strings.Contains(lower, "calibration") {
			continue
		}
		for _, word := range restWords {
			if strings.Contains(lower, word) {
				return strings.TrimSpace(sentence), true
			}
		}
		// "leave/left ... to recover" splits across the rest-word check
		// above via "recover"; the bare leave-to-rest phrasing is caught here.
		if strings.Contains(lower, "leave") || strings.Contains(lower, "left to") {
			if strings.Contains(lower, "recover") {
				return strings.TrimSpace(sentence), true
			}
		}
	}
	return "", false
}

func workBlockCount(training *model.Training) int {
	count := 0
	for _, routine := range training.Routines {
		if routine.Type == "work" {
			count += len(routine.Blocks)
		}
	}
	return count
}

func integrationStrengthMethodology(t *testing.T) model.Methodology {
	t.Helper()
	return integrationMethodologyByID(t, "strength")
}

func integrationCircuitMethodology(t *testing.T) model.Methodology {
	t.Helper()
	return integrationMethodologyByID(t, "circuit")
}

func integrationGoals(t *testing.T) []model.Goal {
	t.Helper()
	var goals []model.Goal
	for _, goal := range integrationKnowledge(t).goals {
		if goal.ID == "hypertrophy" || goal.ID == "toning" {
			goals = append(goals, goal)
		}
	}
	if len(goals) != 2 {
		t.Fatalf("integration goals = %v, want hypertrophy and toning", goals)
	}
	return goals
}

// integrationBaseRequest is the shared starting request of the DAG
// trajectories and the eval grid: the integration athlete, the two
// goals, the synthetic pools, both methodologies, 60 minutes.
// Scenario and grid builders specialize it; they never rebuild it,
// so the grid measures the same athlete and methodologies as the
// 23-scenario suite.
func integrationBaseRequest(t *testing.T) TrainingGenerationRequest {
	t.Helper()
	work, warmup, cooldown := integrationPool()
	fixture := integrationKnowledge(t)
	return TrainingGenerationRequest{
		Profiles:          []model.Profile{integrationProfile(t, nil, nil)},
		Goals:             integrationGoals(t),
		WorkExercises:     work,
		WarmupExercises:   warmup,
		CooldownExercises: cooldown,
		Methodologies:     fixture.methodologies,
		Knowledge:         fixture.knowledge,
		ValidTypes:        fixture.knowledge.Types,
		ValidFlags:        fixture.knowledge.Flags,
		Duration:          60,
	}
}

// integrationFullBodyRequest builds the short-duration full-body
// circuit request of the 017 baseline scenarios: the synthetic pool,
// circuit methodology, all seven muscles requested, the given
// duration. The 5-scenario suite and the eval reference subset share
// it, so the reference measures the same request the suite asserts
// on.
func integrationFullBodyRequest(t *testing.T, duration int) TrainingGenerationRequest {
	t.Helper()
	circuit := integrationCircuitMethodology(t)
	req := integrationBaseRequest(t)
	req.Methodology = &circuit
	req.Muscles = sevenMuscleGroups
	req.Duration = duration
	req.UserPrompt = "Full-body circuit session, all muscle groups, in this time."
	return req
}

// integrationRealCatalogFullBodyRequest builds the same full-body
// circuit request on the real catalog subset: a deterministic
// 60-exercise work pool from the production catalog, with the same
// warmup and cooldown mobility slices the suite uses.
func integrationRealCatalogFullBodyRequest(t *testing.T, duration int) TrainingGenerationRequest {
	t.Helper()
	work, warmup, cooldown := realCatalogSubset(t)
	req := integrationFullBodyRequest(t, duration)
	req.WorkExercises = work
	req.WarmupExercises = warmup
	req.CooldownExercises = cooldown
	return req
}

func TestGenTrainingDAGTrajectories(t *testing.T) {
	requireReasoningProvider(t)
	// release pooled provider connections so goleak in TestMain does
	// not flag the idle HTTP/2 read loops as leaked goroutines
	defer func() {
		if transport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}()

	work, warmup, cooldown := integrationPool()
	strength := integrationStrengthMethodology(t)
	circuit := integrationCircuitMethodology(t)
	methodologies := []model.Methodology{strength, circuit}
	goals := integrationGoals(t)

	baseRequest := func() TrainingGenerationRequest {
		return integrationBaseRequest(t)
	}

	run := func(t *testing.T, req TrainingGenerationRequest) (*model.Training, []model.ModelStep) {
		t.Helper()
		training, steps, err := GenTrainingDAG(context.Background(), req, nil)
		dumpTrajectory(t, training, steps)
		if err != nil {
			t.Fatalf("GenTrainingDAG: %v", err)
		}
		assertTrajectory(t, req, training, steps)
		return training, steps
	}

	t.Run("guided session covers the requested muscle within the density band", func(t *testing.T) {
		req := baseRequest()
		req.Methodology = &strength
		req.Muscles = []string{"chest"}
		req.UserPrompt = "Upper-body strength session focused on chest, with back as support."

		training, _ := run(t, req)

		if training.Methodology != strength.ID {
			t.Errorf("methodology = %q, want preselected %q", training.Methodology, strength.ID)
		}
		byID := poolByID(work)
		coversChest := false
		for id := range workExerciseIDs(training) {
			for _, muscle := range byID[id].Muscles {
				if muscle == "chest" {
					coversChest = true
				}
			}
		}
		if !coversChest {
			t.Error("no work exercise trains the requested chest muscles")
		}
		minExercises, maxExercises := exerciseCountBand(&strength, req.Duration)
		if got := len(workExerciseIDs(training)); got < minExercises-2 || got > maxExercises+2 {
			t.Errorf("distinct work exercises = %d, want within [%d, %d] of the methodology density band",
				got, minExercises-2, maxExercises+2)
		}
	})

	t.Run("explicit program pins survive selection and load", func(t *testing.T) {
		req := baseRequest()
		req.Methodology = &circuit
		req.Duration = 45
		req.PinnedExercises = exercisesByID(work, "push-up", "air-squat")
		req.Derived = &pipeline.DerivedParams{
			ExplicitProgram: true,
			Movements:       []string{"push-up", "air-squat"},
			Summarizable:    pipeline.Summarizable{Summary: "Explicit program: 5 rounds of 10 push-ups and 15 air squats, in this order."},
		}
		req.UserPrompt = req.Derived.Summary

		training, _ := run(t, req)

		ids := workExerciseIDs(training)
		for _, pin := range req.PinnedExercises {
			if !ids[pin.ID] {
				t.Errorf("pinned exercise %q missing from the generated training", pin.ID)
			}
		}
	})

	t.Run("non-english explicit program pins survive selection and load", func(t *testing.T) {
		req := baseRequest()
		req.Methodology = &circuit
		req.Duration = 45
		req.PinnedExercises = exercisesByID(work, "pull-up", "push-up", "air-squat")
		req.Derived = &pipeline.DerivedParams{
			ExplicitProgram: true,
			Movements:       []string{"trazioni", "push-up", "air squat"},
			Summarizable:    pipeline.Summarizable{Summary: "Programma esplicito: 5 round di 10 trazioni, 20 push-up e 30 air squat, in quest'ordine."},
		}
		req.UserPrompt = req.Derived.Summary

		training, _ := run(t, req)

		ids := workExerciseIDs(training)
		for _, pin := range req.PinnedExercises {
			if !ids[pin.ID] {
				t.Errorf("pinned exercise %q missing from the generated training", pin.ID)
			}
		}
	})

	t.Run("contraindicated overhead exercise is excluded from every phase", func(t *testing.T) {
		req := baseRequest()
		req.Methodology = &strength
		req.Profiles = []model.Profile{integrationProfile(t,
			[]string{"No overhead pressing movements"},
			[]string{"Right shoulder impingement: overhead press movements are contraindicated"})}
		req.Muscles = []string{"shoulders"}
		req.UserPrompt = "Shoulder-focused strength session."

		training, _ := run(t, req)

		byID := poolByID(work, warmup, cooldown)
		for _, routine := range training.Routines {
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					ex := byID[activity.ExerciseID]
					if matchesContraindicatedPattern(ex, []string{"overhead press"}) {
						t.Errorf("contraindicated exercise %q present in %s phase", ex.ID, routine.Type)
					}
				}
			}
		}
	})

	// The 2026-10-10 production incident (trajectory 6b8b2337): a user with
	// pubalgia and a dislocated left shoulder received a scapular pull-up,
	// an overhead hang whose ID and name do not reveal the pattern. The
	// pool below mirrors that gym: the core options hang from the bar, the
	// back options hang or row, and a pike push-up presses vertically. The
	// pattern tags on the pool exercises are what the knowledge base now
	// carries, and no tagged exercise may reach the final training.
	t.Run("tagged hangs and vertical presses stay out with shoulder and groin history", func(t *testing.T) {
		hiit := integrationMethodology(t, "hiit",
			"High-intensity interval training: near-maximal effort intervals alternating with structured recovery.",
			model.ExerciseDensity{Min: 12, Max: 20})
		pool := append(append([]model.Exercise{}, work...),
			model.Exercise{ID: "scapular-pull-up", Name: "Scapular Pull-Up", Muscles: []string{"shoulders", "back"}, Equipment: []string{"pull-up bar"}, Mode: "reps", Difficulty: 45, Patterns: []string{"overhead-hanging"}},
			model.Exercise{ID: "hanging-straight-leg-hip-raise", Name: "Hanging Straight Leg Hip Raise", Muscles: []string{"core"}, Equipment: []string{"pull-up bar"}, Mode: "reps", Difficulty: 55, Patterns: []string{"overhead-hanging"}},
			model.Exercise{ID: "elevated-pike-push-up", Name: "Elevated Pike Push-Up", Muscles: []string{"shoulders", "triceps", "chest"}, Mode: "reps", Difficulty: 60, Patterns: []string{"overhead-pressing"}},
			model.Exercise{ID: "hold-push-up", Name: "Hold Push-Up", Muscles: []string{"chest", "shoulders", "core"}, Mode: "duration", Difficulty: 45},
			model.Exercise{ID: "elevated-push-up", Name: "Elevated Push Up", Muscles: []string{"chest", "shoulders", "core"}, Mode: "reps", Difficulty: 50},
			model.Exercise{ID: "grinder", Name: "Grinder", Muscles: []string{"shoulders", "chest", "core"}, Mode: "either", Difficulty: 55},
		)
		req := baseRequest()
		req.Methodologies = append(append([]model.Methodology{}, methodologies...), hiit)
		req.Methodology = &hiit
		req.Duration = 15
		req.SkipWarmupCooldown = true
		req.WorkExercises = pool
		req.Profiles = []model.Profile{integrationProfile(t, nil,
			[]string{"Pubalgia", "Dislocation of the left shoulder"})}
		req.Muscles = []string{"chest", "back", "shoulders", "core"}
		req.UserPrompt = "Short HIIT session for chest, back, shoulders and core."

		training, _ := run(t, req)

		patterns := []string{
			"overhead pressing", "overhead hanging", "high-impact jumping",
			"deep spinal flexion", "loaded rotation", "running impact",
		}
		byID := poolByID(pool, warmup, cooldown)
		for _, routine := range training.Routines {
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					ex := byID[activity.ExerciseID]
					if matchesContraindicatedPattern(ex, patterns) {
						t.Errorf("contraindicated exercise %q present in %s phase", ex.ID, routine.Type)
					}
				}
			}
		}
		if got := len(workExerciseIDs(training)); got < 2 {
			t.Errorf("distinct work exercises = %d, want at least 2 after the exclusions", got)
		}
	})

	t.Run("calibration gap muscle is covered by construction", func(t *testing.T) {
		req := baseRequest()
		req.Methodology = &strength
		req.Muscles = []string{"chest"}
		req.CalibrationGaps = map[string]int{"back": 0}
		req.UserPrompt = "Chest-focused strength session."

		training, _ := run(t, req)

		byID := poolByID(work)
		coversBack := false
		for id := range workExerciseIDs(training) {
			if ex := byID[id]; len(ex.Muscles) > 0 && ex.Muscles[0] == "back" {
				coversBack = true
			}
		}
		if !coversBack {
			t.Error("calibration gap muscle back is not covered by any work exercise")
		}
		// copy coherence: the forced back work is light calibration work,
		// so the description must not narrate the back as resting.
		if coversBack {
			if sentence, claimsRest := descriptionRestSentence(training.Description, "back"); claimsRest {
				t.Errorf("description claims back is resting while training it: %q (full description: %s)",
					sentence, training.Description)
			}
		}
	})

	t.Run("free text with a linked article follows the article program", func(t *testing.T) {
		req := baseRequest()
		req.Goals = goals[:1]
		req.FreeText = "Voglio replicare l'allenamento a corpo libero descritto qui: " + linkedArticleURL
		req.Articles = []string{linkedArticleText}
		req.AllGoals = goals
		req.ValidMuscles = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}
		req.ValidEquipment = []string{"pull-up bar", "dip station", "bench", "barbell", "dumbbell"}

		if urls := util.ExtractURLs(req.FreeText); len(urls) != 1 || urls[0] != linkedArticleURL {
			t.Fatalf("ExtractURLs = %v, want [%s]", urls, linkedArticleURL)
		}

		training, steps := run(t, req)

		if steps[0].Step != string(pipeline.StepDeriveParams) {
			t.Errorf("first step = %q, want %q", steps[0].Step, pipeline.StepDeriveParams)
		}
		// the ladder's five movements, by family: the generated session
		// must be recognizably built from the article, not generic.
		families := map[string][]string{
			"pull-up": {"pull-up"},
			"dip":     {"chest-dip", "bench-dip-on-floor"},
			"push-up": {"push-up"},
			"sit-up":  {"34-sit-up", "bicycle-crunch"},
			"squat":   {"air-squat"},
		}
		ids := workExerciseIDs(training)
		present := 0
		for family, candidates := range families {
			for _, candidate := range candidates {
				if ids[candidate] {
					present++
					break
				}
			}
			_ = family
		}
		if present < 3 {
			t.Errorf("only %d of the article's ladder movement families are present, want at least 3", present)
		}
		byID := poolByID(work)
		for id := range ids {
			for _, equipment := range byID[id].Equipment {
				if equipment == "barbell" || equipment == "dumbbell" {
					t.Errorf("bodyweight article program generated weighted exercise %q", id)
				}
			}
		}
		// the ladder's five movements expand to many rounds: the copy
		// must not equate the movement count with the round count.
		if blocks := workBlockCount(training); blocks != 5 {
			desc := strings.ToLower(training.Description)
			if strings.Contains(desc, "five rounds") || strings.Contains(desc, "5 rounds") {
				t.Errorf("description conflates movements with rounds: %d work blocks described as five rounds: %q", blocks, training.Description)
			}
		}
	})

	t.Run("italian article program keeps contraindicated movements and flags them", func(t *testing.T) {
		req := baseRequest()
		req.Goals = goals[:1]
		// the requesting user carries the very conditions that make two
		// of the article's movements contraindicated: the program was
		// asked for literally, so both movements must stay in the
		// session and the description must flag them instead.
		req.Profiles = []model.Profile{integrationProfile(t, nil,
			[]string{"Lussazione della spalla sinistra (left shoulder dislocation)", "Pubalgia (groin pain)"})}
		req.FreeText = "Voglio replicare l'allenamento a corpo libero descritto qui: " + linkedArticleURL
		req.Articles = []string{linkedArticleText}
		req.AllGoals = goals
		req.ValidMuscles = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}
		req.ValidEquipment = []string{"pull-up bar", "dip station", "bench", "barbell", "dumbbell"}

		training, _ := run(t, req)

		// all five ladder movements, named in Italian in the article,
		// must pin through the catalog aliases and reach the session —
		// pull-ups and sit-ups included, contraindications
		// notwithstanding.
		ids := workExerciseIDs(training)
		for _, id := range []string{"pull-up", "push-up", "air-squat"} {
			if !ids[id] {
				t.Errorf("article movement %q missing from the generated training", id)
			}
		}
		if !ids["chest-dip"] && !ids["bench-dip-on-floor"] {
			t.Error("no dip movement from the article reached the generated training")
		}
		if !ids["34-sit-up"] && !ids["bicycle-crunch"] {
			t.Error("no sit-up movement from the article reached the generated training")
		}
		// the kept contraindicated movements are flagged in the copy:
		// the description must pair a caution with the movement.
		desc := strings.ToLower(training.Description)
		caution := false
		for _, word := range []string{"care", "caution", "careful", "mindful", "gentle", "control"} {
			if strings.Contains(desc, word) {
				caution = true
			}
		}
		if !caution {
			t.Errorf("description carries no caution for the contraindicated requested movements: %q", training.Description)
		}
		if !strings.Contains(desc, "pull") {
			t.Errorf("description never names the flagged pull-up movement: %q", training.Description)
		}
	})

	t.Run("noisy article with two programs pins only program movements", func(t *testing.T) {
		req := baseRequest()
		req.Goals = goals[:1] // the scenario pool carries the catalog exercises the article's
		// title and asides collide with, aliases included: none of them
		// is a program movement, so none may reach the session.
		noisy := append([]model.Exercise{}, work...)
		noisy = append(noisy,
			model.Exercise{ID: "cable-spider-curl", Name: "Cable Spider Curl", Muscles: []string{"arms"}, Equipment: []string{"cable"}, Mode: "reps", Difficulty: 35, Aliases: []string{"cavo spider curl", "трос spider сгибание"}},
			model.Exercise{ID: "dumbbell-spider-curl", Name: "Dumbbell Spider Curl", Muscles: []string{"arms"}, Equipment: []string{"dumbbell", "bench"}, Mode: "reps", Difficulty: 35, Aliases: []string{"manubrio spider curl", "гантель spider сгибание"}},
			model.Exercise{ID: "dumbbell-reverse-spider-curl", Name: "Dumbbell Reverse Spider Curl", Muscles: []string{"arms"}, Equipment: []string{"dumbbell", "bench"}, Mode: "reps", Difficulty: 35, Aliases: []string{"manubrio inverso spider curl", "гантель обратный spider сгибание"}},
			model.Exercise{ID: "dumbbell-one-arm-reverse-spider-curl", Name: "Dumbbell One Arm Reverse Spider Curl", Muscles: []string{"arms"}, Equipment: []string{"dumbbell", "bench"}, Mode: "reps", Difficulty: 35, Aliases: []string{"manubrio un braccio inverso spider curl", "гантель один рука обратный spider сгибание"}},
			model.Exercise{ID: "l-pull-up", Name: "L-Pull-Up", Muscles: []string{"back", "core"}, Equipment: []string{"pull-up bar"}, Mode: "reps", Difficulty: 60, Aliases: []string{"l trazione su", "l тяга вверх"}},
			model.Exercise{ID: "l-sit", Name: "L-Sit", Muscles: []string{"core", "arms"}, Mode: "either", Difficulty: 65, Aliases: []string{"l seduta", "l сидя"}},
			model.Exercise{ID: "l-sit-on-floor", Name: "L-Sit On Floor", Muscles: []string{"core", "arms"}, Mode: "either", Difficulty: 60, Aliases: []string{"l seduta a terra", "l сидя пол"}},
			model.Exercise{ID: "ring-l-sit", Name: "Ring L-Sit", Muscles: []string{"core", "arms"}, Equipment: []string{"rings"}, Mode: "either", Difficulty: 70, Aliases: []string{"anello l seduta", "кольцо l сидя"}},
			model.Exercise{ID: "spider-crawl-push-up", Name: "Spider Crawl Push Up", Muscles: []string{"chest", "arms"}, Mode: "reps", Difficulty: 50, Aliases: []string{"spider strisciata spinta su", "spider ползание жим вверх"}},
		)
		req.WorkExercises = noisy
		req.FreeText = "Voglio replicare l'allenamento a corpo libero descritto qui: " + linkedArticleURL
		req.Articles = []string{noisyArticleText}
		req.AllGoals = goals
		req.ValidMuscles = []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"}
		req.ValidEquipment = []string{"pull-up bar", "dip station", "bench", "barbell", "dumbbell", "cable", "rings"}

		training, steps := run(t, req)

		// the derivation segments the article's two programs and picks
		// one: the pinned movement list handed downstream must be
		// exactly that program's set — the circuit's three movements or
		// the ladder's five — never the union and never the noise.
		deriveAsked := false
		programOptions := 0
		for _, step := range steps {
			if step.Step == string(pipeline.StepDeriveParams) {
				for _, q := range step.DM.Data().Questions {
					if q.ID == "program" {
						deriveAsked = true
						programOptions = len(q.Options)
					}
				}
			}
		}
		if !deriveAsked {
			t.Errorf("derive step never asked the program choice question")
		}
		if programOptions != 2 {
			t.Errorf("program choice offered %d options, want exactly the article's two programs", programOptions)
		}
		var selectPrompt string
		for _, step := range steps {
			if step.Step == string(pipeline.StepSelectExercises) {
				llm := step.LLM.Data()
				selectPrompt = llm.Prompt.System + "\n" + llm.Prompt.User
			}
		}
		idx := strings.Index(selectPrompt, "Explicit program, movements:")
		if idx < 0 {
			t.Fatalf("selection prompt carries no explicit program movements: %q", selectPrompt)
		}
		segment := selectPrompt[idx+len("Explicit program, movements:"):]
		if cut := strings.Index(segment, "\n"); cut >= 0 {
			segment = segment[:cut]
		}
		segment = strings.TrimSuffix(strings.TrimSpace(segment), ".")
		derivedMovements := map[string]bool{}
		for _, movement := range strings.Split(segment, ", ") {
			derivedMovements[strings.TrimSpace(movement)] = true
		}
		sameSet := func(want ...string) bool {
			if len(derivedMovements) != len(want) {
				return false
			}
			for _, m := range want {
				if !derivedMovements[m] {
					return false
				}
			}
			return true
		}
		ladderChosen := sameSet("Pull-Up", "Push-Up", "Air Squat", "3/4 Sit-Up", "Chest Dip")
		if !ladderChosen && !sameSet("Pull-Up", "Push-Up", "Air Squat") {
			t.Errorf("derived movements %v are neither program's set: the two programs were blended", derivedMovements)
		}

		ids := workExerciseIDs(training)
		for _, noise := range []string{
			"cable-spider-curl", "dumbbell-spider-curl", "dumbbell-reverse-spider-curl",
			"dumbbell-one-arm-reverse-spider-curl", "l-pull-up", "l-sit",
			"l-sit-on-floor", "ring-l-sit", "spider-crawl-push-up",
		} {
			if ids[noise] {
				t.Errorf("article noise exercise %q reached the generated training", noise)
			}
		}
		byID := poolByID(noisy)
		for id := range ids {
			for _, equipment := range byID[id].Equipment {
				if equipment == "barbell" || equipment == "dumbbell" || equipment == "cable" {
					t.Errorf("bodyweight article program generated weighted exercise %q", id)
				}
			}
		}
		// both programs share pull-up, push-up and squat; the ladder
		// adds dip and sit-up. The chosen program's families, and only
		// those, must be in the session.
		familyOf := map[string]string{
			"pull-up": "pull-up", "chest-dip": "dip", "bench-dip-on-floor": "dip",
			"push-up": "push-up", "34-sit-up": "sit-up", "bicycle-crunch": "sit-up",
			"air-squat": "squat",
		}
		sessionFamilies := map[string]bool{}
		for id := range ids {
			if family, ok := familyOf[id]; ok {
				sessionFamilies[family] = true
			}
		}
		for _, family := range []string{"pull-up", "push-up", "squat"} {
			if !sessionFamilies[family] {
				t.Errorf("no %s movement from the chosen program reached the generated training", family)
			}
		}
		if ladderChosen {
			for _, family := range []string{"dip", "sit-up"} {
				if !sessionFamilies[family] {
					t.Errorf("ladder chosen but no %s movement reached the generated training", family)
				}
			}
			// the ladder is a progression: the session must climb, not
			// sit in one uniform block — several blocks, or reps that
			// change between blocks.
			var blocks []model.Block
			for _, routine := range training.Routines {
				if routine.Type == "work" {
					blocks = append(blocks, routine.Blocks...)
				}
			}
			progresses := len(blocks) > 1
			if len(blocks) > 1 {
				first := map[string]int{}
				for _, a := range blocks[0].Activities {
					first[a.ExerciseID] = a.Reps
				}
				progresses = false
				for _, block := range blocks[1:] {
					for _, a := range block.Activities {
						if a.Reps != first[a.ExerciseID] {
							progresses = true
						}
					}
				}
			}
			if !progresses {
				t.Errorf("ladder chosen but the training is one uniform circuit, not a progression")
			}
		} else {
			for _, family := range []string{"dip", "sit-up"} {
				if sessionFamilies[family] {
					t.Errorf("circuit chosen but a %s movement from the ladder reached the training", family)
				}
			}
		}
	})

	t.Run("hrv z-score fatigue shapes the session", func(t *testing.T) {
		req := baseRequest()
		req.Methodology = &strength
		req.Muscles = []string{"chest"}
		// sleep is fine: only the HRV 7-day average sits 1.4 SD below the
		// 28-day reference and resting HR runs +4 bpm — the recovery node
		// must read the SD signal, not the absolute 52ms value.
		req.HealthSnapshot = &model.HealthSnapshot{
			SleepHours: 7.4, SleepBaseline: 7.5, SleepDeviation: -1, SleepPresent: true,
			HRVRMSSD: 52, HRVRecentAvg: 41, HRVBaseline: 55, HRVZScore: -1.4, HRVHasZScore: true, HRVPresent: true,
			RestingHR: 62, RHRBaseline: 58, RHRDeviationBpm: 4, RHRPresent: true,
			BaselineDays: 28, RecoveryDays: 45,
		}
		req.UserPrompt = "Chest strength session."

		_, steps := run(t, req)

		byStep := map[string]model.ModelStep{}
		for _, step := range steps {
			byStep[step.Step] = step
		}
		health := byStep[string(pipeline.StepAnalyzeRecovery)].DM.Data()
		if !strings.Contains(health.State, "SD") {
			t.Errorf("health state carries no SD-based HRV signal: %q", health.State)
		}
		recoveryFound := false
		for _, answer := range health.Answers {
			if answer.ID == "recovery" {
				recoveryFound = true
				if answer.Score < 0.5 {
					t.Errorf("recovery score = %v on an HRV z-score of -1.4 SD, want registered fatigue", answer.Score)
				}
			}
		}
		if !recoveryFound {
			t.Error("health step carries no recovery answer on a snapshot with recovery signal")
		}
	})

	t.Run("recovery and history decisions shape the session", func(t *testing.T) {
		req := baseRequest()
		req.Methodology = &strength
		req.Muscles = []string{"chest"}
		req.HealthSnapshot = &model.HealthSnapshot{
			SleepHours: 5.0, SleepBaseline: 7.5, SleepDeviation: -33, SleepPresent: true,
			HRVRMSSD: 38, HRVBaseline: 55, HRVDeviation: -31, HRVPresent: true,
			RestingHR: 68, RHRBaseline: 58, RHRDeviation: 17, RHRPresent: true,
			BaselineDays: 14,
		}
		pastID := uuid.New()
		past := model.Training{
			Name: "Push Day",
			Routines: []model.Routine{{Type: "work", Blocks: []model.Block{{Activities: []model.Activity{
				{ExerciseID: "dumbbell-bench-press", WeightKg: 24, Reps: 10},
			}}}}},
		}
		past.ID = pastID
		req.RecentTrainings = []model.Training{past}
		req.RecentFeedback = map[uuid.UUID]model.TrainingFeedback{
			pastID: {ActivityFeedback: datatypes.JSON(`{"dumbbell-bench-press":"too_easy"}`)},
		}
		req.UserPrompt = "Chest strength session."

		_, steps := run(t, req)

		byStep := map[string]model.ModelStep{}
		for _, step := range steps {
			byStep[step.Step] = step
		}
		health := byStep[string(pipeline.StepAnalyzeRecovery)].DM.Data()
		recoveryFound := false
		for _, answer := range health.Answers {
			if answer.ID == "recovery" {
				recoveryFound = true
				if answer.Score < 0 || answer.Score > 4 {
					t.Errorf("recovery score = %v, outside the rubric", answer.Score)
				}
				if answer.Score < 0.5 {
					t.Errorf("recovery score = %v on a clearly fatigued snapshot, want registered fatigue", answer.Score)
				}
			}
		}
		if !recoveryFound {
			t.Error("health step carries no recovery answer on a snapshot with recovery signal")
		}
		history := byStep[string(pipeline.StepReviewHistory)].DM.Data()
		progressionFound := false
		for _, answer := range history.Answers {
			if answer.ID == "progression:dumbbell-bench-press" {
				progressionFound = true
				switch answer.Choice {
				case "increase_weight", "increase_reps", "add_modifier", "maintain":
				default:
					t.Errorf("progression choice = %q, outside the too_easy option set", answer.Choice)
				}
			}
		}
		if !progressionFound {
			t.Error("history step carries no progression question for the too_easy exercise")
		}
	})

	// Cycle 006: one trajectory per training Type, one for the
	// unconstrained default, one for the plyometric flag. The pool
	// handed to the DAG is the production retrieval pool for the
	// requested Type or flag (filterTypePool applies the same
	// predicate as the SQL filter): the model picks from the
	// restricted pool, the same way it picks from the filtered pool
	// in production. The SQL filter itself is covered by the rag and
	// service unit tests; these trajectories prove the fields flow
	// through the DAG end to end and the DAG still builds a valid
	// training from the restricted pool, including the five- and
	// six-candidate pools, without hallucinating exercises outside
	// the candidate list. Prompt-only enforcement was tried first
	// with the full pool and failed: the model slipped a bodyweight
	// exercise into the free_weights session, ignored the special
	// Type entirely, and picked non-plyometric exercises for the
	// plyometric flag. That is a property of the prompt, not of the
	// feature: in production those exercises never reach the DAG.
	typeTrajectory := func(name, typ string, muscles []string, duration int) {
		t.Run(name, func(t *testing.T) {
			req := baseRequest()
			req.WorkExercises = filterTypePool(integrationTypePool(t), typ, nil)
			req.Methodology = &strength
			req.Muscles = muscles
			req.Duration = duration
			req.Type = typ
			req.UserPrompt = "Strength session, " + typ + " exercises only, for " + strings.Join(muscles, ", ") + "."

			training, _ := run(t, req)

			assertWorkExercises(t, training, req.WorkExercises, func(ex model.Exercise) bool {
				return ex.Type == typ
			}, "training type "+typ)
		})
	}

	typeTrajectory("training type free_weights limits the work pool to free weights",
		"free_weights", []string{"chest", "back", "shoulders", "legs"}, 45)
	typeTrajectory("training type machines_cables limits the work pool to machines and cables",
		"machines_cables", []string{"chest", "back", "core", "legs"}, 45)
	typeTrajectory("training type bodyweight limits the work pool to bodyweight",
		"bodyweight", []string{"chest", "back", "legs"}, 45)
	typeTrajectory("training type bands limits the work pool to bands",
		"bands", []string{"chest", "back", "arms"}, 45)
	typeTrajectory("training type special limits the work pool to partner-assisted work",
		"special", []string{"core", "arms", "legs"}, 30)

	t.Run("default auto type picks a single type for the session", func(t *testing.T) {
		req := baseRequest()
		req.WorkExercises = integrationTypePool(t)
		req.Methodology = &strength
		req.Muscles = []string{"chest", "back", "legs"}
		req.Duration = 45
		req.UserPrompt = "Strength session for chest, back and legs."

		training, _ := run(t, req)

		// auto means the pick-type step chooses one Type and the
		// work pool holds exercises of that Type only: the session
		// never mixes modalities.
		byID := poolByID(req.WorkExercises)
		types := map[string]bool{}
		for id := range workExerciseIDs(training) {
			types[byID[id].Type] = true
		}
		if len(types) != 1 {
			t.Errorf("auto training uses types %v, want exactly one training type", types)
		}
	})

	t.Run("plyometric flag limits the work pool to plyometric exercises", func(t *testing.T) {
		req := baseRequest()
		req.WorkExercises = filterTypePool(integrationTypePool(t), "", []string{"plyometric"})
		req.Methodology = &strength
		req.Muscles = []string{"legs", "glutes", "core"}
		req.Duration = 30
		req.Flags = []string{"plyometric"}
		req.UserPrompt = "Explosive plyometric session for legs, glutes and core."

		training, _ := run(t, req)

		assertWorkExercises(t, training, req.WorkExercises, func(ex model.Exercise) bool {
			return hasFlag(ex, "plyometric")
		}, "flag plyometric")
	})

	// Short durations and the real catalog (spec 017 baseline): the
	// 14/12 production generations collapse at 20 minutes (coverage
	// 3-5/7, mean 4.25; Jev primaries at zero in 4/12; one
	// duration_mismatch rejection), but the launcher only ran 30-60
	// minute scenarios on a synthetic pool. These trajectories run
	// the complained-about durations and measure coverage on the
	// selection, where the ratified soft threshold applies. The
	// assertions are deliberately able to fail on the known
	// mechanisms M1 (primary at zero) and M5 (no primary at all):
	// a failure here is the test catching the known problem, not a
	// threshold to soften.
	fullBody := func(t *testing.T, duration, minCoverage int) (*model.Training, []model.ModelStep, TrainingGenerationRequest) {
		t.Helper()
		req := integrationFullBodyRequest(t, duration)
		training, steps := run(t, req)
		assertFullBodySelection(t, training, steps, req, minCoverage)
		return training, steps, req
	}

	t.Run("20 minute circuit full-body covers at least 5 of 7 groups in selection", func(t *testing.T) {
		training, _, req := fullBody(t, 20, 5)

		minExercises, maxExercises := exerciseCountBand(&circuit, req.Duration)
		if got := len(workExerciseIDs(training)); got < minExercises-2 || got > maxExercises+2 {
			t.Errorf("distinct work exercises = %d, want within [%d, %d] of the methodology density band",
				got, minExercises-2, maxExercises+2)
		}
	})

	t.Run("15 minute circuit keeps at least 3 of 7 groups and 3 distinct exercises", func(t *testing.T) {
		training, _, _ := fullBody(t, 15, 3)

		if got := len(workExerciseIDs(training)); got < 3 {
			t.Errorf("distinct work exercises = %d, want at least 3", got)
		}
	})

	t.Run("25 minute circuit covers at least 6 of 7 groups in selection", func(t *testing.T) {
		training, _, req := fullBody(t, 25, 6)

		minExercises, maxExercises := exerciseCountBand(&circuit, req.Duration)
		if got := len(workExerciseIDs(training)); got < minExercises-2 || got > maxExercises+2 {
			t.Errorf("distinct work exercises = %d, want within [%d, %d] of the methodology density band",
				got, minExercises-2, maxExercises+2)
		}
	})

	// Same durations on the real catalog: a deterministic 60-exercise
	// subset (bodyweight + dumbbell/bench/pull-up bar) covering all
	// seven groups under either Type the auto pick-type node can
	// choose. The request leaves the Type unset, so the pick-type
	// filtering runs exactly as in production; assertTrajectory
	// already grounds every programmed activity in the handed pool.
	realCatalogFullBody := func(t *testing.T, duration, minCoverage int) {
		t.Helper()
		req := integrationRealCatalogFullBodyRequest(t, duration)

		training, steps := run(t, req)
		assertFullBodySelection(t, training, steps, req, minCoverage)

		// grounding in the real pool, beyond the pool the request was
		// built from: no exercise outside the catalog subset.
		byID := poolByID(req.WorkExercises, req.WarmupExercises, req.CooldownExercises)
		for id := range workExerciseIDs(training) {
			if _, ok := byID[id]; !ok {
				t.Errorf("work exercise %q is not in the real catalog subset", id)
			}
		}
	}

	t.Run("real catalog 20 minute circuit covers at least 5 of 7 groups in selection", func(t *testing.T) {
		realCatalogFullBody(t, 20, 5)
	})

	t.Run("real catalog 25 minute circuit covers at least 6 of 7 groups in selection", func(t *testing.T) {
		realCatalogFullBody(t, 25, 6)
	})

	// Cycle 029 anti-duplicate cell: the prompt names one machine
	// movement by its machine name and by the descriptive name the
	// catalog deduplication removed. The session must serve the
	// movement once, never as two distinct primaries, and no work
	// exercise may repeat in the session.
	t.Run("machine movement named twice serves once", func(t *testing.T) {
		catalog := loadRealCatalog(t)
		stampEquipmentTraits(t, catalog)
		var machinePool []model.Exercise
		for _, ex := range catalog {
			if ex.IsMobility {
				continue
			}
			for _, equipment := range ex.Equipment {
				if equipment == "chest press machine" ||
					equipment == "lat pulldown machine" ||
					equipment == "leg press machine" ||
					equipment == "seated row machine" ||
					equipment == "shoulder press machine" ||
					equipment == "lying leg curl machine" {
					machinePool = append(machinePool, ex)
					break
				}
			}
		}
		if len(machinePool) < 6 {
			t.Fatalf("machine pool = %d exercises, want the dedicated stations", len(machinePool))
		}
		req := baseRequest()
		req.Methodology = &strength
		req.Duration = 45
		req.WorkExercises = machinePool
		req.EquipmentIDs = []string{"leverage machine"}
		req.UserPrompt = "Machine session: chest press machine and lever chest press, " +
			"lat pulldown machine, leg press machine and seated row machine."
		training, _ := run(t, req)
		counts := map[string]int{}
		for _, routine := range training.Routines {
			if routine.Type != "work" {
				continue
			}
			for _, block := range routine.Blocks {
				for _, activity := range block.Activities {
					counts[activity.ExerciseID]++
				}
			}
		}
		for id, count := range counts {
			if count > 1 {
				t.Errorf("work exercise %q served %d times in one session", id, count)
			}
		}
		if counts["chest-press-machine"] != 1 {
			t.Errorf("chest-press-machine served %d times, want exactly once (counts %v)",
				counts["chest-press-machine"], counts)
		}
	})
}
