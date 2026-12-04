package httpx_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/youssef-hsn/Grounded/internal/apperror"
	"github.com/youssef-hsn/Grounded/internal/platform/httpx"
)

type createDeviceRequest struct {
	Name string `json:"name" binding:"required"`
}

type updateProfileRequest struct {
	EmailAddr string `json:"email_address" binding:"required,email"`
}

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func newBindTestContext(body string) *gin.Context {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c
}

func TestBind_ValidBody(t *testing.T) {
	c := newBindTestContext(`{"name":"sensor-1"}`)

	got, ok := httpx.Bind[createDeviceRequest](c)

	if !ok {
		t.Fatalf("ok = false, want true")
	}
	if got.Name != "sensor-1" {
		t.Errorf("Name = %q, want %q", got.Name, "sensor-1")
	}
	if len(c.Errors) != 0 {
		t.Errorf("c.Errors = %v, want empty", c.Errors)
	}
}

func TestBind_MissingRequiredField(t *testing.T) {
	c := newBindTestContext(`{}`)

	got, ok := httpx.Bind[createDeviceRequest](c)

	if ok {
		t.Fatalf("ok = true, want false")
	}
	if got != (createDeviceRequest{}) {
		t.Errorf("got = %+v, want zero value", got)
	}
	if len(c.Errors) != 1 {
		t.Fatalf("len(c.Errors) = %d, want 1", len(c.Errors))
	}

	var appErr *apperror.Error
	if !errors.As(c.Errors[0].Err, &appErr) {
		t.Fatalf("queued error is not *apperror.Error: %v", c.Errors[0].Err)
	}
	if appErr.Kind != apperror.Invalid {
		t.Errorf("Kind = %v, want Invalid", appErr.Kind)
	}
	if len(appErr.Fields) != 1 {
		t.Fatalf("len(Fields) = %d, want 1", len(appErr.Fields))
	}
	if appErr.Fields[0].Field != "name" {
		t.Errorf("Fields[0].Field = %q, want %q", appErr.Fields[0].Field, "name")
	}
	if appErr.Fields[0].Message != "name is required" {
		t.Errorf("Fields[0].Message = %q, want %q", appErr.Fields[0].Message, "name is required")
	}
}

func TestBind_FieldNameUsesJSONTagNotGoFieldName(t *testing.T) {
	c := newBindTestContext(`{"email_address":"not-an-email"}`)

	_, ok := httpx.Bind[updateProfileRequest](c)

	if ok {
		t.Fatalf("ok = true, want false")
	}
	if len(c.Errors) != 1 {
		t.Fatalf("len(c.Errors) = %d, want 1", len(c.Errors))
	}

	var appErr *apperror.Error
	if !errors.As(c.Errors[0].Err, &appErr) {
		t.Fatalf("queued error is not *apperror.Error: %v", c.Errors[0].Err)
	}
	if len(appErr.Fields) != 1 {
		t.Fatalf("len(Fields) = %d, want 1", len(appErr.Fields))
	}
	if appErr.Fields[0].Field != "email_address" {
		t.Errorf("Fields[0].Field = %q, want %q (the JSON tag, not the Go field name %q or its lowercased form)",
			appErr.Fields[0].Field, "email_address", "EmailAddr")
	}
	if appErr.Fields[0].Message == "" {
		t.Errorf("Fields[0].Message is empty, want a human-readable message")
	}
}

func TestBind_MalformedJSON(t *testing.T) {
	c := newBindTestContext(`{"name":`)

	got, ok := httpx.Bind[createDeviceRequest](c)

	if ok {
		t.Fatalf("ok = true, want false")
	}
	if got != (createDeviceRequest{}) {
		t.Errorf("got = %+v, want zero value", got)
	}
	if len(c.Errors) != 1 {
		t.Fatalf("len(c.Errors) = %d, want 1", len(c.Errors))
	}

	var appErr *apperror.Error
	if !errors.As(c.Errors[0].Err, &appErr) {
		t.Fatalf("queued error is not *apperror.Error: %v", c.Errors[0].Err)
	}
	if appErr.Kind != apperror.Invalid {
		t.Errorf("Kind = %v, want Invalid", appErr.Kind)
	}
	if appErr.Fields != nil {
		t.Errorf("Fields = %v, want nil", appErr.Fields)
	}
	if appErr.Message == "" {
		t.Errorf("Message is empty, want the raw parse error")
	}
}
