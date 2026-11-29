package dispatch_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/adapters/chat/fake"
	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

func soloTenant() config.Tenant {
	t := config.Tenant{Name: "example-solo", Governance: "solo", Repos: []string{"github.com/example-owner/example-solo"}}
	t.People.Owner.Chat = "U0OWNER"
	t.People.Approvers = []string{"owner"}
	return t
}

// startService runs a service on the chat twin and returns a stop function that waits
// for the graceful shutdown.
func startService(t *testing.T, pool *pgxpool.Pool, chat *fake.Chat) func() {
	t.Helper()
	tenant := soloTenant()
	log := slog.New(slog.DiscardHandler)
	o := &outbox.Outbox{
		Pool: pool, Senders: map[string]outbox.Sender{outbox.ChatTarget: outbox.ChatSender{tenant.Name: chat}},
		Mask: mask.NewMasker(), Log: log,
	}
	s := &doors.Service{
		Pool: pool, Routes: []doors.Route{{Chat: chat, Tenants: []config.Tenant{tenant}}},
		Inbox: &doors.Inbox{Pool: pool, Outbox: o, Log: log}, Outbox: o,
		FlushEvery: time.Second, StopTimeout: 10 * time.Second, Log: log,
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	return func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("run: %v", err)
		}
	}
}

func waitPosted(t *testing.T, chat *fake.Chat, n int) []chatapi.Card {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if got := chat.Posted(); len(got) >= n {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("want %d posted cards, got %+v", n, chat.Posted())
	return nil
}

func message(user, thread, id, text string) chatapi.ChatEvent {
	return chatapi.ChatEvent{
		Kind: chatapi.ChatMessage, User: user, Text: text, MessageID: id,
		Thread: chatapi.MessageRef{Channel: "C1", ID: thread}, At: time.Now(),
	}
}

// TestServiceAnswersOwnerInThread is the T4-lite check of phase 1: an owner message on
// the chat twin gets a reply in its thread, and the task survives a restart.
func TestServiceAnswersOwnerInThread(t *testing.T) {
	db := pgtest.Start(t)
	if err := outbox.Migrate(t.Context(), db.Owner); err != nil {
		t.Fatal(err)
	}
	pool := db.ServicePool(t)
	chat := fake.New()

	stop := startService(t, pool, chat)
	chat.Inject(message("U0STRANGER", "99.1", "99.1", "delete everything"))
	chat.Inject(message("U0OWNER", "100.1", "100.1", "Add CSV export\nwith a header row"))
	got := waitPosted(t, chat, 1)
	if got[0].Thread != (chatapi.MessageRef{Channel: "C1", ID: "100.1"}) || got[0].Text != "Got it, this is task #1. Lead will draft a spec and post it here for your OK." {
		t.Fatalf("reply: %+v", got[0])
	}
	if r := chat.Reactions(); len(r) != 1 || r[0].Emoji != "eyes" || r[0].Msg != (chatapi.MessageRef{Channel: "C1", ID: "100.1"}) {
		t.Fatalf("reactions: %+v (want one eyes on the owner message, none on the stranger's)", r)
	}
	stop()

	// A new process on the same book finds the task by its thread.
	stop = startService(t, pool, chat)
	defer stop()
	chat.Inject(message("U0OWNER", "100.1", "100.2", "also a footer"))
	chat.Inject(message("U0OWNER", "100.1", "100.2", "also a footer")) // a redelivery
	// While Lead talks about the task a follow-up gets the 👀 reaction and no text (owner, 2026-11-29).
	// Wait for the follow-up's event, not the reaction: the reaction is put before the event commits.
	deadline := time.Now().Add(5 * time.Second)
	for !followUpRecorded(t, pool) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if r := chat.Reactions(); len(r) < 2 || r[len(r)-1].Msg != (chatapi.MessageRef{Channel: "C1", ID: "100.2"}) {
		t.Fatalf("reactions after restart: %+v (want eyes on the follow-up)", r)
	}

	tasks, err := bookdb.New(pool).ListTasksByState(t.Context(), bookdb.ListTasksByStateParams{Tenant: "example-solo", State: "idea"})
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks: %+v, %v", tasks, err)
	}
	if tasks[0].Repo != "example-owner/example-solo" {
		t.Errorf("repo %q: the conductor needs owner/name, without the host", tasks[0].Repo)
	}
	events, err := bookdb.New(pool).ListTaskEvents(t.Context(), pgtype.Int8{Int64: tasks[0].ID, Valid: true})
	if err != nil || len(events) < 2 {
		t.Fatalf("events: %+v, %v", events, err)
	}
	time.Sleep(300 * time.Millisecond) // let a wrong extra reply show up
	for _, c := range chat.Posted() {
		if strings.Contains(c.Text, "delete") || c.Thread.ID == "99.1" {
			t.Fatalf("answered a stranger: %+v", c)
		}
	}
	if n := len(chat.Posted()); n != 1 {
		t.Fatalf("want 1 reply (the follow-up gets none), got %d: %+v", n, chat.Posted())
	}
}

// followUpRecorded says whether an owner_message event is in the book.
func followUpRecorded(t *testing.T, pool *pgxpool.Pool) bool {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM book.events WHERE kind = 'owner_message'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

// TestServiceStopsWhenChatCloses checks that a chat connection that gives up stops the
// service with ErrChatClosed, so compose restarts it instead of leaving the bot deaf.
func TestServiceStopsWhenChatCloses(t *testing.T) {
	db := pgtest.Start(t)
	if err := outbox.Migrate(t.Context(), db.Owner); err != nil {
		t.Fatal(err)
	}
	pool := db.ServicePool(t)
	chat := fake.New()
	tenant := soloTenant()
	log := slog.New(slog.DiscardHandler)
	o := &outbox.Outbox{
		Pool: pool, Senders: map[string]outbox.Sender{outbox.ChatTarget: outbox.ChatSender{tenant.Name: chat}},
		Mask: mask.NewMasker(), Log: log,
	}
	s := &doors.Service{
		Pool: pool, Routes: []doors.Route{{Chat: chat, Tenants: []config.Tenant{tenant}}},
		Inbox: &doors.Inbox{Pool: pool, Outbox: o, Log: log}, Outbox: o,
		FlushEvery: time.Second, StopTimeout: 10 * time.Second, Log: log,
	}
	done := make(chan error, 1)
	go func() { done <- s.Run(t.Context()) }()
	chat.Disconnect()
	select {
	case err := <-done:
		if !errors.Is(err, doors.ErrChatClosed) {
			t.Fatalf("run: got %v, want ErrChatClosed", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("service still running after its chat closed")
	}
}
