package dispatch_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// Regression (market-brain task 1068, 2026-12-04): a sibling task merged a change to the same
// file first, the pull request conflicted with main, GitHub ran no CI, and the task waited in
// checks in silence. Now the conflict goes back to Builder, whose round starts on the current
// main with the branch's change, and the push resolves the finding.
func TestAConflictingPullRequestGoesBackToBuilderOnTheCurrentMain(t *testing.T) {
	r := newRig(t)
	r.twin.HeadOf = func(_, branch string) string { return gitIn(r.t, r.up, "rev-parse", "refs/heads/"+branch) }
	r.advance()
	r.finish(r.patchFor("notes.md", "from this task\n"))
	r.advance()
	if r.task.State != "checks" {
		t.Fatalf("setup: %s", r.task.State)
	}
	r.advance() // CI has not reported and nothing conflicts: the task waits
	if r.task.State != "checks" {
		t.Fatalf("a quiet pull request without a conflict left checks: %s", r.task.State)
	}

	// The sibling merges first and writes the same file.
	if err := os.WriteFile(filepath.Join(r.up, "notes.md"), []byte("from the sibling\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, r.up, "add", "notes.md")
	gitIn(t, r.up, "commit", "-q", "-m", "sibling")
	main := gitIn(t, r.up, "rev-parse", "main")
	r.twin.SetConflicting("example/app", 1, true)
	r.advance()

	if r.task.State != "building" {
		t.Fatalf("a conflicting pull request stayed in %s", r.task.State)
	}
	var job jobsapi.Job
	if err := json.Unmarshal(r.lastJob().Payload, &job); err != nil {
		t.Fatal(err)
	}
	if job.BaseSHA != main {
		t.Fatalf("the round starts on %s, want the current main %s", job.BaseSHA, main)
	}
	if !strings.Contains(string(job.StartPatch), "+from this task") {
		t.Fatalf("the round does not carry the branch's change: %q", job.StartPatch)
	}
	if !strings.Contains(job.Prompt, "[pr.conflict]") || !strings.Contains(job.Prompt, "notes.md") || !strings.Contains(job.Prompt, "conflict markers") {
		t.Fatalf("the prompt does not explain the conflict: %s", job.Prompt)
	}

	// Builder resolves it on the current main; the push puts the branch on main.
	r.finish(r.patchFor("notes.md", "from the sibling\nfrom this task\n"))
	r.twin.SetConflicting("example/app", 1, false)
	r.advance()
	if r.task.State != "checks" {
		t.Fatalf("after the resolved round: %s", r.task.State)
	}
	if parent := gitIn(t, r.up, "rev-parse", r.task.HeadSha.String+"^"); parent != main {
		t.Fatalf("the new head's parent is %s, want main %s", parent, main)
	}
	all, err := r.q.ListTaskFindings(t.Context(), r.task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(all, func(f bookdb.BookFindingState) bool { return f.RuleID == "pr.conflict" && f.Status != "fixed" }) {
		t.Fatalf("the conflict finding is still open after the push: %+v", all)
	}
	// The next round would start from the branch again, not from main.
	r.advance()
	if r.task.State != "checks" {
		t.Fatalf("a resolved pull request left checks: %s", r.task.State)
	}
}

// conflictRig is a task in checks whose pull request conflicts with a sibling's change to the
// same file, which reached main after the pull request opened.
func conflictRig(t *testing.T, body string) (r *rig, main string) {
	t.Helper()
	r = newRig(t)
	r.twin.HeadOf = func(_, branch string) string { return gitIn(r.t, r.up, "rev-parse", "refs/heads/"+branch) }
	r.advance()
	r.finish(r.patchFor("notes.md", body))
	r.advance()
	return r, r.moveMain("from the sibling\n")
}

// moveMain commits a new notes.md to the upstream's main and returns the commit.
func (r *rig) moveMain(body string) string {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.up, "notes.md"), []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
	gitIn(r.t, r.up, "add", "notes.md")
	gitIn(r.t, r.up, "commit", "-q", "-m", "sibling")
	return gitIn(r.t, r.up, "rev-parse", "main")
}

func (r *rig) lastPayload() jobsapi.Job {
	r.t.Helper()
	var job jobsapi.Job
	if err := json.Unmarshal(r.lastJob().Payload, &job); err != nil {
		r.t.Fatal(err)
	}
	return job
}

// A conflict counts even when some check already reported on the head (review of N27): a
// push-triggered workflow or the train's send-back must not hide it.
func TestAConflictAfterCIReportedGoesBackToBuilder(t *testing.T) {
	r, main := conflictRig(t, "from this task\n")
	r.twin.SetChecks("example/app", r.task.HeadSha.String, fake.Check{Name: "push-lint", Status: "completed", Conclusion: "success"})
	r.twin.SetConflicting("example/app", 1, true)
	r.advance()
	if r.task.State != "building" || r.lastPayload().BaseSHA != main {
		t.Fatalf("state %s, base %s; want building on main %s", r.task.State, r.lastPayload().BaseSHA, main)
	}
}

// A round that leaves conflict markers pushes nothing and goes back with the files named; its
// work is kept and carried onto main even after main moved again, and the clean round's push
// resolves both findings (review of N27).
func TestConflictMarkersGoBackAndKeptWorkFollowsMain(t *testing.T) {
	r, _ := conflictRig(t, "from this task\n")
	r.twin.SetConflicting("example/app", 1, true)
	r.advance()
	head := r.task.HeadSha.String
	marked := r.patchFor("notes.md", "<<<<<<< ours\nfrom the sibling\n=======\nfrom this task\n>>>>>>> theirs\n")
	r.finish(marked)
	r.advance()
	if r.task.State != "building" || r.task.HeadSha.String != head {
		t.Fatalf("a patch with markers moved the task to %s, head %s", r.task.State, r.task.HeadSha.String)
	}
	if p := r.lastPayload(); !strings.Contains(p.Prompt, "[patch.conflict_markers]") || !strings.Contains(p.Prompt, "notes.md") {
		t.Fatalf("the next round does not hear of the markers: %s", p.Prompt)
	}

	// Main moves again before the next round starts: the kept work comes along.
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'canceled' WHERE id = $1`, r.lastJob().ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET consumed_at = now() WHERE id = $1`, r.lastJob().ID); err != nil {
		t.Fatal(err)
	}
	newer := r.moveMain("from the sibling\nand a third\n")
	r.advance()
	if p := r.lastPayload(); p.BaseSHA != newer || string(p.StartPatch) != string(marked) {
		t.Fatalf("round after main moved: base %s (want %s), start patch kept: %v", p.BaseSHA, newer, string(p.StartPatch) == string(marked))
	}

	r.finish(r.patchFor("notes.md", "from the sibling\nand a third\nfrom this task\n"))
	r.twin.SetConflicting("example/app", 1, false)
	r.advance()
	if r.task.State != "checks" {
		t.Fatalf("after the clean round: %s", r.task.State)
	}
	all, err := r.q.ListTaskFindings(t.Context(), r.task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all {
		if (f.RuleID == "pr.conflict" || f.RuleID == "patch.conflict_markers") && f.Status != "fixed" {
			t.Fatalf("finding %s is %s after the clean push", f.RuleID, f.Status)
		}
	}
}

// A change too large to carry onto main escalates: a Builder round on the old head could not
// see the conflict and would only spend the budget (review of N27).
func TestAConflictTooLargeToCarryEscalates(t *testing.T) {
	r, _ := conflictRig(t, strings.Repeat("a line of this task's change\n", 40_000))
	r.twin.SetConflicting("example/app", 1, true)
	r.advance()
	if r.task.State != "escalated" {
		t.Fatalf("state %s, want escalated", r.task.State)
	}
}
