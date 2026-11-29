package dispatch_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/assurance/policy"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// T4, replay of market-brain task #1030 (live check 2026-11-29): the Verifier asked Builder to
// fix links in AGENTS.md, a protected path, so every Builder patch was rejected until the budget
// was spent, and each Continue looped again. A return that asks for a protected path now
// escalates at once and names it, with no Builder job.
func TestAVerifierReturnOnAProtectedPathEscalates(t *testing.T) {
	r := escalationRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withVerifier()
	r.toReview("feature.txt")
	r.advance() // the review job is queued
	builder := r.lastJob().ID
	r.verdict(`{"verdict":"return","summary":"stale links","findings":[{"rule_id":"new","category":"docs","severity":"block","layer_caught":"L5","message":"fix the roadmap links","location":{"path":"AGENTS.md","start_line":3},"fingerprint":"agents:links"}]}`)
	r.advance()
	cards := r.decisionCards()
	if r.task.State != string(flow.Escalated) || r.lastJob().ID != builder || len(cards) != 1 || !strings.Contains(cards[0].Text, "protected paths (AGENTS.md)") {
		t.Fatalf("task in %s, Builder job %d (was %d), cards %+v", r.task.State, r.lastJob().ID, builder, cards)
	}
	// Owner, 2026-11-29: the pull request of #1030 stayed a draft and the card did not say so.
	if !strings.Contains(cards[0].Text, "(draft, not yet up for review)") {
		t.Fatalf("the card does not say the pull request is a draft: %s", cards[0].Text)
	}
}

// A return on ordinary files still goes back to Builder, also when the finding spells the path
// "./feature.txt" (review of #538: the guard counts an unclean path as protected).
func TestAVerifierReturnOnOrdinaryFilesGoesToBuilder(t *testing.T) {
	r := escalationRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withVerifier()
	r.toReview("feature.txt")
	r.advance()
	r.verdict(`{"verdict":"return","summary":"a bug","findings":[{"rule_id":"new","category":"code","severity":"block","layer_caught":"L5","message":"handle the empty case","location":{"path":"./feature.txt","start_line":1},"fingerprint":"feature:empty"}]}`)
	r.advance()
	if r.task.State != string(flow.Building) {
		t.Fatalf("task in %s, want building", r.task.State)
	}
}

// The same half of #1030 from Builder's side: a second patch on the same protected path
// escalates with the path named instead of spending the budget on the same wall.
func TestBuilderTouchingAProtectedPathTwiceEscalates(t *testing.T) {
	r := escalationRig(t, "en")
	r.advance()
	r.finish(r.patchFor("AGENTS.md", "# new\n"))
	r.advance() // rejected once: back to Builder
	if r.task.State != string(flow.Building) {
		t.Fatalf("one protected patch left the task in %s", r.task.State)
	}
	r.advance() // the new Builder job runs
	r.finish(r.patchFor("AGENTS.md", "# newer\n"))
	r.advance()
	cards := r.decisionCards()
	if r.task.State != string(flow.Escalated) || len(cards) != 1 || !strings.Contains(cards[0].Text, "keeps changing protected paths") || !strings.Contains(cards[0].Text, "AGENTS.md") {
		t.Fatalf("task in %s, cards %+v", r.task.State, cards)
	}
}

// Review of #538: a pull request marked ready for an earlier head is no draft any more.
func TestAPullRequestMarkedReadyBeforeIsNoDraftOnTheCard(t *testing.T) {
	r := escalationRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withVerifier()
	r.toReview("feature.txt")
	r.say("review.ready", "an-earlier-head")
	r.advance()
	r.verdict(`{"verdict":"escalate","summary":"unsure","escalation_reason":"the spec is unclear"}`)
	r.advance()
	cards := r.decisionCards()
	if len(cards) != 1 || strings.Contains(cards[0].Text, "draft") {
		t.Fatalf("cards %+v", cards)
	}
}

// Review of #538: a tick retried after the first protected rejection was recorded (its finding
// and event written, the move lost) goes back to Builder: the job's own finding sends it back as
// a failed check before the protected-path count.
func TestARetriedProtectedRejectionCountsOnce(t *testing.T) {
	r := escalationRig(t, "en")
	r.advance()
	r.finish(r.patchFor("AGENTS.md", "# new\n"))
	job := r.lastJob()
	if _, err := r.q.AddFinding(t.Context(), bookdb.AddFindingParams{
		Tenant: r.task.Tenant, TaskID: r.task.ID, JobID: pgtype.Int8{Int64: job.ID, Valid: true},
		RuleID: "constitution.protected", Category: "security", Severity: "block", LayerCaught: "L1",
		Message: "written by the lost tick", Fingerprint: "constitution:" + r.task.Tenant,
	}); err != nil {
		t.Fatal(err)
	}
	p, _ := json.Marshal(map[string]string{"note": policy.ErrProtected.Error() + ": AGENTS.md"})
	if _, err := r.q.AppendEvent(t.Context(), bookdb.AppendEventParams{
		Tenant: r.task.Tenant, TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: "patch.rejected", Actor: "system", Payload: p,
	}); err != nil {
		t.Fatal(err)
	}
	r.advance()
	if r.task.State != string(flow.Building) || len(r.decisionCards()) != 0 {
		t.Fatalf("a retried first rejection left the task in %s, cards %+v", r.task.State, r.decisionCards())
	}
}
