package actor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/streambinder/vigor/lifecycle/profiles"
)

func profile(t *testing.T, id string) profiles.Profile {
	t.Helper()
	p, ok := profiles.ByID(id)
	if !ok {
		t.Fatalf("profile %s missing", id)
	}
	return p
}

func validPlan() WeekPlan {
	plan := WeekPlan{Days: make([]DayIntention, 7)}
	for i := range plan.Days {
		plan.Days[i] = DayIntention{Action: "rest", Event: "none"}
	}
	plan.Days[0] = DayIntention{
		Action: "train", Gym: "full-gym", DurationMin: 45,
		Muscles: []string{"chest"}, Event: "none",
	}
	return plan
}

func TestValidatePlan(t *testing.T) {
	if err := Validate(validPlan(), Vocabulary{}); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*WeekPlan)
	}{
		{"six days", func(p *WeekPlan) { p.Days = p.Days[:6] }},
		{"action", func(p *WeekPlan) { p.Days[0].Action = "nap" }},
		{"event", func(p *WeekPlan) { p.Days[0].Event = "meteor" }},
		{"gym", func(p *WeekPlan) { p.Days[0].Gym = "moon" }},
		{"duration high", func(p *WeekPlan) { p.Days[0].DurationMin = 300 }},
		{"duration negative", func(p *WeekPlan) { p.Days[0].DurationMin = -5 }},
		{"train no duration", func(p *WeekPlan) { p.Days[0].DurationMin = 0 }},
		{"muscle", func(p *WeekPlan) { p.Days[0].Muscles = []string{"ego"} }},
	}
	for _, tc := range cases {
		plan := validPlan()
		tc.mutate(&plan)
		if err := Validate(plan, Vocabulary{}); err == nil {
			t.Errorf("%s: Validate accepted", tc.name)
		}
	}
}

func TestStubDeterministicAndShaped(t *testing.T) {
	stub := NewStub(42)
	if stub.Name() != "stub" {
		t.Errorf("Name = %q", stub.Name())
	}
	for _, p := range profiles.All() {
		req := Request{Profile: p, WeekStart: "2027-01-04"}
		first, err := stub.PlanWeek(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		second, err := stub.PlanWeek(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		a, _ := json.Marshal(first)
		b, _ := json.Marshal(second)
		if string(a) != string(b) {
			t.Errorf("%s: stub not deterministic", p.ID)
		}
		trains := 0
		for _, day := range first.Days {
			if day.Action != "train" {
				continue
			}
			trains++
			if day.Gym != p.Gyms[p.DefaultGym].Bundle {
				t.Errorf("%s: gym %q, want default %q", p.ID, day.Gym, p.Gyms[p.DefaultGym].Bundle)
			}
			if day.DurationMin < p.DurationMin || day.DurationMin > p.DurationMax {
				t.Errorf("%s: duration %d outside %d-%d", p.ID, day.DurationMin, p.DurationMin, p.DurationMax)
			}
			if day.Prompt == "" {
				t.Errorf("%s: empty prompt", p.ID)
			}
		}
		want := int(p.IntendedPerWeek + 0.5)
		if trains != want {
			t.Errorf("%s: %d train days, want %d", p.ID, trains, want)
		}
	}
}

func TestStubReactsToCircumstances(t *testing.T) {
	stub := NewStub(7)
	p := profile(t, "experienced-hypertrophy-posture") // 4 sessions/week
	count := func(plan WeekPlan, action string) int {
		n := 0
		for _, day := range plan.Days {
			if day.Action == action {
				n++
			}
		}
		return n
	}
	ill, err := stub.PlanWeek(context.Background(), Request{
		Profile: p, WeekStart: "2027-01-04",
		Circumstances: []string{"Illness since Monday"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if count(ill, "train") != 2 || count(ill, "illness") != 2 {
		t.Errorf("illness week: %+v", ill.Days)
	}
	hurt, err := stub.PlanWeek(context.Background(), Request{
		Profile: p, WeekStart: "2027-01-04",
		Circumstances: []string{"shoulder injury flared"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if count(hurt, "train") != 2 || count(hurt, "pain") != 2 {
		t.Errorf("injury week: %+v", hurt.Days)
	}
	// "still sore" must not read as illness.
	sore, err := stub.PlanWeek(context.Background(), Request{
		Profile: p, WeekStart: "2027-01-04",
		Circumstances: []string{"still sore from last session"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if count(sore, "train") != 4 {
		t.Errorf("sore week trains: %+v", sore.Days)
	}
	if _, err := stub.PlanWeek(context.Background(), Request{
		Profile: profiles.Profile{ID: "broken"}, WeekStart: "2027-01-04",
	}); err == nil {
		t.Error("stub accepted profile without gyms")
	}
}

func TestPromptExcludesLatentValues(t *testing.T) {
	p := profile(t, "experienced-hypertrophy-posture")
	p.Capacity = [7]float64{97.31, 96.32, 95.33, 94.34, 93.35, 92.36, 91.37}
	p.Adherence = 0.12345
	p.EventIllness = 7.6543
	p.HRVMean = 123.45
	readiness := 61
	prompt := buildPrompt(Request{
		Profile: p, WeekStart: "2027-01-04",
		Diary: []string{"trained Monday"}, Sensations: []string{"legs sore"},
		Readiness: &readiness, Circumstances: []string{"work travel Thursday"},
	})
	for _, latent := range []string{"97.31", "0.12345", "7.6543", "123.45", "capacity", "adherence"} {
		if strings.Contains(prompt, latent) {
			t.Errorf("prompt leaks latent %q", latent)
		}
	}
	for _, visible := range []string{
		"Marco", "hypertrophy", "full-gym", "Readiness today: 61/100",
		"trained Monday", "legs sore", "work travel Thursday", "Brief:",
	} {
		if !strings.Contains(prompt, visible) {
			t.Errorf("prompt missing visible %q", visible)
		}
	}
	// Injury with and without years, plan and partner lines.
	giulia := profile(t, "plan-user")
	planPrompt := buildPrompt(Request{Profile: giulia, WeekStart: "2027-01-04"})
	if !strings.Contains(planPrompt, "trainer plan") ||
		!strings.Contains(planPrompt, "partner") {
		t.Errorf("plan prompt missing plan/partner: %s", planPrompt)
	}
	lucia := profile(t, "woman-returning")
	if !strings.Contains(buildPrompt(Request{Profile: lucia}), "wrist sprain, 2 years ago") {
		t.Error("prompt missing dated injury")
	}
	jonas := profile(t, "advanced-strength-plateau")
	if !strings.Contains(buildPrompt(Request{Profile: jonas}), "old shoulder irritation") {
		t.Error("prompt missing undated injury")
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("LIFECYCLE_ACTOR_ENDPOINT", "")
	t.Setenv("LIFECYCLE_ACTOR_MODEL", "")
	t.Setenv("LIFECYCLE_ACTOR_TOKEN", "")
	_, err := ConfigFromEnv()
	if err == nil {
		t.Fatal("ConfigFromEnv accepted empty env")
	}
	for _, name := range []string{
		"LIFECYCLE_ACTOR_ENDPOINT", "LIFECYCLE_ACTOR_TOKEN",
	} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not name %s: %v", name, err)
		}
	}
	t.Setenv("LIFECYCLE_ACTOR_ENDPOINT", "http://localhost:8000")
	t.Setenv("LIFECYCLE_ACTOR_MODEL", "")
	t.Setenv("LIFECYCLE_ACTOR_TOKEN", "secret")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != "vigor_actor" || NewProvider(cfg).Name() != "provider:vigor_actor" {
		t.Errorf("cfg/name: %+v %q", cfg, NewProvider(cfg).Name())
	}
}

// responsesServer replies on the Responses surface with the
// given contents in order, repeating the last. It records
// every request input, so correction prompts stay checkable.
func responsesServer(t *testing.T, contents []string, calls *atomic.Int32, inputs *[]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		var req struct {
			Model           string  `json:"model"`
			Instructions    string  `json:"instructions"`
			Input           string  `json:"input"`
			Store           *bool   `json:"store"`
			Conversation    *string `json:"conversation"`
			Temperature     float64 `json:"temperature"`
			MaxOutputTokens int     `json:"max_output_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if req.Model != "actor" || req.Instructions == "" || req.Input == "" {
			t.Errorf("request: %+v", req)
		}
		if req.Store == nil || *req.Store || req.Conversation != nil {
			t.Errorf("single query store/conversation: %+v", req)
		}
		if req.Temperature != 0.8 || req.MaxOutputTokens != 4000 {
			t.Errorf("temperature/max_output_tokens = %v/%d, want 0.8/4000",
				req.Temperature, req.MaxOutputTokens)
		}
		if inputs != nil {
			*inputs = append(*inputs, req.Input)
		}
		n := int(calls.Add(1)) - 1
		if n >= len(contents) {
			n = len(contents) - 1
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"resp_1","object":"response","created_at":0,"status":"completed","model":"actor",`+
			`"output":[{"type":"message","id":"msg_1","role":"assistant","status":"completed",`+
			`"content":[{"type":"output_text","text":%s,"annotations":[]}]}],`+
			`"usage":{"input_tokens":10,"output_tokens":20,"total_tokens":30}}`,
			mustJSON(t, contents[n]))
	}))
}

func mustJSON(t *testing.T, s string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func planJSON(t *testing.T) string {
	t.Helper()
	raw, err := json.Marshal(validPlan())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestProviderPlanWeek(t *testing.T) {
	p := profile(t, "young-novice")
	req := Request{Profile: p, WeekStart: "2027-01-04"}

	var calls atomic.Int32
	srv := responsesServer(t, []string{"```json\n" + planJSON(t) + "\n```"}, &calls, nil)
	defer srv.Close()
	provider := NewProvider(Config{Endpoint: srv.URL + "/", Model: "actor", Token: "secret"})
	plan, err := provider.PlanWeek(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Days) != 7 || calls.Load() != 1 {
		t.Errorf("plan/calls: %d days, %d calls", len(plan.Days), calls.Load())
	}
}

func TestProviderCorrectionThenSuccess(t *testing.T) {
	p := profile(t, "young-novice")
	var calls atomic.Int32
	var inputs []string
	srv := responsesServer(t, []string{`{"days":[]}`, planJSON(t)}, &calls, &inputs)
	defer srv.Close()
	provider := NewProvider(Config{Endpoint: srv.URL, Model: "actor", Token: "secret"})
	plan, err := provider.PlanWeek(context.Background(),
		Request{Profile: p, WeekStart: "2027-01-04"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Days) != 7 || calls.Load() != 2 {
		t.Errorf("plan/calls: %d days, %d calls", len(plan.Days), calls.Load())
	}
	// The stateless correction carries the original prompt,
	// the invalid reply and the named schema error.
	if len(inputs) != 2 || !strings.Contains(inputs[1], "Plan the week starting 2027-01-04") ||
		!strings.Contains(inputs[1], `{"days":[]}`) ||
		!strings.Contains(inputs[1], "week plan has 0 days") {
		t.Errorf("correction input: %q", inputs)
	}
}

func TestProviderFailsLoudAfterCorrections(t *testing.T) {
	p := profile(t, "young-novice")
	var calls atomic.Int32
	srv := responsesServer(t, []string{"not json at all"}, &calls, nil)
	defer srv.Close()
	provider := NewProvider(Config{Endpoint: srv.URL, Model: "actor", Token: "secret"})
	_, err := provider.PlanWeek(context.Background(),
		Request{Profile: p, WeekStart: "2027-01-04"})
	if err == nil || !strings.Contains(err.Error(), "2 correction attempts") {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3 (initial + 2 corrections)", calls.Load())
	}
}

func TestProviderTransportErrors(t *testing.T) {
	p := profile(t, "young-novice")
	req := Request{Profile: p, WeekStart: "2027-01-04"}

	// A status error on both surfaces fails loud with the
	// status. The handler answers every route, so the
	// Responses attempt and the completions fallback both
	// fail.
	status := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "boom", http.StatusBadRequest)
		}))
	defer status.Close()
	provider := NewProvider(Config{Endpoint: status.URL, Model: "actor", Token: "secret"})
	if _, err := provider.PlanWeek(context.Background(), req); err == nil ||
		!strings.Contains(err.Error(), "400") {
		t.Errorf("status err = %v", err)
	}

	garbage := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, "not json")
		}))
	defer garbage.Close()
	provider = NewProvider(Config{Endpoint: garbage.URL, Model: "actor", Token: "secret"})
	if _, err := provider.PlanWeek(context.Background(), req); err == nil {
		t.Error("garbage response accepted")
	}

	// No output on Responses degrades to completions, whose
	// empty choices fail loud: the fallback inherits.
	empty := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"choices":[]}`)
		}))
	defer empty.Close()
	provider = NewProvider(Config{Endpoint: empty.URL, Model: "actor", Token: "secret"})
	if _, err := provider.PlanWeek(context.Background(), req); err == nil ||
		!strings.Contains(err.Error(), "no choices") {
		t.Errorf("empty err = %v", err)
	}

	// Unreachable endpoint and unparsable endpoint URL.
	provider = NewProvider(Config{Endpoint: "http://127.0.0.1:1", Model: "actor", Token: "secret"})
	if _, err := provider.PlanWeek(context.Background(), req); err == nil {
		t.Error("unreachable endpoint accepted")
	}
	provider = NewProvider(Config{Endpoint: "://bad url", Model: "actor", Token: "secret"})
	if _, err := provider.PlanWeek(context.Background(), req); err == nil {
		t.Error("bad endpoint URL accepted")
	}
}

func TestParsePlanFences(t *testing.T) {
	raw := planJSON(t)
	for _, content := range []string{raw, "```\n" + raw + "\n```", "  " + raw + "  "} {
		if _, err := parsePlan(content, Vocabulary{}); err != nil {
			t.Errorf("parsePlan(%q...): %v", content[:10], err)
		}
	}
	if _, err := parsePlan(`{"days":[]}`, Vocabulary{}); err == nil {
		t.Error("parsePlan accepted empty week")
	}
}
