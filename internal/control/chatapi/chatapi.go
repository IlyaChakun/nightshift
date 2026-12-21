// Package chatapi is chat as the conductor uses it (design section 7): it posts cards and reads
// what people did. The chat app adapter, the inbox door in the book and the twin implement it; concrete
// adapters live in internal/adapters and are chosen by name from tenant.yaml. It also holds the
// chat text rules that doors and the conductor share: titles and the language of fixed texts.
package chatapi

import (
	"context"
	"strings"
	"time"
)

// InboxEventCard is the book event kind of a card the inbox door stored (ADR 0006); the doors
// read pending cards back by it.
const InboxEventCard = "inbox.card"

// InboxChannel is the thread channel of every inbox thread.
const InboxChannel = "inbox"

// Chat posts cards and streams owner events. A chat adapter without its own
// app may post cards as pull request comments.
type Chat interface {
	Post(ctx context.Context, c Card) (MessageRef, error)
	Events(ctx context.Context) (<-chan ChatEvent, error)
}

// Reactor is implemented by chat adapters that can put an emoji reaction on a message.
// It is separate from Chat so an adapter without reactions (github-only) needs no stub.
type Reactor interface {
	React(ctx context.Context, msg MessageRef, emoji string) error
}

// Settler is implemented by chat adapters that can change a card already posted: after a
// person's click is taken, the card shows the choice and loses its buttons (owner, 2026-11-29).
type Settler interface {
	Settle(ctx context.Context, s Settle) error
}

// Settle names the card message a click was taken on, the word the note starts with, in the chat
// language ("Chosen"), and the click that was applied: its action and who pressed it. A later click
// on the same card that was refused does not change what the card shows.
type Settle struct {
	Card   MessageRef `json:"card"`
	Note   string     `json:"note"`
	Action string     `json:"action"`
	User   string     `json:"user"`
}

// CardKind is one of the four message types of Lead (design section 7), or the spec card that the
// conductor posts when a spec waits for the owner's Approve.
type CardKind string

// Card kinds.
const (
	CardQuestion       CardKind = "question"
	CardDecisionNeeded CardKind = "decision_needed"
	CardReady          CardKind = "ready_for_acceptance"
	CardBlocker        CardKind = "blocker_or_summary"
	CardSpec           CardKind = "spec_for_approval"
)

// Card is one message with optional buttons. Version rejects clicks on stale
// cards.
type Card struct {
	Tenant  string     `json:"tenant"`
	TaskID  string     `json:"task_id"`
	Version int        `json:"version"`
	Kind    CardKind   `json:"kind"`
	Text    string     `json:"text"`
	Buttons []Button   `json:"buttons,omitempty"`
	Thread  MessageRef `json:"thread"`
	// Settles, when set, marks the clicked card as decided before this card is posted.
	Settles *Settle `json:"settles,omitempty"`
	// Slot, when set, names one message that later cards with the same slot edit in place (the
	// task's status line); an adapter that cannot edit posts each card. A card older than the one
	// the slot shows, by Version, changes nothing.
	Slot string `json:"slot,omitempty"`
	// Delivery identifies the outbox message that carries the card; the sender sets it, so an
	// adapter can tell a redelivery from a new card with the same text.
	Delivery int64 `json:"delivery,omitempty"`
}

// Button is an action on a card.
type Button struct {
	Action string `json:"action"` // approve, review, edit, reject, merge, rollback
	Label  string `json:"label"`
}

// MessageRef points to a chat message or thread.
type MessageRef struct {
	Channel string `json:"channel"`
	ID      string `json:"id"`
}

// ChatEventKind classifies incoming chat events.
type ChatEventKind string

// Chat event kinds.
const (
	ChatMessage  ChatEventKind = "message"
	ChatButton   ChatEventKind = "button"
	ChatCommand  ChatEventKind = "command"
	ChatReaction ChatEventKind = "reaction"
	ChatHomeOpen ChatEventKind = "home_opened"
)

// ChatEvent is something a person did in chat.
type ChatEvent struct {
	Kind        ChatEventKind `json:"kind"`
	User        string        `json:"user"` // checked against owner and approvers
	Thread      MessageRef    `json:"thread"`
	MessageID   string        `json:"message_id,omitempty"` // unique per message; replies are keyed by it; for a button, the clicked card
	Text        string        `json:"text,omitempty"`
	Action      string        `json:"action,omitempty"`
	TaskID      string        `json:"task_id,omitempty"`
	CardVersion int           `json:"card_version,omitempty"`
	// Source is the door the event came through: empty or "chat" for the chat app, "cli", "mcp"
	// or "mcp-remote" for the inbox doors (ADR 0006). It is recorded with the decision.
	Source string    `json:"source,omitempty"`
	At     time.Time `json:"at"`
}

// Escape turns the three characters chat markup reads as control (`<!channel>`, `<url|text>`)
// into entities, so a fact or a repo entry cannot ping a channel or hide a link.
func Escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// Unescape undoes Escape, for a reader that is not chat markup: a door, a web page.
func Unescape(s string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(s)
}
