package llm

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/streambinder/vigor/model"
)

func TestValidateInferenceStrategy(t *testing.T) {
	cases := []struct {
		value string
		set   bool
		want  InferenceStrategy
		valid bool
	}{
		{set: false, want: InferenceStrategyParallel, valid: true},
		{value: "parallel", set: true, want: InferenceStrategyParallel, valid: true},
		{value: "serial", set: true, want: InferenceStrategySerial, valid: true},
		{value: "Serial", set: true, valid: false},
		{value: " SERIAL ", set: true, valid: false},
		{value: "queue", set: true, valid: false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("value=%q", tc.value), func(t *testing.T) {
			saved := inferenceStrategy
			t.Cleanup(func() { inferenceStrategy = saved })
			if tc.set {
				t.Setenv("VIGOR_INFERENCE_STRATEGY", tc.value)
			}
			err := ValidateInferenceStrategy()
			if tc.valid && err != nil {
				t.Fatalf("valid value must validate: %v", err)
			}
			if !tc.valid && err == nil {
				t.Fatal("invalid value must fail validation")
			}
			if tc.valid && inferenceStrategy != tc.want {
				t.Errorf("strategy = %q, want %q", inferenceStrategy, tc.want)
			}
		})
	}
}

// overlapServer answers every completion request after a delay
// and records the maximum number of requests in flight at once.
type overlapServer struct {
	server  *httptest.Server
	current atomic.Int32
	max     atomic.Int32
}

func newOverlapServer(t *testing.T, delay time.Duration) *overlapServer {
	t.Helper()
	s := &overlapServer{}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		cur := s.current.Add(1)
		for {
			old := s.max.Load()
			if cur <= old || s.max.CompareAndSwap(old, cur) {
				break
			}
		}
		defer s.current.Add(-1)
		time.Sleep(delay)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"test","object":"chat.completion","created":1,"model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	t.Cleanup(s.server.Close)
	return s
}

func TestInferenceStrategyOverlap(t *testing.T) {
	cases := []struct {
		strategy InferenceStrategy
		wantMax  int32
	}{
		{InferenceStrategyParallel, 2},
		{InferenceStrategySerial, 1},
	}
	for _, tc := range cases {
		t.Run(string(tc.strategy), func(t *testing.T) {
			saved := inferenceStrategy
			t.Cleanup(func() { inferenceStrategy = saved })
			inferenceStrategy = tc.strategy

			srv := newOverlapServer(t, 200*time.Millisecond)
			client := &OpenAI{provider: "test", model: "m", client: openAIClient(srv.server.URL, "key")}

			var wg sync.WaitGroup
			errs := make([]error, 2)
			start := make(chan struct{})
			for i := range 2 {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					<-start
					_, errs[i] = client.query(model.LLMPrompt{System: "s", User: "u"}, queryOpts{temperature: 0, maxTokens: 10, timeout: 10 * time.Second})
				}(i)
			}
			close(start)
			wg.Wait()
			for _, err := range errs {
				if err != nil {
					t.Fatalf("query failed: %v", err)
				}
			}
			if got := srv.max.Load(); got != tc.wantMax {
				t.Errorf("max concurrent requests = %d, want %d", got, tc.wantMax)
			}
		})
	}
}
