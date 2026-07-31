package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

var ErrSubscriberNotReturned = errors.New("subscriber upsert returned no record")

// Subscriber is the persistence representation of a YouTube subscriber.
type Subscriber struct {
	ID            uuid.UUID `db:"id" json:"id"`
	YouTubeHandle string    `db:"youtube_handle" json:"youtube_handle"`
	DisplayName   string    `db:"display_name" json:"display_name"`
	SubscribedAt  time.Time `db:"subscribed_at" json:"subscribed_at"`
	Source        string    `db:"source" json:"source"`
	CreatedAt     time.Time `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time `db:"updated_at" json:"updated_at"`
}

// SubscriberRepository defines persistence operations required by the
// subscriber service. Keeping the interface here allows the service to be
// tested without a database.
type SubscriberRepository interface {
	Upsert(ctx context.Context, subscriber Subscriber) (Subscriber, bool, error)
}

// PostgresSubscriberRepository persists subscribers in PostgreSQL through
// sqlx. The database schema owns uniqueness and timestamp constraints.
type PostgresSubscriberRepository struct {
	db *sqlx.DB
}

func NewSubscriberRepository(db *sqlx.DB) *PostgresSubscriberRepository {
	return &PostgresSubscriberRepository{db: db}
}

type subscriberUpsertRow struct {
	ID            uuid.UUID `db:"id"`
	YouTubeHandle string    `db:"youtube_handle"`
	DisplayName   string    `db:"display_name"`
	SubscribedAt  time.Time `db:"subscribed_at"`
	Source        string    `db:"source"`
	CreatedAt     time.Time `db:"created_at"`
	UpdatedAt     time.Time `db:"updated_at"`
	Created       bool      `db:"created"`
}

const upsertSubscriberQuery = `
INSERT INTO subscribers (
    youtube_handle,
    display_name,
    subscribed_at,
    source
)
VALUES (
    :youtube_handle,
    :display_name,
    :subscribed_at,
    :source
)
ON CONFLICT (youtube_handle) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    subscribed_at = LEAST(subscribers.subscribed_at, EXCLUDED.subscribed_at),
    source = EXCLUDED.source
RETURNING
    id,
    youtube_handle,
    display_name,
    subscribed_at,
    source,
    created_at,
    updated_at,
    (xmax = 0) AS created
`

func (r *PostgresSubscriberRepository) Upsert(ctx context.Context, subscriber Subscriber) (Subscriber, bool, error) {
	rows, err := r.db.NamedQueryContext(ctx, upsertSubscriberQuery, subscriber)
	if err != nil {
		return Subscriber{}, false, err
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Subscriber{}, false, err
		}
		return Subscriber{}, false, ErrSubscriberNotReturned
	}

	var row subscriberUpsertRow
	if err := rows.StructScan(&row); err != nil {
		return Subscriber{}, false, err
	}

	return Subscriber{
		ID:            row.ID,
		YouTubeHandle: row.YouTubeHandle,
		DisplayName:   row.DisplayName,
		SubscribedAt:  row.SubscribedAt,
		Source:        row.Source,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}, row.Created, nil
}
