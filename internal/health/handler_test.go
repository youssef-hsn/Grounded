package health_test

import (
	"net/http"
	"testing"

	"github.com/youssef-hsn/Grounded/internal/apptest"
)

type statusBody struct {
	Status string `json:"status"`
}

func TestHealthEndpoints(t *testing.T) {
	h := apptest.New(t)

	t.Run("healthz returns 200 ok", func(t *testing.T) {
		resp := h.Get("/healthz")
		if resp.Status != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", resp.Status, http.StatusOK, resp.Body)
		}
		var body statusBody
		resp.Decode(&body)
		if body.Status != "ok" {
			t.Fatalf("status = %q, want %q", body.Status, "ok")
		}
	})

	t.Run("readyz returns 200 ok against live database", func(t *testing.T) {
		resp := h.Get("/readyz")
		if resp.Status != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", resp.Status, http.StatusOK, resp.Body)
		}
		var body statusBody
		resp.Decode(&body)
		if body.Status != "ok" {
			t.Fatalf("status = %q, want %q", body.Status, "ok")
		}
	})
}
