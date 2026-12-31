package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func checkCommandFields(t *testing.T, cmd Command) {
	t.Helper()
	if cmd.Name != "test-cmd" {
		t.Errorf("name: got %q, want %q", cmd.Name, "test-cmd")
	}
	if cmd.Cmd != "echo" {
		t.Errorf("cmd: got %q, want %q", cmd.Cmd, "echo")
	}
	if len(cmd.Args) != 1 || cmd.Args[0] != "hello" {
		t.Errorf("args: got %v, want [hello]", cmd.Args)
	}
}

func checkCommandTiming(t *testing.T, cmd Command) {
	t.Helper()
	if cmd.Delay.Duration != 500*time.Millisecond {
		t.Errorf("delay: got %v, want 500ms", cmd.Delay.Duration)
	}
	if cmd.Timeout.Duration != 5*time.Second {
		t.Errorf("timeout: got %v, want 5s", cmd.Timeout.Duration)
	}
}

func checkCommandEnvironment(t *testing.T, cmd Command) {
	t.Helper()
	if cmd.Env["TEST_VAR"] != "value" {
		t.Errorf("env: got %v, want map[TEST_VAR:value]", cmd.Env)
	}
	if cmd.CWD != "/tmp" {
		t.Errorf("cwd: got %q, want /tmp", cmd.CWD)
	}
}

func checkCommandFlags(t *testing.T, cmd Command) {
	t.Helper()
	if cmd.Detach == nil || !*cmd.Detach {
		t.Error("detach: expected true")
	}
	if cmd.Shell {
		t.Error("shell: expected false")
	}
}

func checkCommand(t *testing.T, cmd Command) {
	t.Helper()
	checkCommandFields(t, cmd)
	checkCommandTiming(t, cmd)
	checkCommandEnvironment(t, cmd)
	checkCommandFlags(t, cmd)
}

func TestLoad_ValidConfig(t *testing.T) {
	yamlContent := `
commands:
  - name: "test-cmd"
    cmd: "echo"
    args: ["hello"]
    delay: 0.5
    timeout: 5
    env:
      TEST_VAR: "value"
    cwd: "/tmp"
    detach: true
    shell: false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}

	checkCommand(t, cfg.Commands[0])
}

func TestLoad_MissingConfigFile(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("invalid: yaml: ["), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestLoad_MissingName(t *testing.T) {
	yamlContent := `
commands:
  - cmd: "echo"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestLoad_MissingCmd(t *testing.T) {
	yamlContent := `
commands:
  - name: "test"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for missing cmd")
	}
}

func TestLoad_DuplicateNames(t *testing.T) {
	yamlContent := `
commands:
  - name: "test"
    cmd: "echo"
  - name: "test"
    cmd: "ls"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for duplicate names")
	}
}

func TestLoad_SelfDependency(t *testing.T) {
	yamlContent := `
commands:
  - name: "test"
    cmd: "echo"
    depends_on: ["test"]
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for self dependency")
	}
}

func TestLoad_MissingDependency(t *testing.T) {
	yamlContent := `
commands:
  - name: "test"
    cmd: "echo"
    depends_on: ["missing"]
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for missing dependency")
	}
}

func TestLoad_CycleDependency(t *testing.T) {
	yamlContent := `
commands:
  - name: "a"
    cmd: "echo"
    depends_on: ["b"]
  - name: "b"
    cmd: "echo"
    depends_on: ["a"]
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for cycle dependency")
	}
}

func TestTopologicalOrder(t *testing.T) {
	yamlContent := `
commands:
  - name: "a"
    cmd: "echo"
  - name: "b"
    cmd: "echo"
    depends_on: ["a"]
  - name: "c"
    cmd: "echo"
    depends_on: ["a", "b"]
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	ordered, err := cfg.TopologicalOrder()
	if err != nil {
		t.Fatalf("TopologicalOrder: %v", err)
	}

	if len(ordered) != 3 {
		t.Fatalf("expected 3 commands, got %d", len(ordered))
	}

	if ordered[0].Name != "a" {
		t.Errorf("first should be 'a', got %q", ordered[0].Name)
	}
	if ordered[1].Name != "b" {
		t.Errorf("second should be 'b', got %q", ordered[1].Name)
	}
	if ordered[2].Name != "c" {
		t.Errorf("third should be 'c', got %q", ordered[2].Name)
	}
}

// secondsCase describes one UnmarshalYAML test case shared by DelaySeconds
// and TimeoutSeconds, which parse seconds identically.
type secondsCase struct {
	input    string
	expected time.Duration
	wantErr  bool
}

var secondsCases = []secondsCase{
	{"1.5", 1500 * time.Millisecond, false},
	{"0.25", 250 * time.Millisecond, false},
	{"0", 0, false},
	{"100", 100000 * time.Millisecond, false},
	{"invalid", 0, true},
}

// checkSecondsUnmarshal verifies that a seconds type parses the given cases.
func checkSecondsUnmarshal[T interface{ UnmarshalYAML(node *yaml.Node) error }](t *testing.T, newTarget func() T, cases []secondsCase, readDuration func(T) time.Duration) {
	t.Helper()
	for _, testCase := range cases {
		target := newTarget()
		node := &yaml.Node{Kind: yaml.ScalarNode, Value: testCase.input}
		if err := target.UnmarshalYAML(node); testCase.wantErr == (err == nil) {
			if err == nil {
				t.Errorf("input %q: expected error, got nil", testCase.input)
			} else {
				t.Errorf("input %q: unexpected error: %v", testCase.input, err)
			}
		} else if got := readDuration(target); got != testCase.expected {
			t.Errorf("input %q: got %v, want %v", testCase.input, got, testCase.expected)
		}
	}
}

// checkSecondsNumericTags verifies that a seconds type parses numeric !!int
// and !!float YAML tags correctly.
func checkSecondsNumericTags[T interface{ UnmarshalYAML(node *yaml.Node) error }](t *testing.T, newTarget func() T, intVal, floatVal time.Duration, readDuration func(T) time.Duration) {
	t.Helper()

	intNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "5"}
	dInt := newTarget()
	if err := dInt.UnmarshalYAML(intNode); err != nil {
		t.Errorf("int node: unexpected error: %v", err)
	}
	if got := readDuration(dInt); got != intVal {
		t.Errorf("int node: got %v, want %v", got, intVal)
	}

	floatNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: "2.5"}
	dFloat := newTarget()
	if err := dFloat.UnmarshalYAML(floatNode); err != nil {
		t.Errorf("float node: unexpected error: %v", err)
	}
	if got := readDuration(dFloat); got != floatVal {
		t.Errorf("float node: got %v, want %v", got, floatVal)
	}
}

func TestTimeoutSeconds_UnmarshalYAML(t *testing.T) {
	checkSecondsUnmarshal(t, func() *TimeoutSeconds { return &TimeoutSeconds{} }, secondsCases, func(timeout *TimeoutSeconds) time.Duration { return timeout.Duration })
}

func TestTimeoutSeconds_UnmarshalYAML_NumericTags(t *testing.T) {
	checkSecondsNumericTags(t, func() *TimeoutSeconds { return &TimeoutSeconds{} }, 5000*time.Millisecond, 2500*time.Millisecond, func(ts *TimeoutSeconds) time.Duration { return ts.Duration })
}

func TestDelaySeconds_UnmarshalYAML(t *testing.T) {
	checkSecondsUnmarshal(t, func() *DelaySeconds { return &DelaySeconds{} }, secondsCases, func(delay *DelaySeconds) time.Duration { return delay.Duration })
}

func TestDelaySeconds_UnmarshalYAML_NumericTags(t *testing.T) {
	// YAML represents unquoted numbers as scalar nodes with !!int / !!float tags
	checkSecondsNumericTags(t, func() *DelaySeconds { return &DelaySeconds{} }, 5000*time.Millisecond, 2500*time.Millisecond, func(d *DelaySeconds) time.Duration { return d.Duration })
}

func TestResolveEnvVars(t *testing.T) {
	t.Setenv("TEST_HOME", "/home/user")

	// Use a custom variable that won't be expanded by the test environment
	yamlContent := `
commands:
  - name: "test"
    cmd: "$TEST_HOME/bin/app"
    args: ["--config", "$TEST_HOME/config.yaml"]
    env:
      CUSTOM_PATH: "$TEST_HOME/bin:/custom/path"
    cwd: "$TEST_HOME"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cmd := cfg.Commands[0]
	expectedCmd := "/home/user/bin/app"
	if cmd.Cmd != expectedCmd {
		t.Errorf("cmd: got %q, want %q", cmd.Cmd, expectedCmd)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != "--config" || cmd.Args[1] != "/home/user/config.yaml" {
		t.Errorf("args: got %v, want [--config /home/user/config.yaml]", cmd.Args)
	}
	if cmd.Env["CUSTOM_PATH"] != "/home/user/bin:/custom/path" {
		t.Errorf("env CUSTOM_PATH: got %q, want /home/user/bin:/custom/path", cmd.Env["CUSTOM_PATH"])
	}
	if cmd.CWD != "/home/user" {
		t.Errorf("cwd: got %q, want /home/user", cmd.CWD)
	}
}

func TestValidationErrorsNameTheCommand(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		contains []string
	}{
		{
			name: "duplicate name",
			yaml: `
commands:
  - name: "web"
    cmd: "app"
  - name: "web"
    cmd: "app2"
`,
			contains: []string{"duplicate command name", "web"},
		},
		{
			name: "missing cmd",
			yaml: `
commands:
  - name: "web"
`,
			contains: []string{"missing executable file", "web"},
		},
		{
			name: "missing dependency",
			yaml: `
commands:
  - name: "api"
    cmd: "app"
    depends_on: ["db"]
`,
			contains: []string{"dependency not found", "api", "db"},
		},
		{
			name: "self dependency",
			yaml: `
commands:
  - name: "api"
    cmd: "app"
    depends_on: ["api"]
`,
			contains: []string{"depends on itself", "api"},
		},
		{
			name: "health check without command",
			yaml: `
commands:
  - name: "db"
    cmd: "postgres"
    health_check:
      interval: 1
`,
			contains: []string{"health check command is required", "db"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(configPath, []byte(testCase.yaml), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_, err := Load(configPath)
			if err == nil {
				t.Fatal("expected a validation error")
			}
			for _, want := range testCase.contains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestRemoveCommand_ErrorsNameTheCommand(t *testing.T) {
	cfg := &Config{Commands: []Command{
		{Name: "db", Cmd: "postgres"},
		{Name: "api", Cmd: "app", DependsOn: StringOrList{"db"}},
	}}

	err := cfg.RemoveCommand("db", false)
	if err == nil {
		t.Fatal("expected an error for a command with dependents")
	}
	if !strings.Contains(err.Error(), "db") || !strings.Contains(err.Error(), "api") {
		t.Errorf("expected the error to name the command and its dependents, got %v", err)
	}

	err = cfg.RemoveCommand("missing", false)
	if err == nil {
		t.Fatal("expected an error for an unknown command")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Errorf("expected the error to name the command, got %v", err)
	}
}

func TestLoad_RejectsMultipleDocuments(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "first"
    cmd: "app1"
---
commands:
  - name: "second"
    cmd: "app2"
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected an error for a file with several documents")
	}
	if !strings.Contains(err.Error(), "multiple YAML documents") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestLoad_AcceptsTrailingDocumentSeparator(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			"trailing separator",
			`
commands:
  - name: "first"
    cmd: "app1"
---
`,
		},
		{
			"trailing separator with blank line",
			`
commands:
  - name: "first"
    cmd: "app1"
---

`,
		},
		{
			"two trailing separators",
			`
commands:
  - name: "first"
    cmd: "app1"
---
---
`,
		},
		{
			"leading separator",
			`---
commands:
  - name: "first"
    cmd: "app1"
`,
		},
		{
			"separator inside a block scalar",
			`
commands:
  - name: "first"
    cmd: "app1"
    args:
      - |
        ---
        text
`,
		},
		{
			"comment before the leading separator",
			`# comment
---
commands:
  - name: "first"
    cmd: "app1"
`,
		},
		{
			"indented comment before the leading separator",
			`   # comment
---
commands:
  - name: "first"
    cmd: "app1"
`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(configPath, []byte(testCase.content), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			cfg, err := Load(configPath)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if len(cfg.Commands) != 1 {
				t.Errorf("expected 1 command, got %d", len(cfg.Commands))
			}
		})
	}
}

func TestLoad_RejectsSecondDocument(t *testing.T) {
	firstDocument := `
commands:
  - name: "first"
    cmd: "app1"
`

	tests := []struct {
		name    string
		content string
	}{
		{"empty commands", firstDocument + "---\ncommands: []\n"},
		{"unrelated mapping", firstDocument + "---\nfoo: bar\n"},
		{"comment between the documents", firstDocument + "# comment\n---\ncommands: []\n"},
	}

	loaders := []struct {
		name string
		load func(string) (*Config, error)
	}{
		{"Load", Load},
		{"LoadRaw", LoadRaw},
	}

	for _, loader := range loaders {
		for _, testCase := range tests {
			t.Run(loader.name+"/"+testCase.name, func(t *testing.T) {
				configPath := filepath.Join(t.TempDir(), "config.yaml")
				if err := os.WriteFile(configPath, []byte(testCase.content), 0o644); err != nil {
					t.Fatalf("write config: %v", err)
				}

				_, err := loader.load(configPath)
				if err == nil {
					t.Fatal("expected an error for a file with a second document")
				}
				if !errors.Is(err, errMultipleYAMLDocuments) {
					t.Errorf("expected errMultipleYAMLDocuments, got %v", err)
				}
				if !strings.Contains(err.Error(), "multiple YAML documents") {
					t.Errorf("expected the error to name the problem, got %v", err)
				}
				if !strings.Contains(err.Error(), configPath) {
					t.Errorf("expected the error to name the file %s, got %v", configPath, err)
				}
			})
		}
	}
}

// loadConfigContent writes content to a temporary configuration file,
// loads it, and returns the loaded configuration.
func loadConfigContent(t *testing.T, content string) *Config {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return cfg
}

// TestLoad_DocumentSeparatorInsideBlockScalar verifies that a "---" line
// inside a block scalar is content, not a document separator (BUG-23).
func TestLoad_DocumentSeparatorInsideBlockScalar(t *testing.T) {
	content := `
commands:
  - name: "first"
    cmd: "app1"
    args:
      - |
        ---
        text
`
	cfg := loadConfigContent(t, content)
	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}
	if len(cfg.Commands[0].Args) != 1 || cfg.Commands[0].Args[0] != "---\ntext\n" {
		t.Errorf("expected the block scalar value to hold the --- line, got %v", cfg.Commands[0].Args)
	}
}

// TestLoad_DocumentSeparatorInsideQuotedScalar verifies that a "---"
// inside a double-quoted scalar (escaped newline) is content, not a
// document separator (BUG-23).
func TestLoad_DocumentSeparatorInsideQuotedScalar(t *testing.T) {
	content := `
commands:
  - name: "first"
    cmd: "echo\n---\nmore"
`
	cfg := loadConfigContent(t, content)
	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}
	if cfg.Commands[0].Cmd != "echo\n---\nmore" {
		t.Errorf("cmd: got %q, want %q", cfg.Commands[0].Cmd, "echo\n---\nmore")
	}
}

// TestLoad_DocumentRejectsGenuineSecondDocument verifies that a second
// document with content is rejected with the config path.
func TestLoad_DocumentRejectsGenuineSecondDocument(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "first"
    cmd: "app1"
---
commands:
  - name: "second"
    cmd: "app2"
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected an error for a file with a second document")
	}
	if !errors.Is(err, errMultipleYAMLDocuments) {
		t.Errorf("expected errMultipleYAMLDocuments, got %v", err)
	}
	if !strings.Contains(err.Error(), "multiple YAML documents") {
		t.Errorf("expected the error to name the problem, got %v", err)
	}
	if !strings.Contains(err.Error(), configPath) {
		t.Errorf("expected the error to name the file %s, got %v", configPath, err)
	}
}

// TestLoad_DocumentLeadingSeparatorOpensFirstDocument verifies that a
// leading "---" opens the first document.
func TestLoad_DocumentLeadingSeparatorOpensFirstDocument(t *testing.T) {
	content := `---
commands:
  - name: "first"
    cmd: "app1"
`
	cfg := loadConfigContent(t, content)
	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}
	if cfg.Commands[0].Name != "first" {
		t.Errorf("name: got %q, want %q", cfg.Commands[0].Name, "first")
	}
}

// TestLoad_DocumentTrailingSeparatorTolerated verifies that a trailing
// "---" with no following content is tolerated.
func TestLoad_DocumentTrailingSeparatorTolerated(t *testing.T) {
	content := `
commands:
  - name: "first"
    cmd: "app1"
---
`
	cfg := loadConfigContent(t, content)
	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}
}

// TestLoad_DocumentDurationViolationsTakePrecedence verifies that the
// duration violations are reported before the document detection.
func TestLoad_DocumentDurationViolationsTakePrecedence(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "first"
    cmd: "app1"
    delay: 1e10
---
commands: []
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected an error for an out-of-range duration")
	}
	if !errors.Is(err, ErrSecondsOutOfRange) {
		t.Errorf("expected ErrSecondsOutOfRange, got %v", err)
	}
	if errors.Is(err, errMultipleYAMLDocuments) {
		t.Errorf("the duration violation must take precedence, got %v", err)
	}
}

func TestLoad_RejectsOutOfRangeDuration(t *testing.T) {
	veryManyDigits := "1" + strings.Repeat("0", 80)
	underflowedDecimal := "0." + strings.Repeat("0", 400) + "1"

	tests := []struct {
		name    string
		setting string
		value   string
		want    string
	}{
		{"delay", "delay", "1e10", "1e10"},
		{"timeout", "timeout", "1e10", "1e10"},
		{"quoted string", "delay", `"1e10"`, "1e10"},
		{"explicit float tag", "delay", "!!float 1e10", "1e10"},
		{"very many digits", "delay", veryManyDigits, veryManyDigits},
		{"underflowed to zero", "delay", "1e-400", "1e-400"},
		{"quoted underflowed to zero", "delay", `"1e-400"`, "1e-400"},
		{"decimal underflowed to zero", "delay", underflowedDecimal, underflowedDecimal},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			content := `
commands:
  - name: "first"
    cmd: "app1"
    ` + testCase.setting + ": " + testCase.value + "\n"
			if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_, err := Load(configPath)
			if err == nil {
				t.Fatal("expected an error for an out-of-range duration")
			}
			if !errors.Is(err, ErrSecondsOutOfRange) {
				t.Errorf("expected ErrSecondsOutOfRange, got %v", err)
			}
			for _, want := range []string{testCase.setting, testCase.want, "first"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("expected the error to contain %q, got %v", want, err)
				}
			}
		})
	}
}

func TestLoad_ReportsEveryOutOfRangeValue(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "first"
    cmd: "app1"
    delay: 1e10
  - name: "second"
    cmd: "app2"
    timeout: 1e10
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected an error for the out-of-range values")
	}
	for _, want := range []string{"delay", "timeout", "1e10", "first", "second"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected the error to contain %q, got %v", want, err)
		}
	}
}

func TestLoad_RejectsOutOfRangeHealthCheck(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
		value   string
	}{
		{
			name: "interval",
			content: `
commands:
  - name: "first"
    cmd: "app1"
    health_check:
      command: "true"
      interval: 1e10
`,
			want:  "health_check.interval",
			value: "1e10",
		},
		{
			name: "timeout",
			content: `
commands:
  - name: "first"
    cmd: "app1"
    health_check:
      command: "true"
      timeout: 1e10
`,
			want:  "health_check.timeout",
			value: "1e10",
		},
		{
			name: "interval underflowed to zero",
			content: `
commands:
  - name: "first"
    cmd: "app1"
    health_check:
      command: "true"
      interval: 1e-400
`,
			want:  "health_check.interval",
			value: "1e-400",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(configPath, []byte(testCase.content), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_, err := Load(configPath)
			if err == nil {
				t.Fatal("expected an error for an out-of-range health check value")
			}
			if !errors.Is(err, ErrSecondsOutOfRange) {
				t.Errorf("expected ErrSecondsOutOfRange, got %v", err)
			}
			for _, want := range []string{testCase.want, testCase.value, "first"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("expected the error to contain %q, got %v", want, err)
				}
			}
		})
	}
}

func TestLoad_AcceptsValidDurations(t *testing.T) {
	tests := []struct {
		name        string
		settings    string
		wantDelay   time.Duration
		wantTimeout time.Duration
	}{
		{"whole seconds", "delay: 1\n    timeout: 30", time.Second, 30 * time.Second},
		{"fractional seconds", "delay: 0.5\n    timeout: 1.25", 500 * time.Millisecond, 1250 * time.Millisecond},
		{"zero", "delay: 0\n    timeout: 0", 0, 0},
		{"the smallest representable value", "delay: 0.000000001", time.Nanosecond, 0},
		{"the largest representable value", "delay: 9223372036.854775", time.Duration(9223372036854774784), 0},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			content := `
commands:
  - name: "first"
    cmd: "app1"
    ` + testCase.settings + "\n"
			if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			cfg, err := Load(configPath)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if len(cfg.Commands) != 1 {
				t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
			}
			if cfg.Commands[0].Delay.Duration != testCase.wantDelay {
				t.Errorf("delay: got %v, want %v", cfg.Commands[0].Delay.Duration, testCase.wantDelay)
			}
			if cfg.Commands[0].Timeout.Duration != testCase.wantTimeout {
				t.Errorf("timeout: got %v, want %v", cfg.Commands[0].Timeout.Duration, testCase.wantTimeout)
			}
		})
	}
}

func TestLoad_KeepsRefusingInvalidDurations(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		wantErr  error
	}{
		{"not a number", "delay: abc", ErrInvalidSecondsFormat},
		{"not a number in a string", "delay: \"abc\"", ErrInvalidSecondsFormat},
		{"not a number at all", "delay: NaN", ErrSecondsNotANumber},
		{"infinite", "delay: Inf", ErrSecondsInfinite},
		{"negative", "delay: -5", ErrSecondsNegative},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			content := `
commands:
  - name: "first"
    cmd: "app1"
    ` + testCase.settings + "\n"
			if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_, err := Load(configPath)
			if err == nil {
				t.Fatal("expected an error for an invalid duration")
			}
			if !errors.Is(err, testCase.wantErr) {
				t.Errorf("error: got %v, want %v", err, testCase.wantErr)
			}
		})
	}
}

func TestResolveEnvVars_CrossReferences(t *testing.T) {
	t.Setenv("TEST_HOST", "localhost")

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "app"
    cmd: "$TEST_HOST"
    args: ["--url", "http://$HOST:$PORT"]
    env:
      HOST: "$TEST_HOST"
      PORT: "8080"
      URL: "http://$HOST:$PORT"
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cmd := cfg.Commands[0]
	if cmd.Env["HOST"] != "localhost" {
		t.Errorf("env HOST: got %q, want %q", cmd.Env["HOST"], "localhost")
	}
	if cmd.Env["URL"] != "http://localhost:8080" {
		t.Errorf("env URL: got %q, want %q", cmd.Env["URL"], "http://localhost:8080")
	}
	// The arguments are resolved against the env map of the command and
	// against the environment of the process.
	if cmd.Args[1] != "http://localhost:8080" {
		t.Errorf("arg: got %q, want %q", cmd.Args[1], "http://localhost:8080")
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", cfg.Warnings)
	}
}

func TestResolveEnvVars_MissingVariableIsReported(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "app"
    cmd: "app"
    args: ["--port", "${TEST_MISSING_PORT}"]
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Commands[0].Args[1] != "" {
		t.Errorf("arg: got %q, want an empty string", cfg.Commands[0].Args[1])
	}
	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %v", cfg.Warnings)
	}
	if !strings.Contains(cfg.Warnings[0], "TEST_MISSING_PORT") {
		t.Errorf("expected the warning to name the variable, got %q", cfg.Warnings[0])
	}
}

func TestResolveEnvVars_UnsupportedFormIsReported(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "app"
    cmd: "app"
    args: ["${TEST_UNSUPPORTED:=x}", "${TEST_UNSUPPORTED:=x}", "${TEST_OTHER:+y}"]
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Commands[0].Args; got[0] != "" || got[1] != "" || got[2] != "" {
		t.Errorf("args: got %v, want empty strings", got)
	}
	want := []string{
		`command "app": unsupported environment reference form "${TEST_OTHER:+y}" is not supported`,
		`command "app": unsupported environment reference form "${TEST_UNSUPPORTED:=x}" is not supported`,
	}
	if !slices.Equal(cfg.Warnings, want) {
		t.Errorf("warnings: got %v, want %v", cfg.Warnings, want)
	}
}

func TestResolveEnvVars_RequiredVariable(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "app"
    cmd: "app"
    args: ["--port", "${TEST_REQUIRED_PORT:?the port is required}"]
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected an error for a missing required variable")
	}
	if !strings.Contains(err.Error(), "the port is required") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResolveEnvVars_SelfReferenceUsesInheritedValue(t *testing.T) {
	t.Setenv("TEST_PATH", "/usr/bin")

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "app"
    cmd: "app"
    env:
      TEST_PATH: "/opt/bin:$TEST_PATH"
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Commands[0].Env["TEST_PATH"]; got != "/opt/bin:/usr/bin" {
		t.Errorf("env TEST_PATH: got %q, want %q", got, "/opt/bin:/usr/bin")
	}
}

func TestResolveEnvVars_Cycle(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "app"
    cmd: "app"
    env:
      A: "$B"
      B: "$A"
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected an error for a cycle in the env map")
	}
	if !strings.Contains(err.Error(), "cycle") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDuration_InvalidTypeReportsLine(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "web"
    cmd: "app"
    timeout:
      a: b
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected an error for a duration that is not a number")
	}
	if !strings.Contains(err.Error(), "line 6") {
		t.Errorf("expected the error to point to the line, got %v", err)
	}
}

func TestFullCommand(t *testing.T) {
	cmd := Command{
		Cmd:   "echo",
		Args:  []string{"hello", "world"},
		Shell: false,
	}
	full := cmd.FullCommand()
	expected := []string{"echo", "hello", "world"}
	if len(full) != len(expected) {
		t.Fatalf("len: got %d, want %d", len(full), len(expected))
	}
	for i := range expected {
		if full[i] != expected[i] {
			t.Errorf("[%d]: got %q, want %q", i, full[i], expected[i])
		}
	}
}

func TestFullCommand_Shell(t *testing.T) {
	cmd := Command{
		Cmd:   "echo hello && echo world",
		Args:  nil,
		Shell: true,
	}
	full := cmd.FullCommand()
	if len(full) != 3 {
		t.Fatalf("len: got %d, want 3", len(full))
	}
	// Shell can be any valid shell path, just check it's not empty and args are correct
	if full[0] == "" {
		t.Errorf("shell path is empty")
	}
	if full[1] != "-c" {
		t.Errorf("arg[1]: got %q, want -c", full[1])
	}
	if full[2] != "echo hello && echo world" {
		t.Errorf("arg[2]: got %q, want 'echo hello && echo world'", full[2])
	}
}

func TestFullCommand_Shell_QuotedArgs(t *testing.T) {
	// The arguments must be quoted, so that each of them stays a single
	// word and the shell does not interpret their content.
	cmd := Command{
		Cmd:   "echo",
		Args:  []string{"hello world", "it's"},
		Shell: true,
	}

	full := cmd.FullCommand()

	// The shell and its flags differ per platform, the command string with
	// the quoted arguments is the last element.
	commandString := full[len(full)-1]
	want := `echo 'hello world' 'it'\''s'`
	if runtime.GOOS == "windows" {
		want = `echo "hello world" "it's"`
	}
	if commandString != want {
		t.Errorf("command string: got %q, want %q", commandString, want)
	}
}

func TestFullCommand_ShellWindowsUsesCmd(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows shell test")
	}

	cmd := Command{
		Cmd:   "echo",
		Args:  []string{"hello"},
		Shell: true,
	}

	full := cmd.FullCommand()
	if len(full) != 4 {
		t.Fatalf("len: got %d, want 4", len(full))
	}
	if full[1] != "/S" || full[2] != "/C" {
		t.Errorf("flags: got %q %q, want /S /C", full[1], full[2])
	}
}

func TestParseSeconds(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected float64
		wantErr  error
	}{
		{"integer", "5", 5, nil},
		{"fraction", "0.25", 0.25, nil},
		{"zero", "0", 0, nil},
		{"invalid format", "abc", 0, ErrInvalidSecondsFormat},
		{"empty", "", 0, ErrInvalidSecondsFormat},
		{"not a number", "NaN", 0, ErrSecondsNotANumber},
		{"infinite", "Inf", 0, ErrSecondsInfinite},
		{"negative", "-5", 0, ErrSecondsNegative},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			seconds, err := ParseSeconds(testCase.input)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) {
					t.Fatalf("error: got %v, want %v", err, testCase.wantErr)
				}

				return
			}
			if err != nil {
				t.Fatalf("ParseSeconds: %v", err)
			}
			if seconds != testCase.expected {
				t.Errorf("seconds: got %v, want %v", seconds, testCase.expected)
			}
		})
	}
}

func TestStringOrList_UnmarshalYAML_ScalarNode(t *testing.T) {
	node := &yaml.Node{Kind: yaml.ScalarNode, Value: "hello"}
	var s StringOrList
	if err := s.UnmarshalYAML(node); err != nil {
		t.Errorf("scalar node: unexpected error: %v", err)
	}
	if len(s) != 1 || s[0] != "hello" {
		t.Errorf("scalar node: got %v, want [hello]", s)
	}
}

func TestStringOrList_UnmarshalYAML_SequenceNode(t *testing.T) {
	// YAML represents arrays as sequence nodes
	node := &yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "a"},
			{Kind: yaml.ScalarNode, Value: "b"},
		},
	}
	var s StringOrList
	if err := s.UnmarshalYAML(node); err != nil {
		t.Errorf("sequence node: unexpected error: %v", err)
	}
	if len(s) != 2 || s[0] != "a" || s[1] != "b" {
		t.Errorf("sequence node: got %v, want [a b]", s)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	yamlContent := `
commands:
  - name: "test-cmd"
    cmd: "echo"
    args: ["hello"]
    delay: 0.5
    timeout: 5
    env:
      TEST_VAR: "value"
    cwd: "/tmp"
    detach: true
    shell: false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	outPath := filepath.Join(tmpDir, "out.yaml")
	if err = cfg.Save(outPath); err != nil {
		t.Fatalf("Save: %v", err)
	}

	cfg2, err := Load(outPath)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}

	if len(cfg2.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg2.Commands))
	}

	checkCommand(t, cfg2.Commands[0])
}

func TestSave_EmptyConfig(t *testing.T) {
	cfg := &Config{Commands: []Command{}}

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "empty.yaml")
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("Save: %v", err)
	}

	cfg2, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if len(cfg2.Commands) != 0 {
		t.Errorf("expected 0 commands, got %d", len(cfg2.Commands))
	}
}

func TestConfig_AddCommand(t *testing.T) {
	cfg := &Config{Commands: []Command{{Name: "a", Cmd: "echo"}}}

	if err := cfg.AddCommand(Command{Name: "b", Cmd: "ls", Args: []string{"-la"}}); err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	if len(cfg.Commands) != 2 {
		t.Fatalf("expected 2 commands, got %d", len(cfg.Commands))
	}
	added := cfg.GetCommand("b")
	if added == nil {
		t.Fatal("command b not found")
	}
	if added.Cmd != "ls" {
		t.Errorf("cmd: got %q, want %q", added.Cmd, "ls")
	}
	if len(added.Args) != 1 || added.Args[0] != "-la" {
		t.Errorf("args: got %v, want [-la]", added.Args)
	}
}

func TestConfig_AddCommand_DuplicateName(t *testing.T) {
	cfg := &Config{Commands: []Command{{Name: "a", Cmd: "echo"}}}

	err := cfg.AddCommand(Command{Name: "a", Cmd: "ls"})
	if err == nil {
		t.Fatal("expected error for duplicate command name")
	}
	if len(cfg.Commands) != 1 {
		t.Errorf("expected 1 command, got %d", len(cfg.Commands))
	}
}

func TestConfig_AddCommand_Invalid(t *testing.T) {
	cfg := &Config{}

	if err := cfg.AddCommand(Command{Name: "", Cmd: "echo"}); err == nil {
		t.Error("expected error for empty command name")
	}
	if err := cfg.AddCommand(Command{Name: "a"}); err == nil {
		t.Error("expected error for missing cmd")
	}
	if len(cfg.Commands) != 0 {
		t.Errorf("expected 0 commands, got %d", len(cfg.Commands))
	}
}

func TestConfig_AddCommand_InvalidDependency(t *testing.T) {
	cfg := &Config{
		Commands: []Command{{Name: "a", Cmd: "echo", Args: StringOrList{"hello"}}},
		Warnings: []string{"pre-existing warning"},
	}

	err := cfg.AddCommand(Command{Name: "b", Cmd: "echo", DependsOn: []string{"missing"}})
	if err == nil {
		t.Fatal("expected error for missing dependency")
	}
	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}
	if cfg.Commands[0].Name != "a" || cfg.Commands[0].Cmd != "echo" ||
		len(cfg.Commands[0].Args) != 1 || cfg.Commands[0].Args[0] != "hello" {
		t.Errorf("expected original command to be restored, got %+v", cfg.Commands[0])
	}
	if len(cfg.Warnings) != 1 || cfg.Warnings[0] != "pre-existing warning" {
		t.Errorf("expected Warnings to be restored, got %v", cfg.Warnings)
	}
}

// TestConfig_AddCommand_FailureLeavesWarningsUnchanged verifies that a failed
// AddCommand leaves Warnings unchanged, so a failed add has no observable
// side effects on the configuration's warnings list (BUG-10, FR-9).
func TestConfig_AddCommand_FailureLeavesWarningsUnchanged(t *testing.T) {
	cfg := &Config{
		Commands: []Command{{Name: "a", Cmd: "echo"}},
		Warnings: []string{"pre-existing warning"},
	}

	originalWarnings := make([]string, len(cfg.Warnings))
	copy(originalWarnings, cfg.Warnings)

	err := cfg.AddCommand(Command{Name: "a", Cmd: "ls"}) // duplicate name
	if err == nil {
		t.Fatal("expected error for duplicate command name")
	}

	if len(cfg.Commands) != 1 {
		t.Errorf("expected 1 command, got %d", len(cfg.Commands))
	}
	if len(cfg.Warnings) != len(originalWarnings) {
		t.Errorf("expected %d warnings, got %d: %v", len(originalWarnings), len(cfg.Warnings), cfg.Warnings)
	}
	for i := range originalWarnings {
		if cfg.Warnings[i] != originalWarnings[i] {
			t.Errorf("warning %d: got %q, want %q", i, cfg.Warnings[i], originalWarnings[i])
		}
	}
}

func TestConfig_RemoveCommand(t *testing.T) {
	cfg := &Config{
		Commands: []Command{
			{Name: "a", Cmd: "echo"},
			{Name: "b", Cmd: "ls"},
		},
	}

	if err := cfg.RemoveCommand("a", false); err != nil {
		t.Fatalf("RemoveCommand: %v", err)
	}

	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}
	if cfg.Commands[0].Name != "b" {
		t.Errorf("expected command b, got %q", cfg.Commands[0].Name)
	}
}

func TestConfig_RemoveCommand_NotFound(t *testing.T) {
	cfg := &Config{Commands: []Command{{Name: "a", Cmd: "echo"}}}

	err := cfg.RemoveCommand("missing", false)
	if err == nil {
		t.Fatal("expected error for missing command")
	}
	if len(cfg.Commands) != 1 {
		t.Errorf("expected 1 command, got %d", len(cfg.Commands))
	}
}

func TestDelaySeconds_MarshalYAML(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     time.Duration
	}{
		{500 * time.Millisecond, 500 * time.Millisecond},
		{5 * time.Second, 5 * time.Second},
		{2500 * time.Millisecond, 2500 * time.Millisecond},
		{0, 0},
	}

	for _, testCase := range tests {
		d := DelaySeconds{Duration: testCase.duration}
		out, err := yaml.Marshal(d)
		if err != nil {
			t.Fatalf("yaml.Marshal: %v", err)
		}

		var decoded DelaySeconds
		if err := yaml.Unmarshal(out, &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal: %v", err)
		}
		if decoded.Duration != testCase.want {
			t.Errorf("duration: got %v, want %v", decoded.Duration, testCase.want)
		}
	}
}

func TestTimeoutSeconds_MarshalYAML(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     time.Duration
	}{
		{5 * time.Second, 5 * time.Second},
		{1500 * time.Millisecond, 1500 * time.Millisecond},
		{0, 0},
	}

	for _, testCase := range tests {
		d := TimeoutSeconds{Duration: testCase.duration}
		out, err := yaml.Marshal(d)
		if err != nil {
			t.Fatalf("yaml.Marshal: %v", err)
		}

		var decoded TimeoutSeconds
		if err := yaml.Unmarshal(out, &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal: %v", err)
		}
		if decoded.Duration != testCase.want {
			t.Errorf("duration: got %v, want %v", decoded.Duration, testCase.want)
		}
	}
}

func TestStringOrList_UnmarshalYAML_InvalidType(t *testing.T) {
	// Mapping node is not a valid type for StringOrList
	node := &yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "key"},
			{Kind: yaml.ScalarNode, Value: "value"},
		},
	}
	var s StringOrList
	if err := s.UnmarshalYAML(node); err == nil {
		t.Error("mapping node: expected error, got nil")
	}
}

func TestLoad_ArgsAndDependsOn_AsSingleString(t *testing.T) {
	yamlContent := `
commands:
  - name: "step-1"
    cmd: "echo"
    args: "step-1"
    detach: true
  - name: "test-cmd"
    cmd: "echo"
    args: "hello"
    depends_on: "step-1"
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(cfg.Commands) != 2 {
		t.Fatalf("expected 2 commands, got %d", len(cfg.Commands))
	}

	cmd := cfg.Commands[1]
	if len(cmd.Args) != 1 || cmd.Args[0] != "hello" {
		t.Errorf("args: got %v, want [hello]", cmd.Args)
	}
	if len(cmd.DependsOn) != 1 || cmd.DependsOn[0] != "step-1" {
		t.Errorf("depends_on: got %v, want [step-1]", cmd.DependsOn)
	}
}

func TestDelaySeconds_InvalidValues(t *testing.T) {
	tests := []struct {
		input string
	}{
		{"NaN"},
		{"Inf"},
		{"-1"},
		{"-0.5"},
	}

	for _, tc := range tests {
		var d DelaySeconds
		node := &yaml.Node{Kind: yaml.ScalarNode, Value: tc.input}
		err := d.UnmarshalYAML(node)
		if err == nil {
			t.Errorf("input %q: expected error, got nil", tc.input)
		}
	}
}

func TestTimeoutSeconds_InvalidValues(t *testing.T) {
	tests := []struct {
		input string
	}{
		{"NaN"},
		{"Inf"},
		{"-1"},
		{"-0.5"},
	}

	for _, tc := range tests {
		var d TimeoutSeconds
		node := &yaml.Node{Kind: yaml.ScalarNode, Value: tc.input}
		err := d.UnmarshalYAML(node)
		if err == nil {
			t.Errorf("input %q: expected error, got nil", tc.input)
		}
	}
}

func TestLoadRaw(t *testing.T) {
	yamlContent := `
commands:
  - name: "test-cmd"
    cmd: "$HOME/bin/app"
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	// LoadRaw must not expand $HOME
	cfg, err := LoadRaw(configPath)
	if err != nil {
		t.Fatalf("LoadRaw: %v", err)
	}

	if cmd := cfg.Commands[0]; cmd.Cmd != "$HOME/bin/app" {
		t.Errorf("cmd: got %q, want %q (env vars should not be expanded)", cmd.Cmd, "$HOME/bin/app")
	}
}

func TestConfig_RemoveCommand_WithDependents(t *testing.T) {
	cfg := &Config{
		Commands: []Command{
			{Name: "a", Cmd: "echo"},
			{Name: "b", Cmd: "echo", DependsOn: []string{"a"}},
		},
	}

	err := cfg.RemoveCommand("a", false)
	if err == nil {
		t.Error("expected error when removing command with dependents")
	}
	if len(cfg.Commands) != 2 {
		t.Errorf("expected 2 commands, got %d", len(cfg.Commands))
	}
}

func TestConfig_RemoveCommand_Cascade(t *testing.T) {
	cfg := &Config{
		Commands: []Command{
			{Name: "a", Cmd: "echo"},
			{Name: "b", Cmd: "echo", DependsOn: []string{"a"}},
			{Name: "c", Cmd: "echo", DependsOn: []string{"b"}},
			{Name: "d", Cmd: "echo"},
		},
	}

	if err := cfg.RemoveCommand("a", true); err != nil {
		t.Fatalf("RemoveCommand cascade: %v", err)
	}

	if len(cfg.Commands) != 1 || cfg.Commands[0].Name != "d" {
		t.Errorf("expected only command d to remain, got %v", cfg.Commands)
	}
}

func TestConfig_RemoveCommand_Cascade_LeavesIndependent(t *testing.T) {
	cfg := &Config{
		Commands: []Command{
			{Name: "a", Cmd: "echo"},
			{Name: "b", Cmd: "echo", DependsOn: []string{"a"}},
			{Name: "c", Cmd: "echo"},
		},
	}

	if err := cfg.RemoveCommand("b", true); err != nil {
		t.Fatalf("RemoveCommand cascade: %v", err)
	}

	if len(cfg.Commands) != 2 {
		t.Errorf("expected 2 commands, got %d", len(cfg.Commands))
	}
	if cfg.GetCommand("a") == nil || cfg.GetCommand("c") == nil {
		t.Error("expected commands a and c to remain")
	}
}

// TestConfig_RemoveCommand_CyclicCascadeReturnsError verifies that a
// hand-built cyclic configuration (A depends on B and B depends on A) is
// refused by a cascade removal with a defined error, without panic and
// without mutation (BUG-21).
func TestConfig_RemoveCommand_CyclicCascadeReturnsError(t *testing.T) {
	cfg := &Config{Commands: []Command{
		{Name: "a", Cmd: "echo", DependsOn: StringOrList{"b"}},
		{Name: "b", Cmd: "echo", DependsOn: StringOrList{"a"}},
	}}

	err := cfg.RemoveCommand("a", true)
	if err == nil {
		t.Fatal("expected an error for a cyclic configuration")
	}
	if !strings.Contains(err.Error(), `cannot remove "a": dependency cycle detected involving`) {
		t.Errorf("expected the cycle error, got %v", err)
	}
	if len(cfg.Commands) != 2 {
		t.Errorf("expected the commands to stay unchanged, got %d", len(cfg.Commands))
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("expected the warnings to stay unchanged, got %v", cfg.Warnings)
	}
}

// TestConfig_RemoveCommand_SelfDependencyCycleReturnsError verifies
// that removing a command that depends on itself is refused with a
// cycle error.
func TestConfig_RemoveCommand_SelfDependencyCycleReturnsError(t *testing.T) {
	cfg := &Config{Commands: []Command{
		{Name: "a", Cmd: "echo", DependsOn: StringOrList{"a"}},
	}}

	err := cfg.RemoveCommand("a", true)
	if err == nil {
		t.Fatal("expected an error for a self dependency")
	}
	if !strings.Contains(err.Error(), "dependency cycle detected") {
		t.Errorf("expected the cycle error, got %v", err)
	}
	if len(cfg.Commands) != 1 {
		t.Errorf("expected the commands to stay unchanged, got %d", len(cfg.Commands))
	}
}

// TestConfig_RemoveCommand_NonCascadeDependentsErrorUnchanged verifies
// that removing a command with direct dependents without cascade returns
// the existing error and leaves the configuration unchanged.
func TestConfig_RemoveCommand_NonCascadeDependentsErrorUnchanged(t *testing.T) {
	cfg := &Config{Commands: []Command{
		{Name: "a", Cmd: "echo"},
		{Name: "b", Cmd: "echo", DependsOn: StringOrList{"a"}},
	}}

	err := cfg.RemoveCommand("a", false)
	if err == nil {
		t.Fatal("expected an error for a command with dependents")
	}
	if !errors.Is(err, errCommandCannotBeRemoved) {
		t.Errorf("expected errCommandCannotBeRemoved, got %v", err)
	}
	if len(cfg.Commands) != 2 {
		t.Errorf("expected the commands to stay unchanged, got %d", len(cfg.Commands))
	}
}

// TestConfig_RemoveCommand_RefreshesWarnings verifies that a successful
// removal recomputes the warnings: the removed command's warning is gone
// and the unrelated warning remains.
func TestConfig_RemoveCommand_RefreshesWarnings(t *testing.T) {
	cfg := &Config{Commands: []Command{
		{Name: "a", Cmd: "echo", ShellPath: "/bin/bash"},
		{Name: "b", Cmd: "echo", ShellPath: "/bin/bash"},
	}}

	if err := cfg.RemoveCommand("a", false); err != nil {
		t.Fatalf("RemoveCommand: %v", err)
	}

	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %v", cfg.Warnings)
	}
	if !strings.Contains(cfg.Warnings[0], `"b"`) {
		t.Errorf("expected the warning of command b, got %q", cfg.Warnings[0])
	}
	if strings.Contains(cfg.Warnings[0], `"a"`) {
		t.Errorf("expected the removed command's warning to be gone, got %q", cfg.Warnings[0])
	}
}

// TestConfig_RemoveCommand_ValidationErrorRollsBack verifies that when
// recomputing the warnings after a removal fails, the commands and
// warnings are rolled back.
func TestConfig_RemoveCommand_ValidationErrorRollsBack(t *testing.T) {
	cfg := &Config{Commands: []Command{
		{Name: "a", Cmd: "echo"},
		{Name: "b"},
	}}

	err := cfg.RemoveCommand("a", false)
	if err == nil {
		t.Fatal("expected an error because the remaining command is invalid")
	}
	if len(cfg.Commands) != 2 {
		t.Errorf("expected the commands to be rolled back, got %d", len(cfg.Commands))
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("expected the warnings to stay unchanged, got %v", cfg.Warnings)
	}
}

// TestConfig_RemoveCommand_PreservesEnvWarningsOfRemainingCommands verifies
// that RemoveCommand retains the environment expansion warnings of the
// remaining commands and drops the warnings of the removed command (T071,
// FR-029, US5 AC6, SC-016).
func TestConfig_RemoveCommand_PreservesEnvWarningsOfRemainingCommands(t *testing.T) {
	const keeperVar = "LAUNCH_MAESTRO_T071_KEEPER_UNSET"
	const removedVar = "LAUNCH_MAESTRO_T071_REMOVED_UNSET"

	yamlContent := `
commands:
  - name: "keeper"
    cmd: "echo"
    args:
      - "${` + keeperVar + `}"
      - "${` + keeperVar + `+extra}"
  - name: "removed"
    cmd: "echo"
    args: ["${` + removedVar + `}"]
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// The load produced a missing-variable warning and an
	// unsupported-form warning for the keeper command, and a
	// missing-variable warning for the removed one.
	if len(cfg.Warnings) != 3 {
		t.Fatalf("expected 3 warnings after Load, got %v", cfg.Warnings)
	}

	if err := cfg.RemoveCommand("removed", false); err != nil {
		t.Fatalf("RemoveCommand: %v", err)
	}

	joined := strings.Join(cfg.Warnings, "\n")

	// The environment warnings of the remaining command are retained,
	// both the missing-variable and the unsupported-form warning.
	if !strings.Contains(joined, fmt.Sprintf(missingEnvVarWarningFormat, "keeper", keeperVar)) {
		t.Errorf("the missing-variable warning of the remaining command must be retained, got %v", cfg.Warnings)
	}
	if !strings.Contains(joined, fmt.Sprintf(unsupportedFormWarningFormat, "keeper", "${"+keeperVar+"+extra}")) {
		t.Errorf("the unsupported-form warning of the remaining command must be retained, got %v", cfg.Warnings)
	}

	// The warnings of the removed command are dropped.
	if strings.Contains(joined, "removed") || strings.Contains(joined, removedVar) {
		t.Errorf("the warnings of the removed command must be dropped, got %v", cfg.Warnings)
	}
}

// TestConfig_AddCommand_PreservesEnvWarnings verifies that AddCommand
// retains the environment expansion warnings of the commands that were
// already present (T071, FR-029, SC-016).
func TestConfig_AddCommand_PreservesEnvWarnings(t *testing.T) {
	const keeperVar = "LAUNCH_MAESTRO_T071_ADD_KEEPER_UNSET"

	yamlContent := `
commands:
  - name: "keeper"
    cmd: "echo"
    args: ["${` + keeperVar + `}"]
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning after Load, got %v", cfg.Warnings)
	}

	if err := cfg.AddCommand(Command{Name: "added", Cmd: "echo"}); err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	joined := strings.Join(cfg.Warnings, "\n")
	if !strings.Contains(joined, fmt.Sprintf(missingEnvVarWarningFormat, "keeper", keeperVar)) {
		t.Errorf("the environment warning of the existing command must be retained, got %v", cfg.Warnings)
	}
}

// TestEnvWarningFormatMarkerConsistency verifies that the markers used to
// identify the environment expansion warnings match the warning formats, so
// the retention in RemoveCommand and AddCommand cannot silently drift (T071).
func TestEnvWarningFormatMarkerConsistency(t *testing.T) {
	missing := fmt.Sprintf(missingEnvVarWarningFormat, "cmd", "VAR")
	if !strings.HasPrefix(missing, `command "cmd"`+missingEnvVarWarningMarker) {
		t.Errorf("the missing-variable marker does not match the format: %q", missing)
	}

	unsupported := fmt.Sprintf(unsupportedFormWarningFormat, "cmd", "${VAR+extra}")
	if !strings.HasPrefix(unsupported, `command "cmd"`+unsupportedFormWarningMarker) {
		t.Errorf("the unsupported-form marker does not match the format: %q", unsupported)
	}

	name, tail, ok := splitCommandWarning(missing)
	if !ok || name != "cmd" || !strings.HasPrefix(tail, missingEnvVarWarningMarker) {
		t.Errorf("splitCommandWarning(%q): got name=%q tail=%q ok=%v", missing, name, tail, ok)
	}

	if _, _, ok := splitCommandWarning("timeout ignored for detached command"); ok {
		t.Error("splitCommandWarning must reject warnings without the command prefix")
	}
}

func TestLoad_RejectsUnknownFields(t *testing.T) {
	yamlContent := `
commands:
  - name: "test"
    cmd: "echo"
    depend_on: ["none"]
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for unknown field depend_on")
	}
	if !strings.Contains(err.Error(), "depend_on") {
		t.Errorf("expected error mentioning depend_on, got %v", err)
	}
}

func TestSave_CreatesParentDirectoriesAndRestrictsPermissions(t *testing.T) {
	cfg := &Config{Commands: []Command{{Name: "a", Cmd: "echo"}}}

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "nested", "dir", "config.yaml")
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("Save: %v", err)
	}

	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.IsDir() {
		t.Error("expected a file, got a directory")
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("permissions: got %o, want 0600", info.Mode().Perm())
	}

	// No temporary files must be left behind.
	entries, err := os.ReadDir(filepath.Dir(configPath))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".launch-maestro-") {
			t.Errorf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestLoad_WarnsTimeoutWithDetach(t *testing.T) {
	// detach defaults to true, so a timeout is ignored and must produce a
	// warning whether detach is set explicitly or not.
	assertWarningTable(t,
		"commands:\n  - name: \"test\"\n    cmd: \"echo\"\n    timeout: 5\n",
		"timeout is ignored when detach is true",
		[]warningCase{
			{name: "detach true warns", line: "    detach: true\n", wantWarnings: 1},
			{name: "detach omitted warns", line: "", wantWarnings: 1},
			{name: "detach false does not warn", line: "    detach: false\n", wantWarnings: 0},
		})
}

func TestLoad_WarnsShellPathWithoutShell(t *testing.T) {
	// shell_path only applies to a command that runs through the shell, so
	// the setting is reported as ignored when shell is false (the default).
	assertWarningTable(t,
		"commands:\n  - name: \"test\"\n    cmd: \"echo\"\n    shell_path: \"/bin/bash\"\n",
		`command "test": shell_path has no effect unless shell is true`,
		[]warningCase{
			{name: "shell false warns", line: "    shell: false\n", wantWarnings: 1},
			{name: "shell omitted warns", line: "", wantWarnings: 1},
			{name: "shell true does not warn", line: "    shell: true\n", wantWarnings: 0},
		})
}

// warningCase describes one case of a warning check: the line appended to the
// configuration and the number of warnings it must produce.
type warningCase struct {
	name         string
	line         string
	wantWarnings int
}

// assertWarningTable loads the configuration built from the given prefix and
// the line of every case, and checks the number of warnings and the text of the
// first one.
func assertWarningTable(t *testing.T, prefix, wantText string, cases []warningCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(configPath, []byte(prefix+testCase.line), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			cfg, err := Load(configPath)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			if len(cfg.Warnings) != testCase.wantWarnings {
				t.Fatalf("expected %d warning(s), got %d: %v", testCase.wantWarnings, len(cfg.Warnings), cfg.Warnings)
			}
			if testCase.wantWarnings > 0 && !strings.Contains(cfg.Warnings[0], wantText) {
				t.Errorf("unexpected warning: %q", cfg.Warnings[0])
			}
		})
	}
}

func TestLoad_HealthCheck(t *testing.T) {
	yamlContent := `
commands:
  - name: "db"
    cmd: "postgres"
    health_check:
      command: ["pg_isready"]
      interval: 2
      timeout: 30
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cmd := cfg.Commands[0]
	if cmd.HealthCheck == nil {
		t.Fatal("expected health check to be parsed")
	}
	if len(cmd.HealthCheck.Command) != 1 || cmd.HealthCheck.Command[0] != "pg_isready" {
		t.Errorf("health check command: got %v, want [pg_isready]", cmd.HealthCheck.Command)
	}
	if cmd.HealthCheck.Interval.Duration != 2*time.Second {
		t.Errorf("health check interval: got %v, want 2s", cmd.HealthCheck.Interval.Duration)
	}
	if cmd.HealthCheck.Timeout.Duration != 30*time.Second {
		t.Errorf("health check timeout: got %v, want 30s", cmd.HealthCheck.Timeout.Duration)
	}
}

func TestLoad_HealthCheckDefaults(t *testing.T) {
	yamlContent := `
commands:
  - name: "db"
    cmd: "postgres"
    health_check:
      command: "pg_isready"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	hc := cfg.Commands[0].HealthCheck
	if hc.Interval.Duration != defaultHealthCheckInterval {
		t.Errorf("health check interval: got %v, want %v", hc.Interval.Duration, defaultHealthCheckInterval)
	}
	if hc.Timeout.Duration != defaultHealthCheckTimeout {
		t.Errorf("health check timeout: got %v, want %v", hc.Timeout.Duration, defaultHealthCheckTimeout)
	}
}

func TestLoad_HealthCheckMissingCommand(t *testing.T) {
	yamlContent := `
commands:
  - name: "db"
    cmd: "postgres"
    health_check:
      interval: 2
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected error for health check without command")
	}
	if !strings.Contains(err.Error(), "health check command is required") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestConfigPrepareForRun_ExpandsRawPlaceholders verifies that
// PrepareForRun expands the raw placeholders once and marks the config
// as resolved (T033).
func TestConfigPrepareForRun_ExpandsRawPlaceholders(t *testing.T) {
	t.Setenv("LM_TEST_CONFIG_VAR", "expanded")

	cfg := &Config{Commands: []Command{{
		Name: "show",
		Cmd:  "echo",
		Args: StringOrList{"$LM_TEST_CONFIG_VAR"},
	}}}

	if err := cfg.PrepareForRun(); err != nil {
		t.Fatalf("PrepareForRun: %v", err)
	}
	if got := cfg.Commands[0].Args[0]; got != "expanded" {
		t.Errorf("arg: got %q, want %q", got, "expanded")
	}
	if !cfg.envResolved {
		t.Error("expected envResolved to be true after PrepareForRun")
	}

	// Idempotent: a second call does not expand again.
	if err := cfg.PrepareForRun(); err != nil {
		t.Fatalf("second PrepareForRun: %v", err)
	}
	if got := cfg.Commands[0].Args[0]; got != "expanded" {
		t.Errorf("arg after the second PrepareForRun: got %q, want %q", got, "expanded")
	}
}

// TestConfigPrepareForRun_AppliesDefaults verifies that
// PrepareForRun applies the defaults: detach true, an empty env map for
// every command and the default health check interval and timeout
// (T033).
func TestConfigPrepareForRun_AppliesDefaults(t *testing.T) {
	cfg := &Config{Commands: []Command{{
		Name:        "probe",
		Cmd:         "true",
		HealthCheck: &HealthCheck{Command: StringOrList{"true"}},
	}}}

	if err := cfg.PrepareForRun(); err != nil {
		t.Fatalf("PrepareForRun: %v", err)
	}

	cmd := cfg.Commands[0]
	if cmd.Detach == nil || *cmd.Detach != true {
		t.Errorf("detach: got %v, want the default true", cmd.Detach)
	}
	if cmd.Env == nil || len(cmd.Env) != 0 {
		t.Errorf("env: got %v, want an empty non-nil map", cmd.Env)
	}
	if cmd.HealthCheck.Interval.Duration != defaultHealthCheckInterval {
		t.Errorf("health check interval: got %v, want %v", cmd.HealthCheck.Interval.Duration, defaultHealthCheckInterval)
	}
	if cmd.HealthCheck.Timeout.Duration != defaultHealthCheckTimeout {
		t.Errorf("health check timeout: got %v, want %v", cmd.HealthCheck.Timeout.Duration, defaultHealthCheckTimeout)
	}
}

// TestConfigPrepareForRun_ExpansionError verifies that a failing
// expansion is returned and leaves envResolved false (T033).
func TestConfigPrepareForRun_ExpansionError(t *testing.T) {
	cfg := &Config{Commands: []Command{{
		Name: "bad",
		Cmd:  "true",
		Args: StringOrList{"${LM_TEST_CONFIG_MISSING_VAR:?required variable}"},
	}}}

	err := cfg.PrepareForRun()
	if err == nil {
		t.Fatal("expected an error")
	}
	if cfg.envResolved {
		t.Error("envResolved must remain false when the expansion fails")
	}
}

// TestLoad_MarksEnvResolvedAndLoadRawLeavesItUnresolved verifies that Load
// marks the config as envResolved and expands, while LoadRaw leaves the
// placeholders unresolved (T033).
func TestLoad_MarksEnvResolvedAndLoadRawLeavesItUnresolved(t *testing.T) {
	yamlContent := `
commands:
  - name: "test"
    cmd: "echo"
    args: ["${LM_TEST_CONFIG_VAR}"]
`
	t.Setenv("LM_TEST_CONFIG_VAR", "value")

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.envResolved {
		t.Error("Load must mark the config as envResolved")
	}
	if got := cfg.Commands[0].Args[0]; got != "value" {
		t.Errorf("arg: got %q, want %q", got, "value")
	}

	rawCfg, err := LoadRaw(configPath)
	if err != nil {
		t.Fatalf("LoadRaw: %v", err)
	}
	if rawCfg.envResolved {
		t.Error("LoadRaw must leave envResolved false")
	}
	if got := rawCfg.Commands[0].Args[0]; got != "${LM_TEST_CONFIG_VAR}" {
		t.Errorf("arg: got %q, want the raw placeholder", got)
	}
}
