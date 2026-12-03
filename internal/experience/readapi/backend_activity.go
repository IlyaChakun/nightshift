package readapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

// maxDecisions bounds the decisions of one answer; the newest are kept.
const maxDecisions = 100

// Activity reads one page of the tenant's events in the timeline's words, masked.
func (b *Book) Activity(ctx context.Context, tenant string, q ActivityQuery) (ActivityPage, error) {
	if err := b.known(tenant); err != nil {
		return ActivityPage{}, err
	}
	qs := bookdb.New(b.Pool)
	rows, err := qs.ListEventsPage(ctx, bookdb.ListEventsPageParams{
		Tenant: tenant, Before: q.Before, Task: q.Task, Patterns: groups()[q.Group], Quiet: true, MaxRows: pageSize,
	})
	if err != nil {
		return ActivityPage{}, fmt.Errorf("readapi: activity: %w", err)
	}
	var ids []int64
	for _, e := range rows {
		if e.TaskID.Valid {
			ids = append(ids, e.TaskID.Int64)
		}
	}
	titles := map[int64]string{}
	if len(ids) > 0 {
		ts, err := qs.TaskTitles(ctx, bookdb.TaskTitlesParams{Tenant: tenant, Ids: ids})
		if err != nil {
			return ActivityPage{}, fmt.Errorf("readapi: activity titles: %w", err)
		}
		for _, t := range ts {
			titles[t.ID] = b.Mask.String(t.Title)
		}
	}
	page := ActivityPage{Events: []ActivityEvent{}, More: len(rows) == pageSize}
	for _, e := range rows {
		page.Last = e.ID // a dropped row still moves the page on
		// One event at a time, so the line is worded and masked exactly as the timeline does.
		lines := summary.BuildMaskedTimeline([]bookdb.BookEvent{e}, nil, b.Mask.String)
		if len(lines) == 0 {
			continue
		}
		what, keep := tidy(lines[0].What)
		if !keep {
			continue
		}
		ev := ActivityEvent{At: e.CreatedAt.Time, Who: who(lines[0].Who), What: what}
		if t, ok := titles[e.TaskID.Int64]; ok && e.TaskID.Valid {
			ev.Task = &TaskRef{ID: e.TaskID.Int64, Title: t}
		}
		page.Events = append(page.Events, ev)
	}
	return page, nil
}

// Decisions lists what was decided in the window and the last digest; a link to the pull request
// is built from the code host's address when the task has one.
func (b *Book) Decisions(ctx context.Context, tenant string, since time.Time) (DecisionsView, error) {
	if err := b.known(tenant); err != nil {
		return DecisionsView{}, err
	}
	ds, err := summary.Decisions(ctx, b.Pool, tenant, since)
	if err != nil {
		return DecisionsView{}, err
	}
	slices.Reverse(ds) // newest first
	if len(ds) > maxDecisions {
		ds = ds[:maxDecisions]
	}
	v := DecisionsView{Decisions: []DecisionLine{}}
	for _, d := range ds {
		line := DecisionLine{
			At: d.At, Task: TaskRef{ID: d.TaskID, Title: b.Mask.String(d.Title)}, Who: who(d.Actor),
			What: strings.ReplaceAll(d.Event, "_", " "), From: d.From, To: d.To,
		}
		if t, err := summary.TaskOf(ctx, b.Pool, tenant, d.TaskID); err == nil && t.PR > 0 && b.CodeHostURL != "" {
			line.Link = fmt.Sprintf("%s/%s/pull/%d", strings.TrimRight(b.CodeHostURL, "/"), t.Repo, t.PR)
		}
		v.Decisions = append(v.Decisions, line)
	}
	switch dg, err := summary.LatestDigest(ctx, b.Pool, tenant); {
	case err == nil:
		v.Digest = &DigestView{Text: noDoorIDs(b.Mask.String(dg.Text)), At: dg.At}
	case !errors.Is(err, summary.ErrNoDigest):
		return DecisionsView{}, err
	}
	return v, nil
}

// Spend reads what jobs that ended in the window cost, for every tenant the instance has.
func (b *Book) Spend(ctx context.Context, since time.Time, days int, only string) (Spend, error) {
	tenants := slices.Sorted(maps.Keys(b.Config))
	if only != "" {
		if err := b.known(only); err != nil {
			return Spend{}, err
		}
		tenants = []string{only}
	}
	at := pgtype.Timestamptz{Time: since, Valid: true}
	q := bookdb.New(b.Pool)
	s := Spend{Days: days, Tenant: only, ByProvider: []SpendProvider{}, ByDay: []SpendLine{}, ByRole: []SpendLine{}, ByModel: []SpendLine{}, ByTenant: []SpendLine{}, ByTask: []SpendLine{}}
	fail := func(err error) (Spend, error) { return Spend{}, fmt.Errorf("readapi: spend: %w", err) }

	day, err := q.SpendByDay(ctx, bookdb.SpendByDayParams{Tenants: tenants, Since: at})
	if err != nil {
		return fail(err)
	}
	for _, r := range day {
		s.ByDay = append(s.ByDay, SpendLine{Name: r.Name.Time.Format(time.DateOnly), CostUSD: r.Cost, Tokens: r.Tokens, Jobs: r.Jobs})
		s.Total.CostUSD += r.Cost
		s.Total.Tokens += r.Tokens
		s.Total.Jobs += r.Jobs
	}
	s.Total.Name = "all"
	role, err := q.SpendByRole(ctx, bookdb.SpendByRoleParams{Tenants: tenants, Since: at})
	if err != nil {
		return fail(err)
	}
	for _, r := range role {
		s.ByRole = append(s.ByRole, SpendLine{Name: r.Name, CostUSD: r.Cost, Tokens: r.Tokens, Jobs: r.Jobs})
	}
	model, err := q.SpendByModel(ctx, bookdb.SpendByModelParams{Tenants: tenants, Since: at})
	if err != nil {
		return fail(err)
	}
	for _, r := range model {
		s.ByModel = append(s.ByModel, SpendLine{Name: b.Mask.String(r.Name), CostUSD: r.Cost, Tokens: r.Tokens, Jobs: r.Jobs})
	}
	tenant, err := q.SpendByTenant(ctx, bookdb.SpendByTenantParams{Tenants: tenants, Since: at})
	if err != nil {
		return fail(err)
	}
	for _, r := range tenant {
		s.ByTenant = append(s.ByTenant, SpendLine{Name: r.Name, CostUSD: r.Cost, Tokens: r.Tokens, Jobs: r.Jobs})
	}
	prov, err := q.SpendByProvider(ctx, bookdb.SpendByProviderParams{Tenants: tenants, Since: at})
	if err != nil {
		return fail(err)
	}
	for _, r := range prov {
		s.ByProvider = append(s.ByProvider, SpendProvider{Name: b.Mask.String(r.Name), CostUSD: r.Cost, Tokens: r.Tokens, Jobs: r.Jobs, Subscription: b.Subscription[r.Name]})
	}
	task, err := q.SpendByTask(ctx, bookdb.SpendByTaskParams{Tenants: tenants, Since: at})
	if err != nil {
		return fail(err)
	}
	for _, r := range task {
		s.ByTask = append(s.ByTask, SpendLine{Name: r.Tenant + ": " + b.Mask.String(r.Title), CostUSD: r.Cost, Tokens: r.Tokens, Jobs: r.Jobs})
	}
	on, err := q.SpendOnTasks(ctx, bookdb.SpendOnTasksParams{Tenants: tenants, Since: at})
	if err != nil {
		return fail(err)
	}
	s.Shipped = Shipped{Tasks: on.ShippedTasks, MedianUSD: on.MedianShipped, LostTasks: on.LostTasks, LostUSD: on.LostCost}
	return s, nil
}
