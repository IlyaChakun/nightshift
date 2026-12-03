package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/execution/runner"
)

// hold takes the lock another stack's worker would hold and returns its release.
func hold(t *testing.T, dir, name string) func() {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // a test file
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() { _ = f.Close() }
}

// A subscription job waits while another stack's job holds the session, then runs and records the
// wait, so the journey checks can allow for it (ADR 0036).
func TestASubscriptionJobWaitsForTheOtherStacksSession(t *testing.T) {
	t.Parallel()
	r, q := fixture(t, agent{out: `{"summary":"ok"}`})
	r.SubLease = t.TempDir()
	q.next.Job.Harness, q.next.Job.Auth = "claude", "subscription"
	release := hold(t, r.SubLease, "claude-subscription.lock")
	time.AfterFunc(1500*time.Millisecond, release)
	start := time.Now()
	ran, err := r.RunOne(t.Context())
	if err != nil || !ran {
		t.Fatalf("ran %v, err %v", ran, err)
	}
	if time.Since(start) < 1500*time.Millisecond {
		t.Fatal("the job did not wait for the lock")
	}
	if !slices.Contains(q.events, runner.LeaseWaitingKind) || !slices.Contains(q.events, runner.LeaseWaitedKind) || len(q.completed) != 1 || q.completed[0].ExitReason != "done" {
		t.Fatalf("events %v, completed %+v", q.events, q.completed)
	}
	// The lock is free again once the job ended, and the directory is root-only.
	if !tryHold(t, r.SubLease, "claude-subscription.lock") {
		t.Fatal("the lock stayed held after the job")
	}
	if info, err := os.Stat(r.SubLease); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("lock directory: %v %v", info.Mode(), err)
	}
}

// tryHold reports whether the lock is free, without waiting.
func tryHold(t *testing.T, dir, name string) bool {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // a test file
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // a test file
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

// A stack without the shared directory takes no lock: its subscription jobs run as before.
func TestWithoutTheSharedDirectoryNoLockIsTaken(t *testing.T) {
	t.Parallel()
	r, q := fixture(t, agent{out: `{"summary":"ok"}`})
	r.SubLease = filepath.Join(t.TempDir(), "absent")
	q.next.Job.Harness, q.next.Job.Auth = "claude", "subscription"
	if ran, err := r.RunOne(t.Context()); err != nil || !ran || len(q.completed) != 1 || q.completed[0].ExitReason != "done" {
		t.Fatalf("ran %v, err %v, completed %+v", ran, err, q.completed)
	}
}

// A job on an API key takes no lock and records no wait.
func TestAnAPIKeyJobTakesNoLock(t *testing.T) {
	t.Parallel()
	r, q := fixture(t, agent{out: `{"summary":"ok"}`})
	r.SubLease = t.TempDir()
	q.next.Job.Harness, q.next.Job.Auth = "claude", "api_key"
	defer hold(t, r.SubLease, "claude-subscription.lock")()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if ran, err := r.RunOne(ctx); err != nil || !ran || slices.Contains(q.events, runner.LeaseWaitingKind) {
		t.Fatalf("ran %v, err %v, events %v", ran, err, q.events)
	}
}

// Shutdown while waiting ends the job instead of waiting on.
func TestShutdownEndsTheWaitForTheSession(t *testing.T) {
	t.Parallel()
	r, q := fixture(t, agent{out: `{"summary":"ok"}`})
	r.SubLease = t.TempDir()
	q.next.Job.Harness, q.next.Job.Auth = "codex", "chatgpt"
	defer hold(t, r.SubLease, "codex-chatgpt.lock")()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := r.RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	if len(q.completed) != 1 || q.completed[0].ExitReason != "error" {
		t.Fatalf("completed %+v", q.completed)
	}
	// The wait ends in the book too, or the checks would count it open forever (review of B3).
	if !slices.Contains(q.events, runner.LeaseWaitingKind) || !slices.Contains(q.events, runner.LeaseWaitedKind) {
		t.Fatalf("events %v", q.events)
	}
}
