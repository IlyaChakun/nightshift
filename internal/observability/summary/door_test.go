package summary_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T3: the door reads the newest digest delivered to its own tenant, unescaped as the owner read it.
func TestLatestDigestFromTheBook(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	if _, err := summary.LatestDigest(ctx, pool, "example-solo"); !errors.Is(err, summary.ErrNoDigest) {
		t.Fatalf("no digest yet: %v", err)
	}
	for _, m := range []struct{ tenant, key, text string }{
		{"example-solo", "digest:example-solo:2026-11-28", "old"},
		{"example-solo", "digest-resend:example-solo:2026-11-29T08:00:00Z", "new &lt;b&gt; &amp; c"},
		{"example-solo", "escalated:1:1", "not a digest"},
		{"example-team", "digest:example-team:2026-11-29", "other tenant"},
		{"example-solo", "digest:example-solo:2026-11-30", "queued, not yet sent"},
	} {
		id, err := q.EnqueueOutbox(ctx, bookdb.EnqueueOutboxParams{Tenant: m.tenant, Target: "chat", IdempotencyKey: m.key, Payload: []byte(`{"text":"` + m.text + `"}`)})
		if err != nil {
			t.Fatal(err)
		}
		if m.text != "queued, not yet sent" {
			if err := q.MarkOutboxSent(ctx, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	d, err := summary.LatestDigest(ctx, pool, "example-solo")
	if err != nil || d.Text != "new <b> & c" {
		t.Fatalf("digest %+v, err %v", d, err)
	}
}

// T3: the counters cover the window and the tenant only.
func TestCountFromTheBook(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	for _, tenant := range []string{"example-solo", "example-team"} {
		task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: tenant, Repo: "example/" + tenant, Title: "t"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{Tenant: tenant, TaskID: pgtype.Int8{Int64: task.ID, Valid: true}, Kind: "task.moved", Actor: "system", Payload: []byte(`{"to":"released"}`)}); err != nil {
			t.Fatal(err)
		}
		for _, j := range []struct{ exit, usage string }{
			{"done", `{"input_tokens":100,"output_tokens":20,"cache_read_tokens":4000,"cost_usd":0.25}`},
			{"rate_limit", `{"input_tokens":5}`},
		} {
			job, err := q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: tenant, TaskID: task.ID, Role: "builder", Provider: "claude-sub", Payload: []byte(`{}`)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `UPDATE book.jobs SET finished_at = now(), exit_reason = $2, usage = $3 WHERE id = $1`, job.ID, j.exit, j.usage); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := summary.Count(ctx, pool, "example-solo", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got.TasksCreated != 1 || got.TasksFinished != 1 || got.Jobs != 2 || got.Tokens != 125 || got.CostUSD != 0.25 || got.LimitHits != 1 || got.CacheReadTokens != 4000 {
		t.Fatalf("counters %+v", got)
	}
	if later, err := summary.Count(ctx, pool, "example-solo", time.Now().Add(time.Hour)); err != nil || later.Jobs != 0 || later.TasksCreated != 0 {
		t.Fatalf("an empty window: %+v %v", later, err)
	}
}
