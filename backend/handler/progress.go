package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/handler/dto"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/service"
)

func initProgress(app *fiber.App) {
	app.Get("/progress", middleware.Authorized(), getProgress)
	app.Get("/progress/weekly-target", middleware.Authorized(), getWeeklyTarget)
}

func getProgress(c *fiber.Ctx) error {
	progress, err := service.GetProgress(c.Locals("userID").(uuid.UUID))
	if err != nil {
		middleware.Log(c).Error().Err(err).Msg("failed to compute progress")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(dto.GetProgressResponse(progress))
}

func getWeeklyTarget(c *fiber.Ctx) error {
	// the week is computed in the user's timezone (cycle 019, R8), like
	// the health dates. An empty header falls back to UTC (current
	// behavior, so existing clients keep working); an invalid header
	// is a 400.
	loc := time.UTC
	if tz := c.Get("X-Timezone"); tz != "" {
		var err error
		loc, err = service.ParseTimezone(tz)
		if err != nil {
			middleware.Log(c).Warn().Err(err).Msg("invalid timezone header")
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": fmt.Sprintf("invalid timezone: %v", err)})
		}
	}

	weeklyTarget, err := service.GetWeeklyTarget(c.Locals("userID").(uuid.UUID), loc)
	if err != nil {
		middleware.Log(c).Error().Err(err).Msg("failed to compute weekly target")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(dto.GetWeeklyTargetResponse(weeklyTarget))
}
