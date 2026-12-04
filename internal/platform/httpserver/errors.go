package httpserver

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/youssef-hsn/Grounded/internal/apperror"
)

const problemContentType = "application/problem+json"

const internalDetail = "an unexpected error occurred"

type problemMapping struct {
	Status int
	Title  string
	Type   string
}

var problemMappings = map[apperror.Kind]problemMapping{
	apperror.NotFound:     {Status: http.StatusNotFound, Title: "Not Found", Type: "/errors/not-found"},
	apperror.Invalid:      {Status: http.StatusUnprocessableEntity, Title: "Unprocessable Entity", Type: "/errors/invalid"},
	apperror.Conflict:     {Status: http.StatusConflict, Title: "Conflict", Type: "/errors/conflict"},
	apperror.Unauthorized: {Status: http.StatusUnauthorized, Title: "Unauthorized", Type: "/errors/unauthorized"},
	apperror.Internal:     {Status: http.StatusInternalServerError, Title: "Internal Server Error", Type: "/errors/internal"},
}

type problemBody struct {
	Type   string                `json:"type"`
	Title  string                `json:"title"`
	Status int                   `json:"status"`
	Detail string                `json:"detail"`
	Errors []apperror.FieldError `json:"errors,omitempty"`
}

func errorMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		ginErr := c.Errors.Last()
		if ginErr == nil {
			return
		}
		handleError(c, logger, ginErr.Err)
	}
}

func handleError(c *gin.Context, logger *slog.Logger, err error) {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		if mapping, ok := problemMappings[appErr.Kind]; ok {
			if appErr.Kind == apperror.Internal {
				logger.Error("unhandled error", "err", err, "request_id", requestIDFromGinContext(c))
			}
			writeAppError(c, mapping, appErr)
			return
		}
	}

	logger.Error("unhandled error", "err", err, "request_id", requestIDFromGinContext(c))
	writeProblem(c, problemMappings[apperror.Internal], internalDetail, nil)
}

func writeAppError(c *gin.Context, mapping problemMapping, appErr *apperror.Error) {
	var fields []apperror.FieldError
	if appErr.Kind == apperror.Invalid && len(appErr.Fields) > 0 {
		fields = appErr.Fields
	}
	writeProblem(c, mapping, appErr.Message, fields)
}

func writeProblem(c *gin.Context, mapping problemMapping, detail string, fields []apperror.FieldError) {
	body := problemBody{
		Type:   mapping.Type,
		Title:  mapping.Title,
		Status: mapping.Status,
		Detail: detail,
		Errors: fields,
	}

	data, err := json.Marshal(body)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Data(mapping.Status, problemContentType, data)
}
