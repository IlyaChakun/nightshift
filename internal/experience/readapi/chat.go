package readapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

// The Chat screen (ADR 0039, plan item W11): a tenant's channel lists its tasks as threads, and a
// thread is the task's conversation, read from the owner's events and the chat cards in the outbox.

// ChatChannel is a tenant's channel: its threads, newest message first, and whether the browser
// may write to this tenant (`web.write` in tenant.yaml).
type ChatChannel struct {
	Write   bool         `json:"write"`
	Threads []ChatThread `json:"threads"`
	// Messages are the tenant's own messages without a task (the morning digest, the welcome),
	// newest first.
	Messages []ChatEntry `json:"messages"`
}

// ChatThread is one task as a thread.
type ChatThread struct {
	Task    TaskItem  `json:"task"`
	Last    time.Time `json:"last"`
	Waiting bool      `json:"waiting"`
}

// ChatThreadView is one task's conversation, oldest first.
type ChatThreadView struct {
	Task    TaskItem    `json:"task"`
	PRURL   string      `json:"pr_url,omitempty"`
	Open    bool        `json:"open"`
	Write   bool        `json:"write"`
	Entries []ChatEntry `json:"entries"`
}

// ChatEntry is one message: the owner's words, or a card the factory sent.
type ChatEntry struct {
	At     time.Time `json:"at"`
	Who    string    `json:"who"`
	Text   string    `json:"text"`
	Source string    `json:"source,omitempty"`
	Card   *ChatCard `json:"card,omitempty"`
	Key    string    `json:"key"`
}

// ChatCard is a card's kind and buttons; Waiting marks the one card the owner owes an answer to,
// Decided a card with buttons that no longer waits (a newer card came, the owner wrote, or the task
// ended), which is not always a press of one of its buttons.
type ChatCard struct {
	Kind    string       `json:"kind"`
	Version int          `json:"version"`
	Buttons []ChatButton `json:"buttons"`
	Waiting bool         `json:"waiting"`
	Decided bool         `json:"decided"`
	// Production marks a promotion card for an environment that serves real users: the browser
	// shows it without buttons until the owner answers question 32 of docs/decisions.md.
	Production bool `json:"production"`
}

// ChatButton is an action on a card.
type ChatButton struct {
	Action string `json:"action"`
	Label  string `json:"label"`
}

const (
	maxThreads  = 100
	maxMessages = 20
)

// ChatChannel lists a tenant's tasks as threads.
func (b *Book) ChatChannel(ctx context.Context, tenant string) (ChatChannel, error) {
	if err := b.known(tenant); err != nil {
		return ChatChannel{}, err
	}
	q := bookdb.New(b.Pool)
	rows, err := q.ListChatThreads(ctx, bookdb.ListChatThreadsParams{Tenant: tenant, MaxRows: maxThreads})
	if err != nil {
		return ChatChannel{}, fmt.Errorf("readapi: threads: %w", err)
	}
	out := ChatChannel{Write: b.Config[tenant].Web.Write, Threads: []ChatThread{}}
	own, err := q.ListTenantChatCards(ctx, bookdb.ListTenantChatCardsParams{Tenant: tenant, MaxRows: maxMessages})
	if err != nil {
		return ChatChannel{}, fmt.Errorf("readapi: tenant messages: %w", err)
	}
	out.Messages = []ChatEntry{}
	for _, r := range own {
		var c chatapi.Card
		if json.Unmarshal(r.Payload, &c) != nil || c.Text == "" {
			continue
		}
		out.Messages = append(out.Messages, ChatEntry{At: r.CreatedAt.Time, Who: "factory", Text: b.cardText(c.Text), Key: "c" + strconv.FormatInt(r.ID, 10)})
	}
	waits, err := summary.PromotionWaits(ctx, b.Pool, tenant)
	if err != nil {
		return ChatChannel{}, fmt.Errorf("readapi: %w", err)
	}
	for _, r := range rows {
		th := ChatThread{Task: b.item(r.ID, r.Title, r.State, r.Repo, 0, r.UpdatedAt.Time), Last: r.LastAt.Time, Waiting: r.PromotionWaits}
		th.Task.Waits = waits[r.ID]
		if !th.Waiting && flow.Open(flow.State(r.State)) {
			entries, err := b.conversation(ctx, tenant, r.ID, r.State)
			if err != nil {
				return ChatChannel{}, err
			}
			th.Waiting = slices.ContainsFunc(entries, func(e ChatEntry) bool { return e.Card != nil && e.Card.Waiting })
		}
		out.Threads = append(out.Threads, th)
	}
	return out, nil
}

// ChatThread reads one task's conversation; after, when set, keeps only the entries after it.
func (b *Book) ChatThread(ctx context.Context, tenant string, id int64, after time.Time) (ChatThreadView, error) {
	if err := b.known(tenant); err != nil {
		return ChatThreadView{}, err
	}
	task, err := bookdb.New(b.Pool).GetTask(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && task.Tenant != tenant) {
		return ChatThreadView{}, ErrNotFound
	}
	if err != nil {
		return ChatThreadView{}, fmt.Errorf("readapi: thread: %w", err)
	}
	v, err := b.Task(ctx, tenant, id)
	if err != nil {
		return ChatThreadView{}, err
	}
	entries, err := b.conversation(ctx, tenant, id, task.State)
	if err != nil {
		return ChatThreadView{}, err
	}
	if !after.IsZero() {
		entries = slices.DeleteFunc(entries, func(e ChatEntry) bool { return !e.At.After(after) })
	}
	return ChatThreadView{
		Task: v.Task, PRURL: v.PRURL, Open: flow.Open(flow.State(task.State)),
		Write: b.Config[tenant].Web.Write, Entries: entries,
	}, nil
}

// conversation merges the owner's words and the chat cards by time. A status line (a card with a
// slot) shows once, at its newest version, as chat edits it in place. The newest other card waits
// for the owner when it asks something, the task is open and the owner has not written since; an
// older card with buttons is decided.
func (b *Book) conversation(ctx context.Context, tenant string, id int64, state string) ([]ChatEntry, error) {
	q := bookdb.New(b.Pool)
	events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: id, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("readapi: events: %w", err)
	}
	rows, err := q.ListTaskChatCards(ctx, pgtype.Int8{Int64: id, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("readapi: cards: %w", err)
	}
	out, lastOwner := b.ownerEntries(events)
	cards := b.cardEntries(rows)
	for i := range cards {
		c := cards[i].Card
		asks := len(c.Buttons) > 0 || c.Kind == string(chatapi.CardQuestion) || c.Kind == string(chatapi.CardDecisionNeeded)
		newest := cards[i].Who == "lead" && !slices.ContainsFunc(cards[i+1:], func(e ChatEntry) bool { return e.Who == "lead" })
		open := flow.Open(flow.State(state))
		if isPromotion(c) {
			// A promotion card outlives the task's flow; the promotion's own state says if it waits.
			if open, c.Production, err = b.promotion(ctx, tenant, c); err != nil {
				return nil, err
			}
		}
		switch {
		case newest && asks && open && !lastOwner.After(cards[i].At):
			c.Waiting = true
		case len(c.Buttons) > 0:
			c.Decided = true
		}
	}
	out = append(out, cards...)
	slices.SortStableFunc(out, func(a, c ChatEntry) int { return a.At.Compare(c.At) })
	return out, nil
}

func isPromotion(c *ChatCard) bool {
	return slices.ContainsFunc(c.Buttons, func(b ChatButton) bool { return b.Action == "promote" })
}

// promotion says whether a promotion card still waits for a person, and whether it decides an
// environment the tenant marks production. A superseded or finished promotion waits for nothing.
func (b *Book) promotion(ctx context.Context, tenant string, c *ChatCard) (waits, production bool, err error) {
	p, err := bookdb.New(b.Pool).ChatPromotion(ctx, bookdb.ChatPromotionParams{ID: int64(c.Version), Tenant: tenant})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("readapi: promotion: %w", err)
	}
	for _, e := range b.Config[tenant].Environments {
		if e.Name == p.Environment {
			production = e.Production
		}
	}
	return p.State == "waiting", production, nil
}

// ownerEntries are the owner's words on the task, and the time of the last.
func (b *Book) ownerEntries(events []bookdb.BookEvent) ([]ChatEntry, time.Time) {
	out := []ChatEntry{}
	var last time.Time
	for _, e := range events {
		if e.Kind != "task_created" && e.Kind != "owner_message" {
			continue
		}
		var p struct {
			Text   string `json:"text"`
			Source string `json:"source"`
		}
		if json.Unmarshal(e.Payload, &p) != nil || p.Text == "" {
			continue
		}
		text := p.Text
		if strings.HasPrefix(e.Actor, "chat:") {
			// The chat app delivers the owner's words with its markup escaped (`&amp;`, `&lt;`).
			text = chatapi.Unescape(text)
		}
		out = append(out, ChatEntry{At: e.CreatedAt.Time, Who: "owner", Text: b.Mask.String(text), Source: p.Source, Key: "e" + strconv.FormatInt(e.ID, 10)})
		last = e.CreatedAt.Time
	}
	return out, last
}

// cardEntries are the task's chat cards in order, each status line only at its newest version.
// A status line is the factory's; every other card is Lead's conversation.
func (b *Book) cardEntries(rows []bookdb.ListTaskChatCardsRow) []ChatEntry {
	parsed := make([]chatapi.Card, len(rows))
	lastSlot := map[string]int64{}
	for i, r := range rows {
		if json.Unmarshal(r.Payload, &parsed[i]) == nil && parsed[i].Slot != "" {
			lastSlot[parsed[i].Slot] = r.ID
		}
	}
	out := []ChatEntry{}
	for i, r := range rows {
		card := parsed[i]
		if card.Text == "" || (card.Slot != "" && lastSlot[card.Slot] != r.ID) {
			continue
		}
		cc := &ChatCard{Kind: string(card.Kind), Version: card.Version, Buttons: []ChatButton{}}
		for _, btn := range card.Buttons {
			cc.Buttons = append(cc.Buttons, ChatButton{Action: btn.Action, Label: btn.Label})
		}
		who := "lead"
		if card.Slot != "" {
			who = "factory"
		}
		out = append(out, ChatEntry{At: r.CreatedAt.Time, Who: who, Text: b.cardText(card.Text), Card: cc, Key: "c" + strconv.FormatInt(r.ID, 10)})
	}
	return out
}

// cardText is a card's text as the owner reads it in the browser: the chat escaping undone (React
// shows text as is, so "&amp;" would show), secrets masked and door actor ids replaced.
func (b *Book) cardText(text string) string {
	return noDoorIDs(b.Mask.String(chatapi.Unescape(text)))
}

func (s *server) chatChannel(w http.ResponseWriter, r *http.Request) {
	v, err := s.b.ChatChannel(r.Context(), r.PathValue("tenant"))
	reply(w, err, v)
}

func (s *server) chatThread(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("task"), 10, 64)
	if err != nil || id < 1 {
		problem(w, http.StatusBadRequest, "bad-task", "Bad request", "the task is a number above 0")
		return
	}
	var after time.Time
	if a := r.URL.Query().Get("after"); a != "" {
		if after, err = time.Parse(time.RFC3339Nano, a); err != nil {
			problem(w, http.StatusBadRequest, "bad-after", "Bad request", "after is the time of the last entry read, RFC 3339")
			return
		}
	}
	v, err := s.b.ChatThread(r.Context(), r.PathValue("tenant"), id, after)
	reply(w, err, v)
}
