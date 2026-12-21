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
		('example-solo', $1, 'task_created', 'web:U0PERSON1', '{"text":"Add a page &amp; more","source":"web"}', now() - interval '50 minutes'),
		('example-solo', $1, 'lead.reply', 'lead', '{"text":"not shown: the card carries it"}', now() - interval '40 minutes'),
		('example-solo', $1, 'owner_message', 'chat:U0PERSON1', jsonb_build_object('text', 'my key ' || $3::text || ' cd web &amp;&amp; x &lt;= 0', 'source', 'chat'), now() - interval '30 minutes'),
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
	// DG3 live check (2026-12-21): the chat app's escaping is undone; text from another door is
	// shown as typed, "&amp;" included.
	want := []string{"owner: Add a page &amp; more", "lead: Which page? [decided]", "owner: my key [masked] cd web && x <= 0", "lead: Spec ready [waits]", "factory: Status: spec"}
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

// T3, W11d and W11e: the channel lists the tenant's own messages once, masked, and a waiting
// promotion card for a production environment is marked, so the browser shows no buttons on it.
func TestBookChatTenantMessagesAndProductionCard(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	ro := readOnlyPool(t, db)
	q := bookdb.New(svc)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Ship it"})
	if err != nil {
		t.Fatal(err)
	}
	leak := "sk-ant-" + strings.Repeat("y", 30)
	prod, err := q.AddPromotion(ctx, bookdb.AddPromotionParams{Tenant: "example-solo", Environment: "prod", TaskID: task.ID, Revision: strings.Repeat("b", 40), Includes: []int64{task.ID}, Released: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO book.outbox (tenant, task_id, target, payload, idempotency_key, status) VALUES ('example-solo', NULL, 'chat', jsonb_build_object('kind', 'blocker_or_summary', 'text', 'Morning digest ' || $1::text || ' R&amp;D &lt;x&gt; by mcp-remote:U0PERSON1'), 'd1', 'sent')`, []any{leak}},
		{`INSERT INTO book.outbox (tenant, task_id, target, payload, idempotency_key, status) VALUES ('example-team', NULL, 'chat', '{"kind":"blocker_or_summary","text":"Other tenant"}', 'd2', 'sent')`, nil},
		{`INSERT INTO book.outbox (tenant, task_id, target, payload, idempotency_key, status) VALUES ('example-solo', NULL, 'chat', '{"kind":"blocker_or_summary","slot":"status","text":"a status line"}', 'd3', 'sent')`, nil},
		{`UPDATE book.tasks SET state = 'released' WHERE id = $1`, []any{task.ID}},
		{`INSERT INTO book.outbox (tenant, task_id, target, payload, idempotency_key, status) VALUES ('example-solo', $1, 'chat', jsonb_build_object('kind', 'decision_needed', 'version', $2::int, 'text', 'Before prod: #7 A &amp; B', 'buttons', '[{"action":"promote","label":"Promote"},{"action":"hold","label":"Hold"}]'::jsonb), 'p1', 'sent')`, []any{task.ID, prod.ID}},
	} {
		if _, err := svc.Exec(ctx, st.sql, st.args...); err != nil {
			t.Fatal(err)
		}
	}
	ten := config.Tenant{Name: "example-solo", Environments: []config.Environment{{Name: "pilot"}, {Name: "prod", Production: true}}}
	b := &readapi.Book{Pool: ro, Config: map[string]config.Tenant{"example-solo": ten}, Mask: mask.NewMasker()}
	ch, err := b.ChatChannel(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Messages) != 1 || ch.Messages[0].Text != "Morning digest [masked] R&D <x> by owner (door)" {
		// Review of #692: the browser showed the chat escaping ("&amp;") and raw door actor ids.
		t.Errorf("tenant messages %+v, want the digest once, masked, unescaped, without door ids", ch.Messages)
	}
	if len(ch.Threads) != 1 || !ch.Threads[0].Waiting {
		t.Errorf("threads %+v, want the released task waiting on its promotion", ch.Threads)
	}
	v, err := b.ChatThread(ctx, "example-solo", task.ID, time.Time{})
	if err != nil || len(v.Entries) != 1 || v.Entries[0].Card == nil {
		t.Fatalf("thread %+v, %v", v.Entries, err)
	}
	if v.Entries[0].Text != "Before prod: #7 A & B" {
		t.Errorf("card text %q, want the chat escaping undone", v.Entries[0].Text)
	}
	if c := v.Entries[0].Card; !c.Waiting || !c.Production {
		t.Errorf("the prod promotion card %+v, want waiting and production", c)
	}
	// Review of W11d: a superseded promotion's card kept its buttons on the released task.
	if _, err := svc.Exec(ctx, `UPDATE book.promotions SET state = 'superseded' WHERE id = $1`, prod.ID); err != nil {
		t.Fatal(err)
	}
	v, err = b.ChatThread(ctx, "example-solo", task.ID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if c := v.Entries[0].Card; c.Waiting || !c.Decided {
		t.Errorf("a superseded promotion card %+v, want decided, not waiting", c)
	}
}
