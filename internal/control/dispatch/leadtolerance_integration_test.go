package dispatch_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// N17 regressions from a live run (2026-12-02): seven of eleven Lead turns were bounced by a word
// limit or ended as "write again". The owner must get an answer without retyping.

const leadQuestion = `{"type":"question","understood":"%s","text":"%s","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"}}`

func leadQuestionWith(understood, text string) string {
	return strings.Replace(strings.Replace(leadQuestion, "%s", understood, 1), "%s", text, 1)
}

// An `understood` of 27 words (the live miss) reaches the owner cut to 25 words, with no turn spent.
func TestLongUnderstoodIsCutNotSentBack(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	r.leadSays(leadQuestionWith(strings.TrimSpace(strings.Repeat("слово ", 27)), "Which format?"))
	r.advance()
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := r.countEvents("lead.rejected"); n != 0 {
		t.Fatalf("%d rejection(s) for a long `understood`", n)
	}
	if c := rec.last(); !strings.Contains(c.Text, "Which format?") || !strings.Contains(c.Text, "слово…") {
		t.Fatalf("the owner saw %q", c.Text)
	}
}

// A text far over the limit goes back once; when the corrected one is still too long, the owner
// gets it as it is instead of "write again".
func TestTooLongTwiceReachesTheOwner(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	long := strings.TrimSpace(strings.Repeat("word ", 80)) + " Which format?"
	r.leadSays(leadQuestionWith("The owner wants CSV.", long))
	r.advance() // sends it back
	r.advance() // queues the correction
	if j := r.leadJob(); j.State != "queued" || !strings.Contains(string(j.Payload), "cut 22") {
		t.Fatalf("the correction job is %s: %s", j.State, j.Payload)
	}
	r.leadSays(leadQuestionWith("The owner wants CSV.", long))
	r.advance()
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if c := rec.last(); !strings.Contains(c.Text, "Which format?") {
		t.Fatalf("the owner saw %q", c.Text)
	}
	if n := r.countEvents("lead.failed"); n != 0 {
		t.Fatalf("%d lead.failed event(s)", n)
	}
}

// A text a few words over 60 (the live 65) passes at once.
func TestTextALittleOverTheLimitPasses(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	r.leadSays(leadQuestionWith("The owner wants CSV.", strings.TrimSpace(strings.Repeat("word ", 63))+" Which format?"))
	r.advance()
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := r.countEvents("lead.rejected"); n != 0 || len(rec.cards) != 1 {
		t.Fatalf("%d rejection(s), %d card(s)", n, len(rec.cards))
	}
}

// A Lead job that fails without a reply runs again once on its own; only a second failure reaches
// the owner.
func TestFailedLeadJobRunsAgainOnce(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	fail := func() {
		if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, r.leadJob().ID); err != nil {
			t.Fatal(err)
		}
	}
	first := r.leadJob().ID
	fail()
	r.advance() // records the retry
	r.advance() // queues it
	if j := r.leadJob(); j.ID == first || j.State != "queued" {
		t.Fatalf("no retry: job %d is %s", j.ID, j.State)
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(rec.cards) != 0 {
		t.Fatalf("the owner heard of the first failure: %q", rec.last().Text)
	}
	fail()
	r.advance()
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if c := rec.last(); !strings.Contains(c.Text, "retry") {
		t.Fatalf("the owner saw %q", c.Text)
	}
}

// A spec whose task graph is wrong goes back to Lead with the reason, like any other broken rule.
func TestWrongTaskGraphGoesBackToLead(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	spec := strings.Replace(leadSpecReady, `"tasks":[{"id":"T-1","title":"Add the export"}]`, `"tasks":[{"id":"T-1","title":"Add the export","depends_on":["T-9"]}]`, 1)
	r.leadSays(spec)
	r.advance()
	r.advance()
	if j := r.leadJob(); j.State != "queued" || !strings.Contains(string(j.Payload), "T-9") {
		t.Fatalf("the correction job is %s: %s", j.State, j.Payload)
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(rec.cards) != 0 {
		t.Fatalf("the owner saw %q", rec.last().Text)
	}
}

// A worker that went away (lease_expired) is a passing fault too: the job runs again once, and its
// prompt says why (review of #546).
func TestLeadJobLostWithItsWorkerRunsAgainWithTheReason(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'lease_expired', finished_at = now() WHERE id = $1`, r.leadJob().ID); err != nil {
		t.Fatal(err)
	}
	r.advance()
	r.advance()
	if j := r.leadJob(); j.State != "queued" || !strings.Contains(string(j.Payload), "lease_expired") {
		t.Fatalf("the retry job is %s: %s", j.State, j.Payload)
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(rec.cards) != 0 {
		t.Fatalf("the owner heard of it: %q", rec.last().Text)
	}
}

// A repeated consumption of the failed job does not take its own retry for an earlier one and tell
// the owner to write again (review of #546).
func TestRepeatedRetryOfAFailedLeadJobIsNotAFailure(t *testing.T) {
	db := pgtest.Start(t)
	r, rec := leadRigOnBook(t, db)
	r.advance()
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET state = 'failed', exit_reason = 'error', finished_at = now() WHERE id = $1`, r.leadJob().ID); err != nil {
		t.Fatal(err)
	}
	failNextConsume(t, db)
	r.failingAdvance()
	r.advance() // the repeat
	if n := r.countEvents("lead.failed"); n != 0 {
		t.Fatalf("%d lead.failed event(s) after a repeated retry", n)
	}
	r.advance()
	if j := r.leadJob(); j.State != "queued" {
		t.Fatalf("no retry job: %s", j.State)
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(rec.cards) != 0 {
		t.Fatalf("the owner heard of it: %q", rec.last().Text)
	}
}
