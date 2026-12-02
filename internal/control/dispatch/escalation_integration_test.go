package dispatch_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	deployfake "github.com/ilyachakun/nightshift/internal/adapters/deploy/fake"
	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// decisionCards are the "Decision needed" cards queued for the rig's task.
func (r *rig) decisionCards() []chatapi.Card { return r.cardsKeyed("escalated:%") }

// lastMove is the flow event of the task's last recorded move.
func (r *rig) lastMove() string {
	r.t.Helper()
	events, err := r.q.ListTaskEvents(r.t.Context(), pgtype.Int8{Int64: r.task.ID, Valid: true})
	if err != nil {
		r.t.Fatal(err)
	}
	last := ""
	for _, e := range events {
		var p struct {
			Event string `json:"event"`
		}
		if e.Kind == "task.moved" && json.Unmarshal(e.Payload, &p) == nil {
			last = p.Event
		}
	}
	return last
}

func escalationRig(t *testing.T, lang string) *rig {
	t.Helper()
	r := newRig(t)
	r.c.Outbox = &outbox.Outbox{Pool: r.c.Pool, Mask: mask.NewMasker()}
	r.c.ChatLanguage = lang
	r.tenant.People.Owner.Chat = "U1"
	return r
}

// T4, regression of V4 on the Mac (2026-11-28): an acceptance the Verifier escalated reached
// `escalated` as budget_exhausted and the owner heard nothing. It now moves as `escalate` and
// queues one "Decision needed" card with the reason, the preview, the screenshots and the
// three ways on.
func TestAnEscalatedAcceptanceAsksTheOwner(t *testing.T) {
	for lang, want := range map[string]string{"en": "needs your decision", "ru": "нужно ваше решение"} {
		t.Run(lang, func(t *testing.T) {
			r := escalationRig(t, lang)
			r.withVerifier()
			r.toAcceptance()
			r.completeAcceptance(`{"verdict":"escalate","summary":"two scenarios need a shell","escalation_reason":"two scenarios cannot be observed in the preview"}`)
			r.advance()
			r.advance() // a later tick queues no second card
			if r.task.State != string(flow.Escalated) || r.lastMove() != string(flow.Escalate) {
				t.Fatalf("task in %s after %s, want escalated after escalate", r.task.State, r.lastMove())
			}
			checkDecisionCard(t, r, want)
		})
	}
}

// checkDecisionCard checks the one decision card of an escalated acceptance.
func checkDecisionCard(t *testing.T, r *rig, want string) {
	t.Helper()
	cards := r.decisionCards()
	if len(cards) != 1 {
		t.Fatalf("%d decision cards, want 1", len(cards))
	}
	c := cards[0]
	var actions []string
	for _, b := range c.Buttons {
		actions = append(actions, b.Action)
	}
	if c.Kind != chatapi.CardDecisionNeeded || c.Thread.Channel != "U1" || c.Version != int(r.task.Version) ||
		strings.Join(actions, ",") != "continue,revisit,cancel_task" {
		t.Fatalf("card %+v", c)
	}
	for _, s := range []string{want, "cannot be observed in the preview", ".preview.invalid", "/evidence/01.png"} {
		if !strings.Contains(c.Text, s) {
			t.Errorf("the card misses %q:\n%s", s, c.Text)
		}
	}
	if strings.Contains(c.Text, hiddenStep) || strings.Contains(c.Text, "scenarios.json") {
		t.Errorf("the card shows a hidden scenario:\n%s", c.Text)
	}
}

// An escalation reason that quotes a hidden scenario reaches the chat as the ids it names, and
// as a fixed sentence when it names none.
func TestAnEscalationReasonThatQuotesAScenarioIsWithheld(t *testing.T) {
	for reason, want := range map[string]string{"HS-1 cannot be checked: " + hiddenStep: "could not check hidden scenarios HS-1", "cannot check that " + hiddenStep: "its text is not shown"} {
		t.Run(want, func(t *testing.T) { checkWithheldReason(t, reason, want) })
	}
}

func checkWithheldReason(t *testing.T, reason, want string) {
	t.Helper()
	r := escalationRig(t, "en")
	r.withVerifier()
	r.toAcceptance()
	r.completeAcceptance(`{"verdict":"escalate","summary":"x","escalation_reason":"` + reason + `"}`)
	r.advance()
	cards := r.decisionCards()
	if len(cards) != 1 || strings.Contains(cards[0].Text, hiddenStep) || !strings.Contains(cards[0].Text, want) {
		t.Fatalf("reason %q: cards %+v", reason, cards)
	}
}

// A failed Builder job escalates with a card too, and the owner's click on it moves the task.
func TestTheOwnerDecidesAnEscalatedTask(t *testing.T) {
	for action, want := range map[string]flow.State{"continue": flow.Building, "revisit": flow.Grilling, "cancel_task": flow.Canceled} {
		t.Run(action, func(t *testing.T) {
			r := escalationRig(t, "en")
			r.task.ThreadRef = pgtype.Text{String: "C1/1.0", Valid: true}
			if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET thread_ref = $2 WHERE id = $1`, r.task.ID, r.task.ThreadRef.String); err != nil {
				t.Fatal(err)
			}
			r.advance() // queues the Builder job
			if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, r.lastJob().ID); err != nil {
				t.Fatal(err)
			}
			r.advance()
			cards := r.decisionCards()
			if r.task.State != string(flow.Escalated) || len(cards) != 1 || cards[0].Thread.Channel != "C1" || !strings.Contains(cards[0].Text, "job failed") {
				t.Fatalf("task in %s, cards %+v", r.task.State, cards)
			}
			inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
			if err := inbox.Handle(t.Context(), r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: action, TaskID: itoa(r.task.ID), CardVersion: cards[0].Version}); err != nil {
				t.Fatal(err)
			}
			r.reload()
			if r.task.State != string(want) {
				t.Fatalf("%s left the task in %s, want %s", action, r.task.State, want)
			}
		})
	}
}

// The escalation buttons do nothing on a task that is not escalated.
func TestEscalationButtonsNeedAnEscalatedTask(t *testing.T) {
	r := escalationRig(t, "en")
	r.advance() // building
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	for _, action := range []string{"continue", "revisit"} {
		if err := inbox.Handle(t.Context(), r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: action, TaskID: itoa(r.task.ID), CardVersion: int(r.task.Version)}); err != nil {
			t.Fatal(err)
		}
	}
	r.reload()
	if r.task.State != string(flow.Building) {
		t.Fatalf("a click moved a building task to %s", r.task.State)
	}
}

// moveOutside moves the rig's task from state with e through the Mover alone, like a package that
// escalates without the conductor's card (the merge train sending a task back with its budget
// spent), and returns the task's cards after the next sweep.
func (r *rig) moveOutside(state flow.State, e flow.Event) []chatapi.Card {
	r.t.Helper()
	if _, err := r.c.Pool.Exec(r.t.Context(), `UPDATE book.tasks SET state = $2 WHERE id = $1`, r.task.ID, string(state)); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.c.Mover.Apply(r.t.Context(), flow.Move{TaskID: r.task.ID, Event: e, Actor: "system", Profile: flow.Solo}); err != nil {
		r.t.Fatal(err)
	}
	r.reload()
	if len(r.decisionCards()) != 0 {
		r.t.Fatal("a card before the sweep")
	}
	if err := r.c.AskEscalated(r.t.Context(), r.tenant); err != nil {
		r.t.Fatal(err)
	}
	if err := r.c.AskEscalated(r.t.Context(), r.tenant); err != nil { // a second sweep adds nothing
		r.t.Fatal(err)
	}
	return r.decisionCards()
}

// Review of #491: an escalation outside the conductor's own moves still reaches the owner, with
// the budget as its cause.
func TestTheSweepAsksForAnEscalationWithoutACard(t *testing.T) {
	r := escalationRig(t, "en")
	cards := r.moveOutside(flow.Building, flow.BudgetExhausted)
	if r.task.State != string(flow.Escalated) || len(cards) != 1 || len(cards[0].Buttons) != 3 ||
		!strings.Contains(cards[0].Text, "budget is used up") || strings.Contains(cards[0].Text, "recorded no reason") {
		t.Fatalf("task in %s, cards %+v", r.task.State, cards)
	}
}

// Review of #491: a release that failed its smoke with nothing to roll back to is merged
// already, so its card offers no button that would rework or cancel it.
func TestAMergedEscalationOffersNoButtons(t *testing.T) {
	r := escalationRig(t, "en")
	cards := r.moveOutside(flow.Merging, flow.InfraFailed)
	if len(cards) != 1 || len(cards[0].Buttons) != 0 || !strings.Contains(cards[0].Text, "revert pull request") {
		t.Fatalf("cards %+v", cards)
	}
}

// The sweep leaves tasks escalated before its window alone: an upgrade sends no old cards.
func TestTheSweepSkipsOldEscalations(t *testing.T) {
	r := escalationRig(t, "en")
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET state = 'escalated', updated_at = now() - interval '2 days' WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.c.AskEscalated(t.Context(), r.tenant); err != nil {
		t.Fatal(err)
	}
	if n := len(r.decisionCards()); n != 0 {
		t.Fatalf("%d cards for an old escalation", n)
	}
}

// Review of #491: red CI on a task whose budget is spent escalates it; no Builder job starts
// after the move, and the card names the budget.
func TestASpentBudgetStopsBuilderAndAsks(t *testing.T) {
	r := escalationRig(t, "en")
	r.advance() // queues the Builder job
	r.finish(r.patchFor("feature.txt", "x\n"))
	r.advance() // checks
	if _, err := r.c.Pool.Exec(t.Context(), `INSERT INTO book.budgets (task_id, max_iterations, max_tokens, max_duration, used_iterations)
		VALUES ($1, 1, 1000, interval '1 hour', 1) ON CONFLICT (task_id) DO UPDATE SET max_iterations = 1, used_iterations = 1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	before := r.lastJob().ID
	r.twin.SetChecks("example/app", r.task.HeadSha.String, fake.Check{Name: "test", Status: "completed", Conclusion: "failure", Summary: "1 test failed"})
	r.advance()
	cards := r.decisionCards()
	if r.task.State != string(flow.Escalated) || r.lastJob().ID != before || len(cards) != 1 || !strings.Contains(cards[0].Text, "budget is used up") {
		t.Fatalf("task in %s, last job %d (was %d), cards %+v", r.task.State, r.lastJob().ID, before, cards)
	}
}

// escalateByFailedJob runs the rig's task into `escalated` through a failed Builder job and
// returns the Decision needed card.
func (r *rig) escalateByFailedJob() chatapi.Card {
	r.t.Helper()
	r.advance() // queues the Builder job
	if _, err := r.c.Pool.Exec(r.t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, r.lastJob().ID); err != nil {
		r.t.Fatal(err)
	}
	r.advance()
	cards := r.decisionCards()
	if r.task.State != string(flow.Escalated) || len(cards) != 1 {
		r.t.Fatalf("task in %s, cards %+v", r.task.State, cards)
	}
	return cards[0]
}

// Regression (MCP door test 2026-11-29): on a chat app tenant the inbox was always empty, and an
// escalated task could only be decided with a chat button. The doors show the Decision needed
// card and press Continue as the owner, with the chat button's checks.
func TestTheDoorsDecideAnEscalatedTask(t *testing.T) {
	r := escalationRig(t, "en")
	ctx := t.Context()
	card := r.escalateByFailedJob()
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}

	pending, err := d.Inbox(ctx, r.tenant)
	if err != nil {
		t.Fatal(err)
	}
	var shown bool
	for _, p := range pending {
		shown = shown || (p.TaskID == r.task.ID && p.Kind == chatapi.CardDecisionNeeded && p.Version == card.Version && strings.Contains(p.Text, "job failed"))
	}
	if !shown {
		t.Fatalf("the inbox does not show the Decision needed card: %+v", pending)
	}

	other := r.tenant
	other.Name = "example-team"
	if err := d.Continue(ctx, other, r.task.ID, card.Version, "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("another tenant continued the task: %v", err)
	}
	if err := d.Cancel(ctx, other, r.task.ID, "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("another tenant canceled the task: %v", err)
	}
	if err := d.Continue(ctx, r.tenant, r.task.ID, card.Version+1, "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("a Continue on a card the owner did not read: %v", err)
	}
	if err := d.Approve(ctx, r.tenant, r.task.ID, card.Version, "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("an approval of an escalated task: %v", err)
	}
	r.reload()
	if r.task.State != string(flow.Escalated) {
		t.Fatalf("a refused call moved the task to %s", r.task.State)
	}

	if err := d.Continue(ctx, r.tenant, r.task.ID, card.Version, "mcp-remote"); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.State != string(flow.Building) {
		t.Fatalf("Continue left the task in %s", r.task.State)
	}
	if err := d.Continue(ctx, r.tenant, r.task.ID, 0, "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("a Continue on a building task: %v", err)
	}
}

// Regression (MCP door test 2026-11-29): a reply to a finished task returned ok and stored a
// message nobody reads.
func TestAReplyToAFinishedTaskIsRefused(t *testing.T) {
	r := escalationRig(t, "en")
	ctx := t.Context()
	r.escalateByFailedJob()
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := d.Reply(ctx, r.tenant, r.task.ID, "   ", "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("an empty reply: %v", err)
	}
	if err := d.Cancel(ctx, r.tenant, r.task.ID, "mcp-remote"); err != nil {
		t.Fatal(err)
	}
	before, _ := r.q.ListTaskEvents(ctx, taskID(r.task.ID))
	err := d.Reply(ctx, r.tenant, r.task.ID, "one more thing", "mcp-remote")
	if !errors.Is(err, doors.ErrDoor) || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("a reply to a canceled task: %v", err)
	}
	if after, _ := r.q.ListTaskEvents(ctx, taskID(r.task.ID)); len(after) != len(before) {
		t.Fatal("the refused reply was stored")
	}
}

// Regression (MCP door review 2026-11-29): Revisit was a chat button only. The door sends an
// escalated task's spec back to Lead with the owner's note, which wakes Lead.
//
// Regression (live check I10, 2026-11-29): a task added from the terminal has no chat thread;
// after a Revisit Lead's spec had nowhere to go, and the task stayed in grilling with an error on
// every tick. The door now gives it a thread first.
func TestTheDoorsRevisitAnEscalatedTask(t *testing.T) {
	r := escalationRig(t, "en")
	ctx := t.Context()
	card := r.escalateByFailedJob()
	if _, err := r.c.Pool.Exec(ctx, `UPDATE book.tasks SET thread_ref = NULL WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := d.Revisit(ctx, r.tenant, r.task.ID, card.Version, "", "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("a Revisit without a note: %v", err)
	}
	if err := d.Edit(ctx, r.tenant, r.task.ID, card.Version, "smaller", "mcp-remote"); !errors.Is(err, doors.ErrDoor) {
		t.Fatalf("an Edit of an escalated task: %v", err)
	}
	if err := d.Revisit(ctx, r.tenant, r.task.ID, card.Version, "Split the export in two", "mcp-remote"); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.State != string(flow.Grilling) {
		t.Fatalf("Revisit left the task in %s", r.task.State)
	}
	events, _ := r.q.ListTaskEvents(ctx, taskID(r.task.ID))
	last := events[len(events)-1]
	if last.Kind != "owner_message" || last.Actor != "mcp-remote:U1" || !strings.Contains(string(last.Payload), "Split the export in two") {
		t.Fatalf("the note is not the task's last event: %s %s %s", last.Kind, last.Actor, last.Payload)
	}
	if r.task.ThreadRef.String != "U1/" {
		t.Fatalf("the revisited task got thread %q, want the owner's chat for its first card", r.task.ThreadRef.String)
	}
	r.c.Roles["lead"] = config.Role{Name: "lead", OutputSchema: "schemas/lead-reply.json"}
	r.c.Router.Chains["lead"] = []string{"fake"}
	r.c.Validator = config.NewValidator()
	r.advance() // the note wakes Lead
	if jobs, err := r.q.ListTaskJobs(ctx, bookdb.ListTaskJobsParams{TaskID: r.task.ID, Role: "lead"}); err != nil || len(jobs) == 0 || jobs[len(jobs)-1].State != "queued" {
		t.Fatalf("no Lead job after the revisit note: %+v %v", jobs, err)
	}
	r.leadSays(`{"type":"blocker_or_summary","text":"Spec is ready.","spec_ready":true,"understood":"The owner wants a smaller export.","basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"spec":` + leadSpec + `}`)
	r.advance() // failed before: "the task has no chat thread"
	if r.task.State != string(flow.Spec) {
		t.Fatalf("after Lead's spec the task is in %s, want spec", r.task.State)
	}
}

// A Continue on a task with no chat thread gives it one, so the owner hears the answer (live
// check I10 step 3: no "Continuing with a fresh budget." for a task added from the terminal).
func TestADoorContinueGivesAThreadlessTaskAThread(t *testing.T) {
	r := escalationRig(t, "en")
	ctx := t.Context()
	card := r.escalateByFailedJob()
	if _, err := r.c.Pool.Exec(ctx, `UPDATE book.tasks SET thread_ref = NULL WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := d.Continue(ctx, r.tenant, r.task.ID, card.Version, "mcp"); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.ThreadRef.String != "U1/" {
		t.Fatalf("thread %q", r.task.ThreadRef.String)
	}
	var said bool
	for _, c := range r.cardsKeyed("button:%") {
		said = said || strings.Contains(c.Text, "fresh budget")
	}
	if !said {
		t.Fatal("no answer to the Continue")
	}
}

// T4, replay of sandbox task #1033 (live check 2026-11-29): the acceptance escalated, the owner
// pressed Continue, Builder ran on a head it had nothing to change on and the task escalated
// again. Continue now brings the preview back and runs a new acceptance on the same head, with
// no Builder job.
func TestContinueAfterAnAcceptanceEscalationRunsAcceptanceAgain(t *testing.T) {
	r := escalationRig(t, "en")
	r.withVerifier()
	r.toAcceptance()
	r.completeAcceptance(`{"verdict":"escalate","summary":"one scenario needs a person","escalation_reason":"one scenario cannot be observed in the preview"}`)
	r.advance()
	if r.task.State != string(flow.Escalated) {
		t.Fatalf("task in %s, want escalated", r.task.State)
	}
	builder, head, accepted := r.lastJob().ID, r.task.HeadSha.String, r.verifierJob().ID
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Continue, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.State != string(flow.Preview) {
		t.Fatalf("Continue moved the task to %s, want preview", r.task.State)
	}
	r.advance() // the preview is up again; a new acceptance job is queued
	if r.task.State != string(flow.Acceptance) || r.lastJob().ID != builder || r.task.HeadSha.String != head {
		t.Fatalf("task in %s on %s, last Builder job %d (was %d)", r.task.State, r.task.HeadSha.String, r.lastJob().ID, builder)
	}
	if job := r.verifierJob(); job.ID == accepted || !strings.Contains(string(job.Payload), `"mode": "acceptance"`) {
		t.Fatalf("no new acceptance job after Continue: %d %s", job.ID, job.Payload)
	}
}

// After a review escalation, Continue runs the Verifier's review again on the same head.
func TestContinueAfterAReviewEscalationReviewsAgain(t *testing.T) {
	r := escalationRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withVerifier()
	r.toReview("feature.txt")
	r.advance() // the review job is queued
	reviewed := r.verifierJob().ID
	r.verdict(`{"verdict":"escalate","summary":"the spec contradicts the owner","escalation_reason":"the spec asks for two items, the owner for three"}`)
	r.advance()
	if r.task.State != string(flow.Escalated) {
		t.Fatalf("task in %s, want escalated", r.task.State)
	}
	builder := r.lastJob().ID
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Continue, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance() // a new review job is queued on the same head
	if r.task.State != string(flow.Review) || r.lastJob().ID != builder || r.verifierJob().ID == reviewed {
		t.Fatalf("task in %s, Builder job %d (was %d), Verifier job %d (was %d)", r.task.State, r.lastJob().ID, builder, r.verifierJob().ID, reviewed)
	}
	var job jobsapi.Job
	if err := json.Unmarshal(r.verifierJob().Payload, &job); err != nil || !strings.Contains(string(job.Inputs), `"review"`) || job.BaseSHA != r.task.HeadSha.String {
		t.Fatalf("the new Verifier job is not a review of the head %s: %s (%v)", r.task.HeadSha.String, r.verifierJob().Payload, err)
	}
}

// Review of #537: a Verifier job stopped by its own budget escalates as budget_exhausted, and
// Continue ran Builder on a head it had nothing to change on. It runs the acceptance again.
func TestContinueAfterAVerifierJobRanOutOfBudgetRunsItAgain(t *testing.T) {
	r := escalationRig(t, "en")
	r.withVerifier()
	r.toAcceptance()
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'budget', finished_at = now() WHERE id = $1`, r.verifierJob().ID); err != nil {
		t.Fatal(err)
	}
	r.advance()
	if r.task.State != string(flow.Escalated) || r.lastMove() != string(flow.BudgetExhausted) {
		t.Fatalf("task in %s after %s, want escalated after budget_exhausted", r.task.State, r.lastMove())
	}
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Continue, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	if r.task.State != string(flow.Preview) {
		t.Fatalf("Continue moved the task to %s, want preview", r.task.State)
	}
}

// Review of #537: the sweep lists an escalated task's preview as stale; when Continue takes the
// task back to preview before the sweep reaches it, the preview stays.
func TestTheSweepSparesAPreviewThatContinueTookBack(t *testing.T) {
	r := escalationRig(t, "en")
	r.withVerifier()
	r.toAcceptance()
	r.completeAcceptance(`{"verdict":"escalate","summary":"one scenario needs a person","escalation_reason":"one scenario cannot be observed"}`)
	r.advance()
	if r.task.State != string(flow.Escalated) {
		t.Fatalf("task in %s, want escalated", r.task.State)
	}
	run, _, _ := r.c.Deploys(t.Context(), r.tenant, r.task)
	d, ok := run.Deployer.(*deployfake.Deployer)
	if !ok {
		t.Fatal("the rig's deployer is not the twin")
	}
	deploys := r.c.Deploys
	r.c.Deploys = func(ctx context.Context, t2 config.Tenant, task bookdb.BookTask) (*deploy.Runner, bool, error) {
		// The owner presses Continue between the sweep's list and its teardown.
		if _, err := r.c.Mover.Apply(ctx, flow.Move{TaskID: task.ID, Event: flow.Continue, Actor: "owner", Profile: flow.Solo}); err != nil {
			t.Error(err)
		}
		return deploys(ctx, t2, task)
	}
	if err := r.c.TeardownPreviews(t.Context(), r.tenant, time.Minute); err != nil {
		t.Fatal(err)
	}
	for _, call := range d.Calls() {
		if strings.HasPrefix(call, "down") {
			t.Fatalf("the sweep tore down the preview Continue took back: %v", d.Calls())
		}
	}
}

// Regression (market-brain-like run, 2026-12-02): a Builder job the install proxy stopped
// escalated as "the Builder job ended with error", and the owner had to ask which host was
// refused. The card now carries the first line of the worker's reason.
func TestAFailedJobCardNamesTheWorkersReason(t *testing.T) {
	r := escalationRig(t, "en")
	r.advance() // queues the Builder job
	job := r.lastJob()
	appendErr := func(text string) {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"error": text})
		if _, err := r.q.AppendEvent(t.Context(), bookdb.AppendEventParams{
			Tenant: r.task.Tenant, TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true},
			Kind: "worker.job.error", Actor: "worker:builder", Payload: payload,
		}); err != nil {
			t.Fatal(err)
		}
	}
	appendErr("runner: toolchain install failed: exit status 1; downloads failed from tools.example.org (a host missing from deploy/egress-install-acl.yaml is refused by the install proxy)\nmise ERROR details")
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, job.ID); err != nil {
		t.Fatal(err)
	}
	r.advance()
	cards := r.decisionCards()
	if len(cards) != 1 || !strings.Contains(cards[0].Text, "ended with error: toolchain install failed: exit status 1; downloads failed from tools.example.org") || strings.Contains(cards[0].Text, "mise ERROR details") {
		t.Fatalf("cards %+v", cards)
	}
}
