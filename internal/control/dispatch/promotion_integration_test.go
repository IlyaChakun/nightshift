package dispatch_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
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
	r.withDeploy(scenarioDeploy{Environments: []scenarioEnv{{Name: "local", Promote: "auto", Held: true}, {Name: "pilot", Promote: "button", Held: true}}})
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
	click(second.ID, card.Version, "hold")
	click(second.ID, card.Version, "promote") // the card is decided: a second click changes nothing
	if got := r.deploy.Live("pilot"); got != earlierRev {
		t.Fatalf("pilot runs %q after Hold, want the earlier revision", got)
	}
	var state string
	if err := r.c.Pool.QueryRow(ctx, `SELECT state FROM book.promotions WHERE id = $1`, card.Version).Scan(&state); err != nil || state != "held" {
		t.Fatalf("the promotion is %q (%v), want held", state, err)
	}
}
