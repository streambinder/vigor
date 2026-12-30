package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/util"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	maxFlowRetries          = 2
	flowDurationTolerance   = 0.25
	recentTrainingForFlowHr = 72 // hours window to check for recently trained muscles
	// Flow sessions are short guided app sessions (stretching, yoga,
	// pilates), not studio classes: 10-30 minutes. Product decision by
	// Davide 16/12/2026, informed by the literature (see
	// vigor-research/flow-duration-cap.md): studio classes run 45-60
	// minutes, but a Vigor flow is a short guided session and its
	// structure (at most 40 poses, holds of at most 60 s) caps it
	// around 40 minutes anyway.
	minFlowDurationMinutes = 10
	maxFlowDurationMinutes = 30
)

var (
	ErrMalformedFlow = errors.New("malformed generated flow")
	ErrFlowNotFound  = errors.New("flow session not found")
)

// GenerateFlow creates a new AI-generated flow/yoga session.
func GenerateFlow(ctx context.Context, userID uuid.UUID, duration int, muscles []string, prompt string, request []byte) (*model.FlowSession, error) {
	if duration <= 0 {
		return nil, ErrDurationRequired
	}
	if duration < minFlowDurationMinutes || duration > maxFlowDurationMinutes {
		return nil, ErrDurationOutOfRange
	}
	if len(prompt) > maxPromptLength {
		return nil, ErrPromptTooLong
	}

	var profile model.Profile
	if err := database.DB.First(&profile, "user_id = ?", userID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	// muscle auto-resolution: use recently trained muscles if none provided
	targetMuscles := muscles
	musclesFromRecent := false
	if len(targetMuscles) == 0 {
		var recentTraining model.Training
		err := database.DB.
			Where("user_id = ? AND completed_at > ?", userID, clock.Now().Add(-time.Hour*recentTrainingForFlowHr)).
			Order("completed_at desc").
			First(&recentTraining).Error
		if err == nil && len(recentTraining.Muscles) > 0 {
			targetMuscles = recentTraining.Muscles
			musclesFromRecent = true
		} else {
			var allMuscles []model.Muscle
			database.Knowledge.Find(&allMuscles)
			for _, m := range allMuscles {
				targetMuscles = append(targetMuscles, m.ID)
			}
		}
	}

	// exercise pool: merge cooldown + warmup exercises (both mobility family, low progression, bodyweight)
	cooldownExercises, err := rag.RetrieveCooldownExercises(targetMuscles)
	if err != nil {
		return nil, err
	}
	warmupExercises, err := rag.RetrieveWarmupExercises()
	if err != nil {
		return nil, err
	}
	exercises := mergeDeduplicateExercises(cooldownExercises, warmupExercises)

	knowledge, err := loadNodeKnowledge([]model.Profile{profile}, nil, prompt)
	if err != nil {
		return nil, err
	}
	var mobilityContext *model.KnowledgeContext
	if methodology, err := rag.RetrieveMethodology("mobility"); err == nil && methodology != nil {
		ctx := methodology.GetContext()
		mobilityContext = &ctx
	}

	// canonical lookup: normalize any incoming ID (lowercase, spaces/underscores→dashes)
	// and resolve to the exact exercise ID from the retrieved pool — no DB round-trip needed
	canonicalID := util.CanonicalExerciseIDs(func() []string {
		ids := make([]string, len(exercises))
		for i, ex := range exercises {
			ids[i] = ex.ID
		}
		return ids
	}())
	exerciseMuscles := make(map[string][]string, len(exercises))
	for _, ex := range exercises {
		exerciseMuscles[ex.ID] = ex.Muscles
	}

	// Jev-node inputs for the flow DAG: recent trainings with their
	// feedback and HR aggregates, recent flows, and the health
	// snapshot. A missing snapshot reads as no health adjustment.
	recentTrainings, recentFeedback, recentHR := loadFlowHistory(userID)
	var recentFlows []model.FlowSession
	database.DB.
		Where("user_id = ?", userID).
		Order("created_at desc").
		Limit(recentTrainingMaxResults).
		Find(&recentFlows)
	healthSnapshot, _ := GetHealthSnapshot(userID, time.UTC)

	var (
		session        *model.FlowSession
		steps          []model.ModelStep
		correctionHint string
		correctionNode pipeline.GenerationStep
		lastReasoning  string
		llmErr         error
		muscleSet      = make(map[string]bool)
		// one resume per generation: the DAG fills it as nodes
		// complete, so each retry re-runs only the failed node and
		// the nodes downstream of it (FR-006) instead of the whole DAG.
		resume = &llm.FlowDAGResume{}
	)

	// one server-issued conversation per generation (cycle 058):
	// opened here, reused by every attempt, deleted at generation
	// end also on error and cancellation. an open failure degrades
	// the generation to chat completions without failing it.
	conversation := llm.OpenGenerationConversation(ctx)
	defer conversation.Close(ctx)

	for attempt := 0; attempt <= maxFlowRetries; attempt++ {
		session, steps, llmErr = llm.GenFlowDAG(ctx, llm.FlowGenerationRequest{
			Profile:            profile,
			Muscles:            targetMuscles,
			MusclesFromRecent:  musclesFromRecent,
			Exercises:          exercises,
			Knowledge:          knowledge,
			MobilityContext:    mobilityContext,
			UserPrompt:         prompt,
			Duration:           duration,
			CorrectionHint:     correctionHint,
			CorrectionNode:     correctionNode,
			Resume:             resume,
			Conversation:       conversation,
			LastReasoningModel: lastReasoning,
			HealthSnapshot:     healthSnapshot,
			RecentTrainings:    recentTrainings,
			RecentFeedback:     recentFeedback,
			RecentHR:           recentHR,
			RecentFlows:        recentFlows,
		}, nil)
		if llmErr != nil {
			// a single model serves every node: pin the retry to the
			// model the first node of the failed attempt used.
			lastReasoning = model.LegacyPrompt(steps).Reasoning.Model
			correctionHint = "LLM query failed: " + llmErr.Error()
			correctionNode = llm.FailedFlowNode(llmErr)
			log.Warn().Int("attempt", attempt).Err(llmErr).Msg("flow generation LLM error, retrying")
			continue
		}

		lastReasoning = model.LegacyPrompt(steps).Reasoning.Model

		// unmarshal poses to validate and hydrate
		poses, parseErr := session.GetPoses()
		if parseErr != nil || len(poses) < 4 || len(poses) > 40 {
			correctionHint = "Output must contain between 4 and 40 poses in the 'poses' array."
			if parseErr != nil {
				correctionHint = "Poses JSON is malformed: " + parseErr.Error()
			}
			correctionNode = pipeline.StepSelectPoses
			log.Warn().Int("attempt", attempt).Str("reason", correctionHint).Msg("flow generation invalid pose count, retrying")
			session = nil
			continue
		}

		// validate each pose has a valid duration and exercise ID from the retrieved pool
		allValid := true
		for i, pose := range poses {
			if pose.Duration <= 0 {
				correctionHint = "Each pose must have duration > 0 seconds."
				correctionNode = pipeline.StepProgramFlow
				allValid = false
				break
			}
			canonical, ok := canonicalID[util.NormalizeExerciseID(pose.ExerciseID)]
			if !ok {
				correctionHint = "Exercise ID '" + pose.ExerciseID + "' is not in the provided [EXERCISES] list. Use only exercise IDs from that list."
				correctionNode = pipeline.StepSelectPoses
				allValid = false
				break
			}
			poses[i].ExerciseID = canonical
		}
		if !allValid {
			log.Warn().Int("attempt", attempt).Str("reason", correctionHint).Msg("flow generation invalid exercise ID, retrying")
			session = nil
			continue
		}

		// duration check: compute total and validate against target ±25%
		holdSec := 0
		for _, pose := range poses {
			holdSec += pose.Duration
		}
		restSec := 0
		for i, pose := range poses {
			if i < len(poses)-1 {
				restSec += pose.Rest
			}
		}
		totalSec := holdSec + restSec
		targetSec := duration * 60
		low := int(float64(targetSec) * (1 - flowDurationTolerance))
		high := int(float64(targetSec) * (1 + flowDurationTolerance))

		if totalSec < low {
			// LLM produced too little content — retry with correction, don't try to scale up
			// (stretching 560s to 1500s by inflating hold times produces unrealistic sessions)
			correctionHint = fmt.Sprintf(
				"Total session duration is %ds but target is %ds. Add more poses or increase hold durations so the total is between %ds and %ds.",
				totalSec, targetSec, low, high,
			)
			correctionNode = pipeline.StepProgramFlow
			log.Warn().Int("attempt", attempt).Str("reason", correctionHint).Msg("flow generation under duration, retrying")
			session = nil
			continue
		}

		if totalSec > high {
			// LLM ran long — scale hold durations down proportionally; clamped to [10s, original]
			targetHoldSec := targetSec - restSec
			if targetHoldSec < len(poses)*10 {
				targetHoldSec = len(poses) * 10
			}
			scale := float64(targetHoldSec) / float64(max(holdSec, 1))
			for i := range poses {
				tuned := int(float64(poses[i].Duration) * scale)
				if tuned < 10 {
					tuned = 10
				}
				poses[i].Duration = tuned
			}
			totalSec = restSec
			for _, pose := range poses {
				totalSec += pose.Duration
			}
			log.Info().Int("originalSec", holdSec+restSec).Int("tunedSec", totalSec).Int("targetSec", targetSec).Msg("trimmed flow session duration")
			// if clamping to minimums still leaves us over, retry
			if totalSec > high {
				correctionHint = fmt.Sprintf(
					"Total session duration is still %ds after trimming. Use fewer poses or shorter holds so the total is between %ds and %ds.",
					totalSec, low, high,
				)
				correctionNode = pipeline.StepProgramFlow
				log.Warn().Int("attempt", attempt).Str("reason", correctionHint).Msg("flow generation over duration after trim, retrying")
				session = nil
				continue
			}
		}

		// hydrate pose names and details from knowledge DB
		// normalize exercise IDs: LLMs often swap hyphens for underscores
		muscleSet = make(map[string]bool) // reset per attempt
		poseIDs := make([]string, 0, len(poses))
		for _, pose := range poses {
			poseIDs = append(poseIDs, pose.ExerciseID)
		}
		localizer := newExerciseLocalizer(profile.Language, poseIDs)
		for i, pose := range poses {
			var exercise model.Exercise
			if err := database.Knowledge.First(&exercise, "id = ?", pose.ExerciseID).Error; err != nil {
				log.Warn().Err(err).Str("exercise", pose.ExerciseID).Msg("flow pose exercise not found in knowledge DB")
				continue
			}
			snapshot := localizer.localize(exercise)
			poses[i].Name = snapshot.Name
			if detailJSON, marshalErr := json.Marshal(snapshot); marshalErr == nil {
				poses[i].Detail = detailJSON
			}
			for _, m := range exercise.Muscles {
				muscleSet[m] = true
			}
		}

		// write hydrated poses back
		if err := session.SetPoses(poses); err != nil {
			return nil, err
		}

		session.Duration = totalSec
		break
	}

	if session == nil {
		log.Error().Err(llmErr).Msg("flow generation failed after all retries")
		return nil, ErrMalformedFlow
	}

	session.References = datatypes.NewJSONType(session.UsedKnowledge.References())
	session.FactIndices = nil
	session.Trajectory = &model.Trajectory{Steps: steps}
	if len(request) > 0 {
		session.Trajectory.Request = request
	}
	session.Trajectory.Summarize()
	session.UserID = userID
	// use muscles actually covered by selected poses, not just the input target
	actualMuscles := make([]string, 0, len(muscleSet))
	for m := range muscleSet {
		actualMuscles = append(actualMuscles, m)
	}
	if len(actualMuscles) == 0 {
		actualMuscles = targetMuscles // fallback if hydration found nothing
	}
	session.Muscles = pq.StringArray(actualMuscles)
	session.Request = prompt

	if err := database.DB.Create(session).Error; err != nil {
		return nil, err
	}

	return session, nil
}

// GetFlowSessions returns all flow sessions for a user, ordered by pending first, then by date descending.
func GetFlowSessions(userID uuid.UUID) ([]model.FlowSession, error) {
	var sessions []model.FlowSession
	err := database.DB.
		Preload("Trajectory.Steps", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("user_id = ?", userID).
		Order("(completed_at IS NOT NULL), COALESCE(completed_at, created_at) DESC").
		Find(&sessions).Error
	return sessions, err
}

// DeleteFlowSession deletes a flow session owned by userID.
func DeleteFlowSession(userID uuid.UUID, sessionID string) error {
	sid, err := uuid.Parse(sessionID)
	if err != nil {
		return ErrFlowNotFound
	}
	result := database.DB.Where("id = ? AND user_id = ?", sid, userID).Delete(&model.FlowSession{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrFlowNotFound
	}
	return nil
}

// CompleteFlowSession marks a flow session as completed.
func CompleteFlowSession(userID uuid.UUID, sessionID string) (*model.FlowSession, error) {
	sid, err := uuid.Parse(sessionID)
	if err != nil {
		return nil, ErrFlowNotFound
	}

	var session model.FlowSession
	if err := database.DB.First(&session, "id = ? AND user_id = ?", sid, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrFlowNotFound
		}
		return nil, err
	}

	now := clock.Now()
	session.CompletedAt = &now
	if err := database.DB.Save(&session).Error; err != nil {
		return nil, err
	}

	// load the trajectory for the response
	var trajectory model.Trajectory
	if err := database.DB.
		Preload("Steps", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("flow_session_id = ?", session.ID).
		First(&trajectory).Error; err != nil {
		log.Error().Err(err).Str("flow_session", session.ID.String()).Msg("failed to load flow trajectory")
	} else {
		trajectory.Summarize()
		session.Trajectory = &trajectory
	}

	return &session, nil
}

// loadFlowHistory loads the Jev-node inputs for the flow DAG: recent
// trainings with their feedback and HR aggregates, mirroring the
// training service's window and batch loads.
func loadFlowHistory(userID uuid.UUID) (
	recentTrainings []model.Training,
	recentFeedback map[uuid.UUID]model.TrainingFeedback,
	recentHR map[uuid.UUID]*model.HealthExerciseSession,
) {
	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("user_id = ? and completed_at > ?", userID, clock.Now().Add(-time.Hour*24*recentTrainingDays)).
		Order("completed_at desc").
		Limit(recentTrainingMaxResults).
		Find(&recentTrainings).Error; err != nil {
		return nil, nil, nil
	}

	// batch-load user's feedback for recent trainings
	recentFeedback = make(map[uuid.UUID]model.TrainingFeedback)
	if len(recentTrainings) > 0 {
		trainingIDs := make([]uuid.UUID, len(recentTrainings))
		for i, t := range recentTrainings {
			trainingIDs[i] = t.ID
		}
		var feedbacks []model.TrainingFeedback
		database.DB.Where("user_id = ? AND training_id IN ?", userID, trainingIDs).Find(&feedbacks)
		for _, fb := range feedbacks {
			recentFeedback[fb.TrainingID] = fb
		}
	}

	// HR aggregates for recent trainings: batch query for [HISTORY] section enrichment
	recentHR = make(map[uuid.UUID]*model.HealthExerciseSession)
	if len(recentTrainings) > 0 {
		trainingIDs := make([]uuid.UUID, len(recentTrainings))
		for i, t := range recentTrainings {
			trainingIDs[i] = t.ID
		}
		var sessions []model.HealthExerciseSession
		database.DB.Select("training_id, avg_hr, max_hr").
			Where("user_id = ? AND training_id IN ?", userID, trainingIDs).
			Find(&sessions)
		for i := range sessions {
			if sessions[i].TrainingID != nil {
				recentHR[*sessions[i].TrainingID] = &sessions[i]
			}
		}
	}

	return recentTrainings, recentFeedback, recentHR
}

// mergeDeduplicateExercises merges two exercise slices, deduplicating by ID.
func mergeDeduplicateExercises(a, b []model.Exercise) []model.Exercise {
	seen := make(map[string]bool, len(a))
	result := make([]model.Exercise, 0, len(a)+len(b))
	for _, ex := range a {
		if !seen[ex.ID] {
			seen[ex.ID] = true
			result = append(result, ex)
		}
	}
	for _, ex := range b {
		if !seen[ex.ID] {
			seen[ex.ID] = true
			result = append(result, ex)
		}
	}
	return result
}
