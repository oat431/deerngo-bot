package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"oat431/deerngo-bot/internal/repository"
)

var (
	ErrInvalidHandle      = errors.New("invalid youtube handle")
	ErrInvalidDisplayName = errors.New("invalid display name")
	ErrInvalidSubscribed  = errors.New("invalid subscribed_at")
	ErrInvalidSource      = errors.New("invalid subscriber source")
)

// RegisterSubscriberInput is the service-layer input for subscriber capture.
// The handler and future YouTube scheduler both use this contract.
type RegisterSubscriberInput struct {
	YouTubeHandle string
	DisplayName   string
	SubscribedAt  time.Time
	Source        string
}

// SubscriberRegistrar is the business operation exposed to HTTP handlers.
type SubscriberRegistrar interface {
	Register(ctx context.Context, input RegisterSubscriberInput) (repository.Subscriber, bool, error)
}

// SubscriberService validates and normalizes subscriber events before they
// reach the repository.
type SubscriberService struct {
	repository repository.SubscriberRepository
}

func NewSubscriberService(repository repository.SubscriberRepository) *SubscriberService {
	return &SubscriberService{repository: repository}
}

func (s *SubscriberService) Register(ctx context.Context, input RegisterSubscriberInput) (repository.Subscriber, bool, error) {
	handle := NormalizeYouTubeHandle(input.YouTubeHandle)
	if handle == "" || utf8.RuneCountInString(handle) > 100 {
		return repository.Subscriber{}, false, ErrInvalidHandle
	}

	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" || utf8.RuneCountInString(displayName) > 255 {
		return repository.Subscriber{}, false, ErrInvalidDisplayName
	}

	if input.SubscribedAt.IsZero() {
		return repository.Subscriber{}, false, ErrInvalidSubscribed
	}

	if input.Source != "youtube_api" && input.Source != "streamer_bot" {
		return repository.Subscriber{}, false, ErrInvalidSource
	}

	return s.repository.Upsert(ctx, repository.Subscriber{
		YouTubeHandle: handle,
		DisplayName:   displayName,
		SubscribedAt:  input.SubscribedAt,
		Source:        input.Source,
	})
}

// NormalizeYouTubeHandle produces the canonical database key used across
// streamer.bot events, YouTube polling, and future points lookups.
func NormalizeYouTubeHandle(handle string) string {
	normalized := strings.ToLower(strings.TrimSpace(handle))
	normalized = strings.TrimPrefix(normalized, "@")
	return strings.TrimSpace(normalized)
}
