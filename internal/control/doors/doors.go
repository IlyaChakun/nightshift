package doors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// ErrDoor means a door command cannot be carried out: no such task, not waiting for that
// answer, or the tenant has no owner chat id to act as.
var ErrDoor = errors.New("door")

// Doors are the terminal and MCP entry points of a tenant that works without a chat app (ADR 0006).
// Each call acts as the tenant's owner and goes through the same checks as a chat event; the
// source ("cli", "mcp", "mcp-remote") is recorded with every decision.
type Doors struct {
	Pool   *pgxpool.Pool
	Outbox *outbox.Outbox
	Mover  *flow.Mover
}

// TaskLine is one open task of the status list.
type TaskLine struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
	// Version is the card an approval of this task answers.
	Version int `json:"version"`
}

// Pending is a card that waits for the owner's answer.
type Pending struct {
	TaskID  int64            `json:"task_id"`
	Title   string           `json:"title"`
	Version int              `json:"version"`
	Kind    chatapi.CardKind `json:"kind"`
	Text    string           `json:"text"`
	Buttons []chatapi.Button `json:"buttons,omitempty"`
}

// openStates are the states of a task that is not finished.
var openStates = flow.Names(flow.Open)

// Status lists the tenant's open tasks.
func (d *Doors) Status(ctx context.Context, t config.Tenant) ([]TaskLine, error) {
	tasks, err := bookdb.New(d.Pool).ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: t.Name, States: openStates})
	if err != nil {
		return nil, fmt.Errorf("doors: %w", err)
	}
	out := make([]TaskLine, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, TaskLine{ID: task.ID, Title: task.Title, State: task.State, Version: int(task.Version)})
	}
	return out, nil
}

// Inbox lists the cards waiting for an answer: the newest card of a task, when the owner has
// not written since and the card asks something (a question, a decision, buttons). The cards come
// from the task's chat messages in the outbox, so a chat app tenant's inbox shows what its chat
// shows, and an inbox tenant's shows what its door stored. A released task whose revision waits
// for a Promote is listed too: its promotion card asks the owner (live round E7, 2026-12-04).
func (d *Doors) Inbox(ctx context.Context, t config.Tenant) ([]Pending, error) {
	q := bookdb.New(d.Pool)
	tasks, err := q.ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: t.Name, States: openStates})
	if err != nil {
		return nil, fmt.Errorf("doors: %w", err)
	}
	var out []Pending
	for _, task := range tasks {
		events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
		if err != nil {
			return nil, fmt.Errorf("doors: %w", err)
		}
		cards, err := q.ListTaskChatCards(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
		if err != nil {
			return nil, fmt.Errorf("doors: %w", err)
		}
		if p, ok := pendingCard(task, events, cards); ok {
			out = append(out, p)
		}
	}
	return d.promotionCards(ctx, q, t, out)
}

// promotionCards adds the card of each released task whose revision waits for a Promote: the
// card that names the waiting promotion, whatever was written in the thread after it.
func (d *Doors) promotionCards(ctx context.Context, q *bookdb.Queries, t config.Tenant, out []Pending) ([]Pending, error) {
	waits, err := q.TaskPromotionWaits(ctx, t.Name)
	if err != nil {
		return nil, fmt.Errorf("doors: %w", err)
	}
	for _, w := range waits {
		if slices.ContainsFunc(out, func(p Pending) bool { return p.TaskID == w.TaskID }) {
			continue
		}
		p, err := q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: t.Name, TaskID: w.TaskID})
		if errors.Is(err, pgx.ErrNoRows) {
			continue // an earlier task the waiting revision carries: the card is on that revision's task
		}
		if err != nil {
			return nil, fmt.Errorf("doors: %w", err)
		}
		task, err := q.GetTask(ctx, w.TaskID)
		if err != nil {
			return nil, fmt.Errorf("doors: %w", err)
		}
		cards, err := q.ListTaskChatCards(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
		if err != nil {
			return nil, fmt.Errorf("doors: %w", err)
		}
		for _, row := range slices.Backward(cards) {
			var c chatapi.Card
			if json.Unmarshal(row.Payload, &c) == nil && c.Version == int(p.ID) && slices.ContainsFunc(c.Buttons, func(b chatapi.Button) bool { return b.Action == dispatch.ActionPromote }) {
				out = append(out, Pending{TaskID: task.ID, Title: task.Title, Version: c.Version, Kind: c.Kind, Text: c.Text, Buttons: c.Buttons})
				break
			}
		}
	}
	return out, nil
}

// pendingCard is the task's newest card when it asks something and no owner message came after it.
// A status line (a card with a slot) is skipped: it only reports the step, and one queued after a
// question or a Decision needed card must not hide it (review of W11a, 2026-12-04).
func pendingCard(task bookdb.BookTask, events []bookdb.BookEvent, cards []bookdb.ListTaskChatCardsRow) (Pending, bool) {
	var c chatapi.Card
	var last bookdb.ListTaskChatCardsRow
	found := false
	for _, row := range slices.Backward(cards) {
		c = chatapi.Card{}
		if json.Unmarshal(row.Payload, &c) == nil && c.Slot == "" {
			last, found = row, true
			break
		}
	}
	if !found {
		return Pending{}, false
	}
	for _, e := range slices.Backward(events) {
		if e.Kind == "owner_message" && e.CreatedAt.Time.After(last.CreatedAt.Time) {
			return Pending{}, false
		}
	}
	asks := len(c.Buttons) > 0 || c.Kind == chatapi.CardQuestion || c.Kind == chatapi.CardDecisionNeeded
	if !asks {
		return Pending{}, false
	}
	return Pending{TaskID: task.ID, Title: task.Title, Version: c.Version, Kind: c.Kind, Text: c.Text, Buttons: c.Buttons}, true
}

// AddIdea starts a task from an idea; Lead takes it from there. On an inbox tenant the task gets a
// new inbox thread; on a chat app tenant its first card starts a thread in the planning channel
// (see IdeaThread).
func (d *Doors) AddIdea(ctx context.Context, t config.Tenant, repo, text, source string) (bookdb.BookTask, error) {
	var none bookdb.BookTask
	owner, err := ownerOf(t)
	if err != nil {
		return none, err
	}
	if len(t.Repos) == 0 {
		return none, fmt.Errorf("%w: tenant %s has no repos", ErrDoor, t.Name)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return none, fmt.Errorf("%w: the idea is empty", ErrDoor)
	}
	if repo == "" {
		repo = config.RepoName(t.Repos[0])
	}
	// Only a tenant's own repository: its credential and review rules apply to nothing else.
	if !slices.ContainsFunc(t.Repos, func(r string) bool { return config.RepoName(r) == repo }) {
		return none, fmt.Errorf("%w: tenant %s has no repository %q", ErrDoor, t.Name, repo)
	}
	ref, err := IdeaThread(t)
	if err != nil {
		return none, err
	}
	masked := d.Outbox.Mask.String(text)
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return none, fmt.Errorf("doors: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := bookdb.New(tx)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{
		Tenant: t.Name, Repo: repo, Title: chatapi.Title(masked),
		ThreadRef: pgtype.Text{String: ref, Valid: true},
	})
	if err != nil {
		return none, fmt.Errorf("doors: %w", err)
	}
	payload, err := json.Marshal(map[string]string{"text": masked, "source": source})
	if err != nil {
		return none, fmt.Errorf("doors: %w", err)
	}
	if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{
		Tenant: t.Name, TaskID: pgtype.Int8{Int64: task.ID, Valid: true}, Kind: "task_created", Actor: source + ":" + owner, Payload: payload,
	}); err != nil {
		return none, fmt.Errorf("doors: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return none, fmt.Errorf("doors: %w", err)
	}
	return task, nil
}

// IdeaThread is the thread reference of a task added through a door. An inbox tenant, and a
// github-only one that has no chat app, gets a new inbox thread. A chat app tenant gets its planning channel (design file 02-control, "Channels and
// messages"), or the owner's chat without one, with no message yet: the first card starts the
// thread there, and AdoptThreads records it on the task, so the owner's replies find the task.
func IdeaThread(t config.Tenant) (string, error) {
	ref, err := dispatch.NewThread(t)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDoor, err)
	}
	return ref, nil
}

// Reply answers the task's thread, for example Lead's question.
func (d *Doors) Reply(ctx context.Context, t config.Tenant, taskID int64, text, source string) error {
	owner, err := ownerOf(t)
	if err != nil {
		return err
	}
	q := bookdb.New(d.Pool)
	task, err := openTask(ctx, q, t, taskID)
	if err != nil {
		return err
	}
	if !flow.Open(flow.State(task.State)) {
		// Nothing reads a finished task's thread: say so instead of storing a message nobody sees.
		return fmt.Errorf("%w: task %d is in %s and reads no more messages; add a new task instead", ErrDoor, taskID, task.State)
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%w: the reply is empty", ErrDoor)
	}
	return d.ownerMessage(ctx, q, t.Name, task.ID, text, source, owner)
}

// ownerMessage records the owner's words on a task, masked, as a chat message would be.
func (d *Doors) ownerMessage(ctx context.Context, q *bookdb.Queries, tenant string, taskID int64, text, source, owner string) error {
	payload, err := json.Marshal(map[string]string{"text": d.Outbox.Mask.String(text), "source": source})
	if err != nil {
		return fmt.Errorf("doors: %w", err)
	}
	if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{
		Tenant: tenant, TaskID: pgtype.Int8{Int64: taskID, Valid: true}, Kind: "owner_message", Actor: source + ":" + owner, Payload: payload,
	}); err != nil {
		return fmt.Errorf("doors: %w", err)
	}
	return nil
}

// Approve presses Approve on the task's current spec card.
//
// card is the version of the spec card the owner read (Pending.Version); an approval of a card
// that was replaced since is refused, so a new spec is never approved unseen. 0 means the card
// that waits now, for a terminal where the owner reads the inbox and approves at once.
func (d *Doors) Approve(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error {
	return d.decide(ctx, t, taskID, "approve", card, source)
}

// Cancel ends a task that should not run any more, whatever it waits for: a spec nobody wants,
// a pull request that was handled elsewhere, a task stuck in a state nothing watches. It acts as
// the tenant's owner, records the source, and stops the task's jobs. A released task cannot be
// canceled: only a rollback undoes it.
func (d *Doors) Cancel(ctx context.Context, t config.Tenant, taskID int64, source string) error {
	// A door is the owner's own terminal: a tenant without a chat id still has an owner.
	actor := source
	if owner, err := ownerOf(t); err == nil {
		actor = owner + " via " + source
	}
	task, err := openTask(ctx, bookdb.New(d.Pool), t, taskID)
	if err != nil {
		return err
	}
	moved, err := d.Mover.Apply(ctx, flow.Move{
		TaskID: taskID, Event: flow.Cancel, Actor: actor, Profile: flow.ProfileFor(t.Governance), HeadSHA: task.HeadSha.String,
	})
	if err != nil {
		if errors.Is(err, flow.ErrNotAllowed) {
			return fmt.Errorf("%w: task %d is in %s and cannot be canceled", ErrDoor, taskID, task.State)
		}
		return err
	}
	dispatch.ShowStatus(ctx, d.Pool, d.Outbox, t, moved) // the status message ends at "Canceled"
	return nil
}

// Continue presses Continue on the "Decision needed" card of an escalated task: the task runs
// again with a fresh budget, as the chat button does. card is the version the owner read; 0 means
// the card that waits now.
func (d *Doors) Continue(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error {
	return d.decide(ctx, t, taskID, "continue", card, source)
}

// Edit presses Edit on the spec card and gives Lead the owner's note: the task goes back to
// grilling and Lead redrafts the spec from the note. The note is required, since Lead runs only
// when the owner has written (in chat the owner answers "What should change?").
func (d *Doors) Edit(ctx context.Context, t config.Tenant, taskID int64, card int, note, source string) error {
	return d.decideWithNote(ctx, t, taskID, "edit", card, note, true, source)
}

// Reject presses Reject on the spec card: the task is closed. The reason is optional and is
// kept on the task's history.
func (d *Doors) Reject(ctx context.Context, t config.Tenant, taskID int64, card int, reason, source string) error {
	return d.decideWithNote(ctx, t, taskID, "reject", card, reason, false, source)
}

// Revisit presses "Revisit the spec" on the Decision needed card of an escalated task: the spec
// goes back to Lead with the owner's note, which is required for the same reason as Edit's.
func (d *Doors) Revisit(ctx context.Context, t config.Tenant, taskID int64, card int, note, source string) error {
	return d.decideWithNote(ctx, t, taskID, "revisit", card, note, true, source)
}

// decideWithNote presses a button and then records the owner's words, so a refused click stores
// nothing and the note lands after the card it answers.
func (d *Doors) decideWithNote(ctx context.Context, t config.Tenant, taskID int64, action string, card int, note string, required bool, source string) error {
	note = strings.TrimSpace(note)
	if required && note == "" {
		return fmt.Errorf("%w: %s needs the owner's note on what Lead should change", ErrDoor, action)
	}
	owner, err := ownerOf(t)
	if err != nil {
		return err
	}
	if err := d.decide(ctx, t, taskID, action, card, source); err != nil {
		return err
	}
	if note == "" {
		return nil
	}
	if err := d.ownerMessage(ctx, bookdb.New(d.Pool), t.Name, taskID, note, source, owner); err != nil {
		// The click stays: Lead waits for the note, which reply can still bring.
		return fmt.Errorf("the %s landed but the note was not stored, send it with reply: %w", action, err)
	}
	return nil
}

func (d *Doors) decide(ctx context.Context, t config.Tenant, taskID int64, action string, card int, source string) error {
	owner, err := ownerOf(t)
	if err != nil {
		return err
	}
	task, err := openTask(ctx, bookdb.New(d.Pool), t, taskID)
	if err != nil {
		return err
	}
	if !waitsForOwner(flow.State(task.State), action) {
		what := map[string]string{"continue": "a decision to continue", "revisit": "a decision to revisit the spec"}[action]
		if what == "" {
			what = "a decision on a spec"
		}
		return fmt.Errorf("%w: task %d is in %s, nothing waits for %s", ErrDoor, taskID, task.State, what)
	}
	if card == 0 {
		card = int(task.Version)
	}
	if err := d.giveThread(ctx, t, task); err != nil {
		return err
	}
	if card != int(task.Version) {
		return fmt.Errorf("%w: task %d waits on card %d, not %d; read the inbox again", ErrDoor, taskID, task.Version, card)
	}
	in := &Inbox{Pool: d.Pool, Outbox: d.Outbox, Mover: d.Mover}
	err = in.button(ctx, t, chatapi.ChatEvent{
		Kind: chatapi.ChatButton, User: owner, Action: action, TaskID: strconv.FormatInt(taskID, 10),
		CardVersion: card, Source: source,
	})
	if errors.Is(err, errStaleCard) {
		// Chat ignores a click on a replaced card in silence; a door tells its caller.
		return fmt.Errorf("%w: task %d changed before the %s landed; read the inbox again", ErrDoor, taskID, action)
	}
	if errors.Is(err, flow.ErrNotAllowed) {
		return fmt.Errorf("%w: task %d is in %s, where %s does not apply", ErrDoor, taskID, task.State, action)
	}
	return err
}

// giveThread gives a task without a chat thread one before a door decision, so the answer to the
// click and Lead's cards after a Revisit reach the owner (live check I10, 2026-11-29: a revisited
// terminal task stayed in grilling, Lead's spec had nowhere to go). The caller already checked
// that the tenant has an owner chat, which IdeaThread falls back to.
func (d *Doors) giveThread(ctx context.Context, t config.Tenant, task bookdb.BookTask) error {
	if task.ThreadRef.Valid {
		return nil
	}
	ref, err := IdeaThread(t)
	if err != nil {
		return err
	}
	if _, err := bookdb.New(d.Pool).GiveTaskThread(ctx, bookdb.GiveTaskThreadParams{
		ThreadRef: pgtype.Text{String: ref, Valid: true}, Tenant: t.Name, ID: task.ID,
	}); err != nil {
		return fmt.Errorf("doors: %w", err)
	}
	return nil
}

// ownerOf is the chat id the doors act as. It is the one the tenant names for its owner, so
// the checks are the same as for chat.
func ownerOf(t config.Tenant) (string, error) {
	if t.People.Owner.Chat == "" {
		return "", fmt.Errorf("%w: tenant %s has no people.owner.chat to act as", ErrDoor, t.Name)
	}
	return t.People.Owner.Chat, nil
}

func openTask(ctx context.Context, q *bookdb.Queries, t config.Tenant, id int64) (bookdb.BookTask, error) {
	task, err := q.GetTask(ctx, id)
	if err != nil || task.Tenant != t.Name {
		return task, fmt.Errorf("%w: tenant %s has no task %d", ErrDoor, t.Name, id)
	}
	return task, nil
}
