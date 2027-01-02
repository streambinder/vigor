package oracle

import (
	"fmt"

	"github.com/streambinder/vigor/model"

	"github.com/streambinder/vigor/lifecycle/athlete"
)

// checkFavoriteEquipment measures favorite-equipment retention
// (cycle 087): work activities using at least one favorite
// equipment item, as count and share. The metric records even
// at zero when the profile declares favorite equipment, so a
// run mean is a real measurement, never an absent key.
func checkFavoriteEquipment(in Input, work []athlete.Activity, res *Result) {
	if len(in.Profile.FavoriteEquipment) == 0 {
		return
	}
	favorites := map[string]bool{}
	for _, id := range in.Profile.FavoriteEquipment {
		favorites[id] = true
	}
	count := 0
	for _, act := range work {
		for _, equipment := range act.Equipment {
			if favorites[equipment] {
				count++
				break
			}
		}
	}
	res.Metrics["favorite_equipment_count"] = float64(count)
	res.Metrics["has_favorite_equipment"] = boolFloat(count > 0)
	if len(work) > 0 {
		res.Metrics["favorite_equipment_share"] = round2(
			float64(count) / float64(len(work)))
	}
}

// checkSelection judges the declared session selection (cycle
// 087): the served methodology against the requested one,
// every requested muscle trained as primary, every requested
// flag present on work. An explicit program carries its own
// selection, so muscle and flag misses measure without an
// anomaly there; the methodology check still applies, since
// the served record names what was served.
func checkSelection(in Input, work []athlete.Activity, res *Result) {
	if in.Training != nil && in.Training.PlanID != nil {
		// A plan-generated session follows the plan
		// prescription, not the declared session selection:
		// plan fidelity judges it instead.
		return
	}
	if in.Training != nil && in.Training.Methodology != "" {
		res.Metrics["methodology_served"] = 1
		if in.RequestedMethodology != "" &&
			in.Training.Methodology != in.RequestedMethodology {
			res.Anomalies = append(res.Anomalies, fmt.Sprintf(
				"methodology_mismatch: served %s, requested %s",
				in.Training.Methodology, in.RequestedMethodology))
		}
	}
	if len(in.RequestedMuscles) > 0 {
		primary := map[string]bool{}
		for _, act := range work {
			for _, muscle := range act.PrimaryMuscles {
				primary[muscle] = true
			}
		}
		hit := 0
		for _, muscle := range in.RequestedMuscles {
			if primary[muscle] {
				hit++
			} else if !in.ExplicitProgram {
				res.Anomalies = append(res.Anomalies, fmt.Sprintf(
					"requested_muscle_missing: %s not trained as primary", muscle))
			}
		}
		res.Metrics["requested_muscle_hit_rate"] = round2(
			float64(hit) / float64(len(in.RequestedMuscles)))
	}
	if len(in.RequestedFlags) > 0 {
		present := map[string]bool{}
		for _, act := range work {
			for _, flag := range act.Flags {
				present[flag] = true
			}
		}
		hit := 0
		for _, flag := range in.RequestedFlags {
			if present[flag] {
				hit++
			} else if !in.ExplicitProgram {
				res.Anomalies = append(res.Anomalies, fmt.Sprintf(
					"requested_flag_missing: %s on no work activity", flag))
			}
		}
		res.Metrics["requested_flag_hit_rate"] = round2(
			float64(hit) / float64(len(in.RequestedFlags)))
	}
}

// checkPromptAdherence judges bound prompt elements and
// exclusions (cycle 087). A bound element served counts
// toward pin adherence, overall and per prompt source. A
// bound element missing with a recorded conflict loss is a
// designed outcome; missing without one is a silent loss,
// and in an explicit program a missing movement. An excluded
// exercise served is a contraindication or avoid breach.
func checkPromptAdherence(in Input, res *Result) {
	served := map[string]bool{}
	for _, act := range in.Activities {
		served[act.ExerciseID] = true
	}
	total, hit := 0, 0
	bySource := map[string][2]int{}
	for _, element := range in.ExplicitElements {
		if element.ExerciseID == "" {
			continue
		}
		if element.Kind == "exclusion" {
			// An exclusion element is an avoid ask: not
			// served is adherence, served is the breach.
			res.Metrics["exclusion_count"]++
			if served[element.ExerciseID] {
				res.Metrics["exclusion_served_count"]++
				res.Anomalies = append(res.Anomalies, fmt.Sprintf(
					"excluded_exercise_served: %s (%s)", element.ExerciseID, element.Source))
			}
			continue
		}
		total++
		counts := bySource[element.Source]
		counts[0]++
		if served[element.ExerciseID] {
			hit++
			counts[1]++
		} else if !element.Explained {
			kind := "silent_pin_loss"
			if in.ExplicitProgram {
				kind = "explicit_movement_missing"
			}
			res.Anomalies = append(res.Anomalies, fmt.Sprintf(
				"%s: %s (%s, %s) not served, no recorded conflict loss",
				kind, element.ExerciseID, element.Kind, element.Source))
		}
		bySource[element.Source] = counts
	}
	if total > 0 {
		res.Metrics["pin_count"] = float64(total)
		res.Metrics["pin_adherence"] = round2(float64(hit) / float64(total))
		for source, counts := range bySource {
			res.Metrics["pin_adherence_"+source] = round2(
				float64(counts[1]) / float64(counts[0]))
		}
	}
	// The selection excluded list is the model record with
	// free-text reasons (recent, coverage, contraindicated):
	// serving one measures, it does not breach. The bound
	// exclusion element above is the deterministic avoid ask.
	breaches := 0
	for _, id := range in.ExcludedExerciseIDs {
		if served[id] {
			breaches++
		}
	}
	if len(in.ExcludedExerciseIDs) > 0 {
		res.Metrics["excluded_count"] = float64(len(in.ExcludedExerciseIDs))
		res.Metrics["excluded_served_count"] = float64(breaches)
	}
}

// checkPartner judges pair generation (cycle 087).
func checkPartner(in Input, res *Result) {
	if in.Training != nil && in.Training.PlanID != nil {
		// Plan generation carries no partner request.
		return
	}
	res.Metrics["partner_requested"] = boolFloat(in.PartnerRequested)
	res.Metrics["partner_present"] = boolFloat(in.PartnerPresent)
	if in.PartnerRequested && !in.PartnerPresent {
		res.Anomalies = append(res.Anomalies,
			"partner_missing: partner requested, none on the served training")
	}
}

// checkPlanFidelity judges a plan-generated training against
// its snapshot (cycle 087): fidelity is the share of snapshot
// slots served by one of their alternatives, deviations count
// by record, and a slot neither served nor explained by a
// deviation record is an unexplained departure. A kept
// deviation serves its slot by design.
func checkPlanFidelity(in Input, res *Result) {
	if in.Training == nil || in.Training.PlanID == nil {
		return
	}
	deviations := in.Training.PlanDeviations.Data()
	res.Metrics["plan_deviation_count"] = float64(len(deviations))
	explained := map[string]bool{}
	for _, deviation := range deviations {
		if deviation.SlotID != "" {
			explained[deviation.SlotID] = true
		}
		if deviation.ReplacementID != "" {
			explained[deviation.ReplacementID] = true
		}
	}
	snapshot := in.Training.PlanSnapshot.Data()
	if snapshot == nil {
		return
	}
	// Plan slot modifiers (cycle 089): alternatives carrying
	// a modifier prescription, and served activities whose
	// modifiers intersect that prescription.
	slotModifiers := map[string]bool{}
	modifierAlternatives := 0
	for _, block := range planBlocks(snapshot) {
		for _, slot := range block {
			for _, modifier := range slot.modifiers {
				slotModifiers[modifier] = true
				modifierAlternatives++
			}
		}
	}
	res.Metrics["plan_slot_modifier_count"] = float64(modifierAlternatives)
	servedModifiers := 0
	for _, act := range in.Activities {
		for _, modifier := range act.Modifiers {
			if slotModifiers[modifier] {
				servedModifiers++
				break
			}
		}
	}
	res.Metrics["plan_slot_modifier_served_count"] = float64(servedModifiers)
	served := map[string]bool{}
	for _, act := range in.Activities {
		served[act.ExerciseID] = true
	}
	slots, hit := 0, 0
	blocks := planBlocks(snapshot)
	for _, block := range blocks {
		for _, slot := range block {
			slots++
			servedSlot := false
			for _, id := range slot.alternatives {
				if served[id] {
					servedSlot = true
				}
			}
			if servedSlot {
				hit++
			} else if !explained[slot.id] {
				res.Anomalies = append(res.Anomalies, fmt.Sprintf(
					"plan_slot_unexplained: slot %s neither served nor deviated",
					slot.id))
			}
		}
	}
	if slots > 0 {
		res.Metrics["plan_slot_count"] = float64(slots)
		res.Metrics["plan_fidelity"] = round2(float64(hit) / float64(slots))
	}
}

type slotView struct {
	id           string
	alternatives []string
	modifiers    []string
}

// planBlocks flattens the snapshot areas into slot views, in
// prescription order: warmup, work sections, cooldown.
func planBlocks(day *model.PlanDay) [][]slotView {
	var out [][]slotView
	add := func(blocks []model.PlanBlock) {
		for _, block := range blocks {
			var views []slotView
			for _, slot := range block.Slots {
				view := slotView{id: slot.ID}
				for _, alternative := range slot.Alternatives {
					view.alternatives = append(view.alternatives, alternative.ExerciseID)
					view.modifiers = append(view.modifiers, alternative.Modifiers...)
				}
				views = append(views, view)
			}
			out = append(out, views)
		}
	}
	add(day.Warmup)
	for _, section := range day.Work {
		add(section.Blocks)
	}
	add(day.Cooldown)
	return out
}

// checkServedModifiers measures served modifiers (cycle 088):
// work activities carrying a modifier, the distinct modifier
// count, and how often a served weighted modifier weight is
// one of the active gym declared variants. The variant match
// is a metric, not an anomaly: the backend guides the load
// prompt with the variants and enforces no deterministic
// rule the oracle could assert.
func checkServedModifiers(in Input, work []athlete.Activity, res *Result) {
	served := 0
	distinct := map[string]bool{}
	variantServed, variantMatched := 0, 0
	for _, act := range work {
		if len(act.Modifiers) > 0 {
			served++
		}
		for _, modifier := range act.Modifiers {
			distinct[modifier] = true
			weights, declared := in.ModifierVariants[modifier]
			if !declared {
				continue
			}
			variantServed++
			for _, weight := range weights {
				if act.WeightKG == weight {
					variantMatched++
					break
				}
			}
		}
	}
	res.Metrics["served_modifier_count"] = float64(served)
	res.Metrics["served_modifier_distinct"] = float64(len(distinct))
	res.Metrics["modifier_variant_count"] = float64(len(in.ModifierVariants))
	res.Metrics["modifier_variant_served_count"] = float64(variantServed)
	if variantServed > 0 {
		res.Metrics["modifier_variant_weight_match_rate"] = round2(
			float64(variantMatched) / float64(variantServed))
	}
}

// checkSessionGoals judges the session goals override
// (cycle 089): every requested goal stands on the served
// training record. A training without recorded goals
// measures without an anomaly: the record, not the
// request, is what the oracle can judge.
func checkSessionGoals(in Input, res *Result) {
	if len(in.SessionGoals) == 0 {
		return
	}
	res.Metrics["session_goal_count"] = float64(len(in.SessionGoals))
	if in.Training == nil || len(in.Training.Goals) == 0 {
		return
	}
	served := map[string]bool{}
	for _, goal := range in.Training.Goals {
		served[goal] = true
	}
	hit := 0
	for _, goal := range in.SessionGoals {
		if served[goal] {
			hit++
		} else {
			res.Anomalies = append(res.Anomalies, fmt.Sprintf(
				"session_goals_mismatch: %s not on the served training", goal))
		}
	}
	res.Metrics["session_goal_hit_rate"] = round2(
		float64(hit) / float64(len(in.SessionGoals)))
}

// EvaluateFlow judges one flow session outcome (cycle 089):
// the product duration band and a non-empty pose sequence.
func EvaluateFlow(durationMin, poseCount int) Result {
	res := Result{Anomalies: []string{}, Metrics: map[string]float64{}}
	res.Metrics["flow_duration_min"] = float64(durationMin)
	res.Metrics["flow_pose_count"] = float64(poseCount)
	if durationMin < 10 || durationMin > 30 {
		res.Anomalies = append(res.Anomalies, fmt.Sprintf(
			"flow_duration_out_of_band: %dmin", durationMin))
	}
	if poseCount == 0 {
		res.Anomalies = append(res.Anomalies, "flow_no_poses")
	}
	return res
}
