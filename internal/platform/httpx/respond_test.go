package httpx_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/youssef-hsn/Grounded/internal/platform/httpx"
)

func TestOK(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	httpx.OK(c, map[string]string{"id": "abc"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if body.Data["id"] != "abc" {
		t.Errorf(`data.id = %q, want "abc"`, body.Data["id"])
	}
}

func TestCreated(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	httpx.Created(c, map[string]string{"id": "abc"})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}

	var body struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if body.Data["id"] != "abc" {
		t.Errorf(`data.id = %q, want "abc"`, body.Data["id"])
	}
}

func TestNoContent(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	httpx.NoContent(c)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
}

func TestPaginated(t *testing.T) {
	tests := []struct {
		name           string
		page, pageSize int
		total          int
		wantTotalPages int
	}{
		{"exact multiple", 1, 20, 20, 1},
		{"needs ceiling", 1, 20, 21, 2},
		{"zero total", 1, 20, 0, 0},
		{"single item single page", 1, 20, 1, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)

			httpx.Paginated(c, []string{"a", "b"}, tt.page, tt.pageSize, tt.total)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}

			var body struct {
				Data []string `json:"data"`
				Meta struct {
					Page       int `json:"page"`
					PageSize   int `json:"pageSize"`
					Total      int `json:"total"`
					TotalPages int `json:"totalPages"`
				} `json:"meta"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}

			if len(body.Data) != 2 {
				t.Errorf("len(data) = %d, want 2", len(body.Data))
			}
			if body.Meta.Page != tt.page {
				t.Errorf("meta.page = %d, want %d", body.Meta.Page, tt.page)
			}
			if body.Meta.PageSize != tt.pageSize {
				t.Errorf("meta.pageSize = %d, want %d", body.Meta.PageSize, tt.pageSize)
			}
			if body.Meta.Total != tt.total {
				t.Errorf("meta.total = %d, want %d", body.Meta.Total, tt.total)
			}
			if body.Meta.TotalPages != tt.wantTotalPages {
				t.Errorf("meta.totalPages = %d, want %d", body.Meta.TotalPages, tt.wantTotalPages)
			}
		})
	}
}
