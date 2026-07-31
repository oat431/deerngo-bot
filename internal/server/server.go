package server

import (
	"time"

	"oat431/deerngo-bot/internal/config"
	"oat431/deerngo-bot/internal/handler"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// Dependencies contains the business handlers wired into the HTTP app.
type Dependencies struct {
	SubscriberHandler fiber.Handler
}

// New builds the HTTP application and registers the Phase 1 API surface.
// Optional dependencies keep the app independently testable while production
// startup supplies database-backed handlers.
func New(_ config.Config, dependencies ...Dependencies) *fiber.App {
	app := fiber.New()

	app.Get("/", handler.Root)
	app.Get("/healthz", handler.Health)

	standardAPI := app.Group("/api/v1", rateLimit(100))
	if len(dependencies) > 0 && dependencies[0].SubscriberHandler != nil {
		standardAPI.Post("/subscribers", dependencies[0].SubscriberHandler)
	} else {
		standardAPI.Post("/subscribers", handler.NotImplemented)
	}
	standardAPI.Get("/points/:handle", handler.NotImplemented)
	standardAPI.Get("/scoreboard", handler.NotImplemented)

	webhookAPI := app.Group("/api/v1/webhooks", rateLimit(200))
	webhookAPI.Post("/easydonate", handler.NotImplemented)

	return app
}

func rateLimit(max int) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        max,
		Expiration: time.Minute,
		LimitReached: func(c fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "RATE_LIMITED",
					"message": "Too many requests",
				},
			})
		},
	})
}
