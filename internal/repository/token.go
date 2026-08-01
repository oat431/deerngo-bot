package repository

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

// ErrTokenNotFound is returned when no OAuth token row exists for the given
// provider and channel.
var ErrTokenNotFound = errors.New("oauth token not found")

// OAuthToken is the persistence representation of an OAuth refresh token.
type OAuthToken struct {
	ID               string `db:"id" json:"id"`
	Provider         string `db:"provider" json:"provider"`
	YouTubeChannelID string `db:"youtube_channel_id" json:"youtube_channel_id"`
	RefreshToken     string `db:"refresh_token" json:"refresh_token"`
}

// TokenRepository defines persistence operations for OAuth tokens.
type TokenRepository interface {
	GetRefreshToken(ctx context.Context, provider, channelID string) (string, error)
	UpsertToken(ctx context.Context, provider, channelID, refreshToken string) error
}

// PostgresTokenRepository persists OAuth tokens in PostgreSQL.
type PostgresTokenRepository struct {
	db *sqlx.DB
}

func NewTokenRepository(db *sqlx.DB) *PostgresTokenRepository {
	return &PostgresTokenRepository{db: db}
}

const getRefreshTokenQuery = `
SELECT refresh_token FROM oauth_tokens
WHERE provider = $1 AND youtube_channel_id = $2
`

func (r *PostgresTokenRepository) GetRefreshToken(ctx context.Context, provider, channelID string) (string, error) {
	var token string
	err := r.db.GetContext(ctx, &token, getRefreshTokenQuery, provider, channelID)
	if err != nil {
		return "", err
	}
	if token == "" {
		return "", ErrTokenNotFound
	}
	return token, nil
}

const upsertTokenQuery = `
INSERT INTO oauth_tokens (provider, youtube_channel_id, refresh_token)
VALUES ($1, $2, $3)
ON CONFLICT (provider, youtube_channel_id) DO UPDATE SET
    refresh_token = EXCLUDED.refresh_token
`

func (r *PostgresTokenRepository) UpsertToken(ctx context.Context, provider, channelID, refreshToken string) error {
	_, err := r.db.ExecContext(ctx, upsertTokenQuery, provider, channelID, refreshToken)
	return err
}
