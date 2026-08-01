package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"oat431/deerngo-bot/internal/service"
	"oat431/deerngo-bot/internal/youtube"
)

// SubscriberFetcher abstracts the YouTube Data API client so the scheduler
// can be tested with a mock.
type SubscriberFetcher interface {
	FetchSubscribers(ctx context.Context) ([]youtube.Subscriber, error)
}

// TokenProvider loads the OAuth refresh token at poll time.
type TokenProvider interface {
	GetRefreshToken(ctx context.Context, provider, channelID string) (string, error)
}

// Config holds the scheduler runtime configuration.
type Config struct {
	ChannelID    string
	PollInterval time.Duration
}

// Poller is the YouTube subscriber polling scheduler.
type Poller struct {
	fetcher       SubscriberFetcher
	registrar     service.SubscriberRegistrar
	tokenProvider TokenProvider
	cfg           Config
	logger        *slog.Logger
	// skipNext is set to true after a quota error to skip the next poll cycle.
	skipNext bool
}

func NewPoller(
	fetcher SubscriberFetcher,
	registrar service.SubscriberRegistrar,
	tokenProvider TokenProvider,
	cfg Config,
	logger *slog.Logger,
) *Poller {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.PollInterval == 0 {
		cfg.PollInterval = 15 * time.Minute
	}
	return &Poller{
		fetcher:       fetcher,
		registrar:     registrar,
		tokenProvider: tokenProvider,
		cfg:           cfg,
		logger:        logger,
	}
}

// PollOnce executes a single polling cycle. This is the unit-testable entry point.
func (p *Poller) PollOnce(ctx context.Context) error {
	if p.skipNext {
		p.logger.Info("skipping poll cycle due to previous quota error")
		p.skipNext = false
		return nil
	}

	p.logger.Info("starting youtube subscriber poll", "channel_id", p.cfg.ChannelID)

	subscribers, err := p.fetcher.FetchSubscribers(ctx)
	if err != nil {
		if youtube.IsQuotaExceeded(err) {
			p.logger.Error("youtube quota exceeded, skipping next poll cycle", "error", err)
			p.skipNext = true
			return nil
		}
		if youtube.IsUnauthorized(err) {
			p.logger.Error("youtube unauthorized — operator must re-authenticate",
				"error", err,
				"action", "manual_reauth_required",
			)
			return nil
		}
		return err
	}

	if len(subscribers) == 0 {
		p.logger.Info("youtube poll returned no new subscribers")
		return nil
	}

	created := 0
	upserted := 0
	for _, sub := range subscribers {
		_, wasCreated, err := p.registrar.Register(ctx, service.RegisterSubscriberInput{
			YouTubeHandle: sub.YouTubeHandle,
			DisplayName:   sub.DisplayName,
			SubscribedAt:  sub.SubscribedAt,
			Source:        "youtube_api",
		})
		if err != nil {
			p.logger.Error("failed to register subscriber from youtube poll",
				"handle", sub.YouTubeHandle,
				"error", err,
			)
			continue
		}
		if wasCreated {
			created++
		} else {
			upserted++
		}
	}

	p.logger.Info("youtube poll completed",
		"fetched", len(subscribers),
		"created", created,
		"upserted", upserted,
	)

	return nil
}

// Start runs the polling loop in a background goroutine until ctx is cancelled.
// It fires an immediate poll on startup, then polls at the configured interval.
func (p *Poller) Start(ctx context.Context) {
	go func() {
		// Immediate first poll.
		if err := p.PollOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			p.logger.Error("poll cycle error", "error", err)
		}

		ticker := time.NewTicker(p.cfg.PollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				p.logger.Info("youtube poller stopped")
				return
			case <-ticker.C:
				if err := p.PollOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
					p.logger.Error("poll cycle error", "error", err)
				}
			}
		}
	}()
}

// SetPollInterval allows tests to override the interval after construction.
func (p *Poller) SetPollInterval(d time.Duration) {
	p.cfg.PollInterval = d
}
