package readapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/knowledge/memory"
	"github.com/ilyachakun/nightshift/internal/knowledge/search"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

const (
	day         = 24 * time.Hour
	maxNotes    = 30
	searchLimit = 20
)

// Overview reads the tenant's waiting cards, running jobs and the last 24 hours.
func (b *Book) Overview(ctx context.Context, tenant string) (Overview, error) {
	if err := b.known(tenant); err != nil {
		return Overview{}, err
	}
	q := bookdb.New(b.Pool)
	o := Overview{Version: b.Version, Waiting: []Waiting{}, Running: []Running{}, CI: CI{Repos: []CIRepo{}, Signals: []CISignal{}}}
	if err := b.cardsWaiting(ctx, q, tenant, &o); err != nil {
		return Overview{}, err
	}
	if err := b.promotionsWaiting(ctx, q, tenant, &o); err != nil {
		return Overview{}, err
	}
	jobs, err := q.RunningJobs(ctx, tenant)
	if err != nil {
		return Overview{}, fmt.Errorf("readapi: running: %w", err)
	}
	for _, j := range jobs {
		o.Running = append(o.Running, Running{Role: j.Role, Task: b.Mask.String(j.Title), Since: j.Since.Time})
	}
	now := time.Now()
	c, err := summary.Count(ctx, b.Pool, tenant, now.Add(-day))
	if err != nil {
		return Overview{}, fmt.Errorf("readapi: counters: %w", err)
	}
	o.Day = Day{TasksCreated: c.TasksCreated, TasksFinished: c.TasksFinished, Jobs: c.Jobs, Tokens: c.Tokens, CostUSD: c.CostUSD, LimitHits: c.LimitHits}
	prov, err := q.SpendByProvider(ctx, bookdb.SpendByProviderParams{Tenants: []string{tenant}, Since: pgtype.Timestamptz{Time: now.Add(-day), Valid: true}})
	if err != nil {
		return Overview{}, fmt.Errorf("readapi: providers: %w", err)
	}
	for _, r := range prov {
		if b.Subscription[r.Name] {
			o.Day.EstimatedUSD += r.Cost
		}
	}
	o.Lead = Lead{Specs: c.Lead.Specs, Clean: c.Lead.Clean, Edits: c.Lead.Edits, Revisits: c.Lead.Revisits, SentBack: c.Lead.SentBack()}
	for _, r := range c.CI.Repos {
		o.CI.Repos = append(o.CI.Repos, CIRepo{Repo: r.Repo, Runs: r.Runs, Learning: r.Learning(), Unknown: r.Unknown, Flaky: nonNil(r.Flaky)})
	}
	for _, s := range c.CI.Signals {
		o.CI.Signals = append(o.CI.Signals, CISignal{Repo: s.Repo, Workflow: s.Workflow, Job: s.Job, Kind: s.Kind, State: string(s.State), Recent: s.Recent})
	}
	return o, nil
}

// Instance reads every tenant's waiting cards, running jobs and last 24 hours in one list.
func (b *Book) Instance(ctx context.Context) (Instance, error) {
	out := Instance{Version: b.Version, Tenants: []InstanceTenant{}}
	for _, name := range slices.Sorted(maps.Keys(b.Config)) {
		o, err := b.Overview(ctx, name)
		if err != nil {
			return Instance{}, err
		}
		row := InstanceTenant{Name: name, Waiting: len(o.Waiting), Running: len(o.Running), TasksCreated: o.Day.TasksCreated, Jobs: o.Day.Jobs, CostUSD: o.Day.CostUSD, EstimatedUSD: o.Day.EstimatedUSD}
		last, err := bookdb.New(b.Pool).LastJobActivity(ctx, name)
		if err != nil {
			return Instance{}, fmt.Errorf("readapi: instance: %w", err)
		}
		if last.Valid {
			row.LastActivity = &last.Time
		}
		out.Tenants = append(out.Tenants, row)
	}
	return out, nil
}

// Health lists what the book records about the factory. Signals it cannot know without calling
// out (the code host, the chat service) are listed as not recorded, never probed.
func (b *Book) Health(ctx context.Context, tenant string) (Health, error) {
	if err := b.known(tenant); err != nil {
		return Health{}, err
	}
	q := bookdb.New(b.Pool)
	h := Health{Signals: []Signal{{Name: "Book", Recorded: true, Text: "reachable"}}}
	at := func(name string, t pgtype.Timestamptz) {
		s := Signal{Name: name}
		if t.Valid {
			s.Recorded, s.At = true, &t.Time
		}
		h.Signals = append(h.Signals, s)
	}
	last, err := q.LastJobActivity(ctx, tenant)
	if err != nil {
		return Health{}, fmt.Errorf("readapi: health: %w", err)
	}
	at("This tenant: last job started or finished", last)
	var anyTenant pgtype.Timestamptz
	for name := range b.Config {
		t, err := q.LastJobActivity(ctx, name)
		if err != nil {
			return Health{}, fmt.Errorf("readapi: health: %w", err)
		}
		if t.Valid && (!anyTenant.Valid || t.Time.After(anyTenant.Time)) {
			anyTenant = t
		}
	}
	at("Worker (shared by all tenants): last job started or finished", anyTenant)
	queue, err := q.QueueStats(ctx, tenant)
	if err != nil {
		return Health{}, fmt.Errorf("readapi: health: %w", err)
	}
	s := Signal{Name: "Queue", Recorded: true, Text: fmt.Sprintf("%d waiting", queue.Queued)}
	if queue.Oldest.Valid {
		s.At = &queue.Oldest.Time
	}
	h.Signals = append(h.Signals, s)
	msg, err := q.LastOwnerMessage(ctx, tenant)
	if err != nil {
		return Health{}, fmt.Errorf("readapi: health: %w", err)
	}
	at("Chat: last message from the owner", msg)
	d, err := summary.LatestDigest(ctx, b.Pool, tenant)
	switch {
	case err == nil:
		h.Signals = append(h.Signals, Signal{Name: "Digest: last sent", Recorded: true, At: &d.At})
	case errors.Is(err, summary.ErrNoDigest):
		h.Signals = append(h.Signals, Signal{Name: "Digest: last sent"})
	default:
		return Health{}, fmt.Errorf("readapi: health: %w", err)
	}
	// Not recorded in the book today; shown as such until a signal is stored.
	for _, name := range []string{"Code host: last contact", "Rate limits"} {
		h.Signals = append(h.Signals, Signal{Name: name})
	}
	return h, nil
}

// Memory lists what the factory keeps: facts, task outcomes, agent notes (unverified) and lessons.
func (b *Book) Memory(ctx context.Context, tenant string) (Memory, error) {
	if err := b.known(tenant); err != nil {
		return Memory{}, err
	}
	m := Memory{Facts: []Fact{}}
	page, err := memory.Store{Pool: b.Pool}.Read(ctx, tenant)
	if err != nil {
		return Memory{}, fmt.Errorf("readapi: memory: %w", err)
	}
	now := time.Now()
	for _, e := range page.Entries {
		if !e.ExpiresAt.IsZero() && e.ExpiresAt.Before(now) {
			continue
		}
		f := Fact{Text: b.Mask.String(e.Text), Source: b.Mask.String(e.Source)}
		if !e.ExpiresAt.IsZero() {
			f.Expires = &e.ExpiresAt
		}
		m.Facts = append(m.Facts, f)
	}
	if m.Outcomes, err = b.notes(ctx, []string{tenant}, "task_outcome"); err != nil {
		return Memory{}, err
	}
	if m.Notes, err = b.notes(ctx, []string{tenant}, "note"); err != nil {
		return Memory{}, err
	}
	if m.Lessons, err = b.notes(ctx, []string{tenant, search.FactoryScope}, "learning"); err != nil {
		return Memory{}, err
	}
	return m, nil
}

func (b *Book) notes(ctx context.Context, tenants []string, kind string) ([]Note, error) {
	rows, err := bookdb.New(b.Pool).ListDocumentsByKind(ctx, bookdb.ListDocumentsByKindParams{Tenants: tenants, Kind: kind, MaxRows: maxNotes})
	if err != nil {
		return nil, fmt.Errorf("readapi: %s: %w", kind, err)
	}
	out := make([]Note, 0, len(rows))
	for _, r := range rows {
		out = append(out, Note{Title: b.Mask.String(r.Title), Text: b.Mask.String(r.Body), At: r.At.Time, Unverified: r.Status == "proposed"})
	}
	return out, nil
}

// Search asks the one reader of the index as the door does: its kinds, its visibility, full text
// only, so no outside call is made.
func (b *Book) Search(ctx context.Context, tenant, words string) ([]Found, error) {
	if err := b.known(tenant); err != nil {
		return nil, err
	}
	hits, err := (&search.Index{Pool: b.Pool, Mask: b.Mask.String}).Read(ctx, search.ReaderDoor, tenant, words, nil, searchLimit)
	if err != nil {
		return nil, fmt.Errorf("readapi: search: %w", err)
	}
	out := make([]Found, 0, len(hits))
	for _, h := range hits {
		out = append(out, Found{Title: h.Title, Kind: h.Kind, Quote: h.Quote, At: h.QuotedAt, Unverified: h.Status == "proposed"})
	}
	return out, nil
}

// promotionsWaiting adds the merged tasks whose revision waits for a person's Promote to what
// waits for the owner: the card is in the chat thread of the waiting revision's task (live round
// E7, 2026-12-04).
func (b *Book) promotionsWaiting(ctx context.Context, q *bookdb.Queries, tenant string, o *Overview) error {
	waits, err := q.TaskPromotionWaits(ctx, tenant)
	if err != nil {
		return fmt.Errorf("readapi: waiting promotions: %w", err)
	}
	where := b.Config[tenant].Chat.Adapter
	for _, w := range waits {
		// An earlier task the waiting revision carries: the owner decides on the carrier's card,
		// which is listed itself (live round of 2026-12-09, task 1077), as the inbox door does.
		if carried(waits, w) || slices.ContainsFunc(o.Waiting, func(x Waiting) bool { return x.Task.ID == w.TaskID }) {
			continue
		}
		t, err := q.GetTask(ctx, w.TaskID)
		if err != nil {
			return fmt.Errorf("readapi: waiting promotion task: %w", err)
		}
		it := b.item(t.ID, t.Title, t.State, t.Repo, int(t.PrNumber.Int32), t.UpdatedAt.Time)
		it.Waits = w.Environment
		text := "Merged; it waits for Promote or Hold before " + w.Environment + "."
		o.Waiting = append(o.Waiting, Waiting{Task: it, Since: t.UpdatedAt.Time, Text: text, Where: where})
	}
	return nil
}

// escalatedText is the card text of an escalated task: why it stopped, from its last move, and
// what the owner decides (live round of 2026-12-09: the card showed the handoff's arrays).
func (b *Book) escalatedText(ctx context.Context, q *bookdb.Queries, id int64) (string, error) {
	events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: id, Valid: true})
	if err != nil {
		return "", fmt.Errorf("readapi: escalated task: %w", err)
	}
	ask := escalatedAsk
	for _, e := range slices.Backward(events) {
		var p struct{ From, Event string }
		if e.Kind == "task.moved" && json.Unmarshal(e.Payload, &p) == nil {
			if p.From == string(flow.Merging) && p.Event == string(flow.InfraFailed) {
				ask = mergedAsk // no button undoes a merge
			}
			break
		}
	}
	return strings.TrimSpace(outcomeOf(string(flow.Escalated), "", events) + " " + ask), nil
}

// cardsWaiting adds the tenant's tasks whose next step is the owner's, each with the newest text
// Lead, the conductor or the owner wrote; an escalated task says why it stopped instead.
func (b *Book) cardsWaiting(ctx context.Context, q *bookdb.Queries, tenant string, o *Overview) error {
	waiting, err := q.ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: tenant, States: flow.Names(flow.State.WaitsForOwner)})
	if err != nil {
		return fmt.Errorf("readapi: waiting: %w", err)
	}
	where := b.Config[tenant].Chat.Adapter
	for _, t := range waiting {
		var text string
		var err error
		if t.State == string(flow.Escalated) {
			// Its newest text is Builder's handoff, a payload: say why it stopped, as the task page does.
			text, err = b.escalatedText(ctx, q, t.ID)
		} else {
			text, err = b.askedText(ctx, tenant, t.ID, t.State, int(t.PrNumber.Int32))
		}
		if err != nil {
			return err
		}
		o.Waiting = append(o.Waiting, Waiting{Task: b.item(t.ID, t.Title, t.State, t.Repo, int(t.PrNumber.Int32), t.UpdatedAt.Time), Since: t.UpdatedAt.Time, Text: text, Where: where})
	}
	return nil
}

// askedText is what the owner was asked about a waiting task. While a spec or a design waits it is
// Lead's card, the one that waits or else the newest. Later it is a promotion card that waits, else
// the task's status line. A review with no card says that its pull request waits. Any other task with
// no card falls back
// to the newest text written about it (live round of 2026-12-09: a spec card showed the `lead.spec`
// payload and a review the handoff arrays, the newest events of their tasks).
func (b *Book) askedText(ctx context.Context, tenant string, id int64, state string, pr int) (string, error) {
	entries, err := b.conversation(ctx, tenant, id, state)
	if err != nil {
		return "", err
	}
	// Lead's card is the question while the spec or the design waits; later it is answered, and only
	// a promotion card still asks.
	leadAsks := state == string(flow.Spec) || state == string(flow.DesignReview)
	newest, status := "", ""
	for _, e := range slices.Backward(entries) {
		switch {
		case e.Card == nil:
		case e.Who != "lead":
			if status == "" {
				status = e.Text
			}
		case !leadAsks && !isPromotion(e.Card):
		case e.Card.Waiting:
			return e.Text, nil
		case leadAsks && newest == "":
			newest = e.Text
		}
	}
	if text := cmp.Or(newest, status); text != "" {
		return text, nil
	}
	if state == string(flow.HumanReview) {
		// The chat gets no card for a review: the pull request itself asks (live round of 2026-12-09).
		if pr > 0 {
			return fmt.Sprintf("Pull request #%d passed the checks and Verifier. It waits for your review on the code host.", pr), nil
		}
		return "The pull request passed the checks and Verifier. It waits for your review on the code host.", nil
	}
	return b.newestText(ctx, tenant, id)
}

// newestText is the newest text Lead, the conductor or the owner wrote about the task in words.
// An event that carries fields, not a text, is skipped: its full text is the payload, key by key.
func (b *Book) newestText(ctx context.Context, tenant string, id int64) (string, error) {
	entries, err := summary.MaskedTimeline(ctx, b.Pool, tenant, id, b.Mask.String)
	if err != nil {
		return "", fmt.Errorf("readapi: card text: %w", err)
	}
	for _, e := range slices.Backward(entries) {
		// summary.fullText writes "<kind> <text>" for words and "<kind>\n<key>: <value>..." for fields.
		if kind, _, _ := strings.Cut(e.Full, "\n"); e.Full != "" && strings.Contains(kind, " ") {
			return e.Full, nil
		}
	}
	return "", nil
}
