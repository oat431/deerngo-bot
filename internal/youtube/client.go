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

const (
	subscriptionsMaxResults = 50
	// maxSubscriptionPages bounds pagination to protect API quota.
	maxSubscriptionPages = 10
)

// subscriberRef is a raw subscriber entry from the subscriptions.list response:
// a channel ID plus the timestamp the subscriber subscribed to the channel.
type subscriberRef struct {
	channelID    string
	subscribedAt time.Time
}

// FetchSubscribers retrieves the channel's subscribers via the YouTube Data API.
//
// The subscriptions.list endpoint is called with `mySubscribers=true` (NOT
// channelId=) because channelId returns the channels the owner follows, not
// the people subscribed to the channel. The response only contains subscriber
// channel IDs and signup timestamps, so a second channels.list call enriches
// each subscriber with their display name and @handle.
func (c *Client) FetchSubscribers(ctx context.Context) ([]Subscriber, error) {
	accessToken, err := c.exchangeRefreshToken(ctx)
	if err != nil {
		return nil, err
	}

	var refs []subscriberRef
	pageToken := ""
	for page := 0; page < maxSubscriptionPages; page++ {
		endpoint := fmt.Sprintf("%s/subscriptions?part=snippet&mySubscribers=true&maxResults=%d",
			c.cfg.APIBaseURL, subscriptionsMaxResults)
		if pageToken != "" {
			endpoint += "&pageToken=" + url.QueryEscape(pageToken)
		}

		var listResponse struct {
			Items []struct {
				Snippet struct {
					PublishedAt string `json:"publishedAt"`
					ChannelID   string `json:"channelId"`
				} `json:"snippet"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := c.getJSON(ctx, accessToken, endpoint, &listResponse); err != nil {
			return nil, err
		}

		for _, item := range listResponse.Items {
			if item.Snippet.ChannelID == "" {
				continue
			}
			parsed, err := time.Parse(time.RFC3339, item.Snippet.PublishedAt)
			if err != nil {
				continue
			}
			refs = append(refs, subscriberRef{
				channelID:    item.Snippet.ChannelID,
				subscribedAt: parsed,
			})
		}

		if listResponse.NextPageToken == "" {
			break
		}
		pageToken = listResponse.NextPageToken
	}

	if len(refs) == 0 {
		return nil, nil
	}

	// Enrich subscriber channel IDs with display name + @handle via channels.list
	// (batched 50 per call, 1 quota unit each).
	channelInfo, err := c.fetchChannelInfo(ctx, accessToken, refs)
	if err != nil {
		return nil, err
	}

	subscribers := make([]Subscriber, 0, len(refs))
	for _, ref := range refs {
		info, ok := channelInfo[ref.channelID]
		if !ok {
			continue
		}
		handle := info.Handle
		if handle == "" {
			// Fallback to the channel ID when a channel has no custom @handle.
			handle = ref.channelID
		}
		subscribers = append(subscribers, Subscriber{
			YouTubeHandle: handle,
			DisplayName:   info.DisplayName,
			SubscribedAt:  ref.subscribedAt,
		})
	}

	return subscribers, nil
}

type channelInfo struct {
	Handle      string
	DisplayName string
}

// fetchChannelInfo batches subscriber channel IDs into channels.list calls and
// returns a map of channelID → {handle, displayName}.
func (c *Client) fetchChannelInfo(ctx context.Context, accessToken string, refs []subscriberRef) (map[string]channelInfo, error) {
	info := make(map[string]channelInfo, len(refs))

	for start := 0; start < len(refs); start += subscriptionsMaxResults {
		end := start + subscriptionsMaxResults
		if end > len(refs) {
			end = len(refs)
		}

		ids := make([]string, 0, end-start)
		for _, ref := range refs[start:end] {
			ids = append(ids, ref.channelID)
		}

		endpoint := fmt.Sprintf("%s/channels?part=snippet&id=%s",
			c.cfg.APIBaseURL, url.QueryEscape(strings.Join(ids, ",")))

		var channelResponse struct {
			Items []struct {
				ID      string `json:"id"`
				Snippet struct {
					Title     string `json:"title"`
					CustomURL string `json:"customUrl"`
				} `json:"snippet"`
			} `json:"items"`
		}
		if err := c.getJSON(ctx, accessToken, endpoint, &channelResponse); err != nil {
			return nil, err
		}

		for _, item := range channelResponse.Items {
			info[item.ID] = channelInfo{
				Handle:      strings.TrimPrefix(item.Snippet.CustomURL, "@"),
				DisplayName: item.Snippet.Title,
			}
		}
	}

	return info, nil
}

// getJSON performs an authorized GET and decodes the JSON response.
// It classifies 403 quotaExceeded and 401 errors for the scheduler.
func (c *Client) getJSON(ctx context.Context, accessToken, endpoint string, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)

	response, err := c.cfg.HTTPClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	switch response.StatusCode {
	case http.StatusOK:
		return json.Unmarshal(body, out)
	case http.StatusForbidden:
		return parseAPIError(body, response.StatusCode)
	case http.StatusUnauthorized:
		return parseAPIError(body, response.StatusCode)
	default:
		return fmt.Errorf("youtube api returned status %d: %s", response.StatusCode, string(body))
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

// ParseAPIErrorForTest is exported for testing — it wraps parseAPIError.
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
