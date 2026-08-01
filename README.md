# deerngo-bot

Go backend for **Deerngo Bot — Viewer Relationship Management (VRM)**.

Sprint 1 subscriber capture is implemented: subscriber registration via
`POST /api/v1/subscribers` and a 24/7 YouTube API polling scheduler that
captures subscribers every 15 minutes via the YouTube Data API. The other
Phase 1 business endpoints remain explicitly scaffolded.

## Stack

- Go 1.25+
- Fiber v3
- sqlx + pgx PostgreSQL driver
- YouTube Data API v3 (OAuth 2.0 refresh-token flow)
- PostgreSQL 18 with `pg_trgm` and `uuid-ossp`
- File-based migrations compatible with `golang-migrate`
- Docker on the homelab `db-network`

## Repository layout

```text
cmd/server/main.go              Application entry point (HTTP + scheduler)
cmd/oauth-init/main.go          One-time OAuth consent CLI (seeds refresh token)
internal/config/                 Environment configuration
internal/database/               sqlx/pgx connection helper
internal/handler/                HTTP handlers and API validation
internal/repository/             PostgreSQL queries (subscribers + oauth_tokens)
internal/service/                Subscriber business logic
internal/server/                 Fiber application and route registration
internal/youtube/                YouTube Data API v3 client
internal/scheduler/              Background poller (15-min subscriber polling)
migrations/                      PostgreSQL up/down migrations
Dockerfile                       Multi-stage Linux container build
docker-compose.yml               Homelab deployment scaffold
Makefile                         Local build/test/migration commands
```

## Quick start

From this directory:

```bash
go mod download
export DATABASE_URL='postgres://postgres:<password>@127.0.0.1:5432/deerngo?sslmode=disable'
go test ./...
go vet ./...
go build -o bin/deerngo-bot ./cmd/server
```

Apply the initial migration before starting the API:

```bash
migrate -path migrations -database "$DATABASE_URL" up
```

Start the server:

```bash
DATABASE_URL="$DATABASE_URL" go run ./cmd/server
```

The local server listens on port `8008` by default. Verify the live endpoint:

```bash
curl http://localhost:8008/healthz
curl -i -X POST http://localhost:8008/api/v1/subscribers \
  -H 'Content-Type: application/json' \
  -d '{"youtube_handle":"@viewer1","display_name":"Viewer One","subscribed_at":"2026-07-31T10:00:00Z","source":"streamer_bot"}'
```

The health endpoint returns `200`. A new subscriber returns `201`; a repeated
handle returns `200` and preserves the earliest subscription timestamp. The
points, scoreboard, and EasyDonate routes remain `501 NOT_IMPLEMENTED` until
their respective issues are delivered.

## Configuration

Copy `.env.example` to `.env` for local reference. The application reads these
variables from the process environment; it does not load `.env` automatically.

| Variable | Default | Purpose |
|---|---|---|
| `PORT` | `8008` | HTTP listen port |
| `DATABASE_URL` | empty | PostgreSQL connection string |
| `EASYDONATE_WEBHOOK_SECRET` | empty | HMAC secret; required by webhook implementation |
| `YOUTUBE_CHANNEL_ID` | empty | YouTube channel used by the polling scheduler |
| `YOUTUBE_CLIENT_ID` | empty | Google OAuth client ID for the YouTube API |
| `YOUTUBE_CLIENT_SECRET` | empty | Google OAuth client secret for the YouTube API |
| `YOUTUBE_POLL_INTERVAL_MINUTES` | `15` | Polling interval (configurable for tests) |
| `SCOREBOARD_ORIGIN` | `http://localhost:3008` | Allowed frontend origin |

## Database migrations

The initial migration creates the four Phase 1 tables, indexes, constraints,
updated-at triggers, and the guarded donation-to-points trigger. The API must
be started with a database that has this migration applied:

```bash
migrate -path migrations -database "$DATABASE_URL" up
migrate -path migrations -database "$DATABASE_URL" down 1
```

The homelab deployment expects the existing PostgreSQL service
`local-postgres:5432`, the `deerngo` database, and the external Docker network
`db-network`. The Compose file intentionally does not create a second
PostgreSQL container.

## Docker

```bash
docker network inspect db-network
docker compose --env-file .env up -d --build
docker compose ps
curl http://localhost:8008/healthz
docker compose down
```

Create the external network once on a development machine if necessary:

```bash
docker network create db-network
```

## Subscriber registration behavior

`POST /api/v1/subscribers` accepts `youtube_handle`, `display_name`,
`subscribed_at`, and `source`. The HTTP endpoint accepts `source=streamer_bot`
and the service layer also supports `source=youtube_api` for the upcoming
YouTube scheduler. Handles are normalized to lowercase without a leading `@`
for storage, while API responses include the public `@` form.

Validation failures use the shared `VALIDATION_ERROR` shape with field-level
details. Database failures return a generic `INTERNAL_ERROR` response without
leaking connection or SQL details.

## YouTube subscriber polling

The scheduler polls the YouTube Data API v3 every 15 minutes (configurable via
`YOUTUBE_POLL_INTERVAL_MINUTES`) to capture subscribers who join outside live
streams. It reuses the existing `SubscriberService.Register()` with
`source=youtube_api`, so upsert and earliest-timestamp-preservation behavior is
identical to the HTTP endpoint.

> **Hybrid capture:** streamer.bot pushes live subscription events to
> `POST /api/v1/subscribers` (`source=streamer_bot`); the poller covers offline
> hours (`source=youtube_api`). Both paths upsert by `youtube_handle` and
> preserve the earliest `subscribed_at`. See
> [`docs/streamerbot/subscriber-capture.md`](docs/streamerbot/subscriber-capture.md)
> for the reproducible streamer.bot configuration and AC-001e failure behavior.

### One-time OAuth setup

The channel owner (Deer_NGO) must authorize the app once. Since they are on a
different machine, the consent flow uses a **manual copy-paste** process:

```bash
# Run the tool on the dev/homelab machine
go run ./cmd/oauth-init \
  -credentials deerngo-oauth-api.json \
  -channel-id "$YOUTUBE_CHANNEL_ID" \
  -database-url "$DATABASE_URL"
```

The tool prints a consent URL. Steps:

1. Send the URL to the channel owner.
2. They open it in their browser, log in as the channel owner, and click "Allow".
3. Google redirects to `http://localhost:18090/callback?code=...` — the page
   will NOT load on their machine (no server is listening there). That's expected.
4. They copy the FULL URL from the browser address bar and send it back.
5. You paste it into the tool when prompted.
6. The tool exchanges the code for a refresh token and stores it in
   `oauth_tokens(provider='youtube', youtube_channel_id=...)`.

### Google Cloud Console setup

Add `http://localhost:18090/callback` to the Authorized redirect URIs in your
Google Cloud Console → APIs & Services → Credentials → OAuth 2.0 Client ID.

The OAuth scope is `https://www.googleapis.com/auth/youtube.readonly` (read-only).

### Poller behavior

- **Happy path**: Fetches subscribers, upserts each with `source=youtube_api`.
- **Empty response**: Logs and completes cleanly — no records changed.
- **403 quotaExceeded**: Logs the error and skips the next poll cycle.
- **401 Unauthorized**: Logs the error and alerts the operator for manual re-authentication.
- **Interval**: A new cycle starts automatically after the configured interval.

### Google Cloud Console setup

**No redirect URI registration is needed.** The OAuth client is a **Desktop
(installed) app** (`"installed"` type in `deerngo-oauth-api.json`). Google
accepts loopback redirects (`http://localhost:<port>` / `http://127.0.0.1:<port>`)
with any port for installed apps without console configuration.

Ensure the OAuth scope `https://www.googleapis.com/auth/youtube.readonly`
(read-only) is enabled on the consent screen, and that the app status is
**In production** (testing-mode refresh tokens expire after 7 days).

## API surface

| Method | Path | Status |
|---|---|---|
| `POST` | `/api/v1/subscribers` | Sprint 1 — implemented |
| `GET` | `/api/v1/points/{handle}` | Sprint 2 — scaffolded |
| `GET` | `/api/v1/scoreboard` | Sprint 3 — scaffolded |
| `POST` | `/api/v1/webhooks/easydonate` | Sprint 2 — scaffolded |

## CI

GitHub Actions runs the full verification suite on every PR and push to
`main`/`develop`. The workflow (`.github/workflows/ci.yml`) spins up a
PostgreSQL 18 service, applies the migration, and runs:

1. `gofmt` check
2. `go vet`
3. Unit tests (`go test -race`)
4. Integration tests (`make test-integration`)
5. Build check

The integration gate is enforced in CI — a green PR run always exercises the
PostgreSQL repository and HTTP paths. It cannot silently skip.

## Integration test

The PostgreSQL integration gate is separate from the default unit suite and
runs with packages serialized (`-p=1`) to avoid cross-package fixture
interference. The gate fails if `DEERNGO_TEST_DATABASE_URL` is missing.

Apply the migration to an isolated test database first, then run:

```bash
DEERNGO_TEST_DATABASE_URL='postgres://postgres:***@127.0.0.1:5432/deerngo_test?sslmode=disable' \
  make test-integration
```

Each test uses a unique UUID-based handle (`repo_...` / `server_...`) instead
of `TRUNCATE` + fixed `viewer1`, so concurrent or repeated runs do not
interfere.

The source contracts remain in the shared project specification at
`F:\projects\project_spec\external_spec\deerngo_bot`.

## Branches and commits

The repository uses `main` for the stable line and `develop` for integration.
Feature branches follow the issue-traceable workflow, for example:

```text
feat/issue-2-subscriber-api
feat/issue-3-youtube-poller
feat/issue-1-subscriber-hybrid
```

Use Conventional Commits, for example:

```text
feat(subscribers): add registration endpoint
```

## Scope note

Deployment remains manual and approval-controlled for Phase 1 until the
DevOps/PO deployment workflow conflict is resolved.


