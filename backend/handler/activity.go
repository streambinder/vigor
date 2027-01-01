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
	app.Post("/activity/alternative/:id", middleware.Authorized(), postActivityAlternative)
}

// postActivityAlternative proposes one random alternative
// exercise for the edit modal (cycle 080). It writes
// nothing: the client records the pick as an override.
func postActivityAlternative(c *fiber.Ctx) error {
	activityID := c.Params("id")
	if activityID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "activity id is required"})
	}
	var req dto.PostActivityAlternativeRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot parse JSON"})
		}
	}

	alternative, err := service.RandomAlternativeFor(
		c.Locals("userID").(uuid.UUID), activityID, req.ExcludeExerciseID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrActivityNotFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "activity not found"})
		case errors.Is(err, service.ErrNotParticipant):
			return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "only training participants can change exercises"})
		case errors.Is(err, service.ErrTrainingCompleted):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot change exercises in completed training"})
		case errors.Is(err, service.ErrInvalidExercise):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "activity has no valid exercise"})
		case errors.Is(err, service.ErrNoAlternativeFound):
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "no alternative exercise found"})
		default:
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
	}

	exercise := alternative.Exercise
	return c.JSON(dto.PostActivityAlternativeResponse{
		Exercise: dto.ExerciseCatalogItem{
			ID: exercise.ID, Name: exercise.Name, Aliases: exercise.Aliases,
			Equipment: exercise.Equipment, PrimaryMuscles: exercise.PrimaryMuscles,
			Mode: exercise.Mode, Type: exercise.Type, Loadable: exercise.Loadable,
		},
		Reps:     alternative.Reps,
		Duration: alternative.Duration,
		Rest:     alternative.Rest,
		WeightKg: alternative.WeightKg,
	})
}
