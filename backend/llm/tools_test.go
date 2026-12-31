package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// toolUpstream records tool-loop requests per surface and
// answers function calls, so the wire shapes stay pinned.
type toolUpstream struct {
	mu               sync.Mutex
	responseBodies   []map[string]any
	completionBodies []map[string]any
	responseStatus   int
}

const toolCallResponseBody = `{"id":"resp_1","object":"response","created_at":0,"status":"completed","model":"stub",` +
	`"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"search_exercises","arguments":"{\"phase\":\"work\"}","status":"completed"}],` +
	`"usage":{"input_tokens":10,"input_tokens_details":{"cached_tokens":3},` +
	`"output_tokens":20,"output_tokens_details":{"reasoning_tokens":5},"total_tokens":30,"cost":0.001}}`

const toolCallCompletionBody = `{"id":"stub","object":"chat.completion","created":0,"model":"stub",` +
	`"choices":[{"index":0,"message":{"role":"assistant","content":"","tool_calls":[` +
	`{"id":"call_1","type":"function","function":{"name":"search_exercises","arguments":"{\"phase\":\"work\"}"}}]},` +
	`"finish_reason":"tool_calls"}],` +
	`"usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30}}`

func (f *toolUpstream) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/responses":
			f.responseBodies = append(f.responseBodies, decoded)
			if f.responseStatus != 0 {
				w.WriteHeader(f.responseStatus)
				_, _ = w.Write([]byte(`{"error":{"message":"responses down"}}`))
				return
			}
			_, _ = w.Write([]byte(toolCallResponseBody))
		case "/v1/chat/completions":
			f.completionBodies = append(f.completionBodies, decoded)
			_, _ = w.Write([]byte(toolCallCompletionBody))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func newToolLLM(t *testing.T, fake *toolUpstream) *OpenAI {
	t.Helper()
	server := httptest.NewServer(fake.handler())
	t.Cleanup(server.Close)
	return &OpenAI{provider: "openai", model: "stub", client: openAIClient(server.URL, testToken)}
}

func toolOpts() queryOpts {
	return queryOpts{temperature: 0.3, maxTokens: 5000, timeout: 10 * time.Second}
}

func TestToolSessionResponsesWireShape(t *testing.T) {
	fake := &toolUpstream{}
	session := newToolLLM(t, fake).newToolSession("system", harnessToolDefinitions(nil), toolOpts())
	turn, err := session.send(context.Background(), "user", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(turn.Calls) != 1 || turn.Calls[0].Name != "search_exercises" || turn.Calls[0].ID != "call_1" {
		t.Fatalf("turn calls = %+v", turn.Calls)
	}
	if turn.Step.Usage.PromptTokens != 10 || turn.Step.Usage.Cost != 0.001 {
		t.Errorf("usage = %+v", turn.Step.Usage)
	}
	body := fake.responseBodies[0]
	if body["tool_choice"] != "required" {
		t.Errorf("tool_choice = %v, want required", body["tool_choice"])
	}
	tools, _ := body["tools"].([]any)
	if len(tools) != 4 {
		t.Fatalf("tools = %v", body["tools"])
	}
	first, _ := tools[0].(map[string]any)
	if first["type"] != "function" || first["name"] != "search_exercises" {
		t.Errorf("flat tool shape = %v", first)
	}
	if _, nested := first["function"]; nested {
		t.Errorf("responses tool must be flat, got %v", first)
	}
	// second turn carries the function call output
	if _, err := session.send(context.Background(), "", []ToolResult{{CallID: "call_1", Output: `{"ok":true}`}}); err != nil {
		t.Fatal(err)
	}
	second, _ := json.Marshal(fake.responseBodies[1]["input"])
	if !strings.Contains(string(second), "function_call_output") ||
		!strings.Contains(string(second), "call_1") {
		t.Errorf("second turn input misses the tool result: %s", second)
	}
}

func TestToolSessionFallsBackToCompletions(t *testing.T) {
	fake := &toolUpstream{responseStatus: http.StatusInternalServerError}
	session := newToolLLM(t, fake).newToolSession("system", harnessToolDefinitions(nil), toolOpts())
	turn, err := session.send(context.Background(), "user", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(turn.Calls) != 1 || turn.Calls[0].Name != "search_exercises" {
		t.Fatalf("turn calls = %+v", turn.Calls)
	}
	if len(fake.completionBodies) != 1 {
		t.Fatalf("completions = %d, want the fallback turn", len(fake.completionBodies))
	}
	body := fake.completionBodies[0]
	if body["tool_choice"] != "required" {
		t.Errorf("tool_choice = %v, want required", body["tool_choice"])
	}
	tools, _ := body["tools"].([]any)
	first, _ := tools[0].(map[string]any)
	function, _ := first["function"].(map[string]any)
	if function["name"] != "search_exercises" {
		t.Errorf("nested tool shape = %v", first)
	}
	// later turns stay on completions and rebuild full history
	responsesAfterFallback := len(fake.responseBodies)
	if _, err := session.send(context.Background(), "", []ToolResult{{CallID: "call_1", Output: `{"ok":true}`}}); err != nil {
		t.Fatal(err)
	}
	if len(fake.responseBodies) != responsesAfterFallback || len(fake.completionBodies) != 2 {
		t.Errorf("responses/completions = %d/%d, want fallback to stick",
			len(fake.responseBodies), len(fake.completionBodies))
	}
	messages, _ := json.Marshal(fake.completionBodies[1]["messages"])
	for _, want := range []string{"system", "user", "search_exercises", "tool"} {
		if !strings.Contains(string(messages), want) {
			t.Errorf("rebuilt history misses %q: %s", want, messages)
		}
	}
}
