package launcher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

func TestPIDStore_Load_MissingFile(t *testing.T) {
	store := NewPIDStore(filepath.Join(t.TempDir(), "missing.json"), logger.New())

	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if len(store.All()) != 0 {
		t.Error("expected empty store for missing file")
	}
}

func TestPIDStore_Load_EmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if len(store.All()) != 0 {
		t.Error("expected empty store for empty file")
	}
}

func TestPIDStore_Load_NullFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("null"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if len(store.All()) != 0 {
		t.Errorf("expected an empty store for a null file, got %d entries", len(store.All()))
	}
	if !strings.Contains(logs.String(), path) {
		t.Errorf("expected the warning to name the file %q, got %q", path, logs.String())
	}

	// Reading the store must not repair the file: the repair happens when
	// the store is written.
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(content) != "null" {
		t.Errorf("expected the file to stay unchanged, got %q", content)
	}
}

func TestPIDStore_Put_NullFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("null"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	store.Put("sleeper", 4242)

	if pid, ok := store.Get("sleeper"); !ok || pid != 4242 {
		t.Errorf("Get sleeper: got %d, %v, want 4242, true", pid, ok)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	var entries map[string]trackedProcess
	if err := json.Unmarshal(content, &entries); err != nil {
		t.Fatalf("parse file %q: %v", content, err)
	}
	if entries["sleeper"].PID != 4242 {
		t.Errorf("expected the file to hold the recorded process, got %q", content)
	}
}

func TestPIDStore_Load_NullEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	content := `{"dropped":null,"kept":{"pid":123}}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if _, ok := store.Get("dropped"); ok {
		t.Error("expected the entry without a process identity to be dropped")
	}
	if pid, ok := store.Get("kept"); !ok || pid != 123 {
		t.Errorf("Get kept: got %d, %v, want 123, true", pid, ok)
	}
	if !strings.Contains(logs.String(), path) {
		t.Errorf("expected the warning to name the file %q, got %q", path, logs.String())
	}
	if !strings.Contains(logs.String(), "dropped") {
		t.Errorf("expected the warning to name the dropped entry, got %q", logs.String())
	}
}

// TestPIDStore_Load_NullFileKeepsKnownEntries verifies that the processes the
// store already knows are not lost when it loads a tracking file that cannot
// be used.
func TestPIDStore_Load_NullFileKeepsKnownEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("kept", 4242)
	if _, ok := store.Get("kept"); !ok {
		t.Fatal("expected the recorded process to be tracked before the unusable load")
	}

	if err := os.WriteFile(path, []byte("null"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := store.Load(); err != nil {
		t.Fatalf("Load of an unusable file: %v", err)
	}

	pid, ok := store.Get("kept")
	if !ok {
		t.Error("expected the already tracked process to be kept when the tracking file is unusable")
	} else if pid != 4242 {
		t.Errorf("expected the tracked pid 4242, got %d", pid)
	}
}

// TestPIDStore_Load_NullEntryKeepsKnownEntries verifies that a tracking file
// that holds an entry without a process identity does not cost the store the
// processes it already knows.
func TestPIDStore_Load_NullEntryKeepsKnownEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	content := `{"dropped":null}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("kept", 4242)

	if err := store.Load(); err != nil {
		t.Fatalf("Load of a not fully usable file: %v", err)
	}

	if _, ok := store.Get("dropped"); ok {
		t.Error("expected the entry without a process identity to be dropped")
	}
	pid, ok := store.Get("kept")
	if !ok {
		t.Error("expected the already tracked process to be kept when the tracking file is not fully usable")
	} else if pid != 4242 {
		t.Errorf("expected the tracked pid 4242, got %d", pid)
	}
}

func TestPIDStore_Put_Get_Delete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	store.Put("first", 1)
	store.Put("second", 2)

	if pid, ok := store.Get("first"); !ok || pid != 1 {
		t.Errorf("Get first: got %d, %v, want 1, true", pid, ok)
	}
	if pid, ok := store.Get("second"); !ok || pid != 2 {
		t.Errorf("Get second: got %d, %v, want 2, true", pid, ok)
	}
	if len(store.All()) != 2 {
		t.Errorf("expected 2 entries, got %d", len(store.All()))
	}

	store.Delete("first")
	if _, ok := store.Get("first"); ok {
		t.Error("expected first to be deleted")
	}
	if len(store.All()) != 1 {
		t.Errorf("expected 1 entry, got %d", len(store.All()))
	}

	// The store must be persisted to disk.
	assertPIDStorePersisted(t, path, map[string]int{"second": 2})
}

// assertPIDStorePersisted verifies that the store at path contains the
// expected entries after being reloaded from disk.
func assertPIDStorePersisted(t *testing.T, path string, expected map[string]int) {
	t.Helper()

	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	for name, pid := range expected {
		if got, ok := reloaded.Get(name); !ok || got != pid {
			t.Errorf("reloaded Get %q: got %d, %v, want %d, true", name, got, ok, pid)
		}
	}
}

func TestPIDStore_Load_CorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	err := store.Load()
	if err == nil {
		t.Error("expected error for corrupt pid store")
	}
}

func TestPIDStore_Load_LegacyFormat(t *testing.T) {
	// Older versions stored the PIDs without the start time of the process.
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte(`{"first":123,"second":456}`), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if pid, ok := store.Get("first"); !ok || pid != 123 {
		t.Errorf("Get first: got %d, %v, want 123, true", pid, ok)
	}
	if pid, ok := store.Get("second"); !ok || pid != 456 {
		t.Errorf("Get second: got %d, %v, want 456, true", pid, ok)
	}
}

func TestPIDStore_Load_LegacyAndNullEntries(t *testing.T) {
	// A file can mix the older format, the current format and an entry
	// without a process identity.
	path := filepath.Join(t.TempDir(), "pids.json")
	content := `{"legacy":123,"current":{"pid":456},"dropped":null}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if pid, ok := store.Get("legacy"); !ok || pid != 123 {
		t.Errorf("Get legacy: got %d, %v, want 123, true", pid, ok)
	}
	if pid, ok := store.Get("current"); !ok || pid != 456 {
		t.Errorf("Get current: got %d, %v, want 456, true", pid, ok)
	}
	if _, ok := store.Get("dropped"); ok {
		t.Error("expected the entry without a process identity to be dropped")
	}
	if !strings.Contains(logs.String(), "dropped") {
		t.Errorf("expected the warning to name the dropped entry, got %q", logs.String())
	}
}

func TestPIDStore_Stop_PIDReused(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	// A start time that does not match the process simulates a PID that was
	// reused by an unrelated process.
	path := filepath.Join(t.TempDir(), "pids.json")
	content := fmt.Sprintf(`{"reused":{"pid":%d,"startTime":1}}`, cmd.Process.Pid)
	if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
		t.Fatalf("write pid store: %v", writeErr)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	result, err := store.Stop(context.Background(), "reused", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}

	// The unrelated process must not be terminated.
	if err := syscall.Kill(cmd.Process.Pid, syscall.Signal(0)); err != nil {
		t.Errorf("the unrelated process was terminated: %v", err)
	}
	if _, ok := store.Get("reused"); ok {
		t.Error("expected the stale entry to be removed")
	}
}

func TestPIDStore_Running(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process liveness test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("alive", cmd.Process.Pid)
	store.Put("dead", 123456789)

	running := store.Running()
	if pid, ok := running["alive"]; !ok || pid != cmd.Process.Pid {
		t.Errorf("Running alive: got %d, %v, want %d, true", pid, ok, cmd.Process.Pid)
	}
	if _, ok := running["dead"]; ok {
		t.Error("a process that does not exist must not be reported as running")
	}
	if !store.IsRunning("alive") {
		t.Error("expected alive to be running")
	}
	if store.IsRunning("dead") {
		t.Error("expected dead not to be running")
	}
}

func TestPIDStore_Stop_Unknown(t *testing.T) {
	store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	_, err := store.Stop(context.Background(), "missing", StopOptions{})
	if err == nil {
		t.Error("expected error for unknown command")
	}
}

func TestPIDStore_Stop_AlreadyGone(t *testing.T) {
	// A pid that is very unlikely to exist on the test machine.
	store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("gone", 123456789)

	result, err := store.Stop(context.Background(), "gone", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultGone {
		t.Errorf("result: got %v, want StopResultGone", result)
	}
	if _, ok := store.Get("gone"); ok {
		t.Error("expected entry to be removed when process is already gone")
	}
}

func TestPIDStore_ConcurrentSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	const count = 20
	// The store is filled with entries, so that every save writes a file
	// big enough for the writes of the goroutines to overlap.
	for i := range 100 {
		store.Put(fmt.Sprintf("filler-%d", i), i+1)
	}

	var waitGroup sync.WaitGroup
	for i := range count {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			store.Put(fmt.Sprintf("cmd-%d", i), i+1)
		}()
	}
	waitGroup.Wait()

	// Every entry must be persisted: a save that commits stale data would
	// drop the entries of the other goroutines.
	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reloaded.All()) != count+100 {
		t.Errorf("expected %d entries, got %d", count+100, len(reloaded.All()))
	}
}

// TestPIDStore_ConcurrentStores verifies that ten concurrent store instances
// recording different commands into the same file lose no entry, across the
// 100 consecutive repetitions that SC-002 requires. A short run repeats the
// scenario fewer times.
func TestPIDStore_ConcurrentStores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")

	const stores = 10
	const entriesPerStore = 20
	const repeats = 100

	repetitionCount := repeats
	if testing.Short() {
		repetitionCount = 20
	}

	for rep := range repetitionCount {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatalf("clear store file: %v", err)
		}

		var waitGroup sync.WaitGroup
		for storeIndex := range stores {
			waitGroup.Add(1)
			go func(storeIdx int) {
				defer waitGroup.Done()
				store := NewPIDStore(path, logger.New())
				if err := store.Load(); err != nil {
					t.Errorf("store %d load: %v", storeIdx, err)

					return
				}
				for j := range entriesPerStore {
					name := fmt.Sprintf("rep-%d-store-%d-entry-%d", rep, storeIdx, j)
					store.Put(name, 1000+storeIdx*entriesPerStore+j)
				}
			}(storeIndex)
		}
		waitGroup.Wait()

		// Every entry must be persisted across all concurrent stores.
		expected := stores * entriesPerStore
		reloaded := NewPIDStore(path, logger.New())
		if err := reloaded.Load(); err != nil {
			t.Fatalf("rep %d reload: %v", rep, err)
		}
		if len(reloaded.All()) != expected {
			t.Errorf("rep %d: expected %d entries, got %d", rep, expected, len(reloaded.All()))

			return
		}
	}
}

// TestPIDStore_CannotLockWarnsAndWrites verifies that when the advisory
// lock on the tracking file cannot be acquired, the tool emits a warning,
// still writes the file, and the entries remain readable afterwards.
func TestPIDStore_CannotLockWarnsAndWrites(t *testing.T) {
	// Pre-create the lock file with read-only permissions so that
	// acquireFileLock cannot open it for reading and writing. This makes the
	// lock unavailable while leaving the directory writable, so the tracking
	// file itself can still be written.
	tmpDir := t.TempDir()
	lockPath := filepath.Join(tmpDir, "pids.json.lock")
	if err := os.WriteFile(lockPath, nil, 0o444); err != nil {
		t.Fatalf("create lock file: %v", err)
	}

	var buf bytes.Buffer
	log := logger.New(logger.WithWriter(&buf))
	path := filepath.Join(tmpDir, "pids.json")
	store := NewPIDStore(path, log)
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	store.Put("test-cmd", 42)

	// Reload and verify the entry is still there despite the lock failure.
	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	entries := reloaded.All()
	if _, ok := entries["test-cmd"]; !ok {
		t.Error("expected test-cmd entry to persist despite lock failure")
	}

	// Verify a warning about the lock was emitted.
	warnings := buf.String()
	if !strings.Contains(warnings, "cannot lock the pid store") {
		t.Errorf("expected warning about lock failure, got: %q", warnings)
	}
}

func TestPIDStore_StopAll_Empty(t *testing.T) {
	store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	if _, err := store.StopAll(context.Background(), StopOptions{}); err != nil {
		t.Fatalf("StopAll: %v", err)
	}
}

func TestPIDStore_Stop_RealProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process signaling test requires Linux")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	store.Put("sleeper", cmd.Process.Pid)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Reap the process while Stop waits for it to exit, so it does not
	// linger as a zombie child of the test binary.
	reap := make(chan error, 1)
	go func() { reap <- cmd.Wait() }()

	if _, err := store.Stop(ctx, "sleeper", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	// Wait was terminated by SIGTERM delivered by Stop; that is expected.
	<-reap

	if err := waitProcessGone(cmd.Process.Pid); err != nil {
		t.Fatalf("process did not stop: %v", err)
	}

	if _, ok := store.Get("sleeper"); ok {
		t.Error("expected entry to be removed after stop")
	}
}

// startSleepProcess starts a sleep process that outlives the test helper.
func startSleepProcess() (*exec.Cmd, error) {
	cmd := exec.CommandContext(context.Background(), "sleep", "10")
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	return cmd, nil
}

// errProcessStillRunning is returned when a process is still running after
// the wait deadline.
var errProcessStillRunning = errors.New("process still running")

// waitProcessGone waits until the process with pid no longer exists.
func waitProcessGone(pid int) error {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, syscall.Signal(0)); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				return nil
			}
		}
		time.Sleep(50 * time.Millisecond)
	}

	return errProcessStillRunning
}

// TestPIDStore_Stop_UnverifiableEntry verifies that an entry without a start
// time is not signaled, stays in the tracking file and is reported as not
// stopped, even though the process is alive.
func TestPIDStore_Stop_UnverifiableEntry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	// An entry written by an older version of the tool: it carries no start
	// time, so the identity of the process cannot be confirmed.
	content := fmt.Sprintf(`{"legacy":%d}`, cmd.Process.Pid)
	if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
		t.Fatalf("write pid store: %v", writeErr)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	result, err := store.Stop(context.Background(), "legacy", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}
	if !IsProcessRunning(cmd.Process.Pid) {
		t.Error("a process whose identity cannot be verified must not be signaled")
	}
	if _, ok := store.Get("legacy"); !ok {
		t.Error("expected the entry to stay in the tracking file")
	}
	if !strings.Contains(logs.String(), "cannot verify the process identity") {
		t.Errorf("expected a warning about the unverified identity, got %q", logs.String())
	}
}

// TestPIDStore_Stop_AllowUnverified verifies that the override signals a
// process whose identity cannot be verified and reports it as stopped.
func TestPIDStore_Stop_AllowUnverified(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	content := fmt.Sprintf(`{"legacy":%d}`, cmd.Process.Pid)
	if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
		t.Fatalf("write pid store: %v", writeErr)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	result, err := store.Stop(ctx, "legacy", StopOptions{AllowUnverified: true})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}
	if IsProcessRunning(cmd.Process.Pid) {
		t.Error("the process must be signaled when the override is used")
	}
	if _, ok := store.Get("legacy"); ok {
		t.Error("expected the entry to be removed after the process stopped")
	}
	if !strings.Contains(logs.String(), "cannot be verified, stopping it anyway") {
		t.Errorf("expected a loud warning before the signal, got %q", logs.String())
	}
}

// TestPIDStore_Put_WritesStartTime verifies that the entries written by Put
// carry the start time of the process, so that a later stop can confirm the
// identity of the process.
func TestPIDStore_Put_WritesStartTime(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	store.Put("tracked", cmd.Process.Pid)

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid store: %v", err)
	}

	var entries map[string]trackedProcess
	if err := json.Unmarshal(content, &entries); err != nil {
		t.Fatalf("decode pid store: %v", err)
	}
	entry, ok := entries["tracked"]
	if !ok {
		t.Fatalf("expected the entry to be persisted, got %s", content)
	}
	if entry.StartTime == 0 {
		t.Errorf("expected the entry to carry the start time, got %+v", entry)
	}
}

// TestPIDStore_LockAndUnlock verifies that Lock acquires the launch lock and
// Unlock releases it, so a subsequent Lock can acquire it again.
func TestPIDStore_LockAndUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if err := store.Lock(); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if err := store.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	// After unlock, lock again should succeed.
	if err := store.Lock(); err != nil {
		t.Fatalf("second Lock: %v", err)
	}
	if err := store.Unlock(); err != nil {
		t.Fatalf("second Unlock: %v", err)
	}
}

// TestPIDStore_Lock_Idempotent verifies that calling Lock twice on the same
// store is a no-op the second time and does not block.
func TestPIDStore_Lock_Idempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if err := store.Lock(); err != nil {
		t.Fatalf("first Lock: %v", err)
	}
	// Calling Lock again while already held must not block or error.
	if err := store.Lock(); err != nil {
		t.Fatalf("second Lock (already held): %v", err)
	}
	if err := store.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
}

// TestPIDStore_Lock_ExcludesConcurrentAcquirer verifies that holding the
// launch lock blocks another acquirer of the same lock file, simulating a
// concurrent process trying to launch the same configuration (BUG-05).
func TestPIDStore_Lock_ExcludesConcurrentAcquirer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if err := store.Lock(); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer store.Unlock()

	// Another acquirer of the same lock file should block.
	acquired := make(chan error, 1)
	go func() {
		_, err := acquireFileLock(store.lockPath)
		acquired <- err
	}()

	select {
	case err := <-acquired:
		t.Errorf("expected the concurrent acquirer to block, got: %v", err)
	case <-time.After(2 * time.Second):
		// The acquirer is correctly blocked while the lock is held.
	}
}

// TestLauncher_ConcurrentLaunchRefused verifies that a second launcher
// instance sharing the same PID store cannot acquire the launch lock while
// the first holds it, simulating a concurrent process (BUG-05, FR-2).
func TestLauncher_ConcurrentLaunchRefused(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	pidFile := filepath.Join(tmpDir, "pids.json")
	launch1 := New(logger.New(), cfg, WithPIDStore(pidFile))
	launch2 := New(logger.New(), cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// First launcher acquires the lock and launches.
	if err := launch1.PIDStore().Lock(); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer launch1.PIDStore().Unlock()

	if err := launch1.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	// A second launcher with the same store should block on the lock
	// (simulating a concurrent process). Use a timeout so the test does not
	// hang if the lock is not exclusive.
	lockResult := make(chan error, 1)
	go func() {
		lockResult <- launch2.PIDStore().Lock()
	}()
	select {
	case err := <-lockResult:
		if err == nil {
			launch2.PIDStore().Unlock()
			t.Error("expected the second launcher to be blocked by the launch lock")
		}
	case <-time.After(2 * time.Second):
		// Lock correctly blocked: the second process cannot launch while
		// the first holds the lock.
	}
}

// TestLauncher_PIDNotOverwrittenByConcurrentLaunch verifies that when the
// launch lock is held, a second launcher cannot overwrite the PID records
// of the first (BUG-05, FR-2).
func TestLauncher_PIDNotOverwrittenByConcurrentLaunch(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	pidFile := filepath.Join(tmpDir, "pids.json")
	launch1 := New(logger.New(), cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch1.PIDStore().Lock(); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer launch1.PIDStore().Unlock()

	if err := launch1.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids1 := launch1.GetPIDs()
	pid1, ok := pids1["sleeper"]
	if !ok {
		t.Fatal("missing PID for sleeper")
	}

	// A second launcher should block on the lock (not overwrite PIDs).
	launch2 := New(logger.New(), cfg, WithPIDStore(pidFile))
	assertLaunchLockBlocks(t, launch2)

	// The first launcher's PID must still be intact.
	pids1Again := launch1.GetPIDs()
	if pid, ok := pids1Again["sleeper"]; !ok || pid != pid1 {
		t.Errorf("PID was overwritten by concurrent launch: expected %d, got %v", pid1, pid)
	}

	// Clean up the launched process.
	if proc, err := os.FindProcess(pid1); err == nil {
		_ = proc.Kill()
	}
}

// assertLaunchLockBlocks verifies that a second launcher cannot acquire the
// launch lock while the first launcher holds it. The lock must block (not
// overwrite PIDs) for the duration of the grace window.
func assertLaunchLockBlocks(t *testing.T, launch2 *Launcher) {
	t.Helper()
	lockResult := make(chan error, 1)
	go func() {
		lockResult <- launch2.PIDStore().Lock()
	}()
	select {
	case err := <-lockResult:
		if err == nil {
			launch2.PIDStore().Unlock()
			t.Error("expected the second launcher to be blocked by the launch lock")
		}
	case <-time.After(2 * time.Second):
		// Lock correctly blocked.
	}
}

// TestSignalGroupAfterVerify_ZeroStartTime verifies that a tracked entry
// whose start time was never recorded is not signaled through its group even
// when the current process start time is readable, unless unverified signals
// are explicitly allowed (T089, FR-1).
func TestSignalGroupAfterVerify_ZeroStartTime(t *testing.T) {
	recheckReturnsStartTime := func(_ int) (uint64, bool) { return 12345, true }

	tests := []struct {
		name            string
		allowUnverified bool
		wantErr         error
		wantSignaled    bool
	}{
		{
			name:            "withheld by default",
			allowUnverified: false,
			wantErr:         errGroupIdentityUnverified,
			wantSignaled:    false,
		},
		{
			name:            "allowed explicitly",
			allowUnverified: true,
			wantErr:         nil,
			wantSignaled:    true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			signaled := false
			sig := func(int) error {
				signaled = true

				return nil
			}

			err := signalGroupAfterVerify(
				trackedProcess{PID: os.Getpid(), StartTime: 0},
				testCase.allowUnverified,
				recheckReturnsStartTime,
				sig,
			)
			if !errors.Is(err, testCase.wantErr) {
				t.Errorf("error: got %v, want %v", err, testCase.wantErr)
			}
			if signaled != testCase.wantSignaled {
				t.Errorf("signaled: got %v, want %v", signaled, testCase.wantSignaled)
			}
		})
	}
}

// TestPIDStore_Stop_PIDReuseDuringGrace verifies that when a tracked process
// exits and its PID is reused by an unrelated process during the stop grace
// period, the group SIGKILL is withheld and no signal reaches the unrelated
// process group (BUG-01).
func TestPIDStore_Stop_PIDReuseDuringGrace(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	// A shell that ignores SIGTERM, so it survives the termination signal and
	// the group signal is what matters.
	cmd := exec.CommandContext(context.Background(), "sh", "-c", "trap '' TERM; sleep 100")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sh: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	go func() { _ = cmd.Wait() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	// Shorten the grace period so the watchdog escalates quickly, and
	// simulate PID reuse: the start time recheck reports a different start
	// time, so the group SIGKILL during escalation is withheld.
	store := NewPIDStore(
		path,
		logger.New(),
		WithStopGracePeriod(20*time.Millisecond),
		WithStartTimeRecheck(fixedStartTime),
	)
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("sleeper", cmd.Process.Pid)

	result, err := store.Stop(context.Background(), "sleeper", StopOptions{})
	if err == nil {
		t.Fatal("expected an error when the group identity cannot be re-confirmed")
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}
	if processGone(cmd.Process.Pid) {
		t.Error("the process was killed although its identity was reused during the grace period")
	}
}

// TestPIDStore_StopAndPut_ConcurrentSameName verifies that stopping an old
// entry interleaved with Put of a new entry under the same name leaves the
// new entry in the store (BUG-02).
func TestPIDStore_StopAndPut_ConcurrentSameName(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	oldCmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start old sleep: %v", err)
	}
	defer func() { _ = oldCmd.Process.Kill() }()

	newCmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start new sleep: %v", err)
	}
	defer func() { _ = newCmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("sleeper", oldCmd.Process.Pid)

	// Snapshot the old entry for the conditional delete, the same snapshot
	// that Stop would take.
	store.mu.Lock()
	oldEntry := store.data["sleeper"]
	store.mu.Unlock()

	done := make(chan struct{}, 2)
	var removeErr error
	go func() {
		_, removeErr = store.remove("sleeper", oldEntry)
		done <- struct{}{}
	}()
	go func() {
		store.Put("sleeper", newCmd.Process.Pid)
		done <- struct{}{}
	}()
	<-done
	<-done

	if removeErr != nil {
		t.Fatalf("conditional remove: %v", removeErr)
	}

	// Whichever operation ran first, the new entry must survive: the
	// conditional remove never deletes a replaced entry.
	pid, ok := store.Get("sleeper")
	if !ok {
		t.Fatal("expected the sleeper entry to survive the concurrent stop and put")
	}
	if pid != newCmd.Process.Pid {
		t.Errorf("expected the new PID %d, got %d", newCmd.Process.Pid, pid)
	}
}

// TestPIDStore_FileStoresOnlyIdentity verifies that the PID store file
// persists only the process identity (PID and start time), never command
// arguments or environment secret values (constitution Technical Constraints,
// T052b/T071).
func TestPIDStore_FileStoresOnlyIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	store.Put("secret-cmd", 12345)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read store: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse store: %v", err)
	}

	entry, ok := raw["secret-cmd"]
	if !ok {
		t.Fatal("expected entry for secret-cmd")
	}

	// The entry must contain pid and startTime only.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(entry, &fields); err != nil {
		t.Fatalf("parse entry: %v", err)
	}

	for k := range fields {
		if k != "pid" && k != "startTime" {
			t.Errorf("unexpected field %q in PID store entry; only pid and startTime are allowed", k)
		}
	}

	// The entry must not contain any argument or env secret values.
	entryStr := string(entry)
	if strings.Contains(entryStr, "super-secret") {
		t.Error("PID store entry must not contain secret values")
	}
}

// fixedStartTime always reports a fixed, non-matching start time, simulating
// that the PID was reused by an unrelated process between the tracked start
// time observation and the group signal escalation.
func fixedStartTime(_ int) (uint64, bool) {
	return 424242, true
}
