// Package logger provides structured logging for launch-maestro CLI.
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

// Default returns the package-level default logger, initialized on first call.
// It writes JSON records to stderr at the Info level. It is safe for
// concurrent use and is shared by the package-level Debug/Info/Warn/Error
// helpers. Library consumers that need an independent or customized logger
// should use New instead.
func Default() *slog.Logger {
	once.Do(func() {
		defaultLogger = newLogger(os.Stderr, slog.LevelInfo, JSONFormat, nil)
	})

	return defaultLogger
}

// Format selects the encoding used to write log records.
type Format int

const (
	// JSONFormat encodes log records as JSON. It is the default format.
	JSONFormat Format = iota
	// TextFormat encodes log records as plain text, which is more convenient
	// for local debugging during development.
	TextFormat
)

// loggerConfig holds the effective settings used to build a logger.
type loggerConfig struct {
	writer io.Writer
	level  slog.Level
	format Format
	attrs  []any
}

// Option customizes a logger created by New. Options compose: applying
// WithWriter does not discard the level, format or fields set by earlier
// options, and every call to New builds a fresh logger without touching the
// package default logger.
type Option func(*loggerConfig)

// New creates an independent logger from the given options. The default
// logger (stderr, JSON, Info level) is used for any setting that is not
// configured explicitly.
func New(opts ...Option) *slog.Logger {
	cfg := loggerConfig{
		writer: os.Stderr,
		level:  slog.LevelInfo,
		format: JSONFormat,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	return newLogger(cfg.writer, cfg.level, cfg.format, cfg.attrs)
}

// WithWriter returns an Option that writes logs to the given writer. The
// level, format and fields configured by other options are preserved.
func WithWriter(w io.Writer) Option {
	return func(cfg *loggerConfig) {
		cfg.writer = w
	}
}

// WithLevel returns an Option that sets the minimum log level. Records below
// the given level are discarded.
func WithLevel(level slog.Level) Option {
	return func(cfg *loggerConfig) {
		cfg.level = level
	}
}

// WithFormat returns an Option that selects the log encoding: "json" (the
// default) or "text". An unknown value falls back to JSON.
func WithFormat(format string) Option {
	return func(cfg *loggerConfig) {
		switch format {
		case "text":
			cfg.format = TextFormat
		case "json", "":
			cfg.format = JSONFormat
		}
	}
}

// WithFields returns an Option that adds the given fields to all log records.
func WithFields(fields map[string]any) Option {
	return func(cfg *loggerConfig) {
		for k, v := range fields {
			cfg.attrs = append(cfg.attrs, k, v)
		}
	}
}

func newLogger(w io.Writer, level slog.Level, format Format, attrs []any) *slog.Logger {
	var handler slog.Handler
	if format == TextFormat {
		handler = slog.NewTextHandler(w, &slog.HandlerOptions{Level: level})
	} else {
		handler = slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	}

	log := slog.New(handler)
	if len(attrs) > 0 {
		log = log.With(attrs...)
	}

	return log
}

// Debug writes a debug-level record to the default logger.
func Debug(msg string, args ...any) {
	Default().Debug(msg, args...)
}

// Info writes an info-level record to the default logger.
func Info(msg string, args ...any) {
	Default().Info(msg, args...)
}

// Warn writes a warn-level record to the default logger.
func Warn(msg string, args ...any) {
	Default().Warn(msg, args...)
}

// Error writes an error-level record to the default logger.
func Error(msg string, args ...any) {
	Default().Error(msg, args...)
}
