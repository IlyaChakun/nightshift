package doors

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// Live on 2026-11-29: a door's task holds only its channel ("C1/") until a card starts its
// thread, and the answer to a click went to the channel instead of under the clicked card. A
// Cancel from a door also left the status message at the step the task had reached.
func TestADoorTaskAnswersUnderTheClickedCardAndEndsItsStatus(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	tenant := config.Tenant{Name: "example-solo"}
	tenant.People.Owner.Chat = "U1"
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: tenant.Name, Repo: "example/app", Title: "Door task", ThreadRef: pgtype.Text{String: "C1/", Valid: true}})
	if err != nil {
		t.Fatal(err)
	}
	m := &flow.Mover{Pool: pool}
	for _, e := range []flow.Event{flow.LeadStarted, flow.DocsDrafted, flow.DocLoopPassed} {
		if task, err = m.Apply(ctx, flow.Move{TaskID: task.ID, Event: e, Actor: "system", Profile: flow.Solo}); err != nil {
			t.Fatal(err)
		}
	}
	ob := &outbox.Outbox{Pool: pool, Mask: mask.NewMasker()}
	in := &Inbox{Pool: pool, Outbox: ob, Mover: m}
	click := chatapi.ChatEvent{
		Kind: chatapi.ChatButton, User: "U1", Action: "approve", TaskID: strconv.FormatInt(task.ID, 10),
		CardVersion: int(task.Version), Thread: chatapi.MessageRef{Channel: "C1", ID: "5.0"}, MessageID: "5.0",
	}
	if err := in.button(ctx, tenant, click); err != nil {
		t.Fatal(err)
	}
	answer := cardsKeyed(t, pool, task.ID, "button:%")
	if len(answer) != 1 || answer[0].Thread != (chatapi.MessageRef{Channel: "C1", ID: "5.0"}) {
		t.Fatalf("answers to the click %+v, want one under the clicked card", answer)
	}
	d := &Doors{Pool: pool, Outbox: ob, Mover: m}
	if err := d.Cancel(ctx, tenant, task.ID, "mcp-remote"); err != nil {
		t.Fatal(err)
	}
	status := cardsKeyed(t, pool, task.ID, "status:%")
	if len(status) == 0 || !strings.Contains(status[len(status)-1].Text, "✕ *Canceled*") {
		t.Fatalf("status cards after a Cancel %+v, want the last to say canceled", status)
	}
}

func cardsKeyed(t *testing.T, pool *pgxpool.Pool, id int64, like string) []chatapi.Card {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT payload FROM book.outbox WHERE task_id = $1 AND idempotency_key LIKE $2 ORDER BY id`, id, like)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var cards []chatapi.Card
	for rows.Next() {
		var raw []byte
		var c chatapi.Card
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatalf("outbox card %s: %v", raw, err)
		}
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return cards
}

// DG4 review (2026-12-21): a task started in chat kept the chat app's escaping in its title, so
// web Chat listed it as "cd web &amp;&amp; npm ci". The title is plain text, as from every door.
func TestATaskFromChatHasAPlainTitle(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	in := &Inbox{Pool: pool, Outbox: &outbox.Outbox{Pool: pool, Mask: mask.NewMasker()}}
	tenant := config.Tenant{Name: "example-solo", Repos: []string{"github.com/example-owner/example-solo"}}
	ev := chatapi.ChatEvent{Kind: chatapi.ChatMessage, User: "U1", Text: "cd web &amp;&amp; npm ci &lt;fast&gt;", Thread: chatapi.MessageRef{Channel: "C1", ID: "7.0"}}
	task, kind, err := in.taskFor(ctx, bookdb.New(pool), tenant, ev)
	if err != nil || kind != "task_created" {
		t.Fatalf("taskFor: %v, %q", err, kind)
	}
	if task.Title != "cd web && npm ci <fast>" {
		t.Errorf("title %q, want the chat escaping undone", task.Title)
	}
}
