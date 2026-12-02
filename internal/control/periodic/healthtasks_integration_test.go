package periodic_test

import (
	"context"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/periodic"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

type healthSource struct {
	alerts []summary.Alert
	prs    []summary.PRActivity
}

func (h *healthSource) OpenAlerts(context.Context, string) ([]summary.Alert, error) {
	return h.alerts, nil
}

func (h *healthSource) OpenPullRequests(context.Context, string) ([]summary.PRActivity, error) {
	return h.prs, nil
}

func (h *healthSource) DefaultBranchFailures(context.Context, string) ([]string, error) {
	return nil, nil
}

// redCI answers every CI read with a failing check: the facts a pull request task needs.
type redCI struct{}

func (redCI) CI(context.Context, string, string) (codehost.CIResult, error) {
	return codehost.CIResult{State: codehost.CIFailure, Failing: []string{"verify"}, Detail: "boom"}, nil
}

func TestHealthTasksOpenOnceAndCancelWhenTheAlertIsGone(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	ctx := t.Context()
	tenant := soloTenant()
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	src := &healthSource{
		alerts: []summary.Alert{{Number: 4, Rule: "go/x", Severity: "high", Path: "a.go", Created: now.Add(-40 * time.Hour)}},
		prs:    []summary.PRActivity{{Number: 7, Title: "t", Updated: now.Add(-30 * time.Hour), Created: time.Now().Add(time.Hour), HeadSHA: "abc", Author: "Example-Owner"}}, // logins ignore case
	}
	// Idle pull requests count only after a person gave the tenant work.
	if _, err := doors.AddTask(ctx, pool, tenant, "example-owner/example-solo", "first work", "owner", doors.Plan{}); err != nil {
		t.Fatal(err)
	}
	h := &periodic.HealthTasks{Pool: pool, Mover: &flow.Mover{Pool: pool}, Source: src, Checks: redCI{}, Now: func() time.Time { return now }}
	queued := func() []bookdb.BookTask {
		ts, err := bookdb.New(pool).ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: tenant.Name, States: []string{"queued"}})
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}

	if err := h.Run(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	if got := queued(); len(got) != 3 || got[1].Priority != -5 || got[2].Priority != -5 {
		t.Fatalf("tasks = %+v, want the person's task, an alert task and a pull request task at priority -5", got)
	}
	now = now.Add(2 * time.Hour)
	if err := h.Run(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	if got := queued(); len(got) != 3 {
		t.Fatalf("a second run opened tasks again: %+v", got)
	}

	src.alerts = nil // the alert is fixed
	now = now.Add(2 * time.Hour)
	if err := h.Run(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	if got := queued(); len(got) != 2 {
		t.Fatalf("the task of the fixed alert must be canceled, the pull request task stays: %+v", got)
	}
}

func soloTenant() config.Tenant {
	t := config.Tenant{Name: "example-solo", Governance: "solo", Repos: []string{"github.com/example-owner/example-solo"}}
	t.People.Owner.Chat, t.People.Owner.GitHub = "U0OWNER", "example-owner"
	t.People.Approvers = []string{"owner"}
	return t
}
