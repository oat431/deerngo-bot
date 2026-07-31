package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"oat431/deerngo-bot/internal/repository"
	"oat431/deerngo-bot/internal/service"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type subscriberCreatorStub struct {
	result    repository.Subscriber
	created   bool
	err       error
	lastInput service.RegisterSubscriberInput
	callCount int
}

func (s *subscriberCreatorStub) Register(_ context.Context, input service.RegisterSubscriberInput) (repository.Subscriber, bool, error) {
	s.lastInput = input
	s.callCount++
	return s.result, s.created, s.err
}

func TestSubscriberHandlerCreatesNewSubscriber(t *testing.T) {
	subscribedAt := time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)
	stub := &subscriberCreatorStub{
		result: repository.Subscriber{
			ID:            uuid.New(),
			YouTubeHandle: "viewer1",
			DisplayName:   "Viewer One",
			SubscribedAt:  subscribedAt,
			Source:        "streamer_bot",
			CreatedAt:     subscribedAt.Add(time.Second),
			UpdatedAt:     subscribedAt.Add(time.Second),
		},
		created: true,
	}
	app := fiber.New()
	app.Post("/api/v1/subscribers", NewSubscriberHandler(stub).Create)

	response := postSubscriber(t, app, `{"youtube_handle":"@viewer1","display_name":"Viewer One","subscribed_at":"2026-07-31T10:00:00Z","source":"streamer_bot"}`)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", response.StatusCode)
	}

	body := decodeJSON(t, response)
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	if data["youtube_handle"] != "@viewer1" {
		t.Fatalf("expected response handle @viewer1, got %#v", data["youtube_handle"])
	}
	if stub.lastInput.YouTubeHandle != "@viewer1" {
		t.Fatalf("expected handler to pass raw handle to service, got %q", stub.lastInput.YouTubeHandle)
	}
}

func TestSubscriberHandlerReturnsOKForUpsert(t *testing.T) {
	stub := &subscriberCreatorStub{
		result: repository.Subscriber{
			ID:            uuid.New(),
			YouTubeHandle: "viewer1",
			DisplayName:   "Updated Viewer",
			SubscribedAt:  time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC),
			Source:        "streamer_bot",
			CreatedAt:     time.Date(2026, 7, 30, 10, 0, 1, 0, time.UTC),
			UpdatedAt:     time.Date(2026, 7, 31, 10, 0, 1, 0, time.UTC),
		},
		created: false,
	}
	app := fiber.New()
	app.Post("/api/v1/subscribers", NewSubscriberHandler(stub).Create)

	response := postSubscriber(t, app, `{"youtube_handle":"@viewer1","display_name":"Updated Viewer","subscribed_at":"2026-07-31T10:00:00Z","source":"streamer_bot"}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.StatusCode)
	}

	body := decodeJSON(t, response)
	meta, ok := body["meta"].(map[string]any)
	if !ok || meta["upserted"] != true {
		t.Fatalf("expected meta.upserted=true, got %#v", body["meta"])
	}
}

func TestSubscriberHandlerReportsAllMissingFields(t *testing.T) {
	stub := &subscriberCreatorStub{}
	app := fiber.New()
	app.Post("/api/v1/subscribers", NewSubscriberHandler(stub).Create)

	response := postSubscriber(t, app, `{}`)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.StatusCode)
	}

	body := decodeJSON(t, response)
	errorBody, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got %#v", body["error"])
	}
	if errorBody["code"] != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR, got %#v", errorBody["code"])
	}
	details, ok := errorBody["details"].([]any)
	if !ok || len(details) != 4 {
		t.Fatalf("expected four field errors, got %#v", errorBody["details"])
	}
	if stub.callCount != 0 {
		t.Fatal("service must not be called for invalid input")
	}
}

func TestSubscriberHandlerRejectsInvalidTimestamp(t *testing.T) {
	stub := &subscriberCreatorStub{}
	app := fiber.New()
	app.Post("/api/v1/subscribers", NewSubscriberHandler(stub).Create)

	response := postSubscriber(t, app, `{"youtube_handle":"@viewer1","display_name":"Viewer One","subscribed_at":"not-a-date","source":"streamer_bot"}`)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.StatusCode)
	}

	body := decodeJSON(t, response)
	errorBody := body["error"].(map[string]any)
	if !strings.Contains(errorBody["message"].(string), "subscribed_at") {
		t.Fatalf("expected timestamp validation message, got %#v", errorBody["message"])
	}
}

func TestSubscriberHandlerRejectsInvalidSource(t *testing.T) {
	stub := &subscriberCreatorStub{}
	app := fiber.New()
	app.Post("/api/v1/subscribers", NewSubscriberHandler(stub).Create)

	response := postSubscriber(t, app, `{"youtube_handle":"@viewer1","display_name":"Viewer One","subscribed_at":"2026-07-31T10:00:00Z","source":"youtube_api"}`)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.StatusCode)
	}

	body := decodeJSON(t, response)
	errorBody := body["error"].(map[string]any)
	if !strings.Contains(errorBody["message"].(string), "source") {
		t.Fatalf("expected source validation message, got %#v", errorBody["message"])
	}
}

func TestSubscriberHandlerReturnsInternalErrorWithoutDetails(t *testing.T) {
	stub := &subscriberCreatorStub{err: errors.New("database password should not be exposed")}
	app := fiber.New()
	app.Post("/api/v1/subscribers", NewSubscriberHandler(stub).Create)

	response := postSubscriber(t, app, `{"youtube_handle":"@viewer1","display_name":"Viewer One","subscribed_at":"2026-07-31T10:00:00Z","source":"streamer_bot"}`)
	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", response.StatusCode)
	}

	body := decodeJSON(t, response)
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encode response: %v", err)
	}
	if strings.Contains(string(encoded), "database password") {
		t.Fatalf("internal error leaked into response: %s", encoded)
	}
}

func postSubscriber(t *testing.T, app *fiber.App, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, "/api/v1/subscribers", strings.NewReader(body))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("call subscriber endpoint: %v", err)
	}
	return response
}

func decodeJSON(t *testing.T, response *http.Response) map[string]any {
	t.Helper()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode JSON %q: %v", body, err)
	}
	return decoded
}
