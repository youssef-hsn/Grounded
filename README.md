# Grounded

[![CI](https://github.com/youssef-hsn/Grounded/actions/workflows/ci.yml/badge.svg)](https://github.com/youssef-hsn/Grounded/actions/workflows/ci.yml)

**Grounded** is an open-source Go man-in-the-middle proxy for intercepting, gating, and
logging IoT device traffic, persisting to PostgreSQL — built to analyze and emulate IoT
clouds. This repository is its **HTTP control/query API**: the layer operators and other
services use to register devices and query what the proxy has observed. It's built as a
layered-architecture scaffold that doubles as a reusable template — explicit over magical,
small honest types, machine-enforced conventions, and one complete vertical slice
(`device`) to copy from.

The MITM proxy engine itself, authentication (delegated to Keycloak/Authelia), and
metrics/tracing are deliberately out of scope here — this repo is the foundation those
pieces plug into: routing, validation, error handling, Postgres access, config, structured
logging, and a real testing story, all demonstrated end-to-end.

## Architecture

```
HTTP request
    │
    ▼
gin.Engine                  internal/platform/httpserver   middleware: recovery → request-id → logging → error
    │
    ▼
Handler                     internal/device/handler.go     parses/responds, never touches SQL
    │
    ▼
Service                     internal/device/service.go     business logic, takes context.Context
    │
    ▼
Repository                  internal/device/repository.go  only place that imports pgx / sqlc's db package
    │
    ▼
db.Queries (sqlc-generated) internal/platform/postgres/db
    │
    ▼
*pgxpool.Pool → Postgres
```

The flow is one-way and grep-verifiable: only `internal/device/repository.go` imports
`internal/platform/postgres/db` and `jackc/pgx` directly. Handlers signal failure with
`c.Error(err); return` — never write error JSON themselves; a single middleware
(`internal/platform/httpserver/errors.go`) maps every `apperror.Error` to an RFC 9457
`application/problem+json` body. Services take `context.Context`, never `*gin.Context`.
`internal/app/app.go` wires it all with concrete constructors
(`device.NewRepository` → `device.NewService` → `device.NewHandler`) — no interfaces, no DI
container; see `AGENTS.md` for the full rationale.

## Tech stack, and why

| Layer | Choice | Why |
|---|---|---|
| HTTP | [gin](https://github.com/gin-gonic/gin) | Fast, minimal; `*gin.RouterGroup` composes cleanly per domain |
| Data access | [sqlc](https://sqlc.dev) + [pgx/v5](https://github.com/jackc/pgx) | Compile-time-checked SQL, no ORM, no runtime reflection — the repository is already the seam |
| Migrations | [goose](https://github.com/pressly/goose) | Versioned SQL, applied pre-deploy from the CLI — never from the app binary |
| Config | [caarlos0/env](https://github.com/caarlos0/env) | Typed struct from environment variables, fails fast at boot (12-factor) |
| Logging | stdlib `log/slog` | Structured, injected, zero extra dependency |
| Errors | `apperror` + RFC 9457 | One `Kind` enum, one middleware maps it to `application/problem+json` |
| Testing | [testcontainers-go](https://golang.testcontainers.org) + `httptest` | Real Postgres, real HTTP, zero mocks |
| Tooling | Makefile + isolated `tools.mod` | sqlc/goose/golangci-lint stay out of the runtime dependency graph |

## Quickstart

```sh
cp .env.example .env
make dev
curl localhost:8080/healthz
```

`make dev` runs `docker compose up -d` (starts Postgres) and then `go run ./cmd/api`.
Config is read from the environment (see `.env.example` and
`internal/config/config.go`): `DATABASE_URL` (required), `HTTP_PORT` (default `8080`),
`LOG_LEVEL` (default `info`). The defaults in `.env.example`
(`postgres://grounded:grounded@localhost:5432/grounded?sslmode=disable`) match
`compose.yaml`'s `postgres` service (`POSTGRES_USER`/`POSTGRES_PASSWORD`/`POSTGRES_DB` all
`grounded`), so `cp .env.example .env` works with no edits.

The database has no tables yet at this point — apply migrations before exercising the
`device` endpoints:

```sh
make migrate-up
```

## Project structure

```
cmd/api/main.go                 entrypoint: config → logger → app.New → serve → graceful shutdown
internal/app/app.go              manual wiring: builds the pool, each domain's repo/service/handler, mounts routes
internal/apperror/               the Kind-based error type every layer returns
internal/platform/httpx/         Bind[T] (request parsing) + OK/Created/NoContent/Paginated response helpers
internal/platform/httpserver/    gin engine + middleware stack (recovery, request-id, logging, error → problem+json)
internal/platform/postgres/      postgres.go (NewPool) + db/ (sqlc-generated, do not hand-edit)
internal/device/                 the exemplar domain slice: device.go, repository.go, service.go, handler.go
internal/health/                 /healthz and /readyz, no domain logic
internal/apptest/                the sole test seam: testcontainers Postgres + goose + real app.New + httptest
internal/config/                 env-based config
migrations/                      goose SQL migrations
queries/                         sqlc source queries
sqlc.yaml, tools.mod / tools.sum, .golangci.yml, compose.yaml, Dockerfile, .github/workflows/ci.yml
```

### Routes

| Method | Path | Handler |
|---|---|---|
| POST | `/api/v1/devices` | `device.Handler.create` |
| GET | `/api/v1/devices` | `device.Handler.list` (paginated) |
| GET | `/api/v1/devices/:id` | `device.Handler.get` |
| PUT | `/api/v1/devices/:id` | `device.Handler.update` |
| DELETE | `/api/v1/devices/:id` | `device.Handler.delete` |
| GET | `/healthz` | `health.Handler.liveness` |
| GET | `/readyz` | `health.Handler.readiness` (pings Postgres) |

`/healthz` and `/readyz` are mounted at the engine root, not under `/api/v1`:
`internal/app/app.go` calls `healthHandler.Register(&engine.RouterGroup)`. The `&` matters
— `gin.Engine` embeds `RouterGroup` by value, so a `Register(rg *gin.RouterGroup)` method
needs the address of the embedded field; passing the engine itself won't compile.

## Adding a new domain

Follow `internal/device/` as the template. Concretely, to add e.g. a `session` domain:

1. Copy the four files — `internal/device/{device.go,repository.go,service.go,handler.go}`
   → `internal/session/{session.go,repository.go,service.go,handler.go}` — and rename
   `package device` → `package session`, `Device` → `Session`, etc.
2. Write `migrations/0000N_create_sessions.sql` (goose `-- +goose Up` / `-- +goose Down`,
   following `migrations/00001_create_devices.sql`'s shape) and `queries/session.sql`
   (following `queries/device.sql`'s `-- name: X :one/:many/:exec` shape).
3. Run `make generate` — sqlc regenerates `internal/platform/postgres/db` from the new
   schema and queries. Never hand-edit that package.
4. Wire it into `internal/app/app.go` the same way `device` is wired:
   ```go
   sessionRepo := session.NewRepository(pool)
   sessionSvc := session.NewService(sessionRepo)
   sessionHandler := session.NewHandler(sessionSvc)
   sessionHandler.Register(v1.Group("/sessions"))
   ```
5. Copy `internal/device/device_test.go`'s shape into `internal/session/session_test.go`,
   driving it through `apptest.New(t)` the same way — no mocks, real HTTP, real Postgres.

## Migrations & the pre-deploy contract

Migrations are goose-managed SQL files in `migrations/`, versioned and applied **before**
the API deploys — never from inside the running binary. `make migrate-up` /
`make migrate-down` / `make migrate-status` each wrap
`go tool -modfile=tools.mod goose -dir migrations postgres "$GOOSE_DBSTRING" up|down|status`,
reading `GOOSE_DBSTRING` from `.env` (the `Makefile` does `-include .env` + `export`). The
one exception is `internal/apptest`, which runs goose programmatically against an
ephemeral testcontainer — that's test setup, not a production migration path.

## Testing

```sh
make test
```

runs `go test ./...`. Everything under `internal/device` goes through
`internal/apptest`: `apptest.New(t)` spins up a real `postgres:17` testcontainer, applies
migrations with goose, builds the fully-wired app via `app.New`, and serves it with
`httptest.NewServer` — tests drive it over real HTTP with **no mocks anywhere in the
repo**, a locked design decision rather than a shortcut. Pure logic without I/O
(`apperror`, `httpx.Bind`'s validation translation, the error middleware's `Kind` → status
table) gets plain table-driven unit tests instead
(`internal/apperror/apperror_test.go`, `internal/platform/httpx/bind_test.go`,
`internal/platform/httpserver/errors_test.go`). Docker must be running locally for
`make test` to pass.

## Deploy

`Dockerfile` is a two-stage build: `golang:1.26.3` compiles a static binary
(`CGO_ENABLED=0 GOOS=linux go build -o /bin/api ./cmd/api`), which is copied into
`gcr.io/distroless/static-debian12:nonroot` and run as `ENTRYPOINT ["/api"]` — no shell, no
package manager, non-root in the final image.

Run migrations before starting a new deploy (`make migrate-up`, or the equivalent goose
invocation against the target database) — the app itself never migrates on boot.

## Using this as a template

This repo is meant to be cloned and built on top of. To start a new project from it:

1. Before deleting anything, read through `device` once —
   `internal/device/{device.go,repository.go,service.go,handler.go}` plus
   `internal/device/device_test.go` is the reference for what your first real domain
   should look like (see "Adding a new domain" above).
2. Delete `internal/device/`, its migration (`migrations/00001_create_devices.sql`), and
   its query file (`queries/device.sql`).
3. Edit `internal/app/app.go` to remove the now-dangling `device` references: the
   `"github.com/youssef-hsn/Grounded/internal/device"` import, the
   `deviceRepo := device.NewRepository(pool)` / `deviceSvc := device.NewService(deviceRepo)`
   / `deviceHandler := device.NewHandler(deviceSvc)` lines, and the
   `deviceHandler.Register(v1.Group("/devices"))` call. `internal/app/app.go` imports
   `internal/device` directly and instantiates it, so deleting the package without this
   step leaves `go build ./...` failing on an unresolved import — this is the one file
   that has to change alongside the deletions in step 2, not just be "kept as-is". Leave
   `v1 := engine.Group("/api/v1")` itself in place — it's the versioned route group, not a
   `device`-specific line — but do this step together with wiring in your first real
   domain (see "Adding a new domain" above, step 4:
   `sessionHandler.Register(v1.Group("/sessions"))`), not as a standalone commit: with the
   four `device` lines gone and nothing yet registered on `v1`, the file won't build on its
   own (`declared and not used: v1`) until some domain's handler actually calls
   `v1.Group(...)`.
4. Keep everything else in the repo as-is: the wiring *pattern* in `internal/app/app.go`
   (config → pool → per-domain repo/service/handler → mount routes) stays even though the
   `device`-specific lines inside it are gone. That includes `internal/platform/*`,
   `internal/apptest`, `internal/health`, `internal/config`, `sqlc.yaml`,
   `.golangci.yml`, `.env.example`, `compose.yaml`, `Dockerfile`,
   `.github/workflows/ci.yml`, `Makefile`, `go.mod`/`go.sum`, `tools.mod`/`tools.sum`, and
   `LICENSE`.

## CI

`.github/workflows/ci.yml` runs on every push and pull request to `main`: checkout →
`actions/setup-go` → `make lint` → `sqlc diff` (fails the build if
`internal/platform/postgres/db` has drifted from `queries/`/`migrations/`) →
`go build ./...` → `go test ./...`.

See also: [`AGENTS.md`](./AGENTS.md) for the coding conventions this repo follows.
