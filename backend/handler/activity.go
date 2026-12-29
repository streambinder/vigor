package handler

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/handler/dto"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/service"
)

func initActivity(app *fiber.App) {
	app.Post("/activity/shuffle/:id", middleware.Authorized(), postActivityShuffle)
	app.Post("/activity/swap/:id", middleware.Authorized(), postActivitySwap)
}

func postActivityShuffle(c *fiber.Ctx) error {
	activityID := c.Params("id")
	if activityID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "activity id is required"})
	}

	activity, err := service.ShuffleActivity(c.Locals("userID").(uuid.UUID), activityID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrActivityNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "activity not found"})
		case errors.Is(err, service.ErrNotParticipant):
			return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "only training participants can shuffle exercises"})
		case errors.Is(err, service.ErrTrainingCompleted):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot shuffle exercises in completed training"})
		case errors.Is(err, service.ErrInvalidExercise):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "activity has no valid exercise"})
		case errors.Is(err, service.ErrNoAlternativeFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "no alternative exercise found"})
		default:
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
	}

	return c.JSON(dto.PostActivityShuffleResponse(activity))
}

func postActivitySwap(c *fiber.Ctx) error {
	activityID := c.Params("id")
	if activityID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "activity id is required"})
	}
	var req dto.PostActivitySwapRequest
	if err := c.BodyParser(&req); err != nil || req.ExerciseID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "exercise id is required"})
	}

	activity, err := service.SwapActivity(c.Locals("userID").(uuid.UUID), activityID, req.ExerciseID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrActivityNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "activity not found"})
		case errors.Is(err, service.ErrNotParticipant):
			return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "only training participants can swap exercises"})
		case errors.Is(err, service.ErrTrainingCompleted):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot swap exercises in completed training"})
		case errors.Is(err, service.ErrUnknownExercise):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "unknown exercise"})
		case errors.Is(err, service.ErrMobilityInWork):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "mobility exercise cannot enter a work routine"})
		default:
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
	}

	return c.JSON(dto.PostActivitySwapResponse(activity))
}
