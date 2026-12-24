package launcher

import (
	"slices"
	"strings"
	"testing"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

func TestPercentReferenceWarnings(t *testing.T) {
	t.Setenv("TEST_SHELLWARN_HOME", "/home/user")

	tests := []struct {
		name string
		cmd  config.Command
		want []string
	}{
		{
			name: "shell mode with the default shell reports the reference",
			cmd: config.Command{
				Name:  "app",
				Shell: true,
				Args:  []string{"--config", "%TEST_SHELLWARN_HOME%/app.yaml"},
			},
			want: []string{
				`command "app": argument 2 contains the percent reference "%TEST_SHELLWARN_HOME%", which cmd.exe expands`,
			},
		},
		{
			name: "the env map of the command takes precedence over the process",
			cmd: config.Command{
				Name:  "app",
				Shell: true,
				Args:  []string{"%FROM_THE_MAP%"},
				Env:   map[string]string{"FROM_THE_MAP": "value"},
			},
			want: []string{
				`command "app": argument 1 contains the percent reference "%FROM_THE_MAP%", which cmd.exe expands`,
			},
		},
		{
			name: "a variable that is not set is not reported",
			cmd: config.Command{
				Name:  "app",
				Shell: true,
				Args:  []string{"%TEST_SHELLWARN_MISSING%"},
			},
			want: nil,
		},
		{
			name: "the delayed expansion form is not reported",
			cmd: config.Command{
				Name:  "app",
				Shell: true,
				Args:  []string{"!TEST_SHELLWARN_HOME!"},
			},
			want: nil,
		},
		{
			name: "a command that does not run through a shell is not reported",
			cmd: config.Command{
				Name: "app",
				Args: []string{"%TEST_SHELLWARN_HOME%"},
			},
			want: nil,
		},
		{
			name: "a shell other than cmd.exe is not reported",
			cmd: config.Command{
				Name:      "app",
				Shell:     true,
				ShellPath: "/bin/bash",
				Args:      []string{"%TEST_SHELLWARN_HOME%"},
			},
			want: nil,
		},
		{
			name: "a shell path that names cmd.exe is reported",
			cmd: config.Command{
				Name:      "app",
				Shell:     true,
				ShellPath: `C:\Windows\System32\cmd.exe`,
				Args:      []string{"%TEST_SHELLWARN_HOME%"},
			},
			want: []string{
				`command "app": argument 1 contains the percent reference "%TEST_SHELLWARN_HOME%", which cmd.exe expands`,
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := percentReferenceWarnings(&testCase.cmd)
			if !slices.Equal(got, testCase.want) {
				t.Errorf("warnings: got %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestPercentReferenceWarnings_NameTheReferenceNotTheArgument(t *testing.T) {
	t.Setenv("TEST_SHELLWARN_SECRET", "value")

	cmd := config.Command{
		Name:  "app",
		Shell: true,
		Args:  []string{"--token=%TEST_SHELLWARN_SECRET%"},
	}

	warnings := percentReferenceWarnings(&cmd)
	if len(warnings) != 1 {
		t.Fatalf("warnings: got %v, want one warning", warnings)
	}
	if strings.Contains(warnings[0], "--token=") {
		t.Errorf("the warning must not contain the text of the argument, got %q", warnings[0])
	}
	if !strings.Contains(warnings[0], "%TEST_SHELLWARN_SECRET%") {
		t.Errorf("the warning must name the reference, got %q", warnings[0])
	}
}
