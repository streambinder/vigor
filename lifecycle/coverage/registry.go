// Package coverage is the lifecycle feature-coverage registry and
// gate (cycle 087). Every user-facing app feature from the census
// carries its lifecycle fit, status, closing cycle and assertion,
// or its no-fit reason and alternative coverage. Feature counters
// derive from persisted session evidence alone, and the sweep gate
// fails when an enforced fit feature has zero exercises across a
// complete sweep. A fit feature whose closing cycle has not landed
// is pending: declared with its cycle, never silently omitted and
// never counted as covered. The cycle that lands a feature flips
// it to enforced in this registry, in the same change.
package coverage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/streambinder/vigor/lifecycle/report"
)

// Feature is one census row. Rows group sub-features where the
// census grouped them; the census totals (124 features, 79 with
// fit, 45 without) are recorded in matrix.md.
type Feature struct {
	ID     string
	Name   string
	Fit    bool
	Status string // covered, partial, absent, no-fit, not-in-product
	Cycle  string // closing cycle for a gap, empty when covered
	// Assertion names the oracle metric or anomaly, or the
	// counter evidence, that proves exercise. For no-fit and
	// not-in-product rows it carries the reason and the
	// alternative coverage.
	Assertion string
	// Enforced makes the sweep gate fail at zero exercises.
	// Only features the current harness exercises by design
	// are enforced; a pending feature flips when its cycle
	// lands the exercise or the guarantee slot.
	Enforced bool
}

// Registry is the census, in matrix order.
var Registry = []Feature{
	// Generation variants.
	{ID: "standard-generation", Name: "Standard harness generation", Fit: true, Status: "covered", Assertion: "session trained, oracle duration/type/equipment", Enforced: true},
	{ID: "explicit-program", Name: "Explicit program via prompt", Fit: true, Status: "partial", Cycle: "087", Assertion: "explicit_program_count, explicit_movement_missing anomaly"},
	{ID: "soft-pin", Name: "Soft pin via prompt (opener/named)", Fit: true, Status: "partial", Cycle: "087", Assertion: "pin_adherence metrics, silent_pin_loss anomaly"},
	{ID: "mobility", Name: "Mobility methodology", Fit: true, Status: "partial", Cycle: "087+090", Assertion: "methodology served check; guarantee slot in 090"},
	{ID: "flow-session", Name: "Flow session generate/complete/delete/list", Fit: true, Status: "covered", Cycle: "089", Assertion: "flow variant action, flow duration and pose oracle checks", Enforced: true},
	{ID: "plan-generate", Name: "Plan generate, day choice, gym context", Fit: true, Status: "covered", Cycle: "089", Assertion: "plan training served, plan_day_choice and gym context metrics", Enforced: true},
	{ID: "plan-postpone", Name: "Plan postpone at low readiness", Fit: true, Status: "partial", Cycle: "089", Assertion: "postpone outcome day, plan_postponed counter; readiness-conditional by design, no guarantee slot can force the model probe without faking readiness, unit regression proves the path"},
	{ID: "plan-deviations", Name: "Plan deviations view", Fit: true, Status: "covered", Cycle: "089", Assertion: "plan_deviation_count, plan_slot_unexplained anomaly", Enforced: true},
	{ID: "refine", Name: "Refine with critique", Fit: true, Status: "covered", Cycle: "089", Assertion: "refine variant action, refined training trained, original deleted", Enforced: true},
	{ID: "alternative-edit", Name: "Alternative random / catalog swap edit", Fit: true, Status: "covered", Cycle: "089", Assertion: "alternative-random and alternative-catalog variant actions", Enforced: true},
	{ID: "edit-override", Name: "Edit override dose/rest/skipped actuals", Fit: true, Status: "covered", Cycle: "089", Assertion: "edit-override variant action, dose/rest/skipped actuals", Enforced: true},
	{ID: "copy-training", Name: "Copy/clone own training", Fit: true, Status: "covered", Cycle: "089", Assertion: "copy-training variant action, copy_fidelity metric", Enforced: true},
	{ID: "partner-generation", Name: "Partner in generation", Fit: true, Status: "covered", Cycle: "089", Assertion: "partner_present metric, partner_missing anomaly, social seed partner", Enforced: true},
	{ID: "partner-add", Name: "Partner add after generation", Fit: true, Status: "covered", Cycle: "089", Assertion: "partner-add variant action, partner_count read back", Enforced: true},
	{ID: "custom-equipment-location", Name: "Custom equipment location (ad hoc)", Fit: true, Status: "covered", Cycle: "088", Assertion: "custom-location state action, session at the ad hoc gym", Enforced: true},
	{ID: "bodyweight-location", Name: "Bodyweight/no-equipment location", Fit: true, Status: "partial", Cycle: "090", Assertion: "pending: guarantee slot"},
	{ID: "session-goals", Name: "Session goals override", Fit: true, Status: "covered", Cycle: "089", Assertion: "session goals in generate request, session_goal_hit_rate", Enforced: true},
	{ID: "session-selection", Name: "Session muscles/type/flags/methodology", Fit: true, Status: "partial", Cycle: "087", Assertion: "methodology, requested muscle and flag checks", Enforced: true},
	{ID: "methodologies", Name: "Every methodology (emom/amrap/hiit/for_time)", Fit: true, Status: "absent", Cycle: "090", Assertion: "pending: vocabulary guarantee slots"},
	{ID: "type-flags-vocabulary", Name: "Type special; flags ballistic/olympic/unstable", Fit: true, Status: "absent", Cycle: "090", Assertion: "pending: vocabulary guarantee slots"},
	{ID: "unservable-flags", Name: "Flags bfr/variable_resistance", Fit: true, Status: "partial", Cycle: "090", Assertion: "declared unservable in catalog by construction; typed drop/re-plan is the coverage"},
	{ID: "duration-target", Name: "Duration and recommended duration (weekly target)", Fit: true, Status: "covered", Cycle: "089", Assertion: "weekly target read, duration_from_weekly_target session", Enforced: true},
	{ID: "still-sore", Name: "Still-sore chips", Fit: true, Status: "covered", Assertion: "still_sore declaration persisted per session", Enforced: true},
	{ID: "skip-warmup-cooldown", Name: "Skip warmup/cooldown toggle", Fit: true, Status: "covered", Cycle: "088", Assertion: "per-session skip_warmup toggle, phase check", Enforced: true},
	{ID: "generation-cancel-sse", Name: "Generation cancel/status SSE", Fit: false, Status: "no-fit", Assertion: "operational UI, no longitudinal effect; handler tests"},
	{ID: "delete-training", Name: "Delete training", Fit: true, Status: "covered", Cycle: "089", Assertion: "delete-training variant action, absence verified in list", Enforced: true},
	// Gyms, prompts, favorites, profile.
	{ID: "custom-gym", Name: "Custom gym create (equipment subset)", Fit: true, Status: "covered", Cycle: "088", Assertion: "gym-create state action, equipment subset assertion", Enforced: true},
	{ID: "gym-edit", Name: "Gym edit/delete/default switch mid-run", Fit: true, Status: "covered", Cycle: "088", Assertion: "gym-equipment, gym-delete and gym-default state actions", Enforced: true},
	{ID: "gym-prompt", Name: "Gym prompt create/edit", Fit: true, Status: "covered", Cycle: "088", Assertion: "gym-prompt state action, gym-source pin adherence post-edit", Enforced: true},
	{ID: "modifier-variants", Name: "Modifier variants (weights per modifier)", Fit: true, Status: "covered", Cycle: "088", Assertion: "modifier variants at gym create, served modifier metrics", Enforced: true},
	{ID: "favorite-modifier", Name: "Favorite modifier", Fit: false, Status: "not-in-product", Assertion: "does not exist: preferences hold exercises and equipment only; modifier coverage is gym variants plus served modifiers"},
	{ID: "sticky-prompt", Name: "Sticky/default prompt", Fit: true, Status: "covered", Cycle: "088", Assertion: "sticky-prompt state action, request-source pin adherence post-edit", Enforced: true},
	{ID: "session-prompt", Name: "Session prompt", Fit: true, Status: "partial", Cycle: "087", Assertion: "request-source pin adherence, silent_pin_loss anomaly", Enforced: true},
	{ID: "favorite-exercises", Name: "Favorite exercises", Fit: true, Status: "covered", Cycle: "088", Assertion: "favorite retention metrics, mid-run add/remove state actions", Enforced: true},
	{ID: "favorite-equipment", Name: "Favorite equipment", Fit: true, Status: "covered", Cycle: "088", Assertion: "favorite_equipment metrics, mid-run add/remove state actions", Enforced: true},
	{ID: "profile-fields", Name: "Profile goals/injuries/limitations/conditions", Fit: true, Status: "covered", Cycle: "088", Assertion: "profile state actions with backend goal cap, event effects", Enforced: true},
	{ID: "aversions", Name: "Aversions", Fit: true, Status: "covered", Cycle: "088", Assertion: "aversions seeded to backend via limitations proxy, aversions_seeded metric", Enforced: true},
	{ID: "language", Name: "Language", Fit: true, Status: "partial", Cycle: "090", Assertion: "pending: actor prompt in profile language"},
	{ID: "presentation", Name: "Avatar, theme, UI language local", Fit: false, Status: "no-fit", Assertion: "presentation only; app tests"},
	{ID: "auth-account", Name: "Auth/account/password/Google/unregister", Fit: false, Status: "no-fit", Assertion: "identity and security; handler tests"},
	{ID: "share-claim", Name: "Share/claim training and plan links, copy to user", Fit: false, Status: "no-fit", Assertion: "second real user; service tests. Partner seed covers pair generation"},
	{ID: "device-surfaces", Name: "Timers/audio/notifications/health permissions", Fit: false, Status: "no-fit", Assertion: "device surfaces; app tests"},
	// Plan builder.
	{ID: "plan-builder", Name: "Create plan (days/areas/blocks/slots/OR/dose)", Fit: true, Status: "covered", Cycle: "089", Assertion: "plan-create variant action or seed plan, plan sessions served", Enforced: true},
	{ID: "plan-edit", Name: "Edit/archive/restore plan mid-run", Fit: true, Status: "covered", Cycle: "089", Assertion: "plan-edit, plan-archive and plan-restore variant actions", Enforced: true},
	{ID: "plan-slot-modifiers", Name: "Plan slot modifiers", Fit: true, Status: "covered", Cycle: "089", Assertion: "plan_slot_modifier_count and served count metrics", Enforced: true},
	// Feedback and health.
	{ID: "slider-feedback", Name: "Slider per exercise", Fit: true, Status: "covered", Assertion: "feedback variants both/slider-only/challenge-only", Enforced: true},
	{ID: "muscle-challenge", Name: "Muscle challenge", Fit: true, Status: "covered", Assertion: "challenge rates, muscle_challenge persisted", Enforced: true},
	{ID: "joint-pain", Name: "Joint pain", Fit: true, Status: "covered", Assertion: "joint_pain_count metric", Enforced: true},
	{ID: "message", Name: "Message free text", Fit: true, Status: "partial", Cycle: "090", Assertion: "comment rides with feedback today; always rides in 090"},
	{ID: "actuals", Name: "Actuals reps/duration/weight/skipped", Fit: true, Status: "covered", Assertion: "skipped_rate and deviation actuals", Enforced: true},
	{ID: "feedback-update", Name: "Feedback update/clear after submit", Fit: true, Status: "absent", Cycle: "090", Assertion: "pending: actor feedback edit"},
	{ID: "pending-feedback", Name: "Pending feedback recovery", Fit: true, Status: "covered", Cycle: "089", Assertion: "progress read, pending_feedback_count as served", Enforced: true},
	{ID: "health-sync", Name: "Health sync modes (rich/sparse/sleep/phone/off)", Fit: true, Status: "covered", Assertion: "seed and daily sync per profile mode", Enforced: true},
	{ID: "health-external", Name: "External workout sessions in health", Fit: true, Status: "absent", Cycle: "090", Assertion: "pending: external action synced as health session"},
	{ID: "health-steps-delay", Name: "Steps, sync delay", Fit: true, Status: "absent", Cycle: "090", Assertion: "pending: steps and delay in health generation"},
	{ID: "health-disconnect", Name: "Health disconnect mid-run", Fit: true, Status: "partial", Cycle: "090", Assertion: "seed flag today; mid-run disconnect in 090"},
	{ID: "readiness", Name: "Readiness today and drivers", Fit: true, Status: "partial", Cycle: "087", Assertion: "actor sees readiness, obedience disposes, readiness metric", Enforced: true},
	{ID: "progress-history", Name: "Progress / weekly target / history", Fit: true, Status: "covered", Cycle: "089", Assertion: "progress-read variant action, weekly target and history metrics", Enforced: true},
}

// ByID returns the registry row for an ID.
func ByID(id string) (Feature, bool) {
	for _, feature := range Registry {
		if feature.ID == id {
			return feature, true
		}
	}
	return Feature{}, false
}

// Count derives feature counters from session evidence. A counter
// increments only when the persisted record proves the exercise:
// the intention as proposed, the served training, or an oracle
// metric. Features without evidence in the record stay at zero;
// the gate, not the counter, decides what zero means.
func Count(sessions []report.SessionRecord) map[string]int {
	counters := map[string]int{}
	for _, feature := range Registry {
		counters[feature.ID] = 0
	}
	for _, session := range sessions {
		countSession(counters, session)
	}
	return counters
}

func countSession(counters map[string]int, s report.SessionRecord) {
	intention := s.Intention
	metric := func(key string) float64 { return s.Metrics[key] }
	trained := s.Action == "train" && s.TrainingID != ""
	if trained {
		counters["standard-generation"]++
		counters["slider-feedback"]++
		counters["actuals"]++
		counters["health-sync"]++
	}
	if metric("explicit_program_count") > 0 {
		counters["explicit-program"]++
	}
	if _, ok := s.Metrics["pin_adherence"]; ok {
		counters["soft-pin"]++
	}
	if s.Training != nil && s.Training.Methodology == "mobility" {
		counters["mobility"]++
	}
	if s.Training != nil && s.Training.PlanID != nil {
		counters["plan-generate"]++
		counters["plan-builder"]++
		if _, ok := s.Metrics["plan_deviation_count"]; ok {
			counters["plan-deviations"]++
		}
	}
	if metric("partner_present") > 0 {
		counters["partner-generation"]++
	}
	if intention != nil {
		if intention.Prompt != "" && trained {
			counters["session-prompt"]++
		}
		if intention.Type != "" || intention.Methodology != "" ||
			len(intention.Flags) > 0 || len(intention.Muscles) > 0 {
			if trained {
				counters["session-selection"]++
			}
		}
		if intention.Comment != "" && trained {
			counters["message"]++
		}
	}
	if len(s.StillSore) > 0 {
		counters["still-sore"]++
	}
	if _, ok := s.Metrics["favorite_count"]; ok {
		counters["favorite-exercises"]++
	}
	if _, ok := s.Metrics["favorite_equipment_count"]; ok {
		counters["favorite-equipment"]++
	}
	if len(s.MuscleChallenge) > 0 {
		counters["muscle-challenge"]++
	}
	if _, ok := s.Metrics["joint_pain_count"]; ok {
		counters["joint-pain"]++
	}
	if _, ok := s.Metrics["readiness"]; ok {
		counters["readiness"]++
	}
	for _, action := range s.StateActions {
		switch action.Kind {
		case "gym-create":
			counters["custom-gym"]++
			if len(action.ModifierVariants) > 0 {
				counters["modifier-variants"]++
			}
		case "custom-location":
			counters["custom-equipment-location"]++
		case "gym-equipment", "gym-delete", "gym-default":
			counters["gym-edit"]++
		case "gym-prompt":
			counters["gym-prompt"]++
		case "gym-modifier-variants":
			counters["modifier-variants"]++
		case "sticky-prompt":
			counters["sticky-prompt"]++
		case "favorite-exercise-add", "favorite-exercise-remove":
			counters["favorite-exercises"]++
		case "favorite-equipment-add", "favorite-equipment-remove":
			counters["favorite-equipment"]++
		case "profile-goals", "profile-limitations",
			"profile-conditions", "profile-injury":
			counters["profile-fields"]++
		}
	}
	if intention != nil && intention.SkipWarmup != nil && trained {
		counters["skip-warmup-cooldown"]++
	}
	if metric("modifier_variant_count") > 0 && trained {
		counters["modifier-variants"]++
	}
	if metric("aversions_seeded") > 0 {
		counters["aversions"]++
	}
	// Generation variants (cycle 089): counters derive from
	// applied variant actions and their persisted metrics.
	for _, action := range s.VariantActions {
		switch action.Kind {
		case "flow":
			counters["flow-session"]++
		case "refine":
			counters["refine"]++
		case "alternative-random", "alternative-catalog":
			counters["alternative-edit"]++
		case "edit-override":
			counters["edit-override"]++
		case "copy-training":
			counters["copy-training"]++
		case "partner-add":
			counters["partner-add"]++
		case "delete-training":
			counters["delete-training"]++
		case "plan-create":
			counters["plan-builder"]++
		case "plan-edit", "plan-archive", "plan-restore":
			counters["plan-edit"]++
		case "progress-read":
			counters["progress-history"]++
			counters["pending-feedback"]++
			counters["duration-target"]++
		}
	}
	if intention != nil && len(intention.Goals) > 0 && trained {
		counters["session-goals"]++
	}
	if metric("duration_from_weekly_target") > 0 {
		counters["duration-target"]++
	}
	if metric("plan_postponed") > 0 {
		counters["plan-postpone"]++
	}
	if metric("plan_slot_modifier_count") > 0 {
		counters["plan-slot-modifiers"]++
	}
	if _, ok := s.Metrics["pending_feedback_count"]; ok {
		counters["pending-feedback"]++
	}
	// An external action today is latent fatigue only, never
	// synced as a health session: health-external stays at
	// zero until cycle 090 syncs it. Counting the action
	// would fake the exercise.
}

// Gate judges counters over a complete sweep: enforced fit
// features at zero are missing and fail the gate; fit features
// not yet enforced are pending, returned for the report with
// their closing cycle. No-fit rows never gate.
func Gate(counters map[string]int) (missing, pending []Feature) {
	for _, feature := range Registry {
		if !feature.Fit || counters[feature.ID] > 0 {
			continue
		}
		if feature.Enforced {
			missing = append(missing, feature)
		} else {
			pending = append(pending, feature)
		}
	}
	return missing, pending
}

// CheckDirs gates a sweep of run directories: every manifest must
// record a complete outcome, counters re-derive from the
// sessions.jsonl evidence, and the gate verdict is the error.
// The returned summary names counters, pending features with
// their cycles, and the missing enforced features on failure.
func CheckDirs(dirs []string) (string, error) {
	if len(dirs) == 0 {
		return "", fmt.Errorf("coverage check: no run directories")
	}
	var sessions []report.SessionRecord
	for _, dir := range dirs {
		manifest, err := readManifest(dir)
		if err != nil {
			return "", err
		}
		if manifest.Outcome != "complete" {
			return "", fmt.Errorf(
				"coverage check: %s outcome %q, gate needs a complete sweep",
				dir, manifest.Outcome)
		}
		rows, err := readSessions(dir)
		if err != nil {
			return "", err
		}
		sessions = append(sessions, rows...)
	}
	counters := Count(sessions)
	missing, pending := Gate(counters)
	var b strings.Builder
	fmt.Fprintf(&b, "coverage sweep: %d runs, %d session records\n",
		len(dirs), len(sessions))
	for _, feature := range Registry {
		if feature.Fit {
			fmt.Fprintf(&b, "- %s: %d\n", feature.ID, counters[feature.ID])
		}
	}
	if len(pending) > 0 {
		b.WriteString("pending (declared, closing cycle):\n")
		for _, feature := range pending {
			fmt.Fprintf(&b, "- %s (%s)\n", feature.ID, feature.Cycle)
		}
	}
	if len(missing) > 0 {
		names := make([]string, 0, len(missing))
		for _, feature := range missing {
			names = append(names, feature.ID)
		}
		sort.Strings(names)
		return b.String(), fmt.Errorf(
			"coverage gate: enforced features with zero exercises: %s",
			strings.Join(names, ", "))
	}
	b.WriteString("coverage gate: green\n")
	return b.String(), nil
}

func readManifest(dir string) (report.Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return report.Manifest{}, fmt.Errorf("coverage check: %w", err)
	}
	var manifest report.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return report.Manifest{}, fmt.Errorf("coverage check: %s manifest: %w", dir, err)
	}
	return manifest, nil
}

func readSessions(dir string) ([]report.SessionRecord, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "sessions.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("coverage check: %w", err)
	}
	var rows []report.SessionRecord
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var row report.SessionRecord
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("coverage check: %s sessions: %w", dir, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}
