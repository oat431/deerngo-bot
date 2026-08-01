package config

import (
	"testing"
	"time"
)

func TestLoadUsesDefaults(t *testing.T) {
	for _, key := range []string{
		"PORT",
		"DATABASE_URL",
		"EASYDONATE_WEBHOOK_SECRET",
		"YOUTUBE_CHANNEL_ID",
		"SCOREBOARD_ORIGIN",
		"YOUTUBE_CLIENT_ID",
		"YOUTUBE_CLIENT_SECRET",
		"YOUTUBE_POLL_INTERVAL_MINUTES",
	} {
		t.Setenv(key, "")
	}

	cfg := Load()

	if cfg.Port != "8008" {
		t.Fatalf("expected default port 8008, got %q", cfg.Port)
	}
	if cfg.ScoreboardOrigin != "http://localhost:3008" {
		t.Fatalf("expected default scoreboard origin, got %q", cfg.ScoreboardOrigin)
	}
	if cfg.DatabaseURL != "" {
		t.Fatalf("expected empty database URL, got %q", cfg.DatabaseURL)
	}
	if cfg.YouTubePollInterval != 15*time.Minute {
		t.Fatalf("expected default poll interval 15m, got %s", cfg.YouTubePollInterval)
	}
}

func TestLoadReadsEnvironment(t *testing.T) {
	t.Setenv("PORT", "9008")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("EASYDONATE_WEBHOOK_SECRET", "test-secret")
	t.Setenv("YOUTUBE_CHANNEL_ID", "UC-example")
	t.Setenv("SCOREBOARD_ORIGIN", "https://score.example.com")
	t.Setenv("YOUTUBE_CLIENT_ID", "yt-client-id")
	t.Setenv("YOUTUBE_CLIENT_SECRET", "yt-client-secret")
	t.Setenv("YOUTUBE_POLL_INTERVAL_MINUTES", "5")

	cfg := Load()

	if cfg.Port != "9008" || cfg.DatabaseURL != "postgres://example" ||
		cfg.EasyDonateWebhookSecret != "test-secret" || cfg.YouTubeChannelID != "UC-example" ||
		cfg.ScoreboardOrigin != "https://score.example.com" {
		t.Fatalf("environment values were not loaded: %+v", cfg)
	}
	if cfg.YouTubeClientID != "yt-client-id" {
		t.Fatalf("expected YouTube client ID, got %q", cfg.YouTubeClientID)
	}
	if cfg.YouTubeClientSecret != "yt-client-secret" {
		t.Fatalf("expected YouTube client secret, got %q", cfg.YouTubeClientSecret)
	}
	if cfg.YouTubePollInterval != 5*time.Minute {
		t.Fatalf("expected poll interval 5m, got %s", cfg.YouTubePollInterval)
	}
}

func TestLoadFallsBackOnInvalidPollInterval(t *testing.T) {
	t.Setenv("YOUTUBE_POLL_INTERVAL_MINUTES", "not-a-number")

	cfg := Load()

	if cfg.YouTubePollInterval != 15*time.Minute {
		t.Fatalf("expected fallback interval 15m, got %s", cfg.YouTubePollInterval)
	}
}
