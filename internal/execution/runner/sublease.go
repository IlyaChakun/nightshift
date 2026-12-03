package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// subscriptionAuths are the auths that run on one person's subscription, one session at a time
// (design section 12). Their lock is shared by every stack on the engine (ADR 0036).
var subscriptionAuths = map[string]bool{"subscription": true, "chatgpt": true}

// LeaseWaitingKind starts and LeaseWaitedKind ends a job's wait for the subscription lock; the
// journey checks leave the time between them out of their bounds, also while a wait is open.
const (
	LeaseWaitingKind = "lease.waiting"
	LeaseWaitedKind  = "lease.waited"
)

// leasePoll is how often a waiting job tries the lock again; the jitter keeps two waiters from
// trying in step, and a short poll keeps a job that frees and takes the lock quickly from
// starving the other stack's.
const leasePoll = 200 * time.Millisecond

// subscriptionLease takes the exclusive lock of the job's subscription in SubLease, waiting while
// another stack's job holds it; the job's heartbeat keeps its lease meanwhile. It returns the
// release. No SubLease directory (a stack without docker-compose.sublease.yml), or an auth that is
// not a subscription, takes nothing.
func (r *Runner) subscriptionLease(ctx context.Context, claim jobsapi.ClaimResponse) (func(), error) {
	job := claim.Job
	if r.SubLease == "" || !subscriptionAuths[job.Auth] {
		return func() {}, nil
	}
	info, err := os.Stat(r.SubLease)
	if errors.Is(err, os.ErrNotExist) {
		return func() {}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("runner: subscription lock directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("runner: subscription lock directory %s is not a directory", r.SubLease)
	}
	// Root-only: the agent runs in this container as another user and must not see the lock.
	if err := os.Chmod(r.SubLease, 0o700); err != nil { //nolint:gosec // a directory needs x to be entered
		return nil, fmt.Errorf("runner: subscription lock: %w", err)
	}
	path := filepath.Join(r.SubLease, job.Harness+"-"+job.Auth+".lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600) //nolint:gosec // a fixed name in the worker's own lock directory
	if err != nil {
		return nil, fmt.Errorf("runner: subscription lock: %w", err)
	}
	var start time.Time
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = f.Close()
			return nil, fmt.Errorf("runner: subscription lock: %w", err)
		}
		if start.IsZero() {
			start = time.Now()
			r.leaseEvent(ctx, claim, LeaseWaitingKind, nil)
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			// The wait ends here too, or the journey checks would count it open forever.
			done, cancel := context.WithTimeout(context.WithoutCancel(ctx), DeliverTimeout)
			r.leaseEvent(done, claim, LeaseWaitedKind, map[string]int{"seconds": int(time.Since(start).Seconds())})
			cancel()
			return nil, fmt.Errorf("runner: waiting for the subscription lock: %w", context.Cause(ctx))
		case <-time.After(leasePoll + rand.N(leasePoll/2)): //nolint:gosec // jitter, not a secret
		}
	}
	if !start.IsZero() {
		waited := int(time.Since(start).Seconds())
		r.leaseEvent(ctx, claim, LeaseWaitedKind, map[string]int{"seconds": waited})
		r.log().InfoContext(ctx, "waited for the subscription lock", "job", claim.JobID, "seconds", waited)
	}
	// Closing the file drops the lock, also when the worker dies; the release may run twice.
	var once sync.Once
	return func() { once.Do(func() { _ = f.Close() }) }, nil
}

func (r *Runner) leaseEvent(ctx context.Context, claim jobsapi.ClaimResponse, kind string, data map[string]int) {
	raw, _ := json.Marshal(data) //nolint:errchkjson // an int map always encodes
	if data == nil {
		raw = nil
	}
	if err := r.Jobs.Events(ctx, claim.JobID, claim.JobToken, []jobsapi.Event{{At: time.Now(), Kind: kind, Data: raw}}); err != nil {
		r.log().WarnContext(ctx, "event not recorded", "job", claim.JobID, "kind", kind, "error", err)
	}
}

// beginTurn takes the subscription lock and starts the agent's turn. The caller calls the release
// once the agent ran, so the checks after it hold no session.
func (r *Runner) beginTurn(ctx context.Context, claim jobsapi.ClaimResponse) (func(), error) {
	release, err := r.subscriptionLease(ctx, claim)
	if err != nil {
		return nil, err
	}
	if err := r.startTurn(ctx, claim); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
