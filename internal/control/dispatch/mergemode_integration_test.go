package dispatch_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (owner, 2026-11-29): a plan PR merged on its own (the tenant's review was off) while
// the owner wanted to look first. A spec with `merge: owner` holds the pull request for the owner
// whatever the review mode; `factory` follows the tenant's policy.
func TestASpecThatSaysTheOwnerMergesHoldsThePR(t *testing.T) {
	for _, tc := range []struct{ merge, want string }{{"owner", "human_review"}, {"factory", "ready"}} {
		t.Run(tc.merge, func(t *testing.T) {
			r := newRig(t)
			r.withGate(config.Review{Mode: "blast_radius", Actions: map[string]string{"low": "auto"}}, "solo")
			spec := `{"title":"docs: plan","goal":"A plan.","prd_path":"docs/prd/p.md","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"plan"}],"merge":"` + tc.merge + `"}`
			if _, err := r.q.AppendEvent(t.Context(), bookdb.AppendEventParams{Tenant: r.task.Tenant, TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: "lead.spec", Actor: "lead", Payload: []byte(spec)}); err != nil {
				t.Fatal(err)
			}
			r.toReview("docs/guides/plan.md") // a low change the policy would merge on its own
			r.passReview()
			r.advance()
			if r.task.State != tc.want {
				t.Fatalf("merge %s on a low change left the task in %s, want %s", tc.merge, r.task.State, tc.want)
			}
		})
	}
}

// Review of #526: only the parent of a multi-task spec holds the spec, so every task the spec made
// gets the owner's choice too.
func TestTheOwnersMergeChoiceReachesEveryTaskOfTheSpec(t *testing.T) {
	r := newRig(t)
	spec := `{"title":"docs: plan","goal":"A plan.","prd_path":"docs/prd/p.md","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"one"},{"id":"T-2","title":"two"}],"merge":"owner"}`
	if _, err := r.q.AppendEvent(t.Context(), bookdb.AppendEventParams{Tenant: r.task.Tenant, TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: "lead.spec", Actor: "lead", Payload: []byte(spec)}); err != nil {
		t.Fatal(err)
	}
	if _, err := dispatch.ExpandApprovedTasks(t.Context(), r.q, r.task); err != nil {
		t.Fatal(err)
	}
	var child int64
	if err := r.c.Pool.QueryRow(t.Context(), `SELECT id FROM book.tasks WHERE id <> $1 AND title = 'two'`, r.task.ID).Scan(&child); err != nil {
		t.Fatal(err)
	}
	n, err := r.q.CountTaskEvents(t.Context(), bookdb.CountTaskEventsParams{TaskID: pgtype.Int8{Int64: child, Valid: true}, Kind: "merge.chosen"})
	if err != nil || n != 1 {
		t.Fatalf("the child task carries %d merge choices (%v), want 1", n, err)
	}
}
