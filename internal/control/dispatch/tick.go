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
	"github.com/ilyachakun/nightshift/internal/knowledge/outcome"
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
	// CIHistory, when set, stores the job history of each tenant repository's CI runs
	// (periodic.CIHistory).
	CIHistory TenantJob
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
	// Watch is how often each tenant's loop looks in the book for a new event of a person (an
	// owner message, an approval, an edit) between two ticks; zero means a second. Such an event,
	// a Wake for the tenant (a finished job) and a pass that moved a task start a pass over the
	// tenant's tasks at once instead of at the next tick. At most quickPasses such passes run
	// between two ticks. A retry that only writes an event (a failed preview, a failed Lead job)
	// waits for the tick as before, and the tracker, digest and health jobs keep the tick.
	Watch time.Duration

	mu     sync.Mutex
	wakes  map[string]chan struct{} // tenant -> its loop's wake signal, made by Run
	pruned map[string]string        // tenant -> UTC date of the last memory prune
	swept  map[string]time.Time     // tenant -> last preview teardown sweep
	told   map[string]time.Time     // tenant -> last outcome sweep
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

// outcomeBatch bounds the outcomes one sweep writes, so the first sweeps after an upgrade backfill
// the ended tasks a few at a time instead of holding the tenant's loop. outcomeEvery spaces the
// sweeps: an outcome is for later search, so a minute late costs nothing, and the sweep's query
// grows with the tenant's ended tasks.
const (
	outcomeBatch = 20
	outcomeEvery = time.Minute
)

// writeOutcomes writes the task_outcome documents of the tenant's newly ended tasks (K3). A failure
// is logged: search is help, not a gate, and the next sweep tries again.
func (t *Ticker) writeOutcomes(ctx context.Context, tenant string) {
	now := time.Now()
	t.mu.Lock()
	due := now.Sub(t.told[tenant]) >= outcomeEvery
	if due {
		if t.told == nil {
			t.told = map[string]time.Time{}
		}
		t.told[tenant] = now
	}
	t.mu.Unlock()
	if !due {
		return
	}
	n, err := outcome.Writer{Pool: t.Pool}.Sweep(ctx, tenant, outcomeBatch)
	if err != nil {
		t.Log.WarnContext(ctx, "conductor: task outcomes not written", "tenant", tenant, "error", err)
	}
	if n > 0 {
		t.Log.InfoContext(ctx, "task outcomes written", "tenant", tenant, "count", n)
	}
}

// Tick advances each active task of every tenant once, one tenant after another. One task's
// error is logged and does not stop the others; the next tick looks at it again.
func (t *Ticker) Tick(ctx context.Context) {
	for name, tenant := range t.Tenants {
		t.tickTenant(ctx, name, tenant)
	}
}

func (t *Ticker) tickTenant(ctx context.Context, name string, tenant config.Tenant) map[int64]int32 {
	t.pruneMemory(ctx, name)
	t.writeOutcomes(ctx, name)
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
	if t.CIHistory != nil {
		if err := t.CIHistory.Run(ctx, tenant); err != nil {
			t.Log.ErrorContext(ctx, "conductor: ci history failed", "tenant", name, "error", err)
		}
	}
	return t.stepTenant(ctx, name, tenant)
}

// stepTenant advances each active task of the tenant once: the part of a tick that a new event
// or a Wake runs early.
// It returns the versions of the tasks it found, so the loop can tell whether the pass moved one.
func (t *Ticker) stepTenant(ctx context.Context, name string, tenant config.Tenant) map[int64]int32 {
	tasks, err := bookdb.New(t.Pool).ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: name, States: activeStates})
	if err != nil {
		t.Log.ErrorContext(ctx, "conductor: listing tasks failed", "tenant", name, "error", err)
		return nil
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
		if err := t.For(tenant).RunPromotions(ctx, tenant); err != nil {
			t.Log.ErrorContext(ctx, "conductor: promotions failed; the next pass tries again", "tenant", name, "error", err)
		}
	}
	return versions(tasks)
}

// versions maps each task to its version, which every move raises.
func versions(tasks []bookdb.BookTask) map[int64]int32 {
	v := make(map[int64]int32, len(tasks))
	for _, task := range tasks {
		v[task.ID] = task.Version
	}
	return v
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
// deployer cannot hold the tenant's loop for longer than one step per task. The same sweep
// closes the pull requests of canceled tasks, each under the step timeout too.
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
	if err := c.CloseCanceledPRs(ctx, tenant, t.stepLimit()); err != nil {
		t.Log.WarnContext(ctx, "conductor: closing pull requests of canceled tasks failed; the next sweep tries again", "tenant", tenant.Name, "error", err)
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

// quickPasses bounds the passes that wakes, people's events and moves start between two ticks.
const quickPasses = 4

// loop is one tenant's loop: a full tick on the interval, and a pass over its tasks as soon as
// a person acted (Watch), a job of the tenant finished (Wake) or the last pass moved a task.
func (t *Ticker) loop(ctx context.Context, name string, tenant config.Tenant, wake <-chan struct{}) {
	tk := time.NewTicker(t.Every)
	defer tk.Stop()
	watch := time.NewTicker(t.watchEvery())
	defer watch.Stop()
	w := &eventWatch{q: bookdb.New(t.Pool), tenant: name}
	w.start(ctx)
	quick := 0
	// pass runs one pass, then more while the pass before moved a task and the bound allows.
	pass := func(full bool) {
		for {
			var before map[int64]int32
			if full {
				before, full = t.tickTenant(ctx, name, tenant), false
			} else {
				quick++
				before = t.stepTenant(ctx, name, tenant)
			}
			if quick >= quickPasses || before == nil || ctx.Err() != nil || !t.moved(ctx, name, before) {
				return
			}
		}
	}
	pass(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			quick = 0
			pass(true)
		case <-wake:
			if quick < quickPasses {
				pass(false)
			}
		case <-watch.C:
			if quick < quickPasses && w.personActed(ctx, t.Log) {
				pass(false)
			}
		}
	}
}

// moved reports whether a task of the tenant changed its version or left the active states since
// a pass listed them.
func (t *Ticker) moved(ctx context.Context, name string, before map[int64]int32) bool {
	tasks, err := bookdb.New(t.Pool).ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: name, States: activeStates})
	if err != nil {
		return false
	}
	now := versions(tasks)
	for id, v := range before {
		if nv, ok := now[id]; !ok || nv != v {
			return true
		}
	}
	return false
}

// eventWatch reads the events written since it last looked. Only a person's event counts: the
// conductor's own events and the worker's progress would spend the passes on nothing.
type eventWatch struct {
	q       *bookdb.Queries
	tenant  string
	seen    int64
	started bool
	failing bool
}

func (w *eventWatch) start(ctx context.Context) {
	id, err := w.q.LatestEventID(ctx)
	if err == nil {
		w.seen, w.started = id, true
	}
}

// personActed reports whether a person's event of the tenant was written since the last look. An
// event whose insert commits after a later one was read is left to the tick. A failed read is
// logged once until a read works again.
func (w *eventWatch) personActed(ctx context.Context, log *slog.Logger) bool {
	if !w.started {
		w.start(ctx)
		return false
	}
	ev, err := w.q.EventsSince(ctx, bookdb.EventsSinceParams{After: w.seen, Tenant: w.tenant})
	if err != nil {
		if !w.failing && ctx.Err() == nil {
			log.WarnContext(ctx, "conductor: reading new events failed; passes wait for the tick", "tenant", w.tenant, "error", err)
		}
		w.failing = true
		return false
	}
	w.failing = false
	w.seen = ev.Latest
	return ev.Mine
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

// Wake asks the tenant's loop for a pass over its tasks now, as when a worker finished one of its
// jobs. It never blocks; a loop that already has a wake pending keeps one, and an unknown tenant
// or a ticker that does not run yet is ignored.
func (t *Ticker) Wake(tenant string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c, ok := t.wakes[tenant]; ok {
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
