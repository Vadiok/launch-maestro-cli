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
	onTerm func(ft *fakeTree)
	// onKill runs after the forced group kill is recorded.
	onKill func(ft *fakeTree)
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
func (ft *fakeTree) recheck(pid int) (uint64, bool) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	if pid != ft.entry.PID || !ft.recheckOK {
		return 0, false
	}

	return ft.startTime, true
}

// groupAlive implements the group-liveness primitive, honoring the
// aliveAfter die-out schedule.
func (ft *fakeTree) groupAlive(pid int) bool {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	if pid != ft.entry.PID {
		return false
	}

	ft.aliveChecks++
	if ft.aliveAfter > 0 && ft.aliveChecks >= ft.aliveAfter {
		ft.alive = false
	}

	return ft.alive
}

// signalGroup implements the graceful group-signal primitive.
func (ft *fakeTree) signalGroup(pid int, _ syscall.Signal) error {
	ft.mu.Lock()
	if pid != ft.entry.PID {
		ft.mu.Unlock()

		return os.ErrProcessDone
	}
	ft.termCount++
	onTerm := ft.onTerm
	ft.mu.Unlock()

	if onTerm != nil {
		onTerm(ft)
	}

	ft.mu.Lock()
	defer ft.mu.Unlock()

	return ft.termErr
}

// forceKillGroup implements the forced group-kill primitive.
func (ft *fakeTree) forceKillGroup(pid int) error {
	ft.mu.Lock()
	if pid != ft.entry.PID {
		ft.mu.Unlock()

		return os.ErrProcessDone
	}
	ft.killCount++
	onKill := ft.onKill
	ft.mu.Unlock()

	if onKill != nil {
		onKill(ft)
	}

	ft.mu.Lock()
	defer ft.mu.Unlock()

	return ft.killErr
}

// processGone implements the leader-liveness primitive.
func (ft *fakeTree) processGone(pid int) bool {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	return pid != ft.entry.PID || !ft.leaderRunning
}

// counts returns the delivered graceful signals and forced kills.
func (ft *fakeTree) counts() (int, int) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	return ft.termCount, ft.killCount
}

// request builds the termination request that runs the protocol against
// the fake. When leader is true, the fake's done channel is handed to the
// protocol as the leader exit channel.
func (ft *fakeTree) request(grace time.Duration, caller terminationCaller, leader, allowUnverified bool) terminationRequest {
	req := terminationRequest{
		Name:             "test-cmd",
		Entry:            ft.entry,
		Grace:            grace,
		Caller:           caller,
		AllowUnverified:  allowUnverified,
		recheckStartTime: ft.recheck,
		groupAlive:       ft.groupAlive,
		signalGroup:      ft.signalGroup,
		forceKillGroup:   ft.forceKillGroup,
		processGone:      ft.processGone,
	}
	if leader {
		req.Done = ft.done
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

	for _, tc := range []struct {
		name  string
		grace time.Duration
	}{
		{name: "short grace", grace: 50 * time.Millisecond},
		{name: "zero grace", grace: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			entry := trackedProcess{PID: 4242, StartTime: 77}
			ft := newFakeTree(entry)
			// The group ignores SIGTERM: only the forced kill, simulated
			// by onKill, makes it die and reaps the leader.
			ft.onKill = func(ft *fakeTree) {
				ft.mu.Lock()
				ft.alive = false
				ft.mu.Unlock()
				ft.done <- errors.New("exit status 137")
			}

			log, buf := newDebugCapturedLogger()
			req := ft.request(tc.grace, callerLaunch, true, true)
			req.log = log

			start := time.Now()
			outcome := terminateTree(t.Context(), req)
			elapsed := time.Since(start)

			if outcome.state != terminationCompleted {
				t.Errorf("expected outcome %v, got %v (%v)", terminationCompleted, outcome.state, outcome.err)
			}
			termCount, killCount := ft.counts()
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
	ft := newFakeTree(entry)
	// The leader exits on SIGTERM; the children linger for two liveness
	// polls and then leave the group on their own.
	ft.onTerm = func(ft *fakeTree) {
		ft.mu.Lock()
		ft.leaderRunning = false
		ft.aliveAfter = 2
		ft.mu.Unlock()
		ft.done <- errors.New("signal: terminated")
	}

	log, buf := newDebugCapturedLogger()
	req := ft.request(500*time.Millisecond, callerHealthCheck, true, true)
	req.log = log

	outcome := terminateTree(t.Context(), req)

	if outcome.state != terminationCompleted {
		t.Errorf("expected outcome %v, got %v (%v)", terminationCompleted, outcome.state, outcome.err)
	}
	termCount, killCount := ft.counts()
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

	for _, tc := range []struct {
		name   string
		leader bool
	}{
		{name: "leader path", leader: true},
		{name: "polling path", leader: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			entry := trackedProcess{PID: 4244, StartTime: 79}
			ft := newFakeTree(entry)
			// The PID was reused by another process: the recheck reports
			// a different start time than the tracked entry.
			ft.mu.Lock()
			ft.startTime = 9999
			ft.mu.Unlock()
			// A leader that already exited is reaped without a wait.
			ft.done <- errors.New("exit status 1")

			log, _ := newCapturedLogger()
			req := ft.request(50*time.Millisecond, callerLaunch, tc.leader, true)
			req.log = log

			outcome := terminateTree(t.Context(), req)

			if outcome.state != terminationIdentityWithheld {
				t.Errorf("expected outcome %v, got %v (%v)", terminationIdentityWithheld, outcome.state, outcome.err)
			}
			if !errors.Is(outcome.err, errGroupIdentityReused) && outcome.err != nil {
				t.Errorf("unexpected outcome error: %v", outcome.err)
			}
			termCount, killCount := ft.counts()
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

	for _, tc := range []struct {
		name   string
		leader bool
	}{
		{name: "leader path", leader: true},
		{name: "polling path", leader: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			entry := trackedProcess{PID: 4245, StartTime: 80}
			ft := newFakeTree(entry)
			ft.onKill = func(ft *fakeTree) {
				ft.mu.Lock()
				ft.alive = false
				ft.mu.Unlock()
				ft.done <- errors.New("exit status 137")
			}

			req := ft.request(0, callerLaunch, tc.leader, true)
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
			termCount, killCount := ft.counts()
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
	ft := newFakeTree(entry)
	ft.mu.Lock()
	// The group disappears between the grace expiry and the kill.
	ft.killErr = os.ErrProcessDone
	ft.mu.Unlock()
	ft.onKill = func(ft *fakeTree) {
		ft.mu.Lock()
		ft.alive = false
		ft.mu.Unlock()
		ft.done <- errors.New("exit status 9")
	}

	req := ft.request(50*time.Millisecond, callerLaunch, true, true)
	req.log, _ = newCapturedLogger()

	outcome := terminateTree(t.Context(), req)

	if outcome.state != terminationGroupAlreadyGone {
		t.Errorf("expected outcome %v, got %v (%v)", terminationGroupAlreadyGone, outcome.state, outcome.err)
	}
	if outcome.err != nil {
		t.Errorf("a group that is already gone must surface no error, got %v", outcome.err)
	}
	termCount, killCount := ft.counts()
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

	for _, tc := range []struct {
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
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			newTree := func() *fakeTree {
				ft := newFakeTree(tc.entry)
				ft.mu.Lock()
				ft.recheckOK = tc.recheckOK
				ft.mu.Unlock()
				// The leader exits on the graceful signal and the children
				// leave the group right after it, so the protocol
				// completes without an escalation.
				ft.onTerm = func(ft *fakeTree) {
					ft.mu.Lock()
					ft.leaderRunning = false
					ft.aliveAfter = 1
					ft.mu.Unlock()
					ft.done <- nil
				}
				ft.onKill = func(ft *fakeTree) {
					ft.mu.Lock()
					ft.alive = false
					ft.mu.Unlock()
					ft.done <- errors.New("exit status 137")
				}

				return ft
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
			req1 := newTree().request(50*time.Millisecond, callerLaunch, true, tc.allowUnverf)
			req1.log, _ = newCapturedLogger()
			req1.warnUnverified = warnOnce
			outcome1 := terminateTree(t.Context(), req1)

			req2 := newTree().request(50*time.Millisecond, callerLaunch, true, tc.allowUnverf)
			req2.log, _ = newCapturedLogger()
			req2.warnUnverified = warnOnce
			outcome2 := terminateTree(t.Context(), req2)

			if outcome1.state != tc.wantState {
				t.Errorf("first invocation: expected outcome %v, got %v (%v)", tc.wantState, outcome1.state, outcome1.err)
			}
			if outcome2.state != tc.wantState {
				t.Errorf("second invocation: expected outcome %v, got %v (%v)", tc.wantState, outcome2.state, outcome2.err)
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
	ft := newFakeTree(entry)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	req := ft.request(10*time.Second, callerStop, false, true)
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
	termCount, killCount := ft.counts()
	if termCount != 1 {
		t.Errorf("expected exactly one SIGTERM before the wait, got %d", termCount)
	}
	if killCount != 0 {
		t.Errorf("expected no forced kill after a canceled wait, got %d", killCount)
	}
}
