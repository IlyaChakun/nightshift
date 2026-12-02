package dispatch_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// Regression (market-brain, 2026-12-02): the checks sent back a 17-minute Builder round, and
// the retry began from an empty worktree. The next round now starts from the returned work on
// the same base, and the push of a green round ends it.
func TestASentBackRoundsWorkStartsTheNextRound(t *testing.T) {
	r := newRig(t)
	r.advance()
	var first jobsapi.Job
	if err := json.Unmarshal(r.lastJob().Payload, &first); err != nil {
		t.Fatal(err)
	}
	if len(first.StartPatch) != 0 {
		t.Fatalf("the first round starts from kept work: %q", first.StartPatch)
	}
	work := r.patchFor("api/server.go", "package api\n")
	r.finish(work, red("dependency without a research record"))
	r.advance()
	var next jobsapi.Job
	if err := json.Unmarshal(r.lastJob().Payload, &next); err != nil {
		t.Fatal(err)
	}
	if r.task.State != "building" || !bytes.Equal(next.StartPatch, work) || next.BaseSHA != first.BaseSHA {
		t.Fatalf("state %s, next round base %s (first %s), start patch %q", r.task.State, next.BaseSHA, first.BaseSHA, next.StartPatch)
	}
	if !strings.Contains(next.Prompt, "should already hold the changes of your previous round") {
		t.Fatalf("the prompt does not say where the round starts: %s", next.Prompt)
	}
	r.finish(r.patchFor("api/server.go", "package api\n\n// fixed\n"))
	r.advance()
	if pr := r.task.PrNumber; !pr.Valid {
		t.Fatalf("the green round opened no pull request: state %s", r.task.State)
	}
	n, err := r.q.CountTaskEvents(t.Context(), bookdb.CountTaskEventsParams{TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: "builder.kept_cleared"})
	if err != nil || n != 1 {
		t.Fatalf("the push did not end the kept work: %d, %v", n, err)
	}
}

// Review of #570: a returned round that touched a protected path is not kept, and a protected
// rejection ends work kept before it, so the rejected change never comes back by itself.
func TestProtectedWorkIsNeverKept(t *testing.T) {
	startOfNext := func(r *rig) []byte {
		t.Helper()
		var next jobsapi.Job
		if err := json.Unmarshal(r.lastJob().Payload, &next); err != nil {
			t.Fatal(err)
		}
		return next.StartPatch
	}
	t.Run("a returned round on a protected path", func(t *testing.T) {
		r := newRig(t)
		r.advance()
		r.finish(r.patchFor("AGENTS.md", "# new\n"), red("dependency without a research record"))
		r.advance()
		if p := startOfNext(r); r.task.State != "building" || len(p) != 0 {
			t.Fatalf("state %s, the next round starts from %q", r.task.State, p)
		}
	})
	t.Run("a protected rejection after kept work", func(t *testing.T) {
		r := newRig(t)
		r.advance()
		r.finish(r.patchFor("api/server.go", "package api\n"), red("dependency without a research record"))
		r.advance()
		if len(startOfNext(r)) == 0 {
			t.Fatal("the ordinary round was not kept")
		}
		r.finish(r.patchFor("AGENTS.md", "# new\n"))
		r.advance() // rejected once: back to Builder
		r.advance() // the new Builder job is queued
		if p := startOfNext(r); r.task.State != "building" || len(p) != 0 {
			t.Fatalf("state %s, the round after the rejection starts from %q", r.task.State, p)
		}
	})
}
