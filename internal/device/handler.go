package device

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/youssef-hsn/Grounded/internal/apperror"
	"github.com/youssef-hsn/Grounded/internal/platform/httpx"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.POST("", h.create)
	rg.GET("", h.list)
	rg.GET("/:id", h.get)
	rg.PUT("/:id", h.update)
	rg.DELETE("/:id", h.delete)
}

func (h *Handler) create(c *gin.Context) {
	req, ok := httpx.Bind[createDeviceReq](c)
	if !ok {
		return
	}

	device, err := h.svc.Register(c.Request.Context(), req.toInput())
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.Created(c, toResponse(device))
}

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

func (h *Handler) list(c *gin.Context) {
	params := parseListParams(c)

	devices, total, err := h.svc.List(c.Request.Context(), params)
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.Paginated(c, toResponses(devices), params.Page, params.PageSize, total)
}

func (h *Handler) update(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		_ = c.Error(err)
		return
	}

	req, ok := httpx.Bind[updateDeviceReq](c)
	if !ok {
		return
	}

	device, err := h.svc.Update(c.Request.Context(), id, req.toInput())
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.OK(c, toResponse(device))
}

func (h *Handler) delete(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		_ = c.Error(err)
		return
	}

	httpx.NoContent(c)
}

func parseID(c *gin.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return uuid.UUID{}, apperror.New(apperror.Invalid, "invalid device id").
			WithFields(apperror.FieldError{Field: "id", Message: "must be a valid uuid"})
	}
	return id, nil
}

func parseListParams(c *gin.Context) ListParams {
	page := parsePositiveInt(c.Query("page"), defaultPage)
	pageSize := parsePositiveInt(c.Query("pageSize"), defaultPageSize)
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return ListParams{Page: page, PageSize: pageSize}
}

func parsePositiveInt(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

type createDeviceReq struct {
	Name string `json:"name" binding:"required"`
}

func (r createDeviceReq) toInput() NewDeviceInput {
	return NewDeviceInput(r)
}

type updateDeviceReq struct {
	Name string `json:"name" binding:"required"`
}

func (r updateDeviceReq) toInput() UpdateDeviceInput {
	return UpdateDeviceInput(r)
}

type deviceResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toResponse(d Device) deviceResponse {
	return deviceResponse(d)
}

func toResponses(devices []Device) []deviceResponse {
	responses := make([]deviceResponse, 0, len(devices))
	for _, d := range devices {
		responses = append(responses, toResponse(d))
	}
	return responses
}
