package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

// flowScript is a scripted LLM provider for the flow DAG tests. It routes
// on the node system prompts exactly the way GenFlowDAG composes them, so
// each node can be fed its own output, failure, or malformed JSON.
type flowScript struct {
	selectOut, programOut, copyOut string
	failNode, badJSONNode          string // "select" | "program" | "copy"
	seen                           map[string][]model.LLMPrompt
}

func (s *flowScript) nodeOf(p model.LLMPrompt) string {
	switch {
	case strings.Contains(p.System, "pose selection specialist"):
		return "select"
	case strings.Contains(p.System, "flow programming specialist"):
		return "program"
	case strings.Contains(p.System, "flow copywriter"):
		return "copy"
	default:
		return ""
	}
}

func (s *flowScript) query(p model.LLMPrompt, _ queryOpts) (model.LLMStep, error) {
	step := model.LLMStep{Model: "fake-model", Prompt: p}
	node := s.nodeOf(p)
	if node == "" {
		return step, errors.New("flow script: unknown node system prompt")
	}
	if s.seen == nil {
		s.seen = make(map[string][]model.LLMPrompt)
	}
	s.seen[node] = append(s.seen[node], p)
	if s.failNode == node {
		return step, errors.New("provider down")
	}
	switch node {
	case "select":
		step.Output = s.selectOut
	case "program":
		step.Output = s.programOut
	case "copy":
		step.Output = s.copyOut
	}
	if s.badJSONNode == node {
		step.Output = "not json at all"
	}
	return step, nil
}

func flowTestPool() []model.Exercise {
	return []model.Exercise{
		{ID: "cat-cow", Name: "Cat Cow", Muscles: []string{"core"}},
		{ID: "child-pose", Name: "Child Pose", Muscles: []string{"back"}},
		{ID: "seated-twist", Name: "Seated Twist", Muscles: []string{"core"}},
		{ID: "standing-forward-fold", Name: "Standing Forward Fold", Muscles: []string{"legs"}},
		{ID: "cobra", Name: "Cobra", Muscles: []string{"back"}},
		{ID: "overhead-press", Name: "Overhead Press", Muscles: []string{"shoulders"}, Patterns: []string{"overhead pressing"}},
		{ID: "pigeon", Name: "Pigeon", Muscles: []string{"glutes"}},
		{ID: "lizard", Name: "Lizard", Muscles: []string{"legs"}},
		{ID: "butterfly", Name: "Butterfly", Muscles: []string{"glutes"}},
		{ID: "supine-twist", Name: "Supine Twist", Muscles: []string{"core"}},
		{ID: "legs-up-wall", Name: "Legs Up Wall", Muscles: []string{"legs"}},
		{ID: "happy-baby", Name: "Happy Baby", Muscles: []string{"glutes"}},
		{ID: "sphinx", Name: "Sphinx", Muscles: []string{"back"}},
		{ID: "thread-needle", Name: "Thread Needle", Muscles: []string{"shoulders"}},
		{ID: "side-bend", Name: "Side Bend", Muscles: []string{"core"}},
		{ID: "kneeling-lunge", Name: "Kneeling Lunge", Muscles: []string{"legs"}},
	}
}

func flowTestPoseIDs() []string {
	pool := flowTestPool()
	ids := make([]string, 0, len(pool))
	for _, ex := range pool {
		ids = append(ids, ex.ID)
	}
	return ids
}

func flowTestRequest() FlowGenerationRequest {
	return FlowGenerationRequest{
		Profile:   model.Profile{Gender: "female", Language: "English"},
		Muscles:   []string{"core"},
		Exercises: flowTestPool(),
		Duration:  20,
	}
}

func flowSelectJSON(ids ...string) string {
	poses := make([]pipeline.SelectedPose, 0, len(ids))
	for _, id := range ids {
		poses = append(poses, pipeline.SelectedPose{ExerciseID: id, Rationale: "fits the flow"})
	}
	out, _ := json.Marshal(pipeline.PoseSelection{Poses: poses})
	return string(out)
}

func flowProgramJSON(poses ...model.FlowPose) string {
	out, _ := json.Marshal(flowLLMOutput{
		Name: "Program Flow", Description: "programmed", FactIndices: []int{0}, Poses: poses,
	})
	return string(out)
}

const flowCopyJSON = `{"name":"Morning Spine Release","description":"A gentle flow easing the spine into the day."}`

// flowProgramPoses builds a program for the given pose IDs at 60s holds
// with 15s rests: 16 poses total 1185s, inside the ±25% band of a 20 min target.
func flowProgramPoses(ids ...string) []model.FlowPose {
	poses := make([]model.FlowPose, 0, len(ids))
	for i, id := range ids {
		rest := 15
		if i == len(ids)-1 {
			rest = 0
		}
		poses = append(poses, model.FlowPose{ExerciseID: id, Duration: 60, Rest: rest})
	}
	return poses
}

func installFlowScript(t *testing.T, script *flowScript) {
	t.Helper()
	installProviders(t, script)
	installFakeDecisionClient(t, &fakeDecisionClient{})
}

func TestGenFlowDAG_HappyPath(t *testing.T) {
	ids := flowTestPoseIDs()
	script := &flowScript{
		selectOut:  flowSelectJSON(ids...),
		programOut: flowProgramJSON(flowProgramPoses(ids...)...),
		copyOut:    flowCopyJSON,
	}
	installFlowScript(t, script)

	session, steps, err := GenFlowDAG(context.Background(), flowTestRequest(), nil)
	if err != nil {
		t.Fatalf("GenFlowDAG = %v", err)
	}
	if session == nil || session.Name != "Morning Spine Release" {
		t.Fatalf("session name = %q", session.Name)
	}
	if session.Description == "" {
		t.Error("session description must be present")
	}
	poses, err := session.GetPoses()
	if err != nil || len(poses) != len(ids) {
		t.Fatalf("poses = %v, %v", poses, err)
	}
	for i, want := range ids {
		if poses[i].ExerciseID != want {
			t.Errorf("poses[%d] = %q, want %q", i, poses[i].ExerciseID, want)
		}
	}
	// 16 poses at 60s + 15s rests (last rest 0) = 1185s, inside the
	// ±25% band of the 20 min target, so no trim must have run.
	total := 0
	for i, p := range poses {
		total += p.Duration
		if i < len(poses)-1 {
			total += p.Rest
		}
	}
	if total != 1185 {
		t.Errorf("total duration = %ds, want 1185s", total)
	}

	wantSteps := []string{"ANALYZE_RECOVERY", "REVIEW_HISTORY", "CHECK_CONSTRAINTS", "TARGET_MUSCLES", "SELECT_POSES", "PROGRAM_FLOW", "WRITE_COPY"}
	if len(steps) != len(wantSteps) {
		t.Fatalf("steps = %d, want %d: %v", len(steps), len(wantSteps), steps)
	}
	for i, want := range wantSteps {
		if steps[i].Step != want {
			t.Errorf("steps[%d] = %q, want %q", i, steps[i].Step, want)
		}
		if steps[i].Position != i {
			t.Errorf("steps[%d].Position = %d, want %d", i, steps[i].Position, i)
		}
	}
}

func TestGenFlowDAG_NodeFailures(t *testing.T) {
	base := func() *flowScript {
		ids := flowTestPoseIDs()
		return &flowScript{
			selectOut:  flowSelectJSON(ids...),
			programOut: flowProgramJSON(flowProgramPoses(ids...)...),
			copyOut:    flowCopyJSON,
		}
	}

	cases := []struct {
		name    string
		fail    string
		badJSON string
		want    string
	}{
		{"select provider error", "select", "", "select poses node"},
		{"select bad json", "", "select", "select poses node"},
		{"program provider error", "program", "", "program flow node"},
		{"program bad json", "", "program", "program flow node"},
		{"copy provider error", "copy", "", "copy node"},
		{"copy bad json", "", "copy", "copy node"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			script := base()
			script.failNode, script.badJSONNode = tc.fail, tc.badJSON
			installFlowScript(t, script)
			_, _, err := GenFlowDAG(context.Background(), flowTestRequest(), nil)
			if err == nil {
				t.Fatal("GenFlowDAG must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to name %q", err.Error(), tc.want)
			}
		})
	}

	t.Run("cancelled context", func(t *testing.T) {
		installFlowScript(t, base())
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, _, err := GenFlowDAG(ctx, flowTestRequest(), nil); !errors.Is(err, context.Canceled) {
			t.Errorf("cancelled GenFlowDAG = %v, want context.Canceled", err)
		}
	})
}

func TestFilterContraindicatedPoses(t *testing.T) {
	pool := flowTestPool()
	// fresh per subtest: the filter compacts in place, like the
	// training DAG's filter, so a shared fixture would not survive reuse.
	selection := func() pipeline.PoseSelection {
		return pipeline.PoseSelection{Poses: []pipeline.SelectedPose{
			{ExerciseID: "cat-cow", Rationale: "core recovery"},
			{ExerciseID: "overhead-press", Rationale: "shoulders"},
			{ExerciseID: "child-pose", Rationale: "back release"},
		}}
	}

	t.Run("contraindicated pose dropped", func(t *testing.T) {
		got := filterContraindicatedPoses(selection(), []string{"overhead pressing"}, nil, pool)
		if len(got.Poses) != 2 {
			t.Fatalf("poses = %d, want 2", len(got.Poses))
		}
		for _, p := range got.Poses {
			if p.ExerciseID == "overhead-press" {
				t.Error("overhead-press must not survive the filter")
			}
		}
	})

	t.Run("avoid-listed pose dropped", func(t *testing.T) {
		got := filterContraindicatedPoses(selection(), nil, []string{"child-pose"}, pool)
		if len(got.Poses) != 2 {
			t.Fatalf("poses = %d, want 2", len(got.Poses))
		}
		for _, p := range got.Poses {
			if p.ExerciseID == "child-pose" {
				t.Error("child-pose must not survive the filter")
			}
		}
	})

	t.Run("no constraints leaves selection untouched", func(t *testing.T) {
		got := filterContraindicatedPoses(selection(), nil, nil, pool)
		if len(got.Poses) != 3 {
			t.Errorf("poses = %d, want 3", len(got.Poses))
		}
	})

	t.Run("all candidates contraindicated leaves nothing", func(t *testing.T) {
		all := pipeline.PoseSelection{Poses: []pipeline.SelectedPose{
			{ExerciseID: "overhead-press", Rationale: "shoulders"},
		}}
		if got := filterContraindicatedPoses(all, []string{"overhead pressing"}, nil, pool); len(got.Poses) != 0 {
			t.Errorf("poses = %d, want 0", len(got.Poses))
		}
	})
}

func TestGenFlowDAG_ContraindicatedPoseFiltered(t *testing.T) {
	ids := flowTestPoseIDs()
	safe := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "overhead-press" {
			safe = append(safe, id)
		}
	}
	script := &flowScript{
		selectOut:  flowSelectJSON(ids...),
		programOut: flowProgramJSON(flowProgramPoses(safe...)...),
		copyOut:    flowCopyJSON,
	}
	installProviders(t, script)
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{
			"pattern:overhead-pressing": {Noul: 0.9},
		},
		noul: 0.1,
	})

	req := flowTestRequest()
	req.Profile = model.Profile{
		Gender:   "female",
		Language: "English",
		Data:     datatypes.JSON(`{"injuries":[{"description":"shoulder impingement","year":2024}]}`),
	}
	session, _, err := GenFlowDAG(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("GenFlowDAG = %v", err)
	}
	poses, err := session.GetPoses()
	if err != nil || len(poses) != len(safe) {
		t.Fatalf("poses = %v, %v", poses, err)
	}
	for _, p := range poses {
		if p.ExerciseID == "overhead-press" {
			t.Error("overhead-press reached the emitted flow")
		}
	}
	// the programming node must never have seen the contraindicated pose
	for _, p := range script.seen["program"] {
		if strings.Contains(p.User, "overhead-press") {
			t.Error("program node input still contains the contraindicated pose")
		}
	}
}

func TestGenFlowDAG_AllCandidatesContraindicated(t *testing.T) {
	overheadPool := []model.Exercise{
		{ID: "overhead-press", Name: "Overhead Press", Muscles: []string{"shoulders"}},
		{ID: "dumbbell-overhead-press", Name: "Dumbbell Overhead Press", Muscles: []string{"shoulders"}},
		{ID: "barbell-overhead-press", Name: "Barbell Overhead Press", Muscles: []string{"shoulders"}},
		{ID: "kettlebell-overhead-press", Name: "Kettlebell Overhead Press", Muscles: []string{"shoulders"}},
	}
	script := &flowScript{
		selectOut: flowSelectJSON("overhead-press", "dumbbell-overhead-press", "barbell-overhead-press", "kettlebell-overhead-press"),
	}
	installProviders(t, script)
	installFakeDecisionClient(t, &fakeDecisionClient{
		answers: map[string]dm.Answer{
			"pattern:overhead-pressing": {Noul: 0.9},
		},
		noul: 0.1,
	})

	req := flowTestRequest()
	req.Profile = model.Profile{
		Gender:   "female",
		Language: "English",
		Data:     datatypes.JSON(`{"injuries":[{"description":"shoulder impingement","year":2024}]}`),
	}
	req.Exercises = overheadPool
	session, _, err := GenFlowDAG(context.Background(), req, nil)
	if err == nil || session != nil {
		t.Fatalf("GenFlowDAG = %v, %v; want a loud failure and no session", session, err)
	}
	if !strings.Contains(err.Error(), "contraindicat") {
		t.Errorf("error = %q, want it to name the contraindication filter", err.Error())
	}
}

func TestFlowTargetPoses(t *testing.T) {
	for duration, want := range map[int]int{0: 4, 5: 5, 10: 9, 20: 18, 30: 26, 60: 40} {
		if got := flowTargetPoses(duration); got != want {
			t.Errorf("flowTargetPoses(%d) = %d, want %d", duration, got, want)
		}
	}
}

func TestAssembleFlow(t *testing.T) {
	pool := flowTestPool()
	copy := pipeline.CreativeCopy{Name: "Morning Spine Release", Description: "A gentle flow."}

	t.Run("program pose reintroduced past the filter is dropped", func(t *testing.T) {
		program := flowLLMOutput{FactIndices: []int{0}, Poses: append(flowProgramPoses(
			"cat-cow", "child-pose", "seated-twist", "standing-forward-fold",
			"pigeon", "lizard", "butterfly", "supine-twist",
			"legs-up-wall", "happy-baby", "sphinx", "thread-needle",
			"side-bend", "kneeling-lunge", "cobra", "cat-cow",
		), model.FlowPose{ExerciseID: "overhead-press", Duration: 60, Rest: 10})}
		session, err := assembleFlow(program, copy, []string{"overhead pressing"}, nil, pool, 20, false)
		if err != nil {
			t.Fatalf("assembleFlow = %v", err)
		}
		poses, _ := session.GetPoses()
		if len(poses) != 16 {
			t.Fatalf("poses = %d, want 16", len(poses))
		}
		for _, p := range poses {
			if p.ExerciseID == "overhead-press" {
				t.Error("overhead-press reached the assembled flow")
			}
		}
	})

	t.Run("over-duration program is trimmed into band", func(t *testing.T) {
		// 40 poses at 60s + 15s rests = 2985s against a 20 min target:
		// the trim must scale the holds down into the 900-1500s band.
		var long []model.FlowPose
		for i := 0; i < 40; i++ {
			rest := 15
			if i == 39 {
				rest = 0
			}
			long = append(long, model.FlowPose{ExerciseID: "cat-cow", Duration: 60, Rest: rest})
		}
		session, err := assembleFlow(flowLLMOutput{Poses: long}, copy, nil, nil, pool, 20, false)
		if err != nil {
			t.Fatalf("assembleFlow = %v", err)
		}
		poses, _ := session.GetPoses()
		total := 0
		for i, p := range poses {
			if p.Duration < 10 || p.Duration > 60 {
				t.Errorf("poses[%d].Duration = %d, want clamped to 10-60", i, p.Duration)
			}
			total += p.Duration
			if i < len(poses)-1 {
				total += p.Rest
			}
		}
		// 20 min target, ±25% band is 900-1500s; the trim must land inside it
		if total < 900 || total > 1500 {
			t.Errorf("total duration = %ds, want within 900-1500s", total)
		}
	})

	t.Run("under-duration program is stretched into band", func(t *testing.T) {
		// 26 poses at 10s holds + 5s rests = 385s against a 30 min
		// target: the stretch must lengthen the holds into the
		// 1350-2250s band without touching the rests.
		var short []model.FlowPose
		for i := 0; i < 26; i++ {
			rest := 5
			if i == 25 {
				rest = 0
			}
			short = append(short, model.FlowPose{ExerciseID: "cat-cow", Duration: 10, Rest: rest})
		}
		session, err := assembleFlow(flowLLMOutput{Poses: short}, copy, nil, nil, pool, 30, false)
		if err != nil {
			t.Fatalf("assembleFlow = %v", err)
		}
		poses, _ := session.GetPoses()
		total := 0
		for i, p := range poses {
			if p.Duration < 10 || p.Duration > 60 {
				t.Errorf("poses[%d].Duration = %d, want clamped to 10-60", i, p.Duration)
			}
			if p.Rest < 0 || p.Rest > 15 {
				t.Errorf("poses[%d].Rest = %d, want clamped to 0-15", i, p.Rest)
			}
			total += p.Duration
			if i < len(poses)-1 {
				total += p.Rest
			}
		}
		// 30 min target, ±25% band is 1350-2250s
		if total < 1350 || total > 2250 {
			t.Errorf("total duration = %ds, want within 1350-2250s", total)
		}
	})

	t.Run("stretch lengthens rests once holds are maxed out", func(t *testing.T) {
		// 13 poses at 30s holds + 5s rests = 450s against a 20 min
		// target: holds stretch to 60s first (780s), then rests to
		// 15s (960s) to reach the 900-1500s band.
		var short []model.FlowPose
		for i := 0; i < 13; i++ {
			rest := 5
			if i == 12 {
				rest = 0
			}
			short = append(short, model.FlowPose{ExerciseID: "cat-cow", Duration: 30, Rest: rest})
		}
		session, err := assembleFlow(flowLLMOutput{Poses: short}, copy, nil, nil, pool, 20, false)
		if err != nil {
			t.Fatalf("assembleFlow = %v", err)
		}
		poses, _ := session.GetPoses()
		total := 0
		for i, p := range poses {
			total += p.Duration
			if i < len(poses)-1 {
				total += p.Rest
			}
		}
		if poses[0].Duration != 60 || poses[0].Rest != 15 {
			t.Errorf("poses[0] = %d/%d, want 60/15", poses[0].Duration, poses[0].Rest)
		}
		if total < 900 || total > 1500 {
			t.Errorf("total duration = %ds, want within 900-1500s", total)
		}
	})

	t.Run("unreachable under-duration program fails loudly", func(t *testing.T) {
		// 4 poses max out at 4x60s + 3x15s = 285s, far below the
		// 1350s low band of a 30 min target: no stretch can save it.
		var short []model.FlowPose
		for i := 0; i < 4; i++ {
			rest := 5
			if i == 3 {
				rest = 0
			}
			short = append(short, model.FlowPose{ExerciseID: "cat-cow", Duration: 10, Rest: rest})
		}
		if _, err := assembleFlow(flowLLMOutput{Poses: short}, copy, nil, nil, pool, 30, false); err == nil {
			t.Error("assembleFlow must fail when the target is unreachable even stretched")
		}
	})

	t.Run("hold and rest values are clamped to the allowed range", func(t *testing.T) {
		// 3 minutes, not 20: the clamped total (155s) sits inside
		// the 135-225s band, so neither the trim nor the stretch
		// interferes with the clamping assertions.
		program := flowLLMOutput{Poses: []model.FlowPose{
			{ExerciseID: "cat-cow", Duration: 5, Rest: 2},
			{ExerciseID: "child-pose", Duration: 90, Rest: 30},
			{ExerciseID: "seated-twist", Duration: 30, Rest: 10},
			{ExerciseID: "standing-forward-fold", Duration: 30, Rest: 10},
		}}
		session, err := assembleFlow(program, copy, nil, nil, pool, 3, false)
		if err != nil {
			t.Fatalf("assembleFlow = %v", err)
		}
		poses, _ := session.GetPoses()
		if poses[0].Duration != 10 || poses[0].Rest != 5 {
			t.Errorf("poses[0] = %d/%d, want 10/5", poses[0].Duration, poses[0].Rest)
		}
		if poses[1].Duration != 60 || poses[1].Rest != 15 {
			t.Errorf("poses[1] = %d/%d, want 60/15", poses[1].Duration, poses[1].Rest)
		}
	})

	t.Run("fewer than four poses after filtering fails loudly", func(t *testing.T) {
		program := flowLLMOutput{Poses: []model.FlowPose{
			{ExerciseID: "cat-cow", Duration: 30, Rest: 10},
			{ExerciseID: "overhead-press", Duration: 30, Rest: 10},
		}}
		if _, err := assembleFlow(program, copy, []string{"overhead pressing"}, nil, pool, 20, false); err == nil {
			t.Error("assembleFlow must fail when fewer than 4 poses survive")
		}
	})

	t.Run("more than forty poses are truncated to forty", func(t *testing.T) {
		var poses []model.FlowPose
		for i := 0; i < 45; i++ {
			poses = append(poses, model.FlowPose{ExerciseID: "cat-cow", Duration: 30, Rest: 5})
		}
		session, err := assembleFlow(flowLLMOutput{Poses: poses}, copy, nil, nil, pool, 60, false)
		if err != nil {
			t.Fatalf("assembleFlow = %v", err)
		}
		got, _ := session.GetPoses()
		if len(got) != 40 {
			t.Errorf("poses = %d, want 40", len(got))
		}
	})
}

func TestGenFlowDAG_TargetedRetry(t *testing.T) {
	ids := flowTestPoseIDs()
	script := &flowScript{
		selectOut:   flowSelectJSON(ids...),
		programOut:  flowProgramJSON(flowProgramPoses(ids...)...),
		copyOut:     flowCopyJSON,
		badJSONNode: "program",
	}
	fake := &fakeDecisionClient{}
	installProviders(t, script)
	installFakeDecisionClient(t, fake)

	resume := &FlowDAGResume{}
	req := flowTestRequest()
	req.Resume = resume
	_, _, err := GenFlowDAG(context.Background(), req, nil)
	if err == nil || !strings.Contains(err.Error(), "program flow node") {
		t.Fatalf("attempt 1 err = %v, want a program flow node failure", err)
	}
	if got := len(script.seen["select"]); got != 1 {
		t.Fatalf("select ran %d times on attempt 1, want 1", got)
	}
	if got := len(script.seen["program"]); got != 1 {
		t.Fatalf("program ran %d times on attempt 1, want 1", got)
	}
	if got := len(script.seen["copy"]); got != 0 {
		t.Fatalf("copy ran %d times on attempt 1, want 0", got)
	}
	jevCalls := len(fake.calls)

	// attempt 2: only the failed program node re-runs, with the
	// correction hint routed to it; Jev nodes and the completed
	// selection node do not re-execute.
	script.badJSONNode = ""
	req.CorrectionNode = pipeline.StepProgramFlow
	req.CorrectionHint = "program flow unmarshal: invalid JSON"
	session, steps, err := GenFlowDAG(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("attempt 2 err = %v", err)
	}
	if session == nil || session.Name != "Morning Spine Release" {
		t.Fatalf("attempt 2 session = %v", session)
	}
	if got := len(script.seen["select"]); got != 1 {
		t.Errorf("select ran %d times total, want 1 (resumed, not re-run)", got)
	}
	if got := len(script.seen["program"]); got != 2 {
		t.Errorf("program ran %d times total, want 2 (failed once, retried once)", got)
	}
	if got := len(script.seen["copy"]); got != 1 {
		t.Errorf("copy ran %d times total, want 1", got)
	}
	if got := len(fake.calls); got != jevCalls {
		t.Errorf("Jev ran %d times total, want %d (no Jev re-execution on retry)", got, jevCalls)
	}
	if got := script.seen["program"][1].User; !strings.Contains(got, "Previous attempt rejected") {
		t.Errorf("retried program prompt lacks the correction hint: %q", got)
	}
	if len(steps) != 7 {
		t.Fatalf("attempt 2 steps = %d, want 7", len(steps))
	}
	for i, step := range steps {
		if step.Position != i {
			t.Errorf("steps[%d].Position = %d, want %d", i, step.Position, i)
		}
	}
}

func TestGenFlowDAG_TargetedRetry_SelectPoses(t *testing.T) {
	ids := flowTestPoseIDs()
	script := &flowScript{
		selectOut:  flowSelectJSON(ids...),
		programOut: flowProgramJSON(flowProgramPoses(ids...)...),
		copyOut:    flowCopyJSON,
	}
	fake := &fakeDecisionClient{}
	installProviders(t, script)
	installFakeDecisionClient(t, fake)

	resume := &FlowDAGResume{}
	req := flowTestRequest()
	req.Resume = resume
	if _, _, err := GenFlowDAG(context.Background(), req, nil); err != nil {
		t.Fatalf("attempt 1 err = %v", err)
	}
	jevCalls := len(fake.calls)

	// attempt 2: the service validation rejected the selection, so
	// only selection and its downstream nodes re-run; the Jev nodes
	// and targeting do not. The new selection rotates the pose order,
	// and the program answers for the new selection, as a real model
	// would: if the program node had not re-run, the session would
	// keep the old order.
	rotated := append(append([]string{}, ids[1:]...), ids[0])
	script.selectOut = flowSelectJSON(rotated...)
	script.programOut = flowProgramJSON(flowProgramPoses(rotated...)...)
	req.CorrectionNode = pipeline.StepSelectPoses
	req.CorrectionHint = "Exercise ID 'bogus' is not in the provided [EXERCISES] list."
	session, _, err := GenFlowDAG(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("attempt 2 err = %v", err)
	}
	poses, err := session.GetPoses()
	if err != nil {
		t.Fatalf("attempt 2 poses: %v", err)
	}
	if len(poses) != len(ids) || poses[0].ExerciseID != ids[1] || poses[len(poses)-1].ExerciseID != ids[0] {
		t.Errorf("attempt 2 poses do not follow the rotated selection: first=%q last=%q", poses[0].ExerciseID, poses[len(poses)-1].ExerciseID)
	}
	if got := len(script.seen["select"]); got != 2 {
		t.Errorf("select ran %d times total, want 2", got)
	}
	if got := len(script.seen["program"]); got != 2 {
		t.Errorf("program ran %d times total, want 2 (downstream of the new selection)", got)
	}
	if got := len(script.seen["copy"]); got != 2 {
		t.Errorf("copy ran %d times total, want 2 (downstream of the new program)", got)
	}
	if got := len(fake.calls); got != jevCalls {
		t.Errorf("Jev ran %d times total, want %d (no Jev re-execution on retry)", got, jevCalls)
	}
}

func TestGenFlowDAG_WhyTrailInCopyPrompt(t *testing.T) {
	ids := flowTestPoseIDs()
	script := &flowScript{
		selectOut:  flowSelectJSON(ids...),
		programOut: flowProgramJSON(flowProgramPoses(ids...)...),
		copyOut:    flowCopyJSON,
	}
	// canned Jev answers: a recovery adjustment driven by sleep,
	// and muscle targeting driven by the requested muscles.
	fake := &fakeDecisionClient{answers: map[string]dm.Answer{
		"recovery":      {Kind: dm.KindScore, Score: 2.0},
		"recovery:why":  {Kind: dm.KindChoice, Choice: "sleep"},
		"targeting:why": {Kind: dm.KindChoice, Choice: "muscles"},
	}}
	installProviders(t, script)
	installFakeDecisionClient(t, fake)

	req := flowTestRequest()
	req.HealthSnapshot = &model.HealthSnapshot{
		SleepHours: 5.5, SleepBaseline: 7.5, SleepPresent: true,
		HRVRMSSD: 42, HRVRecentAvg: 45, HRVPresent: true,
	}
	if _, _, err := GenFlowDAG(context.Background(), req, nil); err != nil {
		t.Fatalf("GenFlowDAG = %v", err)
	}
	if got := len(script.seen["copy"]); got != 1 {
		t.Fatalf("copy ran %d times, want 1", got)
	}
	prompt := script.seen["copy"][0].User
	for _, want := range []string{
		"Recovery shaped this session because of sleep (sleep last night: 5.5h (baseline 7.5h))",
		"Muscle focus follows the user-requested muscles (core)",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("copy prompt lacks the trail line %q:\n%s", want, prompt)
		}
	}
}

// Rest step exemption: flow pose transitions keep their finer
// range. The recovery scaler returns saved hold seconds as
// transition rest precise to the second, inside the flow cap.
func TestFlowTransitionRestExemptFromRestStep(t *testing.T) {
	poses := []model.FlowPose{{ExerciseID: "pigeon", Duration: 60, Rest: 7}}
	scaled, detail := scaleFlowRecovery(poses,
		pipeline.HealthAssessment{VolumeModifier: 0.9})
	if detail == "" || scaled[0].Duration != 54 || scaled[0].Rest != 13 {
		t.Errorf("scaled flow pose = %+v (%q), want 54s hold and 13s transition",
			scaled[0], detail)
	}
}
