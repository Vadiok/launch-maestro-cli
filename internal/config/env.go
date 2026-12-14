package config

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Sentinel errors returned while the environment variables are expanded.
var (
	// errEnvVarRequired is returned when a reference of the form
	// ${VAR:?message} points to a variable that is not set.
	errEnvVarRequired = errors.New("required environment variable is not set")
	// errEnvVarCycle is returned when the values of the env map of a
	// command refer to each other in a cycle.
	errEnvVarCycle = errors.New("environment variables refer to each other in a cycle")
)

// envExpander expands the environment variable references of a command. The
// values of the env map of the command can refer to each other and to the
// environment of the process. The env map of the command takes precedence
// over the environment of the process, so that the expanded values match the
// environment the command runs in.
type envExpander struct {
	// env is the env map of the command.
	env map[string]string
	// resolved holds the values of the env map that are already expanded.
	resolved map[string]string
	// pending is the stack of the keys of the env map that are currently
	// expanded, so that a cycle is detected instead of recursing forever.
	pending []string
	// missing collects the names of the variables that are not set.
	missing []string
	// err is the first error that occurred during the expansion.
	err error
}

// newEnvExpander creates an expander for the env map of a command.
func newEnvExpander(env map[string]string) *envExpander {
	return &envExpander{
		env:      env,
		resolved: make(map[string]string, len(env)),
	}
}

// expandEnv expands every value of the env map of the command and returns
// the expanded map.
func (e *envExpander) expandEnv() (map[string]string, error) {
	result := make(map[string]string, len(e.env))
	for name := range e.env {
		if _, ok := e.resolveMapValue(name); !ok {
			continue
		}
		result[name] = e.resolved[name]
	}

	return result, e.err
}

// expandString expands the environment variable references of the given
// string. A reference of the form ${VAR:?message} fails when the variable is
// not set or empty.
func (e *envExpander) expandString(value string) (string, error) {
	if e.err != nil {
		return "", e.err
	}

	var expandErr error
	result := os.Expand(value, func(name string) string {
		if expandErr != nil {
			return ""
		}

		key, required, message := parseEnvReference(name)
		value, found := e.lookup(key)
		if required && (!found || value == "") {
			if message == "" {
				message = key
			}
			expandErr = fmt.Errorf("%w: %s", errEnvVarRequired, message)

			return ""
		}

		return value
	})
	if expandErr != nil {
		return "", expandErr
	}
	if e.err != nil {
		return "", e.err
	}

	return result, nil
}

// lookup returns the value of the variable with the given name. The env map
// of the command takes precedence over the environment of the process.
func (e *envExpander) lookup(name string) (string, bool) {
	if value, ok := e.resolveMapValue(name); ok {
		return value, true
	}

	value, found := os.LookupEnv(name)
	if !found {
		e.missing = append(e.missing, name)
	}

	return value, found
}

// resolveMapValue expands the value of the given key of the env map. It
// returns false when the key is not part of the map or when the expansion
// failed.
func (e *envExpander) resolveMapValue(name string) (string, bool) {
	if value, ok := e.resolved[name]; ok {
		return value, true
	}

	raw, ok := e.env[name]
	if !ok {
		return "", false
	}

	if index := e.pendingIndex(name); index >= 0 {
		if index == len(e.pending)-1 {
			// The value refers to itself: like a shell does, the inherited
			// value of the variable is used.
			value, found := os.LookupEnv(name)
			if !found {
				e.missing = append(e.missing, name)
			}

			return value, found
		}

		// The value refers to a variable that refers back to it.
		e.setError(fmt.Errorf("%w: %q", errEnvVarCycle, name))

		return "", false
	}

	e.pending = append(e.pending, name)
	value, err := e.expandString(raw)
	e.pending = e.pending[:len(e.pending)-1]
	if err != nil {
		e.setError(err)

		return "", false
	}
	e.resolved[name] = value

	return value, true
}

// pendingIndex returns the position of the given key in the stack of the
// keys that are currently expanded, or -1 if the key is not in the stack.
func (e *envExpander) pendingIndex(name string) int {
	for index := len(e.pending) - 1; index >= 0; index-- {
		if e.pending[index] == name {
			return index
		}
	}

	return -1
}

// setError keeps the first error that occurred during the expansion.
func (e *envExpander) setError(err error) {
	if e.err == nil {
		e.err = err
	}
}

// missingNames returns the names of the variables that are not set, sorted
// and without duplicates.
func (e *envExpander) missingNames() []string {
	seen := make(map[string]bool, len(e.missing))
	names := make([]string, 0, len(e.missing))
	for _, name := range e.missing {
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}

// parseEnvReference splits the name of a reference into the name of the
// variable and the optional requirement of the form ${VAR:?message}.
func parseEnvReference(name string) (string, bool, string) {
	if index := strings.Index(name, ":?"); index >= 0 {
		return name[:index], true, name[index+2:]
	}

	return name, false, ""
}
