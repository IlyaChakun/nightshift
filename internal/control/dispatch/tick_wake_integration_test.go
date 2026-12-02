package dispatch_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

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
	pool   *pgxpool.Pool
	task   bookdb.BookTask
	passes atomic.Int32
}

func newWakeRig(t *testing.T, step func(context.Context, *wakeRig, bookdb.BookTask)) *wakeRig {
	t.Helper()
	pool := pgtest.Start(t).ServicePool(t)
	r := &wakeRig{q: bookdb.New(pool), pool: pool}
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

func (r *wakeRig) event(t *testing.T, tenant, actor string) {
	t.Helper()
	if _, err := r.q.AppendEvent(context.WithoutCancel(t.Context()), bookdb.AppendEventParams{
		Tenant: tenant, TaskID: pgtype.Int8{Int64: r.task.ID, Valid: tenant == r.task.Tenant}, Kind: "owner_message", Actor: actor, Payload: []byte(`{}`),
	}); err != nil {
		t.Error(err)
	}
}

// move raises the task's version, as every move does.
func (r *wakeRig) move(t *testing.T) {
	t.Helper()
	if _, err := r.pool.Exec(context.WithoutCancel(t.Context()), `UPDATE book.tasks SET version = version + 1 WHERE id = $1`, r.task.ID); err != nil {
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

// stays fails when the passes grow beyond n within a while.
func (r *wakeRig) stays(t *testing.T, n int32, why string) {
	t.Helper()
	time.Sleep(200 * time.Millisecond)
	if got := r.passes.Load(); got != n {
		t.Fatalf("%s: %d passes, want %d", why, got, n)
	}
}

// TestAPersonsEventStartsAPassAtOnce: an owner message, an approval or an edit is read within a
// second, not at the next tick. Another tenant's event, the conductor's own and the worker's
// progress start none (T3).
func TestAPersonsEventStartsAPassAtOnce(t *testing.T) {
	r := newWakeRig(t, nil)
	r.run(t)
	r.waitPasses(t, 1, "the first tick")
	r.event(t, "example-team", "chat:U1")
	r.event(t, "example-solo", "system")
	r.event(t, "example-solo", "lead")
	r.event(t, "example-solo", "worker:builder")
	r.event(t, "example-solo", "system:review-sla")
	r.stays(t, 1, "events that are not the solo owner's")
	r.event(t, "example-solo", "chat:U1")
	r.waitPasses(t, 2, "the owner's message")
	r.stays(t, 2, "after the owner's message")
}

// TestAWakeStartsAPassOfItsTenant: the jobs API wakes the tenant whose job finished (T3).
func TestAWakeStartsAPassOfItsTenant(t *testing.T) {
	r := newWakeRig(t, nil)
	r.tk.Wake("example-solo") // before Run: nothing to wake, and nothing breaks
	r.run(t)
	r.waitPasses(t, 1, "the first tick")
	r.tk.Wake("example-team")
	r.stays(t, 1, "another tenant's wake")
	r.tk.Wake("example-solo")
	r.waitPasses(t, 2, "a wake")
}

// TestAPassThatMovedATaskIsFollowedAtOnce: a move (review to preview, preview to acceptance) is
// followed by the next step at once; a pass that moved nothing ends the chain (T3).
func TestAPassThatMovedATaskIsFollowedAtOnce(t *testing.T) {
	var moves atomic.Int32
	r := newWakeRig(t, func(_ context.Context, r *wakeRig, _ bookdb.BookTask) {
		if moves.Load() > 0 {
			moves.Add(-1)
			r.move(t)
		}
	})
	r.run(t)
	r.waitPasses(t, 1, "the first tick")
	moves.Store(2)
	r.tk.Wake("example-solo")
	r.waitPasses(t, 4, "a wake whose passes move twice, and the pass after them")
	r.stays(t, 4, "a pass that moved nothing")
}

// TestPassesBetweenTicksAreBounded: a task that moves on every pass, or a retry that writes an
// event on every pass, cannot spin: passes stop at the bound until the next tick (T3).
func TestPassesBetweenTicksAreBounded(t *testing.T) {
	r := newWakeRig(t, func(_ context.Context, r *wakeRig, _ bookdb.BookTask) {
		r.move(t)
		r.event(t, "example-solo", "system")
	})
	r.run(t)
	// The first tick plus quickPasses (4), then nothing until the hour is up.
	r.waitPasses(t, 5, "a task that moves on every pass")
	r.stays(t, 5, "the bound")
	r.tk.Wake("example-solo")
	r.stays(t, 5, "a wake after the bound")
}
