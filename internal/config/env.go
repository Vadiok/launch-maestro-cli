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

// unsupportedFormWarningFormat is the format of the warning that reports an
// unsupported environment reference form. The name of the command and the raw
// text of the form are the arguments of the format.
const unsupportedFormWarningFormat = "command %q: unsupported environment reference form %q is not supported"

// missingEnvVarWarningFormat is the format of the warning that reports an
// environment variable reference that is not set. The name of the command
// and the name of the variable are the arguments of the format.
const missingEnvVarWarningFormat = "command %q: environment variable %q is not set"

// The markers below are the literal text that follows the quoted command
// name in each environment expansion warning format. They identify which of
// the configuration warnings were produced by the environment expansion, so
// that mutations such as RemoveCommand can retain them for the commands
// that remain (FR-029, SC-016).
const (
	// missingEnvVarWarningMarker marks a missing-variable warning.
	missingEnvVarWarningMarker = ": environment variable "
	// unsupportedFormWarningMarker marks an unsupported-form warning.
	unsupportedFormWarningMarker = ": unsupported environment reference form "
)

// envReferenceForm is the kind of an environment reference.
type envReferenceForm int

const (
	// envRefLiteral is a dollar sign that stands for itself.
	envRefLiteral envReferenceForm = iota
	// envRefPlain is the form of $VAR and ${VAR}.
	envRefPlain
	// envRefDefault is the form of ${VAR:-default}.
	envRefDefault
	// envRefRequired is the form of ${VAR:?message}.
	envRefRequired
	// envRefUnsupported is the form of a reference that the expander does
	// not support.
	envRefUnsupported
)

// envReference is an environment reference that was found in a value.
type envReference struct {
	// raw is the reference as it was written.
	raw string
	// name is the name of the variable.
	name string
	// form is the kind of the reference.
	form envReferenceForm
	// operand is the default of the default form and the message of the
	// required form.
	operand string
	// length is the number of bytes the reference occupies in the text.
	length int
}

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
	// unsupported collects the raw texts of the reference forms that the
	// expander does not support.
	unsupported []string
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
// string. The forms $VAR, ${VAR}, ${VAR:-default} and ${VAR:?message} are
// recognized, and every other form expands to an empty string and is
// reported as unsupported. A reference of the form ${VAR:?message} fails when
// the variable is not set or empty.
func (e *envExpander) expandString(value string) (string, error) {
	if e.err != nil {
		return "", e.err
	}

	result, err := e.scanValue(value)
	if err != nil {
		return "", err
	}
	if e.err != nil {
		return "", e.err
	}

	return result, nil
}

// scanValue scans the text and returns it with the environment references
// expanded.
func (e *envExpander) scanValue(value string) (string, error) {
	if e.err != nil {
		return "", e.err
	}

	var builder strings.Builder
	builder.Grow(len(value))

	for index := 0; index < len(value); {
		offset := strings.IndexByte(value[index:], '$')
		if offset < 0 {
			builder.WriteString(value[index:])

			break
		}
		builder.WriteString(value[index : index+offset])
		index += offset

		reference := parseReference(value[index:])
		text, err := e.resolveReference(reference)
		if err != nil {
			return "", err
		}
		if e.err != nil {
			return "", e.err
		}
		builder.WriteString(text)
		index += reference.length
	}

	return builder.String(), nil
}

// parseReference parses the environment reference at the start of the text.
// The text starts with a dollar sign.
func parseReference(text string) envReference {
	switch {
	case len(text) > 1 && text[1] == '$':
		return envReference{raw: "$", form: envRefLiteral, length: 2}
	case len(text) > 1 && text[1] == '{':
		return parseBracedReference(text)
	default:
		return parsePlainReference(text)
	}
}

// parsePlainReference parses the reference of the form $VAR. A dollar sign
// that cannot start a name stands for itself.
func parsePlainReference(text string) envReference {
	name, length := scanName(text[1:])
	if length == 0 {
		return envReference{raw: "$", form: envRefLiteral, length: 1}
	}

	return envReference{
		raw:    text[:1+length],
		name:   name,
		form:   envRefPlain,
		length: 1 + length,
	}
}

// parseBracedReference parses the reference of the form ${...}.
func parseBracedReference(text string) envReference {
	name, nameLength := scanName(text[2:])
	if nameLength == 0 {
		return unsupportedReference(text, "")
	}

	prefixLength := 2 + nameLength
	operator := text[prefixLength:]
	switch {
	case strings.HasPrefix(operator, "}"):
		return envReference{
			raw:    text[:prefixLength+1],
			name:   name,
			form:   envRefPlain,
			length: prefixLength + 1,
		}
	case strings.HasPrefix(operator, ":-"):
		return parseDefaultReference(text, name, prefixLength)
	case strings.HasPrefix(operator, ":?"):
		return parseRequiredReference(text, name, prefixLength)
	default:
		return unsupportedReference(text, name)
	}
}

// parseDefaultReference parses the reference of the form ${VAR:-default}. The
// default may contain further references, so the closing brace of the
// reference is the one that balances them.
func parseDefaultReference(text, name string, prefixLength int) envReference {
	operandStart := prefixLength + 2
	end := findReferenceEnd(text[operandStart:])
	if end < 0 {
		return unsupportedReference(text, name)
	}

	return envReference{
		raw:     text[:operandStart+end+1],
		name:    name,
		form:    envRefDefault,
		operand: text[operandStart : operandStart+end],
		length:  operandStart + end + 1,
	}
}

// parseRequiredReference parses the reference of the form ${VAR:?message}. The
// message is used verbatim, so it ends at the first closing brace.
func parseRequiredReference(text, name string, prefixLength int) envReference {
	operandStart := prefixLength + 2
	end := strings.IndexByte(text[operandStart:], '}')
	if end < 0 {
		return unsupportedReference(text, name)
	}

	return envReference{
		raw:     text[:operandStart+end+1],
		name:    name,
		form:    envRefRequired,
		operand: text[operandStart : operandStart+end],
		length:  operandStart + end + 1,
	}
}

// unsupportedReference builds the reference of a form that the expander does
// not support. The raw text of the reference reaches to the closing brace
// that balances the nested references.
func unsupportedReference(text, name string) envReference {
	end := findReferenceEnd(text[2:])
	length := len(text)
	if end >= 0 {
		length = 2 + end + 1
	}

	return envReference{
		raw:    text[:length],
		name:   name,
		form:   envRefUnsupported,
		length: length,
	}
}

// scanName returns the name of a variable at the start of the text and the
// number of bytes it occupies. The name is the longest run of
// [A-Za-z_][A-Za-z0-9_]*.
func scanName(text string) (string, int) {
	if text == "" || !isNameStart(text[0]) {
		return "", 0
	}

	length := 1
	for length < len(text) && isNameChar(text[length]) {
		length++
	}

	return text[:length], length
}

// isNameStart reports whether the byte can start the name of a variable.
func isNameStart(char byte) bool {
	return char == '_' || (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z')
}

// isNameChar reports whether the byte can be part of the name of a variable.
func isNameChar(char byte) bool {
	return isNameStart(char) || (char >= '0' && char <= '9')
}

// findReferenceEnd returns the index of the closing brace of the reference
// that starts at the beginning of the text. The nested references are
// balanced, so that a default may contain a further reference. It returns -1
// when the reference is not closed.
func findReferenceEnd(text string) int {
	depth := 0
	for index := 0; index < len(text); index++ {
		switch {
		case text[index] == '$' && index+1 < len(text) && text[index+1] == '{':
			depth++
			index++
		case text[index] == '}':
			if depth == 0 {
				return index
			}
			depth--
		}
	}

	return -1
}

// resolveReference returns the expanded text of the reference.
func (e *envExpander) resolveReference(reference envReference) (string, error) {
	switch reference.form {
	case envRefLiteral:
		return reference.raw, nil
	case envRefPlain:
		return e.resolvePlainReference(reference)
	case envRefDefault:
		return e.resolveDefaultReference(reference)
	case envRefRequired:
		return e.resolveRequiredReference(reference)
	case envRefUnsupported:
		e.unsupported = append(e.unsupported, reference.raw)

		return "", nil
	}

	return "", nil
}

// resolvePlainReference returns the value of the variable of a reference of
// the form $VAR or ${VAR}. A variable that is not set expands to an empty
// string and is reported as missing.
func (e *envExpander) resolvePlainReference(reference envReference) (string, error) {
	value, found := e.lookup(reference.name)
	if !found {
		return "", nil
	}

	return value, nil
}

// resolveDefaultReference returns the value of the variable of a reference of
// the form ${VAR:-default}. The default is used when the variable is unset or
// empty, and it is evaluated only when it is used.
func (e *envExpander) resolveDefaultReference(reference envReference) (string, error) {
	value, found := e.lookupValue(reference.name)
	if found && value != "" {
		return value, nil
	}

	return e.scanValue(reference.operand)
}

// resolveRequiredReference returns the value of the variable of a reference of
// the form ${VAR:?message}. The configuration fails when the variable is unset
// or empty, and the message is used verbatim.
func (e *envExpander) resolveRequiredReference(reference envReference) (string, error) {
	value, found := e.lookup(reference.name)
	if found && value != "" {
		return value, nil
	}

	message := reference.operand
	if message == "" {
		message = reference.name
	}

	return "", fmt.Errorf("%w: %s", errEnvVarRequired, message)
}

// lookup returns the value of the variable with the given name. A variable
// that is not set is recorded as missing, so that the caller can report it.
func (e *envExpander) lookup(name string) (string, bool) {
	value, found := e.lookupValue(name)
	if !found {
		e.missing = append(e.missing, name)
	}

	return value, found
}

// lookupValue returns the value of the variable with the given name without
// recording a missing variable. The env map of the command takes precedence
// over the environment of the process.
func (e *envExpander) lookupValue(name string) (string, bool) {
	if value, ok := e.resolveMapValue(name); ok {
		return value, true
	}

	return os.LookupEnv(name)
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
	return sortedUnique(e.missing)
}

// unsupportedForms returns the raw texts of the reference forms that the
// expander does not support, deduplicated and sorted.
func (e *envExpander) unsupportedForms() []string {
	return sortedUnique(e.unsupported)
}

// sortedUnique returns the given values without duplicates, sorted.
func sortedUnique(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)

	return result
}
