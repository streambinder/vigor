package llm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/streambinder/vigor/model"
)

// testToken is a fixed fake string. It never matches a real key.
const testToken = "test-token-009"

// TestNewOpenAIProviderQuery pins cycle 063: a provider built
// outside the pool answers one single query on the Responses
// surface with store:false and no conversation, inherits the
// chat completions fallback on a Responses error, and sends
// the placeholder key when the configuration carries no token.
func TestNewOpenAIProviderQuery(t *testing.T) {
	opts := QueryOptions{Temperature: 0.8, MaxTokens: 4000, Timeout: 10 * time.Second}
	prompt := model.LLMPrompt{System: "system prompt", User: "user prompt"}

	t.Run("responses primary single query", func(t *testing.T) {
		fake := &fakeUpstream{}
		server := httptest.NewServer(fake.handler())
		defer server.Close()
		provider := NewOpenAIProvider(ProviderConfig{
			Endpoint: server.URL + "/", Model: "stub", Token: testToken,
		})
		step, err := provider.Query(context.Background(), prompt, opts)
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if step.Output != "hi" || step.Model != "stub" {
			t.Fatalf("step = %+v, want output hi on model stub", step)
		}
		creates, responses, completions, deletes := fake.counts()
		if creates != 0 || responses != 1 || completions != 0 || deletes != 0 {
			t.Fatalf("counts creates=%d responses=%d completions=%d deletes=%d, want 0/1/0/0",
				creates, responses, completions, deletes)
		}
		body := fake.responseBodies[0]
		if body["store"] != false {
			t.Errorf("store = %v, want false", body["store"])
		}
		if _, ok := body["conversation"]; ok {
			t.Errorf("conversation present in single query: %v", body)
		}
		if body["model"] != "stub" || body["instructions"] != "system prompt" ||
			body["input"] != "user prompt" {
			t.Errorf("body = %v", body)
		}
		if body["temperature"] != 0.8 || body["max_output_tokens"] != float64(4000) {
			t.Errorf("temperature/max_output_tokens = %v/%v, want 0.8/4000",
				body["temperature"], body["max_output_tokens"])
		}
	})

	t.Run("responses error falls back to completions", func(t *testing.T) {
		fake := &fakeUpstream{responseStatus: http.StatusBadRequest}
		server := httptest.NewServer(fake.handler())
		defer server.Close()
		provider := NewOpenAIProvider(ProviderConfig{
			Endpoint: server.URL, Model: "stub", Token: testToken,
		})
		step, err := provider.Query(context.Background(), prompt, opts)
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if step.Output != "fallback" {
			t.Fatalf("Output = %q, want fallback", step.Output)
		}
		_, responses, completions, _ := fake.counts()
		if responses != 1 || completions != 1 {
			t.Fatalf("responses=%d completions=%d, want 1/1", responses, completions)
		}
	})

	t.Run("empty token sends the placeholder key", func(t *testing.T) {
		var got string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fakeResponseBody))
		}))
		defer server.Close()
		provider := NewOpenAIProvider(ProviderConfig{
			Endpoint: server.URL, Model: "stub",
		})
		if _, err := provider.Query(context.Background(), prompt, opts); err != nil {
			t.Fatalf("Query: %v", err)
		}
		if got != "Bearer NO_KEY" {
			t.Fatalf("Authorization = %q, want Bearer NO_KEY", got)
		}
	})
}

// TestOpenAIQueryRecordsLatencyAndCost pins cycle 014: latency is
// measured client-side on every path, and an absent cost is 0 by
// decision, not by missing data.
func TestOpenAIQueryRecordsLatencyAndCost(t *testing.T) {
	// completionBody renders a stub chat.completion; cost is omitted
	// unless given, so the no-cost case exercises the fallback.
	completionBody := func(finishReason, cost string) string {
		usage := `"usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30`
		if cost != "" {
			usage += `,"cost":` + cost
		}
		usage += `}`
		return `{"id":"stub","object":"chat.completion","created":0,"model":"stub",` +
			`"choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"` + finishReason + `"}],` +
			usage + `}`
	}
	newStub := func(t *testing.T, status int, body string) *httptest.Server {
		t.Helper()
		// the sleep makes LatencyMs > 0 deterministic: without it a
		// sub-millisecond local round trip could truncate to 0 ms.
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(5 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}
	newLLM := func(server *httptest.Server) *OpenAI {
		return &OpenAI{provider: "openai", model: "stub", client: openAIClient(server.URL, testToken)}
	}
	opts := queryOpts{temperature: 0.3, maxTokens: 100, timeout: 10 * time.Second}
	prompt := model.LLMPrompt{System: "s", User: "u"}

	t.Run("no cost records zero cost and latency", func(t *testing.T) {
		server := newStub(t, http.StatusOK, completionBody("stop", ""))
		defer server.Close()
		step, err := newLLM(server).query(prompt, opts)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if step.Usage.Cost != 0 {
			t.Fatalf("Cost = %v, want 0", step.Usage.Cost)
		}
		if step.LatencyMs <= 0 {
			t.Fatalf("LatencyMs = %d, want > 0", step.LatencyMs)
		}
	})

	t.Run("present cost is recorded", func(t *testing.T) {
		server := newStub(t, http.StatusOK, completionBody("stop", "0.002"))
		defer server.Close()
		step, err := newLLM(server).query(prompt, opts)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if step.Usage.Cost != 0.002 {
			t.Fatalf("Cost = %v, want 0.002", step.Usage.Cost)
		}
		if step.LatencyMs <= 0 {
			t.Fatalf("LatencyMs = %d, want > 0", step.LatencyMs)
		}
	})

	t.Run("request error still records latency", func(t *testing.T) {
		server := newStub(t, http.StatusInternalServerError, `{"error":{"message":"boom"}}`)
		defer server.Close()
		step, err := newLLM(server).query(prompt, opts)
		if err == nil {
			t.Fatalf("query: want error, got nil")
		}
		if step.LatencyMs <= 0 {
			t.Fatalf("LatencyMs = %d, want > 0", step.LatencyMs)
		}
	})

	t.Run("truncation still records latency", func(t *testing.T) {
		server := newStub(t, http.StatusOK, completionBody("length", ""))
		defer server.Close()
		step, err := newLLM(server).query(prompt, opts)
		if !errors.Is(err, ErrLLMTruncated) {
			t.Fatalf("query error = %v, want ErrLLMTruncated", err)
		}
		if step.LatencyMs <= 0 {
			t.Fatalf("LatencyMs = %d, want > 0", step.LatencyMs)
		}
	})

	t.Run("latency includes semaphore queue wait", func(t *testing.T) {
		prevSem := inferenceSem
		inferenceSem = make(chan struct{}, 1)
		t.Cleanup(func() { inferenceSem = prevSem })

		server := newStub(t, http.StatusOK, completionBody("stop", ""))
		defer server.Close()
		llm := newLLM(server)

		inferenceSem <- struct{}{}
		type result struct {
			step model.LLMStep
			err  error
		}
		done := make(chan result, 1)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			step, err := llm.query(prompt, opts)
			done <- result{step, err}
		}()
		time.Sleep(20 * time.Millisecond)
		<-inferenceSem
		res := <-done
		wg.Wait()
		if res.err != nil {
			t.Fatalf("query: %v", res.err)
		}
		if res.step.LatencyMs < 15 {
			t.Fatalf("LatencyMs = %d, want >= 15 (20 ms queue wait)", res.step.LatencyMs)
		}
	})
}

// TestOpenAIQueryRetriesTransientFailures pins the pinned client
// retry on the primary Responses surface: a call that fails twice
// with a transient status and then succeeds costs three attempts.
// a call that never succeeds exhausts three Responses attempts and
// three fallback completions attempts. a non-retryable 4xx is
// never retried on either surface.
func TestOpenAIQueryRetriesTransientFailures(t *testing.T) {
	completionBody := fakeResponseBody
	opts := queryOpts{temperature: 0.3, maxTokens: 100, timeout: 10 * time.Second}
	prompt := model.LLMPrompt{System: "s", User: "u"}

	t.Run("two failures then success", func(t *testing.T) {
		var attempts atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) < 3 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(completionBody))
		}))
		defer server.Close()
		llm := &OpenAI{provider: "openai", model: "stub", client: openAIClient(server.URL, testToken)}
		step, err := llm.query(prompt, opts)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if step.Output != "hi" {
			t.Fatalf("Output = %q, want hi", step.Output)
		}
		if attempts.Load() != 3 {
			t.Errorf("attempts = %d, want 3", attempts.Load())
		}
	})

	t.Run("exhaustion returns error after both surfaces", func(t *testing.T) {
		var attempts atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
		}))
		defer server.Close()
		llm := &OpenAI{provider: "openai", model: "stub", client: openAIClient(server.URL, testToken)}
		if _, err := llm.query(prompt, opts); err == nil {
			t.Fatal("query: want error, got nil")
		}
		if attempts.Load() != 6 {
			t.Errorf("attempts = %d, want 6", attempts.Load())
		}
	})

	t.Run("non-retryable status is not retried", func(t *testing.T) {
		var attempts atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"bad request"}}`))
		}))
		defer server.Close()
		llm := &OpenAI{provider: "openai", model: "stub", client: openAIClient(server.URL, testToken)}
		if _, err := llm.query(prompt, opts); err == nil {
			t.Fatal("query: want error, got nil")
		}
		if attempts.Load() != 2 {
			t.Errorf("attempts = %d, want 2", attempts.Load())
		}
	})
}

// TestOpenAIClientSendsAPIKey checks the wire, not only the helper:
// the key the client sends is the key the server receives.
func TestOpenAIClientSendsAPIKey(t *testing.T) {
	cases := []struct {
		name string
		key  string
		want string
	}{
		{"token", testToken, "Bearer " + testToken},
		{"fallback", "NO_KEY", "Bearer NO_KEY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"stub","object":"chat.completion","created":0,"model":"stub",` +
					`"choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],` +
					`"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
			}))
			defer server.Close()

			client := openAIClient(server.URL, tc.key)
			_, err := client.Chat.Completions.New(context.Background(), openai.ChatCompletionNewParams{
				Model:    "stub",
				Messages: []openai.ChatCompletionMessageParamUnion{openai.UserMessage("hi")},
			})
			if err != nil {
				t.Fatalf("completions: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Authorization = %q, want %q", got, tc.want)
			}
		})
	}
}
