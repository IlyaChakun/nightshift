//go:build integration

package outcome_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/knowledge/outcome"
	"github.com/ilyachakun/nightshift/internal/knowledge/search"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

type book struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func (b book) task(tenant, title, request string) int64 {
	b.t.Helper()
	task, err := bookdb.New(b.pool).CreateTask(b.t.Context(), bookdb.CreateTaskParams{Tenant: tenant, Repo: "example/app", Title: title})
	if err != nil {
		b.t.Fatal(err)
	}
	b.event(tenant, task.ID, "task_created", map[string]any{"text": request})
	return task.ID
}

func (b book) event(tenant string, id int64, kind string, payload any) {
	b.t.Helper()
	p, _ := json.Marshal(payload)
	if _, err := bookdb.New(b.pool).AppendEvent(b.t.Context(), bookdb.AppendEventParams{
		Tenant: tenant, TaskID: pgtype.Int8{Int64: id, Valid: true}, Kind: kind, Actor: "system", Payload: p,
	}); err != nil {
		b.t.Fatal(err)
	}
}

// end moves a task to state as a test shortcut: the version rises as with every move.
func (b book) end(tenant string, id int64, state, move string) {
	b.t.Helper()
	b.event(tenant, id, "task.moved", map[string]any{"to": state, "event": move})
	if _, err := b.pool.Exec(b.t.Context(), `UPDATE book.tasks SET state = $2, version = version + 1, updated_at = now() WHERE id = $1`, id, state); err != nil {
		b.t.Fatal(err)
	}
}

func (b book) outcomes(tenant string, id int64) (active, superseded int) {
	b.t.Helper()
	if err := b.pool.QueryRow(b.t.Context(), `SELECT count(*) FILTER (WHERE status = 'active'), count(*) FILTER (WHERE status = 'superseded')
		FROM book.documents WHERE tenant = $1 AND kind = 'task_outcome' AND source_url = 'task:' || $2::bigint`, tenant, id).Scan(&active, &superseded); err != nil {
		b.t.Fatal(err)
	}
	return active, superseded
}

// K3: an ended task gets one outcome, found by words of its result; a later end supersedes it; a
// task of a split spec carries the spec it was made from; another tenant finds nothing.
func TestOutcomesOfEndedTasks(t *testing.T) {
	db := pgtest.Start(t)
	b := book{t: t, pool: db.ServicePool(t)}
	ctx := t.Context()
	w := outcome.Writer{Pool: b.pool}

	first := b.task("example-solo", "Store the reports", "Keep the reports after a restart")
	b.event("example-solo", first, "lead.spec", map[string]any{"goal": "The reports survive a restart.",
		"acceptance_criteria": []map[string]string{{"id": "AC-1", "then": "the report is listed"}}})
	sibling := b.task("example-solo", "Export the reports", "Keep the reports after a restart")
	b.event("example-solo", sibling, "spec.expanded", map[string]any{"tasks": []int64{first, sibling}, "from": first})
	open := b.task("example-solo", "Still building", "Not ended")
	b.end("example-solo", first, "escalated", "job_failed")
	b.event("example-solo", first, "worker.job.error", map[string]any{"error": "toolchain install failed"})
	b.end("example-solo", sibling, "released", "release_done")
	b.task("example-team", "Other tenant", "Keep the reports after a restart")

	if n, err := w.Sweep(ctx, "example-solo", 20); err != nil || n != 2 {
		t.Fatalf("first sweep wrote %d, %v", n, err)
	}
	if n, err := w.Sweep(ctx, "example-solo", 20); err != nil || n != 0 {
		t.Fatalf("a second sweep wrote %d, %v", n, err)
	}
	if a, _ := b.outcomes("example-solo", open); a != 0 {
		t.Fatal("an open task has an outcome")
	}
	ix := &search.Index{Pool: b.pool}
	hits, err := ix.Read(ctx, search.ReaderChat, "example-solo", "toolchain", nil, 5)
	if err != nil || len(hits) != 1 || hits[0].Kind != outcome.Kind || hits[0].Source != "task:"+itoa(first) {
		t.Fatalf("search for the reason: %+v, %v", hits, err)
	}
	var body string
	if err := b.pool.QueryRow(ctx, `SELECT body FROM book.documents WHERE kind = 'task_outcome' AND source_url = $1`, "task:"+itoa(sibling)).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if want := "Intent: The reports survive a restart.\nRequest: Keep the reports after a restart\nCriterion AC-1: the report is listed\nResult: released (release_done)"; body != want {
		t.Fatalf("sibling outcome:\n%s", body)
	}

	// Continued, then released: the new outcome supersedes the escalated one.
	b.end("example-solo", first, "building", "continue")
	if n, _ := w.Sweep(ctx, "example-solo", 20); n != 0 {
		t.Fatal("a running task got an outcome")
	}
	b.end("example-solo", first, "released", "release_done")
	if n, err := w.Sweep(ctx, "example-solo", 20); err != nil || n != 1 {
		t.Fatalf("sweep after the release wrote %d, %v", n, err)
	}
	if a, s := b.outcomes("example-solo", first); a != 1 || s != 1 {
		t.Fatalf("%d active and %d superseded outcomes", a, s)
	}
	if hits, _ := ix.Read(ctx, search.ReaderChat, "example-solo", "toolchain", nil, 5); len(hits) != 0 {
		t.Fatalf("the superseded outcome is still found: %+v", hits)
	}
	if hits, _ := ix.Read(ctx, search.ReaderChat, "example-team", "reports", nil, 5); len(hits) != 0 {
		t.Fatalf("another tenant finds %+v", hits)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Review of K3: two active outcomes of one task (a write cut off between insert and supersede by
// an older build) are healed by the next sweep; the backfill goes batch by batch; an owner's cancel
// after a failed job does not name that failure as the reason.
func TestOutcomeSweepHealsAndBackfills(t *testing.T) {
	db := pgtest.Start(t)
	b := book{t: t, pool: db.ServicePool(t)}
	ctx := t.Context()
	w := outcome.Writer{Pool: b.pool}
	var ids []int64
	for _, title := range []string{"One", "Two", "Three"} {
		id := b.task("example-solo", title, "Do "+title)
		b.event("example-solo", id, "lead.failed", map[string]any{"note": "reply was not valid JSON"})
		b.event("example-solo", id, "owner_message", map[string]any{"text": "drop it"})
		b.end("example-solo", id, "canceled", "cancel")
		ids = append(ids, id)
	}
	if n, err := w.Sweep(ctx, "example-solo", 2); err != nil || n != 2 {
		t.Fatalf("first batch wrote %d, %v", n, err)
	}
	if n, err := w.Sweep(ctx, "example-solo", 2); err != nil || n != 1 {
		t.Fatalf("second batch wrote %d, %v", n, err)
	}
	if hits, _ := (&search.Index{Pool: b.pool}).Read(ctx, search.ReaderChat, "example-solo", "JSON", nil, 5); len(hits) != 0 {
		t.Fatalf("a failure before the owner's cancel is named as the reason: %+v", hits)
	}
	if _, err := b.pool.Exec(ctx, `INSERT INTO book.documents (tenant, kind, source_url, title, body, provenance)
		VALUES ('example-solo', 'task_outcome', $1, 'stale', 'stale outcome', '{}')`, "task:"+itoa(ids[0])); err != nil {
		t.Fatal(err)
	}
	if n, err := w.Sweep(ctx, "example-solo", 20); err != nil || n != 1 {
		t.Fatalf("healing sweep wrote %d, %v", n, err)
	}
	if a, _ := b.outcomes("example-solo", ids[0]); a != 1 {
		t.Fatalf("%d active outcomes after the healing sweep", a)
	}
}
