package dispatch_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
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

// A return on ordinary files still goes back to Builder.
func TestAVerifierReturnOnOrdinaryFilesGoesToBuilder(t *testing.T) {
	r := escalationRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withVerifier()
	r.toReview("feature.txt")
	r.advance()
	r.verdict(`{"verdict":"return","summary":"a bug","findings":[{"rule_id":"new","category":"code","severity":"block","layer_caught":"L5","message":"handle the empty case","location":{"path":"feature.txt","start_line":1},"fingerprint":"feature:empty"}]}`)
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
