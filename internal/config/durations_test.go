package config

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseDurationSeconds(t *testing.T) {
	underflowedDecimal := "0." + strings.Repeat("0", 400) + "1"

	tests := []struct {
		name     string
		input    string
		expected time.Duration
		wantErr  error
	}{
		{"integer", "5", 5 * time.Second, nil},
		{"fraction", "0.25", 250 * time.Millisecond, nil},
		{"zero", "0", 0, nil},
		{"zero with an exponent", "0.0e-400", 0, nil},
		{"smallest representable", "0.000000001", time.Nanosecond, nil},
		{"rounded down to a nanosecond", "0.0000000015", time.Nanosecond, nil},
		{"largest representable", "9223372036.854775", time.Duration(9223372036854774784), nil},
		{"too large", "1e10", 0, ErrSecondsOutOfRange},
		{"just above the largest representable", "9223372036.854776", 0, ErrSecondsOutOfRange},
		{"too small", "0.0000000005", 0, ErrSecondsOutOfRange},
		{"underflowed to zero", "1e-400", 0, ErrSecondsOutOfRange},
		{"decimal underflowed to zero", underflowedDecimal, 0, ErrSecondsOutOfRange},
		{"invalid format", "abc", 0, ErrInvalidSecondsFormat},
		{"empty", "", 0, ErrInvalidSecondsFormat},
		{"not a number", "NaN", 0, ErrSecondsNotANumber},
		{"infinite", "Inf", 0, ErrSecondsInfinite},
		{"negative", "-5", 0, ErrSecondsNegative},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			duration, err := ParseDurationSeconds(testCase.input)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) {
					t.Fatalf("error: got %v, want %v", err, testCase.wantErr)
				}

				return
			}
			if err != nil {
				t.Fatalf("ParseDurationSeconds: %v", err)
			}
			if duration != testCase.expected {
				t.Errorf("duration: got %v, want %v", duration, testCase.expected)
			}
		})
	}
}

func TestParseDurationSeconds_ReportsTheValueAsWritten(t *testing.T) {
	_, err := ParseDurationSeconds("1e10")
	if err == nil {
		t.Fatal("expected an error for an out-of-range value")
	}
	if !strings.Contains(err.Error(), "1e10") {
		t.Errorf("expected the error to show the value as written, got %v", err)
	}
}

func TestDurationViolation_String(t *testing.T) {
	tests := []struct {
		name      string
		violation DurationViolation
		expected  string
	}{
		{
			name:      "with a command",
			violation: DurationViolation{Setting: "delay", Command: "api", Value: "1e10", Reason: "is larger than the largest representable duration"},
			expected:  `command "api": delay: 1e10 is larger than the largest representable duration`,
		},
		{
			name:      "without a command",
			violation: DurationViolation{Setting: "timeout", Value: "1e10", Reason: "is larger than the largest representable duration"},
			expected:  "timeout: 1e10 is larger than the largest representable duration",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.violation.String(); got != testCase.expected {
				t.Errorf("description: got %q, want %q", got, testCase.expected)
			}
		})
	}
}

func TestDurationRangeError_Error(t *testing.T) {
	err := &DurationRangeError{
		Violations: []DurationViolation{
			{Setting: "delay", Command: "api", Value: "1e10", Reason: "is larger than the largest representable duration"},
			{Setting: "health_check.timeout", Command: "web", Value: "0.0000000005", Reason: "is smaller than the smallest representable duration"},
		},
		AcceptedRange: acceptedDurationRange,
	}

	message := err.Error()
	for _, want := range []string{
		"invalid duration values",
		`command "api"`,
		"delay",
		"1e10",
		`command "web"`,
		"health_check.timeout",
		"0.0000000005",
		"accepted range: 0.000000001s to 9223372036.854775s",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("expected the report to contain %q, got %q", want, message)
		}
	}
}

func TestDurationRangeError_Unwrap(t *testing.T) {
	err := &DurationRangeError{
		Violations:    []DurationViolation{{Setting: "delay", Value: "1e10", Reason: "is larger than the largest representable duration"}},
		AcceptedRange: acceptedDurationRange,
	}

	if !errors.Is(err, ErrSecondsOutOfRange) {
		t.Errorf("expected the report to wrap ErrSecondsOutOfRange, got %v", err)
	}
}
