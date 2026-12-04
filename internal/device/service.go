package device

import (
	"context"

	"github.com/google/uuid"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Register(ctx context.Context, input NewDeviceInput) (Device, error) {
	return s.repo.Create(ctx, input)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Device, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, params ListParams) ([]Device, int, error) {
	return s.repo.List(ctx, params)
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, input UpdateDeviceInput) (Device, error) {
	return s.repo.Update(ctx, id, input)
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.Delete(ctx, id)
}
