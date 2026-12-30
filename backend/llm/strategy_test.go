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
			savedSem := inferenceSem
			t.Cleanup(func() { inferenceStrategy = saved; inferenceSem = savedSem })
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
		name        string
		strategy    string
		concurrency string
		queries     int
		wantMax     int32
	}{
		{"parallel default capacity four", "parallel", "", 8, 4},
		{"parallel configured capacity two", "parallel", "2", 4, 2},
		{"serial capacity one", "serial", "", 2, 1},
		{"serial wins over configured capacity", "serial", "8", 2, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			saved := inferenceStrategy
			savedSem := inferenceSem
			t.Cleanup(func() { inferenceStrategy = saved; inferenceSem = savedSem })
			t.Setenv("VIGOR_INFERENCE_STRATEGY", tc.strategy)
			t.Setenv("VIGOR_INFERENCE_CONCURRENCY", tc.concurrency)
			if err := ValidateInferenceStrategy(); err != nil {
				t.Fatalf("validate: %v", err)
			}

			srv := newOverlapServer(t, 200*time.Millisecond)
			client := &OpenAI{provider: "test", model: "m", client: openAIClient(srv.server.URL, "key")}

			var wg sync.WaitGroup
			errs := make([]error, tc.queries)
			start := make(chan struct{})
			for i := range tc.queries {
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

// TestValidateInferenceConcurrency pins the fail-fast
// contract: a non-numeric, zero, or negative capacity
// refuses startup in both strategies.
func TestValidateInferenceConcurrency(t *testing.T) {
	for _, strategy := range []string{"parallel", "serial"} {
		for _, value := range []string{"0", "-1", "four", "2.5", " 4"} {
			t.Run(strategy+"/"+value, func(t *testing.T) {
				saved := inferenceStrategy
				savedSem := inferenceSem
				t.Cleanup(func() { inferenceStrategy = saved; inferenceSem = savedSem })
				t.Setenv("VIGOR_INFERENCE_STRATEGY", strategy)
				t.Setenv("VIGOR_INFERENCE_CONCURRENCY", value)
				if err := ValidateInferenceStrategy(); err == nil {
					t.Fatal("invalid concurrency must fail validation")
				}
			})
		}
	}
}
