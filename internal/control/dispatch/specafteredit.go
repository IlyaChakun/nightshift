package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/leadreply"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// errNoSpecAfterEdit sends back a plain answer to a task whose spec the owner sent back with Edit
// or Revisit: such an answer leaves the thread with no card to press (journey owner-question,
// 2026-12-02: Lead answered the owner's question about the spec, sent no spec, and the task sat in
// grilling for 44 minutes until it was canceled).
var errNoSpecAfterEdit = errors.New("your spec was sent back (the owner's Edit or Revisit, or Builder's question), and your reply has neither a spec nor a question, so the owner has nothing to press. " +
	"Answer the questions in `text` and send the spec with `spec_ready: true`: the updated one, or the same spec when nothing changes. " +
	"Use `question` or `decision_needed` only when you need the owner's answer before the spec")

// earlierSpec is the task's own latest spec, or nil when Lead never sent one on this task.
func earlierSpec(events []bookdb.BookEvent) json.RawMessage {
	for _, e := range slices.Backward(events) {
		if e.Kind == eventLeadSpec {
			return e.Payload
		}
	}
	return nil
}

// earlierDocs are the documents stored with the task's latest spec.
func earlierDocs(events []bookdb.BookEvent) []leadDoc {
	for _, e := range slices.Backward(events) {
		var docs []leadDoc
		if e.Kind == eventLeadDocs && json.Unmarshal(e.Payload, &docs) == nil {
			return docs
		}
	}
	return nil
}

// sentBack reports whether a task is back with Lead after a spec: in grilling, or in doc_checks
// when reshowSpec moved it there and stopped before the spec state (the next tick repeats it).
func sentBack(task bookdb.BookTask, events []bookdb.BookEvent) bool {
	s := flow.State(task.State)
	return (s == flow.Grilling || s == flow.DocChecks) && earlierSpec(events) != nil
}

// specLost reports whether a reply without a spec would leave a task that had one with no card to
// press: the task is back with Lead after its spec, and the reply asks the owner nothing.
func specLost(task bookdb.BookTask, events []bookdb.BookEvent, reply leadreply.Reply, ready bool) bool {
	if ready || reply.DuplicateOf > 0 || !sentBack(task, events) {
		return false
	}
	return reply.Type != "question" && reply.Type != "decision_needed"
}

// editNote tells Lead, in the prompt, that its spec was sent back: the role says so too, but
// a concrete line in the prompt is followed more reliably (languageNote).
func editNote(task bookdb.BookTask, events []bookdb.BookEvent) string {
	if !sentBack(task, events) {
		return ""
	}
	return "\n\nYour last spec was sent back (the owner's Edit or Revisit, or Builder's question). Answer what was asked in `text`, then send the spec again with `spec_ready: true` (updated, or the same when nothing changes), unless you need an answer from the owner first."
}

// reshowSpec handles a reply without a spec that already went back once (errNoSpecAfterEdit): it
// posts Lead's answer with the task's earlier spec and its buttons, and moves the task
// back to the spec state, as if Lead had sent the same spec again. The card says the spec did not
// change.
func (c *Conductor) reshowSpec(ctx context.Context, t config.Tenant, q *bookdb.Queries, task bookdb.BookTask, job bookdb.BookJob, events []bookdb.BookEvent, text string, ref chatapi.MessageRef, lbl cardLabels) error {
	spec := earlierSpec(events)
	c.log().InfoContext(ctx, "lead sent no spec after edit, earlier spec shown again", "task", task.ID, "job", job.ID)
	task, err := c.passDocSteps(ctx, t, task)
	if err != nil {
		return err
	}
	body := text + cardDivider + specText(spec, true, lbl) + docsListing(earlierDocs(events))
	if err := c.postSpecCard(ctx, t, q, task, body, "\n\n"+lbl.SpecUnchanged, specButtons(spec), ref, job, lbl); err != nil {
		return err
	}
	_, err = q.ConsumeJob(ctx, job.ID)
	return ignoreNoRows(err)
}

// specGuard reads the task's events and sends back a first reply that would leave a task whose
// spec went back with no card to press (errNoSpecAfterEdit). lost means such a reply reaches the
// owner with the earlier spec (reshowSpec); back means the reply went back to Lead.
func (c *Conductor) specGuard(ctx context.Context, task bookdb.BookTask, job bookdb.BookJob, reply leadreply.Reply, ready bool) (events []bookdb.BookEvent, lost, back bool, err error) {
	events, err = bookdb.New(c.Pool).ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
	if err != nil {
		return nil, false, true, fmt.Errorf("conductor: %w", err)
	}
	lost = specLost(task, events, reply, ready)
	if lost && rejectionsAfterOwner(events, job.ID) < 1 {
		return events, lost, true, c.sendReplyBack(ctx, task, job, errNoSpecAfterEdit)
	}
	return events, lost, false, nil
}

// postReply posts a Lead reply without a spec: as its own card, or, when it would leave a spec
// sent back with nothing to press, with the earlier spec (reshowSpec).
func (c *Conductor) postReply(ctx context.Context, t config.Tenant, q *bookdb.Queries, task bookdb.BookTask, job bookdb.BookJob, events []bookdb.BookEvent, lost bool, reply leadreply.Reply, text string, ref chatapi.MessageRef, lbl cardLabels) error {
	if lost {
		return c.reshowSpec(ctx, t, q, task, job, events, text, ref, lbl)
	}
	if err := c.postCard(ctx, q, task, chatapi.CardKind(reply.Type), text, nil, ref, "lead-reply:"+strconv.FormatInt(job.ID, 10)); err != nil {
		return err
	}
	_, err := q.ConsumeJob(ctx, job.ID)
	return ignoreNoRows(err)
}
