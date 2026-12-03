package dispatch_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
)

// The live run of 2026-12-02: the owner approved a spec of several steps, and Builder stopped on
// the first one because the spec chose no database driver. Lead decides that, not the owner.
const csvThreeTasks = `{"title":"feat: CSV export","goal":"Export the report as CSV.","prd_path":"docs/prd/csv.md",
 "acceptance_criteria":[{"id":"AC-1","given":"a report","when":"the owner asks for a CSV export","then":"a CSV file downloads"}],
 "tasks":[{"id":"T-1","title":"feat: CSV export storage"},{"id":"T-2","title":"feat: CSV export writer","depends_on":["T-1"]},{"id":"T-3","title":"feat: CSV export button","depends_on":["T-2"]}]}`

const csvStorageOnly = `{"title":"feat: CSV export storage on pgx","goal":"Store the CSV export runs with pgx and goose.","prd_path":"docs/prd/csv.md",
 "acceptance_criteria":[{"id":"AC-1","given":"a report","when":"the owner asks for a CSV export","then":"the run is stored through pgx, migrated by goose"}],
 "tasks":[{"id":"T-1","title":"feat: CSV export storage on pgx"}]}`

const csvReplanned = `{"title":"feat: CSV export","goal":"Export the report as CSV.","prd_path":"docs/prd/csv.md",
 "acceptance_criteria":[{"id":"AC-1","given":"a report","when":"the owner asks for a CSV export","then":"a CSV file downloads"}],
 "tasks":[{"id":"T-1","title":"feat: CSV export storage"},{"id":"T-2","title":"feat: CSV export writer","depends_on":["T-1"]}]}`

func specReply(spec string) string {
	return `{"type":"blocker_or_summary","text":"Spec is ready.","spec_ready":true,"understood":"The owner wants the report exported as CSV.","basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"spec":` + spec + `}`
}

func TestNeedsResearchOnTheFirstTaskOfASpecGoesBackToLeadForThatTaskAlone(t *testing.T) {
	r, _ := leadRig(t)
	ctx := t.Context()
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	approve := func() {
		t.Helper()
		if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "approve", TaskID: itoa(r.task.ID), CardVersion: int(r.task.Version)}); err != nil {
			t.Fatal(err)
		}
		r.reload()
	}
	siblings := func() int {
		n := 0
		for _, s := range r.siblings() {
			if s.ID != r.task.ID && strings.HasPrefix(s.Title, "feat: CSV export") {
				n++
			}
		}
		return n
	}
	r.advance() // idea -> grilling: Lead's first job
	r.leadSays(specReply(csvThreeTasks))
	r.advance()
	approve()
	r.advance() // the spec becomes three tasks and T-1 starts
	if flow.State(r.task.State) != flow.Building || siblings() != 2 {
		t.Fatalf("T-1 is in %s with %d queued siblings", r.task.State, siblings())
	}

	r.builderBlocks("needs_research: which Postgres driver and migration tool; no ADR covers them")
	if flow.State(r.task.State) != flow.Grilling {
		t.Fatalf("Builder's question went to the owner: the task is in %s", r.task.State)
	}
	r.advance()
	p := string(r.leadJob().Payload)
	if !strings.Contains(p, "which Postgres driver") || !strings.Contains(p, "This task is T-1, one of the 3 tasks") || !strings.Contains(p, "exactly one entry in `tasks`") {
		t.Fatalf("Lead's prompt: %s", p)
	}

	// A new plan for all tasks would queue a second set of siblings: it goes back to Lead.
	r.leadSays(specReply(csvReplanned))
	r.advance()
	if r.countEvents("lead.rejected") != 1 || flow.State(r.task.State) != flow.Grilling {
		t.Fatalf("a spec of several tasks on T-1 was not sent back: %d rejections, state %s", r.countEvents("lead.rejected"), r.task.State)
	}
	r.advance() // Lead runs again with the reason
	if p := string(r.leadJob().Payload); !strings.Contains(p, "must have exactly one task") {
		t.Fatalf("Lead's prompt lacks the reason: %s", p)
	}
	r.leadSays(specReply(csvStorageOnly))
	r.advance()
	if flow.State(r.task.State) != flow.Spec {
		t.Fatalf("the one-task spec did not reach the owner: %s", r.task.State)
	}
	approve()
	r.advance() // Builder runs T-1 again with Lead's choice
	if flow.State(r.task.State) != flow.Building || siblings() != 2 {
		t.Fatalf("after the new spec: T-1 in %s, %d queued siblings", r.task.State, siblings())
	}
	if p := string(r.lastJob().Payload); !strings.Contains(p, "migrated by goose") {
		t.Fatalf("Builder's prompt lacks Lead's choice: %s", p)
	}
}

// A Revisit of the first task is held to the same rule: no second set of siblings.
func TestASpecWithDependenciesOnAnExpandedTaskGoesBack(t *testing.T) {
	r, _ := leadRig(t)
	r.advance()
	r.leadSays(specReply(csvThreeTasks))
	r.advance()
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := inbox.Handle(t.Context(), r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "approve", TaskID: itoa(r.task.ID), CardVersion: int(r.task.Version)}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance()
	r.builderBlocks("needs_research: which driver")
	r.advance()
	r.leadSays(specReply(strings.Replace(csvStorageOnly, `"title":"feat: CSV export storage on pgx"}`, `"title":"feat: CSV export storage on pgx","priority":5}`, 1)))
	r.advance()
	if r.countEvents("lead.rejected") != 1 || flow.State(r.task.State) != flow.Grilling {
		t.Fatalf("a scheduled task on T-1 was not sent back: state %s", r.task.State)
	}
}

const csvTwoTasks = `{"title":"feat: CSV export","goal":"Export the report as CSV.","prd_path":"docs/prd/csv.md",
 "acceptance_criteria":[{"id":"AC-1","given":"a report","when":"the owner asks for a CSV export","then":"a CSV file downloads"}],
 "tasks":[{"id":"T-1","title":"feat: CSV export writer"},{"id":"T-2","title":"feat: CSV export button"}]}`

// K9: the spec is written on the first task, so the second task's own events held none and its
// Builder, Verifier and Lead got the title alone.
func TestEveryTaskOfASplitSpecCarriesTheSpec(t *testing.T) {
	r, _ := leadRig(t)
	ctx := t.Context()
	r.advance()
	r.leadSays(specReply(csvTwoTasks))
	r.advance()
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "approve", TaskID: itoa(r.task.ID), CardVersion: int(r.task.Version)}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance() // two tasks; T-1 starts
	if p := string(r.lastJob().Payload); !strings.Contains(p, "This change is T-1, one of the 2 tasks") || !strings.Contains(p, "T-1 (this task): feat: CSV export writer") {
		t.Fatalf("T-1 Builder prompt: %s", p)
	}
	var second *rig
	for _, s := range r.siblings() {
		if s.Title == "feat: CSV export button" {
			cp := *r
			cp.task = s
			second = &cp
		}
	}
	if second == nil {
		t.Fatal("no second task")
	}
	second.advance()
	if flow.State(second.task.State) != flow.Building {
		t.Fatalf("T-2 is in %s", second.task.State)
	}
	p := string(second.lastJob().Payload)
	for _, want := range []string{"Export the report as CSV.", "AC-1", "This change is T-2, one of the 2 tasks", "T-2 (this task): feat: CSV export button"} {
		if !strings.Contains(p, want) {
			t.Fatalf("T-2 Builder prompt lacks %q: %s", want, p)
		}
	}

	// T-2 has no owner words of its own, so Builder's question escalates; the owner's Revisit sends
	// it to Lead, which sees the spec and its part and cannot queue a second set of tasks.
	second.builderBlocks("needs_research: which CSV library")
	cards := second.decisionCards()
	if flow.State(second.task.State) != flow.Escalated || len(cards) == 0 {
		t.Fatalf("T-2 Builder's question: the task is in %s, cards %d", second.task.State, len(cards))
	}
	card := cards[len(cards)-1]
	if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "revisit", TaskID: itoa(second.task.ID), CardVersion: card.Version}); err != nil {
		t.Fatal(err)
	}
	second.reload()
	second.advance()
	p = string(second.leadJob().Payload)
	for _, want := range []string{"This task is T-2, one of the 2 tasks", "The spec the owner approved, which made this task", "Export the report as CSV."} {
		if !strings.Contains(p, want) {
			t.Fatalf("T-2 Lead prompt lacks %q: %s", want, p)
		}
	}
	second.leadSays(specReply(csvTwoTasks))
	second.advance()
	if second.countEvents("lead.rejected") != 1 {
		t.Fatalf("a spec of several tasks on T-2 was not sent back: state %s", second.task.State)
	}
	// A criterion that quotes the owner's request, said on T-1, is the owner's words on T-2 too.
	second.advance()
	second.leadSays(specReply(csvButtonQuoted))
	second.advance()
	if flow.State(second.task.State) != flow.Spec || second.countEvents("lead.rejected") != 1 {
		t.Fatalf("T-2's one-task spec quoting the request: state %s, %d rejections", second.task.State, second.countEvents("lead.rejected"))
	}
}

const csvButtonQuoted = `{"title":"feat: CSV export button","goal":"Export the report as CSV.","prd_path":"docs/prd/csv.md",
 "acceptance_criteria":[{"id":"AC-1","given":"a report","when":"the owner clicks Export","then":"a CSV file downloads","source_quote":"Add CSV export"}],
 "tasks":[{"id":"T-2","title":"feat: CSV export button"}]}`

// K8: the pull request opens with why the change exists, taken by code from the approved spec.
func TestThePullRequestOpensWithTheIntent(t *testing.T) {
	r, _ := leadRig(t)
	r.advance()
	r.leadSays(specReply(csvStorageOnly))
	r.advance()
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := inbox.Handle(t.Context(), r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "approve", TaskID: itoa(r.task.ID), CardVersion: int(r.task.Version)}); err != nil {
		t.Fatal(err)
	}
	r.reload()
	r.advance() // Builder starts
	r.finish(r.patchFor("feature.txt", "done\n"))
	r.advance()
	pr, ok := r.twin.PR("example/app", int(r.task.PrNumber.Int32))
	if want := "Intent: Store the CSV export runs with pgx and goose.\n\nAdds the feature."; !ok || pr.Body != want {
		t.Fatalf("pull request body %q, want %q", pr.Body, want)
	}
}

// Builder's handoff decisions reach the pull request under "Technical decisions" (K10a), so a
// choice a later change must respect is not kept in the book alone.
func TestThePullRequestListsBuildersDecisions(t *testing.T) {
	r := newRig(t)
	r.say("task_created", "Add a feature")
	r.advance()
	r.finish(r.patchFor("feature.txt", "done\n"))
	result := `{"status":"done","summary":"Adds the feature.","changed_files":["feature.txt"],` +
		`"handoff":{"done":["feature"],"decisions":["No money library: math/big, because amounts round once"]}}`
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.jobs SET result = $2 WHERE id = $1`, r.lastJob().ID, []byte(result)); err != nil {
		t.Fatal(err)
	}
	r.advance()
	want := "Intent: Add a feature\n\nAdds the feature.\n\nTechnical decisions:\n- No money library: math/big, because amounts round once"
	if pr, ok := r.twin.PR("example/app", int(r.task.PrNumber.Int32)); !ok || pr.Body != want {
		t.Fatalf("pull request body %q, want %q", pr.Body, want)
	}
}

// A task without a spec takes its intent from the first line of the owner's request.
func TestAnIntentWithoutASpecIsTheRequest(t *testing.T) {
	r := newRig(t)
	r.say("task_created", "Add a feature\n\nwith a test")
	r.advance()
	r.finish(r.patchFor("feature.txt", "done\n"))
	r.advance()
	if pr, ok := r.twin.PR("example/app", int(r.task.PrNumber.Int32)); !ok || pr.Body != "Intent: Add a feature\n\nAdds the feature." {
		t.Fatalf("pull request body %q", pr.Body)
	}
}
