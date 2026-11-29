package dispatch

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Review of #526: a later spec that leaves `merge` out keeps the owner's earlier choice; a later
// explicit choice wins; a copied choice on a task the spec made counts.
func TestOwnerMergesReadsTheLatestChoice(t *testing.T) {
	t.Parallel()
	ev := func(kind, payload string) bookdb.BookEvent {
		return bookdb.BookEvent{Kind: kind, Payload: []byte(payload)}
	}
	cases := []struct {
		name   string
		events []bookdb.BookEvent
		want   bool
	}{
		{"no spec", nil, false},
		{"owner", []bookdb.BookEvent{ev(eventLeadSpec, `{"merge":"owner"}`)}, true},
		{"respec without merge keeps owner", []bookdb.BookEvent{ev(eventLeadSpec, `{"merge":"owner"}`), ev(eventLeadSpec, `{"title":"x"}`)}, true},
		{"later factory wins", []bookdb.BookEvent{ev(eventLeadSpec, `{"merge":"owner"}`), ev(eventLeadSpec, `{"merge":"factory"}`)}, false},
		{"copied to a child", []bookdb.BookEvent{ev(eventMergeChosen, `{"merge":"owner"}`)}, true},
	}
	for _, c := range cases {
		if got := ownerMerges(c.events); got != c.want {
			t.Errorf("%s: %t, want %t", c.name, got, c.want)
		}
	}
}
