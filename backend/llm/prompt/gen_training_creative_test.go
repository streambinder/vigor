package prompt

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
)

func TestNodeCreativeUserRoutineStructure(t *testing.T) {
	out := NodeCreativeUser(
		pipeline.Strategy{},
		pipeline.MuscleTargeting{},
		pipeline.ExerciseSelection{},
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{},
		pipeline.LoadProgramming{
			Routines: []pipeline.ProgrammedRoutine{
				{Type: "work", Blocks: []pipeline.ProgrammedBlock{{Rest: 60}, {Rest: 60}}, Rest: 90},
			},
		},
		pipeline.HealthAssessment{},
		nil,
		"",
		nil,
		nil,
		nil,
		"",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if strings.Contains(out, "blocks}") {
		t.Fatalf("routine structure line carries stray brace: %q", out)
	}
	if !strings.Contains(out, "- work: 2 block(s), 60s rest between blocks, 90s rest after routine") {
		t.Fatalf("unexpected routine structure line: %q", out)
	}
}

func TestNodeCreativeUserBlockRestBeatsRoutineRest(t *testing.T) {
	out := NodeCreativeUser(
		pipeline.Strategy{},
		pipeline.MuscleTargeting{},
		pipeline.ExerciseSelection{},
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{},
		pipeline.LoadProgramming{
			Routines: []pipeline.ProgrammedRoutine{
				{Type: "work", Blocks: []pipeline.ProgrammedBlock{{Rest: 60}, {Rest: 60}}},
			},
		},
		pipeline.HealthAssessment{},
		nil,
		"",
		nil,
		nil,
		nil,
		"",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if !strings.Contains(out, "- work: 2 block(s), 60s rest between blocks") {
		t.Fatalf("between-blocks rest not read from blocks: %q", out)
	}
	if strings.Contains(out, "rest after routine") {
		t.Fatalf("zero routine rest should not be reported: %q", out)
	}
}

func TestNodeCreativeSystemNoFabrication(t *testing.T) {
	out := NodeCreativeSystem("it")
	if strings.Contains(out, "every decision made during generation was based on their data") {
		t.Fatalf("copy prompt still incentivizes fabrication")
	}
	if !strings.Contains(out, "Never invent reasons for a decision") {
		t.Fatalf("copy prompt missing honesty rule:\n%s", out)
	}
}

func TestNodeCreativeSystemLiteralAccommodations(t *testing.T) {
	out := NodeCreativeSystem("it")
	if !strings.Contains(out, "repeat them literally and neutrally") {
		t.Fatalf("copy prompt missing literal-accommodation rule:\n%s", out)
	}
	for _, term := range []string{"protection", "treatment", "prevention", "diagnosis", "medical advice"} {
		if !strings.Contains(out, term) {
			t.Fatalf("copy prompt rule does not name forbidden reinterpretation %q:\n%s", term, out)
		}
	}
}

func TestNodeCreativeUserCalibrationCoverage(t *testing.T) {
	out := NodeCreativeUser(
		pipeline.Strategy{Methodology: "strength"},
		pipeline.MuscleTargeting{
			PrimaryMuscles: []string{"chest"},
		},
		pipeline.ExerciseSelection{},
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{},
		pipeline.LoadProgramming{},
		pipeline.HealthAssessment{},
		nil,
		"",
		[]pipeline.CalibrationCoverage{
			{Muscle: "back", ExerciseID: "inverted-row"},
		},
		nil,
		nil,
		"",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if !strings.Contains(out, "Calibration coverage (required, already in the program):") {
		t.Fatalf("calibration coverage section missing:\n%s", out)
	}
	if !strings.Contains(out, "- back via inverted-row") {
		t.Fatalf("calibration coverage line missing muscle/exercise:\n%s", out)
	}
	if !strings.Contains(out, "light calibration work, not a rest day for this muscle") {
		t.Fatalf("calibration coverage line missing guidance:\n%s", out)
	}
}

func TestNodeCreativeUserNoCalibrationCoverage(t *testing.T) {
	out := NodeCreativeUser(
		pipeline.Strategy{},
		pipeline.MuscleTargeting{},
		pipeline.ExerciseSelection{},
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{},
		pipeline.LoadProgramming{},
		pipeline.HealthAssessment{},
		nil,
		"",
		nil,
		nil,
		nil,
		"",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if strings.Contains(out, "Calibration coverage") {
		t.Fatalf("empty coverage must not render the section:\n%s", out)
	}
}

func TestNodeCreativeSystemCalibrationCoverageRule(t *testing.T) {
	out := NodeCreativeSystem("en")
	if !strings.Contains(out, "never describe a muscle with forced calibration coverage as resting or recovering") {
		t.Fatalf("copy prompt missing calibration coverage rule:\n%s", out)
	}
	if !strings.Contains(out, "light calibration work") {
		t.Fatalf("copy prompt missing calibration work phrasing:\n%s", out)
	}
}

func TestNodeCreativeSystemMovementsNotRounds(t *testing.T) {
	out := NodeCreativeSystem("en")
	if !strings.Contains(out, "Never state a round, block, or repeat count") {
		t.Fatalf("copy prompt missing no-round-count rule:\n%s", out)
	}
	if !strings.Contains(out, "rotates through the stations") {
		t.Fatalf("copy prompt missing shape-without-count fallback:\n%s", out)
	}
}

func TestNodeCreativeUserWorkStructureFacts(t *testing.T) {
	workSelection := pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
		{ExerciseID: "pull-up", Phase: "work"},
		{ExerciseID: "chest-dip", Phase: "work"},
		{ExerciseID: "push-up", Phase: "work"},
		{ExerciseID: "34-sit-up", Phase: "work"},
		{ExerciseID: "air-squat", Phase: "work"},
		{ExerciseID: "arm-circles", Phase: "warmup"},
		{ExerciseID: "90-90-hip-stretch", Phase: "cooldown"},
	}}
	blocks := make([]pipeline.ProgrammedBlock, 19)
	for i := range blocks {
		blocks[i] = pipeline.ProgrammedBlock{Repeats: 1, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "pull-up"}}}
	}
	out := NodeCreativeUser(
		pipeline.Strategy{},
		pipeline.MuscleTargeting{},
		workSelection,
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{},
		pipeline.LoadProgramming{
			Routines: []pipeline.ProgrammedRoutine{
				{Type: "warmup", Blocks: []pipeline.ProgrammedBlock{{Repeats: 1}}},
				{Type: "work", Blocks: blocks},
				{Type: "cooldown", Blocks: []pipeline.ProgrammedBlock{{Repeats: 1}}},
			},
		},
		pipeline.HealthAssessment{},
		nil,
		"",
		nil,
		nil,
		nil,
		"",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if !strings.Contains(out, "19 work block(s), 19 round(s) counting block repeats, 5 distinct work movement(s)") {
		t.Fatalf("work structure facts do not distinguish blocks from movements: %q", out)
	}
	if !strings.Contains(out, "Movements are not rounds.") {
		t.Fatalf("work structure line missing movements-are-not-rounds note: %q", out)
	}
}

func TestNodeCreativeUserWorkStructureCountsRepeats(t *testing.T) {
	out := NodeCreativeUser(
		pipeline.Strategy{},
		pipeline.MuscleTargeting{},
		pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			{ExerciseID: "push-up", Phase: "work"},
			{ExerciseID: "push-up", Phase: "work"},
			{ExerciseID: "air-squat", Phase: "work"},
		}},
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{},
		pipeline.LoadProgramming{
			Routines: []pipeline.ProgrammedRoutine{
				{Type: "work", Blocks: []pipeline.ProgrammedBlock{
					{Repeats: 3, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "push-up"}}},
					{Repeats: 2, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "air-squat"}}},
				}},
			},
		},
		pipeline.HealthAssessment{},
		nil,
		"",
		nil,
		nil,
		nil,
		"",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if !strings.Contains(out, "2 work block(s), 5 round(s) counting block repeats, 2 distinct work movement(s)") {
		t.Fatalf("repeats not counted as rounds or movements double-counted: %q", out)
	}
}

func TestNodeCreativeUserExplicitProgramCautions(t *testing.T) {
	out := NodeCreativeUser(
		pipeline.Strategy{},
		pipeline.MuscleTargeting{},
		pipeline.ExerciseSelection{},
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{
			ContraindicatedPatterns: []string{"overhead hanging", "deep spinal flexion"},
			Accommodations:          []string{"reduce squat depth"},
		},
		pipeline.LoadProgramming{},
		pipeline.HealthAssessment{},
		nil,
		"",
		nil,
		nil,
		[]string{"Pull-Up", "3/4 Sit-Up"},
		"Pubalgia (2021), Lussazione della spalla sinistra (2020)",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if !strings.Contains(out, "Requested-program cautions") {
		t.Fatalf("cautions block missing: %q", out)
	}
	if !strings.Contains(out, "Requested movements: Pull-Up, 3/4 Sit-Up") {
		t.Fatalf("caution movements missing: %q", out)
	}
	if !strings.Contains(out, "Lussazione della spalla sinistra (2020)") {
		t.Fatalf("conditions missing: %q", out)
	}
	if strings.Contains(out, "Contraindications:\nPatterns to avoid") {
		t.Fatalf("standard contraindications block must yield to cautions: %q", out)
	}
}

func TestNodeCreativeUserUncoveredMuscles(t *testing.T) {
	out := NodeCreativeUser(
		pipeline.Strategy{},
		pipeline.MuscleTargeting{PrimaryMuscles: []string{"back", "core"}},
		pipeline.ExerciseSelection{},
		pipeline.HistoryAnalysis{},
		pipeline.ConstraintExtraction{},
		pipeline.LoadProgramming{},
		pipeline.HealthAssessment{},
		nil,
		"",
		nil,
		[]string{"core"},
		nil,
		"",
		nil,
		"[USED KNOWLEDGE] fixture claim",
	)
	if !strings.Contains(out, "Targeted muscles with no exercise in the final program: core") {
		t.Fatalf("uncovered muscles section missing: %q", out)
	}
}

func TestNodeCreativeSystemUncoveredMuscles(t *testing.T) {
	out := NodeCreativeSystem("English")
	if !strings.Contains(out, "never describe them as trained or as a focus of the session") {
		t.Fatalf("uncovered muscles rule missing from system prompt: %q", out)
	}
}

// fullWhyTrail is the fixed trail of a generation where every
// influencing step ran: methodology and Type from the derivation,
// recovery, one applied pattern, the strategy reuse, and the
// overall targeting reason.
func fullWhyTrail() []pipeline.DecisionReason {
	return []pipeline.DecisionReason{
		{Decision: "methodology", Subject: "circuit", Factor: "goal", Detail: "hypertrophy: muscle mass"},
		{Decision: "type", Subject: "bodyweight", Factor: "goal", Detail: "hypertrophy: muscle mass"},
		{Decision: "recovery", Subject: "fatigued", Factor: "sleep", Detail: "sleep last night: 5.5h (baseline 7.5h)"},
		{Decision: "pattern", Subject: "deep knee flexion", Factor: "injury", Detail: "torn ACL (2023)"},
		{Decision: "strategy", Subject: "circuit", Factor: "goal", Detail: "hypertrophy: muscle mass"},
		{Decision: "targeting", Factor: "goals", Detail: "hypertrophy: muscle mass"},
	}
}

func creativeFullInputs() (pipeline.Strategy, pipeline.MuscleTargeting, pipeline.ExerciseSelection, pipeline.HistoryAnalysis, pipeline.ConstraintExtraction, pipeline.LoadProgramming, pipeline.HealthAssessment) {
	return pipeline.Strategy{Methodology: "circuit"},
		pipeline.MuscleTargeting{PrimaryMuscles: []string{"chest"}, AvoidMuscles: []string{"legs"}},
		pipeline.ExerciseSelection{Exercises: []pipeline.SelectedExercise{
			{ExerciseID: "push-up", Phase: "work", Rationale: "main press"},
		}},
		pipeline.HistoryAnalysis{Progressions: []pipeline.ProgressionSignal{
			{ExerciseID: "push-up", Action: "increase_reps", Signal: "too_easy"},
		}},
		pipeline.ConstraintExtraction{ContraindicatedPatterns: []string{"deep knee flexion"}},
		pipeline.LoadProgramming{Routines: []pipeline.ProgrammedRoutine{
			{Type: "work", Blocks: []pipeline.ProgrammedBlock{{Repeats: 3, Activities: []pipeline.ProgrammedActivity{{ExerciseID: "push-up", Reps: 10}}}}},
		}},
		pipeline.HealthAssessment{VolumeModifier: 0.85, IntensityModifier: 0.9}
}

// the full trail reaches the creative prompt completely: every
// influencing step contributes its reason line, and WriteCopy and
// Structure contribute none.
func TestNodeCreativeUserWhyTrailFull(t *testing.T) {
	strategy, targeting, selection, history, constraints, load, health := creativeFullInputs()
	out := NodeCreativeUser(strategy, targeting, selection, history, constraints, load, health,
		[]string{"Leg Day"}, "derived summary", nil, nil, nil, "", fullWhyTrail(), "[USED KNOWLEDGE] fixture claim")
	if !strings.Contains(out, "Why these choices") {
		t.Fatalf("why section missing:\n%s", out)
	}
	for _, line := range []string{
		"Methodology circuit was chosen for the goal hypertrophy: muscle mass",
		"Training type bodyweight was chosen for the goal hypertrophy: muscle mass",
		"Recovery shaped this session because of sleep (sleep last night: 5.5h (baseline 7.5h))",
		"The deep knee flexion exclusion follows the reported injury (torn ACL (2023))",
		"Volume and intensity targets follow the circuit methodology, chosen for the goal hypertrophy: muscle mass",
		"Muscle focus follows the goals (hypertrophy: muscle mass)",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("why line missing: %q\n%s", line, out)
		}
	}
	// the history signal and the exercise rationale stay the
	// reasons for their steps, rendered by their own sections.
	if !strings.Contains(out, "push-up: increase_reps (too_easy)") {
		t.Errorf("progression signal missing from the creative inputs:\n%s", out)
	}
	if !strings.Contains(out, "push-up: main press") {
		t.Errorf("exercise rationale missing from the creative inputs:\n%s", out)
	}
	for _, step := range []string{"WriteCopy", "WRITE_COPY", "Structure", "STRUCTURE", "ProgramLoad", "PROGRAM_LOAD"} {
		if strings.Contains(out, step) {
			t.Errorf("non-influencing step %q leaks into the creative inputs:\n%s", step, out)
		}
	}
}

// the partial trail — pick-type skipped for a single servable Type,
// no recovery snapshot — contributes no why-line for the skipped
// steps, and the code facts render as facts instead.
func TestNodeCreativeUserWhyTrailPartial(t *testing.T) {
	strategy, targeting, selection, history, _, load, _ := creativeFullInputs()
	trail := []pipeline.DecisionReason{
		{Decision: "methodology", Subject: "strength", Factor: "preselected"},
		{Decision: "type", Subject: "free_weights", Factor: "only-servable"},
		{Decision: "strategy", Subject: "strength", Factor: "preselected"},
		{Decision: "targeting", Factor: "muscles", Detail: "chest"},
	}
	out := NodeCreativeUser(strategy, targeting, selection, history,
		pipeline.ConstraintExtraction{}, load,
		pipeline.HealthAssessment{VolumeModifier: 1.0, IntensityModifier: 1.0},
		nil, "", nil, nil, nil, "", trail, "[USED KNOWLEDGE] fixture claim")
	for _, line := range []string{
		"Methodology strength was preselected by the user",
		"Training type free_weights was the only type the exercise pool could serve",
		"Volume and intensity targets follow the strength methodology, preselected by the user",
		"Muscle focus follows the user-requested muscles (chest)",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("code-fact line missing: %q\n%s", line, out)
		}
	}
	if strings.Contains(out, "Recovery shaped this session") {
		t.Errorf("skipped recovery must contribute no why-line:\n%s", out)
	}
	if !strings.Contains(out, "No recovery adjustment was applied.") {
		t.Errorf("no-snapshot fact missing:\n%s", out)
	}
	if strings.Contains(out, "exclusion follows") {
		t.Errorf("no applied pattern must contribute no why-line:\n%s", out)
	}
}

// an empty trail renders no Why section at all.
func TestNodeCreativeUserWhyTrailEmpty(t *testing.T) {
	strategy, targeting, selection, history, constraints, load, health := creativeFullInputs()
	out := NodeCreativeUser(strategy, targeting, selection, history, constraints, load, health,
		nil, "", nil, nil, nil, "", nil, "[USED KNOWLEDGE] fixture claim")
	if strings.Contains(out, "Why these choices") {
		t.Fatalf("empty trail must not render the section:\n%s", out)
	}
}

// every (decision, factor) pair the builder can emit renders a
// literal line through its fixed template, filled with the state
// text; an unknown pair renders nothing. The recovery factor of
// type and targeting renders without its detail by design: the
// detail carried the health rationale percentages, and the
// scaling reason is their single copy source (cycle 025).
func TestWhyReasonLinePairs(t *testing.T) {
	withDetail := map[string][]string{
		"methodology": {"goal"},
		"type":        {"goal", "equipment", "duration", "favorites", "methodology"},
		"recovery":    {"sleep", "hrv", "resting_hr", "recent_load"},
		"pattern":     {"injury", "limitation", "condition"},
		"targeting":   {"muscles", "goals", "history", "constraints"},
		"strategy":    {"goal"},
	}
	pairs := map[string][]string{
		"methodology": {"explicit_request", "goal", "article", "preselected", "derived"},
		"type":        {"explicit_request", "goal", "equipment", "article", "duration", "favorites", "recovery", "methodology", "preselected", "only-servable", "derived"},
		"recovery":    {"sleep", "hrv", "resting_hr", "recent_load"},
		"pattern":     {"injury", "limitation", "condition"},
		"targeting":   {"muscles", "goals", "history", "constraints"},
		"strategy":    {"explicit_request", "goal", "article", "preselected", "derived", "strategy-choice"},
	}
	for decision, factors := range pairs {
		for _, factor := range factors {
			subject := "SUBJECT"
			if decision == "pattern" {
				subject = "deep knee flexion"
			}
			out := WhyReasonLine(pipeline.DecisionReason{Decision: decision, Subject: subject, Factor: factor, Detail: "DETAIL"})
			if out == "" {
				t.Errorf("(%s, %s) renders nothing", decision, factor)
				continue
			}
			// recovery and targeting lines carry no subject: the
			// level label and the muscle set need no naming.
			if decision != "recovery" && decision != "targeting" && !strings.Contains(out, subject) {
				t.Errorf("(%s, %s) = %q, missing the subject", decision, factor, out)
			}
			usesDetail := false
			for _, f := range withDetail[decision] {
				if f == factor {
					usesDetail = true
				}
			}
			if usesDetail && !strings.Contains(out, "DETAIL") {
				t.Errorf("(%s, %s) = %q, missing the state text", decision, factor, out)
			}
			if strings.Contains(out, "confidence") || strings.Contains(out, "probability") {
				t.Errorf("(%s, %s) = %q, leaks decisiveness into the prompt", decision, factor, out)
			}
		}
	}
	if got := WhyReasonLine(pipeline.DecisionReason{Decision: "methodology", Subject: "circuit", Factor: "nope"}); got != "" {
		t.Errorf("unknown factor renders %q, want nothing", got)
	}
	if got := WhyReasonLine(pipeline.DecisionReason{Decision: "load", Subject: "x", Factor: "sleep"}); got != "" {
		t.Errorf("unknown decision renders %q, want nothing", got)
	}
}

// the copywriter weaves the why lines as given, in the description
// language, and never shows decisiveness.
func TestNodeCreativeSystemWhyWeaving(t *testing.T) {
	out := NodeCreativeSystem("italian")
	for _, want := range []string{
		"Why these choices",
		"do not choose a different factor and do not reinterpret it",
		"render it in the description language",
		"Never show probabilities or confidence scores",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("copy prompt missing why-weaving rule %q:\n%s", want, out)
		}
	}
}

// Cycle 025 validation defect 3: the creative prompt rendered
// its own truncated percentages and an extended-warmup claim
// next to the scaling reason's rounded percentages. The prompt
// now carries percentages only in the reason line and bars the
// warmup claim outright.
func TestNodeCreativeUserReadinessSinglePercentageSource(t *testing.T) {
	strategy, targeting, selection, history, constraints, load, _ := creativeFullInputs()
	health := pipeline.HealthAssessment{
		VolumeModifier: 0.585, IntensityModifier: 0.715, ExtendWarmup: true,
	}
	trail := []pipeline.DecisionReason{
		{
			Decision: "type", Subject: "free_weights", Factor: "recovery",
			Detail: "recovery rated fatigued: volume at 59%, intensity at 72%",
		},
		{
			Decision: "targeting", Factor: "recovery",
			Detail: "recovery rated fatigued: volume at 59%, intensity at 72%",
		},
		{
			Decision: "feedback-readiness", Subject: "session load", Factor: "recovery-scaling",
			Detail: "load scaled for recovery: volume at 59% and intensity at 72%, " +
				"with longer rests keeping the session length",
		},
	}
	out := NodeCreativeUser(strategy, targeting, selection, history, constraints, load, health,
		nil, "", nil, nil, nil, "", trail, "")
	if strings.Contains(out, "58%") || strings.Contains(out, "71%") {
		t.Fatalf("creative prompt renders truncated percentages:\n%s", out)
	}
	if count := strings.Count(out, "59%"); count != 1 {
		t.Fatalf("volume percentage appears %d times, want the reason only:\n%s", count, out)
	}
	if count := strings.Count(out, "72%"); count != 1 {
		t.Fatalf("intensity percentage appears %d times, want the reason only:\n%s", count, out)
	}
	if strings.Contains(out, ", extended warmup") ||
		!strings.Contains(out, "never claim an extended warmup") {
		t.Fatalf("creative prompt warmup claim not barred:\n%s", out)
	}
	if system := NodeCreativeSystem("English"); !strings.Contains(system, "never claim an extended warmup") {
		t.Fatalf("creative system prompt misses the warmup bar:\n%s", system)
	}
}

// Cycle 031 bubble-up: every applied load reduction decision renders
// its detail into the creative why-trail, so the summary can name
// the rested or lightened group.
func TestWhyReasonLineLoadReductions(t *testing.T) {
	for _, decision := range []string{
		"feedback-load-rest", "feedback-load-cautious",
		"feedback-load-override", "feedback-deload",
	} {
		line := WhyReasonLine(pipeline.DecisionReason{
			Decision: decision, Subject: "chest", Factor: "recent-load",
			Detail: "chest rested: hard load 20 hours ago, 8.0 fractional sets",
		})
		if !strings.Contains(line, "chest rested") {
			t.Errorf("%s rendered %q, want the detail", decision, line)
		}
	}
	system := NodeCreativeSystem("English")
	if !strings.Contains(system, "never omit a rested or lightened group") {
		t.Fatalf("creative system misses the bubble-up rule:\n%s", system)
	}
}
