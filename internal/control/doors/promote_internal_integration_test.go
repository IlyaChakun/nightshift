package doors

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T3, plan item W11d: Promote and Hold from a door go through the chat button's path and record
// their source; a superseded or decided card, a foreign task and, from the browser, a production
// environment are refused.
func TestDoorsPromoteAndHold(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	ten := config.Tenant{Name: "example-solo", Environments: []config.Environment{{Name: "pilot"}, {Name: "prod", Production: true}}}
	ten.People.Owner.Chat = "U1"
	other := config.Tenant{Name: "example-team"}
	other.People.Owner.Chat = "U2"
	d := &Doors{Pool: pool, Outbox: &outbox.Outbox{Pool: pool, Mask: mask.NewMasker()}, Mover: &flow.Mover{Pool: pool}}
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: ten.Name, Repo: "example/app", Title: "Ship it", ThreadRef: pgtype.Text{String: "inbox/1", Valid: true}})
	if err != nil {
		t.Fatal(err)
	}
	add := func(env, rev string) bookdb.BookPromotion {
		t.Helper()
		p, err := q.AddPromotion(ctx, bookdb.AddPromotionParams{Tenant: ten.Name, Environment: env, TaskID: task.ID, Revision: strings.Repeat(rev, 40), Includes: []int64{task.ID}, Released: []string{}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	refused := func(err error, words string) {
		t.Helper()
		if !errors.Is(err, ErrDoor) || !strings.Contains(err.Error(), words) {
			t.Errorf("err %v, want a door refusal with %q", err, words)
		}
	}
	refused(d.Promote(ctx, ten, task.ID, 0, SourceWeb), "waits for no promotion")
	old := add("pilot", "a")
	p := add("pilot", "b")
	if _, err := pool.Exec(ctx, `UPDATE book.promotions SET state = 'superseded' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	refused(d.Promote(ctx, ten, task.ID, int(old.ID), SourceWeb), "waits on promotion card")
	refused(d.Promote(ctx, other, task.ID, int(p.ID), SourceWeb), "has no task")
	if err := d.Promote(ctx, ten, task.ID, int(p.ID), SourceWeb); err != nil {
		t.Fatal(err)
	}
	var state, actor string
	if err := pool.QueryRow(ctx, `SELECT state FROM book.promotions WHERE id = $1`, p.ID).Scan(&state); err != nil || state != "promote" {
		t.Fatalf("promotion %q (%v), want promote", state, err)
	}
	if err := pool.QueryRow(ctx, `SELECT actor FROM book.events WHERE task_id = $1 AND kind = 'promotion_decided'`, task.ID).Scan(&actor); err != nil || actor != "web:U1" {
		t.Fatalf("decision actor %q (%v), want web:U1", actor, err)
	}
	refused(d.Hold(ctx, ten, task.ID, int(p.ID), SourceWeb), "waits for no promotion")
	prod := add("prod", "b")
	refused(d.Promote(ctx, ten, task.ID, int(prod.ID), SourceWeb), "production environment")
	refused(d.Hold(ctx, ten, task.ID, int(prod.ID), SourceWeb), "production environment")
	if err := d.Hold(ctx, ten, task.ID, int(prod.ID), "cli"); err != nil {
		t.Fatalf("the terminal holds a production promotion: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT state FROM book.promotions WHERE id = $1`, prod.ID).Scan(&state); err != nil || state != "held" {
		t.Fatalf("prod promotion %q (%v), want held", state, err)
	}
}
