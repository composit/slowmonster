// Package main provides the slowmonster MCP Resource Server.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"git.sr.ht/~mr_mattr/slowmonster/internal/logging"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func main() {
	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewTextHandler(os.Stdout, nil))))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg, err := mcpserver.Load()
	if err != nil {
		slog.ErrorContext(ctx, "config load", "error", err)
		os.Exit(1)
	}

	slog.InfoContext(ctx, "mcp server config loaded",
		"listen", cfg.Listen,
		"public_url", cfg.PublicURL,
		"as_issuer", cfg.ASIssuer,
	)

	// Server wired up in Task 10.
	_ = ctx
}
