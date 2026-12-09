package dispatch_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"pgregory.net/rapid"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/control/train"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// life is the rig of the liveness property: the conductor, ticked by the real Ticker, with the
// GitHub twin, a worker played in the book, the owner's doors and a clock the test moves.
type life struct {
	*rig
	ticker *dispatch.Ticker
	doors  *doors.Doors
	log    *bytes.Buffer
	now    time.Time
	files  int
}

func newLife(t *testing.T) *life {
	t.Helper()
	r := newRig(t)
	l := &life{rig: r, log: &bytes.Buffer{}, now: time.Now()}
	r.c.Outbox = &outbox.Outbox{Pool: r.c.Pool, Mask: mask.NewMasker()}
	r.c.Roles["lead"] = config.Role{Name: "lead", OutputSchema: "schemas/lead-reply.json"}
	r.c.Router.Chains["lead"] = []string{"fake"}
	r.c.Validator = config.NewValidator()
	r.c.Train = &train.Train{Journal: train.BookJournal{Q: r.q}, Git: r.c, Forge: r.c.Forge, Mover: r.c.Mover}
	r.c.Now = func() time.Time { return l.now }
	r.twin.HeadOf = func(_, branch string) string { return gitIn(t, r.up, "rev-parse", "refs/heads/"+branch) }
	r.tenant.People.Owner.Chat, r.tenant.People.Owner.GitHub = "U1", "owner"
	r.tenant.People.Approvers = []string{"owner"}
	l.ticker = &dispatch.Ticker{
		Pool: r.c.Pool, Tenants: map[string]config.Tenant{r.tenant.Name: r.tenant},
		For: func(config.Tenant) *dispatch.Conductor { return r.c }, Log: slog.New(slog.NewTextHandler(l.log, nil)),
	}
	l.doors = &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	l.end() // the rig's own task: each check starts its own
	return l
}

// outside are the events the world outside the conductor can bring at any moment.
var outside = []string{
	"tick", "worker done", "worker red", "worker error", "worker dies", "ci green", "ci red",
	"time passes", "merged by owner", "merged by someone", "closed", "cancel", "review approve",
	"review changes", "continue", "revisit", "approve", "edit", "reject", "reply",
}

// T2 (X1): no task is ever silently stuck. rapid draws an interleaving of outside events; after
// each one, a task that has not ended must be live (checkLive). On a failure rapid prints the
// seed and the event list; replay it with
// `go test ./internal/control/dispatch/ -run TestNoTaskIsSilentlyStuck -rapid.seed=<seed>`
// (or the file rapid names in testdata/rapid/ with -rapid.failfile); the events replay exactly, the
// task ids differ. -rapid.checks sets the count (default 100).
func TestNoTaskIsSilentlyStuck(t *testing.T) {
	l, seen := newLife(t), map[string]bool{}
	rapid.Check(t, func(rt *rapid.T) {
		l.start()
		defer l.end() // the checks share the rig, and the ticker ticks every open task of the book
		for range rapid.IntRange(1, 25).Draw(rt, "steps") {
			l.do(rt, rapid.SampledFrom(outside).Draw(rt, "event"))
			l.checkLive(rt)
			seen[l.task.State] = true
		}
	})
	t.Logf("states reached: %v", seen)
}

// do brings one outside event; a door that finds nothing waiting for its decision is a no-op.
func (l *life) do(rt *rapid.T, ev string) {
	ctx, repo, pr := l.t.Context(), l.task.Repo, int(l.task.PrNumber.Int32)
	var err error
	switch ev {
	case "tick":
		l.ticker.Tick(ctx)
	case "worker done", "worker red", "worker error", "worker dies":
		l.worker(ev)
	case "ci green", "ci red":
		conclusion := map[string]string{"ci green": "success", "ci red": "failure"}[ev]
		for _, head := range l.heads() {
			l.twin.SetChecks(repo, head, fake.Check{Name: "test", Status: "completed", Conclusion: conclusion})
		}
	case "time passes":
		l.now = l.now.Add(31 * time.Minute)
	case "merged by owner":
		l.twin.MergeAs(repo, pr, "owner")
	case "merged by someone":
		l.twin.Merge(repo, pr)
	case "closed":
		l.twin.Close(repo, pr)
	case "review approve", "review changes":
		state := map[string]string{"review approve": "approved", "review changes": "changes_requested"}[ev]
		l.twin.AddReview(repo, pr, fake.Review{User: "owner", State: state, CommitSHA: l.task.HeadSha.String})
	case "cancel":
		err = l.doors.Cancel(ctx, l.tenant, l.task.ID, "test")
	case "continue":
		err = l.doors.Continue(ctx, l.tenant, l.task.ID, 0, "test")
	case "revisit":
		err = l.doors.Revisit(ctx, l.tenant, l.task.ID, 0, "make it smaller", "test")
	case "reply":
		err = l.doors.Reply(ctx, l.tenant, l.task.ID, "here is more detail", "test")
	case "approve":
		err = l.doors.Approve(ctx, l.tenant, l.task.ID, 0, "test")
	case "edit":
		err = l.doors.Edit(ctx, l.tenant, l.task.ID, 0, "make it smaller", "test")
	case "reject":
		err = l.doors.Reject(ctx, l.tenant, l.task.ID, 0, "", "test")
	}
	if err != nil && !errors.Is(err, doors.ErrDoor) {
		rt.Fatalf("%s: %v", ev, err)
	}
	l.reload()
}

// heads are the commits CI may run on: the book's head and the pull request's head on the host.
func (l *life) heads() []string {
	heads := []string{l.task.HeadSha.String}
	if pr, ok := l.twin.PR(l.task.Repo, int(l.task.PrNumber.Int32)); ok && pr.HeadSHA != heads[0] {
		heads = append(heads, pr.HeadSHA)
	}
	return heads
}

// worker plays the worker on the task's newest job that has not ended.
func (l *life) worker(ev string) {
	ctx := l.t.Context()
	var id int64
	var role string
	if err := l.c.Pool.QueryRow(ctx, `SELECT id, role FROM book.jobs WHERE task_id = $1 AND state IN ('queued', 'running') ORDER BY id DESC LIMIT 1`, l.task.ID).Scan(&id, &role); err != nil {
		return // no job: the worker has nothing to do
	}
	switch {
	case (ev == "worker done" || ev == "worker red") && role == "builder":
		l.files++
		var findings []bookdb.AddFindingParams
		if ev == "worker red" {
			findings = append(findings, red(fmt.Sprintf("round %d", l.files)))
		}
		l.finish(l.patchFor(fmt.Sprintf("f%d.txt", l.files), "x\n"), findings...)
	case ev == "worker done":
		l.exec(`UPDATE book.jobs SET state = 'done', exit_reason = 'done', result = $2, finished_at = now() WHERE id = $1`, id, []byte(done))
	case ev == "worker error":
		l.exec(`UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, id)
	case ev == "worker dies":
		// The worker leased the job and vanished: the job server's sweep requeues it, or fails it
		// as lease_expired on its last attempt.
		l.exec(`UPDATE book.jobs SET state = 'running', worker_id = 'w1', token_sha256 = repeat('a', 64), attempt = attempt + 1, lease_until = now() - interval '1 second' WHERE id = $1`, id)
		sweep := pgtype.Timestamptz{Time: time.Now(), Valid: true}
		if _, err := l.q.RequeueExpiredJobs(ctx, bookdb.RequeueExpiredJobsParams{Now: sweep, MaxAttempts: 3}); err != nil {
			l.t.Fatal(err)
		}
		if _, err := l.q.FailExpiredJobs(ctx, bookdb.FailExpiredJobsParams{Now: sweep, MaxAttempts: 3}); err != nil {
			l.t.Fatal(err)
		}
	}
}

// start gives the check a fresh task, approved and queued.
func (l *life) start() {
	ctx := l.t.Context()
	task, err := l.q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: l.tenant.Name, Repo: "example/app", Title: "Add a feature"})
	if err != nil {
		l.t.Fatal(err)
	}
	for _, e := range []flow.Event{flow.LeadStarted, flow.DocsDrafted, flow.DocLoopPassed, flow.Approve} {
		if _, err := l.c.Mover.Apply(ctx, flow.Move{TaskID: task.ID, Event: e, Actor: "owner", Profile: flow.Solo}); err != nil {
			l.t.Fatal(err)
		}
	}
	l.task = task
	l.log.Reset()
	l.reload()
}

// end cancels the task if it is open, so the next check's ticker leaves it alone.
func (l *life) end() {
	if err := l.doors.Cancel(l.t.Context(), l.tenant, l.task.ID, "test"); err != nil && !errors.Is(err, doors.ErrDoor) {
		l.t.Fatal(err)
	}
}

func (l *life) exec(sql string, args ...any) {
	if _, err := l.c.Pool.Exec(l.t.Context(), sql, args...); err != nil {
		l.t.Fatal(err)
	}
}

// checkLive fails when the task has not ended and none holds: (a) a job of it is queued or
// running; (b) a card waits for the owner on its current version (a Decision needed card, a
// review asked on its current head, Lead's "write again" after its last job); (c) it waits on the code host for CI of its pushed head, which has not reported;
// (d) one more tick changes its state, its version or its jobs (a new one, or one consumed).
func (l *life) checkLive(rt *rapid.T) {
	if flow.State(l.task.State).Ended() || l.has(`SELECT 1 FROM book.jobs WHERE task_id = $1 AND state IN ('queued', 'running')`) {
		return
	}
	switch flow.State(l.task.State) { //nolint:exhaustive // other states must move on the next tick
	case flow.Escalated:
		if l.has(`SELECT 1 FROM book.outbox WHERE task_id = $1 AND idempotency_key = $2`, fmt.Sprintf("escalated:%d:%d", l.task.ID, l.task.Version)) {
			return
		}
	case flow.HumanReview:
		if l.has(`SELECT 1 FROM book.events WHERE task_id = $1 AND kind = 'review.asked' AND payload->>'note' = $2`, l.task.HeadSha.String) {
			return
		}
	case flow.Idea, flow.Grilling, flow.DocChecks:
		// Lead gave up after its last job and asked the owner to write again, who has not yet.
		if l.has(`SELECT 1 FROM book.outbox o WHERE task_id = $1
			AND idempotency_key = 'lead-failed:' || (SELECT max(id) FROM book.jobs WHERE task_id = $1 AND role = 'lead')
			AND NOT EXISTS (SELECT 1 FROM book.events e WHERE e.task_id = $1 AND e.kind = 'owner_message' AND e.created_at > o.created_at)`) {
			return
		}
	case flow.Checks:
		// Only CI that has not reported is a wait; a green or red result must move on a tick.
		if res, err := l.c.Forge.CI(l.t.Context(), l.task.Repo, l.task.HeadSha.String); err == nil && res.State == codehost.CIPending && l.task.PrNumber.Valid {
			return
		}
	}
	before, jobs := l.task, l.jobs()
	l.ticker.Tick(l.t.Context())
	l.reload()
	if l.task.State != before.State || l.task.Version != before.Version || l.jobs() != jobs {
		return
	}
	rt.Fatalf("task %d is silently stuck in %s (version %d, head %q, pr %d)\nlast events:\n%s\nconductor log:\n%s",
		l.task.ID, l.task.State, l.task.Version, l.task.HeadSha.String, int(l.task.PrNumber.Int32), l.lastEvents(), tail(l.log.String(), 2000))
}

func (l *life) has(sql string, args ...any) bool {
	var one int
	return l.c.Pool.QueryRow(l.t.Context(), sql, append([]any{l.task.ID}, args...)...).Scan(&one) == nil
}

// jobs fingerprints the task's jobs: each one's id, state and whether it was consumed.
func (l *life) jobs() string {
	var s string
	if err := l.c.Pool.QueryRow(l.t.Context(), `SELECT coalesce(string_agg(id || state || (consumed_at IS NULL), ',' ORDER BY id), '') FROM book.jobs WHERE task_id = $1`, l.task.ID).Scan(&s); err != nil {
		l.t.Fatal(err)
	}
	return s
}

func (l *life) lastEvents() string {
	rows, err := l.c.Pool.Query(l.t.Context(), `SELECT kind, left(payload::text, 160) FROM book.events WHERE task_id = $1 ORDER BY id DESC LIMIT 8`, l.task.ID)
	if err != nil {
		return err.Error()
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var kind, payload string
		if rows.Scan(&kind, &payload) == nil {
			fmt.Fprintf(&b, "  %s %s\n", kind, payload)
		}
	}
	return b.String()
}

func tail(s string, n int) string { return s[max(0, len(s)-n):] }
