package service

import (
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// generatedValidationContext carries the deterministic lookup tables and
// duration policy the post-generation pipeline applies to a training,
// whether it comes from the generation DAG or from a refine step.
type generatedValidationContext struct {
	validExerciseIDs    map[string]string
	exerciseModes       map[string]string
	validModifierIDs    map[string]bool
	validRoutineTypes   map[string]bool
	weightedModifierIDs map[string]bool
	weightedExerciseIDs map[string]bool
	durationBased       bool
	// stripNonWork drops every non-work routine before validation
	// (work-only generations); requireWarmupCooldown demands exactly
	// one warmup and one cooldown routine. Generation ties both to the
	// same request flag; a refine strips nothing and requires only the
	// phases the original session carries.
	stripNonWork          bool
	requireWarmupCooldown bool
	// targetMinutes is the session length the duration policy aims at:
	// the user-requested minutes for a generation, the original session's
	// length for a refine.
	targetMinutes int
	// enforceDuration scales block repeats to the target and rejects the
	// training when the result drifts outside the tolerance band (fresh
	// generations). When false, the training keeps the length its program
	// computes to — with an AMRAP session still capped at the target,
	// whose length is a time cap rather than a sum of activities.
	enforceDuration bool
	// restStepSeconds is the rest step the methodology declares
	// in its knowledge record. Zero declares no step and rests
	// stand as emitted, as an explicit program requires.
	restStepSeconds int
	// maxBlockRepeats is the repeat maximum the methodology
	// declares (cycle 041). Zero declares no maximum.
	maxBlockRepeats int
	// openerMinutes and pinIDs carry the explicit-element pins
	// the recorded steps declare: the opener the duration
	// scaler must protect and restore, and every pin the
	// rebalance must not move. A refine declares none and
	// keeps its current behavior.
	openerMinutes map[string]int
	pinIDs        map[string]bool
}

// openerAndPinIDs extracts the opener protection and the soft
// pin set from the explicit elements a generation recorded:
// opener elements carry the asked minutes, exercise and
// finisher elements are pins the rebalance leaves alone. The
// same exercise asked at two ranks keeps the higher-rank
// opener minutes, as the gate reads them.
func openerAndPinIDs(elements []pipeline.ExplicitElement) (map[string]int, map[string]bool) {
	openerMinutes := make(map[string]int)
	openerRank := make(map[string]int)
	pinIDs := make(map[string]bool)
	for _, element := range elements {
		if element.ExerciseID == "" {
			continue
		}
		switch element.Kind {
		case "opener":
			pinIDs[element.ExerciseID] = true
			if rank, known := openerRank[element.ExerciseID]; !known || element.Rank > rank {
				openerRank[element.ExerciseID] = element.Rank
				openerMinutes[element.ExerciseID] = element.Minutes
			}
		case "exercise", "finisher":
			pinIDs[element.ExerciseID] = true
		}
	}
	return openerMinutes, pinIDs
}

// prepareGeneratedTraining normalizes a generated training and validates
// it deterministically. The normalization is the shared
// finalization the harness validate tool and production already
// ran (cycle 065), so preparing a finalized artifact is
// idempotent and never moves repeats or the opener a second
// time. It returns the validation error, if any.
func prepareGeneratedTraining(training *model.Training, ctx generatedValidationContext) error {
	// opener modes ride the validation context exercise
	// modes, so prepare reads the same opener semantics
	// harness finalization ran (cycle 069): zero minutes is
	// no asked duration, and asked minutes never convert a
	// reps exercise.
	openerModes := make(map[string]string, len(ctx.openerMinutes))
	for id := range ctx.openerMinutes {
		openerModes[id] = ctx.exerciseModes[id]
	}
	validationErr := llm.FinalizeTrainingArtifact(training, llm.FinalizeArtifactOptions{
		RestStepSeconds:     ctx.restStepSeconds,
		MaxBlockRepeats:     ctx.maxBlockRepeats,
		DurationBased:       ctx.durationBased,
		StripNonWork:        ctx.stripNonWork,
		TargetMinutes:       ctx.targetMinutes,
		EnforceDuration:     ctx.enforceDuration,
		AmrapCap:            true,
		WeightedModifierIDs: ctx.weightedModifierIDs,
		WeightModifier:      WeightModifier,
		OpenerMinutes:       ctx.openerMinutes,
		OpenerModes:         openerModes,
		PinIDs:              ctx.pinIDs,
		// structural validation only — muscle coverage is owned
		// by the strategy node, not the validator. It runs
		// after normalization and before scaling, as before.
		Validate: func() error {
			return training.Validate(ctx.validExerciseIDs, ctx.exerciseModes, ctx.validModifierIDs, ctx.validRoutineTypes, ctx.weightedModifierIDs, ctx.weightedExerciseIDs, ctx.requireWarmupCooldown)
		},
	})
	if validationErr == nil && ctx.enforceDuration {
		validationErr = training.ValidateDuration(ctx.targetMinutes)
	}
	return validationErr
}
