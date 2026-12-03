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

func (f levelFilter) Enabled(ctx context.Context, record slog.Level) bool {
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

func WithWriter(w io.Writer) Option {
	return func(l *slog.Logger) *slog.Logger {
		return slog.New(slog.NewJSONHandler(w, nil))
	}
}

func WithFields(fields map[string]any) Option {
	return func(l *slog.Logger) *slog.Logger {
		args := make([]any, 0, len(fields)*2)
		for k, v := range fields {
			args = append(args, k, v)
		}
		return l.With(args...)
	}
}

func Debug(msg string, args ...any) {
	getDefaultLogger().Debug(msg, args...)
}

func Info(msg string, args ...any) {
	getDefaultLogger().Info(msg, args...)
}

func Warn(msg string, args ...any) {
	getDefaultLogger().Warn(msg, args...)
}

func Error(msg string, args ...any) {
	getDefaultLogger().Error(msg, args...)
}
