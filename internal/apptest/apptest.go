package apptest

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	stdlog "log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the database/sql driver used by goose migrations
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tclog "github.com/testcontainers/testcontainers-go/log"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/youssef-hsn/Grounded/internal/app"
	"github.com/youssef-hsn/Grounded/internal/config"
)

func init() {
	gin.SetMode(gin.TestMode)
	tclog.SetDefault(stdlog.New(io.Discard, "", 0))
}

type Harness struct {
	t      *testing.T
	server *httptest.Server
	client *http.Client
}

type Response struct {
	Status int
	Header http.Header
	Body   []byte
	t      *testing.T
}

func New(t *testing.T) *Harness {
	t.Helper()

	ctx := context.Background()

	container, err := postgres.Run(ctx, "postgres:17",
		postgres.WithDatabase("grounded_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		),
	)
	if err != nil {
		t.Fatalf("apptest: start postgres container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("apptest: terminate container: %v", err)
		}
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("apptest: connection string: %v", err)
	}

	migrate(t, dsn)

	cfg := config.Config{
		HTTP: config.HTTPConfig{Port: 0},
		DB:   config.DBConfig{URL: dsn},
		Log:  config.LogConfig{Level: "error"},
	}

	a, err := app.New(ctx, cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("apptest: build app: %v", err)
	}
	t.Cleanup(a.Close)

	server := httptest.NewServer(a.Engine)
	t.Cleanup(server.Close)

	return &Harness{t: t, server: server, client: server.Client()}
}

func (h *Harness) Get(path string) *Response {
	return h.do(http.MethodGet, path, nil)
}

func (h *Harness) Post(path string, body any) *Response {
	return h.do(http.MethodPost, path, body)
}

func (h *Harness) Put(path string, body any) *Response {
	return h.do(http.MethodPut, path, body)
}

func (h *Harness) Delete(path string) *Response {
	return h.do(http.MethodDelete, path, nil)
}

func (h *Harness) do(method, path string, body any) *Response {
	h.t.Helper()

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			h.t.Fatalf("apptest: marshal %s %s body: %v", method, path, err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, h.server.URL+path, reader)
	if err != nil {
		h.t.Fatalf("apptest: build %s %s request: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := h.client.Do(req)
	if err != nil {
		h.t.Fatalf("apptest: %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatalf("apptest: read %s %s response: %v", method, path, err)
	}

	return &Response{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: raw, t: h.t}
}

func (r *Response) Decode(v any) {
	r.t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		r.t.Fatalf("apptest: decode response body: %v (body: %s)", err, r.Body)
	}
}

func migrate(t *testing.T, dsn string) {
	t.Helper()

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("apptest: open migration db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migrationsDir()))
	if err != nil {
		t.Fatalf("apptest: build goose provider: %v", err)
	}

	if _, err := provider.Up(context.Background()); err != nil {
		t.Fatalf("apptest: apply migrations: %v", err)
	}
}

func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "migrations")
}
