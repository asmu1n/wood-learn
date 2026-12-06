package logger

import (
	"io"
	"log/slog"

	"wood-learn/backend/internal/config"
)

// New creates the service logger. An empty AppConfig uses the defaults for older config files.
func New(cfg config.AppConfig, output io.Writer) *slog.Logger {
	level := slog.LevelInfo
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	options := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if cfg.LogFormat == "json" {
		handler = slog.NewJSONHandler(output, options)
	} else {
		handler = slog.NewTextHandler(output, options)
	}
	name := cfg.Name
	if name == "" {
		name = "wood-learn"
	}
	return slog.New(handler).With("service", name)
}

// Module attaches the common fields used to filter events from a component.
func Module(log *slog.Logger, name, purpose string) *slog.Logger {
	return log.With("module", name, "purpose", purpose)
}
