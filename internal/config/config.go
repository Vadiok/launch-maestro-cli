// Package config provides loading, validation and saving of the
// launch-maestro YAML configuration.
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

// Config represents the launch-maestro configuration loaded from a YAML file.
type Config struct {
	Commands []Command `yaml:"commands"`
}

// StringOrList accepts either a single string or an array of strings in YAML,
// normalizing to []string internally. This allows users to write
// `args: "hello"` instead of `args: ["hello"]` when only one element is needed.
type StringOrList []string

// UnmarshalYAML decodes a YAML scalar or sequence node into a StringOrList.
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
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode:
	}

	return errInvalidStringOrListType
}

// Command represents a single command to launch.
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

// UnmarshalYAML decodes a YAML scalar node into a DelaySeconds duration.
func (d *DelaySeconds) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return errInvalidDelayType
	}

	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}

	seconds, err := parseSeconds(s)
	if err != nil {
		return err
	}
	d.Duration = time.Duration(seconds * float64(time.Second))

	return nil
}

// UnmarshalYAML decodes a YAML scalar node into a TimeoutSeconds duration.
func (d *TimeoutSeconds) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return errInvalidTimeoutType
	}

	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}

	seconds, err := parseSeconds(s)
	if err != nil {
		return err
	}
	d.Duration = time.Duration(seconds * float64(time.Second))

	return nil
}

// Sentinel errors returned by the configuration parsing and validation.
var (
	errInvalidStringOrListType  = errors.New("invalid type: expected a string or a list of strings")
	errInvalidDelayType         = errors.New("invalid delay type: expected a number or a string with seconds")
	errInvalidTimeoutType       = errors.New("invalid timeout type: expected a number or a string with seconds")
	errInvalidSecondsFormat     = errors.New("invalid seconds format")
	errSecondsNotANumber        = errors.New("seconds must be a number")
	errSecondsInfinite          = errors.New("seconds must be finite")
	errSecondsNegative          = errors.New("seconds must be non-negative")
	errCommandNameRequired      = errors.New("command name is required")
	errCommandMissingExec       = errors.New("command is missing executable file (cmd)")
	errDuplicateCommandName     = errors.New("duplicate command name")
	errCommandCannotBeRemoved   = errors.New("command cannot be removed: other commands depend on it")
	errCommandNotFound          = errors.New("command not found")
	errCommandMissingName       = errors.New("command missing name")
	errCommandDependsOnSelf     = errors.New("command depends on itself")
	errCommandMissingDependency = errors.New("command dependency not found")
	errDependencyCycle          = errors.New("cycle detected in dependencies")
	errTopologicalIncomplete    = errors.New("cycle in dependencies (topological sort incomplete)")
)

// parseSeconds parses a string into a number of seconds (float64),
// rejecting NaN, Inf and negative values.
func parseSeconds(value string) (float64, error) {
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid seconds format: %w", errInvalidSecondsFormat)
	}
	if math.IsNaN(seconds) {
		return 0, fmt.Errorf("invalid seconds: %w", errSecondsNotANumber)
	}
	if math.IsInf(seconds, 0) {
		return 0, fmt.Errorf("invalid seconds: %w", errSecondsInfinite)
	}
	if seconds < 0 {
		return 0, fmt.Errorf("invalid seconds: %w", errSecondsNegative)
	}

	return seconds, nil
}

// MarshalYAML serializes the delay as a number of seconds so it can be written
// back to a YAML config file (e.g. 500ms becomes 0.5). A zero value is
// omitted from the output.
func (d DelaySeconds) MarshalYAML() (interface{}, error) {
	if d.Duration == 0 {
		var omitted interface{}

		return omitted, nil
	}

	return float64(d.Duration) / float64(time.Second), nil
}

// MarshalYAML serializes the timeout as a number of seconds so it can be
// written back to a YAML config file (e.g. 5s becomes 5). A zero value is
// omitted from the output.
func (d TimeoutSeconds) MarshalYAML() (interface{}, error) {
	if d.Duration == 0 {
		var omitted interface{}

		return omitted, nil
	}

	return float64(d.Duration) / float64(time.Second), nil
}

// Load reads and parses a YAML configuration file from the given path.
func Load(path string) (*Config, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to get absolute path: %w", err)
	}

	//nolint:gosec // The configuration path is provided by the user.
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

	//nolint:gosec // The configuration path is provided by the user.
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

	//nolint:gosec // Configuration files are intentionally readable by other users.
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
		return errCommandNameRequired
	}
	if cmd.Cmd == "" {
		return errCommandMissingExec
	}
	if c.GetCommand(cmd.Name) != nil {
		return errDuplicateCommandName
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
		return errCommandCannotBeRemoved
	}

	for i, cmd := range c.Commands {
		if cmd.Name == name {
			c.Commands = append(c.Commands[:i], c.Commands[i+1:]...)

			return nil
		}
	}

	return errCommandNotFound
}

func (c *Config) validate() error {
	names := make(map[string]int)
	for idx, cmd := range c.Commands {
		if cmd.Name == "" {
			return errCommandMissingName
		}
		if cmd.Cmd == "" {
			return errCommandMissingExec
		}
		if _, ok := names[cmd.Name]; ok {
			return errDuplicateCommandName
		}
		names[cmd.Name] = idx
	}

	if err := c.checkSelfDependencies(); err != nil {
		return err
	}

	if err := c.validateDependencies(); err != nil {
		return err
	}

	if hasCycle(c.Commands) {
		return errDependencyCycle
	}

	return nil
}

// checkSelfDependencies returns an error if any command depends on itself.
func (c *Config) checkSelfDependencies() error {
	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			if dep == cmd.Name {
				return errCommandDependsOnSelf
			}
		}
	}

	return nil
}

// validateDependencies returns an error if any dependency is unknown.
func (c *Config) validateDependencies() error {
	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			if !c.hasCommand(dep) {
				return errCommandMissingDependency
			}
		}
	}

	return nil
}

// hasCommand returns true if a command with the given name exists.
func (c *Config) hasCommand(name string) bool {
	for _, other := range c.Commands {
		if other.Name == name {
			return true
		}
	}

	return false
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

// GetCommand returns the command with the given name, or nil if it does not exist.
func (c *Config) GetCommand(name string) *Command {
	for i := range c.Commands {
		if c.Commands[i].Name == name {
			return &c.Commands[i]
		}
	}

	return nil
}

// TopologicalOrder returns the commands sorted so that dependencies come before
// the commands that depend on them. It returns an error if a dependency cycle
// is detected.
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
		return nil, errTopologicalIncomplete
	}

	return result, nil
}

// FullCommand returns the command line to execute: the command and its
// arguments. When shell mode is enabled, they are joined into a single command
// string executed through the user's shell.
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
