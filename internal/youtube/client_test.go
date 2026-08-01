package youtube

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

// mockYouTubeAPI creates a test server that routes /subscriptions and
// /channels endpoints and validates the Authorization header.
func mockYouTubeAPI(t *testing.T, subscriptionsStatus int, subscriptionsBody string, channelsHandler func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-access-token" {
			t.Errorf("expected Authorization header, got %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/subscriptions"):
			if r.URL.Query().Get("mySubscribers") != "true" {
				t.Errorf("expected mySubscribers=true, got URL: %s", r.URL.String())
			}
			w.WriteHeader(subscriptionsStatus)
			_, _ = w.Write([]byte(subscriptionsBody))
		case strings.HasPrefix(r.URL.Path, "/channels"):
			if channelsHandler != nil {
				channelsHandler(w, r)
			} else {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"items":[]}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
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
					"channelId": "UCsub1"
				}
			},
			{
				"snippet": {
					"publishedAt": "2026-07-31T10:05:00Z",
					"channelId": "UCsub2"
				}
			}
		]
	}`, func(w http.ResponseWriter, r *http.Request) {
		// channels enrichment response — one entry per subscriber channel.
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [
				{"id": "UCsub1", "snippet": {"title": "Viewer One", "customUrl": "@viewer1"}},
				{"id": "UCsub2", "snippet": {"title": "Viewer Two", "customUrl": "@viewer2"}}
			]
		}`))
	})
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
	if subscribers[1].YouTubeHandle != "viewer2" {
		t.Errorf("expected handle viewer2, got %q", subscribers[1].YouTubeHandle)
	}
}

func TestFetchSubscribersFallsBackToChannelIDWithoutHandle(t *testing.T) {
	tokenServer := mockTokenServer()
	defer tokenServer.Close()

	apiServer := mockYouTubeAPI(t, http.StatusOK, `{
		"items": [
			{
				"snippet": {
					"publishedAt": "2026-07-31T10:00:00Z",
					"channelId": "UCsub1"
				}
			}
		]
	}`, func(w http.ResponseWriter, r *http.Request) {
		// Channel has no customUrl — handle falls back to channel ID.
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [
				{"id": "UCsub1", "snippet": {"title": "Viewer One", "customUrl": ""}}
			]
		}`))
	})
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
	if len(subscribers) != 1 {
		t.Fatalf("expected 1 subscriber, got %d", len(subscribers))
	}
	if subscribers[0].YouTubeHandle != "UCsub1" {
		t.Errorf("expected fallback handle UCsub1, got %q", subscribers[0].YouTubeHandle)
	}
}

func TestFetchSubscribersReturnsEmptyOnEmptyResponse(t *testing.T) {
	tokenServer := mockTokenServer()
	defer tokenServer.Close()

	apiServer := mockYouTubeAPI(t, http.StatusOK, `{"items": []}`, nil)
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
	}`, nil)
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
	}`, nil)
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
