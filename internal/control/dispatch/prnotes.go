package dispatch

import (
	"context"
	"fmt"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// tellPROpened posts the pull request link in the task's thread once, so the owner can follow the
// work from the chat (owner, 2026-11-29). The conductor calls it on every tick of a task with a
// pull request, so a note lost to an error is queued on a later tick; the key makes it once.
func (c *Conductor) tellPROpened(ctx context.Context, task bookdb.BookTask) {
	n := prNumber(task)
	if n == 0 || c.Outbox == nil || !task.ThreadRef.Valid {
		return
	}
	key := fmt.Sprintf("pr-opened:%d:%d", task.ID, n)
	if queued, err := bookdb.New(c.Pool).OutboxKeyQueued(ctx, key); err != nil || queued {
		return
	}
	link := ""
	if st, err := c.Forge.PRState(ctx, codehost.PRRef{Repo: task.Repo, Number: n}); err != nil {
		c.log().WarnContext(ctx, "pull request link not read; the note goes without it", "task", task.ID, "error", err)
	} else if st.URL != "" {
		link = ": " + st.URL
	}
	text := fmt.Sprintf("Builder opened pull request #%d%s. I write here when it is merged.", n, link)
	if c.russian(ctx, task) {
		text = fmt.Sprintf("Builder открыл pull request #%d%s. Напишу здесь, когда он будет смержен.", n, link)
	}
	if err := c.threadNote(ctx, task, text, key); err != nil {
		c.log().WarnContext(ctx, "thread note not queued; the next tick tries again", "task", task.ID, "error", err)
	}
}

// tellMerged queues the done line in the task's thread. Callers run it before the move that ends
// the task, and return its error, so the line is not lost; the key makes a repeat send nothing.
func (c *Conductor) tellMerged(ctx context.Context, task bookdb.BookTask) error {
	n := prNumber(task)
	text := fmt.Sprintf("Done: pull request #%d is merged.", n)
	if c.russian(ctx, task) {
		text = fmt.Sprintf("Готово: pull request #%d смержен.", n)
	}
	return c.threadNote(ctx, task, text, fmt.Sprintf("merged:%d:%d", task.ID, n))
}

// threadNote queues one plain card in the task's thread under a fixed key. A task without a thread
// or a conductor without an outbox has nowhere to say it, which is not an error.
func (c *Conductor) threadNote(ctx context.Context, task bookdb.BookTask, text, key string) error {
	ref, err := ThreadOf(task)
	if err != nil || c.Outbox == nil {
		return nil //nolint:nilerr // no thread, nowhere to say it
	}
	if err := c.postCard(ctx, bookdb.New(c.Pool), task, chatapi.CardBlocker, text, nil, ref, key); err != nil {
		return fmt.Errorf("conductor: thread note: %w", err)
	}
	return nil
}
