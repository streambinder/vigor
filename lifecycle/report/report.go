// Package report writes one lifecycle run directory: manifest.json,
// events.jsonl and sessions.jsonl as machine-readable evidence, and
// report.md as the outcome-first summary linking to them.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/actor"
)

// Manifest records the identity and outcome totals of one run.
type Manifest struct {
	Profile string `json:"profile"`
	Length  string `json:"length"`
	Actor   string `json:"actor"`
	Vigor   string `json:"vigor"`
	// Feedback is the feedback variant the run submitted: both
	// channels, or an explicit single-channel variant.
	Feedback  string `json:"feedback"`
	Seed      int64  `json:"seed"`
	StartDate string `json:"start_date"`
	Days      int    `json:"days"`
	Sessions  int    `json:"sessions"`
	CodeSHA   string `json:"code_sha"`
	// OracleVersion is the measurement scale version. Runs before
	// cycle 061 carry no field and are version 1; demand ratios
	// are not comparable across versions.
	OracleVersion  int     `json:"oracle_version"`
	StartedAt      string  `json:"started_at"`
	FinishedAt     string  `json:"finished_at"`
	RuntimeSeconds float64 `json:"runtime_seconds"`
	Anomalies      int     `json:"anomalies"`
	// GenerationAttempts and GenerationFailures count every Vigor
	// generation try, retries included, so a served-after-retry
	// session never hides the failures before it.
	GenerationAttempts int `json:"generation_attempts"`
	GenerationFailures int `json:"generation_failures"`
	// FeatureCounters counts exercised lifecycle features from
	// the session evidence (cycle 087); CoverageMissing names
	// enforced features at zero in this run. The sweep gate
	// re-derives counters from sessions.jsonl and judges the
	// complete sweep, never one run alone.
	FeatureCounters map[string]int `json:"feature_counters,omitempty"`
	CoverageMissing []string       `json:"coverage_missing,omitempty"`
	// Outcome is "complete" or "failed"; a failed run writes its
	// partial evidence with the failure in the events.
	Outcome string `json:"outcome"`
}

// Event is one recorded proposal, decision, draw or state transition.
type Event struct {
	Day    int    `json:"day"`
	Date   string `json:"date"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// SessionRecord is one simulated day: the action taken, the served
// training when any, its execution quality, oracle anomalies and
// metrics. Training is the full served structure, persisted so a
// finding replays offline from the evidence alone.
type SessionRecord struct {
	Day    int    `json:"day"`
	Date   string `json:"date"`
	Action string `json:"action"`
	// Intention is the actor day intention as planned for the day (cycle
	// 087): type, methodology, prompt, partner and the prompt
	// switches, persisted so feature coverage audits from the
	// evidence alone. Records before cycle 087 carry none.
	Intention *actor.DayIntention `json:"intention,omitempty"`
	// StateActions are the state edits applied that day
	// (cycle 088): actor-proposed, seeded guarantee slots and
	// event effects, as disposed. Gym and GymEquipment name
	// the active gym of a trained day and its equipment, so
	// the equipment-subset assertion audits from evidence.
	StateActions []actor.StateAction `json:"state_actions,omitempty"`
	// VariantActions are the generation variants applied
	// that day (cycle 089): actor-proposed, seeded guarantee
	// slots and propensity repeats, as disposed.
	VariantActions []actor.VariantAction `json:"variant_actions,omitempty"`
	Gym            string                `json:"gym,omitempty"`
	GymEquipment   []string              `json:"gym_equipment,omitempty"`
	TrainingID     string                `json:"training_id,omitempty"`
	Training       *model.Training       `json:"training,omitempty"`
	DurationMin    int                   `json:"duration_min,omitempty"`
	Quality        *bool                 `json:"quality,omitempty"`
	Anomalies      []string              `json:"anomalies,omitempty"`
	Metrics        map[string]float64    `json:"metrics,omitempty"`
	// StillSore is the still-sore declaration sent live with the
	// generation request, canonical muscle IDs (cycle 064).
	StillSore []string `json:"still_sore,omitempty"`
	// MuscleChallenge is the latent per-muscle challenge of the
	// execution, acceptable values included, before any
	// feedback variant withholds a channel (cycle 064).
	MuscleChallenge map[string]int `json:"muscle_challenge,omitempty"`
	// Capacity and LoadAnchors are the end-of-day latent
	// adaptation state, per canonical muscle and load class;
	// Soreness is the end-of-day latent soreness per muscle
	// (cycle 064).
	Capacity    map[string]float64 `json:"capacity,omitempty"`
	LoadAnchors map[string]float64 `json:"load_anchors,omitempty"`
	Soreness    map[string]float64 `json:"soreness,omitempty"`
}

// Write creates dir and writes the four run files into it.
func Write(dir string, m Manifest, events []Event, sessions []SessionRecord) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create run dir: %w", err)
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), append(manifest, '\n'), 0o644); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}
	if err := writeJSONL(filepath.Join(dir, "events.jsonl"), events); err != nil {
		return err
	}
	if err := writeJSONL(filepath.Join(dir, "sessions.jsonl"), sessions); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte(markdown(m, events, sessions)), 0o644); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

func writeJSONL[T any](path string, rows []T) error {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
			return fmt.Errorf("marshal %s: %w", filepath.Base(path), err)
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// markdown renders the outcome-first report: outcome, run identity,
// counts, longitudinal summary, anomalies, evidence links.
func markdown(m Manifest, events []Event, sessions []SessionRecord) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Lifecycle run: %s, %s, seed %d\n\n", m.Profile, m.Length, m.Seed)
	fmt.Fprintf(&b, "Outcome: %s, %d sessions over %d days, %d anomalies, %.1fs runtime.\n\n",
		m.Outcome, m.Sessions, m.Days, m.Anomalies, m.RuntimeSeconds)
	fmt.Fprintf(&b, "Generation: %d attempts, %d failures.\n\n",
		m.GenerationAttempts, m.GenerationFailures)

	b.WriteString("## Run\n\n")
	fmt.Fprintf(&b, "- Profile: %s\n", m.Profile)
	fmt.Fprintf(&b, "- Length: %s (%d days from %s)\n", m.Length, m.Days, m.StartDate)
	fmt.Fprintf(&b, "- Actor: %s\n", m.Actor)
	fmt.Fprintf(&b, "- Vigor: %s\n", m.Vigor)
	fmt.Fprintf(&b, "- Feedback: %s\n", m.Feedback)
	fmt.Fprintf(&b, "- Seed: %d\n", m.Seed)
	fmt.Fprintf(&b, "- Code: %s\n", m.CodeSHA)
	fmt.Fprintf(&b, "- Oracle version: %d\n", m.OracleVersion)
	fmt.Fprintf(&b, "- Started: %s, finished: %s\n\n", m.StartedAt, m.FinishedAt)

	b.WriteString("## Counts\n\n")
	actions := map[string]int{}
	for _, s := range sessions {
		actions[s.Action]++
	}
	for _, action := range sortedKeys(actions) {
		fmt.Fprintf(&b, "- %s: %d days\n", action, actions[action])
	}
	kinds := map[string]int{}
	for _, e := range events {
		kinds[e.Kind]++
	}
	for _, kind := range sortedKeys(kinds) {
		fmt.Fprintf(&b, "- event %s: %d\n", kind, kinds[kind])
	}
	b.WriteString("\n")

	b.WriteString("## Longitudinal summary\n\n")
	if m.Days > 0 {
		fmt.Fprintf(&b, "- Sessions per week: %.2f\n", float64(m.Sessions)/(float64(m.Days)/7))
	}
	quality, qualityN := 0, 0
	duration, durationN := 0.0, 0
	metricSums := map[string]float64{}
	metricCounts := map[string]int{}
	for _, s := range sessions {
		if s.Quality != nil {
			qualityN++
			if *s.Quality {
				quality++
			}
		}
		if s.DurationMin > 0 {
			duration += float64(s.DurationMin)
			durationN++
		}
		for key, value := range s.Metrics {
			if strings.Contains(key, "challenge") || strings.Contains(key, "rate") ||
				key == "demand_ratio" || key == "favorite_retention_rate" ||
				key == "favorite_distinct_share" || key == "has_favorite" {
				metricSums[key] += value
				metricCounts[key]++
			}
		}
	}
	if qualityN > 0 {
		fmt.Fprintf(&b, "- Quality sessions: %d/%d (%.0f%%)\n",
			quality, qualityN, 100*float64(quality)/float64(qualityN))
	}
	if durationN > 0 {
		fmt.Fprintf(&b, "- Mean requested duration: %.0f min\n", duration/float64(durationN))
	}
	for _, key := range sortedKeys(metricCounts) {
		fmt.Fprintf(&b, "- Mean %s: %.2f over %d sessions\n",
			key, metricSums[key]/float64(metricCounts[key]), metricCounts[key])
	}
	b.WriteString("\n")

	b.WriteString("## Anomalies\n\n")
	anomalies := 0
	for _, s := range sessions {
		for _, anomaly := range s.Anomalies {
			fmt.Fprintf(&b, "- Day %d (%s): %s\n", s.Day, s.Date, anomaly)
			anomalies++
		}
	}
	if anomalies == 0 {
		b.WriteString("None.\n")
	}
	b.WriteString("\n## Evidence\n\n")
	b.WriteString("- [manifest.json](manifest.json)\n")
	b.WriteString("- [events.jsonl](events.jsonl)\n")
	b.WriteString("- [sessions.jsonl](sessions.jsonl)\n")
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
