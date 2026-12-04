package dispatch_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

// A newer revision that stops before the same environment supersedes the older card and carries
// its task; a click on the superseded card deploys nothing, and Hold keeps the environment as it
// is (plan item E3b, review of the card's binding to revision and environment).
func TestPromotionCardIsBoundToItsRevision(t *testing.T) {
	ctx := t.Context()
	r, rec := leadRig(t)
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withDeploy(scenarioDeploy{Environments: []scenarioEnv{{Name: "local", Promote: "auto", Held: true}, {Name: "pilot", Promote: "button", Held: true}, {Name: "prod", Promote: "button", Held: true}}})
	first := r.task
	second, err := r.q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: first.Tenant, Repo: first.Repo, Title: "Add PDF export", ThreadRef: first.ThreadRef})
	if err != nil {
		t.Fatal(err)
	}
	revA, revB := strings.Repeat("a", 40), strings.Repeat("b", 40)
	if _, _, err := r.c.PromoteMerge(ctx, r.tenant, first.Repo, first.ID, revA); err != nil {
		t.Fatal(err)
	}
	old, err := r.q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: first.Tenant, TaskID: first.ID})
	if err != nil || old.Environment != "pilot" {
		t.Fatalf("the first revision waits before %q (%v), want pilot", old.Environment, err)
	}
	if _, _, err := r.c.PromoteMerge(ctx, r.tenant, second.Repo, second.ID, revB); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	card := rec.last()
	if !strings.Contains(card.Text, "#"+itoa(first.ID)+" Add CSV export") || len(card.Buttons) != 2 || card.Kind != chatapi.CardDecisionNeeded {
		t.Fatalf("the newer card does not carry the older task or its buttons: %+v", card)
	}
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	click := func(task int64, version int, action string) {
		t.Helper()
		ev := chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: action, TaskID: itoa(task), CardVersion: version}
		if err := inbox.Handle(ctx, r.tenant, ev); err != nil {
			t.Fatal(err)
		}
		if err := r.c.RunPromotions(ctx, r.tenant); err != nil {
			t.Fatal(err)
		}
	}
	click(first.ID, int(old.ID), "promote")
	if got := r.deploy.Live("pilot"); got != earlierRev {
		t.Fatalf("a click on the superseded card deployed %q to pilot", got)
	}
	click(second.ID, card.Version, "promote")
	if got := r.deploy.Live("pilot"); string(got) != revB {
		t.Fatalf("pilot runs %q after Promote, want the newer revision", got)
	}
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	prod := rec.last()
	if !strings.Contains(prod.Text, "before prod") || !strings.Contains(prod.Text, "#"+itoa(first.ID)+" Add CSV export") {
		t.Fatalf("the prod card drops the task the promoted revision carries (review of #641): %q", prod.Text)
	}
	click(second.ID, prod.Version, "hold")
	click(second.ID, prod.Version, "promote") // the card is decided: a second click changes nothing
	if got := r.deploy.Live("prod"); got != earlierRev {
		t.Fatalf("prod runs %q after Hold, want the earlier revision", got)
	}
	var state string
	if err := r.c.Pool.QueryRow(ctx, `SELECT state FROM book.promotions WHERE id = $1`, prod.Version).Scan(&state); err != nil || state != "held" {
		t.Fatalf("the promotion is %q (%v), want held", state, err)
	}
}

// A promotion that cannot run (its repository's stages do not load) stays for the next pass and
// does not hold the tenant's other promotions (review of #641).
func TestABrokenPromotionDoesNotHoldTheOthers(t *testing.T) {
	ctx := t.Context()
	r, _ := leadRig(t)
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withDeploy(scenarioDeploy{Environments: []scenarioEnv{{Name: "local", Promote: "auto", Held: true}, {Name: "pilot", Promote: "button", Held: true}}})
	other, err := r.q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: r.task.Tenant, Repo: "example/broken", Title: "Broken", ThreadRef: r.task.ThreadRef})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Pool.Exec(ctx, `INSERT INTO book.promotions (tenant, environment, task_id, revision, state, decision) VALUES ($1, 'pilot', $2, $3, 'promote', 'button:U1')`, r.task.Tenant, other.ID, strings.Repeat("c", 40)); err != nil {
		t.Fatal(err)
	}
	stages := r.c.Stages
	r.c.Stages = func(ctx context.Context, repo string) ([]deploy.Stage, error) {
		if repo == "example/broken" {
			return nil, errors.New("project.yaml does not parse")
		}
		return stages(ctx, repo)
	}
	rev := strings.Repeat("a", 40)
	if _, _, err := r.c.PromoteMerge(ctx, r.tenant, r.task.Repo, r.task.ID, rev); err != nil {
		t.Fatal(err)
	}
	p, err := r.q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: r.task.Tenant, TaskID: r.task.ID})
	if err != nil {
		t.Fatal(err)
	}
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "promote", TaskID: itoa(r.task.ID), CardVersion: int(p.ID)}); err != nil {
		t.Fatal(err)
	}
	if err := r.c.RunPromotions(ctx, r.tenant); err == nil {
		t.Fatal("the broken promotion's error is not reported")
	}
	if got := r.deploy.Live("pilot"); string(got) != rev {
		t.Fatalf("pilot runs %q: the broken promotion held the other one", got)
	}
	var state string
	if err := r.c.Pool.QueryRow(ctx, `SELECT state FROM book.promotions WHERE task_id = $1`, other.ID).Scan(&state); err != nil || state != "promote" {
		t.Fatalf("the broken promotion is %q (%v), want it kept for the next pass", state, err)
	}
}

// A release that worked is not a failed release because its card could not be recorded, and a
// conductor without an outbox still records the promotion a door can decide (review of #641).
func TestTheCardDoesNotFailTheRelease(t *testing.T) {
	ctx := t.Context()
	r, _ := leadRig(t)
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withDeploy(scenarioDeploy{Environments: []scenarioEnv{{Name: "local", Promote: "auto", Held: true}, {Name: "pilot", Promote: "button", Held: true}}})
	stages, err := r.c.Stages(ctx, r.task.Repo)
	if err != nil {
		t.Fatal(err)
	}
	// A name the promotions table refuses makes recording the card fail.
	bad := append(slices.Clone(stages[:1]), deploy.Stage{Env: "Pilot", Name: "Pilot", Runner: stages[1].Runner})
	r.c.Stages = func(context.Context, string) ([]deploy.Stage, error) { return bad, nil }
	res, ran, err := r.c.PromoteMerge(ctx, r.tenant, r.task.Repo, r.task.ID, strings.Repeat("a", 40))
	if err != nil || !ran || res.Outcome != deploy.Released {
		t.Fatalf("PromoteMerge = %+v, %v, %v; want the release on local and no error", res, ran, err)
	}
	r.c.Stages = func(context.Context, string) ([]deploy.Stage, error) { return stages, nil }
	r.c.Outbox = nil
	if _, _, err := r.c.PromoteMerge(ctx, r.tenant, r.task.Repo, r.task.ID, strings.Repeat("b", 40)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: r.task.Tenant, TaskID: r.task.ID}); err != nil {
		t.Fatalf("without an outbox no promotion was recorded: %v", err)
	}
}

// A promoted release that the platform keeps refusing is tried again later; after three attempts
// Lead gets one task with the masked, color-free log and the card comes back, so a person can
// promote again once the target is fixed (plan item E4, review of #646).
func TestAPlatformFailureGoesToLeadAndTheCardComesBack(t *testing.T) {
	ctx := t.Context()
	r, rec := leadRig(t)
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withDeploy(scenarioDeploy{Environments: []scenarioEnv{{Name: "local", Promote: "auto", Held: true}, {Name: "pilot", Promote: "button", Held: true}}})
	rev := strings.Repeat("a", 40)
	if _, _, err := r.c.PromoteMerge(ctx, r.tenant, r.task.Repo, r.task.ID, rev); err != nil {
		t.Fatal(err)
	}
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	promote := func() {
		t.Helper()
		p, err := r.q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: r.task.Tenant, TaskID: r.task.ID})
		if err != nil {
			t.Fatalf("no card waits: %v", err)
		}
		if err := inbox.Handle(ctx, r.tenant, chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "promote", TaskID: itoa(r.task.ID), CardVersion: int(p.ID)}); err != nil {
			t.Fatal(err)
		}
	}
	promote()
	refuseThrice(t, r)
	var text string
	if err := r.c.Pool.QueryRow(ctx, `SELECT e.payload->>'text' FROM book.deploy_failures f JOIN book.events e ON e.task_id = f.followup_id AND e.kind = 'task_created'`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	if platformFollowups(t, r) != 1 || !strings.Contains(text, "Fix the deploy target of pilot") || !strings.Contains(text, "connection refused") || strings.Contains(text, "\x1b") {
		t.Fatalf("the platform failure task is %q", text)
	}
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if card := rec.last(); !strings.Contains(card.Text, "refused the release 3 times") || len(card.Buttons) != 2 {
		t.Fatalf("the card did not come back: %+v", card)
	}
	promote() // the target is fixed: the next Promote goes through
	if err := r.c.RunPromotions(ctx, r.tenant); err != nil {
		t.Fatal(err)
	}
	if got := r.deploy.Live("pilot"); string(got) != rev {
		t.Fatalf("pilot runs %q after the second Promote, want the revision", got)
	}
}

func platformFollowups(t *testing.T, r *rig) int {
	t.Helper()
	var n int
	if err := r.c.Pool.QueryRow(t.Context(), `SELECT count(*) FROM book.deploy_failures WHERE kind = 'platform'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// refuseThrice makes the platform refuse the promoted release on three passes, each after the
// wait between attempts, and checks that a pass right after a refusal does not try again.
func refuseThrice(t *testing.T, r *rig) {
	t.Helper()
	ctx := t.Context()
	for i := range 3 {
		if platformFollowups(t, r) != 0 {
			t.Fatalf("a task opened after %d attempts, want 3", i)
		}
		r.deploy.FailNext("release", errors.New("ssh: connect to host pilot: \x1b[31mconnection refused\x1b[0m"))
		if err := r.c.RunPromotions(ctx, r.tenant); err == nil {
			t.Fatal("a refused release is not reported")
		}
		if err := r.c.RunPromotions(ctx, r.tenant); err != nil {
			t.Fatalf("attempt %d runs again at once, with no time between: %v", i+1, err)
		}
		if _, err := r.c.Pool.Exec(ctx, `UPDATE book.promotions SET attempted_at = attempted_at - interval '1 hour' WHERE attempted_at IS NOT NULL`); err != nil {
			t.Fatal(err)
		}
	}
}

// The first deploy to an auto environment waits for a person (design section 17), and the card
// reaches the owner even for a task added from the terminal, which has no chat thread: the task
// gets one, the inbox lists the card although the task is released, and every door reads the
// task as waiting before the environment, not as deployed (live round E7, 2026-12-04, #1077).
func TestAFirstDeployOfATerminalTaskAsksInItsOwnThread(t *testing.T) {
	ctx := t.Context()
	r, rec := leadRig(t)
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withDeploy(scenarioDeploy{Environments: []scenarioEnv{{Name: "local", Promote: "auto"}, {Name: "pilot", Promote: "button"}}})
	task, err := r.q.CreateQueuedTask(ctx, bookdb.CreateQueuedTaskParams{Tenant: r.task.Tenant, Repo: r.task.Repo, Title: "Add an empty file"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Pool.Exec(ctx, `UPDATE book.tasks SET state = 'released' WHERE id = $1`, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, ran, err := r.c.PromoteMerge(ctx, r.tenant, task.Repo, task.ID, strings.Repeat("a", 40)); err != nil || ran {
		t.Fatalf("PromoteMerge ran %v (%v); want the first deploy to wait for a person", ran, err)
	}
	if got := r.deploy.Live("local"); got != "" {
		t.Fatalf("local runs %q before anyone pressed Promote", got)
	}
	if _, err := r.c.Outbox.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	card := rec.last()
	if card.TaskID != itoa(task.ID) || !strings.Contains(card.Text, "before local") || len(card.Buttons) != 2 || card.Thread.Channel != "U1" {
		t.Fatalf("the promotion card of a task without a thread did not go to the owner's chat: %+v", card)
	}
	got, err := r.q.GetTask(ctx, task.ID)
	if err != nil || got.ThreadRef.String != "U1/" {
		t.Fatalf("the task's thread is %q (%v), want the owner's chat, adopted by the first card", got.ThreadRef.String, err)
	}
	d := &doors.Doors{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	inboxListsPromotion(t, r, d, task, card.Version)
	line, err := summary.TaskOf(ctx, r.c.Pool, task.Tenant, task.ID)
	if err != nil || line.State != "released" || line.Waits != "local" {
		t.Fatalf("the task reads %+v (%v); want it released and waiting before local", line, err)
	}
	if err := d.Promote(ctx, r.tenant, task.ID, 0, "mcp"); err != nil {
		t.Fatal(err)
	}
	if err := r.c.RunPromotions(ctx, r.tenant); err != nil {
		t.Fatal(err)
	}
	if got := r.deploy.Live("local"); string(got) != strings.Repeat("a", 40) {
		t.Fatalf("local runs %q after Promote, want the task's revision", got)
	}
	line, err = summary.TaskOf(ctx, r.c.Pool, task.Tenant, task.ID)
	if err != nil || line.Waits != "pilot" {
		t.Fatalf("after local the task reads %+v (%v); want it waiting before pilot", line, err)
	}
}

// inboxListsPromotion: the inbox lists the promotion card of a released task, also after the owner
// wrote in its thread, since the card still waits for its button (review of #664).
func inboxListsPromotion(t *testing.T, r *rig, d *doors.Doors, task bookdb.BookTask, version int) {
	t.Helper()
	ctx := t.Context()
	lists := func() bool {
		pending, err := d.Inbox(ctx, r.tenant)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(pending, func(p doors.Pending) bool { return p.TaskID == task.ID && p.Version == version })
	}
	if !lists() {
		t.Fatal("the inbox does not list the promotion card of the released task")
	}
	if _, err := r.q.AppendEvent(ctx, bookdb.AppendEventParams{Tenant: task.Tenant, TaskID: pgtype.Int8{Int64: task.ID, Valid: true}, Kind: "owner_message", Actor: "chat:U1", Payload: []byte(`{"text":"when?"}`)}); err != nil {
		t.Fatal(err)
	}
	if !lists() {
		t.Fatal("after the owner wrote, the inbox drops the waiting promotion")
	}
}

// A merged task's status message ends with the wait while its revision waits for a person's
// Promote, and at "Merged" again once the revision went on (live check of 2026-12-04: it read
// "✓ Merged" while the revision waited for local).
func TestTheStatusOfAMergedTaskSaysItWaitsForPromote(t *testing.T) {
	ctx := t.Context()
	r, rec := leadRig(t)
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withDeploy(scenarioDeploy{Environments: []scenarioEnv{{Name: "local", Promote: "auto", Held: true}, {Name: "pilot", Promote: "button", Held: true}}})
	task := r.task
	status := func() string {
		t.Helper()
		if _, err := r.c.Outbox.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		for _, c := range slices.Backward(rec.cards) {
			if c.Slot == "status:"+itoa(task.ID) {
				return c.Text
			}
		}
		t.Fatal("no status message")
		return ""
	}
	// As the merge train does: the release runs while the task is merging, and the task moves to
	// released and shows its status after it.
	if _, _, err := r.c.PromoteMerge(ctx, r.tenant, task.Repo, task.ID, strings.Repeat("c", 40)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Pool.Exec(ctx, `UPDATE book.tasks SET state = 'released' WHERE id = $1`, task.ID); err != nil {
		t.Fatal(err)
	}
	merged, err := r.q.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	dispatch.ShowStatus(ctx, r.c.Pool, r.c.Outbox, r.tenant, merged)
	if got := status(); !strings.Contains(got, "✓ Merged") || !strings.Contains(got, "Waits for a person's Promote before pilot") {
		t.Fatalf("status while the revision waits:\n%s", got)
	}
	p, err := r.q.WaitingPromotion(ctx, bookdb.WaitingPromotionParams{Tenant: task.Tenant, TaskID: task.ID})
	if err != nil {
		t.Fatal(err)
	}
	inbox := &doors.Inbox{Pool: r.c.Pool, Outbox: r.c.Outbox, Mover: r.c.Mover}
	ev := chatapi.ChatEvent{Kind: chatapi.ChatButton, User: "U1", Action: "promote", TaskID: itoa(task.ID), CardVersion: int(p.ID)}
	if err := inbox.Handle(ctx, r.tenant, ev); err != nil {
		t.Fatal(err)
	}
	if err := r.c.RunPromotions(ctx, r.tenant); err != nil {
		t.Fatal(err)
	}
	if got := status(); !strings.HasSuffix(got, "✓ Merged") || strings.Contains(got, "Waits") {
		t.Fatalf("status after Promote:\n%s", got)
	}
}
