package journeyrun_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/journey"
	"github.com/ilyachakun/nightshift/internal/testing/journeyrun"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// The store reads what the checks need from the book as the factory writes it: the moves with
// their event, and the text of an owner message.
func TestTheStoreReadsMovesAndMessagesFromTheBook(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "journey store"})
	if err != nil {
		t.Fatal(err)
	}
	m := &flow.Mover{Pool: pool}
	for _, e := range []flow.Event{flow.LeadStarted, flow.DocsDrafted, flow.DocLoopPassed, flow.Approve} {
		if task, err = m.Apply(ctx, flow.Move{TaskID: task.ID, Event: e, Actor: "system", Profile: flow.Solo}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{Tenant: "example-solo", TaskID: pgtype.Int8{Int64: task.ID, Valid: true},
		Kind: "owner_message", Actor: "journey:U1", Payload: []byte(`{"text":"Will you post the link?","source":"journey"}`)}); err != nil {
		t.Fatal(err)
	}
	h, err := journeyrun.Store{Q: q}.History(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if h.State != string(flow.Queued) || len(h.Events) != 5 {
		t.Fatalf("history: %+v", h)
	}
	if e := h.Events[3]; e.Kind != "task.moved" || e.From != "spec" || e.To != "queued" || e.Move != "approve" {
		t.Errorf("the approval reads %+v", e)
	}
	if e := h.Events[4]; e.Text != "Will you post the link?" {
		t.Errorf("the owner message reads %+v", e)
	}
	// The checks see the approval: with no pull request an hour later, to_pr fires.
	found := journey.Check(h, h.Events[3].At.Add(journey.DefaultLimits().ToPR+1), journey.DefaultLimits())
	if len(found) == 0 || found[0].Rule != journey.RuleToPR {
		t.Errorf("findings %v", found)
	}
}
