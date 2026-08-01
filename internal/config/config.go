package config

import (
	"os"
	"strconv"
	"time"
)

// Config contains runtime configuration for the Deerngo Bot service.
// Secrets are read from the environment and are never given a code default.
type Config struct {
	Port                    string
	DatabaseURL             string
	EasyDonateWebhookSecret string
	YouTubeChannelID        string
	ScoreboardOrigin        string
	YouTubeClientID         string
	YouTubeClientSecret     string
	YouTubePollInterval     time.Duration
}

// Load reads configuration from environment variables and applies safe local
// development defaults for non-secret values.
func Load() Config {
	cfg := Config{
		Port:                    getEnv("PORT", "8008"),
		DatabaseURL:             os.Getenv("DATABASE_URL"),
		EasyDonateWebhookSecret: os.Getenv("EASYDONATE_WEBHOOK_SECRET"),
		YouTubeChannelID:        os.Getenv("YOUTUBE_CHANNEL_ID"),
		ScoreboardOrigin:        getEnv("SCOREBOARD_ORIGIN", "http://localhost:3008"),
		YouTubeClientID:         os.Getenv("YOUTUBE_CLIENT_ID"),
		YouTubeClientSecret:     os.Getenv("YOUTUBE_CLIENT_SECRET"),
	}

	pollMinutes, err := strconv.Atoi(getEnv("YOUTUBE_POLL_INTERVAL_MINUTES", "15"))
	if err != nil || pollMinutes <= 0 {
		pollMinutes = 15
	}
	cfg.YouTubePollInterval = time.Duration(pollMinutes) * time.Minute

	return cfg
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
