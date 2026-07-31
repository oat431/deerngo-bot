package server

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"oat431/deerngo-bot/internal/config"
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
		response.Body.Close()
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
