package dispatch

import (
	"context"
	"fmt"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// tellPROpened posts the pull request link in the task's thread once, when Builder's first patch
// opened it, so the owner can follow the work from the chat. Best effort: a failure only logs.
func (c *Conductor) tellPROpened(ctx context.Context, task bookdb.BookTask, ref codehost.PRRef) {
	url := ""
	if st, err := c.Forge.PRState(ctx, ref); err == nil {
		url = st.URL
	}
	text := fmt.Sprintf("Builder opened pull request #%d. Checks and review run now; I write here when it is merged.", ref.Number)
	if c.russian(ctx, task) {
		text = fmt.Sprintf("Builder открыл pull request #%d. Сейчас идут проверки и ревью; напишу здесь, когда он будет смержен.", ref.Number)
	}
	if url != "" {
		text += " " + url
	}
	c.threadNote(ctx, task, text, fmt.Sprintf("pr-opened:%d:%d", task.ID, ref.Number))
}

// tellMerged posts the result in the task's thread once the train merged the pull request (and ran
// the release, when the repository has one).
func (c *Conductor) tellMerged(ctx context.Context, task bookdb.BookTask) {
	n := prNumber(task)
	text := fmt.Sprintf("Done: pull request #%d is merged. Task #%d is closed.", n, task.ID)
	if c.russian(ctx, task) {
		text = fmt.Sprintf("Готово: pull request #%d смержен. Задача #%d закрыта.", n, task.ID)
	}
	c.threadNote(ctx, task, text, fmt.Sprintf("merged:%d:%d", task.ID, n))
}

// threadNote queues one plain card in the task's thread under a fixed key, so a repeat sends nothing.
func (c *Conductor) threadNote(ctx context.Context, task bookdb.BookTask, text, key string) {
	ref, err := ThreadOf(task)
	if err != nil || c.Outbox == nil {
		return
	}
	if err := c.postCard(ctx, bookdb.New(c.Pool), task, chatapi.CardBlocker, text, nil, ref, key); err != nil {
		c.log().WarnContext(ctx, "thread note not queued", "task", task.ID, "key", key, "error", err)
	}
}
