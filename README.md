# deerngo-bot

Go backend for **Deerngo Bot — Viewer Relationship Management (VRM)**.

The first Sprint 1 slice is implemented: subscriber registration is backed by
PostgreSQL and `POST /api/v1/subscribers` follows the API contract. The other
Phase 1 business endpoints remain explicitly scaffolded until their sprint
issues are implemented.

## Stack

- Go 1.25+
- Fiber v3
- sqlx + pgx PostgreSQL driver
- PostgreSQL 18 with `pg_trgm` and `uuid-ossp`
- File-based migrations compatible with `golang-migrate`
- Docker on the homelab `db-network`

## Repository layout

```text
cmd/server/main.go              Application entry point
internal/config/                 Environment configuration
internal/database/               sqlx/pgx connection helper
internal/handler/                HTTP handlers and API validation
internal/repository/             PostgreSQL queries and models
internal/service/                Subscriber business logic
internal/server/                 Fiber application and route registration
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


