package handler

import (
	"errors"
	"net/http"
	"os"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/handler/dto"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/service"
)

func initPlan(app *fiber.App) {
	app.Post("/plan", middleware.Authorized(), postPlan)
	app.Get("/plan", middleware.Authorized(), getPlans)
	app.Get("/plan/:id", middleware.Authorized(), getPlan)
	app.Put("/plan/:id", middleware.Authorized(), putPlan)
	app.Post("/plan/:id/generate", middleware.Authorized(), postPlanGenerate)
	app.Post("/plan/share/:id", middleware.Authorized(), postSharePlan)
	app.Get("/plan/shared/:token", getSharedPlan)
	app.Post("/plan/shared/:token/claim", middleware.Authorized(), postClaimSharedPlan)
	app.Get("/exercise", middleware.Authorized(), getExercises)
}

func planError(c *fiber.Ctx, err error) error {
	var validation *model.ValidationError
	switch {
	case errors.Is(err, service.ErrPlanNotFound):
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "plan not found"})
	case errors.Is(err, service.ErrPlanDayNotFound):
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "plan day not found"})
	case errors.Is(err, service.ErrGymNotFound):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "gym not found"})
	case errors.Is(err, service.ErrPlanArchived):
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "plan is archived"})
	case errors.Is(err, service.ErrCalibrating):
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "plan generation disabled during calibration"})
	case errors.As(err, &validation):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": validation.Message})
	default:
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "plan request failed"})
	}
}

func postPlan(c *fiber.Ctx) error {
	var req dto.PostPlanRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot parse JSON"})
	}
	plan, err := service.CreatePlan(
		c.Locals("userID").(uuid.UUID), req.Name, req.Days)
	if err != nil {
		return planError(c, err)
	}
	return c.JSON(dto.PostPlanResponse{
		Message: "plan created successfully", Plan: plan,
	})
}

func getPlans(c *fiber.Ctx) error {
	plans, err := service.GetPlans(c.Locals("userID").(uuid.UUID))
	if err != nil {
		return planError(c, err)
	}
	if plans == nil {
		plans = []model.Plan{}
	}
	return c.JSON(dto.GetPlansResponse{Plans: plans})
}

func getPlan(c *fiber.Ctx) error {
	planID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid plan ID"})
	}
	plan, err := service.GetPlan(c.Locals("userID").(uuid.UUID), planID)
	if err != nil {
		return planError(c, err)
	}
	return c.JSON(dto.GetPlanResponse(plan))
}

func putPlan(c *fiber.Ctx) error {
	planID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid plan ID"})
	}
	var req dto.PutPlanRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot parse JSON"})
	}
	plan, err := service.UpdatePlan(
		c.Locals("userID").(uuid.UUID), planID, service.UpdatePlanParams{
			Name:     req.Name,
			Archived: req.Archived, Days: req.Days,
		})
	if err != nil {
		return planError(c, err)
	}
	return c.JSON(dto.PutPlanResponse{
		Message: "plan updated successfully", Plan: plan,
	})
}

func postPlanGenerate(c *fiber.Ctx) error {
	planID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid plan ID"})
	}
	var req dto.PostPlanGenerateRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot parse JSON"})
		}
	}
	loc, err := service.ParseTimezone(c.Get("X-Timezone"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid timezone"})
	}
	training, postpone, err := service.GeneratePlanTraining(
		c.Locals("userID").(uuid.UUID), planID, req.DayID, req.GymID, loc)
	if err != nil {
		return planError(c, err)
	}
	return c.JSON(dto.PostPlanGenerateResponse{
		Training: training, Postpone: postpone,
	})
}

func getExercises(c *fiber.Ctx) error {
	exercises, err := service.GetExercises(c.Locals("userID").(uuid.UUID))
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
	return c.JSON(dto.GetExercisesResponse{Exercises: items})
}

func postSharePlan(c *fiber.Ctx) error {
	planID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(
			fiber.Map{"error": "invalid plan ID"})
	}
	link, err := service.SharePlan(
		c.Locals("userID").(uuid.UUID), planID)
	if err != nil {
		return planError(c, err)
	}
	return c.JSON(dto.PostSharePlanResponse{
		Token: link.Token,
		URL:   os.Getenv("FRONTEND_URL") + "/p/" + link.Token,
	})
}

func getSharedPlan(c *fiber.Ctx) error {
	plan, exercises, err := service.GetSharedPlan(c.Params("token"))
	if err != nil {
		if errors.Is(err, service.ErrSharedLinkNotFound) {
			return c.Status(http.StatusNotFound).JSON(
				fiber.Map{"error": "shared link not found"})
		}
		return planError(c, err)
	}
	items := make([]dto.ExerciseCatalogItem, len(exercises))
	for i, ex := range exercises {
		items[i] = dto.ExerciseCatalogItem{
			ID: ex.ID, Name: ex.Name, Aliases: ex.Aliases,
			Equipment: ex.Equipment, PrimaryMuscles: ex.PrimaryMuscles,
			Mode: ex.Mode, Type: ex.Type, Loadable: ex.Loadable,
		}
	}
	return c.JSON(dto.GetSharedPlanResponse{
		Plan: dto.SharedPlan{
			Name: plan.Name, Days: plan.Days.Data(), Exercises: items,
		},
	})
}

func postClaimSharedPlan(c *fiber.Ctx) error {
	plan, err := service.ClaimSharedPlan(
		c.Locals("userID").(uuid.UUID), c.Params("token"))
	if err != nil {
		if errors.Is(err, service.ErrSharedLinkNotFound) {
			return c.Status(http.StatusNotFound).JSON(
				fiber.Map{"error": "shared link not found"})
		}
		if errors.Is(err, service.ErrAccessDenied) {
			return c.Status(http.StatusForbidden).JSON(
				fiber.Map{"error": "access denied"})
		}
		return planError(c, err)
	}
	return c.Status(http.StatusCreated).JSON(
		dto.PostClaimSharedPlanResponse{Plan: plan})
}
