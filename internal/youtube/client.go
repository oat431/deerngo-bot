package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Subscriber represents a single subscriber returned by the YouTube Data API.
type Subscriber struct {
	YouTubeHandle string
	DisplayName   string
	SubscribedAt  time.Time
}

// ClientConfig holds the credentials and target channel for the YouTube API client.
type ClientConfig struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
	ChannelID    string
	TokenURL     string
	APIBaseURL   string
	HTTPClient   *http.Client
}

// Client is the YouTube Data API v3 client for subscriber polling.
type Client struct {
	cfg ClientConfig
}

// NewClient creates a YouTube API client with sensible production defaults.
func NewClient(cfg ClientConfig) *Client {
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://oauth2.googleapis.com/token"
	}
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = "https://www.googleapis.com/youtube/v3"
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{cfg: cfg}
}

// FetchSubscribers retrieves the channel's subscribers via the YouTube Data API.
func (c *Client) FetchSubscribers(ctx context.Context) ([]Subscriber, error) {
	accessToken, err := c.exchangeRefreshToken(ctx)
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf(
		"%s/subscriptions?part=snippet&channelId=%s&maxResults=50&order=date",
		c.cfg.APIBaseURL,
		url.QueryEscape(c.cfg.ChannelID),
	)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)

	response, err := c.cfg.HTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}

	switch response.StatusCode {
	case http.StatusOK:
		return parseSubscriptionsResponse(body)
	case http.StatusForbidden:
		return nil, parseAPIError(body, response.StatusCode)
	case http.StatusUnauthorized:
		return nil, parseAPIError(body, response.StatusCode)
	default:
		return nil, fmt.Errorf("youtube api returned status %d: %s", response.StatusCode, string(body))
	}
}

// exchangeRefreshToken trades the stored refresh token for an access token.
func (c *Client) exchangeRefreshToken(ctx context.Context) (string, error) {
	form := url.Values{
		"client_id":     {c.cfg.ClientID},
		"client_secret": {c.cfg.ClientSecret},
		"refresh_token": {c.cfg.RefreshToken},
		"grant_type":    {"refresh_token"},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := c.cfg.HTTPClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token exchange failed with status %d: %s", response.StatusCode, string(body))
	}

	var tokenResponse struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tokenResponse); err != nil {
		return "", err
	}

	if tokenResponse.AccessToken == "" {
		return "", errors.New("token exchange returned empty access token")
	}

	return tokenResponse.AccessToken, nil
}

// subscriptionsResponse models the relevant fields from the YouTube Data API
// GET /subscriptions response.
type subscriptionsResponse struct {
	Items []struct {
		Snippet struct {
			Title       string `json:"title"`
			PublishedAt string `json:"publishedAt"`
			ResourceID  struct {
				ChannelID string `json:"channelId"`
			} `json:"resourceId"`
			SubscriberSnippet struct {
				Title     string `json:"title"`
				ChannelID string `json:"channelId"`
			} `json:"subscriberSnippet"`
		} `json:"snippet"`
	} `json:"items"`
}

func parseSubscriptionsResponse(body []byte) ([]Subscriber, error) {
	var raw subscriptionsResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	var subscribers []Subscriber
	for _, item := range raw.Items {
		// The subscriber's channel handle/title is under subscriberSnippet.
		handle := item.Snippet.SubscriberSnippet.ChannelID
		displayName := item.Snippet.SubscriberSnippet.Title

		// Fallback: some API responses put the subscriber info differently.
		if handle == "" {
			handle = item.Snippet.ResourceID.ChannelID
		}
		if displayName == "" {
			displayName = item.Snippet.Title
		}

		parsed, err := time.Parse(time.RFC3339, item.Snippet.PublishedAt)
		if err != nil {
			continue
		}

		subscribers = append(subscribers, Subscriber{
			YouTubeHandle: handle,
			DisplayName:   displayName,
			SubscribedAt:  parsed,
		})
	}

	return subscribers, nil
}

// apiError represents a YouTube Data API error response.
type apiError struct {
	Code    int
	Message string
	Reason  string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("youtube api error: status=%d reason=%s message=%s", e.Code, e.Reason, e.Message)
}

// IsQuotaExceeded returns true if the API returned a 403 quotaExceeded error.
func IsQuotaExceeded(err error) bool {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.Code == http.StatusForbidden && ae.Reason == "quotaExceeded"
	}
	return false
}

// IsUnauthorized returns true if the API returned a 401 Unauthorized error.
func IsUnauthorized(err error) bool {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.Code == http.StatusUnauthorized
	}
	return false
}

// NewAPIError creates an apiError — exported for use in tests that need to
// simulate YouTube API errors without a live HTTP server.
func NewAPIError(statusCode int, reason, message string) error {
	return &apiError{Code: statusCode, Reason: reason, Message: message}
}

// ParseAPIError is exported for testing — it wraps parseAPIError.
func ParseAPIErrorForTest(body []byte, statusCode int) error {
	return parseAPIError(body, statusCode)
}

// parseAPIError extracts structured error information from a YouTube API error response.
func parseAPIError(body []byte, statusCode int) error {
	var raw struct {
		Error struct {
			Errors []struct {
				Reason  string `json:"reason"`
				Message string `json:"message"`
			} `json:"errors"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return &apiError{Code: statusCode, Message: string(body)}
	}

	ae := &apiError{Code: statusCode, Message: raw.Error.Message}
	if len(raw.Error.Errors) > 0 {
		ae.Reason = raw.Error.Errors[0].Reason
	}
	return ae
}
