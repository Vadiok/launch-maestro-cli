package launcher

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// newDebugCapturedLogger returns a slog.Logger that writes every record,
// including the Debug records of the termination logs, to a new buffer.
func newDebugCapturedLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer

	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

// Static fake errors reported on the done channel of a fake tree, so the
// tests never define dynamic errors. The values match the errors a real
// command process reports for the same exit conditions.
var (
	errFakeExit137    = errors.New("exit status 137")
	errFakeExit1      = errors.New("exit status 1")
	errFakeExit9      = errors.New("exit status 9")
	errFakeSignalTerm = errors.New("signal: terminated")
)

// fakeTree simulates a process group for the termination-matrix tests. It
// implements the platform primitives of a terminationRequest, so the
// protocol runs against deterministic, race-safe state instead of real
// processes.
type fakeTree struct {
	mu sync.Mutex
	// entry is the tracked entry the fake is identified by.
	entry trackedProcess
	// alive reports whether the group has live members.
	alive bool
	// leaderRunning reports whether the leader PID is still running.
	leaderRunning bool
	// recheckOK reports whether the start time of the leader is readable.
	recheckOK bool
	// startTime is the start time the recheck reports.
	startTime uint64
	// termCount counts the graceful group signals that were delivered.
	termCount int
	// killCount counts the forced group kills that were issued.
	killCount int
	// termErr is returned by the graceful group signal.
	termErr error
	// killErr is returned by the forced group kill.
	killErr error
	// aliveChecks counts the group-liveness polls.
	aliveChecks int
	// aliveAfter dies the group after the given number of liveness polls.
	// Zero means the group never dies on its own.
	aliveAfter int
	// onTerm runs after the graceful group signal is recorded.
	onTerm func(tree *fakeTree)
	// onKill runs after the forced group kill is recorded.
	onKill func(tree *fakeTree)
	// done is the leader exit channel handed to the protocol in leader mode.
	done chan error
}

// newFakeTree creates a fake group whose identity re-checks confirm the
// given entry and whose leader keeps running until it is killed.
func newFakeTree(entry trackedProcess) *fakeTree {
	return &fakeTree{
		entry:         entry,
		alive:         true,
		leaderRunning: true,
		recheckOK:     entry.StartTime != 0,
		startTime:     entry.StartTime,
		done:          make(chan error, 1),
		killErr:       nil,
		aliveAfter:    0,
	}
}

// recheck implements the start-time recheck primitive.
func (tree *fakeTree) recheck(pid int) (uint64, bool) {
	tree.mu.Lock()
	defer tree.mu.Unlock()

	if pid != tree.entry.PID || !tree.recheckOK {
		return 0, false
	}

	return tree.startTime, true
}

// groupAlive implements the group-liveness primitive, honoring the
// aliveAfter die-out schedule.
func (tree *fakeTree) groupAlive(pid int) bool {
	tree.mu.Lock()
	defer tree.mu.Unlock()

	if pid != tree.entry.PID {
		return false
	}

	tree.aliveChecks++
	if tree.aliveAfter > 0 && tree.aliveChecks >= tree.aliveAfter {
		tree.alive = false
	}

	return tree.alive
}

// signalGroup implements the graceful group-signal primitive.
func (tree *fakeTree) signalGroup(pid int, _ syscall.Signal) error {
	tree.mu.Lock()
	if pid != tree.entry.PID {
		tree.mu.Unlock()

		return os.ErrProcessDone
	}
	tree.termCount++
	onTerm := tree.onTerm
	tree.mu.Unlock()

	if onTerm != nil {
		onTerm(tree)
	}

	tree.mu.Lock()
	defer tree.mu.Unlock()

	return tree.termErr
}

// forceKillGroup implements the forced group-kill primitive.
func (tree *fakeTree) forceKillGroup(pid int) error {
	tree.mu.Lock()
	if pid != tree.entry.PID {
		tree.mu.Unlock()

		return os.ErrProcessDone
	}
	tree.killCount++
	onKill := tree.onKill
	tree.mu.Unlock()

	if onKill != nil {
		onKill(tree)
	}

	tree.mu.Lock()
	defer tree.mu.Unlock()

	return tree.killErr
}

// processGone implements the leader-liveness primitive.
func (tree *fakeTree) processGone(pid int) bool {
	tree.mu.Lock()
	defer tree.mu.Unlock()

	return pid != tree.entry.PID || !tree.leaderRunning
}

// counts returns the delivered graceful signals and forced kills.
func (tree *fakeTree) counts() (int, int) {
	tree.mu.Lock()
	defer tree.mu.Unlock()

	return tree.termCount, tree.killCount
}

// request builds the termination request that runs the protocol against
// the fake. When leader is true, the fake's done channel is handed to the
// protocol as the leader exit channel.
func (tree *fakeTree) request(grace time.Duration, caller terminationCaller, leader, allowUnverified bool) terminationRequest {
	req := terminationRequest{
		Name:             "test-cmd",
		Entry:            tree.entry,
		Grace:            grace,
		Caller:           caller,
		AllowUnverified:  allowUnverified,
		recheckStartTime: tree.recheck,
		groupAlive:       tree.groupAlive,
		signalGroup:      tree.signalGroup,
		forceKillGroup:   tree.forceKillGroup,
		processGone:      tree.processGone,
	}
	if leader {
		req.Done = tree.done
	}

	return req
}

// TestTerminateTree_TermIgnoringGroup verifies the escalation path of the
// protocol: a group that ignores SIGTERM survives the grace period, the
// identity is re-verified, exactly one forced group kill is issued, the
// leader exit is awaited, and the teardown completes before the call
// returns.
func TestTerminateTree_TermIgnoringGroup(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		grace time.Duration
	}{
		{name: "short grace", grace: 50 * time.Millisecond},
		{name: "zero grace", grace: 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			entry := trackedProcess{PID: 4242, StartTime: 77}
			tree := newFakeTree(entry)
			// The group ignores SIGTERM: only the forced kill, simulated
			// by onKill, makes it die and reaps the leader.
			tree.onKill = func(tree *fakeTree) {
				tree.mu.Lock()
				tree.alive = false
				tree.mu.Unlock()
				tree.done <- errFakeExit137
			}

			log, buf := newDebugCapturedLogger()
			req := tree.request(testCase.grace, callerLaunch, true, true)
			req.log = log

			start := time.Now()
			outcome := terminateTree(t.Context(), req)
			elapsed := time.Since(start)

			if outcome.state != terminationCompleted {
				t.Errorf("expected outcome %v, got %v (%v)", terminationCompleted, outcome.state, outcome.err)
			}
			termCount, killCount := tree.counts()
			if termCount != 1 {
				t.Errorf("expected exactly one SIGTERM, got %d", termCount)
			}
			if killCount != 1 {
				t.Errorf("expected exactly one group SIGKILL, got %d", killCount)
			}
			if !strings.Contains(buf.String(), "command terminated") {
				t.Errorf("expected the termination log to contain %q, got %q", "command terminated", buf.String())
			}
			// Grace zero escalates immediately, a short grace after its
			// expiry: both stay far below the 2 s teardown deadline.
			if elapsed > time.Second {
				t.Errorf("the escalation took %v, which is longer than the teardown deadline", elapsed)
			}
		})
	}
}

// TestTerminateTree_LeaderExitsFirst verifies that a leader that exits
// within the grace period while its children remain is reaped through the
// done channel, the remaining group is polled until it empties, and no
// forced kill is issued.
func TestTerminateTree_LeaderExitsFirst(t *testing.T) {
	t.Parallel()

	entry := trackedProcess{PID: 4243, StartTime: 78}
	tree := newFakeTree(entry)
	// The leader exits on SIGTERM; the children linger for two liveness
	// polls and then leave the group on their own.
	tree.onTerm = func(tree *fakeTree) {
		tree.mu.Lock()
		tree.leaderRunning = false
		tree.aliveAfter = 2
		tree.mu.Unlock()
		tree.done <- errFakeSignalTerm
	}

	log, buf := newDebugCapturedLogger()
	req := tree.request(500*time.Millisecond, callerHealthCheck, true, true)
	req.log = log

	outcome := terminateTree(t.Context(), req)

	if outcome.state != terminationCompleted {
		t.Errorf("expected outcome %v, got %v (%v)", terminationCompleted, outcome.state, outcome.err)
	}
	termCount, killCount := tree.counts()
	if termCount != 1 {
		t.Errorf("expected exactly one SIGTERM, got %d", termCount)
	}
	if killCount != 0 {
		t.Errorf("expected no group SIGKILL after a graceful leader exit, got %d", killCount)
	}
	if !strings.Contains(buf.String(), "health check terminated") {
		t.Errorf("expected the termination log to contain %q, got %q", "health check terminated", buf.String())
	}
}

// TestTerminateTree_IdentityMismatch verifies that a PID whose start time
// no longer matches the tracked identity is never signaled, on both the
// leader path and the polling path: the group signal is withheld and no
// forced kill follows.
func TestTerminateTree_IdentityMismatch(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		leader bool
	}{
		{name: "leader path", leader: true},
		{name: "polling path", leader: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			entry := trackedProcess{PID: 4244, StartTime: 79}
			tree := newFakeTree(entry)
			// The PID was reused by another process: the recheck reports
			// a different start time than the tracked entry.
			tree.mu.Lock()
			tree.startTime = 9999
			tree.mu.Unlock()
			// A leader that already exited is reaped without a wait.
			tree.done <- errFakeExit1

			log, _ := newCapturedLogger()
			req := tree.request(50*time.Millisecond, callerLaunch, testCase.leader, true)
			req.log = log

			outcome := terminateTree(t.Context(), req)

			if outcome.state != terminationIdentityWithheld {
				t.Errorf("expected outcome %v, got %v (%v)", terminationIdentityWithheld, outcome.state, outcome.err)
			}
			if !errors.Is(outcome.err, errGroupIdentityReused) && outcome.err != nil {
				t.Errorf("unexpected outcome error: %v", outcome.err)
			}
			termCount, killCount := tree.counts()
			if termCount != 0 {
				t.Errorf("expected no group signal for a reused PID, got %d SIGTERMs", termCount)
			}
			if killCount != 0 {
				t.Errorf("expected no forced kill for a reused PID, got %d", killCount)
			}
		})
	}
}

// TestTerminateTree_GraceZero verifies that a zero grace period escalates
// to a verified group SIGKILL immediately after the SIGTERM, in both
// leader mode and polling mode.
func TestTerminateTree_GraceZero(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		leader bool
	}{
		{name: "leader path", leader: true},
		{name: "polling path", leader: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			entry := trackedProcess{PID: 4245, StartTime: 80}
			tree := newFakeTree(entry)
			tree.onKill = func(tree *fakeTree) {
				tree.mu.Lock()
				tree.alive = false
				tree.mu.Unlock()
				tree.done <- errFakeExit137
			}

			req := tree.request(0, callerLaunch, testCase.leader, true)
			req.log, _ = newCapturedLogger()

			start := time.Now()
			outcome := terminateTree(t.Context(), req)
			elapsed := time.Since(start)

			if outcome.state != terminationCompleted {
				t.Errorf("expected outcome %v, got %v (%v)", terminationCompleted, outcome.state, outcome.err)
			}
			if elapsed > time.Second {
				t.Errorf("a zero grace must escalate immediately, but the call took %v", elapsed)
			}
			termCount, killCount := tree.counts()
			if termCount != 1 {
				t.Errorf("expected exactly one SIGTERM, got %d", termCount)
			}
			if killCount != 1 {
				t.Errorf("expected exactly one group SIGKILL, got %d", killCount)
			}
		})
	}
}

// TestTerminateTree_GroupAlreadyGoneAtEscalation verifies that a group
// that vanished on its own before the verified SIGKILL is a silent no-op:
// exactly one kill attempt is recorded, no error is surfaced, and the
// pending leader exit is still reaped.
func TestTerminateTree_GroupAlreadyGoneAtEscalation(t *testing.T) {
	t.Parallel()

	entry := trackedProcess{PID: 4246, StartTime: 81}
	tree := newFakeTree(entry)
	tree.mu.Lock()
	// The group disappears between the grace expiry and the kill.
	tree.killErr = os.ErrProcessDone
	tree.mu.Unlock()
	tree.onKill = func(tree *fakeTree) {
		tree.mu.Lock()
		tree.alive = false
		tree.mu.Unlock()
		tree.done <- errFakeExit9
	}

	req := tree.request(50*time.Millisecond, callerLaunch, true, true)
	req.log, _ = newCapturedLogger()

	outcome := terminateTree(t.Context(), req)

	if outcome.state != terminationGroupAlreadyGone {
		t.Errorf("expected outcome %v, got %v (%v)", terminationGroupAlreadyGone, outcome.state, outcome.err)
	}
	if outcome.err != nil {
		t.Errorf("a group that is already gone must surface no error, got %v", outcome.err)
	}
	termCount, killCount := tree.counts()
	if termCount != 1 {
		t.Errorf("expected exactly one SIGTERM, got %d", termCount)
	}
	if killCount != 1 {
		t.Errorf("expected exactly one kill attempt, got %d", killCount)
	}
}

// TestTerminateTree_UnverifiedPlatformFallback verifies the behavior on
// platforms without identity verification: the one-time warning is
// emitted, the group signal is sent only when the caller allows
// unverified processes, and the warning is not repeated.
func TestTerminateTree_UnverifiedPlatformFallback(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name        string
		entry       trackedProcess
		recheckOK   bool
		allowUnverf bool
		wantState   terminationState
	}{
		{
			name:        "no start time recorded, allowed",
			entry:       trackedProcess{PID: 4247, StartTime: 0},
			recheckOK:   true,
			allowUnverf: true,
			wantState:   terminationCompleted,
		},
		{
			name:        "start time unreadable, allowed",
			entry:       trackedProcess{PID: 4248, StartTime: 82},
			recheckOK:   false,
			allowUnverf: true,
			wantState:   terminationCompleted,
		},
		{
			name:        "no start time recorded, withheld",
			entry:       trackedProcess{PID: 4249, StartTime: 0},
			recheckOK:   true,
			allowUnverf: false,
			wantState:   terminationIdentityWithheld,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			newTree := func() *fakeTree {
				tree := newFakeTree(testCase.entry)
				tree.mu.Lock()
				tree.recheckOK = testCase.recheckOK
				tree.mu.Unlock()
				// The leader exits on the graceful signal and the children
				// leave the group right after it, so the protocol
				// completes without an escalation.
				tree.onTerm = func(tree *fakeTree) {
					tree.mu.Lock()
					tree.leaderRunning = false
					tree.aliveAfter = 1
					tree.mu.Unlock()
					tree.done <- nil
				}
				tree.onKill = func(tree *fakeTree) {
					tree.mu.Lock()
					tree.alive = false
					tree.mu.Unlock()
					tree.done <- errFakeExit137
				}

				return tree
			}

			// The one-time warning state is owned by the call site: the
			// closure warns at most once across both invocations (BUG-10),
			// mirroring how the Launcher wires warnUnverifiedIdentity.
			var warn struct {
				mu      sync.Mutex
				warned  bool
				emitted int
			}
			warnOnce := func() {
				warn.mu.Lock()
				defer warn.mu.Unlock()

				if !warn.warned {
					warn.warned = true
					warn.emitted++
				}
			}

			// Each invocation terminates a fresh group: a group that is
			// already gone before the signal, like the group of the first
			// invocation, is a different scenario.
			req1 := newTree().request(50*time.Millisecond, callerLaunch, true, testCase.allowUnverf)
			req1.log, _ = newCapturedLogger()
			req1.warnUnverified = warnOnce
			outcome1 := terminateTree(t.Context(), req1)

			req2 := newTree().request(50*time.Millisecond, callerLaunch, true, testCase.allowUnverf)
			req2.log, _ = newCapturedLogger()
			req2.warnUnverified = warnOnce
			outcome2 := terminateTree(t.Context(), req2)

			if outcome1.state != testCase.wantState {
				t.Errorf("first invocation: expected outcome %v, got %v (%v)", testCase.wantState, outcome1.state, outcome1.err)
			}
			if outcome2.state != testCase.wantState {
				t.Errorf("second invocation: expected outcome %v, got %v (%v)", testCase.wantState, outcome2.state, outcome2.err)
			}

			warn.mu.Lock()
			emitted := warn.emitted
			warn.mu.Unlock()
			if emitted != 1 {
				t.Errorf("expected the one-time warning to be emitted exactly once, got %d", emitted)
			}
		})
	}
}

// TestTerminateTree_ContextCanceledDuringGraceWait verifies that a wait
// in progress in polling mode honors the context: the canceled wait ends
// with the context error and no forced kill is issued.
func TestTerminateTree_ContextCanceledDuringGraceWait(t *testing.T) {
	t.Parallel()

	entry := trackedProcess{PID: 4250, StartTime: 83}
	tree := newFakeTree(entry)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	req := tree.request(10*time.Second, callerStop, false, true)
	req.log, _ = newCapturedLogger()

	start := time.Now()
	outcome := terminateTree(ctx, req)
	elapsed := time.Since(start)

	if outcome.state != terminationContextCanceled {
		t.Errorf("expected outcome %v, got %v (%v)", terminationContextCanceled, outcome.state, outcome.err)
	}
	if !errors.Is(outcome.err, context.DeadlineExceeded) {
		t.Errorf("expected the context error, got %v", outcome.err)
	}
	if elapsed > time.Second {
		t.Errorf("a canceled wait must end promptly, but the call took %v", elapsed)
	}
	termCount, killCount := tree.counts()
	if termCount != 1 {
		t.Errorf("expected exactly one SIGTERM before the wait, got %d", termCount)
	}
	if killCount != 0 {
		t.Errorf("expected no forced kill after a canceled wait, got %d", killCount)
	}
}

// TestTerminateTree_LingeringGroupEscalates verifies the escalation
// branch of the lingering-group wait: the leader exits within the grace
// period, the remaining group members never leave, and the grace timer
// expiry escalates to exactly one verified group SIGKILL, simulated
// through the injected group-liveness seam (terminate.go
// awaitRemainingGroup; FR-005a).
func TestTerminateTree_LingeringGroupEscalates(t *testing.T) {
	t.Parallel()

	entry := trackedProcess{PID: 4244, StartTime: 79}
	tree := newFakeTree(entry)
	// The leader exits on SIGTERM, but the children survive the whole
	// grace period: only the forced kill, simulated by onKill, empties
	// the group.
	tree.onTerm = func(tree *fakeTree) {
		tree.mu.Lock()
		tree.leaderRunning = false
		tree.mu.Unlock()
		tree.done <- errFakeSignalTerm
	}
	tree.onKill = func(tree *fakeTree) {
		tree.mu.Lock()
		tree.alive = false
		tree.mu.Unlock()
	}

	log, buf := newDebugCapturedLogger()
	req := tree.request(50*time.Millisecond, callerLaunch, true, true)
	req.log = log

	outcome := terminateTree(t.Context(), req)

	if outcome.state != terminationCompleted {
		t.Errorf("expected outcome %v, got %v (%v)", terminationCompleted, outcome.state, outcome.err)
	}
	termCount, killCount := tree.counts()
	if termCount != 1 {
		t.Errorf("expected exactly one SIGTERM, got %d", termCount)
	}
	if killCount != 1 {
		t.Errorf("expected exactly one lingering-group SIGKILL, got %d", killCount)
	}
	if !strings.Contains(buf.String(), "command terminated") {
		t.Errorf("expected the termination log to contain %q, got %q", "command terminated", buf.String())
	}
}
