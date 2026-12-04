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
	// Failed names a stage that failed its smoke after it took the revision, other than a first
	// stage that decides the task; Outcome says whether it was rolled back, Detail says why.
	// The stages before keep the revision.
	Failed, Detail string
	Outcome        ReleaseOutcome
	// Errored names the stage where a step could not finish, when Promote returns an error.
	Errored string
}

// errName is name when err is set.
func errName(err error, name string) string {
	if err != nil {
		return name
	}
	return ""
}

// Promote releases job.Rev along the stages in order and stops at the first stage that needs a
// person, has no target, or fails. A deploy calls no model. An error means a step could not
// finish; Promote again continues from the journal.
func Promote(ctx context.Context, job Job, stages []Stage) (PromoteResult, error) {
	return PromoteFrom(ctx, job, stages, 0, DecisionAuto)
}

// PromoteFrom releases job.Rev from the stage at index from on, which takes it on decision (a
// person's "button:<person>" for a stage that waited), and goes on along the stages after it as
// Promote does. Only an automatic release of the first stage decides the task (First, Ran); a
// failure anywhere else is Failed, and the stages before keep the revision.
func PromoteFrom(ctx context.Context, job Job, stages []Stage, from int, decision string) (PromoteResult, error) {
	var res PromoteResult
	decidesTask := from == 0 && decision == DecisionAuto
	for i := from; i < len(stages); i++ {
		st := stages[i]
		if st.Runner == nil {
			return res, nil
		}
		sj := job
		sj.Env, sj.Name = st.Env, st.Name
		ready, err := st.decide(ctx, &sj, i == from, decision)
		if !ready && err == nil {
			res.Waiting = st.Name
		}
		if err != nil || !ready {
			res.Errored = errName(err, st.Name)
			return res, err
		}
		out, err := st.Runner.Release(ctx, sj)
		if err != nil {
			res.Errored = st.Name
			return res, fmt.Errorf("deploy: %s: %w", st.Name, err)
		}
		if !res.add(st.Name, out, i == 0 && decidesTask) {
			return res, nil
		}
	}
	return res, nil
}

// add records a stage's outcome and says whether the way goes on. The outcome of a stage that
// decides the task is First; a failure of any other is Failed.
func (res *PromoteResult) add(name string, out ReleaseResult, decidesTask bool) bool {
	if decidesTask {
		res.First, res.Ran = out, true
	}
	if out.Outcome != Released {
		if !decidesTask {
			res.Failed, res.Detail, res.Outcome = name, out.Detail, out.Outcome
		}
		return false
	}
	res.Released = append(res.Released, name)
	return true
}

// decide sets the job's decision for the stage: the person's when the stage is the one they
// promoted, else auto when the stage is ready to take the revision by itself.
func (st Stage) decide(ctx context.Context, job *Job, first bool, decision string) (bool, error) {
	job.Decision = DecisionAuto
	if first && decision != DecisionAuto {
		job.Decision = decision
		return true, nil
	}
	return st.ready(ctx, *job)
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
