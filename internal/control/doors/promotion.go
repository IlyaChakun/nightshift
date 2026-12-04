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
