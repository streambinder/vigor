package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/model"
)

// fakeUpstream records every request by route and answers
// with the standard shapes. status overrides per route
// drive the failure cases.
type fakeUpstream struct {
	mu             sync.Mutex
	creates        int
	responses      int
	completions    int
	deletes        int
	createBodies   []map[string]any
	responseBodies []map[string]any
	createStatus   int
	responseStatus int
	responseBody   string
}

const fakeResponseBody = `{"id":"resp_1","object":"response","created_at":0,"status":"completed","model":"stub",` +
	`"output":[{"type":"message","id":"msg_1","role":"assistant","status":"completed",` +
	`"content":[{"type":"output_text","text":"hi","annotations":[]}]}],` +
	`"usage":{"input_tokens":10,"input_tokens_details":{"cached_tokens":3},` +
	`"output_tokens":20,"output_tokens_details":{"reasoning_tokens":5},"total_tokens":30,"cost":0.001}}`

const fakeCompletionBody = `{"id":"stub","object":"chat.completion","created":0,"model":"stub",` +
	`"choices":[{"index":0,"message":{"role":"assistant","content":"fallback"},"finish_reason":"stop"}],` +
	`"usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30}}`

func (f *fakeUpstream) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/conversations":
			f.creates++
			f.createBodies = append(f.createBodies, decoded)
			if f.createStatus != 0 {
				w.WriteHeader(f.createStatus)
				_, _ = w.Write([]byte(`{"error":{"message":"no conversations"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"conv_test","object":"conversation","created_at":0,"metadata":{}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/conversations/conv_test":
			f.deletes++
			_, _ = w.Write([]byte(`{"id":"conv_test","object":"conversation","deleted":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/responses":
			f.responses++
			f.responseBodies = append(f.responseBodies, decoded)
			if f.responseStatus != 0 {
				w.WriteHeader(f.responseStatus)
				_, _ = w.Write([]byte(`{"error":{"message":"turn failed"}}`))
				return
			}
			if f.responseBody != "" {
				_, _ = w.Write([]byte(f.responseBody))
				return
			}
			_, _ = w.Write([]byte(fakeResponseBody))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
			f.completions++
			_, _ = w.Write([]byte(fakeCompletionBody))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"message":"unknown route"}}`))
		}
	})
}

func (f *fakeUpstream) counts() (creates, responses, completions, deletes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates, f.responses, f.completions, f.deletes
}

func newFakeLLM(t *testing.T, fake *fakeUpstream, provider, modelName string) *OpenAI {
	t.Helper()
	server := httptest.NewServer(fake.handler())
	t.Cleanup(server.Close)
	return &OpenAI{provider: provider, model: modelName, client: openAIClient(server.URL, testToken)}
}

var fakePrompt = model.LLMPrompt{System: "system prompt", User: "user prompt"}

func fakeOpts(conversation *GenerationConversation) queryOpts {
	return queryOpts{
		ctx:          context.Background(),
		conversation: conversation,
		temperature:  0.3,
		maxTokens:    100,
		topP:         0.9,
		effort:       effortLow,
		schema: &model.JSONSchemaFormat{
			Type: "json_schema",
			JSONSchema: model.JSONSchema{
				Name:        "answer",
				Description: "the answer",
				Strict:      true,
				Schema:      map[string]any{"type": "object"},
			},
		},
		timeout: 10 * time.Second,
	}
}

// TestGenerationConversationLifecycle pins cycle 058: one
// create per generation, bound turns reuse the identifier
// across attempts, one delete at the end, and the full
// field mapping on the wire.
func TestGenerationConversationLifecycle(t *testing.T) {
	fake := &fakeUpstream{}
	llm := newFakeLLM(t, fake, "openai", "stub")
	saved := reasoningProviders
	reasoningProviders = []LLM{llm}
	t.Cleanup(func() { reasoningProviders = saved })

	conversation := OpenGenerationConversation(context.Background())
	if conversation == nil || conversation.ID() != "conv_test" {
		t.Fatalf("conversation = %+v, want conv_test", conversation)
	}
	// three queries stand for nodes across two attempts of
	// the same generation: no second create.
	for range 3 {
		step, err := llm.query(fakePrompt, fakeOpts(conversation))
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if step.Output != "hi" {
			t.Fatalf("Output = %q, want hi", step.Output)
		}
		if step.Usage.PromptTokens != 10 || step.Usage.CachedTokens != 3 ||
			step.Usage.CompletionTokens != 20 || step.Usage.ReasoningTokens != 5 ||
			step.Usage.Cost != 0.001 {
			t.Fatalf("Usage = %+v, want mapped counts and cost", step.Usage)
		}
	}
	conversation.Close(context.Background())
	conversation.Close(context.Background())

	creates, responses, completions, deletes := fake.counts()
	if creates != 1 || responses != 3 || completions != 0 || deletes != 1 {
		t.Fatalf("creates=%d responses=%d completions=%d deletes=%d, want 1/3/0/1",
			creates, responses, completions, deletes)
	}
	if got := fake.createBodies[0]["model"]; got != "stub" {
		t.Errorf("create model = %v, want stub", got)
	}
	body := fake.responseBodies[0]
	if body["conversation"] != "conv_test" {
		t.Errorf("conversation = %v, want conv_test", body["conversation"])
	}
	if _, present := body["store"]; present {
		t.Errorf("store present on a bound turn: %v", body["store"])
	}
	if body["instructions"] != "system prompt" || body["input"] != "user prompt" {
		t.Errorf("instructions/input = %v/%v", body["instructions"], body["input"])
	}
	if body["model"] != "stub" || body["temperature"] != 0.3 || body["top_p"] != 0.9 ||
		body["max_output_tokens"] != float64(100) {
		t.Errorf("sampling fields = %v", body)
	}
	reasoning, _ := body["reasoning"].(map[string]any)
	if reasoning["effort"] != effortLow {
		t.Errorf("reasoning = %v, want effort %s", reasoning, effortLow)
	}
	text, _ := body["text"].(map[string]any)
	format, _ := text["format"].(map[string]any)
	if format["type"] != "json_schema" || format["name"] != "answer" || format["strict"] != true {
		t.Errorf("text.format = %v, want strict json_schema answer", format)
	}
}

// TestConversationOpenFailureFallsBack pins the open
// failure path: the generation continues on chat
// completions, with no second open attempt and no
// Responses turn.
func TestConversationOpenFailureFallsBack(t *testing.T) {
	fake := &fakeUpstream{createStatus: http.StatusBadRequest}
	llm := newFakeLLM(t, fake, "openai", "stub")
	saved := reasoningProviders
	reasoningProviders = []LLM{llm}
	t.Cleanup(func() { reasoningProviders = saved })

	conversation := OpenGenerationConversation(context.Background())
	if conversation == nil || conversation.ID() != "" {
		t.Fatalf("conversation = %+v, want broken holder", conversation)
	}
	for range 2 {
		step, err := llm.query(fakePrompt, fakeOpts(conversation))
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if step.Output != "fallback" {
			t.Fatalf("Output = %q, want fallback", step.Output)
		}
	}
	conversation.Close(context.Background())

	creates, responses, completions, deletes := fake.counts()
	if creates != 1 || responses != 0 || completions != 2 || deletes != 0 {
		t.Fatalf("creates=%d responses=%d completions=%d deletes=%d, want 1/0/2/0",
			creates, responses, completions, deletes)
	}
}

// TestConversationTurnFailureBreaksJob pins the turn
// failure path: the same query degrades to chat
// completions, the conversation breaks for the job, and
// the delete still runs at generation end.
func TestConversationTurnFailureBreaksJob(t *testing.T) {
	fake := &fakeUpstream{responseStatus: http.StatusBadRequest}
	llm := newFakeLLM(t, fake, "openai", "stub")
	saved := reasoningProviders
	reasoningProviders = []LLM{llm}
	t.Cleanup(func() { reasoningProviders = saved })

	conversation := OpenGenerationConversation(context.Background())
	step, err := llm.query(fakePrompt, fakeOpts(conversation))
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if step.Output != "fallback" {
		t.Fatalf("Output = %q, want fallback", step.Output)
	}
	if conversation.ID() != "" {
		t.Fatalf("ID = %q, want broken", conversation.ID())
	}
	if _, err := llm.query(fakePrompt, fakeOpts(conversation)); err != nil {
		t.Fatalf("second query: %v", err)
	}
	conversation.Close(context.Background())

	creates, responses, completions, deletes := fake.counts()
	if creates != 1 || responses != 1 || completions != 2 || deletes != 1 {
		t.Fatalf("creates=%d responses=%d completions=%d deletes=%d, want 1/1/2/1",
			creates, responses, completions, deletes)
	}
}

// TestSingleQueryStoreFalse pins the single-query path:
// store:false, no conversation, and an empty model omitted
// from the wire on create and on the turn.
func TestSingleQueryStoreFalse(t *testing.T) {
	fake := &fakeUpstream{}
	llm := newFakeLLM(t, fake, "openai", "")
	saved := reasoningProviders
	reasoningProviders = []LLM{llm}
	t.Cleanup(func() { reasoningProviders = saved })

	step, err := llm.query(fakePrompt, fakeOpts(nil))
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if step.Output != "hi" {
		t.Fatalf("Output = %q, want hi", step.Output)
	}
	body := fake.responseBodies[0]
	if body["store"] != false {
		t.Errorf("store = %v, want false", body["store"])
	}
	if _, present := body["conversation"]; present {
		t.Errorf("conversation present on a single query: %v", body["conversation"])
	}
	if _, present := body["model"]; present {
		t.Errorf("model present with empty model: %v", body["model"])
	}

	conversation := OpenGenerationConversation(context.Background())
	defer conversation.Close(context.Background())
	if _, present := fake.createBodies[0]["model"]; present {
		t.Errorf("create model present with empty model: %v", fake.createBodies[0]["model"])
	}
}

// TestUnsupportedProviderUsesCompletions pins the
// capability gate: a provider without conversation
// support ignores the identifier, and a pool without a
// supporting provider opens nothing.
func TestUnsupportedProviderUsesCompletions(t *testing.T) {
	fake := &fakeUpstream{}
	llm := newFakeLLM(t, fake, "openrouter", "stub")
	saved := reasoningProviders
	reasoningProviders = []LLM{llm}
	t.Cleanup(func() { reasoningProviders = saved })

	if conversation := OpenGenerationConversation(context.Background()); conversation != nil {
		t.Fatalf("conversation = %+v, want nil", conversation)
	}
	holder := &GenerationConversation{id: "conv_test", owner: llm}
	step, err := llm.query(fakePrompt, fakeOpts(holder))
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if step.Output != "fallback" {
		t.Fatalf("Output = %q, want fallback", step.Output)
	}
	creates, responses, completions, _ := fake.counts()
	if creates != 0 || responses != 0 || completions != 1 {
		t.Fatalf("creates=%d responses=%d completions=%d, want 0/0/1", creates, responses, completions)
	}
}

// TestForeignConversationRunsStoreFalse pins the mixed
// pool case: a holder owned by another provider instance
// never reaches the wire and stays usable for its owner.
func TestForeignConversationRunsStoreFalse(t *testing.T) {
	fake := &fakeUpstream{}
	llm := newFakeLLM(t, fake, "openai", "stub")
	other := &OpenAI{provider: "openai", model: "stub"}
	holder := &GenerationConversation{id: "conv_test", owner: other}

	if _, err := llm.query(fakePrompt, fakeOpts(holder)); err != nil {
		t.Fatalf("query: %v", err)
	}
	body := fake.responseBodies[0]
	if body["store"] != false {
		t.Errorf("store = %v, want false", body["store"])
	}
	if _, present := body["conversation"]; present {
		t.Errorf("foreign conversation reached the wire: %v", body["conversation"])
	}
	if holder.ID() != "conv_test" {
		t.Errorf("holder ID = %q, want still usable", holder.ID())
	}
}

// TestIncompleteResponseFallsBack pins the non-completed
// status as a Responses error with the same fallback.
func TestIncompleteResponseFallsBack(t *testing.T) {
	fake := &fakeUpstream{responseBody: `{"id":"resp_1","object":"response","created_at":0,` +
		`"status":"incomplete","model":"stub","output":[],` +
		`"usage":{"input_tokens":0,"input_tokens_details":{"cached_tokens":0},` +
		`"output_tokens":0,"output_tokens_details":{"reasoning_tokens":0},"total_tokens":0}}`}
	llm := newFakeLLM(t, fake, "openai", "stub")

	step, err := llm.query(fakePrompt, fakeOpts(nil))
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if step.Output != "fallback" {
		t.Fatalf("Output = %q, want fallback", step.Output)
	}
}

// TestConversationCloseAfterCancel pins the detached
// delete: a cancelled generation still closes its
// conversation.
func TestConversationCloseAfterCancel(t *testing.T) {
	fake := &fakeUpstream{}
	llm := newFakeLLM(t, fake, "openai", "stub")
	saved := reasoningProviders
	reasoningProviders = []LLM{llm}
	t.Cleanup(func() { reasoningProviders = saved })

	conversation := OpenGenerationConversation(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	conversation.Close(ctx)
	if _, _, _, deletes := fake.counts(); deletes != 1 {
		t.Fatalf("deletes = %d, want 1", deletes)
	}
	var nilHolder *GenerationConversation
	nilHolder.Close(context.Background())
	if nilHolder.ID() != "" {
		t.Fatal("nil holder ID must be empty")
	}
}

// plainDMClient records plain decide calls only.
type plainDMClient struct{ calls int }

func (c *plainDMClient) Decide(_ context.Context, _ string, questions []dm.Question) (*dm.Result, error) {
	c.calls++
	return fakeDMResult(questions), nil
}

// capableDMClient declares the conversation capability.
type capableDMClient struct {
	plainCalls   int
	boundCalls   int
	conversation string
}

func (c *capableDMClient) Decide(_ context.Context, _ string, questions []dm.Question) (*dm.Result, error) {
	c.plainCalls++
	return fakeDMResult(questions), nil
}

func (c *capableDMClient) DecideInConversation(_ context.Context, conversationID, _ string, questions []dm.Question) (*dm.Result, error) {
	c.boundCalls++
	c.conversation = conversationID
	return fakeDMResult(questions), nil
}

func fakeDMResult(questions []dm.Question) *dm.Result {
	answers := make(map[string]dm.Answer, len(questions))
	for _, q := range questions {
		answers[q.ID] = dm.Answer{Kind: q.Kind, Noul: 0.9}
	}
	return &dm.Result{Model: "fake", Answers: answers}
}

// TestDecideConversationCapabilityGate pins FR-008: the
// identifier reaches only a decision provider that
// declares the capability, and only when non-empty.
func TestDecideConversationCapabilityGate(t *testing.T) {
	questions := []dm.Question{{ID: "q1", Kind: dm.KindNoul, Instructions: "yes?"}}
	saved := decisionClient
	t.Cleanup(func() { decisionClient = saved })

	plain := &plainDMClient{}
	decisionClient = plain
	if _, _, err := decide(context.Background(), "conv_test", "state", questions); err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plain.calls != 1 {
		t.Fatalf("plain calls = %d, want 1", plain.calls)
	}

	capable := &capableDMClient{}
	decisionClient = capable
	if _, _, err := decide(context.Background(), "conv_test", "state", questions); err != nil {
		t.Fatalf("decide: %v", err)
	}
	if capable.boundCalls != 1 || capable.conversation != "conv_test" || capable.plainCalls != 0 {
		t.Fatalf("capable = %+v, want one bound call with conv_test", capable)
	}
	if _, _, err := decide(context.Background(), "", "state", questions); err != nil {
		t.Fatalf("decide: %v", err)
	}
	if capable.plainCalls != 1 || capable.boundCalls != 1 {
		t.Fatalf("capable = %+v, want empty identifier to stay plain", capable)
	}
}
