//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestShellCommand_UsesShAndNotTheLoginShell verifies that shell mode uses
// the documented default /bin/sh and never the shell of the login
// environment, whose quoting rules may differ from POSIX.
func TestShellCommand_UsesShAndNotTheLoginShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/false")

	cmd := Command{Cmd: "echo hello", Shell: true}
	full := cmd.FullCommand()

	if full[0] != "/bin/sh" {
		t.Errorf("shell: got %q, want /bin/sh", full[0])
	}
	if full[1] != "-c" {
		t.Errorf("flag: got %q, want -c", full[1])
	}
	if full[2] != "echo hello" {
		t.Errorf("command string: got %q, want %q", full[2], "echo hello")
	}
}

// TestShellCommand_HonorsShellPath verifies that a command may name its own
// shell instead of the default one.
func TestShellCommand_HonorsShellPath(t *testing.T) {
	cmd := Command{Cmd: "echo hello", Shell: true, ShellPath: "/bin/bash"}
	full := cmd.FullCommand()

	if full[0] != "/bin/bash" {
		t.Errorf("shell: got %q, want /bin/bash", full[0])
	}
	if full[1] != "-c" {
		t.Errorf("flag: got %q, want -c", full[1])
	}
}

// TestShellCommand_DifferentShellsPerCommand verifies that the shell is
// chosen per command, so one configuration may mix the default shell with a
// named one.
func TestShellCommand_DifferentShellsPerCommand(t *testing.T) {
	t.Setenv("SHELL", "/bin/false")

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "with-bash"
    cmd: "./my-app"
    shell: true
    shell_path: "/bin/bash"
  - name: "with-the-default"
    cmd: "./my-app"
    shell: true
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	shells := make(map[string]string, len(cfg.Commands))
	for i := range cfg.Commands {
		command := &cfg.Commands[i]
		shells[command.Name] = command.FullCommand()[0]
	}

	if shells["with-bash"] != "/bin/bash" {
		t.Errorf("with-bash: got %q, want /bin/bash", shells["with-bash"])
	}
	if shells["with-the-default"] != "/bin/sh" {
		t.Errorf("with-the-default: got %q, want /bin/sh", shells["with-the-default"])
	}
}
