package server_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"oat431/deerngo-bot/internal/config"
	"oat431/deerngo-bot/internal/database"
	"oat431/deerngo-bot/internal/handler"
	"oat431/deerngo-bot/internal/repository"
	"oat431/deerngo-bot/internal/server"
	"oat431/deerngo-bot/internal/service"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// uniqueHandle generates a per-test YouTube handle so that concurrent test
// packages (e.g., `go test -p=N`) cannot interfere via shared rows.
func uniqueHandle(t *testing.T) string {
	t.Helper()
	return "server_" + uuid.New().String()[:8]
}

func TestSubscriberRegistrationRouteAgainstPostgres(t *testing.T) {
	dsn := os.Getenv("DEERNGO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("DEERNGO_TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer db.Close()

	handle := uniqueHandle(t)
	subscriberRepository := repository.NewSubscriberRepository(db)
	subscriberService := service.NewSubscriberService(subscriberRepository)
	subscriberHandler := handler.NewSubscriberHandler(subscriberService)
	app := server.New(config.Config{}, server.Dependencies{
		SubscriberHandler: subscriberHandler.Create,
	})

	firstTime := time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)
	createJSON := `{"youtube_handle":"@` + handle + `","display_name":"Viewer One","subscribed_at":"2026-07-31T10:15:00Z","source":"streamer_bot"}`
	createdResponse := postSubscriber(t, app, createJSON)
	if createdResponse.StatusCode != http.StatusCreated {
		t.Fatalf("expected first request to return 201, got %d", createdResponse.StatusCode)
	}
	closeResponseBody(t, createdResponse)

	upsertJSON := `{"youtube_handle":"@` + handle + `","display_name":"Updated Viewer","subscribed_at":"2026-07-31T10:00:00Z","source":"streamer_bot"}`
	upsertResponse := postSubscriber(t, app, upsertJSON)
	if upsertResponse.StatusCode != http.StatusOK {
		t.Fatalf("expected duplicate request to return 200, got %d", upsertResponse.StatusCode)
	}
	body := decodeJSON(t, upsertResponse)
	meta, ok := body["meta"].(map[string]any)
	if !ok || meta["upserted"] != true {
		t.Fatalf("expected upsert metadata, got %#v", body["meta"])
	}

	var stored struct {
		DisplayName  string    `db:"display_name"`
		SubscribedAt time.Time `db:"subscribed_at"`
	}
	if err := db.GetContext(ctx, &stored, `SELECT display_name, subscribed_at FROM subscribers WHERE youtube_handle = $1`, handle); err != nil {
		t.Fatalf("query stored subscriber: %v", err)
	}
	if stored.DisplayName != "Updated Viewer" {
		t.Fatalf("expected updated display name, got %q", stored.DisplayName)
	}
	if !stored.SubscribedAt.Equal(firstTime) {
		t.Fatalf("expected earliest timestamp %s, got %s", firstTime, stored.SubscribedAt)
	}
}

func TestHybridCaptureDualSourcePreservesEarliestTimestamp(t *testing.T) {
	dsn := os.Getenv("DEERNGO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("DEERNGO_TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer db.Close()

	handle := uniqueHandle(t)
	subscriberRepository := repository.NewSubscriberRepository(db)
	subscriberService := service.NewSubscriberService(subscriberRepository)
	subscriberHandler := handler.NewSubscriberHandler(subscriberService)
	app := server.New(config.Config{}, server.Dependencies{
		SubscriberHandler: subscriberHandler.Create,
	})

	// Source 1: streamer.bot captures the subscriber live at 10:00.
	liveTime := time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)
	liveJSON := `{"youtube_handle":"@` + handle + `","display_name":"Viewer One","subscribed_at":"2026-07-31T10:00:00Z","source":"streamer_bot"}`
	liveResponse := postSubscriber(t, app, liveJSON)
	if liveResponse.StatusCode != http.StatusCreated {
		t.Fatalf("expected streamer_bot capture to return 201, got %d", liveResponse.StatusCode)
	}
	closeResponseBody(t, liveResponse)

	// Source 2: YouTube API polling finds the same subscriber at 10:15
	// (the poller calls the service directly with source=youtube_api).
	pollTime := time.Date(2026, 7, 31, 10, 15, 0, 0, time.UTC)
	_, _, err = subscriberService.Register(ctx, service.RegisterSubscriberInput{
		YouTubeHandle: "@" + handle,
		DisplayName:   "Viewer One (API)",
		SubscribedAt:  pollTime,
		Source:        "youtube_api",
	})
	if err != nil {
		t.Fatalf("youtube_api capture: %v", err)
	}

	var stored struct {
		DisplayName  string    `db:"display_name"`
		SubscribedAt time.Time `db:"subscribed_at"`
		Source       string    `db:"source"`
	}
	if err := db.GetContext(ctx, &stored, `SELECT display_name, subscribed_at, source FROM subscribers WHERE youtube_handle = $1`, handle); err != nil {
		t.Fatalf("query stored subscriber: %v", err)
	}
	if !stored.SubscribedAt.Equal(liveTime) {
		t.Fatalf("AC-001d: expected earliest timestamp %s preserved, got %s", liveTime, stored.SubscribedAt)
	}
	if stored.DisplayName != "Viewer One (API)" {
		t.Fatalf("expected display name updated by second capture, got %q", stored.DisplayName)
	}
	if stored.Source != "youtube_api" {
		t.Fatalf("expected source to reflect second capture youtube_api, got %q", stored.Source)
	}

	var count int
	if err := db.GetContext(ctx, &count, `SELECT COUNT(*) FROM subscribers WHERE youtube_handle = $1`, handle); err != nil {
		t.Fatalf("count subscriber rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("AC-001c: expected exactly one row (no duplicate), got %d", count)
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

func closeResponseBody(t *testing.T, response *http.Response) {
	t.Helper()
	if err := response.Body.Close(); err != nil {
		t.Fatalf("close response body: %v", err)
	}
}
