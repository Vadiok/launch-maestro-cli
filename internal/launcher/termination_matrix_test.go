package launcher

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/logger"
	"github.com/vadiok/launch-maestro-cli/internal/testutil"
)

// matrixReadyFileEnv is the environment variable through which the
// raw matrix fixtures learn the absolute path of their readiness
// marker.
const matrixReadyFileEnv = "MATRIX_READY_FILE"

// escalationLogMessage is the stop-path log record proving that the
// grace period expired and the stop escalated to a forced group
// signal.
const escalationLogMessage = "stop grace period expired, escalating to a forced group signal"

// degradedLockLogMessage is the warn record proving that the store
// update continued without the advisory lock.
const degradedLockLogMessage = "cannot lock the pid store, concurrent invocations may lose entries"

// rawMatrixFixture is a process-group fixture started directly by the
// test (never through a name-based lookup): the leader runs the given
// script in its own process group, touches the ready file when its
// setup is complete, and is reaped by a background wait so liveness
// probes observe a real exit.
type rawMatrixFixture struct {
	cmd       *exec.Cmd
	readyFile string
}

// startRawMatrixFixture starts the fixture script in its own process
// group and returns once the ready file exists, so the test never
// signals an unprepared process.
func startRawMatrixFixture(t *testing.T, script string) *rawMatrixFixture {
	t.Helper()

	readyFile := filepath.Join(t.TempDir(), "ready")

	//nolint:noctx // The fixture script is a fixed test constant; its lifetime is bounded by the cleanup kill.
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(os.Environ(), matrixReadyFileEnv+"="+readyFile)
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start fixture %q: %v", script, err)
	}

	fixture := &rawMatrixFixture{cmd: cmd, readyFile: readyFile}
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() {
		_ = forceKillGroup(cmd.Process.Pid)
		waitForProcessGone(t, cmd.Process.Pid)
	})

	testutil.WaitForReadyFile(t, readyFile, 5*time.Second)

	return fixture
}

// terminationMatrixRow is one row of the termination matrix: a process
// fixture whose trap and teardown behavior is declared as data, and
// the observable outcomes the stop must produce.
type terminationMatrixRow struct {
	name string
	// trap: the leader ignores SIGTERM instead of exiting on it.
	trap bool
	// exitWithinGrace: the leader exits during the grace period.
	exitWithinGrace bool
	// groupTearsDown: the group empties without a forced kill. It is
	// false only for the rows whose members survive until the
	// escalated SIGKILL.
	groupTearsDown bool
	// expectEscalation: the stop escalates to a group SIGKILL.
	expectEscalation bool
	// expectStoreRemoved: the stop removes the tracked entry.
	expectStoreRemoved bool
	// lockFails: the lock acquisition seam fails during the stop,
	// exercising the warn-and-continue store update.
	lockFails bool
	// cancelContext: the stop runs with an already canceled context,
	// exercising the interrupted path.
	cancelContext bool
	// unverifiable: the tracked entry carries no start time, so the
	// verified identity check withholds the signal.
	unverifiable bool
	// grace overrides the stop grace period; zero means the shared
	// short test grace.
	grace         time.Duration
	wantResult    StopResult
	wantErr       error
	wantAliveProc bool
	// start builds the row's process fixture and returns its PID
	// after its readiness guarantee holds.
	start func(t *testing.T) int
}

// setupMatrixStore builds the PIDStore for one matrix row: the short
// test grace (widened by the row when set), the injected lock seam for
// the lock-failure rows, and the tracked entry of the fixture process
// (without a start time for the unverifiable rows). It returns the
// populated store and the path of its persisted file.
func setupMatrixStore(t *testing.T, test terminationMatrixRow, pid int, log *slog.Logger) (*PIDStore, string) {
	t.Helper()

	grace := test.grace
	if grace == 0 {
		grace = testStopGrace
	}

	var opts []PIDStoreOption
	opts = append(opts, WithStopGracePeriod(grace))
	if test.lockFails {
		opts = append(opts, WithLockAcquisition(func(context.Context, string) (*os.File, error) {
			return nil, errLockSeamFailed
		}))
	}

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, log, opts...)

	var startTime uint64
	if !test.unverifiable {
		readTime, ok := processStartTime(pid)
		if !ok {
			t.Fatalf("cannot read the start time of pid %d", pid)
		}
		startTime = readTime
	}
	store.Put("matrix", trackedProcess{PID: pid, StartTime: startTime})

	return store, path
}

// assertMatrixStopResult asserts the stop result, the wrapped error,
// the escalation record, and the degraded lock warning of one matrix
// row against the captured log.
func assertMatrixStopResult(
	t *testing.T,
	test terminationMatrixRow,
	result StopResult,
	err error,
	logOutput string,
) {
	t.Helper()

	if test.wantErr == nil {
		if err != nil {
			t.Fatalf("Stop: %v", err)
		}
	} else if !errors.Is(err, test.wantErr) {
		t.Fatalf("expected the error to wrap %v, got: %v", test.wantErr, err)
	}
	if result != test.wantResult {
		t.Errorf("result: got %v, want %v", result, test.wantResult)
	}

	if strings.Contains(logOutput, escalationLogMessage) != test.expectEscalation {
		t.Errorf(
			"escalation record: got %t, want %t (log: %q)",
			strings.Contains(logOutput, escalationLogMessage), test.expectEscalation, logOutput,
		)
	}
	if test.lockFails && !strings.Contains(logOutput, degradedLockLogMessage) {
		t.Errorf("expected the degraded lock warning in the log, got: %q", logOutput)
	}
}

// assertMatrixStoreState asserts the persisted store state and the
// fixture liveness after the stop: a removed entry implies the process
// is gone and the store no longer tracks it; a kept entry implies the
// store still tracks it, and the process is alive when the row
// expects the stop to have left it untouched.
func assertMatrixStoreState(t *testing.T, test terminationMatrixRow, pid int, path string) {
	t.Helper()

	if test.expectStoreRemoved {
		waitForProcessGone(t, pid)
		assertStoreEntryAbsent(t, path, "matrix")

		return
	}

	if test.wantAliveProc && !IsProcessRunning(pid) {
		t.Error("expected the process to still be alive after the untouched stop")
	}
	reloaded := NewPIDStore(path, logger.New())
	if loadErr := reloaded.Load(); loadErr != nil {
		t.Fatalf("reload the persisted store: %v", loadErr)
	}
	if _, ok := reloaded.Get("matrix"); !ok {
		t.Error("expected the entry to stay in the persisted store")
	}
}

// runTerminationMatrixRow executes one matrix row through the
// PIDStore stop path and asserts the row's observable outcomes: the
// stop result, the escalation record, the persisted store state, and
// the liveness of the fixture process.
func runTerminationMatrixRow(t *testing.T, test terminationMatrixRow) {
	t.Helper()

	pid := test.start(t)

	log, buf := newCapturedLogger()
	store, path := setupMatrixStore(t, test, pid, log)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if test.cancelContext {
		cancel()
	}

	result, err := store.Stop(ctx, "matrix", StopOptions{})
	assertMatrixStopResult(t, test, result, err, buf.String())
	assertMatrixStoreState(t, test, pid, path)
}

// TestTerminationMatrix drives the documented termination scenarios of
// the unified protocol through the PIDStore stop path as data rows
// (FR-006): graceful exits within the grace period, escalation when
// the group survives SIGTERM, verified identity before signaling, and
// the lock-failure and context-cancellation degradation paths. Every
// expected outcome is an observable condition (stop result, PID gone,
// persisted store state), never a timing assumption.
func TestTerminationMatrix(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "linux" {
		t.Skip("termination matrix test requires Linux process signaling")
	}

	for _, test := range []terminationMatrixRow{
		{
			name:               "no trap, exits within grace, group tears down",
			trap:               false,
			exitWithinGrace:    true,
			groupTearsDown:     true,
			expectEscalation:   false,
			expectStoreRemoved: true,
			wantResult:         StopResultStopped,
			start: func(t *testing.T) int {
				t.Helper()

				cmd, err := startSleepProcess()
				if err != nil {
					t.Fatalf("start sleep fixture: %v", err)
				}
				go func() { _ = cmd.Wait() }()
				t.Cleanup(func() {
					_ = cmd.Process.Kill()
					waitForProcessGone(t, cmd.Process.Pid)
				})

				return cmd.Process.Pid
			},
		},
		{
			name:               "trap, exits within grace, group tears down",
			trap:               true,
			exitWithinGrace:    true,
			groupTearsDown:     true,
			expectEscalation:   false,
			expectStoreRemoved: true,
			// The leader ignores SIGTERM but exits on its own well
			// inside the widened grace period of this row.
			grace:      2 * time.Second,
			wantResult: StopResultStopped,
			start: func(t *testing.T) int {
				t.Helper()

				fixture := startRawMatrixFixture(t,
					`touch "$`+matrixReadyFileEnv+`"; `+
						`trap "" TERM; `+
						`sleep 0.3`)

				return fixture.cmd.Process.Pid
			},
		},
		{
			name:             "trap, survives grace, forced group kill",
			trap:             true,
			exitWithinGrace:  false,
			groupTearsDown:   false,
			expectEscalation: true,
			// The group is torn down by the escalated SIGKILL, so
			// the entry is removed once the teardown is confirmed.
			expectStoreRemoved: true,
			wantResult:         StopResultStopped,
			start: func(t *testing.T) int {
				t.Helper()

				proc := testutil.StartTrappedProcess(t, "sleep 60 & wait")

				return proc.PID
			},
		},
		{
			name:             "no trap, leader exits, lingering members force escalation",
			trap:             false,
			exitWithinGrace:  true,
			groupTearsDown:   false,
			expectEscalation: true,
			// The escalated SIGKILL tears the lingering members down,
			// so the entry is removed once the teardown is confirmed.
			expectStoreRemoved: true,
			wantResult:         StopResultStopped,
			start: func(t *testing.T) int {
				t.Helper()

				fixture := startRawMatrixFixture(t,
					`touch "$`+matrixReadyFileEnv+`"; `+
						`trap 'exit 0' TERM; `+
						`sh -c 'trap "" TERM; sleep 60' & wait`)

				return fixture.cmd.Process.Pid
			},
		},
		{
			name:               "trap, survives grace, lock failure warns and continues",
			trap:               true,
			exitWithinGrace:    false,
			groupTearsDown:     false,
			expectEscalation:   true,
			expectStoreRemoved: true,
			lockFails:          true,
			wantResult:         StopResultStopped,
			start: func(t *testing.T) int {
				t.Helper()

				proc := testutil.StartTrappedProcess(t, "sleep 60 & wait")

				return proc.PID
			},
		},
		{
			name:             "trap, canceled context aborts the stop",
			trap:             true,
			exitWithinGrace:  false,
			groupTearsDown:   false,
			expectEscalation: false,
			// The interrupted stop leaves the tracked entry in place.
			expectStoreRemoved: false,
			cancelContext:      true,
			wantResult:         StopResultLeftUntouched,
			wantErr:            context.Canceled,
			wantAliveProc:      true,
			start: func(t *testing.T) int {
				t.Helper()

				proc := testutil.StartTrappedProcess(t, "sleep 60 & wait")

				return proc.PID
			},
		},
		{
			name:             "unverifiable identity withholds the signal",
			trap:             true,
			exitWithinGrace:  false,
			groupTearsDown:   false,
			expectEscalation: false,
			// A process whose identity cannot be verified is never
			// signaled and stays tracked.
			expectStoreRemoved: false,
			unverifiable:       true,
			wantResult:         StopResultLeftUntouched,
			wantAliveProc:      true,
			start: func(t *testing.T) int {
				t.Helper()

				proc := testutil.StartTrappedProcess(t, "sleep 60 & wait")

				return proc.PID
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			runTerminationMatrixRow(t, test)
		})
	}
}
