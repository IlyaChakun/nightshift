// Package deploy runs the deploy steps of a task through a journal (design section 17,
// "Deploy targets", ADR 0014): bring a preview up and smoke it, or release a merged revision,
// smoke production and roll back on its own when the smoke fails. Each step is written to the
// journal before it runs and again when it is done, so after a restart the steps continue from
// the journal: a release is never repeated, and a rollback still knows the revision that was
// live before. The platform is behind deployapi.Deployer; this package knows none.
package deploy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// Journal steps.
const (
	StepUp           = "up"
	StepSmoke        = "smoke"
	StepRelease      = "release"
	StepReleaseSmoke = "release_smoke"
	StepRollback     = "rollback"
)

// Step is one journal row. Env is the environment of a release step; empty for a preview and
// for the project's single release target.
type Step struct {
	Name     string
	Env      string
	Done     bool
	Revision deployapi.Revision
	Previous deployapi.Revision
	OK       bool
	Detail   string
	Started  time.Time
}

// Deployment is the result of a release on one environment (design section 17, "Environments
// and promotion"): what the UI shows as running where.
type Deployment struct {
	Tenant, Env string
	TaskID      int64
	Revision    deployapi.Revision
	Previous    deployapi.Revision
	Decision    string // DecisionAuto, or "button:<person>"
	Outcome     ReleaseOutcome
	Detail      string
	Started     time.Time
}

// DecisionAuto is the decision of a release that no person pressed: the first environment, and
// an auto environment after the one before passed smoke.
const DecisionAuto = "auto"

// Journal stores the deploy steps of tasks and the deployments they made.
type Journal interface {
	// Start records a step of an environment before it runs. A step that is already there is
	// returned as it is.
	Start(ctx context.Context, tenant string, taskID int64, env, step string) (Step, error)
	Finish(ctx context.Context, taskID int64, s Step) error
	// ClearPreview forgets the preview steps, so a changed head gets a new preview.
	ClearPreview(ctx context.Context, taskID int64) error
	// Reset forgets one step of an environment, so it runs again.
	Reset(ctx context.Context, taskID int64, env, step string) error
	// Record keeps the result of a release; recording the same one again changes nothing.
	Record(ctx context.Context, d Deployment) error
	// Last is the latest deployment on a named environment (its Outcome, TaskID and Revision),
	// or ErrNoDeployment.
	Last(ctx context.Context, tenant, env string) (Deployment, error)
}

// start records a step, and forgets a finished one that belongs to another revision: a task
// that came back from a rollback releases a new revision and must not reuse the old answers.
func (r *Runner) start(ctx context.Context, job Job, step string) (Step, error) {
	env := job.envOf(step)
	st, err := r.Journal.Start(ctx, job.Tenant, job.TaskID, env, step)
	if err != nil {
		return Step{}, fmt.Errorf("deploy: %w", err)
	}
	if !st.Done || st.Revision == job.Rev {
		return st, nil
	}
	if err := r.Journal.Reset(ctx, job.TaskID, env, step); err != nil {
		return Step{}, fmt.Errorf("deploy: %w", err)
	}
	if st, err = r.Journal.Start(ctx, job.Tenant, job.TaskID, env, step); err != nil {
		return Step{}, fmt.Errorf("deploy: %w", err)
	}
	return st, nil
}

// Runner runs deploy steps for tasks.
type Runner struct {
	Journal  Journal
	Deployer deployapi.Deployer
}

// Job is one task's deploy work.
type Job struct {
	Tenant string
	TaskID int64
	// TaskKey names the preview environment (the task's id in text); empty for production.
	TaskKey string
	// Rev is the revision under test (the head of the task branch) or the one to release (the merge commit).
	Rev deployapi.Revision
	// Env names the tenant environment a release goes to (ADR 0037); empty is the project's
	// single release target.
	Env string
	// Decision is what let the release go: empty means DecisionAuto.
	Decision string
	// Name is the environment's name in tenant.yaml, as deployments record it: empty means Env,
	// or config.LegacyEnvironment for the single release target.
	Name string
}

// PreviewOutcome says how a preview run ended.
type PreviewOutcome string

// Outcomes of Preview.
const (
	// PreviewReady: the preview is up and its smoke passed; Endpoint says where it answers.
	PreviewReady PreviewOutcome = "ready"
	// PreviewBroken: the preview came up but is unhealthy or failed its smoke: a defect in the
	// code under test, which goes back to Builder with Detail.
	PreviewBroken PreviewOutcome = "broken"
)

// PreviewResult is what Preview reports.
type PreviewResult struct {
	Outcome  PreviewOutcome
	Endpoint deployapi.Endpoint
	Detail   string
}

// Preview brings the task's preview up at job.Rev and smokes it. An error from the platform is
// returned as it is: the environment may be fine, so the caller retries or escalates and does
// not blame the code. A smoke that fails is a PreviewBroken outcome.
func (r *Runner) Preview(ctx context.Context, job Job) (PreviewResult, error) {
	env := deployapi.EnvRef{Tenant: job.Tenant, Task: job.TaskKey}
	up, err := r.start(ctx, job, StepUp)
	if err != nil {
		return PreviewResult{}, err
	}
	// Up is idempotent, so it runs again after a restart and returns the endpoint.
	ep, err := r.Deployer.Up(ctx, env, job.Rev)
	if errors.Is(err, deployapi.ErrRefused) {
		// The change breaks a rule of the recipe: a defect of the code under test, not of the platform.
		return PreviewResult{Outcome: PreviewBroken, Detail: err.Error()}, nil
	}
	if err != nil {
		return PreviewResult{}, fmt.Errorf("deploy: up: %w", err)
	}
	if !up.Done {
		if err := r.Journal.Finish(ctx, job.TaskID, Step{Name: StepUp, Revision: job.Rev, OK: true}); err != nil {
			return PreviewResult{}, fmt.Errorf("deploy: %w", err)
		}
	}
	sm, err := r.smoke(ctx, job, env, StepSmoke)
	if err != nil {
		return PreviewResult{}, err
	}
	if !sm.OK {
		return PreviewResult{Outcome: PreviewBroken, Endpoint: ep, Detail: sm.Detail}, nil
	}
	return PreviewResult{Outcome: PreviewReady, Endpoint: ep}, nil
}

// Teardown removes the task's preview and forgets its steps. Down of an absent preview is fine.
func (r *Runner) Teardown(ctx context.Context, job Job) error {
	if err := r.Deployer.Down(ctx, deployapi.EnvRef{Tenant: job.Tenant, Task: job.TaskKey}); err != nil {
		return fmt.Errorf("deploy: down: %w", err)
	}
	if err := r.Journal.ClearPreview(ctx, job.TaskID); err != nil {
		return fmt.Errorf("deploy: %w", err)
	}
	return nil
}

// ReleaseOutcome says how a release run ended.
type ReleaseOutcome string

// Outcomes of Release.
const (
	// Released: the revision is live and its smoke passed.
	Released ReleaseOutcome = "released"
	// RolledBack: the smoke failed and the previous revision is live again.
	RolledBack ReleaseOutcome = "rolled_back"
	// RollbackImpossible: the smoke failed and there is no previous revision to return to;
	// a person must act.
	RollbackImpossible ReleaseOutcome = "rollback_impossible"
)

// ReleaseResult is what Release reports.
type ReleaseResult struct {
	Outcome  ReleaseOutcome
	Previous deployapi.Revision
	Detail   string
}

// Release makes job.Rev live, smokes production and rolls back on its own when the smoke fails.
// An error means a step could not finish; call Release again and it continues from the journal.
func (r *Runner) Release(ctx context.Context, job Job) (ReleaseResult, error) {
	rel, err := r.start(ctx, job, StepRelease)
	if err != nil {
		return ReleaseResult{}, err
	}
	prev := rel.Previous
	var sm deployapi.SmokeResult
	failed := rel.Done && !rel.OK // a rollout that did not come up, recorded before a restart
	if failed {
		sm = deployapi.SmokeResult{Detail: rel.Detail}
	}
	if !rel.Done {
		got, err := r.Deployer.Release(ctx, job.target(), job.Rev)
		switch {
		case errors.Is(err, deployapi.ErrRolloutFailed):
			// The new revision started and is not healthy: no smoke can pass, so the way back
			// is the same as after a failed smoke.
			failed, prev, sm = true, got.Previous, deployapi.SmokeResult{Detail: err.Error()}
		case err != nil:
			return ReleaseResult{}, fmt.Errorf("deploy: release: %w", err)
		default:
			prev = got.Previous
		}
		if err := r.Journal.Finish(ctx, job.TaskID, Step{Name: StepRelease, Env: job.Env, Revision: job.Rev, Previous: prev, OK: !failed, Detail: sm.Detail}); err != nil {
			return ReleaseResult{}, fmt.Errorf("deploy: %w", err)
		}
	}
	if !failed {
		var err error
		if sm, err = r.smoke(ctx, job, job.target(), StepReleaseSmoke); err != nil {
			return ReleaseResult{}, err
		}
	}
	if sm.OK {
		return r.record(ctx, job, rel, ReleaseResult{Outcome: Released, Previous: prev})
	}
	if prev == "" {
		return r.record(ctx, job, rel, ReleaseResult{Outcome: RollbackImpossible, Detail: sm.Detail})
	}
	rb, err := r.start(ctx, job, StepRollback)
	if err != nil {
		return ReleaseResult{}, err
	}
	if !rb.Done {
		if err := r.Deployer.Rollback(ctx, job.target(), prev); err != nil {
			return ReleaseResult{}, fmt.Errorf("deploy: rollback: %w", err)
		}
		if err := r.Journal.Finish(ctx, job.TaskID, Step{Name: StepRollback, Env: job.Env, Revision: job.Rev, Previous: prev, OK: true, Detail: sm.Detail}); err != nil {
			return ReleaseResult{}, fmt.Errorf("deploy: %w", err)
		}
	}
	return r.record(ctx, job, rel, ReleaseResult{Outcome: RolledBack, Previous: prev, Detail: sm.Detail})
}

// record keeps the result of a release as a deployment of its environment, from the release step
// that started it, and returns res.
func (r *Runner) record(ctx context.Context, job Job, rel Step, res ReleaseResult) (ReleaseResult, error) {
	err := r.Journal.Record(ctx, Deployment{
		Tenant: job.Tenant, Env: cmp.Or(job.Name, job.Env, config.LegacyEnvironment), TaskID: job.TaskID, Revision: job.Rev, Previous: res.Previous,
		Decision: cmp.Or(job.Decision, DecisionAuto), Outcome: res.Outcome, Detail: res.Detail, Started: rel.Started,
	})
	if err != nil {
		return ReleaseResult{}, fmt.Errorf("deploy: %w", err)
	}
	return res, nil
}

// envOf is the environment a journal step belongs to: none for a preview step.
func (j Job) envOf(step string) string {
	if step == StepUp || step == StepSmoke {
		return ""
	}
	return j.Env
}

// target is the environment a release of the job changes.
func (j Job) target() deployapi.EnvRef { return deployapi.EnvRef{Tenant: j.Tenant, Env: j.Env} }

// smoke runs a smoke step once: a finished step returns its recorded result. An adapter that
// has no smoke (ErrUnsupported) passes, as a tenant without a smoke command does today.
func (r *Runner) smoke(ctx context.Context, job Job, env deployapi.EnvRef, step string) (deployapi.SmokeResult, error) {
	st, err := r.start(ctx, job, step)
	if err != nil {
		return deployapi.SmokeResult{}, err
	}
	if st.Done {
		return deployapi.SmokeResult{OK: st.OK, Detail: st.Detail}, nil
	}
	res, err := r.Deployer.Smoke(ctx, env)
	if errors.Is(err, deployapi.ErrUnsupported) {
		res, err = deployapi.SmokeResult{OK: true}, nil
	}
	if err != nil {
		return deployapi.SmokeResult{}, fmt.Errorf("deploy: smoke: %w", err)
	}
	if err := r.Journal.Finish(ctx, job.TaskID, Step{Name: step, Env: job.envOf(step), Revision: job.Rev, OK: res.OK, Detail: res.Detail}); err != nil {
		return deployapi.SmokeResult{}, fmt.Errorf("deploy: %w", err)
	}
	return res, nil
}
