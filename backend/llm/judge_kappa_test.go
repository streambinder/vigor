package llm

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Kappa validation tooling (cycle 023, R6/Q-007). The labelling
// file is generated from runs: one row per workout with the
// request, the program and the copy in front of the labeller, and
// one binary verdict slot per criterion. The judge verdicts live
// in a companion file keyed by row id, so the labeller never sees
// them. Cohen's kappa is computed per criterion and overall on
// the held-out test split; the dev split calibrates thresholds.
//
// The file shapes are plain JSONL. A label is true when the
// criterion is satisfied (no violation), false when it is
// violated, null until labelled. The judge companion records the
// violation probability and the blocked verdict per criterion.

type judgeLabelRow struct {
	ID      string           `json:"id"`
	Split   string           `json:"split"` // dev or test
	Source  string           `json:"source"`
	Request string           `json:"request"`
	Program string           `json:"program"`
	Copy    string           `json:"copy"`
	Labels  map[string]*bool `json:"labels"`
}

type judgeVerdictRow struct {
	ID            string             `json:"id"`
	Split         string             `json:"split"`
	Model         string             `json:"model"`
	PromptHash    string             `json:"prompt_hash"`
	Probabilities map[string]float64 `json:"probabilities"`
	Blocked       map[string]bool    `json:"blocked"`
}

// judgeLabelProgram renders a training as the compact program
// text the labeller reads: the same activity lines the judge
// state carries, so human and judge read the same facts.
func judgeLabelProgram(training *model.Training, exercises map[string]model.Exercise) string {
	if training == nil {
		return "none"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "methodology %s, %d minutes\n", training.Methodology, training.CalculateDuration()/60)
	for _, routine := range training.Routines {
		fmt.Fprintf(&b, "%s:\n", routine.Type)
		for _, block := range routine.Blocks {
			fmt.Fprintf(&b, "  block x%d (rest %ds):\n", block.Repeats, block.Rest)
			for _, activity := range block.Activities {
				b.WriteString("    " + judgeActivityLine(activity, exercises) + "\n")
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// newJudgeLabelRow builds one labelling row with empty verdict
// slots for the four criteria.
func newJudgeLabelRow(id, split, source, request string, training *model.Training, exercises map[string]model.Exercise) judgeLabelRow {
	labels := make(map[string]*bool, len(judgeCriteria))
	for _, criterion := range judgeCriteria {
		labels[string(criterion)] = nil
	}
	copyText := ""
	if training != nil {
		copyText = strings.TrimSpace(training.Name + " | " + training.Description)
	}
	return judgeLabelRow{
		ID: id, Split: split, Source: source, Request: request,
		Program: judgeLabelProgram(training, exercises),
		Copy:    copyText, Labels: labels,
	}
}

// cohenKappa computes Cohen's kappa between two binary verdict
// series of equal length (true = criterion satisfied). It returns
// NaN when a series is constant and agreement is perfect by
// construction on one class only: kappa is undefined there, and
// the validation must say so instead of reporting 1.
func cohenKappa(human, judge []bool) float64 {
	if len(human) == 0 || len(human) != len(judge) {
		return math.NaN()
	}
	agree := 0
	humanTrue, judgeTrue := 0, 0
	for i := range human {
		if human[i] == judge[i] {
			agree++
		}
		if human[i] {
			humanTrue++
		}
		if judge[i] {
			judgeTrue++
		}
	}
	n := float64(len(human))
	observed := float64(agree) / n
	humanRate := float64(humanTrue) / n
	judgeRate := float64(judgeTrue) / n
	expected := humanRate*judgeRate + (1-humanRate)*(1-judgeRate)
	if expected >= 1 {
		return math.NaN()
	}
	return (observed - expected) / (1 - expected)
}

// judgeKappaReport computes kappa per criterion and overall over
// the labelled rows of one split. Rows with any null label are
// skipped per criterion; the counts ride the report so a kappa
// over three rows never reads as a validation.
func judgeKappaReport(labels []judgeLabelRow, verdicts []judgeVerdictRow, split string) (perCriterion map[string]float64, overall float64, counts map[string]int) {
	verdictByID := make(map[string]judgeVerdictRow, len(verdicts))
	for _, verdict := range verdicts {
		verdictByID[verdict.ID] = verdict
	}
	perCriterion = make(map[string]float64)
	counts = make(map[string]int)
	var allHuman, allJudge []bool
	for _, criterion := range judgeCriteria {
		var human, judge []bool
		for _, row := range labels {
			if row.Split != split {
				continue
			}
			label := row.Labels[string(criterion)]
			verdict, ok := verdictByID[row.ID]
			if label == nil || !ok {
				continue
			}
			human = append(human, *label)
			judge = append(judge, !verdict.Blocked[string(criterion)])
		}
		counts[string(criterion)] = len(human)
		perCriterion[string(criterion)] = cohenKappa(human, judge)
		allHuman = append(allHuman, human...)
		allJudge = append(allJudge, judge...)
	}
	return perCriterion, cohenKappa(allHuman, allJudge), counts
}

func TestCohenKappa(t *testing.T) {
	cases := []struct {
		name  string
		human []bool
		judge []bool
		want  float64
	}{
		{"perfect varied", []bool{true, false, true, false}, []bool{true, false, true, false}, 1},
		{"chance", []bool{true, true, false, false}, []bool{true, false, true, false}, 0},
		{"systematic inversion", []bool{true, false}, []bool{false, true}, -1},
		{"empty", nil, nil, math.NaN()},
		{"constant both", []bool{true, true}, []bool{true, true}, math.NaN()},
		{"length mismatch", []bool{true}, []bool{true, false}, math.NaN()},
	}
	for _, tc := range cases {
		got := cohenKappa(tc.human, tc.judge)
		if math.IsNaN(tc.want) {
			if !math.IsNaN(got) {
				t.Errorf("%s: kappa = %v, want NaN", tc.name, got)
			}
			continue
		}
		if math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: kappa = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestJudgeKappaReport(t *testing.T) {
	yes, no := true, false
	labels := []judgeLabelRow{
		{ID: "a", Split: "test", Labels: map[string]*bool{
			string(pipeline.CriterionConflictMitigation): &yes,
			string(pipeline.CriterionCopyTruth):          &no,
		}},
		{ID: "b", Split: "test", Labels: map[string]*bool{
			string(pipeline.CriterionConflictMitigation): &no,
			string(pipeline.CriterionCopyTruth):          nil,
		}},
		{ID: "c", Split: "dev", Labels: map[string]*bool{
			string(pipeline.CriterionConflictMitigation): &yes,
		}},
	}
	verdicts := []judgeVerdictRow{
		{ID: "a", Split: "test", Blocked: map[string]bool{
			string(pipeline.CriterionConflictMitigation): false,
			string(pipeline.CriterionCopyTruth):          true,
		}},
		{ID: "b", Split: "test", Blocked: map[string]bool{
			string(pipeline.CriterionConflictMitigation): true,
			string(pipeline.CriterionCopyTruth):          false,
		}},
		{ID: "c", Split: "dev", Blocked: map[string]bool{
			string(pipeline.CriterionConflictMitigation): true,
		}},
	}
	perCriterion, overall, counts := judgeKappaReport(labels, verdicts, "test")
	if counts[string(pipeline.CriterionConflictMitigation)] != 2 ||
		counts[string(pipeline.CriterionCopyTruth)] != 1 {
		t.Errorf("counts = %v", counts)
	}
	if perCriterion[string(pipeline.CriterionConflictMitigation)] != 1 {
		t.Errorf("mitigation kappa = %v, want 1", perCriterion[string(pipeline.CriterionConflictMitigation)])
	}
	if overall != 1 {
		t.Errorf("overall kappa = %v, want 1", overall)
	}
	row := newJudgeLabelRow("x", "dev", "probe", "request text", judgeFixtureTraining(), judgeFixtureExercises())
	if len(row.Labels) != 4 || row.Labels[string(pipeline.CriterionCopyTruth)] != nil {
		t.Errorf("label row slots = %v", row.Labels)
	}
	if !strings.Contains(row.Program, "Push-Up") || !strings.Contains(row.Copy, "Iron Circuit") {
		t.Errorf("label row program/copy:\n%s\n%s", row.Program, row.Copy)
	}
	if got := judgeLabelProgram(nil, nil); got != "none" {
		t.Errorf("nil program = %q", got)
	}
}

// TestJudgeKappaFromFiles computes kappa from a labelled file and
// its judge companion when VIGOR_JUDGE_LABELS and
// VIGOR_JUDGE_VERDICTS point at them; without the env it skips.
// This is the R6 measurement entry point once the labels return.
func TestJudgeKappaFromFiles(t *testing.T) {
	labelsPath := os.Getenv("VIGOR_JUDGE_LABELS")
	verdictsPath := os.Getenv("VIGOR_JUDGE_VERDICTS")
	if labelsPath == "" || verdictsPath == "" {
		t.Skip("set VIGOR_JUDGE_LABELS and VIGOR_JUDGE_VERDICTS to measure kappa")
	}
	read := func(path string, out any) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			switch rows := out.(type) {
			case *[]judgeLabelRow:
				var row judgeLabelRow
				if err := json.Unmarshal([]byte(line), &row); err != nil {
					t.Fatal(err)
				}
				*rows = append(*rows, row)
			case *[]judgeVerdictRow:
				var row judgeVerdictRow
				if err := json.Unmarshal([]byte(line), &row); err != nil {
					t.Fatal(err)
				}
				*rows = append(*rows, row)
			}
		}
	}
	var labels []judgeLabelRow
	var verdicts []judgeVerdictRow
	read(labelsPath, &labels)
	read(verdictsPath, &verdicts)
	for _, split := range []string{"dev", "test"} {
		perCriterion, overall, counts := judgeKappaReport(labels, verdicts, split)
		criteria := make([]string, 0, len(perCriterion))
		for criterion := range perCriterion {
			criteria = append(criteria, criterion)
		}
		sort.Strings(criteria)
		for _, criterion := range criteria {
			t.Logf("kappa %s %s = %.3f over %d labels", split, criterion, perCriterion[criterion], counts[criterion])
		}
		t.Logf("kappa %s overall = %.3f", split, overall)
	}
}
