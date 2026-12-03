package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Commands []Command `yaml:"commands"`
}

// StringOrList accepts either a single string or an array of strings in YAML,
// normalizing to []string internally. This allows users to write
// `args: "hello"` instead of `args: ["hello"]` when only one element is needed.
type StringOrList []string

func (s *StringOrList) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var str string
		if err := value.Decode(&str); err != nil {
			return err
		}
		*s = StringOrList{str}
		return nil
	case yaml.SequenceNode:
		var list []string
		if err := value.Decode(&list); err != nil {
			return err
		}
		*s = StringOrList(list)
		return nil
	default:
		return fmt.Errorf("invalid type: expected a string or a list of strings")
	}
}

type Command struct {
	Name      string            `yaml:"name"`
	Cmd       string            `yaml:"cmd"`
	Args      StringOrList      `yaml:"args,omitempty"`
	Env       map[string]string `yaml:"env,omitempty"`
	CWD       string            `yaml:"cwd,omitempty"`
	Delay     DelaySeconds      `yaml:"delay,omitempty"`
	Timeout   TimeoutSeconds    `yaml:"timeout,omitempty"`
	DependsOn StringOrList      `yaml:"depends_on,omitempty"`
	Detach    *bool             `yaml:"detach,omitempty"`
	Shell     bool              `yaml:"shell,omitempty"`
}

// DelaySeconds represents a command launch delay in seconds, stored internally
// as milliseconds (time.Duration). It accepts either a number (int or float) or
// a string with seconds, allowing fractional values up to milliseconds
// (e.g. 1.5 or "0.25").
type DelaySeconds struct {
	time.Duration
}

// TimeoutSeconds represents a command execution timeout in seconds, stored
// internally as milliseconds (time.Duration). It accepts either a number
// (int or float) or a string with seconds, allowing fractional values up to
// milliseconds (e.g. 1.5 or "0.25").
type TimeoutSeconds struct {
	time.Duration
}

func (d *DelaySeconds) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("invalid delay type: expected a number or a string with seconds")
	}

	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}

	seconds, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("invalid delay format %q: expected a number of seconds, got %w", s, err)
	}
	// Convert seconds to milliseconds for internal storage
	d.Duration = time.Duration(int64(seconds*1000)) * time.Millisecond
	return nil
}

func (d *TimeoutSeconds) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("invalid timeout type: expected a number or a string with seconds")
	}

	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}

	seconds, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("invalid timeout format %q: expected a number of seconds, got %w", s, err)
	}
	// Convert seconds to milliseconds for internal storage
	d.Duration = time.Duration(int64(seconds*1000)) * time.Millisecond
	return nil
}

func Load(path string) (*Config, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to get absolute path: %w", err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", absPath, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	cfg.resolveEnvVars()
	cfg.setDefaults()

	return &cfg, nil
}

func (c *Config) validate() error {
	names := make(map[string]int)
	for i, cmd := range c.Commands {
		if cmd.Name == "" {
			return fmt.Errorf("command %d: missing name", i)
		}
		if cmd.Cmd == "" {
			return fmt.Errorf("command %q: missing executable file (cmd)", cmd.Name)
		}
		if prev, ok := names[cmd.Name]; ok {
			return fmt.Errorf("duplicate command name %q (indices %d and %d)", cmd.Name, prev, i)
		}
		names[cmd.Name] = i

		for _, dep := range cmd.DependsOn {
			if dep == cmd.Name {
				return fmt.Errorf("command %q: depends on itself", cmd.Name)
			}
		}
	}

	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			found := false
			for _, other := range c.Commands {
				if other.Name == dep {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("command %q: dependency %q not found", cmd.Name, dep)
			}
		}
	}

	if hasCycle(c.Commands) {
		return fmt.Errorf("cycle detected in dependencies")
	}

	return nil
}

func hasCycle(commands []Command) bool {
	graph := make(map[string][]string)
	for _, cmd := range commands {
		graph[cmd.Name] = cmd.DependsOn
	}

	visited := make(map[string]bool)
	recStack := make(map[string]bool)

	var dfs func(string) bool
	dfs = func(node string) bool {
		visited[node] = true
		recStack[node] = true

		for _, neighbor := range graph[node] {
			if !visited[neighbor] {
				if dfs(neighbor) {
					return true
				}
			} else if recStack[neighbor] {
				return true
			}
		}

		recStack[node] = false
		return false
	}

	for node := range graph {
		if !visited[node] {
			if dfs(node) {
				return true
			}
		}
	}
	return false
}

func (c *Config) resolveEnvVars() {
	for i := range c.Commands {
		cmd := &c.Commands[i]
		cmd.Cmd = os.ExpandEnv(cmd.Cmd)
		for j := range cmd.Args {
			cmd.Args[j] = os.ExpandEnv(cmd.Args[j])
		}
		for k, v := range cmd.Env {
			cmd.Env[k] = os.ExpandEnv(v)
		}
		if cmd.CWD != "" {
			cmd.CWD = os.ExpandEnv(cmd.CWD)
		}
	}
}

func (c *Config) setDefaults() {
	for i := range c.Commands {
		cmd := &c.Commands[i]
		if cmd.Detach == nil {
			b := true
			cmd.Detach = &b
		}
		if cmd.Shell == false {
			cmd.Shell = false
		}
		if cmd.Env == nil {
			cmd.Env = make(map[string]string)
		}
	}
}

func (c *Config) GetCommand(name string) *Command {
	for i := range c.Commands {
		if c.Commands[i].Name == name {
			return &c.Commands[i]
		}
	}
	return nil
}

func (c *Config) TopologicalOrder() ([]*Command, error) {
	graph := make(map[string][]string)
	inDegree := make(map[string]int)
	nameToCmd := make(map[string]*Command)

	for i := range c.Commands {
		cmd := &c.Commands[i]
		nameToCmd[cmd.Name] = cmd
		inDegree[cmd.Name] = 0
	}

	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			graph[dep] = append(graph[dep], cmd.Name)
			inDegree[cmd.Name]++
		}
	}

	queue := make([]string, 0)
	for name, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, name)
		}
	}

	result := make([]*Command, 0, len(c.Commands))
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		result = append(result, nameToCmd[name])

		for _, neighbor := range graph[name] {
			inDegree[neighbor]--
			if inDegree[neighbor] == 0 {
				queue = append(queue, neighbor)
			}
		}
	}

	if len(result) != len(c.Commands) {
		return nil, fmt.Errorf("cycle in dependencies (topological sort incomplete)")
	}

	return result, nil
}

func (c *Command) FullCommand() []string {
	if c.Shell {
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/sh"
		}
		fullCmd := c.Cmd
		if len(c.Args) > 0 {
			fullCmd += " " + strings.Join([]string(c.Args), " ")
		}
		return []string{shell, "-c", fullCmd}
	}
	result := make([]string, 1+len(c.Args))
	result[0] = c.Cmd
	copy(result[1:], []string(c.Args))
	return result
}
