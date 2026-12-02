package doors

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// ThreadStore reads and records a task's thread; *bookdb.Queries implements it.
type ThreadStore interface {
	GetTask(ctx context.Context, id int64) (bookdb.BookTask, error)
	AdoptTaskThread(ctx context.Context, arg bookdb.AdoptTaskThreadParams) (int64, error)
}

// AdoptThreads wraps a chat adapter so that a card posted without a thread, the first card of a
// task added through a door (IdeaThread), makes the thread it started the task's thread. Later
// cards then go into that thread, and the owner's replies there reach the task. A card queued
// before the first one was sent (quiet hours, one flush of several) is posted into the thread the
// task holds by the time it goes out.
func AdoptThreads(chat chatapi.Chat, store ThreadStore, log *slog.Logger) chatapi.Chat {
	if log == nil {
		log = slog.Default()
	}
	return adopter{Chat: chat, store: store, log: log}
}

type adopter struct {
	chatapi.Chat
	store ThreadStore
	log   *slog.Logger
}

// Settle passes a settled click on to the adapter, when it can change a posted card.
func (a adopter) Settle(ctx context.Context, s chatapi.Settle) error {
	if st, ok := a.Chat.(chatapi.Settler); ok {
		return st.Settle(ctx, s)
	}
	return nil
}

func (a adopter) Post(ctx context.Context, c chatapi.Card) (chatapi.MessageRef, error) {
	if c.Thread.ID != "" || c.TaskID == "" { // in a thread already, or a message of no task such as the digest
		return a.Chat.Post(ctx, c)
	}
	id, err := strconv.ParseInt(c.TaskID, 10, 64)
	if err != nil {
		return a.Chat.Post(ctx, c)
	}
	task, err := a.store.GetTask(ctx, id)
	if err != nil {
		return chatapi.MessageRef{}, fmt.Errorf("chat: read the thread of task %d: %w", id, err) // retried by the outbox
	}
	if ch, ts, ok := strings.Cut(task.ThreadRef.String, "/"); ok && ch != "" && ts != "" {
		c.Thread = chatapi.MessageRef{Channel: ch, ID: ts} // an earlier card started the thread
		return a.Chat.Post(ctx, c)
	}
	ref, err := a.Chat.Post(ctx, c)
	if err != nil || ref.ID == "" || ref.Channel == "" {
		return ref, err
	}
	// The card is out: a failure here is logged, not returned, so the outbox does not post it
	// again. The task keeps its channel-only reference: its next card starts a thread again, and a
	// reply in this card's thread starts a new task.
	if _, err := a.store.AdoptTaskThread(ctx, bookdb.AdoptTaskThreadParams{
		ThreadRef: pgtype.Text{String: ref.Channel + "/" + ref.ID, Valid: true},
		Tenant:    c.Tenant, ID: id,
		Pending: pgtype.Text{String: c.Thread.Channel + "/", Valid: true},
	}); err != nil {
		a.log.WarnContext(ctx, "chat thread not recorded on its task", "tenant", c.Tenant, "task", id, "error", err)
	}
	return ref, nil
}
