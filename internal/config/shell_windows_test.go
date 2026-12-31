//go:build windows

package config

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// shellHelperEnv names the environment variable that carries the expected
// arguments of the helper process. The variable is set by the byte-for-byte
// test only, so the helper skips when it is absent.
const shellHelperEnv = "LAUNCH_MAESTRO_SHELL_HELPER"

// decodePayload returns the arguments that CommandLineToArgvW reads from the
// payload, the way a program started through cmd.exe reads them.
func decodePayload(t *testing.T, payload string) []string {
	t.Helper()

	line, err := windows.UTF16PtrFromString(payload)
	if err != nil {
		t.Fatalf("UTF16PtrFromString(%q): %v", payload, err)
	}

	var count int32
	argv, err := windows.CommandLineToArgv(line, &count)
	if err != nil {
		t.Fatalf("CommandLineToArgv(%q): %v", payload, err)
	}
	// CommandLineToArgv allocates the argument array with LocalAlloc, so it
	// is released once the strings are copied out. The handle value is never
	// converted back to an unsafe.Pointer.
	_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(argv)))

	result := make([]string, 0, int(count))
	for _, argument := range argv[:count] {
		result = append(result, windows.UTF16ToString(argument[:]))
	}

	return result
}

// TestPayloadIsDecodedByCommandLineToArgvW checks that the program started
// through cmd.exe reads the arguments of the payload byte for byte.
func TestPayloadIsDecodedByCommandLineToArgvW(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		args []string
	}{
		{
			name: "a program path with spaces",
			cmd:  `C:\Program Files\app.exe`,
			args: []string{"--config", `C:\Users\me\app.yaml`},
		},
		{
			name: "embedded quotes",
			cmd:  "app.exe",
			args: []string{`say "hi"`, "a b"},
		},
		{
			name: "an embedded quote without a space",
			cmd:  "app.exe",
			args: []string{`say"hi"`, `a"b`},
		},
		{
			name: "backslashes",
			cmd:  "app.exe",
			args: []string{`C:\path\to\`, `a b\`},
		},
		{
			name: "an empty argument",
			cmd:  "app.exe",
			args: []string{""},
		},
		{
			name: "a percent and a delayed expansion reference",
			cmd:  "app.exe",
			args: []string{"%PATH%", "!X!"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			// The raw command is quoted by the configuration, and /S strips
			// the outer pair of the payload.
			payload := encodeWindowsCommandLine(encodeWindowsArgument(testCase.cmd), testCase.args)
			want := append([]string{testCase.cmd}, testCase.args...)

			if got := decodePayload(t, payload); !slices.Equal(got, want) {
				t.Errorf("payload %q: got %q, want %q", payload, got, want)
			}
		})
	}
}

// TestCmdExeDeliversTheArgumentsByteForByte starts a real child process
// through cmd.exe and compares the arguments it receives with the configured
// ones. The child is the test binary itself, started in the helper mode.
func TestCmdExeDeliversTheArgumentsByteForByte(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	tests := []struct {
		name string
		args []string
	}{
		{
			name: "plain arguments",
			args: []string{"hello", "world"},
		},
		{
			name: "spaces and quotes",
			args: []string{"hello world", `say "hi"`, "it's a test"},
		},
		{
			name: "quotes without spaces",
			args: []string{`say"hi"`, `a"b&c`},
		},
		{
			name: "metacharacters",
			args: []string{"a&b", "c|d", "e<f", "g>h", "i^j"},
		},
		{
			name: "percent and delayed expansion references",
			args: []string{"%PATH%", "!X!"},
		},
		{
			name: "an empty argument and a newline",
			args: []string{"", "one\ntwo"},
		},
		{
			name: "a trailing backslash",
			args: []string{`C:\path\to\`, `a b\`},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			expected, err := json.Marshal(testCase.args)
			if err != nil {
				t.Fatalf("marshal the expected arguments: %v", err)
			}

			// The separator keeps the arguments of the child out of the
			// flag parsing of the test binary.
			args := append([]string{"--"}, testCase.args...)
			rawCmd := encodeWindowsArgument(executable) + " -test.run=TestCmdExeHelperProcess"
			fullCmd := shellCommand(rawCmd, args, "")

			//nolint:gosec // The test binary starts itself through cmd.exe.
			execCmd := exec.CommandContext(context.Background(), fullCmd[0])
			execCmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: strings.Join(fullCmd, " ")}
			execCmd.Env = append(os.Environ(), shellHelperEnv+"="+string(expected))

			output, err := execCmd.CombinedOutput()
			if err != nil {
				t.Fatalf("cmd.exe: %v\n%s", err, output)
			}
		})
	}
}

// TestCmdExeHelperProcess is not a test of its own: it is the child process
// that TestCmdExeDeliversTheArgumentsByteForByte starts through cmd.exe. It
// compares the arguments it received with the ones the parent expects and
// fails when they differ.
func TestCmdExeHelperProcess(t *testing.T) {
	encoded := os.Getenv(shellHelperEnv)
	if encoded == "" {
		t.Skip("helper process of TestCmdExeDeliversTheArgumentsByteForByte")
	}

	var want []string
	if err := json.Unmarshal([]byte(encoded), &want); err != nil {
		t.Fatalf("decode the expected arguments: %v", err)
	}

	separator := slices.Index(os.Args, "--")
	if separator < 0 {
		t.Fatalf("the separator is missing from %q", os.Args)
	}
	got := os.Args[separator+1:]
	if !slices.Equal(got, want) {
		t.Fatalf("arguments: got %q, want %q", got, want)
	}
}

// TestShellCommandUsesCmdExe checks the flags of the shell and the payload
// that is handed to cmd.exe.
func TestShellCommandUsesCmdExe(t *testing.T) {
	fullCmd := shellCommand("echo", []string{"hello world"}, "")
	want := []string{"cmd.exe", "/S", "/C", `"echo "hello world""`}
	if !slices.Equal(fullCmd, want) {
		t.Errorf("shellCommand: got %q, want %q", fullCmd, want)
	}

	fullCmd = shellCommand("echo", nil, `C:\Windows\System32\cmd.exe`)
	if fullCmd[0] != `C:\Windows\System32\cmd.exe` {
		t.Errorf("shellCommand: got %q, want the configured shell", fullCmd[0])
	}
}
