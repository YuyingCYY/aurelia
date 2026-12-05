package logger

import (
	"log/slog"
	"os"
)

// New creates a structured slog.Logger. Production emits JSON; development emits text.
func New(appEnv string) *slog.Logger {
	opts := &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}
	if appEnv == "development" {
		opts.Level = slog.LevelDebug
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
