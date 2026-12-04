package device

import (
	"time"

	"github.com/google/uuid"
)

type Device struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type NewDeviceInput struct {
	Name string
}

type UpdateDeviceInput struct {
	Name string
}

type ListParams struct {
	Page     int
	PageSize int
}
