package server

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"oat431/deerngo-bot/internal/config"

	"github.com/gofiber/fiber/v3"
)

func TestHealthEndpoint(t *testing.T) {
	app := New(config.Config{})

	request, err := http.NewRequest(http.MethodGet, "/healthz", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("call health endpoint: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.StatusCode)
	}
}

func TestPlannedRoutesAreScaffolded(t *testing.T) {
	app := New(config.Config{})
	paths := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/subscribers"},
		{http.MethodGet, "/api/v1/points/viewer1"},
		{http.MethodGet, "/api/v1/scoreboard"},
		{http.MethodPost, "/api/v1/webhooks/easydonate"},
	}

	for _, test := range paths {
		request, err := http.NewRequest(test.method, test.path, strings.NewReader("{}"))
		if err != nil {
			t.Fatalf("create %s %s request: %v", test.method, test.path, err)
		}

		response, err := app.Test(request)
		if err != nil {
			t.Fatalf("call %s %s: %v", test.method, test.path, err)
		}
		body, readErr := io.ReadAll(response.Body)
		if err := response.Body.Close(); err != nil {
			t.Fatalf("close %s %s response: %v", test.method, test.path, err)
		}
		if readErr != nil {
			t.Fatalf("read %s %s response: %v", test.method, test.path, readErr)
		}

		if response.StatusCode != http.StatusNotImplemented {
			t.Errorf("%s %s: expected status 501, got %d", test.method, test.path, response.StatusCode)
		}
		if !strings.Contains(string(body), "NOT_IMPLEMENTED") {
			t.Errorf("%s %s: expected NOT_IMPLEMENTED response, got %s", test.method, test.path, body)
		}
	}
}

func TestStandardRateLimitReturns429After100Requests(t *testing.T) {
	app := New(config.Config{}, Dependencies{
		SubscriberHandler: func(c fiber.Ctx) error {
			return c.Status(http.StatusCreated).JSON(fiber.Map{"ok": true})
		},
	})

	// Requests 1-100: should all succeed (standard tier = 100/min).
	for requestNumber := 1; requestNumber <= 100; requestNumber++ {
		request, err := http.NewRequest(http.MethodPost, "/api/v1/subscribers", strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("create request %d: %v", requestNumber, err)
		}
		response, err := app.Test(request)
		if err != nil {
			t.Fatalf("call request %d: %v", requestNumber, err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatalf("close request %d response: %v", requestNumber, err)
		}
		if response.StatusCode != http.StatusCreated {
			t.Fatalf("request %d: expected 201, got %d", requestNumber, response.StatusCode)
		}
	}

	// Request 101: should be rate-limited.
	request, err := http.NewRequest(http.MethodPost, "/api/v1/subscribers", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("create rate-limited request: %v", err)
	}
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("call rate-limited request: %v", err)
	}
	body, readErr := io.ReadAll(response.Body)
	if err := response.Body.Close(); err != nil {
		t.Fatalf("close rate-limited response: %v", err)
	}
	if readErr != nil {
		t.Fatalf("read rate-limited response: %v", readErr)
	}

	if response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 100 requests, got %d", response.StatusCode)
	}
	if !strings.Contains(string(body), "RATE_LIMITED") {
		t.Fatalf("expected RATE_LIMITED response, got %s", body)
	}
}

func TestWebhookRateLimitAllows200RequestsThen429(t *testing.T) {
	app := New(config.Config{})

	// Requests 1-200: should all succeed (webhook tier = 200/min).
	for requestNumber := 1; requestNumber <= 200; requestNumber++ {
		request, err := http.NewRequest(http.MethodPost, "/api/v1/webhooks/easydonate", strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("create webhook request %d: %v", requestNumber, err)
		}
		response, err := app.Test(request)
		if err != nil {
			t.Fatalf("call webhook request %d: %v", requestNumber, err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatalf("close webhook request %d response: %v", requestNumber, err)
		}
		if response.StatusCode != http.StatusNotImplemented {
			t.Fatalf("webhook request %d: expected 501 (scaffolded handler), got %d", requestNumber, response.StatusCode)
		}
	}

	// Request 201: should be rate-limited.
	request, err := http.NewRequest(http.MethodPost, "/api/v1/webhooks/easydonate", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("create webhook rate-limited request: %v", err)
	}
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("call webhook rate-limited request: %v", err)
	}
	body, readErr := io.ReadAll(response.Body)
	if err := response.Body.Close(); err != nil {
		t.Fatalf("close webhook rate-limited response: %v", err)
	}
	if readErr != nil {
		t.Fatalf("read webhook rate-limited response: %v", readErr)
	}

	if response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 200 webhook requests, got %d", response.StatusCode)
	}
	if !strings.Contains(string(body), "RATE_LIMITED") {
		t.Fatalf("expected RATE_LIMITED response, got %s", body)
	}
}
