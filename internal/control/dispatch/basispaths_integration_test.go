package dispatch_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// TestABasisNamingAMissingFileGoesBackOnceThenShowsTheLine (N22, T4): a reply that names a file
// that is not in the repository goes back to Lead once with the path named; the same miss on the
// next reply reaches the owner with one line.
func TestABasisNamingAMissingFileGoesBackOnceThenShowsTheLine(t *testing.T) {
	r, rec := leadRig(t)
	ctx := t.Context()
	r.advance()
	const miss = `{"type":"blocker_or_summary","text":"Noted.","basis":{"checked":["a.txt","ghost/nope.md","PR 16"],"confidence":"high"}}`
	r.leadSays(miss)
	r.advance()
	flush(t, r)
	if got := rec.last().Text; strings.Contains(got, "Noted.") {
		t.Fatalf("the first reply with a missing file reached the owner:\n%s", got)
	}
	events, _ := r.q.ListTaskEvents(ctx, pgtype.Int8{Int64: r.task.ID, Valid: true})
	var back []string
	for _, e := range events {
		if e.Kind == "lead.rejected" {
			if !e.JobID.Valid { // a repeated consumption of the job must not count or write it again
				t.Errorf("the send-back is not a job event: %+v", e)
			}
			back = append(back, string(e.Payload))
		}
	}
	if len(back) != 1 || !strings.Contains(back[0], "ghost/nope.md") || strings.Contains(back[0], "a.txt") || strings.Contains(back[0], "PR 16") || !strings.Contains(back[0], `"paths": true`) {
		t.Fatalf("send-backs: %v", back)
	}
	r.advance() // the next Lead job, with the reason in its prompt
	r.leadSays(miss)
	r.advance()
	flush(t, r)
	if got := rec.last().Text; !strings.Contains(got, "Noted.") || !strings.Contains(got, "Not found in the repository: ghost/nope.md.") || strings.Contains(got, "a.txt.") {
		t.Fatalf("the second reply did not reach the owner with the line:\n%s", got)
	}
}

// TestABasisNamingFilesThatExistOrComeWithTheReplyPasses: a file in the repository (with a section)
// and free text raise nothing.
func TestABasisNamingFilesThatExistOrComeWithTheReplyPasses(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	r.leadSays(`{"type":"blocker_or_summary","text":"All there.","basis":{"checked":["a.txt","docs/status.md section 2","the book search"],"confidence":"high"}}`)
	r.advance()
	flush(t, r)
	got := rec.last().Text
	if !strings.Contains(got, "All there.") || strings.Contains(got, "Not found") {
		t.Fatalf("card:\n%s", got)
	}
}

// A reply that names no repository path still writes the line "basis paths checked", with
// named=0, so the worker log shows the check ran (N22 live check, 2026-12-03: no line at all).
func TestAReplyWithoutPathsStillLogsTheCheck(t *testing.T) {
	r, _ := leadRig(t)
	var log bytes.Buffer
	r.c.Log = slog.New(slog.NewTextHandler(&log, nil))
	r.advance()
	r.leadSays(`{"type":"blocker_or_summary","text":"Nothing to cite.","basis":{"checked":["the book search"],"confidence":"high"}}`)
	r.advance()
	if !strings.Contains(log.String(), `msg="basis paths checked"`) || !strings.Contains(log.String(), "named=0") {
		t.Fatalf("log:\n%s", log.String())
	}
}

func flush(t *testing.T, r *rig) {
	t.Helper()
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
}
