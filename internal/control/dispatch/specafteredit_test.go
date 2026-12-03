package dispatch

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/leadreply"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (journey owner-question, 2026-12-02): after Edit, a reply that neither asks nor
// carries a spec leaves the owner nothing to press.
func TestSpecLostOnlyAfterASpecAndWithoutAQuestion(t *testing.T) {
	spec := []bookdb.BookEvent{{Kind: eventLeadSpec, Payload: []byte(`{"title":"x"}`)}}
	grilling := bookdb.BookTask{State: "grilling"}
	for _, tc := range []struct {
		name   string
		task   bookdb.BookTask
		events []bookdb.BookEvent
		reply  leadreply.Reply
		ready  bool
		want   bool
	}{
		{"answer after edit", grilling, spec, leadreply.Reply{Type: "blocker_or_summary"}, false, true},
		{"ready for acceptance after edit", grilling, spec, leadreply.Reply{Type: "ready_for_acceptance"}, false, true},
		{"question after edit", grilling, spec, leadreply.Reply{Type: "question"}, false, false},
		{"decision after edit", grilling, spec, leadreply.Reply{Type: "decision_needed"}, false, false},
		{"a new spec", grilling, spec, leadreply.Reply{Type: "blocker_or_summary"}, true, false},
		{"no spec yet", grilling, nil, leadreply.Reply{Type: "blocker_or_summary"}, false, false},
		{"a duplicate", grilling, spec, leadreply.Reply{Type: "blocker_or_summary", DuplicateOf: 7}, false, false},
		{"doc_checks after a partial move", bookdb.BookTask{State: "doc_checks"}, spec, leadreply.Reply{Type: "blocker_or_summary"}, false, true},
		{"not grilling", bookdb.BookTask{State: "idea"}, spec, leadreply.Reply{Type: "blocker_or_summary"}, false, false},
	} {
		if got := specLost(tc.task, tc.events, tc.reply, tc.ready); got != tc.want {
			t.Errorf("%s: specLost = %v, want %v", tc.name, got, tc.want)
		}
	}
	if editNote(grilling, spec) == "" || editNote(grilling, nil) != "" {
		t.Error("editNote must speak only on a task whose spec went back")
	}
}
