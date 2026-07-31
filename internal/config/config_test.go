package config

import "testing"

func TestLoadUsesDefaults(t *testing.T) {
	for _, key := range []string{
		"PORT",
		"DATABASE_URL",
		"EASYDONATE_WEBHOOK_SECRET",
		"YOUTUBE_CHANNEL_ID",
		"SCOREBOARD_ORIGIN",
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
}

func TestLoadReadsEnvironment(t *testing.T) {
	t.Setenv("PORT", "9008")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("EASYDONATE_WEBHOOK_SECRET", "test-secret")
	t.Setenv("YOUTUBE_CHANNEL_ID", "UC-example")
	t.Setenv("SCOREBOARD_ORIGIN", "https://score.example.com")

	cfg := Load()

	if cfg.Port != "9008" || cfg.DatabaseURL != "postgres://example" ||
		cfg.EasyDonateWebhookSecret != "test-secret" || cfg.YouTubeChannelID != "UC-example" ||
		cfg.ScoreboardOrigin != "https://score.example.com" {
		t.Fatalf("environment values were not loaded: %+v", cfg)
	}
}
