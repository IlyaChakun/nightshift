package dispatch_test

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// A patch git refuses on its base fails the same way on every tick. It escalated nothing and
// was retried forever, holding the tenant's only slot with no word to the owner (live task,
// 2026-11-29: 87 "corrupt patch" errors in 25 minutes). It escalates at once as job_failed.
func TestAPatchThatDoesNotApplyEscalatesAtOnce(t *testing.T) {
	r := newRig(t)
	r.advance()
	good := string(r.patchFor("feature.txt", "a\nb\nc\nd\n"))
	// A last hunk one line short, as a trimmed diff left it: git calls it corrupt.
	corrupt := strings.Replace(good, "@@ -0,0 +1,4 @@", "@@ -0,0 +1,5 @@", 1)
	if corrupt == good {
		t.Fatalf("the test patch has another hunk header:\n%s", good)
	}
	r.finish([]byte(corrupt))
	if err := r.c.Advance(t.Context(), r.tenant, r.task); err != nil {
		t.Fatalf("the advance failed instead of escalating: %v", err)
	}
	r.reload()
	if r.task.State != "escalated" {
		t.Fatalf("the task is in %s, want escalated", r.task.State)
	}
	if !r.lastJob().ConsumedAt.Valid {
		t.Error("the job of the refused patch is not consumed")
	}
	events, err := r.q.ListTaskEvents(t.Context(), pgtype.Int8{Int64: r.task.ID, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	var rejected, moved string
	for _, e := range events {
		switch e.Kind {
		case "patch.rejected":
			rejected = string(e.Payload)
		case "task.moved":
			moved = string(e.Payload)
		}
	}
	if !strings.Contains(rejected, "does not apply") {
		t.Errorf("no patch.rejected event with the cause: %q", rejected)
	}
	if !strings.Contains(moved, "job_failed") {
		t.Errorf("the last move is %s, want job_failed", moved)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "-C", r.up, "rev-parse", "--verify", "-q", "refs/heads/ns/"+strconv.FormatInt(r.task.ID, 10)).CombinedOutput(); err == nil { //nolint:gosec // test with a temp directory
		t.Fatalf("the branch was pushed: %s", out)
	}
	// The next tick leaves the escalated task alone.
	r.advance()
	if r.task.State != "escalated" {
		t.Fatalf("a second tick moved the task to %s", r.task.State)
	}
}
