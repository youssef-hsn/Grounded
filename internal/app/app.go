package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/youssef-hsn/Grounded/internal/config"
	"github.com/youssef-hsn/Grounded/internal/device"
	"github.com/youssef-hsn/Grounded/internal/health"
	"github.com/youssef-hsn/Grounded/internal/platform/httpserver"
	"github.com/youssef-hsn/Grounded/internal/platform/postgres"
)

type App struct {
	Engine *gin.Engine
	Pool   *pgxpool.Pool
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	pool, err := postgres.NewPool(ctx, cfg.DB.URL)
	if err != nil {
		return nil, fmt.Errorf("app: build postgres pool: %w", err)
	}

	deviceRepo := device.NewRepository(pool)
	deviceSvc := device.NewService(deviceRepo)
	deviceHandler := device.NewHandler(deviceSvc)

	healthHandler := health.NewHandler(pool)

	engine := httpserver.New(logger)

	v1 := engine.Group("/api/v1")
	deviceHandler.Register(v1.Group("/devices"))

	healthHandler.Register(&engine.RouterGroup)

	return &App{Engine: engine, Pool: pool}, nil
}

func (a *App) Close() {
	a.Pool.Close()
}
