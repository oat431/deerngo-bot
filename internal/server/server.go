package server

import (
	"strings"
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
//
// Rate-limit tiers (API Spec §5 / Security Standard §7):
//   - /healthz and /           → exempt (liveness/readiness probes)
//   - /api/v1/* (standard)     → 100 requests/minute per IP
//   - /api/v1/webhooks/*       → 200 requests/minute per IP
//
// The standard limiter uses Next() to skip webhook paths so they are never
// capped at 100. The webhook group then applies its own 200/min limiter.
func New(_ config.Config, dependencies ...Dependencies) *fiber.App {
	app := fiber.New()

	// Health and root are intentionally exempt from rate limiting so that
	// container probes and load balancers can check liveness without burning
	// the API quota. (Security Standard §7.1 — health/readiness exemption.)
	app.Get("/", handler.Root)
	app.Get("/healthz", handler.Health)

	// Standard API routes: 100 req/min per IP (API Spec §5 default tier).
	// The Next function skips /api/v1/webhooks/* so those routes are not
	// capped at 100 — they get their own 200/min limiter below.
	standardAPI := app.Group("/api/v1", rateLimit(100, isWebhookPath))
	if len(dependencies) > 0 && dependencies[0].SubscriberHandler != nil {
		standardAPI.Post("/subscribers", dependencies[0].SubscriberHandler)
	} else {
		standardAPI.Post("/subscribers", handler.NotImplemented)
	}
	standardAPI.Get("/points/:handle", handler.NotImplemented)
	standardAPI.Get("/scoreboard", handler.NotImplemented)

	// Webhook routes: 200 req/min per IP (API Spec §5 webhook tier).
	// Registered as a sibling group so it gets its own limiter.
	webhookAPI := app.Group("/api/v1/webhooks", rateLimit(200))
	webhookAPI.Post("/easydonate", handler.NotImplemented)

	return app
}

// isWebhookPath returns true for webhook routes so the standard limiter
// skips them via Fiber's Config.Next mechanism.
func isWebhookPath(c fiber.Ctx) bool {
	return strings.HasPrefix(c.Path(), "/api/v1/webhooks")
}

// rateLimit creates a Fiber limiter middleware. An optional skip function
// can be provided to conditionally bypass the limiter for specific paths.
func rateLimit(max int, skip ...func(c fiber.Ctx) bool) fiber.Handler {
	cfg := limiter.Config{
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
	}
	if len(skip) > 0 {
		cfg.Next = skip[0]
	}
	return limiter.New(cfg)
}
