package dispatch_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// wakeRig is a ticker whose interval never comes during a test, over one active task of the
// solo tenant; a pass is a call of Step.
type wakeRig struct {
	tk     *dispatch.Ticker
	q      *bookdb.Queries
	task   bookdb.BookTask
	passes atomic.Int32
}

func newWakeRig(t *testing.T, step func(context.Context, *wakeRig, bookdb.BookTask)) *wakeRig {
	t.Helper()
	pool := pgtest.Start(t).ServicePool(t)
	r := &wakeRig{q: bookdb.New(pool)}
	var err error
	if r.task, err = r.q.CreateTask(t.Context(), bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Wake"}); err != nil {
		t.Fatal(err)
	}
	r.tk = &dispatch.Ticker{
		Pool: pool, Every: time.Hour, Watch: 10 * time.Millisecond, Log: slog.Default(),
		Tenants: map[string]config.Tenant{"example-solo": {Name: "example-solo"}, "example-team": {Name: "example-team"}},
		Step: func(ctx context.Context, tenant config.Tenant, task bookdb.BookTask) error {
			if tenant.Name == "example-solo" {
				r.passes.Add(1)
				if step != nil {
					step(ctx, r, task)
				}
			}
			return nil
		},
	}
	return r
}

func (r *wakeRig) event(t *testing.T, tenant string) {
	t.Helper()
	if _, err := r.q.AppendEvent(context.WithoutCancel(t.Context()), bookdb.AppendEventParams{
		Tenant: tenant, TaskID: pgtype.Int8{Int64: r.task.ID, Valid: tenant == r.task.Tenant}, Kind: "owner_message", Actor: "chat:U1", Payload: []byte(`{}`),
	}); err != nil {
		t.Error(err)
	}
}

// run starts the ticker and stops it when the test ends.
func (r *wakeRig) run(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { r.tk.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

// waitPasses waits until the solo tenant made n passes, and fails after two seconds.
func (r *wakeRig) waitPasses(t *testing.T, n int32, why string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for r.passes.Load() < n {
		if time.Now().After(deadline) {
			t.Fatalf("%s: %d passes, want %d before the next tick", why, r.passes.Load(), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestANewEventOfTheTenantStartsAPassAtOnce: an owner message, a move or a rejected reply is
// read seconds after it happened, not at the next tick; another tenant's event starts none (T3).
func TestANewEventOfTheTenantStartsAPassAtOnce(t *testing.T) {
	r := newWakeRig(t, nil)
	r.run(t)
	r.waitPasses(t, 1, "the first tick")
	r.event(t, "example-team")
	time.Sleep(100 * time.Millisecond)
	if n := r.passes.Load(); n != 1 {
		t.Fatalf("another tenant's event started a pass of the solo tenant: %d passes", n)
	}
	r.event(t, "example-solo")
	r.waitPasses(t, 2, "the tenant's own event")
}

// TestAWakeStartsAPassAtOnce: the jobs API wakes the conductor when a job finished (T3).
func TestAWakeStartsAPassAtOnce(t *testing.T) {
	r := newWakeRig(t, nil)
	r.tk.Wake() // before Run: nothing to wake, and nothing breaks
	r.run(t)
	r.waitPasses(t, 1, "the first tick")
	time.Sleep(50 * time.Millisecond)
	r.tk.Wake()
	r.waitPasses(t, 2, "a wake")
}

// TestAStepThatWritesAnEventOnEveryPassCannotSpin: passes started by events are bounded
// between two ticks, so a task that logs on every pass waits for the tick like before (T3).
func TestAStepThatWritesAnEventOnEveryPassCannotSpin(t *testing.T) {
	r := newWakeRig(t, func(_ context.Context, r *wakeRig, _ bookdb.BookTask) { r.event(t, "example-solo") })
	r.run(t)
	r.waitPasses(t, 1, "the first tick")
	time.Sleep(500 * time.Millisecond)
	// The first tick plus at most quickPasses (4) passes; then nothing until the hour is up.
	if n := r.passes.Load(); n != 5 {
		t.Fatalf("a step that writes an event on every pass ran %d passes in 0.5 s, want 5", n)
	}
}
