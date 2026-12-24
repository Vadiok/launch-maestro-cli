package config

import (
	"slices"
	"testing"
)

// TestEncodeWindowsArgument checks the encoding of a single argument with the
// rules of the C runtime argument parser, byte for byte. The tests run on
// every platform: the encoder is platform-independent, and only the shell
// that runs the command is not.
func TestEncodeWindowsArgument(t *testing.T) {
	tests := []struct {
		name string
		arg  string
		want string
	}{
		{
			name: "empty argument",
			arg:  "",
			want: `""`,
		},
		{
			name: "no spaces",
			arg:  "simple",
			want: "simple",
		},
		{
			name: "a path without spaces",
			arg:  `C:\path\to\app.exe`,
			want: `C:\path\to\app.exe`,
		},
		{
			name: "a path with spaces",
			arg:  `C:\Program Files\app.exe`,
			want: `"C:\Program Files\app.exe"`,
		},
		{
			name: "a percent reference",
			arg:  "%VAR%",
			want: "%VAR%",
		},
		{
			name: "a delayed expansion reference",
			arg:  "!VAR!",
			want: "!VAR!",
		},
		{
			name: "a metacharacter without spaces",
			arg:  "a&b",
			want: "a&b",
		},
		{
			name: "a space",
			arg:  "hello world",
			want: `"hello world"`,
		},
		{
			name: "a tab",
			arg:  "tab\there",
			want: "\"tab\there\"",
		},
		{
			name: "an embedded double quote",
			arg:  `say "hi"`,
			want: `"say \"hi\""`,
		},
		{
			name: "an embedded double quote without a space",
			arg:  `say"hi"`,
			want: `"say\"hi\""`,
		},
		{
			name: "a single embedded double quote without a space",
			arg:  `a"b`,
			want: `"a\"b"`,
		},
		{
			name: "spaces, an embedded quote and a metacharacter",
			arg:  `it's a "test" & more`,
			want: `"it's a \"test\" & more"`,
		},
		{
			name: "a trailing backslash",
			arg:  `a b\`,
			want: `"a b\\"`,
		},
		{
			name: "a backslash in front of an embedded quote",
			arg:  `a "b\`,
			want: `"a \"b\\"`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := encodeWindowsArgument(testCase.arg); got != testCase.want {
				t.Errorf("encodeWindowsArgument(%q): got %q, want %q", testCase.arg, got, testCase.want)
			}
		})
	}
}

// TestEncodeWindowsCommandLine checks the payload that is handed to cmd.exe,
// byte for byte: the arguments are encoded with the rules of the C runtime,
// every cmd.exe metacharacter outside a quoted region is escaped with a
// caret, and the payload is wrapped in one pair of double quotes.
func TestEncodeWindowsCommandLine(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		args []string
		want string
	}{
		{
			name: "no arguments",
			cmd:  "echo",
			want: `"echo"`,
		},
		{
			name: "an argument without spaces",
			cmd:  "echo",
			args: []string{"hello"},
			want: `"echo hello"`,
		},
		{
			name: "an argument with a space",
			cmd:  "echo",
			args: []string{"hello world"},
			want: `"echo "hello world""`,
		},
		{
			name: "a pipe in the raw command",
			cmd:  "echo hello | tr a-z A-Z",
			want: `"echo hello ^| tr a-z A-Z"`,
		},
		{
			name: "a percent reference",
			cmd:  "echo",
			args: []string{"%VAR%"},
			want: `"echo %VAR%"`,
		},
		{
			name: "a delayed expansion reference",
			cmd:  "echo",
			args: []string{"!VAR!"},
			want: `"echo !VAR!"`,
		},
		{
			name: "an ampersand",
			cmd:  "echo",
			args: []string{"a&b"},
			want: `"echo a^&b"`,
		},
		{
			name: "a pipe",
			cmd:  "echo",
			args: []string{"a|b"},
			want: `"echo a^|b"`,
		},
		{
			name: "a redirect in",
			cmd:  "echo",
			args: []string{"a<b"},
			want: `"echo a^<b"`,
		},
		{
			name: "a redirect out",
			cmd:  "echo",
			args: []string{"a>b"},
			want: `"echo a^>b"`,
		},
		{
			name: "a caret",
			cmd:  "echo",
			args: []string{"a^b"},
			want: `"echo a^^b"`,
		},
		{
			name: "an empty argument",
			cmd:  "echo",
			args: []string{""},
			want: `"echo """`,
		},
		{
			name: "a newline",
			cmd:  "echo",
			args: []string{"one\ntwo"},
			want: "\"echo one^\ntwo\"",
		},
		{
			name: "an argument with embedded quotes",
			cmd:  "echo",
			args: []string{`say "hi"`},
			want: `"echo "say \"hi\"""`,
		},
		{
			name: "an argument with an embedded quote and no space",
			cmd:  "echo",
			args: []string{`say"hi"`},
			want: `"echo "say\"hi\"""`,
		},
		{
			name: "a metacharacter after an unquoted quote of an argument",
			cmd:  "echo",
			args: []string{`a"b&c`},
			want: `"echo "a\"b^&c""`,
		},
		{
			name: "a metacharacter inside the quotes of the raw command",
			cmd:  `echo "a & b"`,
			want: `"echo "a & b""`,
		},
		{
			name: "several arguments",
			cmd:  "myapp",
			args: []string{"a b", "c&d", ""},
			want: `"myapp "a b" c^&d """`,
		},
		{
			name: "a quoted program path",
			cmd:  `C:\Program Files\app.exe`,
			want: `"C:\Program Files\app.exe"`,
		},
		{
			name: "a metacharacter inside the quotes of an argument",
			cmd:  "echo",
			args: []string{`it's a "test" & more`},
			want: `"echo "it's a \"test\" & more""`,
		},
		{
			name: "a metacharacter after an unbalanced quote of an argument",
			cmd:  "echo",
			args: []string{`a " b & c`},
			want: `"echo "a \" b ^& c""`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := encodeWindowsCommandLine(testCase.cmd, testCase.args); got != testCase.want {
				t.Errorf("encodeWindowsCommandLine(%q, %q): got %q, want %q",
					testCase.cmd, testCase.args, got, testCase.want)
			}
		})
	}
}

// TestPercentReferences checks which percent references of an argument are
// reported: the references to variables that are set, including a variable
// that is set to an empty value, because cmd.exe expands those; a reference
// to a variable that is not set reaches cmd.exe unchanged and is not
// reported.
func TestPercentReferences(t *testing.T) {
	t.Setenv("TEST_PERCENT_HOME", "/home/user")
	t.Setenv("TEST_PERCENT_EMPTY", "")

	tests := []struct {
		name string
		arg  string
		env  map[string]string
		want []string
	}{
		{
			name: "a variable of the environment of the process",
			arg:  "echo %TEST_PERCENT_HOME%/bin",
			want: []string{"%TEST_PERCENT_HOME%"},
		},
		{
			name: "a variable of the env map of the command",
			arg:  "%FROM_THE_MAP%",
			env:  map[string]string{"FROM_THE_MAP": "value"},
			want: []string{"%FROM_THE_MAP%"},
		},
		{
			name: "a variable that is set to an empty value",
			arg:  "%TEST_PERCENT_EMPTY%",
			want: []string{"%TEST_PERCENT_EMPTY%"},
		},
		{
			name: "a variable of the env map that is set to an empty value",
			arg:  "%EMPTY_FROM_THE_MAP%",
			env:  map[string]string{"EMPTY_FROM_THE_MAP": ""},
			want: []string{"%EMPTY_FROM_THE_MAP%"},
		},
		{
			name: "a variable that is not set",
			arg:  "%TEST_PERCENT_MISSING%",
			want: nil,
		},
		{
			name: "a single percent sign",
			arg:  "100% done",
			want: nil,
		},
		{
			name: "several references",
			arg:  "%TEST_PERCENT_HOME% %FROM_THE_MAP%",
			env:  map[string]string{"FROM_THE_MAP": "value"},
			want: []string{"%TEST_PERCENT_HOME%", "%FROM_THE_MAP%"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := PercentReferences(testCase.arg, testCase.env)
			if !slices.Equal(got, testCase.want) {
				t.Errorf("PercentReferences(%q, %v): got %v, want %v", testCase.arg, testCase.env, got, testCase.want)
			}
		})
	}
}
