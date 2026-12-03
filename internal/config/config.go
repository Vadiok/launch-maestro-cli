package config

import (
	"errors"
	"fmt"
	"math"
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

	seconds, err := parseSeconds(s, "delay")
	if err != nil {
		return err
	}
	d.Duration = time.Duration(seconds * float64(time.Second))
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

	seconds, err := parseSeconds(s, "timeout")
	if err != nil {
		return err
	}
	d.Duration = time.Duration(seconds * float64(time.Second))
	return nil
}

// parseSeconds parses a string into a number of seconds (float64),
// rejecting NaN, Inf and negative values.
func parseSeconds(s, field string) (float64, error) {
	seconds, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s format %q: expected a number of seconds, got %w", field, s, err)
	}
	if math.IsNaN(seconds) {
		return 0, fmt.Errorf("invalid %s %q: must be a number, got NaN", field, s)
	}
	if math.IsInf(seconds, 0) {
		return 0, fmt.Errorf("invalid %s %q: must be a finite number, got Infinity", field, s)
	}
	if seconds < 0 {
		return 0, fmt.Errorf("invalid %s %q: must be non-negative", field, s)
	}
	return seconds, nil
}

// MarshalYAML serializes the delay as a number of seconds so it can be written
// back to a YAML config file (e.g. 500ms becomes 0.5). A zero value is
// omitted from the output.
func (d DelaySeconds) MarshalYAML() (interface{}, error) {
	if d.Duration == 0 {
		return nil, nil
	}
	return float64(d.Duration) / float64(time.Second), nil
}

// MarshalYAML serializes the timeout as a number of seconds so it can be
// written back to a YAML config file (e.g. 5s becomes 5). A zero value is
// omitted from the output.
func (d TimeoutSeconds) MarshalYAML() (interface{}, error) {
	if d.Duration == 0 {
		return nil, nil
	}
	return float64(d.Duration) / float64(time.Second), nil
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

// LoadRaw loads the configuration without expanding environment variables
// and without applying defaults. It is meant for editing operations
// (add/remove) so the original config file is not modified.
func LoadRaw(path string) (*Config, error) {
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

	return &cfg, nil
}

// Save writes the configuration to a YAML file at the given path.
func (c *Config) Save(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(absPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file %s: %w", absPath, err)
	}

	return nil
}

// AddCommand appends a command to the configuration and validates the result.
// It returns an error if the name or cmd is missing, if a command with the
// same name already exists, or if the dependencies are invalid.
func (c *Config) AddCommand(cmd Command) error {
	if cmd.Name == "" {
		return errors.New("command name is required")
	}
	if cmd.Cmd == "" {
		return fmt.Errorf("command %q: missing executable file (cmd)", cmd.Name)
	}
	if c.GetCommand(cmd.Name) != nil {
		return fmt.Errorf("duplicate command name %q", cmd.Name)
	}

	c.Commands = append(c.Commands, cmd)

	if err := c.validate(); err != nil {
		c.Commands = c.Commands[:len(c.Commands)-1]
		return err
	}

	return nil
}

// RemoveCommand removes a command by name. It returns an error if no command
// with the given name exists, or if other commands depend on it.
func (c *Config) RemoveCommand(name string) error {
	// Check whether other commands depend on the one being removed.
	var dependents []string
	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			if dep == name {
				dependents = append(dependents, cmd.Name)
			}
		}
	}
	if len(dependents) > 0 {
		return fmt.Errorf("command %q cannot be removed: other commands depend on it: %v", name, dependents)
	}

	for i, cmd := range c.Commands {
		if cmd.Name == name {
			c.Commands = append(c.Commands[:i], c.Commands[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("command %q not found", name)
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

	queue := make([]string, 0, len(c.Commands))
	for _, cmd := range c.Commands {
		if inDegree[cmd.Name] == 0 {
			queue = append(queue, cmd.Name)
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
