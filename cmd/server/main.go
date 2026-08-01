package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"oat431/deerngo-bot/internal/config"
	"oat431/deerngo-bot/internal/database"
	"oat431/deerngo-bot/internal/handler"
	"oat431/deerngo-bot/internal/repository"
	"oat431/deerngo-bot/internal/scheduler"
	"oat431/deerngo-bot/internal/server"
	"oat431/deerngo-bot/internal/service"
	"oat431/deerngo-bot/internal/youtube"

	"github.com/jmoiron/sqlx"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	db, err := database.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	subscriberRepository := repository.NewSubscriberRepository(db)
	subscriberService := service.NewSubscriberService(subscriberRepository)
	subscriberHandler := handler.NewSubscriberHandler(subscriberService)
	app := server.New(cfg, server.Dependencies{
		SubscriberHandler: subscriberHandler.Create,
	})

	// Start the YouTube subscriber polling scheduler if OAuth credentials are configured.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	startYouTubePoller(ctx, cfg, db, subscriberService, logger)

	log.Printf("deerngo-bot listening on :%s", cfg.Port)

	// Graceful shutdown on SIGINT/SIGTERM.
	go func() {
		if err := app.Listen(":" + cfg.Port); err != nil {
			log.Fatalf("server stopped: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	cancel()
}

// startYouTubePoller initializes and starts the YouTube API polling scheduler.
// It only starts if the required OAuth credentials and channel ID are configured.
// Missing credentials are logged as a warning — the HTTP API still works.
func startYouTubePoller(ctx context.Context, cfg config.Config, db *sqlx.DB, subscriberService *service.SubscriberService, logger *slog.Logger) {
	if cfg.YouTubeChannelID == "" || cfg.YouTubeClientID == "" || cfg.YouTubeClientSecret == "" {
		logger.Warn("YouTube poller not started — missing OAuth credentials",
			"has_channel_id", cfg.YouTubeChannelID != "",
			"has_client_id", cfg.YouTubeClientID != "",
		)
		return
	}

	tokenRepo := repository.NewTokenRepository(db)
	refreshToken, err := tokenRepo.GetRefreshToken(ctx, "youtube", cfg.YouTubeChannelID)
	if err != nil {
		logger.Error("YouTube poller not started — refresh token not found in oauth_tokens table",
			"channel_id", cfg.YouTubeChannelID,
			"error", err,
			"hint", "run: go run ./cmd/oauth-init -channel-id $YOUTUBE_CHANNEL_ID -database-url $DATABASE_URL",
		)
		return
	}

	ytClient := youtube.NewClient(youtube.ClientConfig{
		ClientID:     cfg.YouTubeClientID,
		ClientSecret: cfg.YouTubeClientSecret,
		RefreshToken: refreshToken,
		ChannelID:    cfg.YouTubeChannelID,
	})

	poller := scheduler.NewPoller(
		ytClient,
		subscriberService,
		tokenRepo,
		scheduler.Config{
			ChannelID:    cfg.YouTubeChannelID,
			PollInterval: cfg.YouTubePollInterval,
		},
		logger,
	)

	poller.Start(ctx)
	logger.Info("YouTube subscriber poller started",
		"channel_id", cfg.YouTubeChannelID,
		"poll_interval", cfg.YouTubePollInterval.String(),
	)
}
