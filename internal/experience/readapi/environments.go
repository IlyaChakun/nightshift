package readapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Environments is what runs where for one tenant (design section 17, "Environments and
// promotion"; plan item E5): its environments in order, then any other one that has deployments.
type Environments struct {
	Environments []EnvironmentView `json:"environments"`
}

// EnvironmentView is one environment: what runs there, since when, who promoted it, what ran
// before, the last smoke and a revision that waits for a person. A field the book does not hold
// yet is absent.
type EnvironmentView struct {
	Name       string    `json:"name"`
	Promote    string    `json:"promote,omitempty"`
	Production bool      `json:"production"`
	Live       *Deployed `json:"live,omitempty"`
	Before     string    `json:"before,omitempty"`
	LastSmoke  *Smoke    `json:"last_smoke,omitempty"`
	// Waiting lists the revisions before this environment that wait for a person, were held, or
	// were promoted and not yet finished; one per repository of the tenant.
	Waiting []Pending `json:"waiting"`
}

// Pending is a revision before an environment: waiting for a person, held by one, or promoted.
type Pending struct {
	Deployed
	State string `json:"state"`
}

// Deployed is a revision on an environment, or one waiting before it: the short revision, the task
// that brought it, since when, and whether a person or the factory promoted it.
type Deployed struct {
	Revision   string    `json:"revision"`
	Task       *TaskRef  `json:"task,omitempty"`
	Since      time.Time `json:"since"`
	PromotedBy string    `json:"promoted_by,omitempty"`
}

// Smoke is the last smoke on an environment: passed, rolled_back (failed, the revision before runs
// again) or failed (no revision to return to), and when.
type Smoke struct {
	Result string    `json:"result"`
	At     time.Time `json:"at"`
}

// Environments reads the tenant's environments from tenant.yaml and their deployments from the
// book, through views that hold neither the platform output nor a person's id.
func (b *Book) Environments(ctx context.Context, tenant string) (Environments, error) {
	t, ok := b.Config[tenant]
	if !ok {
		return Environments{}, ErrNotFound
	}
	q := bookdb.New(b.Pool)
	latest, err := q.LatestDeployments(ctx, tenant)
	if err != nil {
		return Environments{}, fmt.Errorf("readapi: environments: %w", err)
	}
	waiting, err := q.WaitingPromotions(ctx, tenant)
	if err != nil {
		return Environments{}, fmt.Errorf("readapi: environments: %w", err)
	}
	out := Environments{Environments: []EnvironmentView{}}
	index := map[string]int{}
	add := func(name string) int {
		if i, ok := index[name]; ok {
			return i
		}
		index[name] = len(out.Environments)
		out.Environments = append(out.Environments, EnvironmentView{Name: name, Waiting: []Pending{}})
		return index[name]
	}
	for _, e := range t.Environments {
		v := &out.Environments[add(e.Name)]
		v.Promote, v.Production = e.Promote, e.Production
	}
	if len(t.Environments) == 0 {
		// The single release target deploys after every merge (config.LegacyEnvironment).
		out.Environments[add(config.LegacyEnvironment)].Promote = config.PromoteAuto
	}
	for _, r := range latest {
		v := &out.Environments[add(r.Environment)]
		v.LastSmoke = &Smoke{Result: smokeResult(r.Result), At: r.FinishedAt.Time}
		if err := b.live(ctx, q, tenant, r, v); err != nil {
			return Environments{}, err
		}
	}
	for _, w := range waiting {
		v := &out.Environments[add(w.Environment)]
		v.Waiting = append(v.Waiting, Pending{
			Revision: short(w.Revision), Task: &TaskRef{ID: w.TaskID, Title: b.Mask.String(w.Title)}, Since: w.CreatedAt.Time,
			State: w.State,
		})
	}
	slices.SortStableFunc(out.Environments, func(a, c EnvironmentView) int { return index[a.Name] - index[c.Name] })
	return out, nil
}

// live sets what runs on an environment from its latest deployment: the deployment's revision when
// it held or had nothing to return to, else the revision the rollback returned to, as the deployment
// that brought it left it.
func (b *Book) live(ctx context.Context, q *bookdb.Queries, tenant string, r bookdb.LatestDeploymentsRow, v *EnvironmentView) error {
	if r.Result != "rolled_back" {
		v.Live = &Deployed{Revision: short(r.Revision), Task: b.taskRef(r.TaskID, r.Title), Since: r.FinishedAt.Time, PromotedBy: r.PromotedBy}
		v.Before = short(r.Previous.String)
		return nil
	}
	if !r.Previous.Valid {
		return nil
	}
	v.Live = &Deployed{Revision: short(r.Previous.String), Since: r.FinishedAt.Time}
	d, err := q.DeploymentThatBrought(ctx, bookdb.DeploymentThatBroughtParams{Tenant: tenant, Environment: r.Environment, Revision: r.Previous.String})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // deployed before the book recorded deployments
	}
	if err != nil {
		return fmt.Errorf("readapi: environments: %w", err)
	}
	v.Live.Task, v.Live.PromotedBy = b.taskRef(d.TaskID, d.Title), d.PromotedBy
	v.Before = short(d.Previous.String)
	return nil
}

func (b *Book) taskRef(id pgtype.Int8, title pgtype.Text) *TaskRef {
	if !id.Valid {
		return nil
	}
	return &TaskRef{ID: id.Int64, Title: b.Mask.String(title.String)}
}

// smokeResult words a deployment's result as the last smoke.
func smokeResult(result string) string {
	switch result {
	case "released":
		return "passed"
	case "rollback_impossible":
		return "failed"
	}
	return result
}

// short is a revision as people read it.
func short(rev string) string { return rev[:min(7, len(rev))] }
