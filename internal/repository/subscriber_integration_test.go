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

	if _, err := db.ExecContext(ctx, "TRUNCATE TABLE subscribers RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("reset subscribers table: %v", err)
	}

	repo := repository.NewSubscriberRepository(db)
	firstTime := time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)
	laterTime := firstTime.Add(15 * time.Minute)

	created, wasCreated, err := repo.Upsert(ctx, repository.Subscriber{
		ID:            uuid.Nil,
		YouTubeHandle: "viewer1",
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
		YouTubeHandle: "viewer1",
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
	if err := db.GetContext(ctx, &count, `SELECT COUNT(*) FROM subscribers WHERE youtube_handle = 'viewer1'`); err != nil {
		t.Fatalf("count subscriber rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one subscriber row, got %d", count)
	}
}
