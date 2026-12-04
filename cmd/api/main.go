package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/youssef-hsn/Grounded/internal/app"
	"github.com/youssef-hsn/Grounded/internal/config"
	"github.com/youssef-hsn/Grounded/internal/platform/httpserver"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config: "+err.Error())
		os.Exit(1)
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Log.Level)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := app.New(ctx, cfg, logger)
	if err != nil {
		logger.Error("failed to initialize app", "err", err)
		os.Exit(1)
	}

	addr := fmt.Sprintf(":%d", cfg.HTTP.Port)
	serveErr := httpserver.Serve(ctx, addr, a.Engine)
	a.Close()

	if serveErr != nil {
		logger.Error("server error", "err", serveErr)
		os.Exit(1)
	}
}
