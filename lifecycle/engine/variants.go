package engine

import (
	"fmt"
	"strings"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/oracle"
	"github.com/streambinder/vigor/lifecycle/report"
)

// Generation variants (cycle 089). The actor proposes
// variant actions in a closed schema; seeded guarantee
// slots schedule every variant in a run of at least 30
// days so coverage never depends on actor whim. Session
// variants queue on train days in guaranteeQueue order;
// standalone variants land on fixed simulated days. The
// profile refine and swap propensities drive bounded
// repeats after the guarantee queue completes.

// guaranteeQueue is the declared session-variant order.
var guaranteeQueue = []string{
	"session-goals", "partner-generation", "refine",
	"alternative-edit", "partner-add", "plan", "plan-day",
	"copy-training", "plan-restore-session", "weekly-duration",
}

// standaloneKinds execute on any day, train or rest.
var standaloneKinds = map[string]bool{
	"flow": true, "progress-read": true, "plan-create": true,
	"plan-edit": true, "plan-archive": true,
	"plan-restore": true, "delete-training": true,
}

// sessionKinds act on the served training of a train day.
var sessionKinds = map[string]bool{
	"refine": true, "alternative-random": true,
	"alternative-catalog": true, "edit-override": true,
	"copy-training": true, "partner-add": true,
	"plan-day": true,
}

// maxVariantAttempts bounds guarantee retries: a variant
// that keeps failing surfaces as a run failure, never a
// silent omission.
const maxVariantAttempts = 3

// maxPropensityRepeats bounds propensity-driven repeats of
// refine and swap after the guarantee queue.
const maxPropensityRepeats = 2

type variantContext struct {
	cfg      Config
	live     *liveState
	rec      *report.SessionRecord
	record   func(int, time.Time, string, string)
	dayIndex int
	date     time.Time
	days     int
	notes    *[]string
}

func (vc *variantContext) note(format string, args ...any) {
	detail := fmt.Sprintf(format, args...)
	vc.record(vc.dayIndex, vc.date, "variant", detail)
	*vc.notes = append(*vc.notes,
		fmt.Sprintf("%s variant: %s", vc.date.Format("2006-01-02"), detail))
}

func (vc *variantContext) applied(action actor.VariantAction, metrics map[string]float64) {
	vc.rec.VariantActions = append(vc.rec.VariantActions, action)
	for key, value := range metrics {
		vc.rec.Metrics[key] = value
	}
	vc.rec.Metrics["variant_action_count"] = float64(len(vc.rec.VariantActions))
}

// dispose runs one standalone variant through the adapter
// and records the outcome. A failure records evidence and
// reports false so the guarantee retries on a later day;
// after maxVariantAttempts it fails loud.
func (vc *variantContext) dispose(action actor.VariantAction) (bool, error) {
	live := vc.live
	switch action.Kind {
	case "plan-create":
		if live.planActive {
			return false, nil
		}
	case "plan-edit", "plan-archive", "plan-restore":
		if !live.planActive {
			return false, nil
		}
		if action.Kind == "plan-archive" && live.planArchived {
			return false, nil
		}
		if action.Kind == "plan-restore" && !live.planArchived {
			return false, nil
		}
	case "delete-training":
		if live.lastTrainingID == "" {
			return false, nil
		}
	}
	req := VariantRequest{
		Kind: action.Kind, Text: action.Text,
		DurationMin: action.DurationMin, Muscles: action.Muscles,
		Profile: live.actorProfile(),
	}
	if action.Kind == "delete-training" {
		req.TrainingID = live.lastTrainingID
	}
	result, err := vc.cfg.Adapter.Variant(req)
	if err != nil {
		live.variantAttempts[action.Kind]++
		vc.rec.Metrics["variant_failed_"+strings.ReplaceAll(action.Kind, "-", "_")] = 1
		vc.note("%s failed (attempt %d): %v",
			action.Kind, live.variantAttempts[action.Kind], err)
		if live.variantAttempts[action.Kind] >= maxVariantAttempts {
			return false, fmt.Errorf("variant %s day %d: %w",
				action.Kind, vc.dayIndex, err)
		}
		return false, nil
	}
	metrics := result.Metrics
	if metrics == nil {
		metrics = map[string]float64{}
	}
	switch action.Kind {
	case "plan-create":
		live.planActive, live.planCreated = true, true
		live.planArchived = false
		metrics["plan_created"] = 1
	case "plan-archive":
		live.planArchived = true
		metrics["plan_archived"] = 1
	case "plan-restore":
		live.planArchived = false
		live.planRestored = true
		metrics["plan_restored"] = 1
	case "plan-edit":
		metrics["plan_edited"] = 1
	case "delete-training":
		metrics["training_deleted"] = 1
		live.lastTrainingID = ""
		live.lastExerciseIDs = nil
	case "progress-read":
		metrics["progress_read"] = 1
		if low, high := metrics["recommended_duration_min"],
			metrics["recommended_duration_max"]; low > 0 && high >= low {
			live.recommendedDuration = int((low + high) / 2)
		}
	case "flow":
		metrics["flow_session"] = 1
		flow := oracle.EvaluateFlow(
			int(metrics["flow_duration_min"]),
			int(metrics["flow_pose_count"]))
		for key, value := range flow.Metrics {
			metrics[key] = value
		}
		vc.rec.Anomalies = append(vc.rec.Anomalies, flow.Anomalies...)
	}
	vc.applied(action, metrics)
	live.variantDone[action.Kind] = true
	vc.note("%s applied %s", action.Kind, result.Detail)
	return true, nil
}

// standaloneVariants executes actor-proposed standalone
// variants and the fixed-day guarantee slots for the day.
func (vc *variantContext) standaloneVariants(intention actor.DayIntention) error {
	for _, action := range intention.VariantActions {
		if standaloneKinds[action.Kind] {
			if _, err := vc.dispose(action); err != nil {
				return err
			}
		} else if intention.Action != "train" {
			vc.note("%s skipped: session variant on a %s day",
				action.Kind, intention.Action)
		}
	}
	if vc.days < 30 {
		return nil
	}
	live := vc.live
	guarantee := map[int]actor.VariantAction{
		3:  {Kind: "plan-create", Text: "Lifecycle plan"},
		4:  {Kind: "progress-read"},
		6:  {Kind: "flow", DurationMin: 15, Text: "gentle mobility flow"},
		12: {Kind: "plan-edit", Text: "Lifecycle plan (edited)"},
		15: {Kind: "plan-archive"},
		17: {Kind: "plan-restore"},
		24: {Kind: "progress-read"},
	}
	if action, ok := guarantee[vc.dayIndex]; ok {
		if action.Kind == "progress-read" || !live.variantDone[action.Kind] {
			if _, err := vc.dispose(action); err != nil {
				return err
			}
		}
	}
	// A created plan archives again once the guarantee
	// queue completes, so standard generation resumes.
	if live.planCreated && live.planActive && !live.planArchived &&
		live.queueComplete() && !live.variantDone["plan-final-archive"] {
		done, err := vc.dispose(actor.VariantAction{Kind: "plan-archive"})
		if err != nil {
			return err
		}
		if done {
			live.variantDone["plan-final-archive"] = true
			vc.rec.Metrics["plan_final_archive"] = 1
		}
	}
	return nil
}

func (s *liveState) queueComplete() bool {
	for _, kind := range guaranteeQueue {
		if !s.variantDone[kind] {
			return false
		}
	}
	return true
}

// nextQueueItem returns the first guarantee session variant
// whose preconditions hold today. A blocked item (plan
// archived, no training to copy yet) stays pending and the
// next eligible item runs, so a rest-heavy actor still
// exercises the queue inside the month.
func (s *liveState) nextQueueItem() string {
	for _, kind := range guaranteeQueue {
		if s.variantDone[kind] {
			continue
		}
		switch kind {
		case "plan", "plan-day":
			if s.planArchived {
				continue
			}
		case "plan-restore-session":
			if !s.planActive || s.planArchived || !s.planRestored {
				continue
			}
		case "copy-training":
			if s.lastTrainingID == "" {
				continue
			}
		}
		return kind
	}
	return ""
}

// sessionGoals picks the guarantee session-goals override:
// the first vocabulary goal the profile does not declare,
// else the declared goals reversed. No goal is hardcoded.
func (s *liveState) sessionGoals() []string {
	for _, goal := range s.vocab.Goals {
		if !containsString(s.profile.Goals, goal) {
			return []string{goal}
		}
	}
	goals := append([]string(nil), s.profile.Goals...)
	for i, j := 0, len(goals)-1; i < j; i, j = i+1, j-1 {
		goals[i], goals[j] = goals[j], goals[i]
	}
	return goals
}

// catalogSwapExercise picks the catalog swap target: a
// favorite exercise the session does not serve, else a
// vocabulary exercise in day rotation.
func (s *liveState) catalogSwapExercise(served map[string]bool, day int) string {
	for _, id := range s.profile.FavoriteExercises {
		if !served[id] {
			return id
		}
	}
	if len(s.vocab.Exercises) == 0 {
		return ""
	}
	for offset := range s.vocab.Exercises {
		id := s.vocab.Exercises[(day+offset)%len(s.vocab.Exercises)]
		if !served[id] {
			return id
		}
	}
	return ""
}

// workActivities flattens the served work in order.
func workActivities(served Served) []athlete.Activity {
	var work []athlete.Activity
	for _, act := range served.Activities {
		if act.Phase == "" || strings.EqualFold(act.Phase, "work") {
			work = append(work, act)
		}
	}
	return work
}

// applyAlternativeEdit disposes the alternative and edit
// overrides on the execution actuals (cycle 089): a random
// alternative from the backend, a catalog swap, a dose and
// rest override, and a skipped activity, each on a distinct
// work activity when the session carries enough. The
// persisted actuals are exact; the latent execution stays
// the prescribed-dose approximation.
func (vc *variantContext) applyAlternativeEdit(
	served Served, exec *athlete.Execution, kinds map[string]bool,
) {
	work := workActivities(served)
	if len(work) == 0 {
		return
	}
	if exec.Actuals == nil {
		exec.Actuals = map[string]athlete.Actual{}
	}
	servedIDs := map[string]bool{}
	for _, act := range served.Activities {
		servedIDs[act.ExerciseID] = true
	}
	index := 0
	next := func() (athlete.Activity, bool) {
		if index >= len(work) {
			return athlete.Activity{}, false
		}
		act := work[index]
		index++
		return act, true
	}
	dose := func(act athlete.Activity) athlete.Actual {
		actual := athlete.Actual{}
		if act.Reps > 0 {
			reps := act.Reps
			actual.Reps = &reps
		} else if act.DurationSec > 0 {
			duration := act.DurationSec
			actual.DurationSec = &duration
		} else {
			reps := 10
			actual.Reps = &reps
		}
		return actual
	}
	if kinds["alternative-random"] {
		if act, ok := next(); ok {
			result, err := vc.cfg.Adapter.Variant(VariantRequest{
				Kind: "alternative-random", TrainingID: served.TrainingID,
				ActivityID: act.ID, ExerciseID: act.ExerciseID,
				Profile: vc.live.actorProfile(),
			})
			if err != nil || result.ExerciseID == "" ||
				result.ExerciseID == act.ExerciseID {
				vc.rec.Metrics["alternative_random_failed"] = 1
				vc.note("alternative-random failed: %v", err)
			} else {
				actual := dose(act)
				if result.Reps != nil {
					actual.Reps, actual.DurationSec = result.Reps, nil
				}
				if result.DurationSec != nil {
					actual.DurationSec, actual.Reps = result.DurationSec, nil
				}
				actual.RestSec = result.RestSec
				actual.WeightKG = result.WeightKG
				actual.ExerciseID = result.ExerciseID
				exec.Actuals[act.ID] = actual
				vc.applied(actor.VariantAction{Kind: "alternative-random"},
					map[string]float64{"alternative_random": 1})
				vc.note("alternative-random %s -> %s",
					act.ExerciseID, result.ExerciseID)
			}
		}
	}
	if kinds["alternative-catalog"] {
		if act, ok := next(); ok {
			target := vc.live.catalogSwapExercise(servedIDs, vc.dayIndex)
			if target == "" || target == act.ExerciseID {
				vc.rec.Metrics["alternative_catalog_failed"] = 1
			} else {
				actual := dose(act)
				rest := act.RestAfterSec + 15
				actual.RestSec = &rest
				actual.ExerciseID = target
				exec.Actuals[act.ID] = actual
				vc.applied(actor.VariantAction{
					Kind: "alternative-catalog", Exercise: target,
				}, map[string]float64{"alternative_catalog": 1})
				vc.note("alternative-catalog %s -> %s", act.ExerciseID, target)
			}
		}
	}
	if kinds["edit-override"] {
		overrides := 0
		if act, ok := next(); ok {
			actual := exec.Actuals[act.ID]
			if act.Reps > 0 {
				reps := act.Reps + 2
				actual.Reps = &reps
			} else if act.DurationSec > 0 {
				duration := act.DurationSec + 10
				actual.DurationSec = &duration
			}
			if act.WeightKG > 0 {
				weight := act.WeightKG + 2.5
				actual.WeightKG = &weight
			}
			rest := act.RestAfterSec + 30
			actual.RestSec = &rest
			exec.Actuals[act.ID] = actual
			overrides++
		}
		if act, ok := next(); ok {
			exec.Actuals[act.ID] = athlete.Actual{Skipped: true}
			overrides++
		}
		if overrides > 0 {
			vc.applied(actor.VariantAction{Kind: "edit-override"},
				map[string]float64{
					"edit_override_count": float64(overrides),
				})
			vc.note("edit-override dose/rest/skipped on %d activities", overrides)
		}
	}
}

// copyFidelity is the share of source work exercises the
// clone serves, by multiset.
func copyFidelity(source, clone []string) float64 {
	if len(source) == 0 {
		return 0
	}
	counts := map[string]int{}
	for _, id := range clone {
		counts[id]++
	}
	hit := 0
	for _, id := range source {
		if counts[id] > 0 {
			counts[id]--
			hit++
		}
	}
	return float64(hit) / float64(len(source))
}

func boolFloat64(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
