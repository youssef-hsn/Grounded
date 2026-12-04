package httpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/youssef-hsn/Grounded/internal/apperror"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func newErrorTestEngine(logger *slog.Logger) *gin.Engine {
	engine := gin.New()
	engine.Use(errorMiddleware(logger))
	return engine
}

type problemResponse struct {
	Type   string                 `json:"type"`
	Title  string                 `json:"title"`
	Status int                    `json:"status"`
	Detail string                 `json:"detail"`
	Errors []apperror.FieldError  `json:"errors"`
	Raw    map[string]interface{} `json:"-"`
}

func decodeProblem(t *testing.T, body []byte) problemResponse {
	t.Helper()
	var resp problemResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("failed to decode problem body: %v (body: %s)", err, body)
	}
	if err := json.Unmarshal(body, &resp.Raw); err != nil {
		t.Fatalf("failed to decode raw body: %v", err)
	}
	return resp
}

func TestErrorMiddleware_KindTable(t *testing.T) {
	tests := []struct {
		name       string
		kind       apperror.Kind
		wantStatus int
		wantTitle  string
		wantType   string
	}{
		{"NotFound", apperror.NotFound, http.StatusNotFound, "Not Found", "/errors/not-found"},
		{"Invalid", apperror.Invalid, http.StatusUnprocessableEntity, "Unprocessable Entity", "/errors/invalid"},
		{"Conflict", apperror.Conflict, http.StatusConflict, "Conflict", "/errors/conflict"},
		{"Unauthorized", apperror.Unauthorized, http.StatusUnauthorized, "Unauthorized", "/errors/unauthorized"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			logger, _ := newTestLogger()
			engine := newErrorTestEngine(logger)
			engine.GET("/test", func(c *gin.Context) {
				_ = c.Error(apperror.New(tc.kind, "some detail message"))
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("Content-Type = %q, want %q", ct, "application/problem+json")
			}

			resp := decodeProblem(t, rec.Body.Bytes())
			if resp.Type != tc.wantType {
				t.Errorf("type = %q, want %q", resp.Type, tc.wantType)
			}
			if resp.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", resp.Title, tc.wantTitle)
			}
			if resp.Status != tc.wantStatus {
				t.Errorf("body status = %d, want %d", resp.Status, tc.wantStatus)
			}
			if resp.Detail != "some detail message" {
				t.Errorf("detail = %q, want %q", resp.Detail, "some detail message")
			}
			if _, ok := resp.Raw["errors"]; ok {
				t.Errorf("expected 'errors' key absent from JSON, got: %s", rec.Body.String())
			}
		})
	}
}

func TestErrorMiddleware_InvalidWithFields(t *testing.T) {
	logger, _ := newTestLogger()
	engine := newErrorTestEngine(logger)
	engine.GET("/test", func(c *gin.Context) {
		appErr := apperror.New(apperror.Invalid, "validation failed").WithFields(
			apperror.FieldError{Field: "name", Message: "required"},
			apperror.FieldError{Field: "email", Message: "must be a valid email"},
		)
		_ = c.Error(appErr)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}

	body := rec.Body.String()
	if !strings.Contains(body, `"errors":[{"field":"name","message":"required"},{"field":"email","message":"must be a valid email"}]`) {
		t.Errorf("body does not contain expected errors array shape, got: %s", body)
	}

	resp := decodeProblem(t, rec.Body.Bytes())
	if len(resp.Errors) != 2 {
		t.Fatalf("len(Errors) = %d, want 2", len(resp.Errors))
	}
	if resp.Errors[0] != (apperror.FieldError{Field: "name", Message: "required"}) {
		t.Errorf("Errors[0] = %+v, want {name required}", resp.Errors[0])
	}
	if resp.Errors[1] != (apperror.FieldError{Field: "email", Message: "must be a valid email"}) {
		t.Errorf("Errors[1] = %+v, want {email must be a valid email}", resp.Errors[1])
	}
}

func TestErrorMiddleware_InvalidWithoutFields_OmitsErrorsKey(t *testing.T) {
	logger, _ := newTestLogger()
	engine := newErrorTestEngine(logger)
	engine.GET("/test", func(c *gin.Context) {
		_ = c.Error(apperror.New(apperror.Invalid, "malformed JSON"))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	body := rec.Body.Bytes()
	if strings.Contains(string(body), `"errors"`) {
		t.Errorf("expected no 'errors' key in body, got: %s", body)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if _, ok := raw["errors"]; ok {
		t.Errorf("expected 'errors' key absent, got: %s", body)
	}
}

func TestErrorMiddleware_NonAppError_IsInternal(t *testing.T) {
	logger, logBuf := newTestLogger()
	engine := newErrorTestEngine(logger)
	rawMessage := "boom: raw db connection string password=hunter2"
	engine.GET("/test", func(c *gin.Context) {
		_ = c.Error(errors.New(rawMessage))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want %q", ct, "application/problem+json")
	}

	body := rec.Body.String()
	if strings.Contains(body, rawMessage) || strings.Contains(body, "hunter2") {
		t.Fatalf("response body leaks raw error message: %s", body)
	}

	resp := decodeProblem(t, rec.Body.Bytes())
	if resp.Type != "/errors/internal" {
		t.Errorf("type = %q, want %q", resp.Type, "/errors/internal")
	}
	if resp.Title != "Internal Server Error" {
		t.Errorf("title = %q, want %q", resp.Title, "Internal Server Error")
	}
	if resp.Status != http.StatusInternalServerError {
		t.Errorf("body status = %d, want %d", resp.Status, http.StatusInternalServerError)
	}
	if resp.Detail == "" || strings.Contains(resp.Detail, "boom") {
		t.Errorf("detail should be a safe static message, got: %q", resp.Detail)
	}

	if !strings.Contains(logBuf.String(), rawMessage) {
		t.Errorf("expected raw error to be logged server-side, log was: %s", logBuf.String())
	}
}

func TestErrorMiddleware_AppErrorInternalKind_ShowsMessageHidesCause(t *testing.T) {
	logger, logBuf := newTestLogger()
	engine := newErrorTestEngine(logger)
	sensitiveCause := errors.New("pq: password authentication failed for user \"admin\"")
	engine.GET("/test", func(c *gin.Context) {
		_ = c.Error(apperror.Wrap(apperror.Internal, "failed to save device", sensitiveCause))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	body := rec.Body.String()
	if strings.Contains(body, "password authentication failed") {
		t.Fatalf("response body leaks wrapped cause: %s", body)
	}

	resp := decodeProblem(t, rec.Body.Bytes())
	if resp.Detail != "failed to save device" {
		t.Errorf("detail = %q, want %q (the caller-authored Message, not Error() with the cause appended)", resp.Detail, "failed to save device")
	}

	if !strings.Contains(logBuf.String(), "password authentication failed") {
		t.Errorf("expected full cause to be logged server-side, log was: %s", logBuf.String())
	}
}

func TestErrorMiddleware_InternalNoCause_KeepsAuthoredMessage(t *testing.T) {
	logger, _ := newTestLogger()
	engine := newErrorTestEngine(logger)
	engine.GET("/test", func(c *gin.Context) {
		_ = c.Error(apperror.New(apperror.Internal, "safe message"))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	resp := decodeProblem(t, rec.Body.Bytes())
	if resp.Detail != "safe message" {
		t.Errorf("detail = %q, want %q (authored message must not be discarded for the generic static string)", resp.Detail, "safe message")
	}
}

func TestErrorMiddleware_ConflictWithWrappedCause_DoesNotLeakCause(t *testing.T) {
	logger, _ := newTestLogger()
	engine := newErrorTestEngine(logger)
	driverErr := errors.New(`duplicate key value violates unique constraint "devices_name_key"`)
	engine.GET("/test", func(c *gin.Context) {
		_ = c.Error(apperror.Wrap(apperror.Conflict, "device name already exists", driverErr))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}

	body := rec.Body.String()
	if strings.Contains(body, "duplicate key value") || strings.Contains(body, "devices_name_key") {
		t.Fatalf("response body leaks wrapped driver error: %s", body)
	}

	resp := decodeProblem(t, rec.Body.Bytes())
	if resp.Detail != "device name already exists" {
		t.Errorf("detail = %q, want %q", resp.Detail, "device name already exists")
	}
}

func TestErrorMiddleware_NoError_NoOp(t *testing.T) {
	logger, _ := newTestLogger()
	engine := newErrorTestEngine(logger)
	engine.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusTeapot, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusTeapot {
		t.Errorf("status = %d, want %d (middleware should no-op)", rec.Code, http.StatusTeapot)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want to contain application/json (untouched by error middleware)", ct)
	}
}

func TestErrorMiddleware_UnknownKind_FallsBackToInternal(t *testing.T) {
	logger, _ := newTestLogger()
	engine := newErrorTestEngine(logger)
	engine.GET("/test", func(c *gin.Context) {
		_ = c.Error(apperror.New(apperror.Kind(999), "mystery kind"))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}
