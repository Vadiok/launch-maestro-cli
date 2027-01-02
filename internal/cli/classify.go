package cli

import "errors"

// Exit-code contract of the command line tool (FR-004, FR-006). Classify is
// the single decision point that maps an error to an exit code:
//
//   - 0 (success): the invocation completed without an error.
//   - 2 (usage): a misuse of the command line: a flag parsing failure
//     (wrapped as a UsageError at the single wrap site of each subcommand,
//     in parseSubcommandFlags), an unknown subcommand, an invalid
//     environment variable value, or a missing required flag.
//   - 1 (operational): everything else: a configuration load, save or
//     validation failure, an unknown command name at runtime, a launch or
//     stop failure, a PID store error, a dependency cycle, or an
//     interruption-induced failure. An interruption (SIGINT/SIGTERM) is
//     delivered through context cancellation into the run path and resolves
//     to 0 on a clean shutdown or to 1 through this operational path,
//     exactly as the current implementation does.
//
// Sentinel catalog (FR-005). Every exported sentinel error of the internal
// packages is operational (exit 1):
//
//   - config.ErrInvalidSecondsFormat, config.ErrSecondsNotANumber,
//     config.ErrSecondsInfinite, config.ErrSecondsNegative and
//     config.ErrSecondsOutOfRange: an invalid duration value, in the
//     configuration or on the command line;
//   - launcher.ErrPIDStoreLoad, launcher.ErrCommandsAlreadyRunning and
//     launcher.ErrCommandNotTracked: a PID store, launch guard or stop
//     failure.
//
// The usage sentinels of this package (ErrNameFlagRequired,
// ErrCmdFlagRequired, ErrInvalidEnvVar, ErrUnknownCommand and
// ErrRestartWithSubcommand) classify as usage (exit 2) when wrapped with
// NewUsageError, which is how the subcommands report them;
// ErrConfigFileExists is operational. Classification uses only errors.As
// on the internal UsageError type: there is no message-text sniffing, and
// the flag package is never referenced here, so the classification stays
// flag-library independent.
const (
	// ExitSuccess reports a successful invocation.
	ExitSuccess = 0
	// ExitOperational reports an operational failure.
	ExitOperational = 1
	// ExitUsage reports a misuse of the command line.
	ExitUsage = 2
)

// Usage errors of the command line: a misuse of the invocation, such as a
// missing required flag, a malformed environment variable, an unknown
// subcommand, or -restart used with a subcommand. Each is wrapped with
// NewUsageError at its report site so it classifies as exit code 2.
// ErrConfigFileExists is operational (exit 1).
var (
	// ErrNameFlagRequired is reported when a subcommand that requires a
	// command name runs without the -name flag.
	ErrNameFlagRequired = errors.New("-name flag is required")
	// ErrCmdFlagRequired is reported when add runs without the -cmd flag.
	ErrCmdFlagRequired = errors.New("-cmd flag is required")
	// ErrConfigFileExists is reported when init would overwrite an
	// existing configuration file without -force.
	ErrConfigFileExists = errors.New("config file already exists, use --force to overwrite")
	// ErrInvalidEnvVar is reported for a malformed KEY=VAL environment
	// variable item.
	ErrInvalidEnvVar = errors.New("invalid environment variable, expected KEY=VAL")
	// ErrUnknownCommand is reported for a subcommand that is not registered.
	ErrUnknownCommand = errors.New("unknown command; available commands: init, add, remove, stop, stop-all, list, status, validate, version")
	// ErrRestartWithSubcommand is returned when -restart is used with a
	// subcommand.
	ErrRestartWithSubcommand = errors.New("-restart can only be used with the main command, not with subcommands")
)

// UsageError is the type of usage errors: a misuse of the command line,
// such as an unknown subcommand, -restart used with a subcommand, or a
// flag parsing error.
type UsageError struct {
	err error
}

// Error returns the message of the wrapped error.
func (u *UsageError) Error() string {
	if u.err == nil {
		return ""
	}

	return u.err.Error()
}

// Unwrap returns the wrapped error.
func (u *UsageError) Unwrap() error {
	return u.err
}

// NewUsageError wraps err in a UsageError. It returns nil for nil and
// preserves existing UsageError wrappers.
func NewUsageError(err error) error {
	if err == nil {
		return nil
	}

	var usage *UsageError
	if errors.As(err, &usage) {
		return err
	}

	return &UsageError{err: err}
}

// Classify maps an error to the exit code required by the error taxonomy:
// nil is success (0), a usage error (reachable through errors.As on the
// internal UsageError type) is a misuse of the command line (2), and every
// other error is operational (1). It is the single classification site of
// the CLI and uses only errors.As: classification never inspects error
// message text and never references the flag package.
func Classify(err error) int {
	if err == nil {
		return ExitSuccess
	}

	var usage *UsageError
	if errors.As(err, &usage) {
		return ExitUsage
	}

	return ExitOperational
}
