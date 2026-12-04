package doors

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Review of W11a: a status line queued after Lead's question hid the question from the inbox.
func TestPendingCardSkipsStatusLines(t *testing.T) {
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	row := func(id int64, payload string, minutes int) bookdb.ListTaskChatCardsRow {
		return bookdb.ListTaskChatCardsRow{ID: id, Payload: []byte(payload), CreatedAt: pgtype.Timestamptz{Time: at.Add(time.Duration(minutes) * time.Minute), Valid: true}}
	}
	cards := []bookdb.ListTaskChatCardsRow{
		row(1, `{"kind":"question","version":3,"text":"Which page?"}`, 0),
		row(2, `{"kind":"blocker_or_summary","version":3,"slot":"status:7","text":"Status"}`, 1),
	}
	p, ok := pendingCard(bookdb.BookTask{ID: 7, Title: "t"}, nil, cards)
	if !ok || p.Text != "Which page?" || p.Version != 3 {
		t.Fatalf("pending %+v, %v; want the question", p, ok)
	}
	owner := []bookdb.BookEvent{{Kind: "owner_message", CreatedAt: pgtype.Timestamptz{Time: at.Add(30 * time.Second), Valid: true}}}
	if _, ok := pendingCard(bookdb.BookTask{ID: 7}, owner, cards); ok {
		t.Fatal("an answered question still waits")
	}
	if _, ok := pendingCard(bookdb.BookTask{ID: 7}, nil, cards[1:]); ok {
		t.Fatal("a status line alone waits")
	}
}
