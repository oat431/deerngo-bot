package handler

import "github.com/gofiber/fiber/v3"

// Health returns a lightweight liveness response that does not require a
// database connection. It is used by local development and container probes.
func Health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":  "ok",
		"service": "deerngo-bot",
	})
}

// Root provides a human-readable entry point while the business endpoints are
// being implemented in the sprint branches.
func Root(c fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"service": "deerngo-bot",
		"status":  "scaffold",
		"message": "Phase 1 API scaffold is running",
	})
}
