package dispatch_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

// T4 (owner, 2026-11-29): a task was released without a word in its chat thread. The thread now
// gets the pull request link when Builder opens it and one done line after the merge, each once.
func TestTheTaskThreadHearsOfThePullRequestAndTheMerge(t *testing.T) {
	r := escalationRig(t, "en")
	r.task.ThreadRef = pgtype.Text{String: "C1/1.0", Valid: true}
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET thread_ref = $2 WHERE id = $1`, r.task.ID, r.task.ThreadRef.String); err != nil {
		t.Fatal(err)
	}
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.toReady()
	opened := r.cardsKeyed("pr-opened:%")
	if len(opened) != 1 || !strings.Contains(opened[0].Text, "pull request #1") || opened[0].Thread.Channel != "C1" || opened[0].Thread.ID != "1.0" {
		t.Fatalf("pr-opened cards %+v, want one in the task thread naming #1", opened)
	}
	if n := len(r.cardsKeyed("merged:%")); n != 0 {
		t.Fatalf("%d done lines before the merge", n)
	}
	r.advance()
	r.advance()
	if pr, _ := r.twin.PR("example/app", 1); !pr.Merged {
		t.Fatalf("the pull request was not merged; task is %s", r.task.State)
	}
	merged := r.cardsKeyed("merged:%")
	if len(merged) != 1 || !strings.Contains(merged[0].Text, "Done: pull request #1 is merged") {
		t.Fatalf("done lines %+v, want one", merged)
	}
}
