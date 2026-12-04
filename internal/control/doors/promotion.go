package doors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// promotion records a person's Promote or Hold on the card of a revision that waits before an
// environment (design section 17, "Environments and promotion"; plan item E3b). The card's version
// is the promotion's id, so the click decides that revision on that environment only; a click on
// a card that was superseded or already decided changes nothing. The conductor's next pass runs
// a promoted release; the click itself deploys nothing.
func (in *Inbox) promotion(ctx context.Context, t config.Tenant, ev chatapi.ChatEvent) error {
	id, err := strconv.ParseInt(ev.TaskID, 10, 64)
	if err != nil {
		in.log().WarnContext(ctx, "click ignored: no task id", "action", ev.Action)
		return nil //nolint:nilerr // a card without a task id is not ours
	}
	state := "promote"
	if ev.Action == dispatch.ActionHold {
		state = "held"
	}
	err = pgx.BeginFunc(ctx, in.Pool, func(tx pgx.Tx) error {
		q := bookdb.New(tx)
		task, p, err := decidePromotion(ctx, q, t, id, ev, state)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(map[string]string{"environment": p.Environment, "revision": p.Revision, "decision": state})
		if err != nil {
			return fmt.Errorf("inbox: event payload: %w", err)
		}
		// The event wakes the tenant's loop, which runs a promoted release at once.
		if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{
			Tenant: t.Name, TaskID: pgtype.Int8{Int64: id, Valid: true},
			Kind: "promotion_decided", Actor: actorOf(ev), Payload: payload,
		}); err != nil {
			return fmt.Errorf("inbox: append event: %w", err)
		}
		return in.promotionReply(ctx, q, t, task, p, ev)
	})
	if errors.Is(err, errStaleCard) {
		in.log().WarnContext(ctx, "click ignored: no waiting promotion for this card", "action", ev.Action, "task", id, "card", ev.CardVersion)
	}
	return err
}

// decidePromotion records the click on the promotion its card names, or on the one the task
// waits on when the door names no card. errStaleCard means the click changes nothing; a database
// error is returned as it is, so the click is not lost silently (review of #641).
func decidePromotion(ctx context.Context, q *bookdb.Queries, t config.Tenant, id int64, ev chatapi.ChatEvent, state string) (bookdb.BookTask, bookdb.BookPromotion, error) {
	var p bookdb.BookPromotion
	task, err := q.GetTask(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && task.Tenant != t.Name) {
		return task, p, errStaleCard // a foreign or unknown task: not ours to decide
	}
	if err != nil {
		return task, p, fmt.Errorf("inbox: promotion task: %w", err)
	}
	pid := int64(ev.CardVersion)
	if pid == 0 {
		w, err := q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: t.Name, TaskID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return task, p, errStaleCard
		}
		if err != nil {
			return task, p, fmt.Errorf("inbox: waiting promotion: %w", err)
		}
		pid = w.ID
	}
	p, err = q.DecidePromotion(ctx, bookdb.DecidePromotionParams{
		State: state, Decision: pgtype.Text{String: "button:" + ev.User, Valid: true},
		ID: pid, Tenant: t.Name, TaskID: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return task, p, errStaleCard
	}
	if err != nil {
		return task, p, fmt.Errorf("inbox: decide promotion: %w", err)
	}
	return task, p, nil
}

// promotionReply answers the click in the task's thread and settles the clicked card.
func (in *Inbox) promotionReply(ctx context.Context, q *bookdb.Queries, t config.Tenant, task bookdb.BookTask, p bookdb.BookPromotion, ev chatapi.ChatEvent) error {
	ref, ok := clickThread(task, ev)
	if !ok {
		return nil
	}
	ru := chatapi.WantsRussian(t.Language.Chat, task.Title)
	msg := map[bool]map[string]string{
		false: {dispatch.ActionPromote: "Promoting to %s now.", dispatch.ActionHold: "Held: %s keeps what it runs. A newer revision brings a new card."},
		true:  {dispatch.ActionPromote: "Продвигаю в %s.", dispatch.ActionHold: "Отложено: %s остаётся на текущей ревизии. Новая ревизия придёт с новой карточкой."},
	}[ru][ev.Action]
	reply := chatapi.Card{Tenant: t.Name, TaskID: ev.TaskID, Version: int(task.Version), Kind: chatapi.CardBlocker, Text: fmt.Sprintf(msg, p.Environment), Thread: ref}
	if ev.MessageID != "" {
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
	return in.Outbox.Enqueue(ctx, q, t.Name, task.ID, outbox.ChatTarget, "promotion-click:"+strconv.FormatInt(p.ID, 10), card)
}

// Promote presses Promote on the promotion card of the task: the revision it names goes to its
// environment on the conductor's next pass, as the chat button does. card is the promotion the
// owner read (the card's version); 0 means the one that waits now. A card that was superseded or
// already decided is refused. From the browser (source "web") a production environment is refused:
// that button waits for the owner's answer to question 32 of docs/decisions.md.
func (d *Doors) Promote(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error {
	return d.promotionClick(ctx, t, taskID, card, dispatch.ActionPromote, source)
}

// Hold presses Hold on the promotion card: the environment keeps what it runs, and a newer
// revision brings a new card. The checks are Promote's.
func (d *Doors) Hold(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error {
	return d.promotionClick(ctx, t, taskID, card, dispatch.ActionHold, source)
}

// SourceWeb is the browser's chat door; it may not decide a production environment yet.
const SourceWeb = "web"

func (d *Doors) promotionClick(ctx context.Context, t config.Tenant, taskID int64, card int, action, source string) error {
	owner, err := ownerOf(t)
	if err != nil {
		return err
	}
	q := bookdb.New(d.Pool)
	if _, err := openTask(ctx, q, t, taskID); err != nil {
		return err
	}
	w, err := q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: t.Name, TaskID: taskID})
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: task %d waits for no promotion", ErrDoor, taskID)
	}
	if err != nil {
		return fmt.Errorf("doors: %w", err)
	}
	if card == 0 {
		card = int(w.ID)
	}
	if card != int(w.ID) {
		return fmt.Errorf("%w: task %d waits on promotion card %d, not %d; read the inbox again", ErrDoor, taskID, w.ID, card)
	}
	if source == SourceWeb && productionEnv(t, w.Environment) {
		return fmt.Errorf("%w: %s is a production environment; its card is answered in chat until the owner decides question 32", ErrDoor, w.Environment)
	}
	in := &Inbox{Pool: d.Pool, Outbox: d.Outbox, Mover: d.Mover}
	err = in.promotion(ctx, t, chatapi.ChatEvent{
		Kind: chatapi.ChatButton, User: owner, Action: action, TaskID: strconv.FormatInt(taskID, 10), CardVersion: card, Source: source,
	})
	if errors.Is(err, errStaleCard) {
		return fmt.Errorf("%w: task %d's promotion changed before the %s landed; read the inbox again", ErrDoor, taskID, action)
	}
	return err
}

// productionEnv says whether the tenant marks the environment as serving real users.
func productionEnv(t config.Tenant, name string) bool {
	for _, e := range t.Environments {
		if e.Name == name {
			return e.Production
		}
	}
	return false
}
