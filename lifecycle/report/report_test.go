package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testManifest() Manifest {
	return Manifest{
		Profile: "experienced-hypertrophy-posture", Length: "1m", Actor: "stub",
		Vigor: "fake", Seed: 42, StartDate: "2027-01-04", Days: 30, Sessions: 16,
		CodeSHA: "abc123", StartedAt: "2027-01-04T08:00:00Z",
		FinishedAt: "2027-01-04T08:10:00Z", RuntimeSeconds: 600, Anomalies: 1,
		GenerationAttempts: 19, GenerationFailures: 3, Outcome: "complete",
	}
}

func TestWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	quality := true
	events := []Event{{Day: 0, Date: "2027-01-04", Kind: "actor-plan", Detail: "7 intentions"}}
	sessions := []SessionRecord{
		{
			Day: 0, Date: "2027-01-04", Action: "train", TrainingID: "t1", DurationMin: 45,
			Quality: &quality, Anomalies: []string{"duration_out_of_band: served 70min vs requested 45min"},
			Metrics: map[string]float64{"challenge_rate": 0.5, "demand_ratio": 1.1, "sets_chest": 3},
		},
		{Day: 1, Date: "2027-01-05", Action: "rest"},
	}
	if err := Write(dir, testManifest(), events, sessions); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest != testManifest() {
		t.Errorf("manifest round trip: %+v", manifest)
	}
	if !strings.Contains(string(raw), `"runtime_seconds"`) {
		t.Errorf("manifest json tags: %s", raw)
	}
	for file, want := range map[string]string{
		"events.jsonl":   `"kind":"actor-plan"`,
		"sessions.jsonl": `"training_id":"t1"`,
	} {
		content, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), want) {
			t.Errorf("%s missing %s: %s", file, want, content)
		}
	}
	report, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Outcome: complete, 16 sessions over 30 days, 1 anomalies",
		"Generation: 19 attempts, 3 failures.",
		"Sessions per week: 3.73",
		"train: 1 days", "rest: 1 days", "event actor-plan: 1",
		"Quality sessions: 1/1 (100%)",
		"Mean requested duration: 45 min",
		"Mean challenge_rate: 0.50",
		"Day 0 (2027-01-04): duration_out_of_band",
		"[manifest.json](manifest.json)",
		"[events.jsonl](events.jsonl)",
		"[sessions.jsonl](sessions.jsonl)",
	} {
		if !strings.Contains(string(report), want) {
			t.Errorf("report missing %q:\n%s", want, report)
		}
	}
}

func TestWriteEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "empty")
	m := Manifest{Profile: "p", Length: "1w", Days: 0}
	if err := Write(dir, m, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"manifest.json", "events.jsonl", "sessions.jsonl", "report.md"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			t.Errorf("missing %s: %v", file, err)
		}
	}
	report, _ := os.ReadFile(filepath.Join(dir, "report.md"))
	if !strings.Contains(string(report), "None.") {
		t.Errorf("empty report anomalies:\n%s", report)
	}
	if strings.Contains(string(report), "Sessions per week") {
		t.Errorf("zero-day sessions per week:\n%s", report)
	}
}

func TestWriteErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(filepath.Join(file, "run"), testManifest(), nil, nil); err == nil {
		t.Error("write under a file succeeded")
	}
	// A directory where a file belongs fails that file write.
	for _, name := range []string{"manifest.json", "events.jsonl", "sessions.jsonl", "report.md"} {
		dir := filepath.Join(t.TempDir(), "blocked")
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := Write(dir, testManifest(), nil, nil); err == nil {
			t.Errorf("write with %s as directory succeeded", name)
		}
	}
}
