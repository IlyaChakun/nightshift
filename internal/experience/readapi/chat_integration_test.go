package readapi_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/readapi"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T3: the Chat screen's channel and thread come from task events and outbox cards through the
// SELECT-only role, oldest first in a thread and newest first in the channel; a planted secret is
// masked, a status line shows once, the newest asking card waits, an older one with buttons is
// decided, and another tenant's task is a 404.
func TestBookReadsChatThreadsInOrderAndMasked(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	ro := readOnlyPool(t, db)
	q := bookdb.New(svc)
	older, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Older"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add a page"})
	if err != nil {
		t.Fatal(err)
	}
	leak := "sk-ant-" + strings.Repeat("x", 30)
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO book.events (tenant, task_id, kind, actor, payload, created_at) VALUES
		('example-solo', $1, 'task_created', 'web:U0PERSON1', '{"text":"Add a page","source":"web"}', now() - interval '50 minutes'),
		('example-solo', $1, 'lead.reply', 'lead', '{"text":"not shown: the card carries it"}', now() - interval '40 minutes'),
		('example-solo', $1, 'owner_message', 'chat:U0PERSON1', jsonb_build_object('text', 'my key ' || $3::text, 'source', 'chat'), now() - interval '30 minutes'),
		('example-solo', $2, 'task_created', 'cli:U0PERSON1', '{"text":"Older","source":"cli"}', now() - interval '3 hours')`, []any{task.ID, older.ID, leak}},
		{`INSERT INTO book.outbox (tenant, task_id, target, payload, idempotency_key, status, created_at) VALUES
		('example-solo', $1, 'chat', '{"kind":"question","version":1,"text":"Which page?","buttons":[{"action":"approve","label":"Approve"}]}', 'k1', 'sent', now() - interval '40 minutes'),
		('example-solo', $1, 'chat', '{"kind":"blocker_or_summary","version":1,"slot":"status","text":"Status: grilling"}', 'k2', 'sent', now() - interval '35 minutes'),
		('example-solo', $1, 'chat', '{"kind":"spec_for_approval","version":2,"text":"Spec ready","buttons":[{"action":"approve","label":"Approve"},{"action":"edit","label":"Edit"}]}', 'k3', 'sent', now() - interval '20 minutes'),
		('example-solo', $1, 'chat', '{"kind":"blocker_or_summary","version":2,"slot":"status","text":"Status: spec"}', 'k4', 'sent', now() - interval '10 minutes')`, []any{task.ID}},
		{`UPDATE book.tasks SET state = 'spec' WHERE id = $1`, []any{task.ID}},
	} {
		if _, err := svc.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	b := &readapi.Book{Pool: ro, Config: map[string]config.Tenant{"example-solo": {Name: "example-solo"}, "example-team": {Name: "example-team"}}, Mask: mask.NewMasker()}

	ch, err := b.ChatChannel(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Threads) != 2 || ch.Threads[0].Task.ID != task.ID || !ch.Threads[0].Waiting || ch.Threads[1].Task.ID != older.ID || ch.Write {
		t.Fatalf("channel %+v", ch)
	}
	v, err := b.ChatThread(ctx, "example-solo", task.ID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	var all strings.Builder
	for _, e := range v.Entries {
		line := e.Who + ": " + e.Text
		if e.Card != nil {
			line += map[bool]string{true: " [waits]"}[e.Card.Waiting] + map[bool]string{true: " [decided]"}[e.Card.Decided]
		}
		got = append(got, line)
		all.WriteString(line + "\n")
	}
	want := []string{"owner: Add a page", "lead: Which page? [decided]", "owner: my key [masked]", "lead: Spec ready [waits]", "factory: Status: spec"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("thread:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(all.String(), leak) || strings.Contains(all.String(), "U0PERSON1") {
		t.Errorf("the thread shows a secret or a person's id:\n%s", all.String())
	}
	later, err := b.ChatThread(ctx, "example-solo", task.ID, v.Entries[2].At)
	if err != nil || len(later.Entries) != 2 {
		t.Errorf("after the third entry: %+v, %v", later.Entries, err)
	}
	if _, err := b.ChatThread(ctx, "example-team", task.ID, later.Entries[0].At.AddDate(-1, 0, 0)); err == nil {
		t.Error("another tenant read the thread")
	}
}
