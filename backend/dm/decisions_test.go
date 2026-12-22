package dm

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Regression suite for the generic Decisions provider (owner rule
// 22/12/2026: armed tests land with the feature). The contract under
// test is the Limen/OpenRouter Decisions shape: POST /v1/decisions,
// {model, state, questions} in, {id, model, answers, usage} out,
// OpenAI-shaped errors.

const decisionsTestResponse = `{
	"id": "dec_test",
	"model": "judge",
	"answers": {
		"urgent_0": {"type": "noul", "noul": 0.92},
		"team_1": {"type": "choice", "choice": "technical", "confidence": 0.8, "probabilities": {"billing": 0.1, "technical": 0.8, "sales": 0.1}},
		"severity_2": {"type": "score", "score": 2.7, "confidence": 0.6, "legend": {"0": "No impact", "1": "Minor", "2": "Major", "3": "Critical"}, "probabilities": {"0": 0.05, "1": 0.15, "2": 0.35, "3": 0.45}}
	},
	"usage": {"input_tokens": 451, "output_tokens": 0, "cost": 0}
}`

func TestDecisionsDecide(t *testing.T) {
	var gotAuth, gotPath string
	var gotReq struct {
		Model     string          `json:"model"`
		State     string          `json:"state"`
		Questions json.RawMessage `json:"questions"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Errorf("decoding request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(decisionsTestResponse))
	}))
	defer srv.Close()

	client, err := NewDecisions(DecisionsConfig{
		Endpoint: srv.URL + "/",
		Model:    "judge",
		Token:    "dm-token",
	})
	if err != nil {
		t.Fatalf("NewDecisions: %v", err)
	}
	res, err := client.Decide(context.Background(), "Checkout is failing for everyone.", testQuestions())
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if gotPath != "/v1/decisions" {
		t.Errorf("path = %q, want /v1/decisions", gotPath)
	}
	if gotAuth != "Bearer dm-token" {
		t.Errorf("Authorization = %q, want Bearer dm-token", gotAuth)
	}
	if gotReq.Model != "judge" || gotReq.State != "Checkout is failing for everyone." {
		t.Errorf("request model/state = %q/%q", gotReq.Model, gotReq.State)
	}
	var wireQuestions map[string]struct {
		Type         string          `json:"type"`
		Instructions string          `json:"instructions"`
		Criteria     json.RawMessage `json:"criteria"`
	}
	if err := json.Unmarshal(gotReq.Questions, &wireQuestions); err != nil {
		t.Fatalf("unmarshalling request questions: %v", err)
	}
	for key := range wireQuestions {
		if key != "urgent_0" && key != "team_1" && key != "severity_2" {
			t.Errorf("wire question key = %q, want sanitized portable keys", key)
		}
	}
	var choiceCriteria map[string]*string
	if err := json.Unmarshal(wireQuestions["team_1"].Criteria, &choiceCriteria); err != nil {
		t.Fatalf("choice criteria must be an object: %v", err)
	}
	if choiceCriteria["technical"] == nil || *choiceCriteria["technical"] != "Outages, errors, and configuration" {
		t.Errorf("choice criteria = %v", choiceCriteria)
	}
	var scoreCriteria []string
	if err := json.Unmarshal(wireQuestions["severity_2"].Criteria, &scoreCriteria); err != nil {
		t.Fatalf("score criteria must be an array: %v", err)
	}
	if len(scoreCriteria) != 4 || scoreCriteria[3] != "Critical" {
		t.Errorf("score criteria = %v", scoreCriteria)
	}
	if res.Model != "judge" || res.RequestID != "dec_test" {
		t.Errorf("result model/id = %q/%q", res.Model, res.RequestID)
	}
	if got := res.Answers["urgent"].Noul; math.Abs(got-0.92) > 1e-9 {
		t.Errorf("urgent noul = %v, want 0.92", got)
	}
	if team := res.Answers["team"]; team.Choice != "technical" || team.Probabilities["technical"] != 0.8 {
		t.Errorf("team answer = %+v", team)
	}
	severity := res.Answers["severity"]
	if severity.Score != 2.7 || severity.Probabilities["Critical"] != 0.45 {
		t.Errorf("severity answer = %+v", severity)
	}
	if res.Usage.InputTokens != 451 || res.Usage.Cost != 0 {
		t.Errorf("usage = %+v, want 451 tokens at zero cost", res.Usage)
	}
}

func TestDecisionsModelOmittedAndNoToken(t *testing.T) {
	var gotAuth string
	var gotBody map[string]json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(decisionsTestResponse))
	}))
	defer srv.Close()

	client, err := NewDecisions(DecisionsConfig{Endpoint: srv.URL})
	if err != nil {
		t.Fatalf("NewDecisions: %v", err)
	}
	if _, err := client.Decide(context.Background(), "state", testQuestions()); err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if _, present := gotBody["model"]; present {
		t.Errorf("model field sent although unconfigured: %s", gotBody["model"])
	}
	if gotAuth != "" {
		t.Errorf("Authorization = %q, want none without a token", gotAuth)
	}
}

func TestDecisionsRetriesTransientThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":{"message":"upstream","code":"backend_error"}}`))
			return
		}
		_, _ = w.Write([]byte(decisionsTestResponse))
	}))
	defer srv.Close()

	client, err := NewDecisions(DecisionsConfig{Endpoint: srv.URL, Model: "judge"})
	if err != nil {
		t.Fatalf("NewDecisions: %v", err)
	}
	client.backoff = time.Millisecond
	if _, err := client.Decide(context.Background(), "state", testQuestions()); err != nil {
		t.Fatalf("Decide after transient failures: %v", err)
	}
	if got := calls.Load(); got != 3 {
		t.Errorf("calls = %d, want 3 (initial plus two retries)", got)
	}
}

func TestDecisionsRateLimitedAfterRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"slow down","code":"rate_limited"}}`))
	}))
	defer srv.Close()

	client, err := NewDecisions(DecisionsConfig{Endpoint: srv.URL, Model: "judge"})
	if err != nil {
		t.Fatalf("NewDecisions: %v", err)
	}
	client.backoff = time.Millisecond
	_, err = client.Decide(context.Background(), "state", testQuestions())
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if got := calls.Load(); got != 3 {
		t.Errorf("calls = %d, want 3", got)
	}
}

func TestDecisionsForbiddenFailsNamedWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"message":"model out of scope","code":"model_not_allowed"}}`))
	}))
	defer srv.Close()

	client, err := NewDecisions(DecisionsConfig{Endpoint: srv.URL, Model: "judge", Token: "dm-token"})
	if err != nil {
		t.Fatalf("NewDecisions: %v", err)
	}
	client.backoff = time.Millisecond
	_, err = client.Decide(context.Background(), "state", testQuestions())
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "model_not_allowed") {
		t.Fatalf("err = %v, want ErrUnavailable naming the provider code", err)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("calls = %d, want 1: a 403 is not transient", got)
	}
}

func TestDecisionsInvalidAnswersFailClosed(t *testing.T) {
	cases := map[string]string{
		"missing answer":   `{"model":"judge","answers":{"urgent_0":{"type":"noul","noul":0.5}},"usage":{"input_tokens":1}}`,
		"type mismatch":    `{"model":"judge","answers":{"urgent_0":{"type":"choice","choice":"x","probabilities":{"x":1}},"team_1":{"type":"choice","choice":"technical","probabilities":{"technical":1}},"severity_2":{"type":"score","score":1}},"usage":{"input_tokens":1}}`,
		"noul missing":     `{"model":"judge","answers":{"urgent_0":{"type":"noul"},"team_1":{"type":"choice","choice":"technical","probabilities":{"technical":1}},"severity_2":{"type":"score","score":1}},"usage":{"input_tokens":1}}`,
		"score missing":    `{"model":"judge","answers":{"urgent_0":{"type":"noul","noul":0.5},"team_1":{"type":"choice","choice":"technical","probabilities":{"technical":1}},"severity_2":{"type":"score"}},"usage":{"input_tokens":1}}`,
		"undeclared level": `{"model":"judge","answers":{"urgent_0":{"type":"noul","noul":0.5},"team_1":{"type":"choice","choice":"technical","probabilities":{"technical":1}},"severity_2":{"type":"score","score":1,"probabilities":{"9":1}}},"usage":{"input_tokens":1}}`,
		"not json":         `prose, not a decision`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			client, err := NewDecisions(DecisionsConfig{Endpoint: srv.URL, Model: "judge"})
			if err != nil {
				t.Fatalf("NewDecisions: %v", err)
			}
			if _, err := client.Decide(context.Background(), "state", testQuestions()); err == nil {
				t.Fatalf("Decide succeeded on %s, want a named failure with no partial answers", name)
			}
		})
	}
}

func TestNewFromEnvSelectsGenericProvider(t *testing.T) {
	t.Setenv("DM_ENDPOINT", "https://decisions.example.invalid")
	t.Setenv("DM_MODEL", "judge")
	t.Setenv("DM_TOKEN", "dm-token")
	t.Setenv("DM_TIMEOUT_SECONDS", "30")
	t.Setenv("DM_PRICE_PER_M_INPUT", "")
	t.Setenv("OPENROUTER_API_KEY", "")
	client, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv: %v", err)
	}
	generic, ok := client.(*DecisionsClient)
	if !ok {
		t.Fatalf("client = %T, want *DecisionsClient", client)
	}
	if generic.endpoint != "https://decisions.example.invalid" || generic.model != "judge" ||
		generic.token != "dm-token" || generic.timeout != 30*time.Second {
		t.Errorf("generic config = %+v", generic)
	}
}

func TestNewFromEnvDefaultsToOpenRouterJev(t *testing.T) {
	t.Setenv("DM_ENDPOINT", "")
	t.Setenv("DM_BASE_URL", "")
	t.Setenv("DM_MODEL", "")
	t.Setenv("DM_PRICE_PER_M_INPUT", "")
	t.Setenv("OPENROUTER_API_KEY", "env-key")
	client, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv: %v", err)
	}
	typesafe, ok := client.(*TypeSafeClient)
	if !ok {
		t.Fatalf("client = %T, want *TypeSafeClient", client)
	}
	if typesafe.model != defaultModel {
		t.Errorf("model = %q, want default %q", typesafe.model, defaultModel)
	}
}

func TestNewFromEnvRejectsBadGenericConfig(t *testing.T) {
	t.Setenv("DM_ENDPOINT", "https://decisions.example.invalid")
	t.Setenv("DM_TIMEOUT_SECONDS", "soon")
	if _, err := NewFromEnv(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable for DM_TIMEOUT_SECONDS", err)
	}
	t.Setenv("DM_TIMEOUT_SECONDS", "")
	t.Setenv("DM_PRICE_PER_M_INPUT", "free-ish")
	if _, err := NewFromEnv(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable for DM_PRICE_PER_M_INPUT", err)
	}
	if _, err := NewDecisions(DecisionsConfig{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable for empty endpoint", err)
	}
}
