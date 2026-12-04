# AGENTS.md

This file translates the project's global coding rules (`~/.claude/CLAUDE.md` and
`~/.claude/rules/*.md`) into concrete Go idiom, grounded in the code that actually exists
in this repo. If you're looking for what Grounded *is* and how to run it, read
`README.md` first — this file is about how to write code inside it.

## Architecture: one-way layered flow

```
router → handler → service → repository → sqlc Queries → pgxpool
```

`cmd/api/main.go` builds config and a logger, then calls `app.New` (`internal/app/app.go`),
which wires the `device` slice with concrete constructors:

```go
deviceRepo := device.NewRepository(pool)
deviceSvc := device.NewService(deviceRepo)
deviceHandler := device.NewHandler(deviceSvc)
```

and mounts routes: `v1 := engine.Group("/api/v1"); deviceHandler.Register(v1.Group("/devices"))`.

The flow is one-way and grep-verifiable: the only package that imports
`internal/platform/postgres/db` or `jackc/pgx` directly is `internal/device/repository.go`
(plus `internal/health/handler.go`, which pings the pool directly since it has no domain
logic to hide, and `internal/app/app.go` / `internal/apptest/apptest.go`, which own the
wiring). `internal/platform/httpx` and `internal/platform/httpserver` import only
`internal/apperror` — a leaf, dependency-free vocabulary package every layer may depend on.
Nothing imports back up the stack.

**Deep modules, no interfaces where none are earned.** `internal/device.Repository`
exposes five methods (`Create`/`Get`/`List`/`Update`/`Delete`) and hides everything behind
them: sqlc's generated `db.Device` row shape, `pgtype.UUID` ↔ `uuid.UUID` conversion
(`toDomain`/`toPgUUID` in `repository.go`), and Postgres driver error translation
(`mapError`). The service and handler never see a `pgtype.UUID` or a `db.Device`. Wiring in
`internal/app/app.go` passes concrete struct pointers (`*device.Repository`,
`*device.Service`) — not interfaces. Grep confirms this is true everywhere: the only
`type X interface` declarations in the whole tree are `db.DBTX` and `db.Querier` in the
sqlc-generated `internal/platform/postgres/db` package; no hand-written package declares
one. Don't add a `Repository`/`Service` interface pair "for testability" — `internal/apptest`
is the seam that replaces that need (see Testing below).

- **Don't**: import `internal/platform/postgres/db` or `jackc/pgx` from a handler or
  service.
- **Do**: only a repository (e.g. `internal/device/repository.go`) may import them.

## Naming (Go)

- **Package-per-domain, no stutter.** `package device` exports `Repository`, `Service`,
  `Handler`, `Device` — called as `device.NewRepository`, `device.Device`, never
  `device.DeviceRepository`. Same pattern in `package health` (`health.NewHandler`) and
  `package apperror` (`apperror.New`, not `apperror.NewApperror`).
- **Exported constructors are `NewX`** (or bare `New` inside a single-type package):
  `device.NewRepository`, `device.NewService`, `device.NewHandler`, `health.NewHandler`,
  `postgres.NewPool` (`internal/platform/postgres/postgres.go`), `app.New`
  (`internal/app/app.go`), `httpserver.New` (`internal/platform/httpserver/server.go`),
  `apperror.New`/`apperror.Wrap`.
- **`is`/`has`/`can` booleans.** The closest instance in this codebase is
  `httpx.Bind[T](c) (T, bool)` (`internal/platform/httpx/bind.go`), used as
  `req, ok := httpx.Bind[createDeviceReq](c); if !ok { return }` in every write handler in
  `internal/device/handler.go` — Go's own comma-ok idiom for a transient guard. When you
  name a persistent boolean field or exported predicate (not a comma-ok return), follow
  the `is`/`has`/`can` convention — e.g. a future `IsActive bool` on `Device`, or
  `(*apperror.Error).HasFields() bool` if that type grows one.
- **`UPPER_SNAKE` → Go `const` blocks.** The global rule's *intent* — group related magic
  values, name them — carries over; the literal casing does not. Go constants are
  MixedCaps/camelCase, never `SCREAMING_SNAKE`. See `internal/device/handler.go`:
  ```go
  const (
      defaultPage     = 1
      defaultPageSize = 20
      maxPageSize     = 100
  )
  ```
  and `internal/platform/httpserver/server.go`:
  ```go
  const (
      shutdownTimeout   = 10 * time.Second
      readHeaderTimeout = 5 * time.Second
  )
  ```
- **Files: `snake` is the Go norm.** In practice that means short, lowercase, single-word
  filenames scoped by directory/package rather than qualified with the domain name:
  `internal/device/{device,repository,service,handler}.go`, not `deviceRepository.go` or
  `device_repository.go`. The global camelCase-filename rule is TypeScript-specific and
  does not apply here. Where Go itself needs an underscore, it's tooling convention, not a
  hand-chosen split: `apperror_test.go`, `bind_test.go` use Go's own `_test.go` suffix.

## No comments

Names and small functions carry meaning. Verified across the repo: outside generated code
(`internal/platform/postgres/db/*`, which is off-limits anyway — see Data below) and test
files, there is exactly **one** inline comment, and it earns its place —
`internal/device/repository.go`, above `offset`:

```go
// A page far past the end yields an offset beyond int32; clamp it so the query returns empty rather than overflowing to a negative offset.
func offset(params ListParams) int32 {
```

That's a genuine *why* (an integer-overflow edge case), not a restatement of what the code
does. One more, in `internal/apptest/apptest.go`, explains a blank import that would
otherwise look dead:

```go
_ "github.com/jackc/pgx/v5/stdlib" // registers the database/sql driver used by goose migrations
```

Everything else — `apperror.go`, `bind.go`, `respond.go`, `middleware.go`, `errors.go`,
every file in `internal/device` — ships with zero comments; function names like `mapError`,
`toDomain`, `translateBindError`, and `writeProblem` do the explaining instead.

- **Don't** add a comment restating a signature (`// NewService constructs a Service`).
- **Do** add one only when the code cannot express the reason — a workaround, an overflow,
  a spec quirk.

## Guard clauses over nesting

Every method in `internal/device/handler.go` is a flat sequence of guard clauses with the
happy path last:

```go
func (h *Handler) get(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		_ = c.Error(err)
		return
	}

	device, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.OK(c, toResponse(device))
}
```

No handler nests more than one level deep. `postgres.NewPool`
(`internal/platform/postgres/postgres.go`) is the same shape in miniature: build the pool,
guard-return on error, ping, guard-return on error, return the happy-path value last.

## Validate at the boundary once

`internal/platform/httpx/bind.go`'s `Bind[T any](c *gin.Context) (T, bool)` is the single
parse point for request bodies: `ShouldBindJSON` into `T`, translate validator errors into
`apperror.Invalid` with field-level detail (`translateBindError`, `fieldErrorMessage`), and
everything downstream is trusted, un-revalidated data. `internal/device/handler.go`'s
`create`/`update` handlers call `httpx.Bind[createDeviceReq](c)` exactly once and never
re-check `req.Name` afterward — the `binding:"required"` tag on `createDeviceReq.Name` is
the only place that rule is expressed.

- **Don't** re-validate request fields inside a service or repository.
- **Do** add a validator tag to the request struct (`createDeviceReq`/`updateDeviceReq` in
  `handler.go`) so `Bind` catches it at the edge.

## Errors

Every failure that crosses a layer boundary is an `*apperror.Error` with a `Kind`
(`internal/apperror/apperror.go`: `Internal`, `NotFound`, `Invalid`, `Conflict`,
`Unauthorized`).

Handlers never format error JSON — every method in `internal/device/handler.go` does
exactly `_ = c.Error(err); return` and lets `internal/platform/httpserver/errors.go`'s
`errorMiddleware` do the mapping. The `Kind` → (status, title, type) table lives in exactly
one place, `problemMappings` in `errors.go`:

| Kind | Status | Title | type |
|---|---|---|---|
| `NotFound` | 404 | Not Found | `/errors/not-found` |
| `Invalid` | 422 | Unprocessable Entity | `/errors/invalid` |
| `Conflict` | 409 | Conflict | `/errors/conflict` |
| `Unauthorized` | 401 | Unauthorized | `/errors/unauthorized` |
| `Internal` | 500 | Internal Server Error | `/errors/internal` |

Repositories translate driver errors instead of leaking them.
`internal/device/repository.go`'s `mapError` turns `pgx.ErrNoRows` into
`apperror.NotFound` and a Postgres `23505` (unique violation, matched via
`pgconn.PgError.Code`) into `apperror.Conflict`; anything else becomes
`apperror.Wrap(apperror.Internal, action, err)` — wrapped, never swallowed, never leaked to
the client (see `internal/platform/httpserver/errors_test.go`'s
`TestErrorMiddleware_NonAppError_IsInternal` and
`TestErrorMiddleware_AppErrorInternalKind_ShowsMessageHidesCause`, which assert the raw
driver message never reaches the response body but is still logged server-side).

Wrap with `%w` when adding non-domain context outside `apperror`:

```go
return nil, fmt.Errorf("app: build postgres pool: %w", err)          // internal/app/app.go
return nil, fmt.Errorf("postgres: create pool: %w", err)             // internal/platform/postgres/postgres.go
```

`apperror.Error` itself implements `Unwrap() error`, so `errors.As`/`errors.Is` see through
an `*apperror.Error` even after it's been wrapped again by `fmt.Errorf` — exercised by
`internal/apperror/apperror_test.go`'s `TestErrorsAs_RecoversThroughWrappedChain` and
`TestErrorsIs_MatchesSentinelThroughWrappedChain`.

## Data

Add or change a query: edit `queries/*.sql` (e.g. `queries/device.sql`) and/or
`migrations/*.sql`, then run `make generate` (`go tool -modfile=tools.mod sqlc generate`).
`sqlc.yaml` points it at `schema: migrations`, `queries: queries`,
`out: internal/platform/postgres/db`.

**Never hand-edit `internal/platform/postgres/db`.** Every file there opens with
`// Code generated by sqlc. DO NOT EDIT.` (`db.go`, `models.go`, `querier.go`,
`device.sql.go`), and `.golangci.yml` excludes that whole path from both linting and
formatting for the same reason. CI enforces this: the `sqlc diff` step in
`.github/workflows/ci.yml` fails the build if the generated package drifts from
`queries/`/`migrations/`.

Repositories translate driver errors — see Errors above; that's the one thing sqlc's
generated `Queries` don't do for you.

## Testing

The only test seam is `internal/apptest` (`internal/apptest/apptest.go`). `apptest.New(t)`:

1. Starts a real `postgres:17` testcontainer.
2. Applies migrations programmatically with goose (`goose.NewProvider` + `provider.Up`,
   pointed at the real `migrations/` directory via `migrationsDir()`).
3. Builds a fully-wired app via the real `app.New`.
4. Serves it with `httptest.NewServer`.

Tests drive it over real HTTP: `internal/device/device_test.go`'s `TestDeviceLifecycle`,
`TestDeviceErrors`, and `TestDeviceListPagination` call `h.Post`/`h.Get`/`h.Put`/`h.Delete`
and assert on status codes and decoded JSON, including the `application/problem+json`
error shape.

**Zero mocks anywhere in this repo.** This is a locked design decision, not a shortcut or a
"minimize mocking" preference — the plan that produced this scaffold states the testing
strategy is deliberately black-box, with `internal/apptest` as the only seam. Don't add
`gomock`, a testify mock, or a hand-rolled interface fake for `Repository` or `Service`. To
exercise a new domain end-to-end, follow `device_test.go`'s shape against `apptest`.

Pure, I/O-free logic gets plain table-driven unit tests instead:
`internal/apperror/apperror_test.go`, `internal/platform/httpx/bind_test.go`, and
`internal/platform/httpserver/errors_test.go` (`TestErrorMiddleware_KindTable` covers the
`Kind` → status table) all run in isolation with no container.

## Migrations

goose-managed, versioned SQL files in `migrations/` (currently
`migrations/00001_create_devices.sql`, with `-- +goose Up` / `-- +goose Down` blocks).
Applied via `make migrate-up` / `make migrate-down` / `make migrate-status`, each a thin
wrapper around `go tool -modfile=tools.mod goose -dir migrations postgres "$GOOSE_DBSTRING"
up|down|status`.

Migrations run **before deploy, from the CLI — never from the app.** Neither
`internal/app/app.go` nor `cmd/api/main.go` calls goose. The only in-process goose
invocation anywhere in the repo is `apptest.go`'s `migrate()` helper, and that exists
solely to prepare an ephemeral testcontainer database for tests — not a production
migration path.

## Dependencies

Installed by command, never hand-typed. Runtime dependencies go in `go.mod` via `go get`
(e.g. `go get github.com/gin-gonic/gin`). The three CLI tools this project needs — sqlc,
goose, golangci-lint — live in an isolated `tools.mod`/`tools.sum` at the repo root, added
via `go get -tool -modfile=tools.mod <module>@<version>` (Go 1.24+'s tool-directive
mechanism) and invoked as `go tool -modfile=tools.mod <name> ...` from the repo root.
`tools.mod` stays separate specifically so golangci-lint's own dependency graph (~150
bundled linters) never touches the runtime `go.mod`.

Don't type a line into `go.mod`, `go.sum`, `tools.mod`, or `tools.sum` by hand.

## Structured logging

A single `*slog.Logger` is constructed once, in `cmd/api/main.go`, and injected
everywhere:

```go
var level slog.Level
if err := level.UnmarshalText([]byte(cfg.Log.Level)); err != nil {
	level = slog.LevelInfo
}
logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
```

It's threaded through `httpserver.New(logger)`, which hands it to `loggingMiddleware`,
`recoveryMiddleware`, and `errorMiddleware` (`internal/platform/httpserver/{server,
middleware,errors}.go`) — nothing reaches for `slog.Default()` or a package-level logger.

Log calls pass structured key-value pairs, never a formatted string:

```go
logger.Error("unhandled error", "err", err, "request_id", requestIDFromGinContext(c))                 // errors.go
logger.Info("request completed", "method", method, "path", path, "status", status, ...)                // middleware.go
```

There is no `fmt.Print`/`Println`/`Printf` anywhere in `internal/` or `cmd/`, with one
deliberate exception: `main.go`'s config-load failure
(`fmt.Fprintln(os.Stderr, "config: "+err.Error())`) happens *before* a logger exists to log
to, so it can't use `slog`.

## Commands

| Command | What it runs |
|---|---|
| `make dev` | `docker compose up -d` then `go run ./cmd/api` |
| `make test` | `go test ./...` |
| `make lint` | `go tool -modfile=tools.mod golangci-lint run` |
| `make generate` | `go tool -modfile=tools.mod sqlc generate` |
| `make migrate-up` | `go tool -modfile=tools.mod goose -dir migrations postgres "$GOOSE_DBSTRING" up` |
| `make migrate-down` | same, `down` |
| `make migrate-status` | same, `status` |
| `make compose-up` | `docker compose up -d` |
| `make compose-down` | `docker compose down` |
| `make build` | `go build -o bin/api ./cmd/api` |

The `Makefile` starts with `-include .env` and `export`, so every target above sees the
repo's `.env` — including `GOOSE_DBSTRING` for the `migrate-*` targets.

## Commits

Conventional Commits, always scoped: kebab-case scope, a capitalized sentence-style
subject after the colon — e.g. `feat(device): Add pagination to list endpoint`,
`fix(httpserver): Correct recovery middleware content type`. Keep commits small and
focused, one logical change each.
