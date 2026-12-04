package deploy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// BookJournal keeps the journal in book.deploy_steps, the steps of a named environment in
// book.deploy_env_steps, and the deployments in book.deployments.
type BookJournal struct{ Q *bookdb.Queries }

var _ Journal = BookJournal{}

// Start implements Journal.
func (j BookJournal) Start(ctx context.Context, tenant string, taskID int64, env, step string) (Step, error) {
	var row bookdb.BookDeployStep
	var err error
	if env == "" {
		row, err = j.Q.StartDeployStep(ctx, bookdb.StartDeployStepParams{Tenant: tenant, TaskID: taskID, Step: step})
	} else {
		var er bookdb.BookDeployEnvStep
		er, err = j.Q.StartDeployEnvStep(ctx, bookdb.StartDeployEnvStepParams{Tenant: tenant, TaskID: taskID, Environment: env, Step: step})
		row = bookdb.BookDeployStep{Step: er.Step, State: er.State, Revision: er.Revision, Previous: er.Previous, Ok: er.Ok, Detail: er.Detail, StartedAt: er.StartedAt}
	}
	if err != nil {
		return Step{}, fmt.Errorf("journal: start %s %s: %w", env, step, err)
	}
	return Step{
		Name: row.Step, Env: env, Done: row.State == "done", Started: row.StartedAt.Time,
		Revision: deployapi.Revision(row.Revision.String), Previous: deployapi.Revision(row.Previous.String),
		OK: row.Ok.Bool, Detail: row.Detail,
	}, nil
}

// Finish implements Journal.
func (j BookJournal) Finish(ctx context.Context, taskID int64, s Step) error {
	rev, prev, ok := text(string(s.Revision)), text(string(s.Previous)), pgtype.Bool{Bool: s.OK, Valid: true}
	var err error
	if s.Env == "" {
		err = j.Q.FinishDeployStep(ctx, bookdb.FinishDeployStepParams{TaskID: taskID, Step: s.Name, Detail: s.Detail, Revision: rev, Previous: prev, Ok: ok})
	} else {
		err = j.Q.FinishDeployEnvStep(ctx, bookdb.FinishDeployEnvStepParams{TaskID: taskID, Environment: s.Env, Step: s.Name, Detail: s.Detail, Revision: rev, Previous: prev, Ok: ok})
	}
	if err != nil {
		return fmt.Errorf("journal: finish %s %s: %w", s.Env, s.Name, err)
	}
	return nil
}

// ClearPreview implements Journal.
func (j BookJournal) ClearPreview(ctx context.Context, taskID int64) error {
	if err := j.Q.ClearDeploySteps(ctx, taskID); err != nil {
		return fmt.Errorf("journal: clear: %w", err)
	}
	return nil
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// Reset implements Journal.
func (j BookJournal) Reset(ctx context.Context, taskID int64, env, step string) error {
	var err error
	if env == "" {
		err = j.Q.ResetDeployStep(ctx, bookdb.ResetDeployStepParams{TaskID: taskID, Step: step})
	} else {
		err = j.Q.ResetDeployEnvStep(ctx, bookdb.ResetDeployEnvStepParams{TaskID: taskID, Environment: env, Step: step})
	}
	if err != nil {
		return fmt.Errorf("journal: reset %s %s: %w", env, step, err)
	}
	return nil
}

// Record implements Journal.
func (j BookJournal) Record(ctx context.Context, d Deployment) error {
	err := j.Q.RecordDeployment(ctx, bookdb.RecordDeploymentParams{
		Tenant: d.Tenant, Environment: d.Env, TaskID: pgtype.Int8{Int64: d.TaskID, Valid: d.TaskID != 0},
		Revision: string(d.Revision), Previous: text(string(d.Previous)), Decision: d.Decision,
		Result: string(d.Outcome), Detail: d.Detail, StartedAt: pgtype.Timestamptz{Time: cmp.Or(d.Started, time.Now()), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("journal: record deployment: %w", err)
	}
	return nil
}

// Last implements Journal.
func (j BookJournal) Last(ctx context.Context, tenant, env string) (Deployment, error) {
	row, err := j.Q.LastDeployment(ctx, bookdb.LastDeploymentParams{Tenant: tenant, Environment: env})
	if errors.Is(err, pgx.ErrNoRows) {
		return Deployment{}, ErrNoDeployment
	}
	if err != nil {
		return Deployment{}, fmt.Errorf("journal: last deployment on %s: %w", env, err)
	}
	return Deployment{Tenant: tenant, Env: env, TaskID: row.TaskID.Int64, Revision: deployapi.Revision(row.Revision), Outcome: ReleaseOutcome(row.Result)}, nil
}
