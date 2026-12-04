package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestNew_ReturnsNonNilLogger(t *testing.T) {
	log := New()
	if log == nil {
		t.Fatal("New() returned nil logger")
	}
}

func TestNew_Singleton(t *testing.T) {
	first := New()
	second := New()
	if first != second {
		t.Error("New() should return the same logger instance on every call")
	}
}

func TestNewLogger_WritesJSONToWriter(t *testing.T) {
	var buf bytes.Buffer
	log := newLogger(&buf, nil)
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

func TestNew_WithLevel_DoesNotBreakEncoding(t *testing.T) {
	var buf bytes.Buffer
	log := New(WithWriter(&buf), WithLevel(slog.LevelWarn))
	log.Warn("event")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("logger output is not valid JSON: %v", err)
	}
	if entry["msg"] != "event" {
		t.Errorf("expected msg 'event', got %v", entry["msg"])
	}
}

func TestPackageLevelFunctions_DoNotPanic(_ *testing.T) {
	New() // initialize the package-level defaultLogger

	Debug("debug message", "key", "value")
	Info("info message", "key", "value")
	Warn("warn message", "key", "value")
	Error("error message", "key", "value")
}
