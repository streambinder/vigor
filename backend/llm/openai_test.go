package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/openai/openai-go"
)

// testToken is a fixed fake string. It never matches a real key.
const testToken = "test-token-009"

func TestOpenAIAPIKey(t *testing.T) {
	t.Run("set returns the token", func(t *testing.T) {
		t.Setenv("OPENAI_TOKEN", testToken)
		if got := openAIAPIKey(); got != testToken {
			t.Fatalf("openAIAPIKey() = %q, want %q", got, testToken)
		}
	})

	t.Run("empty returns NO_KEY", func(t *testing.T) {
		t.Setenv("OPENAI_TOKEN", "")
		if got := openAIAPIKey(); got != "NO_KEY" {
			t.Fatalf("openAIAPIKey() = %q, want %q", got, "NO_KEY")
		}
	})

	t.Run("unset returns NO_KEY", func(t *testing.T) {
		if err := os.Unsetenv("OPENAI_TOKEN"); err != nil {
			t.Fatalf("unset env: %v", err)
		}
		if got := openAIAPIKey(); got != "NO_KEY" {
			t.Fatalf("openAIAPIKey() = %q, want %q", got, "NO_KEY")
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
