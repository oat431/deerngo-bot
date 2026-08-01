package repository_test

import (
	"context"
	"os"
	"testing"

	"oat431/deerngo-bot/internal/database"
	"oat431/deerngo-bot/internal/repository"

	"github.com/google/uuid"
)

func TestPostgresTokenRepositoryUpsertAndLoad(t *testing.T) {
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

	channelID := "test_" + uuid.New().String()[:8]
	repo := repository.NewTokenRepository(db)

	// Initially should not find a token.
	_, err = repo.GetRefreshToken(ctx, "youtube", channelID)
	if err == nil {
		t.Fatal("expected error for missing token, got nil")
	}

	// Upsert a token.
	refreshToken := "refresh-" + uuid.New().String()
	if err := repo.UpsertToken(ctx, "youtube", channelID, refreshToken); err != nil {
		t.Fatalf("upsert token: %v", err)
	}

	// Load it back.
	loaded, err := repo.GetRefreshToken(ctx, "youtube", channelID)
	if err != nil {
		t.Fatalf("get refresh token: %v", err)
	}
	if loaded != refreshToken {
		t.Fatalf("expected %q, got %q", refreshToken, loaded)
	}

	// Upsert again with a new token — should update, not duplicate.
	newRefreshToken := "refresh-" + uuid.New().String()
	if err := repo.UpsertToken(ctx, "youtube", channelID, newRefreshToken); err != nil {
		t.Fatalf("upsert updated token: %v", err)
	}

	loadedAgain, err := repo.GetRefreshToken(ctx, "youtube", channelID)
	if err != nil {
		t.Fatalf("get updated refresh token: %v", err)
	}
	if loadedAgain != newRefreshToken {
		t.Fatalf("expected updated token %q, got %q", newRefreshToken, loadedAgain)
	}

	// Verify only one row exists.
	var count int
	if err := db.GetContext(ctx, &count,
		`SELECT COUNT(*) FROM oauth_tokens WHERE provider = $1 AND youtube_channel_id = $2`,
		"youtube", channelID,
	); err != nil {
		t.Fatalf("count token rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 token row, got %d", count)
	}
}
