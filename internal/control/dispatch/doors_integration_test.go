package dispatch_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/adapters/chat/fake"
	"github.com/ilyachakun/nightshift/internal/adapters/chat/inbox"
	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// TestInboxDoorsRunTheLeadDialogWithoutSlack is the T4 scenario of ADR 0006: an idea, Lead's
// question, the owner's reply, the spec card and Approve, all through the doors and the book.
func TestInboxDoorsRunTheLeadDialogWithoutSlack(t *testing.T) {
	r, _ := leadRig(t)
	ctx := t.Context()
	r.tenant.Repos = []string{"example/app"}
	r.tenant.Chat.Adapter = "inbox"
	r.c.Outbox = &outbox.Outbox{
		Pool: r.c.Pool, Mask: mask.NewMasker(),
		Senders: map[string]outbox.Sender{outbox.ChatTarget: outbox.ChatSender{"example-solo": inbox.New(r.c.Pool)}},
	}
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}

	task, err := d.AddIdea(ctx, r.tenant, "", "Add CSV export", "mcp")
	if err != nil {
		t.Fatal(err)
	}
	r.task = task
	r.advance() // idea -> grilling, a Lead job
	r.leadSays(`{"type":"question","understood":"The owner wants the change described in the task.","text":"Which columns?","options":[{"label":"All"},{"label":"Visible only"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"}}`)
	r.advance()
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}

	pending, err := d.Inbox(ctx, r.tenant)
	if err != nil || len(pending) != 1 || !strings.Contains(pending[0].Text, "Which columns?") {
		t.Fatalf("inbox: %+v %v", pending, err)
	}
	lines, _ := d.Status(ctx, r.tenant) // the rig holds two other open tasks
	var grilling bool
	for _, l := range lines {
		grilling = grilling || (l.ID == task.ID && l.State == "grilling")
	}
	if !grilling {
		t.Fatalf("status: %+v", lines)
	}

	if err := d.Reply(ctx, r.tenant, task.ID, "All columns", "mcp"); err != nil {
		t.Fatal(err)
	}
	if pending, _ := d.Inbox(ctx, r.tenant); len(pending) != 0 {
		t.Fatalf("an answered question is still pending: %+v", pending)
	}
	r.advance() // a second Lead job carries the answer
	r.leadSays(`{"type":"blocker_or_summary","text":"Spec is ready.","spec_ready":true,"understood":"The owner wants the change described in the task.","basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"spec":` + leadSpec + `}`)
	r.advance()
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	pending, _ = d.Inbox(ctx, r.tenant)
	if len(pending) != 1 || len(pending[0].Buttons) != 3 || pending[0].Version != int(r.task.Version) {
		t.Fatalf("spec card: %+v", pending)
	}

	if err := d.Approve(ctx, r.tenant, task.ID, 0, "cli"); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.State != string(flow.Queued) {
		t.Fatalf("approval left the task in %s", r.task.State)
	}
	events, _ := r.q.ListTaskEvents(ctx, taskID(task.ID))
	var moved bool
	for _, e := range events {
		moved = moved || (e.Kind == "task.moved" && e.Actor == "cli:U1")
	}
	if !moved {
		t.Fatal("the decision does not record its door")
	}
	if err := d.Approve(ctx, r.tenant, task.ID, 0, "cli"); err == nil {
		t.Fatal("approving a task that waits for nothing must fail")
	}
}

func TestDoorsRefuseAnotherTenantsTaskAndAMissingOwner(t *testing.T) {
	r, _ := leadRig(t)
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	other := r.tenant
	other.Name = "example-team"
	if err := d.Reply(t.Context(), other, r.task.ID, "hi", "cli"); err == nil {
		t.Fatal("a tenant answered another tenant's task")
	}
	noOwner := r.tenant
	noOwner.People.Owner.Chat = ""
	if _, err := d.AddIdea(t.Context(), noOwner, "", "x", "cli"); err == nil {
		t.Fatal("a tenant without an owner chat id got a task")
	}
	if _, err := d.AddIdea(t.Context(), r.tenant, "other-org/private", "x", "mcp"); err == nil {
		t.Fatal("an idea started a task in a repository the tenant does not have")
	}
	if _, err := d.AddIdea(t.Context(), r.tenant, "", "  ", "mcp"); err == nil {
		t.Fatal("an empty idea started a task")
	}
}

// Regression (live round 2026-11-29): an idea added through the MCP door on a chat app tenant sent
// its cards to channel "inbox". They go to the planning channel, and the first card's thread
// becomes the task's thread, so the next card and the owner's replies land there.
func TestDoorIdeaOnAChatTenantPostsInItsPlanningChannel(t *testing.T) {
	r, _ := leadRig(t)
	ctx := t.Context()
	r.tenant.Repos = []string{"example/app"}
	r.tenant.Chat = config.Adapter{Adapter: "chat-app", Channels: map[string]string{"planning": "C1"}}
	chat := fake.New()
	r.c.Outbox = &outbox.Outbox{
		Pool: r.c.Pool, Mask: mask.NewMasker(),
		Senders: map[string]outbox.Sender{outbox.ChatTarget: outbox.ChatSender{"example-solo": doors.AdoptThreads(chat, r.q, nil)}},
	}
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	task, err := d.AddIdea(ctx, r.tenant, "", "Add CSV export", "mcp")
	if err != nil {
		t.Fatal(err)
	}
	if task.ThreadRef.String != "C1/" {
		t.Fatalf("thread ref %q, want the planning channel", task.ThreadRef.String)
	}
	r.task = task
	r.advance()
	r.leadSays(`{"type":"question","understood":"The owner wants the change described in the task.","text":"Which columns?","options":[{"label":"All"},{"label":"Visible only"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"}}`)
	r.advance()
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	posted := chat.Posted()
	if len(posted) == 0 || posted[0].Thread.Channel != "C1" {
		t.Fatalf("cards: %+v", posted)
	}
	got, err := r.q.GetTaskByThread(ctx, bookdb.GetTaskByThreadParams{Tenant: "example-solo", ThreadRef: pgtype.Text{String: "C1/" + posted[0].Thread.ID, Valid: true}})
	if err != nil || got.ID != task.ID {
		t.Fatalf("the owner's reply in the card's thread finds task %d, %v; want %d", got.ID, err, task.ID)
	}
	// Regression (MCP door test 2026-11-29): the inbox of a chat app tenant was always empty.
	pending, err := d.Inbox(ctx, r.tenant)
	if err != nil || len(pending) != 1 || pending[0].TaskID != task.ID || !strings.Contains(pending[0].Text, "Which columns?") {
		t.Fatalf("inbox of a chat app tenant: %+v %v", pending, err)
	}
	if err := d.Reply(ctx, r.tenant, task.ID, "All columns", "mcp-remote"); err != nil {
		t.Fatal(err)
	}
	if pending, _ := d.Inbox(ctx, r.tenant); len(pending) != 0 {
		t.Fatalf("an answered question is still pending: %+v", pending)
	}
}

func TestPostingTheSameCardTwiceStoresItOnce(t *testing.T) {
	r, _ := leadRig(t)
	chat := inbox.New(r.c.Pool)
	card := chatapi.Card{Tenant: "example-solo", TaskID: itoa(r.task.ID), Version: 1, Kind: chatapi.CardQuestion, Text: "Which columns?"}
	for range 2 {
		if _, err := chat.Post(t.Context(), card); err != nil {
			t.Fatal(err)
		}
	}
	events, _ := r.q.ListTaskEvents(t.Context(), taskID(r.task.ID))
	n := 0
	for _, e := range events {
		if e.Kind == chatapi.InboxEventCard {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d stored cards, want 1", n)
	}
}

func TestARepeatedCardIsKeptAndARedeliveryIsNot(t *testing.T) {
	r, _ := leadRig(t)
	chat := inbox.New(r.c.Pool)
	card := chatapi.Card{Tenant: "example-solo", TaskID: itoa(r.task.ID), Version: 1, Kind: chatapi.CardBlocker, Text: "I could not answer this time."}
	for _, delivery := range []int64{10, 10, 11} {
		card.Delivery = delivery
		if _, err := chat.Post(t.Context(), card); err != nil {
			t.Fatal(err)
		}
	}
	events, _ := r.q.ListTaskEvents(t.Context(), taskID(r.task.ID))
	n := 0
	for _, e := range events {
		if e.Kind == chatapi.InboxEventCard {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d stored cards, want 2 (delivery 10 once, delivery 11 once)", n)
	}
}

func TestApprovalQueuesLeadTasksWithTheirSchedule(t *testing.T) {
	t.Run("single", func(t *testing.T) { r := approveScheduledTasks(t, false); checkSingleSchedule(t, r) })
	t.Run("multi", func(t *testing.T) { r := approveScheduledTasks(t, true); checkEligibleSibling(t, r) })
}
func approveScheduledTasks(t *testing.T, siblings bool) *rig {
	t.Helper()
	r, rec := leadRig(t)
	ctx := t.Context()
	due := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second).Add(123456 * time.Microsecond)
	tasks := `{"id":"T-1","title":"Add the export","not_before":"` + strings.ToLower(due.Format(time.RFC3339Nano)) + `","priority":-4.0}`
	if siblings {
		tasks += `,{"id":"T-2","title":"Prepare the data","priority":5}`
	}
	spec := strings.Replace(leadSpec, `{"id":"T-1","title":"Add the export"}`, tasks, 1)
	r.advance()
	r.leadSays(`{"type":"blocker_or_summary","text":"Spec is ready.","spec_ready":true,"understood":"The owner wants a scheduled export.","basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"spec":` + spec + `}`)
	r.advance()
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if card := rec.last().Text; !strings.Contains(card, due.Format(time.RFC3339Nano)) || !strings.Contains(card, "priority -4") {
		t.Fatalf("schedule missing from spec card: %s", card)
	}
	d := doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := d.Approve(ctx, r.tenant, r.task.ID, 0, "cli"); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	if r.task.State != "queued" || !r.task.NotBefore.Valid || !r.task.NotBefore.Time.Equal(due) || r.task.Priority != -4 {
		t.Fatalf("scheduled task %d: %s, %v, priority %d", r.task.ID, r.task.State, r.task.NotBefore, r.task.Priority)
	}
	return r
}

func checkSingleSchedule(t *testing.T, r *rig) {
	t.Helper()
	ctx := t.Context()
	events, err := r.q.ListTaskEvents(ctx, taskID(r.task.ID))
	if err != nil {
		t.Fatal(err)
	}
	scheduledCount := 0
	for _, e := range events {
		if e.Kind == "spec.expanded" {
			t.Fatal("single task marked as split: Verifier would lose the approved spec")
		}
		if e.Kind == "spec.scheduled" {
			scheduledCount++
		}
	}
	if scheduledCount != 1 {
		t.Fatalf("single task schedule recorded %d times", scheduledCount)
	}
}

func checkEligibleSibling(t *testing.T, r *rig) {
	t.Helper()
	ctx := t.Context()
	found := false
	for _, task := range r.siblings() {
		if task.Title != "Prepare the data" {
			continue
		}
		found = true
		checkExpansionMap(t, r, map[string]int64{"T-1": r.task.ID, "T-2": task.ID})
		if task.Priority != 5 || task.NotBefore.Valid {
			t.Fatalf("sibling priority %d, time %v", task.Priority, task.NotBefore)
		}
		if err := r.c.Advance(ctx, r.tenant, task); err != nil {
			t.Fatal(err)
		}
		moved, err := r.q.GetTask(ctx, task.ID)
		if err != nil || moved.State != "building" {
			t.Fatalf("eligible sibling: %s, %v", moved.State, err)
		}
	}
	if !found {
		t.Fatal("missing eligible sibling")
	}
}

// checkExpansionMap reads which book task each spec task became from the one spec.expanded event.
func checkExpansionMap(t *testing.T, r *rig, want map[string]int64) {
	t.Helper()
	events, err := r.q.ListTaskEvents(t.Context(), taskID(r.task.ID))
	if err != nil {
		t.Fatal(err)
	}
	var maps []map[string]int64
	for _, e := range events {
		if e.Kind != "spec.expanded" {
			continue
		}
		var p struct {
			Tasks map[string]int64 `json:"tasks"`
		}
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			t.Fatal(err)
		}
		maps = append(maps, p.Tasks)
	}
	if len(maps) != 1 || !reflect.DeepEqual(maps[0], want) {
		t.Fatalf("expansion maps %v, want one %v", maps, want)
	}
}

// ownerWords lists the owner messages a door recorded on the task, as "actor: text".
func (r *rig) ownerWords() []string {
	r.t.Helper()
	events, err := r.q.ListTaskEvents(r.t.Context(), taskID(r.task.ID))
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, e := range events {
		var p struct {
			Text string `json:"text"`
		}
		if e.Kind == "owner_message" && json.Unmarshal(e.Payload, &p) == nil {
			out = append(out, e.Actor+": "+p.Text)
		}
	}
	return out
}

// specCard runs Lead to a spec card and returns its version.
func (r *rig) specCard() int {
	r.t.Helper()
	r.advance()
	r.leadSays(`{"type":"blocker_or_summary","text":"Spec is ready.","spec_ready":true,"understood":"The owner wants the change described in the task.","basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"spec":` + leadSpec + `}`)
	r.advance()
	if r.task.State != string(flow.Spec) {
		r.t.Fatalf("no spec card, the task is in %s", r.task.State)
	}
	return int(r.task.Version)
}

// Regression (MCP door review 2026-11-29): a claude.ai agent could approve a spec but not send it
// back with the owner's note or reject it, which only the chat buttons did. The doors press Edit
// and Reject as the owner, with the chat button's checks, and keep the owner's words.
func TestTheDoorsEditAndRejectASpec(t *testing.T) {
	r, _ := leadRig(t)
	ctx := t.Context()
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	card := r.specCard()

	other := r.tenant
	other.Name = "example-team"
	for name, err := range map[string]error{
		"another tenant":   d.Edit(ctx, other, r.task.ID, card, "smaller", "mcp-remote"),
		"an empty note":    d.Edit(ctx, r.tenant, r.task.ID, card, "  ", "mcp-remote"),
		"an unread card":   d.Edit(ctx, r.tenant, r.task.ID, card+1, "smaller", "mcp-remote"),
		"a Revisit":        d.Revisit(ctx, r.tenant, r.task.ID, card, "smaller", "mcp-remote"),
		"a foreign reject": d.Reject(ctx, other, r.task.ID, card, "", "mcp-remote"),
	} {
		if !errors.Is(err, doors.ErrDoor) {
			t.Errorf("%s: %v", name, err)
		}
	}
	r.reload()
	if r.task.State != string(flow.Spec) || len(r.ownerWords()) != 0 {
		t.Fatalf("a refused call moved the task to %s or stored %q", r.task.State, r.ownerWords())
	}

	if err := d.Edit(ctx, r.tenant, r.task.ID, card, "Only the visible columns", "mcp-remote"); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.State != string(flow.Grilling) || !reflect.DeepEqual(r.ownerWords(), []string{"mcp-remote:U1: Only the visible columns"}) {
		t.Fatalf("Edit left the task in %s with %q", r.task.State, r.ownerWords())
	}
	before := r.leadJob().ID
	card = r.specCard() // the note wakes Lead, which drafts the spec again
	if r.leadJob().ID == before {
		t.Fatal("the owner's note did not start a Lead job")
	}

	if err := d.Reject(ctx, r.tenant, r.task.ID, card, "Done elsewhere", "mcp-remote"); err != nil {
		t.Fatal(err)
	}
	r.reload()
	words := r.ownerWords()
	if r.task.State != string(flow.Rejected) || words[len(words)-1] != "mcp-remote:U1: Done elsewhere" {
		t.Fatalf("Reject left the task in %s with %q", r.task.State, words)
	}
	if err := d.Reject(ctx, r.tenant, r.task.ID, 0, "", "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("a Reject of a rejected task: %v", err)
	}
}

// Plan item W11e: a tenant-level card (the morning digest) to an inbox tenant was an error of the
// adapter, so the outbox kept retrying it. It is delivered once and stays one outbox row, which
// the web UI's channel lists.
func TestATenantCardReachesAnInboxTenantOnce(t *testing.T) {
	r, _ := leadRig(t)
	ctx := t.Context()
	r.c.Outbox = &outbox.Outbox{
		Pool: r.c.Pool, Mask: mask.NewMasker(),
		Senders: map[string]outbox.Sender{outbox.ChatTarget: outbox.ChatSender{"example-solo": inbox.New(r.c.Pool)}},
	}
	card := []byte(`{"tenant":"example-solo","kind":"blocker_or_summary","text":"*Morning digest*"}`)
	for range 2 {
		if err := r.c.Outbox.Enqueue(ctx, r.q, "example-solo", 0, outbox.ChatTarget, "digest:example-solo:2026-12-04", card); err != nil {
			t.Fatal(err)
		}
		if _, err := r.c.Outbox.Flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := r.q.ListTenantChatCards(ctx, bookdb.ListTenantChatCardsParams{Tenant: "example-solo", MaxRows: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("tenant cards %d (%v), want 1", len(rows), err)
	}
	var status string
	if err := r.c.Pool.QueryRow(ctx, `SELECT status FROM book.outbox WHERE id = $1`, rows[0].ID).Scan(&status); err != nil || status != "sent" {
		t.Fatalf("the digest is %q (%v), want sent", status, err)
	}
}
