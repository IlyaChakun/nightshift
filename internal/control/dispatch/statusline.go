package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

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

// statusMark is how the current step of a status message reads.
type statusMark int

const (
	markWorking statusMark = iota // ✱ the factory works on it
	markPaused                    // ⏸ it waits for the owner's decision
	markManual                    // ⚠ the change is merged, but its release failed and needs a hand
)

// statusText renders the status message: done steps, the current one with the time it started,
// and the ones still ahead.
// human says whether the step "Waiting for a person's Approve" shows: a task that went past it
// without a person's review leaves it out (live on 2026-11-29: a factory-merged task ticked it).
func statusText(taskID int64, step int, since time.Time, ru bool, mark statusMark, human bool) string {
	var b strings.Builder
	b.WriteString(statusHead(taskID, ru))
	at := ""
	if !since.IsZero() {
		at = clock(since)
	}
	for i, st := range statusSteps {
		if !human && st.states[0] == flow.HumanReview {
			continue
		}
		line := st.en
		if ru {
			line = st.ru
		}
		b.WriteString(stepLine(i, step, line, at, ru, mark))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// stepLine is one step of the status message: i is the step, step the task's current one.
func stepLine(i, step int, line, at string, ru bool, mark statusMark) string {
	switch {
	case i == step && mark == markPaused:
		return pausedLine(line, at, ru)
	case i == step && mark == markManual:
		return manualLine(line, at, ru)
	case i < step || i == len(statusSteps)-1 && i == step:
		return "✓ " + line
	case i == step && at == "":
		return "✱ *" + line + "*"
	case i == step && ru:
		return "✱ *" + line + "* (с " + at + ")"
	case i == step:
		return "✱ *" + line + "* (since " + at + ")"
	}
	return "○ " + line
}

func statusHead(taskID int64, ru bool) string {
	if ru {
		return fmt.Sprintf("*Статус задачи #%d*\n", taskID)
	}
	return fmt.Sprintf("*Status of task #%d*\n", taskID)
}

// pausedLine is the step where an escalated task waits for the owner's decision.
func pausedLine(step, at string, ru bool) string {
	if ru {
		return "⏸ *Ждёт вашего решения* (шаг «" + step + "», с " + at + ")"
	}
	return "⏸ *Waits for your decision* (at \"" + step + "\", since " + at + ")"
}

// manualLine is the step of a merged change whose release failed with nothing to roll back to:
// no button helps, a person fixes it by hand.
func manualLine(step, at string, ru bool) string {
	if ru {
		return "⚠ *Смержено, но релиз не прошёл: нужна ручная правка* (шаг «" + step + "», с " + at + ")"
	}
	return "⚠ *Merged, but the release failed: it needs a manual fix* (at \"" + step + "\", since " + at + ")"
}

// closedText is the last status of an approved task that left the steps: canceled, or sent back
// to Lead for the spec.
func closedText(taskID int64, state flow.State, since time.Time, ru bool) string {
	at := clock(since)
	line := map[bool]map[flow.State]string{
		false: {flow.Canceled: "✕ *Canceled* (" + at + ")", flow.Grilling: "↩ *Back with Lead for the spec* (since " + at + ")"},
		true:  {flow.Canceled: "✕ *Отменена* (" + at + ")", flow.Grilling: "↩ *Спека снова у Lead* (с " + at + ")"},
	}[ru][state]
	return statusHead(taskID, ru) + line
}

// showStatus queues the task's status message for its current state, once per task version, into
// its chat thread; the chat edits one message in place (Card.Slot). Best effort: a failure logs.
func (c *Conductor) showStatus(ctx context.Context, t config.Tenant, task bookdb.BookTask) {
	c.showStatusFrom(ctx, bookdb.New(c.Pool), t, task, escalation{})
}

// ShowStatus is showStatus for a move made outside the conductor, such as the owner's Cancel in
// chat or a door: the status message then says the task ended.
func ShowStatus(ctx context.Context, pool *pgxpool.Pool, ob *outbox.Outbox, t config.Tenant, task bookdb.BookTask) {
	c := &Conductor{Pool: pool, Outbox: ob, ChatLanguage: t.Language.Chat}
	c.showStatus(ctx, t, task)
}

// showStatusFrom is showStatus for a task that may have escalated as esc says: the status then
// shows the step it escalated from as waiting for the owner (owner, 2026-11-29: an escalated task
// still read "Builder writes the code"). It queues with q, so the status goes with q's
// transaction when there is one.
func (c *Conductor) showStatusFrom(ctx context.Context, q *bookdb.Queries, t config.Tenant, task bookdb.BookTask, esc escalation) {
	state := flow.State(task.State)
	step, mark := statusPlace(state, esc)
	closed := step < 0 && (state == flow.Canceled || state == flow.Grilling)
	if step < 0 && !closed || c.Outbox == nil {
		return
	}
	ref, err := ThreadOf(task)
	if err != nil {
		return
	}
	approved, reviewed := statusHistory(ctx, q, task)
	if closed && !approved {
		return // a task that never left the spec has no status message to close
	}
	key := fmt.Sprintf("status:%d:%d", task.ID, task.Version)
	if queued, err := q.OutboxKeyQueued(ctx, key); err != nil || queued {
		return
	}
	since := localTime(t, task.UpdatedAt.Time)
	ru := c.russian(ctx, task)
	text := statusText(task.ID, step, since, ru, mark, reviewed || step <= stepOf(flow.HumanReview))
	if step == len(statusSteps)-1 {
		text += waitLine(waitingEnv(ctx, q, task), since, ru)
	}
	if closed {
		text = closedText(task.ID, state, since, ru)
	}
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

// showStatusWait queues the status message of a merged task again when a person's Promote changed
// what its revision waits for: the message then ends with the new wait, or at "Merged" when
// nothing waits any more (live check of 2026-12-04: it read "✓ Merged" while the revision waited
// for local). The first wait after the merge is in the message the merge queues (showStatusFrom).
// key tells each requeue apart; the chat edits the same message.
func (c *Conductor) showStatusWait(ctx context.Context, q *bookdb.Queries, t config.Tenant, task bookdb.BookTask, key string) error {
	step := stepOf(flow.State(task.State))
	if step != len(statusSteps)-1 || c.Outbox == nil {
		return nil // only a merged task's message has a deploy to wait for
	}
	// Only a task that has a status message gets it changed: a task without a thread (one added from
	// the terminal) has its promotion card in the owner's chat, and no status there.
	shown, err := q.OutboxKeyQueued(ctx, fmt.Sprintf("status:%d:%d", task.ID, task.Version))
	if err != nil {
		return fmt.Errorf("conductor: status message: %w", err)
	}
	if !shown {
		return nil
	}
	ref, err := ThreadOf(task)
	if err != nil {
		return nil //nolint:nilerr // a task without a thread has no status message to change
	}
	_, reviewed := statusHistory(ctx, q, task)
	ru := c.russian(ctx, task)
	since := localTime(t, c.now())
	text := statusText(task.ID, step, time.Time{}, ru, markWorking, reviewed) + waitLine(waitingEnv(ctx, q, task), since, ru)
	card, err := json.Marshal(chatapi.Card{
		Tenant: task.Tenant, TaskID: strconv.FormatInt(task.ID, 10), Version: int(task.Version),
		Kind: chatapi.CardBlocker, Text: text, Thread: ref, Slot: fmt.Sprintf("status:%d", task.ID),
	})
	if err != nil {
		return fmt.Errorf("conductor: status card: %w", err)
	}
	if err := c.Outbox.Enqueue(ctx, q, task.Tenant, task.ID, outbox.ChatTarget, key, card); err != nil {
		return fmt.Errorf("conductor: status card: %w", err)
	}
	return nil
}

// waitingEnv is the environment a released task's revision waits before for a person's Promote,
// or "" (also when the book cannot say: the status then reads as before).
func waitingEnv(ctx context.Context, q *bookdb.Queries, task bookdb.BookTask) string {
	rows, err := q.TaskPromotionWaits(ctx, task.Tenant)
	if err != nil {
		return ""
	}
	for _, r := range rows {
		if r.TaskID == task.ID {
			return r.Environment
		}
	}
	return ""
}

// waitLine is the last line of a merged task's status while its revision waits for a person's
// Promote before env; nothing when env is empty.
func waitLine(env string, since time.Time, ru bool) string {
	at := clock(since)
	switch {
	case env == "":
		return ""
	case ru:
		return "\n⏸ *Ждёт Promote человека перед " + env + "* (с " + at + ")"
	}
	return "\n⏸ *Waits for a person's Promote before " + env + "* (since " + at + ")"
}

// statusPlace is the step a status message shows for a task in state, escalated as esc says, and
// how that step reads.
func statusPlace(state flow.State, esc escalation) (int, statusMark) {
	if state != flow.Escalated {
		return stepOf(state), markWorking
	}
	if esc.From == flow.Merging && esc.Event == flow.InfraFailed {
		return stepOf(esc.From), markManual
	}
	return stepOf(esc.From), markPaused
}

// clock is a status time, 24-hour with its zone named, as the digest and the web UI write it
// (live round of 2026-12-09: "since 10:51" named none).
func clock(at time.Time) string {
	return at.Format("15:04 MST")
}

// localTime is at in the tenant's time zone, or UTC without one.
func localTime(t config.Tenant, at time.Time) time.Time {
	if loc, err := time.LoadLocation(t.Schedule.Timezone); err == nil && t.Schedule.Timezone != "" {
		return at.In(loc)
	}
	return at.UTC()
}

// statusHistory reads whether the task ever was at a status step, which is when its status
// message starts (a task of a multi-task spec starts queued, with no approval of its own), and
// whether it ever waited for a person's review. It reads with q, the caller's transaction.
func statusHistory(ctx context.Context, q *bookdb.Queries, task bookdb.BookTask) (approved, reviewed bool) {
	events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
	if err != nil {
		return false, false
	}
	for _, e := range events {
		var p struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		if e.Kind != "task.moved" || json.Unmarshal(e.Payload, &p) != nil {
			continue
		}
		approved = approved || stepOf(flow.State(p.From)) >= 0 || stepOf(flow.State(p.To)) >= 0
		reviewed = reviewed || p.To == string(flow.HumanReview)
	}
	return approved, reviewed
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
