package doors

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// Regression (a live tenant task, 2026-11-29): an owner's follow-up with questions got "Added to task #N"
// ("Учёл в задаче") as the only instant reply, which read as the answer while Lead was still writing it.
// The instant reply now says who answers: Lead while it talks about the task, a card button, or nobody.
// Review of #522: no promise in idea (a tenant without Lead stays there), and Revisit on an escalated task.
func TestAckSaysWhoAnswers(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Plan"})
	if err != nil {
		t.Fatal(err)
	}
	want := func(name string, w ack) {
		t.Helper()
		got, err := ackOf(ctx, q, task, false)
		if err != nil || got != w {
			t.Fatalf("%s (state %s): ack %d, %v; want %d", name, task.State, got, err, w)
		}
	}
	if got, _ := ackOf(ctx, q, task, true); got != ackCreated {
		t.Fatalf("a new task: ack %d, want ackCreated", got)
	}
	want("idea", ackSaved)
	m := &flow.Mover{Pool: pool}
	move := func(e flow.Event) {
		t.Helper()
		if task, err = m.Apply(ctx, flow.Move{TaskID: task.ID, Event: e, Actor: "system", Profile: flow.Solo, Version: task.Version}); err != nil {
			t.Fatal(err)
		}
	}
	move(flow.LeadStarted)
	want("grilling, Lead idle", ackLead)
	if _, err := q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: task.Tenant, TaskID: task.ID, Role: "lead", Provider: "fake", Payload: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	want("grilling, Lead job queued", ackLeadBusy)
	move(flow.DocsDrafted)
	move(flow.DocLoopPassed)
	want("spec", ackOnSpec)
	move(flow.Approve)
	want("after approve", ackRecorded)
	move(flow.DepsClosed)
	want("building", ackRecorded)
	move(flow.Escalate)
	want("escalated", ackOnDecision)

}
