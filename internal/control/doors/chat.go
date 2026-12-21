package doors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"

	"github.com/ilyachakun/nightshift/internal/assurance/policy"
	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Route ties one chat adapter to the tenants that use it.
type Route struct {
	Chat    chatapi.Chat
	Tenants []config.Tenant
}

// TenantFor returns the tenant that owns a channel. When only one tenant uses the
// adapter, every channel belongs to it.
func (r Route) TenantFor(channel string) (config.Tenant, bool) {
	for _, t := range r.Tenants {
		for _, c := range t.Chat.Channels {
			if c == channel {
				return t, true
			}
		}
	}
	if len(r.Tenants) == 1 {
		return r.Tenants[0], true
	}
	return config.Tenant{}, false
}

// Inbox turns the owner's chat messages into tasks and answers in their thread through
// the outbox. Messages from anyone else are ignored (design section 7).
type Inbox struct {
	Pool   *pgxpool.Pool
	Outbox *outbox.Outbox
	Mover  *flow.Mover // applies the owner's button clicks; nil ignores them
	Log    *slog.Logger
}

// Handle records one chat event. A new thread creates a task; a message in a known
// thread is noted on its task. A message gets at most one text reply, keyed by its id (ackOf).
func (in *Inbox) Handle(ctx context.Context, t config.Tenant, ev chatapi.ChatEvent) error {
	if !policy.CanDecideInChat(t.People, ev.User) {
		return nil
	}
	if ev.Kind == chatapi.ChatButton {
		click := in.button
		if ev.Action == dispatch.ActionPromote || ev.Action == dispatch.ActionHold {
			click = in.promotion
		}
		if err := click(ctx, t, ev); !errors.Is(err, errStaleCard) {
			return err
		}
		return nil // a click on a replaced card changes nothing and says nothing in chat
	}
	if ev.Kind == chatapi.ChatCommand {
		return in.command(ctx, t, ev)
	}
	if ev.Kind != chatapi.ChatMessage {
		return nil
	}
	ctx, span := otel.Tracer("nightshift/dispatch").Start(ctx, "chat.message")
	defer span.End()

	tx, err := in.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("inbox: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := bookdb.New(tx)

	task, kind, err := in.taskFor(ctx, q, t, ev)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{"text": in.Outbox.Mask.String(ev.Text)})
	if err != nil {
		return fmt.Errorf("inbox: event payload: %w", err)
	}
	trace := pgtype.Text{}
	if sc := span.SpanContext(); sc.HasTraceID() {
		trace = pgtype.Text{String: sc.TraceID().String(), Valid: true}
	}
	if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{
		Tenant: t.Name, TaskID: pgtype.Int8{Int64: task.ID, Valid: true},
		Kind: kind, Actor: "chat:" + ev.User, Payload: payload, TraceID: trace,
	}); err != nil {
		return fmt.Errorf("inbox: append event: %w", err)
	}
	if err := in.reply(ctx, q, t, task, kind, ev); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("inbox: commit: %w", err)
	}
	// Deliver now instead of waiting for the periodic flush; a failure is retried there.
	if _, err := in.Outbox.Flush(ctx); err != nil {
		in.log().WarnContext(ctx, "outbox flush after chat message failed", "error", err)
	}
	return nil
}

func (in *Inbox) taskFor(ctx context.Context, q *bookdb.Queries, t config.Tenant, ev chatapi.ChatEvent) (bookdb.BookTask, string, error) {
	ref := pgtype.Text{String: ev.Thread.Channel + "/" + ev.Thread.ID, Valid: true}
	task, err := q.GetTaskByThread(ctx, bookdb.GetTaskByThreadParams{Tenant: t.Name, ThreadRef: ref})
	if err == nil {
		return task, "owner_message", nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return task, "", fmt.Errorf("inbox: find task: %w", err)
	}
	if len(t.Repos) == 0 {
		return task, "", fmt.Errorf("inbox: tenant %s has no repos", t.Name)
	}
	// The chat app escapes its markup; a title is plain text, as from every other door, and each
	// card escapes it again (DG4 review: web Chat showed "cd web &amp;&amp; npm ci").
	task, err = q.CreateTask(ctx, bookdb.CreateTaskParams{
		Tenant: t.Name, Repo: config.RepoName(t.Repos[0]), Title: chatapi.Title(in.Outbox.Mask.String(chatapi.Unescape(ev.Text))), ThreadRef: ref,
	})
	if err != nil {
		return task, "", fmt.Errorf("inbox: create task: %w", err)
	}
	return task, "task_created", nil
}

func (in *Inbox) reply(ctx context.Context, q *bookdb.Queries, t config.Tenant, task bookdb.BookTask, kind string, ev chatapi.ChatEvent) error {
	a := ackOf(flow.State(task.State), kind == "task_created")
	if a == ackNone {
		return nil // the 👀 reaction says it arrived; Lead's own reply is the answer
	}
	card, err := json.Marshal(chatapi.Card{
		Tenant: t.Name, TaskID: strconv.FormatInt(task.ID, 10), Version: int(task.Version),
		Kind: chatapi.CardBlocker, Text: replyText(a, task.ID, chatapi.WantsRussian(t.Language.Chat, ev.Text)), Thread: ev.Thread,
	})
	if err != nil {
		return fmt.Errorf("inbox: card: %w", err)
	}
	id := ev.MessageID
	if id == "" {
		id = ev.Thread.ID
	}
	key := "chat-reply:" + ev.Thread.Channel + ":" + id
	return in.Outbox.Enqueue(ctx, q, t.Name, task.ID, outbox.ChatTarget, key, card)
}

// ack is what the bot's instant reply to an owner message says, if anything.
type ack int

const (
	ackNone       ack = iota // Lead reads the message with the thread: no text, the 👀 reaction is the receipt
	ackCreated               // a new task: its number, and that Lead will draft a spec
	ackOnSpec                // the spec waits for a decision: Lead reads the message only after Edit
	ackOnDecision            // an escalated task waits on its Decision card: Revisit sends the message to Lead
	ackRecorded              // Lead is not on the task: the message is kept on the task, nobody answers it now
)

// ackOf says what the instant reply to an owner message says. While Lead talks about the task it
// says nothing (owner, 2026-11-29: a text such as "Added to task" read as the answer); it speaks
// only when the owner must press a button for Lead to see the message, or when nobody will answer.
func ackOf(state flow.State, created bool) ack {
	if created {
		return ackCreated
	}
	switch state { //nolint:exhaustive // every other state only records the message
	// Lead's next job reads the whole thread. A tenant without a Lead role or provider gets a card
	// from the conductor instead, and the task is canceled.
	case flow.Idea, flow.Grilling, flow.DocChecks:
		return ackNone
	case flow.Spec:
		return ackOnSpec
	case flow.Escalated:
		return ackOnDecision
	}
	return ackRecorded
}

// replyText is the bot's instant answer to an owner message: short, in the language of the
// message, no echo of the task text, and it says what the owner can do.
func replyText(a ack, taskID int64, ru bool) string {
	texts := map[ack][2]string{
		ackCreated: {
			"Got it, this is task #%d. Lead will draft a spec and post it here for your OK.",
			"Принял, это задача #%d. Lead подготовит спеку и пришлёт её сюда на согласование.",
		},
		ackOnSpec: {
			"Saved on task #%d. The spec waits for your decision: press Edit to send this to Lead for an answer or a new spec.",
			"Записал в задачу #%d. Спека ждёт решения: нажми Edit, чтобы Lead ответил на это или переделал спеку.",
		},
		ackOnDecision: {
			"Saved on task #%d. The task waits for your decision on its card: Revisit sends this to Lead.",
			"Записал в задачу #%d. Задача ждёт твоего решения на карточке: Revisit передаст это Lead.",
		},
		ackRecorded: {
			"Saved on task #%d. Lead is not working on the task now, so this gets no answer here.",
			"Записал в задачу #%d. Lead сейчас не работает над задачей, поэтому ответа здесь не будет.",
		},
	}[a]
	if ru {
		return fmt.Sprintf(texts[1], taskID)
	}
	return fmt.Sprintf(texts[0], taskID)
}

func (in *Inbox) log() *slog.Logger {
	if in.Log != nil {
		return in.Log
	}
	return slog.Default()
}

// buttonEvents maps a card's buttons to flow events.
var buttonEvents = map[string]flow.Event{
	"approve": flow.Approve, "edit": flow.Edit, "reject": flow.Reject,
	"proceed": flow.BlockDecided, "cancel_task": flow.Cancel, // the card of a task blocked by a canceled dependency
	"continue": flow.Continue, "revisit": flow.Revisit, // the "Decision needed" card of an escalated task
}

// waitsForOwner says whether a click is valid in the task's state: spec buttons on a spec, the
// two decisions on a blocked task, the three on an escalated one.
func waitsForOwner(state flow.State, action string) bool {
	switch action {
	case "proceed":
		return state == flow.Blocked
	case "cancel_task":
		return state == flow.Blocked || state == flow.Escalated
	case "continue", "revisit":
		return state == flow.Escalated
	}
	return state == flow.Spec || state == flow.DesignReview
}

// errStaleCard is a click on a card that was replaced before it landed. Chat drops it; a door
// tells its caller.
var errStaleCard = errors.New("the card was replaced")

// button applies the owner's click on a spec card. A click on a card of an older version, or
// on a task that is not waiting for the owner, changes nothing.
func (in *Inbox) button(ctx context.Context, t config.Tenant, ev chatapi.ChatEvent) error {
	e, ok := buttonEvents[ev.Action]
	if !ok || in.Mover == nil {
		in.log().WarnContext(ctx, "click ignored: unknown action or no mover", "action", ev.Action, "task", ev.TaskID)
		return nil
	}
	id, err := strconv.ParseInt(ev.TaskID, 10, 64)
	if err != nil {
		in.log().WarnContext(ctx, "click ignored: no task id", "action", ev.Action)
		return nil //nolint:nilerr // a card without a task id is not ours
	}
	q := bookdb.New(in.Pool)
	task, ok, err := in.clickTarget(ctx, q, t, ev, id)
	if !ok {
		return err
	}
	profile := flow.Solo
	if t.Governance == "team" {
		profile = flow.Team
	}
	if ev.Action == "proceed" {
		// Going on without the canceled dependencies: they stop counting, or the task would block again.
		if err := dispatch.DropBrokenDeps(ctx, q, task.ID); err != nil {
			return fmt.Errorf("inbox: %w", err)
		}
	}
	// The move is bound to the version read here, so a card replaced in between is not approved.
	scheduled, err := in.applyButton(ctx, flow.Move{TaskID: task.ID, Event: e, Actor: actorOf(ev), Profile: profile, Version: task.Version})
	if err != nil {
		if errors.Is(err, flow.ErrConflict) {
			return errStaleCard
		}
		return fmt.Errorf("inbox: %w", err)
	}
	if e == flow.Cancel {
		in.endStatus(ctx, q, t, task.ID)
	}
	ref, ok := clickThread(task, ev)
	if !ok {
		return nil // no thread, nowhere to answer
	}
	ru := chatapi.WantsRussian(t.Language.Chat, task.Title)
	text := map[string][2]string{
		"approve":     {"Approved. Builder starts now.", "Принято. Builder начинает работу."},
		"edit":        {"What should change?", "Что изменить?"},
		"reject":      {"Rejected. The task is closed.", "Отклонено. Задача закрыта."},
		"proceed":     {"Going on without the canceled task.", "Продолжаю без отменённой задачи."},
		"cancel_task": {"Canceled.", "Отменено."},
		"continue":    {"Continuing with a fresh budget.", "Продолжаю с новым бюджетом."},
		"revisit":     {"The spec goes back to Lead.", "Спека вернулась к Lead на доработку."},
	}[ev.Action]
	if scheduled {
		text = [2]string{"Approved. Tasks are queued with their schedule.", "Принято. Задачи поставлены в очередь по расписанию."}
	}
	msg := text[0]
	if ru {
		msg = text[1]
	}
	reply := chatapi.Card{Tenant: t.Name, TaskID: ev.TaskID, Version: int(task.Version) + 1, Kind: chatapi.CardBlocker, Text: msg, Thread: ref}
	if ev.MessageID != "" {
		// The clicked card shows the choice and loses its buttons (owner, 2026-11-29).
		note := "Chosen"
		if ru {
			note = "Выбрано"
		}
		reply.Settles = &chatapi.Settle{Card: chatapi.MessageRef{Channel: ev.Thread.Channel, ID: ev.MessageID}, Note: note, Action: ev.Action, User: ev.User}
	}
	card, err := json.Marshal(reply)
	if err != nil {
		return fmt.Errorf("inbox: %w", err)
	}
	return in.Outbox.Enqueue(ctx, q, t.Name, task.ID, outbox.ChatTarget, "button:"+ev.TaskID+":"+ev.Action+":"+strconv.Itoa(int(task.Version)), card)
}

// endStatus ends the status message of a task the owner canceled in chat.
func (in *Inbox) endStatus(ctx context.Context, q *bookdb.Queries, t config.Tenant, id int64) {
	if moved, err := q.GetTask(ctx, id); err == nil {
		dispatch.ShowStatus(ctx, in.Pool, in.Outbox, t, moved)
	}
}

// clickThread is where the answer to a click goes: the task's thread, or, for a door's task that
// holds only its channel until a card starts its thread, under the clicked card (live on
// 2026-11-29: the answer went to the channel).
func clickThread(task bookdb.BookTask, ev chatapi.ChatEvent) (chatapi.MessageRef, bool) {
	ref, err := dispatch.ThreadOf(task)
	if err != nil {
		return chatapi.MessageRef{}, false
	}
	if ref.ID == "" && ev.Thread.ID != "" && ev.Thread.Channel == ref.Channel {
		ref = ev.Thread
	}
	return ref, true
}

// clickTarget reads the task a click names. ok is false when the click changes nothing: a foreign
// task is ignored, and a versioned click on a task that moved or got a new card is errStaleCard.
func (in *Inbox) clickTarget(ctx context.Context, q *bookdb.Queries, t config.Tenant, ev chatapi.ChatEvent, id int64) (bookdb.BookTask, bool, error) {
	task, err := q.GetTask(ctx, id)
	if err != nil || task.Tenant != t.Name {
		in.log().WarnContext(ctx, "click ignored: not a task of this tenant", "action", ev.Action, "task", id, "error", err)
		return task, false, nil // a foreign click is not an error
	}
	if !waitsForOwner(flow.State(task.State), ev.Action) {
		in.log().WarnContext(ctx, "click ignored: the task does not wait for it", "action", ev.Action, "task", id, "state", task.State)
		if ev.CardVersion != 0 {
			// The task moved since the card was read, for example by another click: the card is stale.
			return task, false, errStaleCard
		}
		return task, false, nil
	}
	if ev.CardVersion != 0 && ev.CardVersion != int(task.Version) {
		in.log().WarnContext(ctx, "click ignored: stale card", "action", ev.Action, "task", id, "card", ev.CardVersion, "task_version", task.Version)
		return task, false, errStaleCard
	}
	return task, true, nil
}

// applyButton persists an approved schedule before the scheduler can see the queued tasks.
func (in *Inbox) applyButton(ctx context.Context, move flow.Move) (bool, error) {
	if move.Event != flow.Approve {
		_, err := in.Mover.Apply(ctx, move)
		return false, err
	}
	var scheduled bool
	err := pgx.BeginFunc(ctx, in.Pool, func(tx pgx.Tx) error {
		moved, err := in.Mover.ApplyInTx(ctx, tx, move)
		if err != nil {
			return err
		}
		scheduled, err = dispatch.ExpandApprovedTasks(ctx, bookdb.New(tx), moved)
		return err
	})
	return scheduled, err
}

// actorOf names who did it and through which door: "chat:U1" from the chat app, "cli:owner" from the
// terminal.
func actorOf(ev chatapi.ChatEvent) string {
	if ev.Source == "" || ev.Source == "chat" {
		return "chat:" + ev.User
	}
	return ev.Source + ":" + ev.User
}
