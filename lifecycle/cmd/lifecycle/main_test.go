package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunStubFakeWeek(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run")
	var buf bytes.Buffer
	err := run([]string{
		"-profile", "young-novice", "-length", "1w", "-seed", "3",
		"-actor", "stub", "-vigor", "fake", "-out", out,
		"-features", filepath.Join("..", "..", "..", "knowledge", "features"),
	}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "days=7") {
		t.Fatalf("output %q", buf.String())
	}
}

func TestRunRejectsBadFlags(t *testing.T) {
	var buf bytes.Buffer
	for _, args := range [][]string{
		{"-profile", "nope"},
		{"-start", "not-a-date"},
		{"-actor", "bogus"},
		{"-vigor", "bogus"},
		{"-length", "2w", "-actor", "stub", "-vigor", "fake"},
	} {
		if err := run(args, &buf); err == nil {
			t.Fatalf("args %v: expected error", args)
		}
	}
}

func TestRunProviderUnconfiguredFailsLoud(t *testing.T) {
	t.Setenv("LIFECYCLE_ACTOR_ENDPOINT", "")
	t.Setenv("LIFECYCLE_ACTOR_MODEL", "")
	t.Setenv("LIFECYCLE_ACTOR_TOKEN", "")
	var buf bytes.Buffer
	if err := run([]string{"-vigor", "fake"}, &buf); err == nil {
		t.Fatal("expected unconfigured actor error")
	}
}

func TestMainExitCode(t *testing.T) {
	oldArgs, oldExit := os.Args, exit
	defer func() { os.Args, exit = oldArgs, oldExit }()
	code := 0
	exit = func(c int) { code = c }
	os.Args = []string{"lifecycle", "-profile", "nope"}
	main()
	if code != 1 {
		t.Fatalf("exit code %d", code)
	}
}

func TestRunProviderActorViaHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("path = %s", r.URL.Path)
		}
		plan := `{"days":[{"action":"train","duration_min":40},{"action":"rest"},{"action":"train","duration_min":40},{"action":"rest"},{"action":"train","duration_min":40},{"action":"rest"},{"action":"rest"}]}`
		resp := map[string]any{
			"id": "resp_1", "object": "response", "created_at": 0,
			"status": "completed", "model": "vigor_actor",
			"output": []map[string]any{{
				"type": "message", "id": "msg_1", "role": "assistant",
				"status": "completed",
				"content": []map[string]any{{
					"type": "output_text", "text": plan, "annotations": []any{},
				}},
			}},
			"usage": map[string]any{"input_tokens": 10, "output_tokens": 20, "total_tokens": 30},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()
	t.Setenv("LIFECYCLE_ACTOR_ENDPOINT", server.URL)
	t.Setenv("LIFECYCLE_ACTOR_MODEL", "")
	t.Setenv("LIFECYCLE_ACTOR_TOKEN", "test-token")
	var buf bytes.Buffer
	err := run([]string{
		"-length", "1w", "-actor", "provider", "-vigor", "fake",
		"-out", filepath.Join(t.TempDir(), "run"),
		"-features", filepath.Join("..", "..", "..", "knowledge", "features"),
	}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "actor=provider:vigor_actor") {
		t.Fatalf("output %q", buf.String())
	}
}

// Cycle 087: -coverage-check gates run directories and exits
// without launching a run. Cycle 088: the proof profile
// declares aversions and the real features vocabulary loads,
// so the seeded guarantee slots exercise every enforced row.
func TestRunCoverageCheck(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run")
	var buf bytes.Buffer
	if err := run([]string{
		"-profile", "advanced-strength-plateau",
		"-length", "1m", "-actor", "stub", "-vigor", "fake",
		"-out", out,
		"-features", filepath.Join("..", "..", "..", "knowledge", "features"),
	}, &buf); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := run([]string{"-coverage-check", out}, &buf); err != nil {
		t.Fatalf("coverage check: %v\n%s", err, buf.String())
	}
	if !strings.Contains(buf.String(), "coverage gate:") {
		t.Errorf("output %q", buf.String())
	}
	buf.Reset()
	if err := run([]string{"-coverage-check", filepath.Join(t.TempDir(), "absent")}, &buf); err == nil {
		t.Error("absent run passed the gate")
	}
}
