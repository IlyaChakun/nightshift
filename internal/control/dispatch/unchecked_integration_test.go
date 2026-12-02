package dispatch_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (a tenant's layout, 2026-12-02): the control of
// TestAPlainAcceptancePassGoesOnAlone, with a check that ran no stack tool on the code. The
// change waits for a person, and the task's history says why.
func TestAChangeNoCheckLookedAtReachesAPerson(t *testing.T) {
	r := newRig(t)
	r.withVerifier()
	r.toAcceptanceUnder(config.Review{Mode: "blast_radius", Actions: map[string]string{"low": "auto"}}, "docs/guides/x.md")
	q := bookdb.New(r.c.Pool)
	for _, kind := range []string{"worker.turn.started", "worker.turn.finished", "worker.check.stack_unchecked", "worker.check.started", "worker.check.finished"} {
		if _, err := q.AppendEvent(t.Context(), bookdb.AppendEventParams{
			Tenant: r.task.Tenant, TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: kind, Actor: "worker:builder", Payload: []byte(`{}`),
		}); err != nil {
			t.Fatal(err)
		}
	}
	r.verdict(`{"verdict":"pass","summary":"HS-1 passed"}`)
	r.advance()
	if r.task.State != "human_review" {
		t.Fatalf("the task is in %s after a check that looked at no code, want human_review", r.task.State)
	}
	n, err := q.CountTaskEvents(t.Context(), bookdb.CountTaskEventsParams{TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: "review.unchecked"})
	if err != nil || n != 1 {
		t.Fatalf("review.unchecked recorded %d times (%v), want once", n, err)
	}
}
