package prompt

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	qt "github.com/valyala/quicktemplate"
	"gorm.io/datatypes"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func coverageProfile() model.Profile {
	data := datatypes.JSON(`{"goals":["strength"],"injuries":[{"description":"knee pain","year":2021},{"description":"wrist sprain","year":2023}],"limitations":["no jumping","no overhead"],"conditions":["asthma"],"preferences":{"exercises":["squat"],"equipment":["barbell"]}}`)
	return model.Profile{
		FirstName: "Ada",
		Birthdate: time.Date(1990, 5, 4, 0, 0, 0, 0, time.UTC),
		Gender:    "female",
		Language:  "italian",
		Height:    168,
		Weight:    62,
		Data:      data,
	}
}

func coverageSnapshot() *model.HealthSnapshot {
	return &model.HealthSnapshot{
		SleepPresent: true, SleepHours: 6.5, SleepBaseline: 7.5, SleepDeviation: -13.3,
		HRVPresent: true, HRVRMSSD: 42, HRVRecentAvg: 45, HRVBaseline: 50, HRVHasZScore: true, HRVZScore: -1.2, HRVDeviation: -10,
		RHRPresent: true, RestingHR: 58, RHRBaseline: 55, RHRDeviationBpm: 2.5,
		BaselineDays: 28, RecoveryDays: 55,
		ExternalWorkouts: []model.ExternalWorkoutSummary{
			{DaysAgo: 1, ExerciseType: "run", DurationMins: 40},
			{DaysAgo: 3, ExerciseType: "swim", DurationMins: 30},
		},
	}
}

func coverageTraining() model.Training {
	completedIn := 3600
	id := uuid.New()
	return model.Training{
		ID:          id,
		Name:        "Leg Day",
		Methodology: "strength",
		Duration:    3600,
		CompletedIn: &completedIn,
		CreatedAt:   time.Now().AddDate(0, 0, -2),
		Routines: []model.Routine{
			{Type: "work", Blocks: []model.Block{
				{Activities: []model.Activity{
					{ExerciseID: "squat", WeightKg: 60, Reps: 8},
					{ExerciseID: "plank", WeightKg: 0, Reps: 1},
				}},
			}},
		},
	}
}

func TestPromptTemplatesCoverage(t *testing.T) {
	profile := coverageProfile()
	plainProfile := model.Profile{Gender: "male"}
	snapshot := coverageSnapshot()
	training := coverageTraining()
	outputs := map[string]string{}

	outputs["constraintsMulti"] = NodeConstraintsUser([]model.Profile{profile, plainProfile})
	outputs["constraintsSingle"] = NodeConstraintsUser([]model.Profile{plainProfile})
	outputs["constraintsNone"] = NodeConstraintsUser(nil)

	outputs["healthNil"] = NodeHealthUser(nil)
	outputs["healthEmpty"] = NodeHealthUser(&model.HealthSnapshot{})
	outputs["healthFull"] = NodeHealthUser(snapshot)
	noZ := coverageSnapshot()
	noZ.HRVHasZScore = false
	outputs["healthNoZ"] = NodeHealthUser(noZ)

	quality := false
	avg, max := 120, 150
	fb := map[uuid.UUID]model.TrainingFeedback{
		training.ID: {
			Quality:          &quality,
			QualityReason:    "too hard",
			Message:          "brutal",
			ActivityFeedback: datatypes.JSON(`{"squat":"too_easy","row":"too_hard"}`),
		},
	}
	hr := map[uuid.UUID]*model.HealthExerciseSession{
		training.ID: {AvgHR: &avg, MaxHR: &max},
	}
	outputs["historyFull"] = NodeHistoryUser([]model.Training{training}, fb, hr)
	outputs["historyEmpty"] = NodeHistoryUser(nil, nil, nil)
	good := true
	fb[training.ID] = model.TrainingFeedback{Quality: &good, ActivityFeedback: datatypes.JSON(`{"squat":"ok"}`)}
	hr[training.ID] = &model.HealthExerciseSession{AvgHR: &avg}
	outputs["historyGood"] = NodeHistoryUser([]model.Training{training}, fb, hr)
	noCompleted := training
	noCompleted.CompletedIn = nil
	outputs["historyBare"] = NodeHistoryUser([]model.Training{noCompleted}, nil, nil)

	outputs["derive"] = NodeDeriveParamsUser("free text request", []string{"article a", "article b"})
	outputs["deriveBare"] = NodeDeriveParamsUser("", nil)

	outputs["readinessUser"] = ReadinessUser(snapshot, []model.Training{training})
	outputs["readinessUserEmpty"] = ReadinessUser(nil, nil)
	outputs["readinessInstructions"] = ReadinessInstructions()
	outputs["readinessLevels"] = ReadinessLevels()
	outputs["deriveMethodologyInstructions"] = DeriveMethodologyInstructions()
	outputs["deriveMethodologyAutoOption"] = DeriveMethodologyAutoOption()
	outputs["deriveTypeInstructions"] = DeriveTypeInstructions()
	outputs["deriveTypeMixedOption"] = DeriveTypeMixedOption()
	outputs["deriveProgramInstructions"] = DeriveProgramInstructions()
	outputs["deriveGoalInstructions"] = DeriveGoalInstructions("hypertrophy", "muscle mass")
	outputs["deriveMuscleInstructions"] = DeriveMuscleInstructions("chest")
	outputs["deriveEquipmentInstructions"] = DeriveEquipmentInstructions("dumbbell")
	outputs["deriveFlagInstructions"] = DeriveFlagInstructions("plyometric (pliometrico)")
	outputs["deriveSkipWarmupCooldownInstructions"] = DeriveSkipWarmupCooldownInstructions()
	outputs["deriveExplicitProgramInstructions"] = DeriveExplicitProgramInstructions()
	outputs["progressionInstructions"] = ProgressionInstructions("bench-press", "too_easy", true, "60kg", 8)
	outputs["progressionOptionsTooEasy"] = ProgressionOptionsTooEasy()
	outputs["progressionOptionsTooHard"] = ProgressionOptionsTooHard()
	outputs["progressionOptionsQualityBad"] = ProgressionOptionsQualityBad()
	outputs["constraintContraindicatedVocabulary"] = ConstraintContraindicatedVocabulary()
	outputs["constraintAccommodationVocabulary"] = ConstraintAccommodationVocabulary()
	outputs["healthRecoveryInstructions"] = HealthRecoveryInstructions()
	outputs["healthRecoveryLevels"] = HealthRecoveryLevels()
	outputs["healthExtendWarmupInstructions"] = HealthExtendWarmupInstructions()
	outputs["muscleTargetingState"] = MuscleTargetingState(nil, nil, []string{"chest"}, map[string]int{"chest": 10}, pipeline.ConstraintExtraction{}, pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1}, "", "")
	outputs["muscleTargetingInstructions"] = MuscleTargetingInstructions("chest")
	outputs["muscleEmphasisLevels"] = MuscleEmphasisLevels()

	for name, out := range outputs {
		if out == "" {
			t.Errorf("%s returned an empty string", name)
		}
	}

	// Stream and Write variants of every template.
	var buf bytes.Buffer
	w := qt.AcquireWriter(&buf)
	defer qt.ReleaseWriter(w)
	StreamNodeConstraintsUser(w, []model.Profile{profile, plainProfile})
	StreamNodeDeriveParamsUser(w, "text", []string{"a"})
	StreamNodeHealthUser(w, snapshot)
	StreamNodeHistoryUser(w, []model.Training{training}, fb, hr)
	StreamReadinessUser(w, snapshot, nil)
	StreamDeriveMethodologyInstructions(w)
	StreamDeriveMethodologyAutoOption(w)
	StreamDeriveTypeInstructions(w)
	StreamDeriveTypeMixedOption(w)
	StreamDeriveProgramInstructions(w)
	StreamDeriveGoalInstructions(w, "hypertrophy", "muscle mass")
	StreamDeriveMuscleInstructions(w, "chest")
	StreamDeriveEquipmentInstructions(w, "dumbbell")
	StreamDeriveFlagInstructions(w, "plyometric (pliometrico)")
	StreamDeriveSkipWarmupCooldownInstructions(w)
	StreamDeriveExplicitProgramInstructions(w)
	StreamProgressionInstructions(w, "bench-press", "too_easy", true, "60kg", 8)
	StreamProgressionOptionsTooEasy(w)
	StreamProgressionOptionsTooHard(w)
	StreamProgressionOptionsQualityBad(w)
	StreamConstraintContraindicatedVocabulary(w)
	StreamConstraintAccommodationVocabulary(w)
	StreamHealthRecoveryInstructions(w)
	StreamHealthRecoveryLevels(w)
	StreamHealthExtendWarmupInstructions(w)
	StreamMuscleTargetingState(w, nil, nil, []string{"chest"}, map[string]int{"chest": 10}, pipeline.ConstraintExtraction{}, pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1}, "", "")
	StreamMuscleTargetingInstructions(w, "chest")
	StreamMuscleEmphasisLevels(w)
	StreamReadinessInstructions(w)
	StreamReadinessLevels(w)
	if buf.Len() == 0 {
		t.Fatal("stream variants wrote nothing")
	}

	buf.Reset()
	WriteNodeConstraintsUser(&buf, []model.Profile{profile})
	WriteNodeDeriveParamsUser(&buf, "", nil)
	WriteNodeHealthUser(&buf, nil)
	WriteNodeHistoryUser(&buf, nil, nil, nil)
	WriteReadinessUser(&buf, nil, []model.Training{training})
	WriteDeriveMethodologyInstructions(&buf)
	WriteDeriveMethodologyAutoOption(&buf)
	WriteDeriveTypeInstructions(&buf)
	WriteDeriveTypeMixedOption(&buf)
	WriteDeriveProgramInstructions(&buf)
	WriteDeriveGoalInstructions(&buf, "hypertrophy", "muscle mass")
	WriteDeriveMuscleInstructions(&buf, "chest")
	WriteDeriveEquipmentInstructions(&buf, "dumbbell")
	WriteDeriveFlagInstructions(&buf, "plyometric (pliometrico)")
	WriteDeriveSkipWarmupCooldownInstructions(&buf)
	WriteDeriveExplicitProgramInstructions(&buf)
	WriteProgressionInstructions(&buf, "bench-press", "too_easy", true, "60kg", 8)
	WriteProgressionOptionsTooEasy(&buf)
	WriteProgressionOptionsTooHard(&buf)
	WriteProgressionOptionsQualityBad(&buf)
	WriteConstraintContraindicatedVocabulary(&buf)
	WriteConstraintAccommodationVocabulary(&buf)
	WriteHealthRecoveryInstructions(&buf)
	WriteHealthRecoveryLevels(&buf)
	WriteHealthExtendWarmupInstructions(&buf)
	WriteMuscleTargetingState(&buf, nil, nil, []string{"chest"}, map[string]int{"chest": 10}, pipeline.ConstraintExtraction{}, pipeline.HealthAssessment{VolumeModifier: 1, IntensityModifier: 1}, "", "")
	WriteMuscleTargetingInstructions(&buf, "chest")
	WriteMuscleEmphasisLevels(&buf)
	WriteReadinessInstructions(&buf)
	WriteReadinessLevels(&buf)
	if buf.Len() == 0 {
		t.Fatal("write variants wrote nothing")
	}
}

func TestPromptUtilsCoverage(t *testing.T) {
	if got := formatWeight(60); got != "60kg" {
		t.Errorf("formatWeight(60) = %q", got)
	}
	if got := formatWeight(60.5); got != "60.5kg" {
		t.Errorf("formatWeight(60.5) = %q", got)
	}
	if formatDeviation(10) != "+10%" || formatDeviation(-16.4) != "-16%" {
		t.Error("formatDeviation mismatch")
	}
	if formatSD(1.26) != "+1.3" || formatSD(-1.24) != "-1.2" {
		t.Error("formatSD mismatch")
	}
	weights := activityWeights(coverageTraining())
	if len(weights) != 1 || weights["squat"].WeightKg != 60 {
		t.Errorf("activityWeights = %v", weights)
	}
	if !strings.Contains(NodeHealthUser(coverageSnapshot()), "Sleep last night") {
		t.Error("health prompt must render the snapshot")
	}
}
