package launcher

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"syscall"
	"time"
)

// Timing constants of the unified termination protocol. They preserve the
// observable timing of the pre-refactor implementations (research.md §4):
// the group-liveness poll interval used while waiting for a group to
// empty, and the deadline of the bounded teardown wait that follows a
// verified group SIGKILL. The grace period is caller-supplied through
// terminationRequest.Grace.
const (
	// groupLivenessPollInterval is how often the group liveness is polled
	// while waiting for a process group to empty.
	groupLivenessPollInterval = 10 * time.Millisecond
	// teardownWaitDeadline bounds how long the protocol waits for the
	// kernel to finish tearing down a process group after a SIGKILL.
	teardownWaitDeadline = 2 * time.Second
)

// terminationCaller identifies the call site of a termination request. It
// selects the termination log message; it does not alter the protocol.
type terminationCaller int

const (
	// callerLaunch is the launch path: a command that hit its timeout or
	// whose run was interrupted is terminated.
	callerLaunch terminationCaller = iota
	// callerHealthCheck is the health-check path: a probe that hit its
	// timeout is terminated.
	callerHealthCheck
	// callerStop is the explicit stop path: an operator asked for the
	// tracked process to be stopped.
	callerStop
)

// logMessage returns the termination log message of the call site. The
// message is empty when the call site never logs leader terminations: the
// stop path owns no leader exit channel, so it reports the outcome
// through its result instead, with its own stop-path messages.
func (c terminationCaller) logMessage() string {
	switch c {
	case callerLaunch:
		return "command terminated"
	case callerHealthCheck:
		return "health check terminated"
	case callerStop:
		return ""
	}

	return ""
}

// terminationRequest describes one invocation of the unified termination
// protocol. All fields are unexported; the request is built by the call
// sites (launch path, health check, stop path) that own the entry and its
// identity snapshot.
type terminationRequest struct {
	// Name is the name of the command being terminated. It is used in
	// log attributes only.
	Name string
	// Entry carries the PID and the identity (start time) snapshot of
	// the process that leads the group being terminated.
	Entry trackedProcess
	// Grace is how long the group may take to empty after the SIGTERM.
	// A zero grace escalates to a verified group SIGKILL immediately
	// after the SIGTERM (documented behavior).
	Grace time.Duration
	// Caller identifies the call site and selects the termination log
	// message. It does not alter the protocol.
	Caller terminationCaller
	// Done reports the exit of the leader process. It is present only
	// on the launch path, which owns the exec.Cmd wait goroutine: when
	// present, the leader exit is observed on the channel; when absent,
	// the protocol works in polling mode only (the stop path has no
	// exec.Cmd handle).
	Done <-chan error
	// AllowUnverified lets the protocol signal a group whose identity
	// cannot be re-confirmed. The launch path always allows it (the
	// launcher just started the process); the stop path forwards the
	// operator's explicit choice.
	AllowUnverified bool
	// identityReused reports whether the tracked identity was reused by
	// an unrelated process. It is optional: the stop path wires it, so
	// its wait completes as soon as the PID is taken over. The launch
	// path has no equivalent, because it observes the leader through
	// the done channel.
	identityReused func(entry trackedProcess) bool
	// pollInterval is how often the group liveness is polled while
	// waiting for a group to empty. Zero means groupLivenessPollInterval.
	// Call sites with a wider documented poll interval (the stop path
	// polls every 100 ms) keep their observable timing by setting it.
	pollInterval time.Duration
	// teardownWait bounds the teardown wait that follows the verified
	// group SIGKILL. Zero means teardownWaitDeadline. The stop path
	// widens it to its own grace period, preserving the documented
	// forced window of the stop.
	teardownWait time.Duration

	// recheckStartTime re-reads the start time of the process before a
	// raw process-group signal, so a reused PID is never signaled.
	recheckStartTime func(pid int) (uint64, bool)
	// groupAlive reports whether the process group led by the entry PID
	// still has live members.
	groupAlive func(pid int) bool
	// signalGroup sends a signal to the whole process group led by the
	// entry PID. It returns os.ErrProcessDone when the group is gone and
	// never falls back to signaling the single PID.
	signalGroup func(pid int, sig syscall.Signal) error
	// forceKillGroup issues the unconditional group kill (SIGKILL on
	// Unix, forced tree kill on Windows). It is fire-and-forget: the
	// protocol owns the wait.
	forceKillGroup func(pid int) error
	// processGone reports whether the specific leader PID is no longer
	// running.
	processGone func(pid int) bool
	// log receives the structured log records of the protocol. The
	// messages match the pre-refactor implementations byte-for-byte.
	log *slog.Logger
	// warnUnverified emits the one-time warning for the unverified
	// identity fallback. The one-time state is owned by the call site
	// that wired the function, mirroring the pre-refactor
	// Launcher.warnUnverifiedIdentity behavior (BUG-10). It may be nil,
	// in which case no warning is emitted.
	warnUnverified func()
}

// newTerminationRequest builds a termination request with the default
// platform primitives. Call sites override the injected fields they need
// (the PID store keeps its WithStartTimeRecheck / WithGroupAlive
// injection points).
func newTerminationRequest(name string, entry trackedProcess, grace time.Duration, caller terminationCaller) terminationRequest {
	return terminationRequest{
		Name:             name,
		Entry:            entry,
		Grace:            grace,
		Caller:           caller,
		recheckStartTime: processStartTime,
		groupAlive:       processGroupAlive,
		signalGroup:      signalGroup,
		forceKillGroup:   forceKillGroup,
		processGone:      processGone,
	}
}

// poll returns the group-liveness poll interval of the request.
func (req terminationRequest) poll() time.Duration {
	if req.pollInterval > 0 {
		return req.pollInterval
	}

	return groupLivenessPollInterval
}

// teardownDeadline returns the deadline of the teardown wait.
func (req terminationRequest) teardownDeadline() time.Duration {
	if req.teardownWait > 0 {
		return req.teardownWait
	}

	return teardownWaitDeadline
}

// trackedIdentityReused reports whether the tracked identity was reused
// by an unrelated process, when the request carries the reuse check.
func (req terminationRequest) trackedIdentityReused() bool {
	return req.identityReused != nil && req.identityReused(req.Entry)
}

// pollComplete reports whether the polling wait is complete: the tracked
// identity was reused, or the whole process group is gone.
func (req terminationRequest) pollComplete() bool {
	if req.trackedIdentityReused() {
		return true
	}

	return !req.groupAlive(req.Entry.PID)
}

// terminationState identifies the step at which a termination ended.
type terminationState int

const (
	// terminationIdentityWithheld: the identity of the entry could not be
	// re-confirmed (unverifiable or reused), so no group signal was
	// sent.
	terminationIdentityWithheld terminationState = iota
	// terminationSignalFailed: a group signal failed for another reason
	// than a withheld identity or a group that is already gone.
	terminationSignalFailed
	// terminationGroupAlreadyGone: the process group was already gone
	// when the verified group SIGKILL was about to be sent, so it was a
	// silent no-op.
	terminationGroupAlreadyGone
	// terminationTeardownDeadlineExpired: the process group was signaled
	// but still had live members when the teardown deadline expired.
	terminationTeardownDeadlineExpired
	// terminationCompleted: the process group is confirmed torn down
	// (it emptied within the grace period or within the teardown wait).
	terminationCompleted
	// terminationContextCanceled: a wait was in progress when the
	// context was canceled; a signal that was already delivered is
	// never unsent.
	terminationContextCanceled
)

// String returns the name of the termination state.
func (s terminationState) String() string {
	switch s {
	case terminationIdentityWithheld:
		return "identity-withheld"
	case terminationSignalFailed:
		return "signal-failed"
	case terminationGroupAlreadyGone:
		return "group-already-gone"
	case terminationTeardownDeadlineExpired:
		return "teardown-deadline-expired"
	case terminationCompleted:
		return "completed"
	case terminationContextCanceled:
		return "context-canceled"
	}

	return "unknown"
}

// terminationStep identifies the protocol step at which a termination
// ended, so a caller can map the outcome to its own report.
type terminationStep int

const (
	// terminationStepSigterm: the protocol ended at the graceful group
	// signal step.
	terminationStepSigterm terminationStep = iota
	// terminationStepGrace: the protocol ended during the grace wait.
	terminationStepGrace
	// terminationStepSigkill: the protocol ended at the verified forced
	// group signal step.
	terminationStepSigkill
	// terminationStepTeardown: the protocol ended during the teardown
	// wait.
	terminationStepTeardown
)

// terminationOutcome is the result of one invocation of the unified
// termination protocol: the step at which it ended, together with the
// error of that step when there is one.
type terminationOutcome struct {
	// state is the terminal step of the protocol.
	state terminationState
	// step is the protocol step at which the termination ended.
	step terminationStep
	// err is the error of the terminal step, or nil when the protocol
	// completed cleanly or was withheld by design.
	err error
}

// terminateTree tears down the process tree rooted at req.Entry using the
// single termination protocol, so every call site (launch path, health
// check, stop path) runs the same ordered procedure:
//
//  1. VERIFY: re-check the identity of the entry. On mismatch or a reused
//     PID, no signal is sent: the outcome is terminationIdentityWithheld
//     (the launch path still reaps a leader that already exited). On
//     platforms without identity verification, the protocol proceeds
//     after a one-time structured warning (BUG-10).
//  2. SIGTERM: signal the whole process group, once, after verification.
//  3. GRACE: wait up to req.Grace for the leader to exit (observed on
//     req.Done when present, by polling otherwise) and for the group to
//     empty. A zero grace escalates immediately after the SIGTERM.
//  4. VERIFIED_SIGKILL: re-verify the identity, then issue exactly one
//     unconditional group kill. A group that is already gone is a silent
//     no-op.
//  5. AWAIT_TEARDOWN: poll the group liveness until the group is gone or
//     the teardown deadline expires.
//
// All timing and escalation policy lives here; the platform backends only
// signal and answer liveness queries. At most one SIGTERM and one verified
// SIGKILL are sent per invocation. The call returns only after the group
// is gone, the teardown deadline expired, or the identity was withheld:
// no background goroutine outlives it. Context cancellation is honored
// where a wait is in progress (polling mode); a signal already delivered
// is never unsent, and the launch path completes its teardown regardless
// of the canceled context, so no child outlives the caller (BUG-03).
//
// This doc comment is the single documentation site of the protocol
// (FR-007).
func terminateTree(ctx context.Context, req terminationRequest) terminationOutcome {
	if req.Done != nil {
		return terminateTreeLeader(req)
	}

	return terminateTreePolling(ctx, req)
}

// terminateTreeLeader runs the protocol in leader mode: the launch path
// owns the leader exit channel, so the leader exit is reaped through it.
// The teardown waits are not interrupted by the context, because the
// launch path calls this after its context is done and must still leave
// no child running (BUG-03, T079).
func terminateTreeLeader(req terminationRequest) terminationOutcome {
	entry := req.Entry
	msg := req.Caller.logMessage()

	// VERIFY → SIGTERM.
	sigErr := req.verifyAndSignalGroup(syscall.SIGTERM, false)
	if sigErr != nil {
		logGroupSignalOutcome(req.log, entry, sigErr)
	}
	if signalWithheld(sigErr) {
		// The identity could not be re-confirmed, so no group signal
		// was sent. Reap a leader that already exited without waiting
		// for one that was intentionally left running.
		reapTreeLeader(req, msg)

		return terminationOutcome{state: terminationIdentityWithheld, step: terminationStepSigterm}
	}

	// GRACE: wait for the leader to exit or the grace period to expire.
	timer := time.NewTimer(req.Grace)
	defer timer.Stop()

	leaderDone := false
	select {
	case err := <-req.Done:
		leaderDone = true
		logTreeTermination(req.log, msg, req.Name, entry.PID, err)
	case <-timer.C:
	}

	if !leaderDone {
		return req.escalateTree(msg, true)
	}

	// The leader exited within the grace period: wait for the remaining
	// group members to leave, escalating when the grace period expires.
	return req.awaitRemainingGroup(msg, timer)
}

// awaitRemainingGroup waits for the children of a leader that already
// exited within the grace period to leave the process group, escalating
// to a verified group SIGKILL when the grace period expires while they
// are still alive. The timer carries the remaining grace period.
func (req terminationRequest) awaitRemainingGroup(msg string, timer *time.Timer) terminationOutcome {
	if !req.groupAlive(req.Entry.PID) {
		return terminationOutcome{state: terminationCompleted, step: terminationStepGrace}
	}

	ticker := time.NewTicker(req.poll())
	defer ticker.Stop()

	for {
		select {
		case <-timer.C:
			return req.escalateTree(msg, false)
		case <-ticker.C:
			if !req.groupAlive(req.Entry.PID) {
				return terminationOutcome{state: terminationCompleted, step: terminationStepGrace}
			}
		}
	}
}

// terminateTreePolling runs the protocol in polling mode: the stop path
// owns no leader exit channel, so the grace period and the teardown wait
// observe the group through the liveness poll, and the waits honor the
// context. The stop-path messages are emitted here, selected by the
// caller.
func terminateTreePolling(ctx context.Context, req terminationRequest) terminationOutcome {
	entry := req.Entry

	// VERIFY → SIGTERM.
	sigErr := req.verifyAndSignalGroup(syscall.SIGTERM, false)
	if sigErr != nil {
		return terminationOutcome{state: signalFailureState(sigErr), step: terminationStepSigterm, err: sigErr}
	}
	if req.Caller == callerStop {
		req.log.Info("stop signal delivered", "name", req.Name, "pid", entry.PID)
	}

	// GRACE: poll until the group empties, the tracked identity is
	// reused, the grace period expires or the context is canceled.
	outcome, final := req.awaitGracePolling(ctx)
	if final {
		return outcome
	}

	// VERIFIED_SIGKILL.
	if req.Caller == callerStop {
		req.log.Info("stop grace period expired, escalating to a forced group signal", "name", req.Name, "pid", entry.PID)
	}
	killErr := req.verifyAndSignalGroup(syscall.SIGKILL, true)
	if killErr != nil {
		return terminationOutcome{state: signalFailureState(killErr), step: terminationStepSigkill, err: killErr}
	}

	// AWAIT_TEARDOWN: bounded by the teardown deadline.
	return req.awaitTeardownPolling(ctx)
}

// awaitGracePolling performs the GRACE step in polling mode. It returns
// the terminal outcome and true, or a zero outcome and false when the
// grace period expired and the protocol must escalate to a verified
// forced group signal.
func (req terminationRequest) awaitGracePolling(ctx context.Context) (terminationOutcome, bool) {
	tick := time.NewTicker(req.poll())
	defer tick.Stop()

	timer := time.NewTimer(req.Grace)
	defer timer.Stop()

	for !req.pollComplete() {
		select {
		case <-ctx.Done():
			return terminationOutcome{state: terminationContextCanceled, step: terminationStepGrace, err: ctx.Err()}, true
		case <-timer.C:
			// The grace period expired: re-verify the identity before
			// the forced signal, so a PID that was taken over in the
			// meantime is never killed.
			if req.trackedIdentityReused() {
				return terminationOutcome{state: terminationGroupAlreadyGone, step: terminationStepGrace}, true
			}

			return terminationOutcome{}, false
		case <-tick.C:
		}
	}

	// The wait completed within the grace period: the tracked identity
	// was reused, or the whole process group is gone.
	if req.trackedIdentityReused() {
		return terminationOutcome{state: terminationGroupAlreadyGone, step: terminationStepGrace}, true
	}

	return terminationOutcome{state: terminationCompleted, step: terminationStepGrace}, true
}

// escalateTree performs the VERIFIED_SIGKILL and AWAIT_TEARDOWN steps of
// the leader mode. When awaitDone is true, the leader exit that is still
// pending on the done channel is awaited and logged, because the caller
// cannot return before the leader is reaped.
func (req terminationRequest) escalateTree(msg string, awaitDone bool) terminationOutcome {
	// VERIFIED_SIGKILL.
	killErr := req.verifyAndSignalGroup(syscall.SIGKILL, true)
	if killErr != nil {
		logGroupSignalOutcome(req.log, req.Entry, killErr)
		if state, failed := signalFailureOutcome(killErr); failed {
			return terminationOutcome{state: state, step: terminationStepSigkill, err: killErr}
		}
	}

	if awaitDone {
		err := <-req.Done
		logTreeTermination(req.log, msg, req.Name, req.Entry.PID, err)
	}

	if killErr != nil {
		// The group was already gone at escalation: a silent no-op.
		return terminationOutcome{state: terminationGroupAlreadyGone, step: terminationStepSigkill}
	}

	// AWAIT_TEARDOWN: bounded by the teardown deadline.
	if req.awaitTeardown() {
		return terminationOutcome{state: terminationCompleted, step: terminationStepTeardown}
	}

	return terminationOutcome{state: terminationTeardownDeadlineExpired, step: terminationStepTeardown}
}

// verifyAndSignalGroup performs the VERIFY step and, only when the entry
// still owns its identifier, the group signal step: sig when force is
// false, the unconditional group kill when force is true.
func (req terminationRequest) verifyAndSignalGroup(sig syscall.Signal, force bool) error {
	req.warnUnverifiedIfFallbackUsed()

	return signalGroupAfterVerify(req.Entry, req.AllowUnverified, req.recheckStartTime, req.groupAlive, func(pid int) error {
		if force {
			return req.forceKillGroup(pid)
		}

		return req.signalGroup(pid, sig)
	})
}

// signalGroupAfterVerify re-checks the identity of entry and, only when the
// process still owns its identifier, signals the process group through sig.
//
// The pinned handle protects only the tracked instance itself, so a signal
// to the process group is sent by raw pid and must be preceded by a fresh
// identity check: a PID that was taken over by an unrelated process in the
// meantime must never receive the signal. An entry whose start time was
// never recorded cannot be re-checked, so the group signal is sent only
// when the operator explicitly allows unverified processes. When the leader
// is gone but its process group still contains children, the group signal is
// still delivered: the PID is not occupied by another process, so the group
// can be signaled without reaching an unrelated process. A process group
// that is already gone is reported as os.ErrProcessDone.
func signalGroupAfterVerify(
	entry trackedProcess,
	allowUnverified bool,
	recheckStartTime func(pid int) (uint64, bool),
	groupAlive func(pid int) bool,
	sig func(int) error,
) error {
	startTime, ok := recheckStartTime(entry.PID)
	if !ok {
		if IsProcessRunning(entry.PID) {
			if allowUnverified {
				return sig(entry.PID)
			}

			return errGroupIdentityUnverified
		}
		if groupAlive(entry.PID) {
			return sig(entry.PID)
		}

		return os.ErrProcessDone
	}
	if entry.StartTime == 0 {
		// The start time of the tracked entry was never recorded, so the
		// identity of the process that currently owns the PID cannot be
		// confirmed even though its start time is readable.
		if allowUnverified {
			return sig(entry.PID)
		}

		return errGroupIdentityUnverified
	}
	if startTime != entry.StartTime {
		return errGroupIdentityReused
	}

	return sig(entry.PID)
}

// warnUnverifiedIfFallbackUsed emits the one-time warning when the
// termination will use the unverified fallback: the identity cannot be
// verified and the process (or its process group) is still alive.
func (req terminationRequest) warnUnverifiedIfFallbackUsed() {
	if req.warnUnverified == nil {
		return
	}
	if !req.identityVerificationUnavailable() {
		return
	}
	if !req.processGone(req.Entry.PID) {
		req.warnUnverified()

		return
	}
	if req.groupAlive(req.Entry.PID) {
		req.warnUnverified()
	}
}

// identityVerificationUnavailable reports whether the identity of the
// entry cannot be verified on this platform: either the entry has no
// start time or the platform cannot read the start time of the process
// with the entry PID.
func (req terminationRequest) identityVerificationUnavailable() bool {
	if req.Entry.StartTime == 0 {
		return true
	}
	_, ok := req.recheckStartTime(req.Entry.PID)

	return !ok
}

// awaitTeardown waits for the kernel to finish tearing down the process
// group after a verified SIGKILL, bounded by the teardown deadline. It
// reports whether the group is gone.
func (req terminationRequest) awaitTeardown() bool {
	deadline := time.Now().Add(req.teardownDeadline())
	for req.groupAlive(req.Entry.PID) && time.Now().Before(deadline) {
		time.Sleep(req.poll())
	}

	return !req.groupAlive(req.Entry.PID)
}

// awaitTeardownPolling waits for the teardown like awaitTeardown, but
// honors the context: a canceled context ends the wait with the context
// error while the kill was already delivered. A tracked identity that was
// reused during the wait ends it as well: the tracked instance is gone
// and the original process group cannot exist.
func (req terminationRequest) awaitTeardownPolling(ctx context.Context) terminationOutcome {
	deadline := time.Now().Add(req.teardownDeadline())
	for {
		if req.trackedIdentityReused() {
			return terminationOutcome{state: terminationGroupAlreadyGone, step: terminationStepTeardown}
		}
		if !req.groupAlive(req.Entry.PID) {
			return terminationOutcome{state: terminationCompleted, step: terminationStepTeardown}
		}
		if err := ctx.Err(); err != nil {
			return terminationOutcome{state: terminationContextCanceled, step: terminationStepTeardown, err: err}
		}
		if !time.Now().Before(deadline) {
			return terminationOutcome{state: terminationTeardownDeadlineExpired, step: terminationStepTeardown}
		}

		time.Sleep(req.poll())
	}
}

// signalFailureState maps a failed group signal to its terminal state.
func signalFailureState(err error) terminationState {
	if errors.Is(err, os.ErrProcessDone) {
		return terminationGroupAlreadyGone
	}
	if signalWithheld(err) {
		return terminationIdentityWithheld
	}

	return terminationSignalFailed
}

// signalFailureOutcome reports the terminal state of a failed escalation
// signal together with whether the escalation must stop: a withheld
// identity or a failed signal stops it, while a group that is already gone
// lets the caller finish its remaining steps.
func signalFailureOutcome(err error) (terminationState, bool) {
	if signalWithheld(err) {
		return terminationIdentityWithheld, true
	}
	if !errors.Is(err, os.ErrProcessDone) {
		return terminationSignalFailed, true
	}

	return terminationGroupAlreadyGone, false
}

// reapTreeLeader reaps a leader that already exited when the group signal
// was withheld, without waiting for one that was intentionally left
// running.
func reapTreeLeader(req terminationRequest, msg string) {
	select {
	case err := <-req.Done:
		logTreeTermination(req.log, msg, req.Name, req.Entry.PID, err)
	default:
	}
}

// logTreeTermination logs why a terminated leader exited. The message is
// selected by the call site and matches the pre-refactor implementations
// byte-for-byte.
func logTreeTermination(log *slog.Logger, msg, name string, pid int, err error) {
	if err != nil {
		log.Debug(msg, "name", name, "pid", pid, "error", err)
	}
}

// signalWithheld reports whether the group signal was withheld because
// the identity of the tracked process could not be re-confirmed.
func signalWithheld(err error) bool {
	return errors.Is(err, errGroupIdentityUnverified) || errors.Is(err, errGroupIdentityReused)
}

// logGroupSignalOutcome reports why a group signal was not delivered. A
// missing process group is not worth a warning: the tracked process is the
// one that matters and it was signaled through its handle or is gone.
func logGroupSignalOutcome(log *slog.Logger, entry trackedProcess, err error) {
	switch {
	case err == nil, errors.Is(err, os.ErrProcessDone):
	case signalWithheld(err):
		log.Warn("skipped the process group signal, the identity of the tracked process could not be re-confirmed",
			"pid", entry.PID)
	default:
		log.Warn("could not signal the process group", "pid", entry.PID, "error", err)
	}
}
