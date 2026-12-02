package dispatch_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

const planFile = `# Phase 0

## 0.1.1 Store the reports

Goal: the reports survive a restart.
Acceptance criteria:
- a stored report is listed after a restart
- a report over 10 MB is refused
Out of scope: export.
Check: make test.

## 0.1.2 Export

Goal: export as CSV.
Acceptance criteria:
- a CSV downloads
`

const plannedSpec = `{"title":"feat: store the reports","goal":"The reports survive a restart.","prd_path":"docs/prd/store.md",
 "non_goals":["CSV export"],
 "acceptance_criteria":[{"id":"AC-1","given":"a stored report","when":"the service restarts","then":"it is listed","source_quote":"a stored report is listed after a restart"},
  {"id":"AC-2","given":"a report over 10 MB","when":"it is stored","then":"it is refused","source_quote":"a report over 10 MB is refused"}],
 "tasks":[{"id":"T-1","title":"feat: store the reports"}]}`

// plannedRig is a leadRig (its first message is "Add CSV export", which plannedSpec leaves out of
// scope) whose project has a plan file and whose owner then names a card.
func plannedRig(t *testing.T, ask string) (*rig, *cardRecorder) {
	t.Helper()
	r, rec := leadRig(t)
	r.commit(map[string]string{
		".nightshift/project.yaml": "name: app\nstack: [docs]\nverify: make verify\nplan: { cards: [docs/plan/phase-0.md] }\n",
		"docs/plan/phase-0.md":     planFile,
	})
	r.say("owner_message", ask)
	return r, rec
}

// K2 (ADR 0031): a task that names a merged plan card reaches the owner's spec card after one Lead
// job; the card's criteria are the owner's words, and the spec card names the card.
func TestAPlannedStepIsSpecifiedOnce(t *testing.T) {
	r, rec := plannedRig(t, "Build #0.1.1")
	r.advance()
	p := string(r.leadJob().Payload)
	for _, want := range []string{"This task is planned", "Card docs/plan/phase-0.md#0.1.1: Store the reports", "- a report over 10 MB is refused"} {
		if !strings.Contains(p, want) {
			t.Fatalf("Lead's prompt lacks %q: %s", want, p)
		}
	}
	r.leadSays(specReply(plannedSpec))
	r.advance()
	if flow.State(r.task.State) != flow.Spec || r.countEvents("lead.rejected") != 0 || r.countEvents("plan.cards") != 1 {
		t.Fatalf("state %s, %d rejections, %d plan records", r.task.State, r.countEvents("lead.rejected"), r.countEvents("plan.cards"))
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if c := rec.last(); !strings.Contains(c.Text, "From plan card `docs/plan/phase-0.md#0.1.1`") {
		t.Fatalf("spec card: %s", c.Text)
	}
}

// The card coverage check takes the place of the owner-message check: a dropped card criterion
// goes back to Lead once.
func TestASpecThatDropsACardCriterionGoesBack(t *testing.T) {
	r, _ := plannedRig(t, "Build #0.1.1")
	r.advance()
	r.leadSays(specReply(strings.Replace(plannedSpec, `,"source_quote":"a report over 10 MB is refused"`, ``, 1)))
	r.advance()
	if flow.State(r.task.State) != flow.Grilling || r.countEvents("lead.rejected") != 1 {
		t.Fatalf("state %s, %d rejections", r.task.State, r.countEvents("lead.rejected"))
	}
	r.advance()
	if p := string(r.leadJob().Payload); !strings.Contains(p, `0.1.1: \"a report over 10 MB is refused\"`) {
		t.Fatalf("Lead's prompt lacks the dropped criterion: %s", p)
	}
}

// A card that misses a field is no spec source: Lead takes the usual intake and hears why.
func TestAnIncompleteCardTakesTheUsualIntake(t *testing.T) {
	r, _ := plannedRig(t, "Build #0.1.2")
	r.advance()
	p := string(r.leadJob().Payload)
	if !strings.Contains(p, "card docs/plan/phase-0.md#0.1.2 lacks what is out of scope, how to check it") || strings.Contains(p, "This task is planned") || r.countEvents("plan.cards") != 0 {
		t.Fatalf("Lead's prompt: %s", p)
	}
}

// On a planned task a long spec reply is not sent back for its length (ADR 0031).
func TestAPlannedSpecReplyIsNotSentBackForLength(t *testing.T) {
	r, _ := plannedRig(t, "Build #0.1.1")
	r.advance()
	long := strings.Repeat("word ", 120)
	r.leadSays(strings.Replace(specReply(plannedSpec), `"text":"Spec is ready."`, `"text":"`+long+`"`, 1))
	r.advance()
	if flow.State(r.task.State) != flow.Spec || r.countEvents("lead.rejected") != 0 {
		t.Fatalf("state %s, %d rejections", r.task.State, r.countEvents("lead.rejected"))
	}
}

// Review of K2a: a tag that names no card is chat text, not a miss that blocks card mode.
func TestATagThatNamesNoCardIsJustText(t *testing.T) {
	r, _ := plannedRig(t, "Build #0.1.1, closes #42")
	r.advance()
	if p := string(r.leadJob().Payload); !strings.Contains(p, "This task is planned") || r.countEvents("plan.cards") != 1 {
		t.Fatalf("Lead's prompt: %s", p)
	}
}

// Review of K2a: card mode adds the card check and keeps the check of the owner's own words.
func TestTheOwnersWordsBesideACardAreStillChecked(t *testing.T) {
	r, _ := plannedRig(t, "Build #0.1.1, and limit uploads to 5 MB")
	r.advance()
	r.leadSays(specReply(plannedSpec))
	r.advance()
	if flow.State(r.task.State) != flow.Grilling || r.countEvents("lead.rejected") != 1 {
		t.Fatalf("state %s, %d rejections", r.task.State, r.countEvents("lead.rejected"))
	}
	r.advance()
	if p := string(r.leadJob().Payload); !strings.Contains(p, "5") || strings.Contains(p, `\"0.1.1\"`) {
		t.Fatalf("Lead's prompt: %s", p)
	}
}

// Review of K2a: after the first spec the cards are context, and the owner's later words win.
func TestAfterTheFirstSpecTheOwnersWordsWinOverTheCards(t *testing.T) {
	r, _ := plannedRig(t, "Build #0.1.1")
	r.advance()
	r.leadSays(specReply(plannedSpec))
	r.advance()
	r.say("owner_message", "also keep reports for 30 days")
	if _, err := r.c.Mover.Apply(t.Context(), flow.Move{TaskID: r.task.ID, Event: flow.Edit, Actor: "owner", Profile: flow.Solo}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	p := string(r.leadJob().Payload)
	if strings.Contains(p, "This task is planned") || !strings.Contains(p, "The owner's later words in the thread win over the cards") {
		t.Fatalf("Lead's prompt: %s", p)
	}
}
