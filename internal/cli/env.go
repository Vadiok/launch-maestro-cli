package cli

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// parseDurationSeconds parses a duration in seconds given on the command
// line, wrapping the parser shared with the YAML duration values.
func parseDurationSeconds(value string) (time.Duration, error) {
	return config.ParseDurationSeconds(value)
}

// ParseStringList splits a comma-separated string into a list of trimmed,
// non-empty items. An empty input yields a nil list.
func ParseStringList(input string) []string {
	if input == "" {
		return nil
	}
	parts := strings.Split(input, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, trimmed)
		}
	}

	if len(result) == 0 {
		return nil
	}

	return result
}

// ParseEnv parses a comma-separated list of KEY=VAL items into an
// environment map. A malformed item yields a usage error wrapping
// ErrInvalidEnvVar, so the CLI exits with status 2.
func ParseEnv(s string) (map[string]string, error) {
	env := make(map[string]string)
	if s == "" {
		return env, nil
	}
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			return nil, newEnvVarUsageError(item)
		}
		key := strings.TrimSpace(parts[0])
		if key == "" {
			return nil, newEnvVarUsageError(item)
		}
		if strings.IndexFunc(key, unicode.IsSpace) >= 0 {
			return nil, newEnvVarUsageError(item)
		}
		env[key] = strings.TrimSpace(parts[1])
	}

	return env, nil
}

// newEnvVarUsageError returns the usage error for a malformed environment
// variable item: it wraps ErrInvalidEnvVar so callers can classify it
// with errors.Is, and it is a UsageError so the CLI exits with status 2.
func newEnvVarUsageError(item string) error {
	return NewUsageError(fmt.Errorf("%w: %q", ErrInvalidEnvVar, item))
}
