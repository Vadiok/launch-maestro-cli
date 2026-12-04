// Package logger provides structured logging for launch-maestro CLI.
package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
)

var (
	defaultLogger *slog.Logger
	once          sync.Once
)

// getDefaultLogger returns the default logger, initializing it on first call.
func getDefaultLogger() *slog.Logger {
	once.Do(func() {
		defaultLogger = newLogger(os.Stderr, nil)
	})

	return defaultLogger
}

// New creates a logger from the default logger, applying the given options.
func New(opts ...Option) *slog.Logger {
	logger := getDefaultLogger()
	for _, opt := range opts {
		logger = opt(logger)
	}

	return logger
}

func newLogger(w io.Writer, opts *slog.HandlerOptions) *slog.Logger {
	handler := slog.NewJSONHandler(w, opts)

	return slog.New(handler)
}

// Option customizes a logger created by New.
type Option func(*slog.Logger) *slog.Logger

// WithLevel sets the minimum log level. Records below the given level
// are discarded.
func WithLevel(level slog.Level) Option {
	return func(l *slog.Logger) *slog.Logger {
		return slog.New(levelFilter{
			Handler: l.Handler(),
			level:   level,
		})
	}
}

// levelFilter wraps a slog.Handler and filters out records below the configured level.
type levelFilter struct {
	slog.Handler
	level slog.Level
}

func (f levelFilter) Enabled(_ context.Context, record slog.Level) bool {
	return record >= f.level
}

func (f levelFilter) Handle(ctx context.Context, record slog.Record) error {
	return f.Handler.Handle(ctx, record)
}

func (f levelFilter) WithAttrs(attrs []slog.Attr) slog.Handler {
	return levelFilter{Handler: f.Handler.WithAttrs(attrs), level: f.level}
}

func (f levelFilter) WithGroup(name string) slog.Handler {
	return levelFilter{Handler: f.Handler.WithGroup(name), level: f.level}
}

// WithWriter returns an Option that writes logs to the given writer.
func WithWriter(w io.Writer) Option {
	return func(_ *slog.Logger) *slog.Logger {
		return slog.New(slog.NewJSONHandler(w, nil))
	}
}

// WithFields returns an Option that adds the given fields to all log records.
func WithFields(fields map[string]any) Option {
	return func(logger *slog.Logger) *slog.Logger {
		args := make([]any, 0, len(fields)*2)
		for k, v := range fields {
			args = append(args, k, v)
		}

		return logger.With(args...)
	}
}

// Debug writes a debug-level record to the default logger.
func Debug(msg string, args ...any) {
	getDefaultLogger().Debug(msg, args...)
}

// Info writes an info-level record to the default logger.
func Info(msg string, args ...any) {
	getDefaultLogger().Info(msg, args...)
}

// Warn writes a warn-level record to the default logger.
func Warn(msg string, args ...any) {
	getDefaultLogger().Warn(msg, args...)
}

// Error writes an error-level record to the default logger.
func Error(msg string, args ...any) {
	getDefaultLogger().Error(msg, args...)
}
