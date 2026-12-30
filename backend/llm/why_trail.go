package llm

import (
	"strings"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// whyTrailInput gathers everything buildWhyTrail reads: the request
// as it stands after the DAG ran, the node results, and the recorded
// trajectory steps the why-answers live in.
type whyTrailInput struct {
	req                    *TrainingGenerationRequest
	derived                *pipeline.DerivedParams
	deriveStep             model.ModelStep
	methodologyPreselected string // methodology ID set by the user, "" when none
	typePreselected        string // Type ID set by the user, "" when none
	// requestedMuscles and inferredMuscles split the focus by
	// provenance (cycle 060): what the user asked for and what
	// the pipeline added.
	requestedMuscles []string
	inferredMuscles  []string
	health           pipeline.HealthAssessment
	healthStep       model.ModelStep
	history          pipeline.HistoryAnalysis
	constraints      pipeline.ConstraintExtraction
	constraintStep   model.ModelStep
	pickStep         model.ModelStep
	strategy         pipeline.Strategy
	targetingStep    model.ModelStep
	// capacity is the per-muscle capacity state the targeting
	// vote judged (cycle 044); the single-factor fallback reads
	// it so a capacity-only state still names its factor.
	capacity map[string]muscleCapacity
	// feedbackReasons are the applied per-muscle feedback effects
	// (cycle 025, R6): the same record the judge reads.
	feedbackReasons []pipeline.DecisionReason
	// readinessApplied says the recovery modifiers actually
	// scaled the load (Q-008). Without it the recovery line stays
	// out: the copy never claims a modulation that did not happen.
	readinessApplied bool
}

// buildWhyTrail collects the reason lines for the creative copy node,
// in DAG order, from the why-answers recorded in the trajectory
// steps. A step that did not run, or that asked no why-question,
// contributes no Jev line; where exactly one deciding factor was
// present, that factor is the line's code fact instead. History,
// exercises and load contribute no line of their own: the
// progression signal, the exercise rationales and the compositional
// load motive already reach the creative node through their own
// channels. WriteCopy and Structure contribute nothing.
func buildWhyTrail(in whyTrailInput) []pipeline.DecisionReason {
	var trail []pipeline.DecisionReason
	trail = append(trail, methodologyWhyLine(in)...)
	trail = append(trail, typeWhyLine(in)...)
	if in.readinessApplied {
		trail = append(trail, recoveryWhyLine(in.health, in.healthStep, in.req.HealthSnapshot)...)
	}
	trail = append(trail, constraintWhyLines(in.constraintStep, in.req.Profiles)...)
	trail = append(trail, strategyWhyLine(in)...)
	trail = append(trail, targetingWhyLine(in.targetingStep, in.requestedMuscles, in.inferredMuscles, in.req.Goals, in.health, in.history, in.constraints, in.capacity, in.readinessApplied)...)
	trail = append(trail, in.feedbackReasons...)
	return trail
}

// flowWhyTrailInput gathers everything buildFlowWhyTrail reads: the
// flow request pieces the fallbacks need, the node results, and the
// recorded trajectory steps the why-answers live in.
type flowWhyTrailInput struct {
	profile        model.Profile
	muscles        []string
	health         pipeline.HealthAssessment
	healthStep     model.ModelStep
	healthSnapshot *model.HealthSnapshot
	history        pipeline.HistoryAnalysis
	constraints    pipeline.ConstraintExtraction
	constraintStep model.ModelStep
	targetingStep  model.ModelStep
	// recoveryDetail is the applied pose-hold scaling line
	// (cycle 031); empty means no load reduction was applied and no
	// recovery claim may reach the copy.
	recoveryDetail string
}

// buildFlowWhyTrail collects the reason lines for the flow copy
// node, in DAG order, from the why-answers recorded in the
// trajectory steps — the same shared lines as the training trail,
// minus methodology, type and strategy, which a flow never decides.
// Pose selection contributes no line of its own: the selection
// rationales already reach the copy node through the selection
// itself, the same principle as exercises and load in training.
func buildFlowWhyTrail(in flowWhyTrailInput) []pipeline.DecisionReason {
	var trail []pipeline.DecisionReason
	if in.recoveryDetail != "" {
		trail = append(trail, recoveryWhyLine(in.health, in.healthStep, in.healthSnapshot)...)
		trail = append(trail, pipeline.DecisionReason{
			Decision: "feedback-readiness",
			Subject:  "pose holds",
			Factor:   "recovery",
			Detail:   in.recoveryDetail,
		})
	}
	trail = append(trail, constraintWhyLines(in.constraintStep, []model.Profile{in.profile})...)
	trail = append(trail, targetingWhyLine(in.targetingStep, in.muscles, nil, nil,
		in.health, in.history, in.constraints, nil, in.recoveryDetail != "")...)
	return trail
}

// methodologyWhyLine renders the methodology decision: the derive
// why-answer when the methodology came from the derivation, the
// preselection fact when the user set it, the derivation fact when
// the why-answer was not recorded. No line when no methodology was
// decided by either path.
func methodologyWhyLine(in whyTrailInput) []pipeline.DecisionReason {
	if in.methodologyPreselected != "" {
		return []pipeline.DecisionReason{{
			Decision: "methodology",
			Subject:  in.methodologyPreselected,
			Factor:   pipeline.WhyFactorPreselected,
		}}
	}
	if in.derived == nil || in.derived.Methodology == "" {
		return nil
	}
	if factor, ok := dmChoiceOf(in.deriveStep, "methodology:why"); ok {
		return []pipeline.DecisionReason{{
			Decision: "methodology",
			Subject:  in.derived.Methodology,
			Factor:   factor,
			Detail:   deriveWhyDetail(in, factor),
		}}
	}
	return []pipeline.DecisionReason{{
		Decision: "methodology",
		Subject:  in.derived.Methodology,
		Factor:   pipeline.WhyFactorDerived,
	}}
}

// copyWhyDetail strips the recovery factor's detail from a
// copy-facing why-line: the health rationale behind it carries
// its own volume and intensity percentages, and the applied
// scaling reason is the single source copy may declare them
// from (cycle 025 validation: two sources, one point apart,
// reached the same description). The factor itself still
// renders; only its numbers stay out.
func copyWhyDetail(factor, detail string) string {
	if factor == "recovery" {
		return ""
	}
	return detail
}

// typeWhyLine renders the session Type decision, exactly once: the
// preselection fact, the derive why-answer, the pick-type
// why-answer, the single deciding factor as a code fact when Jev
// chose the Type but no why could be asked, or the only-servable
// fact when code picked the Type. No line when no Type was decided.
func typeWhyLine(in whyTrailInput) []pipeline.DecisionReason {
	if in.typePreselected != "" {
		return []pipeline.DecisionReason{{
			Decision: "type",
			Subject:  in.typePreselected,
			Factor:   pipeline.WhyFactorPreselected,
		}}
	}
	if in.derived != nil && in.derived.Type != "" {
		if factor, ok := dmChoiceOf(in.deriveStep, "type:why"); ok {
			return []pipeline.DecisionReason{{
				Decision: "type",
				Subject:  in.derived.Type,
				Factor:   factor,
				Detail:   deriveWhyDetail(in, factor),
			}}
		}
		return []pipeline.DecisionReason{{
			Decision: "type",
			Subject:  in.derived.Type,
			Factor:   pipeline.WhyFactorDerived,
		}}
	}
	if factor, ok := dmChoiceOf(in.pickStep, "type:why"); ok {
		detail, _ := dmOptionOf(in.pickStep, "type:why", factor)
		return []pipeline.DecisionReason{{
			Decision: "type",
			Subject:  in.req.Type,
			Factor:   factor,
			Detail:   copyWhyDetail(factor, detail),
		}}
	}
	if _, chose := dmChoiceOf(in.pickStep, "type"); chose {
		if factor, detail, ok := singleFactor(pickTypeWhyOptions(in.req, in.health)); ok {
			return []pipeline.DecisionReason{{
				Decision: "type",
				Subject:  in.req.Type,
				Factor:   factor,
				Detail:   copyWhyDetail(factor, detail),
			}}
		}
		return nil
	}
	if in.req.Type != "" && dmStepHasState(in.pickStep) {
		return []pipeline.DecisionReason{{
			Decision: "type",
			Subject:  in.req.Type,
			Factor:   pipeline.WhyFactorOnlyServable,
		}}
	}
	return nil
}

// recoveryWhyLine renders the recovery decision, only when an
// adjustment was applied: the why-answer when Jev was asked, the
// single reported metric as a code fact when only one metric was
// reported. No line when no adjustment was applied.
func recoveryWhyLine(health pipeline.HealthAssessment, healthStep model.ModelStep, healthSnapshot *model.HealthSnapshot) []pipeline.DecisionReason {
	if health.VolumeModifier >= 1.0 && health.IntensityModifier >= 1.0 && !health.ExtendWarmup {
		return nil
	}
	if factor, ok := dmChoiceOf(healthStep, "recovery:why"); ok {
		detail, _ := dmOptionOf(healthStep, "recovery:why", factor)
		return []pipeline.DecisionReason{{
			Decision: "recovery",
			Subject:  recoveryLevelLabel(healthStep),
			Factor:   factor,
			Detail:   detail,
		}}
	}
	if healthSnapshot != nil {
		if factor, detail, ok := singleFactor(recoveryWhyOptions(healthSnapshot)); ok {
			return []pipeline.DecisionReason{{
				Decision: "recovery",
				Subject:  recoveryLevelLabel(healthStep),
				Factor:   factor,
				Detail:   detail,
			}}
		}
	}
	return nil
}

// constraintWhyLines renders one line per pattern actually applied:
// the why-answer when the pattern questions were asked, the single
// condition category as a code fact when only one was present.
func constraintWhyLines(constraintStep model.ModelStep, profiles []model.Profile) []pipeline.DecisionReason {
	var lines []pipeline.DecisionReason
	for _, item := range contraindicatedVocabulary {
		answer, ok := dmAnswerOf(constraintStep, "pattern:"+item.id)
		if !ok || !decided(answer) {
			continue
		}
		line := pipeline.DecisionReason{Decision: "pattern", Subject: item.phrase}
		if factor, ok := dmChoiceOf(constraintStep, "pattern:"+item.id+":why"); ok {
			line.Factor = factor
			line.Detail, _ = dmOptionOf(constraintStep, "pattern:"+item.id+":why", factor)
		} else if factor, detail, ok := singleFactor(constraintWhyOptions(profiles)); ok {
			line.Factor = factor
			line.Detail = detail
		} else {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// strategyWhyLine renders the strategy decision: the methodology
// reason is the derive why-answer when the methodology came from
// the derivation, the preselection fact when the user set it, and
// the strategy-choice fact when the strategy step chose the
// methodology itself.
func strategyWhyLine(in whyTrailInput) []pipeline.DecisionReason {
	if in.strategy.Methodology == "" {
		return nil
	}
	line := pipeline.DecisionReason{Decision: "strategy", Subject: in.strategy.Methodology}
	switch {
	case in.methodologyPreselected != "":
		line.Factor = pipeline.WhyFactorPreselected
	case in.derived != nil && in.derived.Methodology != "":
		if factor, ok := dmChoiceOf(in.deriveStep, "methodology:why"); ok {
			line.Factor = factor
			line.Detail = deriveWhyDetail(in, factor)
		} else {
			line.Factor = pipeline.WhyFactorDerived
		}
	default:
		line.Factor = pipeline.WhyFactorStrategyChoice
	}
	return []pipeline.DecisionReason{line}
}

// targetingWhyLine renders the muscle targeting decision: the
// overall why-answer when Jev was asked, the single deciding
// factor as a code fact when only one was present. Provenance
// complements the dominant factor (cycle 060): whenever an
// inferred part exists, both the requested part and the added
// part reach the copy as distinct lines, whichever factor Jev
// picked as dominant, so mixed provenance never collapses into
// one attribution and an engine choice always carries its
// reason. A pure requested focus keeps the single dominant
// line. A recovery factor reaches the copy only when readiness
// scaling actually applied (cycle 025, Q-008), and without its
// detail: the copy must not claim a modulation the programme
// does not show, and the scaling reason is the single source
// for its percentages. Flow passes readinessApplied true and
// keeps its line.
func targetingWhyLine(targetingStep model.ModelStep, requestedMuscles, inferredMuscles []string, goals []model.Goal, health pipeline.HealthAssessment, history pipeline.HistoryAnalysis, constraints pipeline.ConstraintExtraction, capacity map[string]muscleCapacity, readinessApplied bool) []pipeline.DecisionReason {
	var lines []pipeline.DecisionReason
	dominant := ""
	if factor, ok := dmChoiceOf(targetingStep, "targeting:why"); ok {
		// a provenance factor with an empty part states nothing:
		// a recorded answer can predate the split.
		if factor == "muscles" && len(requestedMuscles) == 0 ||
			factor == "derived_muscles" && len(inferredMuscles) == 0 {
			factor = ""
		}
		if factor != "" && (factor != "recovery" || readinessApplied) {
			detail, _ := dmOptionOf(targetingStep, "targeting:why", factor)
			// a recorded detail can predate the provenance split:
			// the requested and derived lines always carry the
			// split lists, never the recorded whole.
			switch factor {
			case "muscles":
				detail = strings.Join(requestedMuscles, ", ")
			case "derived_muscles":
				detail = strings.Join(inferredMuscles, ", ")
			}
			lines = append(lines, pipeline.DecisionReason{
				Decision: "targeting",
				Factor:   factor,
				Detail:   copyWhyDetail(factor, detail),
			})
			dominant = factor
		}
	} else {
		if !readinessApplied {
			health.VolumeModifier = 1
			health.IntensityModifier = 1
			health.ExtendWarmup = false
		}
		if factor, detail, ok := singleFactor(targetingWhyOptions(requestedMuscles, inferredMuscles, goals, health, history, constraints, capacity)); ok {
			lines = append(lines, pipeline.DecisionReason{
				Decision: "targeting",
				Factor:   factor,
				Detail:   copyWhyDetail(factor, detail),
			})
			dominant = factor
		}
	}
	if len(inferredMuscles) == 0 {
		return lines
	}
	if len(requestedMuscles) > 0 && dominant != "muscles" {
		lines = append(lines, pipeline.DecisionReason{
			Decision: "targeting",
			Factor:   "muscles",
			Detail:   strings.Join(requestedMuscles, ", "),
		})
	}
	if dominant != "derived_muscles" {
		lines = append(lines, pipeline.DecisionReason{
			Decision: "targeting",
			Factor:   "derived_muscles",
			Detail:   strings.Join(inferredMuscles, ", "),
		})
	}
	return lines
}

// deriveWhyDetail fills a derive why-line with state text: the
// accepted goal IDs for the goal factor, the accepted equipment
// names for the equipment factor. Goal descriptions are execution
// recipes with rep ranges copy must not parrot as session claims
// (cycle 024 description split); the decision context reaches copy
// through used knowledge. The other factors need no fill: the
// request names the methodology or Type itself, and the article
// has no title to quote.
func deriveWhyDetail(in whyTrailInput, factor string) string {
	if in.derived == nil {
		return ""
	}
	switch factor {
	case "goal":
		return joinNonEmpty(in.derived.Goals, ", ")
	case "equipment":
		return joinNonEmpty(in.derived.Equipment, ", ")
	default:
		return ""
	}
}

// recoveryLevelLabel reads the recovery score answer back out of
// the health step and names its rubric level, for the recovery
// line's subject. Empty when the step carries no score.
func recoveryLevelLabel(step model.ModelStep) string {
	answer, ok := dmAnswerOf(step, "recovery")
	if !ok {
		return ""
	}
	idx := int(answer.Score + 0.5)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(recoveryLevels) {
		idx = len(recoveryLevels) - 1
	}
	return recoveryLevels[idx]
}

// singleFactor returns the only entry of an option map: the deciding
// factor when exactly one was present in the state.
func singleFactor(options map[string]string) (factor, detail string, ok bool) {
	if len(options) != 1 {
		return "", "", false
	}
	for factor, detail = range options {
		return factor, detail, true
	}
	return "", "", false
}

// dmChoiceOf returns the recorded choice answer to a question in a
// DM step, or false when the step carries no choice for it.
func dmChoiceOf(step model.ModelStep, id string) (string, bool) {
	answer, ok := dmAnswerOf(step, id)
	if !ok || answer.Choice == "" {
		return "", false
	}
	return answer.Choice, true
}

// dmAnswerOf returns the recorded answer to a question in a DM step,
// or false when the step carries no such answer.
func dmAnswerOf(step model.ModelStep, id string) (dm.Answer, bool) {
	if step.Kind != model.StepKindDM {
		return dm.Answer{}, false
	}
	for _, a := range step.DM.Data().Answers {
		if a.ID == id {
			return dm.Answer{
				Kind:          dm.Kind(a.Kind),
				Noul:          a.Noul,
				Choice:        a.Choice,
				Score:         a.Score,
				Probabilities: a.Probabilities,
				Confidence:    a.Confidence,
			}, true
		}
	}
	return dm.Answer{}, false
}

// dmOptionOf returns the recorded description of one option of a
// question in a DM step, or false when the step carries no such
// option.
func dmOptionOf(step model.ModelStep, questionID, optionID string) (string, bool) {
	if step.Kind != model.StepKindDM {
		return "", false
	}
	for _, q := range step.DM.Data().Questions {
		if q.ID != questionID {
			continue
		}
		desc, ok := q.Options[optionID]
		return desc, ok
	}
	return "", false
}

// dmStepHasState reports whether a DM step recorded a state: the
// single-Type code pick records the state with no questions, while
// a skipped step records an empty payload.
func dmStepHasState(step model.ModelStep) bool {
	return step.Kind == model.StepKindDM && step.DM.Data().State != ""
}

// joinNonEmpty joins the non-empty strings, dropping empties.
func joinNonEmpty(parts []string, sep string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}
