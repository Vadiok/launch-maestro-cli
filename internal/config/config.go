// Package config provides loading, validation and saving of the
// launch-maestro YAML configuration.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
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
	// Warnings collected during validation (non-fatal issues such as ignored
	// settings). Not serialized to YAML.
	Warnings []string `yaml:"-"`
	// envResolved reports whether the environment variables of the
	// commands have been expanded already.
	envResolved bool
}

// Command represents a single command to launch.
type Command struct {
	Name        string            `yaml:"name"`
	Cmd         string            `yaml:"cmd"`
	Args        StringOrList      `yaml:"args,omitempty"`
	Env         map[string]string `yaml:"env,omitempty"`
	CWD         string            `yaml:"cwd,omitempty"`
	Delay       DelaySeconds      `yaml:"delay,omitempty"`
	Timeout     TimeoutSeconds    `yaml:"timeout,omitempty"`
	DependsOn   StringOrList      `yaml:"depends_on,omitempty"`
	HealthCheck *HealthCheck      `yaml:"health_check,omitempty"`
	Detach      *bool             `yaml:"detach,omitempty"`
	Shell       bool              `yaml:"shell,omitempty"`
	ShellPath   string            `yaml:"shell_path,omitempty"`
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

// DelaySeconds represents a duration in seconds, stored internally as a
// time.Duration. It accepts either a number (int or float) or a string with
// seconds, allowing fractional values (e.g. 1.5 or "0.25"). It is used for
// the launch delay of a command.
type DelaySeconds struct {
	time.Duration
}

// TimeoutSeconds represents a duration in seconds, used for the execution
// timeout of a command. It is the same type as DelaySeconds: both hold a
// number of seconds and are parsed and written the same way.
type TimeoutSeconds = DelaySeconds

// UnmarshalYAML decodes a YAML scalar node into a DelaySeconds duration.
func (d *DelaySeconds) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		// The line points to the field that holds the invalid value.
		return fmt.Errorf("%w (line %d)", errInvalidDurationType, value.Line)
	}

	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}

	duration, err := ParseDurationSeconds(s)
	if err != nil {
		if errors.Is(err, ErrSecondsOutOfRange) {
			// The line points to the field that holds the invalid value.
			return fmt.Errorf("%w (line %d)", err, value.Line)
		}

		return err
	}
	d.Duration = duration

	return nil
}

// Sentinel errors returned by the configuration parsing and validation.
var (
	errInvalidStringOrListType = errors.New("invalid type: expected a string or a list of strings")
	errInvalidDurationType     = errors.New("invalid duration type: expected a number or a string with seconds")

	// ErrInvalidSecondsFormat is returned when a value is not a valid number.
	ErrInvalidSecondsFormat = errors.New("invalid seconds format")
	// ErrSecondsNotANumber is returned when a value is NaN.
	ErrSecondsNotANumber = errors.New("seconds must be a number")
	// ErrSecondsInfinite is returned when a value is infinite.
	ErrSecondsInfinite = errors.New("seconds must be finite")
	// ErrSecondsNegative is returned when a value is negative.
	ErrSecondsNegative            = errors.New("seconds must be non-negative")
	errCommandNameRequired        = errors.New("command name is required")
	errCommandMissingExec         = errors.New("command is missing executable file (cmd)")
	errHealthCheckCommandRequired = errors.New("health check command is required")
	errDuplicateCommandName       = errors.New("duplicate command name")
	errCommandCannotBeRemoved     = errors.New("command cannot be removed: other commands depend on it")
	errCommandNotFound            = errors.New("command not found")
	errCommandMissingName         = errors.New("command missing name")
	errCommandDependsOnSelf       = errors.New("command depends on itself")
	errCommandMissingDependency   = errors.New("command dependency not found")
	errDependencyCycle            = errors.New("cycle detected in dependencies")
	errTopologicalIncomplete      = errors.New("cycle in dependencies (topological sort incomplete)")
	errMultipleYAMLDocuments      = errors.New("multiple YAML documents are not supported, the file must contain a single document")
)

// ParseSeconds parses a string into a number of seconds (float64),
// rejecting NaN, Inf and negative values. The YAML configuration and the
// --delay and --timeout flags of the CLI share it, so both accept exactly
// the same values.
func ParseSeconds(value string) (float64, error) {
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalidSecondsFormat, err)
	}
	if math.IsNaN(seconds) {
		return 0, ErrSecondsNotANumber
	}
	if math.IsInf(seconds, 0) {
		return 0, ErrSecondsInfinite
	}
	if seconds < 0 {
		return 0, ErrSecondsNegative
	}

	return seconds, nil
}

// MarshalYAML serializes the duration as a number of seconds so it can be
// written back to a YAML config file (e.g. 500ms becomes 0.5). A zero value
// is omitted from the output.
func (d DelaySeconds) MarshalYAML() (interface{}, error) {
	if d.Duration == 0 {
		var omitted interface{}

		return omitted, nil
	}

	return float64(d.Duration) / float64(time.Second), nil
}

// HealthCheck configures readiness probing for a command. Commands that
// depend on this command wait until its health check passes before they are
// launched.
type HealthCheck struct {
	// Command is the command executed to probe readiness. It passes when it
	// exits with code 0.
	Command StringOrList `yaml:"command"`
	// Interval is how often the health check command is run.
	Interval DelaySeconds `yaml:"interval,omitempty"`
	// Timeout is the maximum time to wait for the command to become ready.
	Timeout TimeoutSeconds `yaml:"timeout,omitempty"`
}

// Default health check interval and timeout when health_check is configured
// without them.
const (
	defaultHealthCheckInterval = time.Second
	defaultHealthCheckTimeout  = 10 * time.Second
)

// unmarshalConfig decodes YAML into Config, rejecting unknown fields so that
// typos (e.g. "depend_on" instead of "depends_on") are reported as errors
// instead of being silently ignored. A file with more than one document is
// rejected as well, because everything but the first document would be
// silently dropped. Documents that contain no content (for example a
// trailing "---" with no content) are tolerated.
//
// A duration that cannot be represented as a length of time is refused before
// the document is decoded, so that every refused value of the file can be
// reported in one message.
func unmarshalConfig(data []byte) (*Config, error) {
	if violations := collectDurationViolations(data); len(violations) > 0 {
		return nil, &DurationRangeError{Violations: violations, AcceptedRange: acceptedDurationRange}
	}

	var cfg Config
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		if errors.Is(err, io.EOF) {
			return &cfg, nil
		}

		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}

	// Further documents are refused, unless they are empty (for
	// example a trailing "---" with no content). They are decoded
	// into nodes so that an unknown field in them cannot hide the
	// document-count error.
	if err := rejectNonEmptyDocuments(decoder); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// rejectNonEmptyDocuments decodes the remaining documents of the YAML
// stream and reports errMultipleYAMLDocuments if any of them holds
// content. Documents that contain no content (for example a trailing
// "---" with no content) are tolerated.
func rejectNonEmptyDocuments(decoder *yaml.Decoder) error {
	var extra yaml.Node
	for {
		if err := decoder.Decode(&extra); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}

			return fmt.Errorf("failed to parse YAML: %w", err)
		}

		if !isEmptyYAMLDocument(&extra) {
			return errMultipleYAMLDocuments
		}
	}
}

// isEmptyYAMLDocument reports whether the decoded document node holds
// no content: either an empty document or a single null scalar (for
// example a trailing "---" with no content).
func isEmptyYAMLDocument(node *yaml.Node) bool {
	if node == nil || node.Kind != yaml.DocumentNode {
		return false
	}
	if len(node.Content) == 0 {
		return true
	}
	if len(node.Content) == 1 && node.Content[0].Kind == yaml.ScalarNode && node.Content[0].Tag == "!!null" {
		return true
	}

	return false
}

// collectDurationViolations walks the YAML node tree of the first document and
// collects every duration that cannot be represented as a length of time. The
// name of the command and the text the operator wrote are kept, so that the
// report can name both.
//
// A file that cannot be parsed yields no violation: the strict decoding that
// follows reports the parse error with its own message.
func collectDurationViolations(data []byte) []DurationViolation {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil
	}

	root := &document
	if document.Kind == yaml.DocumentNode && len(document.Content) > 0 {
		root = document.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil
	}

	var violations []DurationViolation

	commands := mappingNode(root, "commands")
	if commands == nil || commands.Kind != yaml.SequenceNode {
		return violations
	}

	for _, command := range commands.Content {
		name := mappingScalar(command, "name")
		violations = append(violations, collectCommandViolations(command, name)...)
	}

	return violations
}

// collectCommandViolations collects the refused durations of one command.
func collectCommandViolations(command *yaml.Node, name string) []DurationViolation {
	var violations []DurationViolation

	violations = addDurationViolation(violations, "delay", name, mappingScalar(command, "delay"))
	violations = addDurationViolation(violations, "timeout", name, mappingScalar(command, "timeout"))

	healthCheck := mappingNode(command, "health_check")
	violations = addDurationViolation(violations, "health_check.interval", name, mappingScalar(healthCheck, "interval"))
	violations = addDurationViolation(violations, "health_check.timeout", name, mappingScalar(healthCheck, "timeout"))

	return violations
}

// addDurationViolation appends a violation when the raw value is a duration
// that cannot be represented as a length of time. A value that is not a
// number is left to the strict decoding, which rejects it with its own error.
func addDurationViolation(violations []DurationViolation, setting, command, raw string) []DurationViolation {
	if raw == "" {
		return violations
	}

	seconds, err := ParseSeconds(raw)
	if err != nil {
		return violations
	}

	reason := durationRangeReason(raw, seconds)
	if reason == "" {
		return violations
	}

	return append(violations, DurationViolation{
		Setting: setting,
		Command: command,
		Value:   raw,
		Reason:  reason,
	})
}

// mappingNode returns the value of the given key of a mapping node, or nil
// when the key is absent.
func mappingNode(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}

	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			return mapping.Content[index+1]
		}
	}

	return nil
}

// mappingScalar returns the text of the value of the given key of a mapping
// node, or an empty string when the key is absent or holds no scalar.
func mappingScalar(mapping *yaml.Node, key string) string {
	value := mappingNode(mapping, key)
	if value == nil || value.Kind != yaml.ScalarNode {
		return ""
	}

	return value.Value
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

	cfg, err := unmarshalConfig(data)
	if err != nil {
		return nil, wrapConfigError(absPath, err)
	}

	warnings, err := cfg.validate()
	if err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	cfg.Warnings = warnings

	if err := cfg.resolveEnvVars(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	cfg.envResolved = true
	cfg.setDefaults()

	return cfg, nil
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

	cfg, err := unmarshalConfig(data)
	if err != nil {
		return nil, wrapConfigError(absPath, err)
	}

	warnings, err := cfg.validate()
	if err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	cfg.Warnings = warnings

	return cfg, nil
}

// PrepareForRun prepares the configuration for a run: it expands the
// environment variable references of the commands once, unless they were
// already expanded (envResolved), and then applies the defaults.
//
// The expansion runs at most once: a configuration obtained from Load is
// already expanded and marked resolved, so PrepareForRun does not expand
// it again. The method is idempotent.
func (c *Config) PrepareForRun() error {
	if !c.envResolved {
		if err := c.resolveEnvVars(); err != nil {
			return err
		}

		c.envResolved = true
	}

	c.setDefaults()

	return nil
}

// wrapConfigError adds the path of the configuration file to the error that
// reports a file with several YAML documents, so that the operator knows
// which file was refused.
func wrapConfigError(path string, err error) error {
	if errors.Is(err, errMultipleYAMLDocuments) {
		return fmt.Errorf("config file %s: %w", path, err)
	}

	return err
}

// Save writes the configuration to a YAML file at the given path.
// The file is written to a temporary file in the same directory and then
// renamed atomically, so a crash mid-write cannot leave a corrupt config
// file. The file is created with 0600 permissions because config files may
// contain secrets (e.g. env values). Parent directories are created if
// missing.
func (c *Config) Save(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	dir := filepath.Dir(absPath)
	if err = os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create directories %s: %w", dir, err)
	}

	tmpFile, err := os.CreateTemp(dir, ".launch-maestro-*.yaml")
	if err != nil {
		return fmt.Errorf("failed to create temp config file: %w", err)
	}
	tmpName := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
	}()

	if _, err := tmpFile.Write(data); err != nil {
		return fmt.Errorf("failed to write temp config file %s: %w", tmpName, err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp config file %s: %w", tmpName, err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("failed to set permissions on %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		return fmt.Errorf("failed to save config file %s: %w", absPath, err)
	}

	return nil
}

// AddCommand appends a command to the configuration and validates the result.
// It returns an error if the name or cmd is missing, if a command with the
// same name already exists, or if the dependencies are invalid.
//
// On validation failure the configuration is left fully unchanged, including
// Warnings, so a failed Add does not mutate the config's observable state.
func (c *Config) AddCommand(cmd Command) error {
	if cmd.Name == "" {
		return errCommandNameRequired
	}
	if cmd.Cmd == "" {
		return fmt.Errorf("%w: %q", errCommandMissingExec, cmd.Name)
	}
	if c.GetCommand(cmd.Name) != nil {
		return fmt.Errorf("%w: %q", errDuplicateCommandName, cmd.Name)
	}

	// Snapshot the observable state so that a failed validation can be
	// rolled back completely, including Warnings.
	snapshotCommands := make([]Command, len(c.Commands))
	copy(snapshotCommands, c.Commands)
	snapshotWarnings := make([]string, len(c.Warnings))
	copy(snapshotWarnings, c.Warnings)

	c.Commands = append(c.Commands, cmd)

	if _, err := c.validate(); err != nil {
		c.Commands = snapshotCommands
		c.Warnings = snapshotWarnings

		return err
	}
	// validate recomputes only the validation warnings: retain the
	// environment expansion warnings of the commands that were already
	// present (FR-029, SC-016).
	c.Warnings = append(c.Warnings, retainedEnvWarnings(snapshotWarnings, snapshotCommands)...)

	return nil
}

// RemoveCommand removes a command by name. It returns an error if no command
// with the given name exists, or if other commands depend on it and cascade
// is not enabled. With cascade, the command and all commands that depend on
// it (directly or transitively) are removed.
//
// The removal set is computed before any mutation, so a failed removal
// (dependency cycle, validation error) leaves Commands and Warnings
// unchanged.
func (c *Config) RemoveCommand(name string, cascade bool) error {
	if c.GetCommand(name) == nil {
		return fmt.Errorf("%w: %q", errCommandNotFound, name)
	}

	if !cascade {
		dependents := c.dependentsOf(name)
		if len(dependents) > 0 {
			return fmt.Errorf("%w: %q is required by %s", errCommandCannotBeRemoved, name, strings.Join(dependents, ", "))
		}
	}

	// Compute the full removal set first: a cycle or a validation error
	// must not mutate the configuration.
	closure, err := c.removalClosure(name)
	if err != nil {
		return err
	}

	// Snapshot the observable state so that a failed validation can be
	// rolled back completely, including Warnings.
	snapshotCommands := make([]Command, len(c.Commands))
	copy(snapshotCommands, c.Commands)
	snapshotWarnings := make([]string, len(c.Warnings))
	copy(snapshotWarnings, c.Warnings)

	commands := make([]Command, 0, len(c.Commands))
	for _, cmd := range c.Commands {
		if !closure[cmd.Name] {
			commands = append(commands, cmd)
		}
	}
	c.Commands = commands

	// Refresh the warnings from the remaining commands. The environment
	// expansion warnings cannot be recomputed: the references are already
	// expanded, so they are retained from the snapshot for the commands
	// that remain, and dropped for the removed ones (FR-029, SC-016).
	if _, err := c.validate(); err != nil {
		c.Commands = snapshotCommands
		c.Warnings = snapshotWarnings

		return err
	}
	c.Warnings = append(c.Warnings, retainedEnvWarnings(snapshotWarnings, c.Commands)...)

	return nil
}

// retainedEnvWarnings returns the environment expansion warnings of the
// snapshot that belong to the given commands: a warning is retained when it
// is an environment expansion warning (a missing-variable or unsupported-form
// warning, identified by their markers) and its command is still present.
// Warnings of removed commands are dropped, and validation warnings are
// recomputed by validate instead.
func retainedEnvWarnings(warnings []string, retained []Command) []string {
	names := make(map[string]bool, len(retained))
	for _, cmd := range retained {
		names[cmd.Name] = true
	}

	var result []string
	for _, warning := range warnings {
		name, tail, ok := splitCommandWarning(warning)
		if !ok || !names[name] {
			continue
		}
		if strings.HasPrefix(tail, missingEnvVarWarningMarker) || strings.HasPrefix(tail, unsupportedFormWarningMarker) {
			result = append(result, warning)
		}
	}

	return result
}

// splitCommandWarning splits a warning of the form `command "name": rest`
// into the command name and the text that follows the prefix. It reports
// false when the warning does not have this form.
func splitCommandWarning(warning string) (string, string, bool) {
	const prefix = "command "
	if !strings.HasPrefix(warning, prefix) {
		return "", "", false
	}

	quoted := warning[len(prefix):]
	if !strings.HasPrefix(quoted, `"`) {
		return "", "", false
	}
	end := strings.Index(quoted[1:], `"`)
	if end < 0 {
		return "", "", false
	}

	return quoted[1 : end+1], quoted[end+2:], true
}

// removalClosure returns the set of command names that must be removed
// together with the command with the given name: the command itself and
// every command that transitively depends on a removed command.
//
// The traversal is iterative (an explicit stack of frames) with a
// visiting (gray) and a visited (black) set: encountering a command
// that is currently being visited is a dependency cycle.
func (c *Config) removalClosure(name string) (map[string]bool, error) {
	// Reverse edges: for each dependency, the commands that depend on it.
	dependents := make(map[string][]string)
	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			dependents[dep] = append(dependents[dep], cmd.Name)
		}
	}

	const (
		unvisited = iota
		visiting
		visited
	)
	state := make(map[string]int)

	closure := make(map[string]bool)
	type frame struct {
		node      string
		neighbors []string
		next      int
	}

	var stack []frame

	push := func(node string) {
		state[node] = visiting
		closure[node] = true
		stack = append(stack, frame{node: node, neighbors: dependents[node]})
	}

	push(name)

	for len(stack) > 0 {
		top := len(stack) - 1
		topFrame := &stack[top]
		if topFrame.next < len(topFrame.neighbors) {
			next := topFrame.neighbors[topFrame.next]
			topFrame.next++

			switch state[next] {
			case visiting:
				return nil, fmt.Errorf("%w: cannot remove %q: dependency cycle detected involving %q", errDependencyCycle, name, next)
			case unvisited:
				push(next)
			}

			continue
		}

		// The node is fully explored.
		state[topFrame.node] = visited
		stack = stack[:top]
	}

	return closure, nil
}

// dependentsOf returns the names of commands that directly depend on the
// command with the given name.
func (c *Config) dependentsOf(name string) []string {
	var dependents []string
	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			if dep == name {
				dependents = append(dependents, cmd.Name)
			}
		}
	}

	return dependents
}

// Validate checks the configuration and returns non-fatal warnings together
// with any validation error. Warnings describe issues that do not block
// execution, such as settings that have no effect.
func (c *Config) Validate() ([]string, error) {
	return c.validate()
}

// validate checks the configuration and returns non-fatal warnings together
// with any validation error. Warnings describe issues that do not block
// execution, such as settings that have no effect.
func (c *Config) validate() ([]string, error) {
	c.Warnings = nil

	names := make(map[string]int)
	for idx, cmd := range c.Commands {
		warnings, err := c.validateCommand(idx, cmd, names)
		if err != nil {
			return nil, err
		}
		c.Warnings = append(c.Warnings, warnings...)
	}

	if err := c.checkSelfDependencies(); err != nil {
		return nil, err
	}

	if err := c.validateDependencies(); err != nil {
		return nil, err
	}

	// TopologicalOrder detects the cycles of the dependency graph, so the
	// graph does not need a second traversal for them.
	if _, err := c.TopologicalOrder(); err != nil {
		return nil, errDependencyCycle
	}

	return c.Warnings, nil
}

// validateCommand validates a single command and returns non-fatal warnings
// for settings that have no effect. The names map is used to detect
// duplicate command names.
func (c *Config) validateCommand(idx int, cmd Command, names map[string]int) ([]string, error) {
	if cmd.Name == "" {
		return nil, errCommandMissingName
	}
	if cmd.Cmd == "" {
		return nil, fmt.Errorf("%w: %q", errCommandMissingExec, cmd.Name)
	}
	if _, ok := names[cmd.Name]; ok {
		return nil, fmt.Errorf("%w: %q", errDuplicateCommandName, cmd.Name)
	}
	names[cmd.Name] = idx

	var warnings []string
	if warning := timeoutIgnoredWhenDetached(cmd); warning != "" {
		warnings = append(warnings, warning)
	}

	if warning := shellPathWithoutShell(cmd); warning != "" {
		warnings = append(warnings, warning)
	}

	if cmd.HealthCheck != nil && len(cmd.HealthCheck.Command) == 0 {
		return nil, fmt.Errorf("%w: %q", errHealthCheckCommandRequired, cmd.Name)
	}

	return warnings, nil
}

// shellPathWithoutShell returns a warning when shell_path is set on a command
// whose shell is false, because the setting has no effect in that case.
// An empty string means there is no warning.
func shellPathWithoutShell(cmd Command) string {
	if cmd.ShellPath != "" && !cmd.Shell {
		return fmt.Sprintf("command %q: shell_path has no effect unless shell is true", cmd.Name)
	}

	return ""
}

// timeoutIgnoredWhenDetached returns a warning when a command sets a timeout
// while running detached, in which case the timeout has no effect. An empty
// string means there is no warning. Detach is the default, so an unset
// detach counts as detached.
func timeoutIgnoredWhenDetached(cmd Command) string {
	detached := cmd.Detach == nil || *cmd.Detach
	if cmd.Timeout.Duration > 0 && detached {
		return fmt.Sprintf("command %q: timeout is ignored when detach is true", cmd.Name)
	}

	return ""
}

// checkSelfDependencies returns an error if any command depends on itself.
func (c *Config) checkSelfDependencies() error {
	for _, cmd := range c.Commands {
		for _, dep := range cmd.DependsOn {
			if dep == cmd.Name {
				return fmt.Errorf("%w: %q", errCommandDependsOnSelf, cmd.Name)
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
				return fmt.Errorf("%w: %q depends on %q", errCommandMissingDependency, cmd.Name, dep)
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

// resolveEnvVars expands the environment variable references of the commands.
// The values of the env map of a command can refer to each other and to the
// environment of the process. A reference to a variable that is not set
// expands to an empty string and is reported as a warning. A reference of the
// form ${VAR:?message} fails with the given message.
func (c *Config) resolveEnvVars() error {
	for i := range c.Commands {
		cmd := &c.Commands[i]
		expander := newEnvExpander(cmd.Env)

		env, err := expander.expandEnv()
		if err != nil {
			return fmt.Errorf("command %q: %w", cmd.Name, err)
		}
		cmd.Env = env

		expanded, err := expander.expandString(cmd.Cmd)
		if err != nil {
			return fmt.Errorf("command %q: cmd: %w", cmd.Name, err)
		}
		cmd.Cmd = expanded

		for j := range cmd.Args {
			expanded, err := expander.expandString(cmd.Args[j])
			if err != nil {
				return fmt.Errorf("command %q: argument %d: %w", cmd.Name, j, err)
			}
			cmd.Args[j] = expanded
		}

		if cmd.CWD != "" {
			expanded, err := expander.expandString(cmd.CWD)
			if err != nil {
				return fmt.Errorf("command %q: cwd: %w", cmd.Name, err)
			}
			cmd.CWD = expanded
		}

		for _, name := range expander.missingNames() {
			c.Warnings = append(c.Warnings, fmt.Sprintf(missingEnvVarWarningFormat, cmd.Name, name))
		}

		for _, form := range expander.unsupportedForms() {
			c.Warnings = append(c.Warnings, fmt.Sprintf(unsupportedFormWarningFormat, cmd.Name, form))
		}
	}

	return nil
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
		if cmd.HealthCheck != nil {
			if cmd.HealthCheck.Interval.Duration == 0 {
				cmd.HealthCheck.Interval.Duration = defaultHealthCheckInterval
			}
			if cmd.HealthCheck.Timeout.Duration == 0 {
				cmd.HealthCheck.Timeout.Duration = defaultHealthCheckTimeout
			}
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
// string executed through the shell of the platform.
func (c *Command) FullCommand() []string {
	if c.Shell {
		return shellCommand(c.Cmd, c.Args, c.ShellPath)
	}
	result := make([]string, 1+len(c.Args))
	result[0] = c.Cmd
	copy(result[1:], []string(c.Args))

	return result
}
