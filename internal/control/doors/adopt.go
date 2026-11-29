package doors

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// ThreadStore records a thread on a task; *bookdb.Queries implements it.
type ThreadStore interface {
	AdoptTaskThread(ctx context.Context, arg bookdb.AdoptTaskThreadParams) (int64, error)
}

// AdoptThreads wraps a chat adapter so that a card posted without a thread, the first card of a
// task added through a door (IdeaThread), makes the thread it started the task's thread. Later
// cards then go into that thread, and the owner's replies there reach the task.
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

func (a adopter) Post(ctx context.Context, c chatapi.Card) (chatapi.MessageRef, error) {
	ref, err := a.Chat.Post(ctx, c)
	if err != nil || c.Thread.ID != "" || ref.ID == "" || ref.Channel == "" {
		return ref, err
	}
	if c.TaskID == "" {
		return ref, nil // a message of no task, such as the digest, starts no task thread
	}
	id, err := strconv.ParseInt(c.TaskID, 10, 64)
	if err != nil {
		a.log.WarnContext(ctx, "chat thread not recorded: bad task id", "tenant", c.Tenant, "task", c.TaskID)
		return ref, nil //nolint:nilerr // the card is out; failing would post it again
	}
	// The card is out: a failure here is logged, not returned, so the outbox does not post it
	// again. The task keeps its channel-only reference and later cards still reach the channel.
	if _, err := a.store.AdoptTaskThread(ctx, bookdb.AdoptTaskThreadParams{
		ThreadRef: pgtype.Text{String: ref.Channel + "/" + ref.ID, Valid: true},
		Tenant:    c.Tenant, ID: id,
		Pending: pgtype.Text{String: c.Thread.Channel + "/", Valid: true},
	}); err != nil {
		a.log.WarnContext(ctx, "chat thread not recorded on its task", "tenant", c.Tenant, "task", id, "error", err)
	}
	return ref, nil
}
