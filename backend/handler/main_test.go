package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The service test binary runs the full generation stack (training DAG,
// flow, refine) against two local stubs: an embeddings provider on the
// shared INFINITY_TIERS port and an OpenAI-compatible chat provider on
// the OPENAI tiers ports. The CI workflow exports the matching
// environment variables for the whole go-test step, so llm provider
// registration picks the stubs up at process start. All stub responses
// close their connections when the suite ends.
const (
	handlerEmbeddingStubAddr = "127.0.0.1:18741"
	handlerChatStubAddr      = "127.0.0.1:18745"
	handlerDecisionStubAddr  = "127.0.0.1:18746"
)

func TestMain(m *testing.M) {
	embeddingStub := startHandlerEmbeddingStub()
	chatStub := startHandlerChatStub()
	decisionStub := startHandlerDecisionStub()

	code := m.Run()

	if decisionStub != nil {
		decisionStub.Close()
	}
	if chatStub != nil {
		chatStub.Close()
	}
	if embeddingStub != nil {
		embeddingStub.Close()
	}
	// no goleak check here: fiber keeps process-lifetime background
	// goroutines (timestamp updater, limiter storage) by design
	os.Exit(code)
}

// startHandlerEmbeddingStub serves deterministic position-based vectors.
// Another package's test process may already own the port with an
// identical stub; a bind failure is therefore not an error.
// soReusePort is SO_REUSEPORT on Linux (the syscall package does
// not export the constant; golang.org/x/sys/unix would, but the
// tests stay on the standard library).
const soReusePort = 15

// listenStubPort opens a listener with SO_REUSEPORT. Every test
// binary that needs a stub owns its own listener for its whole
// lifetime; the kernel load-balances between the identical stubs
// of parallel test processes, and one process exiting never takes
// the port away from the others.
func listenStubPort(addr string) (net.Listener, error) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var setErr error
		if err := c.Control(func(fd uintptr) {
			setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReusePort, 1)
		}); err != nil {
			return err
		}
		return setErr
	}}
	return lc.Listen(context.Background(), "tcp", addr)
}

func startHandlerEmbeddingStub() net.Listener {
	listener, err := listenStubPort(handlerEmbeddingStubAddr)
	if err != nil {
		return nil
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/embeddings", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Input          []string `json:"input"`
			EncodingFormat string   `json:"encoding_format"`
		}
		_ = json.Unmarshal(body, &req)
		data := make([]map[string]any, 0, len(req.Input))
		for i := range req.Input {
			data = append(data, map[string]any{
				"embedding": []float32{float32(i + 1), 0.5, 0.25},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connection", "close")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	go func() { _ = http.Serve(listener, mux) }()
	return listener
}

// startHandlerChatStub answers chat completions for every generation
// stage the service layer can reach, routing on the system prompt.
// A prompt carrying STUBSLOW makes the stub sleep 500 ms before
// answering: the disconnect test uses it to hold a generation open
// long enough to close the stream mid-generation deterministically.
func startHandlerChatStub() net.Listener {
	listener, err := listenStubPort(handlerChatStubAddr)
	if err != nil {
		return nil
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			Tools []json.RawMessage `json:"tools"`
		}
		_ = json.Unmarshal(body, &req)
		system := ""
		var all strings.Builder
		for _, msg := range req.Messages {
			if msg.Role == "system" && system == "" {
				system = msg.Content
			}
			all.WriteString(msg.Content)
			all.WriteByte('\n')
		}
		if strings.Contains(all.String(), "STUBSLOW") {
			time.Sleep(500 * time.Millisecond)
		}
		if len(req.Tools) > 0 {
			lastTool := ""
			for _, msg := range req.Messages {
				if msg.Role == "tool" {
					lastTool = msg.Content
				}
			}
			if name, arguments, ok := stubHarnessToolCall(system, all.String(), lastTool); ok {
				resp, _ := json.Marshal(map[string]any{
					"choices": []any{map[string]any{
						"message": map[string]any{
							"role": "assistant", "content": "",
							"tool_calls": []any{map[string]any{
								"id": "call_stub", "type": "function",
								"function": map[string]any{"name": name, "arguments": arguments},
							}},
						},
						"finish_reason": "tool_calls",
					}},
					"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
				})
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Connection", "close")
				_, _ = w.Write(resp)
				return
			}
		}
		content := handlerStubResponse(system, all.String())
		resp, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connection", "close")
		_, _ = w.Write(resp)
	})
	go func() { _ = http.Serve(listener, mux) }()
	return listener
}

// startHandlerDecisionStub answers Decisions decision-model calls with
// maximally decisive answers: every score question lands on its top
// level, every choice picks its first declared option. The CI workflow
// points DM_ENDPOINT at this stub, arming the generic
// Decisions provider path in the full suite.
func startHandlerDecisionStub() net.Listener {
	listener, err := listenStubPort(handlerDecisionStubAddr)
	if err != nil {
		return nil
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			State     string `json:"state"`
			Questions map[string]struct {
				Type     string          `json:"type"`
				Criteria json.RawMessage `json:"criteria"`
			} `json:"questions"`
		}
		_ = json.Unmarshal(body, &req)
		answers := make(map[string]any, len(req.Questions))
		for id, q := range req.Questions {
			switch q.Type {
			case "noul":
				// adversarial judge markers (cycle 023): a request
				// carrying STUBJUDGE:block fails every judge
				// criterion, STUBJUDGE:minor fails only the minor
				// coherence criterion, STUBJUDGE:fail answers out of range
				// so the judge call itself fails closed. Every
				// other noul answer stays decisive-low. The
				// marker logic lives in both decision stubs:
				// SO_REUSEPORT lets either binary answer.
				noul := 0.1
				if strings.HasPrefix(id, "judge_") && strings.Contains(req.State, "STUBJUDGE:block") {
					noul = 0.9
				}
				if strings.HasPrefix(id, "judge_") && strings.Contains(req.State, "STUBJUDGE:fail") {
					noul = 2.0
				}
				// STUBJUDGE:minor fails only the minor
				// session_coherence criterion: the attempt
				// must be served at once, with no loop-back.
				if strings.HasPrefix(id, "judge_session_coherence") && strings.Contains(req.State, "STUBJUDGE:minor") {
					noul = 0.9
				}
				answers[id] = map[string]any{"type": "noul", "noul": noul}
			case "choice":
				var criteria map[string]any
				_ = json.Unmarshal(q.Criteria, &criteria)
				labels := make([]string, 0, len(criteria))
				for label := range criteria {
					labels = append(labels, label)
				}
				sort.Strings(labels)
				option := ""
				if len(labels) > 0 {
					option = labels[0]
				}
				// restart ranking marker: STUBRESTART:<NODE>
				// in the state picks that node, STUBRESTART:fail
				// names no candidate so the ranking fails closed.
				if strings.HasPrefix(id, "restart_node") {
					if _, node, found := strings.Cut(req.State, "STUBRESTART:"); found {
						node = strings.Fields(node)[0]
						if node == "fail" {
							option = "NO_SUCH_NODE"
						} else if _, ok := criteria[node]; ok {
							option = node
						}
					}
				}
				answers[id] = map[string]any{
					"type": "choice", "choice": option, "confidence": 0.9,
					"probabilities": map[string]any{option: 1.0},
				}
			case "score":
				var levels []any
				_ = json.Unmarshal(q.Criteria, &levels)
				top := max(len(levels)-1, 0)
				legend := make(map[string]string, top+1)
				for i := 0; i <= top; i++ {
					legend[fmt.Sprint(i)] = fmt.Sprintf("level %d", i)
				}
				answers[id] = map[string]any{
					"type": "score", "score": top, "confidence": 0.9,
					"legend": legend, "probabilities": map[string]any{},
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connection", "close")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"answers": answers,
			"usage":   map[string]any{"input_tokens": 10},
		})
	})
	go func() { _ = http.Serve(listener, mux) }()
	return listener
}

// handlerStubResponse routes on the system prompt. Test prompts and
// parameters can carry STUBFAIL markers that switch a stage to a
// failure fixture, which exercises the callers' retry and validation
// branches.
func handlerStubResponse(system, all string) string {
	switch {
	case strings.Contains(system, "extract the explicit elements"):
		return `{"elements":[]}`
	case strings.Contains(system, "revising an existing training session"):
		// the seeded anchor training holds a single work routine, and
		// the refine validation only accepts the anchor's routine types
		return `{"name":"Refined Session","description":"Refined by stub","methodology":"strength","duration":1650,"routines":[` +
			`{"type":"work","blocks":[{"repeats":3,"rest":60,"activities":[` +
			`{"exercise_id":"squat","reps":30,"rest":30},{"exercise_id":"deadlift","reps":30}]}]}]}`
	case strings.Contains(system, "training program strategist"):
		if strings.Contains(all, "STUBFAIL:strategy-bad") {
			return "this is not a strategy document"
		}
		return `{"methodology":"strength","summary":"Base strength day"}`
	case strings.Contains(system, "exercise selection specialist"):
		return `{"warmup":["hip-stretch"],"work":["squat"],"cooldown":["cat-cow"]}`
	case strings.Contains(system, "strength & conditioning programmer"):
		if strings.Contains(all, "STUBFAIL:load-short") {
			// a load output with no usable work: the only work
			// activity is invented, so the deterministic cleanup
			// (cycle 021, R6) removes it and the generation fails
			// loudly instead of shipping an empty session.
			return `{"routines":[` +
				`{"type":"warmup","blocks":[{"repeats":1,"activities":[{"exercise_id":"hip-stretch","duration":10}]}]},` +
				`{"type":"work","blocks":[{"repeats":1,"activities":[{"exercise_id":"invented-exercise","reps":8}]}]},` +
				`{"type":"cooldown","blocks":[{"repeats":1,"activities":[{"exercise_id":"cat-cow","duration":10}]}]}]}`
		}
		return `{"routines":[` +
			`{"type":"warmup","blocks":[{"repeats":1,"activities":[{"exercise_id":"hip-stretch","duration":300}]}]},` +
			`{"type":"work","blocks":[{"repeats":3,"rest":60,"activities":[{"exercise_id":"squat","reps":30,"rest":30}]}]},` +
			`{"type":"cooldown","blocks":[{"repeats":1,"activities":[{"exercise_id":"cat-cow","duration":300}]}]}]}`
	case strings.Contains(system, "flow copywriter"):
		// before the training copywriter: the flow copy prompt
		// contains "copywriter for a fitness app" too.
		return `{"name":"Stub Flow","description":"A stub generated flow."}`
	case strings.Contains(system, "copywriter for a fitness app"):
		return `{"name":"Stub Session","description":"A stub generated session."}`
	case strings.Contains(system, "pose selection specialist"):
		// the selection node picks from the fake pool; the markers
		// shrink it or poison it so the DAG or the service gate
		// rejects the attempt, otherwise 16 alternating poses.
		switch {
		case strings.Contains(all, "STUBFAIL:flow-few"):
			return `{"poses":[{"exercise_id":"cat-cow","rationale":"core"},{"exercise_id":"hip-stretch","rationale":"glutes"}]}`
		case strings.Contains(all, "STUBFAIL:flow-unknown"):
			return `{"poses":[{"exercise_id":"bogus-one","rationale":"none"},{"exercise_id":"bogus-two","rationale":"none"},{"exercise_id":"bogus-three","rationale":"none"},{"exercise_id":"bogus-four","rationale":"none"}]}`
		case strings.Contains(all, "STUBFAIL:flow-bogus"):
			// 16 invented IDs: the DAG keeps them (no patterns to
			// filter on) and the program fits the band, so the
			// service gate is the one that rejects the attempt.
			return stubFlowBogusSelection(16)
		}
		return stubFlowSelection(16)
	case strings.Contains(system, "flow programming specialist"):
		// the program node assigns holds and rests; the markers make
		// it emit a flow the service gate rejects, otherwise 16 poses
		// at 60s/15s = 1185s, inside the 20 min band.
		switch {
		case strings.Contains(all, "STUBFAIL:flow-badjson"):
			return `not json at all`
		case strings.Contains(all, "STUBFAIL:flow-few"):
			return stubFlowProgram(2, 290, 10)
		case strings.Contains(all, "STUBFAIL:flow-under"):
			return stubFlowProgram(4, 30, 10)
		case strings.Contains(all, "STUBFAIL:flow-over"):
			return stubFlowProgram(40, 60, 15)
		case strings.Contains(all, "STUBFAIL:flow-unknown"):
			return `{"name":"Stub Flow","poses":[` +
				`{"exercise_id":"bogus-one","duration":290,"rest":10},` +
				`{"exercise_id":"bogus-two","duration":290,"rest":10},` +
				`{"exercise_id":"bogus-three","duration":290,"rest":10},` +
				`{"exercise_id":"bogus-four","duration":290,"rest":10}],"fact_indices":[]}`
		case strings.Contains(all, "STUBFAIL:flow-bogus"):
			// 16 invented IDs at 60s/15s = 1185s, inside the 20 min
			// band: the DAG succeeds and the service gate rejects.
			return stubFlowBogusProgram(16, 60, 15)
		}
		return stubFlowProgram(16, 60, 15)
	case strings.Contains(system, "readiness"):
		return `{"score":82,"summary":"Fresh and ready"}`
	default:
		return `{"methodology":"strength","summary":"Base strength day"}`
	}
}

// stubFlowBogusSelection builds a pose selection of n poses with IDs
// outside the provided pool, the shape the SELECT_POSES node emits
// when the model invents exercise IDs.
func stubFlowBogusSelection(n int) string {
	poses := make([]string, 0, n)
	for i := 0; i < n; i++ {
		poses = append(poses, fmt.Sprintf(`{"exercise_id":"bogus-%d","rationale":"stub pose"}`, i+1))
	}
	return `{"poses":[` + strings.Join(poses, ",") + `]}`
}

// stubFlowBogusProgram builds a programmed flow of n poses with IDs
// outside the provided pool at the given hold/rest seconds.
func stubFlowBogusProgram(n, seconds, rest int) string {
	poses := make([]string, 0, n)
	for i := 0; i < n; i++ {
		r := rest
		if i == n-1 {
			r = 0
		}
		poses = append(poses, fmt.Sprintf(`{"exercise_id":"bogus-%d","duration":%d,"rest":%d}`, i+1, seconds, r))
	}
	return `{"name":"Stub Flow","poses":[` + strings.Join(poses, ",") + `],"fact_indices":[0]}`
}

// stubFlowSelection builds a pose selection of n poses alternating
// the fake pool IDs, the shape the SELECT_POSES node emits.
func stubFlowSelection(n int) string {
	poses := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := "cat-cow"
		if i%2 == 1 {
			id = "hip-stretch"
		}
		poses = append(poses, `{"exercise_id":"`+id+`","rationale":"stub pose"}`)
	}
	return `{"poses":[` + strings.Join(poses, ",") + `]}`
}

// stubFlowProgram builds a programmed flow of n poses alternating the
// fake pool IDs at the given hold/rest seconds, the shape the
// PROGRAM_FLOW node emits.
func stubFlowProgram(n, seconds, rest int) string {
	poses := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := "cat-cow"
		if i%2 == 1 {
			id = "hip-stretch"
		}
		r := rest
		if i == n-1 {
			r = 0
		}
		poses = append(poses, fmt.Sprintf(`{"exercise_id":"%s","duration":%d,"rest":%d}`, id, seconds, r))
	}
	return `{"name":"Stub Flow","poses":[` + strings.Join(poses, ",") + `],"fact_indices":[]}`
}

// stubHarnessDraft is the committed draft the chat stub drives
// through the harness loop (cycle 065): validate, then commit
// once the tool result reports a valid draft. STUBFAIL markers
// poison the draft so validate refuses and the loop fails loud.
func stubHarnessToolCall(system, all, lastTool string) (string, string, bool) {
	if !strings.Contains(system, "drive one workout generation") {
		return "", "", false
	}
	if strings.Contains(lastTool, `"valid":true`) {
		return "commit", `{}`, true
	}
	methodology := "strength"
	workID := "squat"
	if strings.Contains(all, "STUBFAIL:strategy-bad") {
		methodology = "nope"
	}
	if strings.Contains(all, "STUBFAIL:load-short") {
		workID = "invented-exercise"
	}
	selection := `{"exercise_id":"squat","phase":"work","rationale":"main lift"},` +
		`{"exercise_id":"hip-stretch","phase":"warmup","rationale":"prep"},` +
		`{"exercise_id":"cat-cow","phase":"cooldown","rationale":"downshift"}`
	routines := `{"type":"warmup","rest":0,"blocks":[{"repeats":1,"rest":0,"activities":[{"exercise_id":"hip-stretch","reps":0,"duration":300,"weight_kg":0,"rest":0,"modifiers":[]}]}]},` +
		`{"type":"work","rest":60,"blocks":[{"repeats":3,"rest":60,"activities":[{"exercise_id":"` + workID + `","reps":30,"duration":0,"weight_kg":0,"rest":30,"modifiers":[]}]}]},` +
		`{"type":"cooldown","rest":0,"blocks":[{"repeats":1,"rest":0,"activities":[{"exercise_id":"cat-cow","reps":0,"duration":300,"weight_kg":0,"rest":0,"modifiers":[]}]}]}`
	if strings.Contains(all, "Skip warmup/cooldown: true") {
		selection = `{"exercise_id":"squat","phase":"work","rationale":"main lift"}`
		routines = `{"type":"work","rest":60,"blocks":[{"repeats":3,"rest":60,"activities":[{"exercise_id":"` + workID + `","reps":30,"duration":0,"weight_kg":0,"rest":30,"modifiers":[]}]}]}`
	}
	draft := `{"draft":{"strategy":{"methodology":"` + methodology + `","volume_target":"high","intensity_target":"moderate","summary":"Base strength day"},` +
		`"selection":{"exercises":[` + selection + `],"excluded":[],"summary":"balanced pick"},` +
		`"load":{"routines":[` + routines + `],"summary":"structured load"},` +
		`"copy":{"name":"Stub Session","description":"A stub generated session."}}}`
	return "validate", draft, true
}
