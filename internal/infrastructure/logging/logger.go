package logging

import (
	"context"
	"io"
	"os"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	"github.com/rs/zerolog"
)

type loggerContextKey struct{}

// New creates a configured zerolog.Logger for development (console) or staging/production (JSON).
func New(cfg config.LoggingConfig, appCfg config.AppConfig) zerolog.Logger {
	return NewWithWriter(cfg, appCfg, os.Stdout)
}

// NewWithWriter creates a configured zerolog.Logger writing to w.
func NewWithWriter(cfg config.LoggingConfig, appCfg config.AppConfig, w io.Writer) zerolog.Logger {
	level, err := zerolog.ParseLevel(strings.ToLower(cfg.Level))
	if err != nil {
		level = zerolog.InfoLevel
	}

	zerolog.TimeFieldFormat = time.RFC3339Nano
	var out io.Writer = w
	if cfg.Format == "console" {
		out = zerolog.ConsoleWriter{
			Out:        w,
			TimeFormat: time.RFC3339,
		}
	}

	return zerolog.New(out).
		Level(level).
		With().
		Timestamp().
		Str("service", appCfg.Name).
		Str("env", string(appCfg.Environment)).
		Str("version", appCfg.Version).
		Logger()
}

// WithContext attaches a logger to ctx.
func WithContext(ctx context.Context, logger zerolog.Logger) context.Context {
	return context.WithValue(ctx, loggerContextKey{}, logger)
}

// FromContext retrieves the logger from ctx, falling back to zerolog.Nop().
func FromContext(ctx context.Context) zerolog.Logger {
	if l, ok := ctx.Value(loggerContextKey{}).(zerolog.Logger); ok {
		return l
	}
	return zerolog.Nop()
}
