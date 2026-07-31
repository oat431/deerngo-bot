package server

import (
	"oat431/deerngo-bot/internal/config"
	"oat431/deerngo-bot/internal/handler"

	"github.com/gofiber/fiber/v3"
)

// New builds the HTTP application and registers the Phase 1 API surface.
// Business behavior is intentionally left for the sprint implementation work.
func New(_ config.Config) *fiber.App {
	app := fiber.New()

	app.Get("/", handler.Root)
	app.Get("/healthz", handler.Health)

	api := app.Group("/api/v1")
	api.Post("/subscribers", handler.NotImplemented)
	api.Get("/points/:handle", handler.NotImplemented)
	api.Get("/scoreboard", handler.NotImplemented)
	api.Post("/webhooks/easydonate", handler.NotImplemented)

	return app
}
