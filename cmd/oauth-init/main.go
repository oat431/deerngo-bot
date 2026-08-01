// Command oauth-init performs a one-time OAuth consent flow to obtain a
// YouTube API refresh token and stores it in the oauth_tokens table.
//
// Manual flow (for when the channel owner is on a different machine):
//
//  1. This tool prints a consent URL.
//  2. Send the URL to the channel owner (Deer_NGO).
//  3. They open it in their browser, log into the Google account that owns
//     the channel, and click "Allow".
//  4. Google redirects their browser to http://localhost:18090/callback?code=...
//     The page will NOT load (there is no server on their machine) — that's fine.
//  5. They copy the FULL URL from their browser's address bar and send it back.
//  6. You paste it into this tool when prompted.
//  7. The tool extracts the authorization code, exchanges it for a refresh
//     token, and stores it in the database.
//
// Usage:
//
//	go run ./cmd/oauth-init \
//	  -credentials deerngo-oauth-api.json \
//	  -channel-id UCxxxx \
//	  -database-url "postgres://..."
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"oat431/deerngo-bot/internal/database"
	"oat431/deerngo-bot/internal/repository"
)

const (
	scope       = "https://www.googleapis.com/auth/youtube.readonly"
	redirectURL = "http://localhost:18090/callback"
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

	authURL := buildAuthURL(creds.ClientID)

	fmt.Println("\n══════════════════════════════════════════════════════")
	fmt.Println("  YouTube OAuth — Manual Consent Flow")
	fmt.Println("══════════════════════════════════════════════════════")
	fmt.Println()
	fmt.Println("STEP 1: Send this URL to the channel owner (Deer_NGO):")
	fmt.Println()
	fmt.Println(authURL)
	fmt.Println()
	fmt.Println("STEP 2: They open it, log in as the channel owner, and click 'Allow'.")
	fmt.Println("        Google will redirect their browser to a URL like:")
	fmt.Printf("        %s?code=4/0Axx...\n", redirectURL)
	fmt.Println("        The page will NOT load — that's expected and fine.")
	fmt.Println()
	fmt.Println("STEP 3: Ask them to copy the FULL URL from their browser's")
	fmt.Println("        address bar and send it to you.")
	fmt.Println()
	fmt.Print("STEP 4: Paste the redirect URL here and press Enter:\n> ")

	reader := bufio.NewReader(os.Stdin)
	redirectedURL, err := reader.ReadString('\n')
	if err != nil {
		log.Fatalf("read redirect URL: %v", err)
	}
	redirectedURL = strings.TrimSpace(redirectedURL)

	authCode, err := extractAuthCode(redirectedURL)
	if err != nil {
		log.Fatalf("extract authorization code: %v", err)
	}

	refreshToken, err := exchangeCodeForToken(creds, authCode)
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

	fmt.Println()
	fmt.Println("✅ Refresh token stored successfully in oauth_tokens table.")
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

func buildAuthURL(clientID string) string {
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

func extractAuthCode(redirectedURL string) (string, error) {
	parsed, err := url.Parse(redirectedURL)
	if err != nil {
		return "", fmt.Errorf("parse redirect URL: %w", err)
	}

	code := parsed.Query().Get("code")
	if code == "" {
		if errMsg := parsed.Query().Get("error"); errMsg != "" {
			return "", fmt.Errorf("Google returned error: %s", errMsg)
		}
		return "", fmt.Errorf("no code parameter found in the redirect URL")
	}

	return code, nil
}

func exchangeCodeForToken(creds *oauthConfig, code string) (string, error) {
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
		return "", fmt.Errorf("no refresh_token in response — the channel owner may need to revoke access at https://myaccount.google.com/permissions and retry")
	}

	return tokenResponse.RefreshToken, nil
}
