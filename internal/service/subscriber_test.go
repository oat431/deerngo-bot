package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"oat431/deerngo-bot/internal/repository"
)

type subscriberStoreStub struct {
	subscriber repository.Subscriber
}

func (s *subscriberStoreStub) Upsert(_ context.Context, subscriber repository.Subscriber) (repository.Subscriber, bool, error) {
	s.subscriber = subscriber
	return subscriber, true, nil
}

func TestRegisterNormalizesYouTubeHandleBeforePersistence(t *testing.T) {
	store := &subscriberStoreStub{}
	service := NewSubscriberService(store)
	subscribedAt := time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)

	_, _, err := service.Register(context.Background(), RegisterSubscriberInput{
		YouTubeHandle: "  @Viewer1  ",
		DisplayName:   "Viewer One",
		SubscribedAt:  subscribedAt,
		Source:        "streamer_bot",
	})
	if err != nil {
		t.Fatalf("register subscriber: %v", err)
	}

	if store.subscriber.YouTubeHandle != "viewer1" {
		t.Fatalf("expected normalized handle viewer1, got %q", store.subscriber.YouTubeHandle)
	}
	if store.subscriber.DisplayName != "Viewer One" {
		t.Fatalf("expected display name to be preserved, got %q", store.subscriber.DisplayName)
	}
	if !store.subscriber.SubscribedAt.Equal(subscribedAt) {
		t.Fatalf("expected subscribed_at %s, got %s", subscribedAt, store.subscriber.SubscribedAt)
	}
}

func TestRegisterRejectsEmptyNormalizedHandle(t *testing.T) {
	service := NewSubscriberService(&subscriberStoreStub{})

	_, _, err := service.Register(context.Background(), RegisterSubscriberInput{
		YouTubeHandle: " @ ",
		DisplayName:   "Viewer One",
		SubscribedAt:  time.Now(),
		Source:        "streamer_bot",
	})
	if !errors.Is(err, ErrInvalidHandle) {
		t.Fatalf("expected ErrInvalidHandle, got %v", err)
	}
}
