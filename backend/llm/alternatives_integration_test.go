//go:build integration

package llm

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// Armed integration regression for the element-alternative and
// derivation defects: an empty request of the day, a gym prompt
// opening every session on one of two cardio machines, and
// declared hypertrophy/posture goals. The gym prompt is gym
// logistics, not goal evidence: no fat-loss goal may derive from
// it, the unchosen machine must not return as a finisher, the
// opener keeps its asked minutes as one bout, and targeting must
// not collapse to legs-only off a derived summary. The judge
// reads the chosen/unchosen marking and stays clean on adherence.
func TestGenTrainingDAGAlternativeOpenerDeclaredGoals(t *testing.T) {
	requireReasoningProvider(t)
	// release pooled provider connections so goleak in TestMain does
	// not flag the idle HTTP/2 read loops as leaked goroutines; the
	// generic Decisions provider rides the default transport
	defer func() {
		if transport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}()
	for _, tc := range []struct {
		name, gymPrompt, chosen, unchosen string
	}{
		{"treadmill first", "In questa palestra comincia sempre con 10 minuti di tapis roulant o cyclette.", "walking-on-incline-treadmill", "stationary-bike-walk"},
		{"bike first", "In questa palestra comincia sempre con 10 minuti di cyclette o tapis roulant.", "stationary-bike-walk", "walking-on-incline-treadmill"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runAlternativeOpenerCell(t, tc.gymPrompt, tc.chosen, tc.unchosen)
		})
	}
}

func runAlternativeOpenerCell(t *testing.T, gymPrompt, chosen, unchosen string) {
	t.Helper()
	work := integrationTypePool(t)
	work = append(work,
		model.Exercise{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Aliases: []string{"tapis roulant"}, Muscles: []string{"legs"}, PrimaryMuscles: []string{"legs"}, Equipment: []string{"treadmill"}, Mode: "either", Difficulty: 30, Type: "machines_cables", MovementPattern: []string{"Cardio"}},
		model.Exercise{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Aliases: []string{"cyclette"}, Muscles: []string{"legs"}, PrimaryMuscles: []string{"legs"}, Equipment: []string{"stationary bike"}, Mode: "duration", Difficulty: 35, Type: "machines_cables", MovementPattern: []string{"Cardio"}},
	)
	_, warmup, cooldown := integrationPool()
	profile := integrationProfile(t, nil, nil)
	profile.Language = "italian"
	req := TrainingGenerationRequest{
		Profiles:          []model.Profile{profile},
		Goals:             []model.Goal{{ID: "hypertrophy", Description: "build muscle"}, {ID: "posture", Description: "postural strength"}},
		AllGoals:          []model.Goal{{ID: "hypertrophy", Description: "build muscle"}, {ID: "posture", Description: "postural strength"}, {ID: "fat-loss", Description: "lose body fat"}},
		WorkExercises:     work,
		WarmupExercises:   warmup,
		CooldownExercises: cooldown,
		ElementCatalog:    work,
		EquipmentIDs:      []string{"treadmill", "stationary bike", "leverage machine", "cable"},
		Methodologies: []model.Methodology{
			integrationMethodology(t, "circuit", "rounds of exercises", model.ExerciseDensity{Min: 6, Max: 10}),
			integrationMethodology(t, "strength", "progressive overload", model.ExerciseDensity{Min: 4, Max: 8}),
		},
		ValidMuscles:       []string{"legs", "glutes", "chest", "back", "shoulders", "arms", "core"},
		ValidEquipment:     []string{"treadmill", "stationary bike", "leverage machine", "cable"},
		ValidTypes:         []model.ExerciseType{{ID: "machines_cables", Aliases: []string{"machines and cables"}}, {ID: "bodyweight", Aliases: []string{"bodyweight"}}},
		GymPrompt:          gymPrompt,
		Duration:           45,
		SkipWarmupCooldown: true,
		Correlator:         fixtureCorrelator(work),
	}

	training, steps, err := GenTrainingDAG(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("GenTrainingDAG: %v", err)
	}

	// derivation: no goal question decided fat-loss, and no
	// downstream state or prompt summary carries it as a goal.
	for _, step := range steps {
		if step.Step == string(pipeline.StepDeriveParams) {
			for _, answer := range step.DM.Data().Answers {
				if answer.ID == "goal:fat-loss" && answer.Noul >= 0.5 {
					t.Errorf("fat-loss derived from the gym prompt: noul %.2f", answer.Noul)
				}
			}
			if strings.Contains(step.DM.Data().State, "Goals: fat-loss") {
				t.Error("derive state carries a fat-loss summary")
			}
		}
	}

	byID := poolByID(work, warmup, cooldown)
	var workBlocks []model.Block
	upperWork := false
	for _, routine := range training.Routines {
		if routine.Type == "work" {
			workBlocks = routine.Blocks
		}
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				if activity.ExerciseID == unchosen {
					t.Errorf("unchosen alternative returned as work: %+v", block)
				}
				if ex, ok := byID[activity.ExerciseID]; ok && routine.Type == "work" {
					for _, muscle := range ex.PrimaryMuscles {
						if muscle == "chest" || muscle == "back" || muscle == "arms" || muscle == "shoulders" {
							upperWork = true
						}
					}
				}
			}
		}
	}
	if len(workBlocks) == 0 || len(workBlocks[0].Activities) != 1 ||
		workBlocks[0].Activities[0].ExerciseID != chosen ||
		workBlocks[0].Activities[0].Duration != 600 || workBlocks[0].Repeats != 1 {
		t.Errorf("first work block = %+v, want the chosen opener at 600s x1", workBlocks)
	}
	if !upperWork {
		t.Error("targeting collapsed to legs-only: no upper-body primary work")
	}
	t.Logf("training %q duration %ds blocks %d", training.Name, training.CalculateDuration(), len(workBlocks))

	elements, conflicts, patterns, accommodations, summary, reasons := JudgeContextFromSteps(steps)
	judgeInput := JudgeInput{
		GymPrompt:               gymPrompt,
		DurationMinutes:         45,
		Training:                training,
		Exercises:               byID,
		EquipmentIDs:            req.EquipmentIDs,
		Elements:                elements,
		Conflicts:               conflicts,
		DecisionReasons:         reasons,
		ContraindicatedPatterns: patterns,
		Accommodations:          accommodations,
		SelectionSummary:        summary,
	}
	state := judgeState(judgeInput)
	if !strings.Contains(state, "unchosen alternative") {
		t.Errorf("judge state does not mark the unchosen alternative:\n%s", state)
	}
	result, err := JudgeTraining(context.Background(), judgeInput)
	if err != nil {
		t.Fatalf("JudgeTraining: %v", err)
	}
	t.Logf("judge probabilities: %v findings: %v", result.Probabilities, result.Findings)
	for _, finding := range result.Findings {
		if finding.Criterion == pipeline.CriterionExplicitAdherence {
			t.Errorf("judge blocks on explicit adherence: %+v", finding)
		}
	}
}
