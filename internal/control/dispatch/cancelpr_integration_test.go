package dispatch_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

const sweepLimit = time.Minute

// toChecksWithPR runs the rig's task to checks with pull request #1.
func toChecksWithPR(t *testing.T, r *rig) {
	t.Helper()
	r.advance()
	r.finish(r.patchFor("feature.txt", "done\n"))
	r.advance()
	if r.task.State != "checks" || r.task.PrNumber.Int32 != 1 {
		t.Fatalf("setup: %s pr %v", r.task.State, r.task.PrNumber)
	}
}

func (r *rig) cancel() {
	r.t.Helper()
	if _, err := r.c.Mover.Apply(r.t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Cancel, Actor: "owner", Profile: flow.Solo}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) sweep() error {
	r.t.Helper()
	return r.c.CloseCanceledPRs(r.t.Context(), r.tenant, sweepLimit)
}

// dealtWith counts the task's pr.closed_on_cancel events.
func (r *rig) dealtWith() int {
	r.t.Helper()
	var n int
	if err := r.c.Pool.QueryRow(r.t.Context(), `SELECT count(*) FROM book.events WHERE task_id = $1 AND kind = 'pr.closed_on_cancel'`, r.task.ID).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// Regression (market-brain task 1068, 2026-12-04): a canceled task left its pull request open.
// The sweep closes it with a comment, keeps the branch, and does it once.
func TestCancelClosesTheTasksPullRequest(t *testing.T) {
	r := newRig(t)
	toChecksWithPR(t, r)
	r.cancel()
	for range 2 { // the second sweep finds nothing to do
		if err := r.sweep(); err != nil {
			t.Fatal(err)
		}
	}
	pr, _ := r.twin.PR("example/app", 1)
	if pr.State != "closed" || pr.Merged {
		t.Fatalf("pull request after cancel: state %s merged %v", pr.State, pr.Merged)
	}
	if len(pr.Comments) != 1 || !strings.Contains(pr.Comments[0], "canceled") {
		t.Fatalf("comments: %q, want one that says the task was canceled", pr.Comments)
	}
	if got := gitIn(t, r.up, "rev-parse", "--verify", "refs/heads/"+pr.Head); got == "" {
		t.Fatal("cancel deleted the branch")
	}
	if n := r.dealtWith(); n != 1 {
		t.Fatalf("%d pr.closed_on_cancel events, want 1", n)
	}
}

// Review of #628: a refused close must not leave a comment on every sweep.
func TestARefusedCloseLeavesNoComments(t *testing.T) {
	r := newRig(t)
	toChecksWithPR(t, r)
	r.cancel()
	r.twin.FailClose(true)
	for range 2 {
		if err := r.sweep(); err == nil {
			t.Fatal("a refused close was not reported")
		}
	}
	if pr, _ := r.twin.PR("example/app", 1); pr.State != "open" || len(pr.Comments) != 0 {
		t.Fatalf("after refused closes: state %s, comments %q", pr.State, pr.Comments)
	}
	r.twin.FailClose(false)
	if err := r.sweep(); err != nil {
		t.Fatal(err)
	}
	if pr, _ := r.twin.PR("example/app", 1); pr.State != "closed" || len(pr.Comments) != 1 {
		t.Fatalf("after the close went through: state %s, comments %q", pr.State, pr.Comments)
	}
}

// A pull request someone closed on the code host cancels the task, but it is theirs: when they
// reopen it, the sweep leaves it open (review of #628).
func TestAPullRequestClosedAndReopenedByAPersonStaysOpen(t *testing.T) {
	r := newRig(t)
	toChecksWithPR(t, r)
	r.twin.Close("example/app", 1)
	r.advance() // the task follows the closed pull request: canceled
	if r.task.State != "canceled" {
		t.Fatalf("state %s, want canceled", r.task.State)
	}
	r.twin.SetState("example/app", 1, "open")
	if err := r.sweep(); err != nil {
		t.Fatal(err)
	}
	if pr, _ := r.twin.PR("example/app", 1); pr.State != "open" || len(pr.Comments) != 0 {
		t.Fatalf("a reopened pull request was touched: state %s, comments %q", pr.State, pr.Comments)
	}
}

// A pull request already merged or closed is recorded and left as it is.
func TestCancelLeavesAClosedPullRequestAlone(t *testing.T) {
	r := newRig(t)
	toChecksWithPR(t, r)
	r.cancel()
	r.twin.Close("example/app", 1)
	if err := r.sweep(); err != nil {
		t.Fatal(err)
	}
	if pr, _ := r.twin.PR("example/app", 1); len(pr.Comments) != 0 {
		t.Fatalf("a closed pull request got a comment: %q", pr.Comments)
	}
	if n := r.dealtWith(); n != 1 {
		t.Fatalf("%d pr.closed_on_cancel events, want 1", n)
	}
}

// A task canceled before it had a pull request is not listed at all.
func TestCancelWithoutAPullRequestIsNotSwept(t *testing.T) {
	r := newRig(t)
	r.cancel()
	if err := r.sweep(); err != nil {
		t.Fatal(err)
	}
	if n := r.dealtWith(); n != 0 {
		t.Fatalf("a task without a pull request was swept: %d events", n)
	}
}
