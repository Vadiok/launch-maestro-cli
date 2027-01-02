package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestPIDStorePath verifies that the PID-store path is the absolute config
// path with the .pids.json suffix (FR-009): pidStorePath is the single
// construction site of the file name.
func TestPIDStorePath(t *testing.T) {
	got, err := pidStorePath("c.yaml")
	if err != nil {
		t.Fatalf("pidStorePath: %v", err)
	}

	if !filepath.IsAbs(got) {
		t.Errorf("pidStorePath: expected an absolute path, got %q", got)
	}
	if !strings.HasSuffix(got, ".pids.json") {
		t.Errorf("pidStorePath: expected the .pids.json suffix, got %q", got)
	}

	want, err := filepath.Abs("c.yaml")
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}
	if got != want+".pids.json" {
		t.Errorf("pidStorePath: got %q, want %q", got, want+".pids.json")
	}
}
