package deploy_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/deploy/fake"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// stages builds local (auto), dev (auto) and prod (button) on one twin and one journal.
func stages(d *fake.Deployer, j memJournal) []deploy.Stage {
	r := &deploy.Runner{Journal: j, Deployer: d}
	return []deploy.Stage{
		{Env: "local", Name: "local", Auto: true, Runner: r},
		{Env: "dev", Name: "dev", Auto: true, Runner: r},
		{Env: "prod", Name: "prod", Runner: r},
	}
}

// seed records a deployment that held on env, as an earlier promotion or a person's button would.
func seed(t *testing.T, j memJournal, envs ...string) {
	t.Helper()
	for _, env := range envs {
		if err := j.Record(ctx, deploy.Deployment{Tenant: "example-team", Env: env, TaskID: 99, Revision: "r0", Decision: "button:example-owner", Outcome: deploy.Released}); err != nil {
			t.Fatal(err)
		}
	}
}

var promoteJob = deploy.Job{Tenant: "example-team", TaskID: 1, Rev: "r1"}

// Auto stages that held before take the revision, a button stage waits.
func TestPromoteTakesHeldAutoStagesAndWaitsAtAButton(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	seed(t, j, "local", "dev")
	res, err := deploy.Promote(ctx, promoteJob, stages(d, j))
	if err != nil || !res.Ran || res.First.Outcome != deploy.Released || !slices.Equal(res.Released, []string{"local", "dev"}) || res.Waiting != "prod" {
		t.Fatalf("Promote = %+v, %v", res, err)
	}
	if d.Live("local") != "r1" || d.Live("dev") != "r1" || d.Live("prod") != "" {
		t.Errorf("live: local %q dev %q prod %q", d.Live("local"), d.Live("dev"), d.Live("prod"))
	}
}

// The first deploy to an environment waits for a person.
func TestPromoteWaitsAtAFirstDeploy(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	seed(t, j, "local")
	res, err := deploy.Promote(ctx, promoteJob, stages(d, j))
	if err != nil || !slices.Equal(res.Released, []string{"local"}) || res.Waiting != "dev" || d.Live("dev") != "" {
		t.Fatalf("Promote = %+v, %v; dev live %q", res, err, d.Live("dev"))
	}
}

// A later stage that fails is rolled back and holds the next promotion.
func TestPromoteRollsBackALaterStageAndHolds(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	seed(t, j, "local", "dev")
	if _, err := deploy.Promote(ctx, deploy.Job{Tenant: "example-team", TaskID: 1, Rev: "r1"}, stages(d, j)); err != nil {
		t.Fatal(err)
	}
	d.SetSmoke(deployapi.EnvRef{Env: "dev"}, deployapi.SmokeResult{Detail: "dev answers 500"})
	res, err := deploy.Promote(ctx, deploy.Job{Tenant: "example-team", TaskID: 2, Rev: "r2"}, stages(d, j))
	if err != nil || res.First.Outcome != deploy.Released || res.Failed != "dev" || res.Detail != "dev answers 500" {
		t.Fatalf("Promote = %+v, %v", res, err)
	}
	if d.Live("local") != "r2" || d.Live("dev") != "r1" {
		t.Errorf("live: local %q dev %q; want r2 and r1 after the rollback", d.Live("local"), d.Live("dev"))
	}
	d.SetSmoke(deployapi.EnvRef{Env: "dev"}, deployapi.SmokeResult{OK: true})
	res, err = deploy.Promote(ctx, deploy.Job{Tenant: "example-team", TaskID: 3, Rev: "r3"}, stages(d, j))
	if err != nil || res.Waiting != "dev" || d.Live("dev") != "r1" {
		t.Errorf("after a rollback dev must wait for a person: %+v, %v, dev live %q", res, err, d.Live("dev"))
	}
}

// The single release target deploys after every merge.
func TestPromoteDeploysTheSingleTargetAfterEveryMerge(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	res, err := deploy.Promote(ctx, promoteJob, []deploy.Stage{{Name: "local", Auto: true, Runner: &deploy.Runner{Journal: j, Deployer: d}}})
	if err != nil || !res.Ran || d.Production() != "r1" || res.Waiting != "" {
		t.Fatalf("Promote = %+v, %v; production %q", res, err, d.Production())
	}
}

// A first stage that is a button deploys nothing.
func TestPromoteFirstStageButtonDeploysNothing(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	res, err := deploy.Promote(ctx, promoteJob, []deploy.Stage{{Env: "prod", Name: "prod", Runner: &deploy.Runner{Journal: j, Deployer: d}}})
	if err != nil || res.Ran || res.Waiting != "prod" || len(d.Calls()) != 0 {
		t.Fatalf("Promote = %+v, %v; calls %v", res, err, d.Calls())
	}
}

// A stage without a target stops the way.
func TestPromoteStopsAtAStageWithoutTarget(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	seed(t, j, "local", "dev")
	st := stages(d, j)
	st[1].Runner = nil
	res, err := deploy.Promote(ctx, promoteJob, st)
	if err != nil || !slices.Equal(res.Released, []string{"local"}) || res.Waiting != "" || d.Live("prod") != "" {
		t.Fatalf("Promote = %+v, %v", res, err)
	}
}

// Review of #638: a promotion run again after a crash that followed a rollback returns the same
// outcome, so the task is not marked released while the old revision runs.
func TestPromoteAgainAfterARollbackKeepsTheOutcome(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	seed(t, j, "local")
	if _, err := d.Release(ctx, deployapi.EnvRef{Env: "local"}, "r0"); err != nil {
		t.Fatal(err)
	}
	d.SetSmoke(deployapi.EnvRef{Env: "local"}, deployapi.SmokeResult{Detail: "local answers 500"})
	st := stages(d, j)
	first, err := deploy.Promote(ctx, promoteJob, st)
	if err != nil || first.First.Outcome != deploy.RolledBack {
		t.Fatalf("first run = %+v, %v; want rolled back", first, err)
	}
	again, err := deploy.Promote(ctx, promoteJob, st)
	if err != nil || !again.Ran || again.First.Outcome != deploy.RolledBack || again.Waiting != "" {
		t.Errorf("run after a restart = %+v, %v; want the same rolled-back outcome", again, err)
	}
}

// Review of #638: the single release target deploys after every merge even when the tenant's
// first environment is a button, as before environments.
func TestPromoteTheSingleTargetIgnoresAButton(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	res, err := deploy.Promote(ctx, promoteJob, []deploy.Stage{{Name: "prod", Runner: &deploy.Runner{Journal: j, Deployer: d}}})
	if err != nil || !res.Ran || d.Production() != "r1" {
		t.Fatalf("Promote = %+v, %v; production %q", res, err, d.Production())
	}
}

// A person's Promote releases the waiting stage with their decision, then the auto stages after
// it go on by themselves; a failure there is Failed and never decides the task.
func TestPromoteFromAButtonRecordsThePerson(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	st := []deploy.Stage{stages(d, j)[0], stages(d, j)[2], {Env: "edge", Name: "edge", Auto: true, Runner: stages(d, j)[0].Runner}}
	seed(t, j, "local", "edge")
	res, err := deploy.Promote(ctx, promoteJob, st)
	if err != nil || res.Waiting != "prod" {
		t.Fatalf("Promote = %+v, %v", res, err)
	}
	res, err = deploy.PromoteFrom(ctx, promoteJob, st, 1, "button:example-owner")
	if err != nil || res.Ran || !slices.Equal(res.Released, []string{"prod", "edge"}) || d.Live("prod") != "r1" || d.Live("edge") != "r1" {
		t.Fatalf("PromoteFrom = %+v, %v; prod %q edge %q", res, err, d.Live("prod"), d.Live("edge"))
	}
	if got := j["deployment/prod/1/r1"]; got == nil || got.Detail != "button:example-owner" {
		t.Errorf("prod was decided by %+v, want the person", got)
	}
	d.SetSmoke(deployapi.EnvRef{Env: "local"}, deployapi.SmokeResult{Detail: "local answers 500"})
	res, err = deploy.PromoteFrom(ctx, deploy.Job{Tenant: "example-team", TaskID: 2, Rev: "r2"}, st, 0, "button:example-owner")
	if err != nil || res.Ran || res.Failed != "local" || res.Outcome != deploy.RolledBack {
		t.Errorf("a failed button release on the first stage must be Failed, not the task's result: %+v, %v", res, err)
	}
}

// An error names the stage where it happened, not the one a person promoted (review of #646).
func TestPromoteFromNamesTheStageThatErred(t *testing.T) {
	t.Parallel()
	d, edge, j := fake.New(), fake.New(), memJournal{}
	st := []deploy.Stage{stages(d, j)[2], {Env: "edge", Name: "edge", Auto: true, Runner: &deploy.Runner{Journal: j, Deployer: edge}}}
	seed(t, j, "edge")
	edge.FailNext("release", errors.New("host unreachable"))
	res, err := deploy.PromoteFrom(ctx, promoteJob, st, 0, "button:example-owner")
	if err == nil || res.Errored != "edge" || d.Live("prod") != "r1" {
		t.Fatalf("PromoteFrom = %+v, %v; want the error on edge after prod took r1", res, err)
	}
}
