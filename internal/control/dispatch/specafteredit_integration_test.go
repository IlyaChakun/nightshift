package dispatch_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/doors"
)

// Regression (journey owner-question, 2026-12-02): the owner pressed Edit with a question, Lead
// answered it without a spec, and the task sat in grilling with no card to press. Now the first
// such answer goes back to Lead, and a second one reaches the owner with the earlier spec and its
// buttons, so the task is back in `spec`.
func TestAnswerWithoutASpecAfterEditKeepsTheSpecCard(t *testing.T) {
	r, rec := leadRig(t)
	ctx := t.Context()
	r.advance()
	r.leadSays(leadSpecReady)
	r.advance()
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "edit", TaskID: itoa(r.task.ID), CardVersion: int(r.task.Version)}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.say("owner_message", "Which file will you add, and will you post the PR link?")
	r.advance()
	if p := string(r.leadJob().Payload); !strings.Contains(p, "Your last spec was sent back") {
		t.Fatalf("the prompt after Edit does not ask for the spec again: %s", p)
	}
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	before := len(rec.cards)
	answer := `{"type":"blocker_or_summary","text":"I add docs/prd/csv.md and post the PR link in this thread."}`
	r.leadSays(answer)
	r.advance() // sends it back
	r.advance() // queues the correction
	if j := r.leadJob(); j.State != "queued" || !strings.Contains(string(j.Payload), "neither a spec nor a question") {
		t.Fatalf("the correction job is %s: %s", j.State, j.Payload)
	}
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if len(rec.cards) != before {
		t.Fatalf("the owner saw the answer that went back: %+v", rec.last())
	}
	r.leadSays(answer)
	r.advance()
	if r.task.State != "spec" {
		t.Fatalf("after the second answer without a spec the task is in %s", r.task.State)
	}
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	card := rec.last()
	if len(card.Buttons) != 3 || !strings.Contains(card.Text, "post the PR link") || !strings.Contains(card.Text, "AC-1") ||
		!strings.Contains(card.Text, "earlier one, unchanged") || card.Version != int(r.task.Version) {
		t.Fatalf("card after the answer: %+v (task version %d)", card, r.task.Version)
	}
	if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "approve", TaskID: itoa(r.task.ID), CardVersion: card.Version}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.State == "spec" || r.task.State == "grilling" {
		t.Fatalf("Approve on the shown spec left the task in %s", r.task.State)
	}
}

// A question after Edit is a fair reply: the owner answers it, so it is not sent back.
func TestQuestionAfterEditReachesTheOwner(t *testing.T) {
	r, rec := leadRig(t)
	ctx := t.Context()
	r.advance()
	r.leadSays(leadSpecReady)
	r.advance()
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "edit", TaskID: itoa(r.task.ID), CardVersion: int(r.task.Version)}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.say("owner_message", "change the columns")
	r.advance()
	r.leadSays(`{"type":"question","understood":"The owner wants other columns.","text":"Which columns?","options":[{"label":"All"},{"label":"Visible only"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"}}`)
	r.advance()
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	asked := false
	for _, c := range rec.all() {
		asked = asked || strings.Contains(c.Text, "Which columns?") && !strings.Contains(c.Text, "AC-1")
	}
	if !asked || r.task.State != "grilling" {
		t.Fatalf("the question did not reach the owner (task in %s): %+v", r.task.State, rec.all())
	}
}
