package logger

import (
	"io"
	"log/slog"
	"os"
	"sync"
)

var (
	defaultLogger *slog.Logger
	once          sync.Once
)

func New(opts ...Option) *slog.Logger {
	once.Do(func() {
		defaultLogger = newLogger(os.Stderr, nil)
	})
	logger := defaultLogger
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

func WithLevel(level slog.Level) Option {
	return func(l *slog.Logger) *slog.Logger {
		return l.With("level", level)
	}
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
	defaultLogger.Debug(msg, args...)
}

func Info(msg string, args ...any) {
	defaultLogger.Info(msg, args...)
}

func Warn(msg string, args ...any) {
	defaultLogger.Warn(msg, args...)
}

func Error(msg string, args ...any) {
	defaultLogger.Error(msg, args...)
}