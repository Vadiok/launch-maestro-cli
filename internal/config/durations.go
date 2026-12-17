package config

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"
)

// ErrSecondsOutOfRange is returned when a duration value cannot be
// represented as a length of time.
var ErrSecondsOutOfRange = errors.New("seconds value is out of range")

const (
	// minDurationNanoseconds is the smallest positive nanosecond count a
	// duration can hold: one nanosecond. A positive value below it is
	// truncated to zero, which the runtime reads as "not set".
	minDurationNanoseconds = 1.0

	// maxDurationNanoseconds is the exclusive upper bound of the nanosecond
	// count a duration can hold. float64(math.MaxInt64) is exactly 2^63,
	// which an int64 cannot hold, so the product of a conversion must stay
	// below it.
	maxDurationNanoseconds = float64(math.MaxInt64)

	// minDurationSecondsText and maxDurationSecondsText spell the bounds for
	// the operator.
	minDurationSecondsText = "0.000000001"
	maxDurationSecondsText = "9223372036.854775"

	// acceptedDurationRange describes the range of durations the tool honors.
	acceptedDurationRange = "accepted range: " + minDurationSecondsText + "s to " + maxDurationSecondsText + "s"
)

// ParseDurationSeconds parses a string into a duration, refusing the values
// that cannot be represented as a length of time. The rejected value is
// reported as the caller wrote it, together with the accepted range.
func ParseDurationSeconds(value string) (time.Duration, error) {
	seconds, err := ParseSeconds(value)
	if err != nil {
		return 0, err
	}

	if reason := durationRangeReason(value, seconds); reason != "" {
		return 0, fmt.Errorf("%w: %s %s (%s)", ErrSecondsOutOfRange, value, reason, acceptedDurationRange)
	}

	return time.Duration(seconds * float64(time.Second)), nil
}

// durationRangeReason returns why the given number of seconds cannot be
// represented as a length of time, or an empty string when it can. The text
// the operator wrote is needed as well: a positive value that is so small
// that it underflows to zero while it is parsed is indistinguishable from an
// explicit zero once it has become a number.
func durationRangeReason(value string, seconds float64) string {
	nanoseconds := seconds * float64(time.Second)

	switch {
	case nanoseconds >= maxDurationNanoseconds:
		return "is larger than the largest representable duration"
	case nanoseconds > 0 && nanoseconds < minDurationNanoseconds:
		return "is smaller than the smallest representable duration"
	case seconds == 0 && isNonZeroLiteral(value):
		return "is smaller than the smallest representable duration"
	}

	return ""
}

// isNonZeroLiteral reports whether the given text spells a number that is not
// zero. A positive number that is so small that it underflows to zero while
// it is parsed still spells a non-zero number, so the text tells an explicit
// zero apart from a value that disappeared.
func isNonZeroLiteral(value string) bool {
	rational, ok := new(big.Rat).SetString(value)

	return ok && rational.Sign() != 0
}

// DurationViolation describes one duration value that cannot be honored.
type DurationViolation struct {
	// Setting is the name of the setting the value belongs to, for example
	// "delay" or "health_check.timeout".
	Setting string
	// Command is the name of the command the setting belongs to. It is empty
	// when the value did not come from a command.
	Command string
	// Value is the value as the operator wrote it.
	Value string
	// Reason explains why the value was refused.
	Reason string
}

// String returns the description of the violation as the operator reads it.
func (v DurationViolation) String() string {
	location := v.Setting
	if v.Command != "" {
		location = fmt.Sprintf("command %q: %s", v.Command, v.Setting)
	}

	return fmt.Sprintf("%s: %s %s", location, v.Value, v.Reason)
}

// DurationRangeError reports every duration value that cannot be honored. It
// wraps ErrSecondsOutOfRange, so a caller recognizes the rejection with
// errors.Is.
type DurationRangeError struct {
	// Violations holds one entry per refused value.
	Violations []DurationViolation
	// AcceptedRange describes the range of durations the tool honors.
	AcceptedRange string
}

// Error returns the report that names every refused value and the accepted
// range.
func (e *DurationRangeError) Error() string {
	descriptions := make([]string, 0, len(e.Violations))
	for _, violation := range e.Violations {
		descriptions = append(descriptions, violation.String())
	}

	return "invalid duration values: " + strings.Join(descriptions, "; ") + " (" + e.AcceptedRange + ")"
}

// Unwrap returns the sentinel that identifies the rejection.
func (e *DurationRangeError) Unwrap() error {
	return ErrSecondsOutOfRange
}
