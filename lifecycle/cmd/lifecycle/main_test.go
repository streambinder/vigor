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

func TestRunLimenUnconfiguredFailsLoud(t *testing.T) {
	t.Setenv("LIFECYCLE_ACTOR_ENDPOINT", "")
	t.Setenv("LIFECYCLE_ACTOR_MODEL", "")
	t.Setenv("LIFECYCLE_ACTOR_TOKEN", "")
	var buf bytes.Buffer
	if err := run([]string{"-actor", "limen", "-vigor", "fake"}, &buf); err == nil {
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

func TestRunLimenActorViaHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plan := `{"days":[{"action":"train","duration_min":40},{"action":"rest"},{"action":"train","duration_min":40},{"action":"rest"},{"action":"train","duration_min":40},{"action":"rest"},{"action":"rest"}]}`
		resp := map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": plan}}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()
	t.Setenv("LIFECYCLE_ACTOR_ENDPOINT", server.URL)
	t.Setenv("LIFECYCLE_ACTOR_MODEL", "")
	t.Setenv("LIFECYCLE_ACTOR_TOKEN", "test-token")
	var buf bytes.Buffer
	err := run([]string{
		"-length", "1w", "-actor", "limen", "-vigor", "fake",
		"-out", filepath.Join(t.TempDir(), "run"),
		"-features", filepath.Join("..", "..", "..", "knowledge", "features"),
	}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "actor=limen:vigor_actor") {
		t.Fatalf("output %q", buf.String())
	}
}
