package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// statusStep is one line of a task's status message, in English and Russian, and the states in
// which the task is at that step.
type statusStep struct {
	en, ru string
	states []flow.State
}

// statusSteps are the steps from Approve to the merge (owner, 2026-11-29: after Approve the
// thread was silent until the pull request).
var statusSteps = []statusStep{
	{"Spec approved, waiting for a free slot", "Спека одобрена, ждёт очереди", []flow.State{flow.Queued, flow.Blocked}},
	{"Builder writes the code", "Builder пишет код", []flow.State{flow.Building}},
	{"CI checks", "Проверки CI", []flow.State{flow.Checks}},
	{"Review and acceptance", "Ревью и приёмка", []flow.State{flow.Review, flow.Preview, flow.Acceptance}},
	{"Waiting for a person's Approve", "Ждёт Approve человека", []flow.State{flow.HumanReview}},
	{"Merge", "Мерж", []flow.State{flow.Ready, flow.Merging, flow.HandedOff}},
	{"Merged", "Смержено", []flow.State{flow.Released, flow.MergedByTeam}},
}

// stepOf is the index of the task's step, or -1 for a state the status message does not show.
func stepOf(s flow.State) int {
	for i, st := range statusSteps {
		if slices.Contains(st.states, s) {
			return i
		}
	}
	return -1
}

// statusText renders the status message: done steps, the current one with the time it started,
// and the ones still ahead.
// A paused status marks the step as waiting for the owner's decision: the task escalated there.
func statusText(taskID int64, step int, since time.Time, ru, paused bool) string {
	var b strings.Builder
	if ru {
		fmt.Fprintf(&b, "*Статус задачи #%d*\n", taskID)
	} else {
		fmt.Fprintf(&b, "*Status of task #%d*\n", taskID)
	}
	for i, st := range statusSteps {
		line := st.en
		if ru {
			line = st.ru
		}
		at := ""
		if !since.IsZero() {
			at = since.Format("15:04")
		}
		switch {
		case i == step && paused:
			b.WriteString(pausedLine(line, at, ru))
		case i < step || i == len(statusSteps)-1 && i == step:
			b.WriteString("✓ " + line)
		case i == step:
			b.WriteString("✱ *" + line + "*")
			if !since.IsZero() {
				if ru {
					b.WriteString(" (с " + since.Format("15:04") + ")")
				} else {
					b.WriteString(" (since " + since.Format("15:04") + ")")
				}
			}
		default:
			b.WriteString("○ " + line)
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// pausedLine is the step where an escalated task waits for the owner's decision.
func pausedLine(step, at string, ru bool) string {
	if ru {
		return "⏸ *Ждёт вашего решения* (шаг «" + step + "», с " + at + ")"
	}
	return "⏸ *Waits for your decision* (at \"" + step + "\", since " + at + ")"
}

// showStatus queues the task's status message for its current state, once per task version, into
// its chat thread; the chat edits one message in place (Card.Slot). Best effort: a failure logs.
func (c *Conductor) showStatus(ctx context.Context, t config.Tenant, task bookdb.BookTask) {
	c.showStatusFrom(ctx, t, task, "")
}

// showStatusFrom is showStatus for a task that may have escalated from the state from: the status
// then shows that step as waiting for the owner (owner, 2026-11-29: an escalated task still read
// "Builder writes the code").
func (c *Conductor) showStatusFrom(ctx context.Context, t config.Tenant, task bookdb.BookTask, from flow.State) {
	step, paused := stepOf(flow.State(task.State)), false
	if flow.State(task.State) == flow.Escalated {
		step, paused = stepOf(from), true
	}
	if step < 0 || c.Outbox == nil {
		return
	}
	ref, err := ThreadOf(task)
	if err != nil {
		return
	}
	q := bookdb.New(c.Pool)
	key := fmt.Sprintf("status:%d:%d", task.ID, task.Version)
	if queued, err := q.OutboxKeyQueued(ctx, key); err != nil || queued {
		return
	}
	since := task.UpdatedAt.Time
	if loc, lerr := time.LoadLocation(t.Schedule.Timezone); lerr == nil && t.Schedule.Timezone != "" {
		since = since.In(loc)
	} else {
		since = since.UTC()
	}
	text := statusText(task.ID, step, since, c.russian(ctx, task), paused)
	card, err := json.Marshal(chatapi.Card{
		Tenant: task.Tenant, TaskID: strconv.FormatInt(task.ID, 10), Version: int(task.Version),
		Kind: chatapi.CardBlocker, Text: text, Thread: ref, Slot: fmt.Sprintf("status:%d", task.ID),
	})
	if err != nil {
		return
	}
	if err := c.Outbox.Enqueue(ctx, q, task.Tenant, task.ID, outbox.ChatTarget, key, card); err != nil {
		c.log().WarnContext(ctx, "status message not queued", "task", task.ID, "error", err)
	}
}

// stallCheckTimeout bounds the stall check, which runs after a step that may have used up its own
// deadline.
const stallCheckTimeout = 5 * time.Second

// stallAfter is how long a task may sit in one working step before its thread hears of it once.
const stallAfter = 45 * time.Minute

// tellStalled queues one note in the task's thread when the task has not moved for stallAfter in
// a step an agent or a preview works on (owner, 2026-11-29: a task sat in building for 20 minutes
// after Builder finished, and nobody knew). A step that waits for a person, a free slot, the team
// or the end of quiet hours is not a stall.
func (c *Conductor) tellStalled(ctx context.Context, task bookdb.BookTask) {
	step := stepOf(flow.State(task.State))
	if step < 0 || !flow.State(task.State).TakesSlot() || c.Outbox == nil {
		return
	}
	if !task.UpdatedAt.Valid || c.now().Sub(task.UpdatedAt.Time) < stallAfter {
		return
	}
	// Live on 2026-11-29: the note went out in the tick that escalated the task, beside the
	// "Decision needed" card. Only a task that this tick left where it was has stalled.
	cur, err := bookdb.New(c.Pool).GetTask(ctx, task.ID)
	if err != nil {
		c.log().WarnContext(ctx, "stall check: task not read", "task", task.ID, "error", err)
		return
	}
	if cur.Version != task.Version {
		return
	}
	key := fmt.Sprintf("stalled:%d:%d", task.ID, task.Version)
	if queued, err := bookdb.New(c.Pool).OutboxKeyQueued(ctx, key); err != nil || queued {
		return
	}
	text := fmt.Sprintf("Task #%d has not moved for %d minutes at step \"%s\". The factory keeps trying; you can wait, or cancel the task.", task.ID, int(stallAfter.Minutes()), statusSteps[step].en)
	if c.russian(ctx, task) {
		text = fmt.Sprintf("Задача #%d не двигается %d минут на шаге «%s». Фабрика продолжает попытки; можно подождать или отменить задачу.", task.ID, int(stallAfter.Minutes()), statusSteps[step].ru)
	}
	if err := c.threadNote(ctx, task, text, key); err != nil {
		c.log().WarnContext(ctx, "stall note not queued; the next tick tries again", "task", task.ID, "error", err)
	}
}
