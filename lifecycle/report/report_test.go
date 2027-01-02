package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

func testManifest() Manifest {
	return Manifest{
		Profile: "experienced-hypertrophy-posture", Length: "1m", Actor: "stub",
		Vigor: "fake", Feedback: "both", Seed: 42, StartDate: "2027-01-04", Days: 30, Sessions: 16,
		CodeSHA: "abc123", StartedAt: "2027-01-04T08:00:00Z",
		FinishedAt: "2027-01-04T08:10:00Z", RuntimeSeconds: 600, Anomalies: 1,
		GenerationAttempts: 19, GenerationFailures: 3, Outcome: "complete",
		FeatureCounters: map[string]int{"standard-generation": 16},
		CoverageMissing: []string{"readiness"},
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
	if !reflect.DeepEqual(manifest, testManifest()) {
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

// Replay persistence (cycle 051): sessions.jsonl carries the full
// served structure, block rest included, for offline replay.
func TestWritePersistsServedTraining(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	training := &model.Training{
		Methodology: "strength", Duration: 3050,
		Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Repeats: 4, Rest: 150, Activities: []model.Activity{
					{ExerciseID: "fixture-exercise", Reps: 10, WeightKg: 40, Rest: 0},
				}},
			}},
		},
	}
	sessions := []SessionRecord{
		{Day: 0, Date: "2027-01-04", Action: "train", TrainingID: "t1", Training: training},
		{Day: 1, Date: "2027-01-05", Action: "rest"},
	}
	if err := Write(dir, testManifest(), nil, sessions); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("sessions lines: %d", len(lines))
	}
	var record SessionRecord
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatal(err)
	}
	if record.Training == nil || len(record.Training.Routines) != 1 ||
		record.Training.Routines[0].Blocks[0].Rest != 150 ||
		record.Training.Routines[0].Blocks[0].Activities[0].ExerciseID != "fixture-exercise" {
		t.Errorf("served structure not persisted: %s", lines[0])
	}
	if strings.Contains(lines[1], `"training"`) {
		t.Errorf("rest day carries a training: %s", lines[1])
	}
	reportRaw, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reportRaw), "- Feedback: both") {
		t.Errorf("report feedback variant: %s", reportRaw)
	}
}

// Evidence persistence (cycle 064): sessions.jsonl carries the
// still-sore declaration, the per-muscle challenge with
// acceptable values, and the latent adaptation and soreness
// snapshot, so a plateau attributes from the evidence alone.
func TestWritePersistsSessionEvidence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	sessions := []SessionRecord{{
		Day: 0, Date: "2027-01-04", Action: "train", TrainingID: "t1",
		StillSore:       []string{"legs"},
		MuscleChallenge: map[string]int{"chest": 0, "back": -1},
		Capacity:        map[string]float64{"chest": 62.5},
		LoadAnchors:     map[string]float64{"large_compound": 60},
		Soreness:        map[string]float64{"legs": 71.25},
	}}
	if err := Write(dir, testManifest(), nil, sessions); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "sessions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var record SessionRecord
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))),
		&record); err != nil {
		t.Fatal(err)
	}
	if len(record.StillSore) != 1 || record.StillSore[0] != "legs" ||
		record.MuscleChallenge["chest"] != 0 ||
		record.MuscleChallenge["back"] != -1 ||
		record.Capacity["chest"] != 62.5 ||
		record.LoadAnchors["large_compound"] != 60 ||
		record.Soreness["legs"] != 71.25 {
		t.Errorf("session evidence not persisted: %s", raw)
	}
}
