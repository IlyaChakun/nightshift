package dispatch_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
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
