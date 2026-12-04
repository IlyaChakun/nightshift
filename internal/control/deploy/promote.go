package deploy

import (
	"context"
	"errors"
	"fmt"
)

// ErrNoDeployment is what Journal.Last returns for an environment that has none yet.
var ErrNoDeployment = errors.New("deploy: no deployment on this environment yet")

// Stage is one environment on the way of a merged revision (design section 17, "Environments and
// promotion"), in the tenant's order.
type Stage struct {
	// Env is the environment's name; empty is the project's single release target, which keeps
	// deploying after every merge as before environments.
	Env string
	// Name is the environment's name in tenant.yaml, for what a person reads; the same as Env
	// except for the single release target.
	Name string
	// Auto is `promote: auto` in tenant.yaml.
	Auto bool
	// Runner deploys the stage; nil means the project has no target for it yet.
	Runner *Runner
}

// PromoteResult says how far a revision went.
type PromoteResult struct {
	// First is the result on the first stage, which decides the task as a release did before
	// environments; Ran says whether the first stage ran at all.
	First ReleaseResult
	Ran   bool
	// Released lists the stages the revision is live on now, by Name.
	Released []string
	// Waiting names the stage that waits for a person's decision: a `button` stage, or an `auto`
	// one that has no deployment that held yet (a first deploy, or one after a rollback).
	Waiting string
	// Failed names a later stage that failed its smoke and was rolled back; Detail says why.
	// The stages before keep the revision.
	Failed, Detail string
}

// Promote releases job.Rev along the stages in order and stops at the first stage that needs a
// person, has no target, or fails. A deploy calls no model. An error means a step could not
// finish; Promote again continues from the journal.
func Promote(ctx context.Context, job Job, stages []Stage) (PromoteResult, error) {
	var res PromoteResult
	for i, st := range stages {
		if st.Runner == nil {
			return res, nil
		}
		ready, err := st.ready(ctx, job)
		if err != nil {
			return res, err
		}
		if !ready {
			res.Waiting = st.Name
			return res, nil
		}
		sj := job
		sj.Env, sj.Name, sj.Decision = st.Env, st.Name, DecisionAuto
		out, err := st.Runner.Release(ctx, sj)
		if err != nil {
			return res, fmt.Errorf("deploy: %s: %w", st.Name, err)
		}
		if i == 0 {
			res.First, res.Ran = out, true
		}
		if out.Outcome != Released {
			if i > 0 {
				res.Failed, res.Detail = st.Name, out.Detail
			}
			return res, nil
		}
		res.Released = append(res.Released, st.Name)
	}
	return res, nil
}

// ready says whether the stage takes the revision without a person: an auto stage whose last
// deployment held. The single release target always does, as before environments, whatever its
// promote says. A stage whose last deployment is this job's own was reached before a restart: it
// goes on, so the runner replays its journal and returns the same outcome (review of #638).
func (st Stage) ready(ctx context.Context, job Job) (bool, error) {
	if st.Env == "" {
		return true, nil
	}
	last, err := st.Runner.Journal.Last(ctx, job.Tenant, st.Name)
	if errors.Is(err, ErrNoDeployment) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("deploy: %w", err)
	}
	if last.TaskID == job.TaskID && last.Revision == job.Rev {
		return true, nil
	}
	return st.Auto && last.Outcome == Released, nil
}
