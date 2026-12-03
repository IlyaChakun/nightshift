package dispatch_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// TestAnOptionPickIsNotAnOwnerNumber (N19 live check, 2026-12-03): the owner answered a Lead card
// with options by its number, and the coverage check sent the spec back for "1". A pick up to the
// card's option count is taken out; a number beyond it, a section number, a number in a message
// that answers no options, and the rest of the answer stay.
func TestAnOptionPickIsNotAnOwnerNumber(t *testing.T) {
	ev := func(kind, text string) bookdb.BookEvent {
		p, _ := json.Marshal(map[string]string{"text": text})
		return bookdb.BookEvent{Kind: kind, Payload: p}
	}
	card := bookdb.BookEvent{Kind: "lead.reply", Payload: []byte(`{"text":"Which export?\n1. CSV only (recommended)\n2. CSV and PDF","options":2}`)}
	spec := json.RawMessage(`{"title":"feat: export CSV","goal":"Export the report as CSV.","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"t"}]}`)
	cases := []struct {
		answer string
		want   string
	}{
		{"1, PDF не нужен", "PDF"},
		{"1 — да", ""},
		{"Давай 2", ""},
		{"2.", ""},
		{"3, keep 3 rows", "3"},              // no option 3: both stay numbers
		{"1.2 of the guide is wrong", "1.2"}, // a section, not a pick
		{"15 rows", "15"},
		{"2% max", "2%"},      // a value, not a pick (review of #590)
		{"1-2 days", "1|2"},   // a range, not a pick
		{"limit 2 rows", "2"}, // the number does not end the answer
		{"1,000 rows max", "1000"},
		{"1 - 2 days", "1|2"},
		{"1—да", ""},
	}
	for _, c := range cases {
		owner := dispatch.OwnerAnswers([]bookdb.BookEvent{ev("task_created", "Add export"), card, ev("owner_message", c.answer)})
		if got := strings.Join(dispatch.CoverageMisses(owner, spec), "|"); got != c.want {
			t.Errorf("%q: misses %q, want %q", c.answer, got, c.want)
		}
	}
	// Only the first answer after the card is a pick; a later message keeps its number.
	owner := dispatch.OwnerAnswers([]bookdb.BookEvent{ev("task_created", "Add export"), card, ev("owner_message", "1"), ev("owner_message", "2 — retries max")})
	if got := dispatch.CoverageMisses(owner, spec); strings.Join(got, "|") != "2" {
		t.Errorf("a later message: misses %q, want 2", got)
	}
	// An answer without a number does not use up the pick.
	owner = dispatch.OwnerAnswers([]bookdb.BookEvent{ev("task_created", "Add export"), card, ev("owner_message", "ok, one moment"), ev("owner_message", "2")})
	if got := dispatch.CoverageMisses(owner, spec); len(got) != 0 {
		t.Errorf("a pick after an ack: misses %q", got)
	}
	// A Lead reply with a numbered list in its text but no options is no card to pick from.
	owner = dispatch.OwnerAnswers([]bookdb.BookEvent{ev("task_created", "Add export"), ev("lead.reply", "Steps:\n1. read\n2. write"), ev("owner_message", "1 — да")})
	if got := dispatch.CoverageMisses(owner, spec); strings.Join(got, "|") != "1" {
		t.Errorf("no options: misses %q, want 1", got)
	}
}
