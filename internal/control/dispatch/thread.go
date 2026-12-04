package dispatch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// NewThread is the thread reference of a task that has none yet. An inbox tenant, and a
// github-only one that has no chat app, gets a new inbox thread. A chat app tenant gets its
// planning channel (design file 02-control, "Channels and messages"), or the owner's chat without
// one, with no message yet: the first card starts the thread there, and the chat adopter records it
// on the task, so the owner's replies find the task.
func NewThread(t config.Tenant) (string, error) {
	if t.Chat.Adapter == "inbox" || t.Chat.Adapter == "github-only" {
		var token [8]byte
		if _, err := rand.Read(token[:]); err != nil {
			return "", fmt.Errorf("conductor: %w", err)
		}
		return chatapi.InboxChannel + "/" + hex.EncodeToString(token[:]), nil
	}
	channel := t.Chat.Channels["planning"]
	if channel == "" {
		channel = t.People.Owner.Chat
	}
	if channel == "" {
		return "", fmt.Errorf("tenant %s has no chat.channels.planning or people.owner.chat", t.Name)
	}
	return channel + "/", nil
}

// cardThread is the thread for a card of the factory's own making on a task. A task added from the
// terminal or made from a health finding has none, so it gets one first (NewThread): a card that
// waits for a person must reach the chat, the inbox and the web chat even then (live round E7,
// 2026-12-04: a promotion card of a terminal task went nowhere).
func cardThread(ctx context.Context, q *bookdb.Queries, t config.Tenant, task bookdb.BookTask) (chatapi.MessageRef, error) {
	if task.ThreadRef.Valid {
		return ThreadOf(task)
	}
	ref, err := NewThread(t)
	if err != nil {
		return chatapi.MessageRef{}, err
	}
	n, err := q.GiveTaskThread(ctx, bookdb.GiveTaskThreadParams{
		ThreadRef: pgtype.Text{String: ref, Valid: true}, Tenant: t.Name, ID: task.ID,
	})
	if err != nil {
		return chatapi.MessageRef{}, fmt.Errorf("conductor: give task %d a thread: %w", task.ID, err)
	}
	if n == 0 { // a door gave it one meanwhile
		now, err := q.GetTask(ctx, task.ID)
		if err != nil {
			return chatapi.MessageRef{}, fmt.Errorf("conductor: task %d: %w", task.ID, err)
		}
		return ThreadOf(now)
	}
	task.ThreadRef = pgtype.Text{String: ref, Valid: true}
	return ThreadOf(task)
}
