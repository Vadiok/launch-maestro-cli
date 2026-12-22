package config

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
)

func TestExpandString_Forms(t *testing.T) {
	t.Setenv("TEST_FORM_VALUE", "value")
	t.Setenv("TEST_FORM_EMPTY", "")
	unsetTestVariable(t, "TEST_FORM_UNSET")

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "plain variable", value: "$TEST_FORM_VALUE", want: "value"},
		{name: "braced variable", value: "${TEST_FORM_VALUE}", want: "value"},
		{name: "plain variable in a text", value: "a$TEST_FORM_VALUE-b", want: "avalue-b"},
		{name: "braced variable in a text", value: "a${TEST_FORM_VALUE}-b", want: "avalue-b"},
		{name: "variable that is not set", value: "${TEST_FORM_UNSET}", want: ""},
		{name: "literal dollar sign", value: "$$", want: "$"},
		{name: "literal dollar sign in a text", value: "a$$b", want: "a$b"},
		{name: "dollar sign that cannot start a name", value: "$1", want: "$1"},
		{name: "dollar sign that cannot start a name in a text", value: "$-x", want: "$-x"},
		{name: "dollar sign at the end of the text", value: "x$", want: "x$"},
		{name: "text without a reference", value: "plain text", want: "plain text"},
		{name: "empty text", value: "", want: ""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			expander := newEnvExpander(nil)

			got, err := expander.expandString(testCase.value)
			if err != nil {
				t.Fatalf("expandString(%q): %v", testCase.value, err)
			}
			if got != testCase.want {
				t.Errorf("expandString(%q): got %q, want %q", testCase.value, got, testCase.want)
			}
		})
	}
}

func TestExpandString_DefaultValue(t *testing.T) {
	t.Setenv("TEST_DEFAULT_VALUE", "value")
	t.Setenv("TEST_DEFAULT_EMPTY", "")
	unsetTestVariable(t, "TEST_DEFAULT_UNSET")

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  "variable that is set uses its value",
			value: "${TEST_DEFAULT_VALUE:-fallback}",
			want:  "value",
		},
		{
			name:  "variable that is empty uses the default",
			value: "${TEST_DEFAULT_EMPTY:-fallback}",
			want:  "fallback",
		},
		{
			name:  "variable that is not set uses the default",
			value: "${TEST_DEFAULT_UNSET:-fallback}",
			want:  "fallback",
		},
		{
			name:  "an empty default",
			value: "${TEST_DEFAULT_UNSET:-}",
			want:  "",
		},
		{
			name:  "a default with a text",
			value: "a${TEST_DEFAULT_UNSET:-fallback}b",
			want:  "afallbackb",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			expander := newEnvExpander(nil)

			got, err := expander.expandString(testCase.value)
			if err != nil {
				t.Fatalf("expandString(%q): %v", testCase.value, err)
			}
			if got != testCase.want {
				t.Errorf("expandString(%q): got %q, want %q", testCase.value, got, testCase.want)
			}
			if names := expander.missingNames(); len(names) != 0 {
				t.Errorf("unexpected missing variables: %v", names)
			}
		})
	}
}

func TestExpandString_DefaultUsesTheEnvMapFirst(t *testing.T) {
	expander := newEnvExpander(map[string]string{"TEST_DEFAULT_MAP": "from the map"})

	got, err := expander.expandString("${TEST_DEFAULT_MAP:-fallback}")
	if err != nil {
		t.Fatalf("expandString: %v", err)
	}
	if got != "from the map" {
		t.Errorf("expandString: got %q, want %q", got, "from the map")
	}
}

func TestExpandString_NestedDefault(t *testing.T) {
	t.Setenv("TEST_NESTED_VALUE", "nested")

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  "the inner variable is set",
			value: "${TEST_NESTED_OUTER:-${TEST_NESTED_VALUE}}",
			want:  "nested",
		},
		{
			name:  "the inner variable has its own default",
			value: "${TEST_NESTED_OUTER:-${TEST_NESTED_INNER:-localhost}}",
			want:  "localhost",
		},
		{
			name:  "the inner variable is set in the environment of the process",
			value: "${TEST_NESTED_OUTER:-${TEST_NESTED_VALUE:-localhost}}",
			want:  "nested",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			expander := newEnvExpander(nil)

			got, err := expander.expandString(testCase.value)
			if err != nil {
				t.Fatalf("expandString(%q): %v", testCase.value, err)
			}
			if got != testCase.want {
				t.Errorf("expandString(%q): got %q, want %q", testCase.value, got, testCase.want)
			}
		})
	}
}

func TestExpandString_DefaultIsOnlyEvaluatedWhenItIsUsed(t *testing.T) {
	t.Setenv("TEST_LAZY_VALUE", "value")

	expander := newEnvExpander(nil)
	value := "${TEST_LAZY_VALUE:-${TEST_LAZY_UNSUPPORTED:=x}${TEST_LAZY_REQUIRED:?the message}}"

	got, err := expander.expandString(value)
	if err != nil {
		t.Fatalf("expandString(%q): %v", value, err)
	}
	if got != "value" {
		t.Errorf("expandString(%q): got %q, want %q", value, got, "value")
	}
	if forms := expander.unsupportedForms(); len(forms) != 0 {
		t.Errorf("unexpected unsupported forms: %v", forms)
	}
	if names := expander.missingNames(); len(names) != 0 {
		t.Errorf("unexpected missing variables: %v", names)
	}
}

func TestExpandString_DefaultIsEvaluatedWhenItIsUsed(t *testing.T) {
	expander := newEnvExpander(nil)
	value := "${TEST_EAGER_OUTER:-${TEST_EAGER_UNSUPPORTED:=x}}"

	got, err := expander.expandString(value)
	if err != nil {
		t.Fatalf("expandString(%q): %v", value, err)
	}
	if got != "" {
		t.Errorf("expandString(%q): got %q, want an empty string", value, got)
	}
	forms := expander.unsupportedForms()
	if len(forms) != 1 || forms[0] != "${TEST_EAGER_UNSUPPORTED:=x}" {
		t.Errorf("unsupportedForms: got %v, want [%s]", forms, "${TEST_EAGER_UNSUPPORTED:=x}")
	}
}

func TestExpandString_MissingVariableInADefaultIsReported(t *testing.T) {
	expander := newEnvExpander(nil)

	got, err := expander.expandString("${TEST_MISSING_OUTER:-${TEST_MISSING_INNER}}")
	if err != nil {
		t.Fatalf("expandString: %v", err)
	}
	if got != "" {
		t.Errorf("expandString: got %q, want an empty string", got)
	}
	names := expander.missingNames()
	if len(names) != 1 || names[0] != "TEST_MISSING_INNER" {
		t.Errorf("missingNames: got %v, want [TEST_MISSING_INNER]", names)
	}
}

func TestExpandString_MissingVariableIsReported(t *testing.T) {
	expander := newEnvExpander(nil)

	got, err := expander.expandString("${TEST_MISSING_VARIABLE}")
	if err != nil {
		t.Fatalf("expandString: %v", err)
	}
	if got != "" {
		t.Errorf("expandString: got %q, want an empty string", got)
	}
	names := expander.missingNames()
	if len(names) != 1 || names[0] != "TEST_MISSING_VARIABLE" {
		t.Errorf("missingNames: got %v, want [TEST_MISSING_VARIABLE]", names)
	}
}

func TestExpandString_DefaultSuppressesTheMissingVariableWarning(t *testing.T) {
	expander := newEnvExpander(nil)

	got, err := expander.expandString("${TEST_MISSING_DEFAULT:-fallback}")
	if err != nil {
		t.Fatalf("expandString: %v", err)
	}
	if got != "fallback" {
		t.Errorf("expandString: got %q, want %q", got, "fallback")
	}
	if names := expander.missingNames(); len(names) != 0 {
		t.Errorf("unexpected missing variables: %v", names)
	}
}

func TestExpandString_RequiredForm(t *testing.T) {
	t.Setenv("TEST_REQUIRED_VALUE", "value")
	t.Setenv("TEST_REQUIRED_EMPTY", "")
	unsetTestVariable(t, "TEST_REQUIRED_UNSET")

	tests := []struct {
		name        string
		value       string
		want        string
		wantErr     bool
		wantMessage string
	}{
		{
			name:  "variable that is set",
			value: "${TEST_REQUIRED_VALUE:?the value is required}",
			want:  "value",
		},
		{
			name:        "variable that is not set",
			value:       "${TEST_REQUIRED_UNSET:?the value is required}",
			wantErr:     true,
			wantMessage: "the value is required",
		},
		{
			name:        "variable that is empty",
			value:       "${TEST_REQUIRED_EMPTY:?the value is required}",
			wantErr:     true,
			wantMessage: "the value is required",
		},
		{
			name:        "an empty message uses the name of the variable",
			value:       "${TEST_REQUIRED_UNSET:?}",
			wantErr:     true,
			wantMessage: "TEST_REQUIRED_UNSET",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			expander := newEnvExpander(nil)

			got, err := expander.expandString(testCase.value)
			if testCase.wantErr {
				if !errors.Is(err, errEnvVarRequired) {
					t.Fatalf("expandString(%q): got %v, want %v", testCase.value, err, errEnvVarRequired)
				}
				if err.Error() != errEnvVarRequired.Error()+": "+testCase.wantMessage {
					t.Errorf("expandString(%q): got %q, want the message %q", testCase.value, err, testCase.wantMessage)
				}

				return
			}
			if err != nil {
				t.Fatalf("expandString(%q): %v", testCase.value, err)
			}
			if got != testCase.want {
				t.Errorf("expandString(%q): got %q, want %q", testCase.value, got, testCase.want)
			}
		})
	}
}

func TestExpandString_UnsupportedForms(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		wantForm string
	}{
		{
			name:     "assignment",
			value:    "${TEST_UNSUPPORTED:=x}",
			wantForm: "${TEST_UNSUPPORTED:=x}",
		},
		{
			name:     "alternate value",
			value:    "${TEST_UNSUPPORTED:+x}",
			wantForm: "${TEST_UNSUPPORTED:+x}",
		},
		{
			name:     "default without a colon",
			value:    "${TEST_UNSUPPORTED-x}",
			wantForm: "${TEST_UNSUPPORTED-x}",
		},
		{
			name:     "required without a colon",
			value:    "${TEST_UNSUPPORTED?x}",
			wantForm: "${TEST_UNSUPPORTED?x}",
		},
		{
			name:     "empty name",
			value:    "${}",
			wantForm: "${}",
		},
		{
			name:     "name that starts with a digit",
			value:    "${1TEST}",
			wantForm: "${1TEST}",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			expander := newEnvExpander(nil)

			got, err := expander.expandString(testCase.value)
			if err != nil {
				t.Fatalf("expandString(%q): %v", testCase.value, err)
			}
			if got != "" {
				t.Errorf("expandString(%q): got %q, want an empty string", testCase.value, got)
			}
			forms := expander.unsupportedForms()
			if len(forms) != 1 || forms[0] != testCase.wantForm {
				t.Errorf("unsupportedForms: got %v, want [%s]", forms, testCase.wantForm)
			}
			if names := expander.missingNames(); len(names) != 0 {
				t.Errorf("unexpected missing variables: %v", names)
			}
		})
	}
}

func TestExpandString_MixedForms(t *testing.T) {
	t.Setenv("TEST_MIXED_VALUE", "value")

	expander := newEnvExpander(nil)
	value := "a${TEST_MIXED_VALUE}b${TEST_MIXED_UNSUPPORTED:=x}c$$d"

	got, err := expander.expandString(value)
	if err != nil {
		t.Fatalf("expandString(%q): %v", value, err)
	}
	if got != "avaluebc$d" {
		t.Errorf("expandString(%q): got %q, want %q", value, got, "avaluebc$d")
	}
	forms := expander.unsupportedForms()
	if len(forms) != 1 || forms[0] != "${TEST_MIXED_UNSUPPORTED:=x}" {
		t.Errorf("unsupportedForms: got %v, want [%s]", forms, "${TEST_MIXED_UNSUPPORTED:=x}")
	}
}

func TestUnsupportedForms_AreDeduplicatedAndSorted(t *testing.T) {
	expander := newEnvExpander(nil)
	value := "${TEST_SORT_B:=x} ${TEST_SORT_A:=y} ${TEST_SORT_B:=x}"

	if _, err := expander.expandString(value); err != nil {
		t.Fatalf("expandString(%q): %v", value, err)
	}
	forms := expander.unsupportedForms()
	want := []string{"${TEST_SORT_A:=y}", "${TEST_SORT_B:=x}"}
	if !reflect.DeepEqual(forms, want) {
		t.Errorf("unsupportedForms: got %v, want %v", forms, want)
	}
}

func TestUnsupportedForms_WarningNamesTheForm(t *testing.T) {
	expander := newEnvExpander(nil)

	if _, err := expander.expandString("${TEST_WARNING:=x}"); err != nil {
		t.Fatalf("expandString: %v", err)
	}
	forms := expander.unsupportedForms()
	if len(forms) != 1 {
		t.Fatalf("unsupportedForms: got %v, want one form", forms)
	}

	warning := fmt.Sprintf(unsupportedFormWarningFormat, "app", forms[0])
	want := `command "app": unsupported environment reference form "${TEST_WARNING:=x}" is not supported`
	if warning != want {
		t.Errorf("warning: got %q, want %q", warning, want)
	}
}

func TestExpandEnv_ExpandsTheValuesOfTheMap(t *testing.T) {
	t.Setenv("TEST_ENV_VALUE", "value")

	expander := newEnvExpander(map[string]string{
		"PLAIN":    "$TEST_ENV_VALUE",
		"DEFAULT":  "${TEST_ENV_UNSET:-fallback}",
		"NESTED":   "${TEST_ENV_OUTER:-${TEST_ENV_VALUE}}",
		"MIXED":    "a${TEST_ENV_VALUE}b",
		"LITERAL":  "$$",
		"UNSUPP":   "${TEST_ENV_UNSET:=x}",
		"REQUIRED": "${TEST_ENV_VALUE:?the value is required}",
	})

	env, err := expander.expandEnv()
	if err != nil {
		t.Fatalf("expandEnv: %v", err)
	}

	want := map[string]string{
		"PLAIN":    "value",
		"DEFAULT":  "fallback",
		"NESTED":   "value",
		"MIXED":    "avalueb",
		"LITERAL":  "$",
		"UNSUPP":   "",
		"REQUIRED": "value",
	}
	for name, value := range want {
		if env[name] != value {
			t.Errorf("env %s: got %q, want %q", name, env[name], value)
		}
	}

	forms := expander.unsupportedForms()
	if len(forms) != 1 || forms[0] != "${TEST_ENV_UNSET:=x}" {
		t.Errorf("unsupportedForms: got %v, want [%s]", forms, "${TEST_ENV_UNSET:=x}")
	}
}

func TestExpandEnv_SelfReferenceUsesTheInheritedValue(t *testing.T) {
	t.Setenv("TEST_SELF_PATH", "/usr/bin")

	expander := newEnvExpander(map[string]string{"TEST_SELF_PATH": "/opt/bin:$TEST_SELF_PATH"})

	env, err := expander.expandEnv()
	if err != nil {
		t.Fatalf("expandEnv: %v", err)
	}
	if got := env["TEST_SELF_PATH"]; got != "/opt/bin:/usr/bin" {
		t.Errorf("env TEST_SELF_PATH: got %q, want %q", got, "/opt/bin:/usr/bin")
	}
}

func TestExpandEnv_CycleIsReported(t *testing.T) {
	expander := newEnvExpander(map[string]string{"TEST_CYCLE_A": "$TEST_CYCLE_B", "TEST_CYCLE_B": "$TEST_CYCLE_A"})

	if _, err := expander.expandEnv(); !errors.Is(err, errEnvVarCycle) {
		t.Fatalf("expandEnv: got %v, want %v", err, errEnvVarCycle)
	}
}

// unsetTestVariable removes a variable from the environment of the process for
// the duration of the test, so that the test does not depend on the
// environment of the machine.
func unsetTestVariable(t *testing.T, name string) {
	t.Helper()

	value, found := os.LookupEnv(name)
	if !found {
		return
	}

	// t.Setenv restores the original value when the test ends.
	t.Setenv(name, value)
	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("unset %s: %v", name, err)
	}
}
