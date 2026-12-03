package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg.Commands))
	}

	cmd := cfg.Commands[0]
	if cmd.Name != "test-cmd" {
		t.Errorf("name: got %q, want %q", cmd.Name, "test-cmd")
	}
	if cmd.Cmd != "echo" {
		t.Errorf("cmd: got %q, want %q", cmd.Cmd, "echo")
	}
	if len(cmd.Args) != 1 || cmd.Args[0] != "hello" {
		t.Errorf("args: got %v, want [hello]", cmd.Args)
	}
	if cmd.Delay.Duration != 500*time.Millisecond {
		t.Errorf("delay: got %v, want 500ms", cmd.Delay.Duration)
	}
	if cmd.Timeout.Duration != 5*time.Second {
		t.Errorf("timeout: got %v, want 5s", cmd.Timeout.Duration)
	}
	if cmd.Env["TEST_VAR"] != "value" {
		t.Errorf("env: got %v, want map[TEST_VAR:value]", cmd.Env)
	}
	if cmd.CWD != "/tmp" {
		t.Errorf("cwd: got %q, want /tmp", cmd.CWD)
	}
	if cmd.Detach == nil || !*cmd.Detach {
		t.Error("detach: expected true")
	}
	if cmd.Shell {
		t.Error("shell: expected false")
	}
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
	if err := os.WriteFile(configPath, []byte("invalid: yaml: ["), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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

func TestTimeoutSeconds_UnmarshalYAML(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
		wantErr  bool
	}{
		{"1.5", 1500 * time.Millisecond, false},
		{"0.25", 250 * time.Millisecond, false},
		{"0", 0, false},
		{"100", 100000 * time.Millisecond, false},
		{"invalid", 0, true},
	}

	for _, tc := range tests {
		var d TimeoutSeconds
		node := &yaml.Node{Kind: yaml.ScalarNode, Value: tc.input}
		err := d.UnmarshalYAML(node)
		if tc.wantErr {
			if err == nil {
				t.Errorf("input %q: expected error, got nil", tc.input)
			}
		} else {
			if err != nil {
				t.Errorf("input %q: unexpected error: %v", tc.input, err)
			}
			if d.Duration != tc.expected {
				t.Errorf("input %q: got %v, want %v", tc.input, d.Duration, tc.expected)
			}
		}
	}
}

func TestTimeoutSeconds_UnmarshalYAML_NumericTags(t *testing.T) {
	intNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "5"}
	var dInt TimeoutSeconds
	if err := dInt.UnmarshalYAML(intNode); err != nil {
		t.Errorf("int node: unexpected error: %v", err)
	}
	if dInt.Duration != 5000*time.Millisecond {
		t.Errorf("int node: got %v, want 5000ms", dInt.Duration)
	}

	floatNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: "2.5"}
	var dFloat TimeoutSeconds
	if err := dFloat.UnmarshalYAML(floatNode); err != nil {
		t.Errorf("float node: unexpected error: %v", err)
	}
	if dFloat.Duration != 2500*time.Millisecond {
		t.Errorf("float node: got %v, want 2500ms", dFloat.Duration)
	}
}

func TestDelaySeconds_UnmarshalYAML(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
		wantErr  bool
	}{
		{"1.5", 1500 * time.Millisecond, false},
		{"0.25", 250 * time.Millisecond, false},
		{"0", 0, false},
		{"100", 100000 * time.Millisecond, false},
		{"invalid", 0, true},
	}

	for _, tc := range tests {
		var d DelaySeconds
		node := &yaml.Node{Kind: yaml.ScalarNode, Value: tc.input}
		err := d.UnmarshalYAML(node)
		if tc.wantErr {
			if err == nil {
				t.Errorf("input %q: expected error, got nil", tc.input)
			}
		} else {
			if err != nil {
				t.Errorf("input %q: unexpected error: %v", tc.input, err)
			}
			if d.Duration != tc.expected {
				t.Errorf("input %q: got %v, want %v", tc.input, d.Duration, tc.expected)
			}
		}
	}
}

func TestDelaySeconds_UnmarshalYAML_NumericTags(t *testing.T) {
	// YAML represents unquoted numbers as scalar nodes with !!int / !!float tags
	intNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "5"}
	var dInt DelaySeconds
	if err := dInt.UnmarshalYAML(intNode); err != nil {
		t.Errorf("int node: unexpected error: %v", err)
	}
	if dInt.Duration != 5000*time.Millisecond {
		t.Errorf("int node: got %v, want 5000ms", dInt.Duration)
	}

	floatNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: "2.5"}
	var dFloat DelaySeconds
	if err := dFloat.UnmarshalYAML(floatNode); err != nil {
		t.Errorf("float node: unexpected error: %v", err)
	}
	if dFloat.Duration != 2500*time.Millisecond {
		t.Errorf("float node: got %v, want 2500ms", dFloat.Duration)
	}
}

func TestResolveEnvVars(t *testing.T) {
	os.Setenv("TEST_HOME", "/home/user")
	defer os.Unsetenv("TEST_HOME")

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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	outPath := filepath.Join(tmpDir, "out.yaml")
	if err := cfg.Save(outPath); err != nil {
		t.Fatalf("Save: %v", err)
	}

	cfg2, err := Load(outPath)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}

	if len(cfg2.Commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cfg2.Commands))
	}

	cmd := cfg2.Commands[0]
	if cmd.Name != "test-cmd" {
		t.Errorf("name: got %q, want %q", cmd.Name, "test-cmd")
	}
	if cmd.Cmd != "echo" {
		t.Errorf("cmd: got %q, want %q", cmd.Cmd, "echo")
	}
	if len(cmd.Args) != 1 || cmd.Args[0] != "hello" {
		t.Errorf("args: got %v, want [hello]", cmd.Args)
	}
	if cmd.Delay.Duration != 500*time.Millisecond {
		t.Errorf("delay: got %v, want 500ms", cmd.Delay.Duration)
	}
	if cmd.Timeout.Duration != 5*time.Second {
		t.Errorf("timeout: got %v, want 5s", cmd.Timeout.Duration)
	}
	if cmd.Env["TEST_VAR"] != "value" {
		t.Errorf("env: got %v, want map[TEST_VAR:value]", cmd.Env)
	}
	if cmd.CWD != "/tmp" {
		t.Errorf("cwd: got %q, want /tmp", cmd.CWD)
	}
	if cmd.Detach == nil || !*cmd.Detach {
		t.Error("detach: expected true")
	}
	if cmd.Shell {
		t.Error("shell: expected false")
	}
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
	cfg := &Config{Commands: []Command{{Name: "a", Cmd: "echo"}}}

	err := cfg.AddCommand(Command{Name: "b", Cmd: "echo", DependsOn: []string{"missing"}})
	if err == nil {
		t.Fatal("expected error for missing dependency")
	}
	if len(cfg.Commands) != 1 {
		t.Errorf("expected 1 command, got %d", len(cfg.Commands))
	}
}

func TestConfig_RemoveCommand(t *testing.T) {
	cfg := &Config{
		Commands: []Command{
			{Name: "a", Cmd: "echo"},
			{Name: "b", Cmd: "ls"},
		},
	}

	if err := cfg.RemoveCommand("a"); err != nil {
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

	err := cfg.RemoveCommand("missing")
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

	for _, tc := range tests {
		d := DelaySeconds{Duration: tc.duration}
		out, err := yaml.Marshal(d)
		if err != nil {
			t.Fatalf("yaml.Marshal: %v", err)
		}

		var decoded DelaySeconds
		if err := yaml.Unmarshal(out, &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal: %v", err)
		}
		if decoded.Duration != tc.want {
			t.Errorf("duration: got %v, want %v", decoded.Duration, tc.want)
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

	for _, tc := range tests {
		d := TimeoutSeconds{Duration: tc.duration}
		out, err := yaml.Marshal(d)
		if err != nil {
			t.Fatalf("yaml.Marshal: %v", err)
		}

		var decoded TimeoutSeconds
		if err := yaml.Unmarshal(out, &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal: %v", err)
		}
		if decoded.Duration != tc.want {
			t.Errorf("duration: got %v, want %v", decoded.Duration, tc.want)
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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

	err := cfg.RemoveCommand("a")
	if err == nil {
		t.Error("expected error when removing command with dependents")
	}
	if len(cfg.Commands) != 2 {
		t.Errorf("expected 2 commands, got %d", len(cfg.Commands))
	}
}
