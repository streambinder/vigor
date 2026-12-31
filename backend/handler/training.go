package handler

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/handler/dto"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/service"
)

func initTraining(app *fiber.App) {
	app.Post("/training", middleware.Authorized(), postTraining)
	app.Post("/training/cancel", middleware.Authorized(), postTrainingCancel)
	app.Get("/training/generation-status", middleware.Authorized(), getTrainingGenerationStatus)
	app.Post("/training/complete/:id", middleware.Authorized(), postTrainingCompleteById)
	app.Put("/training/feedback/:id", middleware.Authorized(), putTrainingFeedbackById)
	app.Get("/training/feedback/:id", middleware.Authorized(), getTrainingFeedbackById)
	app.Post("/training/partner/:id", middleware.Authorized(), postTrainingPartner)
	app.Post("/training/copy/:id", middleware.Authorized(), postTrainingCopy)
	app.Post("/training/refine/:id", middleware.Authorized(), postTrainingRefine)
	app.Get("/training", middleware.Authorized(), getTraining)
	app.Get("/training/partners/:id", middleware.Authorized(), getTrainingPartners)
	app.Delete("/training/:id", middleware.Authorized(), deleteTrainingById)
}

func postTraining(c *fiber.Ctx) error {
	if c.Get("Accept") == "text/event-stream" {
		return postTrainingSSE(c)
	}
	return postTrainingJSON(c)
}

// postTrainingJSON is the original synchronous handler.
func postTrainingJSON(c *fiber.Ctx) error {
	var req dto.PostTrainingRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	// the request as the client sent it, kept verbatim for the trajectory
	rawRequest := append([]byte(nil), c.Body()...)

	loc, err := service.ParseTimezone(c.Get("X-Timezone"))
	if err != nil {
		middleware.Log(c).Warn().Err(err).Msg("invalid timezone header")
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": fmt.Sprintf("invalid timezone: %v", err)})
	}

	training, err := service.GenerateTraining(
		c.Context(),
		c.Locals("userID").(uuid.UUID),
		req.Duration, req.Equipment, req.Gym, req.Prompt, req.Partners,
		req.SkipWarmupCooldown, req.Methodology, req.Goals, req.Muscles, req.StillSoreMuscles,
		req.Type, req.Flags, req.DisableGymPrompt, req.DisableDefaultPrompt,
		rawRequest, loc, nil,
	)
	if err != nil {
		return trainingError(c, err)
	}

	return c.JSON(dto.PostTrainingResponse(*training))
}

// postTrainingSSE streams generation progress via SSE, then sends the final training.
// events: "step" with {"step":"STEP_NAME"} (a finalization
// rejection adds a "notice" object naming the criterion, severity,
// responsible step, restart step and attempts), "done" with full
// training JSON,
// "error" with {"error":"msg","code":"code"} where code is a machine-readable
// failure class (empty for unknown errors) so clients can decide whether a
// retry is worthwhile.
// sseHeartbeatInterval is the period of the SSE heartbeat written during
// a streamed generation. The heartbeat bounds the delay between a client
// disconnect and its detection: without it, a disconnect surfaces only
// at the next step event, and a fast generation completes before the
// writer notices the client is gone.
const sseHeartbeatInterval = time.Second

// heartbeatWrites calls write on every tick until stop is closed. The
// write is an SSE comment: clients ignore it, and the write itself is the
// disconnect probe.
func heartbeatWrites(stop <-chan struct{}, interval time.Duration, write func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			write()
		}
	}
}

func postTrainingSSE(c *fiber.Ctx) error {
	var req dto.PostTrainingRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	loc, err := service.ParseTimezone(c.Get("X-Timezone"))
	if err != nil {
		middleware.Log(c).Warn().Err(err).Msg("invalid timezone header")
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": fmt.Sprintf("invalid timezone: %v", err)})
	}

	userID := c.Locals("userID").(uuid.UUID)

	// one generation per user: a second POST while one is in flight
	// is a conflict, not a second generation. The check and the
	// registration are one atomic registry operation, so two
	// concurrent POSTs cannot both start.
	ctx, _, ok := trainingGenerations.start(userID)
	if !ok {
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "generation_in_progress"})
	}

	// the request as the client sent it, kept verbatim for the trajectory
	rawRequest := append([]byte(nil), c.Body()...)

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	// X-Accel-Buffering disables response buffering at the nginx
	// reverse proxy in front of this service. With buffering on, step
	// events and heartbeats accumulate in the proxy buffer: the client
	// sees no progress, and its disconnect never surfaces here as a
	// failed write, so a cancelled generation runs to completion.
	c.Set("X-Accel-Buffering", "no")

	// the stream reports progress, it does not own the generation:
	// the generation runs under a context held by the registry, and
	// only the explicit cancel endpoint cancels it. A failed stream
	// write — a client that cancels, or goes away, e.g. the app going
	// to the background — stops the writer only, and the generation
	// continues detached until it completes or is cancelled. The
	// context is created here, not inside the stream writer: the
	// fiber context is pooled and must not be touched from the
	// writer goroutine.
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		// safety net: the explicit finish after GenerateTraining
		// runs first; this one only matters if the generation
		// panics, so a leaked entry can never 409 later POSTs.
		defer trainingGenerations.finish(userID)

		// the DAG reports progress from parallel node goroutines:
		// every write to the response stream is serialized on mu, so
		// a step event can never interleave with another write
		var mu sync.Mutex
		dead := false
		writeEvent := func(format string, args ...any) {
			mu.Lock()
			defer mu.Unlock()
			if dead {
				return
			}
			if _, err := fmt.Fprintf(w, format, args...); err != nil {
				dead = true
				return
			}
			if err := w.Flush(); err != nil {
				dead = true
			}
		}

		// heartbeat: a comment write every interval, so a disconnect is
		// detected within one interval even between step events
		stop := make(chan struct{})
		var stopOnce sync.Once
		stopHeartbeat := func() { stopOnce.Do(func() { close(stop) }) }
		defer stopHeartbeat()
		go heartbeatWrites(stop, sseHeartbeatInterval, func() { writeEvent(": hb\n\n") })

		// progress callback writes SSE step events; a
		// finalization rejection rides the same event with its
		// notice, so the app can say why the generation went
		// back and from which node it restarts
		onProgress := func(event pipeline.ProgressEvent) {
			data, _ := json.Marshal(event)
			writeEvent("event: step\ndata: %s\n\n", data)
		}

		training, genErr := service.GenerateTraining(
			ctx, userID,
			req.Duration, req.Equipment, req.Gym, req.Prompt, req.Partners,
			req.SkipWarmupCooldown, req.Methodology, req.Goals, req.Muscles, req.StillSoreMuscles,
			req.Type, req.Flags, req.DisableGymPrompt, req.DisableDefaultPrompt,
			rawRequest, loc, onProgress,
		)
		// the generation ended: drop the registry entry before the
		// terminal event, so a second POST arriving while the done
		// event is written is not refused for a finished generation.
		trainingGenerations.finish(userID)
		stopHeartbeat()

		if genErr != nil {
			errMsg := trainingErrorMessage(genErr)
			writeEvent("event: error\ndata: {\"error\":%q,\"code\":%q}\n\n", errMsg, trainingErrorCode(genErr))
			return
		}

		data, _ := json.Marshal(dto.PostTrainingResponse(*training))
		writeEvent("event: done\ndata: %s\n\n", data)
	})

	return nil
}

// postTrainingCancel aborts the caller's in-flight training
// generation, if any: it is the only path that produces a
// generation_cancelled trajectory. With nothing in flight it is an
// idempotent no-op (204), so a stale cancel — the generation just
// finished — is not an error.
func postTrainingCancel(c *fiber.Ctx) error {
	userID := c.Locals("userID").(uuid.UUID)
	if trainingGenerations.cancel(userID) {
		return c.SendStatus(http.StatusOK)
	}
	return c.SendStatus(http.StatusNoContent)
}

// getTrainingGenerationStatus reports whether a generation is in
// flight for the caller. The reattach poll reads it when the SSE
// stream dropped: in_progress true means the backend is still
// working and the client must keep waiting (a generation with an
// LLM-backed decision model runs minutes, past any fixed poll
// timeout tuned on faster generations); false with no new
// training landed is the known outcome the client may report as
// a failure.
func getTrainingGenerationStatus(c *fiber.Ctx) error {
	userID := c.Locals("userID").(uuid.UUID)
	inProgress, startedAt := trainingGenerations.inProgress(userID)
	body := fiber.Map{"in_progress": inProgress}
	if inProgress {
		body["started_at"] = startedAt.UTC().Format(time.RFC3339)
	}
	return c.JSON(body)
}

// trainingError returns the appropriate HTTP error for a generation failure.
func trainingError(c *fiber.Ctx, err error) error {
	var typeUnavailable *service.TypeUnavailableError
	var flagUnavailable *service.FlagUnavailableError
	var poolEmpty *service.PoolEmptyError
	switch {
	case errors.As(err, &typeUnavailable):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": typeUnavailable.Error()})
	case errors.As(err, &flagUnavailable):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": flagUnavailable.Error()})
	case errors.As(err, &poolEmpty):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": poolEmpty.Error()})
	case errors.Is(err, service.ErrInvalidExerciseType):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "unknown training type"})
	case errors.Is(err, service.ErrInvalidExerciseFlag):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "unknown training flag"})
	case errors.Is(err, service.ErrInvalidMuscleFeedback):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid still-sore muscles"})
	case errors.Is(err, service.ErrGenerationCancelled):
		return c.Status(499).JSON(fiber.Map{"error": "generation cancelled"})
	case errors.Is(err, service.ErrDurationRequired):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "duration is required"})
	case errors.Is(err, service.ErrDurationOutOfRange):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "duration must be between 10 and 180 minutes"})
	case errors.Is(err, service.ErrPromptTooLong):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "prompt exceeds maximum length"})
	case errors.Is(err, service.ErrFetchResource):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "could not fetch linked resource"})
	case errors.Is(err, service.ErrUserNotFound):
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid session"})
	case errors.Is(err, service.ErrInvalidGym):
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "gym not found"})
	case errors.Is(err, service.ErrMalformedTraining):
		c.Set("Retry-After", "3")
		return c.Status(http.StatusServiceUnavailable).JSON(fiber.Map{"error": "malformed generated training"})
	default:
		middleware.Log(c).Error().Err(err).Msg("failed to generate training")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
}

// trainingErrorCode returns a machine-readable class for a generation error,
// sent alongside the message in SSE error events. Clients retry only transient
// codes; deterministic client-side rejections carry their own code so a retry
// is never attempted. Empty means unknown (legacy behavior: retry).
func trainingErrorCode(err error) string {
	var typeUnavailable *service.TypeUnavailableError
	var flagUnavailable *service.FlagUnavailableError
	var poolEmpty *service.PoolEmptyError
	switch {
	case errors.As(err, &typeUnavailable):
		return "type_unavailable"
	case errors.As(err, &flagUnavailable):
		return "flag_unavailable"
	case errors.As(err, &poolEmpty):
		return "pool_empty"
	case errors.Is(err, service.ErrInvalidExerciseType):
		return "invalid_exercise_type"
	case errors.Is(err, service.ErrInvalidExerciseFlag):
		return "invalid_exercise_flag"
	case errors.Is(err, service.ErrInvalidMuscleFeedback):
		return "invalid_muscle_feedback"
	case errors.Is(err, service.ErrGenerationCancelled):
		return "cancelled"
	case errors.Is(err, service.ErrMalformedTraining):
		return "malformed_training"
	default:
		return ""
	}
}

// trainingErrorMessage extracts a user-facing error message from a generation error.
func trainingErrorMessage(err error) string {
	var typeUnavailable *service.TypeUnavailableError
	var flagUnavailable *service.FlagUnavailableError
	var poolEmpty *service.PoolEmptyError
	switch {
	case errors.As(err, &typeUnavailable):
		return typeUnavailable.Error()
	case errors.As(err, &flagUnavailable):
		return flagUnavailable.Error()
	case errors.As(err, &poolEmpty):
		return poolEmpty.Error()
	case errors.Is(err, service.ErrInvalidExerciseType):
		return "unknown training type"
	case errors.Is(err, service.ErrInvalidExerciseFlag):
		return "unknown training flag"
	case errors.Is(err, service.ErrInvalidMuscleFeedback):
		return "invalid still-sore muscles"
	case errors.Is(err, service.ErrGenerationCancelled):
		return "generation cancelled"
	case errors.Is(err, service.ErrFetchResource):
		return "could not fetch linked resource"
	case errors.Is(err, service.ErrMalformedTraining):
		return "malformed generated training"
	case errors.Is(err, service.ErrDurationRequired):
		return "duration is required"
	case errors.Is(err, service.ErrDurationOutOfRange):
		return "duration must be between 10 and 180 minutes"
	default:
		return err.Error()
	}
}

func getTraining(c *fiber.Ctx) error {
	trainings, err := service.GetTrainings(c.Locals("userID").(uuid.UUID))
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(dto.GetTrainingResponse{Trainings: trainings})
}

func getTrainingPartners(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	partners, err := service.GetTrainingPartners(c.Locals("userID").(uuid.UUID), trainingID)
	if err != nil {
		if errors.Is(err, service.ErrTrainingNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "training not found"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	partnerInfos := make([]dto.PartnerInfo, len(partners))
	for i, p := range partners {
		partnerInfos[i] = dto.NewPartnerInfo(p)
	}

	return c.JSON(dto.GetTrainingPartnersResponse{Partners: partnerInfos})
}

func deleteTrainingById(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	isOwner, err := service.DeleteTraining(c.Locals("userID").(uuid.UUID), trainingID)
	if err != nil {
		if errors.Is(err, service.ErrTrainingNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "training not found"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	if isOwner {
		return c.JSON(dto.DeleteTrainingResponse{Message: "training deleted successfully"})
	}
	return c.JSON(dto.DeleteTrainingResponse{Message: "removed from training"})
}

func postTrainingCompleteById(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	var req dto.PostTrainingCompleteRequest
	_ = c.BodyParser(&req) // ignore error, feedback is optional for backwards compat

	training, err := service.CompleteTraining(
		c.Locals("userID").(uuid.UUID),
		trainingID,
		req.Quality,
		req.QualityReason,
		req.Message,
		req.ActivityFeedback,
		req.ActivityActuals,
		req.ActivityReports,
		req.CompletedIn,
		req.MuscleChallenge,
		req.JointPainMuscles,
	)
	if err != nil {
		if errors.Is(err, service.ErrTrainingNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "training not found"})
		}
		if errors.Is(err, service.ErrInvalidActivityActuals) {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid activity actuals"})
		}
		if errors.Is(err, service.ErrInvalidMuscleFeedback) {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid muscle feedback"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "failed to update training"})
	}

	return c.JSON(dto.PostTrainingCompleteResponse{Message: "training updated successfully", Training: *training})
}

func putTrainingFeedbackById(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	var req dto.PostTrainingCompleteRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	training, err := service.UpdateTrainingFeedback(
		c.Locals("userID").(uuid.UUID),
		trainingID,
		req.Quality,
		req.QualityReason,
		req.Message,
		req.ActivityFeedback,
		req.ActivityActuals,
		req.CompletedIn,
		req.MuscleChallenge,
		req.JointPainMuscles,
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTrainingNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "training not found"})
		case errors.Is(err, service.ErrTrainingNotCompleted):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training not completed"})
		case errors.Is(err, service.ErrInvalidActivityActuals):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid activity actuals"})
		case errors.Is(err, service.ErrInvalidMuscleFeedback):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid muscle feedback"})
		default:
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "failed to update feedback"})
		}
	}

	return c.JSON(dto.PostTrainingCompleteResponse{Message: "feedback updated successfully", Training: *training})
}

func getTrainingFeedbackById(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	feedback, err := service.GetUserFeedback(c.Locals("userID").(uuid.UUID), trainingID)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "failed to fetch feedback"})
	}
	if feedback == nil {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "no feedback found"})
	}

	return c.JSON(feedback)
}

func postTrainingPartner(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	var req dto.PostTrainingPartnerRequest
	if err := c.BodyParser(&req); err != nil || req.Partner == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "partner is required"})
	}

	err := service.AddTrainingPartner(c.Locals("userID").(uuid.UUID), trainingID, req.Partner)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTrainingNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "training not found"})
		case errors.Is(err, service.ErrUserNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "user not found"})
		case errors.Is(err, service.ErrCannotAddSelf):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot add yourself as partner"})
		case errors.Is(err, service.ErrPartnerExists):
			return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "partner already added"})
		default:
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid partner UUID"})
		}
	}

	return c.JSON(dto.PostTrainingPartnerResponse{Message: "partner added"})
}

func postTrainingRefine(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	var req dto.PostTrainingRefineRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	// the request as the client sent it, kept verbatim for the trajectory
	rawRequest := append([]byte(nil), c.Body()...)

	training, err := service.RefineTraining(c.Locals("userID").(uuid.UUID), trainingID, req.Critique, rawRequest)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTrainingNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "training not found"})
		case errors.Is(err, service.ErrCritiqueRequired):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "critique is required"})
		case errors.Is(err, service.ErrPromptTooLong):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "prompt exceeds maximum length"})
		case errors.Is(err, service.ErrTrainingAlreadyCompleted):
			return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "training already completed"})
		case errors.Is(err, service.ErrUserNotFound):
			return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid session"})
		case errors.Is(err, service.ErrMalformedTraining):
			c.Set("Retry-After", "3")
			return c.Status(http.StatusServiceUnavailable).JSON(fiber.Map{"error": "malformed generated training"})
		default:
			middleware.Log(c).Error().Err(err).Msg("failed to refine training")
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
	}

	return c.JSON(dto.PostTrainingRefineResponse(*training))
}

func postTrainingCopy(c *fiber.Ctx) error {
	trainingID := c.Params("id")
	if trainingID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "training id is required"})
	}

	var req dto.PostTrainingCopyRequest
	if err := c.BodyParser(&req); err != nil || req.Target == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "target is required"})
	}

	clone, err := service.CopyTraining(c.Locals("userID").(uuid.UUID), trainingID, req.Target)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTrainingNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "training not found"})
		case errors.Is(err, service.ErrAccessDenied):
			return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "access denied"})
		case errors.Is(err, service.ErrUserNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "user not found"})
		default:
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid target UUID"})
		}
	}

	return c.JSON(dto.PostTrainingCopyResponse(*clone))
}
