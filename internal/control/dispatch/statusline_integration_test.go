package dispatch_test

import (
	"strings"
	"testing"

	codefake "github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
)

// T4 (owner, 2026-11-29): after Approve the thread was silent. Each step the task reaches queues
// the status message for one slot, which the chat edits in place, and the last one says merged.
func TestTheTaskThreadShowsOneStatusMessage(t *testing.T) {
	r := threadRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.toReady()
	r.advance()
	r.advance()
	cards := r.cardsKeyed("status:%")
	if len(cards) < 3 {
		t.Fatalf("%d status cards, want one per step reached", len(cards))
	}
	slot := cards[0].Slot
	for _, c := range cards {
		if c.Slot == "" || c.Slot != slot || c.Thread != (chatapi.MessageRef{Channel: "C1", ID: "1.0"}) {
			t.Fatalf("status card %+v, want slot %q in the task thread", c, slot)
		}
	}
	if first := cards[0].Text; !strings.Contains(first, "✱ *Builder writes the code*") && !strings.Contains(first, "✱ *Spec approved") {
		t.Fatalf("first status:\n%s", first)
	}
	if last := cards[len(cards)-1].Text; !strings.HasSuffix(last, "✓ Merged") || strings.Contains(last, "✱") {
		t.Fatalf("last status:\n%s", last)
	}
}

// T4: a task that has not moved for long in a working step gets one note, and not every tick.
func TestAStalledTaskTellsItsThreadOnce(t *testing.T) {
	r := threadRig(t, "en")
	r.advance() // queued -> building, Builder's job queued
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET updated_at = now() - interval '2 hours' WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	r.advance()
	notes := r.cardsKeyed("stalled:%")
	if len(notes) != 1 || !strings.Contains(notes[0].Text, "has not moved for 45 minutes") {
		t.Fatalf("stall notes %+v, want one", notes)
	}
}

// Review of the status line: a team merge ends the status message at "Merged" too, and a task
// that waits for the team is not reported as stalled.
func TestATeamTaskEndsItsStatusAndWaitsWithoutAStallNote(t *testing.T) {
	r := threadRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "team")
	r.toReview("feature.txt")
	r.advance()
	r.twin.AddReview("example/app", 1, codefake.Review{User: "lead", State: "approved", CommitSHA: r.task.HeadSha.String})
	r.advance()
	r.advance() // ready -> handed_off
	if r.task.State != "handed_off" {
		t.Fatalf("task in %s, want handed_off", r.task.State)
	}
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET updated_at = now() - interval '2 hours' WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	if n := len(r.cardsKeyed("stalled:%")); n != 0 {
		t.Fatalf("%d stall notes for a task that waits for the team", n)
	}
	r.twin.Merge("example/app", 1)
	r.advance()
	cards := r.cardsKeyed("status:%")
	if last := cards[len(cards)-1].Text; !strings.HasSuffix(last, "✓ Merged") || strings.Contains(last, "✱") {
		t.Fatalf("last status after a team merge:\n%s", last)
	}
}

// Live on 2026-11-29: a task stuck in building escalated, and the same tick also sent the stall
// note ("the factory keeps trying") beside the "Decision needed" card.
func TestATaskEscalatedInTheTickGetsNoStallNote(t *testing.T) {
	r := threadRig(t, "en")
	r.advance() // queued -> building, Builder's job queued
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, r.lastJob().ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET updated_at = now() - interval '2 hours' WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	if r.task.State != "escalated" {
		t.Fatalf("task in %s, want escalated", r.task.State)
	}
	if notes := r.cardsKeyed("stalled:%"); len(notes) != 0 {
		t.Fatalf("stall notes %+v beside the decision card", notes)
	}
}

// Review of #535: a step that fails on every tick is a stall too, and still gets its one note.
func TestAStepThatKeepsFailingStillGetsTheStallNote(t *testing.T) {
	r := threadRig(t, "en")
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET state = 'checks', head_sha = NULL, updated_at = now() - interval '2 hours' WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	r.reload()
	for range 2 {
		if err := r.c.Advance(t.Context(), r.tenant, r.task); err == nil {
			t.Fatal("a task in checks without a head must fail its step")
		}
	}
	if notes := r.cardsKeyed("stalled:%"); len(notes) != 1 {
		t.Fatalf("stall notes %+v, want one", notes)
	}
}

// Owner, 2026-11-29 (#1030 on tag .5): the status kept "✱ Builder writes the code" while the task
// waited for the owner's decision. Escalating pauses the status; Continue starts the step again.
func TestAnEscalationPausesTheStatusAndContinueResumesIt(t *testing.T) {
	r := threadRig(t, "en")
	r.advance() // queued -> building
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, r.lastJob().ID); err != nil {
		t.Fatal(err)
	}
	r.advance()
	if r.task.State != "escalated" {
		t.Fatalf("task in %s, want escalated", r.task.State)
	}
	cards := r.cardsKeyed("status:%")
	if last := cards[len(cards)-1].Text; !strings.Contains(last, "⏸ *Waits for your decision* (at \"Builder writes the code\"") || strings.Contains(last, "✱") {
		t.Fatalf("status of an escalated task:\n%s", last)
	}
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Continue, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	cards = r.cardsKeyed("status:%")
	if last := cards[len(cards)-1].Text; !strings.Contains(last, "✱ *Builder writes the code*") || strings.Contains(last, "⏸") {
		t.Fatalf("status after Continue:\n%s", last)
	}
}
