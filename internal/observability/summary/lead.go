package summary

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// LeadStats says how often Lead's spec had to be corrected in a window (plan item N20). It counts
// spec cards and what happened to each; it does not say why. A card is clean when the owner
// approved it and its task reached a pull request with no Edit, no Revisit and no escalation in
// between.
type LeadStats struct {
	Specs        int64 `json:"specs"`          // spec cards shown (`lead.spec` events)
	Clean        int64 `json:"clean"`          // approved and built to a pull request without a correction
	Edits        int64 `json:"edits"`          // Edit on a spec card, back to Lead
	Revisits     int64 `json:"revisits"`       // Revisit of an escalated task, back to Lead
	Escalations  int64 `json:"escalations"`    // a task stopped in `building` before a pull request
	Jobs         int64 `json:"jobs"`           // Lead jobs queued
	SentBackHard int64 `json:"sent_back_hard"` // replies a check sent back, any rule but coverage
	SentBackSoft int64 `json:"sent_back_soft"` // replies the coverage check sent back
	Failed       int64 `json:"failed"`         // Lead jobs that ended without a usable reply
}

// SentBack is every Lead job a check sent back or ended: hard, soft and failed.
func (l LeadStats) SentBack() int64 { return l.SentBackHard + l.SentBackSoft + l.Failed }

// Line is the one line of the status and the digest, empty when no spec card was shown.
func (l LeadStats) Line() string {
	if l.Specs == 0 {
		return ""
	}
	return fmt.Sprintf("Lead: %d spec%s, %d clean, %d edit%s, %d revisit%s, %d of %d job%s sent back",
		l.Specs, plural(l.Specs, "s", ""), l.Clean,
		l.Edits, plural(l.Edits, "s", ""), l.Revisits, plural(l.Revisits, "s", ""),
		l.SentBack(), l.Jobs, plural(l.Jobs, "s", ""))
}

// leadEvent is one row of the walk in countCards.
type leadEvent struct {
	task int64
	spec bool // a `lead.spec` event; otherwise a move
	at   time.Time
	move string // the move's event, for example "edit"
	to   string // the state the move ended in
}

// card is the spec card being walked in countCards.
type card struct {
	open, inWindow       bool
	approved, hasPR, bad bool // bad: a correction came before the pull request
}

// settle adds the card to clean when nothing corrected it.
func (c *card) settle(s *LeadStats) {
	if c.open && c.inWindow && c.approved && c.hasPR && !c.bad {
		s.Clean++
	}
}

// take applies one move to the card and counts a correction when the card is in the window.
func (c *card) take(e leadEvent, s *LeadStats) {
	var counter *int64
	switch {
	case e.move == "approve":
		c.approved = true
	case e.move == "pr_opened":
		c.hasPR = true
	case e.move == "edit":
		counter = &s.Edits
	case e.move == "revisit":
		counter = &s.Revisits
	case e.to == "escalated" && !c.hasPR:
		counter = &s.Escalations
	}
	if counter != nil {
		c.bad = true
		if c.inWindow {
			*counter++
		}
	}
}

// countCards walks events (grouped by task, oldest first) and tallies each spec card shown at or
// after since. The moves up to the next card of the task belong to the card.
func countCards(events []leadEvent, since time.Time) LeadStats {
	var s LeadStats
	var (
		task int64
		c    card
	)
	for _, e := range events {
		if e.task != task {
			c.settle(&s)
			c, task = card{}, e.task
		}
		switch {
		case e.spec:
			c.settle(&s)
			c = card{open: true, inWindow: !e.at.Before(since)}
			if c.inWindow {
				s.Specs++
			}
		case c.open:
			c.take(e, &s)
		}
	}
	c.settle(&s)
	return s
}

// BuildLead reads Lead's numbers for the tenant from the book, for the window from since.
func BuildLead(ctx context.Context, pool *pgxpool.Pool, tenant string, since time.Time) (LeadStats, error) {
	q := bookdb.New(pool)
	at := pgtype.Timestamptz{Time: since, Valid: true}
	rows, err := q.LeadCardEvents(ctx, bookdb.LeadCardEventsParams{Tenant: tenant, Since: at})
	if err != nil {
		return LeadStats{}, fmt.Errorf("summary: lead: %w", err)
	}
	events := make([]leadEvent, 0, len(rows))
	for _, r := range rows {
		events = append(events, leadEvent{task: r.TaskID.Int64, spec: r.Kind == "lead.spec", at: r.CreatedAt.Time, move: r.MoveEvent, to: r.ToState})
	}
	s := countCards(events, since)
	j, err := q.LeadJobStats(ctx, bookdb.LeadJobStatsParams{Tenant: tenant, Since: at})
	if err != nil {
		return LeadStats{}, fmt.Errorf("summary: lead: %w", err)
	}
	s.Jobs, s.SentBackHard, s.SentBackSoft, s.Failed = j.Jobs, j.RejectedHard, j.RejectedSoft, j.Failed
	return s, nil
}
