package device

import (
	"context"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/youssef-hsn/Grounded/internal/apperror"
	"github.com/youssef-hsn/Grounded/internal/platform/postgres/db"
)

const uniqueViolationCode = "23505"

type Repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{q: db.New(pool)}
}

func (r *Repository) Create(ctx context.Context, input NewDeviceInput) (Device, error) {
	row, err := r.q.CreateDevice(ctx, input.Name)
	if err != nil {
		return Device{}, mapError(err, "create device")
	}
	return toDomain(row), nil
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Device, error) {
	row, err := r.q.GetDevice(ctx, toPgUUID(id))
	if err != nil {
		return Device{}, mapError(err, "get device")
	}
	return toDomain(row), nil
}

func (r *Repository) List(ctx context.Context, params ListParams) ([]Device, int, error) {
	total, err := r.q.CountDevices(ctx)
	if err != nil {
		return nil, 0, mapError(err, "count devices")
	}

	rows, err := r.q.ListDevices(ctx, db.ListDevicesParams{
		Limit:  clampInt32(params.PageSize),
		Offset: offset(params),
	})
	if err != nil {
		return nil, 0, mapError(err, "list devices")
	}

	devices := make([]Device, 0, len(rows))
	for _, row := range rows {
		devices = append(devices, toDomain(row))
	}
	return devices, int(total), nil
}

func (r *Repository) Update(ctx context.Context, id uuid.UUID, input UpdateDeviceInput) (Device, error) {
	row, err := r.q.UpdateDevice(ctx, db.UpdateDeviceParams{
		Name: input.Name,
		ID:   toPgUUID(id),
	})
	if err != nil {
		return Device{}, mapError(err, "update device")
	}
	return toDomain(row), nil
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	if err := r.q.DeleteDevice(ctx, toPgUUID(id)); err != nil {
		return mapError(err, "delete device")
	}
	return nil
}

func mapError(err error, action string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New(apperror.NotFound, "device not found")
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
		return apperror.New(apperror.Conflict, "device name already exists")
	}

	return apperror.Wrap(apperror.Internal, action, err)
}

func toDomain(row db.Device) Device {
	return Device{
		ID:        uuid.UUID(row.ID.Bytes),
		Name:      row.Name,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}
}

func toPgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

// A page far past the end yields an offset beyond int32; clamp it so the query returns empty rather than overflowing to a negative offset.
func offset(params ListParams) int32 {
	raw := (params.Page - 1) * params.PageSize
	return clampInt32(raw)
}

func clampInt32(n int) int32 {
	if n < 0 || n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n)
}
