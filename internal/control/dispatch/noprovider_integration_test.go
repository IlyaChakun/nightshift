package dispatch_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (Mac upgrade, 2026-12-02): the check tenant had no Lead provider and journey task
// #86 waited in idea until someone canceled it. A task no Lead can answer is canceled at once,
// with a card and a timeline event that say why.
func TestATaskNoLeadCanAnswerIsCanceledWithTheReason(t *testing.T) {
	for name, c := range map[string]struct {
		setup func(r *rig)
		want  string
	}{
		"no provider":   {func(r *rig) { delete(r.c.Router.Chains, "lead") }, "names no lead provider"},
		"no role":       {func(r *rig) { delete(r.c.Roles, "lead") }, "no lead role"},
		"fallback only": {func(r *rig) { r.c.Router.Providers["fake"] = config.Provider{Harness: "fake", Tier: "fallback"} }, "only fallback providers"},
	} {
		t.Run(name, func(t *testing.T) { assertNoLeadCancels(t, c.setup, c.want) })
	}
}

func assertNoLeadCancels(t *testing.T, setup func(r *rig), want string) {
	t.Helper()
	r, rec := leadRig(t)
	setup(r)
	r.advance()
	if r.task.State != string(flow.Canceled) {
		t.Fatalf("the task is in %s, not canceled", r.task.State)
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if card := rec.last(); !strings.Contains(card.Text, "No Lead can answer") || !strings.Contains(card.Text, want) {
		t.Fatalf("card: %q", card.Text)
	}
	n, err := r.q.CountTaskEvents(t.Context(), bookdb.CountTaskEventsParams{TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: "lead.unavailable"})
	if err != nil || n != 1 {
		t.Fatalf("lead.unavailable events = %d, %v", n, err)
	}
	r.advance() // a canceled task stays canceled and gets no second card
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(rec.cards) != 1 {
		t.Fatalf("%d cards, want 1", len(rec.cards))
	}
}

// A Builder that no provider can run escalates at once with the reason, instead of failing on
// every tick while the task sits in building.
func TestATaskNoBuilderCanRunEscalatesWithTheReason(t *testing.T) {
	r := newRig(t)
	rec := &cardRecorder{}
	r.c.Outbox = &outbox.Outbox{Pool: r.c.Pool, Senders: map[string]outbox.Sender{outbox.ChatTarget: rec}, Mask: mask.NewMasker()}
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET thread_ref = 'C1/100.1' WHERE id = $1`, r.task.ID); err != nil {
		t.Fatal(err)
	}
	r.reload()
	delete(r.c.Router.Chains, "builder")
	for range 3 {
		if flow.State(r.task.State) == flow.Escalated {
			break
		}
		r.advance()
	}
	if r.task.State != string(flow.Escalated) {
		t.Fatalf("the task is in %s, not escalated", r.task.State)
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if card := rec.last(); !strings.Contains(card.Text, "no Builder can run this task") || !strings.Contains(card.Text, `no provider for role "builder"`) {
		t.Fatalf("card: %q", card.Text)
	}
}
