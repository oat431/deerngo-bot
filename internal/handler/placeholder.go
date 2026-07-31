package handler

import "github.com/gofiber/fiber/v3"

// NotImplemented keeps the API surface visible during project setup without
// pretending that a business endpoint is already functional.
func NotImplemented(c fiber.Ctx) error {
	return c.Status(fiber.StatusNotImplemented).JSON(fiber.Map{
		"error": fiber.Map{
			"code":    "NOT_IMPLEMENTED",
			"message": "This Phase 1 endpoint is scaffolded and will be implemented in a sprint branch.",
		},
	})
}
