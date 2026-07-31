# deerngo-bot

Go backend scaffold for **Deerngo Bot — Viewer Relationship Management (VRM)**.

This repository contains the Phase 1 project foundation only. The business
endpoints are registered and deliberately return `501 NOT_IMPLEMENTED` until
the PO creates sprint issues and the implementation branches are started.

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
internal/handler/                HTTP handlers and API placeholders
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
go test ./...
go vet ./...
go build -o bin/deerngo-bot ./cmd/server
go run ./cmd/server
```

The local server listens on port `8008` by default. Verify the scaffold:

```bash
curl http://localhost:8008/healthz
curl http://localhost:8008/api/v1/scoreboard
```

The health endpoint returns `200`. Planned business routes return `501` by
design until their sprint implementation is delivered.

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
updated-at triggers, and the guarded donation-to-points trigger:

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

## Planned API surface

| Method | Path | Phase |
|---|---|---|
| `POST` | `/api/v1/subscribers` | Sprint 1 |
| `GET` | `/api/v1/points/{handle}` | Sprint 2 |
| `GET` | `/api/v1/scoreboard` | Sprint 3 |
| `POST` | `/api/v1/webhooks/easydonate` | Sprint 2 |

The source contracts remain in the shared project specification at
`F:\projects\project_spec\external_spec\deerngo_bot`.

## Branches and commits

The repository uses `main` for the stable line and `develop` for integration.
Feature branches follow the plan, for example:

```text
feat/sprint1-subscribers
feat/sprint2-points
feat/sprint3-scoreboard-api
```

Use Conventional Commits, for example:

```text
feat(subscribers): add subscriber registration endpoint
```

## Scope note

No GitHub remote is configured by this setup step. Add the remote and push
`main`/`develop` when the repository location has been confirmed.


