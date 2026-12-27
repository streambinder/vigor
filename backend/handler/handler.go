package handler

import (
	"net"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/handler/middleware"
)

// Init initializes the Fiber application with middleware and routes.
// This function must be called before starting the server.
func Init() *fiber.App {
	config := fiber.Config{
		BodyLimit: 10 * 1024 * 1024, // allow windowed HR samples + sessions
	}
	// Only configured proxies may speak for the client IP. With
	// no TRUSTED_PROXIES, forwarding headers are ignored, so a
	// spoofed header cannot move a per-IP bucket.
	if proxies := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); proxies != "" {
		parts := strings.Split(proxies, ",")
		trusted := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if net.ParseIP(part) == nil {
				if _, _, err := net.ParseCIDR(part); err != nil {
					// Fail loud and drop the entry: a typo
					// must not silently widen or narrow trust.
					log.Error().Str("class", "trusted_proxies_invalid").
						Msg("ignoring invalid TRUSTED_PROXIES entry")
					continue
				}
			}
			trusted = append(trusted, part)
		}
		config.EnableTrustedProxyCheck = true
		config.TrustedProxies = trusted
		config.ProxyHeader = fiber.HeaderXForwardedFor
	}
	app := fiber.New(config)

	// Register route handlers with no middleware
	initStatus(app)

	// Register request ID middleware
	app.Use(requestid.New())

	// Register compression middleware
	app.Use(compress.New())

	// Register CORS middleware
	app.Use(middleware.CORS())

	// Register route handlers with CORS

	// Register logging middleware
	app.Use(middleware.Logging())

	// Register route handlers with logging and CORS
	initAvatar(app)
	initSession(app)
	initOauth(app)
	initEmailAuth(app)
	initUser(app)
	initGym(app)
	initScheda(app)
	initEquipment(app)
	initGoal(app)
	initMuscle(app)
	initMethodology(app)
	initTraining(app)
	initShare(app)
	initActivity(app)
	initExerciseAnimations(app)
	initProgress(app)
	initReport(app)
	initHealth(app)
	initFlow(app)

	return app
}
