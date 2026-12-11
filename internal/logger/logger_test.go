package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestNew_ReturnsNonNilLogger(t *testing.T) {
	log := New()
	if log == nil {
		t.Fatal("New() returned nil logger")
	}
}

func TestNew_ReturnsIndependentLoggers(t *testing.T) {
	first := New()
	second := New()
	if first == second {
		t.Error("New() should return independent logger instances on every call")
	}
}

func TestDefault_IsSingleton(t *testing.T) {
	first := Default()
	second := Default()
	if first != second {
		t.Error("Default() should return the same logger instance on every call")
	}
}

func TestNewLogger_WritesJSONToWriter(t *testing.T) {
	var buf bytes.Buffer
	log := newLogger(&buf, slog.LevelInfo, JSONFormat, nil)
	log.Info("started", "name", "sleep-1", "pid", 123)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("logger output is not valid JSON: %v", err)
	}
	if entry["msg"] != "started" {
		t.Errorf("expected msg 'started', got %v", entry["msg"])
	}
	if entry["name"] != "sleep-1" {
		t.Errorf("expected name 'sleep-1', got %v", entry["name"])
	}
	if entry["pid"] != float64(123) {
		t.Errorf("expected pid 123, got %v", entry["pid"])
	}
}

func TestNewLogger_WritesTextToWriter(t *testing.T) {
	var buf bytes.Buffer
	log := newLogger(&buf, slog.LevelInfo, TextFormat, nil)
	log.Info("started", "name", "sleep-1", "pid", 123)

	got := buf.String()
	if !strings.Contains(got, "started") {
		t.Errorf("expected text output to contain 'started', got %q", got)
	}
	if !strings.Contains(got, "name=sleep-1") {
		t.Errorf("expected text output to contain 'name=sleep-1', got %q", got)
	}
}

func TestNew_WithWriter_RedirectsOutput(t *testing.T) {
	var buf bytes.Buffer
	log := New(WithWriter(&buf))
	log.Info("hello")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("logger output is not valid JSON: %v", err)
	}
	if entry["msg"] != "hello" {
		t.Errorf("expected msg 'hello', got %v", entry["msg"])
	}
}

func TestNew_WithFields_AddsFields(t *testing.T) {
	var buf bytes.Buffer
	log := New(WithWriter(&buf), WithFields(map[string]any{"app": "launch-maestro-cli", "env": "test"}))
	log.Info("event")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("logger output is not valid JSON: %v", err)
	}
	if entry["app"] != "launch-maestro-cli" {
		t.Errorf("expected app 'launch-maestro-cli', got %v", entry["app"])
	}
	if entry["env"] != "test" {
		t.Errorf("expected env 'test', got %v", entry["env"])
	}
}

func TestNew_WithLevel_FiltersRecords(t *testing.T) {
	var buf bytes.Buffer
	log := New(WithWriter(&buf), WithLevel(slog.LevelWarn))
	log.Debug("debug event")
	log.Info("info event")
	log.Warn("warn event")

	got := buf.String()
	if strings.Contains(got, "debug event") || strings.Contains(got, "info event") {
		t.Errorf("expected debug and info records to be discarded, got %q", got)
	}
	if !strings.Contains(got, "warn event") {
		t.Errorf("expected warn record to be written, got %q", got)
	}
}

func TestNew_OptionsComposeWithoutResetting(t *testing.T) {
	var buf bytes.Buffer
	log := New(WithLevel(slog.LevelWarn), WithWriter(&buf), WithFields(map[string]any{"app": "launch-maestro-cli"}))
	log.Debug("debug event")
	log.Info("info event")
	log.Warn("warn event", "name", "sleep-1")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("logger output is not valid JSON: %v", err)
	}
	if entry["msg"] != "warn event" {
		t.Errorf("expected only the warn record, got %q", buf.String())
	}
	if entry["app"] != "launch-maestro-cli" {
		t.Errorf("expected app field preserved, got %q", buf.String())
	}
	if entry["name"] != "sleep-1" {
		t.Errorf("expected name field, got %q", buf.String())
	}
}

func TestNew_WithFormat_Text(t *testing.T) {
	var buf bytes.Buffer
	log := New(WithWriter(&buf), WithFormat("text"))
	log.Info("event", "key", "value")

	got := buf.String()
	if !strings.Contains(got, "key=value") {
		t.Errorf("expected text key=value output, got %q", got)
	}
	if strings.Contains(got, "{") {
		t.Errorf("expected text output, got JSON: %q", got)
	}
}

func TestNew_WithFormat_UnknownFallsBackToJSON(t *testing.T) {
	var buf bytes.Buffer
	log := New(WithWriter(&buf), WithFormat("unknown"))
	log.Info("event")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("expected JSON output for unknown format, got %q", buf.String())
	}
	if entry["msg"] != "event" {
		t.Errorf("expected msg 'event', got %v", entry["msg"])
	}
}

func TestPackageLevelFunctions_DoNotPanic(_ *testing.T) {
	Default() // initialize the package-level defaultLogger

	Debug("debug message", "key", "value")
	Info("info message", "key", "value")
	Warn("warn message", "key", "value")
	Error("error message", "key", "value")
}
