// Package main provides the slowmonster MCP Resource Server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"git.sr.ht/~mr_mattr/slowmonster/internal/logging"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func main() {
	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewTextHandler(os.Stdout, nil))))

	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg, err := mcpserver.Load()
	if err != nil {
		slog.ErrorContext(ctx, "config load", "error", err)

		return fmt.Errorf("config load: %w", err)
	}

	srv, err := mcpserver.New(cfg)
	if err != nil {
		slog.ErrorContext(ctx, "server init", "error", err)

		return fmt.Errorf("server init: %w", err)
	}

	errCh := make(chan error, 1)

	go func() { errCh <- srv.Start(ctx) }()

	select {
	case <-ctx.Done():
		slog.InfoContext(ctx, "shutdown signal received")
	case err := <-errCh:
		if err != nil {
			slog.ErrorContext(ctx, "server exited with error", "error", err)
		}
	}

	if err := srv.Stop(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
		slog.ErrorContext(ctx, "shutdown error", "error", err)
	}

	return nil
}
