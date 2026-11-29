package dispatch_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	codefake "github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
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

// escalate fails the Builder job of a fresh rig and ticks the task into escalated.
func escalateBuilding(t *testing.T, r *rig) {
	t.Helper()
	r.advance() // queued -> building
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, r.lastJob().ID); err != nil {
		t.Fatal(err)
	}
	r.advance()
	if r.task.State != "escalated" {
		t.Fatalf("task in %s, want escalated", r.task.State)
	}
}

// Review of #536: Revisit and Cancel took the task off the steps and its status message kept
// "⏸ Waits for your decision". It now closes with where the task went.
func TestAStatusClosesWhenTheTaskLeavesTheSteps(t *testing.T) {
	t.Run("revisit", func(t *testing.T) { revisitClosesTheStatus(t) })
	t.Run("cancel", func(t *testing.T) { cancelClosesTheStatus(t) })
}

func revisitClosesTheStatus(t *testing.T) {
	r := threadRig(t, "en")
	escalateBuilding(t, r)
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Revisit, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	cards := r.cardsKeyed("status:%")
	if last := cards[len(cards)-1].Text; !strings.Contains(last, "↩ *Back with Lead for the spec*") || strings.Contains(last, "⏸") {
		t.Fatalf("status after Revisit:\n%s", last)
	}
}

func cancelClosesTheStatus(t *testing.T) {
	r := threadRig(t, "en")
	escalateBuilding(t, r)
	moved, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Cancel, Actor: "owner", Profile: flow.Solo})
	if err != nil {
		t.Fatal(err)
	}
	dispatch.ShowStatus(t.Context(), r.c.Pool, r.c.Outbox, r.tenant, moved)
	cards := r.cardsKeyed("status:%")
	if last := cards[len(cards)-1].Text; !strings.Contains(last, "✕ *Canceled*") {
		t.Fatalf("status after Cancel:\n%s", last)
	}
}

// Review of #536: a task that never left the spec gets no status message when it goes back to
// grilling or is canceled.
func TestAnUnapprovedTaskGetsNoClosingStatus(t *testing.T) {
	r := threadRig(t, "en")
	task, err := bookdb.New(r.c.Pool).CreateTask(t.Context(), bookdb.CreateTaskParams{Tenant: r.task.Tenant, Repo: r.task.Repo, Title: "Never approved", ThreadRef: pgtype.Text{String: "C1/2.0", Valid: true}})
	if err != nil {
		t.Fatal(err)
	}
	if task, err = r.c.Mover.Apply(t.Context(), flow.Move{TaskID: task.ID, Event: flow.Cancel, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	dispatch.ShowStatus(t.Context(), r.c.Pool, r.c.Outbox, r.tenant, task)
	var n int
	if err := r.c.Pool.QueryRow(t.Context(), `SELECT count(*) FROM book.outbox WHERE task_id = $1 AND idempotency_key LIKE 'status:%'`, task.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d status cards for an unapproved task (%v), want 0", n, err)
	}
}

// Live on 2026-11-29: a factory-merged task ticked "✓ Waiting for a person's Approve", which it
// never did.
func TestAMergeWithoutAPersonLeavesOutTheirStep(t *testing.T) {
	r := threadRig(t, "en")
	r.withGate(config.Review{Mode: "blast_radius", Actions: map[string]string{"low": "auto"}}, "solo")
	r.toReview("docs/guides/x.md")
	r.passReview()
	for range 4 {
		if r.task.State == string(flow.Released) {
			break
		}
		r.advance()
	}
	if r.task.State != string(flow.Released) {
		t.Fatalf("task in %s, want released", r.task.State)
	}
	var reviewed bool
	if err := r.c.Pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM book.events WHERE task_id = $1 AND kind = 'task.moved' AND payload->>'to' = 'human_review')`, r.task.ID).Scan(&reviewed); err != nil {
		t.Fatal(err)
	}
	if reviewed {
		t.Fatal("the rig's solo merge went through a person's review; this test needs one without")
	}
	cards := r.cardsKeyed("status:%")
	last := cards[len(cards)-1].Text
	if !strings.HasSuffix(last, "✓ Merged") || strings.Contains(last, "Waiting for a person's Approve") {
		t.Fatalf("final status:\n%s", last)
	}
}

// Review of #536: the decision card went with the caller's transaction and the status did not,
// so a rolled-back escalation still edited the status. Both now go with it.
func TestTheEscalationStatusGoesWithItsTransaction(t *testing.T) {
	r := threadRig(t, "en")
	escalateBuilding(t, r)
	count := func() int {
		var n int
		if err := r.c.Pool.QueryRow(t.Context(), `SELECT count(*) FROM book.outbox WHERE task_id = $1 AND idempotency_key LIKE 'status:%'`, r.task.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	task := r.task
	task.Version += 100 // a version with no status yet, as a new escalation would have
	tx, err := r.c.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.c.AskReleaseDecision(t.Context(), bookdb.New(tx), r.tenant, task); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != before {
		t.Fatalf("%d status cards after a rolled-back escalation, want %d", n, before)
	}
	if err := r.c.AskReleaseDecision(t.Context(), bookdb.New(r.c.Pool), r.tenant, task); err != nil {
		t.Fatal(err)
	}
	cards := r.cardsKeyed("status:%")
	if last := cards[len(cards)-1].Text; len(cards) != before+1 || !strings.Contains(last, "⚠ *Merged, but the release failed") || strings.Contains(last, "⏸") {
		t.Fatalf("status of a merged change whose release failed: %+v", cards)
	}
}

// Review of #536: a task of a multi-task spec starts queued with no approval of its own, and its
// status message kept its step after a Cancel.
func TestASiblingTaskClosesItsStatusToo(t *testing.T) {
	r := threadRig(t, "en")
	sib, err := bookdb.New(r.c.Pool).CreateSpecTask(t.Context(), bookdb.CreateSpecTaskParams{Tenant: r.task.Tenant, Repo: r.task.Repo, Title: "Second part", ThreadRef: r.task.ThreadRef})
	if err != nil {
		t.Fatal(err)
	}
	if sib, err = r.c.Mover.Apply(t.Context(), flow.Move{TaskID: sib.ID, Event: flow.Cancel, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	dispatch.ShowStatus(t.Context(), r.c.Pool, r.c.Outbox, r.tenant, sib)
	var text string
	if err := r.c.Pool.QueryRow(t.Context(), `SELECT payload->>'text' FROM book.outbox WHERE task_id = $1 AND idempotency_key LIKE 'status:%' ORDER BY id DESC LIMIT 1`, sib.ID).Scan(&text); err != nil || !strings.Contains(text, "✕ *Canceled*") {
		t.Fatalf("status of a canceled sibling %q (%v), want canceled", text, err)
	}
}
