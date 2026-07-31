package server

import (
	"oat431/deerngo-bot/internal/config"
	"oat431/deerngo-bot/internal/handler"

	"github.com/gofiber/fiber/v3"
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

	api := app.Group("/api/v1")
	if len(dependencies) > 0 && dependencies[0].SubscriberHandler != nil {
		api.Post("/subscribers", dependencies[0].SubscriberHandler)
	} else {
		api.Post("/subscribers", handler.NotImplemented)
	}
	api.Get("/points/:handle", handler.NotImplemented)
	api.Get("/scoreboard", handler.NotImplemented)
	api.Post("/webhooks/easydonate", handler.NotImplemented)

	return app
}
