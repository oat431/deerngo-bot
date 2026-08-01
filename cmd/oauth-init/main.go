// Command oauth-init performs a one-time OAuth consent flow to obtain a
// YouTube API refresh token and stores it in the oauth_tokens table.
//
// Usage:
//
//	go run ./cmd/oauth-init \
//	  -credentials deerngo-oauth-api.json \
//	  -channel-id UCxxxx \
//	  -database-url "postgres://..."
//
// The tool starts a local HTTP listener on 127.0.0.1:18090/callback,
// prints a consent URL for the operator to open in a browser, waits for
// the redirect, exchanges the authorization code for a refresh token, and
// stores it in oauth_tokens (provider=youtube, youtube_channel_id=<channel>).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"oat431/deerngo-bot/internal/database"
	"oat431/deerngo-bot/internal/repository"
)

const (
	scope        = "https://www.googleapis.com/auth/youtube.readonly"
	redirectPort = "18090"
	redirectPath = "/callback"
)

type oauthConfig struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RedirectURIs []string `json:"redirect_uris"`
	AuthURI      string   `json:"auth_uri"`
	TokenURI     string   `json:"token_uri"`
}

type credentialsFile struct {
	Installed oauthConfig `json:"installed"`
}

func main() {
	credentialsPath := flag.String("credentials", "deerngo-oauth-api.json", "Path to Google OAuth credentials JSON")
	channelID := flag.String("channel-id", "", "YouTube channel ID (UC...)")
	databaseURL := flag.String("database-url", "", "PostgreSQL connection string")
	flag.Parse()

	if *channelID == "" {
		*channelID = os.Getenv("YOUTUBE_CHANNEL_ID")
	}
	if *databaseURL == "" {
		*databaseURL = os.Getenv("DATABASE_URL")
	}

	if *channelID == "" {
		log.Fatal("--channel-id or YOUTUBE_CHANNEL_ID is required")
	}
	if *databaseURL == "" {
		log.Fatal("--database-url or DATABASE_URL is required")
	}

	creds, err := loadCredentials(*credentialsPath)
	if err != nil {
		log.Fatalf("load credentials: %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:"+redirectPort)
	if err != nil {
		log.Fatalf("start local callback listener: %v", err)
	}
	defer listener.Close()

	redirectURL := "http://127.0.0.1:" + redirectPort + redirectPath

	authURL := buildAuthURL(creds.ClientID, redirectURL)

	fmt.Println("\n══════════════════════════════════════════════════════")
	fmt.Println("  YouTube OAuth Consent Flow")
	fmt.Println("══════════════════════════════════════════════════════")
	fmt.Println()
	fmt.Println("Open this URL in your browser and authorize the app:")
	fmt.Println()
	fmt.Println(authURL)
	fmt.Println()
	fmt.Println("Waiting for authorization callback...")
	fmt.Println("(Ensure your Google project allows redirect URI:")
	fmt.Printf("  %s)\n\n", redirectURL)

	codeChan := make(chan string, 1)
	errChan := make(chan error, 1)

	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != redirectPath {
				http.NotFound(w, r)
				return
			}
			code := r.URL.Query().Get("code")
			if code == "" {
				errStr := r.URL.Query().Get("error")
				if errStr == "" {
					errStr = "no code returned"
				}
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte("Authorization failed: " + errStr))
				errChan <- fmt.Errorf("oauth callback error: %s", errStr)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body><h1>✅ Authorization successful!</h1><p>You can close this window.</p></body></html>"))
			codeChan <- code
		}),
	}

	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	var authCode string
	select {
	case authCode = <-codeChan:
	case err := <-errChan:
		log.Fatalf("oauth callback: %v", err)
	case <-time.After(5 * time.Minute):
		log.Fatal("oauth consent timed out after 5 minutes")
	}

	_ = server.Shutdown(context.Background())

	refreshToken, err := exchangeCodeForToken(creds, authCode, redirectURL)
	if err != nil {
		log.Fatalf("exchange code for token: %v", err)
	}

	ctx := context.Background()
	db, err := database.Open(ctx, *databaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	tokenRepo := repository.NewTokenRepository(db)
	if err := tokenRepo.UpsertToken(ctx, "youtube", *channelID, refreshToken); err != nil {
		log.Fatalf("store refresh token: %v", err)
	}

	fmt.Println("\n✅ Refresh token stored successfully in oauth_tokens table.")
	fmt.Printf("   Provider: youtube, Channel: %s\n", *channelID)
	fmt.Println("   The polling scheduler will use this token automatically.")
}

func loadCredentials(path string) (*oauthConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var creds credentialsFile
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, err
	}
	return &creds.Installed, nil
}

func buildAuthURL(clientID, redirectURL string) string {
	params := url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {redirectURL},
		"response_type": {"code"},
		"scope":         {scope},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
	}
	return "https://accounts.google.com/o/oauth2/auth?" + params.Encode()
}

func exchangeCodeForToken(creds *oauthConfig, code, redirectURL string) (string, error) {
	form := url.Values{
		"client_id":     {creds.ClientID},
		"client_secret": {creds.ClientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {redirectURL},
	}

	resp, err := http.Post(creds.TokenURI, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token exchange failed (%d): %s", resp.StatusCode, string(body))
	}

	var tokenResponse struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &tokenResponse); err != nil {
		return "", err
	}

	if tokenResponse.RefreshToken == "" {
		return "", fmt.Errorf("no refresh_token in response — you may need to revoke access and retry with prompt=consent")
	}

	return tokenResponse.RefreshToken, nil
}
