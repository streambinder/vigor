package handler

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/handler/dto"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/service"
)

func initScheda(app *fiber.App) {
	app.Post("/scheda", middleware.Authorized(), postScheda)
	app.Get("/scheda", middleware.Authorized(), getSchede)
	app.Get("/scheda/:id", middleware.Authorized(), getScheda)
	app.Put("/scheda/:id", middleware.Authorized(), putScheda)
	app.Post("/scheda/:id/generate", middleware.Authorized(), postSchedaGenerate)
	app.Get("/exercises/catalog", middleware.Authorized(), getExerciseCatalog)
}

func schedaError(c *fiber.Ctx, err error) error {
	var validation *model.ValidationError
	switch {
	case errors.Is(err, service.ErrSchedaNotFound):
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "scheda not found"})
	case errors.Is(err, service.ErrSchedaDayNotFound):
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "scheda day not found"})
	case errors.Is(err, service.ErrSchedaGymNotFound):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "scheda gym not found"})
	case errors.Is(err, service.ErrSchedaArchived):
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "scheda is archived"})
	case errors.Is(err, service.ErrCalibrating):
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "scheda generation disabled during calibration"})
	case errors.As(err, &validation):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": validation.Message})
	default:
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "scheda request failed"})
	}
}

func postScheda(c *fiber.Ctx) error {
	var req dto.PostSchedaRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot parse JSON"})
	}
	scheda, err := service.CreateScheda(
		c.Locals("userID").(uuid.UUID), req.Name, req.GymID, req.Days)
	if err != nil {
		return schedaError(c, err)
	}
	return c.JSON(dto.PostSchedaResponse{
		Message: "scheda created successfully", Scheda: scheda,
	})
}

func getSchede(c *fiber.Ctx) error {
	schede, err := service.GetSchede(c.Locals("userID").(uuid.UUID))
	if err != nil {
		return schedaError(c, err)
	}
	if schede == nil {
		schede = []model.Scheda{}
	}
	return c.JSON(dto.GetSchedeResponse{Schede: schede})
}

func getScheda(c *fiber.Ctx) error {
	schedaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid scheda ID"})
	}
	scheda, err := service.GetScheda(c.Locals("userID").(uuid.UUID), schedaID)
	if err != nil {
		return schedaError(c, err)
	}
	return c.JSON(dto.GetSchedaResponse(scheda))
}

func putScheda(c *fiber.Ctx) error {
	schedaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid scheda ID"})
	}
	var req dto.PutSchedaRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot parse JSON"})
	}
	scheda, err := service.UpdateScheda(
		c.Locals("userID").(uuid.UUID), schedaID, service.UpdateSchedaParams{
			Name: req.Name, GymID: req.GymID,
			Archived: req.Archived, Days: req.Days,
		})
	if err != nil {
		return schedaError(c, err)
	}
	return c.JSON(dto.PutSchedaResponse{
		Message: "scheda updated successfully", Scheda: scheda,
	})
}

func postSchedaGenerate(c *fiber.Ctx) error {
	schedaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid scheda ID"})
	}
	var req dto.PostSchedaGenerateRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot parse JSON"})
		}
	}
	loc, err := service.ParseTimezone(c.Get("X-Timezone"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid timezone"})
	}
	training, postpone, err := service.GenerateSchedaTraining(
		c.Locals("userID").(uuid.UUID), schedaID, req.DayID, loc)
	if err != nil {
		return schedaError(c, err)
	}
	return c.JSON(dto.PostSchedaGenerateResponse{
		Training: training, Postpone: postpone,
	})
}

func getExerciseCatalog(c *fiber.Ctx) error {
	exercises, err := service.GetExerciseCatalog(c.Locals("userID").(uuid.UUID))
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(
			fiber.Map{"error": "failed to fetch exercise catalog"})
	}
	items := make([]dto.ExerciseCatalogItem, len(exercises))
	for i, ex := range exercises {
		items[i] = dto.ExerciseCatalogItem{
			ID: ex.ID, Name: ex.Name, Aliases: ex.Aliases,
			Equipment: ex.Equipment, PrimaryMuscles: ex.PrimaryMuscles,
			Mode: ex.Mode, Type: ex.Type, Loadable: ex.Loadable,
		}
	}
	return c.JSON(dto.GetExerciseCatalogResponse{Exercises: items})
}
