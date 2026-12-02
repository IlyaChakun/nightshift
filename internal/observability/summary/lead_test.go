package summary

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

func TestLeadLine(t *testing.T) {
	cases := []struct {
		name string
		in   LeadStats
		want string
	}{
		{"no spec, no line", LeadStats{Jobs: 4, Failed: 1}, ""},
		{"the market-brain baseline", LeadStats{Specs: 6, Clean: 1, Edits: 3, Revisits: 2, Jobs: 28, SentBackHard: 12, SentBackSoft: 6, Failed: 1},
			"Lead: 6 specs, 1 clean, 3 edits, 2 revisits, 19 of 28 jobs sent back"},
		{"singular", LeadStats{Specs: 1, Clean: 1, Jobs: 1}, "Lead: 1 spec, 1 clean, 0 edits, 0 revisits, 0 of 1 job sent back"},
	}
	for _, c := range cases {
		if got := c.in.Line(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLeadLineInStatusAndDigest(t *testing.T) {
	s := Summary{Since: time.Now().Add(-time.Hour), Lead: LeadStats{Specs: 2, Clean: 1, Edits: 1, Jobs: 5, SentBackHard: 1}}
	want := "Lead: 2 specs, 1 clean, 1 edit, 0 revisits, 1 of 5 jobs sent back"
	if got := s.Format(); !strings.Contains(got, want) {
		t.Errorf("status lacks the Lead line:\n%s", got)
	}
	if got := (Digest{Summary: s}).Format(); !strings.Contains(got, want) {
		t.Errorf("digest lacks the Lead line:\n%s", got)
	}
	quiet := Summary{Since: time.Now().Add(-time.Hour)}
	if strings.Contains(quiet.Format(), "Lead:") || strings.Contains((Digest{Summary: quiet}).Format(), "Lead:") {
		t.Error("a window with no spec shows a Lead line")
	}
}

func TestCountCards(t *testing.T) {
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	spec := func(task int64, h int) leadEvent {
		return leadEvent{task: task, spec: true, at: t0.Add(time.Duration(h) * time.Hour)}
	}
	move := func(task int64, ev, to string) leadEvent { return leadEvent{task: task, move: ev, to: to, at: t0} }
	events := []leadEvent{
		// Task 1: clean.
		spec(1, 0), move(1, "approve", "queued"), move(1, "pr_opened", "preview"),
		// Task 2: edited, then a clean second card.
		spec(2, 0), move(2, "edit", "grilling"), spec(2, 1), move(2, "approve", "queued"), move(2, "pr_opened", "preview"),
		// Task 3: approved, escalated in building, revisited, new card approved and built.
		spec(3, 0), move(3, "approve", "queued"), move(3, "escalate", "escalated"), move(3, "revisit", "grilling"),
		spec(3, 2), move(3, "approve", "queued"), move(3, "pr_opened", "preview"),
		// Task 4: approved, escalated, continued: not clean, no revisit.
		spec(4, 0), move(4, "approve", "queued"), move(4, "job_failed", "escalated"), move(4, "continue", "building"), move(4, "pr_opened", "preview"),
		// Task 5: an escalation after the pull request is not a Lead miss.
		spec(5, 0), move(5, "approve", "queued"), move(5, "pr_opened", "preview"), move(5, "infra_failed", "escalated"),
		// Task 6: approved, still building: not clean yet.
		spec(6, 0), move(6, "approve", "queued"),
		// Task 7: a card before the window and its Edit are not counted; its card in the window is.
		spec(7, -30), move(7, "edit", "grilling"), spec(7, 3), move(7, "approve", "queued"), move(7, "pr_opened", "preview"),
	}
	got := countCards(events, t0.Add(-time.Hour))
	want := LeadStats{Specs: 9, Clean: 5, Edits: 1, Revisits: 1, Escalations: 2}
	// 9 = 1 + 2 + 2 + 1 + 1 + 1 + 1; clean = tasks 1, 2 (second card), 3 (second card), 5 and 7.
	if got != want {
		t.Errorf("countCards = %+v, want %+v", got, want)
	}
}

// TestBuildLeadFromTheBook seeds one clean spec, one Edit, one Revisit and one escalation, plus the
// Lead jobs and send-backs of the market-brain baseline shape, and reads them back (CI only).
func TestBuildLeadFromTheBook(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	const tenant = "example-solo"
	ev := func(id int64, kind, payload string) {
		t.Helper()
		if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{Tenant: tenant, TaskID: pgtype.Int8{Int64: id, Valid: true}, Kind: kind, Actor: "system", Payload: []byte(payload)}); err != nil {
			t.Fatal(err)
		}
	}
	mk := func(title string, jobs int) int64 {
		t.Helper()
		task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: tenant, Repo: "example/app", Title: title})
		if err != nil {
			t.Fatal(err)
		}
		for range jobs {
			if _, err := q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: tenant, TaskID: task.ID, Role: "lead", Provider: "claude-sub", Payload: []byte(`{}`)}); err != nil {
				t.Fatal(err)
			}
		}
		return task.ID
	}
	clean := mk("clean", 1)
	ev(clean, "lead.spec", `{}`)
	ev(clean, "task.moved", `{"from":"spec","to":"queued","event":"approve"}`)
	ev(clean, "task.moved", `{"from":"building","to":"preview","event":"pr_opened"}`)
	edited := mk("edited", 2)
	ev(edited, "lead.spec", `{}`)
	ev(edited, "task.moved", `{"from":"spec","to":"grilling","event":"edit"}`)
	ev(edited, "lead.rejected", `{"text":"too long"}`)
	revisited := mk("revisited", 2)
	ev(revisited, "lead.spec", `{}`)
	ev(revisited, "task.moved", `{"from":"spec","to":"queued","event":"approve"}`)
	ev(revisited, "task.moved", `{"from":"building","to":"escalated","event":"escalate"}`)
	ev(revisited, "task.moved", `{"from":"escalated","to":"grilling","event":"revisit"}`)
	ev(revisited, "lead.rejected", `{"text":"words missing","soft":true}`)
	ev(revisited, "lead.failed", `{"note":"schema"}`)
	escalated := mk("escalated", 1)
	ev(escalated, "lead.spec", `{}`)
	ev(escalated, "task.moved", `{"from":"spec","to":"queued","event":"approve"}`)
	ev(escalated, "task.moved", `{"from":"building","to":"escalated","event":"budget_exhausted"}`)
	// A Builder job and another tenant's Lead job are not Lead jobs of this tenant.
	other, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-team", Repo: "example/app", Title: "other"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: "example-team", TaskID: other.ID, Role: "lead", Provider: "claude-sub", Payload: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: tenant, TaskID: clean, Role: "builder", Provider: "claude-sub", Payload: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}

	got, err := BuildLead(ctx, pool, tenant, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := LeadStats{Specs: 4, Clean: 1, Edits: 1, Revisits: 1, Escalations: 2, Jobs: 6, SentBackHard: 1, SentBackSoft: 1, Failed: 1}
	if got != want {
		t.Fatalf("BuildLead = %+v, want %+v", got, want)
	}
	if later, _ := BuildLead(ctx, pool, tenant, time.Now().Add(time.Hour)); later.Specs != 0 || later.Line() != "" {
		t.Errorf("a window after the events: %+v", later)
	}
	c, err := Count(ctx, pool, tenant, time.Now().Add(-time.Hour))
	if err != nil || c.Lead != want {
		t.Errorf("Count lead = %+v, %v", c.Lead, err)
	}
}
