package device_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/youssef-hsn/Grounded/internal/apptest"
)

const devicesPath = "/api/v1/devices"

type deviceData struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type deviceEnvelope struct {
	Data deviceData `json:"data"`
}

type deviceListEnvelope struct {
	Data []deviceData `json:"data"`
	Meta struct {
		Page       int `json:"page"`
		PageSize   int `json:"pageSize"`
		Total      int `json:"total"`
		TotalPages int `json:"totalPages"`
	} `json:"meta"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type problemBody struct {
	Type   string       `json:"type"`
	Title  string       `json:"title"`
	Status int          `json:"status"`
	Detail string       `json:"detail"`
	Errors []fieldError `json:"errors"`
}

func TestDeviceLifecycle(t *testing.T) {
	h := apptest.New(t)

	created := h.Post(devicesPath, map[string]string{"name": "lifecycle-alpha"})
	if created.Status != http.StatusCreated {
		t.Fatalf("create: status = %d, want %d (body: %s)", created.Status, http.StatusCreated, created.Body)
	}
	var createdBody deviceEnvelope
	created.Decode(&createdBody)
	if createdBody.Data.ID == "" {
		t.Fatalf("create: data.id is empty (body: %s)", created.Body)
	}
	if createdBody.Data.Name != "lifecycle-alpha" {
		t.Fatalf("create: data.name = %q, want %q", createdBody.Data.Name, "lifecycle-alpha")
	}

	id := createdBody.Data.ID
	devicePath := devicesPath + "/" + id

	got := h.Get(devicePath)
	if got.Status != http.StatusOK {
		t.Fatalf("get: status = %d, want %d (body: %s)", got.Status, http.StatusOK, got.Body)
	}
	var gotBody deviceEnvelope
	got.Decode(&gotBody)
	if gotBody.Data.ID != id {
		t.Fatalf("get: data.id = %q, want %q", gotBody.Data.ID, id)
	}
	if gotBody.Data.Name != "lifecycle-alpha" {
		t.Fatalf("get: data.name = %q, want %q", gotBody.Data.Name, "lifecycle-alpha")
	}

	updated := h.Put(devicePath, map[string]string{"name": "lifecycle-beta"})
	if updated.Status != http.StatusOK {
		t.Fatalf("update: status = %d, want %d (body: %s)", updated.Status, http.StatusOK, updated.Body)
	}
	var updatedBody deviceEnvelope
	updated.Decode(&updatedBody)
	if updatedBody.Data.ID != id {
		t.Fatalf("update: data.id = %q, want %q", updatedBody.Data.ID, id)
	}
	if updatedBody.Data.Name != "lifecycle-beta" {
		t.Fatalf("update: data.name = %q, want %q", updatedBody.Data.Name, "lifecycle-beta")
	}

	deleted := h.Delete(devicePath)
	if deleted.Status != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want %d (body: %s)", deleted.Status, http.StatusNoContent, deleted.Body)
	}
	if len(deleted.Body) != 0 {
		t.Fatalf("delete: body = %q, want empty", deleted.Body)
	}

	afterDelete := h.Get(devicePath)
	if afterDelete.Status != http.StatusNotFound {
		t.Fatalf("get after delete: status = %d, want %d (body: %s)", afterDelete.Status, http.StatusNotFound, afterDelete.Body)
	}
	assertProblem(t, afterDelete, "/errors/not-found")
}

func TestDeviceErrors(t *testing.T) {
	h := apptest.New(t)

	t.Run("get unknown id returns 404", func(t *testing.T) {
		resp := h.Get(devicesPath + "/3f2e1d4c-5b6a-4789-8c0d-1e2f3a4b5c6d")
		if resp.Status != http.StatusNotFound {
			t.Fatalf("status = %d, want %d (body: %s)", resp.Status, http.StatusNotFound, resp.Body)
		}
		assertProblem(t, resp, "/errors/not-found")
	})

	t.Run("create missing name returns 422", func(t *testing.T) {
		resp := h.Post(devicesPath, map[string]string{})
		if resp.Status != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want %d (body: %s)", resp.Status, http.StatusUnprocessableEntity, resp.Body)
		}
		problem := assertProblem(t, resp, "/errors/invalid")
		if !hasFieldError(problem.Errors, "name") {
			t.Fatalf("errors = %+v, want an entry with field %q", problem.Errors, "name")
		}
	})

	t.Run("create duplicate name returns 409", func(t *testing.T) {
		first := h.Post(devicesPath, map[string]string{"name": "duplicate-device"})
		if first.Status != http.StatusCreated {
			t.Fatalf("first create: status = %d, want %d (body: %s)", first.Status, http.StatusCreated, first.Body)
		}

		second := h.Post(devicesPath, map[string]string{"name": "duplicate-device"})
		if second.Status != http.StatusConflict {
			t.Fatalf("second create: status = %d, want %d (body: %s)", second.Status, http.StatusConflict, second.Body)
		}
		assertProblem(t, second, "/errors/conflict")
	})
}

func TestDeviceListPagination(t *testing.T) {
	h := apptest.New(t)

	const total = 25
	const pageSize = 20

	for i := range total {
		resp := h.Post(devicesPath, map[string]string{"name": fmt.Sprintf("page-device-%02d", i)})
		if resp.Status != http.StatusCreated {
			t.Fatalf("seed create %d: status = %d, want %d (body: %s)", i, resp.Status, http.StatusCreated, resp.Body)
		}
	}

	ids := map[string]struct{}{}

	firstPage := h.Get(fmt.Sprintf("%s?page=1&pageSize=%d", devicesPath, pageSize))
	if firstPage.Status != http.StatusOK {
		t.Fatalf("page 1: status = %d, want %d (body: %s)", firstPage.Status, http.StatusOK, firstPage.Body)
	}
	var firstBody deviceListEnvelope
	firstPage.Decode(&firstBody)
	if firstBody.Meta.Total != total {
		t.Fatalf("page 1: meta.total = %d, want %d", firstBody.Meta.Total, total)
	}
	if firstBody.Meta.TotalPages != 2 {
		t.Fatalf("page 1: meta.totalPages = %d, want 2", firstBody.Meta.TotalPages)
	}
	if firstBody.Meta.Page != 1 || firstBody.Meta.PageSize != pageSize {
		t.Fatalf("page 1: meta.page/pageSize = %d/%d, want 1/%d", firstBody.Meta.Page, firstBody.Meta.PageSize, pageSize)
	}
	if len(firstBody.Data) != pageSize {
		t.Fatalf("page 1: len(data) = %d, want %d", len(firstBody.Data), pageSize)
	}
	for _, d := range firstBody.Data {
		ids[d.ID] = struct{}{}
	}

	secondPage := h.Get(fmt.Sprintf("%s?page=2&pageSize=%d", devicesPath, pageSize))
	if secondPage.Status != http.StatusOK {
		t.Fatalf("page 2: status = %d, want %d (body: %s)", secondPage.Status, http.StatusOK, secondPage.Body)
	}
	var secondBody deviceListEnvelope
	secondPage.Decode(&secondBody)
	if secondBody.Meta.Total != total {
		t.Fatalf("page 2: meta.total = %d, want %d", secondBody.Meta.Total, total)
	}
	if secondBody.Meta.Page != 2 {
		t.Fatalf("page 2: meta.page = %d, want 2", secondBody.Meta.Page)
	}
	if len(secondBody.Data) != total-pageSize {
		t.Fatalf("page 2: len(data) = %d, want %d", len(secondBody.Data), total-pageSize)
	}
	for _, d := range secondBody.Data {
		ids[d.ID] = struct{}{}
	}

	if len(ids) != total {
		t.Fatalf("distinct ids across both pages = %d, want %d (pages overlap or drop rows)", len(ids), total)
	}
}

func assertProblem(t *testing.T, resp *apptest.Response, wantType string) problemBody {
	t.Helper()

	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content-type = %q, want %q (body: %s)", ct, "application/problem+json", resp.Body)
	}

	var problem problemBody
	resp.Decode(&problem)
	if problem.Type != wantType {
		t.Fatalf("problem.type = %q, want %q (body: %s)", problem.Type, wantType, resp.Body)
	}
	if problem.Status != resp.Status {
		t.Fatalf("problem.status = %d, want %d (matching HTTP status)", problem.Status, resp.Status)
	}
	return problem
}

func hasFieldError(fields []fieldError, name string) bool {
	for _, f := range fields {
		if f.Field == name {
			return true
		}
	}
	return false
}
