package webdoor_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/webdoor"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T3: a task and a reply from the browser store the same events as the terminal door's, but for
// their source.
func TestBrowserStoresWhatTheTerminalStores(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	d := &doors.Doors{Pool: pool, Outbox: &outbox.Outbox{Pool: pool, Mask: mask.NewMasker()}, Mover: &flow.Mover{Pool: pool}}
	ten := config.Tenant{Name: "example-solo", Repos: []string{"github.com/example/app"}}
	ten.Chat.Adapter = "inbox"
	ten.People.Owner.Chat = "U0OWNER"
	ten.Web.Write = true
	h, err := webdoor.New(d, map[string]config.Tenant{"example-solo": ten}, token)
	if err != nil {
		t.Fatal(err)
	}
	c := signIn(t, h)
	w := serve(h, req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"Add a health page"}`, func(r *http.Request) { r.AddCookie(c) }))
	if w.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	var got struct{ Task int64 }
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if w := serve(h, req("POST", "/door/v1/tenants/example-solo/tasks/"+itoa(got.Task)+"/reply", `{"text":"with the database"}`, func(r *http.Request) { r.AddCookie(c) })); w.Code != http.StatusNoContent {
		t.Fatalf("reply: %d %s", w.Code, w.Body)
	}
	cli, err := d.AddIdea(ctx, ten, "", "Add a health page", "cli")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Reply(ctx, ten, cli.ID, "with the database", "cli"); err != nil {
		t.Fatal(err)
	}
	web, term := events(t, pool, got.Task), events(t, pool, cli.ID)
	want := strings.ReplaceAll(term, "cli", "web")
	if web != want || !strings.Contains(web, `"source": "web"`) {
		t.Errorf("browser events:\n%s\nterminal events with source web:\n%s", web, want)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func events(t *testing.T, pool bookdb.DBTX, id int64) string {
	t.Helper()
	es, err := bookdb.New(pool).ListTaskEvents(t.Context(), pgtype.Int8{Int64: id, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range es {
		b.WriteString(e.Kind + " " + e.Actor + " " + string(e.Payload) + "\n")
	}
	return b.String()
}
