//go:build integration

package llm

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

// Armed integration regression for the program-rule defects: a
// preselected strength session, every muscle group, declared
// hypertrophy/posture goals, a gym prompt opening on one of two
// cardio machines and a reported spinal condition. The pool
// offers an unrequested cardio station, two heavy stations of
// one pattern and a tagged extension station. The served
// program must keep the asked opener, carry no other cardio
// work, stack no duplicated heavy pattern in one block, pass
// the deterministic gate, and its copy must not claim equipment
// kinds the program does not use.
func TestGenTrainingDAGProgramRulesStrength(t *testing.T) {
	requireReasoningProvider(t)
	defer func() {
		if transport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}()
	machine := func(id, name, muscle, equipment, pattern, mechanic string) model.Exercise {
		return model.Exercise{
			ID: id, Name: name, Muscles: []string{muscle},
			PrimaryMuscles: []string{muscle}, Equipment: []string{equipment},
			Mode: "reps", Difficulty: 35, Type: "machines_cables",
			MovementPattern: []string{pattern}, Mechanic: mechanic,
		}
	}
	work := []model.Exercise{
		machine("chest-press-machine", "Chest Press Machine", "chest", "chest press machine", "Push", "compound"),
		machine("lever-high-row", "High Row Machine", "back", "high row machine", "Pull", "compound"),
		machine("lever-deadlift", "Deadlift Machine", "back", "deadlift machine", "Hinge", "compound"),
		machine("smith-machine-romanian-deadlift", "Smith Machine Romanian Deadlift", "glutes", "smith machine", "Hinge", "compound"),
		machine("leg-press-machine", "Leg Press Machine", "legs", "leg press machine", "Squat", "compound"),
		machine("assisted-dip-machine", "Assisted Dip Machine", "chest", "assisted dip machine", "Push", "compound"),
		machine("lever-pullover", "Pullover Machine", "shoulders", "pullover machine", "Pull", "compound"),
		machine("preacher-curl-machine", "Preacher Curl Machine", "arms", "preacher curl machine", "Isolation", "isolation"),
		machine("lever-seated-crunch", "Ab Crunch Machine", "core", "ab crunch machine", "Core", "compound"),
	}
	extension := machine("back-extension-machine", "Back Extension Machine", "back", "back extension machine", "Hinge", "isolation")
	extension.Patterns = []string{"spinal-extension"}
	work = append(work, extension,
		model.Exercise{ID: "walking-on-incline-treadmill", Name: "Walking On Incline Treadmill", Aliases: []string{"tapis roulant"}, Muscles: []string{"legs"}, PrimaryMuscles: []string{"legs"}, Equipment: []string{"treadmill"}, Mode: "either", Difficulty: 30, Type: "machines_cables", MovementPattern: []string{"Cardio"}, Mechanic: "compound"},
		model.Exercise{ID: "stationary-bike-walk", Name: "Stationary Bike Walk", Aliases: []string{"cyclette"}, Muscles: []string{"legs"}, PrimaryMuscles: []string{"legs"}, Equipment: []string{"stationary bike"}, Mode: "duration", Difficulty: 35, Type: "machines_cables", MovementPattern: []string{"Cardio"}, Mechanic: "compound"},
		model.Exercise{ID: "elliptical-trainer", Name: "Elliptical Machine", Muscles: []string{"legs"}, PrimaryMuscles: []string{"legs"}, Equipment: []string{"elliptical machine"}, Mode: "duration", Difficulty: 40, Type: "machines_cables", MovementPattern: []string{"Cardio"}, Mechanic: "compound"},
	)
	_, warmup, cooldown := integrationPool()
	profile := integrationProfile(t, []string{"iperlordosi"}, nil)
	profile.Language = "italian"
	strength := integrationMethodology(t, "strength",
		"Traditional lifting with sets, reps and weight. Activities must use reps. Compound rest ninety seconds or more, rotation through other stations included.",
		model.ExerciseDensity{Min: 5, Max: 8})
	if err := strength.SetWork(model.MethodologyWork{
		MinDifficulty: 25, MinCompoundRestSeconds: 90,
	}); err != nil {
		t.Fatalf("strength work: %v", err)
	}
	equipment := []string{
		"treadmill", "stationary bike", "elliptical machine", "chest press machine",
		"high row machine", "deadlift machine", "smith machine", "leg press machine",
		"assisted dip machine", "pullover machine", "preacher curl machine",
		"ab crunch machine", "back extension machine",
	}
	req := TrainingGenerationRequest{
		Profiles:           []model.Profile{profile},
		Goals:              []model.Goal{{ID: "hypertrophy", Description: "build muscle"}, {ID: "posture", Description: "postural strength"}},
		AllGoals:           []model.Goal{{ID: "hypertrophy", Description: "build muscle"}, {ID: "posture", Description: "postural strength"}, {ID: "fat-loss", Description: "lose body fat"}},
		Muscles:            []string{"chest", "back", "shoulders", "arms", "core", "glutes", "legs"},
		Methodology:        &strength,
		Methodologies:      []model.Methodology{strength},
		Type:               "machines_cables",
		WorkExercises:      work,
		WarmupExercises:    warmup,
		CooldownExercises:  cooldown,
		ElementCatalog:     work,
		EquipmentIDs:       equipment,
		ValidMuscles:       []string{"legs", "glutes", "chest", "back", "shoulders", "arms", "core"},
		ValidEquipment:     equipment,
		ValidTypes:         []model.ExerciseType{{ID: "machines_cables", Aliases: []string{"machines and cables"}}},
		GymPrompt:          "Comincia sempre con sessione di 10m di tapis roulant o cyclette.",
		Duration:           45,
		SkipWarmupCooldown: true,
		Correlator:         fixtureCorrelator(work),
	}

	training, steps, err := GenTrainingDAG(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("GenTrainingDAG: %v", err)
	}
	byID := poolByID(work, warmup, cooldown)
	for _, routine := range training.Routines {
		if routine.Type != "work" {
			continue
		}
		for _, block := range routine.Blocks {
			loaded := make(map[string]string)
			for _, activity := range block.Activities {
				ex := byID[activity.ExerciseID]
				if hasMovementPattern(ex, "Cardio") &&
					activity.ExerciseID != "walking-on-incline-treadmill" {
					t.Errorf("unrequested cardio work programmed: %s", activity.ExerciseID)
				}
				if activity.ExerciseID == "back-extension-machine" {
					t.Errorf("tagged spinal-extension station programmed under the reported condition")
				}
				if ex.Mechanic == "compound" && activity.WeightKg > 0 && activity.Reps > 0 {
					for _, pattern := range truePatternsOfExercise(ex) {
						if first, seen := loaded[pattern]; seen {
							t.Errorf("duplicated heavy %s pattern in one block: %s and %s",
								pattern, first, activity.ExerciseID)
						}
						loaded[pattern] = activity.ExerciseID
					}
				}
			}
		}
	}
	if strings.Contains(strings.ToLower(training.Description), "cavi") {
		t.Errorf("copy claims cables the program does not use: %q", training.Description)
	}
	elements, conflicts, patterns, accommodations, summary, reasons := JudgeContextFromSteps(steps)
	gate := DeterministicGate(JudgeInput{
		GymPrompt:               req.GymPrompt,
		DurationMinutes:         45,
		Training:                training,
		Exercises:               byID,
		EquipmentIDs:            equipment,
		Elements:                elements,
		Conflicts:               conflicts,
		DecisionReasons:         reasons,
		ContraindicatedPatterns: patterns,
		Accommodations:          accommodations,
		SelectionSummary:        summary,
		MinCompoundRestSeconds:  90,
	})
	if !gate.Passed {
		t.Errorf("gate violations: %v", gate.Violations)
	}
	t.Logf("training %q duration %ds gate notes %v copy %q",
		training.Name, training.CalculateDuration(), gate.Notes, training.Description)
}
