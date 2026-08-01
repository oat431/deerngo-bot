package handler

import (
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"oat431/deerngo-bot/internal/repository"
	"oat431/deerngo-bot/internal/service"

	"github.com/gofiber/fiber/v3"
)

// SubscriberHandler exposes the subscriber registration HTTP contract.
type SubscriberHandler struct {
	registrar service.SubscriberRegistrar
	logger    *slog.Logger
}

func NewSubscriberHandler(registrar service.SubscriberRegistrar, loggers ...*slog.Logger) *SubscriberHandler {
	logger := slog.Default()
	if len(loggers) > 0 && loggers[0] != nil {
		logger = loggers[0]
	}
	return &SubscriberHandler{registrar: registrar, logger: logger}
}

type registerSubscriberRequest struct {
	YouTubeHandle string `json:"youtube_handle"`
	DisplayName   string `json:"display_name"`
	SubscribedAt  string `json:"subscribed_at"`
	Source        string `json:"source"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type subscriberResponse struct {
	ID            string    `json:"id"`
	YouTubeHandle string    `json:"youtube_handle"`
	DisplayName   string    `json:"display_name"`
	SubscribedAt  time.Time `json:"subscribed_at"`
	Source        string    `json:"source"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Create validates and registers a subscriber event. Persistence and business
// rules remain in the service/repository layers.
func (h *SubscriberHandler) Create(c fiber.Ctx) error {
	var request registerSubscriberRequest
	if err := c.Bind().JSON(&request); err != nil {
		return validationError(c, "Invalid request body", []fieldError{{
			Field:   "body",
			Message: "Request body must be valid JSON",
		}})
	}

	if details := validateRegisterRequest(request); len(details) > 0 {
		return validationError(c, validationMessage(details[0]), details)
	}

	subscribedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(request.SubscribedAt))
	if err != nil {
		return validationError(c, "subscribed_at must be ISO 8601", []fieldError{{
			Field:   "subscribed_at",
			Message: "Must be an ISO 8601 timestamp",
		}})
	}

	subscriber, created, err := h.registrar.Register(c.Context(), service.RegisterSubscriberInput{
		YouTubeHandle: request.YouTubeHandle,
		DisplayName:   request.DisplayName,
		SubscribedAt:  subscribedAt,
		Source:        request.Source,
	})
	if err != nil {
		return h.handleSubscriberServiceError(c, err)
	}

	status := fiber.StatusOK
	response := fiber.Map{
		"data": toSubscriberResponse(subscriber),
	}
	if created {
		status = fiber.StatusCreated
	} else {
		response["meta"] = fiber.Map{
			"upserted": true,
			"message":  "Existing record preserved (earliest timestamp kept)",
		}
	}

	return c.Status(status).JSON(response)
}

func validateRegisterRequest(request registerSubscriberRequest) []fieldError {
	var details []fieldError

	handle := service.NormalizeYouTubeHandle(request.YouTubeHandle)
	if handle == "" {
		details = append(details, fieldError{
			Field:   "youtube_handle",
			Message: "This field is required",
		})
	} else if utf8.RuneCountInString(handle) > 100 {
		details = append(details, fieldError{
			Field:   "youtube_handle",
			Message: "This field must be 100 characters or less",
		})
	}

	displayName := strings.TrimSpace(request.DisplayName)
	if displayName == "" {
		details = append(details, fieldError{
			Field:   "display_name",
			Message: "This field is required",
		})
	} else if utf8.RuneCountInString(displayName) > 255 {
		details = append(details, fieldError{
			Field:   "display_name",
			Message: "This field must be 255 characters or less",
		})
	}

	if strings.TrimSpace(request.SubscribedAt) == "" {
		details = append(details, fieldError{
			Field:   "subscribed_at",
			Message: "This field is required",
		})
	}
	if request.Source == "" {
		details = append(details, fieldError{
			Field:   "source",
			Message: "This field is required",
		})
	} else if request.Source != "streamer_bot" {
		details = append(details, fieldError{
			Field:   "source",
			Message: "source must be streamer_bot",
		})
	}

	return details
}

func (h *SubscriberHandler) handleSubscriberServiceError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, service.ErrInvalidHandle):
		return validationError(c, "youtube_handle is invalid", []fieldError{{Field: "youtube_handle", Message: "This field is invalid"}})
	case errors.Is(err, service.ErrInvalidDisplayName):
		return validationError(c, "display_name is invalid", []fieldError{{Field: "display_name", Message: "This field is invalid"}})
	case errors.Is(err, service.ErrInvalidSubscribed):
		return validationError(c, "subscribed_at must be ISO 8601", []fieldError{{Field: "subscribed_at", Message: "Must be an ISO 8601 timestamp"}})
	case errors.Is(err, service.ErrInvalidSource):
		return validationError(c, "source must be streamer_bot", []fieldError{{Field: "source", Message: "Must be streamer_bot"}})
	default:
		h.logger.Error("subscriber registration failed", "operation", "register_subscriber", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INTERNAL_ERROR",
				"message": "An internal error occurred",
			},
		})
	}
}

func validationMessage(detail fieldError) string {
	switch detail.Message {
	case "This field is required":
		return detail.Field + " is required"
	case "This field must be 100 characters or less":
		return detail.Field + " must be 100 characters or less"
	case "This field must be 255 characters or less":
		return detail.Field + " must be 255 characters or less"
	default:
		return detail.Message
	}
}

func validationError(c fiber.Ctx, message string, details []fieldError) error {
	return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
		"error": fiber.Map{
			"code":    "VALIDATION_ERROR",
			"message": message,
			"details": details,
		},
	})
}

func toSubscriberResponse(subscriber repository.Subscriber) subscriberResponse {
	return subscriberResponse{
		ID:            subscriber.ID.String(),
		YouTubeHandle: "@" + subscriber.YouTubeHandle,
		DisplayName:   subscriber.DisplayName,
		SubscribedAt:  subscriber.SubscribedAt,
		Source:        subscriber.Source,
		CreatedAt:     subscriber.CreatedAt,
		UpdatedAt:     subscriber.UpdatedAt,
	}
}
