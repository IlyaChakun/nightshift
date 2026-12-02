// Package dispatch drives tasks: the ticker, the conductor's stages, Lead, gates, reviews and
// release. People reach it through internal/control/doors; delivery goes through
// internal/control/outbox.
package dispatch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/tracking"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/knowledge/memory"
)

// activeStates are the states the conductor drives (flow.State.Driven).
var activeStates = flow.Names(flow.State.Driven)

// TenantJob is a periodic job the ticker runs for every tenant on each tick; the job itself
// decides whether it is due. The jobs live in internal/control/periodic.
type TenantJob interface {
	Run(ctx context.Context, t config.Tenant) error
}

// Ticker calls the conductor for every active task of every tenant on a fixed interval.
type Ticker struct {
	Pool    *pgxpool.Pool
	Tenants map[string]config.Tenant
	// For returns the conductor of a tenant; it holds that tenant's router and settings.
	For   func(config.Tenant) *Conductor
	Every time.Duration
	Log   *slog.Logger
	// Projector, when set, keeps each tenant's tracker in step with the book.
	Projector *tracking.Projector
	// Morning, when set, sends the morning digest of each tenant once a day (periodic.Morning).
	Morning TenantJob
	// Health, when set, opens a task per open code-scanning alert and per idle pull request
	// (periodic.HealthTasks).
	Health TenantJob
	// Welcome, when set, tells a new tenant's owner once how to work with the factory
	// (periodic.Welcome).
	Welcome TenantJob
	// Step advances one task; nil means the tenant's conductor. Tests replace it.
	Step func(ctx context.Context, t config.Tenant, task bookdb.BookTask) error
	// StepTimeout cuts a step that hangs (a call to the code host that never answers, a huge
	// clone), so that one task cannot hold its tenant's loop for ever; zero means 30 minutes.
	// Cutting a step is safe: a pull request opened but not recorded is found again
	// (`OpenPR`), every other side effect repeats (`sideeffects_test.go`), and a canceled git
	// is stopped with SIGTERM so that it removes its lock files (`gitops`).
	StepTimeout time.Duration
	// Watch is how often each tenant's loop looks for new events in the book between two ticks;
	// zero means a second. A new event of the tenant (an owner message, a move, a rejected reply)
	// and a Wake (a finished job) start a pass over its tasks at once instead of at the next tick.
	// At most quickPasses such passes run between two ticks, so a step that writes an event on
	// every pass cannot spin, and the periodic jobs (tracker, digest, health) keep the tick.
	Watch time.Duration

	mu     sync.Mutex
	wakes  map[string]chan struct{} // tenant -> its loop's wake signal, made by Run
	pruned map[string]string        // tenant -> UTC date of the last memory prune
	swept  map[string]time.Time     // tenant -> last preview teardown sweep
}

const defaultStepTimeout = 30 * time.Minute

// step runs one step under its timeout. A step that ran out of time is logged and left for
// the next tick, which looks at the task again from the book; it is not an error of the task.
func (t *Ticker) step(ctx context.Context, tenant config.Tenant, task bookdb.BookTask) error {
	limit := t.stepLimit()
	stepCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	err := t.advance(stepCtx, tenant, task)
	if err != nil && ctx.Err() == nil && errors.Is(stepCtx.Err(), context.DeadlineExceeded) {
		t.Log.WarnContext(ctx, "conductor: step timed out; the next tick tries again", "tenant", tenant.Name, "task", task.ID, "state", task.State, "limit", limit)
		return nil
	}
	return err
}

func (t *Ticker) advance(ctx context.Context, tenant config.Tenant, task bookdb.BookTask) error {
	if t.Step != nil {
		return t.Step(ctx, tenant, task)
	}
	return t.For(tenant).Advance(ctx, tenant, task)
}

// pruneMemory drops expired and repeated entries of the tenant's memory page once a UTC day.
func (t *Ticker) pruneMemory(ctx context.Context, tenant string) {
	day := time.Now().UTC().Format(time.DateOnly)
	t.mu.Lock()
	done := t.pruned[tenant] == day
	t.mu.Unlock()
	if done {
		return
	}
	// The repository read has the step timeout: a hung remote must not hold the tenant's loop.
	pruneCtx, cancel := context.WithTimeout(ctx, t.stepLimit())
	defer cancel()
	dropped, err := memory.Store{Pool: t.Pool}.Prune(pruneCtx, tenant, time.Now(), t.repoFile(tenant))
	if errors.Is(err, memory.ErrStale) {
		return // someone wrote the page meanwhile; the next tick prunes the new revision
	}
	// Marked on an error too: a page that cannot be pruned (it fails its own cap) is reported
	// once a day, not on every tick.
	t.mu.Lock()
	if t.pruned == nil {
		t.pruned = map[string]string{}
	}
	t.pruned[tenant] = day
	t.mu.Unlock()
	if err != nil {
		t.Log.ErrorContext(ctx, "conductor: memory prune failed", "tenant", tenant, "error", err)
		return
	}
	if len(dropped) > 0 {
		t.Log.InfoContext(ctx, "memory page pruned", "tenant", tenant, "dropped", dropped)
	}
}

// Tick advances each active task of every tenant once, one tenant after another. One task's
// error is logged and does not stop the others; the next tick looks at it again.
func (t *Ticker) Tick(ctx context.Context) {
	for name, tenant := range t.Tenants {
		t.tickTenant(ctx, name, tenant)
	}
}

func (t *Ticker) tickTenant(ctx context.Context, name string, tenant config.Tenant) {
	t.pruneMemory(ctx, name)
	if t.Projector != nil {
		t.Projector.Run(ctx, tenant)
	}
	if t.Morning != nil {
		if err := t.Morning.Run(ctx, tenant); err != nil {
			t.Log.ErrorContext(ctx, "conductor: morning digest failed", "tenant", name, "error", err)
		}
	}
	if t.Welcome != nil {
		if err := t.Welcome.Run(ctx, tenant); err != nil {
			t.Log.ErrorContext(ctx, "conductor: welcome note failed", "tenant", name, "error", err)
		}
	}
	if t.Health != nil {
		if err := t.Health.Run(ctx, tenant); err != nil {
			t.Log.ErrorContext(ctx, "conductor: health tasks failed", "tenant", name, "error", err)
		}
	}
	t.stepTenant(ctx, name, tenant)
}

// stepTenant advances each active task of the tenant once: the part of a tick that a new event
// or a Wake runs early.
func (t *Ticker) stepTenant(ctx context.Context, name string, tenant config.Tenant) {
	tasks, err := bookdb.New(t.Pool).ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: name, States: activeStates})
	if err != nil {
		t.Log.ErrorContext(ctx, "conductor: listing tasks failed", "tenant", name, "error", err)
		return
	}
	for _, task := range runningFirst(tasks) {
		if err := t.step(ctx, tenant, task); err != nil {
			t.Log.ErrorContext(ctx, "conductor: advance failed", "tenant", name, "task", task.ID, "state", task.State, "error", err)
		}
	}
	t.teardownPreviews(ctx, tenant, waitsForSlot(tenant, tasks))
	if t.For != nil {
		if err := t.For(tenant).AskEscalated(ctx, tenant); err != nil {
			t.Log.ErrorContext(ctx, "conductor: escalation cards failed", "tenant", name, "error", err)
		}
	}
}

// teardownEvery is how often a tenant's ended tasks are swept for previews. Each sweep reads the
// project file from a fresh mirror, so it does not run on every tick. While a task of a tenant with
// a preview limit is in preview, and so may wait for a slot, the sweep runs every
// teardownEveryWaiting: a slot an ended task holds then frees within a minute, not ten (a check
// task of deploy/upgrade.sh waited 600 s for one on 2026-11-29).
const (
	teardownEvery        = 10 * time.Minute
	teardownEveryWaiting = time.Minute
)

// waitsForSlot reports whether a task of the tenant may wait for a preview slot: the tenant
// limits previews and a task is in preview.
func waitsForSlot(tenant config.Tenant, tasks []bookdb.BookTask) bool {
	if l := tenant.Capacity.Previews; l == nil || *l <= 0 {
		return false
	}
	return slices.ContainsFunc(tasks, func(task bookdb.BookTask) bool { return flow.State(task.State) == flow.Preview })
}

// sweepDue reports whether a teardown sweep is due, last being the previous one.
func sweepDue(last, now time.Time, waiting bool) bool {
	every := teardownEvery
	if waiting {
		every = teardownEveryWaiting
	}
	return now.Sub(last) >= every
}

// teardownPreviews removes the previews of ended tasks, each under the step timeout, so a hung
// deployer cannot hold the tenant's loop for longer than one step per task.
func (t *Ticker) teardownPreviews(ctx context.Context, tenant config.Tenant, waiting bool) {
	if t.For == nil {
		return
	}
	now := time.Now()
	t.mu.Lock()
	due := sweepDue(t.swept[tenant.Name], now, waiting)
	if due {
		if t.swept == nil {
			t.swept = map[string]time.Time{}
		}
		t.swept[tenant.Name] = now
	}
	t.mu.Unlock()
	if !due {
		return
	}
	c := t.For(tenant)
	if c == nil {
		return
	}
	if err := c.TeardownPreviews(ctx, tenant, t.stepLimit()); err != nil {
		t.Log.WarnContext(ctx, "conductor: preview teardown failed; the next sweep tries again", "tenant", tenant.Name, "error", err)
	}
}

// Run gives every tenant its own loop until the context ends, so a slow step of one tenant
// (a large clone, a hung call to the code host) does not hold the others back (design
// section 17). A provider's concurrency still holds across the loops: the claim enforces it.
// Loops share the repository mirrors, which is safe because a repository belongs to one
// tenant (config refuses two). With no tenants, Run returns at once.
func (t *Ticker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for name, tenant := range t.Tenants {
		wake := t.wakeOf(name)
		wg.Go(func() { t.loop(ctx, name, tenant, wake) })
	}
	wg.Wait()
}

// quickPasses bounds the passes that events and wakes start between two ticks.
const quickPasses = 4

// loop is one tenant's loop: a full tick on the interval, and a pass over its tasks as soon as
// the book has a new event of the tenant or a job finished (Watch, Wake).
func (t *Ticker) loop(ctx context.Context, name string, tenant config.Tenant, wake <-chan struct{}) {
	tk := time.NewTicker(t.Every)
	defer tk.Stop()
	watch := time.NewTicker(t.watchEvery())
	defer watch.Stop()
	q := bookdb.New(t.Pool)
	seen, err := q.LatestEventID(ctx)
	if err != nil {
		t.Log.WarnContext(ctx, "conductor: reading the newest event failed; passes wait for the tick", "tenant", name, "error", err)
	}
	t.tickTenant(ctx, name, tenant)
	quick := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			quick = 0
			t.tickTenant(ctx, name, tenant)
		case <-wake:
			if quick < quickPasses {
				quick++
				t.stepTenant(ctx, name, tenant)
			}
		case <-watch.C:
			if quick >= quickPasses {
				continue
			}
			ev, err := q.EventsSince(ctx, bookdb.EventsSinceParams{After: seen, Tenant: name})
			if err != nil {
				continue
			}
			seen = ev.Latest
			if ev.Mine {
				quick++
				t.stepTenant(ctx, name, tenant)
			}
		}
	}
}

// wakeOf makes the wake signal of a tenant's loop.
func (t *Ticker) wakeOf(name string) <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.wakes == nil {
		t.wakes = map[string]chan struct{}{}
	}
	c := make(chan struct{}, 1)
	t.wakes[name] = c
	return c
}

// Wake asks every tenant's loop for a pass over its tasks now, as when a worker finished a job
// whose result waits to be read. It never blocks; a loop that already has a wake pending keeps one.
func (t *Ticker) Wake() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, c := range t.wakes {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (t *Ticker) watchEvery() time.Duration {
	if t.Watch > 0 {
		return t.Watch
	}
	return time.Second
}

// runningFirst puts the tasks that are already past the queue before the queued ones, each
// group in its given order (priority, then age). A task that leaves its capacity slot in this
// tick then frees it before the queue is looked at, so the slot goes to the first queued
// task, not to whichever happened to come after the finishing one.
func runningFirst(tasks []bookdb.BookTask) []bookdb.BookTask {
	out := make([]bookdb.BookTask, 0, len(tasks))
	for _, queued := range []bool{false, true} {
		for _, task := range tasks {
			if (flow.State(task.State) == flow.Queued) == queued {
				out = append(out, task)
			}
		}
	}
	return out
}

// repoFile reads files of the tenant's first repository at the base branch, for the prune rule
// "the fact now lives in the repository". It returns nil (the rule is off) when the tenant has no
// repository or its conductor cannot reach one; a failed read later only keeps the entry.
func (t *Ticker) repoFile(name string) memory.RepoFile {
	tenant := t.Tenants[name]
	if t.For == nil || len(tenant.Repos) == 0 {
		return nil
	}
	c := t.For(tenant)
	if c == nil || c.Git == nil || c.Remote == nil {
		return nil
	}
	repo := tenant.Repos[0]
	var mirror, base string // fetched on the first read, then reused for the rest of this prune
	var failed error        // a failed fetch is not retried for each of the next reads
	return func(ctx context.Context, path string) (string, bool, error) {
		if failed != nil {
			return "", false, failed
		}
		if base == "" {
			m, err := c.mirror(ctx, repo)
			if err == nil {
				var b string
				if b, err = c.Git.Rev(ctx, m, c.base()); err == nil {
					mirror, base = m, b
				}
			}
			if err != nil {
				failed = fmt.Errorf("conductor: %w", err)
				return "", false, failed
			}
		}
		return c.Git.Show(ctx, mirror, base, path)
	}
}

func (t *Ticker) stepLimit() time.Duration {
	if t.StepTimeout > 0 {
		return t.StepTimeout
	}
	return defaultStepTimeout
}
