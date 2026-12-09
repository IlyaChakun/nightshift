package readapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

// Book reads the factory's state: tenants from the instance, roles from the image's files,
// tasks from the book. Pool must connect as the SELECT-only role; Book never writes.
type Book struct {
	Pool         *pgxpool.Pool
	Config       map[string]config.Tenant
	Standards    fs.FS // standards/<set>/<stack>/<card>.yaml
	Roles        fs.FS // roles/<name>.yaml and roles/<name>.md
	Mask         *mask.Masker
	DoorOpen     func(tenant string) bool // whether a tenant's remote MCP door is open
	CodeHostURL  string                   // base of the code host's web address, for links to pull requests
	Version      string                   // the running tag, shown on the overview
	Subscription map[string]bool          // providers billed by subscription: their cost is an API-price estimate
}

// Tenants lists the instance's tenants by name.
func (b *Book) Tenants(context.Context) ([]Tenant, error) {
	var out []Tenant
	for _, name := range slices.Sorted(maps.Keys(b.Config)) {
		t := b.Config[name]
		out = append(out, Tenant{
			Name: name, Profile: string(flow.ProfileFor(t.Governance)), Repos: t.Repos,
			Chat: t.Chat.Adapter, Tracker: t.Tracker.Adapter,
			Door:   Door{Remote: b.DoorOpen != nil && b.DoorOpen(name), ToolsOff: nonNil(t.MCP.ToolsOff)},
			Review: Review{Mode: t.Review.Mode, Sample: t.Review.Sample},
		})
	}
	return out, nil
}

// Agents lists the roles with their prompts.
func (b *Book) Agents(context.Context) ([]Agent, error) {
	roles, err := config.LoadRoles(b.Roles)
	if err != nil {
		return nil, err
	}
	var out []Agent
	for _, name := range slices.Sorted(maps.Keys(roles)) {
		r := roles[name]
		a := Agent{Name: name, Access: r.Access, Skills: nonNil(r.Skills), Model: r.Model, Effort: r.Effort}
		a.Limits.Minutes, a.Limits.Tokens = r.Limits.Minutes, r.Limits.Tokens
		if a.Model == nil {
			a.Model = map[string]string{}
		}
		if md, err := fs.ReadFile(b.Roles, name+".md"); err == nil {
			a.Prompt = b.Mask.String(string(md))
		}
		out = append(out, a)
	}
	return out, nil
}

func (b *Book) known(tenant string) error {
	if _, ok := b.Config[tenant]; !ok {
		return ErrNotFound
	}
	return nil
}

// Tasks lists the tenant's tasks that changed since a time, and the open ones however old.
func (b *Book) Tasks(ctx context.Context, tenant string, since time.Time) ([]TaskItem, error) {
	if err := b.known(tenant); err != nil {
		return nil, err
	}
	q := bookdb.New(b.Pool)
	recent, err := q.ListRecentTasks(ctx, bookdb.ListRecentTasksParams{Tenant: tenant, Since: pgtype.Timestamptz{Time: since, Valid: true}, MaxRows: 200})
	if err != nil {
		return nil, fmt.Errorf("readapi: tasks: %w", err)
	}
	open, err := q.ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: tenant, States: flow.Names(flow.Open)})
	if err != nil {
		return nil, fmt.Errorf("readapi: open tasks: %w", err)
	}
	waits, err := summary.PromotionWaits(ctx, b.Pool, tenant)
	if err != nil {
		return nil, fmt.Errorf("readapi: %w", err)
	}
	byID := map[int64]TaskItem{}
	for _, r := range recent {
		byID[r.ID] = b.item(r.ID, r.Title, r.State, r.Repo, int(r.PrNumber.Int32), r.UpdatedAt.Time)
	}
	for _, r := range open {
		byID[r.ID] = b.item(r.ID, r.Title, r.State, r.Repo, int(r.PrNumber.Int32), r.UpdatedAt.Time)
	}
	for id, it := range byID {
		it.Waits = waits[id]
		byID[id] = it
	}
	out := slices.Collect(maps.Values(byID))
	slices.SortFunc(out, func(a, c TaskItem) int { return c.Updated.Compare(a.Updated) })
	return out, nil
}

func (b *Book) item(id int64, title, state, repo string, pr int, updated time.Time) TaskItem {
	return TaskItem{ID: id, Title: b.Mask.String(title), State: state, Repo: repo, PR: pr, Updated: updated}
}

// Task reads one task: its line, the states it passed and the masked timeline.
func (b *Book) Task(ctx context.Context, tenant string, id int64) (TaskDetail, error) {
	if err := b.known(tenant); err != nil {
		return TaskDetail{}, err
	}
	line, err := summary.TaskOf(ctx, b.Pool, tenant, id)
	if errors.Is(err, summary.ErrNoTask) {
		return TaskDetail{}, ErrNotFound
	}
	if err != nil {
		return TaskDetail{}, fmt.Errorf("readapi: task: %w", err)
	}
	entries, err := summary.MaskedTimeline(ctx, b.Pool, tenant, id, b.Mask.String)
	if err != nil {
		return TaskDetail{}, fmt.Errorf("readapi: timeline: %w", err)
	}
	events, err := bookdb.New(b.Pool).ListTaskEvents(ctx, pgtype.Int8{Int64: id, Valid: true})
	if err != nil {
		return TaskDetail{}, fmt.Errorf("readapi: events: %w", err)
	}
	d := TaskDetail{Task: b.item(line.ID, line.Title, line.State, line.Repo, line.PR, line.Updated), Path: []PathStep{}, Timeline: []TimelineEntry{}}
	d.Task.Waits = line.Waits
	for _, e := range events {
		var p struct {
			To string `json:"to"`
		}
		if e.Kind == "task.moved" && json.Unmarshal(e.Payload, &p) == nil && p.To != "" {
			d.Path = append(d.Path, PathStep{State: p.To, At: e.CreatedAt.Time})
		}
	}
	d.Spec = b.lastSpec(events)
	if d.Task.PR > 0 && b.CodeHostURL != "" {
		d.PRURL = fmt.Sprintf("%s/%s/pull/%d", strings.TrimRight(b.CodeHostURL, "/"), line.Repo, line.PR)
	}
	tt, err := bookdb.New(b.Pool).TaskTotals(ctx, id)
	if err != nil {
		return TaskDetail{}, fmt.Errorf("readapi: totals: %w", err)
	}
	d.Totals = Totals{Runs: tt.Runs, CostUSD: tt.Cost}
	if tt.FirstStart.Valid && tt.LastFinish.Valid && tt.LastFinish.Time.After(tt.FirstStart.Time) {
		d.Totals.Seconds = int64(tt.LastFinish.Time.Sub(tt.FirstStart.Time).Seconds())
	}
	for _, e := range entries {
		what, keep := tidy(e.What)
		if !keep {
			continue
		}
		d.Timeline = append(d.Timeline, TimelineEntry{At: e.At, Who: who(e.Who), What: what, Full: e.Full})
	}
	if d.Outcome, err = b.outcome(ctx, tenant, d.Task, events); err != nil {
		return TaskDetail{}, err
	}
	return d, nil
}

// lastSpec is the view of the newest spec Lead wrote, or nil.
func (b *Book) lastSpec(events []bookdb.BookEvent) *SpecView {
	for _, e := range slices.Backward(events) {
		if e.Kind == "lead.spec" {
			return b.specView(e.Payload)
		}
	}
	return nil
}

// outcome is outcomeOf, except for a task a later revision carries before a Promote: its own card
// was superseded, so it names the task whose card the owner decides on (live round of 2026-12-09).
func (b *Book) outcome(ctx context.Context, tenant string, task TaskItem, events []bookdb.BookEvent) (string, error) {
	if task.Waits == "" {
		return outcomeOf(task.State, "", events), nil
	}
	waits, err := bookdb.New(b.Pool).TaskPromotionWaits(ctx, tenant)
	if err != nil {
		return "", fmt.Errorf("readapi: promotion waits: %w", err)
	}
	for _, w := range waits {
		if w.TaskID == task.ID && carried(waits, w) {
			return fmt.Sprintf("Merged, but not deployed to %s yet: it goes with the revision of #%d, which waits for a person's Promote.", w.Environment, w.Carrier), nil
		}
	}
	return outcomeOf(task.State, task.Waits, events), nil
}

// who keeps a role or "system", names a worker event after its role, and names every other actor
// "owner": the book holds a person's chat or code host id there, which no screen shows.
func who(actor string) string {
	switch actor {
	case "system", "lead", "builder", "verifier", "reader", "conductor":
		return actor
	}
	if role, ok := strings.CutPrefix(actor, "worker:"); ok {
		switch role {
		case "lead", "builder", "verifier", "reader":
			return role
		}
		return "worker"
	}
	return "owner"
}

// specView words Lead's spec: its goal and each criterion as one sentence, masked. A payload that
// is not a spec gives nil.
func (b *Book) specView(raw json.RawMessage) *SpecView {
	var s struct {
		Title    string `json:"title"`
		Goal     string `json:"goal"`
		Criteria []struct {
			Given string `json:"given"`
			When  string `json:"when"`
			Then  string `json:"then"`
		} `json:"acceptance_criteria"`
	}
	if json.Unmarshal(raw, &s) != nil || s.Goal == "" {
		return nil
	}
	v := &SpecView{Title: b.Mask.String(s.Title), Goal: b.Mask.String(s.Goal), Criteria: []string{}}
	for _, c := range s.Criteria {
		v.Criteria = append(v.Criteria, b.Mask.String(fmt.Sprintf("Given %s, when %s, then %s.", c.Given, c.When, c.Then)))
	}
	return v
}

// outcomeOf says where the task stands and why, from the last move's cause, so the top of the task
// page answers "why is it stopped" without the log. Empty while the task simply runs. A merged
// revision that waits for a Promote (waits) is said first: the task is not deployed there yet.
func outcomeOf(state, waits string, events []bookdb.BookEvent) string {
	if waits != "" {
		return "Merged, but not deployed to " + waits + " yet: the revision waits for a person's Promote."
	}
	switch state {
	case "escalated", "canceled", "rejected", "released", "rolled_back":
	default:
		return ""
	}
	for _, e := range slices.Backward(events) {
		if e.Kind != "task.moved" {
			continue
		}
		var p struct {
			From  string `json:"from"`
			To    string `json:"to"`
			Event string `json:"event"`
		}
		if json.Unmarshal(e.Payload, &p) != nil || p.To != state {
			return ""
		}
		w := strings.NewReplacer("_", " ").Replace
		out := "It is " + w(state)
		if p.From != "" {
			out += " after " + w(p.From)
		}
		if p.Event != "" {
			out += ", cause: " + w(p.Event)
		}
		return out + "."
	}
	return ""
}

// carried reports whether a later waiting revision carries w's task and the owner can decide on
// that revision's card: its own task still waits. A carrier the flow took back (building again,
// rolled back) is asked about nowhere, so its earlier tasks wait for themselves.
func carried(waits []bookdb.TaskPromotionWaitsRow, w bookdb.TaskPromotionWaitsRow) bool {
	return w.Carrier != w.TaskID && slices.ContainsFunc(waits, func(x bookdb.TaskPromotionWaitsRow) bool {
		return x.TaskID == w.Carrier && x.Carrier == w.Carrier
	})
}
