package dispatch_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	deployfake "github.com/ilyachakun/nightshift/internal/adapters/deploy/fake"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/control/train"
	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// scenarioDeploy gives a scenario's tenant a preview and a release on the deploy twin (design
// section 17, "Tests": preview, acceptance, release, a failed smoke and the automatic rollback).
type scenarioDeploy struct {
	// Previous is a revision live before the task, so a failed smoke has somewhere to go back to.
	Previous bool
	// ReleaseSmoke is the production smoke after the release: "pass" (the default) or "fail".
	ReleaseSmoke string `yaml:"release_smoke"`
	// Environments are the tenant's environments in order (E3); without them the release goes to
	// the single release target.
	Environments []scenarioEnv `yaml:"environments"`
}

// scenarioEnv is one environment: Promote is auto or button; Held means a deployment there held
// before the task, so an auto environment takes the next revision by itself.
type scenarioEnv struct {
	Name    string
	Promote string
	Held    bool
}

func (r *rig) withDeploy(s scenarioDeploy) {
	r.t.Helper()
	d := r.withPreview()
	if s.Previous {
		if _, err := d.Release(r.t.Context(), deployapi.EnvRef{}, earlierRev); err != nil {
			r.t.Fatal(err)
		}
	}
	if s.ReleaseSmoke == "fail" {
		d.SetSmoke(deployapi.EnvRef{Tenant: r.task.Tenant}, deployapi.SmokeResult{Detail: "the start page is blank"})
	}
	if len(s.Environments) > 0 {
		r.withPromotion(d, s.Environments)
	} else {
		r.withRelease(d)
	}
	r.deploy = d
}

// withPromotion releases the merge along the environments on the twin, as the deploy wiring does.
func (r *rig) withPromotion(d *deployfake.Deployer, envs []scenarioEnv) {
	r.t.Helper()
	j := deploy.BookJournal{Q: r.q}
	run := &deploy.Runner{Journal: j, Deployer: d}
	var stages []deploy.Stage
	for _, e := range envs {
		if e.Held {
			if _, err := d.Release(r.t.Context(), deployapi.EnvRef{Env: e.Name}, earlierRev); err != nil {
				r.t.Fatal(err)
			}
			if err := j.Record(r.t.Context(), deploy.Deployment{Tenant: r.task.Tenant, Env: e.Name, Revision: earlierRev, Decision: deploy.DecisionAuto, Outcome: deploy.Released}); err != nil {
				r.t.Fatal(err)
			}
		}
		stages = append(stages, deploy.Stage{Env: e.Name, Name: e.Name, Auto: e.Promote == "auto", Runner: run})
	}
	r.c.Train.Release = func(ctx context.Context, job train.Job, _ string) (deploy.ReleaseResult, bool, error) {
		sha := r.squashMerge(job)
		res, err := deploy.Promote(ctx, deploy.Job{Tenant: job.Tenant, TaskID: job.TaskID, Rev: deployapi.Revision(sha)}, stages)
		return res.First, res.Ran, err
	}
}

// expectEnvironments checks the live revision of each named environment: "merge", "previous" or
// "absent".
func (r *rig) expectEnvironments(t *testing.T, name string, want map[string]string) {
	t.Helper()
	for env, w := range want {
		got := r.deploy.Live(env)
		ok := (w == "absent" && got == "") || (w == "previous" && got == earlierRev) || (w == "merge" && got != "" && got != earlierRev)
		if !ok {
			t.Fatalf("%s: environment %s runs %q, want %s", name, env, got, w)
		}
	}
}

// expectDeploy runs the teardown sweep as a tick would and checks the twin's environments.
func (r *rig) expectDeploy(t *testing.T, name, preview, production string) {
	t.Helper()
	if preview == "" && production == "" {
		return
	}
	d := r.deploy
	if d == nil {
		t.Fatalf("%s: the scenario has no deploy in given", name)
	}
	if err := r.c.TeardownPreviews(t.Context(), r.tenant, time.Minute); err != nil {
		t.Fatalf("%s: teardown: %v", name, err)
	}
	if preview != "" {
		st, err := d.Status(t.Context(), deployapi.EnvRef{Tenant: r.task.Tenant, Task: strconv.FormatInt(r.task.ID, 10)})
		if err != nil || string(st.State) != preview {
			t.Fatalf("%s: the preview is %+v (%v), want %s", name, st, err, preview)
		}
	}
	switch production {
	case "":
	case "previous":
		if d.Production() != earlierRev {
			t.Fatalf("%s: production is %q, want the earlier revision", name, d.Production())
		}
	case "merge":
		if got := d.Production(); got == "" || got == earlierRev {
			t.Fatalf("%s: production is %q, want the merge commit", name, got)
		}
	default:
		t.Fatalf("%s: unknown production %q", name, production)
	}
}
