package scheduler

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"oat431/deerngo-bot/internal/repository"
	"oat431/deerngo-bot/internal/service"
	"oat431/deerngo-bot/internal/youtube"
)

// --- Stubs for testing ---

type mockFetcher struct {
	subscribers []youtube.Subscriber
	err         error
	callCount   int
}

func (m *mockFetcher) FetchSubscribers(_ context.Context) ([]youtube.Subscriber, error) {
	m.callCount++
	return m.subscribers, m.err
}

type mockRegistrar struct {
	registered []service.RegisterSubscriberInput
	results    []struct {
		sub     repository.Subscriber
		created bool
		err     error
	}
	callCount int
}

func (m *mockRegistrar) Register(_ context.Context, input service.RegisterSubscriberInput) (repository.Subscriber, bool, error) {
	m.registered = append(m.registered, input)
	var result struct {
		sub     repository.Subscriber
		created bool
		err     error
	}
	if m.callCount < len(m.results) {
		result = m.results[m.callCount]
	}
	m.callCount++
	return result.sub, result.created, result.err
}

// --- Helpers ---

func newTestPoller(fetcher SubscriberFetcher, registrar service.SubscriberRegistrar, logs *bytes.Buffer) *Poller {
	logger := slog.New(slog.NewTextHandler(logs, nil))
	return NewPoller(fetcher, registrar, nil, Config{
		ChannelID:    "UC123",
		PollInterval: time.Minute,
	}, logger)
}

func makeQuotaError() error {
	return youtube.NewAPIError(403, "quotaExceeded", "quota exceeded")
}

func makeUnauthorizedError() error {
	return youtube.NewAPIError(401, "authError", "Invalid Credentials")
}

// --- Tests ---

func TestPollOnceCreatesSubscribersFromAPI(t *testing.T) {
	fetcher := &mockFetcher{
		subscribers: []youtube.Subscriber{
			{YouTubeHandle: "viewer1", DisplayName: "Viewer One", SubscribedAt: time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)},
			{YouTubeHandle: "viewer2", DisplayName: "Viewer Two", SubscribedAt: time.Date(2026, 7, 31, 10, 5, 0, 0, time.UTC)},
		},
	}
	registrar := &mockRegistrar{
		results: []struct {
			sub     repository.Subscriber
			created bool
			err     error
		}{
			{created: true},
			{created: true},
		},
	}
	var logs bytes.Buffer
	poller := newTestPoller(fetcher, registrar, &logs)

	err := poller.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(registrar.registered) != 2 {
		t.Fatalf("expected 2 registrations, got %d", len(registrar.registered))
	}
	if registrar.registered[0].YouTubeHandle != "viewer1" {
		t.Errorf("expected handle viewer1, got %q", registrar.registered[0].YouTubeHandle)
	}
	if registrar.registered[0].Source != "youtube_api" {
		t.Errorf("expected source youtube_api, got %q", registrar.registered[0].Source)
	}
	if fetcher.callCount != 1 {
		t.Errorf("expected 1 fetch call, got %d", fetcher.callCount)
	}
}

func TestPollOnceHandlesEmptyResponse(t *testing.T) {
	fetcher := &mockFetcher{subscribers: []youtube.Subscriber{}}
	registrar := &mockRegistrar{}
	var logs bytes.Buffer
	poller := newTestPoller(fetcher, registrar, &logs)

	err := poller.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("expected no error on empty response, got %v", err)
	}
	if len(registrar.registered) != 0 {
		t.Fatalf("expected 0 registrations, got %d", len(registrar.registered))
	}
}

func TestPollOnceQuotaExceededSetsSkipFlag(t *testing.T) {
	fetcher := &mockFetcher{err: makeQuotaError()}
	registrar := &mockRegistrar{}
	var logs bytes.Buffer
	poller := newTestPoller(fetcher, registrar, &logs)

	// First poll — quota exceeded, should set skipNext and return nil.
	err := poller.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("expected nil error on quota exceeded (handled), got %v", err)
	}
	if fetcher.callCount != 1 {
		t.Fatalf("expected 1 fetch call, got %d", fetcher.callCount)
	}
	if !bytes.Contains(logs.Bytes(), []byte("quota exceeded")) {
		t.Fatalf("expected quota exceeded in logs, got %q", logs.String())
	}

	// Second poll — should be skipped (no fetch call).
	fetcher.err = nil
	fetcher.subscribers = []youtube.Subscriber{
		{YouTubeHandle: "newviewer", DisplayName: "New", SubscribedAt: time.Now()},
	}
	err = poller.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("expected nil on skip cycle, got %v", err)
	}
	if fetcher.callCount != 1 {
		t.Fatalf("expected no additional fetch call during skip, got callCount=%d", fetcher.callCount)
	}
	if len(registrar.registered) != 0 {
		t.Fatalf("expected 0 registrations during skip cycle, got %d", len(registrar.registered))
	}

	// Third poll — should execute normally now.
	err = poller.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("expected nil on third cycle, got %v", err)
	}
	if fetcher.callCount != 2 {
		t.Fatalf("expected 2 total fetch calls, got %d", fetcher.callCount)
	}
	if len(registrar.registered) != 1 {
		t.Fatalf("expected 1 registration on third cycle, got %d", len(registrar.registered))
	}
}

func TestPollOnceUnauthorizedAlertsOperator(t *testing.T) {
	fetcher := &mockFetcher{err: makeUnauthorizedError()}
	registrar := &mockRegistrar{}
	var logs bytes.Buffer
	poller := newTestPoller(fetcher, registrar, &logs)

	err := poller.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("expected nil error on 401 (handled), got %v", err)
	}
	if !bytes.Contains(logs.Bytes(), []byte("manual_reauth_required")) {
		t.Fatalf("expected manual_reauth_required in logs, got %q", logs.String())
	}
}

func TestPollOnceUpsertsExistingSubscriber(t *testing.T) {
	fetcher := &mockFetcher{
		subscribers: []youtube.Subscriber{
			{YouTubeHandle: "viewer1", DisplayName: "Updated Name", SubscribedAt: time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)},
		},
	}
	registrar := &mockRegistrar{
		results: []struct {
			sub     repository.Subscriber
			created bool
			err     error
		}{
			{created: false},
		},
	}
	var logs bytes.Buffer
	poller := newTestPoller(fetcher, registrar, &logs)

	err := poller.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(registrar.registered) != 1 {
		t.Fatalf("expected 1 registration, got %d", len(registrar.registered))
	}
}
