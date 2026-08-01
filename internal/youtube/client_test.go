package youtube

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// mockTokenServer creates a test server that returns a fixed access token.
func mockTokenServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "test-access-token",
			"token_type":   "Bearer",
		})
	}))
}

func TestFetchSubscribersReturnsSubscribersOnSuccess(t *testing.T) {
	tokenServer := mockTokenServer()
	defer tokenServer.Close()

	apiServer := mockYouTubeAPI(t, http.StatusOK, `{
		"items": [
			{
				"snippet": {
					"publishedAt": "2026-07-31T10:00:00Z",
					"subscriberSnippet": {
						"title": "Viewer One",
						"channelId": "viewer1"
					}
				}
			},
			{
				"snippet": {
					"publishedAt": "2026-07-31T10:05:00Z",
					"subscriberSnippet": {
						"title": "Viewer Two",
						"channelId": "viewer2"
					}
				}
			}
		]
	}`)
	defer apiServer.Close()

	client := NewClient(ClientConfig{
		ClientID:     "test-client-id",
		ClientSecret: "test-secret",
		RefreshToken: "test-refresh",
		ChannelID:    "UC123",
		TokenURL:     tokenServer.URL,
		APIBaseURL:   apiServer.URL,
	})

	subscribers, err := client.FetchSubscribers(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(subscribers) != 2 {
		t.Fatalf("expected 2 subscribers, got %d", len(subscribers))
	}
	if subscribers[0].YouTubeHandle != "viewer1" {
		t.Errorf("expected handle viewer1, got %q", subscribers[0].YouTubeHandle)
	}
	if subscribers[0].DisplayName != "Viewer One" {
		t.Errorf("expected display name Viewer One, got %q", subscribers[0].DisplayName)
	}
	if !subscribers[0].SubscribedAt.Equal(time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("expected 2026-07-31T10:00:00Z, got %s", subscribers[0].SubscribedAt)
	}
}

func TestFetchSubscribersReturnsEmptyOnEmptyResponse(t *testing.T) {
	tokenServer := mockTokenServer()
	defer tokenServer.Close()

	apiServer := mockYouTubeAPI(t, http.StatusOK, `{"items": []}`)
	defer apiServer.Close()

	client := NewClient(ClientConfig{
		ClientID:     "test-client-id",
		ClientSecret: "test-secret",
		RefreshToken: "test-refresh",
		ChannelID:    "UC123",
		TokenURL:     tokenServer.URL,
		APIBaseURL:   apiServer.URL,
	})

	subscribers, err := client.FetchSubscribers(context.Background())
	if err != nil {
		t.Fatalf("expected no error on empty response, got %v", err)
	}
	if len(subscribers) != 0 {
		t.Fatalf("expected 0 subscribers, got %d", len(subscribers))
	}
}

func TestFetchSubscribersReturnsQuotaExceededOn403(t *testing.T) {
	tokenServer := mockTokenServer()
	defer tokenServer.Close()

	apiServer := mockYouTubeAPI(t, http.StatusForbidden, `{
		"error": {
			"errors": [{"reason": "quotaExceeded", "message": "The request cannot be completed because you have exceeded your quota."}],
			"message": "The request cannot be completed because you have exceeded your quota."
		}
	}`)
	defer apiServer.Close()

	client := NewClient(ClientConfig{
		ClientID:     "test-client-id",
		ClientSecret: "test-secret",
		RefreshToken: "test-refresh",
		ChannelID:    "UC123",
		TokenURL:     tokenServer.URL,
		APIBaseURL:   apiServer.URL,
	})

	_, err := client.FetchSubscribers(context.Background())
	if err == nil {
		t.Fatal("expected error on 403, got nil")
	}
	if !IsQuotaExceeded(err) {
		t.Fatalf("expected IsQuotaExceeded to be true, got %v", err)
	}
}

func TestFetchSubscribersReturnsUnauthorizedOn401(t *testing.T) {
	tokenServer := mockTokenServer()
	defer tokenServer.Close()

	apiServer := mockYouTubeAPI(t, http.StatusUnauthorized, `{
		"error": {
			"errors": [{"reason": "authError", "message": "Invalid Credentials"}],
			"message": "Invalid Credentials"
		}
	}`)
	defer apiServer.Close()

	client := NewClient(ClientConfig{
		ClientID:     "test-client-id",
		ClientSecret: "test-secret",
		RefreshToken: "test-refresh",
		ChannelID:    "UC123",
		TokenURL:     tokenServer.URL,
		APIBaseURL:   apiServer.URL,
	})

	_, err := client.FetchSubscribers(context.Background())
	if err == nil {
		t.Fatal("expected error on 401, got nil")
	}
	if !IsUnauthorized(err) {
		t.Fatalf("expected IsUnauthorized to be true, got %v", err)
	}
}

// mockYouTubeAPI creates a test server that validates the Authorization header
// and returns the given status code and body.
func mockYouTubeAPI(t *testing.T, statusCode int, responseBody string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("channelId") == "" {
			t.Errorf("expected channelId query parameter, got URL: %s", r.URL.String())
		}
		if r.Header.Get("Authorization") != "Bearer test-access-token" {
			t.Errorf("expected Authorization header, got %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(responseBody))
	}))
}
