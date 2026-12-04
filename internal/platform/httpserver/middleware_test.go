package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDMiddleware_GeneratesWhenAbsent(t *testing.T) {
	engine := gin.New()
	engine.Use(requestIDMiddleware())
	var seenInContext, seenInGinContext string
	engine.GET("/test", func(c *gin.Context) {
		seenInContext = RequestIDFromContext(c.Request.Context())
		seenInGinContext = requestIDFromGinContext(c)
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	headerID := rec.Header().Get(RequestIDHeader)
	if headerID == "" {
		t.Fatal("expected X-Request-ID response header to be set")
	}
	if seenInContext != headerID {
		t.Errorf("context request ID = %q, want %q", seenInContext, headerID)
	}
	if seenInGinContext != headerID {
		t.Errorf("gin context request ID = %q, want %q", seenInGinContext, headerID)
	}
}

func TestRequestIDMiddleware_PropagatesIncomingHeader(t *testing.T) {
	engine := gin.New()
	engine.Use(requestIDMiddleware())
	engine.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set(RequestIDHeader, "client-supplied-id")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if got := rec.Header().Get(RequestIDHeader); got != "client-supplied-id" {
		t.Errorf("X-Request-ID = %q, want %q (propagated from request)", got, "client-supplied-id")
	}
}

func TestRequestIDMiddleware_GeneratesUniqueIDs(t *testing.T) {
	engine := gin.New()
	engine.Use(requestIDMiddleware())
	engine.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	seen := map[string]bool{}
	for range 5 {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		id := rec.Header().Get(RequestIDHeader)
		if seen[id] {
			t.Fatalf("duplicate request ID generated: %q", id)
		}
		seen[id] = true
	}
}

func TestLoggingMiddleware_LogsStatusMethodPathRequestID(t *testing.T) {
	logger, buf := newTestLogger()
	engine := gin.New()
	engine.Use(requestIDMiddleware(), loggingMiddleware(logger))
	engine.GET("/widgets", func(c *gin.Context) {
		c.Status(http.StatusCreated)
	})

	req := httptest.NewRequest(http.MethodGet, "/widgets", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	logLine := buf.String()
	for _, want := range []string{"method=GET", "path=/widgets", "status=201", "request_id="} {
		if !strings.Contains(logLine, want) {
			t.Errorf("log line missing %q, got: %s", want, logLine)
		}
	}
}

func TestLoggingMiddleware_ServerErrorLogsAtErrorLevel(t *testing.T) {
	logger, buf := newTestLogger()
	engine := gin.New()
	engine.Use(requestIDMiddleware(), loggingMiddleware(logger))
	engine.GET("/fail", func(c *gin.Context) {
		c.Status(http.StatusInternalServerError)
	})

	req := httptest.NewRequest(http.MethodGet, "/fail", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	logLine := buf.String()
	if !strings.Contains(logLine, "level=ERROR") {
		t.Errorf("expected level=ERROR for 5xx response, got: %s", logLine)
	}
}

func TestRecoveryMiddleware_PanicProducesProblemJSON(t *testing.T) {
	logger, buf := newTestLogger()
	engine := gin.New()
	engine.Use(recoveryMiddleware(logger))
	engine.GET("/panic", func(_ *gin.Context) {
		panic("something exploded")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	rec := httptest.NewRecorder()

	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic escaped recovery middleware: %v", r)
			}
		}()
		engine.ServeHTTP(rec, req)
	}()

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}

	body := rec.Body.String()
	if strings.Contains(body, "<html") || strings.Contains(body, "<!DOCTYPE") {
		t.Fatalf("gin default HTML panic page leaked through: %s", body)
	}
	if strings.Contains(body, "something exploded") {
		t.Fatalf("panic message leaked into response body: %s", body)
	}
	if !strings.Contains(body, `"type":"/errors/internal"`) {
		t.Errorf("expected Internal problem body, got: %s", body)
	}

	if !strings.Contains(buf.String(), "something exploded") {
		t.Errorf("expected panic value to be logged server-side, log was: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "level=ERROR") {
		t.Errorf("expected panic to be logged at ERROR level, log was: %s", buf.String())
	}
}

func TestRecoveryMiddleware_NoPanicPassesThrough(t *testing.T) {
	logger, _ := newTestLogger()
	engine := gin.New()
	engine.Use(recoveryMiddleware(logger))
	engine.GET("/ok", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}
