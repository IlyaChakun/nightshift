package deploy_test

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

const (
	revOne = "1111111111111111111111111111111111111111"
	revTwo = "2222222222222222222222222222222222222222"
)

func TestBookJournalKeepsThePreviousRevisionAcrossARestart(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Release"})
	if err != nil {
		t.Fatal(err)
	}
	j := deploy.BookJournal{Q: q}
	if s, err := j.Start(ctx, "example-solo", task.ID, "", deploy.StepRelease); err != nil || s.Done {
		t.Fatalf("start: %+v %v", s, err)
	}
	if err := j.Finish(ctx, task.ID, deploy.Step{Name: deploy.StepRelease, Revision: revTwo, Previous: revOne, OK: true}); err != nil {
		t.Fatal(err)
	}
	again, err := (deploy.BookJournal{Q: bookdb.New(pool)}).Start(ctx, "example-solo", task.ID, "", deploy.StepRelease)
	if err != nil || !again.Done || again.Previous != revOne || again.Revision != revTwo || !again.OK {
		t.Fatalf("restart: %+v %v", again, err)
	}
	// A preview step is forgotten by ClearPreview; the release rows stay.
	if _, err := j.Start(ctx, "example-solo", task.ID, "", deploy.StepUp); err != nil {
		t.Fatal(err)
	}
	if err := j.Finish(ctx, task.ID, deploy.Step{Name: deploy.StepUp, Revision: revOne, OK: true}); err != nil {
		t.Fatal(err)
	}
	if err := j.ClearPreview(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	if up, _ := j.Start(ctx, "example-solo", task.ID, "", deploy.StepUp); up.Done {
		t.Error("the up step survived ClearPreview")
	}
	if rel, _ := j.Start(ctx, "example-solo", task.ID, "", deploy.StepRelease); !rel.Done {
		t.Error("ClearPreview removed a release step")
	}
}

// E2b: one task's release steps are kept per environment, and a deployment is recorded once.
func TestBookJournalKeepsStepsAndDeploymentsPerEnvironment(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-team", Repo: "example/app", Title: "Promote"})
	if err != nil {
		t.Fatal(err)
	}
	j := deploy.BookJournal{Q: q}
	for _, env := range []string{"local", "pilot"} {
		if s, err := j.Start(ctx, "example-team", task.ID, env, deploy.StepRelease); err != nil || s.Done || s.Env != env {
			t.Fatalf("start on %s: %+v %v", env, s, err)
		}
	}
	if err := j.Finish(ctx, task.ID, deploy.Step{Name: deploy.StepRelease, Env: "local", Revision: revTwo, Previous: revOne, OK: true}); err != nil {
		t.Fatal(err)
	}
	local, err := j.Start(ctx, "example-team", task.ID, "local", deploy.StepRelease)
	if err != nil || !local.Done || local.Previous != revOne || local.Started.IsZero() {
		t.Fatalf("local after finish: %+v %v", local, err)
	}
	if pilot, err := j.Start(ctx, "example-team", task.ID, "pilot", deploy.StepRelease); err != nil || pilot.Done {
		t.Fatalf("pilot took local's answer: %+v %v", pilot, err)
	}
	d := deploy.Deployment{Tenant: "example-team", Env: "local", TaskID: task.ID, Revision: revTwo, Previous: revOne, Decision: deploy.DecisionAuto, Outcome: deploy.Released, Started: local.Started}
	for range 2 { // the second is a repeat after a restart
		if err := j.Record(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM book.deployments WHERE tenant = 'example-team' AND environment = 'local' AND revision = $1 AND previous = $2", revTwo, revOne).Scan(&n); err != nil || n != 1 {
		t.Fatalf("deployments = %d, %v; want one row", n, err)
	}
	if err := j.Record(ctx, deploy.Deployment{Tenant: "example-team", Env: "pilot", TaskID: task.ID, Revision: revTwo, Decision: "nobody", Outcome: deploy.Released, Started: local.Started}); err == nil {
		t.Error("a decision that is neither auto nor a button was recorded")
	}
	if err := j.Record(ctx, deploy.Deployment{Tenant: "example-team", Env: "", TaskID: task.ID, Revision: revOne, Decision: deploy.DecisionAuto, Outcome: deploy.Released, Started: local.Started}); err == nil {
		t.Error("a deployment without an environment name was recorded")
	}
}

// Review of #637: the card about a rollback finds the rollback of a named environment too.
func TestRollbackStepOfANamedEnvironment(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-team", Repo: "example/app", Title: "Promote"})
	if err != nil {
		t.Fatal(err)
	}
	j := deploy.BookJournal{Q: q}
	if _, err := j.Start(ctx, "example-team", task.ID, "pilot", deploy.StepRollback); err != nil {
		t.Fatal(err)
	}
	if err := j.Finish(ctx, task.ID, deploy.Step{Name: deploy.StepRollback, Env: "pilot", Revision: revTwo, Previous: revOne, OK: true, Detail: "pilot answers 500"}); err != nil {
		t.Fatal(err)
	}
	rb, err := q.GetRollbackStep(ctx, task.ID)
	if err != nil || rb.State != "done" || rb.Revision.String != revTwo || rb.Previous.String != revOne || rb.Detail != "pilot answers 500" {
		t.Errorf("rollback step = %+v, %v", rb, err)
	}
}
