package dispatch_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

// Regression (market-brain task 1068, 2026-12-04): a canceled task left its pull request open.
// The sweep closes it with a comment, keeps the branch, and does it once.
func TestCancelClosesTheTasksPullRequest(t *testing.T) {
	r := newRig(t)
	r.advance()
	r.finish(r.patchFor("feature.txt", "done\n"))
	r.advance()
	if r.task.State != "checks" || r.task.PrNumber.Int32 != 1 {
		t.Fatalf("setup: %s pr %v", r.task.State, r.task.PrNumber)
	}
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Cancel, Actor: "owner", Profile: flow.Solo, HeadSHA: ""}); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second sweep finds nothing to do
		if err := r.c.CloseCanceledPRs(t.Context(), r.tenant); err != nil {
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
}

// A pull request someone already closed or merged is left as it is: no comment, no call.
func TestCancelLeavesAClosedPullRequestAlone(t *testing.T) {
	r := newRig(t)
	r.advance()
	r.finish(r.patchFor("feature.txt", "done\n"))
	r.advance()
	r.twin.Close("example/app", 1)
	r.advance() // the task follows the closed pull request: canceled
	if r.task.State != "canceled" {
		t.Fatalf("state %s, want canceled", r.task.State)
	}
	if err := r.c.CloseCanceledPRs(t.Context(), r.tenant); err != nil {
		t.Fatal(err)
	}
	if pr, _ := r.twin.PR("example/app", 1); len(pr.Comments) != 0 {
		t.Fatalf("a closed pull request got a comment: %q", pr.Comments)
	}
}

// A task without a pull request is not the sweep's business.
func TestCancelWithoutAPullRequestCallsNoCodeHost(t *testing.T) {
	r := newRig(t)
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Cancel, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	if err := r.c.CloseCanceledPRs(t.Context(), r.tenant); err != nil {
		t.Fatal(err)
	}
}
