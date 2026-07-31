package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"oat431/deerngo-bot/internal/database"
	"oat431/deerngo-bot/internal/repository"

	"github.com/google/uuid"
)

// uniqueHandle generates a per-test YouTube handle so that concurrent test
// packages (e.g., `go test -p=N`) cannot interfere via shared rows.
func uniqueHandle(t *testing.T) string {
	t.Helper()
	return "repo_" + uuid.New().String()[:8]
}

func TestPostgresSubscriberRepositoryUpsertPreservesEarliestTimestamp(t *testing.T) {
	dsn := os.Getenv("DEERNGO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("DEERNGO_TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer db.Close()

	handle := uniqueHandle(t)
	firstTime := time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)
	laterTime := firstTime.Add(15 * time.Minute)

	repo := repository.NewSubscriberRepository(db)

	created, wasCreated, err := repo.Upsert(ctx, repository.Subscriber{
		ID:            uuid.Nil,
		YouTubeHandle: handle,
		DisplayName:   "Viewer One",
		SubscribedAt:  laterTime,
		Source:        "streamer_bot",
	})
	if err != nil {
		t.Fatalf("create subscriber: %v", err)
	}
	if !wasCreated {
		t.Fatal("expected first upsert to create a subscriber")
	}
	if created.ID == uuid.Nil {
		t.Fatal("expected database to generate subscriber id")
	}

	updated, wasCreated, err := repo.Upsert(ctx, repository.Subscriber{
		YouTubeHandle: handle,
		DisplayName:   "Updated Viewer",
		SubscribedAt:  firstTime,
		Source:        "streamer_bot",
	})
	if err != nil {
		t.Fatalf("upsert existing subscriber: %v", err)
	}
	if wasCreated {
		t.Fatal("expected second upsert to update an existing subscriber")
	}
	if updated.ID != created.ID {
		t.Fatalf("expected stable id %s, got %s", created.ID, updated.ID)
	}
	if !updated.SubscribedAt.Equal(firstTime) {
		t.Fatalf("expected earliest timestamp %s, got %s", firstTime, updated.SubscribedAt)
	}
	if updated.DisplayName != "Updated Viewer" {
		t.Fatalf("expected updated display name, got %q", updated.DisplayName)
	}

	var count int
	if err := db.GetContext(ctx, &count, `SELECT COUNT(*) FROM subscribers WHERE youtube_handle = $1`, handle); err != nil {
		t.Fatalf("count subscriber rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one subscriber row, got %d", count)
	}
}
