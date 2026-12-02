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
